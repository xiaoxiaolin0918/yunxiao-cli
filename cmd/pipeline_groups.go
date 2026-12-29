package cmd

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/spf13/cobra"

	"github.com/yunxiao-cli/yunxiao/internal/client"
	"github.com/yunxiao-cli/yunxiao/internal/output"
	"github.com/yunxiao-cli/yunxiao/internal/risk"
	"github.com/yunxiao-cli/yunxiao/internal/zhiyi"
)

// Flow pipeline groups (#457).
//
// List groups:        GET  .../flow/.../pipelineGroups?perPage=30 (perPage <= 30; pagination in x-total / x-next-page)
// Pipelines in group: GET  .../flow/.../pipelineGroups/pipelines?groupId=<id> (groupId=0 = ungrouped)
// Move (join):        POST .../flow/.../pipelineGroups/join?pipelineIds=<csv>&groupId=<id> (query only; groupId=0 = remove from group)
//
// The path segment is camelCase "pipelineGroups"; "pipeline-groups" returns 404.
//
// Pitfalls sealed here:
//   - Batch join silently skips pipelines the caller cannot operate and still returns true.
//     move reads the target group back after the POST and reports expected / moved / skipped.
//   - NotHavePermissionToOperatePipelineGroupError can mean the caller lacks permission on a
//     pipeline (not on the group); the hint points at pipeline resource-members list.

const pipelineGroupMaxPerPage = 30

var pipelineGroupsCmd = &cobra.Command{
	Use:   "groups",
	Short: "Flow pipeline groups (pipelineGroups)",
	Long: "Flow pipeline groups (OpenAPI pipelineGroups, camelCase; pipeline-groups returns 404).\n\n" +
		"  yunxiao pipeline groups list [--page N] [--all]\n" +
		"  yunxiao pipeline groups pipelines --group-id <id>    # 0 = ungrouped\n" +
		"  yunxiao pipeline groups move --pipeline-ids 1,2,3 --group-id <id> --yes    # 0 = remove from group\n\n" +
		"Risk: list/pipelines=read; move=high-risk-write (needs --yes).\n" +
		"Creating a group (POST .../pipelineGroups?name=) is not wrapped yet (#457).",
}

func parsePipelineGroupID(flag, v string) (string, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return "", fmt.Errorf("missing required flag --%s", flag)
	}
	if !isDigits(v) {
		return "", fmt.Errorf("--%s must be a non-negative integer group id (0 = ungrouped), got %q", flag, v)
	}
	v = strings.TrimLeft(v, "0")
	if v == "" {
		v = "0"
	}
	return v, nil
}

func parsePipelineIDsCSV(s string) ([]string, error) {
	seen := map[string]bool{}
	var ids []string
	for _, p := range strings.Split(s, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if !isDigits(p) {
			return nil, fmt.Errorf("--pipeline-ids must be comma-separated numeric pipeline ids, got %q", p)
		}
		p = strings.TrimLeft(p, "0")
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		ids = append(ids, p)
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf("missing required flag --pipeline-ids (comma-separated pipeline ids)")
	}
	return ids, nil
}

func addPipelineGroupWarning(meta map[string]any, msg string) {
	switch existing := meta["warnings"].(type) {
	case []string:
		meta["warnings"] = append(existing, msg)
	case []any:
		meta["warnings"] = append(existing, msg)
	default:
		meta["warnings"] = []string{msg}
	}
}

// clampPipelineGroupPerPage enforces perPage <= 30 for pipelineGroups list calls.
func clampPipelineGroupPerPage(perPage int) (int, bool) {
	if perPage > pipelineGroupMaxPerPage {
		return pipelineGroupMaxPerPage, true
	}
	return perPage, false
}

var pipelineGroupsListCmd = &cobra.Command{
	Use:   "list",
	Short: "List pipeline groups",
	Long: "Risk: read\n" +
		"HTTP: GET .../flow/.../pipelineGroups?page&perPage (perPage max 30; pagination in x-total / x-next-page)\n\n" +
		"--per-page above 30 is clamped to 30. Use --all to follow every page (cap 50).\n" +
		"When meta.has_more is true, more groups exist beyond this page.",
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		page, _ := cmd.Flags().GetInt("page")
		perPage, _ := cmd.Flags().GetInt("per-page")
		all, _ := cmd.Flags().GetBool("all")
		c, _, err := mustClient()
		if err != nil {
			handleErr(err)
			return
		}
		path, err := c.FlowPath(cmd.Context(), "/pipelineGroups")
		if err != nil {
			handleErr(err)
			return
		}
		perPage, clamped := clampPipelineGroupPerPage(perPage)
		q := client.PageQuery(page, perPage)
		if all {
			if globalDryRun {
				handleErr(runReadAll(cmd.Context(), c, "GET", path, q, pipelineGroupMaxPerPage, map[string]any{"risk": risk.Read}, nil))
				return
			}
			base := map[string]string{}
			fetch := func(ctx context.Context, qq map[string]string) (any, http.Header, error) {
				var out any
				hdr, err := c.Do(ctx, "GET", path, qq, nil, &out)
				return out, hdr, err
			}
			res, err := client.ListAll(cmd.Context(), 1, pipelineGroupMaxPerPage, client.DefaultListAllMaxPages, base, fetch)
			if err != nil {
				handleErr(err)
				return
			}
			meta := map[string]any{"risk": risk.Read}
			for k, v := range res.Meta {
				meta[k] = v
			}
			if res.Truncated {
				addPipelineGroupWarning(meta, "stopped at the --all page cap; the list may be incomplete")
			}
			items := res.Items
			if items == nil {
				items = []any{}
			}
			handleErr(output.Success(items, meta))
			return
		}
		handleErr(runRead(cmd.Context(), c, "GET", path, q, nil, map[string]any{"risk": risk.Read}, func(out any, meta map[string]any) (any, map[string]any) {
			if clamped {
				addPipelineGroupWarning(meta, "--per-page above 30 is not supported by pipelineGroups (max 30); sent perPage=30 (#457)")
			}
			if hm, ok := meta["has_more"].(bool); ok && hm {
				addPipelineGroupWarning(meta, "more pipeline groups exist beyond this page; use --all or --page N (#457)")
			}
			return out, meta
		}))
	},
}

var pipelineGroupsPipelinesCmd = &cobra.Command{
	Use:   "pipelines",
	Short: "List pipelines in a pipeline group",
	Long: "Risk: read\n" +
		"HTTP: GET .../flow/.../pipelineGroups/pipelines?groupId=<id>\n\n" +
		"--group-id 0 lists ungrouped pipelines.\n" +
		"Optional filters: --name (pipelineName), --status-list (statusList),\n" +
		"--create-start-time / --create-end-time (createStartTime / createEndTime).\n" +
		"Use --all to follow every page.",
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		gidFlag, _ := cmd.Flags().GetString("group-id")
		gid, err := parsePipelineGroupID("group-id", gidFlag)
		if err != nil {
			handleErr(err)
			return
		}
		name, _ := cmd.Flags().GetString("name")
		statusList, _ := cmd.Flags().GetString("status-list")
		start, _ := cmd.Flags().GetString("create-start-time")
		end, _ := cmd.Flags().GetString("create-end-time")
		page, _ := cmd.Flags().GetInt("page")
		perPage, _ := cmd.Flags().GetInt("per-page")
		all, _ := cmd.Flags().GetBool("all")
		c, _, err := mustClient()
		if err != nil {
			handleErr(err)
			return
		}
		path, err := c.FlowPath(cmd.Context(), "/pipelineGroups/pipelines")
		if err != nil {
			handleErr(err)
			return
		}
		q := client.PageQuery(page, perPage)
		q["groupId"] = gid
		if s := strings.TrimSpace(name); s != "" {
			q["pipelineName"] = s
		}
		if s := strings.TrimSpace(statusList); s != "" {
			q["statusList"] = s
		}
		if s := strings.TrimSpace(start); s != "" {
			q["createStartTime"] = s
		}
		if s := strings.TrimSpace(end); s != "" {
			q["createEndTime"] = s
		}
		after := func(out any, meta map[string]any) (any, map[string]any) {
			meta["group_id"] = gid
			if gid == "0" {
				meta["group"] = "ungrouped"
			}
			return zhiyi.AttachPipelineURLs(out), meta
		}
		if all {
			handleErr(runReadAll(cmd.Context(), c, "GET", path, q, perPageForAll(perPage), map[string]any{"risk": risk.Read}, after))
			return
		}
		handleErr(runRead(cmd.Context(), c, "GET", path, q, nil, map[string]any{"risk": risk.Read}, after))
	},
}

func perPageForAll(perPage int) int {
	if perPage <= 0 {
		return 20
	}
	return perPage
}

// pipelineGroupMemberIDs reads every page of pipelineGroups/pipelines for groupID and
// returns the set of pipeline ids in it, plus whether the read was truncated.
func pipelineGroupMemberIDs(ctx context.Context, c *client.Client, path, groupID string) (map[string]bool, bool, error) {
	fetch := func(ctx context.Context, q map[string]string) (any, http.Header, error) {
		var out any
		hdr, err := c.Do(ctx, "GET", path, q, nil, &out)
		return out, hdr, err
	}
	res, err := client.ListAll(ctx, 1, pipelineGroupMaxPerPage, client.DefaultListAllMaxPages, map[string]string{"groupId": groupID}, fetch)
	if err != nil {
		return nil, false, err
	}
	ids := map[string]bool{}
	for _, it := range res.Items {
		m, ok := it.(map[string]any)
		if !ok {
			continue
		}
		if id := zhiyi.PipelineIDFromMap(m); id != "" {
			id = strings.TrimLeft(strings.TrimSpace(id), "0")
			ids[id] = true
		}
	}
	return ids, res.Truncated, nil
}

func pipelineGroupPermissionHint(ids []string) string {
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		parts = append(parts, "yunxiao pipeline resource-members list --resource-type pipeline --resource-id "+id)
	}
	return "NotHavePermissionToOperatePipelineGroupError can mean the caller lacks permission on a pipeline (permissions are per pipeline), not on the group; " +
		"check pipeline members (works even without read permission on the pipeline) with: " + strings.Join(parts, " ; ") +
		"; then retry move with only the pipelines you can operate (#457)"
}

func explainPipelineGroupMoveError(err error, ids []string) error {
	var ae *client.APIError
	if !errors.As(err, &ae) {
		return err
	}
	combined := ae.Body + " " + ae.Error()
	if strings.Contains(combined, "NotHavePermissionToOperatePipelineGroupError") || strings.Contains(combined, "NotHavePipelinePermission") || ae.Status == http.StatusForbidden {
		return &contextError{
			Context: "pipeline groups move",
			Hint:    pipelineGroupPermissionHint(ids),
			Subtype: "pipeline_group_permission",
			Err:     err,
		}
	}
	if ae.Status == http.StatusNotFound {
		return &contextError{
			Context: "pipeline groups move",
			Hint:    "HTTP 404: the pipelineGroups path is camelCase (.../pipelineGroups/join); check --group-id with: yunxiao pipeline groups list",
			Err:     err,
		}
	}
	return err
}

var pipelineGroupsMoveCmd = &cobra.Command{
	Use:   "move",
	Short: "Move pipelines into a pipeline group, or out of groups (high-risk-write)",
	Long: "Risk: high-risk-write (needs --yes; without it exit 10 and no request is sent)\n" +
		"HTTP: POST .../flow/.../pipelineGroups/join?pipelineIds=<csv>&groupId=<id> (query only, no body)\n\n" +
		"--group-id 0 removes the pipelines from their group (they become ungrouped).\n\n" +
		"Batch join silently skips pipelines the caller cannot operate and still returns true.\n" +
		"After the POST, move reads back GET .../pipelineGroups/pipelines?groupId=<target>\n" +
		"(all pages) and reports data.verification: expected (requested ids), moved (now in the\n" +
		"target group), skipped (not in the target group), plus unverified when the read-back failed.\n" +
		"Ids already in the target group before the move count as moved. When some ids are skipped\n" +
		"or unverified, the report is still printed and the exit code is 1.\n" +
		"Permission errors (NotHavePermissionToOperatePipelineGroupError) hint at\n" +
		"yunxiao pipeline resource-members list --resource-type pipeline --resource-id <id>.\n\n" +
		"  yunxiao pipeline groups move --pipeline-ids 1,2,3 --group-id <id> --dry-run\n" +
		"  yunxiao pipeline groups move --pipeline-ids 1,2,3 --group-id <id> --yes\n" +
		"  yunxiao pipeline groups move --pipeline-ids 1,2,3 --group-id 0 --yes",
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		idsFlag, _ := cmd.Flags().GetString("pipeline-ids")
		gidFlag, _ := cmd.Flags().GetString("group-id")
		if strings.TrimSpace(idsFlag) == "" {
			handleErr(fmt.Errorf("missing required flag --pipeline-ids (comma-separated pipeline ids)"))
			return
		}
		ids, err := parsePipelineIDsCSV(idsFlag)
		if err != nil {
			handleErr(err)
			return
		}
		gid, err := parsePipelineGroupID("group-id", gidFlag)
		if err != nil {
			handleErr(err)
			return
		}
		c, _, err := mustClient()
		if err != nil {
			handleErr(err)
			return
		}
		joinPath, err := c.FlowPath(cmd.Context(), "/pipelineGroups/join")
		if err != nil {
			handleErr(err)
			return
		}
		listPath, err := c.FlowPath(cmd.Context(), "/pipelineGroups/pipelines")
		if err != nil {
			handleErr(err)
			return
		}
		q := map[string]string{"pipelineIds": strings.Join(ids, ","), "groupId": gid}
		preview := c.Preview("POST", joinPath, q, nil)
		handleErr(runMutating("pipeline groups move", risk.HighRiskWrite, globalDryRun, globalYes, preview, func() error {
			var out any
			if _, err := c.Do(cmd.Context(), "POST", joinPath, q, nil, &out); err != nil {
				return explainPipelineGroupMoveError(err, ids)
			}
			ver := map[string]any{
				"group_id": gid,
				"expected": len(ids),
			}
			if gid == "0" {
				ver["target"] = "ungrouped"
				ver["note"] = "groupId=0 removes pipelines from their group; moved = ids found in the ungrouped list (groupId=0) after the move"
			} else {
				ver["target"] = "group"
			}
			meta := map[string]any{"risk": risk.HighRiskWrite, "pipeline_ids": ids, "group_id": gid}
			members, truncated, rerr := pipelineGroupMemberIDs(cmd.Context(), c, listPath, gid)
			bad := false
			if rerr != nil {
				ver["unverified"] = ids
				ver["read_back_error"] = rerr.Error()
				ver["verify_hint"] = "move POST returned, but the read-back failed; check with: yunxiao pipeline groups pipelines --group-id " + gid + " --all"
				addPipelineGroupWarning(meta, "move POST returned but read-back verification failed (#457)")
				bad = true
			} else {
				moved := []string{}
				skipped := []string{}
				for _, id := range ids {
					if members[id] {
						moved = append(moved, id)
					} else {
						skipped = append(skipped, id)
					}
				}
				ver["moved"] = len(moved)
				ver["skipped"] = len(skipped)
				ver["moved_ids"] = moved
				ver["skipped_ids"] = skipped
				if truncated {
					ver["read_back_truncated"] = true
					addPipelineGroupWarning(meta, "read-back stopped at the page cap; skipped ids may be incomplete (#457)")
				}
				if len(skipped) > 0 {
					ver["skipped_hint"] = "skipped ids are not in the target group after the move: the caller may lack permission on those pipelines, or the id does not exist; check with: yunxiao pipeline resource-members list --resource-type pipeline --resource-id <id>"
					addPipelineGroupWarning(meta, fmt.Sprintf("partial move: expected %d, moved %d, skipped %d (%s) (#457)", len(ids), len(moved), len(skipped), strings.Join(skipped, ",")))
					bad = true
				}
			}
			meta["verification"] = ver
			data := map[string]any{
				"result":       out,
				"verification": ver,
			}
			if err := output.Success(data, meta); err != nil {
				return err
			}
			if bad {
				return output.ExitError{Code: 1, Msg: "pipeline groups move: partial or unverified"}
			}
			return nil
		}))
	},
}

func init() {
	pipelineGroupsListCmd.Flags().Int("page", 1, "page")
	pipelineGroupsListCmd.Flags().Int("per-page", 30, "per page (API max 30)")
	pipelineGroupsListCmd.Flags().Bool("all", false, "follow all pages (perPage 30, max 50 pages)")

	pipelineGroupsPipelinesCmd.Flags().String("group-id", "", "pipeline group id (required; 0 = ungrouped)")
	pipelineGroupsPipelinesCmd.Flags().String("name", "", "pipeline name filter (pipelineName)")
	pipelineGroupsPipelinesCmd.Flags().String("status-list", "", "comma-separated status list (statusList)")
	pipelineGroupsPipelinesCmd.Flags().String("create-start-time", "", "createStartTime filter")
	pipelineGroupsPipelinesCmd.Flags().String("create-end-time", "", "createEndTime filter")
	pipelineGroupsPipelinesCmd.Flags().Int("page", 1, "page")
	pipelineGroupsPipelinesCmd.Flags().Int("per-page", 20, "per page")
	pipelineGroupsPipelinesCmd.Flags().Bool("all", false, "follow all pages")

	pipelineGroupsMoveCmd.Flags().String("pipeline-ids", "", "comma-separated pipeline ids (required)")
	pipelineGroupsMoveCmd.Flags().String("group-id", "", "target pipeline group id (required; 0 = remove from group)")

	pipelineGroupsCmd.AddCommand(pipelineGroupsListCmd, pipelineGroupsPipelinesCmd, pipelineGroupsMoveCmd)
	pipelineCmd.AddCommand(pipelineGroupsCmd)
}
