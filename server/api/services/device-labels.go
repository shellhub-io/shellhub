package services

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"maps"
	"slices"
	"strings"

	"github.com/shellhub-io/shellhub/pkg/models"
)

func reportedLabels(labels map[string]string) map[string]string {
	if labels == nil {
		return map[string]string{}
	}

	return labels
}

func deviceLabels(device *models.Device) map[string]string {
	labels := map[string]string{}
	for _, tag := range device.Tags {
		if !models.IsDeviceLabelTag(tag.Name) {
			continue
		}

		value := ""
		if tag.Value != nil {
			value = *tag.Value
		}

		labels[strings.TrimPrefix(tag.Name, models.DeviceLabelPrefix)] = value
	}

	return labels
}

func labelsDigest(labels map[string]string) string {
	if len(labels) == 0 {
		return ""
	}

	digest := sha256.New()
	for _, key := range slices.Sorted(maps.Keys(labels)) {
		for _, part := range []string{key, labels[key]} {
			digest.Write(binary.BigEndian.AppendUint32(nil, uint32(len(part)))) //nolint:gosec // a request bounds keys to 64 bytes and values to 256 characters, at most 1 KiB
			digest.Write([]byte(part))
		}
	}

	return hex.EncodeToString(digest.Sum(nil))
}
