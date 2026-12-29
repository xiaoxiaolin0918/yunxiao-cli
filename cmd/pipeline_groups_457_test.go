package cmd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/yunxiao-cli/yunxiao/internal/config"
	"github.com/yunxiao-cli/yunxiao/internal/output"
)

// #457 pipeline groups: list / pipelines / move with read-back verification.

type pg457Server struct {
	mu       sync.Mutex
	calls    []string
	members  map[string][]int // groupId -> pipeline ids
	skip     map[int]bool     // pipelines silently skipped by join
	joinFail int              // non-zero: join returns this status
	readFail bool             // read-back returns 500
	groups   int
}

func (s *pg457Server) handler(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.calls = append(s.calls, r.Method+" "+r.URL.Path+"?"+r.URL.RawQuery)
		if strings.Contains(r.URL.Path, "pipeline-groups") {
			w.WriteHeader(404)
			return
		}
		switch {
		case r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/pipelineGroups/join"):
			body, _ := io.ReadAll(r.Body)
			if len(strings.TrimSpace(string(body))) > 0 {
				t.Errorf("join sent a body: %s", body)
			}
			if s.joinFail != 0 {
				w.WriteHeader(s.joinFail)
				_, _ = w.Write([]byte(`{"errorCode":"NotHavePermissionToOperatePipelineGroupError","errorMessage":"no permission"}`))
				return
			}
			gid := r.URL.Query().Get("groupId")
			for _, p := range strings.Split(r.URL.Query().Get("pipelineIds"), ",") {
				id, _ := strconv.Atoi(p)
				if s.skip[id] {
					continue
				}
				for g, ids := range s.members {
					var keep []int
					for _, x := range ids {
						if x != id {
							keep = append(keep, x)
						}
					}
					s.members[g] = keep
				}
				s.members[gid] = append(s.members[gid], id)
			}
			_, _ = w.Write([]byte("true"))
		case r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/pipelineGroups/pipelines"):
			if s.readFail {
				w.WriteHeader(500)
				return
			}
			gid := r.URL.Query().Get("groupId")
			ids := s.members[gid]
			page, _ := strconv.Atoi(r.URL.Query().Get("page"))
			if page <= 0 {
				page = 1
			}
			pp, _ := strconv.Atoi(r.URL.Query().Get("perPage"))
			if pp <= 0 {
				pp = 10
			}
			start := (page - 1) * pp
			end := start + pp
			if start > len(ids) {
				start = len(ids)
			}
			if end > len(ids) {
				end = len(ids)
			}
			items := []map[string]any{}
			for _, id := range ids[start:end] {
				items = append(items, map[string]any{"pipelineId": id, "pipelineName": fmt.Sprintf("p-%d", id)})
			}
			pages := (len(ids) + pp - 1) / pp
			next := page + 1
			if next > pages {
				next = 0
			}
			w.Header().Set("x-page", strconv.Itoa(page))
			w.Header().Set("x-per-page", strconv.Itoa(pp))
			w.Header().Set("x-total", strconv.Itoa(len(ids)))
			w.Header().Set("x-total-pages", strconv.Itoa(pages))
			w.Header().Set("x-next-page", strconv.Itoa(next))
			_ = json.NewEncoder(w).Encode(items)
		case r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/pipelineGroups"):
			pp, _ := strconv.Atoi(r.URL.Query().Get("perPage"))
			if pp > 30 {
				t.Errorf("perPage=%d > 30", pp)
			}
			page, _ := strconv.Atoi(r.URL.Query().Get("page"))
			if page <= 0 {
				page = 1
			}
			if pp <= 0 {
				pp = 10
			}
			start := (page - 1) * pp
			end := start + pp
			if start > s.groups {
				start = s.groups
			}
			if end > s.groups {
				end = s.groups
			}
			items := []map[string]any{}
			for i := start; i < end; i++ {
				items = append(items, map[string]any{"id": 100 + i, "name": fmt.Sprintf("g-%d", i)})
			}
			pages := (s.groups + pp - 1) / pp
			next := 0
			if page < pages {
				next = page + 1
			}
			w.Header().Set("x-page", strconv.Itoa(page))
			w.Header().Set("x-per-page", strconv.Itoa(pp))
			w.Header().Set("x-total", strconv.Itoa(s.groups))
			w.Header().Set("x-total-pages", strconv.Itoa(pages))
			w.Header().Set("x-next-page", strconv.Itoa(next))
			_ = json.NewEncoder(w).Encode(items)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(404)
		}
	}
}

func pg457Setup(t *testing.T, s *pg457Server) {
	t.Helper()
	srv := httptest.NewServer(s.handler(t))
	t.Cleanup(srv.Close)
	t.Setenv(config.EnvAccessToken, "test-token-pipeline-groups-457-not-real")
	t.Setenv(config.EnvOrganizationID, "org-pg-457")
	t.Setenv(config.EnvEdition, "central")
	t.Setenv(config.EnvAPIBaseURL, srv.URL)
	t.Setenv("YUNXIAO_PROFILE", "")
	resetStringFlags(t, pipelineGroupsPipelinesCmd, "group-id", "name", "status-list", "create-start-time", "create-end-time")
	resetStringFlags(t, pipelineGroupsMoveCmd, "pipeline-ids", "group-id")
	for _, c := range []struct {
		cmd   string
		flags []string
	}{} {
		_ = c
	}
	for _, pair := range []struct {
		name string
		def  string
	}{{"page", "1"}, {"per-page", "30"}, {"all", "false"}} {
		_ = pipelineGroupsListCmd.Flags().Set(pair.name, pair.def)
		pipelineGroupsListCmd.Flags().Lookup(pair.name).Changed = false
	}
	for _, pair := range []struct {
		name string
		def  string
	}{{"page", "1"}, {"per-page", "20"}, {"all", "false"}} {
		_ = pipelineGroupsPipelinesCmd.Flags().Set(pair.name, pair.def)
		pipelineGroupsPipelinesCmd.Flags().Lookup(pair.name).Changed = false
	}
}

type pg457Result struct {
	env  output.Envelope
	raw  string
	code int
}

func pg457Run(t *testing.T, args ...string) pg457Result {
	t.Helper()
	resetStringFlags(t, pipelineGroupsPipelinesCmd, "group-id", "name", "status-list")
	resetStringFlags(t, pipelineGroupsMoveCmd, "pipeline-ids", "group-id")
	stdout := withCmdJSONCapture(t)
	stderr := output.Stderr.(*bytes.Buffer)
	globalDryRun = false
	globalYes = false
	for _, a := range args {
		if a == "--dry-run" {
			globalDryRun = true
		}
		if a == "--yes" {
			globalYes = true
		}
	}
	rootCmd.SetArgs(args)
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
		_ = rootCmd.Execute()
	}()
	res := pg457Result{raw: stdout.String() + stderr.String(), code: code}
	_ = json.Unmarshal(stdout.Bytes(), &res.env)
	return res
}

func pg457Map(t *testing.T, v any) map[string]any {
	t.Helper()
	raw, _ := json.Marshal(v)
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("map: %v %s", err, raw)
	}
	return m
}

func TestPipelineGroups457ListDryRunAndClamp(t *testing.T) {
	s := &pg457Server{groups: 40, members: map[string][]int{}}
	pg457Setup(t, s)
	r := pg457Run(t, "pipeline", "groups", "list", "--per-page", "50", "--dry-run")
	if !r.env.OK || !r.env.DryRun {
		t.Fatalf("%s", r.raw)
	}
	u, _ := pg457Map(t, r.env.Request)["url"].(string)
	if !strings.Contains(u, "/flow/organizations/org-pg-457/pipelineGroups?") || strings.Contains(u, "pipeline-groups") {
		t.Fatalf("url=%q", u)
	}
	if !strings.Contains(u, "perPage=30") {
		t.Fatalf("perPage not clamped: %q", u)
	}
	if len(s.calls) != 0 {
		t.Fatalf("dry-run sent requests: %v", s.calls)
	}

	r = pg457Run(t, "pipeline", "groups", "list", "--page", "2")
	if !r.env.OK {
		t.Fatalf("%s", r.raw)
	}
	if !strings.Contains(s.calls[0], "page=2") || !strings.Contains(s.calls[0], "perPage=30") {
		t.Fatalf("call=%s", s.calls[0])
	}
	meta := pg457Map(t, r.env.Meta)
	if tot, _ := meta["total"].(float64); tot != 40 {
		t.Fatalf("meta total=%v", meta["total"])
	}

	s.calls = nil
	r = pg457Run(t, "pipeline", "groups", "list", "--all")
	items, _ := r.env.Data.([]any)
	if !r.env.OK || len(items) != 40 {
		t.Fatalf("--all items=%d %s", len(items), r.raw)
	}
}

func TestPipelineGroups457Pipelines(t *testing.T) {
	s := &pg457Server{members: map[string][]int{"0": {7, 8}, "5": {1}}}
	pg457Setup(t, s)
	r := pg457Run(t, "pipeline", "groups", "pipelines", "--group-id", "0", "--name", "abc", "--status-list", "SUCCESS")
	if !r.env.OK {
		t.Fatalf("%s", r.raw)
	}
	call := s.calls[0]
	for _, want := range []string{"/pipelineGroups/pipelines?", "groupId=0", "pipelineName=abc", "statusList=SUCCESS"} {
		if !strings.Contains(call, want) {
			t.Fatalf("missing %s in %s", want, call)
		}
	}
	if pg457Map(t, r.env.Meta)["group"] != "ungrouped" {
		t.Fatalf("meta=%v", r.env.Meta)
	}
	items, _ := r.env.Data.([]any)
	if len(items) != 2 {
		t.Fatalf("items=%d", len(items))
	}
	r = pg457Run(t, "pipeline", "groups", "pipelines")
	if r.code == 0 || !strings.Contains(r.raw, "group-id") {
		t.Fatalf("missing group-id should fail: code=%d %s", r.code, r.raw)
	}
	r = pg457Run(t, "pipeline", "groups", "pipelines", "--group-id", "abc", "--dry-run")
	if r.code == 0 {
		t.Fatalf("non-numeric group-id should fail: %s", r.raw)
	}
}

func TestPipelineGroups457MoveDryRunAndGate(t *testing.T) {
	s := &pg457Server{members: map[string][]int{}}
	pg457Setup(t, s)
	r := pg457Run(t, "pipeline", "groups", "move", "--pipeline-ids", "1,2,3", "--group-id", "9", "--dry-run")
	if !r.env.OK || !r.env.DryRun || r.env.Risk != "high-risk-write" {
		t.Fatalf("%s", r.raw)
	}
	req := pg457Map(t, r.env.Request)
	u, _ := req["url"].(string)
	if req["method"] != "POST" || !strings.Contains(u, "/pipelineGroups/join?") || !strings.Contains(u, "pipelineIds=1%2C2%2C3") || !strings.Contains(u, "groupId=9") {
		t.Fatalf("req=%v", req)
	}
	r = pg457Run(t, "pipeline", "groups", "move", "--pipeline-ids", "1,2,3", "--group-id", "9")
	if r.code != 10 || !strings.Contains(r.raw, "confirmation_required") {
		t.Fatalf("gate: code=%d %s", r.code, r.raw)
	}
	if len(s.calls) != 0 {
		t.Fatalf("requests sent before confirmation: %v", s.calls)
	}
}

func TestPipelineGroups457MoveVerified(t *testing.T) {
	s := &pg457Server{members: map[string][]int{"0": {1, 2, 3}, "9": {}}}
	pg457Setup(t, s)
	r := pg457Run(t, "pipeline", "groups", "move", "--pipeline-ids", "1, 2,3", "--group-id", "9", "--yes")
	if !r.env.OK || r.code != 0 {
		t.Fatalf("code=%d %s", r.code, r.raw)
	}
	if !strings.HasPrefix(s.calls[0], "POST ") || !strings.Contains(s.calls[0], "pipelineIds=1%2C2%2C3") {
		t.Fatalf("calls=%v", s.calls)
	}
	ver := pg457Map(t, pg457Map(t, r.env.Data)["verification"])
	if ver["expected"].(float64) != 3 || ver["moved"].(float64) != 3 || ver["skipped"].(float64) != 0 {
		t.Fatalf("ver=%v", ver)
	}
}

func TestPipelineGroups457MovePartialSkip(t *testing.T) {
	s := &pg457Server{members: map[string][]int{"0": {1, 2, 3}, "9": {}}, skip: map[int]bool{2: true}}
	pg457Setup(t, s)
	r := pg457Run(t, "pipeline", "groups", "move", "--pipeline-ids", "1,2,3", "--group-id", "9", "--yes")
	if r.code != 1 {
		t.Fatalf("partial move should exit 1: code=%d %s", r.code, r.raw)
	}
	ver := pg457Map(t, pg457Map(t, r.env.Data)["verification"])
	if ver["expected"].(float64) != 3 || ver["moved"].(float64) != 2 || ver["skipped"].(float64) != 1 {
		t.Fatalf("ver=%v", ver)
	}
	sk, _ := json.Marshal(ver["skipped_ids"])
	if string(sk) != `["2"]` {
		t.Fatalf("skipped_ids=%s", sk)
	}
	if !strings.Contains(r.raw, "resource-members") {
		t.Fatalf("missing hint: %s", r.raw)
	}
}

func TestPipelineGroups457MoveReadBackPages(t *testing.T) {
	var ungrouped []int
	for i := 1; i <= 75; i++ {
		ungrouped = append(ungrouped, i)
	}
	s := &pg457Server{members: map[string][]int{"0": ungrouped, "9": {}}}
	pg457Setup(t, s)
	r := pg457Run(t, "pipeline", "groups", "move", "--pipeline-ids", "70,75", "--group-id", "9", "--yes")
	if r.code != 0 || !r.env.OK {
		t.Fatalf("code=%d %s", r.code, r.raw)
	}
	gets := 0
	for _, c := range s.calls {
		if strings.HasPrefix(c, "GET ") {
			gets++
			if !strings.Contains(c, "perPage=30") {
				t.Fatalf("read-back perPage: %s", c)
			}
		}
	}
	if gets < 1 {
		t.Fatalf("no read-back: %v", s.calls)
	}
}

func TestPipelineGroups457MoveUngroup(t *testing.T) {
	s := &pg457Server{members: map[string][]int{"0": {}, "9": {1, 2}}, skip: map[int]bool{2: true}}
	pg457Setup(t, s)
	r := pg457Run(t, "pipeline", "groups", "move", "--pipeline-ids", "1,2", "--group-id", "0", "--yes")
	if r.code != 1 {
		t.Fatalf("code=%d %s", r.code, r.raw)
	}
	if !strings.Contains(s.calls[0], "groupId=0") {
		t.Fatalf("calls=%v", s.calls)
	}
	ver := pg457Map(t, pg457Map(t, r.env.Data)["verification"])
	if ver["target"] != "ungrouped" || ver["moved"].(float64) != 1 || ver["skipped"].(float64) != 1 {
		t.Fatalf("ver=%v", ver)
	}

	s2 := &pg457Server{members: map[string][]int{"0": {}, "9": {1, 2}}}
	pg457Setup(t, s2)
	r = pg457Run(t, "pipeline", "groups", "move", "--pipeline-ids", "1,2", "--group-id", "0", "--yes")
	if r.code != 0 {
		t.Fatalf("ungroup all ok: code=%d %s", r.code, r.raw)
	}
}

func TestPipelineGroups457MoveReadBackFails(t *testing.T) {
	s := &pg457Server{members: map[string][]int{"0": {1}, "9": {}}, readFail: true}
	pg457Setup(t, s)
	r := pg457Run(t, "pipeline", "groups", "move", "--pipeline-ids", "1", "--group-id", "9", "--yes")
	if r.code != 1 {
		t.Fatalf("code=%d %s", r.code, r.raw)
	}
	ver := pg457Map(t, pg457Map(t, r.env.Data)["verification"])
	if ver["unverified"] == nil || ver["read_back_error"] == nil {
		t.Fatalf("ver=%v", ver)
	}
}

func TestPipelineGroups457MovePermissionHint(t *testing.T) {
	s := &pg457Server{members: map[string][]int{}, joinFail: 403}
	pg457Setup(t, s)
	r := pg457Run(t, "pipeline", "groups", "move", "--pipeline-ids", "11,12", "--group-id", "9", "--yes")
	if r.code != 1 {
		t.Fatalf("code=%d %s", r.code, r.raw)
	}
	for _, want := range []string{"pipeline_group_permission", "resource-members list --resource-type pipeline --resource-id 11", "--resource-id 12"} {
		if !strings.Contains(r.raw, want) {
			t.Fatalf("missing %q: %s", want, r.raw)
		}
	}
	for _, c := range s.calls {
		if strings.HasPrefix(c, "GET ") {
			t.Fatalf("read-back after failed POST: %v", s.calls)
		}
	}
}

func TestPipelineGroups457MoveBadIDs(t *testing.T) {
	s := &pg457Server{members: map[string][]int{}}
	pg457Setup(t, s)
	for _, args := range [][]string{
		{"pipeline", "groups", "move", "--group-id", "9", "--yes"},
		{"pipeline", "groups", "move", "--pipeline-ids", "1,a", "--group-id", "9", "--yes"},
		{"pipeline", "groups", "move", "--pipeline-ids", "1", "--yes"},
		{"pipeline", "groups", "move", "--pipeline-ids", "1", "--group-id", "-1", "--yes"},
	} {
		r := pg457Run(t, args...)
		if r.code == 0 {
			t.Fatalf("expected failure for %v: %s", args, r.raw)
		}
	}
	if len(s.calls) != 0 {
		t.Fatalf("invalid input sent requests: %v", s.calls)
	}
}
