package cmd

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/yunxiao-cli/yunxiao/internal/config"
	"github.com/yunxiao-cli/yunxiao/internal/output"
)

// #429: the precheck misses the existing relation, the redundant POST is rejected
// with HTTP 400 "save ext relation to appshell failed", and the recheck finds the
// relation. linkedAfterPost controls whether the recheck sees the relation.
func mrsLinkRedundantPostServer(t *testing.T, linkedAfterPost bool, posts *int) *httptest.Server {
	t.Helper()
	posted := false
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "/workitems/") && r.Method == http.MethodGet && !strings.Contains(r.URL.Path, "extRelationRecords"):
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "wi-internal-1", "serialNumber": "ZYPT-1"})
		case strings.Contains(r.URL.Path, "/changeRequests/") && r.Method == http.MethodGet:
			_ = json.NewEncoder(w).Encode(map[string]any{
				"localId": 125, "title": "feat: x", "sourceBranch": "feat/x", "targetBranch": "master",
				"detailUrl": "https://codeup.aliyun.com/sanzhi/zhiyi/mgy/iipmes_gy/change/125",
				"projectId": "4951320", "bizId": "mr-biz-125",
			})
		case strings.Contains(r.URL.Path, "extRelationRecords") && r.Method == http.MethodGet:
			if posted && linkedAfterPost {
				_ = json.NewEncoder(w).Encode([]any{map[string]any{
					"businessId": "mr-biz-125", "projectId": "4951320", "category": "codeupMergeRequest", "relationRecordId": "rr-1",
				}})
				return
			}
			_ = json.NewEncoder(w).Encode([]any{})
		case strings.Contains(r.URL.Path, "extRelationRecords") && r.Method == http.MethodPost:
			posted = true
			*posts++
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"errorCode":"InvaildData.Failed","errorMessage":"save ext relation to appshell failed"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
}

func runMrsLinkCaptureStderr(t *testing.T, srv *httptest.Server) (string, string, error) {
	t.Helper()
	t.Setenv(config.EnvAccessToken, "test-token-mrs-link-429-not-real")
	t.Setenv(config.EnvOrganizationID, "org-mrs-link-429")
	t.Setenv(config.EnvEdition, "central")
	t.Setenv(config.EnvAPIBaseURL, srv.URL)
	t.Setenv("YUNXIAO_PROFILE", "")

	prevDry := globalDryRun
	globalDryRun = false
	_ = rootCmd.PersistentFlags().Set("dry-run", "false")
	t.Cleanup(func() { _ = rootCmd.PersistentFlags().Set("dry-run", "false") })
	t.Cleanup(func() { globalDryRun = prevDry })
	stdout := withCmdJSONCapture(t)
	prevErr := os.Stderr
	pr, pw, _ := os.Pipe()
	os.Stderr = pw
	t.Cleanup(func() { os.Stderr = prevErr })

	resetStringFlags(t, codeupMrsLinkCmd, "repo", "local-id", "work-item")
	rootCmd.SetArgs([]string{"codeup", "mrs", "link", "--repo", "4951320", "--local-id", "125", "--work-item", "ZYPT-1", "--dry-run=false"})
	t.Cleanup(func() { rootCmd.SetArgs(nil) })
	prevExit := processExit
	processExit = func(code int) { panic(exitPanic{code: code}) }
	t.Cleanup(func() { processExit = prevExit })
	var err error
	func() {
		defer func() {
			if r := recover(); r != nil {
				if _, ok := r.(exitPanic); !ok {
					panic(r)
				}
				err = errString("exit")
			}
		}()
		err = rootCmd.Execute()
	}()
	_ = pw.Close()
	os.Stderr = prevErr
	b, _ := io.ReadAll(pr)
	return stdout.String(), string(b), err
}

func TestMrsLinkRedundantPostAlreadyLinkedIsNote(t *testing.T) {
	posts := 0
	srv := mrsLinkRedundantPostServer(t, true, &posts)
	t.Cleanup(srv.Close)
	out, errOut, err := runMrsLinkCaptureStderr(t, srv)
	if err != nil {
		t.Fatalf("execute: %v\nstdout=%s\nstderr=%s", err, out, errOut)
	}
	if posts != 1 {
		t.Fatalf("posts=%d", posts)
	}
	var env output.Envelope
	if err := json.Unmarshal([]byte(out), &env); err != nil || !env.OK {
		t.Fatalf("envelope: %v %s", err, out)
	}
	if !strings.Contains(errOut, "note: work item wi-internal-1 already linked") || !strings.Contains(errOut, "relationship is effective") {
		t.Fatalf("expected already-linked note, stderr=%q", errOut)
	}
	if strings.Contains(errOut, "warning:") {
		t.Fatalf("already-linked redundant POST must not be a warning, stderr=%q", errOut)
	}
}

func TestMrsLinkPostFailureStillMissingIsWarning(t *testing.T) {
	posts := 0
	srv := mrsLinkRedundantPostServer(t, false, &posts)
	t.Cleanup(srv.Close)
	out, errOut, err := runMrsLinkCaptureStderr(t, srv)
	if err == nil {
		t.Fatalf("expected failure when relation still missing\nstdout=%s\nstderr=%s", out, errOut)
	}
	if !strings.Contains(errOut, "warning: CreateWorkitemExtRelationRecord for wi-internal-1 failed") {
		t.Fatalf("expected warning for real failure, stderr=%q", errOut)
	}
	if strings.Contains(errOut, "note: work item") {
		t.Fatalf("real failure must not be a note, stderr=%q", errOut)
	}
}

func TestReportRelationPostErrorsMixed(t *testing.T) {
	prevErr := os.Stderr
	pr, pw, _ := os.Pipe()
	os.Stderr = pw
	t.Cleanup(func() { os.Stderr = prevErr })
	reportRelationPostErrors([]relationPostError{{id: "a", err: errString("x")}, {id: "b", err: errString("y")}}, []string{"b"})
	_ = pw.Close()
	os.Stderr = prevErr
	b, _ := io.ReadAll(pr)
	s := string(b)
	if !strings.Contains(s, "note: work item a already linked") || !strings.Contains(s, "warning: CreateWorkitemExtRelationRecord for b failed: y") {
		t.Fatalf("stderr=%q", s)
	}
}

type errString string

func (e errString) Error() string { return string(e) }
