package agentd

import (
	"io"
	"maps"
	"os"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/shellhub-io/shellhub/pkg/validator"
	log "github.com/sirupsen/logrus"
)

const (
	maxLabels          = 32
	maxLabelValueBytes = 256
	maxLabelsFileBytes = 64 * 1024
)

func readLabels(inline, path string) map[string]string {
	labels := map[string]string{}

	for entry := range strings.SplitSeq(inline, ",") {
		addLabel(labels, entry, envPrefix+"LABELS")
	}

	if path != "" {
		readLabelsFile(labels, path)
	}

	if len(labels) > maxLabels {
		keys := slices.Sorted(maps.Keys(labels))
		log.WithFields(log.Fields{"labels": len(labels), "max": maxLabels, "dropped": keys[maxLabels:]}).
			Warn("too many device labels, dropping the ones past the limit")

		for _, key := range keys[maxLabels:] {
			delete(labels, key)
		}
	}

	return labels
}

func readLabelsFile(labels map[string]string, path string) {
	file, err := os.Open(path) //nolint:gosec // the operator names this file in SHELLHUB_LABELS_FILE
	if err != nil {
		log.WithError(err).WithField("path", path).Warn("cannot read the device labels file")

		return
	}
	defer file.Close() //nolint:errcheck // a read-only file has nothing to flush on close

	content, err := io.ReadAll(io.LimitReader(file, maxLabelsFileBytes+1))
	if err != nil {
		log.WithError(err).WithField("path", path).Warn("cannot read the device labels file")

		return
	}

	if len(content) > maxLabelsFileBytes {
		log.WithFields(log.Fields{"path": path, "max_bytes": maxLabelsFileBytes}).Warn("ignoring the device labels file: it is too large")

		return
	}

	for line := range strings.Lines(string(content)) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		addLabel(labels, line, path)
	}
}

func addLabel(labels map[string]string, entry, source string) {
	entry = strings.TrimSpace(entry)
	if entry == "" {
		return
	}

	key, value, _ := strings.Cut(entry, "=")
	key, value = strings.TrimSpace(key), strings.TrimSpace(value)

	if !validator.IsTagName(key) || len(value) > maxLabelValueBytes || !utf8.ValidString(value) || strings.ContainsRune(value, 0) {
		log.WithFields(log.Fields{"source": source, "key": key}).
			Warn("dropping a device label: the key must be 1 to 64 letters, digits, '-', '_' or '.', and the value at most 256 bytes of UTF-8 text")

		return
	}

	labels[key] = value
}
