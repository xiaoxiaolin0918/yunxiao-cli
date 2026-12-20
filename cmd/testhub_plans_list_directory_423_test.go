package cmd

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/yunxiao-cli/yunxiao/internal/config"
	"github.com/yunxiao-cli/yunxiao/internal/output"
)

// TestTesthubPlansListDirectoryFragment423 covers #423: the platform url
// (/projex/project/{spaceId}/testplan/{planId}, 404 when logged in) is replaced by
// /testhub/plan/{planId}/case, plus #selectedTreeIdentifier={rootDirectoryId} when the
// plan has directories, and no fragment for an empty plan.
func TestTesthubPlansListDirectoryFragment423(t *testing.T) {
	var dirCalls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/testPlan/list"):
			_, _ = w.Write([]byte(`[
{"testPlanIdentifier":"283393143fbf72aee91b04c0c3","spaceIdentifier":"f24eb470873a90eb8a1ed994ba","name":"formal","url":"https://devops.aliyun.com/projex/project/f24eb470873a90eb8a1ed994ba/testplan/283393143fbf72aee91b04c0c3"},
{"testPlanIdentifier":"4bfdcc72a941a025736ad6d88c","spaceIdentifier":"f24eb470873a90eb8a1ed994ba","name":"empty","url":"https://devops.aliyun.com/projex/project/f24eb470873a90eb8a1ed994ba/testplan/4bfdcc72a941a025736ad6d88c"},
{"testPlanIdentifier":"ffff0000ffff0000ffff0000ff","spaceIdentifier":"f24eb470873a90eb8a1ed994ba","name":"lookup fails","url":"https://devops.aliyun.com/projex/project/f24eb470873a90eb8a1ed994ba/testplan/ffff0000ffff0000ffff0000ff"}
]`))
		case strings.Contains(r.URL.Path, "/result/directory/list"):
			atomic.AddInt32(&dirCalls, 1)
			switch {
			case strings.Contains(r.URL.Path, "/283393143fbf72aee91b04c0c3/"):
				_, _ = w.Write([]byte(`{"repo-bucket":[{"identifier":"03d997825eaf15c0bec271a907","name":"all","parentIdentifier":null,"children":[{"identifier":"a1a4889843fd2b2d22cb4b0f08","name":"child","parentIdentifier":"03d997825eaf15c0bec271a907","children":null}]}]}`))
			case strings.Contains(r.URL.Path, "/4bfdcc72a941a025736ad6d88c/"):
				_, _ = w.Write([]byte(`{}`))
			default:
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"errorMessage":"boom"}`))
			}
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	t.Cleanup(srv.Close)

	t.Setenv(config.EnvAccessToken, "test-token-th-plans-423-not-real")
	t.Setenv(config.EnvOrganizationID, "org-th-plans-423")
	t.Setenv(config.EnvEdition, "central")
	t.Setenv(config.EnvAPIBaseURL, srv.URL)
	t.Setenv("YUNXIAO_PROFILE", "")

	stdout := withCmdJSONCapture(t)
	globalDryRun = false
	resetStringFlags(t, testhubPlansListCmd, "project-id", "sprint-id", "name", "status")
	rootCmd.SetArgs([]string{"testhub", "plans", "list", "--project-id", "f24eb470873a90eb8a1ed994ba"})
	t.Cleanup(func() { rootCmd.SetArgs(nil) })

	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("execute: %v\n%s", err, stdout.String())
	}
	var env output.Envelope
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("json: %v / %s", err, stdout.Bytes())
	}
	raw, _ := json.Marshal(env.Data)
	var items []map[string]any
	if err := json.Unmarshal(raw, &items); err != nil {
		t.Fatalf("data=%s", raw)
	}
	want := map[string]string{
		"283393143fbf72aee91b04c0c3": "https://devops.aliyun.com/testhub/plan/283393143fbf72aee91b04c0c3/case#selectedTreeIdentifier=03d997825eaf15c0bec271a907",
		"4bfdcc72a941a025736ad6d88c": "https://devops.aliyun.com/testhub/plan/4bfdcc72a941a025736ad6d88c/case",
		"ffff0000ffff0000ffff0000ff": "https://devops.aliyun.com/testhub/plan/ffff0000ffff0000ffff0000ff/case",
	}
	if len(items) != 3 {
		t.Fatalf("items=%v", items)
	}
	for _, it := range items {
		id, _ := it["id"].(string)
		if it["url"] != want[id] {
			t.Fatalf("plan %s url=%v want %s", id, it["url"], want[id])
		}
	}
	if strings.Contains(stdout.String(), "/testplan/") {
		t.Fatalf("must not emit Projex testplan URL: %s", stdout.String())
	}
	if dirCalls < 3 {
		t.Fatalf("directory lookups=%d want >= 3", dirCalls)
	}
	wraw, _ := json.Marshal(env.Meta["warnings"])
	if !strings.Contains(string(wraw), "directory lookup failed for 1 plan") {
		t.Fatalf("expected lookup failure warning, meta=%v", env.Meta)
	}
}
