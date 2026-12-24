package cmd

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yunxiao-cli/yunxiao/internal/config"
	"github.com/yunxiao-cli/yunxiao/internal/output"
)

// TestMrsLinkPathRepoProjectIDDecimal: when --repo is a path, mrs link takes
// projectId from the MR payload. A JSON number must be sent as decimal digits,
// not scientific notation ("4.95132e+06").
func TestMrsLinkPathRepoProjectIDDecimal(t *testing.T) {
	for _, tc := range []struct {
		name string
		repo string
	}{
		{"path repo", "sanzhi/zhiyi/frontend/mgy_wechat_app"},
		{"numeric repo", "4951320"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var gotMethods []string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotMethods = append(gotMethods, r.Method)
				switch {
				case strings.Contains(r.URL.Path, "/workitems/") && r.Method == http.MethodGet && !strings.Contains(r.URL.Path, "extRelationRecords"):
					_ = json.NewEncoder(w).Encode(map[string]any{"id": "wi-internal-1", "serialNumber": "ZYPT-2879"})
				case strings.Contains(r.URL.Path, "/changeRequests/") && r.Method == http.MethodGet:
					// projectId as a JSON number, as the platform returns it.
					_, _ = w.Write([]byte(`{"localId":1065,"title":"feat: x","sourceBranch":"feat/x","targetBranch":"master","detailUrl":"https://example/mr/1065","projectId":4951320}`))
				case strings.Contains(r.URL.Path, "extRelationRecords") && r.Method == http.MethodGet:
					_ = json.NewEncoder(w).Encode([]any{})
				default:
					w.WriteHeader(http.StatusNotFound)
					_, _ = w.Write([]byte("unexpected " + r.Method + " " + r.URL.Path))
				}
			}))
			t.Cleanup(srv.Close)

			t.Setenv(config.EnvAccessToken, "test-token-mrs-link-not-real")
			t.Setenv(config.EnvOrganizationID, "org-mrs-link-test")
			t.Setenv(config.EnvEdition, "central")
			t.Setenv(config.EnvAPIBaseURL, srv.URL)
			t.Setenv("YUNXIAO_PROFILE", "")

			stdout := withCmdJSONCapture(t)
			resetStringFlags(t, codeupMrsLinkCmd, "repo", "local-id", "work-item")
			rootCmd.SetArgs([]string{
				"codeup", "mrs", "link",
				"--repo", tc.repo,
				"--local-id", "1065",
				"--work-item", "ZYPT-2879",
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
			if err := json.Unmarshal(raw, &req); err != nil {
				t.Fatal(err)
			}
			body, _ := req["body"].(map[string]any)
			if body["projectId"] != "4951320" {
				t.Fatalf("projectId=%#v, want \"4951320\"; body=%#v", body["projectId"], body)
			}
			if body["mergeRequestId"] != "1065" {
				t.Fatalf("mergeRequestId=%#v", body["mergeRequestId"])
			}
			for _, m := range gotMethods {
				if m == http.MethodPost || m == http.MethodDelete {
					t.Fatalf("mutating method during dry-run: %v", gotMethods)
				}
			}
		})
	}
}

func TestMRLocalIDDecimal(t *testing.T) {
	for _, tc := range []struct {
		mr   map[string]any
		want string
	}{
		{map[string]any{"localId": float64(1065)}, "1065"},
		{map[string]any{"iid": float64(1234567)}, "1234567"},
		{map[string]any{"localId": nil, "local_id": float64(42)}, "42"},
		{map[string]any{"localId": "125"}, "125"},
		{map[string]any{}, ""},
		{nil, ""},
	} {
		if got := mrLocalID(tc.mr); got != tc.want {
			t.Fatalf("mrLocalID(%#v)=%q want %q", tc.mr, got, tc.want)
		}
	}
}
