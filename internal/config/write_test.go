package config

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/wimpysworld/tailor/internal/model"
	"github.com/wimpysworld/tailor/internal/swatch"
)

// wantSpecOutput is the expected output of Write for DefaultConfig("BlueOak-1.0.0") on 2026-03-02.
const wantSpecOutput = `# Initially fitted by tailor on 2026-03-02
license: BlueOak-1.0.0

languages:
  go: false
  rust: false
  python: false
  shell: false
  javascript: false

# Model Context Protocol integrations are opt-in.
mcp:
  blender: false
  playwright: false

repository:
  has_wiki: false
  has_discussions: false
  has_projects: false
  has_issues: true
  pull_request_creation_policy: all
  allow_merge_commit: false
  allow_squash_merge: true
  allow_rebase_merge: true
  squash_merge_commit_title: PR_TITLE
  squash_merge_commit_message: PR_BODY
  delete_branch_on_merge: true
  allow_update_branch: true
  allow_auto_merge: true
  web_commit_signoff_required: false
  private_vulnerability_reporting_enabled: true
  vulnerability_alerts_enabled: true
  automated_security_fixes_enabled: true
  default_workflow_permissions: read
  can_approve_pull_request_reviews: false
  secret_scanning: enabled
  secret_scanning_push_protection: enabled
  secret_scanning_non_provider_patterns: enabled

immutable_releases:
  enabled: false

actions:
  # Options: all, local_only, selected. SHA pinning applies separately.
  # selected requires github_owned_allowed, verified_allowed, and patterns_allowed.
  enabled: true
  allowed_actions: all
  sha_pinning_required: false
  fork_pr_contributor_approval:
    approval_policy: first_time_contributors

code_scanning:
  state: configured
  query_suite: default
  threat_model: remote
  # An empty list means GitHub detects the languages. Valid values:
  # actions, c-cpp, csharp, go, java-kotlin, javascript-typescript, python, ruby, swift
  languages: []

code_quality:
  state: not-configured
  # An empty list means GitHub detects the languages. Valid values:
  # csharp, go, java-kotlin, javascript-typescript, python, ruby
  languages: []

ruleset:
  # Tailor manages one ruleset named "Tailor" and owns it entirely.
  # active enforces the rules. disabled keeps the ruleset on GitHub but
  # GitHub ignores it, so a hand-made ruleset can govern instead.
  enforcement: active
  bypass_actors:
    # actor_type: RepositoryRole, Team, User, Integration, DeployKey
    # RepositoryRole actor_id: 2 maintain, 4 write, 5 admin
    # bypass_mode: always, pull_request, exempt
    - actor_id: 5
      actor_type: RepositoryRole
      bypass_mode: always
  conditions:
    ref_name:
      # Branch names or fnmatch patterns in refs/heads/<name> form.
      # include also accepts ~DEFAULT_BRANCH and ~ALL.
      include:
        - ~DEFAULT_BRANCH
      exclude: []
  rules:
    creation: false
    update: false
    deletion: true
    required_linear_history: false
    required_signatures: false
    non_fast_forward: true
    pull_request:
      enabled: true
      parameters:
        required_approving_review_count: 1
        dismiss_stale_reviews_on_push: true
        require_code_owner_review: false
        require_last_push_approval: false
        required_review_thread_resolution: true
        require_extra_approval_for_unattributed_changes: true
        # Any combination of merge, squash, rebase. At least one.
        allowed_merge_methods:
          - squash
          - rebase
    required_status_checks:
      enabled: false
      parameters:
        # Require branches to be up to date before merging.
        strict_required_status_checks_policy: false
        # Do not require status checks on creation.
        do_not_enforce_on_create: false
        # context is the check name as shown on a pull request. For a GitHub
        # Actions job that is the job's name. integration_id is optional and
        # restricts the check to one app; 15368 is GitHub Actions.
        required_status_checks: []
    code_scanning:
      enabled: false
      parameters:
        # tool is the tool name as GitHub shows it, for example CodeQL.
        # alerts_threshold: none, errors, errors_and_warnings, all
        # security_alerts_threshold: none, critical, high_or_higher, medium_or_higher, all
        code_scanning_tools:
          - tool: CodeQL
            alerts_threshold: errors
            security_alerts_threshold: high_or_higher

# Pages is opt-in. Omission or enabled: false leaves Pages unmanaged.
# generator: static (default) creates a starter in an empty path. Hugo and Jekyll need an existing site.
# path: project-relative source directory, default pages.
# branch: omit to use the current repository default branch.
# cname: omit to preserve the domain, use "" to clear it, or set a domain.
pages:
  enabled: false
  generator: static
  path: pages
  links:
    website: https://wimpys.world/
    forum: ""
    x: ""
    bluesky: https://bsky.app/profile/wimpys.world
    mastodon: "https://wimpysworld.social/@martin"
    linkedin: https://linkedin.com/in/martinwimpress
    slack: ""
    discord: https://discord.com/invite/vUsydfP
    matrix: "https://matrix.to/#/@wimpress:matrix.org"
    irc: ""
    telegram: ""
    youtube: https://youtube.com/WimpysWorld
    twitch: https://twitch.tv/WimpysWorld
    peertube: ""
    tiktok: ""
    podcast: https://linuxmatters.sh
    instagram: ""
    pixelfed: ""
    steam: https://steamcommunity.com/id/wimpress/
    itchio: https://wimpress.itch.io/
    patreon: ""
    github_sponsors: https://github.com/sponsors/flexiondotorg
    kofi: ""
    email: ""
    feed: ""
  # branch: main
  # cname: www.example.com
  # Static only. Omit links to leave the page unchanged; {} clears its marked links.
  # Use full HTTPS URLs, or a bare address for email. Empty values add no icon.
  # links:
  #   website: https://example.com
  #   email: hello@example.com

# Social assets are opt-in. Omission or enabled: false leaves social assets unmanaged.
social:
  enabled: false
  theme: dark
  og:
    output: pages/og.png
    include_preview: false
  readme:
    header: true
    preferred_links: []
    community: auto
    packages: []
    demo: true
    stats: true
    star_history:
      enabled: true
      min_stars: 25
      min_days: 30
    sponsors: auto
    contributors: true
    footer: true
  live:
    branch: social-assets
    schedule: "0 4 * * *"

labels:
  - name: bug
    color: d20f39
    description: "Something isn't working"

  - name: documentation
    color: 04a5e5
    description: Documentation improvement

  - name: duplicate
    color: 8839ef
    description: Already exists

  - name: enhancement
    color: 1e66f5
    description: New feature request

  - name: good first issue
    color: 40a02b
    description: Good for newcomers

  - name: help wanted
    color: "179299"
    description: Extra attention needed

  - name: invalid
    color: e64553
    description: Not valid or relevant

  - name: question
    color: 7287fd
    description: Needs more information

  - name: wontfix
    color: dc8a78
    description: Will not be worked on

  - name: dependencies
    color: fe640b
    description: Dependency update

  - name: github_actions
    color: ea76cb
    description: GitHub Actions update

  - name: hacktoberfest-accepted
    color: df8e1d
    description: Hacktoberfest contribution

# Repository Actions variables are non-secret values.
# Tailor creates or updates only declared variables and leaves others unchanged.
# variables:
#   - name: DEPLOY_REGION
#     value: "eu-west-2"
#   - name: RELEASE_SUFFIX
#     value: ""

swatches:
  - path: .github/dependabot.yml
    alteration: first-fit

  - path: .github/FUNDING.yml
    alteration: first-fit

  - path: .github/ISSUE_TEMPLATE/bug_report.yml
    alteration: always

  - path: .github/ISSUE_TEMPLATE/feature_request.yml
    alteration: always

  - path: .github/ISSUE_TEMPLATE/config.yml
    alteration: first-fit

  - path: .github/pull_request_template.md
    alteration: never

  - path: SECURITY.md
    alteration: always

  - path: CODE_OF_CONDUCT.md
    alteration: always

  - path: CONTRIBUTING.md
    alteration: always

  - path: SUPPORT.md
    alteration: always

  - path: justfile
    alteration: first-fit

  - path: flake.nix
    alteration: first-fit

  - path: .gitignore
    alteration: first-fit

  - path: .envrc
    alteration: first-fit

  - path: cubic.yaml
    alteration: first-fit

  - path: .github/workflows/tailor-pages.yml
    alteration: always

  - path: pages/index.html
    alteration: first-fit

  - path: pages/style.css
    alteration: first-fit

  - path: pages/theme.js
    alteration: first-fit

  - path: pages/icon.svg
    alteration: first-fit

  - path: wiki/Home.md
    alteration: first-fit

  - path: wiki/_Sidebar.md
    alteration: first-fit

  - path: wiki/_Footer.md
    alteration: first-fit

  - path: .github/workflows/tailor-wiki.yml
    alteration: always

  - path: .tailor.yml
    alteration: always
`

// writeConfig writes cfg into a fresh temporary directory and returns the
// content of the ConfigSwatchPath file that Write produced.
func writeConfig(t *testing.T, cfg *Config, date, action string) string {
	t.Helper()
	dir := t.TempDir()
	if err := Write(dir, cfg, date, action); err != nil {
		t.Fatalf("Write: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(dir, ConfigSwatchPath))
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	return string(got)
}

func TestWriteDefaultConfigMatchesSpec(t *testing.T) {
	cfg, err := DefaultConfig("BlueOak-1.0.0")
	if err != nil {
		t.Fatalf("DefaultConfig: %v", err)
	}

	got := writeConfig(t, cfg, "2026-03-02", "Initially fitted")

	if got != wantSpecOutput {
		t.Errorf("output does not match spec\n--- got ---\n%s\n--- want ---\n%s", got, wantSpecOutput)
	}
}

func TestWriteMCP(t *testing.T) {
	for _, tt := range []struct {
		name string
		mcp  *MCPSettings
		want string
	}{
		{name: "absent"},
		{name: "empty", mcp: &MCPSettings{}, want: "mcp: {}"},
		{name: "disabled", mcp: &MCPSettings{Playwright: new(false)}, want: "mcp:\n  playwright: false"},
		{name: "enabled", mcp: &MCPSettings{Playwright: new(true)}, want: "mcp:\n  playwright: true"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := writeConfig(t, &Config{License: "MIT", MCP: tt.mcp}, "2026-09-18", "Altered")
			if tt.want == "" {
				if strings.Contains(got, "\nmcp:") {
					t.Fatalf("output contains absent MCP section:\n%s", got)
				}
				return
			}
			if !strings.Contains(got, "\n"+tt.want+"\n") {
				t.Fatalf("output does not contain %q:\n%s", tt.want, got)
			}
		})
	}
}

func TestWriteCreatesFile(t *testing.T) {
	dir := t.TempDir()
	configFile := filepath.Join(dir, ".tailor.yml")

	if _, err := os.Stat(configFile); err == nil {
		t.Fatal(".tailor.yml already exists before Write")
	}

	cfg := &Config{
		License: "MIT",
		Repository: &model.RepositorySettings{
			HasWiki: new(false),
		},
		Swatches: []SwatchEntry{
			{Path: "justfile", Alteration: swatch.FirstFit},
		},
	}

	if err := Write(dir, cfg, "2026-01-01", "Initially fitted"); err != nil {
		t.Fatalf("Write: %v", err)
	}

	info, err := os.Stat(configFile)
	if err != nil {
		t.Fatalf(".tailor.yml not created: %v", err)
	}
	if info.IsDir() {
		t.Error(".tailor.yml is a directory, want file")
	}
	if runtime.GOOS != "windows" {
		if got, want := info.Mode().Perm(), os.FileMode(0o644); got != want {
			t.Errorf(".tailor.yml permissions = %v, want %v", got, want)
		}
	}
}

func TestWriteReplacesExistingConfig(t *testing.T) {
	dir := t.TempDir()
	configFile := filepath.Join(dir, ".tailor.yml")
	if err := os.WriteFile(configFile, []byte("old config\n"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	cfg := &Config{
		License: "MIT",
		Swatches: []SwatchEntry{
			{Path: "justfile", Alteration: swatch.FirstFit},
		},
	}
	if err := Write(dir, cfg, "2026-08-25", "Refitted"); err != nil {
		t.Fatalf("Write: %v", err)
	}

	written, err := os.ReadFile(configFile)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if strings.Contains(string(written), "old config") {
		t.Errorf(".tailor.yml still contains old content:\n%s", written)
	}
	if !strings.Contains(string(written), "# Refitted by tailor on 2026-08-25") {
		t.Errorf(".tailor.yml does not contain replacement content:\n%s", written)
	}

	if runtime.GOOS != "windows" {
		info, err := os.Stat(configFile)
		if err != nil {
			t.Fatalf("Stat: %v", err)
		}
		if got, want := info.Mode().Perm(), os.FileMode(0o600); got != want {
			t.Errorf(".tailor.yml permissions = %v, want preserved %v", got, want)
		}
	}
}

func TestWriteCleansUpTemporaryConfigAfterRenameFailure(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, ".tailor.yml"), 0o755); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}

	cfg := &Config{
		License: "MIT",
		Swatches: []SwatchEntry{
			{Path: "justfile", Alteration: swatch.FirstFit},
		},
	}
	if err := Write(dir, cfg, "2026-08-25", "Refitted"); err == nil {
		t.Fatal("Write() error = nil, want rename error")
	}

	temps, err := filepath.Glob(filepath.Join(dir, ".tailor.yml.tmp-*"))
	if err != nil {
		t.Fatalf("Glob: %v", err)
	}
	if len(temps) != 0 {
		t.Errorf("temporary config files remain after rename failure: %v", temps)
	}
}

func TestWriteRejectsConfigSymlinkOutsideProjectRoot(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "outside.yml")
	wantOutside := []byte("outside must stay unchanged\n")
	if err := os.WriteFile(outside, wantOutside, 0o644); err != nil {
		t.Fatalf("WriteFile(%q): %v", outside, err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, ".tailor.yml")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}

	cfg := &Config{
		License: "MIT",
		Swatches: []SwatchEntry{
			{Path: "justfile", Alteration: swatch.FirstFit},
		},
	}
	if err := Write(dir, cfg, "2026-08-23", "Refitted"); err == nil {
		t.Fatal("Write() error = nil, want root-confinement error")
	}

	gotOutside, err := os.ReadFile(outside)
	if err != nil {
		t.Fatalf("ReadFile(%q): %v", outside, err)
	}
	if string(gotOutside) != string(wantOutside) {
		t.Errorf("outside config = %q, want %q", gotOutside, wantOutside)
	}
	info, err := os.Lstat(filepath.Join(dir, ".tailor.yml"))
	if err != nil {
		t.Fatalf("Lstat(.tailor.yml): %v", err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		t.Errorf(".tailor.yml mode = %v, want symlink", info.Mode())
	}
}

func TestWriteOptionalFieldsPresent(t *testing.T) {
	cfg := &Config{
		License: "Apache-2.0",
		Repository: &model.RepositorySettings{
			Description:                       new("My project"),
			Homepage:                          new("https://example.com"),
			HasWiki:                           new(true),
			HasDiscussions:                    new(false),
			HasProjects:                       new(false),
			HasIssues:                         new(true),
			AllowMergeCommit:                  new(true),
			AllowSquashMerge:                  new(true),
			AllowRebaseMerge:                  new(false),
			SquashMergeCommitTitle:            new("PR_TITLE"),
			SquashMergeCommitMessage:          new("COMMIT_MESSAGES"),
			MergeCommitTitle:                  new("PR_TITLE"),
			MergeCommitMessage:                new("PR_BODY"),
			DeleteBranchOnMerge:               new(true),
			AllowUpdateBranch:                 new(true),
			AllowAutoMerge:                    new(false),
			WebCommitSignoffRequired:          new(true),
			PrivateVulnerabilityReportEnabled: new(true),
			VulnerabilityAlertsEnabled:        new(false),
			AutomatedSecurityFixesEnabled:     new(true),
			DefaultWorkflowPermissions:        new("write"),
			CanApprovePullRequestReviews:      new(true),
		},
		Swatches: []SwatchEntry{
			{Path: "justfile", Alteration: swatch.FirstFit},
		},
	}

	want := `# Initially fitted by tailor on 2026-03-02
license: Apache-2.0

repository:
  description: My project
  homepage: https://example.com
  has_wiki: true
  has_discussions: false
  has_projects: false
  has_issues: true
  allow_merge_commit: true
  allow_squash_merge: true
  allow_rebase_merge: false
  squash_merge_commit_title: PR_TITLE
  squash_merge_commit_message: COMMIT_MESSAGES
  merge_commit_title: PR_TITLE
  merge_commit_message: PR_BODY
  delete_branch_on_merge: true
  allow_update_branch: true
  allow_auto_merge: false
  web_commit_signoff_required: true
  private_vulnerability_reporting_enabled: true
  vulnerability_alerts_enabled: false
  automated_security_fixes_enabled: true
  default_workflow_permissions: write
  can_approve_pull_request_reviews: true

# Repository Actions variables are non-secret values.
# Tailor creates or updates only declared variables and leaves others unchanged.
# variables:
#   - name: DEPLOY_REGION
#     value: "eu-west-2"
#   - name: RELEASE_SUFFIX
#     value: ""

swatches:
  - path: justfile
    alteration: first-fit
`

	got := writeConfig(t, cfg, "2026-03-02", "Initially fitted")

	if got != want {
		t.Errorf("output mismatch with optional fields present\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}
}

func TestWriteOptionalFieldsOmitted(t *testing.T) {
	cfg := &Config{
		License: "MIT",
		Repository: &model.RepositorySettings{
			// Description, Homepage, MergeCommitTitle, MergeCommitMessage are nil.
			HasWiki:                      new(false),
			HasDiscussions:               new(false),
			HasProjects:                  new(false),
			HasIssues:                    new(true),
			AllowMergeCommit:             new(false),
			AllowSquashMerge:             new(true),
			AllowRebaseMerge:             new(true),
			SquashMergeCommitTitle:       new("PR_TITLE"),
			SquashMergeCommitMessage:     new("PR_BODY"),
			DeleteBranchOnMerge:          new(true),
			AllowUpdateBranch:            new(true),
			AllowAutoMerge:               new(true),
			WebCommitSignoffRequired:     new(false),
			DefaultWorkflowPermissions:   new("read"),
			CanApprovePullRequestReviews: new(false),
		},
		Swatches: []SwatchEntry{
			{Path: "justfile", Alteration: swatch.FirstFit},
		},
	}

	want := `# Initially fitted by tailor on 2026-03-02
license: MIT

repository:
  has_wiki: false
  has_discussions: false
  has_projects: false
  has_issues: true
  allow_merge_commit: false
  allow_squash_merge: true
  allow_rebase_merge: true
  squash_merge_commit_title: PR_TITLE
  squash_merge_commit_message: PR_BODY
  delete_branch_on_merge: true
  allow_update_branch: true
  allow_auto_merge: true
  web_commit_signoff_required: false
  default_workflow_permissions: read
  can_approve_pull_request_reviews: false

# Repository Actions variables are non-secret values.
# Tailor creates or updates only declared variables and leaves others unchanged.
# variables:
#   - name: DEPLOY_REGION
#     value: "eu-west-2"
#   - name: RELEASE_SUFFIX
#     value: ""

swatches:
  - path: justfile
    alteration: first-fit
`

	got := writeConfig(t, cfg, "2026-03-02", "Initially fitted")

	if got != want {
		t.Errorf("output mismatch with optional fields omitted\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}
}

func TestWriteYAMLSpecialCharactersQuoted(t *testing.T) {
	desc := `My project: a tool for #things`
	cfg := &Config{
		License: "MIT",
		Repository: &model.RepositorySettings{
			Description:      &desc,
			HasWiki:          new(false),
			AllowSquashMerge: new(true),
		},
		Swatches: []SwatchEntry{
			{Path: "justfile", Alteration: swatch.FirstFit},
		},
	}

	got := writeConfig(t, cfg, "2026-03-04", "Initially fitted")

	// The output must be valid YAML that round-trips through yaml.Unmarshal.
	var parsed Config
	if err := yaml.Unmarshal([]byte(got), &parsed); err != nil {
		t.Fatalf("output is not valid YAML: %v\n--- output ---\n%s", err, got)
	}

	if parsed.Repository == nil || parsed.Repository.Description == nil {
		t.Fatal("parsed Repository.Description is nil")
	}
	if *parsed.Repository.Description != desc {
		t.Errorf("round-tripped Description = %q, want %q", *parsed.Repository.Description, desc)
	}
}

func TestWriteDescriptionUnicode(t *testing.T) {
	tests := []struct {
		name        string
		description string
		literal     string
	}{
		{"emoji", "Tailor 🪡", "🪡"},
		{"quoted emoji", `Tailor: "🪡" #templates`, "🪡"},
		{"emoji sequence", "Tools 👩🏽‍💻 🇬🇧 ❤️", "👩🏽‍💻 🇬🇧 ❤️"},
		{"non-BMP text", "Letters 𐐀 and 𠮷", "𐐀 and 𠮷"},
		{"literal escape", `Literal \U0001FAA1`, `\U0001FAA1`},
		{"emoji and literal escape", `🪡: \U0001FAA1 \\U0001FAA1`, "🪡"},
		{"backslash before emoji", `\🪡 \\🪡`, "🪡"},
		{"non-printable non-BMP", "🪡\U000E0001", `\U000E0001`},
		{"control characters", "🪡\n\t\r\x00\x1b\u0085\u2028\u2029", "🪡"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &Config{
				License: "MIT",
				Repository: &model.RepositorySettings{
					Description: &tt.description,
				},
			}
			for _, verb := range []string{"Initially fitted", "Refitted"} {
				written := writeConfig(t, cfg, "2026-09-06", verb)
				if !strings.Contains(written, tt.literal) {
					t.Errorf("%s output does not contain literal %q: %s", verb, tt.literal, written)
				}
				var parsed Config
				if err := yaml.Unmarshal([]byte(written), &parsed); err != nil {
					t.Fatalf("%s output is not valid YAML: %v", verb, err)
				}
				if parsed.Repository == nil || parsed.Repository.Description == nil {
					t.Fatal("parsed Repository.Description is nil")
				}
				if *parsed.Repository.Description != tt.description {
					t.Errorf("%s description = %q, want %q", verb, *parsed.Repository.Description, tt.description)
				}
			}
		})
	}
}

func TestWriteDynamicScalarsRoundTrip(t *testing.T) {
	topics := []string{"? topic"}
	patterns := []string{"- actions pattern"}
	cfg := &Config{
		License: "- licence",
		Repository: &model.RepositorySettings{
			Description: new("- repository description"),
			Homepage:    new("? repository homepage"),
			Topics:      &topics,
		},
		Actions: &model.ActionsSettings{
			AllowedActions:  new("? actions policy"),
			PatternsAllowed: &patterns,
		},
		Labels: []model.LabelEntry{
			{
				Name:        "- label name",
				Color:       "? label colour",
				Description: "- label description",
			},
		},
		Swatches: []SwatchEntry{
			{Path: "justfile", Alteration: swatch.FirstFit},
		},
	}

	written := writeConfig(t, cfg, "2026-08-25", "Refitted")

	var parsed Config
	if err := yaml.Unmarshal([]byte(written), &parsed); err != nil {
		t.Fatalf("output is not valid YAML: %v\n--- output ---\n%s", err, written)
	}
	if !reflect.DeepEqual(parsed, *cfg) {
		t.Errorf("round-tripped config = %#v, want %#v", parsed, *cfg)
	}
}

func TestWriteVariablesRoundTrip(t *testing.T) {
	values := []string{"", "plain", "true", "123", " leading and trailing ", "\t \r\n", "line one\nline two\n", "\"quoted\" \\path", "café 日本 🧵", "{{GITHUB_USERNAME}}", "\\U0001F9F5 🧵", "\u0085\u2028\u2029"}
	for _, value := range values {
		t.Run(value, func(t *testing.T) {
			cfg := &Config{
				License:   "none",
				Variables: []model.VariableEntry{{Name: "EXAMPLE", Value: new(value)}},
			}
			dir := t.TempDir()
			if err := Write(dir, cfg, "2026-09-07", "Refitted"); err != nil {
				t.Fatal(err)
			}
			got, err := Load(dir)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got.Variables, cfg.Variables) {
				t.Fatalf("variables = %#v, want %#v", got.Variables, cfg.Variables)
			}
			data, err := os.ReadFile(filepath.Join(dir, ConfigSwatchPath))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(data), "    value: \"") {
				t.Fatalf("variable value is not double-quoted: %s", data)
			}
			if strings.Contains(string(data), "# variables:") {
				t.Fatal("declared variables also include the commented example")
			}
		})
	}
}

func TestWriteVariablesAbsent(t *testing.T) {
	for _, variables := range [][]model.VariableEntry{nil, {}} {
		cfg := &Config{License: "none", Variables: variables}
		written := writeConfig(t, cfg, "2026-09-07", "Refitted")
		if strings.Contains(written, "\nvariables:") {
			t.Fatal("absent variables produced an active section")
		}
		if !strings.Contains(written, "# variables:") || !strings.Contains(written, "#     value: \"\"") {
			t.Fatal("absent variables did not produce the commented example")
		}
	}
}

func TestWriteHomepageRoundTrips(t *testing.T) {
	tests := []struct {
		name     string
		homepage string
	}{
		{"plain URL", "https://example.com"},
		{"contains space", "https://example.com/my page"},
		{"contains space hash", "https://example.com #fragment"},
		{"contains colon tab", "https://example.com/a:\tb"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &Config{
				License: "MIT",
				Repository: &model.RepositorySettings{
					Homepage: &tc.homepage,
					HasWiki:  new(false),
				},
				Swatches: []SwatchEntry{
					{Path: "justfile", Alteration: swatch.FirstFit},
				},
			}

			got := writeConfig(t, cfg, "2026-03-04", "Initially fitted")

			var parsed Config
			if err := yaml.Unmarshal([]byte(got), &parsed); err != nil {
				t.Fatalf("output is not valid YAML: %v\n--- output ---\n%s", err, got)
			}

			if parsed.Repository == nil || parsed.Repository.Homepage == nil {
				t.Fatal("parsed Repository.Homepage is nil")
			}
			if *parsed.Repository.Homepage != tc.homepage {
				t.Errorf("round-tripped Homepage = %q, want %q", *parsed.Repository.Homepage, tc.homepage)
			}
		})
	}
}

func TestWriteTopicsPreserved(t *testing.T) {
	topics := []string{"go", "cli", "template"}
	cfg := &Config{
		License: "MIT",
		Repository: &model.RepositorySettings{
			HasWiki: new(false),
			Topics:  &topics,
		},
		Swatches: []SwatchEntry{
			{Path: "justfile", Alteration: swatch.FirstFit},
		},
	}

	output := writeConfig(t, cfg, "2026-03-10", "Refitted")
	if !strings.Contains(output, "topics:") {
		t.Fatalf("output missing topics:\n%s", output)
	}

	var parsed Config
	if err := yaml.Unmarshal([]byte(output), &parsed); err != nil {
		t.Fatalf("output is not valid YAML: %v\n--- output ---\n%s", err, output)
	}

	if parsed.Repository == nil || parsed.Repository.Topics == nil {
		t.Fatal("parsed Repository.Topics is nil")
	}
	if len(*parsed.Repository.Topics) != 3 {
		t.Fatalf("topics length = %d, want 3", len(*parsed.Repository.Topics))
	}
	for i, want := range topics {
		if (*parsed.Repository.Topics)[i] != want {
			t.Errorf("topic[%d] = %q, want %q", i, (*parsed.Repository.Topics)[i], want)
		}
	}
}

func TestWriteTopicsOmittedWhenNil(t *testing.T) {
	cfg := &Config{
		License: "MIT",
		Repository: &model.RepositorySettings{
			HasWiki: new(false),
			// Nil topics are omitted from output.
		},
		Swatches: []SwatchEntry{
			{Path: "justfile", Alteration: swatch.FirstFit},
		},
	}

	got := writeConfig(t, cfg, "2026-03-10", "Refitted")

	if strings.Contains(got, "topics:") {
		t.Errorf("output contains 'topics:' when Topics is nil:\n%s", got)
	}
}

func TestWriteEmptyTopicsRoundTrip(t *testing.T) {
	topics := []string{}
	cfg := &Config{
		License: "MIT",
		Repository: &model.RepositorySettings{
			HasWiki: new(false),
			Topics:  &topics,
		},
		Swatches: []SwatchEntry{
			{Path: "justfile", Alteration: swatch.FirstFit},
		},
	}

	output := writeConfig(t, cfg, "2026-03-10", "Refitted")
	if !strings.Contains(output, "topics: []") {
		t.Fatalf("expected 'topics: []' in output, got:\n%s", output)
	}

	// An explicit empty list must survive encoding so it can clear remote topics.
	var parsed Config
	if err := yaml.Unmarshal([]byte(output), &parsed); err != nil {
		t.Fatalf("output is not valid YAML: %v\n--- output ---\n%s", err, output)
	}

	if parsed.Repository == nil || parsed.Repository.Topics == nil {
		t.Fatal("round-tripped Topics is nil, want non-nil empty slice")
	}
	if len(*parsed.Repository.Topics) != 0 {
		t.Errorf("round-tripped Topics length = %d, want 0", len(*parsed.Repository.Topics))
	}
}

func TestWriteNilRepositoryOmitted(t *testing.T) {
	cfg := &Config{
		License: "MIT",
		Swatches: []SwatchEntry{
			{Path: "justfile", Alteration: swatch.FirstFit},
		},
	}

	output := writeConfig(t, cfg, "2026-03-04", "Initially fitted")
	if strings.Contains(output, "repository:") {
		t.Errorf("output contains 'repository:' when Repository is nil:\n%s", output)
	}

	var parsed Config
	if err := yaml.Unmarshal([]byte(output), &parsed); err != nil {
		t.Fatalf("output is not valid YAML: %v\n--- output ---\n%s", err, output)
	}
}
