package cmd

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/yunxiao-cli/yunxiao/internal/config"
	"github.com/yunxiao-cli/yunxiao/internal/output"
)

// #434 host groups: url, --all pagination, local --ids/uuid filter, get.

func hgFixture(n int) []map[string]any {
	out := make([]map[string]any, 0, n)
	for i := 1; i <= n; i++ {
		out = append(out, map[string]any{
			"id": 262300 + i, "uuid": fmt.Sprintf("uuid%02d", i), "name": fmt.Sprintf("hg-%d", i),
			"hostNum": 1, "hostInfos": nil,
		})
	}
	return out
}

// hgServer mimics live ListHostGroups: perPage>30 falls back to 10, ids ignored.
func hgServer(t *testing.T, total int, calls *[]string) *httptest.Server {
	t.Helper()
	all := hgFixture(total)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*calls = append(*calls, r.URL.Path+"?"+r.URL.RawQuery)
		if strings.HasPrefix(r.URL.Path, "") && strings.Contains(r.URL.Path, "/hostGroups/") {
			id := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
			for _, g := range all {
				if strconv.Itoa(g["id"].(int)) == id {
					g2 := map[string]any{}
					for k, v := range g {
						g2[k] = v
					}
					g2["hostInfos"] = []map[string]any{{"ip": "192.168.0.3", "status": "ok"}}
					_ = json.NewEncoder(w).Encode(g2)
					return
				}
			}
			w.WriteHeader(404)
			_, _ = w.Write([]byte(`{"errorCode":"InvalidHostGroup.NOTFOUND"}`))
			return
		}
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		if page <= 0 {
			page = 1
		}
		pp, _ := strconv.Atoi(r.URL.Query().Get("perPage"))
		if pp <= 0 || pp > 30 {
			pp = 10
		}
		start := (page - 1) * pp
		end := start + pp
		if start > total {
			start = total
		}
		if end > total {
			end = total
		}
		pages := (total + pp - 1) / pp
		next := page + 1
		if next > pages {
			next = pages
		}
		w.Header().Set("x-page", strconv.Itoa(page))
		w.Header().Set("x-per-page", strconv.Itoa(pp))
		w.Header().Set("x-total", strconv.Itoa(total))
		w.Header().Set("x-total-pages", strconv.Itoa(pages))
		w.Header().Set("x-next-page", strconv.Itoa(next))
		_ = json.NewEncoder(w).Encode(all[start:end])
	}))
	t.Cleanup(srv.Close)
	return srv
}

func hgEnv(t *testing.T, srv *httptest.Server) {
	t.Helper()
	t.Setenv(config.EnvAccessToken, "test-token-hg-434-not-real")
	t.Setenv(config.EnvOrganizationID, "org-hg-434")
	t.Setenv(config.EnvEdition, "central")
	t.Setenv(config.EnvAPIBaseURL, srv.URL)
	t.Setenv("YUNXIAO_PROFILE", "")
	resetStringFlags(t, pipelineHGListCmd, "name", "ids")
	resetStringFlags(t, pipelineHGGetCmd, "id")
	for _, name := range []string{"page", "per-page"} {
		f := pipelineHGListCmd.Flags().Lookup(name)
		_ = pipelineHGListCmd.Flags().Set(name, f.DefValue)
		f.Changed = false
	}
	f := pipelineHGListCmd.Flags().Lookup("all")
	_ = pipelineHGListCmd.Flags().Set("all", "false")
	f.Changed = false
	t.Cleanup(func() {
		_ = pipelineHGListCmd.Flags().Set("all", "false")
		pipelineHGListCmd.Flags().Lookup("all").Changed = false
	})
}

func hgRun(t *testing.T, args ...string) output.Envelope {
	t.Helper()
	stdout := withCmdJSONCapture(t)
	rootCmd.SetArgs(args)
	t.Cleanup(func() { rootCmd.SetArgs(nil) })
	dry := false
	for _, a := range args {
		if a == "--dry-run" {
			dry = true
		}
	}
	globalDryRun = dry
	err := rootCmd.Execute()
	var env output.Envelope
	if jerr := json.Unmarshal(stdout.Bytes(), &env); jerr != nil {
		t.Fatalf("json: %v exec=%v / %s", jerr, err, stdout.Bytes())
	}
	return env
}

func hgItems(t *testing.T, env output.Envelope) []map[string]any {
	t.Helper()
	raw, _ := json.Marshal(env.Data)
	var items []map[string]any
	if err := json.Unmarshal(raw, &items); err != nil {
		t.Fatalf("data: %v %s", err, raw)
	}
	return items
}

func TestHostGroupsListAddsConsoleURLAndWarnsHasMore(t *testing.T) {
	var calls []string
	srv := hgServer(t, 12, &calls)
	hgEnv(t, srv)
	env := hgRun(t, "pipeline", "host-groups", "list", "--per-page", "10")
	items := hgItems(t, env)
	if len(items) != 10 {
		t.Fatalf("n=%d", len(items))
	}
	if items[0]["url"] != "https://flow.aliyun.com/setting/deploy/262301" {
		t.Fatalf("url=%v", items[0]["url"])
	}
	w, _ := json.Marshal(env.Meta["warnings"])
	if !strings.Contains(string(w), "--all") {
		t.Fatalf("expected has_more warning, meta=%v", env.Meta)
	}
}

func TestHostGroupsListAllFollowsPages(t *testing.T) {
	var calls []string
	srv := hgServer(t, 65, &calls)
	hgEnv(t, srv)
	env := hgRun(t, "pipeline", "host-groups", "list", "--all")
	items := hgItems(t, env)
	if len(items) != 65 {
		t.Fatalf("n=%d calls=%v", len(items), calls)
	}
	if len(calls) != 3 {
		t.Fatalf("calls=%v", calls)
	}
	for _, c := range calls {
		if !strings.Contains(c, "perPage=30") {
			t.Fatalf("call=%s", c)
		}
	}
	if items[64]["url"] != "https://flow.aliyun.com/setting/deploy/262365" {
		t.Fatalf("url=%v", items[64]["url"])
	}
}

func TestHostGroupsListPerPageAboveMaxClamped(t *testing.T) {
	var calls []string
	srv := hgServer(t, 12, &calls)
	hgEnv(t, srv)
	env := hgRun(t, "pipeline", "host-groups", "list", "--per-page", "100")
	if len(hgItems(t, env)) != 12 {
		t.Fatalf("n=%d calls=%v", len(hgItems(t, env)), calls)
	}
	if len(calls) != 1 || !strings.Contains(calls[0], "perPage=30") {
		t.Fatalf("calls=%v", calls)
	}
	w, _ := json.Marshal(env.Meta["warnings"])
	if !strings.Contains(string(w), "max 30") {
		t.Fatalf("warnings=%s", w)
	}
}

func TestHostGroupsListIdsFilteredLocally(t *testing.T) {
	var calls []string
	srv := hgServer(t, 40, &calls)
	hgEnv(t, srv)
	// 262335 is on page 2 at perPage 30; uuid02 on page 1.
	env := hgRun(t, "pipeline", "host-groups", "list", "--ids", "262335,uuid02,999999")
	items := hgItems(t, env)
	if len(items) != 2 {
		t.Fatalf("n=%d items=%v", len(items), items)
	}
	got := map[string]bool{}
	for _, it := range items {
		got[hostGroupIDString(it["id"])] = true
		if it["url"] == nil {
			t.Fatalf("missing url %v", it)
		}
	}
	if !got["262335"] || !got["262302"] {
		t.Fatalf("got=%v", got)
	}
	f, _ := env.Meta["ids_filter"].(map[string]any)
	miss, _ := json.Marshal(f["missing"])
	if string(miss) != `["999999"]` {
		t.Fatalf("ids_filter=%v", f)
	}
}

func TestHostGroupsGetByID(t *testing.T) {
	var calls []string
	srv := hgServer(t, 12, &calls)
	hgEnv(t, srv)
	env := hgRun(t, "pipeline", "host-groups", "get", "--id", "262305")
	if !env.OK {
		t.Logf("ERR %+v", env.Error)
		t.Fatalf("%+v err=%v", env, env.Error)
	}
	raw, _ := json.Marshal(env.Data)
	var d map[string]any
	_ = json.Unmarshal(raw, &d)
	if d["url"] != "https://flow.aliyun.com/setting/deploy/262305" || env.Meta["url"] != d["url"] {
		t.Fatalf("url data=%v meta=%v", d["url"], env.Meta["url"])
	}
	if hi, _ := d["hostInfos"].([]any); len(hi) != 1 {
		t.Fatalf("hostInfos=%v", d["hostInfos"])
	}
	if len(calls) != 1 || !strings.HasSuffix(strings.Split(calls[0], "?")[0], "/hostGroups/262305") {
		t.Fatalf("calls=%v", calls)
	}
}

func TestHostGroupsGetByUUIDResolves(t *testing.T) {
	var calls []string
	srv := hgServer(t, 40, &calls)
	hgEnv(t, srv)
	env := hgRun(t, "pipeline", "host-groups", "get", "--id", "uuid35")
	if !env.OK {
		t.Logf("ERR %+v", env.Error)
		t.Fatalf("%+v err=%v", env, env.Error)
	}
	if env.Meta["resolved_from_uuid"] != "uuid35" {
		t.Fatalf("meta=%v", env.Meta)
	}
	last := calls[len(calls)-1]
	if !strings.Contains(last, "/hostGroups/262335") {
		t.Fatalf("calls=%v", calls)
	}
}

func TestHostGroupsGetDryRun(t *testing.T) {
	var calls []string
	srv := hgServer(t, 12, &calls)
	hgEnv(t, srv)
	env := hgRun(t, "pipeline", "host-groups", "get", "--id", "262305", "--dry-run")
	raw, _ := json.Marshal(env.Request)
	if !env.DryRun || !strings.Contains(string(raw), "/hostGroups/262305") || len(calls) != 0 {
		t.Fatalf("%+v calls=%v", env, calls)
	}
}

func TestHostGroupsListAllDryRun(t *testing.T) {
	var calls []string
	srv := hgServer(t, 12, &calls)
	hgEnv(t, srv)
	env := hgRun(t, "pipeline", "host-groups", "list", "--all", "--dry-run")
	raw, _ := json.Marshal(env.Request)
	if !env.DryRun || !strings.Contains(string(raw), "perPage=30") || len(calls) != 0 {
		t.Fatalf("%+v calls=%v", env, calls)
	}
}
