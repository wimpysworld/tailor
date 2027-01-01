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
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/cli/go-gh/v2/pkg/api"
	"github.com/cli/go-gh/v2/pkg/repository"
	"github.com/wimpysworld/tailor/internal/alter"
	"github.com/wimpysworld/tailor/internal/config"
	"github.com/wimpysworld/tailor/internal/gh"
	"github.com/wimpysworld/tailor/internal/ghfake"
	"github.com/wimpysworld/tailor/internal/model"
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
		"pull_request_creation_policy: all",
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

// unlistedGuidance names the default files that the setupSwatchCommandTest configuration leaves out.
const unlistedGuidance = "Optional: `.tailor.yml` does not list these Tailor files: `SECURITY.md`, `CODE_OF_CONDUCT.md`, `CONTRIBUTING.md`, `.github/ISSUE_TEMPLATE/bug_report.yml`, `.github/ISSUE_TEMPLATE/feature_request.yml`. Add each file under `swatches` with `always` to use it, or with `never` to hide this message.\n"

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
		"Optional: review and add new Nix files to Git before using the development shell, because Nix flakes exclude untracked files: `nix/hooks.nix`, `nix/hooks/core.nix`, `nix/loader.nix`, `nix/ntrecord.nix`. Keep normal shell, direnv, SDK, extension, and client approvals.\n" +
		unlistedGuidance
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
		"Optional: review and add new Nix files to Git before using the development shell, because Nix flakes exclude untracked files: `nix/hooks.nix`, `nix/hooks/core.nix`, `nix/loader.nix`, `nix/ntrecord.nix`. Keep normal shell, direnv, SDK, extension, and client approvals.\n" +
		unlistedGuidance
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
		"Optional: review and add new Nix files to Git before using the development shell, because Nix flakes exclude untracked files: `nix/hooks.nix`, `nix/hooks/core.nix`, `nix/loader.nix`, `nix/ntrecord.nix`. Keep normal shell, direnv, SDK, extension, and client approvals.\n" +
		unlistedGuidance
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
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not available")
	}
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
		dir := t.TempDir()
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
		dir := t.TempDir()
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

func fakeImportAPI(t *testing.T, overrides map[string]http.HandlerFunc) {
	t.Helper()
	ghfake.FakeAuth(t, "gho_test")
	ghfake.FakeRepo(t, "octocat", "my-project")

	defaults := map[string]http.HandlerFunc{
		"/user": func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprint(w, `{"login":"octocat"}`)
		},
		"/repos/octocat/my-project": func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprint(w, `{
				"private": false,
				"description": "Live repo description",
				"homepage": "https://example.com",
				"has_wiki": false,
				"has_discussions": true,
				"has_projects": true,
				"has_issues": true,
				"pull_request_creation_policy": "collaborators_only",
				"allow_merge_commit": true,
				"allow_squash_merge": true,
				"allow_rebase_merge": false,
				"squash_merge_commit_title": "COMMIT_OR_PR_TITLE",
				"squash_merge_commit_message": "COMMIT_MESSAGES",
				"merge_commit_title": "MERGE_MESSAGE",
				"merge_commit_message": "PR_TITLE",
				"delete_branch_on_merge": false,
				"allow_update_branch": false,
				"allow_auto_merge": false,
				"web_commit_signoff_required": true,
				"topics": ["go", "cli"],
				"permissions": {"admin": true},
				"security_and_analysis": {
					"secret_scanning": {"status": "enabled"},
					"secret_scanning_push_protection": {"status": "disabled"},
					"secret_scanning_non_provider_patterns": {"status": "disabled"}
				}
			}`)
		},
		"/repos/octocat/my-project/actions/permissions/workflow": func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprint(w, `{"default_workflow_permissions":"write","can_approve_pull_request_reviews":true}`)
		},
		"/repos/octocat/my-project/private-vulnerability-reporting": func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprint(w, `{"enabled":false}`)
		},
		"/repos/octocat/my-project/vulnerability-alerts": func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"message":"Not Found"}`)
		},
		"/repos/octocat/my-project/automated-security-fixes": func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprint(w, `{"enabled":false}`)
		},
		"/repos/octocat/my-project/immutable-releases": func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprint(w, `{"enabled":true,"enforced_by_owner":false}`)
		},
		"/repos/octocat/my-project/actions/permissions": func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprint(w, `{"enabled":true,"allowed_actions":"selected","sha_pinning_required":true}`)
		},
		"/repos/octocat/my-project/actions/permissions/selected-actions": func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprint(w, `{"github_owned_allowed":true,"verified_allowed":false,"patterns_allowed":["actions/*"]}`)
		},
		"/repos/octocat/my-project/actions/permissions/artifact-and-log-retention": func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprint(w, `{"days":30,"maximum_allowed_days":90}`)
		},
		"/repos/octocat/my-project/actions/permissions/fork-pr-contributor-approval": func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprint(w, `{"approval_policy":"first_time_contributors"}`)
		},
		"/repos/octocat/my-project/code-scanning/default-setup": func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprint(w, `{"state":"configured","query_suite":"extended","threat_model":"remote","languages":["go","actions"]}`)
		},
		"/repos/octocat/my-project/code-quality/setup": func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprint(w, `{"state":"configured","languages":["go"]}`)
		},
		"/repos/octocat/my-project/rulesets": func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprint(w, `[{"id":42,"name":"Tailor","target":"branch","source_type":"Repository"}]`)
		},
		"/repos/octocat/my-project/rulesets/42": func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprint(w, `{
				"enforcement": "active",
				"bypass_actors": [{"actor_id": 5, "actor_type": "RepositoryRole", "bypass_mode": "always"}],
				"conditions": {"ref_name": {"include": ["~DEFAULT_BRANCH"], "exclude": ["refs/heads/release/*"]}},
				"rules": [
					{"type": "deletion"},
					{"type": "non_fast_forward"},
					{"type": "pull_request", "parameters": {
						"required_approving_review_count": 1,
						"dismiss_stale_reviews_on_push": true,
						"require_code_owner_review": false,
						"require_last_push_approval": false,
						"required_review_thread_resolution": true,
						"require_extra_approval_for_unattributed_changes": false,
						"allowed_merge_methods": ["squash", "merge"]
					}},
					{"type": "required_status_checks", "parameters": {
						"strict_required_status_checks_policy": true,
						"do_not_enforce_on_create": false,
						"required_status_checks": [{"context": "build", "integration_id": 15368}]
					}}
				]
			}`)
		},
		"/repos/octocat/my-project/labels": func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprint(w, `[{"name":"custom","color":"112233","description":"Custom live label"}]`)
		},
		"/repos/octocat/my-project/actions/variables": func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprint(w, `{"total_count":1,"variables":[{"name":"DEPLOY_REGION","value":"eu-west-2"}]}`)
		},
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if handler, ok := overrides[r.URL.Path]; ok {
			handler(w, r)
			return
		}
		if handler, ok := defaults[r.URL.Path]; ok {
			handler(w, r)
			return
		}
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, `{"message":"Not Found"}`)
	}))
	t.Cleanup(srv.Close)

	restore := gh.SetNewRESTClientFunc(func(string) (*api.RESTClient, error) {
		return testutil.NewTestClient(t, srv), nil
	})
	t.Cleanup(restore)
}

func TestFitImportEndToEndRoundTrip(t *testing.T) {
	fakeImportAPI(t, nil)

	dir := t.TempDir()
	var stdout, stderr strings.Builder
	if code := run([]string{"fit", dir, "--import", "--license=none"}, &stdout, &stderr); code != 0 {
		t.Fatalf("fit --import = %d, stderr: %s", code, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("unexpected warnings on stderr:\n%s", stderr.String())
	}

	cfg, err := config.Load(dir)
	if err != nil {
		t.Fatalf("config.Load() error: %v", err)
	}
	testutil.AssertPtrEqual(t, cfg.Repository.Description, new("Live repo description"), "description")
	testutil.AssertPtrEqual(t, cfg.Repository.Homepage, new("https://example.com"), "homepage")
	if cfg.InferredHomepage != "https://example.com" || cfg.HomepageDeclared() {
		t.Fatalf("InferredHomepage = %q, HomepageDeclared = %v", cfg.InferredHomepage, cfg.HomepageDeclared())
	}
	testutil.AssertPtrEqual(t, cfg.Repository.PullRequestCreationPolicy, new("collaborators_only"), "pull_request_creation_policy")
	testutil.AssertPtrEqual(t, cfg.Repository.AllowMergeCommit, new(true), "allow_merge_commit")
	testutil.AssertPtrEqual(t, cfg.Repository.MergeCommitTitle, new("MERGE_MESSAGE"), "merge_commit_title")
	testutil.AssertPtrEqual(t, cfg.Repository.DefaultWorkflowPermissions, new("write"), "default_workflow_permissions")
	testutil.AssertPtrEqual(t, cfg.ImmutableReleases.Enabled, new(true), "immutable_releases.enabled")
	testutil.AssertPtrEqual(t, cfg.Actions.AllowedActions, new("selected"), "actions.allowed_actions")
	testutil.AssertPtrEqual(t, cfg.Actions.ArtifactAndLogRetention.Days, new(30), "actions.artifact_and_log_retention.days")
	testutil.AssertPtrEqual(t, cfg.Actions.ForkPRContributorApproval.ApprovalPolicy, new("first_time_contributors"), "actions.fork_pr_contributor_approval")
	testutil.AssertPtrEqual(t, cfg.CodeScanning.QuerySuite, new("extended"), "code_scanning.query_suite")
	if cfg.CodeScanning.Languages == nil || len(*cfg.CodeScanning.Languages) != 0 {
		t.Fatalf("code_scanning.languages = %v, want empty slice", cfg.CodeScanning.Languages)
	}
	testutil.AssertPtrEqual(t, cfg.CodeQuality.State, new("configured"), "code_quality.state")
	if cfg.CodeQuality.Languages == nil || len(*cfg.CodeQuality.Languages) != 0 {
		t.Fatalf("code_quality.languages = %v, want empty slice", cfg.CodeQuality.Languages)
	}
	if cfg.Ruleset == nil || cfg.Ruleset.Rules == nil || cfg.Ruleset.Rules.PullRequest == nil {
		t.Fatalf("ruleset not imported: %+v", cfg.Ruleset)
	}
	wantLabels := []model.LabelEntry{{Name: "custom", Color: "112233", Description: "Custom live label"}}
	if !reflect.DeepEqual(cfg.Labels, wantLabels) {
		t.Fatalf("Labels = %+v, want %+v", cfg.Labels, wantLabels)
	}
	wantVars := []model.VariableEntry{{Name: "DEPLOY_REGION", Value: new("eu-west-2")}}
	if !reflect.DeepEqual(cfg.Variables, wantVars) {
		t.Fatalf("Variables = %+v, want %+v", cfg.Variables, wantVars)
	}

	// Immediate baste round-trip must succeed with no planned remote changes.
	t.Chdir(dir)
	var basteOut, basteErr strings.Builder
	if code := run([]string{"baste", "--format=plain"}, &basteOut, &basteErr); code != 0 {
		t.Fatalf("baste = %d, stderr: %s", code, basteErr.String())
	}
	for line := range strings.Lines(basteOut.String()) {
		trimmed := strings.TrimSpace(line)
		for _, unexpected := range []string{"would set:", "would create:", "would skip"} {
			if strings.Contains(trimmed, unexpected) {
				t.Errorf("baste reported unexpected remote change %q:\n%s", unexpected, basteOut.String())
			}
		}
		if strings.HasPrefix(trimmed, "would update:") && !strings.HasSuffix(trimmed, ".tailor.yml") {
			t.Errorf("baste reported unexpected remote update %q:\n%s", trimmed, basteOut.String())
		}
	}
}

func TestFitImportPartialAccessAndUnimportableValues(t *testing.T) {
	fakeImportAPI(t, map[string]http.HandlerFunc{
		"/repos/octocat/my-project": func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprint(w, `{
				"private": false,
				"description": "Live desc",
				"homepage": "https://example.com",
				"has_wiki": false,
				"allow_merge_commit": false,
				"allow_squash_merge": true,
				"allow_rebase_merge": true,
				"squash_merge_commit_title": "PR_TITLE",
				"squash_merge_commit_message": "PR_BODY",
				"merge_commit_title": "",
				"merge_commit_message": "",
				"topics": [],
				"permissions": {"admin": false}
			}`)
		},
		"/repos/octocat/my-project/vulnerability-alerts": func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		},
		"/repos/octocat/my-project/immutable-releases": func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprint(w, `{"message":"Resource not accessible"}`)
		},
		"/repos/octocat/my-project/actions/permissions/selected-actions": func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprint(w, `{"message":"Resource not accessible"}`)
		},
		"/repos/octocat/my-project/actions/permissions/artifact-and-log-retention": func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprint(w, `{"days":400,"maximum_allowed_days":400}`)
		},
		"/repos/octocat/my-project/code-quality/setup": func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"message":"Not Found"}`)
		},
		"/repos/octocat/my-project/rulesets/42": func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprint(w, `{"enforcement":"evaluate","bypass_actors":[],"conditions":{"ref_name":{"include":["~DEFAULT_BRANCH"],"exclude":[]}},"rules":[]}`)
		},
		"/repos/octocat/my-project/labels": func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprint(w, `[{"name":"valid","color":"112233","description":"Valid"},{"name":"empty-desc","color":"445566","description":""}]`)
		},
		"/repos/octocat/my-project/actions/variables": func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprint(w, `{"total_count":0,"variables":[]}`)
		},
	})

	dir := t.TempDir()
	var stdout, stderr strings.Builder
	if code := run([]string{"fit", dir, "--import", "--description=Flag override"}, &stdout, &stderr); code != 0 {
		t.Fatalf("fit --import = %d, stderr: %s", code, stderr.String())
	}

	// 7 warnings: security_and_analysis, immutable_releases, selected-actions,
	// retention days 400, code_quality 404, evaluate ruleset, empty-desc label.
	warningLines := strings.Split(strings.TrimSpace(stderr.String()), "\n")
	if len(warningLines) != 7 {
		t.Fatalf("stderr warning count = %d, want 7:\n%s", len(warningLines), stderr.String())
	}
	for _, line := range warningLines {
		if !strings.HasPrefix(line, "warning: ") {
			t.Errorf("stderr line missing warning prefix: %q", line)
		}
	}

	cfg, err := config.Load(dir)
	if err != nil {
		t.Fatalf("config.Load() error: %v", err)
	}
	testutil.AssertPtrEqual(t, cfg.Repository.Description, new("Flag override"), "description")
	if cfg.InferredHomepage != "https://example.com" || cfg.HomepageDeclared() {
		t.Fatalf("InferredHomepage = %q, HomepageDeclared = %v", cfg.InferredHomepage, cfg.HomepageDeclared())
	}
	if cfg.Repository.PullRequestCreationPolicy != nil || cfg.Repository.MergeCommitTitle != nil || cfg.Repository.MergeCommitMessage != nil {
		t.Fatalf("empty repository enums not omitted: %+v", cfg.Repository)
	}
	if cfg.Repository.SecretScanning != nil || cfg.ImmutableReleases != nil ||
		cfg.CodeQuality != nil || cfg.Ruleset != nil || cfg.Variables != nil {
		t.Fatalf("blocked or empty sections fell back to defaults: %+v", cfg)
	}
	if cfg.Actions == nil || cfg.Actions.AllowedActions != nil || cfg.Actions.ArtifactAndLogRetention != nil {
		t.Fatalf("cfg.Actions = %+v, want AllowedActions and Retention nil with remaining fields preserved", cfg.Actions)
	}
	testutil.AssertPtrEqual(t, cfg.Actions.Enabled, new(true), "actions.enabled")
	testutil.AssertPtrEqual(t, cfg.Actions.ForkPRContributorApproval.ApprovalPolicy, new("first_time_contributors"), "actions.fork_pr_contributor_approval")
	wantLabels := []model.LabelEntry{{Name: "valid", Color: "112233", Description: "Valid"}}
	if !reflect.DeepEqual(cfg.Labels, wantLabels) {
		t.Fatalf("Labels = %+v, want %+v", cfg.Labels, wantLabels)
	}
}

func TestFitImportAllActionsBlockedOmitsSection(t *testing.T) {
	forbidden := func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"message":"Resource not accessible"}`)
	}
	fakeImportAPI(t, map[string]http.HandlerFunc{
		"/repos/octocat/my-project/actions/permissions":                              forbidden,
		"/repos/octocat/my-project/actions/permissions/artifact-and-log-retention":   forbidden,
		"/repos/octocat/my-project/actions/permissions/fork-pr-contributor-approval": forbidden,
	})

	dir := t.TempDir()
	var stdout, stderr strings.Builder
	if code := run([]string{"fit", dir, "--import"}, &stdout, &stderr); code != 0 {
		t.Fatalf("fit --import = %d, stderr: %s", code, stderr.String())
	}
	if count := strings.Count(stderr.String(), "warning: "); count != 3 {
		t.Fatalf("warning count = %d, want 3:\n%s", count, stderr.String())
	}
	cfg, err := config.Load(dir)
	if err != nil {
		t.Fatalf("config.Load() error: %v", err)
	}
	if cfg.Actions != nil {
		t.Fatalf("cfg.Actions = %+v, want nil when all Actions sub-reads are blocked", cfg.Actions)
	}
}

func TestFitImportOmittedSections(t *testing.T) {
	tests := []struct {
		name        string
		endpoint    string
		handler     http.HandlerFunc
		wantWarning string
		checkOmit   func(*testing.T, *config.Config)
	}{
		{
			name:     "variables 403 insufficient scope",
			endpoint: "/repos/octocat/my-project/actions/variables",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusForbidden)
				fmt.Fprint(w, `{"message":"Resource not accessible"}`)
			},
			wantWarning: "fetch variables: insufficient scope",
			checkOmit: func(t *testing.T, cfg *config.Config) {
				t.Helper()
				if cfg.Variables != nil {
					t.Fatalf("cfg.Variables = %+v, want nil when variables read is scope-blocked", cfg.Variables)
				}
			},
		},
		{
			name:     "variables 404 insufficient scope",
			endpoint: "/repos/octocat/my-project/actions/variables",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusNotFound)
				fmt.Fprint(w, `{"message":"Not Found"}`)
			},
			wantWarning: "fetch variables: insufficient scope",
			checkOmit: func(t *testing.T, cfg *config.Config) {
				t.Helper()
				if cfg.Variables != nil {
					t.Fatalf("cfg.Variables = %+v, want nil when variables read returns 404", cfg.Variables)
				}
			},
		},
		{
			name:     "absent Tailor ruleset",
			endpoint: "/repos/octocat/my-project/rulesets",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				fmt.Fprint(w, `[]`)
			},
			wantWarning: "ruleset: no Tailor ruleset found, omitted",
			checkOmit: func(t *testing.T, cfg *config.Config) {
				t.Helper()
				if cfg.Ruleset != nil {
					t.Fatalf("cfg.Ruleset = %+v, want nil when Tailor ruleset is absent", cfg.Ruleset)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fakeImportAPI(t, map[string]http.HandlerFunc{tt.endpoint: tt.handler})

			dir := t.TempDir()
			var stdout, stderr strings.Builder
			if code := run([]string{"fit", dir, "--import"}, &stdout, &stderr); code != 0 {
				t.Fatalf("fit --import = %d, stderr: %s", code, stderr.String())
			}
			warningLines := strings.Split(strings.TrimSpace(stderr.String()), "\n")
			if len(warningLines) != 1 || !strings.HasPrefix(warningLines[0], "warning: ") || !strings.Contains(warningLines[0], tt.wantWarning) {
				t.Fatalf("stderr = %q, want one warning containing %q", stderr.String(), tt.wantWarning)
			}
			cfg, err := config.Load(dir)
			if err != nil {
				t.Fatalf("config.Load() error: %v", err)
			}
			tt.checkOmit(t, cfg)
		})
	}
}

func TestFitImportHardErrorsDoNotWriteConfig(t *testing.T) {
	tests := []struct {
		name     string
		endpoint string
		handler  http.HandlerFunc
	}{
		{
			name:     "429 rate limit",
			endpoint: "/repos/octocat/my-project/labels",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusTooManyRequests)
				fmt.Fprint(w, `{"message":"Too Many Requests"}`)
			},
		},
		{
			name:     "403 rate limit",
			endpoint: "/repos/octocat/my-project/actions/variables",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("X-RateLimit-Remaining", "0")
				w.WriteHeader(http.StatusForbidden)
				fmt.Fprint(w, `{"message":"API rate limit exceeded"}`)
			},
		},
		{
			name:     "500 server error",
			endpoint: "/repos/octocat/my-project/code-scanning/default-setup",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusInternalServerError)
				fmt.Fprint(w, `{"message":"Internal Server Error"}`)
			},
		},
		{
			name:     "network error",
			endpoint: "/repos/octocat/my-project/labels",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				if hj, ok := w.(http.Hijacker); ok {
					conn, _, err := hj.Hijack()
					if err == nil {
						_ = conn.Close()
					}
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fakeImportAPI(t, map[string]http.HandlerFunc{tt.endpoint: tt.handler})
			dir := t.TempDir()
			var stdout, stderr strings.Builder
			if code := run([]string{"fit", dir, "--import"}, &stdout, &stderr); code == 0 {
				t.Fatalf("fit --import succeeded, want hard error for %s", tt.name)
			}
			if _, err := os.Stat(filepath.Join(dir, ".tailor.yml")); !os.IsNotExist(err) {
				t.Fatalf(".tailor.yml was written despite hard error (%s): %v", tt.name, err)
			}
		})
	}
}

func TestFitImportInvalidTargets(t *testing.T) {
	t.Run("no GitHub remote", func(t *testing.T) {
		fakeNoRepoAuth(t)
		dir := t.TempDir()
		var stdout, stderr strings.Builder
		if code := run([]string{"fit", dir, "--import"}, &stdout, &stderr); code == 0 {
			t.Fatal("fit --import succeeded without GitHub remote")
		}
		if _, err := os.Stat(filepath.Join(dir, ".tailor.yml")); !os.IsNotExist(err) {
			t.Fatalf(".tailor.yml was written without GitHub remote: %v", err)
		}
	})

	t.Run("non-existent path", func(t *testing.T) {
		fakeNoRepoAuth(t)
		dir := filepath.Join(t.TempDir(), "does-not-exist")
		var stdout, stderr strings.Builder
		if code := run([]string{"fit", dir, "--import"}, &stdout, &stderr); code == 0 {
			t.Fatal("fit --import succeeded for non-existent path")
		}
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Fatalf("directory was created for non-existent path: %v", err)
		}
	})

	t.Run("existing .tailor.yml", func(t *testing.T) {
		fakeImportAPI(t, nil)
		dir := t.TempDir()
		const original = "license: MIT\nswatches: []\n"
		testutil.WriteConfig(t, dir, original)
		var stdout, stderr strings.Builder
		if code := run([]string{"fit", dir, "--import"}, &stdout, &stderr); code == 0 {
			t.Fatal("fit --import overwrote existing .tailor.yml")
		}
		requireFileContent(t, filepath.Join(dir, ".tailor.yml"), original)
	})
}

func TestBasteDiffCLI(t *testing.T) {
	t.Run("invalid flag combinations and unsupported flags fail before auth or repo lookup", func(t *testing.T) {
		t.Cleanup(gh.SetTokenForHostFunc(func(string) (string, string) {
			t.Fatal("invalid CLI flags resolved authentication")
			return "", ""
		}))
		t.Cleanup(gh.SetCurrentRepoFunc(func(string) (repository.Repository, error) {
			t.Fatal("invalid CLI flags resolved repository context")
			return repository.Repository{}, nil
		}))
		t.Cleanup(gh.SetNewRESTClientFunc(func(string) (*api.RESTClient, error) {
			t.Fatal("invalid CLI flags created a GitHub client")
			return nil, nil
		}))

		cases := []struct {
			name    string
			args    []string
			wantErr string
		}{
			{name: "include-envrc without diff", args: []string{"baste", "--include-envrc"}, wantErr: "--include-envrc requires --diff"},
			{name: "diff with quiet after", args: []string{"baste", "--diff", "--quiet"}, wantErr: "--diff cannot be combined with --quiet"},
			{name: "diff with quiet before", args: []string{"--quiet", "baste", "--diff"}, wantErr: "--diff cannot be combined with --quiet"},
			{name: "diff include-envrc quiet", args: []string{"baste", "--diff", "--include-envrc", "--quiet"}, wantErr: "--diff cannot be combined with --quiet"},
			{name: "path rejected on baste", args: []string{"baste", "--path", "cubic.yaml"}, wantErr: "unknown flag --path"},
			{name: "diff rejected on alter", args: []string{"alter", "--diff"}, wantErr: "unknown flag --diff"},
			{name: "include-envrc rejected on alter", args: []string{"alter", "--include-envrc"}, wantErr: "unknown flag --include-envrc"},
			{name: "diff rejected on fit", args: []string{"fit", "proj", "--diff"}, wantErr: "unknown flag --diff"},
			{name: "include-envrc rejected on fit", args: []string{"fit", "proj", "--include-envrc"}, wantErr: "unknown flag --include-envrc"},
			{name: "diff rejected on measure", args: []string{"measure", "--diff"}, wantErr: "unknown flag --diff"},
			{name: "include-envrc rejected on measure", args: []string{"measure", "--include-envrc"}, wantErr: "unknown flag --include-envrc"},
			{name: "diff rejected on docket", args: []string{"docket", "--diff"}, wantErr: "unknown flag --diff"},
			{name: "include-envrc rejected on docket", args: []string{"docket", "--include-envrc"}, wantErr: "unknown flag --include-envrc"},
			{name: "diff rejected on revert", args: []string{"revert", "--diff"}, wantErr: "unknown flag --diff"},
			{name: "include-envrc rejected on revert", args: []string{"revert", "--include-envrc"}, wantErr: "unknown flag --include-envrc"},
			{name: "diff rejected on social", args: []string{"social", "--diff"}, wantErr: "unknown flag --diff"},
			{name: "include-envrc rejected on social", args: []string{"social", "--include-envrc"}, wantErr: "unknown flag --include-envrc"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				var stdout, stderr strings.Builder
				code := run(tc.args, &stdout, &stderr)
				if code == 0 {
					t.Fatalf("run(%v) = 0, want non-zero", tc.args)
				}
				if !strings.Contains(stderr.String(), tc.wantErr) {
					t.Errorf("stderr = %q, want substring %q", stderr.String(), tc.wantErr)
				}
			})
		}
	})

	t.Run("appends blank line and diff section in both auto and plain modes", func(t *testing.T) {
		fakeNoRepoAuth(t)
		dir := t.TempDir()
		testutil.WriteConfig(t, dir, "license: none\nswatches:\n  - path: .envrc\n    alteration: first-fit\n  - path: cubic.yaml\n    alteration: first-fit\n")
		testutil.WriteFile(t, dir, ".envrc", "export CLI_SECRET=do-not-print\n")
		testutil.WriteFile(t, dir, "cubic.yaml", "custom: local\n")
		t.Chdir(dir)

		const wantOmit = "diff omitted for .envrc: local direnv file differs from Tailor template (use --include-envrc to print lines)"
		const wantHeader = "--- a/cubic.yaml\n+++ b/cubic.yaml (tailor)\n"

		for _, format := range []string{"auto", "plain"} {
			t.Run("default/"+format, func(t *testing.T) {
				var stdout, stderr strings.Builder
				code := run([]string{"baste", "--diff", "--format=" + format}, &stdout, &stderr)
				if code != 0 {
					t.Fatalf("run() = %d, want 0; stderr: %s", code, stderr.String())
				}
				out := stdout.String()
				sep := "\n\n" + wantOmit + "\n\n" + wantHeader
				idx := strings.Index(out, sep)
				if idx <= 0 {
					t.Fatalf("format=%s stdout missing blank-line-separated diff section:\n%q", format, out)
				}
				if strings.Contains(out, "CLI_SECRET") || strings.Contains(out, "do-not-print") {
					t.Fatalf("format=%s stdout leaked .envrc content:\n%s", format, out)
				}
				if !strings.HasSuffix(out, "\n") {
					t.Errorf("format=%s stdout missing trailing newline", format)
				}
			})
		}

		t.Run("include-envrc/plain", func(t *testing.T) {
			var stdout, stderr strings.Builder
			code := run([]string{"baste", "--diff", "--include-envrc", "--format=plain"}, &stdout, &stderr)
			if code != 0 {
				t.Fatalf("run() = %d, want 0; stderr: %s", code, stderr.String())
			}
			out := stdout.String()
			if !strings.Contains(out, "\n\n--- a/.envrc\n+++ b/.envrc (tailor)\n") {
				t.Fatalf("stdout missing blank-line-separated .envrc diff:\n%q", out)
			}
			if !strings.Contains(out, "-export CLI_SECRET=do-not-print\n") {
				t.Fatalf("stdout missing .envrc diff line:\n%s", out)
			}
			if !strings.Contains(out, "warning: review .envrc before sharing output or running direnv allow\n") {
				t.Fatalf("stdout missing .envrc review warning:\n%s", out)
			}
		})

		t.Run("without-diff/plain", func(t *testing.T) {
			var stdout, stderr strings.Builder
			code := run([]string{"baste", "--format=plain"}, &stdout, &stderr)
			if code != 0 {
				t.Fatalf("run() = %d, want 0; stderr: %s", code, stderr.String())
			}
			out := stdout.String()
			for _, unwanted := range []string{"--- a/", "diff omitted", "All existing ordinary first-fit swatches match"} {
				if strings.Contains(out, unwanted) {
					t.Errorf("baste without --diff unexpectedly contains %q:\n%s", unwanted, out)
				}
			}
		})
	})
}
