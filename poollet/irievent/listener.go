// SPDX-FileCopyrightText: Contributors to the IronCore project
// SPDX-License-Identifier: Apache-2.0

package irievent

type Listener interface {
	Enqueue()
}

type EnqueueFunc struct {
	EnqueueFunc func()
}

func (n EnqueueFunc) Enqueue() {
	if n.EnqueueFunc != nil {
		n.EnqueueFunc()
	}
}

type ListenerRegistration interface{}
