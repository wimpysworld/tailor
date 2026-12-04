package model

import (
	"testing"
)

func TestLabelNeedsUpdateCasingDiffers(t *testing.T) {
	existing := LabelEntry{Name: "bug", Color: "d73a4a", Description: "desc"}
	desired := LabelEntry{Name: "Bug", Color: "d73a4a", Description: "desc"}
	if !LabelNeedsUpdate(existing, desired) {
		t.Error("LabelNeedsUpdate() = false, want true when name casing differs")
	}
}

func TestLabelNeedsUpdateExactMatch(t *testing.T) {
	existing := LabelEntry{Name: "bug", Color: "d73a4a", Description: "desc"}
	desired := LabelEntry{Name: "bug", Color: "d73a4a", Description: "desc"}
	if LabelNeedsUpdate(existing, desired) {
		t.Error("LabelNeedsUpdate() = true, want false when labels are identical")
	}
}

func TestLabelNeedsUpdateColourDiffers(t *testing.T) {
	existing := LabelEntry{Name: "bug", Color: "d73a4a", Description: "desc"}
	desired := LabelEntry{Name: "bug", Color: "ff0000", Description: "desc"}
	if !LabelNeedsUpdate(existing, desired) {
		t.Error("LabelNeedsUpdate() = false, want true when colour differs")
	}
}

func TestLabelNeedsUpdateDescriptionDiffers(t *testing.T) {
	existing := LabelEntry{Name: "bug", Color: "d73a4a", Description: "old"}
	desired := LabelEntry{Name: "bug", Color: "d73a4a", Description: "new"}
	if !LabelNeedsUpdate(existing, desired) {
		t.Error("LabelNeedsUpdate() = false, want true when description differs")
	}
}

func TestLabelNeedsUpdateColourCaseInsensitive(t *testing.T) {
	existing := LabelEntry{Name: "bug", Color: "D73A4A", Description: "desc"}
	desired := LabelEntry{Name: "bug", Color: "d73a4a", Description: "desc"}
	if LabelNeedsUpdate(existing, desired) {
		t.Error("LabelNeedsUpdate() = true, want false when colour differs only in casing")
	}
}

func TestRepositorySettingFieldsMetadata(t *testing.T) {
	fields := RepositorySettingFields(nil)

	wantKeys := []string{
		"description",
		"homepage",
		"has_wiki",
		"has_discussions",
		"has_projects",
		"has_issues",
		"pull_request_creation_policy",
		"allow_merge_commit",
		"allow_squash_merge",
		"allow_rebase_merge",
		"squash_merge_commit_title",
		"squash_merge_commit_message",
		"merge_commit_title",
		"merge_commit_message",
		"delete_branch_on_merge",
		"allow_update_branch",
		"allow_auto_merge",
		"web_commit_signoff_required",
		"private_vulnerability_reporting_enabled",
		"vulnerability_alerts_enabled",
		"automated_security_fixes_enabled",
		"topics",
		"default_workflow_permissions",
		"can_approve_pull_request_reviews",
		"secret_scanning",
		"secret_scanning_push_protection",
		"secret_scanning_non_provider_patterns",
	}

	if len(fields) != len(wantKeys) {
		t.Fatalf("got %d fields, want %d", len(fields), len(wantKeys))
	}
	for i, want := range wantKeys {
		if fields[i].YAMLKey != want {
			t.Errorf("field %d YAMLKey = %q, want %q", i, fields[i].YAMLKey, want)
		}
		if fields[i].Index != i {
			t.Errorf("field %d Index = %d, want %d", i, fields[i].Index, i)
		}
		if fields[i].Set {
			t.Errorf("field %s Set = true for nil settings", fields[i].YAMLKey)
		}
	}
}

func TestActionsSettingFieldsMetadata(t *testing.T) {
	fields := ActionsSettingFields(nil)

	wantKeys := []string{
		"enabled",
		"allowed_actions",
		"sha_pinning_required",
		"github_owned_allowed",
		"verified_allowed",
		"patterns_allowed",
		"artifact_and_log_retention",
		"fork_pr_contributor_approval",
	}

	if len(fields) != len(wantKeys) {
		t.Fatalf("got %d fields, want %d", len(fields), len(wantKeys))
	}
	for i, want := range wantKeys {
		if fields[i].YAMLKey != want {
			t.Errorf("field %d YAMLKey = %q, want %q", i, fields[i].YAMLKey, want)
		}
		if fields[i].Set {
			t.Errorf("field %s Set = true for nil settings", fields[i].YAMLKey)
		}
	}
}

func TestRepositorySettingFieldsValues(t *testing.T) {
	topics := []string{"go", "cli"}
	settings := &RepositorySettings{
		Description: new("test"),
		HasWiki:     new(false),
		Topics:      &topics,
	}

	fields := RepositorySettingFields(settings)
	seen := map[string]SettingField{}
	for _, field := range fields {
		seen[field.YAMLKey] = field
	}

	for _, key := range []string{"description", "has_wiki", "topics"} {
		field := seen[key]
		if !field.Set {
			t.Errorf("%s Set = false, want true", key)
		}
		if !field.Value.IsValid() || field.Value.IsNil() {
			t.Errorf("%s Value is invalid or nil", key)
		}
	}

	if got := seen["description"].Value.Elem().String(); got != "test" {
		t.Errorf("description value = %q, want %q", got, "test")
	}
	if got := seen["has_wiki"].Value.Elem().Bool(); got {
		t.Error("has_wiki value = true, want false")
	}
	if got := seen["topics"].Value.Elem().Len(); got != 2 {
		t.Errorf("topics length = %d, want 2", got)
	}

	if seen["homepage"].Set {
		t.Error("homepage Set = true, want false")
	}
}

func TestRulesetNames(t *testing.T) {
	tests := []struct {
		name string
		got  []string
		want []string
	}{
		{name: "settings", got: RulesetSettingNames, want: []string{"bypass_actors", "conditions", "enforcement", "rules"}},
		{name: "bypass actor", got: RulesetBypassActorNames, want: []string{"actor_id", "actor_type", "app", "bypass_mode", "role", "team"}},
		{name: "conditions", got: RulesetConditionsNames, want: []string{"ref_name"}},
		{name: "ref_name", got: RulesetRefNameNames, want: []string{"exclude", "include"}},
		{name: "rules", got: RulesetRulesNames, want: []string{"code_scanning", "creation", "deletion", "non_fast_forward", "pull_request", "required_linear_history", "required_signatures", "required_status_checks", "update"}},
		{name: "rule", got: RulesetRuleNames, want: []string{"enabled", "parameters"}},
		{name: "pull request parameters", got: RulesetPullRequestParameterNames, want: []string{"allowed_merge_methods", "dismiss_stale_reviews_on_push", "require_code_owner_review", "require_extra_approval_for_unattributed_changes", "require_last_push_approval", "required_approving_review_count", "required_review_thread_resolution"}},
		{name: "status checks parameters", got: RulesetStatusChecksParameterNames, want: []string{"do_not_enforce_on_create", "required_status_checks", "strict_required_status_checks_policy"}},
		{name: "status check", got: RulesetStatusCheckNames, want: []string{"context", "integration_id"}},
		{name: "code scanning parameters", got: RulesetCodeScanningParameterNames, want: []string{"code_scanning_tools"}},
		{name: "code scanning tool", got: RulesetCodeScanningToolNames, want: []string{"alerts_threshold", "security_alerts_threshold", "tool"}},
		{name: "alerts thresholds", got: RulesetAlertsThresholds, want: []string{"none", "errors", "errors_and_warnings", "all"}},
		{name: "security alerts thresholds", got: RulesetSecurityAlertsThresholds, want: []string{"none", "critical", "high_or_higher", "medium_or_higher", "all"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if len(tt.got) != len(tt.want) {
				t.Fatalf("names = %v, want %v", tt.got, tt.want)
			}
			for i := range tt.want {
				if tt.got[i] != tt.want[i] {
					t.Errorf("names[%d] = %q, want %q", i, tt.got[i], tt.want[i])
				}
			}
		})
	}
}

func TestSocialNames(t *testing.T) {
	tests := []struct {
		name string
		got  []string
		want []string
	}{
		{name: "settings", got: SocialSettingNames, want: []string{"accent", "background", "enabled", "live", "og", "platforms", "readme", "theme"}},
		{name: "og", got: SocialOGSettingNames, want: []string{"image", "include_preview", "output", "terminal"}},
		{name: "readme", got: SocialReadmeSettingNames, want: []string{"community", "contributors", "demo", "footer", "header", "packages", "preferred_links", "sponsors", "star_history", "stats"}},
		{name: "star_history", got: SocialStarHistorySettingNames, want: []string{"enabled", "min_days", "min_stars"}},
		{name: "live", got: SocialLiveSettingNames, want: []string{"branch", "schedule"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if len(tt.got) != len(tt.want) {
				t.Fatalf("names = %v, want %v", tt.got, tt.want)
			}
			for i := range tt.want {
				if tt.got[i] != tt.want[i] {
					t.Errorf("names[%d] = %q, want %q", i, tt.got[i], tt.want[i])
				}
			}
		})
	}
}

func TestPagesLinkTypesIncludesIRC(t *testing.T) {
	matrixIdx, ircIdx, telegramIdx := -1, -1, -1
	for i, link := range PagesLinkTypes {
		switch link.Key {
		case "matrix":
			matrixIdx = i
		case "irc":
			ircIdx = i
			if link.Label != "IRC" || link.Icon != "terminal-24" {
				t.Fatalf("irc link = %+v, want {irc IRC terminal-24}", link)
			}
		case "telegram":
			telegramIdx = i
			if link.Label != "Telegram" || link.Icon != "telegram" {
				t.Fatalf("telegram link = %+v, want {telegram Telegram telegram}", link)
			}
		}
	}
	if matrixIdx == -1 || ircIdx != matrixIdx+1 {
		t.Fatalf("irc index = %d, want immediately after matrix (%d)", ircIdx, matrixIdx)
	}
	if telegramIdx != ircIdx+1 {
		t.Fatalf("telegram index = %d, want immediately after irc (%d)", telegramIdx, ircIdx)
	}
}
