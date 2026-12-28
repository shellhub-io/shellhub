package main

import (
	"archive/tar"
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReadAllowlist(t *testing.T) {
	cases := []struct {
		description string
		content     string
		expected    map[string]string
		wantErr     bool
	}{
		{
			description: "reads path, symbol and reason",
			content:     "pkg/a.go KindInvalid zero value\n\npkg/b.go Backend mocked\n",
			expected: map[string]string{
				"shellhub/pkg/a.go KindInvalid": "shellhub/.deadcode-allow:1",
				"shellhub/pkg/b.go Backend":     "shellhub/.deadcode-allow:3",
			},
		},
		{
			description: "rejects an entry without a reason",
			content:     "pkg/a.go KindInvalid\n",
			wantErr:     true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			root := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(root, allowlistName), []byte(tc.content), 0o600))

			allowed := map[string]string{}
			err := readAllowlist(repository{name: "shellhub", root: root}, allowed)

			if tc.wantErr {
				require.Error(t, err)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tc.expected, allowed)
		})
	}
}

func TestParseFlags(t *testing.T) {
	cases := []struct {
		description      string
		args             []string
		wantRequireCloud bool
	}{
		{
			description:      "a missing cloud checkout fails unless the caller opts out",
			args:             nil,
			wantRequireCloud: true,
		},
		{
			description:      "-require-cloud=false opts out",
			args:             []string{"-require-cloud=false"},
			wantRequireCloud: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			opts, err := parseFlags(tc.args)
			require.NoError(t, err)
			assert.Equal(t, tc.wantRequireCloud, opts.requireCloud)
		})
	}
}

func TestRunFailsWithoutCloud(t *testing.T) {
	workspace := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(workspace, "shellhub"), 0o750))

	err := run(t.Context(), options{workspace: workspace, requireCloud: true, tagSets: []string{"enterprise"}})
	require.ErrorContains(t, err, "cloud checkout not found")
}

func TestReport(t *testing.T) {
	dead := finding{repo: "shellhub", path: "pkg/a.go", line: 3, symbol: "Unused", kind: "var"}
	analyzed := []coverage{
		{tags: "enterprise,docker", packages: map[string]int{"shellhub": 412, "cloud": 87}},
		{tags: "enterprise,native", packages: map[string]int{"shellhub": 410, "cloud": 87}},
	}
	counted := "analyzed 2 tag sets: enterprise,docker 412 shellhub and 87 cloud packages; " +
		"enterprise,native 410 shellhub and 87 cloud packages"

	cases := []struct {
		description string
		dead        map[string]finding
		allowed     map[string]string
		wantErr     bool
		wantLines   []string
	}{
		{
			description: "passes with nothing dead",
			dead:        map[string]finding{},
			allowed:     map[string]string{},
			wantLines:   []string{"no dead code; " + counted},
		},
		{
			description: "passes when every dead symbol is allowed",
			dead:        map[string]finding{dead.key(): dead},
			allowed:     map[string]string{dead.key(): "shellhub/.deadcode-allow:1"},
			wantLines:   []string{"no dead code; " + counted},
		},
		{
			description: "fails on a dead symbol nobody allowed, naming where it is",
			dead:        map[string]finding{dead.key(): dead},
			allowed:     map[string]string{},
			wantErr:     true,
			wantLines:   []string{"shellhub/pkg/a.go:3: unused var Unused", counted},
		},
		{
			description: "fails on an allowlist entry that is no longer dead, naming the entry",
			dead:        map[string]finding{},
			allowed:     map[string]string{dead.key(): "shellhub/.deadcode-allow:1"},
			wantErr:     true,
			wantLines:   []string{"shellhub/.deadcode-allow:1: shellhub/pkg/a.go Unused is used now, or gone; drop the entry"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			var out strings.Builder
			found := findProblems(tc.dead, tc.allowed)
			found.analyzed = analyzed
			err := report(&out, found, 0)

			if tc.wantErr {
				require.ErrorIs(t, err, errDeadCode)
			} else {
				require.NoError(t, err)
			}

			for _, line := range tc.wantLines {
				assert.Contains(t, strings.Split(out.String(), "\n"), line)
			}
		})
	}
}

func TestReportRefusesAnEmptyAnalysis(t *testing.T) {
	cases := []struct {
		description string
		analyzed    []coverage
		wantErr     string
	}{
		{
			description: "no tag set",
			analyzed:    nil,
			wantErr:     "no package was analyzed",
		},
		{
			description: "a tag set that loaded no cloud package",
			analyzed: []coverage{
				{tags: "enterprise,docker", packages: map[string]int{"shellhub": 155, "cloud": 73}},
				{tags: "enterprise,native", packages: map[string]int{"shellhub": 155, "cloud": 0}},
			},
			wantErr: `tags "enterprise,native" analyzed no cloud package`,
		},
		{
			description: "a tag set that does not name shellhub",
			analyzed:    []coverage{{tags: "enterprise,docker", packages: map[string]int{"cloud": 73}}},
			wantErr:     `tags "enterprise,docker" analyzed no shellhub package`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			found := findProblems(map[string]finding{}, map[string]string{})
			found.analyzed = tc.analyzed

			var out strings.Builder
			err := report(&out, found, 0)

			require.ErrorIs(t, err, errNothingAnalyzed)
			require.ErrorContains(t, err, tc.wantErr)
			assert.NotContains(t, out.String(), "no dead code")
		})
	}
}

func TestSince(t *testing.T) {
	pending := finding{repo: "shellhub", path: "pkg/a.go", line: 3, symbol: "Pending", kind: "func"}
	moved := finding{repo: "shellhub", path: "pkg/a.go", line: 9, symbol: "Pending", kind: "func"}
	orphaned := finding{repo: "cloud", path: "pkg/b.go", line: 7, symbol: "Orphaned", kind: "func"}

	analyzed := []coverage{{tags: "enterprise", packages: map[string]int{"shellhub": 1, "cloud": 1}}}
	base := problems{
		dead:  map[string]finding{pending.key(): pending},
		stale: map[string]string{"shellhub/pkg/c.go Adopted": "shellhub/.deadcode-allow:1"},
	}
	head := problems{
		analyzed: analyzed,
		dead:     map[string]finding{moved.key(): moved, orphaned.key(): orphaned},
		stale: map[string]string{
			"shellhub/pkg/c.go Adopted": "shellhub/.deadcode-allow:1",
			"cloud/pkg/d.go Revived":    "cloud/.deadcode-allow:2",
		},
	}

	introduced := head.since(base)

	assert.Equal(t, map[string]finding{orphaned.key(): orphaned}, introduced.dead, "a symbol dead at the base stays unreported after moving lines")
	assert.Equal(t, map[string]string{"cloud/pkg/d.go Revived": "cloud/.deadcode-allow:2"}, introduced.stale)
	assert.Equal(t, analyzed, introduced.analyzed, "the change is measured on what HEAD analyzed")

	var out strings.Builder
	require.ErrorIs(t, report(&out, introduced, head.count()-introduced.count()), errDeadCode)
	assert.Contains(t, strings.Split(out.String(), "\n"), "2 already at the base, not reported here")
}

func gitIn(t *testing.T, root string) func(args ...string) string {
	t.Helper()

	return func(args ...string) string {
		t.Helper()

		cmd := exec.CommandContext(t.Context(), "git", append([]string{"-C", root, "-c", "user.name=test", "-c", "user.email=test@example.com"}, args...)...) //nolint:gosec // git on the test's own temporary repository

		var stderr bytes.Buffer
		cmd.Stderr = &stderr

		out, err := cmd.Output()
		require.NoError(t, err, stderr.String())

		return strings.TrimSpace(string(out))
	}
}

func TestExportMergeBase(t *testing.T) {
	root := t.TempDir()
	git := gitIn(t, root)
	write := func(name, content string) {
		t.Helper()

		require.NoError(t, os.MkdirAll(filepath.Join(root, filepath.Dir(name)), 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(root, name), []byte(content), 0o600))
	}

	git("init", "-q", "-b", "trunk")
	write("a.go", "at base")
	write("pkg/b.go", "at base")
	require.NoError(t, os.Symlink("pkg/b.go", filepath.Join(root, "link.go")))
	git("add", ".")
	git("commit", "-q", "-m", "base")
	git("checkout", "-q", "-b", "change")
	write("a.go", "changed")
	write("c.go", "added by the change")
	git("add", ".")
	git("commit", "-q", "-m", "change")
	git("checkout", "-q", "trunk")
	write("d.go", "landed on trunk after the change branched")
	git("add", ".")
	git("commit", "-q", "-m", "later")
	git("checkout", "-q", "change")

	dest := filepath.Join(t.TempDir(), "shellhub")
	require.NoError(t, exportMergeBase(context.Background(), root, "trunk", dest))

	content, err := os.ReadFile(filepath.Join(dest, "a.go")) //nolint:gosec // reads back what the test just exported
	require.NoError(t, err)
	assert.Equal(t, "at base", string(content))
	assert.FileExists(t, filepath.Join(dest, "pkg", "b.go"))
	assert.NoFileExists(t, filepath.Join(dest, "c.go"), "the change's own files are not in its base")
	assert.NoFileExists(t, filepath.Join(dest, "d.go"), "the base is the merge base, not the ref's tip")

	link, err := os.Readlink(filepath.Join(dest, "link.go"))
	require.NoError(t, err)
	assert.Equal(t, "pkg/b.go", link)
}

func TestExportMergeBaseFailures(t *testing.T) {
	root := t.TempDir()
	git := gitIn(t, root)

	git("init", "-q", "-b", "trunk")
	require.NoError(t, os.WriteFile(filepath.Join(root, "a"), bytes.Repeat([]byte("a"), 1<<20), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, "b"), []byte("b"), 0o600))
	git("add", ".")
	git("commit", "-q", "-m", "base")

	t.Run("invalid destination", func(t *testing.T) {
		blocker := filepath.Join(t.TempDir(), "file")
		require.NoError(t, os.WriteFile(blocker, nil, 0o600))

		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()

		require.ErrorIs(t, exportMergeBase(ctx, root, "trunk", filepath.Join(blocker, "dest")), syscall.ENOTDIR)
		require.NoError(t, ctx.Err(), "the export returned only because the deadline killed git")
	})

	t.Run("git fails midway", func(t *testing.T) {
		blob := git("rev-parse", "HEAD:b")
		require.NoError(t, os.Remove(filepath.Join(root, ".git", "objects", blob[:2], blob[2:])))

		err := exportMergeBase(t.Context(), root, "trunk", filepath.Join(t.TempDir(), "dest"))

		require.ErrorIs(t, err, io.ErrUnexpectedEOF)

		var exit *exec.ExitError
		require.ErrorAs(t, err, &exit, "git's own failure is reported next to the truncated archive")
		require.ErrorContains(t, err, "git archive")
	})
}

func TestUntarReadsToTheEnd(t *testing.T) {
	var stream bytes.Buffer
	archive := tar.NewWriter(&stream)
	require.NoError(t, archive.WriteHeader(&tar.Header{Name: "a.go", Typeflag: tar.TypeReg, Mode: 0o600, Size: 7}))
	_, err := archive.Write([]byte("content"))
	require.NoError(t, err)
	require.NoError(t, archive.Close())
	stream.Write(make([]byte, 8<<10))

	blocker := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(blocker, nil, 0o600))

	cases := []struct {
		description string
		dest        string
		want        error
	}{
		{description: "extracted archive", dest: filepath.Join(t.TempDir(), "dest")},
		{description: "invalid destination", dest: filepath.Join(blocker, "dest"), want: syscall.ENOTDIR},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			reader := bytes.NewReader(stream.Bytes())

			require.ErrorIs(t, untar(reader, tc.dest), tc.want)
			assert.Zero(t, reader.Len(), "bytes left unread block the process writing the archive")
		})
	}
}

func TestDeadUnderEvery(t *testing.T) {
	both := finding{repo: "shellhub", path: "a.go", symbol: "Both"}
	dockerOnly := finding{repo: "shellhub", path: "b.go", symbol: "DockerOnly"}

	collected := map[string]map[string]finding{
		"docker": {both.key(): both, dockerOnly.key(): dockerOnly},
		"native": {both.key(): both},
	}

	dead, err := deadUnderEvery([]string{"docker", "native"}, func(tags string) (map[string]finding, error) {
		return collected[tags], nil
	})

	require.NoError(t, err)
	assert.Equal(t, map[string]finding{both.key(): both}, dead)
}

func TestMainCheckout(t *testing.T) {
	cases := []struct {
		description string
		dotGit      func(t *testing.T, root string)
		expected    func(root string) string
	}{
		{
			description: "returns a main checkout itself",
			dotGit: func(t *testing.T, root string) {
				t.Helper()
				require.NoError(t, os.Mkdir(filepath.Join(root, ".git"), 0o700))
			},
			expected: func(root string) string { return root },
		},
		{
			description: "follows a linked worktree to its main checkout",
			dotGit: func(t *testing.T, root string) {
				t.Helper()
				require.NoError(t, os.WriteFile(filepath.Join(root, ".git"), []byte("gitdir: /src/shellhub/.git/worktrees/x\n"), 0o600))
			},
			expected: func(string) string { return "/src/shellhub" },
		},
		{
			description: "resolves a relative gitdir against the worktree",
			dotGit: func(t *testing.T, root string) {
				t.Helper()
				require.NoError(t, os.WriteFile(filepath.Join(root, ".git"), []byte("gitdir: ../main/.git/worktrees/x\n"), 0o600))
			},
			expected: func(root string) string { return filepath.Join(filepath.Dir(root), "main") },
		},
		{
			description: "returns a submodule checkout itself",
			dotGit: func(t *testing.T, root string) {
				t.Helper()
				require.NoError(t, os.WriteFile(filepath.Join(root, ".git"), []byte("gitdir: ../.git/modules/shellhub\n"), 0o600))
			},
			expected: func(root string) string { return root },
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "checkout")
			require.NoError(t, os.Mkdir(root, 0o700))
			tc.dotGit(t, root)

			assert.Equal(t, tc.expected(root), mainCheckout(root))
		})
	}
}

func TestUnusedDeclarations(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"go.mod": "module github.com/shellhub-io/fixture\n\ngo 1.22\n",
		"status/status.go": `package status

type Status string

const (
	Active   Status = "active"
	Canceled Status = "canceled"
)

func Parse(s string) Status { return Status(s) }
`,
		"status/status_test.go": `package status_test

import (
	"testing"

	"github.com/shellhub-io/fixture/status"
)

func TestParse(t *testing.T) { _ = status.Parse("active") }
`,
		"phase/phase.go": `package phase

type Phase string

const (
	PhaseOpen Phase = "open"
	PhaseVoid Phase = "void"
)

func IsOpen(s string) bool { return s == string(PhaseOpen) }
`,
		"kind/kind.go": `package kind

type Kind int

const (
	KindA Kind = iota
	KindB
)
`,
		"backend/backend.go": `package backend

type Backend interface{ Call() }

type Orphan interface{ Run() }
`,
		"backend/mocks/mock_backend.go": `package mocks

type MockBackend struct{}

func (MockBackend) Call() {}
`,
	}
	for name, content := range files {
		require.NoError(t, os.MkdirAll(filepath.Join(root, filepath.Dir(name)), 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(root, name), []byte(content), 0o600))
	}

	found, counted, err := unusedDeclarations(t.Context(), root, []repository{{name: "shellhub", root: root}}, "off", "")
	require.NoError(t, err)
	assert.Equal(t, map[string]int{"shellhub": 5}, counted, "each package counts once, its test variants and external test package included")

	var symbols []string
	for _, f := range found {
		symbols = append(symbols, f.path+" "+f.symbol)
	}

	assert.ElementsMatch(t, []string{
		"kind/kind.go KindA",
		"kind/kind.go KindB",
		"backend/backend.go Orphan",
	}, symbols, "an enum member is live while its type or a sibling is used, and a mocked interface is live")
}

func TestUnusedDeclarationsRefusesARepositoryWithNoPackages(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"go.mod": "module github.com/shellhub-io/fixture\n\ngo 1.22\n",
		"a/a.go": "package a\n\nfunc A() {}\n",
	}
	for name, content := range files {
		require.NoError(t, os.MkdirAll(filepath.Join(root, filepath.Dir(name)), 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(root, name), []byte(content), 0o600))
	}

	repos := []repository{{name: "shellhub", root: root}, {name: "cloud", root: t.TempDir()}}
	_, _, err := unusedDeclarations(t.Context(), root, repos, "off", "")
	require.ErrorContains(t, err, "cloud: no package loaded")
}

func gitRepository(t *testing.T) (string, func(args ...string) string) {
	t.Helper()

	root := t.TempDir()
	git := gitIn(t, root)

	git("init", "-q")

	return root, git
}

func TestTrackedModulesAreEveryGoModGitTracks(t *testing.T) {
	root, git := gitRepository(t)
	write := func(name string) {
		t.Helper()

		require.NoError(t, os.MkdirAll(filepath.Join(root, filepath.Dir(name)), 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(root, name), []byte("module x\n"), 0o600))
	}

	write("go.mod")
	write("client/go.mod")
	write("server/go.mod")
	write("tools/xgo.mod")
	write("scratch/go.mod")
	git("add", "go.mod", "client/go.mod", "server/go.mod", "tools/xgo.mod")

	repo, err := trackedModules(t.Context(), "shellhub", root)
	require.NoError(t, err)
	assert.Equal(t, []string{".", "client", "server"}, repo.modules, "an untracked module and a file merely ending in go.mod are not modules")
}

func TestTrackedModulesRefusesACheckoutWithNoModule(t *testing.T) {
	root, _ := gitRepository(t)

	_, err := trackedModules(t.Context(), "shellhub", root)
	require.ErrorContains(t, err, "git tracks no go.mod")
}

func TestExportedModulesAreTheBasesOwn(t *testing.T) {
	base := t.TempDir()
	for _, name := range []string{"go.mod", "client/go.mod", "server/go.mod", "server/main.go"} {
		require.NoError(t, os.MkdirAll(filepath.Join(base, filepath.Dir(name)), 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(base, name), []byte("module x\n"), 0o600))
	}

	repo, err := exportedModules("shellhub", base)
	require.NoError(t, err)
	assert.Equal(t, []string{".", "client", "server"}, repo.modules, "a module the change deletes is still analysed at the base, so the dead code its deletion leaves is reported")
}

func TestExportedModulesRefusesAnExportWithNoModule(t *testing.T) {
	_, err := exportedModules("shellhub", t.TempDir())
	require.ErrorContains(t, err, "the export holds no go.mod")
}
