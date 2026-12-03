// SPDX-FileCopyrightText: SAP SE or an SAP affiliate company and IronCore contributors
// SPDX-License-Identifier: Apache-2.0
package storage

import (
	commonv1alpha1 "github.com/ironcore-dev/ironcore/api/common/v1alpha1"
	computev1alpha1 "github.com/ironcore-dev/ironcore/api/compute/v1alpha1"
	corev1alpha1 "github.com/ironcore-dev/ironcore/api/core/v1alpha1"
	storagev1alpha1 "github.com/ironcore-dev/ironcore/api/storage/v1alpha1"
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

var _ = Describe("VolumeReleaseReconciler", func() {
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

	createClaimedVolume := func(ctx SpecContext, name string, uid types.UID) *storagev1alpha1.Volume {
		volume := &storagev1alpha1.Volume{
			ObjectMeta: metav1.ObjectMeta{Namespace: ns.Name, GenerateName: "volume-"},
			Spec: storagev1alpha1.VolumeSpec{
				ClaimRef: &commonv1alpha1.LocalUIDReference{Name: name, UID: uid},
			},
		}
		Expect(k8sClient.Create(ctx, volume)).To(Succeed())
		return volume
	}

	It("should release volumes whose owner is gone", func(ctx SpecContext) {
		By("creating a volume referencing an owner that does not exist")
		volume := &storagev1alpha1.Volume{
			ObjectMeta: metav1.ObjectMeta{
				Namespace:    ns.Name,
				GenerateName: "volume-",
			},
			Spec: storagev1alpha1.VolumeSpec{
				ClaimRef: &commonv1alpha1.LocalUIDReference{
					Name: "should-not-exist",
					UID:  uuid.NewUUID(),
				},
			},
		}
		Expect(k8sClient.Create(ctx, volume)).To(Succeed())

		By("waiting for the volume to be released")
		Eventually(Object(volume)).Should(HaveField("Spec.ClaimRef", BeNil()))
	})

	It("should release volumes claimed by a different UID than the same-name machine", func(ctx SpecContext) {
		By("creating a machine named machine-a")
		machine := createMachine(ctx, "machine-a")

		By("creating a volume claimed by a machine that does not exist")
		control := createClaimedVolume(ctx, "should-not-exist", uuid.NewUUID())

		By("creating a volume claimed by an earlier machine-a (different UID)")
		stale := createClaimedVolume(ctx, machine.Name, uuid.NewUUID())

		By("waiting for both volumes to be released")
		Eventually(Object(control)).Should(HaveField("Spec.ClaimRef", BeNil()))
		Eventually(Object(stale)).Should(HaveField("Spec.ClaimRef", BeNil()))

		By("creating a volume claimed by the current machine-a")
		live := createClaimedVolume(ctx, machine.Name, machine.UID)

		By("asserting the volume stays claimed")
		Consistently(Object(live)).Should(HaveField("Spec.ClaimRef",
			Equal(&commonv1alpha1.LocalUIDReference{Name: machine.Name, UID: machine.UID})))
	})

	It("should keep the claim while the claiming machine is deleting", func(ctx SpecContext) {
		By("creating a machine with a finalizer")
		machine := createMachine(ctx, "machine-a", "test.ironcore.dev/hold")

		By("creating a volume claimed by the machine")
		volume := createClaimedVolume(ctx, machine.Name, machine.UID)
		claimRef := &commonv1alpha1.LocalUIDReference{Name: machine.Name, UID: machine.UID}

		By("asserting the volume stays claimed")
		Consistently(Object(volume)).Should(HaveField("Spec.ClaimRef", Equal(claimRef)))

		By("deleting the machine")
		Expect(k8sClient.Delete(ctx, machine)).To(Succeed())
		Eventually(Object(machine)).Should(HaveField("DeletionTimestamp", Not(BeNil())))

		By("asserting the volume stays claimed while the machine is deleting")
		Consistently(Object(volume)).Should(HaveField("Spec.ClaimRef", Equal(claimRef)))

		By("removing the finalizer")
		Eventually(Update(machine, func() {
			machine.Finalizers = nil
		})).Should(Succeed())

		By("waiting for the machine to be gone")
		Eventually(Get(machine)).Should(Satisfy(apierrors.IsNotFound))

		By("waiting for the volume to be released")
		Eventually(Object(volume)).Should(HaveField("Spec.ClaimRef", BeNil()))
	})
})
