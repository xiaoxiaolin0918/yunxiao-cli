package cmd

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/yunxiao-cli/yunxiao/internal/config"
	"github.com/yunxiao-cli/yunxiao/internal/output"
	"github.com/yunxiao-cli/yunxiao/internal/risk"
)

func setupFlowVGRelEnv(t *testing.T, srv *httptest.Server) {
	t.Helper()
	t.Setenv(config.EnvAccessToken, "test-token-pipe-fvg-rel-not-real")
	t.Setenv(config.EnvOrganizationID, "org-pipe-fvg-rel")
	t.Setenv(config.EnvEdition, "central")
	t.Setenv(config.EnvAPIBaseURL, srv.URL)
	t.Setenv("YUNXIAO_PROFILE", "")
}

func resetFlowVGBindFlags(t *testing.T) {
	t.Helper()
	resetStringFlags(t, pipelineFlowVGBindCmd, "pipeline-id", "id")
	resetStringFlags(t, pipelineFlowVGUnbindCmd, "pipeline-id", "id")
}

func TestParseCSVIds(t *testing.T) {
	ids, err := parseCSVIds(" 37325, 29044 ,29041")
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if strings.Join(ids, ",") != "37325,29044,29041" {
		t.Fatalf("ids=%v", ids)
	}
	if _, err := parseCSVIds("  ,  "); err == nil {
		t.Fatal("expected error for blank ids")
	}
}

func TestPipelineFlowVariableGroupsBindDryRun(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.WriteHeader(500)
	}))
	t.Cleanup(srv.Close)
	setupFlowVGRelEnv(t, srv)

	stdout := withCmdJSONCapture(t)
	globalYes = false
	globalDryRun = false
	resetFlowVGBindFlags(t)
	rootCmd.SetArgs([]string{
		"pipeline", "flow-variable-groups", "bind",
		"--pipeline-id", "5405107",
		"--id", "37325,29044",
		"--dry-run",
	})
	t.Cleanup(func() { rootCmd.SetArgs(nil) })

	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("execute: %v\n%s", err, stdout.String())
	}
	var env output.Envelope
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("json: %v / %s", err, stdout.Bytes())
	}
	if !env.OK || !env.DryRun {
		t.Fatalf("%+v", env)
	}
	if env.Risk != string(risk.HighRiskWrite) && env.Risk != "high-risk-write" {
		t.Fatalf("risk=%q", env.Risk)
	}
	raw, _ := json.Marshal(env.Request)
	var req map[string]any
	_ = json.Unmarshal(raw, &req)
	u, _ := req["url"].(string)
	if !strings.Contains(u, "/pipelines/5405107/pipelineObjRel/add") {
		t.Fatalf("url=%q", u)
	}
	if req["method"] != "POST" {
		t.Fatalf("method=%v", req["method"])
	}
	parsed, err := url.Parse(u)
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	q := parsed.Query()
	if q.Get("relObjectType") != "VARIABLE_GROUP" {
		t.Fatalf("relObjectType=%q", q.Get("relObjectType"))
	}
	if q.Get("relObjectIds") != "37325,29044" {
		t.Fatalf("relObjectIds=%q", q.Get("relObjectIds"))
	}
	if hits != 0 {
		t.Fatalf("hits=%d", hits)
	}
}

func TestPipelineFlowVariableGroupsUnbindDryRun(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.WriteHeader(500)
	}))
	t.Cleanup(srv.Close)
	setupFlowVGRelEnv(t, srv)

	stdout := withCmdJSONCapture(t)
	globalYes = false
	globalDryRun = false
	resetFlowVGBindFlags(t)
	rootCmd.SetArgs([]string{
		"pipeline", "flow-variable-groups", "unbind",
		"--pipeline-id", "5405107",
		"--id", "37325",
		"--dry-run",
	})
	t.Cleanup(func() { rootCmd.SetArgs(nil) })

	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("execute: %v\n%s", err, stdout.String())
	}
	var env output.Envelope
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("json: %v / %s", err, stdout.Bytes())
	}
	if !env.OK || !env.DryRun {
		t.Fatalf("%+v", env)
	}
	if env.Risk != string(risk.HighRiskWrite) && env.Risk != "high-risk-write" {
		t.Fatalf("risk=%q", env.Risk)
	}
	raw, _ := json.Marshal(env.Request)
	var req map[string]any
	_ = json.Unmarshal(raw, &req)
	u, _ := req["url"].(string)
	if !strings.Contains(u, "/pipelines/5405107/pipelineObjRel/VARIABLE_GROUP/remove/37325") {
		t.Fatalf("url=%q", u)
	}
	if req["method"] != "DELETE" {
		t.Fatalf("method=%v", req["method"])
	}
	if hits != 0 {
		t.Fatalf("hits=%d", hits)
	}
}

func TestPipelineFlowVariableGroupsUnbindRejectsMultipleIDs(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.WriteHeader(500)
	}))
	t.Cleanup(srv.Close)
	setupFlowVGRelEnv(t, srv)

	stdout := withCmdJSONCapture(t)
	errBuf, _ := output.Stderr.(*bytes.Buffer)
	globalYes = true
	globalDryRun = false
	resetFlowVGBindFlags(t)
	rootCmd.SetArgs([]string{
		"pipeline", "flow-variable-groups", "unbind",
		"--pipeline-id", "5405107",
		"--id", "37325,29044",
		"--yes",
	})
	t.Cleanup(func() { rootCmd.SetArgs(nil) })

	prevExit := processExit
	code := 0
	processExit = func(c int) { code = c; panic(exitPanic{code: c}) }
	t.Cleanup(func() { processExit = prevExit })
	func() {
		defer func() {
			if r := recover(); r != nil {
				if _, ok := r.(exitPanic); !ok {
					panic(r)
				}
			}
		}()
		if err := rootCmd.Execute(); err != nil {
			t.Fatalf("execute: %v\n%s", err, stdout.String())
		}
	}()
	if code != 1 {
		t.Fatalf("exit=%d stdout=%s stderr=%s", code, stdout.String(), stderrText(errBuf))
	}
	combined := stdout.String() + stderrText(errBuf)
	if !strings.Contains(combined, "one variable group") && !strings.Contains(combined, "single") {
		t.Fatalf("expected unbind single-id error, got %s", combined)
	}
	if hits != 0 {
		t.Fatalf("hits=%d", hits)
	}
}

func TestPipelineFlowVariableGroupsBindRequiresYes(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.WriteHeader(500)
	}))
	t.Cleanup(srv.Close)
	setupFlowVGRelEnv(t, srv)

	stdout := withCmdJSONCapture(t)
	errBuf, _ := output.Stderr.(*bytes.Buffer)
	globalYes = false
	globalDryRun = false
	resetFlowVGBindFlags(t)
	rootCmd.SetArgs([]string{
		"pipeline", "flow-variable-groups", "bind",
		"--pipeline-id", "5405107",
		"--id", "37325",
	})
	t.Cleanup(func() { rootCmd.SetArgs(nil) })

	prevExit := processExit
	code := 0
	processExit = func(c int) { code = c; panic(exitPanic{code: c}) }
	t.Cleanup(func() { processExit = prevExit })
	func() {
		defer func() {
			if r := recover(); r != nil {
				if _, ok := r.(exitPanic); !ok {
					panic(r)
				}
			}
		}()
		if err := rootCmd.Execute(); err != nil {
			t.Fatalf("execute: %v\n%s", err, stdout.String())
		}
	}()
	if code != 10 {
		t.Fatalf("exit=%d stdout=%s stderr=%s", code, stdout.String(), stderrText(errBuf))
	}
	if !strings.Contains(stdout.String(), "confirmation_required") && !strings.Contains(stderrText(errBuf), "confirmation_required") {
		t.Fatalf("expected confirmation_required, stdout=%s stderr=%s", stdout.String(), stderrText(errBuf))
	}
	if hits != 0 {
		t.Fatalf("hits=%d", hits)
	}
}

func TestPipelineFlowVariableGroupsBindThenGetRelatedPipelines(t *testing.T) {
	var posts, gets int
	var gotQuery url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/pipelines/5405107/pipelineObjRel/add"):
			posts++
			gotQuery = r.URL.Query()
			_, _ = io.WriteString(w, "true")
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/variableGroups/37325"):
			gets++
			_, _ = io.WriteString(w, `{"id":37325,"name":"zhiyi-test","relatedPipelines":[{"id":5405107,"name":"blade-system@test"}],"variables":[{"isEncrypted":true,"name":"NACOS_PASSWORD","value":"ciphertext-not-plain"}]}`)
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"errorCode":"NotFound"}`)
		}
	}))
	t.Cleanup(srv.Close)
	setupFlowVGRelEnv(t, srv)

	stdout := withCmdJSONCapture(t)
	globalYes = true
	globalDryRun = false
	resetFlowVGBindFlags(t)
	rootCmd.SetArgs([]string{
		"pipeline", "flow-variable-groups", "bind",
		"--pipeline-id", "5405107",
		"--id", "37325",
		"--yes",
	})
	t.Cleanup(func() { rootCmd.SetArgs(nil) })
	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("bind execute: %v\n%s", err, stdout.String())
	}
	if posts != 1 {
		t.Fatalf("posts=%d stdout=%s", posts, stdout.String())
	}
	if gotQuery.Get("relObjectType") != "VARIABLE_GROUP" || gotQuery.Get("relObjectIds") != "37325" {
		t.Fatalf("query=%v", gotQuery)
	}
	var bindEnv output.Envelope
	if err := json.Unmarshal(stdout.Bytes(), &bindEnv); err != nil {
		t.Fatalf("bind json: %v / %s", err, stdout.Bytes())
	}
	if !bindEnv.OK || bindEnv.DryRun {
		t.Fatalf("bind env %+v", bindEnv)
	}

	stdout2 := withCmdJSONCapture(t)
	globalYes = false
	globalDryRun = false
	resetStringFlags(t, pipelineFlowVGGetCmd, "id")
	rootCmd.SetArgs([]string{
		"pipeline", "flow-variable-groups", "get",
		"--id", "37325",
	})
	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("get execute: %v\n%s", err, stdout2.String())
	}
	if gets != 1 {
		t.Fatalf("gets=%d stdout=%s", gets, stdout2.String())
	}
	var getEnv output.Envelope
	if err := json.Unmarshal(stdout2.Bytes(), &getEnv); err != nil {
		t.Fatalf("get json: %v / %s", err, stdout2.Bytes())
	}
	raw, _ := json.Marshal(getEnv.Data)
	if !strings.Contains(string(raw), "5405107") {
		t.Fatalf("relatedPipelines missing target pipeline: %s", raw)
	}
}

func TestPipelineFlowVariableGroupsUnbindYes(t *testing.T) {
	var deletes int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodDelete && strings.Contains(r.URL.Path, "/pipelines/5405107/pipelineObjRel/VARIABLE_GROUP/remove/37325") {
			deletes++
			_, _ = io.WriteString(w, "true")
			return
		}
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"errorCode":"NotFound"}`)
	}))
	t.Cleanup(srv.Close)
	setupFlowVGRelEnv(t, srv)

	stdout := withCmdJSONCapture(t)
	globalYes = true
	globalDryRun = false
	resetFlowVGBindFlags(t)
	rootCmd.SetArgs([]string{
		"pipeline", "flow-variable-groups", "unbind",
		"--pipeline-id", "5405107",
		"--id", "37325",
		"--yes",
	})
	t.Cleanup(func() { rootCmd.SetArgs(nil) })
	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("execute: %v\n%s", err, stdout.String())
	}
	if deletes != 1 {
		t.Fatalf("deletes=%d stdout=%s", deletes, stdout.String())
	}
	var env output.Envelope
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("json: %v / %s", err, stdout.Bytes())
	}
	if !env.OK || env.DryRun {
		t.Fatalf("%+v", env)
	}
}
func stderrText(buf *bytes.Buffer) string {
	if buf == nil {
		return ""
	}
	return buf.String()
}
