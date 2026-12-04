package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/cli/go-gh/v2/pkg/api"
	"github.com/wimpysworld/tailor/internal/alter"
	"github.com/wimpysworld/tailor/internal/config"
	"github.com/wimpysworld/tailor/internal/gh"
	"github.com/wimpysworld/tailor/internal/ghfake"
	"github.com/wimpysworld/tailor/internal/output"
	"github.com/wimpysworld/tailor/internal/swatch"
	"github.com/wimpysworld/tailor/internal/testutil"
)

// fakeNoRepoAuth installs a valid token, a user API that returns octocat,
// and no repository context.
func fakeNoRepoAuth(t *testing.T) {
	t.Helper()

	ghfake.FakeAuth(t, "gho_test")
	ghfake.FakeUserAPI(t, http.StatusOK, "octocat")
	ghfake.FakeNoRepo(t)
}

func TestFitNewDirectoryDefaultConfig(t *testing.T) {
	fakeNoRepoAuth(t)

	dir := filepath.Join(t.TempDir(), "new-project")

	cmd := FitCmd{Path: dir, License: "BlueOak-1.0.0"}
	if err := cmd.Run(); err != nil {
		t.Fatalf("Run() error: %v", err)
	}

	configPath := filepath.Join(dir, ".tailor.yml")
	data, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	content := string(data)

	if !strings.Contains(content, "license: BlueOak-1.0.0") {
		t.Error("config missing 'license: BlueOak-1.0.0'")
	}

	// Go swatches stay out of the default config until Go is explicitly enabled.
	if count := strings.Count(content, "- path:"); count != 25 {
		t.Errorf("swatch count = %d, want 25", count)
	}

	wantSettings := []string{
		"has_wiki:",
		"has_discussions:",
		"has_projects:",
		"has_issues:",
		"allow_merge_commit:",
		"allow_squash_merge:",
		"allow_rebase_merge:",
		"squash_merge_commit_title:",
		"squash_merge_commit_message:",
		"delete_branch_on_merge:",
		"allow_update_branch:",
		"allow_auto_merge:",
		"web_commit_signoff_required:",
	}
	for _, s := range wantSettings {
		if !strings.Contains(content, s) {
			t.Errorf("config missing %q", s)
		}
	}
}

func TestFitPlainOutputPreservesPathControls(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("newline in directory path requires unix")
	}
	fakeNoRepoAuth(t)

	dir := filepath.Join(t.TempDir(), "safe\ninjected")
	var stdout, stderr strings.Builder
	cmd := FitCmd{
		Path: dir, License: "BlueOak-1.0.0",
		output: output.New(&stdout, &stderr, output.Plain, output.WithTTY(true)),
	}
	if err := cmd.Run(); err != nil {
		t.Fatalf("Run() error: %v", err)
	}
	want := fmt.Sprintf("Fitted %s with .tailor.yml\n", dir)
	if got := stdout.String(); got != want {
		t.Fatalf("plain fit output = %q, want exact legacy output %q", got, want)
	}
}

func TestFitRichOutputEscapesPathControls(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("newline in directory path requires unix")
	}
	fakeNoRepoAuth(t)
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("NO_COLOR", "1")

	dir := filepath.Join(t.TempDir(), "safe\ninjected")
	var stdout, stderr strings.Builder
	cmd := FitCmd{
		Path: dir, License: "BlueOak-1.0.0",
		output: output.New(&stdout, &stderr, output.Auto, output.WithTTY(true)),
	}
	if err := cmd.Run(); err != nil {
		t.Fatalf("Run() error: %v", err)
	}
	got := stdout.String()
	if strings.Contains(got, "safe\ninjected") || !strings.Contains(got, `\x0a`) {
		t.Fatalf("rich fit output did not escape the path newline:\n%q", got)
	}
}

func TestFitExistingDirectoryWithoutConfig(t *testing.T) {
	fakeNoRepoAuth(t)

	dir := t.TempDir()

	cmd := FitCmd{Path: dir, License: "BlueOak-1.0.0"}
	if err := cmd.Run(); err != nil {
		t.Fatalf("Run() error: %v", err)
	}

	configPath := filepath.Join(dir, ".tailor.yml")
	if _, err := os.Stat(configPath); err != nil {
		t.Fatalf("config file not created: %v", err)
	}
}

func TestFitDoesNotReadVariables(t *testing.T) {
	ghfake.FakeAuth(t, "gho_test")
	ghfake.FakeRepo(t, "octocat", "my-project")
	variableCalls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(r.URL.Path, "/actions/variables"):
			variableCalls++
			fmt.Fprint(w, `{"total_count":1,"variables":[{"name":"DEPLOY_REGION","value":"eu-west-2"}]}`)
		case strings.HasSuffix(r.URL.Path, "/user"):
			fmt.Fprint(w, `{"login":"octocat"}`)
		case strings.HasSuffix(r.URL.Path, "/repos/octocat/my-project"):
			fmt.Fprint(w, `{"squash_merge_commit_title":"PR_TITLE","squash_merge_commit_message":"PR_BODY","merge_commit_title":"PR_TITLE","merge_commit_message":"PR_BODY"}`)
		default:
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprint(w, `{"message":"Resource not accessible by personal access token"}`)
		}
	}))
	t.Cleanup(srv.Close)
	restore := gh.SetNewRESTClientFunc(func(string) (*api.RESTClient, error) {
		return testutil.NewTestClient(t, srv), nil
	})
	t.Cleanup(restore)
	dir := t.TempDir()
	var stdout, stderr strings.Builder
	if code := run([]string{"fit", dir}, &stdout, &stderr); code != 0 {
		t.Fatalf("fit = %d, stderr: %s", code, stderr.String())
	}
	if variableCalls != 0 {
		t.Fatalf("variable requests = %d, want 0", variableCalls)
	}
	data, err := os.ReadFile(filepath.Join(dir, ".tailor.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "\nvariables:") || !strings.Contains(string(data), "# variables:") {
		t.Fatal("fit must write only the commented variables example")
	}
}

func TestRunPlainFormatPreservesFitOutput(t *testing.T) {
	fakeNoRepoAuth(t)
	dir := filepath.Join(t.TempDir(), "plain-project")
	var stdout, stderr strings.Builder
	if code := run([]string{"--format=plain", "fit", dir}, &stdout, &stderr); code != 0 {
		t.Fatalf("run() = %d, want 0; stderr: %s", code, stderr.String())
	}
	want := fmt.Sprintf("Fitted %s with .tailor.yml\n", dir)
	if got := stdout.String(); got != want {
		t.Fatalf("stdout = %q, want %q", got, want)
	}
}

func TestFitExistingDirectoryWithConfigError(t *testing.T) {
	fakeNoRepoAuth(t)

	dir := t.TempDir()

	testutil.WriteConfig(t, dir, "license: BlueOak-1.0.0\n")

	cmd := FitCmd{Path: dir, License: "BlueOak-1.0.0"}
	err := cmd.Run()
	if err == nil {
		t.Fatal("Run() expected error, got nil")
	}

	wantMsg := ".tailor.yml already exists at " + dir
	if !strings.Contains(err.Error(), wantMsg) {
		t.Errorf("error = %q, want substring %q", err.Error(), wantMsg)
	}
	if !strings.Contains(err.Error(), "edit it directly to change swatch configuration") {
		t.Errorf("error missing edit guidance: %q", err.Error())
	}
}

func TestFitLicenseNone(t *testing.T) {
	fakeNoRepoAuth(t)

	dir := filepath.Join(t.TempDir(), "license-none")

	cmd := FitCmd{Path: dir, License: "none"}
	if err := cmd.Run(); err != nil {
		t.Fatalf("Run() error: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(dir, ".tailor.yml"))
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}

	if !strings.Contains(string(data), "license: none") {
		t.Errorf("config does not contain 'license: none':\n%s", data)
	}
}

func TestFitDescriptionNoRepoContext(t *testing.T) {
	for _, description := range []string{"My project description", ""} {
		t.Run(description, func(t *testing.T) {
			fakeNoRepoAuth(t)
			dir := filepath.Join(t.TempDir(), "with-desc")
			var stdout, stderr strings.Builder
			if code := run([]string{"fit", dir, "--description=" + description}, &stdout, &stderr); code != 0 {
				t.Fatalf("fit = %d, stderr: %s", code, stderr.String())
			}
			cfg, err := config.Load(dir)
			if err != nil {
				t.Fatal(err)
			}
			testutil.AssertPtrEqual(t, cfg.Repository.Description, new(description), "description")
		})
	}
}

func TestFitNoRepoContextUsesDefaults(t *testing.T) {
	fakeNoRepoAuth(t)

	dir := filepath.Join(t.TempDir(), "defaults")

	cmd := FitCmd{Path: dir, License: "BlueOak-1.0.0"}
	if err := cmd.Run(); err != nil {
		t.Fatalf("Run() error: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(dir, ".tailor.yml"))
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	content := string(data)

	if !strings.Contains(content, "repository:") {
		t.Error("config missing repository section")
	}

	// The embedded defaults leave both merge_commit fields nil, so neither is written.
	// The leading newline and spaces exclude squash_merge_commit_title matches.
	if strings.Contains(content, "\n  merge_commit_title:") {
		t.Error("default config should not contain merge_commit_title")
	}
	if strings.Contains(content, "\n  merge_commit_message:") {
		t.Error("default config should not contain merge_commit_message")
	}

	// Repository description defaults to the target directory name.
	// Use leading whitespace to match only the repository-level field,
	// not the description key inside label entries.
	if !strings.Contains(content, "\n  description: defaults") {
		t.Error("default config should contain the directory name as description")
	}

	// No repository context means no URL to default the homepage to.
	if strings.Contains(content, "\n  homepage:") {
		t.Errorf("config should not contain homepage without repo context:\n%s", content)
	}
}

// setupSwatchCommandTest fakes the auth and API paths that runAlter needs,
// writes a three-swatch config with pre-existing first-fit and never files
// into a fresh project directory, and changes into that directory.
func setupSwatchCommandTest(t *testing.T) string {
	t.Helper()

	fakeNoRepoAuth(t)

	dir := t.TempDir()
	cfg := `license: none
swatches:
  - path: .envrc
    alteration: first-fit
  - path: .github/pull_request_template.md
    alteration: never
  - path: SUPPORT.md
    alteration: always
`
	testutil.WriteConfig(t, dir, cfg)
	if err := os.MkdirAll(filepath.Join(dir, ".github"), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	testutil.WriteFile(t, dir, ".envrc", "custom envrc\n")
	testutil.WriteFile(t, dir, ".github/pull_request_template.md", "custom pull request template\n")
	t.Chdir(dir)
	return dir
}

func requireFileContent(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%q): %v", path, err)
	}
	if string(got) != want {
		t.Errorf("ReadFile(%q) = %q, want %q", path, got, want)
	}
}

func requireSwatchContent(t *testing.T, dir, path string) {
	t.Helper()
	want, err := swatch.Content(path)
	if err != nil {
		t.Fatalf("swatch.Content(%q): %v", path, err)
	}
	requireFileContent(t, filepath.Join(dir, path), string(want))
}

func TestRunBaste(t *testing.T) {
	dir := setupSwatchCommandTest(t)

	var stdout, stderr strings.Builder
	code := run([]string{"baste", "--format=plain"}, &stdout, &stderr)

	if code != 0 {
		t.Fatalf("run() = %d, want 0; stderr: %s", code, stderr.String())
	}
	want := "would copy:                          SUPPORT.md\n" +
		"would copy:                          just/loader.just\n" +
		"would copy:                          just/tailor.just\n" +
		"would copy:                          nix/hooks.nix\n" +
		"would copy:                          nix/hooks/core.nix\n" +
		"would copy:                          nix/loader.nix\n" +
		"would copy:                          nix/ntrecord.nix\n" +
		"skipped:                             .envrc (first-fit, exists)\n" +
		"skipped:                             .github/dependabot.yml (not configured or mode never)\n" +
		"skipped:                             .github/pull_request_template.md (mode never)\n" +
		"Optional: review and add new Nix files to Git before using the development shell, because Nix flakes exclude untracked files: `nix/hooks.nix`, `nix/hooks/core.nix`, `nix/loader.nix`, `nix/ntrecord.nix`. Keep normal shell, direnv, SDK, extension, and client approvals.\n"
	if stdout.String() != want {
		t.Errorf("stdout =\n%s\nwant:\n%s", stdout.String(), want)
	}
	requireFileContent(t, filepath.Join(dir, ".envrc"), "custom envrc\n")
	requireFileContent(t, filepath.Join(dir, ".github/pull_request_template.md"), "custom pull request template\n")
	if _, err := os.Stat(filepath.Join(dir, "SUPPORT.md")); !os.IsNotExist(err) {
		t.Errorf("Stat(SUPPORT.md) error = %v, want file not to exist", err)
	}
}

func TestRunAlter(t *testing.T) {
	dir := setupSwatchCommandTest(t)

	var stdout, stderr strings.Builder
	code := run([]string{"alter", "--format=plain"}, &stdout, &stderr)

	if code != 0 {
		t.Fatalf("run() = %d, want 0; stderr: %s", code, stderr.String())
	}
	want := "copied:                              SUPPORT.md\n" +
		"copied:                              just/loader.just\n" +
		"copied:                              just/tailor.just\n" +
		"copied:                              nix/hooks.nix\n" +
		"copied:                              nix/hooks/core.nix\n" +
		"copied:                              nix/loader.nix\n" +
		"copied:                              nix/ntrecord.nix\n" +
		"skipped:                             .envrc (first-fit, exists)\n" +
		"skipped:                             .github/dependabot.yml (not configured or mode never)\n" +
		"skipped:                             .github/pull_request_template.md (mode never)\n" +
		"Optional: review and add new Nix files to Git before using the development shell, because Nix flakes exclude untracked files: `nix/hooks.nix`, `nix/hooks/core.nix`, `nix/loader.nix`, `nix/ntrecord.nix`. Keep normal shell, direnv, SDK, extension, and client approvals.\n"
	if stdout.String() != want {
		t.Errorf("stdout =\n%s\nwant:\n%s", stdout.String(), want)
	}
	requireFileContent(t, filepath.Join(dir, ".envrc"), "custom envrc\n")
	requireFileContent(t, filepath.Join(dir, ".github/pull_request_template.md"), "custom pull request template\n")
	requireSwatchContent(t, dir, "SUPPORT.md")
}

func TestRunAlterRecut(t *testing.T) {
	dir := setupSwatchCommandTest(t)

	var stdout, stderr strings.Builder
	code := run([]string{"alter", "--recut", "--format=plain"}, &stdout, &stderr)

	if code != 0 {
		t.Fatalf("run() = %d, want 0; stderr: %s", code, stderr.String())
	}
	want := "copied:                              SUPPORT.md\n" +
		"copied:                              just/loader.just\n" +
		"copied:                              just/tailor.just\n" +
		"copied:                              nix/hooks.nix\n" +
		"copied:                              nix/hooks/core.nix\n" +
		"copied:                              nix/loader.nix\n" +
		"copied:                              nix/ntrecord.nix\n" +
		"overwritten:                         .envrc\n" +
		"skipped:                             .github/dependabot.yml (not configured or mode never)\n" +
		"skipped:                             .github/pull_request_template.md (mode never)\n" +
		"Optional: review and add new Nix files to Git before using the development shell, because Nix flakes exclude untracked files: `nix/hooks.nix`, `nix/hooks/core.nix`, `nix/loader.nix`, `nix/ntrecord.nix`. Keep normal shell, direnv, SDK, extension, and client approvals.\n"
	if stdout.String() != want {
		t.Errorf("stdout =\n%s\nwant:\n%s", stdout.String(), want)
	}
	requireSwatchContent(t, dir, ".envrc")
	requireFileContent(t, filepath.Join(dir, ".github/pull_request_template.md"), "custom pull request template\n")
	requireSwatchContent(t, dir, "SUPPORT.md")
}

func TestRunAlterMalformedConfigError(t *testing.T) {
	ghfake.FakeAuth(t, "gho_test")
	ghfake.FakeNoRepo(t)

	dir := t.TempDir()
	testutil.WriteConfig(t, dir, "unknown: true\n")
	t.Chdir(dir)

	err := runAlter(alter.DryRun, io.Discard, io.Discard)
	if err == nil {
		t.Fatal("runAlter() expected error, got nil")
	}
	if !strings.Contains(err.Error(), `unrecognised top-level setting "unknown"`) {
		t.Errorf("error = %q, want underlying config error", err.Error())
	}
	if !strings.Contains(err.Error(), "Run 'tailor fit <path>' to create a valid configuration") {
		t.Errorf("error = %q, want fit guidance", err.Error())
	}
}

func TestMeasurePythonPolicyStatus(t *testing.T) {
	for _, tc := range []struct {
		name, policy, destination, status string
	}{
		{"equivalent", "[tool.ruff]\n", "ruff.toml", "present"},
		{"conflicting-formatter", "[tool.black]\n", "ruff.toml", "warning"},
		{"conflicting-types", "[tool.mypy]\n", "pyrightconfig.json", "warning"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "adoption required")
			if err := os.Mkdir(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			for name, body := range map[string]string{
				".tailor.yml":    "languages:\n  python: true\nswatches: []\n",
				"pyproject.toml": tc.policy,
			} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			t.Chdir(dir)
			var stdout, stderr strings.Builder
			cmd := MeasureCmd{output: output.New(&stdout, &stderr, output.Plain)}
			if err := cmd.Run(); err != nil {
				t.Fatal(err)
			}
			want := fmt.Sprintf("%-16s%s ", tc.status+":", tc.destination)
			if !strings.Contains(stdout.String(), want) {
				t.Fatalf("output missing %q:\n%s", want, stdout.String())
			}
		})
	}
}

func TestMeasurePythonPolicyDestination(t *testing.T) {
	for _, name := range []string{"ruff.toml", "pyrightconfig.json"} {
		for _, kind := range []string{"missing", "regular", "directory", "symlink", "dangling"} {
			t.Run(name+"/"+kind, func(t *testing.T) {
				dir := t.TempDir()
				if err := os.WriteFile(filepath.Join(dir, ".tailor.yml"), []byte("languages:\n  python: true\nswatches: []\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				path := filepath.Join(dir, name)
				target := filepath.Join(t.TempDir(), "policy")
				if kind != "dangling" {
					if err := os.WriteFile(target, []byte("unchanged"), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				want := "warning"
				switch kind {
				case "missing":
					want = "missing"
				case "regular":
					want = "present"
					if err := os.WriteFile(path, []byte("{}"), 0o644); err != nil {
						t.Fatal(err)
					}
				case "directory":
					if err := os.Mkdir(path, 0o755); err != nil {
						t.Fatal(err)
					}
				default:
					if err := os.Symlink(target, path); err != nil {
						t.Skipf("Symlink unavailable: %v", err)
					}
				}
				before, _ := os.Lstat(path)
				t.Chdir(dir)
				var stdout, stderr strings.Builder
				cmd := MeasureCmd{output: output.New(&stdout, &stderr, output.Plain)}
				if err := cmd.Run(); err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(stdout.String(), fmt.Sprintf("%-16s%s", want+":", name)) {
					t.Fatalf("expected %s for %s:\n%s", want, name, stdout.String())
				}
				if want == "warning" && !strings.Contains(stdout.String(), "replace it with a regular file") {
					t.Fatalf("missing repair guidance:\n%s", stdout.String())
				}
				after, err := os.Lstat(path)
				if kind == "missing" {
					if !os.IsNotExist(err) {
						t.Fatalf("measure created destination: %v", err)
					}
				} else if err != nil || !os.SameFile(before, after) || before.Mode() != after.Mode() {
					t.Fatalf("measure changed destination: %v", err)
				}
				if kind == "symlink" || kind == "dangling" {
					if link, err := os.Readlink(path); err != nil || link != target {
						t.Fatalf("measure changed symlink: %q, %v", link, err)
					}
				}
				if kind == "regular" {
					if body, err := os.ReadFile(path); err != nil || string(body) != "{}" {
						t.Fatalf("measure changed policy: %q, %v", body, err)
					}
				}
				body, err := os.ReadFile(target)
				if kind == "dangling" {
					if !os.IsNotExist(err) {
						t.Fatalf("measure created symlink target: %v", err)
					}
				} else if err != nil || string(body) != "unchanged" {
					t.Fatalf("measure changed target: %q, %v", body, err)
				}
			})
		}
	}
}

func TestMeasurePythonPolicyInspectionError(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		".tailor.yml":           "languages:\n  python: true\nswatches: []\n",
		"nested/pyproject.toml": "[tool.ruff\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	var stdout, stderr strings.Builder
	cmd := MeasureCmd{output: output.New(&stdout, &stderr, output.Plain)}
	if err := cmd.Run(); err != nil {
		t.Fatalf("health warning must not fail measure: %v", err)
	}
	for _, want := range []string{
		fmt.Sprintf("%-16s%s", "warning:", "README.md"),
		fmt.Sprintf("%-16s%s", "missing:", "LICENSE"),
		fmt.Sprintf("%-16s%s", "warning:", "ruff.toml"),
		fmt.Sprintf("%-16s%s", "warning:", "pyrightconfig.json"),
		fmt.Sprintf("reading Python policy %q", filepath.Join(dir, "nested", "pyproject.toml")),
		"not-configured:",
	} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("output missing %q:\n%s", want, stdout.String())
		}
	}
	for _, name := range []string{"ruff.toml", "pyrightconfig.json"} {
		if strings.Contains(stdout.String(), fmt.Sprintf("%-16s%s", "present:", name)) {
			t.Errorf("failed inspection reported %s as present", name)
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		name, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		before, ok := files[filepath.ToSlash(name)]
		if !ok {
			t.Errorf("measure created %s", name)
		}
		after, err := root.ReadFile(name)
		if err != nil {
			return err
		}
		if string(after) != before {
			t.Errorf("measure changed %s", name)
		}
		delete(files, filepath.ToSlash(name))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(files) != 0 {
		t.Errorf("measure removed files: %v", files)
	}
}

func TestMeasureCmdRejectsMalformedConfig(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".tailor.yml"), []byte("languages: [\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	var stdout, stderr strings.Builder
	cmd := MeasureCmd{output: output.New(&stdout, &stderr, output.Plain)}
	if err := cmd.Run(); err == nil || !strings.Contains(err.Error(), "loading config:") {
		t.Fatalf("expected fatal configuration error, got %v", err)
	}
	if stdout.Len() != 0 {
		t.Fatalf("invalid configuration produced a health report: %s", stdout.String())
	}
}

func TestMeasureCmdRejectsInvalidConfigPath(t *testing.T) {
	tests := []struct {
		name   string
		create func(t *testing.T, path string)
	}{
		{
			name: "directory",
			create: func(t *testing.T, path string) {
				t.Helper()
				if err := os.Mkdir(path, 0o755); err != nil {
					t.Fatalf("Mkdir: %v", err)
				}
			},
		},
		{
			name: "broken symlink",
			create: func(t *testing.T, path string) {
				t.Helper()
				if err := os.Symlink(filepath.Join(filepath.Dir(path), "missing.yml"), path); err != nil {
					t.Skipf("Symlink unavailable: %v", err)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			tt.create(t, filepath.Join(dir, ".tailor.yml"))
			t.Chdir(dir)

			err := (&MeasureCmd{}).Run()
			want := "loading config: reading config: .tailor.yml is not a regular file"
			if err == nil || err.Error() != want {
				t.Fatalf("MeasureCmd.Run() error = %v, want %q", err, want)
			}
		})
	}
}

func TestDocketAuthenticated(t *testing.T) {
	ghfake.FakeAuth(t, "gho_test")
	ghfake.FakeRepo(t, "octocat", "my-project")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/user"):
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]string{"login": "octocat"})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)

	cmd := DocketCmd{client: testutil.NewTestClient(t, srv)}
	if err := cmd.Run(); err != nil {
		t.Fatalf("DocketCmd.Run() error: %v", err)
	}
}

func TestDocketNotAuthenticated(t *testing.T) {
	ghfake.FakeAuth(t, "")
	ghfake.FakeNoRepo(t)

	cmd := DocketCmd{}
	if err := cmd.Run(); err != nil {
		t.Fatalf("DocketCmd.Run() error: %v", err)
	}
}

func TestRunNoArguments(t *testing.T) {
	var stdout, stderr strings.Builder

	code := run(nil, &stdout, &stderr)

	if code != 80 {
		t.Errorf("run() = %d, want 80", code)
	}
	if !strings.Contains(stderr.String(), "expected one of") {
		t.Errorf("stderr = %q, want missing-command error", stderr.String())
	}
	if !strings.Contains(stdout.String(), "Usage: tailor") {
		t.Errorf("stdout = %q, want usage output", stdout.String())
	}
}

func TestRunHelp(t *testing.T) {
	var stdout, stderr strings.Builder

	code := run([]string{"--help"}, &stdout, &stderr)

	if code != 0 {
		t.Errorf("run() = %d, want 0", code)
	}
	if !strings.Contains(stdout.String(), "Usage: tailor") {
		t.Errorf("stdout = %q, want usage output", stdout.String())
	}
	if !strings.Contains(stdout.String(), "Bespoke project templates for GitHub repositories.") {
		t.Errorf("stdout = %q, want description", stdout.String())
	}
	for _, command := range []string{"fit", "alter", "baste", "revert", "measure", "docket"} {
		if !strings.Contains(stdout.String(), command) {
			t.Errorf("stdout missing command %q", command)
		}
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want empty", stderr.String())
	}
}

func TestRunVersion(t *testing.T) {
	var stdout, stderr strings.Builder

	code := run([]string{"--version"}, &stdout, &stderr)

	if code != 0 {
		t.Errorf("run() = %d, want 0", code)
	}
	if stdout.String() != version+"\n" {
		t.Errorf("stdout = %q, want %q", stdout.String(), version+"\n")
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want empty", stderr.String())
	}
}

func TestRunUnknownFlag(t *testing.T) {
	var stdout, stderr strings.Builder

	code := run([]string{"--bogus"}, &stdout, &stderr)

	if code != 80 {
		t.Errorf("run() = %d, want 80", code)
	}
	if !strings.Contains(stderr.String(), "unknown flag --bogus") {
		t.Errorf("stderr = %q, want unknown flag error", stderr.String())
	}
}

func TestRunBasteUsesCommandWriters(t *testing.T) {
	ghfake.FakeAuth(t, "gho_test")
	ghfake.FakeNoRepo(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/user") {
			fmt.Fprint(w, `{"login":"octocat"}`)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)
	restore := gh.SetNewRESTClientFunc(func(string) (*api.RESTClient, error) {
		return testutil.NewTestClient(t, srv), nil
	})
	t.Cleanup(restore)

	dir := t.TempDir()
	configYAML := "license: none\nswatches:\n  - path: .gitignore\n    alteration: first-fit\n"
	testutil.WriteConfig(t, dir, configYAML)
	t.Chdir(dir)

	var stdout, stderr strings.Builder
	code := run([]string{"baste"}, &stdout, &stderr)

	if code != 0 {
		t.Fatalf("run() = %d, want 0; stderr: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), ".gitignore: would copy\n") {
		t.Errorf("stdout = %q, want .gitignore preview", stdout.String())
	}
	if !strings.HasPrefix(stderr.String(), "No licence file found and no licence configured.") {
		t.Errorf("stderr = %q, want missing licence warning", stderr.String())
	}
}

func TestQuietBasteKeepsWarningAndUnknownInspection(t *testing.T) {
	fakeNoRepoAuth(t)
	dir := t.TempDir()
	files := map[string]string{
		".tailor.yml": "license: none\nswatches: []\n",
		"justfile":    "import env('JUST_IMPORT')\n",
	}
	for name, content := range files {
		testutil.WriteFile(t, dir, name, content)
	}
	t.Chdir(dir)
	for _, format := range []string{"auto", "plain"} {
		t.Run(format, func(t *testing.T) {
			var stdout, stderr strings.Builder
			code := run([]string{"baste", "--quiet", "--format=" + format}, &stdout, &stderr)
			if code != 0 {
				t.Fatalf("exit %d, stderr: %s", code, stderr.String())
			}
			const warning = "No licence file found and no licence configured."
			if !strings.Contains(stderr.String(), warning) || strings.Contains(stdout.String(), warning) {
				t.Fatalf("warning streams: stdout=%q stderr=%q", stdout.String(), stderr.String())
			}
			got := stdout.String()
			if !strings.Contains(got, "Verify `import 'just/loader.just'` in `justfile`") || !strings.Contains(got, "alteration") {
				t.Fatalf("quiet omitted totals or verification: %s", got)
			}
			for _, unwanted := range []string{"Add `import", "Review the preview", "No changes needed.", "Planned changes", "\x1b"} {
				if strings.Contains(got, unwanted) {
					t.Errorf("quiet contains %q: %s", unwanted, got)
				}
			}
			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != len(files) {
				t.Fatalf("preview changed the tree: %v", entries)
			}
			for name, want := range files {
				got, err := os.ReadFile(filepath.Join(dir, name))
				if err != nil || string(got) != want {
					t.Fatalf("preview changed %s: %q, %v", name, got, err)
				}
			}
		})
	}
}

func TestFitAuthFailure(t *testing.T) {
	ghfake.FakeAuth(t, "")

	dir := filepath.Join(t.TempDir(), "auth-fail")

	cmd := FitCmd{Path: dir, License: "BlueOak-1.0.0"}
	err := cmd.Run()
	if err == nil {
		t.Fatal("Run() expected error, got nil")
	}

	wantMsg := "tailor requires GitHub authentication. Set the GH_TOKEN or GITHUB_TOKEN environment variable, or run 'gh auth login'"
	if !strings.Contains(err.Error(), wantMsg) {
		t.Errorf("error = %q, want substring %q", err.Error(), wantMsg)
	}

	// Auth failure stops before project directory creation.
	if _, statErr := os.Stat(dir); statErr == nil {
		t.Error("directory was created despite auth failure")
	}
}

func TestFitInvalidTokenFailure(t *testing.T) {
	ghfake.FakeAuth(t, "gho_invalid")
	ghfake.FakeUserAPI(t, http.StatusUnauthorized, "")

	dir := filepath.Join(t.TempDir(), "invalid-token")

	cmd := FitCmd{Path: dir, License: "BlueOak-1.0.0"}
	err := cmd.Run()
	if err == nil {
		t.Fatal("Run() expected error, got nil")
	}
	if !strings.Contains(err.Error(), "verifying GitHub authentication") {
		t.Errorf("error = %q, want substring %q", err.Error(), "verifying GitHub authentication")
	}

	// Token verification failure stops before project directory creation.
	if _, statErr := os.Stat(dir); statErr == nil {
		t.Error("directory was created despite invalid token")
	}
}

func initGitTestDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	cmd := exec.CommandContext(t.Context(), "git", "init", "-b", "main")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	return dir
}

// TestRunRevertCLI verifies T4: tailor revert CLI flags, auth checks, missing-snapshot error,
// and end-to-end --dry-run and apply execution.
func TestRunRevertCLI(t *testing.T) {
	t.Run("help documents --dry-run", func(t *testing.T) {
		var stdout, stderr strings.Builder
		code := run([]string{"revert", "--help"}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("run() = %d, want 0; stderr: %s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "--dry-run") {
			t.Errorf("revert help missing --dry-run:\n%s", stdout.String())
		}
	})

	t.Run("missing auth fails before loading snapshot", func(t *testing.T) {
		ghfake.FakeAuth(t, "")
		ghfake.FakeRepo(t, "acme", "widget")
		dir := initGitTestDir(t)
		t.Chdir(dir)

		var stdout, stderr strings.Builder
		code := run([]string{"revert"}, &stdout, &stderr)
		if code == 0 {
			t.Fatal("expected non-zero exit without auth")
		}
		if !strings.Contains(stderr.String(), "tailor requires GitHub authentication") {
			t.Errorf("stderr = %q, want missing auth message", stderr.String())
		}
	})

	t.Run("invalid token fails during API auth verification", func(t *testing.T) {
		ghfake.FakeAuth(t, "gho_invalid")
		ghfake.FakeUserAPI(t, http.StatusUnauthorized, "")
		ghfake.FakeRepo(t, "acme", "widget")
		dir := initGitTestDir(t)
		t.Chdir(dir)

		var stdout, stderr strings.Builder
		code := run([]string{"revert"}, &stdout, &stderr)
		if code == 0 {
			t.Fatal("expected non-zero exit with invalid token")
		}
		if !strings.Contains(stderr.String(), "verifying GitHub authentication") {
			t.Errorf("stderr = %q, want auth verification error", stderr.String())
		}
	})

	t.Run("missing snapshot returns clean error without misleading stdout", func(t *testing.T) {
		ghfake.FakeAuth(t, "gho_test")
		ghfake.FakeUserAPI(t, http.StatusOK, "octocat")
		ghfake.FakeRepo(t, "acme", "widget")
		dir := initGitTestDir(t)
		t.Chdir(dir)

		var stdout, stderr strings.Builder
		code := run([]string{"revert", "--dry-run"}, &stdout, &stderr)
		if code == 0 {
			t.Fatal("expected non-zero exit without snapshot")
		}
		if !strings.Contains(stderr.String(), "no pre-apply snapshot found") {
			t.Errorf("stderr = %q, want missing snapshot error", stderr.String())
		}
		if strings.Contains(stdout.String(), "No changes needed.") {
			t.Errorf("stdout unexpectedly printed No changes needed on error: %q", stdout.String())
		}
	})

	t.Run("dry-run and apply round-trip after alter capture", func(t *testing.T) {
		ghfake.FakeAuth(t, "gho_test")
		ghfake.FakeRepo(t, "acme", "widget")
		dir := initGitTestDir(t)
		t.Chdir(dir)

		immutableEnabled := false
		mutatingDuringDryRun := 0
		inDryRun := false
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if inDryRun && r.Method != http.MethodGet {
				mutatingDuringDryRun++
			}
			w.Header().Set("Content-Type", "application/json")
			switch {
			case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/user"):
				fmt.Fprint(w, `{"login":"octocat"}`)
			case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/repos/acme/widget/immutable-releases"):
				fmt.Fprintf(w, `{"enabled":%t,"enforced_by_owner":false}`, immutableEnabled)
			case r.Method == http.MethodPut && strings.HasSuffix(r.URL.Path, "/repos/acme/widget/immutable-releases"):
				immutableEnabled = true
				w.WriteHeader(http.StatusNoContent)
			case r.Method == http.MethodDelete && strings.HasSuffix(r.URL.Path, "/repos/acme/widget/immutable-releases"):
				immutableEnabled = false
				w.WriteHeader(http.StatusNoContent)
			default:
				t.Errorf("unexpected API request: %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		t.Cleanup(srv.Close)
		restore := gh.SetNewRESTClientFunc(func(string) (*api.RESTClient, error) {
			return testutil.NewTestClient(t, srv), nil
		})
		t.Cleanup(restore)

		// Capture a real pre-apply snapshot using alter.
		testutil.WriteConfig(t, dir, "license: none\nimmutable_releases:\n  enabled: true\nswatches: []\n")
		var alterOut, alterErr strings.Builder
		if code := run([]string{"alter", "--format=plain"}, &alterOut, &alterErr); code != 0 {
			t.Fatalf("alter exit = %d, stderr: %s", code, alterErr.String())
		}
		if !immutableEnabled {
			t.Fatal("expected alter to enable immutable_releases")
		}

		// Preview revert with --dry-run.
		inDryRun = true
		var dryOut, dryErr strings.Builder
		if code := run([]string{"revert", "--dry-run", "--format=plain"}, &dryOut, &dryErr); code != 0 {
			t.Fatalf("revert --dry-run exit = %d, stderr: %s", code, dryErr.String())
		}
		inDryRun = false
		if mutatingDuringDryRun != 0 {
			t.Fatalf("mutating requests during --dry-run = %d, want 0", mutatingDuringDryRun)
		}
		if !immutableEnabled {
			t.Fatal("--dry-run mutated immutable_releases")
		}
		if !strings.Contains(dryOut.String(), "would set:                           immutable_releases.enabled = false") {
			t.Errorf("dry-run stdout = %q", dryOut.String())
		}
		if !strings.Contains(dryErr.String(), "does not unlock already-published releases") {
			t.Errorf("dry-run stderr missing immutable_releases warning: %q", dryErr.String())
		}

		// Apply revert.
		var revOut, revErr strings.Builder
		if code := run([]string{"revert", "--format=plain"}, &revOut, &revErr); code != 0 {
			t.Fatalf("revert exit = %d, stderr: %s", code, revErr.String())
		}
		if immutableEnabled {
			t.Fatal("expected revert to restore immutable_releases to false")
		}
		if !strings.Contains(revOut.String(), "set:                                 immutable_releases.enabled = false") {
			t.Errorf("revert stdout = %q", revOut.String())
		}
	})
}
