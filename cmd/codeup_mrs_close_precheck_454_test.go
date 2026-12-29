package cmd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/yunxiao-cli/yunxiao/internal/config"
	"github.com/yunxiao-cli/yunxiao/internal/output"
)

type closeSrv struct {
	mu         sync.Mutex
	detailJSON string
	detailCode int
	gets       int
	posts      int
}

func (s *closeSrv) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	switch r.Method {
	case http.MethodGet:
		s.gets++
		if s.detailCode != 0 && s.detailCode != 200 {
			w.WriteHeader(s.detailCode)
			_, _ = w.Write([]byte(`{"message":"not found"}`))
			return
		}
		_, _ = w.Write([]byte(s.detailJSON))
	case http.MethodPost:
		s.posts++
		_, _ = w.Write([]byte(`{"result":"closed"}`))
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (s *closeSrv) counts() (int, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.gets, s.posts
}

func closeDetail(status string) string {
	b, _ := json.Marshal(map[string]any{
		"localId": 9,
		"title":   "close precheck",
		"status":  status,
	})
	return string(b)
}

func runMrsCloseCase(t *testing.T, s *closeSrv, dryRun, yes bool) (output.Envelope, output.Envelope, int) {
	t.Helper()
	srv := httptest.NewServer(s)
	t.Cleanup(srv.Close)
	t.Setenv(config.EnvAccessToken, "test-token-mrs-close-not-real")
	t.Setenv(config.EnvOrganizationID, "org-mrs-close")
	t.Setenv(config.EnvEdition, "central")
	t.Setenv(config.EnvAPIBaseURL, srv.URL)
	t.Setenv("YUNXIAO_PROFILE", "")
	t.Setenv("YUNXIAO_UPDATE_CHECK", "0")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	var stdout, stderr bytes.Buffer
	prevOut, prevErr, prevJQ, prevFmt := output.Stdout, output.Stderr, output.JQ, output.Format
	output.Stdout = &stdout
	output.Stderr = &stderr
	output.JQ = ""
	output.Format = "json"
	prevYes, prevDry := globalYes, globalDryRun
	globalYes = yes
	globalDryRun = dryRun
	t.Cleanup(func() {
		output.Stdout = prevOut
		output.Stderr = prevErr
		output.JQ = prevJQ
		output.Format = prevFmt
		globalYes = prevYes
		globalDryRun = prevDry
	})
	prevExit := processExit
	code := 0
	processExit = func(c int) { code = c; panic(exitPanic{c}) }
	t.Cleanup(func() { processExit = prevExit })

	resetStringFlags(t, codeupMrsCloseCmd, "repo", "local-id")
	args := []string{"codeup", "mrs", "close", "--repo", "123", "--local-id", "9"}
	if dryRun {
		args = append(args, "--dry-run")
	}
	if yes {
		args = append(args, "--yes")
	}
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
	var env, eenv output.Envelope
	_ = json.Unmarshal(stdout.Bytes(), &env)
	_ = json.Unmarshal(stderr.Bytes(), &eenv)
	return env, eenv, code
}

func closePrecheckMap(t *testing.T, env output.Envelope) map[string]any {
	t.Helper()
	var holder map[string]any
	if env.DryRun {
		raw, _ := json.Marshal(env.Request)
		var req map[string]any
		if err := json.Unmarshal(raw, &req); err != nil {
			t.Fatalf("request: %v", err)
		}
		holder, _ = req["precheck"].(map[string]any)
	} else if env.Meta != nil {
		holder, _ = env.Meta["precheck"].(map[string]any)
	}
	if holder == nil {
		t.Fatalf("precheck map missing: %#v", env)
	}
	return holder
}

func TestMrsClosePrecheck454(t *testing.T) {
	cases := []struct {
		name        string
		status      string
		detailCode  int
		dryRun      bool
		yes         bool
		wantOK      bool
		wantCode    int
		wantSubtype string
		wantHint    []string
		wantGets    int
		wantPosts   int
		wantStatus  string
	}{
		{
			name:       "pass with --yes: GET then POST, meta.precheck",
			status:     "UNDER_REVIEW",
			yes:        true,
			wantOK:     true,
			wantGets:   1,
			wantPosts:  1,
			wantStatus: "UNDER_REVIEW",
		},
		{
			name:       "to be merged can close",
			status:     "TO_BE_MERGED",
			yes:        true,
			wantOK:     true,
			wantGets:   1,
			wantPosts:  1,
			wantStatus: "TO_BE_MERGED",
		},
		{
			name:        "merged refused, no POST",
			status:      "MERGED",
			yes:         true,
			wantCode:    1,
			wantSubtype: "mr_already_merged",
			wantHint:    []string{"该 MR 已合入，无需关闭", "mrs get"},
			wantGets:    1,
			wantPosts:   0,
		},
		{
			name:        "closed refused, no POST",
			status:      "CLOSED",
			yes:         true,
			wantCode:    1,
			wantSubtype: "mr_closed",
			wantHint:    []string{"该 MR 已关闭", "mrs get"},
			wantGets:    1,
			wantPosts:   0,
		},
		{
			name:       "dry-run passing precheck shows request.precheck",
			status:     "UNDER_REVIEW",
			dryRun:     true,
			wantOK:     true,
			wantGets:   1,
			wantPosts:  0,
			wantStatus: "UNDER_REVIEW",
		},
		{
			name:        "dry-run surfaces failed precheck",
			status:      "MERGED",
			dryRun:      true,
			wantCode:    1,
			wantSubtype: "mr_already_merged",
			wantHint:    []string{"该 MR 已合入，无需关闭"},
			wantGets:    1,
			wantPosts:   0,
		},
		{
			name:      "gate without --yes exits 10 before any request",
			status:    "UNDER_REVIEW",
			wantCode:  10,
			wantGets:  0,
			wantPosts: 0,
		},
		{
			name:       "GET failure fails closed, no POST",
			detailCode: 404,
			yes:        true,
			wantCode:   1,
			wantHint:   []string{"close precheck", "mrs get"},
			wantGets:   1,
			wantPosts:  0,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := &closeSrv{detailJSON: closeDetail(tc.status), detailCode: tc.detailCode}
			env, eenv, code := runMrsCloseCase(t, s, tc.dryRun, tc.yes)
			if code != tc.wantCode {
				t.Fatalf("code=%d want %d stdout=%v stderr=%#v", code, tc.wantCode, env.OK, eenv)
			}
			gets, posts := s.counts()
			if gets != tc.wantGets || posts != tc.wantPosts {
				t.Fatalf("gets=%d posts=%d want gets=%d posts=%d", gets, posts, tc.wantGets, tc.wantPosts)
			}
			if tc.wantOK {
				if !env.OK {
					t.Fatalf("want ok envelope, stderr=%#v", eenv)
				}
				pre := closePrecheckMap(t, env)
				if pre["status"] != "ok" {
					t.Fatalf("precheck=%#v", pre)
				}
				if tc.wantStatus != "" && pre["mr_status"] != tc.wantStatus {
					t.Fatalf("mr_status=%v want %s", pre["mr_status"], tc.wantStatus)
				}
				return
			}
			if tc.wantCode == 10 {
				if eenv.Error == nil || eenv.Error.Subtype != "confirmation_required" {
					t.Fatalf("want confirmation_required, got %#v", eenv.Error)
				}
				return
			}
			if eenv.Error == nil {
				t.Fatalf("no error envelope: %#v", eenv)
			}
			if tc.wantSubtype != "" && eenv.Error.Subtype != tc.wantSubtype {
				t.Fatalf("subtype=%q want %q: %#v", eenv.Error.Subtype, tc.wantSubtype, eenv.Error)
			}
			blob := eenv.Error.Message + " " + eenv.Error.Hint
			for _, want := range tc.wantHint {
				if !strings.Contains(blob, want) {
					t.Fatalf("missing %q in message/hint: msg=%q hint=%q", want, eenv.Error.Message, eenv.Error.Hint)
				}
			}
			if strings.Contains(strings.ToLower(blob), "can not close merge request") {
				t.Fatalf("raw platform close error leaked: %s", blob)
			}
		})
	}
}

func TestMrsClosePrecheckDryRunRequestShape(t *testing.T) {
	s := &closeSrv{detailJSON: closeDetail("UNDER_REVIEW")}
	env, _, code := runMrsCloseCase(t, s, true, false)
	if code != 0 || !env.OK || !env.DryRun {
		t.Fatalf("code=%d env=%#v", code, env)
	}
	raw, _ := json.Marshal(env.Request)
	var req map[string]any
	if err := json.Unmarshal(raw, &req); err != nil {
		t.Fatal(err)
	}
	if req["method"] != "POST" || !strings.Contains(fmt.Sprint(req["url"]), "/close") {
		t.Fatalf("request=%#v", req)
	}
	pre := closePrecheckMap(t, env)
	if pre["mr_status"] != "UNDER_REVIEW" {
		t.Fatalf("precheck=%#v", pre)
	}
}
