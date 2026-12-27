package cmd

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yunxiao-cli/yunxiao/internal/config"
	"github.com/yunxiao-cli/yunxiao/internal/output"
)

func reset445(t *testing.T) {
	t.Helper()
	resetStringFlags(t, testhubPlansCreateCmd, "name", "project-id", "sprint-id", "start", "end", "description", "scope")
	for _, n := range []string{"manager", "member", "version"} {
		sv := testhubPlansCreateCmd.Flags().Lookup(n).Value.(interface{ Replace([]string) error })
		_ = sv.Replace(nil)
		testhubPlansCreateCmd.Flags().Lookup(n).Changed = false
	}
	resetStringFlags(t, testhubPlansAddCasesCmd, "plan-id")
	{
		sv := testhubPlansAddCasesCmd.Flags().Lookup("case-id").Value.(interface{ Replace([]string) error })
		_ = sv.Replace(nil)
		testhubPlansAddCasesCmd.Flags().Lookup("case-id").Changed = false
	}
	rootCmd.SetArgs(nil)
	t.Cleanup(func() { rootCmd.SetArgs(nil) })
}

func env445(t *testing.T, srv *httptest.Server) {
	t.Helper()
	t.Setenv(config.EnvAccessToken, "test-token-445-not-real")
	t.Setenv(config.EnvOrganizationID, "org-445")
	t.Setenv(config.EnvEdition, "central")
	t.Setenv(config.EnvAPIBaseURL, srv.URL)
	t.Setenv("YUNXIAO_PROFILE", "")
	t.Setenv("YUNXIAO_ACCESS_TOKEN", "test-token-445-not-real")
}

func run445(t *testing.T, args ...string) (string, string, int) {
	t.Helper()
	stdout := withCmdJSONCapture(t)
	globalDryRun = false
	var stderr bytes.Buffer
	prevErr := output.Stderr
	output.Stderr = &stderr
	t.Cleanup(func() { output.Stderr = prevErr })
	prevExit := processExit
	code := 0
	processExit = func(c int) { code = c; panic(exitPanic{code: c}) }
	t.Cleanup(func() { processExit = prevExit })
	rootCmd.SetArgs(args)
	func() {
		defer func() {
			if r := recover(); r != nil {
				if _, ok := r.(exitPanic); !ok {
					panic(r)
				}
			}
		}()
		if err := rootCmd.Execute(); err != nil {
			if code == 0 {
				code = 1
			}
			stderr.WriteString(err.Error())
		}
	}()
	return stdout.String(), stderr.String(), code
}

func TestTesthubPlansCreateDryRun445(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits++; w.WriteHeader(500) }))
	t.Cleanup(srv.Close)
	env445(t, srv)
	reset445(t)
	out, errOut, code := run445(t, "testhub", "plans", "create",
		"--name", "回归计划", "--project-id", "proj-1",
		"--manager", "u1", "--manager", "u2,u1", "--member", "m1",
		"--start", "2026-12-24", "--end", "2026-12-31",
		"--description", "d", "--scope", "public", "--dry-run")
	if code != 0 {
		t.Fatalf("code=%d out=%s err=%s", code, out, errOut)
	}
	var env output.Envelope
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("json: %v %s", err, out)
	}
	if !env.OK || !env.DryRun || env.Risk != "write" {
		t.Fatalf("%+v", env)
	}
	raw, _ := json.Marshal(env.Request)
	var req map[string]any
	_ = json.Unmarshal(raw, &req)
	url, _ := req["url"].(string)
	if req["method"] != "POST" || !strings.HasSuffix(url, "/oapi/v1/testhub/organizations/org-445/testPlans") {
		t.Fatalf("req=%v", req)
	}
	body, _ := req["body"].(map[string]any)
	if _, leaked := body["testcaseIds"]; leaked {
		t.Fatalf("create must not send testcaseIds: %v", body)
	}
	if body["name"] != "回归计划" || body["projectIdentifier"] != "proj-1" || body["startDate"] != "2026-12-24" || body["endDate"] != "2026-12-31" || body["description"] != "d" || body["scope"] != "public" {
		t.Fatalf("body=%v", body)
	}
	mgr, _ := body["managerIdentifiers"].([]any)
	if len(mgr) != 2 || mgr[0] != "u1" || mgr[1] != "u2" {
		t.Fatalf("managers=%v", body["managerIdentifiers"])
	}
	mem, _ := body["memberIdentifiers"].([]any)
	if len(mem) != 1 || mem[0] != "m1" {
		t.Fatalf("members=%v", body["memberIdentifiers"])
	}
	if hits != 0 {
		t.Fatalf("dry-run hit API %d", hits)
	}
}

func TestTesthubPlansCreateValidation445(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits++; w.WriteHeader(500) }))
	t.Cleanup(srv.Close)
	env445(t, srv)
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"testhub", "plans", "create", "--manager", "u1", "--dry-run"}, "--name"},
		{[]string{"testhub", "plans", "create", "--name", "p", "--dry-run"}, "--manager"},
		{[]string{"testhub", "plans", "create", "--name", "p", "--manager", "u1", "--start", "2026/12/24", "--dry-run"}, "yyyy-MM-dd"},
		{[]string{"testhub", "plans", "create", "--name", "p", "--manager", "u1", "--scope", "team", "--dry-run"}, "--scope"},
		{[]string{"testhub", "plans", "create", "--name", "p", "--manager", "u1", "--sprint-id", "s1", "--dry-run"}, "--project-id"},
		{[]string{"testhub", "plans", "create", "--name", "p", "--manager", "u1", "--testcase-ids", "c1", "--dry-run"}, "testcase-ids"},
	}
	for _, tc := range cases {
		reset445(t)
		out, errOut, code := run445(t, tc.args...)
		if code == 0 || !strings.Contains(out+errOut, tc.want) {
			t.Fatalf("args=%v code=%d out=%s err=%s", tc.args, code, out, errOut)
		}
	}
	if hits != 0 {
		t.Fatalf("hits=%d", hits)
	}
}

func TestTesthubPlansCreateSuccessNote445(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("{\"id\":\"plan-new\"}"))
	}))
	t.Cleanup(srv.Close)
	env445(t, srv)
	reset445(t)
	out, errOut, code := run445(t, "testhub", "plans", "create", "--name", "p", "--manager", "u1")
	if code != 0 {
		t.Fatalf("code=%d out=%s err=%s", code, out, errOut)
	}
	if _, leaked := gotBody["testcaseIds"]; leaked {
		t.Fatalf("sent testcaseIds: %v", gotBody)
	}
	if !strings.Contains(out, "add-cases") || !strings.Contains(out, "plan-new") {
		t.Fatalf("expected add-cases note: %s", out)
	}
}

func TestTesthubPlansAddCasesDryRun445(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits++; w.WriteHeader(500) }))
	t.Cleanup(srv.Close)
	env445(t, srv)
	reset445(t)
	out, errOut, code := run445(t, "testhub", "plans", "add-cases", "--plan-id", "plan-7", "--case-id", "c1", "--case-id", "c2,c3", "--dry-run")
	if code != 0 {
		t.Fatalf("code=%d out=%s err=%s", code, out, errOut)
	}
	var env output.Envelope
	_ = json.Unmarshal([]byte(out), &env)
	raw, _ := json.Marshal(env.Request)
	var req map[string]any
	_ = json.Unmarshal(raw, &req)
	url, _ := req["url"].(string)
	if !strings.HasSuffix(url, "/testPlans/plan-7/testcases") || strings.Contains(url, "testCases") {
		t.Fatalf("url=%q", url)
	}
	body, _ := req["body"].(map[string]any)
	ids, _ := body["testcaseIds"].([]any)
	if len(ids) != 3 || ids[2] != "c3" {
		t.Fatalf("body=%v", body)
	}
	if hits != 0 {
		t.Fatalf("hits=%d", hits)
	}

	reset445(t)
	out, errOut, code = run445(t, "testhub", "plans", "add-cases", "--plan-id", "plan-7", "--dry-run")
	if code == 0 || !strings.Contains(out+errOut, "--case-id") {
		t.Fatalf("missing case-id: code=%d %s %s", code, out, errOut)
	}
}

func TestTesthubPlansAddCasesProgress445(t *testing.T) {
	var seen []string
	progressFail := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Method+" "+r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/testPlans/plan-7/testcases"):
			_, _ = w.Write([]byte("true"))
		case r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/plan-7/progressRate"):
			if progressFail {
				w.WriteHeader(500)
				_, _ = w.Write([]byte("{\"error\":\"boom\"}"))
				return
			}
			_, _ = w.Write([]byte("{\"failureCount\":1,\"paasCount\":2,\"postponeCount\":0,\"todoCount\":3}"))
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(srv.Close)
	env445(t, srv)
	reset445(t)
	out, errOut, code := run445(t, "testhub", "plans", "add-cases", "--plan-id", "plan-7", "--case-id", "c1")
	if code != 0 {
		t.Fatalf("code=%d out=%s err=%s seen=%v", code, out, errOut, seen)
	}
	var env output.Envelope
	_ = json.Unmarshal([]byte(out), &env)
	data, _ := env.Data.(map[string]any)
	if !env.OK || data["planCaseCount"] != float64(6) || data["requestedCount"] != float64(1) {
		t.Fatalf("data=%v out=%s", data, out)
	}
	if len(seen) != 2 || !strings.HasSuffix(seen[0], "/testPlans/plan-7/testcases") {
		t.Fatalf("seen=%v", seen)
	}

	progressFail = true
	reset445(t)
	out, errOut, code = run445(t, "testhub", "plans", "add-cases", "--plan-id", "plan-7", "--case-id", "c1")
	if code != 0 || !strings.Contains(out, "plans progress --plan-id plan-7") {
		t.Fatalf("progress failure should still succeed with hint: code=%d %s %s", code, out, errOut)
	}
}

func TestTesthubPlansAddCases403Hint445(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(403)
		_, _ = w.Write([]byte("{\"errorMessage\":\"forbidden\"}"))
	}))
	t.Cleanup(srv.Close)
	env445(t, srv)
	reset445(t)
	out, errOut, code := run445(t, "testhub", "plans", "add-cases", "--plan-id", "plan-7", "--case-id", "c1")
	msg := out + errOut
	if code == 0 || !strings.Contains(msg, "manager of this test plan") || !strings.Contains(msg, "plan_manager_required") {
		t.Fatalf("code=%d out=%s err=%s", code, out, errOut)
	}
	if !strings.Contains(msg, "\"code\":403") && !strings.Contains(msg, "403") {
		t.Fatalf("lost 403: %s", msg)
	}
}
