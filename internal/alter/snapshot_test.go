package alter

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/wimpysworld/tailor/internal/config"
	"github.com/wimpysworld/tailor/internal/gh"
	"github.com/wimpysworld/tailor/internal/ghfake"
	"github.com/wimpysworld/tailor/internal/model"
	"github.com/wimpysworld/tailor/internal/testutil"
)

func snapshotTestRepo(t *testing.T) (dir, gitDir, project string) {
	t.Helper()
	dir = wikiImportProject(t)
	var err error
	gitDir, project, err = apiSnapshotGitDirectory(dir)
	if err != nil {
		t.Fatalf("apiSnapshotGitDirectory: %v", err)
	}
	return dir, gitDir, project
}

func writeValidSnapshot(t *testing.T, dir, host, owner, name string) (string, []byte) {
	t.Helper()
	recorder, err := newAPISnapshotRecorder(dir, host, owner, name)
	if err != nil {
		t.Fatalf("newAPISnapshotRecorder: %v", err)
	}
	if err := recorder.recordImmutableReleases(false); err != nil {
		t.Fatalf("recordImmutableReleases: %v", err)
	}
	path := filepath.Join(recorder.gitDir, "tailor", apiSnapshotDir, apiSnapshotFile)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading snapshot: %v", err)
	}
	return path, data
}

func TestAPISnapshotStorageBoundary(t *testing.T) {
	t.Run("missing snapshot returns ErrNotExist", func(t *testing.T) {
		dir, _, _ := snapshotTestRepo(t)
		_, err := loadAPISnapshot(dir, "", "acme", "widget")
		if !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("err = %v, want fs.ErrNotExist", err)
		}
	})

	t.Run("host normalised and identity compared case-insensitively", func(t *testing.T) {
		dir, _, _ := snapshotTestRepo(t)
		writeValidSnapshot(t, dir, "", "Acme", "Widget")

		snap, err := loadAPISnapshot(dir, "GitHub.com", "acme", "WIDGET")
		if err != nil {
			t.Fatalf("loadAPISnapshot: %v", err)
		}
		if snap.Host != gh.ResolveHost("") {
			t.Fatalf("Host = %q, want %q", snap.Host, gh.ResolveHost(""))
		}
		if snap.ImmutableReleases == nil || snap.ImmutableReleases.Enabled == nil || *snap.ImmutableReleases.Enabled {
			t.Fatalf("ImmutableReleases = %+v, want enabled=false", snap.ImmutableReleases)
		}
	})

	t.Run("linked worktree stores and loads private snapshot", func(t *testing.T) {
		mainDir := wikiImportProject(t)
		wikiTestWrite(t, mainDir, "README.md", "hello\n")
		wikiImportGit(t, mainDir, "add", "README.md")
		wikiImportGit(t, mainDir, "commit", "-m", "initial")

		linkedDir := filepath.Join(t.TempDir(), "linked")
		wikiImportGit(t, mainDir, "worktree", "add", "-b", "feature", linkedDir)

		path, _ := writeValidSnapshot(t, linkedDir, "github.com", "acme", "widget")
		if !strings.Contains(path, filepath.Join(".git", "worktrees")) {
			t.Fatalf("linked worktree snapshot path = %q, want under .git/worktrees", path)
		}
		if _, err := loadAPISnapshot(linkedDir, "github.com", "acme", "widget"); err != nil {
			t.Fatalf("loadAPISnapshot linked: %v", err)
		}
		// Main worktree must not see or accept the linked worktree snapshot.
		if _, err := loadAPISnapshot(mainDir, "github.com", "acme", "widget"); err == nil {
			t.Fatal("expected missing snapshot in main worktree")
		}
	})

	t.Run("subdirectory rejected as non-worktree root", func(t *testing.T) {
		dir, _, _ := snapshotTestRepo(t)
		writeValidSnapshot(t, dir, "github.com", "acme", "widget")
		sub := filepath.Join(dir, "sub")
		if err := os.MkdirAll(sub, 0o755); err != nil {
			t.Fatal(err)
		}
		if _, err := loadAPISnapshot(sub, "github.com", "acme", "widget"); err == nil || !strings.Contains(err.Error(), "worktree root") {
			t.Fatalf("err = %v, want worktree root error", err)
		}
	})

	t.Run("symlinked .git directory rejected", func(t *testing.T) {
		realRepo := wikiImportProject(t)
		dir := t.TempDir()
		if err := os.Symlink(filepath.Join(realRepo, ".git"), filepath.Join(dir, ".git")); err != nil {
			t.Skipf("symlink unavailable: %v", err)
		}
		if _, err := newAPISnapshotRecorder(dir, "github.com", "acme", "widget"); err == nil || !strings.Contains(err.Error(), "symlink") {
			t.Fatalf("newAPISnapshotRecorder err = %v, want symlink error", err)
		}
		if _, err := loadAPISnapshot(dir, "github.com", "acme", "widget"); err == nil || !strings.Contains(err.Error(), "symlink") {
			t.Fatalf("loadAPISnapshot err = %v, want symlink error", err)
		}
	})

	t.Run("symlinked .git file rejected", func(t *testing.T) {
		realRepo := wikiImportProject(t)
		gitFile := filepath.Join(t.TempDir(), "gitfile")
		if err := os.WriteFile(gitFile, []byte("gitdir: "+filepath.Join(realRepo, ".git")+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		if err := os.Symlink(gitFile, filepath.Join(dir, ".git")); err != nil {
			t.Skipf("symlink unavailable: %v", err)
		}
		if _, err := newAPISnapshotRecorder(dir, "github.com", "acme", "widget"); err == nil || !strings.Contains(err.Error(), "symlink") {
			t.Fatalf("newAPISnapshotRecorder err = %v, want symlink error", err)
		}
		if _, err := loadAPISnapshot(dir, "github.com", "acme", "widget"); err == nil || !strings.Contains(err.Error(), "symlink") {
			t.Fatalf("loadAPISnapshot err = %v, want symlink error", err)
		}
	})

	t.Run("linked gitdir through symlink rejected", func(t *testing.T) {
		realRepo := wikiImportProject(t)
		linkParent := filepath.Join(t.TempDir(), "link-git")
		if err := os.Symlink(filepath.Join(realRepo, ".git"), linkParent); err != nil {
			t.Skipf("symlink unavailable: %v", err)
		}
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, ".git"), []byte("gitdir: "+linkParent+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := newAPISnapshotRecorder(dir, "github.com", "acme", "widget"); err == nil || !strings.Contains(err.Error(), "symlink") {
			t.Fatalf("newAPISnapshotRecorder err = %v, want symlink error", err)
		}
	})

	t.Run("symlinked tailor directory rejected", func(t *testing.T) {
		dir, gitDir, _ := snapshotTestRepo(t)
		outside := t.TempDir()
		if err := os.Symlink(outside, filepath.Join(gitDir, "tailor")); err != nil {
			t.Skipf("symlink unavailable: %v", err)
		}
		recorder, err := newAPISnapshotRecorder(dir, "github.com", "acme", "widget")
		if err != nil {
			t.Fatal(err)
		}
		if err := recorder.recordImmutableReleases(false); err == nil || !strings.Contains(err.Error(), "symlink") {
			t.Fatalf("save err = %v, want symlink error", err)
		}
		if _, err := loadAPISnapshot(dir, "github.com", "acme", "widget"); err == nil || !strings.Contains(err.Error(), "symlink") {
			t.Fatalf("load err = %v, want symlink error", err)
		}
	})

	t.Run("symlinked api-snapshots directory rejected", func(t *testing.T) {
		dir, gitDir, _ := snapshotTestRepo(t)
		if err := os.MkdirAll(filepath.Join(gitDir, "tailor"), 0o700); err != nil {
			t.Fatal(err)
		}
		outside := t.TempDir()
		if err := os.Symlink(outside, filepath.Join(gitDir, "tailor", apiSnapshotDir)); err != nil {
			t.Skipf("symlink unavailable: %v", err)
		}
		recorder, err := newAPISnapshotRecorder(dir, "github.com", "acme", "widget")
		if err != nil {
			t.Fatal(err)
		}
		if err := recorder.recordImmutableReleases(false); err == nil || !strings.Contains(err.Error(), "symlink") {
			t.Fatalf("save err = %v, want symlink error", err)
		}
		if _, err := loadAPISnapshot(dir, "github.com", "acme", "widget"); err == nil || !strings.Contains(err.Error(), "symlink") {
			t.Fatalf("load err = %v, want symlink error", err)
		}
	})

	t.Run("symlinked latest.json rejected", func(t *testing.T) {
		dir, gitDir, _ := snapshotTestRepo(t)
		snapDir := filepath.Join(gitDir, "tailor", apiSnapshotDir)
		if err := os.MkdirAll(snapDir, 0o700); err != nil {
			t.Fatal(err)
		}
		outside := filepath.Join(t.TempDir(), "escape.json")
		if err := os.WriteFile(outside, []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, filepath.Join(snapDir, apiSnapshotFile)); err != nil {
			t.Skipf("symlink unavailable: %v", err)
		}
		recorder, err := newAPISnapshotRecorder(dir, "github.com", "acme", "widget")
		if err != nil {
			t.Fatal(err)
		}
		if err := recorder.recordImmutableReleases(false); err == nil || !strings.Contains(err.Error(), "unsafe snapshot publication destination") {
			t.Fatalf("save err = %v, want unsafe snapshot publication destination error", err)
		}
		if _, err := loadAPISnapshot(dir, "github.com", "acme", "widget"); err == nil || !strings.Contains(err.Error(), "unsafe snapshot file") {
			t.Fatalf("load err = %v, want unsafe snapshot file error", err)
		}
	})

	t.Run("non-private permissions rejected", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("POSIX permission bits do not apply on Windows")
		}
		t.Run("tailor dir 0755", func(t *testing.T) {
			dir, gitDir, _ := snapshotTestRepo(t)
			writeValidSnapshot(t, dir, "github.com", "acme", "widget")
			if err := os.Chmod(filepath.Join(gitDir, "tailor"), 0o755); err != nil {
				t.Fatal(err)
			}
			if _, err := loadAPISnapshot(dir, "github.com", "acme", "widget"); err == nil || !strings.Contains(err.Error(), "must be private") {
				t.Fatalf("load err = %v, want private directory error", err)
			}
			recorder, err := newAPISnapshotRecorder(dir, "github.com", "acme", "widget")
			if err != nil {
				t.Fatal(err)
			}
			if err := recorder.recordImmutableReleases(false); err == nil || !strings.Contains(err.Error(), "must be private") {
				t.Fatalf("save err = %v, want private directory error", err)
			}
		})
		t.Run("api-snapshots dir 0750", func(t *testing.T) {
			dir, gitDir, _ := snapshotTestRepo(t)
			writeValidSnapshot(t, dir, "github.com", "acme", "widget")
			if err := os.Chmod(filepath.Join(gitDir, "tailor", apiSnapshotDir), 0o750); err != nil {
				t.Fatal(err)
			}
			if _, err := loadAPISnapshot(dir, "github.com", "acme", "widget"); err == nil || !strings.Contains(err.Error(), "must be private") {
				t.Fatalf("load err = %v, want private directory error", err)
			}
		})
		t.Run("latest.json 0644", func(t *testing.T) {
			dir, _, _ := snapshotTestRepo(t)
			path, _ := writeValidSnapshot(t, dir, "github.com", "acme", "widget")
			if err := os.Chmod(path, 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := loadAPISnapshot(dir, "github.com", "acme", "widget"); err == nil || !strings.Contains(err.Error(), "unsafe snapshot file") {
				t.Fatalf("load err = %v, want unsafe snapshot file error", err)
			}
		})
	})

	t.Run("corrupt, trailing, unknown-field, oversized, and mismatched payloads rejected", func(t *testing.T) {
		dir, _, project := snapshotTestRepo(t)
		path, validBytes := writeValidSnapshot(t, dir, "github.com", "acme", "widget")

		cases := []struct {
			name    string
			payload []byte
			host    string
			owner   string
			repo    string
			wantErr string
		}{
			{
				name:    "corrupt JSON",
				payload: []byte(`{"version": 1,`),
				host:    "github.com", owner: "acme", repo: "widget",
				wantErr: "decoding snapshot",
			},
			{
				name:    "trailing JSON object",
				payload: append(slices.Clone(validBytes), []byte(`{"extra":true}`)...),
				host:    "github.com", owner: "acme", repo: "widget",
				wantErr: "trailing data",
			},
			{
				name:    "trailing garbage",
				payload: append(slices.Clone(validBytes), []byte(`trailing`)...),
				host:    "github.com", owner: "acme", repo: "widget",
				wantErr: "trailing data",
			},
			{
				name:    "unknown field",
				payload: []byte(fmt.Sprintf(`{"version":1,"captured_at":%q,"project":%q,"host":"github.com","owner":"acme","name":"widget","immutable_releases":{"enabled":false},"rogue":1}`, time.Now().UTC().Format(time.RFC3339), project)),
				host:    "github.com", owner: "acme", repo: "widget",
				wantErr: "unknown field",
			},
			{
				name:    "oversized payload",
				payload: bytes.Repeat([]byte(" "), apiSnapshotLimit+1),
				host:    "github.com", owner: "acme", repo: "widget",
				wantErr: "size limit",
			},
			{
				name:    "unsupported version",
				payload: []byte(fmt.Sprintf(`{"version":2,"captured_at":%q,"project":%q,"host":"github.com","owner":"acme","name":"widget","immutable_releases":{"enabled":false}}`, time.Now().UTC().Format(time.RFC3339), project)),
				host:    "github.com", owner: "acme", repo: "widget",
				wantErr: "unsupported snapshot version",
			},
			{
				name:    "worktree project mismatch",
				payload: []byte(fmt.Sprintf(`{"version":1,"captured_at":%q,"project":"/other/worktree","host":"github.com","owner":"acme","name":"widget","immutable_releases":{"enabled":false}}`, time.Now().UTC().Format(time.RFC3339))),
				host:    "github.com", owner: "acme", repo: "widget",
				wantErr: "does not match current worktree",
			},
			{
				name:    "host mismatch",
				payload: validBytes,
				host:    "ghe.example.com", owner: "acme", repo: "widget",
				wantErr: "does not match current repository",
			},
			{
				name:    "owner mismatch",
				payload: validBytes,
				host:    "github.com", owner: "other", repo: "widget",
				wantErr: "does not match current repository",
			},
			{
				name:    "repo name mismatch",
				payload: validBytes,
				host:    "github.com", owner: "acme", repo: "other",
				wantErr: "does not match current repository",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				if err := os.WriteFile(path, tc.payload, 0o600); err != nil {
					t.Fatal(err)
				}
				if _, err := loadAPISnapshot(dir, tc.host, tc.owner, tc.repo); err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("loadAPISnapshot err = %v, want %q", err, tc.wantErr)
				}
			})
		}
	})
}

func TestAPISnapshotCaptureAcrossStages(t *testing.T) {
	dir, gitDir, _ := snapshotTestRepo(t)
	ghfake.FakeRepo(t, "acme", "widget")
	t.Cleanup(gh.SetInspectWikiFunc(func(string, string, string) error { return nil }))

	snapshotPath := filepath.Join(gitDir, "tailor", apiSnapshotDir, apiSnapshotFile)
	earlyPatchSawSnapshot := false
	repoPatchSawSnapshot := false

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/user":
			fmt.Fprint(w, `{"login":"octocat"}`)

		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget":
			// First GET is from preflightWiki (has_wiki: false); after early PATCH, repo has has_wiki: true.
			hasWiki := earlyPatchSawSnapshot
			fmt.Fprintf(w, `{
				"private": false,
				"default_branch": "main",
				"description": "Old description",
				"homepage": "https://old.example.com",
				"has_wiki": %t,
				"has_issues": false,
				"topics": ["legacy", "go"],
				"permissions": {"admin": true},
				"security_and_analysis": {
					"secret_scanning": {"status": "disabled"},
					"secret_scanning_push_protection": {"status": "disabled"},
					"secret_scanning_non_provider_patterns": {"status": "disabled"}
				}
			}`, hasWiki)

		case r.Method == http.MethodPatch && r.URL.Path == "/repos/acme/widget":
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode PATCH repo: %v", err)
			}
			// Verify snapshot was persisted BEFORE the PATCH arrived.
			if len(body) == 1 && body["has_wiki"] == true {
				snap, err := loadAPISnapshot(dir, "", "acme", "widget")
				if err != nil {
					t.Errorf("snapshot missing before early has_wiki PATCH: %v", err)
				} else if snap.Repository != nil && snap.Repository.HasWiki != nil && !*snap.Repository.HasWiki {
					earlyPatchSawSnapshot = true
				}
			} else {
				snap, err := loadAPISnapshot(dir, "", "acme", "widget")
				if err != nil {
					t.Errorf("snapshot missing before repo settings PATCH: %v", err)
				} else if snap.Repository != nil && snap.Repository.Description != nil && *snap.Repository.Description == "Old description" {
					repoPatchSawSnapshot = true
				}
			}
			w.WriteHeader(http.StatusOK)
			fmt.Fprint(w, `{}`)

		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/actions/permissions/workflow":
			fmt.Fprint(w, `{"default_workflow_permissions":"write","can_approve_pull_request_reviews":true}`)
		case r.Method == http.MethodPut && r.URL.Path == "/repos/acme/widget/actions/permissions/workflow":
			w.WriteHeader(http.StatusNoContent)

		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/private-vulnerability-reporting":
			fmt.Fprint(w, `{"enabled":false}`)
		case r.Method == http.MethodPut && r.URL.Path == "/repos/acme/widget/private-vulnerability-reporting":
			w.WriteHeader(http.StatusNoContent)

		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/vulnerability-alerts":
			// Live is true, declared is true -> Dependency Graph reapply, must NOT be recorded!
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPut && r.URL.Path == "/repos/acme/widget/vulnerability-alerts":
			w.WriteHeader(http.StatusNoContent)

		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/automated-security-fixes":
			fmt.Fprint(w, `{"enabled":false}`)
		case r.Method == http.MethodPut && r.URL.Path == "/repos/acme/widget/automated-security-fixes":
			w.WriteHeader(http.StatusNoContent)

		case r.Method == http.MethodPut && r.URL.Path == "/repos/acme/widget/topics":
			w.WriteHeader(http.StatusOK)
			fmt.Fprint(w, `{"names":["cli"]}`)

		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/immutable-releases":
			fmt.Fprint(w, `{"enabled":false,"enforced_by_owner":false}`)
		case r.Method == http.MethodPut && r.URL.Path == "/repos/acme/widget/immutable-releases":
			w.WriteHeader(http.StatusNoContent)

		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/actions/permissions":
			fmt.Fprint(w, `{"enabled":true,"allowed_actions":"selected","sha_pinning_required":false}`)
		case r.Method == http.MethodPut && r.URL.Path == "/repos/acme/widget/actions/permissions":
			w.WriteHeader(http.StatusNoContent)

		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/actions/permissions/selected-actions":
			fmt.Fprint(w, `{"github_owned_allowed":false,"verified_allowed":true,"patterns_allowed":["old/action@*"]}`)
		case r.Method == http.MethodPut && r.URL.Path == "/repos/acme/widget/actions/permissions/selected-actions":
			w.WriteHeader(http.StatusNoContent)

		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/actions/permissions/artifact-and-log-retention":
			fmt.Fprint(w, `{"days":30,"maximum_allowed_days":90}`)
		case r.Method == http.MethodPut && r.URL.Path == "/repos/acme/widget/actions/permissions/artifact-and-log-retention":
			w.WriteHeader(http.StatusNoContent)

		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/actions/permissions/fork-pr-contributor-approval":
			fmt.Fprint(w, `{"approval_policy":"first_time_contributors"}`)
		case r.Method == http.MethodPut && r.URL.Path == "/repos/acme/widget/actions/permissions/fork-pr-contributor-approval":
			w.WriteHeader(http.StatusNoContent)

		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/code-scanning/default-setup":
			fmt.Fprint(w, `{"state":"configured","query_suite":"default","threat_model":"remote","languages":["python"]}`)
		case r.Method == http.MethodPatch && r.URL.Path == "/repos/acme/widget/code-scanning/default-setup":
			w.WriteHeader(http.StatusAccepted)
			fmt.Fprint(w, `{}`)

		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/code-quality/setup":
			fmt.Fprint(w, `{"state":"not-configured","languages":[]}`)
		case r.Method == http.MethodPatch && r.URL.Path == "/repos/acme/widget/code-quality/setup":
			w.WriteHeader(http.StatusAccepted)
			fmt.Fprint(w, `{}`)

		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/rulesets":
			fmt.Fprint(w, `[{"id":42,"name":"Tailor","target":"branch","source_type":"Repository"}]`)
		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/rulesets/42":
			fmt.Fprint(w, `{
				"enforcement": "disabled",
				"bypass_actors": [{"actor_id": 5, "actor_type": "RepositoryRole", "bypass_mode": "always"}],
				"conditions": {"ref_name": {"include": ["~DEFAULT_BRANCH"], "exclude": ["refs/heads/release/*"]}},
				"rules": [
					{"type": "deletion"},
					{"type": "pull_request", "parameters": {
						"required_approving_review_count": 2,
						"dismiss_stale_reviews_on_push": false,
						"require_code_owner_review": true,
						"require_last_push_approval": false,
						"required_review_thread_resolution": true,
						"require_extra_approval_for_unattributed_changes": false,
						"allowed_merge_methods": ["squash", "rebase"]
					}},
					{"type": "required_status_checks", "parameters": {
						"strict_required_status_checks_policy": true,
						"do_not_enforce_on_create": false,
						"required_status_checks": [{"context": "ci/test", "integration_id": 15368}]
					}},
					{"type": "code_scanning", "parameters": {
						"code_scanning_tools": [{"tool": "CodeQL", "alerts_threshold": "errors", "security_alerts_threshold": "high_or_higher"}]
					}}
				]
			}`)
		case r.Method == http.MethodPut && r.URL.Path == "/repos/acme/widget/rulesets/42":
			w.WriteHeader(http.StatusOK)
			fmt.Fprint(w, `{}`)

		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/labels":
			fmt.Fprint(w, `[
				{"name":"Bug","color":"d73a4a","description":"Old bug"},
				{"name":"keep","color":"00ff00","description":"Unchanged"}
			]`)
		case r.Method == http.MethodPost && r.URL.Path == "/repos/acme/widget/labels":
			w.WriteHeader(http.StatusCreated)
			fmt.Fprint(w, `{}`)
		case r.Method == http.MethodPatch && r.URL.Path == "/repos/acme/widget/labels/Bug":
			w.WriteHeader(http.StatusOK)
			fmt.Fprint(w, `{}`)

		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/actions/variables":
			fmt.Fprint(w, `{"total_count":2,"variables":[{"name":"EXISTING_VAR","value":""},{"name":"KEEP_VAR","value":"same"}]}`)
		case r.Method == http.MethodPost && r.URL.Path == "/repos/acme/widget/actions/variables":
			w.WriteHeader(http.StatusCreated)
			fmt.Fprint(w, `{}`)
		case r.Method == http.MethodPatch && r.URL.Path == "/repos/acme/widget/actions/variables/EXISTING_VAR":
			w.WriteHeader(http.StatusNoContent)

		default:
			t.Errorf("unexpected API request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)

	cfg := &config.Config{
		Repository: &model.RepositorySettings{
			Description:                       new("New description"),
			Homepage:                          new("https://new.example.com"),
			HasWiki:                           new(true),
			HasIssues:                         new(true),
			Topics:                            new([]string{"cli"}),
			DefaultWorkflowPermissions:        new("read"),
			CanApprovePullRequestReviews:      new(false),
			PrivateVulnerabilityReportEnabled: new(true),
			VulnerabilityAlertsEnabled:        new(true),
			AutomatedSecurityFixesEnabled:     new(true),
			SecretScanning:                    new("enabled"),
			SecretScanningPushProtection:      new("enabled"),
		},
		ImmutableReleases: &model.ImmutableReleasesSettings{
			Enabled: new(true),
		},
		Actions: &model.ActionsSettings{
			Enabled:            new(true),
			AllowedActions:     new("selected"),
			SHAPinningRequired: new(true),
			GitHubOwnedAllowed: new(true),
			VerifiedAllowed:    new(true),
			PatternsAllowed:    new([]string{"new/action@*"}),
			ArtifactAndLogRetention: &model.ArtifactAndLogRetentionSettings{
				Days: new(14),
			},
			ForkPRContributorApproval: &model.ForkPRContributorApprovalSettings{
				ApprovalPolicy: new("all_external_contributors"),
			},
		},
		CodeScanning: &model.CodeScanningSettings{
			State:       new("configured"),
			QuerySuite:  new("extended"),
			ThreatModel: new("remote"),
			Languages:   new([]string{"go"}),
		},
		CodeQuality: &model.CodeQualitySettings{
			State:     new("configured"),
			Languages: new([]string{"go"}),
		},
		Ruleset: &model.RulesetSettings{
			Enforcement:  new("active"),
			BypassActors: new([]model.RulesetBypassActor{}),
			Conditions: &model.RulesetConditions{
				RefName: &model.RulesetRefName{
					Include: new([]string{"~DEFAULT_BRANCH"}),
					Exclude: new([]string{}),
				},
			},
			Rules: &model.RulesetRules{
				Creation:              new(false),
				Update:                new(false),
				Deletion:              new(true),
				RequiredLinearHistory: new(false),
				RequiredSignatures:    new(false),
				NonFastForward:        new(true),
				PullRequest:           &model.RulesetPullRequest{Enabled: new(false)},
				RequiredStatusChecks:  &model.RulesetStatusChecks{Enabled: new(false)},
				CodeScanning:          &model.RulesetCodeScanning{Enabled: new(false)},
			},
		},
		Labels: []model.LabelEntry{
			{Name: "bug", Color: "ff0000", Description: "New bug"},
			{Name: "keep", Color: "00ff00", Description: "Unchanged"},
			{Name: "new-label", Color: "123456", Description: "Created"},
		},
		Variables: []model.VariableEntry{
			{Name: "EXISTING_VAR", Value: new("v2")},
			{Name: "KEEP_VAR", Value: new("same")},
			{Name: "NEW_VAR", Value: new("created")},
		},
	}

	var stderr bytes.Buffer
	if _, err := Execute(cfg, dir, Apply, testutil.NewTestClient(t, server), &stderr, Options{}); err != nil {
		t.Fatalf("Execute: %v (stderr: %s)", err, stderr.String())
	}

	if !earlyPatchSawSnapshot {
		t.Fatal("snapshot was not persisted before early has_wiki PATCH")
	}
	if !repoPatchSawSnapshot {
		t.Fatal("snapshot was not persisted before repo settings PATCH")
	}

	if runtime.GOOS != "windows" {
		for _, check := range []struct {
			path string
			want fs.FileMode
		}{
			{filepath.Join(gitDir, "tailor"), 0o700},
			{filepath.Join(gitDir, "tailor", apiSnapshotDir), 0o700},
			{snapshotPath, 0o600},
		} {
			info, err := os.Lstat(check.path)
			if err != nil {
				t.Fatalf("lstat %s: %v", check.path, err)
			}
			if info.Mode().Perm() != check.want {
				t.Fatalf("%s perm = %#o, want %#o", check.path, info.Mode().Perm(), check.want)
			}
		}
	}

	snap, err := loadAPISnapshot(dir, "", "acme", "widget")
	if err != nil {
		t.Fatalf("loadAPISnapshot: %v", err)
	}

	// Repository: early has_wiki=false preserved, changed fields captured, vulnerability_alerts_enabled true->true excluded.
	if snap.Repository == nil {
		t.Fatal("Repository snapshot is nil")
	}
	if snap.Repository.HasWiki == nil || *snap.Repository.HasWiki {
		t.Fatalf("HasWiki = %v, want false (preserved from early wiki enable)", snap.Repository.HasWiki)
	}
	if snap.Repository.Description == nil || *snap.Repository.Description != "Old description" {
		t.Fatalf("Description = %v, want Old description", snap.Repository.Description)
	}
	if snap.Repository.Homepage == nil || *snap.Repository.Homepage != "https://old.example.com" {
		t.Fatalf("Homepage = %v, want https://old.example.com", snap.Repository.Homepage)
	}
	if snap.Repository.Topics == nil || !slices.Equal(*snap.Repository.Topics, []string{"legacy", "go"}) {
		t.Fatalf("Topics = %v, want [legacy go]", snap.Repository.Topics)
	}
	if snap.Repository.VulnerabilityAlertsEnabled != nil {
		t.Fatalf("VulnerabilityAlertsEnabled = %v, want nil (true->true reapply must be excluded)", *snap.Repository.VulnerabilityAlertsEnabled)
	}
	if snap.Repository.AutomatedSecurityFixesEnabled == nil || *snap.Repository.AutomatedSecurityFixesEnabled {
		t.Fatalf("AutomatedSecurityFixesEnabled = %v, want false", snap.Repository.AutomatedSecurityFixesEnabled)
	}
	if snap.Repository.SecretScanning == nil || *snap.Repository.SecretScanning != "disabled" {
		t.Fatalf("SecretScanning = %v, want disabled", snap.Repository.SecretScanning)
	}

	// Immutable releases.
	if snap.ImmutableReleases == nil || snap.ImmutableReleases.Enabled == nil || *snap.ImmutableReleases.Enabled {
		t.Fatalf("ImmutableReleases = %+v, want enabled=false", snap.ImmutableReleases)
	}

	// Actions: changed core/selected fields plus retention, fork approval, and
	// enabled because broadening selected actions triggers an implicit disable.
	if snap.Actions == nil {
		t.Fatal("Actions snapshot is nil")
	}
	if snap.Actions.AllowedActions != nil || snap.Actions.VerifiedAllowed != nil {
		t.Fatalf("unchanged Actions fields captured: %+v", snap.Actions)
	}
	if snap.Actions.Enabled == nil || !*snap.Actions.Enabled {
		t.Fatalf("Enabled = %v, want true (captured before implicit disable)", snap.Actions.Enabled)
	}
	if snap.Actions.SHAPinningRequired == nil || *snap.Actions.SHAPinningRequired {
		t.Fatalf("SHAPinningRequired = %v, want false", snap.Actions.SHAPinningRequired)
	}
	if snap.Actions.GitHubOwnedAllowed == nil || *snap.Actions.GitHubOwnedAllowed {
		t.Fatalf("GitHubOwnedAllowed = %v, want false", snap.Actions.GitHubOwnedAllowed)
	}
	if snap.Actions.PatternsAllowed == nil || !slices.Equal(*snap.Actions.PatternsAllowed, []string{"old/action@*"}) {
		t.Fatalf("PatternsAllowed = %v, want [old/action@*]", snap.Actions.PatternsAllowed)
	}
	if snap.Actions.ArtifactAndLogRetention == nil || snap.Actions.ArtifactAndLogRetention.Days == nil || *snap.Actions.ArtifactAndLogRetention.Days != 30 {
		t.Fatalf("Retention = %+v, want days=30", snap.Actions.ArtifactAndLogRetention)
	}
	if snap.Actions.ForkPRContributorApproval == nil || snap.Actions.ForkPRContributorApproval.ApprovalPolicy == nil || *snap.Actions.ForkPRContributorApproval.ApprovalPolicy != "first_time_contributors" {
		t.Fatalf("ForkPRContributorApproval = %+v, want first_time_contributors", snap.Actions.ForkPRContributorApproval)
	}

	// Code scanning: only changed fields captured.
	if snap.CodeScanning == nil {
		t.Fatal("CodeScanning snapshot is nil")
	}
	if snap.CodeScanning.State != nil || snap.CodeScanning.ThreatModel != nil {
		t.Fatalf("unchanged CodeScanning fields captured: %+v", snap.CodeScanning)
	}
	if snap.CodeScanning.QuerySuite == nil || *snap.CodeScanning.QuerySuite != "default" {
		t.Fatalf("QuerySuite = %v, want default", snap.CodeScanning.QuerySuite)
	}
	if snap.CodeScanning.Languages == nil || !slices.Equal(*snap.CodeScanning.Languages, []string{"python"}) {
		t.Fatalf("CodeScanning.Languages = %v, want [python]", snap.CodeScanning.Languages)
	}

	// Code Quality.
	if snap.CodeQuality == nil || snap.CodeQuality.State == nil || *snap.CodeQuality.State != "not-configured" {
		t.Fatalf("CodeQuality = %+v, want state=not-configured", snap.CodeQuality)
	}
	if snap.CodeQuality.Languages == nil || len(*snap.CodeQuality.Languages) != 0 {
		t.Fatalf("CodeQuality.Languages = %v, want empty slice", snap.CodeQuality.Languages)
	}

	// Ruleset: full pre-apply state captured.
	if snap.Ruleset == nil || !snap.Ruleset.Existed || snap.Ruleset.Enforcement == nil || *snap.Ruleset.Enforcement != "disabled" {
		t.Fatalf("Ruleset = %+v, want existed=true enforcement=disabled", snap.Ruleset)
	}
	if snap.Ruleset.BypassActors == nil || len(*snap.Ruleset.BypassActors) != 1 || *(*snap.Ruleset.BypassActors)[0].ActorID != 5 {
		t.Fatalf("Ruleset.BypassActors = %+v", snap.Ruleset.BypassActors)
	}
	if snap.Ruleset.Rules == nil || snap.Ruleset.Rules.PullRequest == nil || !*snap.Ruleset.Rules.PullRequest.Enabled ||
		snap.Ruleset.Rules.PullRequest.Parameters == nil || *snap.Ruleset.Rules.PullRequest.Parameters.RequiredApprovingReviewCount != 2 {
		t.Fatalf("Ruleset.Rules.PullRequest = %+v", snap.Ruleset.Rules)
	}
	if snap.Ruleset.Rules.RequiredStatusChecks == nil || !*snap.Ruleset.Rules.RequiredStatusChecks.Enabled ||
		len(*snap.Ruleset.Rules.RequiredStatusChecks.Parameters.RequiredStatusChecks) != 1 {
		t.Fatalf("Ruleset.Rules.RequiredStatusChecks = %+v", snap.Ruleset.Rules.RequiredStatusChecks)
	}
	if snap.Ruleset.Rules.CodeScanning == nil || !*snap.Ruleset.Rules.CodeScanning.Enabled ||
		len(*snap.Ruleset.Rules.CodeScanning.Parameters.CodeScanningTools) != 1 {
		t.Fatalf("Ruleset.Rules.CodeScanning = %+v", snap.Ruleset.Rules.CodeScanning)
	}

	// Labels: updated preserves original casing, color, description; created marked; unchanged omitted.
	wantLabels := []labelSnapshot{
		{Name: "Bug", Created: false, Color: "d73a4a", Description: "Old bug"},
		{Name: "new-label", Created: true},
	}
	if !reflect.DeepEqual(snap.Labels, wantLabels) {
		t.Fatalf("Labels = %+v, want %+v", snap.Labels, wantLabels)
	}

	// Variables: updated preserves empty pre-apply value; created marked; unchanged omitted.
	wantVars := []variableSnapshot{
		{Name: "EXISTING_VAR", Created: false, Value: new("")},
		{Name: "NEW_VAR", Created: true},
	}
	if !reflect.DeepEqual(snap.Variables, wantVars) {
		t.Fatalf("Variables = %+v, want %+v", snap.Variables, wantVars)
	}

	// Snapshot stays in private Git metadata and never appears in git status.
	status := wikiImportGit(t, dir, "status", "--porcelain", "--untracked-files=all")
	if strings.Contains(status, "api-snapshots") || strings.Contains(status, "latest.json") {
		t.Fatalf("snapshot leaked into git status: %s", status)
	}
}

func TestAPISnapshotCapturesAbsentRuleset(t *testing.T) {
	dir, _, _ := snapshotTestRepo(t)
	ghfake.FakeRepo(t, "acme", "widget")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/user":
			fmt.Fprint(w, `{"login":"octocat"}`)
		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/rulesets":
			fmt.Fprint(w, `[]`)
		case r.Method == http.MethodPost && r.URL.Path == "/repos/acme/widget/rulesets":
			w.WriteHeader(http.StatusCreated)
			fmt.Fprint(w, `{"id":99}`)
		default:
			t.Errorf("unexpected API request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)

	cfg := &config.Config{
		Ruleset: &model.RulesetSettings{
			Enforcement:  new("active"),
			BypassActors: new([]model.RulesetBypassActor{}),
			Conditions: &model.RulesetConditions{
				RefName: &model.RulesetRefName{
					Include: new([]string{"~DEFAULT_BRANCH"}),
					Exclude: new([]string{}),
				},
			},
			Rules: &model.RulesetRules{
				Creation:              new(false),
				Update:                new(false),
				Deletion:              new(true),
				RequiredLinearHistory: new(false),
				RequiredSignatures:    new(false),
				NonFastForward:        new(false),
				PullRequest:           &model.RulesetPullRequest{Enabled: new(false)},
				RequiredStatusChecks:  &model.RulesetStatusChecks{Enabled: new(false)},
				CodeScanning:          &model.RulesetCodeScanning{Enabled: new(false)},
			},
		},
	}

	if _, err := Execute(cfg, dir, Apply, testutil.NewTestClient(t, server), nil, Options{}); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	snap, err := loadAPISnapshot(dir, "", "acme", "widget")
	if err != nil {
		t.Fatalf("loadAPISnapshot: %v", err)
	}
	if snap.Ruleset == nil || snap.Ruleset.Existed || snap.Ruleset.Enforcement != nil {
		t.Fatalf("Ruleset = %+v, want existed=false with no fields", snap.Ruleset)
	}
}

func TestAPISnapshotPersistsBeforePartialFailure(t *testing.T) {
	t.Run("early wiki enablement followed by readiness failure", func(t *testing.T) {
		dir, _, _ := snapshotTestRepo(t)
		ghfake.FakeRepo(t, "acme", "widget")
		t.Cleanup(gh.SetInspectWikiFunc(func(string, string, string) error {
			return &gh.WikiAccessError{Reason: gh.WikiAccessDenied, State: "wiki access was denied"}
		}))

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case r.Method == http.MethodGet && r.URL.Path == "/user":
				fmt.Fprint(w, `{"login":"octocat"}`)
			case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget":
				fmt.Fprint(w, `{"private":false,"has_wiki":false,"default_branch":"main"}`)
			case r.Method == http.MethodPatch && r.URL.Path == "/repos/acme/widget":
				w.WriteHeader(http.StatusOK)
				fmt.Fprint(w, `{}`)
			default:
				t.Errorf("unexpected API request: %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		t.Cleanup(server.Close)

		cfg := &config.Config{
			Repository: &model.RepositorySettings{HasWiki: new(true)},
		}
		if _, err := Execute(cfg, dir, Apply, testutil.NewTestClient(t, server), nil, Options{}); err == nil {
			t.Fatal("expected wiki readiness failure")
		}
		snap, err := loadAPISnapshot(dir, "", "acme", "widget")
		if err != nil {
			t.Fatalf("loadAPISnapshot after wiki readiness failure: %v", err)
		}
		if snap.Repository == nil || snap.Repository.HasWiki == nil || *snap.Repository.HasWiki {
			t.Fatalf("Repository = %+v, want has_wiki=false", snap.Repository)
		}
	})

	t.Run("later stage write failure keeps earlier captured stages", func(t *testing.T) {
		dir, _, _ := snapshotTestRepo(t)
		ghfake.FakeRepo(t, "acme", "widget")

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case r.Method == http.MethodGet && r.URL.Path == "/user":
				fmt.Fprint(w, `{"login":"octocat"}`)
			case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/immutable-releases":
				fmt.Fprint(w, `{"enabled":false,"enforced_by_owner":false}`)
			case r.Method == http.MethodPut && r.URL.Path == "/repos/acme/widget/immutable-releases":
				w.WriteHeader(http.StatusNoContent)
			case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/actions/permissions/artifact-and-log-retention":
				fmt.Fprint(w, `{"days":30,"maximum_allowed_days":90}`)
			case r.Method == http.MethodPut && r.URL.Path == "/repos/acme/widget/actions/permissions/artifact-and-log-retention":
				w.WriteHeader(http.StatusInternalServerError)
				fmt.Fprint(w, `{"message":"boom"}`)
			default:
				t.Errorf("unexpected API request: %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		t.Cleanup(server.Close)

		cfg := &config.Config{
			ImmutableReleases: &model.ImmutableReleasesSettings{Enabled: new(true)},
			Actions: &model.ActionsSettings{
				ArtifactAndLogRetention: &model.ArtifactAndLogRetentionSettings{Days: new(14)},
			},
		}
		if _, err := Execute(cfg, dir, Apply, testutil.NewTestClient(t, server), nil, Options{}); err == nil {
			t.Fatal("expected HTTP 500 failure from retention write")
		}
		snap, err := loadAPISnapshot(dir, "", "acme", "widget")
		if err != nil {
			t.Fatalf("loadAPISnapshot after partial failure: %v", err)
		}
		if snap.ImmutableReleases == nil || snap.ImmutableReleases.Enabled == nil || *snap.ImmutableReleases.Enabled {
			t.Fatalf("ImmutableReleases = %+v, want enabled=false", snap.ImmutableReleases)
		}
		if snap.Actions == nil || snap.Actions.ArtifactAndLogRetention == nil || snap.Actions.ArtifactAndLogRetention.Days == nil || *snap.Actions.ArtifactAndLogRetention.Days != 30 {
			t.Fatalf("Actions retention = %+v, want days=30", snap.Actions)
		}
	})
}

func TestAPISnapshotActionsImplicitDisable(t *testing.T) {
	t.Run("broadening selected policy with undeclared enabled captures enabled before partial failure", func(t *testing.T) {
		dir, _, _ := snapshotTestRepo(t)
		ghfake.FakeRepo(t, "acme", "widget")

		sawDisableBeforeFailure := false
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case r.Method == http.MethodGet && r.URL.Path == "/user":
				fmt.Fprint(w, `{"login":"octocat"}`)
			case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/actions/permissions":
				fmt.Fprint(w, `{"enabled":true,"allowed_actions":"selected","sha_pinning_required":false}`)
			case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/actions/permissions/selected-actions":
				fmt.Fprint(w, `{"github_owned_allowed":false,"verified_allowed":true,"patterns_allowed":["old/action@*"]}`)
			case r.Method == http.MethodPut && r.URL.Path == "/repos/acme/widget/actions/permissions":
				var body map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Errorf("decode PUT actions/permissions: %v", err)
				}
				if body["enabled"] == false {
					snap, err := loadAPISnapshot(dir, "", "acme", "widget")
					if err != nil {
						t.Errorf("snapshot missing before implicit disable PUT: %v", err)
					} else if snap.Actions != nil && snap.Actions.Enabled != nil && *snap.Actions.Enabled {
						sawDisableBeforeFailure = true
					}
				}
				w.WriteHeader(http.StatusNoContent)
			case r.Method == http.MethodPut && r.URL.Path == "/repos/acme/widget/actions/permissions/selected-actions":
				w.WriteHeader(http.StatusInternalServerError)
				fmt.Fprint(w, `{"message":"boom"}`)
			default:
				t.Errorf("unexpected API request: %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		t.Cleanup(server.Close)

		cfg := &config.Config{
			Actions: &model.ActionsSettings{
				AllowedActions:     new("selected"),
				SHAPinningRequired: new(true),
				GitHubOwnedAllowed: new(true),
				VerifiedAllowed:    new(true),
				PatternsAllowed:    new([]string{"old/action@*"}),
			},
		}
		if _, err := Execute(cfg, dir, Apply, testutil.NewTestClient(t, server), nil, Options{}); err == nil || !strings.Contains(err.Error(), "while actions are disabled") {
			t.Fatalf("Execute err = %v, want partial failure while actions are disabled", err)
		}
		if !sawDisableBeforeFailure {
			t.Fatal("snapshot did not record actions.enabled=true before implicit disable write")
		}
		snap, err := loadAPISnapshot(dir, "", "acme", "widget")
		if err != nil {
			t.Fatalf("loadAPISnapshot: %v", err)
		}
		if snap.Actions == nil || snap.Actions.Enabled == nil || !*snap.Actions.Enabled {
			t.Fatalf("Actions = %+v, want enabled=true", snap.Actions)
		}
		if snap.Actions.SHAPinningRequired == nil || *snap.Actions.SHAPinningRequired {
			t.Fatalf("SHAPinningRequired = %v, want false", snap.Actions.SHAPinningRequired)
		}
		if snap.Actions.GitHubOwnedAllowed == nil || *snap.Actions.GitHubOwnedAllowed {
			t.Fatalf("GitHubOwnedAllowed = %v, want false", snap.Actions.GitHubOwnedAllowed)
		}
		if snap.Actions.AllowedActions != nil || snap.Actions.VerifiedAllowed != nil {
			t.Fatalf("unchanged Actions fields captured: %+v", snap.Actions)
		}
	})

	t.Run("local_only to selected transition with undeclared enabled captures enabled before partial failure", func(t *testing.T) {
		dir, _, _ := snapshotTestRepo(t)
		ghfake.FakeRepo(t, "acme", "widget")

		sawDisable := false
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case r.Method == http.MethodGet && r.URL.Path == "/user":
				fmt.Fprint(w, `{"login":"octocat"}`)
			case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/actions/permissions":
				fmt.Fprint(w, `{"enabled":true,"allowed_actions":"local_only","sha_pinning_required":false}`)
			case r.Method == http.MethodPut && r.URL.Path == "/repos/acme/widget/actions/permissions":
				var body map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Errorf("decode PUT actions/permissions: %v", err)
				}
				if body["enabled"] == false {
					sawDisable = true
				}
				w.WriteHeader(http.StatusNoContent)
			case r.Method == http.MethodPut && r.URL.Path == "/repos/acme/widget/actions/permissions/selected-actions":
				w.WriteHeader(http.StatusInternalServerError)
				fmt.Fprint(w, `{"message":"boom"}`)
			default:
				t.Errorf("unexpected API request: %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		t.Cleanup(server.Close)

		cfg := &config.Config{
			Actions: &model.ActionsSettings{
				AllowedActions:     new("selected"),
				GitHubOwnedAllowed: new(true),
				VerifiedAllowed:    new(false),
				PatternsAllowed:    new([]string{}),
			},
		}
		if _, err := Execute(cfg, dir, Apply, testutil.NewTestClient(t, server), nil, Options{}); err == nil || !strings.Contains(err.Error(), "while actions are disabled") {
			t.Fatalf("Execute err = %v, want partial failure while actions are disabled", err)
		}
		if !sawDisable {
			t.Fatal("expected implicit disable write during local_only -> selected transition")
		}
		snap, err := loadAPISnapshot(dir, "", "acme", "widget")
		if err != nil {
			t.Fatalf("loadAPISnapshot: %v", err)
		}
		if snap.Actions == nil || snap.Actions.Enabled == nil || !*snap.Actions.Enabled {
			t.Fatalf("Actions = %+v, want enabled=true", snap.Actions)
		}
		if snap.Actions.AllowedActions == nil || *snap.Actions.AllowedActions != "local_only" {
			t.Fatalf("AllowedActions = %v, want local_only", snap.Actions.AllowedActions)
		}
	})

	t.Run("narrowing selected policy with undeclared enabled does not capture enabled", func(t *testing.T) {
		dir, _, _ := snapshotTestRepo(t)
		ghfake.FakeRepo(t, "acme", "widget")

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case r.Method == http.MethodGet && r.URL.Path == "/user":
				fmt.Fprint(w, `{"login":"octocat"}`)
			case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/actions/permissions":
				fmt.Fprint(w, `{"enabled":true,"allowed_actions":"selected","sha_pinning_required":false}`)
			case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/actions/permissions/selected-actions":
				fmt.Fprint(w, `{"github_owned_allowed":true,"verified_allowed":true,"patterns_allowed":["a/*"]}`)
			case r.Method == http.MethodPut && r.URL.Path == "/repos/acme/widget/actions/permissions":
				var body map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Errorf("decode PUT actions/permissions: %v", err)
				}
				if body["enabled"] == false {
					t.Errorf("unexpected implicit disable PUT: %v", body)
				}
				w.WriteHeader(http.StatusNoContent)
			case r.Method == http.MethodPut && r.URL.Path == "/repos/acme/widget/actions/permissions/selected-actions":
				w.WriteHeader(http.StatusNoContent)
			default:
				t.Errorf("unexpected API request: %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		t.Cleanup(server.Close)

		cfg := &config.Config{
			Actions: &model.ActionsSettings{
				AllowedActions:     new("selected"),
				SHAPinningRequired: new(true),
				GitHubOwnedAllowed: new(false),
				VerifiedAllowed:    new(true),
				PatternsAllowed:    new([]string{"a/*"}),
			},
		}
		if _, err := Execute(cfg, dir, Apply, testutil.NewTestClient(t, server), nil, Options{}); err != nil {
			t.Fatalf("Execute: %v", err)
		}
		snap, err := loadAPISnapshot(dir, "", "acme", "widget")
		if err != nil {
			t.Fatalf("loadAPISnapshot: %v", err)
		}
		if snap.Actions == nil {
			t.Fatal("Actions snapshot is nil")
		}
		if snap.Actions.Enabled != nil {
			t.Fatalf("Enabled = %v, want nil when no implicit disable occurs", *snap.Actions.Enabled)
		}
		if snap.Actions.SHAPinningRequired == nil || *snap.Actions.SHAPinningRequired {
			t.Fatalf("SHAPinningRequired = %v, want false", snap.Actions.SHAPinningRequired)
		}
		if snap.Actions.GitHubOwnedAllowed == nil || !*snap.Actions.GitHubOwnedAllowed {
			t.Fatalf("GitHubOwnedAllowed = %v, want true", snap.Actions.GitHubOwnedAllowed)
		}
	})
}

func TestAPISnapshotPreservedOnNoOpBasteAndLocalOnly(t *testing.T) {
	dir, _, _ := snapshotTestRepo(t)
	ghfake.FakeRepo(t, "acme", "widget")

	// Seed an existing snapshot; none of the runs below may modify or remove it.
	path, original := writeValidSnapshot(t, dir, "", "acme", "widget")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/user":
			fmt.Fprint(w, `{"login":"octocat"}`)
		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget":
			fmt.Fprint(w, `{"description":"Same","permissions":{"admin":true},"security_and_analysis":{}}`)
		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/actions/permissions/workflow":
			fmt.Fprint(w, `{"default_workflow_permissions":"read","can_approve_pull_request_reviews":false}`)
		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/private-vulnerability-reporting":
			fmt.Fprint(w, `{"enabled":true}`)
		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/vulnerability-alerts":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPut && r.URL.Path == "/repos/acme/widget/vulnerability-alerts":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/automated-security-fixes":
			fmt.Fprint(w, `{"enabled":true}`)
		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/immutable-releases":
			fmt.Fprint(w, `{"enabled":true,"enforced_by_owner":false}`)
		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/labels":
			fmt.Fprint(w, `[{"name":"bug","color":"d73a4a","description":"Bug"}]`)
		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/actions/variables":
			fmt.Fprint(w, `{"total_count":1,"variables":[{"name":"KEY","value":"val"}]}`)
		default:
			t.Errorf("unexpected API request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)
	client := testutil.NewTestClient(t, server)

	assertUnchanged := func(label string) {
		t.Helper()
		after, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("%s: reading snapshot: %v", label, err)
		}
		if !bytes.Equal(after, original) {
			t.Fatalf("%s overwrote existing snapshot:\ngot:  %s\nwant: %s", label, after, original)
		}
	}

	// 1. Pure no-op alter run (all settings match).
	noOpCfg := &config.Config{
		Repository:        &model.RepositorySettings{Description: new("Same")},
		ImmutableReleases: &model.ImmutableReleasesSettings{Enabled: new(true)},
		Labels:            []model.LabelEntry{{Name: "bug", Color: "d73a4a", Description: "Bug"}},
		Variables:         []model.VariableEntry{{Name: "KEY", Value: new("val")}},
	}
	if _, err := Execute(noOpCfg, dir, Apply, client, nil, Options{}); err != nil {
		t.Fatalf("no-op alter: %v", err)
	}
	assertUnchanged("no-op alter")

	// 2. alter run whose only repository action is vulnerability_alerts_enabled true -> true reapply.
	reapplyCfg := &config.Config{
		Repository: &model.RepositorySettings{
			Description:                new("Same"),
			VulnerabilityAlertsEnabled: new(true),
		},
	}
	if _, err := Execute(reapplyCfg, dir, Apply, client, nil, Options{}); err != nil {
		t.Fatalf("vulnerability_alerts_enabled reapply alter: %v", err)
	}
	assertUnchanged("vulnerability_alerts_enabled true->true reapply")

	// 3. baste (DryRun) even when remote settings differ.
	diffCfg := &config.Config{
		Repository:        &model.RepositorySettings{Description: new("Different")},
		ImmutableReleases: &model.ImmutableReleasesSettings{Enabled: new(false)},
	}
	if _, err := Execute(diffCfg, dir, DryRun, client, nil, Options{}); err != nil {
		t.Fatalf("baste: %v", err)
	}
	assertUnchanged("baste")

	// 4. alter --local-only updating an owned local file.
	wikiTestWrite(t, dir, "just/tailor.just", "# Managed by Tailor: just/tailor.just\n# stale\n")
	localCfg := &config.Config{
		Languages: &config.LanguageSettings{Go: new(true)},
	}
	updated, err := ApplyLocal(localCfg, dir, []string{"just/tailor.just"})
	if err != nil {
		t.Fatalf("ApplyLocal: %v", err)
	}
	if len(updated) != 1 {
		t.Fatalf("ApplyLocal updated = %v, want 1 file", updated)
	}
	assertUnchanged("alter --local-only")
}

func TestCaptureRepoFieldCoversAllRepositoryFields(t *testing.T) {
	live := &model.RepositorySettings{
		Description:                       new("d"),
		Homepage:                          new("h"),
		HasWiki:                           new(true),
		HasDiscussions:                    new(true),
		HasProjects:                       new(true),
		HasIssues:                         new(true),
		PullRequestCreationPolicy:         new("all"),
		AllowMergeCommit:                  new(true),
		AllowSquashMerge:                  new(true),
		AllowRebaseMerge:                  new(true),
		SquashMergeCommitTitle:            new("PR_TITLE"),
		SquashMergeCommitMessage:          new("PR_BODY"),
		MergeCommitTitle:                  new("MERGE_MESSAGE"),
		MergeCommitMessage:                new("PR_TITLE"),
		DeleteBranchOnMerge:               new(true),
		AllowUpdateBranch:                 new(true),
		AllowAutoMerge:                    new(true),
		WebCommitSignoffRequired:          new(true),
		PrivateVulnerabilityReportEnabled: new(true),
		VulnerabilityAlertsEnabled:        new(true),
		AutomatedSecurityFixesEnabled:     new(true),
		Topics:                            new([]string{"go"}),
		DefaultWorkflowPermissions:        new("read"),
		CanApprovePullRequestReviews:      new(true),
		SecretScanning:                    new("enabled"),
		SecretScanningPushProtection:      new("enabled"),
		SecretScanningNonProviderPatterns: new("enabled"),
	}
	for _, field := range model.RepositorySettingFields(live) {
		if !field.Set {
			t.Fatalf("live fixture is missing repository field %q", field.YAMLKey)
		}
		want := &model.RepositorySettings{}
		reflect.ValueOf(want).Elem().Field(field.Index).Set(field.Value)

		for _, tc := range []struct {
			name string
			src  *model.RepositorySettings
		}{
			{name: "full", src: live},
			{name: "isolated", src: want},
		} {
			single := &repositorySnapshot{}
			if !captureRepoField(single, tc.src, field.YAMLKey) {
				t.Errorf("captureRepoField(%q) (%s) returned false", field.YAMLKey, tc.name)
				continue
			}
			for _, got := range model.RepositorySettingFields(repoSettingsFromSnapshot(single)) {
				if got.YAMLKey == field.YAMLKey {
					if !got.Set {
						t.Errorf("captureRepoField(%q) (%s): did not populate %q", field.YAMLKey, tc.name, field.YAMLKey)
					} else if !reflect.DeepEqual(got.Value.Interface(), field.Value.Interface()) {
						t.Errorf("captureRepoField(%q) (%s): got %v, want %v", field.YAMLKey, tc.name, got.Value.Elem().Interface(), field.Value.Elem().Interface())
					}
					continue
				}
				if got.Set {
					t.Errorf("captureRepoField(%q) (%s): unexpectedly populated %q", field.YAMLKey, tc.name, got.YAMLKey)
				}
			}
		}
	}
}
