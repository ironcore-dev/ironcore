// SPDX-FileCopyrightText: Contributors to the IronCore project
// SPDX-License-Identifier: Apache-2.0

package controllers_test

import (
	"time"

	computev1alpha1 "github.com/ironcore-dev/ironcore/api/compute/v1alpha1"
	iri "github.com/ironcore-dev/ironcore/iri/apis/machine/v1alpha1"
	testingmachine "github.com/ironcore-dev/ironcore/iri/testing/machine"
	machinepoolletv1alpha1 "github.com/ironcore-dev/ironcore/poollet/machinepoollet/api/v1alpha1"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	. "github.com/onsi/gomega/gstruct"
	"google.golang.org/protobuf/proto"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	. "sigs.k8s.io/controller-runtime/pkg/envtest/komega"
)

var _ = Describe("MachineController provider status propagation", func() {
	ns, mp, mc, srv := SetupTest()

	createRunningMachine := func(ctx SpecContext) *computev1alpha1.Machine {
		machine := &computev1alpha1.Machine{
			ObjectMeta: metav1.ObjectMeta{
				Namespace:    ns.Name,
				GenerateName: "machine-",
			},
			Spec: computev1alpha1.MachineSpec{
				MachineClassRef: corev1.LocalObjectReference{Name: mc.Name},
				MachinePoolRef:  &corev1.LocalObjectReference{Name: mp.Name},
			},
		}
		Expect(k8sClient.Create(ctx, machine)).To(Succeed())
		DeferCleanup(k8sClient.Delete, machine)

		Eventually(func() int {
			srv.Lock()
			defer srv.Unlock()
			return len(srv.Machines)
		}).Should(Equal(1))

		setIRIStatus(srv, 1, func(status *iri.MachineStatus) {
			status.State = iri.MachineState_MACHINE_RUNNING
		})
		Eventually(Object(machine)).Should(HaveField("Status.State", Equal(computev1alpha1.MachineStateRunning)))
		return machine
	}

	It("should reflect a provider-reported STOPPED state in the machine status", func(ctx SpecContext) {
		machine := createRunningMachine(ctx)

		By("reporting the machine as stopped by the provider")
		setIRIStatus(srv, 2, func(status *iri.MachineStatus) {
			status.State = iri.MachineState_MACHINE_STOPPED
		})

		Eventually(Object(machine)).Should(HaveField("Status.State", Equal(computev1alpha1.MachineStateShutdown)))
	})

	It("should surface provider-reported machine conditions in the machine status", func(ctx SpecContext) {
		machine := createRunningMachine(ctx)

		By("reporting a provider condition")
		changedAt := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
		setIRIStatus(srv, 2, func(status *iri.MachineStatus) {
			status.MachineConditions = []*iri.Conditions{{
				Type:               "Healthy",
				Status:             string(corev1.ConditionFalse),
				Reason:             "GuestPanic",
				Message:            "guest reported a kernel panic",
				LastTransitionTime: changedAt.UnixNano(),
			}}
		})

		Eventually(Object(machine)).Should(HaveField("Status.Conditions", ContainElement(MatchFields(IgnoreExtras, Fields{
			"Type":               Equal(computev1alpha1.MachineConditionType("Healthy")),
			"Status":             Equal(corev1.ConditionFalse),
			"Reason":             Equal("GuestPanic"),
			"Message":            Equal("guest reported a kernel panic"),
			"LastTransitionTime": HaveField("Time", BeTemporally("==", changedAt)),
		}))))
	})

	It("should not let provider conditions override the poollet's own conditions", func(ctx SpecContext) {
		machine := createRunningMachine(ctx)
		ready := func() computev1alpha1.MachineCondition {
			for _, cond := range machine.Status.Conditions {
				if cond.Type == "Ready" {
					return cond
				}
			}
			return computev1alpha1.MachineCondition{}
		}
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(machine), machine)).To(Succeed())
		readySince := metav1.NewTime(time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC))
		base := machine.DeepCopy()
		for i := range machine.Status.Conditions {
			if machine.Status.Conditions[i].Type == "Ready" {
				machine.Status.Conditions[i].LastTransitionTime = readySince
			}
		}
		Expect(k8sClient.Status().Patch(ctx, machine, client.MergeFrom(base))).To(Succeed())

		By("reporting a provider condition with the type of a poollet condition")
		setIRIStatus(srv, 2, func(status *iri.MachineStatus) {
			status.MachineConditions = []*iri.Conditions{
				{Type: "Ready", Status: string(corev1.ConditionFalse), Reason: "ProviderNotReady"},
				{Type: "Healthy", Status: string(corev1.ConditionTrue), Reason: "Healthy"},
			}
		})
		Eventually(Object(machine)).Should(HaveField("Status.Conditions", ContainElement(HaveField("Type", Equal(computev1alpha1.MachineConditionType("Healthy"))))))

		Consistently(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(machine), machine)).To(Succeed())
			g.Expect(ready()).To(MatchFields(IgnoreExtras, Fields{
				"Status":             Equal(corev1.ConditionTrue),
				"Reason":             Equal("Running"),
				"LastTransitionTime": HaveField("Time", BeTemporally("==", readySince.Time)),
			}))
		}).WithTimeout(3 * time.Second).Should(Succeed())
	})

	It("should ignore provider conditions with an invalid status", func(ctx SpecContext) {
		machine := createRunningMachine(ctx)

		By("reporting a provider condition with an invalid status")
		setIRIStatus(srv, 2, func(status *iri.MachineStatus) {
			status.MachineConditions = []*iri.Conditions{
				{Type: "Healthy", Status: "yes"},
				{Type: "Booted", Status: string(corev1.ConditionTrue)},
			}
		})

		Eventually(Object(machine)).Should(HaveField("Status.Conditions", ContainElement(HaveField("Type", Equal(computev1alpha1.MachineConditionType("Booted"))))))
		Expect(machine.Status.Conditions).NotTo(ContainElement(HaveField("Type", Equal(computev1alpha1.MachineConditionType("Healthy")))))
	})

	It("should remove provider conditions that are no longer reported", func(ctx SpecContext) {
		machine := createRunningMachine(ctx)

		By("adding a condition not owned by the provider")
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(machine), machine)).To(Succeed())
		base := machine.DeepCopy()
		machine.Status.Conditions = append(machine.Status.Conditions, computev1alpha1.MachineCondition{
			Type: "Foreign", Status: corev1.ConditionTrue, Reason: "Foreign",
		})
		Expect(k8sClient.Status().Patch(ctx, machine, client.MergeFrom(base))).To(Succeed())

		By("reporting two provider conditions")
		setIRIStatus(srv, 2, func(status *iri.MachineStatus) {
			status.MachineConditions = []*iri.Conditions{
				{Type: "Healthy", Status: string(corev1.ConditionTrue)},
				{Type: "Booted", Status: string(corev1.ConditionTrue)},
			}
		})
		Eventually(Object(machine)).Should(HaveField("ObjectMeta.Annotations",
			HaveKeyWithValue(machinepoolletv1alpha1.ProviderConditionTypesAnnotation, "Booted,Healthy")))

		By("no longer reporting one of them")
		setIRIStatus(srv, 3, func(status *iri.MachineStatus) {
			status.MachineConditions = []*iri.Conditions{
				{Type: "Booted", Status: string(corev1.ConditionTrue)},
			}
		})
		Eventually(Object(machine)).Should(HaveField("Status.Conditions", Not(ContainElement(HaveField("Type", Equal(computev1alpha1.MachineConditionType("Healthy")))))))
		Expect(machine.Status.Conditions).To(ContainElements(
			HaveField("Type", Equal(computev1alpha1.MachineConditionType("Booted"))),
			HaveField("Type", Equal(computev1alpha1.MachineConditionType("Foreign"))),
			HaveField("Type", Equal(computev1alpha1.MachineConditionType("Ready"))),
		))
	})
})

func setIRIStatus(srv *testingmachine.FakeRuntimeService, generation int64, mutate func(*iri.MachineStatus)) {
	GinkgoHelper()
	srv.Lock()
	defer srv.Unlock()
	id, iriMachine := GetSingleMapEntry(srv.Machines)
	iriMachine = &testingmachine.FakeMachine{Machine: proto.Clone(iriMachine.Machine).(*iri.Machine)}
	iriMachine.Metadata.Generation = generation
	iriMachine.Status.ObservedGeneration = generation
	mutate(iriMachine.Status)
	srv.Machines[id] = iriMachine
}
