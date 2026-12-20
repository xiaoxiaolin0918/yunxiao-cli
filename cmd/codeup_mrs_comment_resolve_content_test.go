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

// #433: resolve/reopen must send the original content back with resolved.

const mrResolveListFixture = `[
 {"comment_biz_id":"root-1","content":"root comment","resolved":false,"child_comments_list":[
   {"comment_biz_id":"reply-1","content":"reply text","child_comments_list":[
     {"comment_biz_id":"reply-2","content":"nested reply","child_comments_list":[]}
   ]}
 ]},
 {"comment_biz_id":"inline-1","content":"line comment","resolved":true,"child_comments_list":[]},
 {"comment_biz_id":"nocontent-1","content":null,"child_comments_list":[]}
]`

type mrResolveServer struct {
	mu        sync.Mutex
	listCalls []map[string]any
	puts      []map[string]any
	putPaths  []string
	listBody  string
	listCode  int
	putCode   int
	putResp   string
}

func newMRResolveServer(t *testing.T) *mrResolveServer {
	t.Helper()
	s := &mrResolveServer{listBody: mrResolveListFixture}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		b, _ := io.ReadAll(r.Body)
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/changeRequests/125/comments/list"):
			s.listCalls = append(s.listCalls, m)
			if s.listCode != 0 {
				w.WriteHeader(s.listCode)
				_, _ = io.WriteString(w, `{"errorCode":"SystemError","errorMessage":"boom"}`)
				return
			}
			_, _ = io.WriteString(w, s.listBody)
		case r.Method == http.MethodPut && strings.Contains(r.URL.Path, "/changeRequests/125/comments/"):
			s.puts = append(s.puts, m)
			s.putPaths = append(s.putPaths, r.URL.Path)
			if s.putCode != 0 {
				w.WriteHeader(s.putCode)
				_, _ = io.WriteString(w, s.putResp)
				return
			}
			_, _ = io.WriteString(w, `{"result":true}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	t.Setenv(config.EnvAccessToken, "test-token-mrs-comment-resolve-not-real")
	t.Setenv(config.EnvOrganizationID, "org-mrs-comment-resolve-test")
	t.Setenv(config.EnvEdition, "central")
	t.Setenv(config.EnvAPIBaseURL, srv.URL)
	t.Setenv("YUNXIAO_PROFILE", "")
	return s
}

func runMRResolve(t *testing.T, sub string, extra ...string) (string, string, int) {
	t.Helper()
	stdout := withCmdJSONCapture(t)
	// withCmdJSONCapture defaults to dry-run; run for real unless --dry-run is passed.
	globalDryRun = false
	for _, a := range extra {
		if a == "--dry-run" {
			globalDryRun = true
		}
	}
	globalYes = false
	var stderr bytes.Buffer
	prevErr := output.Stderr
	output.Stderr = &stderr
	t.Cleanup(func() { output.Stderr = prevErr })
	prevExit := processExit
	code := 0
	processExit = func(c int) {
		code = c
		panic(exitPanic{code: c})
	}
	t.Cleanup(func() { processExit = prevExit })
	cmd := codeupMrsCommentsResolveCmd
	if sub == "reopen" {
		cmd = codeupMrsCommentsReopenCmd
	}
	resetStringFlags(t, cmd, "repo", "local-id", "comment-biz-id")
	args := append([]string{"codeup", "mrs", "comments", sub, "--repo", "4951320", "--local-id", "125"}, extra...)
	rootCmd.SetArgs(args)
	t.Cleanup(func() { rootCmd.SetArgs(nil) })
	func() {
		defer func() {
			if r := recover(); r != nil {
				if _, ok := r.(exitPanic); !ok {
					panic(r)
				}
			}
		}()
		if err := rootCmd.Execute(); err != nil {
			t.Fatalf("execute: %v", err)
		}
	}()
	return stdout.String(), stderr.String(), code
}

func assertLookupBody(t *testing.T, body map[string]any) {
	t.Helper()
	if body["comment_type"] != "GLOBAL_COMMENT,INLINE_COMMENT" || body["state"] != "DRAFT,OPENED" {
		t.Fatalf("lookup body=%#v", body)
	}
	if _, ok := body["resolved"]; ok {
		t.Fatalf("lookup must not filter by resolved: %#v", body)
	}
}

func TestMRCommentsResolveSendsOriginalContent(t *testing.T) {
	for _, tc := range []struct {
		sub, biz, want string
		resolved       bool
	}{
		{"resolve", "root-1", "root comment", true},
		{"resolve", "reply-1", "reply text", true},
		{"resolve", "reply-2", "nested reply", true},
		{"reopen", "inline-1", "line comment", false},
	} {
		s := newMRResolveServer(t)
		stdout, stderr, code := runMRResolve(t, tc.sub, "--comment-biz-id", tc.biz, "--yes")
		if code != 0 {
			t.Fatalf("%s %s: exit %d stdout=%s stderr=%s", tc.sub, tc.biz, code, stdout, stderr)
		}
		if len(s.puts) != 1 {
			t.Fatalf("%s %s: puts=%#v stdout=%s stderr=%s lists=%#v", tc.sub, tc.biz, s.puts, stdout, stderr, s.listCalls)
		}
		if s.puts[0]["content"] != tc.want || s.puts[0]["resolved"] != tc.resolved {
			t.Fatalf("%s %s: put body=%#v", tc.sub, tc.biz, s.puts[0])
		}
		if !strings.HasSuffix(s.putPaths[0], "/comments/"+tc.biz) {
			t.Fatalf("put path=%s", s.putPaths[0])
		}
		if len(s.listCalls) == 0 {
			t.Fatalf("no list lookup")
		}
		for _, b := range s.listCalls {
			assertLookupBody(t, b)
		}
		ids, _ := s.listCalls[0]["comment_biz_id_list"].([]any)
		if len(ids) != 1 || ids[0] != tc.biz {
			t.Fatalf("first lookup should use comment_biz_id_list: %#v", s.listCalls[0])
		}
		var env output.Envelope
		if err := json.Unmarshal([]byte(stdout), &env); err != nil {
			t.Fatalf("stdout JSON: %v / %s", err, stdout)
		}
		if env.Meta["content_source"] != "comments/list comment_biz_id_list" || env.Meta["comment_biz_id"] != tc.biz {
			t.Fatalf("meta=%#v", env.Meta)
		}
	}
}

func TestMRCommentsResolveMissingNoPut(t *testing.T) {
	s := newMRResolveServer(t)
	_, stderr, code := runMRResolve(t, "resolve", "--comment-biz-id", "missing-1", "--yes")
	if code == 0 {
		t.Fatalf("missing comment should fail")
	}
	if len(s.puts) != 0 {
		t.Fatalf("PUT sent without original content: %#v", s.puts)
	}
	if len(s.listCalls) != 2 {
		t.Fatalf("want id lookup + full list, got %#v", s.listCalls)
	}
	if _, ok := s.listCalls[1]["comment_biz_id_list"]; ok {
		t.Fatalf("fallback should list all: %#v", s.listCalls[1])
	}
	if !strings.Contains(stderr, "not found") || !strings.Contains(stderr, "#433") {
		t.Fatalf("stderr=%s", stderr)
	}
}

func TestMRCommentsResolveNoContentNoPut(t *testing.T) {
	s := newMRResolveServer(t)
	_, stderr, code := runMRResolve(t, "resolve", "--comment-biz-id", "nocontent-1", "--yes")
	if code == 0 || len(s.puts) != 0 {
		t.Fatalf("code=%d puts=%#v", code, s.puts)
	}
	if !strings.Contains(stderr, "no content") {
		t.Fatalf("stderr=%s", stderr)
	}
}

func TestMRCommentsResolveListErrorNoPut(t *testing.T) {
	s := newMRResolveServer(t)
	s.listCode = 500
	_, stderr, code := runMRResolve(t, "reopen", "--comment-biz-id", "root-1", "--yes")
	if code == 0 || len(s.puts) != 0 {
		t.Fatalf("code=%d puts=%#v", code, s.puts)
	}
	if !strings.Contains(stderr, "could not read MR comments") || !strings.Contains(stderr, "comments list") {
		t.Fatalf("stderr=%s", stderr)
	}
}

func TestMRCommentsResolveDryRunReadsListOnly(t *testing.T) {
	s := newMRResolveServer(t)
	stdout, stderr, code := runMRResolve(t, "resolve", "--comment-biz-id", "reply-1", "--dry-run")
	if code != 0 {
		t.Fatalf("exit %d stdout=%s stderr=%s", code, stdout, stderr)
	}
	req := decodeDryRunRequest(t, stdout)
	body, _ := req["body"].(map[string]any)
	if req["method"] != "PUT" || body["content"] != "reply text" || body["resolved"] != true {
		t.Fatalf("req=%#v", req)
	}
	resolved, _ := req["resolved"].(map[string]any)
	if resolved["content_source"] != "comments/list comment_biz_id_list" {
		t.Fatalf("request.resolved=%#v", resolved)
	}
	if len(s.puts) != 0 || len(s.listCalls) != 1 {
		t.Fatalf("puts=%d listCalls=%d", len(s.puts), len(s.listCalls))
	}
}

func TestMRCommentsResolvePutContentErrorHint(t *testing.T) {
	s := newMRResolveServer(t)
	s.putCode = 400
	s.putResp = "{\"errorCode\":\"BAD_REQUEST\",\"errorMessage\":\"Invalid param value [null]: content not given\"}"
	stdout, stderr, code := runMRResolve(t, "resolve", "--comment-biz-id", "root-1", "--yes")
	if code == 0 {
		t.Fatalf("want failure stdout=%s stderr=%s puts=%#v", stdout, stderr, s.puts)
	}
	if !strings.Contains(stderr, "#433") {
		t.Fatalf("stderr=%s", stderr)
	}
}
