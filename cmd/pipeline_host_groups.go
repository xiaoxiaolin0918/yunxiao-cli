package cmd

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/yunxiao-cli/yunxiao/internal/client"
	"github.com/yunxiao-cli/yunxiao/internal/output"
	"github.com/yunxiao-cli/yunxiao/internal/risk"
)

// Flow host groups (#434).
//
// ListHostGroups: GET .../flow/.../hostGroups?name&ids&page&perPage
//   Official doc: perPage default 10, max 30. Live central edition (2026-12-20):
//   perPage > 30 silently falls back to 10; the ids query is ignored.
// GetHostGroup: GET .../flow/.../hostGroups/{id} (integer id only; uuid -> HTTP 400).
//   Returns hostInfos (ip / instanceName / status), which list leaves null.

const (
	hostGroupMaxPerPage     = 30
	hostGroupConsoleURLBase = "https://flow.aliyun.com/setting/deploy/"
)

func hostGroupIDString(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(t)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case int:
		return strconv.Itoa(t)
	case int64:
		return strconv.FormatInt(t, 10)
	default:
		return strings.TrimSpace(fmt.Sprint(t))
	}
}

func hostGroupConsoleURL(id string) string {
	id = strings.TrimSpace(id)
	if id == "" || id == "<nil>" {
		return ""
	}
	return hostGroupConsoleURLBase + url.PathEscape(id)
}

// attachHostGroupURLs adds url (Flow console) to each host group object.
func attachHostGroupURLs(data any) any {
	switch v := data.(type) {
	case []any:
		for i := range v {
			if m, ok := v[i].(map[string]any); ok {
				attachHostGroupURLs(m)
			}
		}
	case map[string]any:
		if _, isGroup := v["hostNum"]; isGroup || v["uuid"] != nil {
			if u := hostGroupConsoleURL(hostGroupIDString(v["id"])); u != "" {
				v["url"] = u
			}
			return v
		}
		for _, key := range []string{"items", "list", "data", "hostGroups"} {
			if inner, ok := v[key]; ok {
				v[key] = attachHostGroupURLs(inner)
			}
		}
	}
	return data
}

func addHostGroupWarning(meta map[string]any, msg string) {
	existing, _ := meta["warnings"].([]string)
	meta["warnings"] = append(existing, msg)
}

func splitHostGroupIDs(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func hostGroupMatches(m map[string]any, want []string) bool {
	id := hostGroupIDString(m["id"])
	uuid := hostGroupIDString(m["uuid"])
	for _, w := range want {
		if (id != "" && w == id) || (uuid != "" && strings.EqualFold(w, uuid)) {
			return true
		}
	}
	return false
}

// fetchAllHostGroups follows ListHostGroups pages (perPage 30) until complete.
func fetchAllHostGroups(ctx context.Context, c *client.Client, path string, base map[string]string) ([]any, map[string]any, error) {
	fetch := func(ctx context.Context, q map[string]string) (any, http.Header, error) {
		var out any
		hdr, err := c.Do(ctx, "GET", path, q, nil, &out)
		return out, hdr, err
	}
	res, err := client.ListAll(ctx, 1, hostGroupMaxPerPage, client.DefaultListAllMaxPages, base, fetch)
	if err != nil {
		return nil, nil, err
	}
	items := res.Items
	if items == nil {
		items = []any{}
	}
	return items, res.Meta, nil
}

func runHostGroupsList(cmd *cobra.Command) error {
	flagOrg(globalOrg)
	name, _ := cmd.Flags().GetString("name")
	ids, _ := cmd.Flags().GetString("ids")
	page, _ := cmd.Flags().GetInt("page")
	perPage, _ := cmd.Flags().GetInt("per-page")
	all, _ := cmd.Flags().GetBool("all")
	c, _, err := mustClient()
	if err != nil {
		return err
	}
	path, err := c.FlowPath(cmd.Context(), "/hostGroups")
	if err != nil {
		return err
	}
	want := splitHostGroupIDs(ids)
	q := map[string]string{}
	if name != "" {
		q["name"] = name
	}
	if ids != "" {
		q["ids"] = ids
	}
	if page > 0 {
		q["page"] = strconv.Itoa(page)
	}
	clamped := false
	if perPage > hostGroupMaxPerPage {
		perPage = hostGroupMaxPerPage
		clamped = true
	}
	if perPage > 0 {
		q["perPage"] = strconv.Itoa(perPage)
	}
	followAll := all || len(want) > 0

	if globalDryRun {
		if all {
			dq := map[string]string{}
			for k, v := range q {
				dq[k] = v
			}
			dq["page"] = "1"
			dq["perPage"] = strconv.Itoa(hostGroupMaxPerPage)
			return output.DryRunResult(string(risk.Read), c.Preview("GET", path, dq, nil))
		}
		return output.DryRunResult(string(risk.Read), c.Preview("GET", path, q, nil))
	}

	var out any
	meta := map[string]any{"risk": risk.Read}
	if followAll {
		base := map[string]string{}
		if name != "" {
			base["name"] = name
		}
		items, m, err := fetchAllHostGroups(cmd.Context(), c, path, base)
		if err != nil {
			return err
		}
		for k, v := range m {
			meta[k] = v
		}
		if len(want) > 0 {
			filtered := []any{}
			found := map[string]bool{}
			for _, it := range items {
				mm, ok := it.(map[string]any)
				if !ok || !hostGroupMatches(mm, want) {
					continue
				}
				filtered = append(filtered, it)
				found[hostGroupIDString(mm["id"])] = true
				found[strings.ToLower(hostGroupIDString(mm["uuid"]))] = true
			}
			var missing []string
			for _, w := range want {
				if !found[w] && !found[strings.ToLower(w)] {
					missing = append(missing, w)
				}
			}
			meta["ids_filter"] = map[string]any{
				"requested":  want,
				"matched":    len(filtered),
				"missing":    missing,
				"applied_by": "cli",
				"note":       "ListHostGroups ignored the ids query on the live central edition; the CLI follows all pages and filters by integer id or uuid locally.",
			}
			if len(missing) > 0 {
				addHostGroupWarning(meta, "host group ids/uuids not found: "+strings.Join(missing, ","))
			}
			items = filtered
		}
		out = items
	} else {
		var hdr http.Header
		hdr, err = c.Do(cmd.Context(), "GET", path, q, nil, &out)
		if err != nil {
			return err
		}
		meta = client.MetaWithPagination(meta, hdr)
		if hm, ok := meta["has_more"].(bool); ok && hm {
			addHostGroupWarning(meta, "more host groups exist beyond this page; use --all (or --page N) to see them (#434)")
		}
	}
	if clamped {
		addHostGroupWarning(meta, "--per-page above 30 is not supported by ListHostGroups (max 30; larger values fall back to 10); sent perPage=30")
	}
	out = attachHostGroupURLs(out)
	return output.Success(out, meta)
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

var pipelineHGGetCmd = &cobra.Command{
	Use:   "get",
	Short: "Get a host group with its hosts (hostInfos)",
	Long: "Risk: read\n" +
		"HTTP: GET .../flow/.../hostGroups/{id} (GetHostGroup)\n" +
		"--id accepts the integer id, or the uuid (resolved to the integer id via ListHostGroups, all pages).\n" +
		"Returns hostInfos (ip, instanceName, machineSn, status); list leaves hostInfos null.\n" +
		"data.url / meta.url: https://flow.aliyun.com/setting/deploy/{id} (#434).",
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		id, _ := cmd.Flags().GetString("id")
		id = strings.TrimSpace(id)
		if err := requireFlags("id", id); err != nil {
			handleErr(err)
			return
		}
		c, _, err := mustClient()
		if err != nil {
			handleErr(err)
			return
		}
		handleErr(runHostGroupsGet(cmd.Context(), c, id))
	},
}

func runHostGroupsGet(ctx context.Context, c *client.Client, id string) error {
	meta := map[string]any{"risk": risk.Read}
	numeric := id
	if !isDigits(id) {
		listPath, err := c.FlowPath(ctx, "/hostGroups")
		if err != nil {
			return err
		}
		if globalDryRun {
			return output.DryRunResult(string(risk.Read), c.Preview("GET", listPath, map[string]string{"page": "1", "perPage": strconv.Itoa(hostGroupMaxPerPage)}, nil))
		}
		items, _, err := fetchAllHostGroups(ctx, c, listPath, nil)
		if err != nil {
			return err
		}
		numeric = ""
		for _, it := range items {
			if m, ok := it.(map[string]any); ok && strings.EqualFold(hostGroupIDString(m["uuid"]), id) {
				numeric = hostGroupIDString(m["id"])
				break
			}
		}
		if numeric == "" {
			return fmt.Errorf("host group uuid %q not found in ListHostGroups", id)
		}
		meta["resolved_from_uuid"] = id
	}
	path, err := c.FlowPath(ctx, "/hostGroups/"+url.PathEscape(numeric))
	if err != nil {
		return err
	}
	if globalDryRun {
		return output.DryRunResult(string(risk.Read), c.Preview("GET", path, nil, nil))
	}
	var out any
	if _, err := c.Do(ctx, "GET", path, nil, nil, &out); err != nil {
		return err
	}
	out = attachHostGroupURLs(out)
	if m, ok := out.(map[string]any); ok {
		if u, ok := m["url"].(string); ok {
			meta["url"] = u
		}
	}
	return output.Success(out, meta)
}
