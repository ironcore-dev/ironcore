// SPDX-FileCopyrightText: SAP SE or an SAP affiliate company and IronCore contributors
// SPDX-License-Identifier: Apache-2.0
package networking

import (
	commonv1alpha1 "github.com/ironcore-dev/ironcore/api/common/v1alpha1"
	networkingv1alpha1 "github.com/ironcore-dev/ironcore/api/networking/v1alpha1"
	. "github.com/ironcore-dev/ironcore/utils/testing"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/uuid"
	. "sigs.k8s.io/controller-runtime/pkg/envtest/komega"
)

var _ = Describe("VirtualIPReleaseReconciler", func() {
	ns := SetupNamespace(&k8sClient)

	createNetworkInterface := func(ctx SpecContext, name string, finalizers ...string) *networkingv1alpha1.NetworkInterface {
		nic := &networkingv1alpha1.NetworkInterface{
			ObjectMeta: metav1.ObjectMeta{Namespace: ns.Name, Name: name, Finalizers: finalizers},
			Spec: networkingv1alpha1.NetworkInterfaceSpec{
				NetworkRef: corev1.LocalObjectReference{Name: "my-network"},
				IPs:        []networkingv1alpha1.IPSource{{Value: commonv1alpha1.MustParseNewIP("10.0.0.1")}},
			},
		}
		Expect(k8sClient.Create(ctx, nic)).To(Succeed())
		return nic
	}

	createClaimedVirtualIP := func(ctx SpecContext, name string, uid types.UID) *networkingv1alpha1.VirtualIP {
		vip := &networkingv1alpha1.VirtualIP{
			ObjectMeta: metav1.ObjectMeta{Namespace: ns.Name, GenerateName: "vip-"},
			Spec: networkingv1alpha1.VirtualIPSpec{
				Type:      networkingv1alpha1.VirtualIPTypePublic,
				IPFamily:  corev1.IPv4Protocol,
				TargetRef: &commonv1alpha1.LocalUIDReference{Name: name, UID: uid},
			},
		}
		Expect(k8sClient.Create(ctx, vip)).To(Succeed())
		return vip
	}

	It("should release virtual IPs whose owner is gone", func(ctx SpecContext) {
		By("creating a virtual IP referencing an owner that does not exist")
		vip := &networkingv1alpha1.VirtualIP{
			ObjectMeta: metav1.ObjectMeta{
				Namespace:    ns.Name,
				GenerateName: "vip-",
			},
			Spec: networkingv1alpha1.VirtualIPSpec{
				Type:     networkingv1alpha1.VirtualIPTypePublic,
				IPFamily: corev1.IPv4Protocol,
				TargetRef: &commonv1alpha1.LocalUIDReference{
					Name: "should-not-exist",
					UID:  uuid.NewUUID(),
				},
			},
		}
		Expect(k8sClient.Create(ctx, vip)).To(Succeed())

		By("waiting for the virtual IP to be released")
		Eventually(Object(vip)).Should(HaveField("Spec.TargetRef", BeNil()))
	})

	It("should release virtual IPs claimed by a different UID than the same-name network interface", func(ctx SpecContext) {
		By("creating a network interface named nic-a")
		nic := createNetworkInterface(ctx, "nic-a")

		By("creating a virtual IP claimed by a network interface that does not exist")
		control := createClaimedVirtualIP(ctx, "should-not-exist", uuid.NewUUID())

		By("creating a virtual IP claimed by an earlier nic-a (different UID)")
		stale := createClaimedVirtualIP(ctx, nic.Name, uuid.NewUUID())

		By("waiting for both virtual IPs to be released")
		Eventually(Object(control)).Should(HaveField("Spec.TargetRef", BeNil()))
		Eventually(Object(stale)).Should(HaveField("Spec.TargetRef", BeNil()))

		By("creating a virtual IP claimed by the current nic-a")
		live := createClaimedVirtualIP(ctx, nic.Name, nic.UID)

		By("asserting the virtual IP stays claimed")
		Consistently(Object(live)).Should(HaveField("Spec.TargetRef",
			Equal(&commonv1alpha1.LocalUIDReference{Name: nic.Name, UID: nic.UID})))
	})

	It("should keep the claim while the claiming network interface is deleting", func(ctx SpecContext) {
		By("creating a network interface with a finalizer")
		nic := createNetworkInterface(ctx, "nic-a", "test.ironcore.dev/hold")

		By("creating a virtual IP claimed by the network interface")
		vip := createClaimedVirtualIP(ctx, nic.Name, nic.UID)
		targetRef := &commonv1alpha1.LocalUIDReference{Name: nic.Name, UID: nic.UID}

		By("asserting the virtual IP stays claimed")
		Consistently(Object(vip)).Should(HaveField("Spec.TargetRef", Equal(targetRef)))

		By("deleting the network interface")
		Expect(k8sClient.Delete(ctx, nic)).To(Succeed())
		Eventually(Object(nic)).Should(HaveField("DeletionTimestamp", Not(BeNil())))

		By("asserting the virtual IP stays claimed while the network interface is deleting")
		Consistently(Object(vip)).Should(HaveField("Spec.TargetRef", Equal(targetRef)))

		By("removing the finalizer")
		Eventually(Update(nic, func() {
			nic.Finalizers = nil
		})).Should(Succeed())

		By("waiting for the network interface to be gone")
		Eventually(Get(nic)).Should(Satisfy(apierrors.IsNotFound))

		By("waiting for the virtual IP to be released")
		Eventually(Object(vip)).Should(HaveField("Spec.TargetRef", BeNil()))
	})
})
