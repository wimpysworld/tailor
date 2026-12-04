package alter

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/cli/go-gh/v2/pkg/api"
	"github.com/wimpysworld/tailor/internal/gh"
	"github.com/wimpysworld/tailor/internal/model"
	"github.com/wimpysworld/tailor/internal/output"
)

const (
	immutableReleasesDisableWarning = "disabling immutable_releases does not unlock already-published releases"
	createdResourcePreservedReason  = "created by alter; not deleted"
)

// Revert loads the private pre-apply API snapshot for the current Git worktree,
// re-reads live GitHub state, and previews or restores captured repository settings.
func Revert(dir string, mode ApplyMode, client *api.RESTClient, stderr io.Writer, options Options) (Report, error) {
	if stderr == nil {
		stderr = io.Discard
	}
	var repoResults []RepoSettingResult
	var labelResults []LabelResult
	var variableResults []VariableResult
	var notices []output.Notice
	context := ""

	build := func(includeFinalGuidance bool) Report {
		report := buildReport("revert", context, repoResults, labelResults, variableResults, nil, mode)
		if len(notices) > 0 {
			report.Document.Notices = append(report.Document.Notices, notices...)
		}
		if !includeFinalGuidance {
			report.Document.Guidance = slices.DeleteFunc(report.Document.Guidance, func(g output.Guidance) bool {
				return g.Kind == output.GuidanceFinal
			})
		}
		return report
	}
	partial := func(err error) (Report, error) {
		options.stageError(err)
		if len(repoResults) == 0 && len(labelResults) == 0 && len(variableResults) == 0 && len(notices) == 0 {
			return Report{}, err
		}
		return build(false), err
	}

	options.stage("repository", "Finding repository", "start")
	repo, hasRepo, err := gh.RepoContextAt(dir)
	if err != nil {
		return partial(err)
	}
	if !hasRepo {
		return partial(errors.New("no GitHub repository context found; tailor revert requires a GitHub repository"))
	}
	context = repo.Owner + "/" + repo.Name
	options.stage("repository", "Repository found", "complete")

	if client == nil {
		options.stage("auth", "Verifying GitHub authentication", "start")
		client, err = gh.NewRESTClient(gh.ResolveHost(repo.Host))
		if err != nil {
			return partial(fmt.Errorf("creating GitHub API client: %w", err))
		}
		if _, err := gh.FetchUsername(client); err != nil {
			return partial(fmt.Errorf("verifying GitHub authentication: %w", err))
		}
		options.stage("auth", "GitHub authentication verified", "complete")
	}

	options.stage("snapshot", "Loading pre-apply snapshot", "start")
	snap, err := loadAPISnapshot(dir, repo.Host, repo.Owner, repo.Name)
	if err != nil {
		return partial(err)
	}
	options.stage("snapshot", "Pre-apply snapshot loaded", "complete")

	target := RepoTarget{Client: client, Host: repo.Host, Owner: repo.Owner, Name: repo.Name, HasRepo: true, Stderr: stderr}

	if hasRepoSnapshotStages(snap) {
		options.stage("repository-settings", stageLabel(mode, "Reading GitHub settings", "Restoring GitHub settings"), "start")
		results, stageNotices, err := revertRepoStages(snap, mode, target)
		repoResults = append(repoResults, results...)
		notices = append(notices, stageNotices...)
		if err != nil {
			return partial(err)
		}
		options.stage("repository-settings", stageLabel(mode, "GitHub settings read", "GitHub settings restored"), "complete")
	}

	if len(snap.Labels) > 0 {
		options.stage("labels", stageLabel(mode, "Reading labels", "Restoring labels"), "start")
		results, err := revertLabels(snap.Labels, mode, target)
		labelResults = append(labelResults, results...)
		if err != nil {
			return partial(err)
		}
		options.stage("labels", stageLabel(mode, "Labels read", "Labels restored"), "complete")
	}

	if len(snap.Variables) > 0 {
		options.stage("variables", stageLabel(mode, "Reading variables", "Restoring variables"), "start")
		results, err := revertVariables(snap.Variables, mode, target)
		variableResults = append(variableResults, results...)
		if err != nil {
			return partial(err)
		}
		options.stage("variables", stageLabel(mode, "Variables read", "Variables restored"), "complete")
	}

	report := build(true)
	options.stage("complete", "Complete", "complete")
	return report, nil
}

func hasRepoSnapshotStages(snap *apiSnapshot) bool {
	return snap.Repository != nil ||
		snap.ImmutableReleases != nil ||
		snap.Actions != nil ||
		snap.CodeScanning != nil ||
		snap.CodeQuality != nil ||
		snap.Ruleset != nil
}

func revertRepoStages(snap *apiSnapshot, mode ApplyMode, target RepoTarget) ([]RepoSettingResult, []output.Notice, error) {
	var results []RepoSettingResult
	var notices []output.Notice

	if snap.Repository != nil {
		stageResults, err := revertRepoSettings(snap.Repository, mode, target)
		results = append(results, stageResults...)
		if err != nil {
			return results, notices, err
		}
	}
	if snap.ImmutableReleases != nil && snap.ImmutableReleases.Enabled != nil {
		stageResults, stageNotices, err := revertImmutableReleases(*snap.ImmutableReleases.Enabled, mode, target)
		results = append(results, stageResults...)
		notices = append(notices, stageNotices...)
		if err != nil {
			return results, notices, err
		}
	}
	if snap.Actions != nil {
		stageResults, err := revertActions(snap.Actions, mode, target)
		results = append(results, stageResults...)
		if err != nil {
			return results, notices, err
		}
	}
	if snap.CodeScanning != nil {
		stageResults, err := revertCodeScanning(snap.CodeScanning, mode, target)
		results = append(results, stageResults...)
		if err != nil {
			return results, notices, err
		}
	}
	if snap.CodeQuality != nil {
		stageResults, err := revertCodeQuality(snap.CodeQuality, mode, target)
		results = append(results, stageResults...)
		if err != nil {
			return results, notices, err
		}
	}
	if snap.Ruleset != nil {
		stageResults, err := revertRuleset(snap.Ruleset, mode, target)
		results = append(results, stageResults...)
		if err != nil {
			return results, notices, err
		}
	}
	return results, notices, nil
}

func revertRepoSettings(snap *repositorySnapshot, mode ApplyMode, target RepoTarget) ([]RepoSettingResult, error) {
	desired := repoSettingsFromSnapshot(snap)
	live, warnings, err := gh.ReadRepoSettings(target.Client, target.Owner, target.Name)
	if err != nil {
		return nil, err
	}

	results := compareSettings(desired, live)
	for i := range results {
		if results[i].Field == "vulnerability_alerts_enabled" &&
			results[i].Category == WouldSet &&
			results[i].Before == "true" &&
			results[i].Value == "true" {
			results[i].Category = RepoNoChange
			results[i].Annotation = ""
		}
	}
	results = readWarningsToResults(results, warnings, desired, live)

	if !mode.ShouldWrite() || !hasChanges(results) {
		return results, nil
	}

	apply := changedSettings(desired, results, model.RepositorySettingFields)
	skips, err := applyRevertRepoSettings(target, apply, live)
	if err != nil {
		return nil, err
	}
	results = append(results, skips...)
	return results, nil
}

func applyRevertRepoSettings(target RepoTarget, apply, live *model.RepositorySettings) ([]RepoSettingResult, error) {
	disablesSecretScanning := apply.SecretScanning != nil && *apply.SecretScanning == "disabled"
	disablesPushProtection := apply.SecretScanningPushProtection != nil && *apply.SecretScanningPushProtection == "disabled"
	disablesNonProvider := apply.SecretScanningNonProviderPatterns != nil && *apply.SecretScanningNonProviderPatterns == "disabled"

	if disablesSecretScanning {
		if !disablesPushProtection && live != nil && live.SecretScanningPushProtection != nil && *live.SecretScanningPushProtection == "enabled" {
			return nil, errors.New("cannot disable secret_scanning while secret_scanning_push_protection is enabled")
		}
		if !disablesNonProvider && live != nil && live.SecretScanningNonProviderPatterns != nil && *live.SecretScanningNonProviderPatterns == "enabled" {
			return nil, errors.New("cannot disable secret_scanning while secret_scanning_non_provider_patterns is enabled")
		}
	}

	if disablesSecretScanning && (disablesPushProtection || disablesNonProvider) {
		prereq := &model.RepositorySettings{}
		if disablesPushProtection {
			prereq.SecretScanningPushProtection = apply.SecretScanningPushProtection
		}
		if disablesNonProvider {
			prereq.SecretScanningNonProviderPatterns = apply.SecretScanningNonProviderPatterns
		}
		step1, err := gh.ApplyRepoSettings(target.Client, target.Owner, target.Name, prereq, live)
		if err != nil {
			return nil, err
		}
		skips := skippedToResults(step1)

		remaining := *apply
		remaining.SecretScanningPushProtection = nil
		remaining.SecretScanningNonProviderPatterns = nil
		if len(step1.Skipped) > 0 {
			remaining = model.RepositorySettings{
				PrivateVulnerabilityReportEnabled: apply.PrivateVulnerabilityReportEnabled,
				VulnerabilityAlertsEnabled:        apply.VulnerabilityAlertsEnabled,
				AutomatedSecurityFixesEnabled:     apply.AutomatedSecurityFixesEnabled,
				Topics:                            apply.Topics,
				DefaultWorkflowPermissions:        apply.DefaultWorkflowPermissions,
				CanApprovePullRequestReviews:      apply.CanApprovePullRequestReviews,
			}
		}
		step2, err := gh.ApplyRepoSettings(target.Client, target.Owner, target.Name, &remaining, live)
		if err != nil {
			return skips, err
		}
		return append(skips, skippedToResults(step2)...), nil
	}

	applied, err := gh.ApplyRepoSettings(target.Client, target.Owner, target.Name, apply, live)
	if err != nil {
		return nil, err
	}
	return skippedToResults(applied), nil
}

func revertImmutableReleases(enabled bool, mode ApplyMode, target RepoTarget) ([]RepoSettingResult, []output.Notice, error) {
	result := RepoSettingResult{Section: "immutable_releases", Field: "enabled", Category: WouldSet, Value: fmt.Sprint(enabled)}
	var notices []output.Notice

	live, err := gh.ReadImmutableReleases(target.Client, target.Owner, target.Name)
	if err == nil {
		result.Before = fmt.Sprint(*live.Enabled)
		switch {
		case !enabled && *live.EnforcedByOwner:
			result.Category = WouldSkipSetup
			result.Annotation = "enforced by owner"
		case enabled == *live.Enabled:
			result.Category = RepoNoChange
		case mode.ShouldWrite():
			err = gh.ApplyImmutableReleases(target.Client, target.Owner, target.Name, enabled)
			if err == nil && !enabled {
				fmt.Fprintln(target.stderr(), "warning: "+immutableReleasesDisableWarning)
				notices = append(notices, output.Notice{Level: "warning", Text: immutableReleasesDisableWarning})
			}
		default:
			if !enabled {
				fmt.Fprintln(target.stderr(), "warning: "+immutableReleasesDisableWarning)
				notices = append(notices, output.Notice{Level: "warning", Text: immutableReleasesDisableWarning})
			}
		}
	}
	if err != nil {
		if _, ok := errors.AsType[*gh.ErrInsufficientScope](err); !ok {
			return nil, notices, err
		}
		result.Category = WouldSkipSetup
		result.Annotation = "insufficient scope"
	}
	return []RepoSettingResult{result}, notices, nil
}

func revertActions(snap *actionsSnapshot, mode ApplyMode, target RepoTarget) ([]RepoSettingResult, error) {
	desired := actionsFromSnapshot(snap)
	if !actionsConfigured(desired) {
		return nil, nil
	}

	selected := actionsGroupSet(desired, actionsSelected)
	live := &model.ActionsSettings{}
	var warnings []error
	if actionsGroupSet(desired, actionsCore) || selected {
		var err error
		live, warnings, err = gh.ReadActionsPolicy(target.Client, target.Owner, target.Name, selected)
		if err != nil {
			return nil, err
		}
	}
	var retention *gh.ActionsRetentionResponse
	if actionsGroupSet(desired, actionsRetention) {
		var retentionWarnings []error
		var err error
		retention, retentionWarnings, err = gh.ReadActionsRetention(target.Client, target.Owner, target.Name)
		if err != nil {
			return nil, err
		}
		warnings = append(warnings, retentionWarnings...)
		if retention != nil {
			if err := retention.ValidateDays(*desired.ArtifactAndLogRetention.Days); err != nil {
				return nil, err
			}
			live.ArtifactAndLogRetention = &model.ArtifactAndLogRetentionSettings{Days: retention.Days}
		}
	}
	var approval *gh.ForkPRContributorApprovalResponse
	if actionsGroupSet(desired, actionsForkApproval) {
		var approvalWarnings []error
		var err error
		approval, approvalWarnings, err = gh.ReadForkPRContributorApproval(target.Client, target.Owner, target.Name)
		if err != nil {
			return nil, err
		}
		warnings = append(warnings, approvalWarnings...)
		if approval != nil {
			live.ForkPRContributorApproval = &model.ForkPRContributorApprovalSettings{ApprovalPolicy: approval.ApprovalPolicy}
		}
	}

	results := compareActions(desired, live)
	results = suppressActionsReadWarnings(results, warnings, desired, live)

	coreChanged, selectedChanged, retentionChanged, approvalChanged := actionsChanges(results)
	if mode.ShouldWrite() && (coreChanged || selectedChanged) {
		applyDesired := *desired
		if selectedChanged {
			// Preserve uncaptured selected-actions fields on PUT .../selected-actions.
			if applyDesired.GitHubOwnedAllowed == nil && live.GitHubOwnedAllowed != nil {
				applyDesired.GitHubOwnedAllowed = clonePtr(live.GitHubOwnedAllowed)
			}
			if applyDesired.VerifiedAllowed == nil && live.VerifiedAllowed != nil {
				applyDesired.VerifiedAllowed = clonePtr(live.VerifiedAllowed)
			}
			if applyDesired.PatternsAllowed == nil && live.PatternsAllowed != nil {
				applyDesired.PatternsAllowed = cloneStringSlice(live.PatternsAllowed)
			}
		}
		applied, err := gh.ApplyActionsPolicy(target.Client, target.Owner, target.Name, &applyDesired, live, coreChanged, selectedChanged)
		if err != nil {
			return nil, err
		}
		for _, result := range skippedToResults(applied) {
			result.Section = "actions"
			results = append(results, result)
		}
	}
	if mode.ShouldWrite() && retentionChanged {
		applied, err := gh.ApplyActionsRetention(target.Client, target.Owner, target.Name, *desired.ArtifactAndLogRetention.Days, retention)
		if err != nil {
			return nil, err
		}
		for _, result := range skippedToResults(applied) {
			result.Section = "actions"
			results = append(results, result)
		}
	}
	if mode.ShouldWrite() && approvalChanged {
		applied, err := gh.ApplyForkPRContributorApproval(target.Client, target.Owner, target.Name, *desired.ForkPRContributorApproval.ApprovalPolicy, approval)
		if err != nil {
			return nil, err
		}
		for _, result := range skippedToResults(applied) {
			result.Section = "actions"
			results = append(results, result)
		}
	}
	return results, nil
}

func revertCodeScanning(snap *codeScanningSnapshot, mode ApplyMode, target RepoTarget) ([]RepoSettingResult, error) {
	desired := &model.CodeScanningSettings{
		State:       clonePtr(snap.State),
		QuerySuite:  clonePtr(snap.QuerySuite),
		ThreatModel: clonePtr(snap.ThreatModel),
		Languages:   cloneStringSlice(snap.Languages),
	}
	return processSetup(compareRevertCodeScanning(desired, &model.CodeScanningSettings{}), mode,
		func() ([]RepoSettingResult, error) {
			live, err := gh.ReadCodeScanningSetup(target.Client, target.Owner, target.Name)
			if err != nil {
				return nil, err
			}
			return compareRevertCodeScanning(desired, live), nil
		},
		func(results []RepoSettingResult) error {
			apply := changedSettings(desired, results, model.CodeScanningSettingFields)
			return gh.RestoreCodeScanningSetup(target.Client, target.Owner, target.Name, apply)
		})
}

func revertCodeQuality(snap *codeQualitySnapshot, mode ApplyMode, target RepoTarget) ([]RepoSettingResult, error) {
	desired := &model.CodeQualitySettings{
		State:     clonePtr(snap.State),
		Languages: cloneStringSlice(snap.Languages),
	}
	return processSetup(compareRevertCodeQuality(desired, &model.CodeQualitySettings{}), mode,
		func() ([]RepoSettingResult, error) {
			live, err := gh.ReadCodeQualitySetup(target.Client, target.Owner, target.Name)
			if err != nil {
				return nil, err
			}
			return compareRevertCodeQuality(desired, live), nil
		},
		func(results []RepoSettingResult) error {
			apply := changedSettings(desired, results, model.CodeQualitySettingFields)
			return gh.RestoreCodeQualitySetup(target.Client, target.Owner, target.Name, apply)
		})
}

func compareRevertCodeScanning(desired, live *model.CodeScanningSettings) []RepoSettingResult {
	c := &resultComparer{section: "code_scanning"}
	c.str("state", desired.State, live.State)
	c.str("query_suite", desired.QuerySuite, live.QuerySuite)
	c.str("threat_model", desired.ThreatModel, live.ThreatModel)
	compareRevertLanguages(c, desired.Languages, live.Languages)
	return c.results
}

func compareRevertCodeQuality(desired, live *model.CodeQualitySettings) []RepoSettingResult {
	c := &resultComparer{section: "code_quality"}
	c.str("state", desired.State, live.State)
	compareRevertLanguages(c, desired.Languages, live.Languages)
	return c.results
}

func compareRevertLanguages(c *resultComparer, desired, live *[]string) {
	if desired == nil {
		return
	}
	want := slices.Clone(*desired)
	slices.Sort(want)
	before := ""
	if live != nil {
		current := slices.Clone(*live)
		slices.Sort(current)
		before = listText(current)
	}
	c.add("languages", listText(want), before, live != nil && equalStringSets(want, *live))
}

func revertRuleset(snap *rulesetSnapshot, mode ApplyMode, target RepoTarget) ([]RepoSettingResult, error) {
	if !snap.Existed {
		return disableCreatedRuleset(mode, target)
	}
	desired := rulesetFromSnapshot(snap)
	var id int64
	return processSetup(compareRuleset(desired, nil), mode,
		func() ([]RepoSettingResult, error) {
			var live *model.RulesetSettings
			var err error
			live, id, err = gh.ReadTailorRuleset(target.Client, target.Owner, target.Name)
			if err != nil {
				return nil, err
			}
			return compareRuleset(desired, live), nil
		},
		func([]RepoSettingResult) error {
			return gh.ApplyRuleset(target.Client, target.Owner, target.Name, id, desired)
		})
}

// disableCreatedRuleset disables a Tailor ruleset that alter created instead of deleting it.
func disableCreatedRuleset(mode ApplyMode, target RepoTarget) ([]RepoSettingResult, error) {
	live, id, err := gh.ReadTailorRuleset(target.Client, target.Owner, target.Name)
	if skipped, ok := errors.AsType[*gh.ErrSetupSkipped](err); ok {
		return []RepoSettingResult{{
			Section:    rulesetSection,
			Field:      "enforcement",
			Category:   WouldSkipSetup,
			Annotation: string(skipped.Reason),
		}}, nil
	}
	if _, ok := errors.AsType[*gh.ErrInsufficientScope](err); ok {
		return []RepoSettingResult{{
			Section:    rulesetSection,
			Field:      "enforcement",
			Category:   WouldSkipScope,
			Annotation: skipAnnotation,
		}}, nil
	}
	if err != nil {
		return nil, err
	}
	if id == 0 || live == nil {
		return []RepoSettingResult{{
			Section:  rulesetSection,
			Field:    "enforcement",
			Category: RepoNoChange,
			Value:    "absent",
			Before:   "absent",
		}}, nil
	}
	if live.Enforcement != nil && *live.Enforcement == "disabled" {
		return []RepoSettingResult{{
			Section:  rulesetSection,
			Field:    "enforcement",
			Category: RepoNoChange,
			Value:    "disabled",
			Before:   "disabled",
		}}, nil
	}
	before := ""
	if live.Enforcement != nil {
		before = *live.Enforcement
	}
	results := []RepoSettingResult{{
		Section:  rulesetSection,
		Field:    "enforcement",
		Category: WouldSet,
		Value:    "disabled",
		Before:   before,
	}}
	if !mode.ShouldWrite() {
		return results, nil
	}
	disabled := *live
	disabled.Enforcement = new("disabled")
	return applySetup(results, func() error {
		return gh.ApplyRuleset(target.Client, target.Owner, target.Name, id, &disabled)
	})
}

func revertLabels(entries []labelSnapshot, mode ApplyMode, target RepoTarget) ([]LabelResult, error) {
	current, err := gh.ReadLabels(target.Client, target.Owner, target.Name)
	if err != nil {
		return nil, err
	}

	var restoreDesired []model.LabelEntry
	var created []labelSnapshot
	for _, entry := range entries {
		if entry.Created {
			created = append(created, entry)
			continue
		}
		restoreDesired = append(restoreDesired, model.LabelEntry{
			Name:        entry.Name,
			Color:       entry.Color,
			Description: entry.Description,
		})
	}

	results := compareLabels(restoreDesired, current)
	if mode.ShouldWrite() && hasLabelChanges(results) {
		applyResult, err := gh.ApplyLabels(target.Client, target.Owner, target.Name, restoreDesired, current)
		if err != nil {
			return nil, err
		}
		results = append(results, labelSkippedToResults(applyResult)...)
	}

	currentMap := make(map[string]model.LabelEntry, len(current))
	for _, label := range current {
		currentMap[strings.ToLower(label.Name)] = label
	}
	for _, entry := range created {
		if existing, found := currentMap[strings.ToLower(entry.Name)]; found {
			results = append(results, LabelResult{
				Name:       existing.Name,
				Category:   LabelPreserved,
				Annotation: createdResourcePreservedReason,
			})
			continue
		}
		results = append(results, LabelResult{
			Name:     entry.Name,
			Category: LabelNoChange,
			Value:    "absent",
			Before:   "absent",
		})
	}
	return results, nil
}

func revertVariables(entries []variableSnapshot, mode ApplyMode, target RepoTarget) ([]VariableResult, error) {
	current, err := gh.ReadVariables(target.Client, target.Owner, target.Name)
	if err != nil {
		if scope, ok := errors.AsType[*gh.ErrInsufficientScope](err); ok {
			return []VariableResult{{Category: LabelSkipScope, Annotation: skipAnnotation, Operation: scope.Operation}}, nil
		}
		return nil, err
	}

	var restoreDesired []model.VariableEntry
	var created []variableSnapshot
	for _, entry := range entries {
		if entry.Created {
			created = append(created, entry)
			continue
		}
		restoreDesired = append(restoreDesired, model.VariableEntry{
			Name:  entry.Name,
			Value: clonePtr(entry.Value),
		})
	}

	results := compareVariables(restoreDesired, current)
	var applyErr error
	if mode.ShouldWrite() && hasVariableChanges(results) {
		var ar *gh.ApplyResult
		ar, applyErr = gh.ApplyVariables(target.Client, target.Owner, target.Name, restoreDesired, current)
		results = completedVariables(results, ar)
	}

	currentMap := make(map[string]model.VariableEntry, len(current))
	for _, variable := range current {
		currentMap[strings.ToLower(variable.Name)] = variable
	}
	for _, entry := range created {
		if existing, found := currentMap[strings.ToLower(entry.Name)]; found {
			results = append(results, VariableResult{
				Name:       existing.Name,
				Category:   LabelPreserved,
				Annotation: createdResourcePreservedReason,
			})
			continue
		}
		results = append(results, VariableResult{
			Name:     entry.Name,
			Category: LabelNoChange,
			Value:    "absent",
			After:    "absent",
		})
	}
	return results, applyErr
}

func repoSettingsFromSnapshot(snap *repositorySnapshot) *model.RepositorySettings {
	return &model.RepositorySettings{
		Description:                       clonePtr(snap.Description),
		Homepage:                          clonePtr(snap.Homepage),
		HasWiki:                           clonePtr(snap.HasWiki),
		HasDiscussions:                    clonePtr(snap.HasDiscussions),
		HasProjects:                       clonePtr(snap.HasProjects),
		HasIssues:                         clonePtr(snap.HasIssues),
		PullRequestCreationPolicy:         cloneNonEmptyStringPtr(snap.PullRequestCreationPolicy),
		AllowMergeCommit:                  clonePtr(snap.AllowMergeCommit),
		AllowSquashMerge:                  clonePtr(snap.AllowSquashMerge),
		AllowRebaseMerge:                  clonePtr(snap.AllowRebaseMerge),
		SquashMergeCommitTitle:            cloneNonEmptyStringPtr(snap.SquashMergeCommitTitle),
		SquashMergeCommitMessage:          cloneNonEmptyStringPtr(snap.SquashMergeCommitMessage),
		MergeCommitTitle:                  cloneNonEmptyStringPtr(snap.MergeCommitTitle),
		MergeCommitMessage:                cloneNonEmptyStringPtr(snap.MergeCommitMessage),
		DeleteBranchOnMerge:               clonePtr(snap.DeleteBranchOnMerge),
		AllowUpdateBranch:                 clonePtr(snap.AllowUpdateBranch),
		AllowAutoMerge:                    clonePtr(snap.AllowAutoMerge),
		WebCommitSignoffRequired:          clonePtr(snap.WebCommitSignoffRequired),
		PrivateVulnerabilityReportEnabled: clonePtr(snap.PrivateVulnerabilityReportEnabled),
		VulnerabilityAlertsEnabled:        clonePtr(snap.VulnerabilityAlertsEnabled),
		AutomatedSecurityFixesEnabled:     clonePtr(snap.AutomatedSecurityFixesEnabled),
		Topics:                            cloneStringSlice(snap.Topics),
		DefaultWorkflowPermissions:        cloneNonEmptyStringPtr(snap.DefaultWorkflowPermissions),
		CanApprovePullRequestReviews:      clonePtr(snap.CanApprovePullRequestReviews),
		SecretScanning:                    cloneNonEmptyStringPtr(snap.SecretScanning),
		SecretScanningPushProtection:      cloneNonEmptyStringPtr(snap.SecretScanningPushProtection),
		SecretScanningNonProviderPatterns: cloneNonEmptyStringPtr(snap.SecretScanningNonProviderPatterns),
	}
}

func actionsFromSnapshot(snap *actionsSnapshot) *model.ActionsSettings {
	actions := &model.ActionsSettings{
		Enabled:            clonePtr(snap.Enabled),
		AllowedActions:     clonePtr(snap.AllowedActions),
		SHAPinningRequired: clonePtr(snap.SHAPinningRequired),
		GitHubOwnedAllowed: clonePtr(snap.GitHubOwnedAllowed),
		VerifiedAllowed:    clonePtr(snap.VerifiedAllowed),
		PatternsAllowed:    cloneStringSlice(snap.PatternsAllowed),
	}
	if snap.ArtifactAndLogRetention != nil {
		actions.ArtifactAndLogRetention = &model.ArtifactAndLogRetentionSettings{
			Days: clonePtr(snap.ArtifactAndLogRetention.Days),
		}
	}
	if snap.ForkPRContributorApproval != nil {
		actions.ForkPRContributorApproval = &model.ForkPRContributorApprovalSettings{
			ApprovalPolicy: clonePtr(snap.ForkPRContributorApproval.ApprovalPolicy),
		}
	}
	return actions
}

func rulesetFromSnapshot(snap *rulesetSnapshot) *model.RulesetSettings {
	ruleset := &model.RulesetSettings{
		Enforcement: clonePtr(snap.Enforcement),
	}
	if snap.BypassActors != nil {
		actors := make([]model.RulesetBypassActor, 0, len(*snap.BypassActors))
		for _, actor := range *snap.BypassActors {
			actors = append(actors, model.RulesetBypassActor{
				ActorID:    clonePtr(actor.ActorID),
				ActorType:  clonePtr(actor.ActorType),
				BypassMode: clonePtr(actor.BypassMode),
			})
		}
		ruleset.BypassActors = &actors
	}
	if snap.Conditions != nil && snap.Conditions.RefName != nil {
		ruleset.Conditions = &model.RulesetConditions{
			RefName: &model.RulesetRefName{
				Include: cloneStringSlice(snap.Conditions.RefName.Include),
				Exclude: cloneStringSlice(snap.Conditions.RefName.Exclude),
			},
		}
	}
	if snap.Rules != nil {
		ruleset.Rules = rulesetRulesFromSnapshot(snap.Rules)
	}
	return ruleset
}

func rulesetRulesFromSnapshot(rules *rulesetRulesSnapshot) *model.RulesetRules {
	out := &model.RulesetRules{
		Creation:              clonePtr(rules.Creation),
		Update:                clonePtr(rules.Update),
		Deletion:              clonePtr(rules.Deletion),
		RequiredLinearHistory: clonePtr(rules.RequiredLinearHistory),
		RequiredSignatures:    clonePtr(rules.RequiredSignatures),
		NonFastForward:        clonePtr(rules.NonFastForward),
	}
	if pr := rules.PullRequest; pr != nil {
		prModel := &model.RulesetPullRequest{Enabled: clonePtr(pr.Enabled)}
		if pr.Parameters != nil {
			prModel.Parameters = &model.RulesetPullRequestParameters{
				RequiredApprovingReviewCount:               clonePtr(pr.Parameters.RequiredApprovingReviewCount),
				DismissStaleReviewsOnPush:                  clonePtr(pr.Parameters.DismissStaleReviewsOnPush),
				RequireCodeOwnerReview:                     clonePtr(pr.Parameters.RequireCodeOwnerReview),
				RequireLastPushApproval:                    clonePtr(pr.Parameters.RequireLastPushApproval),
				RequiredReviewThreadResolution:             clonePtr(pr.Parameters.RequiredReviewThreadResolution),
				RequireExtraApprovalForUnattributedChanges: clonePtr(pr.Parameters.RequireExtraApprovalForUnattributedChanges),
				AllowedMergeMethods:                        cloneStringSlice(pr.Parameters.AllowedMergeMethods),
			}
		}
		out.PullRequest = prModel
	}
	if checks := rules.RequiredStatusChecks; checks != nil {
		checksModel := &model.RulesetStatusChecks{Enabled: clonePtr(checks.Enabled)}
		if checks.Parameters != nil {
			params := &model.RulesetStatusChecksParameters{
				StrictRequiredStatusChecksPolicy: clonePtr(checks.Parameters.StrictRequiredStatusChecksPolicy),
				DoNotEnforceOnCreate:             clonePtr(checks.Parameters.DoNotEnforceOnCreate),
			}
			if checks.Parameters.RequiredStatusChecks != nil {
				list := make([]model.RulesetStatusCheck, 0, len(*checks.Parameters.RequiredStatusChecks))
				for _, check := range *checks.Parameters.RequiredStatusChecks {
					list = append(list, model.RulesetStatusCheck{
						Context:       check.Context,
						IntegrationID: clonePtr(check.IntegrationID),
					})
				}
				params.RequiredStatusChecks = &list
			}
			checksModel.Parameters = params
		}
		out.RequiredStatusChecks = checksModel
	}
	if scanning := rules.CodeScanning; scanning != nil {
		scanModel := &model.RulesetCodeScanning{Enabled: clonePtr(scanning.Enabled)}
		if scanning.Parameters != nil {
			params := &model.RulesetCodeScanningParameters{}
			if scanning.Parameters.CodeScanningTools != nil {
				tools := make([]model.RulesetCodeScanningTool, 0, len(*scanning.Parameters.CodeScanningTools))
				for _, tool := range *scanning.Parameters.CodeScanningTools {
					tools = append(tools, model.RulesetCodeScanningTool{
						Tool:                    tool.Tool,
						AlertsThreshold:         tool.AlertsThreshold,
						SecurityAlertsThreshold: tool.SecurityAlertsThreshold,
					})
				}
				params.CodeScanningTools = &tools
			}
			scanModel.Parameters = params
		}
		out.CodeScanning = scanModel
	}
	return out
}
