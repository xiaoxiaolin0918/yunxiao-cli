package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
	"github.com/yunxiao-cli/yunxiao/internal/client"
)

var codeupMrsLinkCmd = &cobra.Command{
	Use:   "link [work-item...]",
	Short: "Link work items to an existing merge request (write)",
	Long: `Risk: write
HTTP: POST .../workitems/{id}/extRelationRecords (category=codeupMergeRequest)

Links one or more work items to an existing Codeup MR via Projex extRelationRecords
(not UpdateChangeRequest). Idempotent: already-linked items are skipped.
Dry-run classifies using workitem extRelationRecords (businessId / bizId /
mergeRequestId / URL), not MR relatedWorkItems. Already-linked items are
omitted from to_link (#402). When every item is already linked, dry-run
request.body.alreadyLinked is boolean true (body.linked lists the IDs) and
the preview has no to_link. When only some are linked, already-linked IDs
are in a sibling already_linked array (snake_case) next to to_link; body is
only the POST relation payload and does not contain alreadyLinked.
meta.already_linked / meta.to_link are counts, not ID lists.
The alreadyLinked dry-run output has existed since CLI 0.16.17; the
reliable match on bizId / URL (so an existing link is detected) landed in
0.16.47 (#402). On 0.16.46 and earlier, dry-run could miss an existing link.

Real writes (mrs link, mrs update --work-item, and the post-create repair)
re-check extRelationRecords after a relation POST fails. If the work item is
linked anyway, the rejected POST was redundant and stderr prints
"note: work item <id> already linked; relationship is effective (...)".
Only items still missing after the re-check print
"warning: CreateWorkitemExtRelationRecord for <id> failed: ..." (#429).

Prefer --dry-run first. Work item refs may be serials (e.g. YXCLI-1) or internal ids;
each is resolved via workitem get before linking.

  yunxiao codeup mrs link --repo <alias|id> --local-id 125 --work-item YXCLI-1 --dry-run
  yunxiao codeup mrs link --repo <alias|id> --local-id 125 YXCLI-1 YXCLI-2`,
	Run: func(cmd *cobra.Command, args []string) {
		runMrsWorkItemLinkUnlink(cmd, args, false)
	},
}

var codeupMrsUnlinkCmd = &cobra.Command{
	Use:   "unlink [work-item...]",
	Short: "Unlink work items from an existing merge request (write)",
	Long: `Risk: write
HTTP: DELETE .../workitems/{id}/extRelationRecords/{relationRecordId}

Removes codeupMergeRequest extRelationRecords matching this MR. Idempotent:
already-unlinked items are skipped.

Prefer --dry-run first.

  yunxiao codeup mrs unlink --repo <alias|id> --local-id 125 --work-item YXCLI-1 --dry-run`,
	Run: func(cmd *cobra.Command, args []string) {
		runMrsWorkItemLinkUnlink(cmd, args, true)
	},
}

func runMrsWorkItemLinkUnlink(cmd *cobra.Command, args []string, unlink bool) {
	flagOrg(globalOrg)
	repo, _ := cmd.Flags().GetString("repo")
	localID, _ := cmd.Flags().GetString("local-id")
	workItemCSV, _ := cmd.Flags().GetString("work-item")
	if err := requireFlags("repo", repo, "local-id", localID); err != nil {
		handleErr(err)
		return
	}
	refs := collectWorkItemRefs(workItemCSV, args)
	if len(refs) == 0 {
		handleErr(fmt.Errorf("provide --work-item and/or work item args"))
		return
	}
	repositoryID, err := resolveCodeupRepo(repo)
	if err != nil {
		handleErr(err)
		return
	}
	c, _, err := mustClient()
	if err != nil {
		handleErr(err)
		return
	}
	resolved, err := resolveWorkItemsForMR(cmd.Context(), c, refs, "")
	if err != nil {
		handleErr(err)
		return
	}
	if unlink {
		handleErr(unlinkMRWorkItems(cmd.Context(), c, repositoryID, localID, resolved, globalDryRun))
		return
	}
	handleErr(linkMRWorkItems(cmd.Context(), c, repositoryID, localID, resolved, globalDryRun))
}

// runMrsUpdateWorkItemLinks is shared by mrs update --work-item (additive link).
func runMrsUpdateWorkItemLinks(cmd *cobra.Command, c *client.Client, repositoryID, localID string, refs []string) error {
	resolved, err := resolveWorkItemsForMR(cmd.Context(), c, refs, "")
	if err != nil {
		return err
	}
	return linkMRWorkItems(cmd.Context(), c, repositoryID, localID, resolved, globalDryRun)
}
