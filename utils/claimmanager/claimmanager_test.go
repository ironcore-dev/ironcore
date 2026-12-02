// SPDX-FileCopyrightText: SAP SE or an SAP affiliate company and IronCore contributors
// SPDX-License-Identifier: Apache-2.0

package claimmanager_test

import (
	"context"
	"errors"

	computev1alpha1 "github.com/ironcore-dev/ironcore/api/compute/v1alpha1"
	"github.com/ironcore-dev/ironcore/utils/claimmanager"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/utils/lru"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
)

var _ = Describe("ClaimerExists", func() {
	var (
		scheme       *runtime.Scheme
		machine      *computev1alpha1.Machine
		machineGVK   = computev1alpha1.SchemeGroupVersion.WithKind("Machine")
		absenceCache *lru.Cache
	)

	BeforeEach(func() {
		scheme = runtime.NewScheme()
		Expect(computev1alpha1.AddToScheme(scheme)).To(Succeed())
		machine = &computev1alpha1.Machine{
			ObjectMeta: metav1.ObjectMeta{Namespace: "ns", Name: "machine-a", UID: "uid-live"},
		}
		absenceCache = lru.New(10)
	})

	DescribeTable("should compare the claimer by name and UID",
		func(ctx SpecContext, name string, uid types.UID, expectExists bool, expectCached []types.UID) {
			c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(machine).Build()

			exists, err := claimmanager.ClaimerExists(ctx, c, absenceCache, machineGVK, client.ObjectKey{Namespace: "ns", Name: name}, uid)
			Expect(err).NotTo(HaveOccurred())
			Expect(exists).To(Equal(expectExists))

			_, liveCached := absenceCache.Get(machine.UID)
			Expect(liveCached).To(BeFalse(), "the live claimer UID must never be cached as absent")
			Expect(absenceCache.Len()).To(Equal(len(expectCached)))
			for _, cachedUID := range expectCached {
				_, ok := absenceCache.Get(cachedUID)
				Expect(ok).To(BeTrue(), "expected %s to be cached as absent", cachedUID)
			}
		},
		Entry("same name, same UID", "machine-a", types.UID("uid-live"), true, nil),
		Entry("same name, different UID", "machine-a", types.UID("uid-stale"), false, []types.UID{"uid-stale"}),
		Entry("claimer missing", "machine-b", types.UID("uid-other"), false, []types.UID{"uid-other"}),
		Entry("same name, empty UID", "machine-a", types.UID(""), false, nil),
	)

	It("should return an error if getting the claimer fails", func(ctx SpecContext) {
		getErr := errors.New("get failed")
		c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(machine).WithInterceptorFuncs(interceptor.Funcs{
			Get: func(context.Context, client.WithWatch, client.ObjectKey, client.Object, ...client.GetOption) error {
				return getErr
			},
		}).Build()

		_, err := claimmanager.ClaimerExists(ctx, c, absenceCache, machineGVK, client.ObjectKeyFromObject(machine), machine.UID)
		Expect(err).To(MatchError(getErr))
		Expect(absenceCache.Len()).To(BeZero())
	})
})
