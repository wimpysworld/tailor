package alter

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/wimpysworld/tailor/internal/config"
	"github.com/wimpysworld/tailor/internal/gh"
	"github.com/wimpysworld/tailor/internal/model"
)

const rulesetSection = "ruleset"

// ProcessRuleset compares the declared Tailor ruleset and, outside DryRun, writes it in full when any managed field differs.
// A read without bypass_actors reports insufficient scope. Unavailable rulesets produce skip results.
func ProcessRuleset(cfg *config.Config, mode ApplyMode, target RepoTarget) ([]RepoSettingResult, error) {
	if cfg.Ruleset == nil || !target.HasRepo {
		return nil, nil
	}
	var (
		live     *model.RulesetSettings
		id       int64
		resolved *model.RulesetSettings
	)
	return processSetup(compareRuleset(cfg.Ruleset, nil), mode,
		func() ([]RepoSettingResult, error) {
			var err error
			live, id, err = gh.ReadTailorRuleset(target.Client, target.Owner, target.Name)
			if err != nil {
				return nil, err
			}
			resolvedRuleset, err := resolveRulesetBypassActors(cfg.Ruleset, target)
			if err != nil {
				return nil, err
			}
			resolved = resolvedRuleset
			return compareRuleset(resolved, live), nil
		},
		func([]RepoSettingResult) error {
			if err := target.snapshot.recordRuleset(id, live); err != nil {
				return err
			}
			return gh.ApplyRuleset(target.Client, target.Owner, target.Name, id, resolved)
		})
}

// resolveRulesetBypassActors resolves shorthand bypass actors into a shallow
// copy of declared with a new bypass_actors slice, leaving declared untouched.
func resolveRulesetBypassActors(declared *model.RulesetSettings, target RepoTarget) (*model.RulesetSettings, error) {
	if declared == nil || declared.BypassActors == nil {
		return declared, nil
	}
	resolved := *declared
	actors := make([]model.RulesetBypassActor, 0, len(*declared.BypassActors))
	seen := make(map[string]bool, len(*declared.BypassActors))
	for i, actor := range *declared.BypassActors {
		var entry model.RulesetBypassActor
		switch {
		case actor.Role != nil:
			roleID, ok := model.RulesetRepositoryRoleID(*actor.Role)
			if !ok {
				return nil, fmt.Errorf("ruleset.bypass_actors[%d]: unknown repository role %q", i, *actor.Role)
			}
			entry = model.RulesetBypassActor{
				ActorID:    new(roleID),
				ActorType:  new("RepositoryRole"),
				BypassMode: actor.BypassMode,
			}
		case actor.App != nil:
			appID, err := gh.ResolveRulesetApp(target.Client, *actor.App)
			if err != nil {
				return nil, fmt.Errorf("ruleset.bypass_actors[%d]: %w", i, err)
			}
			entry = model.RulesetBypassActor{
				ActorID:    new(appID),
				ActorType:  new("Integration"),
				BypassMode: actor.BypassMode,
			}
		case actor.Team != nil:
			teamID, err := gh.ResolveRulesetTeam(target.Client, target.Owner, *actor.Team)
			if err != nil {
				return nil, fmt.Errorf("ruleset.bypass_actors[%d]: %w", i, err)
			}
			entry = model.RulesetBypassActor{
				ActorID:    new(teamID),
				ActorType:  new("Team"),
				BypassMode: actor.BypassMode,
			}
		default:
			entry = actor
		}
		if key := canonicalBypassActorKey(entry); key != "" {
			if seen[key] {
				return nil, fmt.Errorf("ruleset.bypass_actors[%d]: duplicate bypass actor %s", i, key)
			}
			seen[key] = true
		}
		actors = append(actors, entry)
	}
	resolved.BypassActors = &actors
	return &resolved, nil
}

func canonicalBypassActorKey(actor model.RulesetBypassActor) string {
	if actor.ActorType == nil {
		return ""
	}
	if *actor.ActorType == "DeployKey" {
		return *actor.ActorType
	}
	if actor.ActorID == nil {
		return ""
	}
	return fmt.Sprintf("%s:%d", *actor.ActorType, *actor.ActorID)
}

// compareRuleset returns one result per declared managed field.
func compareRuleset(declared, live *model.RulesetSettings) []RepoSettingResult {
	if live == nil {
		live = &model.RulesetSettings{}
	}
	c := &resultComparer{section: rulesetSection}
	c.str("enforcement", declared.Enforcement, live.Enforcement)
	if declared.BypassActors != nil {
		c.set("bypass_actors", actorTexts(declared.BypassActors), actorTexts(live.BypassActors))
	}
	compareRefName(c, refNameOf(declared), refNameOf(live))
	if declared.Rules != nil {
		liveRules := live.Rules
		if liveRules == nil {
			liveRules = &model.RulesetRules{}
		}
		compareRules(c, declared.Rules, liveRules)
	}
	return c.results
}

func refNameOf(r *model.RulesetSettings) *model.RulesetRefName {
	if r.Conditions == nil || r.Conditions.RefName == nil {
		return nil
	}
	return r.Conditions.RefName
}

func compareRefName(c *resultComparer, declared, live *model.RulesetRefName) {
	if declared == nil {
		return
	}
	if live == nil {
		live = &model.RulesetRefName{}
	}
	c.set("conditions.ref_name.include", declared.Include, live.Include)
	c.set("conditions.ref_name.exclude", declared.Exclude, live.Exclude)
}

func compareRules(c *resultComparer, declared, live *model.RulesetRules) {
	c.boolean("rules.creation", declared.Creation, live.Creation)
	c.boolean("rules.update", declared.Update, live.Update)
	c.boolean("rules.deletion", declared.Deletion, live.Deletion)
	c.boolean("rules.required_linear_history", declared.RequiredLinearHistory, live.RequiredLinearHistory)
	c.boolean("rules.required_signatures", declared.RequiredSignatures, live.RequiredSignatures)
	c.boolean("rules.non_fast_forward", declared.NonFastForward, live.NonFastForward)
	comparePullRequest(c, declared.PullRequest, live.PullRequest)
	compareStatusChecks(c, declared.RequiredStatusChecks, live.RequiredStatusChecks)
	compareRulesetCodeScanning(c, declared.CodeScanning, live.CodeScanning)
}

// comparePullRequest compares rule presence and the parameters of an enabled rule.
// Disabled rules send no parameters, so stored parameter values do not produce differences.
func comparePullRequest(c *resultComparer, declared, live *model.RulesetPullRequest) {
	if declared == nil {
		return
	}
	if live == nil {
		live = &model.RulesetPullRequest{}
	}
	const field = "rules.pull_request"
	c.enabled(field, declared.Enabled, live.Enabled)
	if !isTrue(declared.Enabled) || declared.Parameters == nil {
		return
	}
	d := declared.Parameters
	l := live.Parameters
	if l == nil {
		l = &model.RulesetPullRequestParameters{}
	}
	const prefix = field + ".parameters."
	c.count(prefix+"required_approving_review_count", d.RequiredApprovingReviewCount, l.RequiredApprovingReviewCount)
	c.boolean(prefix+"dismiss_stale_reviews_on_push", d.DismissStaleReviewsOnPush, l.DismissStaleReviewsOnPush)
	c.boolean(prefix+"require_code_owner_review", d.RequireCodeOwnerReview, l.RequireCodeOwnerReview)
	c.boolean(prefix+"require_last_push_approval", d.RequireLastPushApproval, l.RequireLastPushApproval)
	c.boolean(prefix+"required_review_thread_resolution", d.RequiredReviewThreadResolution, l.RequiredReviewThreadResolution)
	c.boolean(prefix+"require_extra_approval_for_unattributed_changes", d.RequireExtraApprovalForUnattributedChanges, l.RequireExtraApprovalForUnattributedChanges)
	c.set(prefix+"allowed_merge_methods", d.AllowedMergeMethods, l.AllowedMergeMethods)
}

// compareStatusChecks compares the rule presence and, when the declared
// rule is enabled, its two policy flags and the check list as a set.
func compareStatusChecks(c *resultComparer, declared, live *model.RulesetStatusChecks) {
	if declared == nil {
		return
	}
	if live == nil {
		live = &model.RulesetStatusChecks{}
	}
	const field = "rules.required_status_checks"
	c.enabled(field, declared.Enabled, live.Enabled)
	if !isTrue(declared.Enabled) || declared.Parameters == nil {
		return
	}
	d := declared.Parameters
	l := live.Parameters
	if l == nil {
		l = &model.RulesetStatusChecksParameters{}
	}
	const prefix = field + ".parameters."
	c.boolean(prefix+"strict_required_status_checks_policy", d.StrictRequiredStatusChecksPolicy, l.StrictRequiredStatusChecksPolicy)
	c.boolean(prefix+"do_not_enforce_on_create", d.DoNotEnforceOnCreate, l.DoNotEnforceOnCreate)
	if d.RequiredStatusChecks != nil {
		c.set(prefix+"required_status_checks", checkTexts(d.RequiredStatusChecks), checkTexts(l.RequiredStatusChecks))
	}
}

// compareRulesetCodeScanning compares the rule presence and, when the
// declared rule is enabled, the tool list as a set.
func compareRulesetCodeScanning(c *resultComparer, declared, live *model.RulesetCodeScanning) {
	if declared == nil {
		return
	}
	if live == nil {
		live = &model.RulesetCodeScanning{}
	}
	const field = "rules.code_scanning"
	c.enabled(field, declared.Enabled, live.Enabled)
	if !isTrue(declared.Enabled) || declared.Parameters == nil || declared.Parameters.CodeScanningTools == nil {
		return
	}
	l := live.Parameters
	if l == nil {
		l = &model.RulesetCodeScanningParameters{}
	}
	c.set(field+".parameters.code_scanning_tools", toolTexts(declared.Parameters.CodeScanningTools), toolTexts(l.CodeScanningTools))
}

func isTrue(p *bool) bool {
	return p != nil && *p
}

// texts renders every item of a list with render, in the declared order,
// so the list compares as a set and displays as declared. A nil list stays
// nil, which means the list is absent.
func texts[T any](items *[]T, render func(T) string) *[]string {
	if items == nil {
		return nil
	}
	out := make([]string, 0, len(*items))
	for _, item := range *items {
		out = append(out, render(item))
	}
	return &out
}

// toolTexts renders code scanning tools as
// "tool (alerts_threshold, security_alerts_threshold)" strings.
func toolTexts(tools *[]model.RulesetCodeScanningTool) *[]string {
	return texts(tools, func(tool model.RulesetCodeScanningTool) string {
		return fmt.Sprintf("%s (%s, %s)", tool.Tool, tool.AlertsThreshold, tool.SecurityAlertsThreshold)
	})
}

// actorTexts renders bypass actors as "Type id (mode)" strings.
func actorTexts(actors *[]model.RulesetBypassActor) *[]string {
	return texts(actors, func(actor model.RulesetBypassActor) string {
		var parts []string
		if actor.ActorType != nil {
			parts = append(parts, *actor.ActorType)
		}
		if actor.ActorID != nil {
			parts = append(parts, strconv.Itoa(*actor.ActorID))
		}
		if actor.BypassMode != nil {
			parts = append(parts, fmt.Sprintf("(%s)", *actor.BypassMode))
		}
		return strings.Join(parts, " ")
	})
}

// checkTexts renders required status checks as "context" or
// "context (integration_id)" strings.
func checkTexts(checks *[]model.RulesetStatusCheck) *[]string {
	return texts(checks, func(check model.RulesetStatusCheck) string {
		if check.IntegrationID != nil {
			return fmt.Sprintf("%s (%d)", check.Context, *check.IntegrationID)
		}
		return check.Context
	})
}
