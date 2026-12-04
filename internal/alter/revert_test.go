package alter

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/wimpysworld/tailor/internal/config"
	"github.com/wimpysworld/tailor/internal/gh"
	"github.com/wimpysworld/tailor/internal/ghfake"
	"github.com/wimpysworld/tailor/internal/model"
	"github.com/wimpysworld/tailor/internal/output"
	"github.com/wimpysworld/tailor/internal/testutil"
)

type recordedRequest struct {
	Method string
	Path   string
	Body   string
}

func writeCustomSnapshot(t *testing.T, dir string, snap apiSnapshot) (string, []byte) {
	t.Helper()
	gitDir, project, err := apiSnapshotGitDirectory(dir)
	if err != nil {
		t.Fatalf("apiSnapshotGitDirectory: %v", err)
	}
	if snap.Version == 0 {
		snap.Version = apiSnapshotVersion
	}
	if snap.CapturedAt.IsZero() {
		snap.CapturedAt = time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)
	}
	if snap.Project == "" {
		snap.Project = project
	}
	if snap.Host == "" {
		snap.Host = gh.ResolveHost("")
	}
	if snap.Owner == "" {
		snap.Owner = "acme"
	}
	if snap.Name == "" {
		snap.Name = "widget"
	}
	recorder := &apiSnapshotRecorder{gitDir: gitDir, snapshot: snap}
	if err := recorder.save(); err != nil {
		t.Fatalf("saving test snapshot: %v", err)
	}
	path := filepath.Join(gitDir, "tailor", apiSnapshotDir, apiSnapshotFile)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading test snapshot: %v", err)
	}
	return path, data
}

func decodeJSONMap(t *testing.T, raw string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatalf("unmarshalling JSON %q: %v", raw, err)
	}
	return m
}

func fullDomainSnapshot() apiSnapshot {
	return apiSnapshot{
		Repository: &repositorySnapshot{
			Description:                       new("Old description"),
			HasWiki:                           new(false),
			Topics:                            new([]string{"legacy", "go"}),
			DefaultWorkflowPermissions:        new("write"),
			CanApprovePullRequestReviews:      new(true),
			PrivateVulnerabilityReportEnabled: new(false),
			VulnerabilityAlertsEnabled:        new(true),
		},
		ImmutableReleases: &immutableReleasesSnapshot{Enabled: new(false)},
		Actions: &actionsSnapshot{
			SHAPinningRequired: new(false),
			GitHubOwnedAllowed: new(false),
			PatternsAllowed:    new([]string{"old/action@*"}),
			ArtifactAndLogRetention: &actionsRetentionSnapshot{
				Days: new(30),
			},
			ForkPRContributorApproval: &actionsForkApprovalSnapshot{
				ApprovalPolicy: new("first_time_contributors"),
			},
		},
		CodeScanning: &codeScanningSnapshot{
			QuerySuite: new("default"),
			Languages:  new([]string{"python"}),
		},
		CodeQuality: &codeQualitySnapshot{
			State: new("not-configured"),
		},
		Ruleset: &rulesetSnapshot{
			Existed:     true,
			Enforcement: new("disabled"),
			BypassActors: new([]rulesetBypassActorSnap{
				{ActorID: new(5), ActorType: new("RepositoryRole"), BypassMode: new("always")},
			}),
			Conditions: &rulesetConditionsSnapshot{
				RefName: &rulesetRefNameSnapshot{
					Include: new([]string{"~DEFAULT_BRANCH"}),
					Exclude: new([]string{}),
				},
			},
			Rules: &rulesetRulesSnapshot{
				Creation:              new(false),
				Update:                new(false),
				Deletion:              new(true),
				RequiredLinearHistory: new(false),
				RequiredSignatures:    new(false),
				NonFastForward:        new(false),
				PullRequest: &rulesetPullRequestSnap{
					Enabled: new(true),
					Parameters: &rulesetPullRequestParamsSnap{
						RequiredApprovingReviewCount: new(2),
						AllowedMergeMethods:          new([]string{"squash"}),
					},
				},
				RequiredStatusChecks: &rulesetStatusChecksSnap{
					Enabled: new(true),
					Parameters: &rulesetStatusChecksParamsSnap{
						StrictRequiredStatusChecksPolicy: new(true),
						RequiredStatusChecks: new([]rulesetStatusCheckSnap{
							{Context: "ci/test", IntegrationID: new(15368)},
						}),
					},
				},
				CodeScanning: &rulesetCodeScanningSnap{
					Enabled: new(true),
					Parameters: &rulesetCodeScanningParamsSnap{
						CodeScanningTools: new([]rulesetCodeScanningToolSnap{
							{Tool: "CodeQL", AlertsThreshold: "errors", SecurityAlertsThreshold: "high_or_higher"},
						}),
					},
				},
			},
		},
		Labels: []labelSnapshot{
			{Name: "Bug", Created: false, Color: "d73a4a", Description: "Old bug"},
			{Name: "new-label", Created: true},
		},
		Variables: []variableSnapshot{
			{Name: "EXISTING_VAR", Created: false, Value: new("")},
			{Name: "NEW_VAR", Created: true},
		},
	}
}

func newFullDomainRevertServer(t *testing.T, requests *[]recordedRequest) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bodyBytes, _ := io.ReadAll(r.Body)
		*requests = append(*requests, recordedRequest{
			Method: r.Method,
			Path:   r.URL.Path,
			Body:   string(bodyBytes),
		})
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget":
			fmt.Fprint(w, `{
				"private": false,
				"description": "New description",
				"has_wiki": true,
				"topics": ["tailor"],
				"permissions": {"admin": true},
				"security_and_analysis": {
					"secret_scanning": {"status": "enabled"},
					"secret_scanning_push_protection": {"status": "enabled"}
				}
			}`)
		case r.Method == http.MethodPatch && r.URL.Path == "/repos/acme/widget":
			fmt.Fprint(w, `{}`)
		case r.Method == http.MethodPut && r.URL.Path == "/repos/acme/widget/topics":
			fmt.Fprint(w, `{"names":["legacy","go"]}`)
		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/actions/permissions/workflow":
			fmt.Fprint(w, `{"default_workflow_permissions":"read","can_approve_pull_request_reviews":false}`)
		case r.Method == http.MethodPut && r.URL.Path == "/repos/acme/widget/actions/permissions/workflow":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/private-vulnerability-reporting":
			fmt.Fprint(w, `{"enabled":true}`)
		case r.Method == http.MethodDelete && r.URL.Path == "/repos/acme/widget/private-vulnerability-reporting":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/vulnerability-alerts":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/automated-security-fixes":
			fmt.Fprint(w, `{"enabled":true}`)
		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/immutable-releases":
			fmt.Fprint(w, `{"enabled":true,"enforced_by_owner":false}`)
		case r.Method == http.MethodDelete && r.URL.Path == "/repos/acme/widget/immutable-releases":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/actions/permissions":
			fmt.Fprint(w, `{"enabled":true,"allowed_actions":"selected","sha_pinning_required":true}`)
		case r.Method == http.MethodPut && r.URL.Path == "/repos/acme/widget/actions/permissions":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/actions/permissions/selected-actions":
			fmt.Fprint(w, `{"github_owned_allowed":true,"verified_allowed":true,"patterns_allowed":["new/action@*"]}`)
		case r.Method == http.MethodPut && r.URL.Path == "/repos/acme/widget/actions/permissions/selected-actions":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/actions/permissions/artifact-and-log-retention":
			fmt.Fprint(w, `{"days":14,"maximum_allowed_days":90}`)
		case r.Method == http.MethodPut && r.URL.Path == "/repos/acme/widget/actions/permissions/artifact-and-log-retention":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/actions/permissions/fork-pr-contributor-approval":
			fmt.Fprint(w, `{"approval_policy":"all_external_contributors"}`)
		case r.Method == http.MethodPut && r.URL.Path == "/repos/acme/widget/actions/permissions/fork-pr-contributor-approval":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/code-scanning/default-setup":
			fmt.Fprint(w, `{"state":"configured","query_suite":"extended","threat_model":"remote","languages":["go"]}`)
		case r.Method == http.MethodPatch && r.URL.Path == "/repos/acme/widget/code-scanning/default-setup":
			w.WriteHeader(http.StatusAccepted)
			fmt.Fprint(w, `{}`)
		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/code-quality/setup":
			fmt.Fprint(w, `{"state":"configured","languages":["go"]}`)
		case r.Method == http.MethodPatch && r.URL.Path == "/repos/acme/widget/code-quality/setup":
			w.WriteHeader(http.StatusAccepted)
			fmt.Fprint(w, `{}`)
		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/rulesets":
			fmt.Fprint(w, `[{"id":42,"name":"Tailor","target":"branch","source_type":"Repository"}]`)
		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/rulesets/42":
			fmt.Fprint(w, `{
				"enforcement": "active",
				"bypass_actors": [],
				"conditions": {"ref_name": {"include": ["~DEFAULT_BRANCH"], "exclude": []}},
				"rules": [{"type": "deletion"}, {"type": "non_fast_forward"}]
			}`)
		case r.Method == http.MethodPut && r.URL.Path == "/repos/acme/widget/rulesets/42":
			fmt.Fprint(w, `{"id":42}`)
		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/labels":
			fmt.Fprint(w, `[
				{"name":"bug","color":"ff0000","description":"New bug"},
				{"name":"new-label","color":"123456","description":"Created"}
			]`)
		case r.Method == http.MethodPatch && r.URL.Path == "/repos/acme/widget/labels/bug":
			fmt.Fprint(w, `{"name":"Bug","color":"d73a4a","description":"Old bug"}`)
		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/actions/variables":
			fmt.Fprint(w, `{"total_count":2,"variables":[{"name":"EXISTING_VAR","value":"v2"},{"name":"NEW_VAR","value":"created"}]}`)
		case r.Method == http.MethodPatch && r.URL.Path == "/repos/acme/widget/actions/variables/EXISTING_VAR":
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected API request: %s %s (body=%s)", r.Method, r.URL.Path, string(bodyBytes))
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

// TestRevertReplayAcrossAllDomains verifies T3: live re-read and restoration across all 8 domains,
// preserving created labels/variables without deletion, normalising vulnerability_alerts_enabled true->true,
// preserving uncaptured selected-actions fields, and leaving latest.json untouched.
func TestRevertReplayAcrossAllDomains(t *testing.T) {
	dir, _, _ := snapshotTestRepo(t)
	ghfake.FakeRepo(t, "acme", "widget")

	snapPath, snapBefore := writeCustomSnapshot(t, dir, fullDomainSnapshot())

	var requests []recordedRequest
	server := newFullDomainRevertServer(t, &requests)

	var stderr bytes.Buffer
	report, err := Revert(dir, Apply, testutil.NewTestClient(t, server), &stderr, Options{})
	if err != nil {
		t.Fatalf("Revert() error: %v (stderr: %s)", err, stderr.String())
	}

	// Verify latest.json was neither modified nor deleted.
	snapAfter, err := os.ReadFile(snapPath)
	if err != nil {
		t.Fatalf("reading snapshot after revert: %v", err)
	}
	if !bytes.Equal(snapAfter, snapBefore) {
		t.Fatalf("latest.json was modified by revert")
	}

	// Verify vulnerability_alerts_enabled true->true was NOT reapplied.
	for _, req := range requests {
		if req.Method == http.MethodPut && req.Path == "/repos/acme/widget/vulnerability-alerts" {
			t.Fatalf("unexpected vulnerability-alerts reapply write during revert")
		}
		if req.Method == http.MethodDelete && (strings.Contains(req.Path, "/labels") || strings.Contains(req.Path, "/actions/variables") || strings.Contains(req.Path, "/rulesets")) {
			t.Fatalf("forbidden DELETE request during revert: %s %s", req.Method, req.Path)
		}
	}

	// Verify key payloads across domains.
	findReq := func(method, path string) recordedRequest {
		t.Helper()
		for _, req := range requests {
			if req.Method == method && req.Path == path {
				return req
			}
		}
		t.Fatalf("missing expected request %s %s; recorded: %+v", method, path, requests)
		return recordedRequest{}
	}

	repoPatch := decodeJSONMap(t, findReq(http.MethodPatch, "/repos/acme/widget").Body)
	if repoPatch["has_wiki"] != false || repoPatch["description"] != "Old description" {
		t.Fatalf("repo PATCH = %v, want has_wiki=false and Old description", repoPatch)
	}

	selectedPut := decodeJSONMap(t, findReq(http.MethodPut, "/repos/acme/widget/actions/permissions/selected-actions").Body)
	if selectedPut["github_owned_allowed"] != false || selectedPut["verified_allowed"] != true {
		t.Fatalf("selected-actions PUT = %v, want github_owned_allowed=false and preserved verified_allowed=true", selectedPut)
	}

	findReq(http.MethodDelete, "/repos/acme/widget/immutable-releases")
	findReq(http.MethodPut, "/repos/acme/widget/topics")
	findReq(http.MethodPut, "/repos/acme/widget/actions/permissions/workflow")
	findReq(http.MethodDelete, "/repos/acme/widget/private-vulnerability-reporting")
	findReq(http.MethodPut, "/repos/acme/widget/actions/permissions/artifact-and-log-retention")
	findReq(http.MethodPut, "/repos/acme/widget/actions/permissions/fork-pr-contributor-approval")
	findReq(http.MethodPatch, "/repos/acme/widget/code-scanning/default-setup")
	findReq(http.MethodPatch, "/repos/acme/widget/code-quality/setup")

	rulesetPut := decodeJSONMap(t, findReq(http.MethodPut, "/repos/acme/widget/rulesets/42").Body)
	if rulesetPut["enforcement"] != "disabled" {
		t.Fatalf("ruleset PUT enforcement = %v, want disabled", rulesetPut["enforcement"])
	}

	labelPatch := decodeJSONMap(t, findReq(http.MethodPatch, "/repos/acme/widget/labels/bug").Body)
	if labelPatch["new_name"] != "Bug" || labelPatch["color"] != "d73a4a" || labelPatch["description"] != "Old bug" {
		t.Fatalf("label PATCH = %v, want restored Bug label", labelPatch)
	}

	varPatch := decodeJSONMap(t, findReq(http.MethodPatch, "/repos/acme/widget/actions/variables/EXISTING_VAR").Body)
	if varPatch["value"] != "" {
		t.Fatalf("variable PATCH = %v, want empty value", varPatch)
	}

	// Verify immutable_releases warning in stderr and report notices.
	if !strings.Contains(stderr.String(), immutableReleasesDisableWarning) {
		t.Errorf("stderr = %q, want warning %q", stderr.String(), immutableReleasesDisableWarning)
	}
	foundNotice := false
	for _, notice := range report.Document.Notices {
		if notice.Level == "warning" && strings.Contains(notice.Text, immutableReleasesDisableWarning) {
			foundNotice = true
		}
	}
	if !foundNotice {
		t.Errorf("Document.Notices = %+v, want immutable_releases warning", report.Document.Notices)
	}

	// Verify preserved created label and variable in both plain and structured output.
	for _, want := range []string{
		"no change:                           repository.vulnerability_alerts_enabled (already true)",
		"preserved:                           label.new-label (created by alter; not deleted)",
		"preserved:                           variable.NEW_VAR (created by alter; not deleted)",
	} {
		if !strings.Contains(report.Plain, want) {
			t.Errorf("Plain output missing %q:\n%s", want, report.Plain)
		}
	}
	preservedLabels, preservedVars := 0, 0
	for _, item := range report.Document.Items {
		if item.Outcome == output.Preserved && item.Domain == "Labels" && item.Name == "new-label" {
			preservedLabels++
		}
		if item.Outcome == output.Preserved && item.Domain == "Variables" && item.Name == "NEW_VAR" {
			preservedVars++
		}
	}
	if preservedLabels != 1 || preservedVars != 1 {
		t.Fatalf("preserved counts labels=%d vars=%d, want 1 and 1", preservedLabels, preservedVars)
	}
}

// TestRevertSecurityPrerequisiteDisableOrdering verifies T3: disabling coupled security features
// respects prerequisite ordering so GitHub does not reject the disable writes.
func TestRevertSecurityPrerequisiteDisableOrdering(t *testing.T) {
	t.Run("disables automated_security_fixes before vulnerability_alerts", func(t *testing.T) {
		dir, _, _ := snapshotTestRepo(t)
		ghfake.FakeRepo(t, "acme", "widget")
		writeCustomSnapshot(t, dir, apiSnapshot{
			Repository: &repositorySnapshot{
				VulnerabilityAlertsEnabled:    new(false),
				AutomatedSecurityFixesEnabled: new(false),
			},
		})

		var deletes []string
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget":
				fmt.Fprint(w, `{"permissions":{"admin":true},"security_and_analysis":{}}`)
			case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/actions/permissions/workflow":
				fmt.Fprint(w, `{"default_workflow_permissions":"read","can_approve_pull_request_reviews":false}`)
			case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/private-vulnerability-reporting":
				fmt.Fprint(w, `{"enabled":true}`)
			case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/vulnerability-alerts":
				w.WriteHeader(http.StatusNoContent)
			case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/automated-security-fixes":
				fmt.Fprint(w, `{"enabled":true}`)
			case r.Method == http.MethodDelete && (r.URL.Path == "/repos/acme/widget/automated-security-fixes" || r.URL.Path == "/repos/acme/widget/vulnerability-alerts"):
				deletes = append(deletes, r.URL.Path)
				w.WriteHeader(http.StatusNoContent)
			default:
				t.Errorf("unexpected API request: %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		t.Cleanup(server.Close)

		if _, err := Revert(dir, Apply, testutil.NewTestClient(t, server), nil, Options{}); err != nil {
			t.Fatalf("Revert() error: %v", err)
		}
		want := []string{
			"/repos/acme/widget/automated-security-fixes",
			"/repos/acme/widget/vulnerability-alerts",
		}
		if !slices.Equal(deletes, want) {
			t.Fatalf("delete order = %v, want %v", deletes, want)
		}
	})

	t.Run("disables secret_scanning dependents before secret_scanning", func(t *testing.T) {
		dir, _, _ := snapshotTestRepo(t)
		ghfake.FakeRepo(t, "acme", "widget")
		writeCustomSnapshot(t, dir, apiSnapshot{
			Repository: &repositorySnapshot{
				SecretScanning:                    new("disabled"),
				SecretScanningPushProtection:      new("disabled"),
				SecretScanningNonProviderPatterns: new("disabled"),
			},
		})

		var patchBodies []string
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget":
				fmt.Fprint(w, `{
					"permissions":{"admin":true},
					"security_and_analysis":{
						"secret_scanning":{"status":"enabled"},
						"secret_scanning_push_protection":{"status":"enabled"},
						"secret_scanning_non_provider_patterns":{"status":"enabled"}
					}
				}`)
			case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/actions/permissions/workflow":
				fmt.Fprint(w, `{"default_workflow_permissions":"read","can_approve_pull_request_reviews":false}`)
			case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/private-vulnerability-reporting":
				fmt.Fprint(w, `{"enabled":true}`)
			case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/vulnerability-alerts":
				w.WriteHeader(http.StatusNoContent)
			case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/automated-security-fixes":
				fmt.Fprint(w, `{"enabled":true}`)
			case r.Method == http.MethodPatch && r.URL.Path == "/repos/acme/widget":
				bodyBytes, err := io.ReadAll(r.Body)
				if err != nil {
					t.Errorf("reading PATCH body: %v", err)
				}
				patchBodies = append(patchBodies, string(bodyBytes))
				fmt.Fprint(w, `{}`)
			default:
				t.Errorf("unexpected API request: %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		t.Cleanup(server.Close)

		if _, err := Revert(dir, Apply, testutil.NewTestClient(t, server), nil, Options{}); err != nil {
			t.Fatalf("Revert() error: %v", err)
		}
		if len(patchBodies) != 2 {
			t.Fatalf("PATCH count = %d, want 2: %v", len(patchBodies), patchBodies)
		}
		firstSA := decodeJSONMap(t, patchBodies[0])["security_and_analysis"].(map[string]any)
		if _, hasSecretScanning := firstSA["secret_scanning"]; hasSecretScanning {
			t.Fatalf("first PATCH disabled secret_scanning before its dependents: %v", firstSA)
		}
		if firstSA["secret_scanning_push_protection"] == nil || firstSA["secret_scanning_non_provider_patterns"] == nil {
			t.Fatalf("first PATCH missing secret_scanning dependents: %v", firstSA)
		}
		secondSA := decodeJSONMap(t, patchBodies[1])["security_and_analysis"].(map[string]any)
		if secondSA["secret_scanning"] == nil {
			t.Fatalf("second PATCH missing secret_scanning: %v", secondSA)
		}
	})

	t.Run("rejects disabling secret_scanning while unmanaged push protection is enabled", func(t *testing.T) {
		dir, _, _ := snapshotTestRepo(t)
		ghfake.FakeRepo(t, "acme", "widget")
		writeCustomSnapshot(t, dir, apiSnapshot{
			Repository: &repositorySnapshot{
				SecretScanning: new("disabled"),
			},
		})

		patchCount := 0
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget":
				fmt.Fprint(w, `{
					"permissions":{"admin":true},
					"security_and_analysis":{
						"secret_scanning":{"status":"enabled"},
						"secret_scanning_push_protection":{"status":"enabled"}
					}
				}`)
			case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/actions/permissions/workflow":
				fmt.Fprint(w, `{"default_workflow_permissions":"read","can_approve_pull_request_reviews":false}`)
			case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/private-vulnerability-reporting":
				fmt.Fprint(w, `{"enabled":true}`)
			case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/vulnerability-alerts":
				w.WriteHeader(http.StatusNoContent)
			case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/automated-security-fixes":
				fmt.Fprint(w, `{"enabled":true}`)
			case r.Method == http.MethodPatch && r.URL.Path == "/repos/acme/widget":
				patchCount++
				fmt.Fprint(w, `{}`)
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		t.Cleanup(server.Close)

		report, err := Revert(dir, Apply, testutil.NewTestClient(t, server), nil, Options{})
		if err == nil || !strings.Contains(err.Error(), "secret_scanning_push_protection") {
			t.Fatalf("err = %v, want unmanaged secret_scanning_push_protection error", err)
		}
		if patchCount != 0 {
			t.Fatalf("PATCH count = %d, want 0", patchCount)
		}
		for _, item := range report.Document.Items {
			if item.Outcome == output.Applied || item.Action == "set" {
				t.Fatalf("failed revert reported applied item %+v", item)
			}
		}
		if strings.Contains(report.Plain, "set:") {
			t.Fatalf("Plain output reported set on write failure:\n%s", report.Plain)
		}
	})
}

// TestRevertActionsTransitions verifies T3: fail-closed Actions policy transitions between
// selected, all, and local_only.
func TestRevertActionsTransitions(t *testing.T) {
	t.Run("selected to all", func(t *testing.T) {
		dir, _, _ := snapshotTestRepo(t)
		ghfake.FakeRepo(t, "acme", "widget")
		writeCustomSnapshot(t, dir, apiSnapshot{
			Actions: &actionsSnapshot{
				AllowedActions:     new("all"),
				SHAPinningRequired: new(false),
			},
		})

		var puts []recordedRequest
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/actions/permissions":
				fmt.Fprint(w, `{"enabled":true,"allowed_actions":"selected","sha_pinning_required":true}`)
			case r.Method == http.MethodPut && r.URL.Path == "/repos/acme/widget/actions/permissions":
				bodyBytes, _ := io.ReadAll(r.Body)
				puts = append(puts, recordedRequest{Method: r.Method, Path: r.URL.Path, Body: string(bodyBytes)})
				w.WriteHeader(http.StatusNoContent)
			default:
				t.Errorf("unexpected API request: %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		t.Cleanup(server.Close)

		if _, err := Revert(dir, Apply, testutil.NewTestClient(t, server), nil, Options{}); err != nil {
			t.Fatalf("Revert() error: %v", err)
		}
		if len(puts) != 1 {
			t.Fatalf("PUT count = %d, want 1: %+v", len(puts), puts)
		}
		body := decodeJSONMap(t, puts[0].Body)
		if body["allowed_actions"] != "all" || body["sha_pinning_required"] != false || body["enabled"] != true {
			t.Fatalf("PUT body = %v, want enabled=true allowed_actions=all sha_pinning_required=false", body)
		}
	})

	t.Run("all to selected fail-closed with SHA pinning relaxation", func(t *testing.T) {
		dir, _, _ := snapshotTestRepo(t)
		ghfake.FakeRepo(t, "acme", "widget")
		writeCustomSnapshot(t, dir, apiSnapshot{
			Actions: &actionsSnapshot{
				AllowedActions:     new("selected"),
				SHAPinningRequired: new(false),
				GitHubOwnedAllowed: new(true),
				VerifiedAllowed:    new(false),
				PatternsAllowed:    new([]string{"actions/*"}),
			},
		})

		var puts []recordedRequest
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/actions/permissions":
				fmt.Fprint(w, `{"enabled":true,"allowed_actions":"all","sha_pinning_required":true}`)
			case r.Method == http.MethodPut && (r.URL.Path == "/repos/acme/widget/actions/permissions" || r.URL.Path == "/repos/acme/widget/actions/permissions/selected-actions"):
				bodyBytes, _ := io.ReadAll(r.Body)
				puts = append(puts, recordedRequest{Method: r.Method, Path: r.URL.Path, Body: string(bodyBytes)})
				w.WriteHeader(http.StatusNoContent)
			default:
				t.Errorf("unexpected API request: %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		t.Cleanup(server.Close)

		if _, err := Revert(dir, Apply, testutil.NewTestClient(t, server), nil, Options{}); err != nil {
			t.Fatalf("Revert() error: %v", err)
		}
		if len(puts) != 3 {
			t.Fatalf("PUT count = %d, want 3 fail-closed steps: %+v", len(puts), puts)
		}
		first := decodeJSONMap(t, puts[0].Body)
		if puts[0].Path != "/repos/acme/widget/actions/permissions" || first["allowed_actions"] != "selected" || first["sha_pinning_required"] != true {
			t.Fatalf("step 1 = %+v, want core selected with sha_pinning_required=true", puts[0])
		}
		if puts[1].Path != "/repos/acme/widget/actions/permissions/selected-actions" {
			t.Fatalf("step 2 path = %q, want selected-actions", puts[1].Path)
		}
		third := decodeJSONMap(t, puts[2].Body)
		if puts[2].Path != "/repos/acme/widget/actions/permissions" || third["sha_pinning_required"] != false {
			t.Fatalf("step 3 = %+v, want core with sha_pinning_required=false", puts[2])
		}
	})

	t.Run("local_only to selected disables actions before writing selected policy", func(t *testing.T) {
		dir, _, _ := snapshotTestRepo(t)
		ghfake.FakeRepo(t, "acme", "widget")
		writeCustomSnapshot(t, dir, apiSnapshot{
			Actions: &actionsSnapshot{
				Enabled:            new(true),
				AllowedActions:     new("selected"),
				GitHubOwnedAllowed: new(true),
				VerifiedAllowed:    new(true),
				PatternsAllowed:    new([]string{}),
			},
		})

		var puts []recordedRequest
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/actions/permissions":
				fmt.Fprint(w, `{"enabled":true,"allowed_actions":"local_only","sha_pinning_required":true}`)
			case r.Method == http.MethodPut && (r.URL.Path == "/repos/acme/widget/actions/permissions" || r.URL.Path == "/repos/acme/widget/actions/permissions/selected-actions"):
				bodyBytes, _ := io.ReadAll(r.Body)
				puts = append(puts, recordedRequest{Method: r.Method, Path: r.URL.Path, Body: string(bodyBytes)})
				w.WriteHeader(http.StatusNoContent)
			default:
				t.Errorf("unexpected API request: %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		t.Cleanup(server.Close)

		if _, err := Revert(dir, Apply, testutil.NewTestClient(t, server), nil, Options{}); err != nil {
			t.Fatalf("Revert() error: %v", err)
		}
		if len(puts) != 3 {
			t.Fatalf("PUT count = %d, want 3 fail-closed steps: %+v", len(puts), puts)
		}
		first := decodeJSONMap(t, puts[0].Body)
		if first["enabled"] != false || first["allowed_actions"] != "selected" {
			t.Fatalf("step 1 = %v, want enabled=false allowed_actions=selected", first)
		}
		if puts[1].Path != "/repos/acme/widget/actions/permissions/selected-actions" {
			t.Fatalf("step 2 path = %q, want selected-actions", puts[1].Path)
		}
		third := decodeJSONMap(t, puts[2].Body)
		if third["enabled"] != true || third["allowed_actions"] != "selected" {
			t.Fatalf("step 3 = %v, want enabled=true allowed_actions=selected", third)
		}
	})
}

// TestRevertRulesetDisablesCreatedWithoutDelete verifies T3: a newly created Tailor ruleset
// is disabled via PUT instead of deleted, and absent or already-disabled rulesets make zero writes.
func TestRevertRulesetDisablesCreatedWithoutDelete(t *testing.T) {
	t.Run("disables active created ruleset via PUT", func(t *testing.T) {
		dir, _, _ := snapshotTestRepo(t)
		ghfake.FakeRepo(t, "acme", "widget")
		writeCustomSnapshot(t, dir, apiSnapshot{
			Ruleset: &rulesetSnapshot{Existed: false},
		})

		var requests []recordedRequest
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			bodyBytes, _ := io.ReadAll(r.Body)
			requests = append(requests, recordedRequest{Method: r.Method, Path: r.URL.Path, Body: string(bodyBytes)})
			w.Header().Set("Content-Type", "application/json")
			switch {
			case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/rulesets":
				fmt.Fprint(w, `[{"id":77,"name":"Tailor","target":"branch","source_type":"Repository"}]`)
			case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/rulesets/77":
				fmt.Fprint(w, `{
					"enforcement": "active",
					"bypass_actors": [],
					"conditions": {"ref_name": {"include": ["~DEFAULT_BRANCH"], "exclude": []}},
					"rules": [{"type": "deletion"}]
				}`)
			case r.Method == http.MethodPut && r.URL.Path == "/repos/acme/widget/rulesets/77":
				fmt.Fprint(w, `{"id":77}`)
			default:
				t.Errorf("unexpected API request: %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		t.Cleanup(server.Close)

		report, err := Revert(dir, Apply, testutil.NewTestClient(t, server), nil, Options{})
		if err != nil {
			t.Fatalf("Revert() error: %v", err)
		}
		putCount := 0
		for _, req := range requests {
			if req.Method == http.MethodDelete {
				t.Fatalf("forbidden DELETE request: %+v", req)
			}
			if req.Method == http.MethodPut && req.Path == "/repos/acme/widget/rulesets/77" {
				putCount++
				body := decodeJSONMap(t, req.Body)
				if body["enforcement"] != "disabled" {
					t.Fatalf("PUT enforcement = %v, want disabled", body["enforcement"])
				}
				rules, _ := body["rules"].([]any)
				if len(rules) != 1 {
					t.Fatalf("PUT rules = %v, want existing rules preserved", body["rules"])
				}
			}
		}
		if putCount != 1 {
			t.Fatalf("PUT count = %d, want 1", putCount)
		}
		if !strings.Contains(report.Plain, "set:                                 ruleset.enforcement = disabled") {
			t.Errorf("Plain output missing disabled ruleset line:\n%s", report.Plain)
		}
	})

	t.Run("absent created ruleset makes no writes", func(t *testing.T) {
		dir, _, _ := snapshotTestRepo(t)
		ghfake.FakeRepo(t, "acme", "widget")
		writeCustomSnapshot(t, dir, apiSnapshot{
			Ruleset: &rulesetSnapshot{Existed: false},
		})

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/rulesets" {
				fmt.Fprint(w, `[]`)
				return
			}
			t.Errorf("unexpected API request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}))
		t.Cleanup(server.Close)

		report, err := Revert(dir, Apply, testutil.NewTestClient(t, server), nil, Options{})
		if err != nil {
			t.Fatalf("Revert() error: %v", err)
		}
		if !strings.Contains(report.Plain, "no change:                           ruleset.enforcement (already absent)") {
			t.Errorf("Plain output = %q, want already absent", report.Plain)
		}
	})
}

// TestRevertDryRunZeroMutationsAndGuidance verifies T4: --dry-run re-reads live state,
// makes zero mutating HTTP calls, leaves latest.json intact, emits immutable_releases warning,
// and directs dry-run guidance to tailor revert.
func TestRevertDryRunZeroMutationsAndGuidance(t *testing.T) {
	dir, _, _ := snapshotTestRepo(t)
	ghfake.FakeRepo(t, "acme", "widget")

	snap := fullDomainSnapshot()
	snap.Ruleset = &rulesetSnapshot{Existed: false}
	snapPath, snapBefore := writeCustomSnapshot(t, dir, snap)

	var requests []recordedRequest
	server := newFullDomainRevertServer(t, &requests)

	var stderr bytes.Buffer
	report, err := Revert(dir, DryRun, testutil.NewTestClient(t, server), &stderr, Options{})
	if err != nil {
		t.Fatalf("Revert(DryRun) error: %v", err)
	}

	if len(requests) == 0 {
		t.Fatal("expected live GET requests under DryRun")
	}
	for _, req := range requests {
		if req.Method != http.MethodGet {
			t.Fatalf("mutating request sent under DryRun: %s %s", req.Method, req.Path)
		}
	}

	snapAfter, err := os.ReadFile(snapPath)
	if err != nil {
		t.Fatalf("reading snapshot after dry-run: %v", err)
	}
	if !bytes.Equal(snapAfter, snapBefore) {
		t.Fatal("latest.json was modified under DryRun")
	}

	if !strings.Contains(stderr.String(), immutableReleasesDisableWarning) {
		t.Errorf("stderr = %q, want warning %q", stderr.String(), immutableReleasesDisableWarning)
	}
	foundRevertGuidance := false
	for _, g := range report.Document.Guidance {
		if g.Kind == output.GuidanceFinal && strings.Contains(g.Text, "`tailor revert`") {
			foundRevertGuidance = true
		}
		if strings.Contains(g.Text, "tailor alter") || strings.Contains(g.Text, "tailor baste") {
			t.Errorf("dry-run guidance referenced alter/baste: %q", g.Text)
		}
	}
	if !foundRevertGuidance {
		t.Errorf("Document.Guidance = %+v, want final guidance referencing tailor revert", report.Document.Guidance)
	}
	if !strings.Contains(report.Plain, "would set:                           ruleset.enforcement = disabled") {
		t.Errorf("Plain output missing dry-run ruleset disable:\n%s", report.Plain)
	}
}

// TestRevertSkipsTransientAndPolicyResponses verifies T4: 409 in-progress async setups,
// 403/insufficient-scope endpoints, and owner-enforced immutable_releases skip cleanly
// without crashing, and dry-run attention guidance points to tailor revert --dry-run.
func TestRevertSkipsTransientAndPolicyResponses(t *testing.T) {
	dir, _, _ := snapshotTestRepo(t)
	ghfake.FakeRepo(t, "acme", "widget")
	writeCustomSnapshot(t, dir, apiSnapshot{
		ImmutableReleases: &immutableReleasesSnapshot{Enabled: new(false)},
		CodeScanning:      &codeScanningSnapshot{State: new("not-configured")},
		CodeQuality:       &codeQualitySnapshot{State: new("not-configured")},
		Ruleset:           &rulesetSnapshot{Existed: false},
		Variables:         []variableSnapshot{{Name: "EXISTING_VAR", Created: false, Value: new("old")}},
	})

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/immutable-releases":
			fmt.Fprint(w, `{"enabled":true,"enforced_by_owner":true}`)
		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/code-scanning/default-setup":
			fmt.Fprint(w, `{"state":"configured"}`)
		case r.Method == http.MethodPatch && r.URL.Path == "/repos/acme/widget/code-scanning/default-setup":
			w.WriteHeader(http.StatusConflict)
			fmt.Fprint(w, `{"message":"default setup already running"}`)
		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/code-quality/setup":
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprint(w, `{"message":"Resource not accessible"}`)
		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/rulesets":
			fmt.Fprint(w, `[{"id":77,"name":"Tailor","target":"branch","source_type":"Repository"}]`)
		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/rulesets/77":
			// Omitted bypass_actors triggers ErrInsufficientScope.
			fmt.Fprint(w, `{"enforcement":"active","conditions":{"ref_name":{"include":[],"exclude":[]}},"rules":[]}`)
		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/actions/variables":
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprint(w, `{"message":"Resource not accessible"}`)
		default:
			t.Errorf("unexpected API request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)

	var stderr bytes.Buffer
	applyReport, err := Revert(dir, Apply, testutil.NewTestClient(t, server), &stderr, Options{})
	if err != nil {
		t.Fatalf("Revert(Apply) error: %v", err)
	}
	// Owner-enforced immutable_releases is preserved and must not emit the disable warning.
	if strings.Contains(stderr.String(), immutableReleasesDisableWarning) {
		t.Errorf("stderr unexpectedly warned on owner-enforced immutable_releases: %q", stderr.String())
	}
	for _, want := range []string{
		"would skip (enforced by owner):",
		"would skip (setup in progress):",
		"would skip (not available):",
		"would skip (insufficient scope: token missing required scope): ruleset.enforcement",
		"would skip (insufficient scope: token missing required scope): fetch variables",
	} {
		if !strings.Contains(applyReport.Plain, want) {
			t.Errorf("Apply plain output missing %q:\n%s", want, applyReport.Plain)
		}
	}

	// Verify DryRun attention guidance references tailor revert --dry-run.
	dryReport, err := Revert(dir, DryRun, testutil.NewTestClient(t, server), nil, Options{})
	if err != nil {
		t.Fatalf("Revert(DryRun) error: %v", err)
	}
	foundAttentionGuidance := false
	for _, g := range dryReport.Document.Guidance {
		if g.Kind == output.GuidanceFinal && strings.Contains(g.Text, "`tailor revert --dry-run`") {
			foundAttentionGuidance = true
		}
	}
	if !foundAttentionGuidance {
		t.Errorf("DryRun Document.Guidance = %+v, want tailor revert --dry-run", dryReport.Document.Guidance)
	}
}

func TestRevertLabelWriteFailureOmitsAppliedResults(t *testing.T) {
	dir, _, _ := snapshotTestRepo(t)
	ghfake.FakeRepo(t, "acme", "widget")
	writeCustomSnapshot(t, dir, apiSnapshot{
		ImmutableReleases: &immutableReleasesSnapshot{Enabled: new(true)},
		Labels: []labelSnapshot{
			{Name: "Bug", Created: false, Color: "d73a4a", Description: "Old bug"},
		},
	})

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/immutable-releases":
			fmt.Fprint(w, `{"enabled":false,"enforced_by_owner":false}`)
		case r.Method == http.MethodPut && r.URL.Path == "/repos/acme/widget/immutable-releases":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/labels":
			fmt.Fprint(w, `[{"name":"bug","color":"ff0000","description":"New bug"}]`)
		case r.Method == http.MethodPatch && r.URL.Path == "/repos/acme/widget/labels/bug":
			w.WriteHeader(http.StatusInternalServerError)
			fmt.Fprint(w, `{"message":"internal error"}`)
		default:
			t.Errorf("unexpected API request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)

	report, err := Revert(dir, Apply, testutil.NewTestClient(t, server), nil, Options{})
	if err == nil {
		t.Fatal("Revert() error = nil, want label write failure")
	}
	foundPriorApplied := false
	for _, item := range report.Document.Items {
		if item.Provenance == "immutable_releases.enabled" && item.Outcome == output.Applied && item.Action == "set" {
			foundPriorApplied = true
			continue
		}
		if item.Domain == "Labels" || item.Action == "update" {
			t.Fatalf("failed label revert reported label item %+v", item)
		}
	}
	if !foundPriorApplied {
		t.Fatalf("partial report missing earlier applied item; items = %+v", report.Document.Items)
	}
	if !strings.Contains(report.Plain, "immutable_releases.enabled = true") {
		t.Fatalf("Plain output missing earlier applied setting:\n%s", report.Plain)
	}
	if strings.Contains(report.Plain, "updated:") {
		t.Fatalf("Plain output reported updated on label write failure:\n%s", report.Plain)
	}
}

func TestRevertSetupEmptyLanguages(t *testing.T) {
	t.Run("dry-run and apply restore captured empty languages", func(t *testing.T) {
		dir, _, _ := snapshotTestRepo(t)
		ghfake.FakeRepo(t, "acme", "widget")
		writeCustomSnapshot(t, dir, apiSnapshot{
			CodeScanning: &codeScanningSnapshot{Languages: new([]string{})},
			CodeQuality:  &codeQualitySnapshot{Languages: new([]string{})},
		})

		var requests []recordedRequest
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			bodyBytes, _ := io.ReadAll(r.Body)
			requests = append(requests, recordedRequest{Method: r.Method, Path: r.URL.Path, Body: string(bodyBytes)})
			w.Header().Set("Content-Type", "application/json")
			switch {
			case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/code-scanning/default-setup":
				fmt.Fprint(w, `{"state":"configured","languages":["python","go"]}`)
			case r.Method == http.MethodPatch && r.URL.Path == "/repos/acme/widget/code-scanning/default-setup":
				w.WriteHeader(http.StatusAccepted)
				fmt.Fprint(w, `{}`)
			case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/code-quality/setup":
				fmt.Fprint(w, `{"state":"configured","languages":["go"]}`)
			case r.Method == http.MethodPatch && r.URL.Path == "/repos/acme/widget/code-quality/setup":
				w.WriteHeader(http.StatusAccepted)
				fmt.Fprint(w, `{}`)
			default:
				t.Errorf("unexpected API request: %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		t.Cleanup(server.Close)

		dryReport, err := Revert(dir, DryRun, testutil.NewTestClient(t, server), nil, Options{})
		if err != nil {
			t.Fatalf("Revert(DryRun) error: %v", err)
		}
		for _, req := range requests {
			if req.Method != http.MethodGet {
				t.Fatalf("mutating request under DryRun: %+v", req)
			}
		}
		for _, want := range []string{
			"would set:                           code_scanning.languages = (none)",
			"would set:                           code_quality.languages = (none)",
		} {
			if !strings.Contains(dryReport.Plain, want) {
				t.Errorf("DryRun plain output missing %q:\n%s", want, dryReport.Plain)
			}
		}

		requests = nil
		applyReport, err := Revert(dir, Apply, testutil.NewTestClient(t, server), nil, Options{})
		if err != nil {
			t.Fatalf("Revert(Apply) error: %v", err)
		}
		patches := make(map[string]string)
		for _, req := range requests {
			if req.Method == http.MethodPatch {
				patches[req.Path] = req.Body
			}
		}
		for _, path := range []string{
			"/repos/acme/widget/code-scanning/default-setup",
			"/repos/acme/widget/code-quality/setup",
		} {
			got, ok := patches[path]
			if !ok {
				t.Fatalf("missing PATCH request for %s; recorded: %+v", path, requests)
			}
			if got != `{"languages":[]}` {
				t.Errorf("PATCH %s body = %s, want %s", path, got, `{"languages":[]}`)
			}
		}
		for _, want := range []string{
			"set:                                 code_scanning.languages = (none)",
			"set:                                 code_quality.languages = (none)",
		} {
			if !strings.Contains(applyReport.Plain, want) {
				t.Errorf("Apply plain output missing %q:\n%s", want, applyReport.Plain)
			}
		}
	})

	t.Run("already empty languages makes no writes", func(t *testing.T) {
		dir, _, _ := snapshotTestRepo(t)
		ghfake.FakeRepo(t, "acme", "widget")
		writeCustomSnapshot(t, dir, apiSnapshot{
			CodeScanning: &codeScanningSnapshot{Languages: new([]string{})},
			CodeQuality:  &codeQualitySnapshot{Languages: new([]string{})},
		})

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/code-scanning/default-setup":
				fmt.Fprint(w, `{"state":"configured","languages":[]}`)
			case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/code-quality/setup":
				fmt.Fprint(w, `{"state":"configured","languages":[]}`)
			default:
				t.Errorf("unexpected API request: %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		t.Cleanup(server.Close)

		report, err := Revert(dir, Apply, testutil.NewTestClient(t, server), nil, Options{})
		if err != nil {
			t.Fatalf("Revert(Apply) error: %v", err)
		}
		for _, want := range []string{
			"no change:                           code_scanning.languages (already (none))",
			"no change:                           code_quality.languages (already (none))",
		} {
			if !strings.Contains(report.Plain, want) {
				t.Errorf("Plain output missing %q:\n%s", want, report.Plain)
			}
		}
	})
}

func TestRevertSkipsEmptyRepoEnumSentinels(t *testing.T) {
	t.Run("alter omits empty enum sentinels from snapshot while keeping empty description and homepage", func(t *testing.T) {
		dir, _, _ := snapshotTestRepo(t)
		ghfake.FakeRepo(t, "acme", "widget")

		altered := false
		var revertRequests []recordedRequest
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			bodyBytes, _ := io.ReadAll(r.Body)
			if altered {
				revertRequests = append(revertRequests, recordedRequest{
					Method: r.Method,
					Path:   r.URL.Path,
					Body:   string(bodyBytes),
				})
			}
			w.Header().Set("Content-Type", "application/json")
			switch {
			case r.Method == http.MethodGet && r.URL.Path == "/user":
				fmt.Fprint(w, `{"login":"octocat"}`)
			case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget":
				if !altered {
					fmt.Fprint(w, `{
						"private": false,
						"description": "",
						"homepage": "",
						"permissions": {"admin": true},
						"security_and_analysis": {
							"secret_scanning": {"status": ""},
							"secret_scanning_push_protection": {"status": ""},
							"secret_scanning_non_provider_patterns": {"status": ""}
						}
					}`)
				} else {
					fmt.Fprint(w, `{
						"private": false,
						"description": "New description",
						"homepage": "https://new.example.com",
						"pull_request_creation_policy": "collaborators_only",
						"squash_merge_commit_title": "PR_TITLE",
						"squash_merge_commit_message": "PR_BODY",
						"merge_commit_title": "PR_TITLE",
						"merge_commit_message": "PR_BODY",
						"permissions": {"admin": true},
						"security_and_analysis": {
							"secret_scanning": {"status": "enabled"},
							"secret_scanning_push_protection": {"status": "enabled"},
							"secret_scanning_non_provider_patterns": {"status": "enabled"}
						}
					}`)
				}
			case r.Method == http.MethodPatch && r.URL.Path == "/repos/acme/widget":
				fmt.Fprint(w, `{}`)
			case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/actions/permissions/workflow":
				if !altered {
					fmt.Fprint(w, `{"default_workflow_permissions":"","can_approve_pull_request_reviews":false}`)
				} else {
					fmt.Fprint(w, `{"default_workflow_permissions":"read","can_approve_pull_request_reviews":false}`)
				}
			case r.Method == http.MethodPut && r.URL.Path == "/repos/acme/widget/actions/permissions/workflow":
				w.WriteHeader(http.StatusNoContent)
			case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/private-vulnerability-reporting":
				fmt.Fprint(w, `{"enabled":false}`)
			case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/vulnerability-alerts":
				w.WriteHeader(http.StatusNotFound)
			case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/automated-security-fixes":
				w.WriteHeader(http.StatusNotFound)
			default:
				t.Errorf("unexpected API request: %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		t.Cleanup(server.Close)
		client := testutil.NewTestClient(t, server)

		cfg := &config.Config{
			Repository: &model.RepositorySettings{
				Description:                       new("New description"),
				Homepage:                          new("https://new.example.com"),
				PullRequestCreationPolicy:         new("collaborators_only"),
				SquashMergeCommitTitle:            new("PR_TITLE"),
				SquashMergeCommitMessage:          new("PR_BODY"),
				MergeCommitTitle:                  new("PR_TITLE"),
				MergeCommitMessage:                new("PR_BODY"),
				DefaultWorkflowPermissions:        new("read"),
				SecretScanning:                    new("enabled"),
				SecretScanningPushProtection:      new("enabled"),
				SecretScanningNonProviderPatterns: new("enabled"),
			},
		}
		if _, err := Execute(cfg, dir, Apply, client, nil, Options{}); err != nil {
			t.Fatalf("Execute: %v", err)
		}

		snap, err := loadAPISnapshot(dir, "", "acme", "widget")
		if err != nil {
			t.Fatalf("loadAPISnapshot: %v", err)
		}
		if snap.Repository == nil {
			t.Fatal("Repository snapshot is nil")
		}
		if snap.Repository.Description == nil || *snap.Repository.Description != "" {
			t.Fatalf("Description = %v, want empty string", snap.Repository.Description)
		}
		if snap.Repository.Homepage == nil || *snap.Repository.Homepage != "" {
			t.Fatalf("Homepage = %v, want empty string", snap.Repository.Homepage)
		}
		for name, ptr := range map[string]*string{
			"pull_request_creation_policy":          snap.Repository.PullRequestCreationPolicy,
			"squash_merge_commit_title":             snap.Repository.SquashMergeCommitTitle,
			"squash_merge_commit_message":           snap.Repository.SquashMergeCommitMessage,
			"merge_commit_title":                    snap.Repository.MergeCommitTitle,
			"merge_commit_message":                  snap.Repository.MergeCommitMessage,
			"default_workflow_permissions":          snap.Repository.DefaultWorkflowPermissions,
			"secret_scanning":                       snap.Repository.SecretScanning,
			"secret_scanning_push_protection":       snap.Repository.SecretScanningPushProtection,
			"secret_scanning_non_provider_patterns": snap.Repository.SecretScanningNonProviderPatterns,
		} {
			if ptr != nil {
				t.Errorf("snapshot captured empty sentinel for %s: %q", name, *ptr)
			}
		}

		altered = true
		if _, err := Revert(dir, Apply, client, nil, Options{}); err != nil {
			t.Fatalf("Revert: %v", err)
		}

		var patchBodies []map[string]any
		for _, req := range revertRequests {
			if req.Method == http.MethodPut && req.Path == "/repos/acme/widget/actions/permissions/workflow" {
				t.Fatalf("unexpected workflow permissions PUT during revert: %s", req.Body)
			}
			if req.Method == http.MethodPatch && req.Path == "/repos/acme/widget" {
				patchBodies = append(patchBodies, decodeJSONMap(t, req.Body))
			}
		}
		if len(patchBodies) != 1 {
			t.Fatalf("repo PATCH count = %d, want 1: %+v", len(patchBodies), patchBodies)
		}
		if len(patchBodies[0]) != 2 || patchBodies[0]["description"] != "" || patchBodies[0]["homepage"] != "" {
			t.Fatalf("repo PATCH = %v, want only empty description and homepage", patchBodies[0])
		}
	})

	t.Run("revert ignores empty enum strings in existing snapshot while restoring empty description and homepage", func(t *testing.T) {
		dir, _, _ := snapshotTestRepo(t)
		ghfake.FakeRepo(t, "acme", "widget")
		writeCustomSnapshot(t, dir, apiSnapshot{
			Repository: &repositorySnapshot{
				Description:                       new(""),
				Homepage:                          new(""),
				PullRequestCreationPolicy:         new(""),
				SquashMergeCommitTitle:            new(""),
				SquashMergeCommitMessage:          new(""),
				MergeCommitTitle:                  new(""),
				MergeCommitMessage:                new(""),
				DefaultWorkflowPermissions:        new(""),
				SecretScanning:                    new(""),
				SecretScanningPushProtection:      new(""),
				SecretScanningNonProviderPatterns: new(""),
			},
		})

		var requests []recordedRequest
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			bodyBytes, _ := io.ReadAll(r.Body)
			requests = append(requests, recordedRequest{
				Method: r.Method,
				Path:   r.URL.Path,
				Body:   string(bodyBytes),
			})
			w.Header().Set("Content-Type", "application/json")
			switch {
			case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget":
				fmt.Fprint(w, `{
					"private": false,
					"description": "Current description",
					"homepage": "https://current.example.com",
					"pull_request_creation_policy": "collaborators_only",
					"squash_merge_commit_title": "PR_TITLE",
					"squash_merge_commit_message": "PR_BODY",
					"merge_commit_title": "PR_TITLE",
					"merge_commit_message": "PR_BODY",
					"permissions": {"admin": true},
					"security_and_analysis": {
						"secret_scanning": {"status": "enabled"},
						"secret_scanning_push_protection": {"status": "enabled"},
						"secret_scanning_non_provider_patterns": {"status": "enabled"}
					}
				}`)
			case r.Method == http.MethodPatch && r.URL.Path == "/repos/acme/widget":
				fmt.Fprint(w, `{}`)
			case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/actions/permissions/workflow":
				fmt.Fprint(w, `{"default_workflow_permissions":"read","can_approve_pull_request_reviews":false}`)
			case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/private-vulnerability-reporting":
				fmt.Fprint(w, `{"enabled":false}`)
			case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/vulnerability-alerts":
				w.WriteHeader(http.StatusNotFound)
			case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/widget/automated-security-fixes":
				w.WriteHeader(http.StatusNotFound)
			default:
				t.Errorf("unexpected API request: %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		t.Cleanup(server.Close)

		if _, err := Revert(dir, Apply, testutil.NewTestClient(t, server), nil, Options{}); err != nil {
			t.Fatalf("Revert: %v", err)
		}

		var patchBodies []map[string]any
		for _, req := range requests {
			if req.Method == http.MethodPatch && req.Path == "/repos/acme/widget" {
				patchBodies = append(patchBodies, decodeJSONMap(t, req.Body))
			}
		}
		if len(patchBodies) != 1 {
			t.Fatalf("repo PATCH count = %d, want 1: %+v", len(patchBodies), patchBodies)
		}
		if len(patchBodies[0]) != 2 || patchBodies[0]["description"] != "" || patchBodies[0]["homepage"] != "" {
			t.Fatalf("repo PATCH = %v, want only empty description and homepage", patchBodies[0])
		}
	})
}
