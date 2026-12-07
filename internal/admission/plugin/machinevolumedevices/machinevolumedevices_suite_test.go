// SPDX-FileCopyrightText: Contributors to the IronCore project
// SPDX-License-Identifier: Apache-2.0

package machinevolumedevices_test

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestMachinevolumedevices(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Machinevolumedevices Suite")
}
