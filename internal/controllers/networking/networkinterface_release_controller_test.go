// SPDX-FileCopyrightText: SAP SE or an SAP affiliate company and IronCore contributors
// SPDX-License-Identifier: Apache-2.0
package networking

import (
	commonv1alpha1 "github.com/ironcore-dev/ironcore/api/common/v1alpha1"
	computev1alpha1 "github.com/ironcore-dev/ironcore/api/compute/v1alpha1"
	corev1alpha1 "github.com/ironcore-dev/ironcore/api/core/v1alpha1"
	networkingv1alpha1 "github.com/ironcore-dev/ironcore/api/networking/v1alpha1"
	. "github.com/ironcore-dev/ironcore/utils/testing"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/uuid"
	. "sigs.k8s.io/controller-runtime/pkg/envtest/komega"
)

var _ = Describe("NetworkInterfaceReleaseReconciler", func() {
	ns := SetupNamespace(&k8sClient)

	createMachine := func(ctx SpecContext, name string, finalizers ...string) *computev1alpha1.Machine {
		machineClass := &computev1alpha1.MachineClass{
			ObjectMeta: metav1.ObjectMeta{GenerateName: "machine-class-"},
			Capabilities: corev1alpha1.ResourceList{
				corev1alpha1.ResourceCPU:    resource.MustParse("1"),
				corev1alpha1.ResourceMemory: resource.MustParse("1Gi"),
			},
		}
		Expect(k8sClient.Create(ctx, machineClass)).To(Succeed())
		DeferCleanup(k8sClient.Delete, machineClass)

		machine := &computev1alpha1.Machine{
			ObjectMeta: metav1.ObjectMeta{Namespace: ns.Name, Name: name, Finalizers: finalizers},
			Spec: computev1alpha1.MachineSpec{
				MachineClassRef: corev1.LocalObjectReference{Name: machineClass.Name},
			},
		}
		Expect(k8sClient.Create(ctx, machine)).To(Succeed())
		return machine
	}

	createClaimedNetworkInterface := func(ctx SpecContext, name string, uid types.UID) *networkingv1alpha1.NetworkInterface {
		nic := &networkingv1alpha1.NetworkInterface{
			ObjectMeta: metav1.ObjectMeta{Namespace: ns.Name, GenerateName: "nic-"},
			Spec: networkingv1alpha1.NetworkInterfaceSpec{
				NetworkRef: corev1.LocalObjectReference{Name: "my-network"},
				IPs:        []networkingv1alpha1.IPSource{{Value: commonv1alpha1.MustParseNewIP("10.0.0.1")}},
				MachineRef: &commonv1alpha1.LocalUIDReference{Name: name, UID: uid},
			},
		}
		Expect(k8sClient.Create(ctx, nic)).To(Succeed())
		return nic
	}

	It("should release network interfaces whose owner is gone", func(ctx SpecContext) {
		By("creating a network interface")
		nic := &networkingv1alpha1.NetworkInterface{
			ObjectMeta: metav1.ObjectMeta{
				Namespace:    ns.Name,
				GenerateName: "nic-",
			},
			Spec: networkingv1alpha1.NetworkInterfaceSpec{
				NetworkRef: corev1.LocalObjectReference{Name: "my-network"},
				IPs:        []networkingv1alpha1.IPSource{{Value: commonv1alpha1.MustParseNewIP("10.0.0.1")}},
			},
		}
		Expect(k8sClient.Create(ctx, nic)).To(Succeed())

		By("setting an available status on the network interface")
		Eventually(UpdateStatus(nic, func() {
			nic.Status = networkingv1alpha1.NetworkInterfaceStatus{
				State: networkingv1alpha1.NetworkInterfaceStateAvailable,
				IPs:   []commonv1alpha1.IP{*commonv1alpha1.MustParseNewIP("10.0.0.1")},
			}
		})).Should(Succeed())

		By("adding a machine reference claiming the network interface")
		Eventually(Update(nic, func() {
			nic.Spec.MachineRef = &commonv1alpha1.LocalUIDReference{
				Name: "should-not-exist",
				UID:  uuid.NewUUID(),
			}
		})).Should(Succeed())

		By("waiting for the network interface to be released")
		Eventually(Object(nic)).Should(SatisfyAll(
			HaveField("Spec.MachineRef", BeNil()),
			HaveField("Status.State", Equal(networkingv1alpha1.NetworkInterfaceStatePending)),
			HaveField("Status.IPs", BeEmpty()),
		))
	})

	It("should release network interfaces claimed by a different UID than the same-name machine", func(ctx SpecContext) {
		By("creating a machine named machine-a")
		machine := createMachine(ctx, "machine-a")

		By("creating a network interface claimed by a machine that does not exist")
		control := createClaimedNetworkInterface(ctx, "should-not-exist", uuid.NewUUID())

		By("creating a network interface claimed by an earlier machine-a (different UID)")
		stale := createClaimedNetworkInterface(ctx, machine.Name, uuid.NewUUID())

		By("waiting for both network interfaces to be released")
		Eventually(Object(control)).Should(HaveField("Spec.MachineRef", BeNil()))
		Eventually(Object(stale)).Should(HaveField("Spec.MachineRef", BeNil()))

		By("creating a network interface claimed by the current machine-a")
		live := createClaimedNetworkInterface(ctx, machine.Name, machine.UID)

		By("asserting the network interface stays claimed")
		Consistently(Object(live)).Should(HaveField("Spec.MachineRef",
			Equal(&commonv1alpha1.LocalUIDReference{Name: machine.Name, UID: machine.UID})))
	})

	It("should keep the claim while the claiming machine is deleting", func(ctx SpecContext) {
		By("creating a machine with a finalizer")
		machine := createMachine(ctx, "machine-a", "test.ironcore.dev/hold")

		By("creating a network interface claimed by the machine")
		nic := createClaimedNetworkInterface(ctx, machine.Name, machine.UID)
		machineRef := &commonv1alpha1.LocalUIDReference{Name: machine.Name, UID: machine.UID}

		By("asserting the network interface stays claimed")
		Consistently(Object(nic)).Should(HaveField("Spec.MachineRef", Equal(machineRef)))

		By("deleting the machine")
		Expect(k8sClient.Delete(ctx, machine)).To(Succeed())
		Eventually(Object(machine)).Should(HaveField("DeletionTimestamp", Not(BeNil())))

		By("asserting the network interface stays claimed while the machine is deleting")
		Consistently(Object(nic)).Should(HaveField("Spec.MachineRef", Equal(machineRef)))

		By("removing the finalizer")
		Eventually(Update(machine, func() {
			machine.Finalizers = nil
		})).Should(Succeed())

		By("waiting for the machine to be gone")
		Eventually(Get(machine)).Should(Satisfy(apierrors.IsNotFound))

		By("waiting for the network interface to be released")
		Eventually(Object(nic)).Should(HaveField("Spec.MachineRef", BeNil()))
	})
})
