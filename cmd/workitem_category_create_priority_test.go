package cmd

import (
	"strings"
	"testing"

	"github.com/yunxiao-cli/yunxiao/internal/profile"
)

// #419: +risk-create --priority 高 must resolve via the type field config
// (workitem_defaults only stores the default display, usually 中, so 高 used
// to pass through and hit a platform 400).

func TestRiskCreateResolvesPriorityDisplayValue(t *testing.T) {
	s := newCatCreateServer(t)
	pf := catBaseProfile("cat419a")
	// Defaults only document 中, matching the real zhiyi profile shape: 高 must
	// still resolve from the fields endpoint options, not this single display.
	pf.WorkitemDefaults = map[string]profile.WorkitemTypeDefaults{
		"type-risk": {Category: "Risk", Fields: map[string]profile.WorkitemDefaultField{
			"priority": {Value: "prio-medium", Display: "中", FieldName: "优先级"},
		}},
	}
	stdout, stderr, code := runCatCreate(t, true, "+risk-create", pf, "--priority", "高")
	if code != 0 {
		t.Fatalf("exit %d stdout=%s stderr=%s", code, stdout, stderr)
	}
	body := catDryRunBody(t, stdout)
	cf, _ := body["customFieldValues"].(map[string]any)
	if cf["priority"] != "prio-high" {
		t.Fatalf("priority=%v want prio-high (display 高 resolved via fields) body=%#v", cf["priority"], body)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fieldsGETs < 1 {
		t.Fatalf("fieldsGETs=%d want at least 1 so 高 can resolve to an option id", s.fieldsGETs)
	}
	if len(s.posts) != 0 {
		t.Fatalf("dry-run must not POST: %d", len(s.posts))
	}
}

func TestRiskCreateResolvesPriorityDisplayWithNoPrecheck(t *testing.T) {
	s := newCatCreateServer(t)
	stdout, stderr, code := runCatCreate(t, true, "+risk-create", catBaseProfile("cat419b"),
		"--priority", "高", "--no-precheck")
	if code != 0 {
		t.Fatalf("exit %d stdout=%s stderr=%s", code, stdout, stderr)
	}
	body := catDryRunBody(t, stdout)
	cf, _ := body["customFieldValues"].(map[string]any)
	if cf["priority"] != "prio-high" {
		t.Fatalf("priority=%v want prio-high even under --no-precheck body=%#v", cf["priority"], body)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fieldsGETs < 1 {
		t.Fatalf("fieldsGETs=%d: display values must still resolve when --no-precheck skips the required-field check", s.fieldsGETs)
	}
}

func TestRiskCreateRejectsUnknownPriorityDisplay(t *testing.T) {
	s := newCatCreateServer(t)
	stdout, stderr, code := runCatCreate(t, true, "+risk-create", catBaseProfile("cat419c"),
		"--priority", "没有这个优先级")
	if code != 1 {
		t.Fatalf("exit %d want 1 stdout=%s stderr=%s", code, stdout, stderr)
	}
	eb := catErrorBody(t, stderr)
	if eb.Subtype != "invalid_option_value" {
		t.Fatalf("subtype=%q want invalid_option_value error=%+v", eb.Subtype, eb)
	}
	if !strings.Contains(eb.Message, "没有这个优先级") && !strings.Contains(eb.Message, "unknown") {
		t.Fatalf("message should mention the bad value: %+v", eb)
	}
	hint := eb.Hint
	if !strings.Contains(hint, "workitem fields") || !strings.Contains(hint, "type-risk") {
		t.Fatalf("hint should point at workitem fields --type-id <risk>: %+v", eb)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.posts) != 0 {
		t.Fatalf("must not POST when display value cannot be resolved: %d", len(s.posts))
	}
}

func TestRiskCreatePriorityRawOptionIDPassthrough(t *testing.T) {
	s := newCatCreateServer(t)
	stdout, stderr, code := runCatCreate(t, true, "+risk-create", catBaseProfile("cat419d"),
		"--priority", "prio-high")
	if code != 0 {
		t.Fatalf("exit %d stdout=%s stderr=%s", code, stdout, stderr)
	}
	body := catDryRunBody(t, stdout)
	cf, _ := body["customFieldValues"].(map[string]any)
	if cf["priority"] != "prio-high" {
		t.Fatalf("raw option id must pass through: %#v", cf)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.posts) != 0 {
		t.Fatalf("dry-run must not POST: %d", len(s.posts))
	}
}

func TestRiskCreatePriorityDisplayWhenFieldsGETFails(t *testing.T) {
	s := newCatCreateServer(t)
	s.fieldsStatus = 404
	stdout, stderr, code := runCatCreate(t, true, "+risk-create", catBaseProfile("cat419e"),
		"--priority", "高", "--no-precheck")
	if code != 1 {
		t.Fatalf("exit %d want 1 (do not send 高 to the API) stdout=%s stderr=%s", code, stdout, stderr)
	}
	eb := catErrorBody(t, stderr)
	if eb.Subtype != "invalid_option_value" {
		t.Fatalf("subtype=%q want invalid_option_value error=%+v", eb.Subtype, eb)
	}
	if !strings.Contains(eb.Hint, "workitem fields") {
		t.Fatalf("hint should tell the user to query workitem fields: %+v", eb)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.posts) != 0 {
		t.Fatalf("must not POST: %d", len(s.posts))
	}
}

func TestRiskCreateHelpDocumentsPriorityFieldConfigResolve(t *testing.T) {
	for _, want := range []string{
		"显示值",
		"workitem fields",
		"#419",
		"option id",
	} {
		if !strings.Contains(workitemRiskCreateCmd.Long, want) {
			t.Fatalf("help missing %q: %s", want, workitemRiskCreateCmd.Long)
		}
	}
}
