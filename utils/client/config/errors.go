// SPDX-FileCopyrightText: Contributors to the IronCore project
// SPDX-License-Identifier: Apache-2.0

package config

import "errors"

var ErrConfigNotFound = errors.New("config not found")

func IgnoreErrConfigNotFound(err error) error {
	if errors.Is(err, ErrConfigNotFound) {
		return nil
	}
	return err
}
