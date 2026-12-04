package config

import (
	"fmt"
	"reflect"
	"slices"

	"github.com/wimpysworld/tailor/internal/model"
	"github.com/wimpysworld/tailor/internal/swatch"
)

// DefaultConfig validates the embedded configuration and applies the requested licence.
// It clears project metadata and omits language swatches that are not enabled.
func DefaultConfig(license string) (*Config, error) {
	data, err := swatch.Content(".tailor.yml")
	if err != nil {
		return nil, fmt.Errorf("reading embedded config: %w", err)
	}

	cfg, err := parseAndValidate(data, "embedded config")
	if err != nil {
		return nil, err
	}

	cfg.License = license
	if cfg.License == "" {
		return nil, fmt.Errorf("license must not be empty")
	}

	// The description and homepage must not come from the embedded defaults.
	// MergeRepoMetadata replaces them with live GitHub values when available.
	if cfg.Repository != nil {
		cfg.Repository.Description = nil
		cfg.Repository.Homepage = nil
	}
	cfg.InferredHomepage = ""
	cfg.Swatches = slices.DeleteFunc(cfg.Swatches, func(entry SwatchEntry) bool {
		return !cfg.SwatchActive(entry.Path)
	})

	return cfg, nil
}

// ApplyRepoDefaults fills an absent description from name and an absent homepage from url.
// Empty fallback values leave the corresponding fields omitted.
func ApplyRepoDefaults(cfg *Config, name, url string) {
	if cfg.Repository == nil {
		cfg.Repository = &model.RepositorySettings{}
	}
	if cfg.Repository.Description == nil && name != "" {
		cfg.Repository.Description = &name
	}
	if cfg.Repository.Homepage == nil && url != "" {
		cfg.Repository.Homepage = &url
		cfg.InferredHomepage = url
	}
}

// MergeRepoMetadata imports project metadata without changing managed defaults.
// An explicit homepage declaration takes precedence over the imported value.
func MergeRepoMetadata(cfg *Config, live *model.RepositorySettings, description *string) {
	if cfg.Repository == nil {
		cfg.Repository = &model.RepositorySettings{}
	}
	declaredHomepage := cfg.HomepageDeclared()
	cfg.Repository.Description = live.Description
	if description != nil {
		cfg.Repository.Description = description
	}
	if !declaredHomepage {
		cfg.Repository.Homepage = live.Homepage
		cfg.InferredHomepage = ""
		if live.Homepage != nil {
			cfg.InferredHomepage = *live.Homepage
		}
	}
}

// LiveState holds live GitHub repository settings collected for import.
// Nil fields represent absent or inaccessible sections.
type LiveState struct {
	Repository        *model.RepositorySettings
	ImmutableReleases *model.ImmutableReleasesSettings
	Actions           *model.ActionsSettings
	CodeScanning      *model.CodeScanningSettings
	CodeQuality       *model.CodeQualitySettings
	Ruleset           *model.RulesetSettings
	Labels            []model.LabelEntry
	Variables         []model.VariableEntry
}

// ApplyLiveState replaces all live-imported configuration sections with live GitHub values.
// Absent or blocked sections are cleared rather than falling back to embedded defaults.
// It returns one warning string per dropped section or item.
func ApplyLiveState(cfg *Config, live LiveState, description *string) []string {
	cfg.Repository = nil
	cfg.ImmutableReleases = nil
	cfg.Actions = nil
	cfg.CodeScanning = nil
	cfg.CodeQuality = nil
	cfg.Ruleset = nil
	cfg.Labels = nil
	cfg.Variables = nil
	cfg.InferredHomepage = ""

	var warnings []string
	warnings = append(warnings, applyLiveRepository(cfg, live.Repository, description)...)
	if live.ImmutableReleases != nil && live.ImmutableReleases.Enabled != nil {
		cfg.ImmutableReleases = &model.ImmutableReleasesSettings{Enabled: new(*live.ImmutableReleases.Enabled)}
	}
	warnings = append(warnings, applyLiveActions(cfg, live.Actions)...)
	warnings = append(warnings, applyLiveCodeScanning(cfg, live.CodeScanning)...)
	warnings = append(warnings, applyLiveCodeQuality(cfg, live.CodeQuality)...)
	warnings = append(warnings, applyLiveRuleset(cfg, live.Ruleset)...)
	warnings = append(warnings, applyLiveLabels(cfg, live.Labels)...)
	warnings = append(warnings, applyLiveVariables(cfg, live.Variables)...)
	return warnings
}

func applyLiveRepository(cfg *Config, live *model.RepositorySettings, description *string) []string {
	if live == nil {
		if description != nil {
			cfg.Repository = &model.RepositorySettings{Description: new(*description)}
		}
		return nil
	}
	repo := deepCopy(reflect.ValueOf(live)).Interface().(*model.RepositorySettings)
	repo.Extra = nil

	var warnings []string
	if description != nil {
		repo.Description = new(*description)
	} else if repo.Description != nil && containsControl(*repo.Description) {
		repo.Description = nil
		warnings = append(warnings, "repository.description: contains control characters; omitted")
	}
	if repo.Homepage != nil && containsControl(*repo.Homepage) {
		repo.Homepage = nil
		warnings = append(warnings, "repository.homepage: contains control characters; omitted")
	} else if repo.Homepage != nil && *repo.Homepage != "" {
		cfg.InferredHomepage = *repo.Homepage
	}

	enumChecks := []struct {
		name    string
		field   **string
		allowed []string
	}{
		{"pull_request_creation_policy", &repo.PullRequestCreationPolicy, []string{"all", "collaborators_only"}},
		{"squash_merge_commit_title", &repo.SquashMergeCommitTitle, []string{"PR_TITLE", "COMMIT_OR_PR_TITLE"}},
		{"squash_merge_commit_message", &repo.SquashMergeCommitMessage, []string{"PR_BODY", "COMMIT_MESSAGES", "BLANK"}},
		{"merge_commit_title", &repo.MergeCommitTitle, []string{"PR_TITLE", "MERGE_MESSAGE"}},
		{"merge_commit_message", &repo.MergeCommitMessage, []string{"PR_TITLE", "PR_BODY", "BLANK"}},
		{"default_workflow_permissions", &repo.DefaultWorkflowPermissions, []string{"read", "write"}},
		{"secret_scanning", &repo.SecretScanning, []string{"enabled", "disabled"}},
		{"secret_scanning_push_protection", &repo.SecretScanningPushProtection, []string{"enabled", "disabled"}},
		{"secret_scanning_non_provider_patterns", &repo.SecretScanningNonProviderPatterns, []string{"enabled", "disabled"}},
	}
	for _, check := range enumChecks {
		if *check.field == nil {
			continue
		}
		val := **check.field
		if val == "" {
			*check.field = nil
			continue
		}
		if !slices.Contains(check.allowed, val) {
			warnings = append(warnings, fmt.Sprintf("repository.%s: unsupported value %q; omitted", check.name, val))
			*check.field = nil
		}
	}
	if repo.Topics != nil {
		if *repo.Topics == nil {
			empty := []string{}
			repo.Topics = &empty
		}
		if err := ValidateTopics(&Config{Repository: &model.RepositorySettings{Topics: repo.Topics}}); err != nil {
			warnings = append(warnings, fmt.Sprintf("repository.topics: %v; omitted", err))
			repo.Topics = nil
		}
	}
	for _, field := range model.RepositorySettingFields(repo) {
		if field.Set {
			cfg.Repository = repo
			break
		}
	}
	return warnings
}

func applyLiveActions(cfg *Config, live *model.ActionsSettings) []string {
	if live == nil {
		return nil
	}
	var a model.ActionsSettings
	var warnings []string

	if live.Enabled != nil {
		a.Enabled = new(*live.Enabled)
	}
	if live.SHAPinningRequired != nil {
		a.SHAPinningRequired = new(*live.SHAPinningRequired)
	}

	disabled := a.Enabled != nil && !*a.Enabled
	if !disabled && live.AllowedActions != nil {
		switch *live.AllowedActions {
		case "":
		case "all", "local_only":
			a.AllowedActions = new(*live.AllowedActions)
		case "selected":
			switch {
			case live.GitHubOwnedAllowed == nil || live.VerifiedAllowed == nil || live.PatternsAllowed == nil:
				warnings = append(warnings, "actions.allowed_actions: omitted because selected actions permissions are incomplete")
			case slices.ContainsFunc(*live.PatternsAllowed, containsControl):
				warnings = append(warnings, "actions.allowed_actions: omitted because patterns_allowed contains control characters")
			default:
				a.AllowedActions = new("selected")
				a.GitHubOwnedAllowed = new(*live.GitHubOwnedAllowed)
				a.VerifiedAllowed = new(*live.VerifiedAllowed)
				patterns := slices.Clone(*live.PatternsAllowed)
				if patterns == nil {
					patterns = []string{}
				}
				a.PatternsAllowed = &patterns
			}
		default:
			warnings = append(warnings, fmt.Sprintf("actions.allowed_actions: unsupported value %q; omitted", *live.AllowedActions))
		}
	}

	if live.ArtifactAndLogRetention != nil {
		switch {
		case live.ArtifactAndLogRetention.Days == nil:
			warnings = append(warnings, "actions.artifact_and_log_retention: missing days; omitted")
		case *live.ArtifactAndLogRetention.Days < 1 || *live.ArtifactAndLogRetention.Days > 90:
			warnings = append(warnings, fmt.Sprintf("actions.artifact_and_log_retention: days %d is outside 1..90; omitted", *live.ArtifactAndLogRetention.Days))
		default:
			a.ArtifactAndLogRetention = &model.ArtifactAndLogRetentionSettings{Days: new(*live.ArtifactAndLogRetention.Days)}
		}
	}

	if live.ForkPRContributorApproval != nil {
		switch {
		case live.ForkPRContributorApproval.ApprovalPolicy == nil:
			warnings = append(warnings, "actions.fork_pr_contributor_approval: missing approval_policy; omitted")
		case !slices.Contains(model.ForkPRContributorApprovalPolicies, *live.ForkPRContributorApproval.ApprovalPolicy):
			warnings = append(warnings, fmt.Sprintf("actions.fork_pr_contributor_approval: unsupported approval_policy %q; omitted", *live.ForkPRContributorApproval.ApprovalPolicy))
		default:
			a.ForkPRContributorApproval = &model.ForkPRContributorApprovalSettings{ApprovalPolicy: new(*live.ForkPRContributorApproval.ApprovalPolicy)}
		}
	}

	if hasActionsSettings(&a) {
		cfg.Actions = &a
	}
	return warnings
}

func hasActionsSettings(a *model.ActionsSettings) bool {
	return a.Enabled != nil || a.AllowedActions != nil || a.SHAPinningRequired != nil ||
		a.GitHubOwnedAllowed != nil || a.VerifiedAllowed != nil || a.PatternsAllowed != nil ||
		a.ArtifactAndLogRetention != nil || a.ForkPRContributorApproval != nil
}

func applyLiveCodeScanning(cfg *Config, live *model.CodeScanningSettings) []string {
	if live == nil {
		return nil
	}
	empty := []string{}
	cs := &model.CodeScanningSettings{
		State:       cloneStringPtr(live.State),
		QuerySuite:  cloneStringPtr(live.QuerySuite),
		ThreatModel: cloneStringPtr(live.ThreatModel),
		Languages:   &empty,
	}
	if cs.State == nil {
		return []string{"code_scanning: missing state; omitted"}
	}
	if err := ValidateCodeScanning(&Config{CodeScanning: cs}); err != nil {
		return []string{fmt.Sprintf("code_scanning: %v; omitted", err)}
	}
	cfg.CodeScanning = cs
	return nil
}

func applyLiveCodeQuality(cfg *Config, live *model.CodeQualitySettings) []string {
	if live == nil {
		return nil
	}
	empty := []string{}
	cq := &model.CodeQualitySettings{
		State:     cloneStringPtr(live.State),
		Languages: &empty,
	}
	if cq.State == nil {
		return []string{"code_quality: missing state; omitted"}
	}
	if err := ValidateCodeQuality(&Config{CodeQuality: cq}); err != nil {
		return []string{fmt.Sprintf("code_quality: %v; omitted", err)}
	}
	cfg.CodeQuality = cq
	return nil
}

func applyLiveRuleset(cfg *Config, live *model.RulesetSettings) []string {
	if live == nil {
		return nil
	}
	candidate := deepCopy(reflect.ValueOf(live)).Interface().(*model.RulesetSettings)
	if err := ValidateRuleset(&Config{Ruleset: candidate}); err != nil {
		return []string{fmt.Sprintf("ruleset: %v; omitted", err)}
	}
	if err := ValidateCompleteRuleset(&Config{Ruleset: candidate}); err != nil {
		return []string{fmt.Sprintf("ruleset: %v; omitted", err)}
	}
	cfg.Ruleset = candidate
	return nil
}

func applyLiveLabels(cfg *Config, live []model.LabelEntry) []string {
	if len(live) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(live))
	valid := make([]model.LabelEntry, 0, len(live))
	var warnings []string
	for _, l := range live {
		if err := validateLabelEntry(l, seen); err != nil {
			warnings = append(warnings, fmt.Sprintf("label %q: %v; omitted", l.Name, err))
			continue
		}
		if len(valid) >= maxLabels {
			warnings = append(warnings, fmt.Sprintf("label %q: exceeds maximum of %d labels; omitted", l.Name, maxLabels))
			continue
		}
		valid = append(valid, l)
	}
	if len(valid) > 0 {
		cfg.Labels = valid
	}
	return warnings
}

func applyLiveVariables(cfg *Config, live []model.VariableEntry) []string {
	cfg.Variables = nil
	if len(live) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(live))
	valid := make([]model.VariableEntry, 0, min(len(live), maxVariables))
	var warnings []string
	for _, v := range live {
		if err := validateVariableEntry(v, seen); err != nil {
			warnings = append(warnings, fmt.Sprintf("variable %q: %v; omitted", v.Name, err))
			continue
		}
		if len(valid) >= maxVariables {
			warnings = append(warnings, fmt.Sprintf("variable %q: exceeds maximum of %d variables; omitted", v.Name, maxVariables))
			continue
		}
		valid = append(valid, model.VariableEntry{
			Name:  v.Name,
			Value: cloneStringPtr(v.Value),
		})
	}
	if len(valid) > 0 {
		cfg.Variables = valid
	}
	return warnings
}

func cloneStringPtr(p *string) *string {
	if p == nil {
		return nil
	}
	return new(*p)
}
