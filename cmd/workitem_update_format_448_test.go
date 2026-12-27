package cmd

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/yunxiao-cli/yunxiao/internal/config"
	"github.com/yunxiao-cli/yunxiao/internal/output"
)

type wiFmt448Server struct {
	mu     sync.Mutex
	gets   int
	puts   int
	putRaw []byte
}

// wiFmt448Setup starts a fake API. getStatus/getBody answer GET workitems/{id};
// PUT is recorded and answered with {}.
func wiFmt448Setup(t *testing.T, tag string, getStatus int, getBody string) (*bytes.Buffer, *bytes.Buffer, *wiFmt448Server) {
	t.Helper()
	st := &wiFmt448Server{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		st.mu.Lock()
		defer st.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodGet:
			st.gets++
			w.WriteHeader(getStatus)
			_, _ = w.Write([]byte(getBody))
		case http.MethodPut:
			st.puts++
			st.putRaw, _ = io.ReadAll(r.Body)
			_, _ = w.Write([]byte("{}"))
		default:
			w.WriteHeader(500)
		}
	}))
	t.Cleanup(srv.Close)
	t.Setenv(config.EnvAccessToken, "test-token-wi-fmt-"+tag+"-not-real")
	t.Setenv(config.EnvOrganizationID, "org-wi-fmt-"+tag)
	t.Setenv(config.EnvEdition, "central")
	t.Setenv(config.EnvAPIBaseURL, srv.URL)
	t.Setenv("YUNXIAO_PROFILE", "")
	stdout := withCmdJSONCapture(t)
	stderr := output.Stderr.(*bytes.Buffer)
	resetStringFlags(t, workitemUpdateCmd,
		"id", "subject", "status", "assigned-to", "priority", "description", "format-type",
		"labels", "sprint", "verifier", "participants", "trackers", "versions",
		"custom-fields", "cancel-reason",
	)
	prevYes := globalYes
	prevDry := globalDryRun
	globalDryRun = false
	globalYes = true
	t.Cleanup(func() { globalYes = prevYes; globalDryRun = prevDry; rootCmd.SetArgs(nil) })
	return stdout, stderr, st
}

func wiFmt448Execute() {
	prevExit := processExit
	processExit = func(c int) { panic(exitPanic{code: c}) }
	defer func() {
		processExit = prevExit
		if r := recover(); r != nil {
			if _, ok := r.(exitPanic); !ok {
				panic(r)
			}
		}
	}()
	_ = rootCmd.Execute()
}
func wiFmt448Envelope(t *testing.T, stdout *bytes.Buffer) map[string]any {
	t.Helper()
	var env map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("json: %v / %s", err, stdout.Bytes())
	}
	return env
}

func wiFmt448DryRunBody(t *testing.T, stdout *bytes.Buffer) (map[string]any, map[string]any) {
	t.Helper()
	env := wiFmt448Envelope(t, stdout)
	if env["ok"] != true || env["dry_run"] != true {
		t.Fatalf("env=%v", env)
	}
	req, _ := env["request"].(map[string]any)
	if req["method"] != "PUT" {
		t.Fatalf("method=%v", req["method"])
	}
	body, _ := req["body"].(map[string]any)
	if body == nil {
		t.Fatalf("body nil req=%v", req)
	}
	return body, req
}

func TestWorkitemUpdateDescriptionKeepsMarkdown448(t *testing.T) {
	stdout, _, st := wiFmt448Setup(t, "md", 200, `{"id":"wi-448","formatType":"MARKDOWN","description":"## old"}`)
	rootCmd.SetArgs([]string{"workitem", "update", "--id", "wi-448", "--description", `## new

| a | b |
|---|---|`, "--dry-run"})
	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("execute: %v\n%s", err, stdout.String())
	}
	body, _ := wiFmt448DryRunBody(t, stdout)
	if body["formatType"] != "MARKDOWN" {
		t.Fatalf("formatType=%v body=%v", body["formatType"], body)
	}
	if st.gets != 1 || st.puts != 0 {
		t.Fatalf("gets=%d puts=%d", st.gets, st.puts)
	}
}

func TestWorkitemUpdateDescriptionKeepsRichtext448(t *testing.T) {
	stdout, _, st := wiFmt448Setup(t, "rt", 200, `{"id":"wi-448","formatType":"RICHTEXT"}`)
	rootCmd.SetArgs([]string{"workitem", "update", "--id", "wi-448", "--description", "<p>x</p>", "--dry-run"})
	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("execute: %v\n%s", err, stdout.String())
	}
	body, _ := wiFmt448DryRunBody(t, stdout)
	if body["formatType"] != "RICHTEXT" || body["description"] != "<p>x</p>" {
		t.Fatalf("body=%v", body)
	}
	if st.gets != 1 || st.puts != 0 {
		t.Fatalf("gets=%d puts=%d", st.gets, st.puts)
	}
}

func TestWorkitemUpdateDescriptionExplicitFormatType448(t *testing.T) {
	for _, ft := range []string{"MARKDOWN", "richtext"} {
		stdout, _, st := wiFmt448Setup(t, "ex-"+ft, 500, "{}")
		rootCmd.SetArgs([]string{"workitem", "update", "--id", "wi-448", "--description", "## x", "--format-type", ft, "--dry-run"})
		if err := rootCmd.Execute(); err != nil {
			t.Fatalf("%s execute: %v\n%s", ft, err, stdout.String())
		}
		body, _ := wiFmt448DryRunBody(t, stdout)
		if body["formatType"] != strings.ToUpper(ft) {
			t.Fatalf("%s body=%v", ft, body)
		}
		if st.gets != 0 || st.puts != 0 {
			t.Fatalf("%s gets=%d puts=%d", ft, st.gets, st.puts)
		}
	}
}

func TestWorkitemUpdateInvalidFormatType448(t *testing.T) {
	stdout, stderr, st := wiFmt448Setup(t, "bad", 500, "{}")
	rootCmd.SetArgs([]string{"workitem", "update", "--id", "wi-448", "--description", "x", "--format-type", "HTML", "--dry-run"})
	wiFmt448Execute()
	// Errors are written as a JSON envelope on stderr.
	out := stderr.String()
	if !strings.Contains(out, "--format-type") || !strings.Contains(out, "MARKDOWN") || !strings.Contains(out, "RICHTEXT") || !strings.Contains(out, "HTML") {
		t.Fatalf("expected format error on stderr, got stderr=%s stdout=%s", stderr.String(), stdout.String())
	}
	if strings.Contains(stdout.String(), "dry_run") {
		t.Fatalf("invalid format must not preview: %s", stdout.String())
	}
	if strings.Contains(out, `"dry_run"`) {
		t.Fatalf("invalid format must not preview: %s", stdout.String())
	}
	if st.gets != 0 || st.puts != 0 {
		t.Fatalf("gets=%d puts=%d", st.gets, st.puts)
	}
}

func TestWorkitemUpdateFormatTypeOnlyResendsDescription448(t *testing.T) {
	stdout, _, st := wiFmt448Setup(t, "ftonly", 200, `{"id":"wi-448","formatType":"RICHTEXT","description":"## keep me"}`)
	rootCmd.SetArgs([]string{"workitem", "update", "--id", "wi-448", "--format-type", "MARKDOWN", "--dry-run"})
	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("execute: %v\n%s", err, stdout.String())
	}
	body, _ := wiFmt448DryRunBody(t, stdout)
	if body["formatType"] != "MARKDOWN" || body["description"] != "## keep me" {
		t.Fatalf("body=%v", body)
	}
	if st.gets != 1 || st.puts != 0 {
		t.Fatalf("gets=%d puts=%d", st.gets, st.puts)
	}
}

func TestWorkitemUpdateStatusDoesNotReadFormat448(t *testing.T) {
	stdout, _, st := wiFmt448Setup(t, "status", 500, "{}")
	rootCmd.SetArgs([]string{"workitem", "update", "--id", "wi-448", "--status", "100005", "--dry-run"})
	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("execute: %v\n%s", err, stdout.String())
	}
	body, _ := wiFmt448DryRunBody(t, stdout)
	if _, has := body["formatType"]; has {
		t.Fatalf("status update must not send formatType: %v", body)
	}
	if st.gets != 0 {
		t.Fatalf("gets=%d", st.gets)
	}
}

func TestWorkitemUpdateDescriptionGetFailureStops448(t *testing.T) {
	stdout, stderr, st := wiFmt448Setup(t, "getfail", 404, `{"errorMessage":"not found"}`)
	rootCmd.SetArgs([]string{"workitem", "update", "--id", "wi-448", "--description", "## x", "--dry-run"})
	wiFmt448Execute()
	// Errors are written as a JSON envelope on stderr.
	out := stderr.String()
	if !strings.Contains(out, `"ok":false`) || !strings.Contains(out, "已停止更新描述") || !strings.Contains(out, "formatType") || !strings.Contains(out, "--format-type") {
		t.Fatalf("expected stop message on stderr, got stderr=%s stdout=%s", stderr.String(), stdout.String())
	}
	if strings.Contains(stdout.String(), "dry_run") {
		t.Fatalf("GET failure must not preview: %s", stdout.String())
	}
	if st.gets == 0 || st.puts != 0 {
		t.Fatalf("gets=%d puts=%d", st.gets, st.puts)
	}
}

func TestWorkitemUpdateDescriptionMissingFormatWarns448(t *testing.T) {
	stdout, stderr, _ := wiFmt448Setup(t, "noft", 200, `{"id":"wi-448"}`)
	rootCmd.SetArgs([]string{"workitem", "update", "--id", "wi-448", "--description", `## 标题

| a |
|---|`, "--dry-run"})
	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("execute: %v\n%s", err, stdout.String())
	}
	// The soft-warn dry-run envelope nests the preview: request = {request: {method, body}, hint}.
	env := wiFmt448Envelope(t, stdout)
	if env["ok"] != true || env["dry_run"] != true {
		t.Fatalf("env=%v", env)
	}
	outer, _ := env["request"].(map[string]any)
	req, _ := outer["request"].(map[string]any)
	if req["method"] != "PUT" {
		t.Fatalf("method=%v env=%v", req["method"], env)
	}
	body, _ := req["body"].(map[string]any)
	if body == nil {
		t.Fatalf("body nil env=%v", env)
	}
	if _, has := body["formatType"]; has {
		t.Fatalf("unknown original format must not be guessed: %v", body)
	}
	hint, _ := outer["hint"].(string)
	if !strings.Contains(hint, "--format-type MARKDOWN") || !strings.Contains(stderr.String(), "warning:") {
		t.Fatalf("hint=%q stderr=%q req=%v", hint, stderr.String(), req)
	}
}

func TestWorkitemUpdateDescriptionMissingFormatPlainNoWarn448(t *testing.T) {
	stdout, stderr, _ := wiFmt448Setup(t, "plain", 200, `{"id":"wi-448"}`)
	rootCmd.SetArgs([]string{"workitem", "update", "--id", "wi-448", "--description", "普通说明文字", "--dry-run"})
	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("execute: %v\n%s", err, stdout.String())
	}
	if strings.Contains(stderr.String(), "warning:") {
		t.Fatalf("plain description should not warn: %q", stderr.String())
	}
}

func TestWorkitemUpdateDescriptionRealPutKeepsMarkdown448(t *testing.T) {
	stdout, _, st := wiFmt448Setup(t, "put", 200, `{"id":"wi-448","formatType":"MARKDOWN"}`)
	rootCmd.SetArgs([]string{"workitem", "update", "--id", "wi-448", "--description", "## new", "--yes"})
	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("execute: %v\n%s", err, stdout.String())
	}
	if st.gets != 1 || st.puts != 1 {
		t.Fatalf("gets=%d puts=%d out=%s", st.gets, st.puts, stdout.String())
	}
	var body map[string]any
	if err := json.Unmarshal(st.putRaw, &body); err != nil {
		t.Fatalf("put body: %v %s", err, st.putRaw)
	}
	if body["formatType"] != "MARKDOWN" || body["description"] != "## new" {
		t.Fatalf("put body=%v", body)
	}
}

func TestWorkitemUpdateCustomFieldsDescriptionKeepsFormat448(t *testing.T) {
	stdout, _, st := wiFmt448Setup(t, "cf", 200, `{"id":"wi-448","formatType":"MARKDOWN"}`)
	rootCmd.SetArgs([]string{"workitem", "update", "--id", "wi-448", "--custom-fields", `{"description":"## cf"}`, "--dry-run"})
	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("execute: %v\n%s", err, stdout.String())
	}
	body, _ := wiFmt448DryRunBody(t, stdout)
	if body["formatType"] != "MARKDOWN" {
		t.Fatalf("body=%v", body)
	}
	if st.gets != 1 {
		t.Fatalf("gets=%d", st.gets)
	}
}

func TestDescriptionLooksLikeMarkdown448(t *testing.T) {
	yes := []string{"## 标题", "| a | b |\n|---|---|", "see [x](https://e.com)", "**bold**", "```go\nx\n```", "- item"}
	no := []string{"", "普通说明文字", "a < b 且 c > d", "价格 3-5 元"}
	for _, s := range yes {
		if !descriptionLooksLikeMarkdown(s) {
			t.Errorf("want markdown: %q", s)
		}
	}
	for _, s := range no {
		if descriptionLooksLikeMarkdown(s) {
			t.Errorf("want plain: %q", s)
		}
	}
}
