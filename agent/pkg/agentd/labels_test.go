package agentd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReadLabels(t *testing.T) {
	t.Parallel()

	writeFile := func(t *testing.T, content string) string {
		t.Helper()

		path := filepath.Join(t.TempDir(), "labels")
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))

		return path
	}

	cases := []struct {
		description string
		inline      string
		file        string
		expected    map[string]string
	}{
		{
			description: "reads nothing when neither source is set",
			expected:    map[string]string{},
		},
		{
			description: "reads comma-separated pairs, trimming spaces",
			inline:      " site=lisbon , serial = ABC123 ,,",
			expected:    map[string]string{"site": "lisbon", "serial": "ABC123"},
		},
		{
			description: "reads a key without a value as an empty value",
			inline:      "spare",
			expected:    map[string]string{"spare": ""},
		},
		{
			description: "keeps an = inside the value",
			inline:      "query=a=b",
			expected:    map[string]string{"query": "a=b"},
		},
		{
			description: "lets the file override the inline pairs, skipping blanks and comments",
			inline:      "site=lisbon,rack=1",
			file:        "# written at boot\n\nsite=porto\r\nserial=XYZ\n",
			expected:    map[string]string{"site": "porto", "rack": "1", "serial": "XYZ"},
		},
		{
			description: "drops a key that is not a tag name",
			inline:      "bad key=1,shellhub.io/os=x,ok=1",
			expected:    map[string]string{"ok": "1"},
		},
		{
			description: "drops a value longer than 256 characters, counting a multi-byte one as one",
			inline:      "long=" + strings.Repeat("a", 257) + ",short=" + strings.Repeat("界", 256),
			expected:    map[string]string{"short": strings.Repeat("界", 256)},
		},
		{
			description: "drops a value with a NUL byte or invalid UTF-8",
			inline:      "nul=a\x00b,utf=\xff,ok=ç",
			expected:    map[string]string{"ok": "ç"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			t.Parallel()

			path := ""
			if tc.file != "" {
				path = writeFile(t, tc.file)
			}

			assert.Equal(t, tc.expected, readLabels(tc.inline, path))
		})
	}

	t.Run("keeps the first 32 keys in sorted order", func(t *testing.T) {
		t.Parallel()

		pairs := make([]string, 40)
		for i := range pairs {
			pairs[i] = fmt.Sprintf("k%02d=v", i)
		}

		labels := readLabels(strings.Join(pairs, ","), "")
		assert.Len(t, labels, 32)
		assert.Contains(t, labels, "k31")
		assert.NotContains(t, labels, "k32")
	})

	t.Run("ignores a file it cannot read", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, map[string]string{"site": "lisbon"}, readLabels("site=lisbon", filepath.Join(t.TempDir(), "missing")))
	})

	t.Run("ignores a file larger than 64 KiB", func(t *testing.T) {
		t.Parallel()

		path := writeFile(t, "site=porto\n"+strings.Repeat("#", maxLabelsFileBytes))
		assert.Equal(t, map[string]string{"site": "lisbon"}, readLabels("site=lisbon", path))
	})
}
