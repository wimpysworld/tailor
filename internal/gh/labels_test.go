package gh

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/wimpysworld/tailor/internal/model"
)

func TestReadLabelsEmpty(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "[]")
	}))
	t.Cleanup(server.Close)

	client := newTestClient(t, server)
	labels, err := ReadLabels(client, "testowner", "testrepo")
	if err != nil {
		t.Fatalf("ReadLabels() error: %v", err)
	}
	if labels == nil {
		t.Fatal("ReadLabels() returned nil, want empty slice")
	}
	if len(labels) != 0 {
		t.Errorf("ReadLabels() length = %d, want 0", len(labels))
	}
}

func TestReadLabelsSinglePage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		labels := []labelResponse{
			{Name: "bug", Color: "d73a4a", Description: "Something is not working"},
			{Name: "enhancement", Color: "a2eeef", Description: "New feature or request"},
		}
		body, _ := json.Marshal(labels)
		fmt.Fprint(w, string(body))
	}))
	t.Cleanup(server.Close)

	client := newTestClient(t, server)
	labels, err := ReadLabels(client, "testowner", "testrepo")
	if err != nil {
		t.Fatalf("ReadLabels() error: %v", err)
	}
	if len(labels) != 2 {
		t.Fatalf("ReadLabels() length = %d, want 2", len(labels))
	}
	if labels[0].Name != "bug" || labels[0].Color != "d73a4a" || labels[0].Description != "Something is not working" {
		t.Errorf("labels[0] = %+v", labels[0])
	}
	if labels[1].Name != "enhancement" || labels[1].Color != "a2eeef" || labels[1].Description != "New feature or request" {
		t.Errorf("labels[1] = %+v", labels[1])
	}
}

func TestReadLabelsPaginated(t *testing.T) {
	page1 := []labelResponse{
		{Name: "label-000", Color: "aabbcc"},
		{Name: "label-001", Color: "aabbcc"},
	}
	page2 := []labelResponse{
		{Name: "label-002", Color: "aabbcc"},
		{Name: "label-003", Color: "aabbcc"},
		{Name: "label-004", Color: "aabbcc"},
	}

	page1JSON, _ := json.Marshal(page1)
	page2JSON, _ := json.Marshal(page2)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pageStr := r.URL.Query().Get("page")
		page, _ := strconv.Atoi(pageStr)
		switch page {
		case 1, 0:
			w.Header().Set("Link", `<https://api.github.com/repos/testowner/testrepo/labels?per_page=100&page=2>; rel="next"`)
			fmt.Fprint(w, string(page1JSON))
		case 2:
			fmt.Fprint(w, string(page2JSON))
		default:
			fmt.Fprint(w, "[]")
		}
	}))
	t.Cleanup(server.Close)

	client := newTestClient(t, server)
	labels, err := ReadLabels(client, "testowner", "testrepo")
	if err != nil {
		t.Fatalf("ReadLabels() error: %v", err)
	}
	want := []model.LabelEntry{
		{Name: "label-000", Color: "aabbcc"},
		{Name: "label-001", Color: "aabbcc"},
		{Name: "label-002", Color: "aabbcc"},
		{Name: "label-003", Color: "aabbcc"},
		{Name: "label-004", Color: "aabbcc"},
	}
	if !slices.Equal(labels, want) {
		t.Errorf("ReadLabels() = %+v, want %+v", labels, want)
	}
}

func TestReadLabelsAPIError(t *testing.T) {
	server := statusServer(t, http.StatusNotFound, `{"message": "Not Found"}`)

	client := newTestClient(t, server)
	_, err := ReadLabels(client, "testowner", "testrepo")
	if err == nil {
		t.Fatal("ReadLabels() expected error, got nil")
	}
}

func TestReadLabelsErrorClassification(t *testing.T) {
	tests := []struct {
		name            string
		status          int
		header          string
		headerVal       string
		body            string
		access, limited bool
	}{
		{name: "403 scope", status: http.StatusForbidden, body: `{"message":"Forbidden"}`, access: true},
		{name: "404 missing", status: http.StatusNotFound, body: `{"message":"Not Found"}`, access: true},
		{name: "429 rate limit", status: http.StatusTooManyRequests, body: `{"message":"Too Many Requests"}`, limited: true},
		{name: "403 primary rate limit", status: http.StatusForbidden, header: "X-RateLimit-Remaining", headerVal: "0", body: `{"message":"Forbidden"}`, limited: true},
		{name: "403 secondary rate limit", status: http.StatusForbidden, header: "Retry-After", headerVal: "60", body: `{"message":"Forbidden"}`, limited: true},
		{name: "403 rate limit message", status: http.StatusForbidden, body: `{"message":"API rate limit exceeded"}`, limited: true},
		{name: "500 server error", status: http.StatusInternalServerError, body: `{"message":"Internal Server Error"}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if tt.header != "" {
					w.Header().Set(tt.header, tt.headerVal)
				}
				w.WriteHeader(tt.status)
				fmt.Fprint(w, tt.body)
			}))
			t.Cleanup(server.Close)

			got, err := ReadLabels(newTestClient(t, server), "testowner", "testrepo")
			if err == nil || got != nil {
				t.Fatalf("ReadLabels() = %#v, %v; want nil slice and error", got, err)
			}
			if isAccessError(err) != tt.access {
				t.Errorf("isAccessError(%v) = %v, want %v", err, isAccessError(err), tt.access)
			}
			if isRateLimitError(err) != tt.limited {
				t.Errorf("isRateLimitError(%v) = %v, want %v", err, isRateLimitError(err), tt.limited)
			}
			if tt.access {
				var scopeErr *ErrInsufficientScope
				if !errors.As(err, &scopeErr) || scopeErr.Operation.Kind != OpFetchLabels || scopeErr.Operation.String() != "fetch labels" {
					t.Errorf("ErrInsufficientScope operation = %+v, want OpFetchLabels (%q)", scopeErr, "fetch labels")
				}
			}
			if tt.limited {
				var limitErr *ErrRateLimited
				if !errors.As(err, &limitErr) || limitErr.Operation.Kind != OpFetchLabels || limitErr.Operation.String() != "fetch labels" {
					t.Errorf("ErrRateLimited operation = %+v, want OpFetchLabels (%q)", limitErr, "fetch labels")
				}
			}
		})
	}
}

func TestApplyLabelsCreatesMissing(t *testing.T) {
	server, got := recordingServer(t)

	client := newTestClient(t, server)
	desired := []model.LabelEntry{
		{Name: "bug", Color: "d73a4a", Description: "Something is not working"},
	}

	_, err := ApplyLabels(client, "testowner", "testrepo", desired, nil)
	if err != nil {
		t.Fatalf("ApplyLabels() error: %v", err)
	}
	if got.Method != http.MethodPost {
		t.Errorf("method = %s, want POST", got.Method)
	}
	if got.Path != "/repos/testowner/testrepo/labels" {
		t.Errorf("path = %s, want /repos/testowner/testrepo/labels", got.Path)
	}
	if got.Body["name"] != "bug" {
		t.Errorf("body name = %q, want %q", got.Body["name"], "bug")
	}
	if got.Body["color"] != "d73a4a" {
		t.Errorf("body color = %q, want %q", got.Body["color"], "d73a4a")
	}
	if got.Body["description"] != "Something is not working" {
		t.Errorf("body description = %q, want %q", got.Body["description"], "Something is not working")
	}
}

func TestApplyLabelsPatchesChanged(t *testing.T) {
	server, got := recordingServer(t)

	client := newTestClient(t, server)
	desired := []model.LabelEntry{
		{Name: "bug", Color: "ff0000", Description: "Updated desc"},
	}
	current := []model.LabelEntry{
		{Name: "bug", Color: "d73a4a", Description: "Something is not working"},
	}

	_, err := ApplyLabels(client, "testowner", "testrepo", desired, current)
	if err != nil {
		t.Fatalf("ApplyLabels() error: %v", err)
	}
	if got.Method != http.MethodPatch {
		t.Errorf("method = %s, want PATCH", got.Method)
	}
	if got.Path != "/repos/testowner/testrepo/labels/bug" {
		t.Errorf("path = %s, want /repos/testowner/testrepo/labels/bug", got.Path)
	}
	if got.Body["color"] != "ff0000" {
		t.Errorf("body color = %q, want %q", got.Body["color"], "ff0000")
	}
	if got.Body["description"] != "Updated desc" {
		t.Errorf("body description = %q, want %q", got.Body["description"], "Updated desc")
	}
}

func TestApplyLabelsSkipsMatched(t *testing.T) {
	requestCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCount++
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)

	client := newTestClient(t, server)
	desired := []model.LabelEntry{
		{Name: "bug", Color: "d73a4a", Description: "Something is not working"},
	}
	current := []model.LabelEntry{
		{Name: "bug", Color: "d73a4a", Description: "Something is not working"},
	}

	_, err := ApplyLabels(client, "testowner", "testrepo", desired, current)
	if err != nil {
		t.Fatalf("ApplyLabels() error: %v", err)
	}
	if requestCount != 0 {
		t.Errorf("expected 0 API calls for matched labels, got %d", requestCount)
	}
}

func TestApplyLabelsCaseInsensitiveMatch(t *testing.T) {
	server, got := recordingServer(t)

	client := newTestClient(t, server)
	desired := []model.LabelEntry{
		{Name: "bug", Color: "ff0000", Description: "Updated"},
	}
	current := []model.LabelEntry{
		{Name: "Bug", Color: "d73a4a", Description: "Old desc"},
	}

	_, err := ApplyLabels(client, "testowner", "testrepo", desired, current)
	if err != nil {
		t.Fatalf("ApplyLabels() error: %v", err)
	}
	if got.Method != http.MethodPatch {
		t.Errorf("method = %s, want PATCH", got.Method)
	}
	// URL must use the current GitHub name, not the desired name.
	if got.Path != "/repos/testowner/testrepo/labels/Bug" {
		t.Errorf("path = %s, want /repos/testowner/testrepo/labels/Bug", got.Path)
	}
}

func TestApplyLabelsColorCaseInsensitive(t *testing.T) {
	requestCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCount++
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)

	client := newTestClient(t, server)
	desired := []model.LabelEntry{
		{Name: "bug", Color: "D73A4A", Description: "desc"},
	}
	current := []model.LabelEntry{
		{Name: "bug", Color: "d73a4a", Description: "desc"},
	}

	_, err := ApplyLabels(client, "testowner", "testrepo", desired, current)
	if err != nil {
		t.Fatalf("ApplyLabels() error: %v", err)
	}
	if requestCount != 0 {
		t.Errorf("expected 0 API calls for colour match (case differs), got %d", requestCount)
	}
}

func TestApplyLabelsNoDeleteExtraLabels(t *testing.T) {
	requestCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCount++
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)

	client := newTestClient(t, server)
	desired := []model.LabelEntry{}
	current := []model.LabelEntry{
		{Name: "bug", Color: "d73a4a", Description: "Something is not working"},
		{Name: "enhancement", Color: "a2eeef", Description: "New feature or request"},
	}

	_, err := ApplyLabels(client, "testowner", "testrepo", desired, current)
	if err != nil {
		t.Fatalf("ApplyLabels() error: %v", err)
	}
	if requestCount != 0 {
		t.Errorf("expected 0 API calls (no prune), got %d", requestCount)
	}
}

func TestApplyLabelsMixedOperations(t *testing.T) {
	type call struct {
		method string
		path   string
	}
	var calls []call

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, call{method: r.Method, path: r.URL.Path})
		w.WriteHeader(http.StatusCreated)
		fmt.Fprint(w, `{}`)
	}))
	t.Cleanup(server.Close)

	client := newTestClient(t, server)
	desired := []model.LabelEntry{
		{Name: "bug", Color: "d73a4a", Description: "Same"},
		{Name: "enhancement", Color: "ff0000", Description: "Changed colour"},
		{Name: "new-label", Color: "00ff00", Description: "Brand new"},
	}
	current := []model.LabelEntry{
		{Name: "bug", Color: "d73a4a", Description: "Same"},
		{Name: "enhancement", Color: "a2eeef", Description: "Changed colour"},
		{Name: "wontfix", Color: "ffffff", Description: "Will not fix"},
	}

	_, err := ApplyLabels(client, "testowner", "testrepo", desired, current)
	if err != nil {
		t.Fatalf("ApplyLabels() error: %v", err)
	}

	// bug: skip (no call), enhancement: PATCH, new-label: POST, wontfix: left alone
	if len(calls) != 2 {
		t.Fatalf("expected 2 API calls, got %d: %v", len(calls), calls)
	}
	if calls[0].method != http.MethodPatch || calls[0].path != "/repos/testowner/testrepo/labels/enhancement" {
		t.Errorf("call[0] = %s %s, want PATCH /repos/testowner/testrepo/labels/enhancement", calls[0].method, calls[0].path)
	}
	if calls[1].method != http.MethodPost || calls[1].path != "/repos/testowner/testrepo/labels" {
		t.Errorf("call[1] = %s %s, want POST /repos/testowner/testrepo/labels", calls[1].method, calls[1].path)
	}
}

func TestApplyLabelsCreateError(t *testing.T) {
	server := statusServer(t, http.StatusUnprocessableEntity, `{"message": "Validation Failed"}`)

	client := newTestClient(t, server)
	desired := []model.LabelEntry{
		{Name: "bug", Color: "d73a4a", Description: "desc"},
	}

	_, err := ApplyLabels(client, "testowner", "testrepo", desired, nil)
	if err == nil {
		t.Fatal("ApplyLabels() expected error from POST, got nil")
	}
}

func TestApplyLabelsPatchError(t *testing.T) {
	server := statusServer(t, http.StatusInternalServerError, `{"message": "Internal Server Error"}`)

	client := newTestClient(t, server)
	desired := []model.LabelEntry{
		{Name: "bug", Color: "ff0000", Description: "new"},
	}
	current := []model.LabelEntry{
		{Name: "bug", Color: "d73a4a", Description: "old"},
	}

	_, err := ApplyLabels(client, "testowner", "testrepo", desired, current)
	if err == nil {
		t.Fatal("ApplyLabels() expected error from PATCH, got nil")
	}
}

func TestHasNextPage(t *testing.T) {
	tests := []struct {
		link string
		want bool
	}{
		{`<https://api.github.com/repos/o/r/labels?page=2>; rel="next"`, true},
		{`<https://api.github.com/repos/o/r/labels?page=1>; rel="prev", <https://api.github.com/repos/o/r/labels?page=3>; rel="next"`, true},
		{`<https://api.github.com/repos/o/r/labels?page=1>; rel="prev"`, false},
		{"", false},
	}
	for _, tt := range tests {
		if got := hasNextPage(tt.link); got != tt.want {
			t.Errorf("hasNextPage(%q) = %v, want %v", tt.link, got, tt.want)
		}
	}
}

func TestApplyLabelsPatchesCasingChange(t *testing.T) {
	server, got := recordingServer(t)

	client := newTestClient(t, server)
	desired := []model.LabelEntry{
		{Name: "Bug", Color: "d73a4a", Description: "Something is not working"},
	}
	current := []model.LabelEntry{
		{Name: "bug", Color: "d73a4a", Description: "Something is not working"},
	}

	_, err := ApplyLabels(client, "testowner", "testrepo", desired, current)
	if err != nil {
		t.Fatalf("ApplyLabels() error: %v", err)
	}
	if got.Method != http.MethodPatch {
		t.Errorf("method = %s, want PATCH for casing-only change", got.Method)
	}
	if got.Path != "/repos/testowner/testrepo/labels/bug" {
		t.Errorf("path = %s, want /repos/testowner/testrepo/labels/bug", got.Path)
	}
	if got.Body["new_name"] != "Bug" {
		t.Errorf("body new_name = %q, want %q", got.Body["new_name"], "Bug")
	}
}

func TestUpdateLabelSendsNewName(t *testing.T) {
	server, got := recordingServer(t)

	client := newTestClient(t, server)
	desired := []model.LabelEntry{
		{Name: "Enhancement", Color: "a2eeef", Description: "New feature"},
	}
	current := []model.LabelEntry{
		{Name: "enhancement", Color: "a2eeef", Description: "Old desc"},
	}

	_, err := ApplyLabels(client, "testowner", "testrepo", desired, current)
	if err != nil {
		t.Fatalf("ApplyLabels() error: %v", err)
	}
	if got.Body["new_name"] != "Enhancement" {
		t.Errorf("body new_name = %q, want %q", got.Body["new_name"], "Enhancement")
	}
}

func TestApplyLabelsDescriptionOnlyChange(t *testing.T) {
	server, got := recordingServer(t)

	client := newTestClient(t, server)
	desired := []model.LabelEntry{
		{Name: "bug", Color: "d73a4a", Description: "Updated description"},
	}
	current := []model.LabelEntry{
		{Name: "bug", Color: "d73a4a", Description: "Old description"},
	}

	_, err := ApplyLabels(client, "testowner", "testrepo", desired, current)
	if err != nil {
		t.Fatalf("ApplyLabels() error: %v", err)
	}
	if got.Method != http.MethodPatch {
		t.Errorf("method = %s, want PATCH for description-only change", got.Method)
	}
}

func TestApplyLabelsCreate403SkipsAndContinues(t *testing.T) {
	// When a POST (create) returns 403, the label is skipped and the next
	// label is still processed.
	var calls []string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		// First POST (alpha) returns 403, second POST (beta) succeeds.
		if r.URL.Path == "/repos/testowner/testrepo/labels" && len(calls) == 1 {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprint(w, `{"message": "Resource not accessible by integration"}`)
			return
		}
		w.WriteHeader(http.StatusCreated)
		fmt.Fprint(w, `{}`)
	}))
	t.Cleanup(server.Close)

	client := newTestClient(t, server)
	desired := []model.LabelEntry{
		{Name: "alpha", Color: "aa0000", Description: "first"},
		{Name: "beta", Color: "bb0000", Description: "second"},
	}

	result, err := ApplyLabels(client, "testowner", "testrepo", desired, nil)
	if err != nil {
		t.Fatalf("ApplyLabels() returned hard error: %v", err)
	}
	if len(calls) != 2 {
		t.Fatalf("expected 2 API calls, got %d: %v", len(calls), calls)
	}
	if len(result.Skipped) != 1 {
		t.Fatalf("expected 1 skipped, got %d", len(result.Skipped))
	}
	if result.Skipped[0].Operation.String() != `create label "alpha"` {
		t.Errorf("skipped operation = %q, want %q", result.Skipped[0].Operation.String(), `create label "alpha"`)
	}
	if !isAccessError(result.Skipped[0].Err) {
		t.Errorf("skipped error is not an access error: %v", result.Skipped[0].Err)
	}
}

func TestApplyLabelsUpdate403SkipsAndContinues(t *testing.T) {
	// When a PATCH (update) returns 403, the label is skipped and the next
	// label is still processed.
	var calls []string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		// First PATCH (alpha) returns 403, second PATCH (beta) succeeds.
		if r.Method == http.MethodPatch && r.URL.Path == "/repos/testowner/testrepo/labels/alpha" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprint(w, `{"message": "Resource not accessible by integration"}`)
			return
		}
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, `{}`)
	}))
	t.Cleanup(server.Close)

	client := newTestClient(t, server)
	desired := []model.LabelEntry{
		{Name: "alpha", Color: "ff0000", Description: "changed"},
		{Name: "beta", Color: "00ff00", Description: "changed"},
	}
	current := []model.LabelEntry{
		{Name: "alpha", Color: "aa0000", Description: "old"},
		{Name: "beta", Color: "bb0000", Description: "old"},
	}

	result, err := ApplyLabels(client, "testowner", "testrepo", desired, current)
	if err != nil {
		t.Fatalf("ApplyLabels() returned hard error: %v", err)
	}
	if len(calls) != 2 {
		t.Fatalf("expected 2 API calls, got %d: %v", len(calls), calls)
	}
	if len(result.Skipped) != 1 {
		t.Fatalf("expected 1 skipped, got %d", len(result.Skipped))
	}
	if result.Skipped[0].Operation.String() != `update label "alpha"` {
		t.Errorf("skipped operation = %q, want %q", result.Skipped[0].Operation.String(), `update label "alpha"`)
	}
	if !isAccessError(result.Skipped[0].Err) {
		t.Errorf("skipped error is not an access error: %v", result.Skipped[0].Err)
	}
}

func TestApplyLabelsUpdate404Aborts(t *testing.T) {
	var calls []string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, `{"message": "Not Found"}`)
	}))
	t.Cleanup(server.Close)

	client := newTestClient(t, server)
	desired := []model.LabelEntry{
		{Name: "alpha", Color: "ff0000", Description: "changed"},
		{Name: "beta", Color: "00ff00", Description: "changed"},
	}
	current := []model.LabelEntry{
		{Name: "alpha", Color: "aa0000", Description: "old"},
		{Name: "beta", Color: "bb0000", Description: "old"},
	}

	result, err := ApplyLabels(client, "testowner", "testrepo", desired, current)
	if err == nil {
		t.Fatal("ApplyLabels() expected hard error from 404, got nil")
	}
	if result != nil {
		t.Errorf("ApplyLabels() result = %+v, want nil", result)
	}
	if isAccessError(err) {
		t.Errorf("ApplyLabels() returned an access error: %v", err)
	}
	if len(calls) != 1 {
		t.Fatalf("expected 1 API call, got %d: %v", len(calls), calls)
	}
	wantCall := "PATCH /repos/testowner/testrepo/labels/alpha"
	if calls[0] != wantCall {
		t.Errorf("call = %q, want %q", calls[0], wantCall)
	}
}

func TestApplyLabelsNon403ErrorStillAborts(t *testing.T) {
	// A non-access error on create must stop later label writes.
	server := statusServer(t, http.StatusInternalServerError, `{"message": "Internal Server Error"}`)

	client := newTestClient(t, server)
	desired := []model.LabelEntry{
		{Name: "alpha", Color: "aa0000", Description: "first"},
		{Name: "beta", Color: "bb0000", Description: "second"},
	}

	_, err := ApplyLabels(client, "testowner", "testrepo", desired, nil)
	if err == nil {
		t.Fatal("ApplyLabels() expected hard error from 500, got nil")
	}
}

func TestApplyLabelsRateLimitStopsLoop(t *testing.T) {
	// The second of three writes fails. Rate limits must stop the third request,
	// while a scope 403 must skip the failed label and continue.
	tests := []struct {
		name     string
		status   int
		headers  map[string]string
		message  string
		wantStop bool
	}{
		{
			name:     "403 with X-RateLimit-Remaining zero stops",
			status:   http.StatusForbidden,
			headers:  map[string]string{"X-RateLimit-Remaining": "0"},
			message:  "API rate limit exceeded",
			wantStop: true,
		},
		{
			name:     "403 with Retry-After stops",
			status:   http.StatusForbidden,
			headers:  map[string]string{"Retry-After": "60"},
			message:  "You have exceeded a secondary rate limit",
			wantStop: true,
		},
		{
			name:     "403 with rate limit message stops",
			status:   http.StatusForbidden,
			message:  "API rate limit exceeded for user",
			wantStop: true,
		},
		{
			name:     "429 stops",
			status:   http.StatusTooManyRequests,
			message:  "Too Many Requests",
			wantStop: true,
		},
		{
			name:     "scope 403 skips and continues",
			status:   http.StatusForbidden,
			message:  "Resource not accessible by integration",
			wantStop: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if calls == 2 {
					for k, v := range tt.headers {
						w.Header().Set(k, v)
					}
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(tt.status)
					fmt.Fprintf(w, `{"message": %q}`, tt.message)
					return
				}
				w.WriteHeader(http.StatusCreated)
				fmt.Fprint(w, `{}`)
			}))
			t.Cleanup(server.Close)

			client := newTestClient(t, server)
			desired := []model.LabelEntry{
				{Name: "alpha", Color: "aa0000", Description: "first"},
				{Name: "beta", Color: "bb0000", Description: "second"},
				{Name: "gamma", Color: "cc0000", Description: "third"},
			}

			result, err := ApplyLabels(client, "testowner", "testrepo", desired, nil)
			if !tt.wantStop {
				if err != nil {
					t.Fatalf("ApplyLabels() returned hard error: %v", err)
				}
				if calls != 3 {
					t.Fatalf("expected 3 API calls, got %d", calls)
				}
				if len(result.Skipped) != 1 {
					t.Fatalf("expected 1 skipped, got %d", len(result.Skipped))
				}
				return
			}
			if err == nil {
				t.Fatal("ApplyLabels() expected rate-limit error, got nil")
			}
			if calls != 2 {
				t.Fatalf("expected 2 API calls (loop stops), got %d", calls)
			}
			want := "rate limited while applying labels: 1 applied, 2 remaining"
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error = %q, want substring %q", err, want)
			}
			if !isRateLimitError(err) {
				t.Errorf("error does not unwrap to *ErrRateLimited: %v", err)
			}
		})
	}
}

func TestApplyLabelsRateLimitReportsRemainingChanges(t *testing.T) {
	desired := []model.LabelEntry{
		{Name: "unchanged-first", Color: "111111", Description: "same"},
		{Name: "create-first", Color: "222222", Description: "new"},
		{Name: "unchanged-middle", Color: "333333", Description: "same"},
		{Name: "update-middle", Color: "444444", Description: "new"},
		{Name: "create-final", Color: "555555", Description: "new"},
		{Name: "unchanged-final", Color: "666666", Description: "same"},
	}
	current := []model.LabelEntry{
		{Name: "unchanged-first", Color: "111111", Description: "same"},
		{Name: "unchanged-middle", Color: "333333", Description: "same"},
		{Name: "update-middle", Color: "000000", Description: "old"},
		{Name: "unchanged-final", Color: "666666", Description: "same"},
	}

	tests := []struct {
		name          string
		failAt        int
		wantApplied   int
		wantRemaining int
	}{
		{name: "first change", failAt: 1, wantApplied: 0, wantRemaining: 3},
		{name: "middle change", failAt: 2, wantApplied: 1, wantRemaining: 2},
		{name: "final change", failAt: 3, wantApplied: 2, wantRemaining: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				calls++
				if calls == tt.failAt {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusTooManyRequests)
					fmt.Fprint(w, `{"message": "Too Many Requests"}`)
					return
				}
				w.WriteHeader(http.StatusCreated)
				fmt.Fprint(w, `{}`)
			}))
			t.Cleanup(server.Close)

			client := newTestClient(t, server)
			_, err := ApplyLabels(client, "testowner", "testrepo", desired, current)
			if err == nil {
				t.Fatal("ApplyLabels() expected rate-limit error, got nil")
			}
			want := fmt.Sprintf("rate limited while applying labels: %d applied, %d remaining", tt.wantApplied, tt.wantRemaining)
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error = %q, want substring %q", err, want)
			}
			if calls != tt.failAt {
				t.Errorf("API calls = %d, want %d", calls, tt.failAt)
			}
		})
	}
}

func TestApplyLabelsMixed403AndSuccess(t *testing.T) {
	// A denied create must not prevent an update or cause an unchanged label to be written.
	var calls []string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		if r.Method == http.MethodPost {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprint(w, `{"message": "Resource not accessible by integration"}`)
			return
		}
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, `{}`)
	}))
	t.Cleanup(server.Close)

	client := newTestClient(t, server)
	desired := []model.LabelEntry{
		{Name: "new-label", Color: "00ff00", Description: "brand new"},
		{Name: "existing", Color: "ff0000", Description: "changed"},
		{Name: "unchanged", Color: "aabbcc", Description: "same"},
	}
	current := []model.LabelEntry{
		{Name: "existing", Color: "aabbcc", Description: "old"},
		{Name: "unchanged", Color: "aabbcc", Description: "same"},
	}

	result, err := ApplyLabels(client, "testowner", "testrepo", desired, current)
	if err != nil {
		t.Fatalf("ApplyLabels() returned hard error: %v", err)
	}
	// POST for new-label (403), PATCH for existing (success), no call for unchanged.
	if len(calls) != 2 {
		t.Fatalf("expected 2 API calls, got %d: %v", len(calls), calls)
	}
	if len(result.Skipped) != 1 {
		t.Fatalf("expected 1 skipped, got %d", len(result.Skipped))
	}
	if result.Skipped[0].Operation.String() != `create label "new-label"` {
		t.Errorf("skipped = %q, want %q", result.Skipped[0].Operation.String(), `create label "new-label"`)
	}
}
