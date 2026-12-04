package alter

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/wimpysworld/tailor/internal/config"
	"github.com/wimpysworld/tailor/internal/gh"
	"github.com/wimpysworld/tailor/internal/model"
	"github.com/wimpysworld/tailor/internal/testutil"
)

func TestProcessPagesHomepageSnapshot(t *testing.T) {
	t.Run("captures live homepage before remote write", func(t *testing.T) {
		dir := wikiImportProject(t)
		recorder, err := newAPISnapshotRecorder(dir, "github.com", "owner", "repo")
		if err != nil {
			t.Fatalf("newAPISnapshotRecorder: %v", err)
		}

		const liveHomepage = "https://github.com/owner/repo"
		const pagesURL = "https://owner.github.io/repo/"

		var patchCalls int
		var sawSnapshotBeforePatch bool
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPatch || r.URL.Path != "/repos/owner/repo" {
				t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
				return
			}
			patchCalls++

			snap, snapErr := loadAPISnapshot(dir, "github.com", "owner", "repo")
			if snapErr == nil && snap.Repository != nil && snap.Repository.Homepage != nil && *snap.Repository.Homepage == liveHomepage {
				sawSnapshotBeforePatch = true
			}

			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode PATCH body: %v", err)
			} else if body["homepage"] != pagesURL {
				t.Errorf("PATCH homepage = %v, want %q", body["homepage"], pagesURL)
			}

			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"homepage":"` + pagesURL + `"}`))
		}))
		t.Cleanup(server.Close)

		target := RepoTarget{
			Client:   testutil.NewTestClient(t, server),
			Host:     "github.com",
			Owner:    "owner",
			Name:     "repo",
			HasRepo:  true,
			snapshot: recorder,
		}
		results, err := processPagesHomepage(
			&config.Config{},
			Apply,
			target,
			&gh.PagesRepositoryState{Homepage: liveHomepage},
			&gh.PagesState{Exists: true, HTMLURL: pagesURL},
		)
		if err != nil {
			t.Fatalf("processPagesHomepage: %v", err)
		}
		if patchCalls != 1 {
			t.Fatalf("patchCalls = %d, want 1", patchCalls)
		}
		if !sawSnapshotBeforePatch {
			t.Fatal("expected pre-apply homepage snapshot to be written before PATCH /repos/owner/repo")
		}
		if len(results) != 1 || results[0].Category != WouldSet || results[0].Field != "homepage" || results[0].Value != pagesURL || results[0].Before != liveHomepage {
			t.Fatalf("results = %+v", results)
		}

		snap, err := loadAPISnapshot(dir, "github.com", "owner", "repo")
		if err != nil {
			t.Fatalf("loadAPISnapshot: %v", err)
		}
		if snap.Repository == nil || snap.Repository.Homepage == nil || *snap.Repository.Homepage != liveHomepage {
			t.Fatalf("snapshot repository homepage = %+v, want %q", snap.Repository, liveHomepage)
		}
	})

	t.Run("retains earlier captured homepage", func(t *testing.T) {
		dir := wikiImportProject(t)
		recorder, err := newAPISnapshotRecorder(dir, "github.com", "owner", "repo")
		if err != nil {
			t.Fatalf("newAPISnapshotRecorder: %v", err)
		}

		const earlierHomepage = "https://earlier.example.com"
		const liveHomepage = "https://github.com/owner/repo"
		const pagesURL = "https://owner.github.io/repo/"

		if err := recorder.recordRepoSettings(
			&model.RepositorySettings{Homepage: new(liveHomepage)},
			&model.RepositorySettings{Homepage: new(earlierHomepage)},
			[]RepoSettingResult{{Field: "homepage", Category: WouldSet, Value: liveHomepage, Before: earlierHomepage}},
		); err != nil {
			t.Fatalf("recordRepoSettings: %v", err)
		}

		var patchCalls int
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPatch || r.URL.Path != "/repos/owner/repo" {
				t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
				return
			}
			patchCalls++
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"homepage":"` + pagesURL + `"}`))
		}))
		t.Cleanup(server.Close)

		target := RepoTarget{
			Client:   testutil.NewTestClient(t, server),
			Host:     "github.com",
			Owner:    "owner",
			Name:     "repo",
			HasRepo:  true,
			snapshot: recorder,
		}
		if _, err := processPagesHomepage(
			&config.Config{},
			Apply,
			target,
			&gh.PagesRepositoryState{Homepage: liveHomepage},
			&gh.PagesState{Exists: true, HTMLURL: pagesURL},
		); err != nil {
			t.Fatalf("processPagesHomepage: %v", err)
		}
		if patchCalls != 1 {
			t.Fatalf("patchCalls = %d, want 1", patchCalls)
		}

		snap, err := loadAPISnapshot(dir, "github.com", "owner", "repo")
		if err != nil {
			t.Fatalf("loadAPISnapshot: %v", err)
		}
		if snap.Repository == nil || snap.Repository.Homepage == nil || *snap.Repository.Homepage != earlierHomepage {
			t.Fatalf("snapshot repository homepage = %+v, want %q", snap.Repository, earlierHomepage)
		}
	})
}
