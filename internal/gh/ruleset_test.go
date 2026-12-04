package gh

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/cli/go-gh/v2/pkg/api"
	"github.com/wimpysworld/tailor/internal/model"
	"github.com/wimpysworld/tailor/internal/testutil"
)

const (
	tailorRulesetListJSON = `[{"id":7,"name":"Other","target":"branch","enforcement":"active","source_type":"Repository"},` +
		`{"id":42,"name":"Tailor","target":"branch","enforcement":"active","source_type":"Repository"}]`
	tailorRulesetJSON = `{"id":42,"name":"Tailor","target":"branch","source_type":"Repository","source":"acme/widget",` +
		`"bypass_actors":[{"actor_id":5,"actor_type":"RepositoryRole","bypass_mode":"always"},{"actor_id":null,"actor_type":"DeployKey","bypass_mode":"exempt"}],` +
		`"conditions":{"ref_name":{"exclude":["refs/heads/wip/*"],"include":["~DEFAULT_BRANCH"]}},"enforcement":"disabled",` +
		`"rules":[{"parameters":{"allowed_merge_methods":["squash","rebase"],"dismiss_stale_reviews_on_push":true,` +
		`"dismissal_restriction":{"allowed_actors":[],"enabled":false},"require_code_owner_review":false,` +
		`"require_extra_approval_for_unattributed_changes":true,"require_last_push_approval":false,"required_approving_review_count":1,` +
		`"required_review_thread_resolution":true,"required_reviewers":[]},"type":"pull_request"},{"type":"non_fast_forward"},{"type":"deletion"},` +
		`{"type":"required_status_checks","parameters":{"strict_required_status_checks_policy":true,"do_not_enforce_on_create":false,` +
		`"required_status_checks":[{"context":"Sentinel 👁️"},{"context":"lint","integration_id":15368}]}},` +
		`{"type":"code_scanning","parameters":{"code_scanning_tools":[{"tool":"CodeQL","alerts_threshold":"errors","security_alerts_threshold":"high_or_higher"}]}},` +
		`{"type":"commit_message_pattern","parameters":{"operator":"starts_with","pattern":"feat"}}]}`
)

func defaultRulesetStub() *testutil.RulesetStub {
	return testutil.NewRulesetStub(tailorRulesetListJSON, tailorRulesetJSON)
}

func TestReadTailorRuleset(t *testing.T) {
	tests := []struct {
		name       string
		configure  func(*testutil.RulesetStub)
		wantID     int64
		wantAbsent bool
		wantReason SetupSkipReason
		wantKind   OperationKind
		wantScope  bool
		wantErr    string
	}{
		{name: "found", configure: func(*testutil.RulesetStub) {}, wantID: 42},
		{name: "not in list", configure: func(s *testutil.RulesetStub) { s.ListBody = `[{"id":7,"name":"Other"}]` }, wantAbsent: true},
		{name: "organisation ruleset is absent", configure: func(s *testutil.RulesetStub) {
			s.ListBody = `[{"id":9,"name":"Tailor","source_type":"Organization","target":"branch"}]`
		}, wantAbsent: true},
		{name: "tag ruleset is absent", configure: func(s *testutil.RulesetStub) {
			s.ListBody = `[{"id":9,"name":"Tailor","source_type":"Repository","target":"tag"}]`
		}, wantAbsent: true},
		{name: "empty list", configure: func(s *testutil.RulesetStub) { s.ListBody = `[]` }, wantAbsent: true},
		{name: "list forbidden", configure: func(s *testutil.RulesetStub) {
			s.ListStatus = http.StatusForbidden
			s.ListBody = `{"message":"Forbidden"}`
		}, wantReason: SetupNotAvailable, wantKind: OpListRulesets},
		{name: "list not found", configure: func(s *testutil.RulesetStub) {
			s.ListStatus = http.StatusNotFound
			s.ListBody = `{"message":"Not Found"}`
		}, wantReason: SetupNotAvailable, wantKind: OpListRulesets},
		{name: "list server error", configure: func(s *testutil.RulesetStub) {
			s.ListStatus = http.StatusInternalServerError
			s.ListBody = `{"message":"boom"}`
		}, wantErr: "list rulesets", wantKind: OpListRulesets},
		{name: "list rate limited", configure: func(s *testutil.RulesetStub) {
			s.ListStatus = http.StatusTooManyRequests
			s.ListBody = `{"message":"rate limit exceeded"}`
		}, wantErr: "rate limited", wantKind: OpListRulesets},
		{name: "read forbidden", configure: func(s *testutil.RulesetStub) {
			s.ReadStatus = http.StatusForbidden
			s.ReadBody = `{"message":"Forbidden"}`
		}, wantReason: SetupNotAvailable, wantKind: OpFetchRuleset},
		{name: "read not found is absent", configure: func(s *testutil.RulesetStub) {
			s.ReadStatus = http.StatusNotFound
			s.ReadBody = `{"message":"Not Found"}`
		}, wantAbsent: true},
		{name: "read server error", configure: func(s *testutil.RulesetStub) {
			s.ReadStatus = http.StatusInternalServerError
			s.ReadBody = `{"message":"boom"}`
		}, wantErr: "fetch ruleset", wantKind: OpFetchRuleset},
		{name: "bypass actors omitted", configure: func(s *testutil.RulesetStub) {
			s.ReadBody = `{"id":42,"name":"Tailor","enforcement":"active","conditions":{"ref_name":{"include":["~DEFAULT_BRANCH"],"exclude":[]}},"rules":[]}`
		}, wantScope: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stub := defaultRulesetStub()
			tt.configure(stub)
			live, id, err := ReadTailorRuleset(testutil.NewTestClient(t, stub.Server(t)), "acme", "widget")
			var scope *ErrInsufficientScope
			switch {
			case tt.wantScope:
				if !errors.As(err, &scope) || scope.Operation.Kind != OpFetchRuleset || scope.StatusCode != http.StatusOK {
					t.Fatalf("error = %v, want insufficient scope on fetch", err)
				}
				if !strings.Contains(err.Error(), "fetch ruleset: response omitted bypass_actors") {
					t.Errorf("error text = %q", err)
				}
				return
			case tt.wantReason != "" || tt.wantErr != "":
				assertSetupOutcome(t, err, tt.wantReason, tt.wantErr, tt.wantKind)
				return
			case err != nil:
				t.Fatalf("unexpected error: %v", err)
			case tt.wantAbsent:
				if live != nil || id != 0 {
					t.Fatalf("ReadTailorRuleset() = %v, %d, want absent", live, id)
				}
				return
			}
			if id != tt.wantID {
				t.Errorf("id = %d, want %d", id, tt.wantID)
			}
			if stub.ListQuery != "per_page=100&includes_parents=false&targets=branch" {
				t.Errorf("list query = %q, want parents excluded and branch target", stub.ListQuery)
			}
			if stub.ReadQuery != "includes_parents=false" {
				t.Errorf("read query = %q, want parents excluded", stub.ReadQuery)
			}
			testutil.AssertPtrEqual(t, live.Enforcement, new("disabled"), "enforcement")
			wantActors := []model.RulesetBypassActor{
				{ActorID: new(5), ActorType: new("RepositoryRole"), BypassMode: new("always")},
				{ActorType: new("DeployKey"), BypassMode: new("exempt")},
			}
			if !reflect.DeepEqual(*live.BypassActors, wantActors) {
				t.Errorf("bypass_actors = %+v, want %+v", *live.BypassActors, wantActors)
			}
			if !reflect.DeepEqual(*live.Conditions.RefName.Include, []string{"~DEFAULT_BRANCH"}) || !reflect.DeepEqual(*live.Conditions.RefName.Exclude, []string{"refs/heads/wip/*"}) {
				t.Errorf("conditions = %+v", *live.Conditions.RefName)
			}
			rules := live.Rules
			testutil.AssertPtrEqual(t, rules.Creation, new(false), "rules.creation")
			testutil.AssertPtrEqual(t, rules.Deletion, new(true), "rules.deletion")
			testutil.AssertPtrEqual(t, rules.NonFastForward, new(true), "rules.non_fast_forward")
			testutil.AssertPtrEqual(t, rules.PullRequest.Enabled, new(true), "rules.pull_request.enabled")
			p := rules.PullRequest.Parameters
			testutil.AssertPtrEqual(t, p.RequiredApprovingReviewCount, new(1), "required_approving_review_count")
			testutil.AssertPtrEqual(t, p.DismissStaleReviewsOnPush, new(true), "dismiss_stale_reviews_on_push")
			testutil.AssertPtrEqual(t, p.RequireCodeOwnerReview, new(false), "require_code_owner_review")
			testutil.AssertPtrEqual(t, p.RequireLastPushApproval, new(false), "require_last_push_approval")
			testutil.AssertPtrEqual(t, p.RequiredReviewThreadResolution, new(true), "required_review_thread_resolution")
			testutil.AssertPtrEqual(t, p.RequireExtraApprovalForUnattributedChanges, new(true), "require_extra_approval_for_unattributed_changes")
			if !reflect.DeepEqual(*p.AllowedMergeMethods, []string{"squash", "rebase"}) {
				t.Errorf("allowed_merge_methods = %v", *p.AllowedMergeMethods)
			}
			testutil.AssertPtrEqual(t, rules.RequiredStatusChecks.Enabled, new(true), "rules.required_status_checks.enabled")
			checks := rules.RequiredStatusChecks.Parameters
			testutil.AssertPtrEqual(t, checks.StrictRequiredStatusChecksPolicy, new(true), "strict_required_status_checks_policy")
			testutil.AssertPtrEqual(t, checks.DoNotEnforceOnCreate, new(false), "do_not_enforce_on_create")
			wantChecks := []model.RulesetStatusCheck{{Context: "Sentinel 👁️"}, {Context: "lint", IntegrationID: new(15368)}}
			if !reflect.DeepEqual(*checks.RequiredStatusChecks, wantChecks) {
				t.Errorf("required_status_checks = %+v, want %+v", *checks.RequiredStatusChecks, wantChecks)
			}
			testutil.AssertPtrEqual(t, rules.CodeScanning.Enabled, new(true), "rules.code_scanning.enabled")
			wantTools := []model.RulesetCodeScanningTool{{Tool: "CodeQL", AlertsThreshold: "errors", SecurityAlertsThreshold: "high_or_higher"}}
			if !reflect.DeepEqual(*rules.CodeScanning.Parameters.CodeScanningTools, wantTools) {
				t.Errorf("code_scanning_tools = %+v, want %+v", *rules.CodeScanning.Parameters.CodeScanningTools, wantTools)
			}
		})
	}
}

func TestReadTailorRulesetAbsentRulesAreDisabled(t *testing.T) {
	stub := defaultRulesetStub()
	stub.ReadBody = `{"id":42,"name":"Tailor","enforcement":"active","bypass_actors":[],"conditions":{"ref_name":{"include":[],"exclude":[]}},"rules":[]}`
	live, _, err := ReadTailorRuleset(testutil.NewTestClient(t, stub.Server(t)), "acme", "widget")
	if err != nil {
		t.Fatalf("ReadTailorRuleset() error: %v", err)
	}
	for name, value := range map[string]*bool{
		"creation":                live.Rules.Creation,
		"update":                  live.Rules.Update,
		"deletion":                live.Rules.Deletion,
		"required_linear_history": live.Rules.RequiredLinearHistory,
		"required_signatures":     live.Rules.RequiredSignatures,
		"non_fast_forward":        live.Rules.NonFastForward,
		"pull_request":            live.Rules.PullRequest.Enabled,
		"required_status_checks":  live.Rules.RequiredStatusChecks.Enabled,
		"code_scanning":           live.Rules.CodeScanning.Enabled,
	} {
		testutil.AssertPtrEqual(t, value, new(false), name)
	}
	if live.Rules.PullRequest.Parameters != nil || live.Rules.RequiredStatusChecks.Parameters != nil || live.Rules.CodeScanning.Parameters != nil {
		t.Error("absent rules carry parameters")
	}
	if len(*live.BypassActors) != 0 || len(*live.Conditions.RefName.Include) != 0 {
		t.Errorf("empty lists were not preserved: %+v", live)
	}
}

func TestCodeScanningFromJSONWithoutParameters(t *testing.T) {
	for name, raw := range map[string]json.RawMessage{
		"absent":    nil,
		"malformed": json.RawMessage(`{"code_scanning_tools":"CodeQL"}`),
		"truncated": json.RawMessage(`{"code_scanning_tools":[`),
	} {
		t.Run(name, func(t *testing.T) {
			rule := codeScanningFromJSON(raw)
			testutil.AssertPtrEqual(t, rule.Enabled, new(true), "enabled")
			if rule.Parameters != nil {
				t.Errorf("parameters = %+v, want nil", rule.Parameters)
			}
		})
	}
}

func desiredRuleset() *model.RulesetSettings {
	return &model.RulesetSettings{
		Enforcement:  new("active"),
		BypassActors: &[]model.RulesetBypassActor{{ActorID: new(5), ActorType: new("RepositoryRole"), BypassMode: new("always")}, {ActorType: new("DeployKey"), BypassMode: new("always")}},
		Conditions:   &model.RulesetConditions{RefName: &model.RulesetRefName{Include: &[]string{"~DEFAULT_BRANCH"}, Exclude: &[]string{}}},
		Rules: &model.RulesetRules{
			Creation: new(false), Update: new(true), Deletion: new(true), RequiredLinearHistory: new(false), RequiredSignatures: new(false), NonFastForward: new(true),
			PullRequest: &model.RulesetPullRequest{Enabled: new(true), Parameters: &model.RulesetPullRequestParameters{
				RequiredApprovingReviewCount: new(1), DismissStaleReviewsOnPush: new(true), RequireCodeOwnerReview: new(false), RequireLastPushApproval: new(false),
				RequiredReviewThreadResolution: new(true), RequireExtraApprovalForUnattributedChanges: new(true), AllowedMergeMethods: &[]string{"squash", "rebase"},
			}},
			RequiredStatusChecks: &model.RulesetStatusChecks{Enabled: new(true), Parameters: &model.RulesetStatusChecksParameters{
				StrictRequiredStatusChecksPolicy: new(true), DoNotEnforceOnCreate: new(false),
				RequiredStatusChecks: &[]model.RulesetStatusCheck{{Context: "Sentinel 👁️"}, {Context: "lint", IntegrationID: new(15368)}},
			}},
			CodeScanning: &model.RulesetCodeScanning{Enabled: new(true), Parameters: &model.RulesetCodeScanningParameters{
				CodeScanningTools: &[]model.RulesetCodeScanningTool{
					{Tool: "CodeQL", AlertsThreshold: "errors", SecurityAlertsThreshold: "high_or_higher"},
					{Tool: "Sentinel 👁️", AlertsThreshold: "all", SecurityAlertsThreshold: "none"},
				},
			}},
		},
	}
}

const desiredRulesetBodyJSON = `{"bypass_actors":[{"actor_id":5,"actor_type":"RepositoryRole","bypass_mode":"always"},{"actor_id":null,"actor_type":"DeployKey","bypass_mode":"always"}],` +
	`"conditions":{"ref_name":{"exclude":[],"include":["~DEFAULT_BRANCH"]}},"enforcement":"active","name":"Tailor",` +
	`"rules":[{"type":"update"},{"type":"deletion"},{"type":"non_fast_forward"},` +
	`{"parameters":{"allowed_merge_methods":["squash","rebase"],"dismiss_stale_reviews_on_push":true,"require_code_owner_review":false,` +
	`"require_extra_approval_for_unattributed_changes":true,"require_last_push_approval":false,"required_approving_review_count":1,"required_review_thread_resolution":true},"type":"pull_request"},` +
	`{"parameters":{"do_not_enforce_on_create":false,"required_status_checks":[{"context":"Sentinel 👁️"},{"context":"lint","integration_id":15368}],"strict_required_status_checks_policy":true},"type":"required_status_checks"},` +
	`{"parameters":{"code_scanning_tools":[{"alerts_threshold":"errors","security_alerts_threshold":"high_or_higher","tool":"CodeQL"},{"alerts_threshold":"all","security_alerts_threshold":"none","tool":"Sentinel 👁️"}]},"type":"code_scanning"}],` +
	`"target":"branch"}`

func TestRulesetBody(t *testing.T) {
	tests := []struct {
		name    string
		desired *model.RulesetSettings
		want    string
	}{
		{name: "complete", desired: desiredRuleset(), want: desiredRulesetBodyJSON},
		{
			name:    "empty section sends the frame",
			desired: &model.RulesetSettings{},
			want:    `{"bypass_actors":[],"conditions":{"ref_name":{"exclude":[],"include":[]}},"enforcement":"","name":"Tailor","rules":[],"target":"branch"}`,
		},
		{
			name: "disabled rules send no parameters",
			desired: &model.RulesetSettings{Enforcement: new("disabled"), Rules: &model.RulesetRules{
				Deletion:             new(false),
				PullRequest:          &model.RulesetPullRequest{Enabled: new(false), Parameters: &model.RulesetPullRequestParameters{RequiredApprovingReviewCount: new(2)}},
				RequiredStatusChecks: &model.RulesetStatusChecks{Enabled: new(false), Parameters: &model.RulesetStatusChecksParameters{StrictRequiredStatusChecksPolicy: new(true)}},
				CodeScanning: &model.RulesetCodeScanning{Enabled: new(false), Parameters: &model.RulesetCodeScanningParameters{
					CodeScanningTools: &[]model.RulesetCodeScanningTool{{Tool: "CodeQL", AlertsThreshold: "errors", SecurityAlertsThreshold: "high_or_higher"}},
				}},
			}},
			want: `{"bypass_actors":[],"conditions":{"ref_name":{"exclude":[],"include":[]}},"enforcement":"disabled","name":"Tailor","rules":[],"target":"branch"}`,
		},
		{
			name: "enabled rules without parameters send empty parameters",
			desired: &model.RulesetSettings{Rules: &model.RulesetRules{
				PullRequest:          &model.RulesetPullRequest{Enabled: new(true)},
				RequiredStatusChecks: &model.RulesetStatusChecks{Enabled: new(true)},
				CodeScanning:         &model.RulesetCodeScanning{Enabled: new(true)},
			}},
			want: `{"bypass_actors":[],"conditions":{"ref_name":{"exclude":[],"include":[]}},"enforcement":"","name":"Tailor",` +
				`"rules":[{"parameters":{},"type":"pull_request"},{"parameters":{"required_status_checks":[]},"type":"required_status_checks"},` +
				`{"parameters":{"code_scanning_tools":[]},"type":"code_scanning"}],"target":"branch"}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := json.Marshal(rulesetBody(tt.desired))
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.want {
				t.Errorf("body =\n%s\nwant:\n%s", got, tt.want)
			}
		})
	}
}

func TestRulesetRulesRoundTrip(t *testing.T) {
	desired := desiredRuleset()
	list := rulesToList(desired.Rules)
	data, err := json.Marshal(list)
	if err != nil {
		t.Fatal(err)
	}
	var parsed []rulesetRuleJSON
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatal(err)
	}
	if got := rulesFromList(parsed); !reflect.DeepEqual(got, desired.Rules) {
		t.Errorf("rules after round trip = %+v, want %+v", got, desired.Rules)
	}
}

func TestApplyRuleset(t *testing.T) {
	tests := []struct {
		name       string
		id         int64
		status     int
		wantWrite  string
		wantReason SetupSkipReason
		wantErr    string
	}{
		{name: "create", id: 0, status: http.StatusOK, wantWrite: "POST /repos/acme/widget/rulesets"},
		{name: "update", id: 42, status: http.StatusOK, wantWrite: "PUT /repos/acme/widget/rulesets/42"},
		{name: "create forbidden", id: 0, status: http.StatusForbidden, wantWrite: "POST /repos/acme/widget/rulesets", wantReason: SetupNotAvailable},
		{name: "update forbidden", id: 42, status: http.StatusForbidden, wantWrite: "PUT /repos/acme/widget/rulesets/42", wantReason: SetupNotAvailable},
		{name: "validation failed", id: 42, status: http.StatusUnprocessableEntity, wantWrite: "PUT /repos/acme/widget/rulesets/42", wantErr: "set ruleset: HTTP 422"},
		{name: "not found", id: 42, status: http.StatusNotFound, wantWrite: "PUT /repos/acme/widget/rulesets/42", wantErr: "set ruleset: HTTP 404"},
		{name: "server error", id: 0, status: http.StatusInternalServerError, wantWrite: "POST /repos/acme/widget/rulesets", wantErr: "set ruleset: HTTP 500"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stub := defaultRulesetStub()
			stub.WriteStatus = tt.status
			err := ApplyRuleset(testutil.NewTestClient(t, stub.Server(t)), "acme", "widget", tt.id, desiredRuleset())
			assertSetupOutcome(t, err, tt.wantReason, tt.wantErr, OpSetRuleset)
			if strings.Join(stub.Writes, ",") != tt.wantWrite {
				t.Errorf("writes = %v, want %q", stub.Writes, tt.wantWrite)
			}
			if got, _ := json.Marshal(stub.LastBody); string(got) != desiredRulesetBodyJSON {
				t.Errorf("write body =\n%s\nwant:\n%s", got, desiredRulesetBodyJSON)
			}
		})
	}
}

func TestApplyRulesetRateLimited(t *testing.T) {
	stub := defaultRulesetStub()
	stub.WriteStatus = http.StatusTooManyRequests
	err := ApplyRuleset(testutil.NewTestClient(t, stub.Server(t)), "acme", "widget", 42, desiredRuleset())
	if !isRateLimitError(err) {
		t.Fatalf("error = %v, want rate limited", err)
	}
}

func TestRulesetOperationText(t *testing.T) {
	for kind, want := range map[OperationKind]string{
		OpListRulesets:       "list rulesets",
		OpFetchRuleset:       "fetch ruleset",
		OpSetRuleset:         "set ruleset",
		OpResolveRulesetApp:  "resolve ruleset app",
		OpResolveRulesetTeam: "resolve ruleset team",
	} {
		if got := Op(kind).String(); got != want {
			t.Errorf("Op(%d).String() = %q, want %q", kind, got, want)
		}
	}
}

func TestResolveRulesetAppAndTeam(t *testing.T) {
	tests := []struct {
		name         string
		team         bool
		owner        string
		slug         string
		status       int
		headers      map[string]string
		body         string
		wantPath     string
		wantID       int
		wantErr      string
		wantHint     string
		wantRateKind OperationKind
	}{
		{
			name:     "app success",
			slug:     "dependabot",
			status:   http.StatusOK,
			body:     `{"id":29110,"slug":"dependabot"}`,
			wantPath: "/apps/dependabot",
			wantID:   29110,
		},
		{
			name:     "app escapes path segment",
			slug:     "my/app",
			status:   http.StatusOK,
			body:     `{"id":99}`,
			wantPath: "/apps/my%2Fapp",
			wantID:   99,
		},
		{
			name:     "app not found is hard error",
			slug:     "missing",
			status:   http.StatusNotFound,
			body:     `{"message":"Not Found"}`,
			wantPath: "/apps/missing",
			wantErr:  `resolve ruleset app "missing": HTTP 404`,
			wantHint: "use numeric actor_id with actor_type: Integration for private apps",
		},
		{
			name:     "app forbidden is hard error",
			slug:     "private-app",
			status:   http.StatusForbidden,
			body:     `{"message":"Forbidden"}`,
			wantPath: "/apps/private-app",
			wantErr:  `resolve ruleset app "private-app": HTTP 403`,
			wantHint: "use numeric actor_id with actor_type: Integration for private apps",
		},
		{
			name:     "app server error is hard error",
			slug:     "broken",
			status:   http.StatusInternalServerError,
			body:     `{"message":"boom"}`,
			wantPath: "/apps/broken",
			wantErr:  `resolve ruleset app "broken": HTTP 500`,
		},
		{
			name:     "app zero id rejected",
			slug:     "zero-app",
			status:   http.StatusOK,
			body:     `{"id":0}`,
			wantPath: "/apps/zero-app",
			wantErr:  `resolve ruleset app "zero-app": response returned invalid id 0`,
		},
		{
			name:         "app rate limited 429",
			slug:         "dependabot",
			status:       http.StatusTooManyRequests,
			body:         `{"message":"rate limit exceeded"}`,
			wantPath:     "/apps/dependabot",
			wantRateKind: OpResolveRulesetApp,
		},
		{
			name:     "team success",
			team:     true,
			owner:    "acme",
			slug:     "core-maintainers",
			status:   http.StatusOK,
			body:     `{"id":77,"slug":"core-maintainers"}`,
			wantPath: "/orgs/acme/teams/core-maintainers",
			wantID:   77,
		},
		{
			name:     "team escapes owner and slug",
			team:     true,
			owner:    "acme/org",
			slug:     "core?team",
			status:   http.StatusOK,
			body:     `{"id":88}`,
			wantPath: "/orgs/acme%2Forg/teams/core%3Fteam",
			wantID:   88,
		},
		{
			name:     "team not found is hard error",
			team:     true,
			owner:    "acme",
			slug:     "ghost",
			status:   http.StatusNotFound,
			body:     `{"message":"Not Found"}`,
			wantPath: "/orgs/acme/teams/ghost",
			wantErr:  `resolve ruleset team "ghost": HTTP 404`,
			wantHint: "teams require an organisation repository and read:org or organisation Members read permission, or use numeric actor_id with actor_type: Team",
		},
		{
			name:     "team forbidden is hard error",
			team:     true,
			owner:    "acme",
			slug:     "secret",
			status:   http.StatusForbidden,
			body:     `{"message":"Forbidden"}`,
			wantPath: "/orgs/acme/teams/secret",
			wantErr:  `resolve ruleset team "secret": HTTP 403`,
			wantHint: "teams require an organisation repository and read:org or organisation Members read permission, or use numeric actor_id with actor_type: Team",
		},
		{
			name:     "team negative id rejected",
			team:     true,
			owner:    "acme",
			slug:     "bad",
			status:   http.StatusOK,
			body:     `{"id":-4}`,
			wantPath: "/orgs/acme/teams/bad",
			wantErr:  `resolve ruleset team "bad": response returned invalid id -4`,
		},
		{
			name:         "team rate limited 403",
			team:         true,
			owner:        "acme",
			slug:         "core",
			status:       http.StatusForbidden,
			headers:      map[string]string{"X-RateLimit-Remaining": "0"},
			body:         `{"message":"API rate limit exceeded"}`,
			wantPath:     "/orgs/acme/teams/core",
			wantRateKind: OpResolveRulesetTeam,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var gotMethod, gotPath string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotMethod = r.Method
				gotPath = r.URL.EscapedPath()
				for k, v := range tt.headers {
					w.Header().Set(k, v)
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tt.status)
				fmt.Fprint(w, tt.body)
			}))
			t.Cleanup(server.Close)

			client := testutil.NewTestClient(t, server)
			var (
				id  int
				err error
			)
			if tt.team {
				id, err = ResolveRulesetTeam(client, tt.owner, tt.slug)
			} else {
				id, err = ResolveRulesetApp(client, tt.slug)
			}

			if gotMethod != http.MethodGet {
				t.Errorf("request method = %q, want %q", gotMethod, http.MethodGet)
			}
			if gotPath != tt.wantPath {
				t.Errorf("request path = %q, want %q", gotPath, tt.wantPath)
			}

			var (
				skipped *ErrSetupSkipped
				scope   *ErrInsufficientScope
				limited *ErrRateLimited
			)
			switch {
			case tt.wantRateKind != OpNone:
				if !errors.As(err, &limited) || limited.Operation.Kind != tt.wantRateKind {
					t.Fatalf("error = %v, want *ErrRateLimited with kind %v", err, tt.wantRateKind)
				}
			case tt.wantErr != "":
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error = %v, want error containing %q", err, tt.wantErr)
				}
				if tt.wantHint != "" && !strings.Contains(err.Error(), tt.wantHint) {
					t.Errorf("error = %q, want hint %q", err.Error(), tt.wantHint)
				}
				if tt.wantHint == "" && strings.Contains(err.Error(), "actor_id") {
					t.Errorf("error = %q, unexpected lookup hint", err.Error())
				}
				if tt.status >= http.StatusBadRequest {
					var httpErr *api.HTTPError
					if !errors.As(err, &httpErr) || httpErr.StatusCode != tt.status {
						t.Errorf("error = %v, want wrapped *api.HTTPError with status %d", err, tt.status)
					}
				}
				if errors.As(err, &skipped) || errors.As(err, &scope) || errors.As(err, &limited) {
					t.Fatalf("error = %T (%v), want hard error without skip, scope, or rate-limit type", err, err)
				}
			default:
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if id != tt.wantID {
					t.Errorf("id = %d, want %d", id, tt.wantID)
				}
			}
		})
	}
}
