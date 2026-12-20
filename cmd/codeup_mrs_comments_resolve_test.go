package cmd

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/yunxiao-cli/yunxiao/internal/output"
)

func TestMrsCommentsResolveRegisteredAndHelp(t *testing.T) {
	foundR, foundO := false, false
	for _, c := range codeupMrsCommentsCmd.Commands() {
		switch c.Name() {
		case "resolve":
			foundR = true
		case "reopen":
			foundO = true
		}
	}
	if !foundR || !foundO {
		t.Fatalf("resolve/reopen not registered: resolve=%v reopen=%v", foundR, foundO)
	}
	h := codeupMrsCommentsResolveCmd.Long
	if !strings.Contains(h, "UpdateChangeRequestComment") || !strings.Contains(h, "resolved") {
		t.Fatalf("resolve Long missing OpenAPI hint: %s", h)
	}
}

// #433: dry-run now performs the read-only comments/list POST to fetch the
// original content (never the PUT) and previews the full PUT body.
func TestMrsCommentsResolveDryRunBody(t *testing.T) {
	s := newMRResolveServer(t)

	stdout := withCmdJSONCapture(t)
	resetStringFlags(t, codeupMrsCommentsResolveCmd, "repo", "local-id", "comment-biz-id")
	rootCmd.SetArgs([]string{
		"codeup", "mrs", "comments", "resolve",
		"--repo", "4951320",
		"--local-id", "125",
		"--comment-biz-id", "root-1",
		"--dry-run",
	})
	t.Cleanup(func() { rootCmd.SetArgs(nil) })

	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("execute: %v\nstdout=%s", err, stdout.String())
	}
	var env output.Envelope
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("stdout JSON: %v / %s", err, stdout.Bytes())
	}
	if !env.OK || !env.DryRun {
		t.Fatalf("envelope: %+v", env)
	}
	raw, _ := json.Marshal(env.Request)
	var req map[string]any
	_ = json.Unmarshal(raw, &req)
	if req["method"] != "PUT" {
		t.Fatalf("method=%v", req["method"])
	}
	url, _ := req["url"].(string)
	if !strings.Contains(url, "/comments/root-1") {
		t.Fatalf("url=%q", url)
	}
	body, _ := req["body"].(map[string]any)
	if body["resolved"] != true || body["content"] != "root comment" {
		t.Fatalf("body=%#v", body)
	}
	if len(s.puts) != 0 {
		t.Fatalf("PUT during dry-run: %#v", s.puts)
	}
	if len(s.listCalls) != 1 {
		t.Fatalf("dry-run should send exactly one read-only list POST, got %d", len(s.listCalls))
	}
}

func TestMrsCommentsReopenDryRunBody(t *testing.T) {
	s := newMRResolveServer(t)

	stdout := withCmdJSONCapture(t)
	resetStringFlags(t, codeupMrsCommentsReopenCmd, "repo", "local-id", "comment-biz-id")
	rootCmd.SetArgs([]string{
		"codeup", "mrs", "comments", "reopen",
		"--repo", "4951320",
		"--local-id", "125",
		"--comment-biz-id", "inline-1",
		"--dry-run",
	})
	t.Cleanup(func() { rootCmd.SetArgs(nil) })

	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("execute: %v\nstdout=%s", err, stdout.String())
	}
	var env output.Envelope
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("stdout JSON: %v / %s", err, stdout.Bytes())
	}
	raw, _ := json.Marshal(env.Request)
	var req map[string]any
	_ = json.Unmarshal(raw, &req)
	if req["method"] != "PUT" {
		t.Fatalf("method=%v", req["method"])
	}
	body, _ := req["body"].(map[string]any)
	if body["resolved"] != false || body["content"] != "line comment" {
		t.Fatalf("body=%#v want resolved=false with original content", body)
	}
	if len(s.puts) != 0 {
		t.Fatalf("PUT during dry-run: %#v", s.puts)
	}
}
