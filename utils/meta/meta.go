// SPDX-FileCopyrightText: Contributors to the IronCore project
// SPDX-License-Identifier: Apache-2.0

package meta

import (
	"github.com/ironcore-dev/ironcore/utils/generic"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

func MakeControllerRef(gvk schema.GroupVersionKind, obj metav1.Object) metav1.OwnerReference {
	return metav1.OwnerReference{
		APIVersion: gvk.GroupVersion().String(),
		Kind:       gvk.Kind,
		Name:       obj.GetName(),
		UID:        obj.GetUID(),
		Controller: generic.Pointer(true),
	}
}
