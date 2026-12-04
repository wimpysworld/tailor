package config

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/wimpysworld/tailor/internal/model"
	"github.com/wimpysworld/tailor/internal/swatch"
	"github.com/wimpysworld/tailor/internal/testutil"
)

func TestDefaultConfigMatchesEmbedded(t *testing.T) {
	// Parse the embedded config directly for comparison.
	data, err := swatch.Content(".tailor.yml")
	if err != nil {
		t.Fatalf("reading embedded config: %v", err)
	}
	var want Config
	if err := yaml.Unmarshal(data, &want); err != nil {
		t.Fatalf("unmarshalling embedded config: %v", err)
	}
	want.Swatches = slices.DeleteFunc(want.Swatches, func(entry SwatchEntry) bool {
		return !want.SwatchActive(entry.Path)
	})

	got, err := DefaultConfig("BlueOak-1.0.0")
	if err != nil {
		t.Fatalf("DefaultConfig() error: %v", err)
	}

	// DefaultConfig uses the requested licence value, not the embedded one.
	if got.License != "BlueOak-1.0.0" {
		t.Errorf("License = %q, want %q", got.License, "BlueOak-1.0.0")
	}

	if got.Languages == nil {
		t.Fatal("Languages is nil, want explicit defaults")
	}
	testutil.AssertPtrEqual(t, got.Languages.Go, new(false), "languages.go")
	testutil.AssertPtrEqual(t, got.Languages.Shell, new(false), "languages.shell")
	testutil.AssertPtrEqual(t, got.Languages.JavaScript, new(false), "languages.javascript")
	languages, err := yaml.Marshal(got.Languages)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(languages), "javascript: false") || strings.Contains(string(languages), "typescript:") {
		t.Fatalf("default JavaScript spelling: %s", languages)
	}
	if got.MCP == nil {
		t.Fatal("MCP is nil, want explicit defaults")
	}
	testutil.AssertPtrEqual(t, got.MCP.Playwright, new(false), "mcp.playwright")
	testutil.AssertPtrEqual(t, got.MCP.Blender, new(false), "mcp.blender")
	if got.Pages == nil {
		t.Fatal("Pages is nil, want explicit defaults")
	}
	testutil.AssertPtrEqual(t, got.Pages.Enabled, new(false), "pages.enabled")
	if got.Social == nil {
		t.Fatal("Social is nil, want explicit defaults")
	}
	testutil.AssertPtrEqual(t, got.Social.Enabled, new(false), "social.enabled")
	testutil.AssertPtrEqual(t, got.Social.Theme, new(model.DefaultSocialTheme), "social.theme")

	// Managed repository settings retain the embedded defaults, apart from project metadata.
	if got.Repository == nil {
		t.Fatal("Repository is nil, want non-nil")
	}
	testutil.AssertPtrEqual(t, got.Repository.HasWiki, new(false), "has_wiki")
	testutil.AssertPtrEqual(t, got.Repository.HasDiscussions, new(false), "has_discussions")
	testutil.AssertPtrEqual(t, got.Repository.HasProjects, new(false), "has_projects")
	testutil.AssertPtrEqual(t, got.Repository.HasIssues, new(true), "has_issues")
	testutil.AssertPtrEqual(t, got.Repository.PullRequestCreationPolicy, new("all"), "pull_request_creation_policy")
	testutil.AssertPtrEqual(t, got.Repository.AllowMergeCommit, new(false), "allow_merge_commit")
	testutil.AssertPtrEqual(t, got.Repository.AllowSquashMerge, new(true), "allow_squash_merge")
	testutil.AssertPtrEqual(t, got.Repository.AllowRebaseMerge, new(true), "allow_rebase_merge")
	testutil.AssertPtrEqual(t, got.Repository.SquashMergeCommitTitle, new("PR_TITLE"), "squash_merge_commit_title")
	testutil.AssertPtrEqual(t, got.Repository.SquashMergeCommitMessage, new("PR_BODY"), "squash_merge_commit_message")
	testutil.AssertPtrEqual(t, got.Repository.DeleteBranchOnMerge, new(true), "delete_branch_on_merge")
	testutil.AssertPtrEqual(t, got.Repository.AllowUpdateBranch, new(true), "allow_update_branch")
	testutil.AssertPtrEqual(t, got.Repository.AllowAutoMerge, new(true), "allow_auto_merge")
	testutil.AssertPtrEqual(t, got.Repository.WebCommitSignoffRequired, new(false), "web_commit_signoff_required")
	testutil.AssertPtrEqual(t, got.Repository.PrivateVulnerabilityReportEnabled, new(true), "private_vulnerability_reporting_enabled")
	testutil.AssertPtrEqual(t, got.Repository.VulnerabilityAlertsEnabled, new(true), "vulnerability_alerts_enabled")
	testutil.AssertPtrEqual(t, got.Repository.AutomatedSecurityFixesEnabled, new(true), "automated_security_fixes_enabled")
	testutil.AssertPtrEqual(t, got.Repository.DefaultWorkflowPermissions, new("read"), "default_workflow_permissions")
	testutil.AssertPtrEqual(t, got.Repository.CanApprovePullRequestReviews, new(false), "can_approve_pull_request_reviews")
	if got.Actions == nil {
		t.Fatal("Actions is nil, want default policy")
	}
	testutil.AssertPtrEqual(t, got.Actions.Enabled, new(true), "actions.enabled")
	testutil.AssertPtrEqual(t, got.Actions.AllowedActions, new("all"), "actions.allowed_actions")
	testutil.AssertPtrEqual(t, got.Actions.SHAPinningRequired, new(false), "actions.sha_pinning_required")
	if got.Actions.GitHubOwnedAllowed != nil || got.Actions.VerifiedAllowed != nil || got.Actions.PatternsAllowed != nil {
		t.Fatal("default all policy contains selected-only fields")
	}

	// Labels retain the embedded defaults.
	if len(got.Labels) != 12 {
		t.Fatalf("Labels count = %d, want 12", len(got.Labels))
	}
	wantLabels := []model.LabelEntry{
		{Name: "bug", Color: "d20f39", Description: "Something isn't working"},
		{Name: "documentation", Color: "04a5e5", Description: "Documentation improvement"},
		{Name: "duplicate", Color: "8839ef", Description: "Already exists"},
		{Name: "enhancement", Color: "1e66f5", Description: "New feature request"},
		{Name: "good first issue", Color: "40a02b", Description: "Good for newcomers"},
		{Name: "help wanted", Color: "179299", Description: "Extra attention needed"},
		{Name: "invalid", Color: "e64553", Description: "Not valid or relevant"},
		{Name: "question", Color: "7287fd", Description: "Needs more information"},
		{Name: "wontfix", Color: "dc8a78", Description: "Will not be worked on"},
		{Name: "dependencies", Color: "fe640b", Description: "Dependency update"},
		{Name: "github_actions", Color: "ea76cb", Description: "GitHub Actions update"},
		{Name: "hacktoberfest-accepted", Color: "df8e1d", Description: "Hacktoberfest contribution"},
	}
	for i, wl := range wantLabels {
		gl := got.Labels[i]
		if gl.Name != wl.Name || gl.Color != wl.Color || gl.Description != wl.Description {
			t.Errorf("label[%d] = {%q, %q, %q}, want {%q, %q, %q}",
				i, gl.Name, gl.Color, gl.Description, wl.Name, wl.Color, wl.Description)
		}
	}

	// Project metadata is cleared, while undeclared merge settings stay nil.
	if got.Repository.Description != nil {
		t.Errorf("Description = %q, want nil", *got.Repository.Description)
	}
	if got.Repository.Homepage != nil {
		t.Errorf("Homepage = %q, want nil", *got.Repository.Homepage)
	}
	if got.Repository.MergeCommitTitle != nil {
		t.Errorf("MergeCommitTitle = %q, want nil", *got.Repository.MergeCommitTitle)
	}
	if got.Repository.MergeCommitMessage != nil {
		t.Errorf("MergeCommitMessage = %q, want nil", *got.Repository.MergeCommitMessage)
	}

	// Swatch count and ordering must match exactly.
	if len(got.Swatches) != len(want.Swatches) {
		t.Fatalf("Swatches count = %d, want %d", len(got.Swatches), len(want.Swatches))
	}
	for i, g := range got.Swatches {
		w := want.Swatches[i]
		if g.Path != w.Path || g.Alteration != w.Alteration {
			t.Errorf("swatch[%d] = {%q, %q}, want {%q, %q}",
				i, g.Path, g.Alteration, w.Path, w.Alteration)
		}
	}
}

func TestDefaultConfigHasNoVariables(t *testing.T) {
	cfg, err := DefaultConfig("none")
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Variables) != 0 {
		t.Fatalf("default variables = %#v, want none", cfg.Variables)
	}
}

func TestDefaultConfigSwatchCount(t *testing.T) {
	cfg, err := DefaultConfig("BlueOak-1.0.0")
	if err != nil {
		t.Fatalf("DefaultConfig() error: %v", err)
	}
	if len(cfg.Swatches) != 25 {
		t.Errorf("Swatches count = %d, want 25", len(cfg.Swatches))
	}
}

func TestDefaultConfigSwatchOrder(t *testing.T) {
	cfg, err := DefaultConfig("BlueOak-1.0.0")
	if err != nil {
		t.Fatalf("DefaultConfig() error: %v", err)
	}

	first := cfg.Swatches[0]
	if first.Path != ".github/dependabot.yml" {
		t.Errorf("first swatch Path = %q, want %q", first.Path, ".github/dependabot.yml")
	}
	if first.Alteration != swatch.FirstFit {
		t.Errorf("first swatch Alteration = %q, want %q", first.Alteration, swatch.FirstFit)
	}

	second := cfg.Swatches[1]
	if second.Path != ".github/FUNDING.yml" {
		t.Errorf("second swatch Path = %q, want %q", second.Path, ".github/FUNDING.yml")
	}
	if second.Alteration != swatch.FirstFit {
		t.Errorf("second swatch Alteration = %q, want %q", second.Alteration, swatch.FirstFit)
	}

	last := cfg.Swatches[len(cfg.Swatches)-1]
	if last.Path != ".tailor.yml" {
		t.Errorf("last swatch Path = %q, want %q", last.Path, ".tailor.yml")
	}
	if last.Alteration != swatch.Always {
		t.Errorf("last swatch Alteration = %q, want %q", last.Alteration, swatch.Always)
	}
}

func TestMergeRepoMetadata(t *testing.T) {
	tests := []struct {
		name        string
		description *string
		homepage    *string
		override    *string
		wantDesc    *string
	}{
		{name: "live metadata", description: new("live desc"), homepage: new("https://example.com"), wantDesc: new("live desc")},
		{name: "empty metadata", description: new(""), homepage: new(""), wantDesc: new("")},
		{name: "absent metadata", wantDesc: nil},
		{name: "description override", description: new("live desc"), homepage: new("https://example.com"), override: new("flag desc"), wantDesc: new("flag desc")},
		{name: "empty description override", description: new("live desc"), override: new(""), wantDesc: new("")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := DefaultConfig("MIT")
			if err != nil {
				t.Fatal(err)
			}
			want, err := DefaultConfig("MIT")
			if err != nil {
				t.Fatal(err)
			}
			live := &model.RepositorySettings{
				Description: tt.description, Homepage: tt.homepage,
				HasWiki: new(true), HasIssues: new(false), Topics: &[]string{"live"},
				MergeCommitTitle: new("MERGE_MESSAGE"),
			}
			MergeRepoMetadata(cfg, live, tt.override)
			testutil.AssertPtrEqual(t, cfg.Repository.Description, tt.wantDesc, "description")
			testutil.AssertPtrEqual(t, cfg.Repository.Homepage, tt.homepage, "homepage")
			testutil.AssertPtrEqual(t, live.Description, tt.description, "live description")
			want.Repository.Description = tt.wantDesc
			want.Repository.Homepage = tt.homepage
			if !reflect.DeepEqual(cfg.Repository, want.Repository) {
				t.Errorf("repository settings changed beyond metadata: got %+v, want %+v", cfg.Repository, want.Repository)
			}
			if tt.homepage != nil && *tt.homepage != "" && cfg.HomepageDeclared() {
				t.Error("imported homepage lost its inferred provenance")
			}
		})
	}
}

func TestMergeRepoMetadataPreservesDeclaredHomepage(t *testing.T) {
	for _, homepage := range []string{"", "https://declared.example.com"} {
		t.Run(homepage, func(t *testing.T) {
			cfg := &Config{Repository: &model.RepositorySettings{Homepage: new(homepage)}}
			MergeRepoMetadata(cfg, &model.RepositorySettings{Homepage: new("https://live.example.com")}, nil)
			testutil.AssertPtrEqual(t, cfg.Repository.Homepage, new(homepage), "homepage")
			if !cfg.HomepageDeclared() {
				t.Fatal("explicit homepage lost its declaration")
			}
		})
	}
}

func TestApplyRepoDefaults(t *testing.T) {
	description := "existing description"
	homepage := "https://example.com"
	repoURL := "https://github.com/octocat/widgets"
	tests := []struct {
		name            string
		repo            *model.RepositorySettings
		url             string
		wantDescription string
		wantHomepage    *string
	}{
		{name: "fills empty fields", repo: &model.RepositorySettings{}, url: repoURL, wantDescription: "widgets", wantHomepage: &repoURL},
		{name: "preserves set fields", repo: &model.RepositorySettings{Description: &description, Homepage: &homepage}, url: repoURL, wantDescription: description, wantHomepage: &homepage},
		{name: "empty url omits homepage", repo: &model.RepositorySettings{}, url: "", wantDescription: "widgets", wantHomepage: nil},
		{name: "nil repository", repo: nil, url: repoURL, wantDescription: "widgets", wantHomepage: &repoURL},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &Config{Repository: tt.repo}
			ApplyRepoDefaults(cfg, "widgets", tt.url)

			if cfg.Repository.Description == nil || *cfg.Repository.Description != tt.wantDescription {
				t.Errorf("Description = %v, want %q", cfg.Repository.Description, tt.wantDescription)
			}
			switch {
			case tt.wantHomepage == nil:
				if cfg.Repository.Homepage != nil {
					t.Errorf("Homepage = %q, want nil", *cfg.Repository.Homepage)
				}
			case cfg.Repository.Homepage == nil || *cfg.Repository.Homepage != *tt.wantHomepage:
				t.Errorf("Homepage = %v, want %q", cfg.Repository.Homepage, *tt.wantHomepage)
			}
		})
	}
}

func TestDefaultConfigLicenseValues(t *testing.T) {
	tests := []struct {
		name    string
		license string
	}{
		{name: "BlueOak-1.0.0", license: "BlueOak-1.0.0"},
		{name: "Apache-2.0", license: "Apache-2.0"},
		{name: "none", license: "none"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := DefaultConfig(tt.license)
			if err != nil {
				t.Fatalf("DefaultConfig(%q) error: %v", tt.license, err)
			}
			if cfg.License != tt.license {
				t.Errorf("License = %q, want %q", cfg.License, tt.license)
			}
		})
	}
}

func TestDefaultConfigEmptyLicenseError(t *testing.T) {
	_, err := DefaultConfig("")
	if err == nil {
		t.Fatal("DefaultConfig(\"\") expected error, got nil")
	}
	if !strings.Contains(err.Error(), "license must not be empty") {
		t.Errorf("error = %q, want it to mention license must not be empty", err.Error())
	}
}

func TestApplyLiveStateClearsDefaults(t *testing.T) {
	cfg, err := DefaultConfig("MIT")
	if err != nil {
		t.Fatal(err)
	}
	warnings := ApplyLiveState(cfg, LiveState{}, nil)
	if len(warnings) != 0 {
		t.Fatalf("warnings = %v, want none", warnings)
	}
	if cfg.Repository != nil || cfg.ImmutableReleases != nil || cfg.Actions != nil ||
		cfg.CodeScanning != nil || cfg.CodeQuality != nil || cfg.Ruleset != nil ||
		cfg.Labels != nil || cfg.Variables != nil || cfg.InferredHomepage != "" {
		t.Fatalf("live-imported sections not cleared: %+v", cfg)
	}
	dir := t.TempDir()
	if err := Write(dir, cfg, "2026-04-01", "Initially fitted"); err != nil {
		t.Fatalf("Write() error: %v", err)
	}
	loaded, err := Load(dir)
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if loaded.Repository != nil || loaded.ImmutableReleases != nil || loaded.Actions != nil ||
		loaded.CodeScanning != nil || loaded.CodeQuality != nil || loaded.Ruleset != nil ||
		loaded.Labels != nil || loaded.Variables != nil {
		t.Fatalf("loaded config fell back to defaults: %+v", loaded)
	}
}

func TestApplyLiveStateRepositoryMetadataAndEnums(t *testing.T) {
	cfg, err := DefaultConfig("MIT")
	if err != nil {
		t.Fatal(err)
	}
	live := LiveState{
		Repository: &model.RepositorySettings{
			Description:                       new("live desc"),
			Homepage:                          new("https://example.com"),
			AllowMergeCommit:                  new(false),
			SquashMergeCommitTitle:            new(""),
			SquashMergeCommitMessage:          new(""),
			MergeCommitTitle:                  new(""),
			MergeCommitMessage:                new(""),
			DefaultWorkflowPermissions:        new("invalid"),
			SecretScanning:                    new(""),
			SecretScanningPushProtection:      new("unknown"),
			SecretScanningNonProviderPatterns: new("enabled"),
		},
	}
	warnings := ApplyLiveState(cfg, live, new("flag desc"))
	if len(warnings) != 2 {
		t.Fatalf("warnings = %v (len %d), want 2", warnings, len(warnings))
	}
	testutil.AssertPtrEqual(t, cfg.Repository.Description, new("flag desc"), "description")
	testutil.AssertPtrEqual(t, cfg.Repository.Homepage, new("https://example.com"), "homepage")
	if cfg.InferredHomepage != "https://example.com" || cfg.HomepageDeclared() {
		t.Fatalf("InferredHomepage = %q, HomepageDeclared = %v; want inferred provenance", cfg.InferredHomepage, cfg.HomepageDeclared())
	}
	if cfg.Repository.SquashMergeCommitTitle != nil || cfg.Repository.SquashMergeCommitMessage != nil ||
		cfg.Repository.MergeCommitTitle != nil || cfg.Repository.MergeCommitMessage != nil {
		t.Fatalf("empty merge commit enums not nilled: %+v", cfg.Repository)
	}
	if cfg.Repository.DefaultWorkflowPermissions != nil || cfg.Repository.SecretScanning != nil ||
		cfg.Repository.SecretScanningPushProtection != nil {
		t.Fatalf("invalid or empty workflow/secret scanning enums not nilled: %+v", cfg.Repository)
	}
	testutil.AssertPtrEqual(t, cfg.Repository.SecretScanningNonProviderPatterns, new("enabled"), "secret_scanning_non_provider_patterns")

	dir := t.TempDir()
	if err := Write(dir, cfg, "2026-04-01", "Initially fitted"); err != nil {
		t.Fatalf("Write() error: %v", err)
	}
	loaded, err := Load(dir)
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if loaded.InferredHomepage != "https://example.com" || loaded.HomepageDeclared() {
		t.Fatalf("loaded InferredHomepage = %q, HomepageDeclared = %v; want preserved inferred marker", loaded.InferredHomepage, loaded.HomepageDeclared())
	}
}

func TestApplyLiveStatePullRequestCreationPolicy(t *testing.T) {
	tests := []struct {
		name        string
		liveValue   string
		wantValue   *string
		wantWarning bool
	}{
		{name: "empty omitted without warning", liveValue: "", wantValue: nil},
		{name: "all preserved", liveValue: "all", wantValue: new("all")},
		{name: "collaborators_only preserved", liveValue: "collaborators_only", wantValue: new("collaborators_only")},
		{name: "unsupported omitted with warning", liveValue: "none", wantValue: nil, wantWarning: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := DefaultConfig("MIT")
			if err != nil {
				t.Fatal(err)
			}
			warnings := ApplyLiveState(cfg, LiveState{
				Repository: &model.RepositorySettings{
					AllowMergeCommit:          new(false),
					PullRequestCreationPolicy: new(tt.liveValue),
				},
			}, nil)

			if !tt.wantWarning {
				if len(warnings) != 0 {
					t.Fatalf("warnings = %v, want none", warnings)
				}
			} else if len(warnings) != 1 || !strings.Contains(warnings[0], "pull_request_creation_policy") {
				t.Fatalf("warnings = %v, want one warning for pull_request_creation_policy", warnings)
			}
			testutil.AssertPtrEqual(t, cfg.Repository.PullRequestCreationPolicy, tt.wantValue, "pull_request_creation_policy")

			dir := t.TempDir()
			if err := Write(dir, cfg, "2026-04-01", "Initially fitted"); err != nil {
				t.Fatalf("Write() error: %v", err)
			}
			loaded, err := Load(dir)
			if err != nil {
				t.Fatalf("Load() error: %v", err)
			}
			testutil.AssertPtrEqual(t, loaded.Repository.PullRequestCreationPolicy, tt.wantValue, "loaded pull_request_creation_policy")
		})
	}
}

func TestApplyLiveStateActionsEdgeCases(t *testing.T) {
	t.Run("disabled actions clears allowed and selected", func(t *testing.T) {
		cfg, err := DefaultConfig("MIT")
		if err != nil {
			t.Fatal(err)
		}
		warnings := ApplyLiveState(cfg, LiveState{
			Actions: &model.ActionsSettings{
				Enabled:            new(false),
				AllowedActions:     new(""),
				SHAPinningRequired: new(true),
				GitHubOwnedAllowed: new(true),
				VerifiedAllowed:    new(true),
				PatternsAllowed:    &[]string{"actions/*"},
			},
		}, nil)
		if len(warnings) != 0 {
			t.Fatalf("warnings = %v, want none", warnings)
		}
		if cfg.Actions == nil {
			t.Fatal("cfg.Actions is nil, want enabled=false preserved")
		}
		testutil.AssertPtrEqual(t, cfg.Actions.Enabled, new(false), "actions.enabled")
		if cfg.Actions.AllowedActions != nil || cfg.Actions.GitHubOwnedAllowed != nil ||
			cfg.Actions.VerifiedAllowed != nil || cfg.Actions.PatternsAllowed != nil {
			t.Fatalf("disabled actions retained allowed or selected fields: %+v", cfg.Actions)
		}
	})

	t.Run("incomplete selected omits allowed_actions with warning", func(t *testing.T) {
		cfg, err := DefaultConfig("MIT")
		if err != nil {
			t.Fatal(err)
		}
		warnings := ApplyLiveState(cfg, LiveState{
			Actions: &model.ActionsSettings{
				Enabled:            new(true),
				AllowedActions:     new("selected"),
				SHAPinningRequired: new(true),
			},
		}, nil)
		if len(warnings) != 1 {
			t.Fatalf("warnings = %v (len %d), want 1", warnings, len(warnings))
		}
		if cfg.Actions == nil || cfg.Actions.AllowedActions != nil {
			t.Fatalf("cfg.Actions = %+v, want non-nil with AllowedActions nil", cfg.Actions)
		}
		testutil.AssertPtrEqual(t, cfg.Actions.Enabled, new(true), "actions.enabled")
		testutil.AssertPtrEqual(t, cfg.Actions.SHAPinningRequired, new(true), "actions.sha_pinning_required")
	})

	t.Run("retention outside 1..90 omitted and empty actions becomes nil", func(t *testing.T) {
		for _, days := range []int{0, 400} {
			cfg, err := DefaultConfig("MIT")
			if err != nil {
				t.Fatal(err)
			}
			warnings := ApplyLiveState(cfg, LiveState{
				Actions: &model.ActionsSettings{
					ArtifactAndLogRetention: &model.ArtifactAndLogRetentionSettings{Days: new(days)},
				},
			}, nil)
			if len(warnings) != 1 {
				t.Fatalf("days=%d: warnings = %v (len %d), want 1", days, warnings, len(warnings))
			}
			if cfg.Actions != nil {
				t.Fatalf("days=%d: cfg.Actions = %+v, want nil when no Actions fields remain", days, cfg.Actions)
			}
		}
	})
}

func TestApplyLiveStateSetupRulesetLabelsAndVariables(t *testing.T) {
	cfg, err := DefaultConfig("MIT")
	if err != nil {
		t.Fatal(err)
	}
	warnings := ApplyLiveState(cfg, LiveState{
		CodeScanning: &model.CodeScanningSettings{
			State:       new("configured"),
			QuerySuite:  new("extended"),
			ThreatModel: new("remote"),
			Languages:   &[]string{"go", "actions"},
		},
		CodeQuality: &model.CodeQualitySettings{
			State:     new("bogus"),
			Languages: &[]string{"go"},
		},
		Ruleset: &model.RulesetSettings{
			Enforcement:  new("evaluate"),
			BypassActors: &[]model.RulesetBypassActor{},
		},
		Labels: []model.LabelEntry{
			{Name: "bug", Color: "d73a4a", Description: "Broken"},
			{Name: "no-desc", Color: "ffffff", Description: ""},
			{Name: "Bug", Color: "000000", Description: "Duplicate casing"},
		},
		Variables: []model.VariableEntry{},
	}, nil)

	// Expect 4 warnings: invalid code_quality, evaluate ruleset, no-desc label, duplicate Bug label.
	if len(warnings) != 4 {
		t.Fatalf("warnings = %v (len %d), want 4", warnings, len(warnings))
	}
	if cfg.CodeScanning == nil || cfg.CodeScanning.Languages == nil || len(*cfg.CodeScanning.Languages) != 0 {
		t.Fatalf("CodeScanning = %+v, want Languages = &[]string{}", cfg.CodeScanning)
	}
	if cfg.CodeQuality != nil {
		t.Fatalf("CodeQuality = %+v, want nil for invalid state", cfg.CodeQuality)
	}
	if cfg.Ruleset != nil {
		t.Fatalf("Ruleset = %+v, want nil for evaluate enforcement", cfg.Ruleset)
	}
	wantLabels := []model.LabelEntry{{Name: "bug", Color: "d73a4a", Description: "Broken"}}
	if !reflect.DeepEqual(cfg.Labels, wantLabels) {
		t.Fatalf("Labels = %+v, want %+v", cfg.Labels, wantLabels)
	}
	if cfg.Variables != nil {
		t.Fatalf("Variables = %#v, want nil for empty live slice", cfg.Variables)
	}

	dir := t.TempDir()
	if err := Write(dir, cfg, "2026-04-01", "Initially fitted"); err != nil {
		t.Fatalf("Write() error: %v", err)
	}
	if _, err := Load(dir); err != nil {
		t.Fatalf("Load() error: %v", err)
	}
}

func TestApplyLiveStateVariablesValidation(t *testing.T) {
	t.Run("omits invalid reserved nil oversized and duplicate entries", func(t *testing.T) {
		cfg, err := DefaultConfig("MIT")
		if err != nil {
			t.Fatal(err)
		}
		warnings := ApplyLiveState(cfg, LiveState{
			Variables: []model.VariableEntry{
				{Name: "1BAD-NAME", Value: new("x")},
				{Name: "GitHub_TOKEN", Value: new("x")},
				{Name: "APP_ENV", Value: nil},
				{Name: "APP_ENV", Value: new("prod")},
				{Name: "app_env", Value: new("dup")},
				{Name: "OVERSIZED", Value: new(strings.Repeat("a", maxVariableValueSize+1))},
			},
		}, nil)

		if len(warnings) != 5 {
			t.Fatalf("warnings = %v (len %d), want 5", warnings, len(warnings))
		}
		if len(cfg.Variables) != 1 || cfg.Variables[0].Name != "APP_ENV" || cfg.Variables[0].Value == nil || *cfg.Variables[0].Value != "prod" {
			t.Fatalf("Variables = %+v, want only APP_ENV=prod", cfg.Variables)
		}
		if err := ValidateVariables(cfg); err != nil {
			t.Fatalf("ValidateVariables() error: %v", err)
		}
		dir := t.TempDir()
		if err := Write(dir, cfg, "2026-04-01", "Initially fitted"); err != nil {
			t.Fatalf("Write() error: %v", err)
		}
		loaded, err := Load(dir)
		if err != nil {
			t.Fatalf("Load() error: %v", err)
		}
		if len(loaded.Variables) != 1 || loaded.Variables[0].Name != "APP_ENV" || loaded.Variables[0].Value == nil || *loaded.Variables[0].Value != "prod" {
			t.Fatalf("loaded Variables = %+v, want only APP_ENV=prod", loaded.Variables)
		}
	})

	t.Run("sets variables to nil when no entries survive", func(t *testing.T) {
		cfg, err := DefaultConfig("MIT")
		if err != nil {
			t.Fatal(err)
		}
		warnings := ApplyLiveState(cfg, LiveState{
			Variables: []model.VariableEntry{
				{Name: "BAD-NAME", Value: new("x")},
				{Name: "MISSING", Value: nil},
			},
		}, nil)

		if len(warnings) != 2 {
			t.Fatalf("warnings = %v (len %d), want 2", warnings, len(warnings))
		}
		if cfg.Variables != nil {
			t.Fatalf("Variables = %#v, want nil", cfg.Variables)
		}
		if err := ValidateVariables(cfg); err != nil {
			t.Fatalf("ValidateVariables() error: %v", err)
		}
		dir := t.TempDir()
		if err := Write(dir, cfg, "2026-04-01", "Initially fitted"); err != nil {
			t.Fatalf("Write() error: %v", err)
		}
		loaded, err := Load(dir)
		if err != nil {
			t.Fatalf("Load() error: %v", err)
		}
		if loaded.Variables != nil {
			t.Fatalf("loaded Variables = %#v, want nil", loaded.Variables)
		}
	})

	t.Run("caps variables at maxVariables with one warning per excess entry", func(t *testing.T) {
		cfg, err := DefaultConfig("MIT")
		if err != nil {
			t.Fatal(err)
		}
		liveVars := make([]model.VariableEntry, 0, maxVariables+2)
		for i := range maxVariables + 2 {
			liveVars = append(liveVars, model.VariableEntry{
				Name:  fmt.Sprintf("VAR_%d", i),
				Value: new("v"),
			})
		}
		warnings := ApplyLiveState(cfg, LiveState{Variables: liveVars}, nil)

		if len(warnings) != 2 {
			t.Fatalf("warnings = %v (len %d), want 2", warnings, len(warnings))
		}
		if len(cfg.Variables) != maxVariables {
			t.Fatalf("len(Variables) = %d, want %d", len(cfg.Variables), maxVariables)
		}
		if err := ValidateVariables(cfg); err != nil {
			t.Fatalf("ValidateVariables() error: %v", err)
		}
		dir := t.TempDir()
		if err := Write(dir, cfg, "2026-04-01", "Initially fitted"); err != nil {
			t.Fatalf("Write() error: %v", err)
		}
		loaded, err := Load(dir)
		if err != nil {
			t.Fatalf("Load() error: %v", err)
		}
		if len(loaded.Variables) != maxVariables {
			t.Fatalf("len(loaded.Variables) = %d, want %d", len(loaded.Variables), maxVariables)
		}
	})
}
