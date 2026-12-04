package alter

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/wimpysworld/tailor/internal/gh"
	"github.com/wimpysworld/tailor/internal/model"
)

const (
	apiSnapshotVersion = 1
	apiSnapshotLimit   = 1 << 20
	apiSnapshotDir     = "api-snapshots"
	apiSnapshotFile    = "latest.json"
)

type apiSnapshot struct {
	Version           int                        `json:"version"`
	CapturedAt        time.Time                  `json:"captured_at"`
	Project           string                     `json:"project"`
	Host              string                     `json:"host"`
	Owner             string                     `json:"owner"`
	Name              string                     `json:"name"`
	Repository        *repositorySnapshot        `json:"repository,omitempty"`
	ImmutableReleases *immutableReleasesSnapshot `json:"immutable_releases,omitempty"`
	Actions           *actionsSnapshot           `json:"actions,omitempty"`
	CodeScanning      *codeScanningSnapshot      `json:"code_scanning,omitempty"`
	CodeQuality       *codeQualitySnapshot       `json:"code_quality,omitempty"`
	Ruleset           *rulesetSnapshot           `json:"ruleset,omitempty"`
	Labels            []labelSnapshot            `json:"labels,omitempty"`
	Variables         []variableSnapshot         `json:"variables,omitempty"`
}

type repositorySnapshot struct {
	Description                       *string   `json:"description,omitempty"`
	Homepage                          *string   `json:"homepage,omitempty"`
	HasWiki                           *bool     `json:"has_wiki,omitempty"`
	HasDiscussions                    *bool     `json:"has_discussions,omitempty"`
	HasProjects                       *bool     `json:"has_projects,omitempty"`
	HasIssues                         *bool     `json:"has_issues,omitempty"`
	PullRequestCreationPolicy         *string   `json:"pull_request_creation_policy,omitempty"`
	AllowMergeCommit                  *bool     `json:"allow_merge_commit,omitempty"`
	AllowSquashMerge                  *bool     `json:"allow_squash_merge,omitempty"`
	AllowRebaseMerge                  *bool     `json:"allow_rebase_merge,omitempty"`
	SquashMergeCommitTitle            *string   `json:"squash_merge_commit_title,omitempty"`
	SquashMergeCommitMessage          *string   `json:"squash_merge_commit_message,omitempty"`
	MergeCommitTitle                  *string   `json:"merge_commit_title,omitempty"`
	MergeCommitMessage                *string   `json:"merge_commit_message,omitempty"`
	DeleteBranchOnMerge               *bool     `json:"delete_branch_on_merge,omitempty"`
	AllowUpdateBranch                 *bool     `json:"allow_update_branch,omitempty"`
	AllowAutoMerge                    *bool     `json:"allow_auto_merge,omitempty"`
	WebCommitSignoffRequired          *bool     `json:"web_commit_signoff_required,omitempty"`
	PrivateVulnerabilityReportEnabled *bool     `json:"private_vulnerability_reporting_enabled,omitempty"`
	VulnerabilityAlertsEnabled        *bool     `json:"vulnerability_alerts_enabled,omitempty"`
	AutomatedSecurityFixesEnabled     *bool     `json:"automated_security_fixes_enabled,omitempty"`
	Topics                            *[]string `json:"topics,omitempty"`
	DefaultWorkflowPermissions        *string   `json:"default_workflow_permissions,omitempty"`
	CanApprovePullRequestReviews      *bool     `json:"can_approve_pull_request_reviews,omitempty"`
	SecretScanning                    *string   `json:"secret_scanning,omitempty"`
	SecretScanningPushProtection      *string   `json:"secret_scanning_push_protection,omitempty"`
	SecretScanningNonProviderPatterns *string   `json:"secret_scanning_non_provider_patterns,omitempty"`
}

type immutableReleasesSnapshot struct {
	Enabled *bool `json:"enabled,omitempty"`
}

type actionsSnapshot struct {
	Enabled                   *bool                        `json:"enabled,omitempty"`
	AllowedActions            *string                      `json:"allowed_actions,omitempty"`
	SHAPinningRequired        *bool                        `json:"sha_pinning_required,omitempty"`
	GitHubOwnedAllowed        *bool                        `json:"github_owned_allowed,omitempty"`
	VerifiedAllowed           *bool                        `json:"verified_allowed,omitempty"`
	PatternsAllowed           *[]string                    `json:"patterns_allowed,omitempty"`
	ArtifactAndLogRetention   *actionsRetentionSnapshot    `json:"artifact_and_log_retention,omitempty"`
	ForkPRContributorApproval *actionsForkApprovalSnapshot `json:"fork_pr_contributor_approval,omitempty"`
}

type actionsRetentionSnapshot struct {
	Days *int `json:"days,omitempty"`
}

type actionsForkApprovalSnapshot struct {
	ApprovalPolicy *string `json:"approval_policy,omitempty"`
}

type codeScanningSnapshot struct {
	State       *string   `json:"state,omitempty"`
	QuerySuite  *string   `json:"query_suite,omitempty"`
	ThreatModel *string   `json:"threat_model,omitempty"`
	Languages   *[]string `json:"languages,omitempty"`
}

type codeQualitySnapshot struct {
	State     *string   `json:"state,omitempty"`
	Languages *[]string `json:"languages,omitempty"`
}

type rulesetSnapshot struct {
	Existed      bool                       `json:"existed"`
	Enforcement  *string                    `json:"enforcement,omitempty"`
	BypassActors *[]rulesetBypassActorSnap  `json:"bypass_actors,omitempty"`
	Conditions   *rulesetConditionsSnapshot `json:"conditions,omitempty"`
	Rules        *rulesetRulesSnapshot      `json:"rules,omitempty"`
}

type rulesetBypassActorSnap struct {
	ActorID    *int    `json:"actor_id,omitempty"`
	ActorType  *string `json:"actor_type,omitempty"`
	BypassMode *string `json:"bypass_mode,omitempty"`
}

type rulesetConditionsSnapshot struct {
	RefName *rulesetRefNameSnapshot `json:"ref_name,omitempty"`
}

type rulesetRefNameSnapshot struct {
	Include *[]string `json:"include,omitempty"`
	Exclude *[]string `json:"exclude,omitempty"`
}

type rulesetRulesSnapshot struct {
	Creation              *bool                    `json:"creation,omitempty"`
	Update                *bool                    `json:"update,omitempty"`
	Deletion              *bool                    `json:"deletion,omitempty"`
	RequiredLinearHistory *bool                    `json:"required_linear_history,omitempty"`
	RequiredSignatures    *bool                    `json:"required_signatures,omitempty"`
	NonFastForward        *bool                    `json:"non_fast_forward,omitempty"`
	PullRequest           *rulesetPullRequestSnap  `json:"pull_request,omitempty"`
	RequiredStatusChecks  *rulesetStatusChecksSnap `json:"required_status_checks,omitempty"`
	CodeScanning          *rulesetCodeScanningSnap `json:"code_scanning,omitempty"`
}

type rulesetPullRequestSnap struct {
	Enabled    *bool                         `json:"enabled,omitempty"`
	Parameters *rulesetPullRequestParamsSnap `json:"parameters,omitempty"`
}

type rulesetPullRequestParamsSnap struct {
	RequiredApprovingReviewCount               *int      `json:"required_approving_review_count,omitempty"`
	DismissStaleReviewsOnPush                  *bool     `json:"dismiss_stale_reviews_on_push,omitempty"`
	RequireCodeOwnerReview                     *bool     `json:"require_code_owner_review,omitempty"`
	RequireLastPushApproval                    *bool     `json:"require_last_push_approval,omitempty"`
	RequiredReviewThreadResolution             *bool     `json:"required_review_thread_resolution,omitempty"`
	RequireExtraApprovalForUnattributedChanges *bool     `json:"require_extra_approval_for_unattributed_changes,omitempty"`
	AllowedMergeMethods                        *[]string `json:"allowed_merge_methods,omitempty"`
}

type rulesetStatusChecksSnap struct {
	Enabled    *bool                          `json:"enabled,omitempty"`
	Parameters *rulesetStatusChecksParamsSnap `json:"parameters,omitempty"`
}

type rulesetStatusChecksParamsSnap struct {
	StrictRequiredStatusChecksPolicy *bool                     `json:"strict_required_status_checks_policy,omitempty"`
	DoNotEnforceOnCreate             *bool                     `json:"do_not_enforce_on_create,omitempty"`
	RequiredStatusChecks             *[]rulesetStatusCheckSnap `json:"required_status_checks,omitempty"`
}

type rulesetStatusCheckSnap struct {
	Context       string `json:"context"`
	IntegrationID *int   `json:"integration_id,omitempty"`
}

type rulesetCodeScanningSnap struct {
	Enabled    *bool                          `json:"enabled,omitempty"`
	Parameters *rulesetCodeScanningParamsSnap `json:"parameters,omitempty"`
}

type rulesetCodeScanningParamsSnap struct {
	CodeScanningTools *[]rulesetCodeScanningToolSnap `json:"code_scanning_tools,omitempty"`
}

type rulesetCodeScanningToolSnap struct {
	Tool                    string `json:"tool"`
	AlertsThreshold         string `json:"alerts_threshold"`
	SecurityAlertsThreshold string `json:"security_alerts_threshold"`
}

type labelSnapshot struct {
	Name        string `json:"name"`
	Created     bool   `json:"created"`
	Color       string `json:"color,omitempty"`
	Description string `json:"description,omitempty"`
}

type variableSnapshot struct {
	Name    string  `json:"name"`
	Created bool    `json:"created"`
	Value   *string `json:"value,omitempty"`
}

func apiSnapshotGitDirectory(dir string) (string, string, error) {
	return tailorGitDirectory(dir, "private snapshot storage", "snapshot storage", "snapshot")
}

func apiSnapshotStateRoot(gitDir string, create bool) (*os.Root, error) {
	return tailorStateRoot(gitDir, apiSnapshotDir, "snapshot", create)
}

func loadAPISnapshot(dir, host, owner, name string) (*apiSnapshot, error) {
	gitDir, project, err := apiSnapshotGitDirectory(dir)
	if err != nil {
		return nil, err
	}
	root, err := apiSnapshotStateRoot(gitDir, false)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("no pre-apply snapshot found: %w", err)
	}
	if err != nil {
		return nil, err
	}
	defer root.Close()
	info, err := root.Lstat(apiSnapshotFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("no pre-apply snapshot found: %w", err)
	}
	if err != nil {
		return nil, err
	}
	if !isPrivateWikiFile(info) {
		return nil, errors.New("unsafe snapshot file")
	}
	if info.Size() > apiSnapshotLimit {
		return nil, errors.New("snapshot exceeds size limit")
	}
	f, err := openManagedInspectionFile(root, apiSnapshotFile)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	statInfo, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !isPrivateWikiFile(statInfo) || !os.SameFile(info, statInfo) {
		return nil, errors.New("unsafe snapshot file")
	}
	if statInfo.Size() > apiSnapshotLimit {
		return nil, errors.New("snapshot exceeds size limit")
	}
	data, err := io.ReadAll(io.LimitReader(f, apiSnapshotLimit+1))
	if err != nil {
		return nil, err
	}
	if len(data) > apiSnapshotLimit {
		return nil, errors.New("snapshot exceeds size limit")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var snap apiSnapshot
	if err := decoder.Decode(&snap); err != nil {
		return nil, fmt.Errorf("decoding snapshot: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return nil, errors.New("snapshot contains trailing data")
	}
	if err := validateAPISnapshot(&snap, project, host, owner, name); err != nil {
		return nil, err
	}
	return &snap, nil
}

func validateAPISnapshot(snap *apiSnapshot, project, host, owner, name string) error {
	if snap.Version != apiSnapshotVersion {
		return fmt.Errorf("unsupported snapshot version %d", snap.Version)
	}
	if snap.CapturedAt.IsZero() {
		return errors.New("snapshot is missing captured_at")
	}
	if snap.Project == "" || snap.Host == "" || snap.Owner == "" || snap.Name == "" {
		return errors.New("snapshot is missing repository identity")
	}
	if snap.Project != project {
		return fmt.Errorf("snapshot project %q does not match current worktree %q", snap.Project, project)
	}
	resolvedHost := gh.ResolveHost(host)
	if !strings.EqualFold(snap.Host, resolvedHost) || !strings.EqualFold(snap.Owner, owner) || !strings.EqualFold(snap.Name, name) {
		return fmt.Errorf("snapshot repository %s/%s/%s does not match current repository %s/%s/%s",
			snap.Host, snap.Owner, snap.Name, resolvedHost, owner, name)
	}
	if !snap.hasCapturedState() {
		return errors.New("snapshot contains no captured settings")
	}
	if snap.Ruleset != nil && snap.Ruleset.Existed && snap.Ruleset.Enforcement == nil {
		return errors.New("snapshot ruleset is missing enforcement")
	}
	seenLabels := make(map[string]bool, len(snap.Labels))
	for _, label := range snap.Labels {
		if label.Name == "" {
			return errors.New("snapshot label is missing name")
		}
		key := strings.ToLower(label.Name)
		if seenLabels[key] {
			return fmt.Errorf("snapshot contains duplicate label %q", label.Name)
		}
		seenLabels[key] = true
		if !label.Created && label.Color == "" {
			return fmt.Errorf("snapshot label %q is missing color", label.Name)
		}
	}
	seenVars := make(map[string]bool, len(snap.Variables))
	for _, variable := range snap.Variables {
		if variable.Name == "" {
			return errors.New("snapshot variable is missing name")
		}
		key := strings.ToLower(variable.Name)
		if seenVars[key] {
			return fmt.Errorf("snapshot contains duplicate variable %q", variable.Name)
		}
		seenVars[key] = true
		if !variable.Created && variable.Value == nil {
			return fmt.Errorf("snapshot variable %q is missing value", variable.Name)
		}
	}
	return nil
}

func (s *apiSnapshot) hasCapturedState() bool {
	return s.Repository != nil ||
		s.ImmutableReleases != nil ||
		s.Actions != nil ||
		s.CodeScanning != nil ||
		s.CodeQuality != nil ||
		s.Ruleset != nil ||
		len(s.Labels) > 0 ||
		len(s.Variables) > 0
}

type apiSnapshotRecorder struct {
	gitDir   string
	snapshot apiSnapshot
}

func initAPISnapshotRecorder(dir, host, owner, name string) (*apiSnapshotRecorder, error) {
	raw, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	cur, err := filepath.EvalSymlinks(raw)
	if err != nil {
		return nil, err
	}
	for {
		if _, err := os.Lstat(filepath.Join(cur, ".git")); err == nil {
			return newAPISnapshotRecorder(dir, host, owner, name)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return nil, nil
		}
		cur = parent
	}
}

func newAPISnapshotRecorder(dir, host, owner, name string) (*apiSnapshotRecorder, error) {
	gitDir, project, err := apiSnapshotGitDirectory(dir)
	if err != nil {
		return nil, err
	}
	return &apiSnapshotRecorder{
		gitDir: gitDir,
		snapshot: apiSnapshot{
			Version: apiSnapshotVersion,
			Project: project,
			Host:    gh.ResolveHost(host),
			Owner:   owner,
			Name:    name,
		},
	}, nil
}

func (r *apiSnapshotRecorder) save() error {
	if r == nil {
		return nil
	}
	if r.snapshot.CapturedAt.IsZero() {
		r.snapshot.CapturedAt = time.Now().UTC()
	}
	data, err := json.MarshalIndent(r.snapshot, "", "  ")
	if err != nil {
		return fmt.Errorf("encoding snapshot: %w", err)
	}
	data = append(data, '\n')
	if len(data) > apiSnapshotLimit {
		return errors.New("snapshot exceeds size limit")
	}
	root, err := apiSnapshotStateRoot(r.gitDir, true)
	if err != nil {
		return err
	}
	defer root.Close()
	_, err = publishPrivateFile(root, apiSnapshotFile, data, 0o600, ".tailor-snapshot-tmp-", "snapshot publication", false, nil, managedApplyHooks{})
	return err
}

func (r *apiSnapshotRecorder) recordEarlyHasWiki() error {
	if r == nil {
		return nil
	}
	repo := r.snapshot.Repository
	if repo == nil {
		repo = &repositorySnapshot{}
	}
	if !capturePtr(&repo.HasWiki, new(false)) {
		return nil
	}
	r.snapshot.Repository = repo
	return r.save()
}

func (r *apiSnapshotRecorder) recordRepoSettings(declared, live *model.RepositorySettings, results []RepoSettingResult) error {
	if r == nil || live == nil {
		return nil
	}
	repo := r.snapshot.Repository
	if repo == nil {
		repo = &repositorySnapshot{}
	}
	captured := false
	for _, result := range results {
		if result.Category != WouldSet {
			continue
		}
		if isVulnerabilityAlertsReapply(declared, live, result.Field) {
			continue
		}
		if captureRepoField(repo, live, result.Field) {
			captured = true
		}
	}
	if !captured {
		return nil
	}
	r.snapshot.Repository = repo
	return r.save()
}

func isVulnerabilityAlertsReapply(declared, live *model.RepositorySettings, field string) bool {
	return field == "vulnerability_alerts_enabled" &&
		declared != nil && declared.VulnerabilityAlertsEnabled != nil && *declared.VulnerabilityAlertsEnabled &&
		live != nil && live.VulnerabilityAlertsEnabled != nil && *live.VulnerabilityAlertsEnabled
}

func captureRepoField(dst *repositorySnapshot, live *model.RepositorySettings, field string) bool {
	switch field {
	case "description":
		return capturePtr(&dst.Description, live.Description)
	case "homepage":
		return capturePtr(&dst.Homepage, live.Homepage)
	case "has_wiki":
		return capturePtr(&dst.HasWiki, live.HasWiki)
	case "has_discussions":
		return capturePtr(&dst.HasDiscussions, live.HasDiscussions)
	case "has_projects":
		return capturePtr(&dst.HasProjects, live.HasProjects)
	case "has_issues":
		return capturePtr(&dst.HasIssues, live.HasIssues)
	case "pull_request_creation_policy":
		return captureNonEmptyStringPtr(&dst.PullRequestCreationPolicy, live.PullRequestCreationPolicy)
	case "allow_merge_commit":
		return capturePtr(&dst.AllowMergeCommit, live.AllowMergeCommit)
	case "allow_squash_merge":
		return capturePtr(&dst.AllowSquashMerge, live.AllowSquashMerge)
	case "allow_rebase_merge":
		return capturePtr(&dst.AllowRebaseMerge, live.AllowRebaseMerge)
	case "squash_merge_commit_title":
		return captureNonEmptyStringPtr(&dst.SquashMergeCommitTitle, live.SquashMergeCommitTitle)
	case "squash_merge_commit_message":
		return captureNonEmptyStringPtr(&dst.SquashMergeCommitMessage, live.SquashMergeCommitMessage)
	case "merge_commit_title":
		return captureNonEmptyStringPtr(&dst.MergeCommitTitle, live.MergeCommitTitle)
	case "merge_commit_message":
		return captureNonEmptyStringPtr(&dst.MergeCommitMessage, live.MergeCommitMessage)
	case "delete_branch_on_merge":
		return capturePtr(&dst.DeleteBranchOnMerge, live.DeleteBranchOnMerge)
	case "allow_update_branch":
		return capturePtr(&dst.AllowUpdateBranch, live.AllowUpdateBranch)
	case "allow_auto_merge":
		return capturePtr(&dst.AllowAutoMerge, live.AllowAutoMerge)
	case "web_commit_signoff_required":
		return capturePtr(&dst.WebCommitSignoffRequired, live.WebCommitSignoffRequired)
	case "private_vulnerability_reporting_enabled":
		return capturePtr(&dst.PrivateVulnerabilityReportEnabled, live.PrivateVulnerabilityReportEnabled)
	case "vulnerability_alerts_enabled":
		return capturePtr(&dst.VulnerabilityAlertsEnabled, live.VulnerabilityAlertsEnabled)
	case "automated_security_fixes_enabled":
		return capturePtr(&dst.AutomatedSecurityFixesEnabled, live.AutomatedSecurityFixesEnabled)
	case "topics":
		return captureStringSlice(&dst.Topics, live.Topics)
	case "default_workflow_permissions":
		return captureNonEmptyStringPtr(&dst.DefaultWorkflowPermissions, live.DefaultWorkflowPermissions)
	case "can_approve_pull_request_reviews":
		return capturePtr(&dst.CanApprovePullRequestReviews, live.CanApprovePullRequestReviews)
	case "secret_scanning":
		return captureNonEmptyStringPtr(&dst.SecretScanning, live.SecretScanning)
	case "secret_scanning_push_protection":
		return captureNonEmptyStringPtr(&dst.SecretScanningPushProtection, live.SecretScanningPushProtection)
	case "secret_scanning_non_provider_patterns":
		return captureNonEmptyStringPtr(&dst.SecretScanningNonProviderPatterns, live.SecretScanningNonProviderPatterns)
	default:
		return false
	}
}

func (r *apiSnapshotRecorder) recordImmutableReleases(enabled bool) error {
	if r == nil {
		return nil
	}
	ir := r.snapshot.ImmutableReleases
	if ir == nil {
		ir = &immutableReleasesSnapshot{}
	}
	if !capturePtr(&ir.Enabled, new(enabled)) {
		return nil
	}
	r.snapshot.ImmutableReleases = ir
	return r.save()
}

func (r *apiSnapshotRecorder) recordActionsPolicy(declared, live *model.ActionsSettings, results []RepoSettingResult) error {
	if r == nil || live == nil {
		return nil
	}
	actions := r.snapshot.Actions
	if actions == nil {
		actions = &actionsSnapshot{}
	}
	captured := false
	for _, result := range results {
		if result.Category != WouldSet {
			continue
		}
		switch result.Field {
		case "enabled":
			captured = capturePtr(&actions.Enabled, live.Enabled) || captured
		case "allowed_actions":
			captured = capturePtr(&actions.AllowedActions, live.AllowedActions) || captured
		case "sha_pinning_required":
			captured = capturePtr(&actions.SHAPinningRequired, live.SHAPinningRequired) || captured
		case "github_owned_allowed":
			captured = capturePtr(&actions.GitHubOwnedAllowed, live.GitHubOwnedAllowed) || captured
		case "verified_allowed":
			captured = capturePtr(&actions.VerifiedAllowed, live.VerifiedAllowed) || captured
		case "patterns_allowed":
			captured = captureStringSlice(&actions.PatternsAllowed, live.PatternsAllowed) || captured
		}
	}
	coreChanged, selectedChanged, _, _ := actionsChanges(results)
	if actionsImplicitlyDisables(declared, live, coreChanged, selectedChanged) {
		captured = capturePtr(&actions.Enabled, live.Enabled) || captured
	}
	if !captured {
		return nil
	}
	r.snapshot.Actions = actions
	return r.save()
}

func (r *apiSnapshotRecorder) recordActionsRetention(days *int) error {
	if r == nil || days == nil {
		return nil
	}
	actions := r.snapshot.Actions
	if actions == nil {
		actions = &actionsSnapshot{}
	}
	retention := actions.ArtifactAndLogRetention
	if retention == nil {
		retention = &actionsRetentionSnapshot{}
	}
	if !capturePtr(&retention.Days, days) {
		return nil
	}
	actions.ArtifactAndLogRetention = retention
	r.snapshot.Actions = actions
	return r.save()
}

func (r *apiSnapshotRecorder) recordActionsForkApproval(policy *string) error {
	if r == nil || policy == nil {
		return nil
	}
	actions := r.snapshot.Actions
	if actions == nil {
		actions = &actionsSnapshot{}
	}
	approval := actions.ForkPRContributorApproval
	if approval == nil {
		approval = &actionsForkApprovalSnapshot{}
	}
	if !capturePtr(&approval.ApprovalPolicy, policy) {
		return nil
	}
	actions.ForkPRContributorApproval = approval
	r.snapshot.Actions = actions
	return r.save()
}

func (r *apiSnapshotRecorder) recordCodeScanning(live *model.CodeScanningSettings, results []RepoSettingResult) error {
	if r == nil || live == nil {
		return nil
	}
	cs := r.snapshot.CodeScanning
	if cs == nil {
		cs = &codeScanningSnapshot{}
	}
	captured := false
	for _, result := range results {
		if result.Category != WouldSet {
			continue
		}
		switch result.Field {
		case "state":
			captured = capturePtr(&cs.State, live.State) || captured
		case "query_suite":
			captured = capturePtr(&cs.QuerySuite, live.QuerySuite) || captured
		case "threat_model":
			captured = capturePtr(&cs.ThreatModel, live.ThreatModel) || captured
		case "languages":
			captured = captureStringSlice(&cs.Languages, live.Languages) || captured
		}
	}
	if !captured {
		return nil
	}
	r.snapshot.CodeScanning = cs
	return r.save()
}

func (r *apiSnapshotRecorder) recordCodeQuality(live *model.CodeQualitySettings, results []RepoSettingResult) error {
	if r == nil || live == nil {
		return nil
	}
	cq := r.snapshot.CodeQuality
	if cq == nil {
		cq = &codeQualitySnapshot{}
	}
	captured := false
	for _, result := range results {
		if result.Category != WouldSet {
			continue
		}
		switch result.Field {
		case "state":
			captured = capturePtr(&cq.State, live.State) || captured
		case "languages":
			captured = captureStringSlice(&cq.Languages, live.Languages) || captured
		}
	}
	if !captured {
		return nil
	}
	r.snapshot.CodeQuality = cq
	return r.save()
}

func (r *apiSnapshotRecorder) recordRuleset(liveID int64, live *model.RulesetSettings) error {
	if r == nil || r.snapshot.Ruleset != nil {
		return nil
	}
	if liveID == 0 || live == nil {
		r.snapshot.Ruleset = &rulesetSnapshot{Existed: false}
		return r.save()
	}
	r.snapshot.Ruleset = snapshotFromRuleset(live)
	return r.save()
}

func snapshotFromRuleset(live *model.RulesetSettings) *rulesetSnapshot {
	snap := &rulesetSnapshot{
		Existed:     true,
		Enforcement: clonePtr(live.Enforcement),
	}
	if live.BypassActors != nil {
		actors := make([]rulesetBypassActorSnap, 0, len(*live.BypassActors))
		for _, actor := range *live.BypassActors {
			actors = append(actors, rulesetBypassActorSnap{
				ActorID:    clonePtr(actor.ActorID),
				ActorType:  clonePtr(actor.ActorType),
				BypassMode: clonePtr(actor.BypassMode),
			})
		}
		snap.BypassActors = &actors
	}
	if live.Conditions != nil && live.Conditions.RefName != nil {
		snap.Conditions = &rulesetConditionsSnapshot{
			RefName: &rulesetRefNameSnapshot{
				Include: cloneStringSlice(live.Conditions.RefName.Include),
				Exclude: cloneStringSlice(live.Conditions.RefName.Exclude),
			},
		}
	}
	if live.Rules != nil {
		snap.Rules = snapshotFromRulesetRules(live.Rules)
	}
	return snap
}

func snapshotFromRulesetRules(rules *model.RulesetRules) *rulesetRulesSnapshot {
	snap := &rulesetRulesSnapshot{
		Creation:              clonePtr(rules.Creation),
		Update:                clonePtr(rules.Update),
		Deletion:              clonePtr(rules.Deletion),
		RequiredLinearHistory: clonePtr(rules.RequiredLinearHistory),
		RequiredSignatures:    clonePtr(rules.RequiredSignatures),
		NonFastForward:        clonePtr(rules.NonFastForward),
	}
	if pr := rules.PullRequest; pr != nil {
		prSnap := &rulesetPullRequestSnap{Enabled: clonePtr(pr.Enabled)}
		if pr.Parameters != nil {
			prSnap.Parameters = &rulesetPullRequestParamsSnap{
				RequiredApprovingReviewCount:               clonePtr(pr.Parameters.RequiredApprovingReviewCount),
				DismissStaleReviewsOnPush:                  clonePtr(pr.Parameters.DismissStaleReviewsOnPush),
				RequireCodeOwnerReview:                     clonePtr(pr.Parameters.RequireCodeOwnerReview),
				RequireLastPushApproval:                    clonePtr(pr.Parameters.RequireLastPushApproval),
				RequiredReviewThreadResolution:             clonePtr(pr.Parameters.RequiredReviewThreadResolution),
				RequireExtraApprovalForUnattributedChanges: clonePtr(pr.Parameters.RequireExtraApprovalForUnattributedChanges),
				AllowedMergeMethods:                        cloneStringSlice(pr.Parameters.AllowedMergeMethods),
			}
		}
		snap.PullRequest = prSnap
	}
	if checks := rules.RequiredStatusChecks; checks != nil {
		checksSnap := &rulesetStatusChecksSnap{Enabled: clonePtr(checks.Enabled)}
		if checks.Parameters != nil {
			params := &rulesetStatusChecksParamsSnap{
				StrictRequiredStatusChecksPolicy: clonePtr(checks.Parameters.StrictRequiredStatusChecksPolicy),
				DoNotEnforceOnCreate:             clonePtr(checks.Parameters.DoNotEnforceOnCreate),
			}
			if checks.Parameters.RequiredStatusChecks != nil {
				list := make([]rulesetStatusCheckSnap, 0, len(*checks.Parameters.RequiredStatusChecks))
				for _, check := range *checks.Parameters.RequiredStatusChecks {
					list = append(list, rulesetStatusCheckSnap{
						Context:       check.Context,
						IntegrationID: clonePtr(check.IntegrationID),
					})
				}
				params.RequiredStatusChecks = &list
			}
			checksSnap.Parameters = params
		}
		snap.RequiredStatusChecks = checksSnap
	}
	if scanning := rules.CodeScanning; scanning != nil {
		scanSnap := &rulesetCodeScanningSnap{Enabled: clonePtr(scanning.Enabled)}
		if scanning.Parameters != nil {
			params := &rulesetCodeScanningParamsSnap{}
			if scanning.Parameters.CodeScanningTools != nil {
				tools := make([]rulesetCodeScanningToolSnap, 0, len(*scanning.Parameters.CodeScanningTools))
				for _, tool := range *scanning.Parameters.CodeScanningTools {
					tools = append(tools, rulesetCodeScanningToolSnap{
						Tool:                    tool.Tool,
						AlertsThreshold:         tool.AlertsThreshold,
						SecurityAlertsThreshold: tool.SecurityAlertsThreshold,
					})
				}
				params.CodeScanningTools = &tools
			}
			scanSnap.Parameters = params
		}
		snap.CodeScanning = scanSnap
	}
	return snap
}

func (r *apiSnapshotRecorder) recordLabels(current []model.LabelEntry, results []LabelResult) error {
	if r == nil {
		return nil
	}
	currentMap := make(map[string]model.LabelEntry, len(current))
	for _, label := range current {
		currentMap[strings.ToLower(label.Name)] = label
	}
	seen := make(map[string]bool, len(r.snapshot.Labels))
	for _, label := range r.snapshot.Labels {
		seen[strings.ToLower(label.Name)] = true
	}
	captured := false
	for _, result := range results {
		key := strings.ToLower(result.Name)
		if key == "" || seen[key] {
			continue
		}
		switch result.Category {
		case WouldCreate:
			r.snapshot.Labels = append(r.snapshot.Labels, labelSnapshot{
				Name:    result.Name,
				Created: true,
			})
			seen[key] = true
			captured = true
		case WouldUpdate:
			if existing, found := currentMap[key]; found {
				r.snapshot.Labels = append(r.snapshot.Labels, labelSnapshot{
					Name:        existing.Name,
					Created:     false,
					Color:       existing.Color,
					Description: existing.Description,
				})
				seen[key] = true
				captured = true
			}
		}
	}
	if !captured {
		return nil
	}
	return r.save()
}

func (r *apiSnapshotRecorder) recordVariables(current []model.VariableEntry, results []VariableResult) error {
	if r == nil {
		return nil
	}
	currentMap := make(map[string]model.VariableEntry, len(current))
	for _, variable := range current {
		currentMap[strings.ToLower(variable.Name)] = variable
	}
	seen := make(map[string]bool, len(r.snapshot.Variables))
	for _, variable := range r.snapshot.Variables {
		seen[strings.ToLower(variable.Name)] = true
	}
	captured := false
	for _, result := range results {
		key := strings.ToLower(result.Name)
		if key == "" || seen[key] {
			continue
		}
		switch result.Category {
		case WouldCreate:
			r.snapshot.Variables = append(r.snapshot.Variables, variableSnapshot{
				Name:    result.Name,
				Created: true,
			})
			seen[key] = true
			captured = true
		case WouldUpdate:
			if existing, found := currentMap[key]; found && existing.Value != nil {
				r.snapshot.Variables = append(r.snapshot.Variables, variableSnapshot{
					Name:    existing.Name,
					Created: false,
					Value:   clonePtr(existing.Value),
				})
				seen[key] = true
				captured = true
			}
		}
	}
	if !captured {
		return nil
	}
	return r.save()
}

func capturePtr[T any](dst **T, src *T) bool {
	if *dst != nil || src == nil {
		return false
	}
	v := *src
	*dst = &v
	return true
}

func captureNonEmptyStringPtr(dst **string, src *string) bool {
	if src == nil || *src == "" {
		return false
	}
	return capturePtr(dst, src)
}

func captureStringSlice(dst **[]string, src *[]string) bool {
	if *dst != nil || src == nil {
		return false
	}
	*dst = cloneStringSlice(src)
	return true
}

func clonePtr[T any](src *T) *T {
	if src == nil {
		return nil
	}
	v := *src
	return &v
}

func cloneNonEmptyStringPtr(src *string) *string {
	if src == nil || *src == "" {
		return nil
	}
	return clonePtr(src)
}

func cloneStringSlice(src *[]string) *[]string {
	if src == nil {
		return nil
	}
	cloned := make([]string, len(*src))
	copy(cloned, *src)
	return &cloned
}
