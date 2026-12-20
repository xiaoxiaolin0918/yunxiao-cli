package cmd

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yunxiao-cli/yunxiao/internal/config"
	"github.com/yunxiao-cli/yunxiao/internal/output"
)

// #430: relations create/delete must resolve PREFIX-digits serials to internal ids.
func TestWorkitemRelationsSerialResolution(t *testing.T) {
	ids := map[string]string{
		"ZYPT-6966": "63d32dad0000000000000001",
		"ZYPT-6964": "3435c36b0000000000000002",
	}
	cases := []struct {
		name       string
		sub        string
		id         string
		related    string
		dryRun     bool
		failSerial string
		wantPath   string
		wantBody   string
		wantErr    bool
	}{
		{name: "create both serials dry-run", sub: "create", id: "ZYPT-6966", related: "ZYPT-6964", dryRun: true,
			wantPath: "/workitems/63d32dad0000000000000001/relationRecords", wantBody: "3435c36b0000000000000002"},
		{name: "create both serials execute", sub: "create", id: "ZYPT-6966", related: "ZYPT-6964",
			wantPath: "/workitems/63d32dad0000000000000001/relationRecords", wantBody: "3435c36b0000000000000002"},
		{name: "create mixed internal and serial", sub: "create", id: "63d32dad0000000000000001", related: "ZYPT-6964",
			wantPath: "/workitems/63d32dad0000000000000001/relationRecords", wantBody: "3435c36b0000000000000002"},
		{name: "delete serials", sub: "delete", id: "ZYPT-6966", related: "ZYPT-6964", dryRun: true,
			wantPath: "/workitems/63d32dad0000000000000001/relationRecords", wantBody: "3435c36b0000000000000002"},
		{name: "internal ids unchanged", sub: "create", id: "63d32dad0000000000000001", related: "3435c36b0000000000000002", dryRun: true,
			wantPath: "/workitems/63d32dad0000000000000001/relationRecords", wantBody: "3435c36b0000000000000002"},
		{name: "unresolvable serial gives hint", sub: "create", id: "ZYPT-9999", related: "ZYPT-6964", dryRun: true,
			failSerial: "ZYPT-9999", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var gets []string
			var writes []string
			var writeBody map[string]any
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/workitems/") {
					ref := r.URL.Path[strings.LastIndex(r.URL.Path, "/workitems/")+len("/workitems/"):]
					gets = append(gets, ref)
					if ref == tc.failSerial {
						w.WriteHeader(http.StatusNotFound)
						_, _ = w.Write([]byte(`{"errorMessage":"not found"}`))
						return
					}
					if id, ok := ids[ref]; ok {
						_ = json.NewEncoder(w).Encode(map[string]any{"id": id, "serialNumber": ref})
						return
					}
					_ = json.NewEncoder(w).Encode(map[string]any{"id": ref})
					return
				}
				if strings.Contains(r.URL.Path, "/relationRecords") {
					writes = append(writes, r.Method+" "+r.URL.Path)
					_ = json.NewDecoder(r.Body).Decode(&writeBody)
					_ = json.NewEncoder(w).Encode(map[string]any{"id": "rel-1"})
					return
				}
				w.WriteHeader(http.StatusNotFound)
			}))
			t.Cleanup(srv.Close)

			t.Setenv(config.EnvAccessToken, "test-token-rel-serial-not-real")
			t.Setenv(config.EnvOrganizationID, "org-rel-serial")
			t.Setenv(config.EnvEdition, "central")
			t.Setenv(config.EnvAPIBaseURL, srv.URL)
			t.Setenv("YUNXIAO_PROFILE", "")

			stdout := withCmdJSONCapture(t)
			var stderr bytes.Buffer
			prevStderr := output.Stderr
			output.Stderr = &stderr
			t.Cleanup(func() { output.Stderr = prevStderr })
			prevYes := globalYes
			globalYes = true
			t.Cleanup(func() { globalYes = prevYes })
			target := workitemRelationsCreateCmd
			if tc.sub == "delete" {
				target = workitemRelationsDeleteCmd
			}
			resetStringFlags(t, target, "id", "related-id", "relation-type")
			args := []string{"workitem", "relations", tc.sub, "--id", tc.id, "--related-id", tc.related, "--relation-type", "ASSOCIATED"}
			if tc.dryRun {
				args = append(args, "--dry-run")
			} else {
				globalDryRun = false
				args = append(args, "--yes")
			}
			rootCmd.SetArgs(args)
			t.Cleanup(func() { rootCmd.SetArgs(nil) })

			prevExit := processExit
			processExit = func(code int) { panic(exitPanic{code: code}) }
			defer func() { processExit = prevExit }()
			var err error
			func() {
				defer func() { _ = recover() }()
				err = rootCmd.Execute()
			}()
			out := stdout.String()
			if tc.wantErr {
				combined := out + stderr.String()
				if err != nil {
					combined += err.Error()
				}
				if !strings.Contains(combined, "serial_resolve_failed") || !strings.Contains(combined, "yunxiao workitem get ZYPT-9999") {
					t.Fatalf("error lacks subtype/hint: err=%v out=%s", err, out)
				}
				if len(writes) != 0 {
					t.Fatalf("write happened after resolve failure: %v", writes)
				}
				return
			}
			if err != nil {
				t.Fatalf("execute: %v out=%s", err, out)
			}
			var env output.Envelope
			if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
				t.Fatalf("json: %v / %s", err, stdout.Bytes())
			}
			if !env.OK {
				t.Fatalf("not ok: %s", out)
			}
			if tc.dryRun {
				if !env.DryRun {
					t.Fatalf("want dry-run: %s", out)
				}
				raw, _ := json.Marshal(env.Request)
				var req map[string]any
				_ = json.Unmarshal(raw, &req)
				url, _ := req["url"].(string)
				if !strings.Contains(url, tc.wantPath) {
					t.Fatalf("url=%q want %q", url, tc.wantPath)
				}
				bodyRaw, _ := json.Marshal(req["body"])
				if !strings.Contains(string(bodyRaw), tc.wantBody) {
					t.Fatalf("body=%s want %s", bodyRaw, tc.wantBody)
				}
				if len(writes) != 0 {
					t.Fatalf("dry-run wrote: %v", writes)
				}
			} else {
				if len(writes) != 1 || !strings.HasSuffix(writes[0], tc.wantPath) {
					t.Fatalf("writes=%v want path %s", writes, tc.wantPath)
				}
				if writeBody["workitemId"] != tc.wantBody {
					t.Fatalf("workitemId=%v want %s", writeBody["workitemId"], tc.wantBody)
				}
			}
			for _, g := range gets {
				if !looksLikeRelationWorkitemSerial(g) {
					t.Fatalf("unexpected GET for internal id %q (gets=%v)", g, gets)
				}
			}
			if tc.id == "63d32dad0000000000000001" && tc.related == "3435c36b0000000000000002" && len(gets) != 0 {
				t.Fatalf("internal ids should not trigger GET, gets=%v", gets)
			}
		})
	}
}
