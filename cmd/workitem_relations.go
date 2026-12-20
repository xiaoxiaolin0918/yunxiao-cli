package cmd

import (
	"context"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"github.com/yunxiao-cli/yunxiao/internal/client"
	"github.com/yunxiao-cli/yunxiao/internal/risk"
	"github.com/yunxiao-cli/yunxiao/internal/zhiyi"
)

var workitemRelationsCmd = &cobra.Command{Use: "relations", Short: "Work item relation records"}

var workitemRelationsListCmd = &cobra.Command{
	Use:   "list",
	Short: "List relation records for a work item",
	Long: `Risk: read
HTTP: GET .../workitems/{id}/relationRecords?relationType=...

Relation types seen working in sandbox sims: ASSOCIATED, DEPEND_ON.
RELATED and PARENT_SUB often fail type constraints; for Task hierarchy prefer --parent-id on workitem create.

After listing, each record's resourceId is resolved via GET workitem (bounded concurrency)
and enriched best-effort with serial_number, subject, category/resourceType, and url
(using profile/item space). On resolve failure the original record is kept with resolve_error.

  yunxiao workitem relations list --id <id> --relation-type ASSOCIATED`,
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		id, _ := cmd.Flags().GetString("id")
		relType, _ := cmd.Flags().GetString("relation-type")
		if err := requireFlags("id", id, "relation-type", relType); err != nil {
			handleErr(err)
			return
		}
		c, _, err := mustClient()
		if err != nil {
			handleErr(err)
			return
		}
		path, err := c.ProjexPath(cmd.Context(), "/workitems/"+id+"/relationRecords")
		if err != nil {
			handleErr(err)
			return
		}
		q := map[string]string{"relationType": relType}
		handleErr(runRead(cmd.Context(), c, "GET", path, q, nil, map[string]any{"risk": risk.Read}, func(out any, meta map[string]any) (any, map[string]any) {
			space := profileSpaceID()
			out = zhiyi.EnrichRelationRecords(out, func(rid string) (map[string]any, error) {
				return fetchWorkItemMap(cmd.Context(), c, rid)
			}, space, 6)
			meta["enriched"] = true
			return out, meta
		}))
	},
}

var workitemRelationsCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create a relation between work items (write)",
	Long: `Risk: write
HTTP: POST .../workitems/{id}/relationRecords

Working relation-type values (sandbox): ASSOCIATED, DEPEND_ON.
RELATED / PARENT_SUB often return 不满足关系对应的类型约束.
Task→parent: use workitem create --parent-id instead of PARENT_SUB.

--id and --related-id accept internal ids or serials (e.g. ZYPT-6966). Serials are
resolved to the internal id via GET workitem before the write (same as mrs link
--work-item), also under --dry-run (read-only GET). The relationRecords API rejects
serials with 工作项id错误或不存在 (#430). If a serial cannot be resolved, the error
hint points to: yunxiao workitem get <serial>

  yunxiao workitem relations create --id <id> --related-id <rid> --relation-type ASSOCIATED --dry-run`,
	Run: func(cmd *cobra.Command, args []string) {
		runWorkitemRelationWrite(cmd, "workitem relations create", "POST")
	},
}

var workitemRelationsDeleteCmd = &cobra.Command{
	Use:   "delete",
	Short: "Delete a relation between work items (write)",
	Long: `Risk: write
HTTP: DELETE .../workitems/{id}/relationRecords (JSON body)

Use the same --relation-type as create (e.g. ASSOCIATED / DEPEND_ON).
--id and --related-id accept internal ids or serials (e.g. ZYPT-6966); serials are
resolved to the internal id via GET workitem before the write, also under --dry-run (#430).`,
	Run: func(cmd *cobra.Command, args []string) {
		runWorkitemRelationWrite(cmd, "workitem relations delete", "DELETE")
	},
}

func runWorkitemRelationWrite(cmd *cobra.Command, action, method string) {
	flagOrg(globalOrg)
	id, _ := cmd.Flags().GetString("id")
	related, _ := cmd.Flags().GetString("related-id")
	relType, _ := cmd.Flags().GetString("relation-type")
	if err := requireFlags("id", id, "related-id", related, "relation-type", relType); err != nil {
		handleErr(err)
		return
	}
	c, _, err := mustClient()
	if err != nil {
		handleErr(err)
		return
	}
	id, err = resolveRelationWorkitemID(cmd.Context(), c, "--id", id)
	if err != nil {
		handleErr(err)
		return
	}
	related, err = resolveRelationWorkitemID(cmd.Context(), c, "--related-id", related)
	if err != nil {
		handleErr(err)
		return
	}
	path, err := c.ProjexPath(cmd.Context(), "/workitems/"+id+"/relationRecords")
	if err != nil {
		handleErr(err)
		return
	}
	body := map[string]any{"relationType": relType, "workitemId": related}
	handleErr(runJSONMutating(cmd.Context(), c, action, risk.Write, method, path, nil, body, nil))
}

// resolveRelationWorkitemID (#430) turns a PREFIX-digits serial (e.g. ZYPT-6966)
// into the internal work item id; other identifiers pass through unchanged.
// Reuses looksLikeWorkitemSerial and zhiyi.InternalID (same GET as mrs link --work-item).
// Failures carry an actionable hint.
func resolveRelationWorkitemID(ctx context.Context, c *client.Client, flag, value string) (string, error) {
	value = strings.TrimSpace(value)
	if !looksLikeRelationWorkitemSerial(value) {
		return value, nil
	}
	inspect := "yunxiao workitem get " + value
	path, err := c.ProjexPath(ctx, "/workitems/"+value)
	if err != nil {
		return "", err
	}
	var item map[string]any
	if err := c.Get(ctx, path, nil, &item); err != nil {
		return "", &detailedError{
			Subtype: "serial_resolve_failed",
			Message: fmt.Sprintf("%s %s is a work item serial and could not be resolved to an internal id: %v", flag, value, err),
			Hint:    fmt.Sprintf("workitem relations needs the internal id; check the serial with: %s (its id field), then retry with that id", inspect),
			Details: map[string]any{"flag": flag, "serial": value},
		}
	}
	internal := zhiyi.InternalID(item)
	if internal == "" || looksLikeRelationWorkitemSerial(internal) {
		return "", &detailedError{
			Subtype: "serial_resolve_failed",
			Message: fmt.Sprintf("%s %s is a work item serial; GET workitem returned no internal id", flag, value),
			Hint:    fmt.Sprintf("read the internal id from: %s, then retry with that id", inspect),
			Details: map[string]any{"flag": flag, "serial": value},
		}
	}
	return internal, nil
}

// looksLikeRelationWorkitemSerial (#430) is the strict serial check used by relations
// create/delete: an uppercase project prefix (A-Z, digits, '_', at least one letter),
// '-', and digits, e.g. ZYPT-6966. Lowercase ids such as the test id "wi-1" are
// internal ids here and pass through unchanged (unlike looksLikeWorkitemSerial,
// which also accepts lowercase prefixes).
func looksLikeRelationWorkitemSerial(id string) bool {
	id = strings.TrimSpace(id)
	i := strings.LastIndex(id, "-")
	if i <= 0 || i == len(id)-1 {
		return false
	}
	prefix, num := id[:i], id[i+1:]
	for _, r := range num {
		if r < '0' || r > '9' {
			return false
		}
	}
	hasLetter := false
	for _, r := range prefix {
		switch {
		case r >= 'A' && r <= 'Z':
			hasLetter = true
		case (r >= '0' && r <= '9') || r == '_':
		default:
			return false
		}
	}
	return hasLetter
}
