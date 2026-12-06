package alter_test

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/wimpysworld/tailor/internal/alter"
	"github.com/wimpysworld/tailor/internal/config"
	"github.com/wimpysworld/tailor/internal/ghfake"
	"github.com/wimpysworld/tailor/internal/model"
	"github.com/wimpysworld/tailor/internal/swatch"
	"github.com/wimpysworld/tailor/internal/testutil"
)

func goConfig(entries ...config.SwatchEntry) *config.Config {
	enabled := true
	return &config.Config{Languages: &config.LanguageSettings{Go: &enabled}, Swatches: entries}
}

func assertGeneratedDockerfile(t *testing.T, dir string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "Dockerfile"))
	if err != nil {
		t.Fatal(err)
	}
	var instructions []string
	for line := range strings.SplitSeq(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") {
			instructions = append(instructions, line)
		}
	}
	if len(instructions) == 0 || !regexp.MustCompile(`^FROM cgr\.dev/chainguard/static@sha256:[0-9a-f]{64}$`).MatchString(instructions[0]) {
		t.Fatalf("Dockerfile lacks a digest-pinned Chainguard static base:\n%s", data)
	}
	want := []string{
		"ARG TARGETPLATFORM",
		"ARG BINARY",
		"COPY ${TARGETPLATFORM}/${BINARY} /usr/local/bin/app",
		"USER 65532",
		`ENTRYPOINT ["/usr/local/bin/app"]`,
	}
	if !reflect.DeepEqual(instructions[1:], want) {
		t.Fatalf("Dockerfile instructions after FROM = %q, want %q", instructions[1:], want)
	}
}

func TestExecuteGoBuilderDefaultBranch(t *testing.T) {
	for _, noRepo := range []bool{false, true} {
		t.Run(map[bool]string{false: "repository", true: "local"}[noRepo], func(t *testing.T) {
			options := []testOption{WithRepoSettings(repoJSON{DefaultBranch: "trunk"})}
			if noRepo {
				options = append(options, WithNoRepo())
			}
			tc := setupAlterTest(t, "languages:\n  go: true\nswatches: []\n", options...)
			writeOnDisk(t, tc.Dir, "go.mod", []byte("module example.com/demo\n\ngo 1.26\n"))
			writeOnDisk(t, tc.Dir, "main.go", []byte("package main\nfunc main() {}\n"))
			cfg := goConfig(entry(".golangci.yml", swatch.FirstFit), entry(".goreleaser.yaml", swatch.FirstFit), entry("Dockerfile", swatch.FirstFit), entry(".github/workflows/build-go.yml", swatch.FirstFit))
			if _, err := alter.Execute(cfg, tc.Dir, alter.Apply, tc.Client, nil, alter.Options{}); err != nil {
				t.Fatal(err)
			}
			assertGeneratedDockerfile(t, tc.Dir)
			data, err := os.ReadFile(filepath.Join(tc.Dir, ".github/workflows/build-go.yml"))
			if err != nil || bytes.Contains(data, []byte("[[TAILOR_")) {
				t.Fatalf("builder unresolved: %v", err)
			}
			if !noRepo && !bytes.Contains(data, []byte("trunk")) {
				t.Fatal("builder does not use repository default branch")
			}
			for _, path := range []string{".golangci.yml", ".goreleaser.yaml"} {
				if _, err := os.Stat(filepath.Join(tc.Dir, path)); err != nil {
					t.Fatalf("dependency %s missing: %v", path, err)
				}
			}
		})
	}
}

func TestExecuteGoBuilderMetadata(t *testing.T) {
	for _, tt := range []struct {
		name   string
		status int
		body   string
		header string
		fatal  bool
		branch string
	}{
		{name: "forbidden", status: 403, body: `{"message":"Forbidden"}`},
		{name: "not found", status: 404, body: `{"message":"Not Found"}`},
		{name: "private branch", status: 200, body: `{"private":true,"default_branch":"trunk"}`, branch: "trunk"},
		{name: "unproved scope branch", status: 200, body: `{"default_branch":"trunk"}`, branch: "trunk"},
		{name: "primary rate limit", status: 403, body: `{"message":"Forbidden"}`, header: "X-RateLimit-Remaining", fatal: true},
		{name: "secondary rate limit", status: 403, body: `{"message":"Forbidden"}`, header: "Retry-After", fatal: true},
		{name: "message rate limit", status: 403, body: `{"message":"API rate limit exceeded"}`, fatal: true},
		{name: "too many requests", status: 429, body: `{}`, fatal: true},
		{name: "server failure", status: 500, body: `{}`, fatal: true},
		{name: "invalid json", status: 200, body: `{`, fatal: true},
		{name: "missing branch", status: 200, body: `{}`, fatal: true},
		{name: "transport failure", fatal: true},
	} {
		for _, pagesEnabled := range []bool{false, true} {
			for _, mode := range []alter.ApplyMode{alter.DryRun, alter.Apply} {
				t.Run(fmt.Sprintf("%s/pages=%v/mode=%v", tt.name, pagesEnabled, mode), func(t *testing.T) {
					ghfake.FakeRepo(t, "testowner", "testrepo")
					reads := 0
					server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						if r.Method != http.MethodGet {
							t.Errorf("unexpected write: %s %s", r.Method, r.URL.Path)
						}
						w.Header().Set("Content-Type", "application/json")
						switch r.URL.Path {
						case "/user":
							fmt.Fprint(w, `{"login":"testuser"}`)
						case "/repos/testowner/testrepo":
							reads++
							if tt.status == 0 {
								conn, _, err := w.(http.Hijacker).Hijack()
								if err != nil {
									t.Error(err)
									return
								}
								_ = conn.Close()
								return
							}
							if tt.header != "" {
								w.Header().Set(tt.header, "0")
							}
							w.WriteHeader(tt.status)
							fmt.Fprint(w, tt.body)
						default:
							t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
							w.WriteHeader(http.StatusNotFound)
						}
					}))
					defer server.Close()
					dir := t.TempDir()
					writeOnDisk(t, dir, ".tailor.yml", []byte("languages:\n  go: true\nswatches: []\n"))
					writeOnDisk(t, dir, "go.mod", []byte("module example.com/demo\n\ngo 1.26\n"))
					writeOnDisk(t, dir, "main.go", []byte("package main\nfunc main() {}\n"))
					writeOnDisk(t, dir, "pages/index.html", []byte("<h1>Existing site</h1>"))
					cfg := goConfig(entry(".golangci.yml", swatch.FirstFit), entry(".goreleaser.yaml", swatch.FirstFit), entry("Dockerfile", swatch.FirstFit), entry(".github/workflows/build-go.yml", swatch.FirstFit))
					cfg.Pages = &model.PagesSettings{Enabled: &pagesEnabled}
					before := pagesAcceptanceSnapshot(t, dir)
					report, err := alter.Execute(cfg, dir, mode, testutil.NewTestClient(t, server), nil, alter.Options{})
					if (err != nil) != tt.fatal {
						t.Fatalf("error = %v, want fatal = %v", err, tt.fatal)
					}
					if tt.status != 0 && reads != 1 {
						t.Fatalf("repository reads = %d, want 1", reads)
					}
					if tt.fatal || mode == alter.DryRun {
						if !reflect.DeepEqual(before, pagesAcceptanceSnapshot(t, dir)) {
							t.Fatal("preview or failed preflight changed local files")
						}
					}
					if tt.fatal {
						return
					}
					for _, s := range cfg.Swatches {
						if !strings.Contains(report.Plain, s.Path) {
							t.Fatalf("report omits %s: %s", s.Path, report.Plain)
						}
						if mode == alter.Apply {
							if _, err := os.Stat(filepath.Join(dir, s.Path)); err != nil {
								t.Fatalf("Go swatch %s missing: %v", s.Path, err)
							}
						}
					}
					if mode == alter.Apply {
						assertGeneratedDockerfile(t, dir)
						data, err := os.ReadFile(filepath.Join(dir, ".github/workflows/build-go.yml"))
						want := tt.branch
						if want == "" {
							want = "github.event.repository.default_branch"
						}
						if err != nil || !bytes.Contains(data, []byte(want)) || bytes.Contains(data, []byte("[[TAILOR_")) {
							t.Fatalf("builder lacks resolved branch or runtime guard: %v", err)
						}
					}
				})
			}
		}
	}
}

func TestGoSwatchModes(t *testing.T) {
	for _, mode := range []alter.ApplyMode{alter.DryRun, alter.Apply, alter.Recut} {
		t.Run(map[alter.ApplyMode]string{alter.DryRun: "preview", alter.Apply: "apply", alter.Recut: "recut"}[mode], func(t *testing.T) {
			dir := t.TempDir()
			writeOnDisk(t, dir, "go.mod", []byte("module example.com/demo\n\ngo 1.26\n"))
			writeOnDisk(t, dir, "cmd/demo/main.go", []byte("package main\nfunc main() {}\n"))
			cfg := goConfig(entry(".golangci.yml", swatch.FirstFit), entry(".goreleaser.yaml", swatch.FirstFit), entry("Dockerfile", swatch.FirstFit), entry(".github/workflows/build-go.yml", swatch.FirstFit))
			description := "Demo tool"
			cfg.License = "BlueOak-1.0.0"
			cfg.Repository = &model.RepositorySettings{Description: &description}
			results, err := alter.ProcessOrdinarySwatchesForTest(cfg, dir, mode, &alter.TokenContext{DefaultBranch: "trunk"})
			if err != nil || len(results) != 4 {
				t.Fatalf("results = %v, error = %v", results, err)
			}
			data, err := os.ReadFile(filepath.Join(dir, ".github/workflows/build-go.yml"))
			if mode == alter.DryRun {
				if !os.IsNotExist(err) {
					t.Fatalf("preview wrote builder: %v", err)
				}
				return
			}
			if err != nil || !bytes.Contains(data, []byte("trunk")) {
				t.Fatalf("builder lacks default branch: %v", err)
			}
			assertGeneratedDockerfile(t, dir)
			data, err = os.ReadFile(filepath.Join(dir, ".goreleaser.yaml"))
			if err != nil || !bytes.Contains(data, []byte("./cmd/demo")) || !bytes.Contains(data, []byte("    description: \"Demo tool\"\n    license: \"BlueOak-1.0.0\"\n")) {
				t.Fatalf("release config lacks discovered build: %s, %v", data, err)
			}
		})
	}
}

func TestGoInactivePreservesDestinations(t *testing.T) {
	for _, declared := range []bool{false, true} {
		cfg := goConfig(entry(".golangci.yml", swatch.Always), entry(".goreleaser.yaml", swatch.Always), entry("Dockerfile", swatch.Always), entry(".github/workflows/build-go.yml", swatch.Always))
		if declared {
			*cfg.Languages.Go = false
		} else {
			cfg.Languages = nil
		}
		dir := t.TempDir()
		for _, s := range cfg.Swatches {
			writeOnDisk(t, dir, s.Path, []byte("custom"))
		}
		results, err := alter.ProcessOrdinarySwatchesForTest(cfg, dir, alter.Recut, nil)
		if err != nil || len(results) != 0 {
			t.Fatalf("inactive results = %v, error = %v", results, err)
		}
		for _, s := range cfg.Swatches {
			data, err := os.ReadFile(filepath.Join(dir, s.Path))
			if err != nil || string(data) != "custom" {
				t.Fatalf("inactive file changed: %s", s.Path)
			}
		}
	}
}

func TestGoLintOrdinaryModes(t *testing.T) {
	for _, tt := range []struct {
		name        string
		alteration  swatch.AlterationMode
		mode        alter.ApplyMode
		existing    bool
		wantDefault bool
	}{
		{name: "missing first-fit", alteration: swatch.FirstFit, mode: alter.Apply, wantDefault: true},
		{name: "custom first-fit", alteration: swatch.FirstFit, mode: alter.Apply, existing: true},
		{name: "custom always", alteration: swatch.Always, mode: alter.Apply, existing: true, wantDefault: true},
		{name: "custom recut", alteration: swatch.FirstFit, mode: alter.Recut, existing: true, wantDefault: true},
		{name: "never recut", alteration: swatch.Never, mode: alter.Recut, existing: true},
		{name: "preview", alteration: swatch.Always, mode: alter.DryRun, existing: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tc := setupAlterTest(t, "languages:\n  go: true\nswatches: []\n", WithNoRepo())
			custom := []byte("custom lint policy\n")
			if tt.existing {
				writeOnDisk(t, tc.Dir, ".golangci.yml", custom)
			}
			writeOnDisk(t, tc.Dir, ".golangci.yaml", []byte("alternate policy\n"))
			cfg := goConfig(entry(".golangci.yml", tt.alteration))
			if _, err := alter.Execute(cfg, tc.Dir, tt.mode, tc.Client, nil, alter.Options{}); err != nil {
				t.Fatal(err)
			}
			want := custom
			if tt.wantDefault {
				var err error
				want, err = swatch.Render(swatch.GoLintDestination, swatch.Options{})
				if err != nil {
					t.Fatal(err)
				}
			}
			got, err := os.ReadFile(filepath.Join(tc.Dir, ".golangci.yml"))
			if err != nil || !bytes.Equal(got, want) {
				t.Fatalf("lint policy = %q, want %q: %v", got, want, err)
			}
			alternate, err := os.ReadFile(filepath.Join(tc.Dir, ".golangci.yaml"))
			if err != nil || string(alternate) != "alternate policy\n" {
				t.Fatalf("alternate policy changed: %q, %v", alternate, err)
			}
		})
	}
}

func TestGoProtectedFilesDoNotNeedDiscovery(t *testing.T) {
	for _, mode := range []swatch.AlterationMode{swatch.FirstFit, swatch.Never} {
		dir := t.TempDir()
		cfg := goConfig(entry(".goreleaser.yaml", mode), entry(".github/workflows/build-go.yml", mode))
		if mode == swatch.FirstFit {
			for _, s := range cfg.Swatches {
				writeOnDisk(t, dir, s.Path, []byte("custom"))
			}
		}
		results, err := alter.ProcessOrdinarySwatchesForTest(cfg, dir, alter.Apply, nil)
		if err != nil || len(results) != 2 {
			t.Fatalf("protected results = %v, error = %v", results, err)
		}
		for _, result := range results {
			if result.Category != alter.Skipped {
				t.Fatalf("protected result = %v", result)
			}
		}
	}
}

func TestGoRecutRequiresDiscoveryBeforeReplacingFirstFit(t *testing.T) {
	dir := t.TempDir()
	writeOnDisk(t, dir, ".goreleaser.yaml", []byte("custom"))
	cfg := goConfig(entry(".goreleaser.yaml", swatch.FirstFit))
	if _, err := alter.ProcessOrdinarySwatchesForTest(cfg, dir, alter.Recut, nil); err == nil {
		t.Fatal("recut without a Go module succeeded")
	}
	data, err := os.ReadFile(filepath.Join(dir, ".goreleaser.yaml"))
	if err != nil || string(data) != "custom" {
		t.Fatalf("failed recut changed first-fit file: %s, %v", data, err)
	}
}

func TestGoPreflightBlocksBeforeWrites(t *testing.T) {
	for _, mode := range []alter.ApplyMode{alter.DryRun, alter.Apply, alter.Recut} {
		dir := t.TempDir()
		cfg := goConfig(entry(".gitignore", swatch.FirstFit), entry(".goreleaser.yaml", swatch.FirstFit))
		_, err := alter.Execute(cfg, dir, mode, nil, nil, alter.Options{})
		if err == nil || !strings.Contains(err.Error(), "go.mod") {
			t.Fatalf("error = %v, want local discovery error before authentication", err)
		}
		files, err := os.ReadDir(dir)
		if err != nil || len(files) != 0 {
			t.Fatalf("preflight changed project: %v, %v", files, err)
		}
	}
}

func TestGoBuilderDependencies(t *testing.T) {
	for _, existing := range []bool{false, true} {
		dir := t.TempDir()
		cfg := goConfig(entry(".github/workflows/build-go.yml", swatch.FirstFit), entry(".goreleaser.yaml", swatch.Never), entry(".golangci.yml", swatch.Never))
		if existing {
			writeOnDisk(t, dir, ".goreleaser.yaml", []byte("custom release configuration"))
			writeOnDisk(t, dir, ".golangci.yml", []byte("custom lint configuration"))
		}
		_, err := alter.ProcessOrdinarySwatchesForTest(cfg, dir, alter.Apply, &alter.TokenContext{DefaultBranch: "trunk"})
		if existing && err != nil {
			t.Fatalf("existing custom dependencies rejected: %v", err)
		}
		if !existing && (err == nil || !strings.Contains(err.Error(), "requires .golangci.yml")) {
			t.Fatalf("missing dependency error = %v", err)
		}
	}
}

func TestGoBuilderRejectsSymlinkDependency(t *testing.T) {
	dir := t.TempDir()
	writeOnDisk(t, dir, "custom-lint.yml", []byte("custom"))
	symlinkOrSkip(t, "custom-lint.yml", filepath.Join(dir, ".golangci.yml"))
	cfg := goConfig(entry(".github/workflows/build-go.yml", swatch.FirstFit))
	if _, err := alter.ProcessOrdinarySwatchesForTest(cfg, dir, alter.Apply, &alter.TokenContext{DefaultBranch: "trunk"}); err == nil {
		t.Fatal("symlink dependency accepted")
	}
	if _, err := os.Stat(filepath.Join(dir, ".github/workflows/build-go.yml")); !os.IsNotExist(err) {
		t.Fatalf("builder created after failed preflight: %v", err)
	}
}

func TestGoReleaseDockerfileDependency(t *testing.T) {
	for _, tt := range []struct {
		name     string
		mode     swatch.AlterationMode
		existing string
		wantErr  bool
	}{
		{name: "planned", mode: swatch.FirstFit},
		{name: "custom unconfigured", existing: "regular"},
		{name: "custom first-fit", mode: swatch.FirstFit, existing: "regular"},
		{name: "custom never", mode: swatch.Never, existing: "regular"},
		{name: "missing unconfigured", wantErr: true},
		{name: "missing never", mode: swatch.Never, wantErr: true},
		{name: "symlink unconfigured", existing: "symlink", wantErr: true},
		{name: "symlink never", mode: swatch.Never, existing: "symlink", wantErr: true},
		{name: "symlink replaced", mode: swatch.FirstFit, existing: "symlink"},
		{name: "directory", mode: swatch.FirstFit, existing: "directory", wantErr: true},
	} {
		for _, mode := range []alter.ApplyMode{alter.DryRun, alter.Apply, alter.Recut} {
			t.Run(fmt.Sprintf("%s/mode=%v", tt.name, mode), func(t *testing.T) {
				dir := t.TempDir()
				writeOnDisk(t, dir, "go.mod", []byte("module example.com/demo\n\ngo 1.26\n"))
				writeOnDisk(t, dir, "main.go", []byte("package main\nfunc main() {}\n"))
				cfg := goConfig(entry(".gitignore", swatch.FirstFit), entry(".goreleaser.yaml", swatch.FirstFit))
				if tt.mode != "" {
					cfg.Swatches = append(cfg.Swatches, entry("Dockerfile", tt.mode))
				}
				switch tt.existing {
				case "regular":
					writeOnDisk(t, dir, "Dockerfile", []byte("FROM custom\n"))
				case "symlink":
					writeOnDisk(t, dir, "custom.Dockerfile", []byte("FROM custom\n"))
					symlinkOrSkip(t, "custom.Dockerfile", filepath.Join(dir, "Dockerfile"))
				case "directory":
					if err := os.Mkdir(filepath.Join(dir, "Dockerfile"), 0o755); err != nil {
						t.Fatal(err)
					}
				}
				before := pagesAcceptanceSnapshot(t, dir)
				_, err := alter.ProcessOrdinarySwatchesForTest(cfg, dir, mode, nil)
				if (err != nil) != tt.wantErr {
					t.Fatalf("error = %v, want error = %v", err, tt.wantErr)
				}
				if tt.wantErr || mode == alter.DryRun {
					if !reflect.DeepEqual(before, pagesAcceptanceSnapshot(t, dir)) {
						t.Fatal("preview or failed dependency check changed files")
					}
					return
				}
				info, err := os.Lstat(filepath.Join(dir, "Dockerfile"))
				if err != nil || !info.Mode().IsRegular() {
					t.Fatalf("Dockerfile is not a regular file: %v", err)
				}
				if tt.existing == "regular" && (tt.mode == "" || tt.mode == swatch.Never || mode != alter.Recut) {
					data, err := os.ReadFile(filepath.Join(dir, "Dockerfile"))
					if err != nil || string(data) != "FROM custom\n" {
						t.Fatalf("custom Dockerfile changed: %s, %v", data, err)
					}
				} else {
					assertGeneratedDockerfile(t, dir)
				}
				if tt.existing == "symlink" {
					data, err := os.ReadFile(filepath.Join(dir, "custom.Dockerfile"))
					if err != nil || string(data) != "FROM custom\n" {
						t.Fatal("symlink target changed")
					}
				}
			})
		}
	}
}

func TestGoDockerfilePreflightBeforeWrites(t *testing.T) {
	for _, mode := range []alter.ApplyMode{alter.DryRun, alter.Apply, alter.Recut} {
		dir := t.TempDir()
		writeOnDisk(t, dir, "go.mod", []byte("module example.com/demo\n\ngo 1.26\n"))
		writeOnDisk(t, dir, "main.go", []byte("package main\nfunc main() {}\n"))
		writeOnDisk(t, dir, ".github/workflows/tailor.yml", []byte("retired workflow"))
		cfg := goConfig(entry(".gitignore", swatch.FirstFit), entry(".goreleaser.yaml", swatch.FirstFit), entry("Dockerfile", swatch.Never))
		before := pagesAcceptanceSnapshot(t, dir)
		_, err := alter.Execute(cfg, dir, mode, nil, nil, alter.Options{})
		if err == nil || !strings.Contains(err.Error(), "requires Dockerfile") {
			t.Fatalf("error = %v, want Dockerfile dependency error before authentication", err)
		}
		if !reflect.DeepEqual(before, pagesAcceptanceSnapshot(t, dir)) {
			t.Fatal("failed preflight changed files")
		}
	}
}

func TestGoDockerfileDoesNotNeedDiscovery(t *testing.T) {
	for _, mode := range []swatch.AlterationMode{swatch.FirstFit, swatch.Never} {
		dir := t.TempDir()
		cfg := goConfig(entry("Dockerfile", mode))
		if _, err := alter.ProcessOrdinarySwatchesForTest(cfg, dir, alter.Apply, nil); err != nil {
			t.Fatal(err)
		}
		_, err := os.Stat(filepath.Join(dir, "Dockerfile"))
		if mode == swatch.Never && !os.IsNotExist(err) {
			t.Fatalf("never Dockerfile exists: %v", err)
		}
		if mode == swatch.FirstFit && err != nil {
			t.Fatalf("first-fit Dockerfile missing: %v", err)
		}
	}
}

func TestGoSwatchPreflightRejectsSymlinkParent(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	symlinkOrSkip(t, outside, filepath.Join(dir, ".github"))
	cfg := goConfig(entry("Dockerfile", swatch.FirstFit), entry(".github/workflows/build-go.yml", swatch.FirstFit))
	_, err := alter.ProcessOrdinarySwatchesForTest(cfg, dir, alter.Apply, nil)
	if err == nil || !strings.Contains(err.Error(), "swatch parent \".github\" is a symlink") {
		t.Fatalf("error = %v, want symlink parent error", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "Dockerfile")); !os.IsNotExist(err) {
		t.Fatalf("Dockerfile written before failed preflight: %v", err)
	}
	files, err := os.ReadDir(outside)
	if err != nil || len(files) != 0 {
		t.Fatalf("symlink parent target changed: %v, %v", files, err)
	}
}

func TestGoPreparationAndOrdinaryDispatchExcludeDependabot(t *testing.T) {
	dir := t.TempDir()
	cfg := goConfig(entry(".github/dependabot.yml", swatch.Always))

	results, err := alter.ProcessOrdinarySwatchesForTest(cfg, dir, alter.Apply, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 0 {
		t.Fatalf("ordinary Dependabot results = %v, want none", results)
	}
	if _, err := os.Lstat(filepath.Join(dir, ".github/dependabot.yml")); !os.IsNotExist(err) {
		t.Fatalf("ordinary dispatch wrote Dependabot: %v", err)
	}
}

func TestBasteDiffGoPreviewExistingFallbacks(t *testing.T) {
	t.Run("discovery failures skip existing first-fit goreleaser without failing", func(t *testing.T) {
		for _, tcCase := range []struct {
			name  string
			files map[string]string
		}{
			{
				name: "missing go.mod",
				files: map[string]string{
					".goreleaser.yaml": "custom: true\n",
				},
			},
			{
				name: "no main package",
				files: map[string]string{
					"go.mod":           "module example.com/lib\n\ngo 1.26\n",
					"lib.go":           "package lib\n",
					".goreleaser.yaml": "custom: true\n",
				},
			},
		} {
			t.Run(tcCase.name, func(t *testing.T) {
				tc := setupAlterTest(t, "license: none\nlanguages:\n  go: true\nswatches: []\n", WithNoRepo())
				for rel, body := range tcCase.files {
					writeOnDisk(t, tc.Dir, rel, []byte(body))
				}
				cfg := goConfig(entry(".goreleaser.yaml", swatch.FirstFit))
				cfg.License = "none"
				report, err := alter.Execute(cfg, tc.Dir, alter.DryRun, tc.Client, nil, alter.Options{Diff: true})
				if err != nil {
					t.Fatalf("Execute(Diff) error = %v, want nil", err)
				}
				want := "diff skipped for .goreleaser.yaml: Go discovery failed\n"
				if report.Diff != want {
					t.Fatalf("report.Diff = %q, want %q", report.Diff, want)
				}
			})
		}
	})

	t.Run("missing sibling prerequisites skip existing first-fit Go previews with template render failed", func(t *testing.T) {
		t.Run("goreleaser missing Dockerfile", func(t *testing.T) {
			tc := setupAlterTest(t, "license: none\nlanguages:\n  go: true\nswatches: []\n", WithNoRepo())
			writeOnDisk(t, tc.Dir, "go.mod", []byte("module example.com/demo\n\ngo 1.26\n"))
			writeOnDisk(t, tc.Dir, "main.go", []byte("package main\nfunc main() {}\n"))
			writeOnDisk(t, tc.Dir, ".goreleaser.yaml", []byte("custom: true\n"))
			cfg := goConfig(entry(".goreleaser.yaml", swatch.FirstFit), entry("Dockerfile", swatch.Never))
			cfg.License = "none"
			report, err := alter.Execute(cfg, tc.Dir, alter.DryRun, tc.Client, nil, alter.Options{Diff: true})
			if err != nil {
				t.Fatalf("Execute(Diff) error = %v, want nil", err)
			}
			want := "diff skipped for .goreleaser.yaml: template render failed\n"
			if report.Diff != want {
				t.Fatalf("report.Diff = %q, want %q", report.Diff, want)
			}
		})

		t.Run("build-go missing golangci", func(t *testing.T) {
			tc := setupAlterTest(t, "license: none\nlanguages:\n  go: true\nswatches: []\n", WithNoRepo())
			writeOnDisk(t, tc.Dir, ".goreleaser.yaml", []byte("custom: true\n"))
			writeOnDisk(t, tc.Dir, ".github/workflows/build-go.yml", []byte("name: custom\n"))
			cfg := goConfig(
				entry(".github/workflows/build-go.yml", swatch.FirstFit),
				entry(".golangci.yml", swatch.Never),
				entry(".goreleaser.yaml", swatch.Never),
			)
			cfg.License = "none"
			report, err := alter.Execute(cfg, tc.Dir, alter.DryRun, tc.Client, nil, alter.Options{Diff: true})
			if err != nil {
				t.Fatalf("Execute(Diff) error = %v, want nil", err)
			}
			want := "diff skipped for .github/workflows/build-go.yml: template render failed\n"
			if report.Diff != want {
				t.Fatalf("report.Diff = %q, want %q", report.Diff, want)
			}
		})
	})

	t.Run("build-go unavailable metadata or invalid branch skips existing first-fit without failing", func(t *testing.T) {
		for _, tcCase := range []struct {
			name     string
			status   int
			body     string
			wantSkip string
		}{
			{name: "403 forbidden", status: http.StatusForbidden, body: `{"message":"Forbidden"}`, wantSkip: "GitHub metadata unavailable"},
			{name: "500 server error", status: http.StatusInternalServerError, body: `{}`, wantSkip: "GitHub metadata unavailable"},
			{name: "missing default_branch", status: http.StatusOK, body: `{}`, wantSkip: "GitHub metadata unavailable"},
			{name: "unsafe default_branch", status: http.StatusOK, body: `{"default_branch":"main*"}`, wantSkip: "template render failed"},
		} {
			t.Run(tcCase.name, func(t *testing.T) {
				ghfake.FakeRepo(t, "testowner", "testrepo")
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					switch r.URL.Path {
					case "/user":
						fmt.Fprint(w, `{"login":"testuser"}`)
					case "/repos/testowner/testrepo":
						w.WriteHeader(tcCase.status)
						fmt.Fprint(w, tcCase.body)
					default:
						w.WriteHeader(http.StatusNotFound)
					}
				}))
				t.Cleanup(srv.Close)

				dir := t.TempDir()
				writeOnDisk(t, dir, ".tailor.yml", []byte("license: none\nlanguages:\n  go: true\nswatches: []\n"))
				writeOnDisk(t, dir, ".golangci.yml", []byte("custom\n"))
				writeOnDisk(t, dir, ".goreleaser.yaml", []byte("custom\n"))
				writeOnDisk(t, dir, ".github/workflows/build-go.yml", []byte("name: custom\n"))
				cfg := goConfig(
					entry(".github/workflows/build-go.yml", swatch.FirstFit),
					entry(".golangci.yml", swatch.Never),
					entry(".goreleaser.yaml", swatch.Never),
				)
				cfg.License = "none"
				report, err := alter.Execute(cfg, dir, alter.DryRun, testutil.NewTestClient(t, srv), nil, alter.Options{Diff: true})
				if err != nil {
					t.Fatalf("Execute(Diff) error = %v, want nil", err)
				}
				want := "diff skipped for .github/workflows/build-go.yml: " + tcCase.wantSkip + "\n"
				if report.Diff != want {
					t.Fatalf("report.Diff = %q, want %q", report.Diff, want)
				}
			})
		}
	})

	t.Run("missing or Always Go targets still fail hard under Diff", func(t *testing.T) {
		for _, tcCase := range []struct {
			name       string
			alteration swatch.AlterationMode
			existing   bool
		}{
			{name: "missing first-fit goreleaser", alteration: swatch.FirstFit, existing: false},
			{name: "existing always goreleaser", alteration: swatch.Always, existing: true},
		} {
			t.Run(tcCase.name, func(t *testing.T) {
				dir := t.TempDir()
				if tcCase.existing {
					writeOnDisk(t, dir, ".goreleaser.yaml", []byte("custom\n"))
				}
				cfg := goConfig(entry(".goreleaser.yaml", tcCase.alteration))
				cfg.License = "none"
				_, err := alter.Execute(cfg, dir, alter.DryRun, nil, nil, alter.Options{Diff: true})
				if err == nil || !strings.Contains(err.Error(), "go.mod") {
					t.Fatalf("error = %v, want hard discovery error", err)
				}
			})
		}

		t.Run("existing always build-go fails hard on missing default_branch", func(t *testing.T) {
			ghfake.FakeRepo(t, "testowner", "testrepo")
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/user":
					fmt.Fprint(w, `{"login":"testuser"}`)
				case "/repos/testowner/testrepo":
					fmt.Fprint(w, `{}`)
				default:
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			t.Cleanup(srv.Close)

			dir := t.TempDir()
			writeOnDisk(t, dir, ".tailor.yml", []byte("license: none\nlanguages:\n  go: true\nswatches: []\n"))
			writeOnDisk(t, dir, ".golangci.yml", []byte("custom\n"))
			writeOnDisk(t, dir, ".goreleaser.yaml", []byte("custom\n"))
			writeOnDisk(t, dir, ".github/workflows/build-go.yml", []byte("name: custom\n"))
			cfg := goConfig(
				entry(".github/workflows/build-go.yml", swatch.Always),
				entry(".golangci.yml", swatch.Never),
				entry(".goreleaser.yaml", swatch.Never),
			)
			cfg.License = "none"
			_, err := alter.Execute(cfg, dir, alter.DryRun, testutil.NewTestClient(t, srv), nil, alter.Options{Diff: true})
			if err == nil || !strings.Contains(err.Error(), "default_branch") {
				t.Fatalf("error = %v, want hard default_branch error", err)
			}
		})
	})
}
