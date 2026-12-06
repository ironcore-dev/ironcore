// SPDX-FileCopyrightText: Contributors to the IronCore project
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"

	"github.com/ironcore-dev/ironcore/poollet/machinepoollet/cmd/machinepoollet/app"
	ctrl "sigs.k8s.io/controller-runtime"
)

func main() {
	ctx := ctrl.SetupSignalHandler()
	setupLog := ctrl.Log.WithName("setup")

	if err := app.Command().ExecuteContext(ctx); err != nil {
		setupLog.Error(err, "Error running machinepoollet")
		os.Exit(1)
	}
}
