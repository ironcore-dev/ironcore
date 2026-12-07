// SPDX-FileCopyrightText: Contributors to the IronCore project
// SPDX-License-Identifier: Apache-2.0

package debug

import ctrl "sigs.k8s.io/controller-runtime"

var (
	log = ctrl.Log.WithName("debug")

	handlerLog = log.WithName("handler")

	predicateLog = log.WithName("predicate")
)
