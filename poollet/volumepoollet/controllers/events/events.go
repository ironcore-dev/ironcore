// SPDX-FileCopyrightText: Contributors to the IronCore project
// SPDX-License-Identifier: Apache-2.0

package events

// Event reasons.
const (
	VolumeClassNotReady            = "VolumeClassNotReady"
	VolumeEncryptionSecretNotReady = "VolumeEncryptionSecretNotReady"
	VolumeSnapshotNotFound         = "VolumeSnapshotNotFound"
	VolumeSnapshotNotReady         = "VolumeSnapshotNotReady"
	SourceVolumeNotFound           = "SourceVolumeNotFound"
	SourceVolumeNotAvailable       = "SourceVolumeNotAvailable"
)

// Event actions.
const (
	ResolvingVolumeClass            = "ResolvingVolumeClass"
	ResolvingVolumeSnapshot         = "ResolvingVolumeSnapshot"
	ResolvingVolumeEncryptionSecret = "ResolvingVolumeEncryptionSecret"
	ResolvingSourceVolume           = "ResolvingSourceVolume"
	PreparingVolumeEncryption       = "PreparingVolumeEncryption"
)
