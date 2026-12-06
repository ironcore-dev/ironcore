// SPDX-FileCopyrightText: Contributors to the IronCore project
// SPDX-License-Identifier: Apache-2.0

package v1alpha1

import (
	"google.golang.org/protobuf/proto"
)

type Object interface {
	proto.Message
	GetMetadata() *ObjectMetadata
	Reset()
	String() string
	ProtoMessage()
}
