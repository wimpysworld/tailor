package alter_test

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/wimpysworld/tailor/internal/alter"
	"github.com/wimpysworld/tailor/internal/config"
	"github.com/wimpysworld/tailor/internal/model"
	"github.com/wimpysworld/tailor/internal/output"
	"github.com/wimpysworld/tailor/internal/swatch"
)

func newConfig(entries ...config.SwatchEntry) *config.Config {
	return &config.Config{Swatches: entries}
}

func entry(path string, mode swatch.AlterationMode) config.SwatchEntry {
	return config.SwatchEntry{Path: path, Alteration: mode}
}

func mustContent(t *testing.T, source string) []byte {
	t.Helper()
	data, err := swatch.Content(source)
	if err != nil {
		t.Fatalf("swatch.Content(%q): %v", source, err)
	}
	return data
}

func writeOnDisk(t *testing.T, dir, rel string, data []byte) {
	t.Helper()
	path := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func symlinkOrSkip(t *testing.T, oldname, newname string) {
	t.Helper()
	if err := os.Symlink(oldname, newname); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
}

func TestFirstFitSkipWhenExists(t *testing.T) {
	dir := t.TempDir()
	writeOnDisk(t, dir, ".gitignore", []byte("existing"))

	cfg := newConfig(entry(".gitignore", swatch.FirstFit))
	results, err := alter.ProcessOrdinarySwatchesForTest(cfg, dir, alter.DryRun, &alter.TokenContext{})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 {
		t.Fatalf("got %d results, want 1", len(results))
	}
	if results[0].Category != alter.NoChange || results[0].Reason != alter.SkipManagedRootExists {
		t.Errorf("result = %+v, want preserved ignore root", results[0])
	}
}

func TestFirstFitCopyWhenAbsent(t *testing.T) {
	dir := t.TempDir()

	cfg := newConfig(entry(".gitignore", swatch.FirstFit))
	results, err := alter.ProcessOrdinarySwatchesForTest(cfg, dir, alter.DryRun, &alter.TokenContext{})
	if err != nil {
		t.Fatal(err)
	}
	if results[0].Category != alter.WouldCopy {
		t.Errorf("category = %q, want %q", results[0].Category, alter.WouldCopy)
	}
	// Dry-run reports the copy without creating the file.
	if _, err := os.Stat(filepath.Join(dir, ".gitignore")); err == nil {
		t.Error("dry run wrote file to disk")
	}
}

func TestFirstFitApplyWritesFile(t *testing.T) {
	dir := t.TempDir()

	cfg := newConfig(entry(".gitignore", swatch.FirstFit))
	results, err := alter.ProcessOrdinarySwatchesForTest(cfg, dir, alter.Apply, &alter.TokenContext{})
	if err != nil {
		t.Fatal(err)
	}
	if results[0].Category != alter.WouldCopy {
		t.Errorf("category = %q, want %q", results[0].Category, alter.WouldCopy)
	}
	// Apply writes the missing file.
	data, err := os.ReadFile(filepath.Join(dir, ".gitignore"))
	if err != nil {
		t.Fatalf("file not written: %v", err)
	}
	want := mustContent(t, ".gitignore")
	if string(data) != string(want) {
		t.Error("written content does not match embedded swatch")
	}
}

func TestFirstFitRejectsDirectoryDestination(t *testing.T) {
	tests := []struct {
		name string
		mode alter.ApplyMode
	}{
		{name: "dry-run", mode: alter.DryRun},
		{name: "apply", mode: alter.Apply},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, ".gitignore")
			if err := os.Mkdir(path, 0o755); err != nil {
				t.Fatal(err)
			}

			cfg := newConfig(entry(".gitignore", swatch.FirstFit))
			_, err := alter.ProcessOrdinarySwatchesForTest(cfg, dir, test.mode, &alter.TokenContext{})
			if err == nil {
				t.Fatal("ProcessOrdinarySwatchesForTest() error = nil, want directory error")
			}
			if !strings.Contains(err.Error(), `swatch destination ".gitignore" is a directory`) {
				t.Errorf("error = %q, want directory error", err)
			}
			info, statErr := os.Stat(path)
			if statErr != nil {
				t.Fatal(statErr)
			}
			if !info.IsDir() {
				t.Error("destination is not a directory")
			}
		})
	}
}

func TestAlwaysNoChangeWhenSHA256Matches(t *testing.T) {
	dir := t.TempDir()
	content := mustContent(t, "CODE_OF_CONDUCT.md")
	writeOnDisk(t, dir, "CODE_OF_CONDUCT.md", content)

	cfg := newConfig(entry("CODE_OF_CONDUCT.md", swatch.Always))
	results, err := alter.ProcessOrdinarySwatchesForTest(cfg, dir, alter.DryRun, &alter.TokenContext{})
	if err != nil {
		t.Fatal(err)
	}
	if results[0].Category != alter.NoChange {
		t.Errorf("category = %q, want %q", results[0].Category, alter.NoChange)
	}
}

func TestAlwaysWouldOverwriteWhenSHA256Differs(t *testing.T) {
	dir := t.TempDir()
	writeOnDisk(t, dir, "CODE_OF_CONDUCT.md", []byte("old content"))

	cfg := newConfig(entry("CODE_OF_CONDUCT.md", swatch.Always))
	results, err := alter.ProcessOrdinarySwatchesForTest(cfg, dir, alter.DryRun, &alter.TokenContext{})
	if err != nil {
		t.Fatal(err)
	}
	if results[0].Category != alter.WouldOverwrite {
		t.Errorf("category = %q, want %q", results[0].Category, alter.WouldOverwrite)
	}
}

func TestAlwaysRejectsDirectoryDestination(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "CODE_OF_CONDUCT.md"), 0o755); err != nil {
		t.Fatal(err)
	}

	cfg := newConfig(entry("CODE_OF_CONDUCT.md", swatch.Always))
	_, err := alter.ProcessOrdinarySwatchesForTest(cfg, dir, alter.DryRun, &alter.TokenContext{})
	if err == nil {
		t.Fatal("ProcessOrdinarySwatchesForTest() error = nil, want directory error")
	}
	if !strings.Contains(err.Error(), `swatch destination "CODE_OF_CONDUCT.md" is a directory`) {
		t.Errorf("error = %q, want directory error", err)
	}
}

func TestSwatchRejectsNonRegularDestination(t *testing.T) {
	tests := []struct {
		name       string
		alteration swatch.AlterationMode
		mode       alter.ApplyMode
	}{
		{name: "always/dry-run", alteration: swatch.Always, mode: alter.DryRun},
		{name: "always/apply", alteration: swatch.Always, mode: alter.Apply},
		{name: "first-fit/dry-run", alteration: swatch.FirstFit, mode: alter.DryRun},
		{name: "first-fit/apply", alteration: swatch.FirstFit, mode: alter.Apply},
		{name: "recut", alteration: swatch.FirstFit, mode: alter.Recut},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, ".gitignore")
			testMkfifo(t, path)

			cfg := newConfig(entry(".gitignore", test.alteration))
			_, err := alter.ProcessOrdinarySwatchesForTest(cfg, dir, test.mode, &alter.TokenContext{})
			if err == nil || !strings.Contains(err.Error(), `swatch destination ".gitignore" is not a regular file`) {
				t.Fatalf("error = %v, want non-regular destination error", err)
			}

			info, statErr := os.Lstat(path)
			if statErr != nil {
				t.Fatal(statErr)
			}
			if info.Mode()&os.ModeNamedPipe == 0 {
				t.Errorf("destination mode = %v, want named pipe", info.Mode())
			}
		})
	}
}

func TestAlwaysSubstitutedSourceNoChangeWhenHashMatches(t *testing.T) {
	dir := t.TempDir()
	// Identical resolved content exercises the substituted-source hash comparison.
	content := mustContent(t, "SECURITY.md")
	writeOnDisk(t, dir, "SECURITY.md", content)

	cfg := newConfig(entry("SECURITY.md", swatch.Always))
	results, err := alter.ProcessOrdinarySwatchesForTest(cfg, dir, alter.DryRun, &alter.TokenContext{})
	if err != nil {
		t.Fatal(err)
	}
	if results[0].Category != alter.NoChange {
		t.Errorf("category = %q, want %q", results[0].Category, alter.NoChange)
	}
}

func TestAlwaysSubstitutedSourceOverwritesWhenDifferent(t *testing.T) {
	dir := t.TempDir()
	// Different on-disk content reports an overwrite.
	writeOnDisk(t, dir, "SECURITY.md", []byte("stale on-disk content"))

	cfg := newConfig(entry("SECURITY.md", swatch.Always))
	results, err := alter.ProcessOrdinarySwatchesForTest(cfg, dir, alter.DryRun, &alter.TokenContext{})
	if err != nil {
		t.Fatal(err)
	}
	if results[0].Category != alter.WouldOverwrite {
		t.Errorf("category = %q, want %q", results[0].Category, alter.WouldOverwrite)
	}
}

func TestRecutOverwritesExisting(t *testing.T) {
	dir := t.TempDir()
	writeOnDisk(t, dir, "CODE_OF_CONDUCT.md", []byte("old"))

	cfg := newConfig(entry("CODE_OF_CONDUCT.md", swatch.FirstFit))
	results, err := alter.ProcessOrdinarySwatchesForTest(cfg, dir, alter.Recut, &alter.TokenContext{})
	if err != nil {
		t.Fatal(err)
	}
	if results[0].Category != alter.WouldOverwrite {
		t.Errorf("category = %q, want %q", results[0].Category, alter.WouldOverwrite)
	}
	data, err := os.ReadFile(filepath.Join(dir, "CODE_OF_CONDUCT.md"))
	if err != nil {
		t.Fatalf("file not found: %v", err)
	}
	want := mustContent(t, "CODE_OF_CONDUCT.md")
	if string(data) != string(want) {
		t.Error("recut did not overwrite file with embedded content")
	}
}

func TestConfigYmlSkippedInProcessSwatches(t *testing.T) {
	dir := t.TempDir()
	writeOnDisk(t, dir, ".tailor.yml", []byte("old content"))

	cfg := newConfig(entry(".tailor.yml", swatch.Always))
	results, err := alter.ProcessOrdinarySwatchesForTest(cfg, dir, alter.Recut, &alter.TokenContext{})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 0 {
		t.Errorf("expected no results for config swatch, got %d", len(results))
	}
}

func TestWouldCopyWhenAbsentRegardlessOfMode(t *testing.T) {
	modes := []struct {
		name string
		mode alter.ApplyMode
	}{
		{"DryRun", alter.DryRun},
		{"Apply", alter.Apply},
		{"Recut", alter.Recut},
	}

	for _, m := range modes {
		t.Run(m.name, func(t *testing.T) {
			dir := t.TempDir()
			cfg := newConfig(entry(".gitignore", swatch.FirstFit))
			results, err := alter.ProcessOrdinarySwatchesForTest(cfg, dir, m.mode, &alter.TokenContext{})
			if err != nil {
				t.Fatal(err)
			}
			if results[0].Category != alter.WouldCopy {
				t.Errorf("category = %q, want %q", results[0].Category, alter.WouldCopy)
			}
		})
	}
}

func TestAlwaysApplyWritesOnOverwrite(t *testing.T) {
	dir := t.TempDir()
	writeOnDisk(t, dir, "CODE_OF_CONDUCT.md", []byte("old"))

	cfg := newConfig(entry("CODE_OF_CONDUCT.md", swatch.Always))
	results, err := alter.ProcessOrdinarySwatchesForTest(cfg, dir, alter.Apply, &alter.TokenContext{})
	if err != nil {
		t.Fatal(err)
	}
	if results[0].Category != alter.WouldOverwrite {
		t.Errorf("category = %q, want %q", results[0].Category, alter.WouldOverwrite)
	}
	data, err := os.ReadFile(filepath.Join(dir, "CODE_OF_CONDUCT.md"))
	if err != nil {
		t.Fatal(err)
	}
	want := mustContent(t, "CODE_OF_CONDUCT.md")
	if string(data) != string(want) {
		t.Error("Apply mode did not write file on overwrite")
	}
}

func TestNeverSkipsRegardlessOfFileExistence(t *testing.T) {
	modes := []struct {
		name string
		mode alter.ApplyMode
	}{
		{"DryRun", alter.DryRun},
		{"Apply", alter.Apply},
		{"Recut", alter.Recut},
	}

	for _, m := range modes {
		t.Run(m.name+"/absent", func(t *testing.T) {
			dir := t.TempDir()
			cfg := newConfig(entry(".gitignore", swatch.Never))
			results, err := alter.ProcessOrdinarySwatchesForTest(cfg, dir, m.mode, &alter.TokenContext{})
			if err != nil {
				t.Fatal(err)
			}
			if len(results) != 1 {
				t.Fatalf("got %d results, want 1", len(results))
			}
			if results[0].Category != alter.Skipped || results[0].Reason != alter.SkipModeNever {
				t.Errorf("result = %+v, want skipped because mode is never", results[0])
			}
			if _, err := os.Stat(filepath.Join(dir, ".gitignore")); err == nil {
				t.Error("never mode wrote file to disk")
			}
		})

		t.Run(m.name+"/exists", func(t *testing.T) {
			dir := t.TempDir()
			writeOnDisk(t, dir, ".gitignore", []byte("existing"))
			cfg := newConfig(entry(".gitignore", swatch.Never))
			results, err := alter.ProcessOrdinarySwatchesForTest(cfg, dir, m.mode, &alter.TokenContext{})
			if err != nil {
				t.Fatal(err)
			}
			if len(results) != 1 {
				t.Fatalf("got %d results, want 1", len(results))
			}
			if results[0].Category != alter.Skipped || results[0].Reason != alter.SkipModeNever {
				t.Errorf("result = %+v, want skipped because mode is never", results[0])
			}
			data, err := os.ReadFile(filepath.Join(dir, ".gitignore"))
			if err != nil {
				t.Fatal(err)
			}
			if string(data) != "existing" {
				t.Error("never mode modified existing file")
			}
		})
	}
}

func TestNestedDestinationCreatesDirectories(t *testing.T) {
	dir := t.TempDir()

	cfg := newConfig(entry(".github/ISSUE_TEMPLATE/bug_report.yml", swatch.Always))
	_, err := alter.ProcessOrdinarySwatchesForTest(cfg, dir, alter.Apply, &alter.TokenContext{})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, ".github/ISSUE_TEMPLATE/bug_report.yml")
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("nested file not created: %v", err)
	}
}

func TestSwatchSymlinkParentEscapeRejectsWrite(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	writeOnDisk(t, outside, "ISSUE_TEMPLATE/bug_report.yml", []byte("outside"))
	symlinkOrSkip(t, outside, filepath.Join(dir, ".github"))

	cfg := newConfig(entry(".github/ISSUE_TEMPLATE/bug_report.yml", swatch.Always))
	_, err := alter.ProcessOrdinarySwatchesForTest(cfg, dir, alter.Apply, &alter.TokenContext{})
	if err == nil {
		t.Fatal("expected symlink escape write error, got nil")
	}

	data, err := os.ReadFile(filepath.Join(outside, "ISSUE_TEMPLATE/bug_report.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "outside" {
		t.Fatalf("outside file changed to %q", string(data))
	}
}

func TestSwatchRejectsInRootRelativeParentSymlink(t *testing.T) {
	tests := []struct {
		name       string
		alteration swatch.AlterationMode
		mode       alter.ApplyMode
	}{
		{name: "always", alteration: swatch.Always, mode: alter.Apply},
		{name: "first-fit", alteration: swatch.FirstFit, mode: alter.Apply},
		{name: "recut", alteration: swatch.FirstFit, mode: alter.Recut},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			target := "managed/ISSUE_TEMPLATE/bug_report.yml"
			writeOnDisk(t, dir, target, []byte("unchanged"))
			symlinkOrSkip(t, "managed", filepath.Join(dir, ".github"))

			cfg := newConfig(entry(".github/ISSUE_TEMPLATE/bug_report.yml", test.alteration))
			_, err := alter.ProcessOrdinarySwatchesForTest(cfg, dir, test.mode, &alter.TokenContext{})
			if err == nil {
				t.Fatal("ProcessOrdinarySwatchesForTest() error = nil, want parent symlink error")
			}
			if !strings.Contains(err.Error(), `swatch parent ".github" is a symlink`) {
				t.Errorf("error = %q, want parent symlink error", err)
			}

			data, readErr := os.ReadFile(filepath.Join(dir, target))
			if readErr != nil {
				t.Fatal(readErr)
			}
			if string(data) != "unchanged" {
				t.Fatalf("target file changed to %q", data)
			}
		})
	}
}

func TestSwatchReplacesDestinationSymlinkWithoutFollowingIt(t *testing.T) {
	modes := []struct {
		name       string
		alteration swatch.AlterationMode
		mode       alter.ApplyMode
	}{
		{name: "always", alteration: swatch.Always, mode: alter.Apply},
		{name: "first-fit", alteration: swatch.FirstFit, mode: alter.Apply},
		{name: "recut", alteration: swatch.FirstFit, mode: alter.Recut},
	}
	targets := []struct {
		name   string
		exists bool
	}{
		{name: "existing", exists: true},
		{name: "dangling", exists: false},
	}

	for _, mode := range modes {
		for _, target := range targets {
			t.Run(mode.name+"/"+target.name, func(t *testing.T) {
				dir := t.TempDir()
				managed := ".github/ISSUE_TEMPLATE/bug_report.yml"
				targetPath := ".github/ISSUE_TEMPLATE/target.yml"
				if target.exists {
					writeOnDisk(t, dir, targetPath, []byte("unchanged"))
				} else if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(managed)), 0o755); err != nil {
					t.Fatal(err)
				}
				symlinkOrSkip(t, filepath.Base(targetPath), filepath.Join(dir, managed))

				cfg := newConfig(entry(managed, mode.alteration))
				results, err := alter.ProcessOrdinarySwatchesForTest(cfg, dir, mode.mode, &alter.TokenContext{})
				if err != nil {
					t.Fatal(err)
				}
				if len(results) != 1 || results[0].Category != alter.WouldCopy {
					t.Errorf("results = %+v, want one would-copy result", results)
				}

				info, err := os.Lstat(filepath.Join(dir, managed))
				if err != nil {
					t.Fatal(err)
				}
				if !info.Mode().IsRegular() {
					t.Errorf("managed path mode = %v, want regular file", info.Mode())
				}
				data, err := os.ReadFile(filepath.Join(dir, managed))
				if err != nil {
					t.Fatal(err)
				}
				if want := mustContent(t, managed); !bytes.Equal(data, want) {
					t.Error("managed path content does not match embedded swatch")
				}

				if target.exists {
					data, err := os.ReadFile(filepath.Join(dir, targetPath))
					if err != nil {
						t.Fatal(err)
					}
					if string(data) != "unchanged" {
						t.Errorf("target content = %q, want unchanged", data)
					}
				} else if _, err := os.Lstat(filepath.Join(dir, targetPath)); !os.IsNotExist(err) {
					t.Errorf("dangling target exists or returned an unexpected error: %v", err)
				}
			})
		}
	}
}

func TestBasteDiffEligibleAndExcludedSwatches(t *testing.T) {
	t.Run("all 13 default ordinary first-fit plus user-reclassified ordinary first-fit with token and Go rendering", func(t *testing.T) {
		description := "Demo tool"
		tc := setupAlterTest(t, "license: none\nswatches: []\n",
			WithUsername("alice"),
			WithRepo("acme", "widget"),
			WithRepoSettings(repoJSON{DefaultBranch: "trunk", Description: description}),
		)
		writeOnDisk(t, tc.Dir, "go.mod", []byte("module example.com/demo\n\ngo 1.26\n"))
		writeOnDisk(t, tc.Dir, "cmd/demo/main.go", []byte("package main\nfunc main() {}\n"))

		ordinaryDefault := []string{
			".envrc",
			"cubic.yaml",
			".oxlintrc.json",
			".prettierrc.json",
			".prettierignore",
			"ruff.toml",
			"pyrightconfig.json",
			".golangci.yml",
			".goreleaser.yaml",
			"Dockerfile",
			".github/workflows/build-go.yml",
			".github/FUNDING.yml",
			".github/ISSUE_TEMPLATE/config.yml",
		}
		allEligible := append(slices.Clone(ordinaryDefault), "SECURITY.md")
		entries := make([]config.SwatchEntry, 0, len(allEligible))
		for _, p := range allEligible {
			writeOnDisk(t, tc.Dir, p, []byte("# custom local content for "+p+"\n"))
			entries = append(entries, entry(p, swatch.FirstFit))
		}

		enabled := true
		cfg := &config.Config{
			License: "none",
			Languages: &config.LanguageSettings{
				Go:         &enabled,
				JavaScript: &enabled,
				Python:     &enabled,
			},
			Repository: &model.RepositorySettings{Description: &description},
			Swatches:   entries,
		}

		report, err := alter.Execute(cfg, tc.Dir, alter.DryRun, tc.Client, nil, alter.Options{Diff: true})
		if err != nil {
			t.Fatalf("Execute(Diff) error = %v", err)
		}

		const wantEnvrcOmit = "diff omitted for .envrc: local direnv file differs from Tailor template (use --include-envrc to print lines)"
		if !strings.Contains(report.Diff, wantEnvrcOmit) {
			t.Fatalf("report.Diff missing .envrc omission notice:\n%s", report.Diff)
		}
		if strings.Contains(report.Diff, "# custom local content for .envrc") {
			t.Fatalf("report.Diff leaked .envrc content:\n%s", report.Diff)
		}

		sortedPaths := slices.Clone(allEligible)
		slices.Sort(sortedPaths)
		prevPos := -1
		for _, p := range sortedPaths {
			marker := "--- a/" + p + "\n+++ b/" + p + " (tailor)\n"
			if p == ".envrc" {
				marker = wantEnvrcOmit
			}
			pos := strings.Index(report.Diff, marker)
			if pos < 0 {
				t.Errorf("report.Diff missing entry for %s:\n%s", p, report.Diff)
				continue
			}
			if pos <= prevPos {
				t.Errorf("entry %s is not in lexicographical order (pos=%d <= prev=%d)", p, pos, prevPos)
			}
			prevPos = pos
		}

		// Verify token substitution and dynamic Go rendering flow into diff candidates.
		for _, want := range []string{
			"alice",
			"https://github.com/acme/widget/security/advisories/new",
			"https://github.com/acme/widget/blob/HEAD/SUPPORT.md",
			"./cmd/demo",
			`"Demo tool"`,
			`"trunk"`,
		} {
			if !strings.Contains(report.Diff, want) {
				t.Errorf("report.Diff missing dynamically rendered value %q", want)
			}
		}
	})

	t.Run("all 13 protected first-fit swatches, LICENSE, 4 MCP starters, and .tailor.yml are excluded", func(t *testing.T) {
		tc := setupAlterTest(t, "license: mit\nswatches: []\n", WithNoRepo())
		protectedSwatches := []string{
			"flake.nix",
			"justfile",
			".gitignore",
			".github/dependabot.yml",
			".shellcheckrc",
			".editorconfig",
			"pages/index.html",
			"pages/style.css",
			"pages/theme.js",
			"pages/icon.svg",
			"wiki/Home.md",
			"wiki/_Sidebar.md",
			"wiki/_Footer.md",
		}
		extraExcluded := []string{
			"LICENSE",
			".mcp.json",
			".codex/config.toml",
			"opencode.json",
			".pi/mcp.json",
		}
		entries := make([]config.SwatchEntry, 0, len(protectedSwatches)+1)
		for _, p := range protectedSwatches {
			writeOnDisk(t, tc.Dir, p, []byte("# local custom "+p+"\n"))
			entries = append(entries, entry(p, swatch.FirstFit))
		}
		entries = append(entries, entry(".tailor.yml", swatch.FirstFit))
		for _, p := range extraExcluded {
			writeOnDisk(t, tc.Dir, p, []byte("{}\n"))
		}

		enabled := true
		cfg := &config.Config{
			License: "mit",
			Languages: &config.LanguageSettings{
				Shell: &enabled,
			},
			MCP:        &config.MCPSettings{Playwright: &enabled},
			Pages:      &model.PagesSettings{Enabled: &enabled},
			Repository: &model.RepositorySettings{HasWiki: &enabled},
			Swatches:   entries,
		}

		report, err := alter.Execute(cfg, tc.Dir, alter.DryRun, tc.Client, nil, alter.Options{Diff: true})
		if err != nil {
			t.Fatalf("Execute(Diff) error = %v", err)
		}
		const wantSummary = "All existing ordinary first-fit swatches match the current Tailor templates.\n"
		if report.Diff != wantSummary {
			t.Fatalf("report.Diff = %q, want %q", report.Diff, wantSummary)
		}
		for _, excludedPath := range append(append(protectedSwatches, extraExcluded...), ".tailor.yml") {
			if strings.Contains(report.Diff, excludedPath) {
				t.Errorf("excluded path %q leaked into report.Diff: %s", excludedPath, report.Diff)
			}
		}
	})

	t.Run("JavaScript and Python policy guards block diffs", func(t *testing.T) {
		tc := setupAlterTest(t, "license: none\nswatches: []\n", WithNoRepo())
		blocked := []string{".oxlintrc.json", ".prettierrc.json", ".prettierignore", "ruff.toml", "pyrightconfig.json"}
		entries := make([]config.SwatchEntry, 0, len(blocked))
		for _, p := range blocked {
			writeOnDisk(t, tc.Dir, p, []byte("# local custom "+p+"\n"))
			entries = append(entries, entry(p, swatch.FirstFit))
		}
		writeOnDisk(t, tc.Dir, ".eslintrc.json", []byte("{}\n"))
		writeOnDisk(t, tc.Dir, "pyproject.toml", []byte("[tool.ruff]\nline-length = 88\n[tool.pyright]\ntypeCheckingMode = \"basic\"\n"))

		enabled := true
		cfg := &config.Config{
			License: "none",
			Languages: &config.LanguageSettings{
				JavaScript: &enabled,
				Python:     &enabled,
			},
			Swatches: entries,
		}

		report, err := alter.Execute(cfg, tc.Dir, alter.DryRun, tc.Client, nil, alter.Options{Diff: true})
		if err != nil {
			t.Fatalf("Execute(Diff) error = %v", err)
		}
		const wantSummary = "All existing ordinary first-fit swatches match the current Tailor templates.\n"
		if report.Diff != wantSummary {
			t.Fatalf("policy-blocked swatches produced unexpected diff:\n%s", report.Diff)
		}
	})

	t.Run("preserved .envrc keeps Ebitengine SkipFirstFitExists direnv guidance", func(t *testing.T) {
		tc := setupAlterTest(t, "license: none\nswatches: []\n", WithNoRepo())
		writeOnDisk(t, tc.Dir, ".envrc", []byte("export LOCAL_ONLY=1\n"))
		enabled := true
		cfg := &config.Config{
			License: "none",
			Languages: &config.LanguageSettings{
				Go: &enabled,
				GoOptions: &config.GoOptions{
					Ebitengine: &config.EbitengineOptions{Enabled: true},
				},
			},
			Swatches: []config.SwatchEntry{entry(".envrc", swatch.FirstFit)},
		}

		report, err := alter.Execute(cfg, tc.Dir, alter.DryRun, tc.Client, nil, alter.Options{Diff: true})
		if err != nil {
			t.Fatalf("Execute(Diff) error = %v", err)
		}
		if !strings.Contains(report.Plain, "Optional: review `.envrc` watches") {
			t.Fatalf("report.Plain missing Ebitengine .envrc guidance:\n%s", report.Plain)
		}
		foundGuidance := false
		for _, g := range report.Document.Guidance {
			if strings.Contains(g.Text, "Optional: review `.envrc` watches") && g.Kind == output.GuidanceOptional {
				foundGuidance = true
				break
			}
		}
		if !foundGuidance {
			t.Fatalf("report.Document.Guidance missing optional Ebitengine .envrc guidance: %+v", report.Document.Guidance)
		}
		if !strings.Contains(report.Diff, "diff omitted for .envrc:") {
			t.Fatalf("report.Diff missing .envrc omission line:\n%s", report.Diff)
		}
	})
}
