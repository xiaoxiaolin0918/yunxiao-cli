package cmd

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/yunxiao-cli/yunxiao/internal/config"
	"github.com/yunxiao-cli/yunxiao/internal/output"
	"github.com/yunxiao-cli/yunxiao/internal/profile"
)

// Field ids from issue #422 (ZYPT-6817 处理中→待测试).
const (
	fidResponsible = "4086ed55f8852e203dcf3d0042"
	fidBugReason   = "51fdf5114acb39746e4ad08677"
	fidImpactScope = "6a32dfdc0288052b44f2b004b2"
	fidPlanDue     = "80"
	fidDeveloper   = "171ea64c4a9b51542c960a6d7c"
)

const bugTransitionFieldsFixture = `[
 {"id":"4086ed55f8852e203dcf3d0042","name":"缺陷责任人","format":"user","type":"CustomField"},
 {"id":"51fdf5114acb39746e4ad08677","name":"缺陷原因","format":"text","type":"CustomField"},
 {"id":"6a32dfdc0288052b44f2b004b2","name":"影响范围","format":"text","type":"CustomField"},
 {"id":"80","name":"计划完成时间","format":"date","type":"SystemCustomField"},
 {"id":"171ea64c4a9b51542c960a6d7c","name":"开发负责人","format":"multiList","type":"CustomField"}
]`

type bugTransitionFieldsServer struct {
	mu            sync.Mutex
	fields        string
	fieldsStatus  int
	fieldsGETs    int
	badFieldsGETs int // GET .../workitemTypes/{id}/fields without /projects/{space}
	other         []string
}

func newBugTransitionRequiredServer(t *testing.T, fields string, fieldsStatus int) *bugTransitionFieldsServer {
	t.Helper()
	s := &bugTransitionFieldsServer{fields: fields, fieldsStatus: fieldsStatus}
	if s.fields == "" {
		s.fields = bugTransitionFieldsFixture
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		p := r.URL.Path
		switch {
		case r.Method == http.MethodGet && strings.Contains(p, "/workitems/") && !strings.Contains(p, "/workitemTypes/"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":             "wi-6817",
				"serialNumber":   "ZYPT-6817",
				"spaceId":        "space-1",
				"categoryId":     "Bug",
				"workitemTypeId": "bug-type-1",
				"status":         map[string]any{"id": "st-proc", "displayName": "处理中"},
			})
		case r.Method == http.MethodGet && strings.Contains(p, "/projects/space-1/workitemTypes/bug-type-1/fields"):
			s.fieldsGETs++
			if s.fieldsStatus != 0 {
				w.WriteHeader(s.fieldsStatus)
				_, _ = w.Write([]byte(`{"errorCode":"NotFound","errorMessage":"no"}`))
				return
			}
			_, _ = w.Write([]byte(s.fields))
		case r.Method == http.MethodGet && strings.Contains(p, "/workitemTypes/") && strings.HasSuffix(p, "/fields"):
			// The path without /projects/{space} 404s on the platform (#422).
			s.badFieldsGETs++
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"errorCode":"NotFound"}`))
		default:
			s.other = append(s.other, r.Method+" "+p)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	t.Setenv(config.EnvAccessToken, "test-token-422-not-real")
	t.Setenv(config.EnvOrganizationID, "org-422")
	t.Setenv(config.EnvEdition, "central")
	t.Setenv(config.EnvAPIBaseURL, srv.URL)
	return s
}

func bugTransitionRequiredProfile(name string) *profile.Profile {
	return &profile.Profile{
		Name:           name,
		OrganizationID: "org-422",
		SpaceID:        "space-1",
		BugTypeID:      "bug-type-1",
		BugFields: map[string]string{
			"plan_due_date":      fidPlanDue,
			"developer":          fidDeveloper,
			"responsible_person": fidResponsible,
			"bug_reason":         fidBugReason,
			"bug_impact_scope":   fidImpactScope,
		},
		BugStatuses: map[string]string{
			"processing": "st-proc",
			"testing":    "st-test",
		},
		BugEdges: map[string][]string{
			"st-proc": {"st-test"},
			"st-test": {},
		},
		BugTransitionRequired: map[string][]string{
			"st-test": {fidResponsible, fidBugReason, fidImpactScope, fidPlanDue, fidDeveloper},
		},
	}
}

func runBugTransitionRequiredDryRun(t *testing.T, pf *profile.Profile) string {
	t.Helper()
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	writeTransitionTestProfile(t, xdg, pf)
	t.Setenv("YUNXIAO_PROFILE", pf.Name)

	stdout := withCmdJSONCapture(t)
	prevProfile, prevDry := globalProfile, globalDryRun
	globalProfile, globalDryRun = pf.Name, true
	t.Cleanup(func() { globalProfile, globalDryRun = prevProfile, prevDry })

	resetStringFlags(t, workitemBugTransitionCmd, "id", "to", "plan-due-date", "developer", "responsible-person", "bug-reason", "bug-impact-scope", "full", "brief", "direct")
	rootCmd.SetArgs([]string{"workitem", "+bug-transition", "--id", "ZYPT-6817", "--to", "testing", "--dry-run"})
	t.Cleanup(func() { rootCmd.SetArgs(nil) })
	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("execute: %v\n%s", err, stdout.String())
	}
	return stdout.String()
}

func bugTransitionDryRunRequest(t *testing.T, stdout string) map[string]any {
	t.Helper()
	var env output.Envelope
	if err := json.Unmarshal([]byte(stdout), &env); err != nil || !env.OK || !env.DryRun {
		t.Fatalf("env=%+v err=%v out=%s", env, err, stdout)
	}
	raw, _ := json.Marshal(env.Request)
	var req map[string]any
	if err := json.Unmarshal(raw, &req); err != nil {
		t.Fatalf("request JSON: %v / %s", err, raw)
	}
	return req
}

func TestBugTransitionDryRunRequiredFieldsEnriched(t *testing.T) {
	s := newBugTransitionRequiredServer(t, "", 0)
	stdout := runBugTransitionRequiredDryRun(t, bugTransitionRequiredProfile("p422a"))
	req := bugTransitionDryRunRequest(t, stdout)

	ids, _ := req["required_field_ids"].([]any)
	if len(ids) != 5 {
		t.Fatalf("required_field_ids=%v (want 5 raw ids for compatibility) out=%s", ids, stdout)
	}
	wantIDs := []string{fidResponsible, fidBugReason, fidImpactScope, fidPlanDue, fidDeveloper}
	for i, id := range wantIDs {
		if ids[i] != id {
			t.Fatalf("required_field_ids[%d]=%v want %s", i, ids[i], id)
		}
	}

	rawFields, _ := req["required_fields"].([]any)
	if len(rawFields) != 5 {
		t.Fatalf("required_fields=%v (want 5 objects) out=%s", req["required_fields"], stdout)
	}
	want := []struct {
		id, name, format, flag string
	}{
		{fidResponsible, "缺陷责任人", "user", "--responsible-person"},
		{fidBugReason, "缺陷原因", "text", "--bug-reason"},
		{fidImpactScope, "影响范围", "text", "--bug-impact-scope"},
		{fidPlanDue, "计划完成时间", "date", "--plan-due-date"},
		{fidDeveloper, "开发负责人", "multiList", "--developer"},
	}
	for i, w := range want {
		obj, _ := rawFields[i].(map[string]any)
		if obj == nil {
			t.Fatalf("required_fields[%d] is %T %v (want object with fieldId/name/format/flag)", i, rawFields[i], rawFields[i])
		}
		if obj["fieldId"] != w.id || obj["name"] != w.name || obj["format"] != w.format || obj["flag"] != w.flag {
			t.Fatalf("required_fields[%d]=%#v want fieldId=%s name=%s format=%s flag=%s", i, obj, w.id, w.name, w.format, w.flag)
		}
	}
	compat, _ := req["required_fields_compat"].(string)
	if !strings.Contains(compat, "required_field_ids") || !strings.Contains(compat, "breaking") {
		t.Fatalf("required_fields_compat=%q (want a breaking-change reminder to read required_field_ids)", compat)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fieldsGETs != 1 {
		t.Fatalf("fieldsGETs=%d want 1 (GET .../projects/{space}/workitemTypes/{type}/fields)", s.fieldsGETs)
	}
	if s.badFieldsGETs != 0 {
		t.Fatalf("CLI must not call /workitemTypes/{type}/fields without /projects/{{space}} (got %d)", s.badFieldsGETs)
	}
}

func TestBugTransitionDryRunRequiredFieldsWhenFieldsGETFails(t *testing.T) {
	s := newBugTransitionRequiredServer(t, "", http.StatusNotFound)
	stdout := runBugTransitionRequiredDryRun(t, bugTransitionRequiredProfile("p422b"))
	req := bugTransitionDryRunRequest(t, stdout)

	ids, _ := req["required_field_ids"].([]any)
	if len(ids) != 5 {
		t.Fatalf("required_field_ids=%v out=%s", ids, stdout)
	}
	rawFields, _ := req["required_fields"].([]any)
	if len(rawFields) != 5 {
		t.Fatalf("required_fields should still list objects when fields GET fails: %v", req["required_fields"])
	}
	first, _ := rawFields[0].(map[string]any)
	if first == nil || first["fieldId"] != fidResponsible || first["flag"] != "--responsible-person" {
		t.Fatalf("required_fields[0]=%#v want fieldId+flag even without names", first)
	}
	if _, hasName := first["name"]; hasName {
		t.Fatalf("name should be omitted when fields GET fails: %#v", first)
	}
	note, _ := req["required_fields_note"].(string)
	if !strings.Contains(note, "workitem fields") {
		t.Fatalf("required_fields_note should point at workitem fields on enrichment failure: %q", note)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fieldsGETs != 1 {
		t.Fatalf("fieldsGETs=%d want 1", s.fieldsGETs)
	}
	if s.badFieldsGETs != 0 {
		t.Fatalf("badFieldsGETs=%d", s.badFieldsGETs)
	}
}

func TestBugTransitionHelpDocumentsRequiredFieldObjects(t *testing.T) {
	for _, want := range []string{
		"required_fields",
		"required_field_ids",
		"fieldId",
		"--responsible-person",
		"#422",
		"yunxiao workitem fields",
		"intentional break",
		"required_fields_compat",
	} {
		if !strings.Contains(workitemBugTransitionCmd.Long, want) {
			t.Fatalf("help missing %q: %s", want, workitemBugTransitionCmd.Long)
		}
	}
}
