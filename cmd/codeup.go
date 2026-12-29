package cmd

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"github.com/yunxiao-cli/yunxiao/internal/client"
	"github.com/yunxiao-cli/yunxiao/internal/mrlink"
	"github.com/yunxiao-cli/yunxiao/internal/output"
	"github.com/yunxiao-cli/yunxiao/internal/risk"
	"github.com/yunxiao-cli/yunxiao/internal/zhiyi"
)

var codeupCmd = &cobra.Command{
	Use:   "codeup",
	Short: "Codeup repositories, branches, and merge requests",
	Long: `Codeup domain.

+shortcuts:
  yunxiao codeup +open-mrs [--repo <id|alias>]
  yunxiao codeup mrs +push-review-status --repo <id|alias> [--local-id <n>] [--all]
  yunxiao codeup mrs +create --repo <alias|id> --source <br> --title "…" [--work-item <SERIAL>] [--wip] [--reviewer <ids>]

Typed:
  yunxiao codeup repos list|get --repo <id|alias>
  yunxiao codeup branches list|get|create|delete --repo <id|alias>
  yunxiao codeup tags list|create|delete --repo <id|alias>
  yunxiao codeup protected-branches list|get|create|delete --repo <id|alias>
  yunxiao codeup files tree|get|create|update|delete --repo <id|alias>
  yunxiao codeup commits list --repo <id|alias> --ref <branch>
  yunxiao codeup mrs list|get|update|link|unlink|diffs|comments|labels|reviewers|create|merge|close|review|reopen
  yunxiao codeup compare --repo <id|alias> --from <ref> --to <ref>

--repo accepts (#125):
  - numeric repositoryId
  - profile.repositories alias (register: yunxiao profile repo-add <alias> <repo>)
  - org/repo or org/group/repo path — URL-encoded by the CLI (pass plain slashes, not %2F)
  - bare repo name — resolved by one read-only repos search when unique in the
    organization (ambiguous names list candidate ids; unknown names print a copyable
    "yunxiao profile repo-add" line)

Create MR / mrs +create / tags create|delete / protected-branches create|delete are high-risk-write: use --dry-run, then --yes after user confirms.`,
}

var codeupReposCmd = &cobra.Command{Use: "repos", Short: "Repositories"}
var codeupBranchesCmd = &cobra.Command{Use: "branches", Short: "Branches"}
var codeupMrsCmd = &cobra.Command{Use: "mrs", Short: "Merge requests (changeRequests)"}

var codeupReposListCmd = &cobra.Command{
	Use:   "list",
	Short: "List repositories",
	Long:  "Risk: read\nHTTP: GET .../repositories",
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		search, _ := cmd.Flags().GetString("search")
		page, _ := cmd.Flags().GetInt("page")
		perPage, _ := cmd.Flags().GetInt("per-page")
		c, _, err := mustClient()
		if err != nil {
			handleErr(err)
			return
		}
		path, err := c.CodeupPath(cmd.Context(), "/repositories")
		if err != nil {
			handleErr(err)
			return
		}
		q := map[string]string{
			"page":    strconv.Itoa(page),
			"perPage": strconv.Itoa(perPage),
		}
		if search != "" {
			q["search"] = search
		}
		handleErr(runRead(cmd.Context(), c, "GET", path, q, nil, map[string]any{"risk": risk.Read}, nil))
	},
}

var codeupBranchesListCmd = &cobra.Command{
	Use:   "list",
	Short: "List branches of a repository",
	Long:  "Risk: read\nHTTP: GET .../repositories/{repo}/branches",
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		repo, _ := cmd.Flags().GetString("repo")
		search, _ := cmd.Flags().GetString("search")
		page, _ := cmd.Flags().GetInt("page")
		perPage, _ := cmd.Flags().GetInt("per-page")
		if err := requireFlags("repo", repo); err != nil {
			handleErr(err)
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
		repoID := client.EncodeRepoID(repositoryID)
		path, err := c.CodeupPath(cmd.Context(), "/repositories/"+repoID+"/branches")
		if err != nil {
			handleErr(err)
			return
		}
		q := map[string]string{"page": strconv.Itoa(page), "perPage": strconv.Itoa(perPage)}
		if search != "" {
			q["search"] = search
		}
		handleErr(runRead(cmd.Context(), c, "GET", path, q, nil, map[string]any{"risk": risk.Read}, nil))
	},
}

var codeupMrsListCmd = &cobra.Command{
	Use:   "list",
	Short: "List merge requests",
	Long: `Risk: read
HTTP: GET .../changeRequests

WARNING (server-ignored params): Codeup list_change_requests may silently ignore
repositoryId and status. This command sends projectIds (via --repo) and lowercase
state (via --state). Do not rely on repositoryId/status filters on the raw API.

--source/--target filter MRs by exact sourceBranch/targetBranch name (#96). The
OpenAPI has no such query params, so filtering happens client-side after fetch:
meta.filtered_by = "client". Without --all only the current page is filtered
(matches on later pages stay hidden) — combine with --all for full coverage.
meta.total/has_more/page still describe the server response before filtering.
No matches → empty data list with ok:true.

Per-item injection (#132): each MR gets a CLI-computed "status" (push-review
lifecycle: newVersionState UNDER_DEV/UNDER_REVIEW/TO_BE_MERGED/CLOSED/MERGED, or
legacy state as fallback) and "wip" (true when UNDER_DEV / workInProgress; omitted
when the item carries no signal). Same convention as #94 latest: CLI-injected keys
overwrite same-named API fields; the legacy lowercase "state" is left untouched.
+open-mrs injects the same fields.

--status UNDER_DEV (client-side, #132): filters the returned items locally by the
injected status (the server may ignore a status param — see WARNING above), so it
is page-local unless combined with --all. The active filter is echoed in
meta.status_filter (+ status_filter_scope=client-side).

Use --all to follow pages via client.ListAll (cap 50).
Default order: newest first by update/create time. Client-side --sort applies within
the current page (or across collected pages with --all). Use --sort asc for oldest first.`,
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		state, _ := cmd.Flags().GetString("state")
		search, _ := cmd.Flags().GetString("search")
		statusFilter, _ := cmd.Flags().GetString("status")
		projectIDs, _ := cmd.Flags().GetString("repo")
		page, _ := cmd.Flags().GetInt("page")
		perPage, _ := cmd.Flags().GetInt("per-page")
		allPages, _ := cmd.Flags().GetBool("all")
		sortFlag, _ := cmd.Flags().GetString("sort")
		sourceBranch, _ := cmd.Flags().GetString("source")
		targetBranch, _ := cmd.Flags().GetString("target")
		c, _, err := mustClient()
		if err != nil {
			handleErr(err)
			return
		}
		path, err := c.CodeupPath(cmd.Context(), "/changeRequests")
		if err != nil {
			handleErr(err)
			return
		}
		q := map[string]string{"page": strconv.Itoa(page), "perPage": strconv.Itoa(perPage)}
		if state != "" {
			q["state"] = state
		}
		if search != "" {
			q["search"] = search
		}
		if projectIDs != "" {
			resolved, err := resolveCodeupRepo(projectIDs)
			if err != nil {
				handleErr(err)
				return
			}
			q["projectIds"] = resolved
		}
		after, err := afterSortByTime(sortFlag, func(out any, meta map[string]any) (any, map[string]any) {
			out, meta = enrichMrsList(statusFilter)(out, meta)
			if sourceBranch != "" || targetBranch != "" {
				out = filterMrsByBranch(out, sourceBranch, targetBranch)
				if meta == nil {
					meta = map[string]any{}
				}
				meta["filtered_by"] = "client"
			}
			return out, meta
		})
		if err != nil {
			handleErr(err)
			return
		}
		if allPages {
			handleErr(runReadAll(cmd.Context(), c, "GET", path, q, perPage, map[string]any{"risk": risk.Read}, after))
			return
		}
		handleErr(runRead(cmd.Context(), c, "GET", path, q, nil, map[string]any{"risk": risk.Read}, after))
	},
}
var codeupMrsCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create a merge request (high-risk-write)",
	Long: `Risk: high-risk-write

Requires --yes after explicit user confirmation. Prefer --dry-run first.

Success prints a brief summary (localId/title/status/url); pass --full for the raw MR object.

HTTP: POST .../repositories/{repo}/changeRequests

--reviewer accepts comma-separated userIds (OpenAPI reviewerUserIds), same as mrs +create.
--work-item accepts comma-separated serials (e.g. YXCLI-1) or internal ids; each is GETed before
create (abort if missing). Body workItemIds is a comma-separated string (OpenAPI). After create the CLI
verifies via workitem extRelationRecords, attempts repair if needed, and fails
(ok=false) if links remain missing.

  yunxiao codeup mrs create --repo <id> --source feat/x --target master \
    --title "feat: x" --reviewer <userId1,userId2> --dry-run`,
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		repo, _ := cmd.Flags().GetString("repo")
		source, _ := cmd.Flags().GetString("source")
		target, _ := cmd.Flags().GetString("target")
		title, _ := cmd.Flags().GetString("title")
		desc, _ := cmd.Flags().GetString("description")
		reviewer, _ := cmd.Flags().GetString("reviewer")
		workItemCSV, _ := cmd.Flags().GetString("work-item")
		sourceProjectID, _ := cmd.Flags().GetString("source-project-id")
		targetProjectID, _ := cmd.Flags().GetString("target-project-id")
		createFrom, _ := cmd.Flags().GetString("create-from")
		if err := requireFlags("repo", repo, "source", source, "target", target, "title", title); err != nil {
			handleErr(err)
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
		repoID := client.EncodeRepoID(repositoryID)
		// sourceProjectId/targetProjectId must be decimal digit strings (#366).
		if sourceProjectID == "" || targetProjectID == "" {
			idStr, err := resolveNumericProjectID(cmd.Context(), c, repositoryID)
			if err != nil {
				handleErr(err)
				return
			}
			if sourceProjectID == "" {
				sourceProjectID = idStr
			}
			if targetProjectID == "" {
				targetProjectID = idStr
			}
		}
		var resolvedWorkItems []mrlink.ResolvedWorkItem
		if refs := splitWorkItemRefs(workItemCSV); len(refs) > 0 {
			items, err := resolveWorkItemsForMR(cmd.Context(), c, refs, "")
			if err != nil {
				handleErr(err)
				return
			}
			resolvedWorkItems = items
		}
		workItemIDs := mrlink.InternalIDs(resolvedWorkItems)
		path, err := c.CodeupPath(cmd.Context(), "/repositories/"+repoID+"/changeRequests")
		if err != nil {
			handleErr(err)
			return
		}
		body := map[string]any{
			"title":           title,
			"sourceBranch":    source,
			"targetBranch":    target,
			"sourceProjectId": sourceProjectID,
			"targetProjectId": targetProjectID,
			"createFrom":      createFrom,
		}
		if desc != "" {
			body["description"] = desc
		}
		if ids := zhiyi.SplitUserIDs(reviewer); len(ids) > 0 {
			body["reviewerUserIds"] = ids
		}
		if csv := mrlink.WorkItemIDsCSV(workItemIDs); csv != "" {
			body["workItemIds"] = csv
		}
		if globalDryRun {
			handleErr(output.DryRunResult(string(risk.HighRiskWrite), c.Preview("POST", path, nil, body)))
			return
		}
		if err := risk.CheckHighRisk("codeup mrs create", globalYes); err != nil {
			handleErr(err)
			return
		}
		var out any
		if err := c.Post(cmd.Context(), path, body, &out); err != nil {
			handleErr(withWriteDedupeHint(err, mrsListSearchHint(repo, title)))
			return
		}
		meta := map[string]any{"risk": risk.HighRiskWrite}
		mrMap := zhiyi.StabilizeMergeRequest(zhiyi.UnwrapMergeRequestPayload(asStringMap(out)))
		zhiyi.EnrichMergeRequestMeta(meta, mrMap)
		if err := ensureMRWorkItemLinks(cmd.Context(), c, repositoryID, resolvedWorkItems, mrMap, meta); err != nil {
			handleErr(err)
			return
		}
		full, _ := cmd.Flags().GetBool("full")
		if full {
			handleErr(output.Success(mrMap, meta))
			return
		}
		handleErr(output.Success(zhiyi.BriefMergeRequest(mrMap), meta))
	},
}

var codeupOpenMrsShortcut = &cobra.Command{
	Use:   "+open-mrs",
	Short: "Shortcut: list opened merge requests",
	Long: `Risk: read
HTTP: GET .../changeRequests?state=opened

Per item: clickable "url" plus CLI-computed "status" (push-review lifecycle:
UNDER_DEV/UNDER_REVIEW/TO_BE_MERGED/CLOSED/MERGED from newVersionState, legacy
state as fallback) and "wip" (true when UNDER_DEV / workInProgress; omitted when
no signal) — #132. UNDER_DEV = 开发中 (push-review WIP): mrs merge is blocked
until WIP is canceled in the web UI (#124); see mrs +push-review-status for
ahead/behind/merge-requirements.`,
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		search, _ := cmd.Flags().GetString("search")
		projectIDs, _ := cmd.Flags().GetString("repo")
		page, _ := cmd.Flags().GetInt("page")
		perPage, _ := cmd.Flags().GetInt("per-page")
		c, _, err := mustClient()
		if err != nil {
			handleErr(err)
			return
		}
		path, err := c.CodeupPath(cmd.Context(), "/changeRequests")
		if err != nil {
			handleErr(err)
			return
		}
		q := map[string]string{"page": strconv.Itoa(page), "perPage": strconv.Itoa(perPage), "state": "opened"}
		if search != "" {
			q["search"] = search
		}
		if projectIDs != "" {
			resolved, err := resolveCodeupRepo(projectIDs)
			if err != nil {
				handleErr(err)
				return
			}
			q["projectIds"] = resolved
		}
		handleErr(runRead(cmd.Context(), c, "GET", path, q, nil, map[string]any{"risk": risk.Read}, enrichMrsList("")))
	},
}

var codeupReposGetCmd = &cobra.Command{
	Use:   "get",
	Short: "Get a repository",
	Long:  "Risk: read\nHTTP: GET .../codeup/.../repositories/{id}\nSource: getRepositoryFunc",
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		repo, _ := cmd.Flags().GetString("repo")
		if err := requireFlags("repo", repo); err != nil {
			handleErr(err)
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
		path, err := c.CodeupPath(cmd.Context(), "/repositories/"+client.EncodeRepoID(repositoryID))
		if err != nil {
			handleErr(err)
			return
		}
		handleErr(runRead(cmd.Context(), c, "GET", path, nil, nil, map[string]any{"risk": risk.Read}, nil))
	},
}

var codeupBranchesGetCmd = &cobra.Command{
	Use:   "get",
	Short: "Get a branch",
	Long:  "Risk: read\nHTTP: GET .../repositories/{repo}/branches/{branch}",
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		repo, _ := cmd.Flags().GetString("repo")
		branch, _ := cmd.Flags().GetString("branch")
		if err := requireFlags("repo", repo, "branch", branch); err != nil {
			handleErr(err)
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
		path, err := c.CodeupPath(cmd.Context(), "/repositories/"+client.EncodeRepoID(repositoryID)+"/branches/"+client.EncodeFilePath(branch))
		if err != nil {
			handleErr(err)
			return
		}
		handleErr(runRead(cmd.Context(), c, "GET", path, nil, nil, map[string]any{"risk": risk.Read}, nil))
	},
}

var codeupBranchesCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create a branch (high-risk-write)",
	Long:  "Risk: high-risk-write\nHTTP: POST .../repositories/{repo}/branches?branch=&ref=\nSource: createBranchFunc (query params, not body)",
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		repo, _ := cmd.Flags().GetString("repo")
		branch, _ := cmd.Flags().GetString("branch")
		ref, _ := cmd.Flags().GetString("ref")
		if err := requireFlags("repo", repo, "branch", branch, "ref", ref); err != nil {
			handleErr(err)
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
		path, err := c.CodeupPath(cmd.Context(), "/repositories/"+client.EncodeRepoID(repositoryID)+"/branches")
		if err != nil {
			handleErr(err)
			return
		}
		q := map[string]string{"branch": branch, "ref": ref}
		handleErr(runJSONMutating(cmd.Context(), c, "codeup branches create", risk.HighRiskWrite, "POST", path, q, nil, nil))
	},
}

var codeupBranchesDeleteCmd = &cobra.Command{
	Use:   "delete",
	Short: "Delete a branch (high-risk-write)",
	Long:  "Risk: high-risk-write\nHTTP: DELETE .../repositories/{repo}/branches/{branch}\nSource: deleteBranchFunc",
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		repo, _ := cmd.Flags().GetString("repo")
		branch, _ := cmd.Flags().GetString("branch")
		if err := requireFlags("repo", repo, "branch", branch); err != nil {
			handleErr(err)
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
		path, err := c.CodeupPath(cmd.Context(), "/repositories/"+client.EncodeRepoID(repositoryID)+"/branches/"+client.EncodeFilePath(branch))
		if err != nil {
			handleErr(err)
			return
		}
		handleErr(runJSONMutating(cmd.Context(), c, "codeup branches delete", risk.HighRiskWrite, "DELETE", path, nil, nil, nil))
	},
}

var codeupFilesCmd = &cobra.Command{Use: "files", Short: "Repository files"}
var codeupCommitsCmd = &cobra.Command{Use: "commits", Short: "Repository commits"}

var codeupFilesTreeCmd = &cobra.Command{
	Use:   "tree",
	Short: "List repository file tree",
	Long:  "Risk: read\nHTTP: GET .../repositories/{repo}/files/tree",
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		repo, _ := cmd.Flags().GetString("repo")
		pathArg, _ := cmd.Flags().GetString("path")
		ref, _ := cmd.Flags().GetString("ref")
		typ, _ := cmd.Flags().GetString("type")
		if err := requireFlags("repo", repo); err != nil {
			handleErr(err)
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
		repoID := client.EncodeRepoID(repositoryID)
		path, err := c.CodeupPath(cmd.Context(), "/repositories/"+repoID+"/files/tree")
		if err != nil {
			handleErr(err)
			return
		}
		q := map[string]string{}
		if pathArg != "" {
			q["path"] = pathArg
		}
		if ref != "" {
			q["ref"] = ref
		}
		if typ != "" {
			q["type"] = typ
		}
		handleErr(runRead(cmd.Context(), c, "GET", path, q, nil, map[string]any{"risk": risk.Read}, nil))
	},
}

var codeupFilesGetCmd = &cobra.Command{
	Use:   "get",
	Short: "Get file blob content",
	Long:  "Risk: read\nHTTP: GET .../repositories/{repo}/files/{path}",
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		repo, _ := cmd.Flags().GetString("repo")
		filePath, _ := cmd.Flags().GetString("path")
		ref, _ := cmd.Flags().GetString("ref")
		if err := requireFlags("repo", repo, "path", filePath, "ref", ref); err != nil {
			handleErr(err)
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
		repoID := client.EncodeRepoID(repositoryID)
		encPath := client.EncodeFilePath(filePath)
		path, err := c.CodeupPath(cmd.Context(), "/repositories/"+repoID+"/files/"+encPath)
		if err != nil {
			handleErr(err)
			return
		}
		q := map[string]string{"ref": ref}
		handleErr(runRead(cmd.Context(), c, "GET", path, q, nil, map[string]any{"risk": risk.Read}, nil))
	},
}

var codeupFilesCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create a file in a repository (high-risk-write)",
	Long:  "Risk: high-risk-write\nHTTP: POST .../repositories/{repo}/files",
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		repo, _ := cmd.Flags().GetString("repo")
		filePath, _ := cmd.Flags().GetString("path")
		branch, _ := cmd.Flags().GetString("branch")
		msg, _ := cmd.Flags().GetString("message")
		encoding, _ := cmd.Flags().GetString("encoding")
		contentFlag, _ := cmd.Flags().GetString("content")
		contentFile, _ := cmd.Flags().GetString("content-file")
		if err := requireFlags("repo", repo, "path", filePath, "branch", branch, "message", msg); err != nil {
			handleErr(err)
			return
		}
		repositoryID, err := resolveCodeupRepo(repo)
		if err != nil {
			handleErr(err)
			return
		}
		content, err := readContentInput(contentFlag, contentFile)
		if err != nil {
			handleErr(err)
			return
		}
		c, _, err := mustClient()
		if err != nil {
			handleErr(err)
			return
		}
		repoID := client.EncodeRepoID(repositoryID)
		path, err := c.CodeupPath(cmd.Context(), "/repositories/"+repoID+"/files")
		if err != nil {
			handleErr(err)
			return
		}
		body := map[string]any{
			"branch":        branch,
			"filePath":      filePath,
			"content":       content,
			"commitMessage": msg,
			"encoding":      encoding,
		}
		handleErr(runJSONMutating(cmd.Context(), c, "codeup files create", risk.HighRiskWrite, "POST", path, nil, body, nil))
	},
}

var codeupFilesUpdateCmd = &cobra.Command{
	Use:   "update",
	Short: "Update a file in a repository (high-risk-write)",
	Long:  "Risk: high-risk-write\nHTTP: PUT .../repositories/{repo}/files/{path}",
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		repo, _ := cmd.Flags().GetString("repo")
		filePath, _ := cmd.Flags().GetString("path")
		branch, _ := cmd.Flags().GetString("branch")
		msg, _ := cmd.Flags().GetString("message")
		encoding, _ := cmd.Flags().GetString("encoding")
		contentFlag, _ := cmd.Flags().GetString("content")
		contentFile, _ := cmd.Flags().GetString("content-file")
		if err := requireFlags("repo", repo, "path", filePath, "branch", branch, "message", msg); err != nil {
			handleErr(err)
			return
		}
		repositoryID, err := resolveCodeupRepo(repo)
		if err != nil {
			handleErr(err)
			return
		}
		content, err := readContentInput(contentFlag, contentFile)
		if err != nil {
			handleErr(err)
			return
		}
		c, _, err := mustClient()
		if err != nil {
			handleErr(err)
			return
		}
		repoID := client.EncodeRepoID(repositoryID)
		encPath := client.EncodeFilePath(filePath)
		path, err := c.CodeupPath(cmd.Context(), "/repositories/"+repoID+"/files/"+encPath)
		if err != nil {
			handleErr(err)
			return
		}
		body := map[string]any{
			"branch":        branch,
			"content":       content,
			"commitMessage": msg,
			"encoding":      encoding,
		}
		handleErr(runJSONMutating(cmd.Context(), c, "codeup files update", risk.HighRiskWrite, "PUT", path, nil, body, nil))
	},
}

var codeupFilesDeleteCmd = &cobra.Command{
	Use:   "delete",
	Short: "Delete a file in a repository (high-risk-write)",
	Long:  "Risk: high-risk-write\nHTTP: DELETE .../repositories/{repo}/files/{path}",
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		repo, _ := cmd.Flags().GetString("repo")
		filePath, _ := cmd.Flags().GetString("path")
		branch, _ := cmd.Flags().GetString("branch")
		msg, _ := cmd.Flags().GetString("message")
		if err := requireFlags("repo", repo, "path", filePath, "branch", branch, "message", msg); err != nil {
			handleErr(err)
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
		repoID := client.EncodeRepoID(repositoryID)
		encPath := client.EncodeFilePath(filePath)
		path, err := c.CodeupPath(cmd.Context(), "/repositories/"+repoID+"/files/"+encPath)
		if err != nil {
			handleErr(err)
			return
		}
		q := map[string]string{"branch": branch, "commitMessage": msg}
		handleErr(runJSONMutating(cmd.Context(), c, "codeup files delete", risk.HighRiskWrite, "DELETE", path, q, nil, nil))
	},
}

var codeupCommitsListCmd = &cobra.Command{
	Use:   "list",
	Short: "List commits on a ref",
	Long:  "Risk: read\nHTTP: GET .../repositories/{repo}/commits\n\nDefault order: newest first by commit time. Client-side --sort applies within the current page. Use --sort asc for oldest first.",
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		repo, _ := cmd.Flags().GetString("repo")
		ref, _ := cmd.Flags().GetString("ref")
		search, _ := cmd.Flags().GetString("search")
		pathArg, _ := cmd.Flags().GetString("path")
		page, _ := cmd.Flags().GetInt("page")
		perPage, _ := cmd.Flags().GetInt("per-page")
		sortFlag, _ := cmd.Flags().GetString("sort")
		if err := requireFlags("repo", repo, "ref", ref); err != nil {
			handleErr(err)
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
		repoID := client.EncodeRepoID(repositoryID)
		path, err := c.CodeupPath(cmd.Context(), "/repositories/"+repoID+"/commits")
		if err != nil {
			handleErr(err)
			return
		}
		q := client.PageQuery(page, perPage)
		q["refName"] = ref
		if search != "" {
			q["search"] = search
		}
		if pathArg != "" {
			q["path"] = pathArg
		}
		after, err := afterSortByTime(sortFlag, nil)
		if err != nil {
			handleErr(err)
			return
		}
		handleErr(runRead(cmd.Context(), c, "GET", path, q, nil, map[string]any{"risk": risk.Read}, after))
	},
}

var codeupMrsMergeCmd = &cobra.Command{
	Use:   "merge",
	Short: "Merge a merge request (high-risk-write)",
	Long: `Risk: high-risk-write
HTTP: POST .../changeRequests/{localId}/merge

Merge precheck (#130): before the POST (and also under --dry-run, read-only) the
CLI GETs the MR detail once and verifies merge-method / status consistency:
terminal status (MERGED / CLOSED), conflictCheckStatus HAS_CONFLICT / CHECKING,
mergeable=false, and --merge-type against the repo's enabled merge methods when
the payload exposes them (mergeTypes / supportedMergeTypes / mergeSetting, or
supportMergeFastForwardOnly=false for ff-only). A failed check exits 1 with a
structured error (mr_already_merged / mr_closed / mr_conflict /
mr_conflict_checking / mr_not_mergeable / merge_type_not_supported) and an
actionable hint instead of an undefined server 405; nothing is POSTed. Passing
checks attach meta.precheck (dry-run: request.precheck). If the detail GET
fails, the merge is refused (fail closed). Without --yes the confirmation gate
still trips first (exit 10 confirmation_required) and no request is sent.

On an API error from the POST itself the CLI GETs the MR once and enriches
the error (#124 + #127): subtype merge_rejected, error.details with current_status,
state_gap, suggested_actions, diagnose.source, and error.details.mr (status/wip/ahead/
behind/mergeable/todo/url), plus an actionable hint. A 405 SYSTEM_FORBIDDEN_ERROR
on a push-review MR usually means status UNDER_DEV (开发中/WIP) — there is no
OpenAPI to cancel WIP (UpdateChangeRequest only edits title/description); cancel
it in the Codeup web UI (MR page → 更多(…) → 取消 WIP), then retry. Track WIP
MRs with: yunxiao codeup mrs +push-review-status --repo <r>.

--ensure-approved (#408) is optional and off by default. After precheck passes
and --yes, it aligns with the web merge path. PASS is always submitted by the
current login account; whether a PASS is needed depends only on whether that
account already PASSed, or the MR is already TO_BE_MERGED. --reviewer only
chooses who is added as a reviewer — it does not submit PASS and cannot bypass
the author-cannot-self-review rule. If --reviewer differs from the current
account and a PASS is still required, the current account is also added to the
reviewer list. Missing reviewers are added first via reviewers add; already a reviewer / already
PASS is idempotent. --dry-run prints request.ensure_approved.steps
(action reviewers_add / review_pass, status will_run / skip_*) and writes
nothing. If the current account is the MR author and a PASS is still required,
the command refuses with subtype review_as_author even when --reviewer is set,
and does not merge. Optional --reviewer <userId> is only valid together with
--ensure-approved.

A merge POST that still fails is classified: approval_gate (subtype
merge_rejected, e.g. WIP / 该状态下的评审不允许合并) vs push_permission
(subtype merge_push_permission, e.g. 403 无权限推送 / protected branch).
When the merge POST is rejected because the repository does not support the
requested merge method (HTTP 403 SYSTEM_FORBIDDEN_ERROR, errorDescription such as
不支持ff-only合并方式), hint and error.details.suggested_actions offer the other
--merge-type values (no-fast-forward first) instead of repeating the failed one.
supportMergeFastForwardOnly=true in mrs get does not guarantee ff-only is accepted (#449).

The CLI does not bypass branch protection. Existing precheck refusals
(MERGED / CLOSED / conflict / mergeable=false / unsupported merge-type) stay.`,
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		repo, _ := cmd.Flags().GetString("repo")
		localID, _ := cmd.Flags().GetString("local-id")
		mergeType, _ := cmd.Flags().GetString("merge-type")
		mergeMessage, _ := cmd.Flags().GetString("message")
		removeSource, _ := cmd.Flags().GetBool("remove-source-branch")
		ensureApproved, _ := cmd.Flags().GetBool("ensure-approved")
		reviewer, _ := cmd.Flags().GetString("reviewer")
		reviewer = strings.TrimSpace(reviewer)
		if reviewer != "" && !ensureApproved {
			handleErr(fmt.Errorf("--reviewer is only valid together with --ensure-approved"))
			return
		}
		if err := requireFlags("repo", repo, "local-id", localID, "merge-type", mergeType); err != nil {
			handleErr(err)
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
		repoID := client.EncodeRepoID(repositoryID)
		path, err := c.CodeupPath(cmd.Context(), "/repositories/"+repoID+"/changeRequests/"+localID+"/merge")
		if err != nil {
			handleErr(err)
			return
		}
		normalizedMergeType := zhiyi.NormalizeMergeType(mergeType)
		if normalizedMergeType == "" {
			normalizedMergeType = mergeType
		}
		body := map[string]any{"mergeType": normalizedMergeType}
		if mergeMessage != "" {
			body["mergeMessage"] = mergeMessage
		}
		if removeSource {
			body["removeSourceBranch"] = true
		}
		rp := c.Preview("POST", path, nil, body)
		if globalDryRun {
			// Read-only precheck GET even in dry-run (#130): the preview shows
			// whether the merge would pass before the user confirms anything.
			pre, perr := precheckMrsMerge(cmd.Context(), c, repoID, localID, mergeType)
			if perr != nil {
				handleErr(perr)
				return
			}
			preview := requestPreviewWithPrecheck{RequestPreview: rp, Precheck: pre}
			if ensureApproved {
				plan, eerr := planEnsureApprovedFromAPI(cmd.Context(), c, repo, repositoryID, localID, reviewer)
				if eerr != nil {
					handleErr(eerr)
					return
				}
				preview.EnsureApproved = plan.asMap()
			}
			handleErr(output.DryRunResult(string(risk.HighRiskWrite), preview))
			return
		}
		// Gate first (exit 10 without --yes, unchanged), then precheck + merge
		// inside the exec step: the POST only runs after the precheck passes
		// (#130), and a failing POST is enriched with structured merge_rejected diagnostics (#124/#127).
		handleErr(runMrsMerge(cmd.Context(), c, repo, repositoryID, localID, path, body, mergeType, rp, ensureApproved, reviewer))
	},
}

var codeupMrsCloseCmd = &cobra.Command{
	Use:   "close",
	Short: "Close a merge request (high-risk-write)",
	Long: `Risk: high-risk-write
HTTP: POST .../changeRequests/{localId}/close

Close precheck (#454): before the POST (and under --dry-run) the CLI GETs the
MR detail once. status MERGED or CLOSED is refused locally with a structured
subtype (mr_already_merged / mr_closed) and a Chinese next step, and the close
POST is not sent. A failed detail GET fails closed. A passing check attaches
meta.precheck (dry-run: request.precheck), including mr_status. Without --yes
the confirmation gate still runs first (exit 10, no request).`,
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		repo, _ := cmd.Flags().GetString("repo")
		localID, _ := cmd.Flags().GetString("local-id")
		if err := requireFlags("repo", repo, "local-id", localID); err != nil {
			handleErr(err)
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
		repoID := client.EncodeRepoID(repositoryID)
		path, err := c.CodeupPath(cmd.Context(), "/repositories/"+repoID+"/changeRequests/"+localID+"/close")
		if err != nil {
			handleErr(err)
			return
		}
		rp := c.Preview("POST", path, nil, nil)
		if globalDryRun {
			// Read-only precheck GET even in dry-run (#454).
			pre, perr := precheckMrsClose(cmd.Context(), c, repoID, localID)
			if perr != nil {
				handleErr(perr)
				return
			}
			handleErr(output.DryRunResult(string(risk.HighRiskWrite), requestPreviewWithPrecheck{RequestPreview: rp, Precheck: pre}))
			return
		}
		// Gate first (exit 10 without --yes), then precheck + close POST (#454).
		handleErr(runMrsClose(cmd.Context(), c, repoID, localID, path, rp))
	},
}

var codeupMrsReviewCmd = &cobra.Command{
	Use:   "review",
	Short: "Submit an MR review opinion (high-risk-write)",
	Long: `Risk: high-risk-write
HTTP: POST .../changeRequests/{localId}/review
Opinion: PASS | NOT_PASS

Author self-review (#395): before the POST the CLI GETs the MR and
/platform/user; if author.userId matches the current user it refuses locally
with subtype review_as_author and suggested_actions (mrs reviewers add / switch
identity) — Codeup rejects "can not submit review opinion as the author".
--dry-run still runs that read-only precheck (request.precheck). A 403 with the
same platform wording is enriched the same way even when precheck was skipped.`,
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		repo, _ := cmd.Flags().GetString("repo")
		localID, _ := cmd.Flags().GetString("local-id")
		opinion, _ := cmd.Flags().GetString("opinion")
		comment, _ := cmd.Flags().GetString("comment")
		if err := requireFlags("repo", repo, "local-id", localID, "opinion", opinion); err != nil {
			handleErr(err)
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
		repoID := client.EncodeRepoID(repositoryID)
		path, err := c.CodeupPath(cmd.Context(), "/repositories/"+repoID+"/changeRequests/"+localID+"/review")
		if err != nil {
			handleErr(err)
			return
		}
		body := map[string]any{"reviewOpinion": opinion}
		if comment != "" {
			body["reviewComment"] = comment
		}
		rp := c.Preview("POST", path, nil, body)
		if globalDryRun {
			pre, perr := precheckMrsReview(cmd.Context(), c, repo, repositoryID, localID)
			if perr != nil {
				handleErr(perr)
				return
			}
			handleErr(output.DryRunResult(string(risk.HighRiskWrite), requestPreviewWithPrecheck{RequestPreview: rp, Precheck: pre}))
			return
		}
		handleErr(runMrsReview(cmd.Context(), c, repo, repositoryID, localID, path, body, rp))
	},
}

var codeupMrsGetCmd = &cobra.Command{
	Use:   "get",
	Short: "Get a merge request by local id; summary by default, --full for raw",
	Long: `Risk: read
HTTP: GET .../changeRequests/{localId}

Normalizes OpenAPI status into state (alias) for scripts and adds wip (true when status is UNDER_DEV, the push-review WIP state that blocks merges, #132).

Output views (#130; exactly one of):
  (default) / --summary  brief fields (localId/title/status/state/wip/detailUrl/url)
                       plus the "can it merge?" set: mergeable, conflictCheckStatus,
                       checkList (incl. requirementRuleItems), supportMergeFastForwardOnly,
                       allRequirementsPass, ahead, behind, sourceBranch/targetBranch, non-null comment counts, and reviewers as
                       [{name, opinion}] (reviewOpinionStatus). When GetChangeRequest
                       actually returns related work items, a compact relatedWorkItems
                       digest is included; null/absent relatedWorkItems are omitted.
                       Fields the API does not return are omitted. meta.projection = "summary".
  --brief              localId/title/status/state/wip/detailUrl/url only.
  --full               the raw object, identical to the pre-#130 default output
                       (null relatedWorkItems / workItemIds / totalCommentCount / unResolvedCommentCount stripped - see below).
Compatibility switch: YUNXIAO_MRS_GET_VIEW=full|summary|brief picks the view when
no view flag is given (flag > env > default summary), so scripts that must run on
CLIs before and after #130 can set YUNXIAO_MRS_GET_VIEW=full instead of --full.
Other values fail before any request. --dry-run shows the chosen view under
request.projection.

Related work items (#354): GetChangeRequest does NOT document relatedWorkItems and
often returns null/omits it even when the MR is linked via Projex
extRelationRecords (category=codeupMergeRequest). Do NOT treat missing/null
relatedWorkItems as "unlinked"; title/branch containing ZYPT-xxxx is also not a
formal link. meta.related_work_items always notes this (reliable=false) and gives
a verify command. Comment counts (#358): GetChangeRequest often returns totalCommentCount /
unResolvedCommentCount as null even when mrs comments list shows threads.
Null values are stripped (same idea as relatedWorkItems); non-null numbers are kept.
summary also includes sourceBranch/targetBranch so dual-target / WIP checks need no --full.

Reliable checks:
  yunxiao codeup mrs link --repo <id> --local-id <n> --work-item <id|serial> --dry-run
  GET .../workitems/{id}/extRelationRecords?category=codeupMergeRequest

  yunxiao codeup mrs get --repo <id> --local-id 9
  yunxiao codeup mrs get --repo <id> --local-id 9 --full --jq '.data.description'
  YUNXIAO_MRS_GET_VIEW=full yunxiao codeup mrs get --repo <id> --local-id 9`,
	Run: func(cmd *cobra.Command, args []string) {
		view, err := mrsGetViewFromFlags(cmd)
		if err != nil {
			handleErr(err)
			return
		}
		flagOrg(globalOrg)
		repo, _ := cmd.Flags().GetString("repo")
		localID, _ := cmd.Flags().GetString("local-id")
		if err := requireFlags("repo", repo, "local-id", localID); err != nil {
			handleErr(err)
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
		repoID := client.EncodeRepoID(repositoryID)
		path, err := c.CodeupPath(cmd.Context(), "/repositories/"+repoID+"/changeRequests/"+localID)
		if err != nil {
			handleErr(err)
			return
		}
		if globalDryRun {
			rp := c.Preview("GET", path, nil, nil)
			var preview any = rp
			if p := view.previewProjection(); p != nil {
				preview = requestPreviewWithProjection{RequestPreview: rp, Projection: p}
			}
			handleErr(output.DryRunResult(string(risk.Read), preview))
			return
		}
		handleErr(runRead(cmd.Context(), c, "GET", path, nil, nil, map[string]any{"risk": risk.Read}, func(out any, meta map[string]any) (any, map[string]any) {
			m := zhiyi.UnwrapMergeRequestPayload(asStringMap(out))
			if m == nil {
				return out, meta
			}
			m = zhiyi.StabilizeMergeRequest(m)
			zhiyi.EnrichMergeRequestMeta(meta, m)
			switch view.mode {
			case "brief":
				meta["projection"] = "brief"
				return zhiyi.BriefMergeRequest(m), meta
			case "full":
				return m, meta
			default:
				meta["projection"] = "summary"
				return zhiyi.SummaryMergeRequest(m), meta
			}
		}))
	},
}

// envMrsGetView is the compatibility switch for scripts that must run on CLIs
// before and after #130 (old CLIs ignore it): full | summary | brief.
const envMrsGetView = "YUNXIAO_MRS_GET_VIEW"

// mrsGetView is the output view picked by --summary / --brief / --full or
// YUNXIAO_MRS_GET_VIEW (#130, same contract as workitem get #98).
type mrsGetView struct {
	mode   string // "summary" (default), "brief" or "full"
	source string // "flag", "env" or "default"
}

// mrsGetViewFromFlags validates the view flags and env before any request, so
// conflicts and malformed values fail the same way with or without --dry-run.
func mrsGetViewFromFlags(cmd *cobra.Command) (mrsGetView, error) {
	var set []string
	for _, f := range []string{"summary", "brief", "full"} {
		if on, _ := cmd.Flags().GetBool(f); on && cmd.Flags().Changed(f) {
			set = append(set, "--"+f)
		}
	}
	if len(set) > 1 {
		return mrsGetView{}, fmt.Errorf("--summary, --brief and --full are mutually exclusive (got %s)", strings.Join(set, " and "))
	}
	if len(set) == 1 {
		switch set[0] {
		case "--full":
			return mrsGetView{mode: "full", source: "flag"}, nil
		case "--brief":
			return mrsGetView{mode: "brief", source: "flag"}, nil
		}
		return mrsGetView{mode: "summary", source: "flag"}, nil
	}
	raw, ok := os.LookupEnv(envMrsGetView)
	switch v := strings.ToLower(strings.TrimSpace(raw)); {
	case !ok || v == "":
		return mrsGetView{mode: "summary", source: "default"}, nil
	case v == "full" || v == "summary" || v == "brief":
		return mrsGetView{mode: v, source: "env"}, nil
	default:
		return mrsGetView{}, &detailedError{
			Subtype: "invalid_env",
			Message: fmt.Sprintf("%s=%q: expected full, summary or brief", envMrsGetView, raw),
			Hint:    fmt.Sprintf("unset %s or set it to full / summary / brief; a --summary / --brief / --full flag overrides it", envMrsGetView),
			Details: map[string]any{"env": envMrsGetView, "value": raw, "allowed": []string{"full", "summary", "brief"}},
		}
	}
}

// previewProjection is request.projection for --dry-run. nil for --full given as
// a flag, whose dry-run output stays as before #130.
func (v mrsGetView) previewProjection() map[string]any {
	switch {
	case v.mode == "full" && v.source == "flag":
		return nil
	}
	return map[string]any{"mode": v.mode, "source": v.source}
}

var codeupMrsUpdateCmd = &cobra.Command{
	Use:   "update",
	Short: "Update merge request title/description and/or link work items (write); --target-branch is recognized but OpenAPI cannot retarget",
	Long: `Risk: write
HTTP: PUT .../changeRequests/{localId} (title/description);
      POST .../workitems/{id}/extRelationRecords when --work-item is set

Prefer --dry-run first; real writes run only when not dry-run (Write risk).
At least one of --title / --description / --work-item / --wip / --unwip / --target-branch required.
--work-item is additive (same as mrs link); does not use UpdateChangeRequest for links.
Numeric --repo is validated against profile.repositories and organization-reachable
repos (mismatch → clear error; aliases already fail when unregistered).

--wip/--unwip title prefix toggles (#97), for the "WIP: = not final, strip before
merge" convention; both need the current title, so the CLI sends one read-only
GET of the MR first (also under --dry-run, like #93 patchset resolution):
  - --wip: prefix "WIP: " when the title does not already start with a WIP
    prefix; already prefixed → idempotent.
  - --unwip: strip one leading WIP prefix — "WIP" (case-insensitive) followed by
    a colon (optional surrounding spaces) or whitespace: "WIP: x", "wip x",
    "Wip:x". No prefix ("WIPfix" is not one) → idempotent.
  - Idempotent no-op (title unchanged) with nothing else to change: no PUT is
    sent, ok:true, meta.wip_action + meta.wip_changed=false.
  - meta.wip_action=wip|unwip and meta.wip_changed=true|false on every path;
    dry-run previews show request.resolved.{before,after,changed}.
  - Mutually exclusive: --wip with --unwip, and --wip/--unwip with --title
    (fold the prefix into --title yourself). --description / --work-item may be
    combined (PUT body then carries the resolved title too).

--target-branch (#407) is accepted so agents have a named flag to retarget an MR
(for example a push-review MR whose targetBranch equals the source branch, or
whose sourceBranch is a commit SHA and target is not master). Official
UpdateChangeRequest only accepts title/description — the CLI does not invent a
targetBranch body field. Passing --target-branch (alone or with other change
flags) fails locally with subtype target_branch_unsupported, even under
--dry-run; nothing is PUT. Change the target branch in the Codeup web UI (网页)
instead; do not work around this with mrs +create on a push-review repository.

  yunxiao codeup mrs update --repo <alias|id> --local-id 125 --title "WIP: docs" --dry-run
  yunxiao codeup mrs update --repo <alias|id> --local-id 125 --work-item YXCLI-1 --dry-run
  yunxiao codeup mrs update --repo <alias|id> --local-id 125 --title "WIP: docs" --work-item YXCLI-1
  yunxiao codeup mrs update --repo <alias|id> --local-id 125 --wip --dry-run
  yunxiao codeup mrs update --repo <alias|id> --local-id 125 --unwip
  yunxiao codeup mrs update --repo <alias|id> --local-id 194 --target-branch master`,
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		repo, _ := cmd.Flags().GetString("repo")
		localID, _ := cmd.Flags().GetString("local-id")
		title, _ := cmd.Flags().GetString("title")
		desc, _ := cmd.Flags().GetString("description")
		workItemCSV, _ := cmd.Flags().GetString("work-item")
		wip, _ := cmd.Flags().GetBool("wip")
		unwip, _ := cmd.Flags().GetBool("unwip")
		targetBranch, _ := cmd.Flags().GetString("target-branch")
		targetBranch = strings.TrimSpace(targetBranch)
		if err := requireFlags("repo", repo, "local-id", localID); err != nil {
			handleErr(err)
			return
		}
		if wip && unwip {
			handleErr(fmt.Errorf("--wip and --unwip are mutually exclusive"))
			return
		}
		title = strings.TrimSpace(title)
		desc = strings.TrimSpace(desc)
		if (wip || unwip) && title != "" {
			handleErr(fmt.Errorf("--wip/--unwip cannot be combined with --title: include or remove the WIP: prefix in --title directly"))
			return
		}
		refs := collectWorkItemRefs(workItemCSV, nil)
		if title == "" && desc == "" && len(refs) == 0 && !wip && !unwip && targetBranch == "" {
			handleErr(fmt.Errorf("provide --title and/or --description and/or --work-item and/or --wip/--unwip and/or --target-branch"))
			return
		}
		if targetBranch != "" {
			handleErr(targetBranchUnsupportedError(localID, targetBranch))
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
		if err := ensureNumericRepoOwnership(cmd.Context(), c, repo, repositoryID); err != nil {
			handleErr(err)
			return
		}
		full, _ := cmd.Flags().GetBool("full")

		// #97: --wip/--unwip resolve against the current title via one read-only
		// GET of the MR (also under --dry-run, same contract as #93).
		var wipInfo map[string]any
		if wip || unwip {
			mr, err := fetchMRForWipToggle(cmd.Context(), c, client.EncodeRepoID(repositoryID), localID)
			if err != nil {
				handleErr(err)
				return
			}
			action := "wip"
			if unwip {
				action = "unwip"
			}
			current := wipToggleTitle(mr)
			newTitle, changed := applyWipToggle(current, wip)
			wipInfo = map[string]any{"action": action, "before": current, "after": newTitle, "changed": changed}
			if changed {
				title = newTitle
			} else {
				// Idempotent no-op: never resend an unchanged title.
				title = ""
				if desc == "" && len(refs) == 0 {
					meta := wipToggleMeta(wipInfo, map[string]any{"risk": risk.Write})
					zhiyi.EnrichMergeRequestMeta(meta, mr)
					var data any = mr
					if !full {
						data = zhiyi.BriefMergeRequest(mr)
					}
					handleErr(output.Success(data, meta))
					return
				}
			}
		}
		hasTitleDesc := title != "" || desc != ""

		// Work-item only: same as mrs link (incl. dry-run preview of extRelationRecords POST).
		if !hasTitleDesc {
			handleErr(runMrsUpdateWorkItemLinks(cmd, c, repositoryID, localID, refs))
			return
		}

		repoID := client.EncodeRepoID(repositoryID)
		path, err := c.CodeupPath(cmd.Context(), "/repositories/"+repoID+"/changeRequests/"+localID)
		if err != nil {
			handleErr(err)
			return
		}
		body := map[string]any{}
		if title != "" {
			body["title"] = title
		}
		if desc != "" {
			body["description"] = desc
		}

		// Title/description only: shared mutating helper (incl. PUT dry-run).
		if len(refs) == 0 {
			preview := any(c.Preview("PUT", path, nil, body))
			if wipInfo != nil {
				preview = requestPreviewWithResolved{RequestPreview: c.Preview("PUT", path, nil, body), Resolved: wipInfo}
			}
			handleErr(runJSONMutatingPreview(cmd.Context(), c, "codeup mrs update", risk.Write, "PUT", path, nil, body, preview, func(out any, meta map[string]any) (any, map[string]any) {
				m := zhiyi.StabilizeMergeRequest(zhiyi.UnwrapMergeRequestPayload(asStringMap(out)))
				zhiyi.EnrichMergeRequestMeta(meta, m)
				meta = wipToggleMeta(wipInfo, meta)
				if full {
					return m, meta
				}
				return zhiyi.BriefMergeRequest(m), meta
			}))
			return
		}

		resolved, resErr := resolveWorkItemsForMR(cmd.Context(), c, refs, "")
		if resErr != nil {
			handleErr(resErr)
			return
		}

		// Combined dry-run: preview PUT and work-item link in one envelope.
		if globalDryRun {
			linkPreview, linkMeta, linkErr := applyMRWorkItemLinks(cmd.Context(), c, repositoryID, localID, resolved, true)
			if linkErr != nil {
				handleErr(failWorkItemLink(linkErr, linkPreview, linkMeta))
				return
			}
			putPrev := c.Preview("PUT", path, nil, body)
			req := map[string]any{
				"put": map[string]any{
					"method":  putPrev.Method,
					"url":     putPrev.URL,
					"headers": putPrev.Headers,
					"body":    putPrev.Body,
				},
				"link": linkPreview,
			}
			if linkMeta != nil {
				req["link_meta"] = map[string]any{
					"work_item_ids_sent": linkMeta["work_item_ids_sent"],
					"already_linked":     linkMeta["already_linked"],
					"to_link":            linkMeta["to_link"],
				}
			}
			if wipInfo != nil {
				req["resolved"] = wipInfo
			}
			handleErr(output.DryRunResult(string(risk.Write), req))
			return
		}

		// Combined title/description + work-item (real write): one envelope after PUT + link.
		var out any
		if _, err := c.Do(cmd.Context(), "PUT", path, nil, body, &out); err != nil {
			handleErr(err)
			return
		}
		m := zhiyi.StabilizeMergeRequest(zhiyi.UnwrapMergeRequestPayload(asStringMap(out)))
		meta := map[string]any{"risk": risk.Write}
		zhiyi.EnrichMergeRequestMeta(meta, m)
		meta = wipToggleMeta(wipInfo, meta)
		linkOut, linkMeta, linkErr := applyMRWorkItemLinks(cmd.Context(), c, repositoryID, localID, resolved, false)
		if linkMeta != nil {
			for k, v := range linkMeta {
				if k == "risk" {
					continue
				}
				meta[k] = v
			}
		}
		if linkOut != nil {
			meta["work_item_link_result"] = linkOut
		}
		var data any = m
		if !full {
			data = zhiyi.BriefMergeRequest(m)
		}
		if linkErr != nil {
			handleErr(failWorkItemLink(linkErr, data, meta))
			return
		}
		handleErr(output.Success(data, meta))
	},
}

var codeupMrsDiffsCmd = &cobra.Command{
	Use:   "diffs",
	Short: "List MR patch sets (diff versions); marks the latest",
	Long: `Risk: read
HTTP: GET .../changeRequests/{localId}/diffs/patches

The API returns patch sets unordered with no "latest" marker. The CLI keeps every
field and the API order, and adds (0.16.32+, #94):
  - per item: "latest": true|false (true for exactly one item, or none). The CLI
    injects this key into the raw API objects; a same-named API field is overwritten.
  - meta.latest_patchset_biz_id (omitted when there is no candidate) and
    meta.latest_version_no (omitted when unknown)
Latest = same rule as comments create's default patchset (internal/mrpatchset):
MERGE_SOURCE items; items without relatedMergeItemType only when the response has no
typed entries at all (any relatedMergeItemType, e.g. MERGE_TARGET, disables this
fallback); MERGE_TARGET never. Order: highest versionNo, then items with a parseable
createTime (RFC3339; zoneless = UTC; 10+ digit numerics = epoch s/ms) before those
without, newest first, then later in the response. No candidate (empty list, only
MERGE_TARGET, or MERGE_TARGET present without MERGE_SOURCE) = every item latest:false,
still ok:true.

  yunxiao codeup mrs diffs --repo <id> --local-id 1 --jq '.meta.latest_patchset_biz_id'
  yunxiao codeup mrs diffs --repo <id> --local-id 1 --jq '.data[] | select(.latest)'
  # ^ assumes data is an array (the usual response); otherwise use .meta.latest_patchset_biz_id`,
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		repo, _ := cmd.Flags().GetString("repo")
		localID, _ := cmd.Flags().GetString("local-id")
		if err := requireFlags("repo", repo, "local-id", localID); err != nil {
			handleErr(err)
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
		repoID := client.EncodeRepoID(repositoryID)
		path, err := mrPatchSetsPath(cmd.Context(), c, repoID, localID)
		if err != nil {
			handleErr(err)
			return
		}
		handleErr(runRead(cmd.Context(), c, "GET", path, nil, nil, map[string]any{"risk": risk.Read}, markLatestPatchSet))
	},
}

var codeupMrsReopenCmd = &cobra.Command{
	Use:   "reopen",
	Short: "Reopen a closed merge request (high-risk-write)",
	Long:  "Risk: high-risk-write\nHTTP: POST .../changeRequests/{localId}/reopen",
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		repo, _ := cmd.Flags().GetString("repo")
		localID, _ := cmd.Flags().GetString("local-id")
		if err := requireFlags("repo", repo, "local-id", localID); err != nil {
			handleErr(err)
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
		repoID := client.EncodeRepoID(repositoryID)
		path, err := c.CodeupPath(cmd.Context(), "/repositories/"+repoID+"/changeRequests/"+localID+"/reopen")
		if err != nil {
			handleErr(err)
			return
		}
		handleErr(runJSONMutating(cmd.Context(), c, "codeup mrs reopen", risk.HighRiskWrite, "POST", path, nil, nil, nil))
	},
}

var codeupCompareCmd = &cobra.Command{
	Use:   "compare",
	Short: "Compare two refs (branches/tags/commits)",
	Long:  "Risk: read\nHTTP: GET .../repositories/{repo}/compares",
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		repo, _ := cmd.Flags().GetString("repo")
		from, _ := cmd.Flags().GetString("from")
		to, _ := cmd.Flags().GetString("to")
		sourceType, _ := cmd.Flags().GetString("source-type")
		targetType, _ := cmd.Flags().GetString("target-type")
		straight, _ := cmd.Flags().GetString("straight")
		if err := requireFlags("repo", repo, "from", from, "to", to); err != nil {
			handleErr(err)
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
		repoID := client.EncodeRepoID(repositoryID)
		path, err := c.CodeupPath(cmd.Context(), "/repositories/"+repoID+"/compares")
		if err != nil {
			handleErr(err)
			return
		}
		q := map[string]string{"from": from, "to": to}
		if sourceType != "" {
			q["sourceType"] = sourceType
		}
		if targetType != "" {
			q["targetType"] = targetType
		}
		if straight != "" {
			q["straight"] = straight
		}
		handleErr(runRead(cmd.Context(), c, "GET", path, q, nil, map[string]any{"risk": risk.Read}, nil))
	},
}

var codeupMrsCommentsCmd = &cobra.Command{Use: "comments", Short: "MR comments (list/create/resolve/reopen)"}

var codeupMrsCommentsListCmd = &cobra.Command{
	Use:   "list",
	Short: "List MR comments",
	Long:  "Risk: read\nHTTP: POST .../changeRequests/{localId}/comments/list\n\nDefault order: newest first by create time. Use --sort asc for oldest first.",
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		repo, _ := cmd.Flags().GetString("repo")
		localID, _ := cmd.Flags().GetString("local-id")
		commentType, _ := cmd.Flags().GetString("comment-type")
		state, _ := cmd.Flags().GetString("state")
		resolved, _ := cmd.Flags().GetBool("resolved")
		filePath, _ := cmd.Flags().GetString("file-path")
		patchSets, _ := cmd.Flags().GetString("patchset-biz-ids")
		sortFlag, _ := cmd.Flags().GetString("sort")
		if err := requireFlags("repo", repo, "local-id", localID); err != nil {
			handleErr(err)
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
		repoID := client.EncodeRepoID(repositoryID)
		path, err := c.CodeupPath(cmd.Context(), "/repositories/"+repoID+"/changeRequests/"+localID+"/comments/list")
		if err != nil {
			handleErr(err)
			return
		}
		body := map[string]any{
			"commentType":    commentType,
			"state":          state,
			"resolved":       resolved,
			"patchSetBizIds": []string{},
		}
		if patchSets != "" {
			body["patchSetBizIds"] = splitCSV(patchSets)
		}
		if filePath != "" {
			body["filePath"] = filePath
		}
		after, err := afterSortByCreateTime(sortFlag, nil)
		if err != nil {
			handleErr(err)
			return
		}
		handleErr(runRead(cmd.Context(), c, "POST", path, nil, body, map[string]any{"risk": risk.Read}, after))
	},
}

var codeupMrsCommentsCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create an MR comment (write)",
	Long: `Risk: write

HTTP: POST .../changeRequests/{localId}/comments
--comment-type is case-insensitive; only GLOBAL_COMMENT (default) and INLINE_COMMENT
are accepted.
GLOBAL_COMMENT needs --content; --patchset-biz-id is optional (0.16.31+): when omitted
the CLI sends one read-only GET .../diffs/patches (also under --dry-run, so credentials
and network are required; a failed GET is an error "resolve latest patchset for MR <n>:
...", no fallback) and uses the latest patchset. Candidates: MERGE_SOURCE items; items
without relatedMergeItemType only when the response has no typed entries at all (any
relatedMergeItemType value, e.g. MERGE_TARGET, disables this fallback; typed response
without MERGE_SOURCE = error); MERGE_TARGET never.
Order: highest versionNo, then items with a parseable createTime (RFC3339; zoneless =
UTC; all-digit values of 10+ digits = epoch s/ms) before those without, newest first,
then later in the response.
Dry-run shows it under request.resolved (patchset_biz_id, patchset_source=latest,
resolved_via, version_no when known); success meta carries patchset_biz_id +
patchset_source=latest. An explicit --patchset-biz-id always wins and skips the GET.
Replies (--parent-comment-biz-id) without --patchset-biz-id also attach to the latest
patchset, not the parent's (the official docs do not say whether a reply must share
the parent's patchset); pass the parent's patchset explicitly if you need the same one.
INLINE_COMMENT requires --comment-type INLINE_COMMENT --patchset-biz-id
--from-patchset-biz-id --to-patchset-biz-id --file-path --line-number (no defaulting).

  yunxiao codeup mrs comments create --repo <id> --local-id 1 --content "LGTM" --dry-run`,
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		repo, _ := cmd.Flags().GetString("repo")
		localID, _ := cmd.Flags().GetString("local-id")
		content, _ := cmd.Flags().GetString("content")
		commentType, _ := cmd.Flags().GetString("comment-type")
		patchset, _ := cmd.Flags().GetString("patchset-biz-id")
		draft, _ := cmd.Flags().GetBool("draft")
		resolved, _ := cmd.Flags().GetBool("resolved")
		filePath, _ := cmd.Flags().GetString("file-path")
		lineNumber, _ := cmd.Flags().GetInt("line-number")
		fromPS, _ := cmd.Flags().GetString("from-patchset-biz-id")
		toPS, _ := cmd.Flags().GetString("to-patchset-biz-id")
		parent, _ := cmd.Flags().GetString("parent-comment-biz-id")
		// Case-insensitive, validated: an unknown / lowercase type must not fall into the
		// GLOBAL defaulting path and silently drop inline fields.
		rawType := commentType
		commentType = strings.ToUpper(strings.TrimSpace(commentType))
		if commentType != "GLOBAL_COMMENT" && commentType != "INLINE_COMMENT" {
			handleErr(fmt.Errorf("invalid --comment-type %q: want GLOBAL_COMMENT or INLINE_COMMENT", rawType))
			return
		}
		isInline := commentType == "INLINE_COMMENT"
		required := []string{"repo", repo, "local-id", localID, "content", content}
		if isInline {
			required = append(required, "patchset-biz-id", patchset)
		}
		if err := requireFlags(required...); err != nil {
			handleErr(err)
			return
		}
		if isInline && (filePath == "" || lineNumber <= 0 || fromPS == "" || toPS == "") {
			handleErr(fmt.Errorf("INLINE_COMMENT requires --file-path --line-number --from-patchset-biz-id --to-patchset-biz-id"))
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
		repoID := client.EncodeRepoID(repositoryID)
		path, err := c.CodeupPath(cmd.Context(), "/repositories/"+repoID+"/changeRequests/"+localID+"/comments")
		if err != nil {
			handleErr(err)
			return
		}
		// #93: GLOBAL_COMMENT without --patchset-biz-id → latest MERGE_SOURCE patchset (read GET, also in dry-run).
		var defaulted map[string]any
		if patchset == "" && commentType == "GLOBAL_COMMENT" {
			ps, via, err := resolveLatestMRPatchSet(cmd.Context(), c, repo, repoID, localID)
			if err != nil {
				handleErr(err)
				return
			}
			patchset = ps.BizID
			defaulted = map[string]any{"patchset_biz_id": ps.BizID, "patchset_source": "latest", "resolved_via": via}
			if ps.VersionNo != 0 {
				defaulted["version_no"] = ps.VersionNo
			}
			if ps.Name != "" {
				defaulted["patchset_name"] = ps.Name
			}
		}
		body := map[string]any{
			"comment_type":    commentType,
			"content":         content,
			"draft":           draft,
			"resolved":        resolved,
			"patchset_biz_id": patchset,
		}
		if isInline {
			body["file_path"] = filePath
			body["line_number"] = lineNumber
			body["from_patchset_biz_id"] = fromPS
			body["to_patchset_biz_id"] = toPS
		}
		if parent != "" {
			body["parent_comment_biz_id"] = parent
		}
		var preview any = c.Preview("POST", path, nil, body)
		var after func(out any, meta map[string]any) (any, map[string]any)
		if defaulted != nil {
			preview = requestPreviewWithResolved{RequestPreview: c.Preview("POST", path, nil, body), Resolved: defaulted}
			after = func(out any, meta map[string]any) (any, map[string]any) {
				meta["patchset_biz_id"] = patchset
				meta["patchset_source"] = "latest"
				return out, meta
			}
		}
		handleErr(runJSONMutatingPreview(cmd.Context(), c, "codeup mrs comments create", risk.Write, "POST", path, nil, body, preview, after))
	},
}

var codeupMrsCommentsResolveCmd = &cobra.Command{
	Use:   "resolve",
	Short: "Mark an MR comment resolved (write)",
	Long: `Risk: write
HTTP: PUT .../changeRequests/{localId}/comments/{commentBizId}
OpenAPI: UpdateChangeRequestComment — body {"content": <original>, "resolved": true}

The platform rejects a body with only "resolved" (HTTP 400 "content" not given),
although the API doc marks content optional (#433). Before the PUT the CLI reads
the comment's current content from POST .../comments/list (comment_biz_id_list,
GLOBAL_COMMENT,INLINE_COMMENT, DRAFT,OPENED, replies in child_comments_list
included; no resolved filter) and sends it back unchanged with resolved.
--dry-run performs this read-only list POST too (credentials and network are
required) and previews the full PUT body; request.resolved shows comment_biz_id
and content_source. Success meta carries the same fields. If the original content
cannot be read (comment not found, no content, deleted, or list error), the
command fails without sending the PUT.

  yunxiao codeup mrs comments resolve --repo <id> --local-id 1 --comment-biz-id <biz> --dry-run`,
	Run: func(cmd *cobra.Command, args []string) {
		runMrsCommentResolved(cmd, true)
	},
}

var codeupMrsCommentsReopenCmd = &cobra.Command{
	Use:   "reopen",
	Short: "Reopen a resolved MR comment (write)",
	Long: `Risk: write
HTTP: PUT .../changeRequests/{localId}/comments/{commentBizId}
OpenAPI: UpdateChangeRequestComment — body {"content": <original>, "resolved": false}

Same as resolve (#433): the original content is read from comments/list and sent
back unchanged with resolved=false. Resolved comments are found because the list
lookup sends no resolved filter. --dry-run performs the read-only list POST too.
If the original content cannot be read, the command fails without sending the PUT.

  yunxiao codeup mrs comments reopen --repo <id> --local-id 1 --comment-biz-id <biz> --dry-run`,
	Run: func(cmd *cobra.Command, args []string) {
		runMrsCommentResolved(cmd, false)
	},
}

func runMrsCommentResolved(cmd *cobra.Command, resolved bool) {
	flagOrg(globalOrg)
	repo, _ := cmd.Flags().GetString("repo")
	localID, _ := cmd.Flags().GetString("local-id")
	bizID, _ := cmd.Flags().GetString("comment-biz-id")
	if err := requireFlags("repo", repo, "local-id", localID, "comment-biz-id", bizID); err != nil {
		handleErr(err)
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
	repoID := client.EncodeRepoID(repositoryID)
	path, err := c.CodeupPath(cmd.Context(), "/repositories/"+repoID+"/changeRequests/"+localID+"/comments/"+bizID)
	if err != nil {
		handleErr(err)
		return
	}
	action := "codeup mrs comments resolve"
	if !resolved {
		action = "codeup mrs comments reopen"
	}
	// #433: send the original content back together with resolved.
	lookup, err := lookupMRCommentContent(cmd.Context(), c, repoID, localID, bizID)
	if err != nil {
		handleErr(&contextError{
			Context: "read original comment content before " + action,
			Hint:    mrCommentContentHint(repo, localID, bizID),
			Err:     err,
		})
		return
	}
	body := map[string]any{"content": lookup.Content, "resolved": resolved}
	info := map[string]any{"comment_biz_id": bizID, "content_source": lookup.Via}
	preview := requestPreviewWithResolved{RequestPreview: c.Preview("PUT", path, nil, body), Resolved: info}
	after := func(out any, meta map[string]any) (any, map[string]any) {
		meta["comment_biz_id"] = bizID
		meta["content_source"] = lookup.Via
		return out, meta
	}
	err = runJSONMutatingPreview(cmd.Context(), c, action, risk.Write, "PUT", path, nil, body, preview, after)
	handleErr(mrCommentUpdateError(err, repo, localID, bizID))
}

var codeupMrsLabelsCmd = &cobra.Command{Use: "labels", Short: "MR labels (list/attach; no detach OpenAPI)"}

var codeupMrsLabelsListCmd = &cobra.Command{
	Use:   "list",
	Short: "List labels on an MR",
	Long:  "Risk: read\nHTTP: GET .../changeRequests/{localId}/labels",
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		repo, _ := cmd.Flags().GetString("repo")
		localID, _ := cmd.Flags().GetString("local-id")
		if err := requireFlags("repo", repo, "local-id", localID); err != nil {
			handleErr(err)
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
		repoID := client.EncodeRepoID(repositoryID)
		path, err := c.CodeupPath(cmd.Context(), "/repositories/"+repoID+"/changeRequests/"+localID+"/labels")
		if err != nil {
			handleErr(err)
			return
		}
		handleErr(runRead(cmd.Context(), c, "GET", path, nil, nil, map[string]any{"risk": risk.Read}, nil))
	},
}

var codeupMrsLabelsAttachCmd = &cobra.Command{
	Use:   "attach",
	Short: "Attach labels to an MR (write)",
	Long:  "Risk: write\nHTTP: POST .../changeRequests/{localId}/labels\nBody: {\"label_id_list\":[...]}\nNote: no DetachLabels OpenAPI (MCP/docs only Get+Attach); detach skipped.",
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		repo, _ := cmd.Flags().GetString("repo")
		localID, _ := cmd.Flags().GetString("local-id")
		labelIDs, _ := cmd.Flags().GetString("label-ids")
		if err := requireFlags("repo", repo, "local-id", localID, "label-ids", labelIDs); err != nil {
			handleErr(err)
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
		repoID := client.EncodeRepoID(repositoryID)
		path, err := c.CodeupPath(cmd.Context(), "/repositories/"+repoID+"/changeRequests/"+localID+"/labels")
		if err != nil {
			handleErr(err)
			return
		}
		body := map[string]any{"label_id_list": splitCSV(labelIDs)}
		handleErr(runJSONMutating(cmd.Context(), c, "codeup mrs labels attach", risk.Write, "POST", path, nil, body, nil))
	},
}

var codeupMrsReviewersCmd = &cobra.Command{Use: "reviewers", Short: "MR reviewers (add via person/REVIEWER)"}

var codeupMrsReviewersAddCmd = &cobra.Command{
	Use:   "add",
	Short: "Add/update reviewers on an existing MR (write)",
	Long: `Risk: write
HTTP: POST .../changeRequests/{localId}/person/REVIEWER
Body: {"userIds":[...]}

OpenAPI UpdateChangeRequestRelatedPerson with type=REVIEWER.
--reviewer accepts comma-separated userIds (same CSV as mrs create; body field is userIds, not reviewerUserIds).

Example:
  yunxiao codeup mrs reviewers add --repo <id> --local-id 1 --reviewer <userId1,userId2> --dry-run`,
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		repo, _ := cmd.Flags().GetString("repo")
		localID, _ := cmd.Flags().GetString("local-id")
		reviewer, _ := cmd.Flags().GetString("reviewer")
		if err := requireFlags("repo", repo, "local-id", localID, "reviewer", reviewer); err != nil {
			handleErr(err)
			return
		}
		ids := zhiyi.SplitUserIDs(reviewer)
		if len(ids) == 0 {
			handleErr(fmt.Errorf("--reviewer requires at least one userId"))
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
		repoID := client.EncodeRepoID(repositoryID)
		path, err := c.CodeupPath(cmd.Context(), "/repositories/"+repoID+"/changeRequests/"+localID+"/person/REVIEWER")
		if err != nil {
			handleErr(err)
			return
		}
		body := map[string]any{"userIds": ids}
		handleErr(runJSONMutating(cmd.Context(), c, "codeup mrs reviewers add", risk.Write, "POST", path, nil, body, nil))
	},
}

// enrichMrsList is the shared after-hook for mrs list / +open-mrs (#132): per-item
// url injection (0.15.x) + CLI-computed status/wip injection, then the optional
// client-side --status filter (the server may ignore status params; see the list
// WARNING). statusFilter "" keeps all items.
func enrichMrsList(statusFilter string) func(out any, meta map[string]any) (any, map[string]any) {
	return func(out any, meta map[string]any) (any, map[string]any) {
		out = zhiyi.AttachMergeRequestURLs(out)
		out = zhiyi.AttachMergeRequestStatuses(out)
		if statusFilter != "" {
			out = zhiyi.FilterMergeRequestListByStatus(out, statusFilter)
			if meta == nil {
				meta = map[string]any{}
			}
			meta["status_filter"] = strings.ToUpper(strings.TrimSpace(statusFilter))
			meta["status_filter_scope"] = "client-side"
		}
		return out, meta
	}
}

// resolveNumericProjectID returns a decimal digit string for Codeup
// sourceProjectId / targetProjectId (#366). Numeric --repo is returned as-is;
// path / encoded identity triggers one GET repositories/{repo} and formats
// id via zhiyi.NormalizeRepositoryID (avoids float64 %v scientific notation).
func resolveNumericProjectID(ctx context.Context, c *client.Client, repositoryID string) (string, error) {
	if n := numericOrEmpty(repositoryID); n != "" {
		return n, nil
	}
	repoID := client.EncodeRepoID(repositoryID)
	rpath, err := c.CodeupPath(ctx, "/repositories/"+repoID)
	if err != nil {
		return "", err
	}
	var repoObj map[string]any
	if err := c.Get(ctx, rpath, nil, &repoObj); err != nil {
		return "", fmt.Errorf("need --source-project-id/--target-project-id or numeric --repo: resolve repository %q: %w", repositoryID, err)
	}
	idStr := zhiyi.NormalizeRepositoryID(repoObj["id"])
	if numericOrEmpty(idStr) == "" {
		return "", fmt.Errorf("repository %q returned non-numeric id %q; pass --source-project-id/--target-project-id or numeric --repo", repositoryID, idStr)
	}
	return idStr, nil
}

func numericOrEmpty(s string) string {
	if _, err := strconv.ParseInt(s, 10, 64); err == nil {
		return s
	}
	return ""
}

func init() {
	codeupReposListCmd.Flags().String("search", "", "search keyword")
	codeupReposListCmd.Flags().Int("page", 1, "page")
	codeupReposListCmd.Flags().Int("per-page", 20, "per page")
	codeupBranchesListCmd.Flags().String("repo", "", "repository id, alias, org/repo path, or bare name (required)")
	codeupBranchesListCmd.Flags().String("search", "", "branch name search")
	codeupBranchesListCmd.Flags().Int("page", 1, "page")
	codeupBranchesListCmd.Flags().Int("per-page", 20, "per page")
	codeupMrsListCmd.Flags().String("state", "", "opened|merged|closed")
	codeupMrsListCmd.Flags().String("search", "", "title search")
	codeupMrsListCmd.Flags().String("status", "", "client-side filter by injected status: UNDER_DEV|UNDER_REVIEW|TO_BE_MERGED|CLOSED|MERGED (case-insensitive; page-local unless --all)")
	codeupMrsListCmd.Flags().String("repo", "", "filter by repository id, alias, org/repo path, or bare name (projectIds)")
	codeupMrsListCmd.Flags().String("source", "", "filter by exact source branch name (client-side; combine with --all)")
	codeupMrsListCmd.Flags().String("target", "", "filter by exact target branch name (client-side; combine with --all)")
	codeupMrsListCmd.Flags().Int("page", 1, "page")
	codeupMrsListCmd.Flags().Int("per-page", 20, "per page")
	codeupMrsListCmd.Flags().Bool("all", false, "follow all pages (ListAll, max 50)")
	addSortFlag(codeupMrsListCmd)
	codeupMrsCreateCmd.Flags().String("repo", "", "repository id, alias, org/repo path, or bare name (required)")
	codeupMrsCreateCmd.Flags().String("source", "", "source branch (required)")
	codeupMrsCreateCmd.Flags().String("target", "", "target branch (required)")
	codeupMrsCreateCmd.Flags().String("title", "", "MR title (required)")
	codeupMrsCreateCmd.Flags().String("description", "", "MR description")
	codeupMrsCreateCmd.Flags().String("source-project-id", "", "numeric source project id")
	codeupMrsCreateCmd.Flags().String("target-project-id", "", "numeric target project id")
	codeupMrsCreateCmd.Flags().String("create-from", "WEB", "createFrom, default WEB")
	codeupMrsCreateCmd.Flags().String("reviewer", "", "optional reviewer userId(s), comma-separated (OpenAPI reviewerUserIds; same as mrs +create)")
	codeupMrsCreateCmd.Flags().String("work-item", "", "optional work item serial(s) or id(s), comma-separated; prechecked via workitem get")
	codeupOpenMrsShortcut.Flags().String("state", "opened", "state")
	codeupMrsCreateCmd.Flags().Bool("full", false, "print full MR JSON (default: brief localId/title/status/url)")
	codeupOpenMrsShortcut.Flags().String("search", "", "title search")
	codeupOpenMrsShortcut.Flags().String("repo", "", "filter by repository id, alias, org/repo path, or bare name")
	codeupOpenMrsShortcut.Flags().Int("page", 1, "page")
	codeupOpenMrsShortcut.Flags().Int("per-page", 20, "per page")

	codeupFilesTreeCmd.Flags().String("repo", "", "repository id, alias, org/repo path, or bare name (required)")
	codeupFilesTreeCmd.Flags().String("path", "", "directory path")
	codeupFilesTreeCmd.Flags().String("ref", "", "branch/tag/commit")
	codeupFilesTreeCmd.Flags().String("type", "DIRECT", "DIRECT|RECURSIVE|FLATTEN")
	codeupFilesGetCmd.Flags().String("repo", "", "repository id, alias, org/repo path, or bare name (required)")
	codeupFilesGetCmd.Flags().String("path", "", "file path (required)")
	codeupFilesGetCmd.Flags().String("ref", "", "branch/tag/commit (required)")
	codeupCommitsListCmd.Flags().String("repo", "", "repository id, alias, org/repo path, or bare name (required)")
	codeupCommitsListCmd.Flags().String("ref", "", "branch/tag/commit (required)")
	codeupCommitsListCmd.Flags().String("search", "", "search keyword")
	codeupCommitsListCmd.Flags().String("path", "", "file path filter")
	codeupCommitsListCmd.Flags().Int("page", 1, "page")
	codeupCommitsListCmd.Flags().Int("per-page", 20, "per page")
	addSortFlag(codeupCommitsListCmd)

	codeupReposCmd.AddCommand(codeupReposListCmd, codeupReposGetCmd)
	codeupReposGetCmd.Flags().String("repo", "", "repository id, alias, org/repo path, or bare name (required)")
	codeupBranchesGetCmd.Flags().String("repo", "", "repository id, alias, org/repo path, or bare name (required)")
	codeupBranchesGetCmd.Flags().String("branch", "", "branch name (required)")
	codeupBranchesCreateCmd.Flags().String("repo", "", "repository id, alias, org/repo path, or bare name (required)")
	codeupBranchesCreateCmd.Flags().String("branch", "", "new branch name (required)")
	codeupBranchesCreateCmd.Flags().String("ref", "", "source ref/commit (required)")
	codeupBranchesDeleteCmd.Flags().String("repo", "", "repository id, alias, org/repo path, or bare name (required)")
	codeupBranchesDeleteCmd.Flags().String("branch", "", "branch name (required)")
	codeupBranchesCmd.AddCommand(codeupBranchesListCmd, codeupBranchesGetCmd, codeupBranchesCreateCmd, codeupBranchesDeleteCmd)
	codeupFilesCreateCmd.Flags().String("repo", "", "repository id, alias, org/repo path, or bare name (required)")
	codeupFilesCreateCmd.Flags().String("path", "", "file path (required)")
	codeupFilesCreateCmd.Flags().String("branch", "", "branch (required)")
	codeupFilesCreateCmd.Flags().String("message", "", "commit message (required)")
	codeupFilesCreateCmd.Flags().String("content", "", "file content")
	codeupFilesCreateCmd.Flags().String("content-file", "", "path to content file (cwd-relative or absolute)")
	codeupFilesCreateCmd.Flags().String("encoding", "text", "text|base64")
	codeupFilesUpdateCmd.Flags().String("repo", "", "repository id, alias, org/repo path, or bare name (required)")
	codeupFilesUpdateCmd.Flags().String("path", "", "file path (required)")
	codeupFilesUpdateCmd.Flags().String("branch", "", "branch (required)")
	codeupFilesUpdateCmd.Flags().String("message", "", "commit message (required)")
	codeupFilesUpdateCmd.Flags().String("content", "", "file content")
	codeupFilesUpdateCmd.Flags().String("content-file", "", "path to content file (cwd-relative or absolute)")
	codeupFilesUpdateCmd.Flags().String("encoding", "text", "text|base64")
	codeupFilesDeleteCmd.Flags().String("repo", "", "repository id, alias, org/repo path, or bare name (required)")
	codeupFilesDeleteCmd.Flags().String("path", "", "file path (required)")
	codeupFilesDeleteCmd.Flags().String("branch", "", "branch (required)")
	codeupFilesDeleteCmd.Flags().String("message", "", "commit message (required)")
	codeupMrsMergeCmd.Flags().String("repo", "", "repository id, alias, org/repo path, or bare name (required)")
	codeupMrsMergeCmd.Flags().String("local-id", "", "MR local id (required)")
	codeupMrsMergeCmd.Flags().String("merge-type", "", "ff-only|no-fast-forward|squash|rebase (required)")
	codeupMrsMergeCmd.Flags().String("message", "", "merge commit message")
	codeupMrsMergeCmd.Flags().Bool("remove-source-branch", false, "delete source branch after merge")
	codeupMrsMergeCmd.Flags().Bool("ensure-approved", false, "optional: add current/configured reviewer and submit PASS if needed, then merge (off by default; #408)")
	codeupMrsMergeCmd.Flags().String("reviewer", "", "optional reviewer userId for --ensure-approved (defaults to the current account)")
	codeupMrsCloseCmd.Flags().String("repo", "", "repository id, alias, org/repo path, or bare name (required)")
	codeupMrsCloseCmd.Flags().String("local-id", "", "MR local id (required)")
	codeupMrsReviewCmd.Flags().String("repo", "", "repository id, alias, org/repo path, or bare name (required)")
	codeupMrsReviewCmd.Flags().String("local-id", "", "MR local id (required)")
	codeupMrsReviewCmd.Flags().String("opinion", "", "PASS|NOT_PASS (required)")
	codeupMrsReviewCmd.Flags().String("comment", "", "review comment")
	codeupFilesCmd.AddCommand(codeupFilesTreeCmd, codeupFilesGetCmd, codeupFilesCreateCmd, codeupFilesUpdateCmd, codeupFilesDeleteCmd)
	codeupCommitsCmd.AddCommand(codeupCommitsListCmd)
	codeupMrsGetCmd.Flags().String("repo", "", "repository id, alias, org/repo path, or bare name (required)")
	codeupMrsGetCmd.Flags().String("local-id", "", "MR local id (required)")
	codeupMrsGetCmd.Flags().Bool("summary", false, "summary view (default): brief fields + mergeable/conflictCheckStatus/checkList/reviewers/opinion digest")
	codeupMrsGetCmd.Flags().Bool("brief", false, "only localId/title/status/state/wip/detailUrl/url")
	codeupMrsGetCmd.Flags().Bool("full", false, "raw MR object (pre-#130 default output); env YUNXIAO_MRS_GET_VIEW=full|summary|brief applies when no view flag")
	codeupMrsUpdateCmd.Flags().String("repo", "", "repository id, alias, org/repo path, or bare name")
	codeupMrsUpdateCmd.Flags().String("local-id", "", "MR local id")
	codeupMrsUpdateCmd.Flags().String("title", "", "new title")
	codeupMrsUpdateCmd.Flags().String("description", "", "new description")
	codeupMrsUpdateCmd.Flags().String("work-item", "", "work item serial(s) or id(s), comma-separated; additive link via extRelationRecords")
	codeupMrsUpdateCmd.Flags().Bool("wip", false, "prefix \"WIP: \" to the current title (idempotent; GETs the MR first; mutually exclusive with --title/--unwip)")
	codeupMrsUpdateCmd.Flags().Bool("unwip", false, "strip one leading WIP/WIP: prefix from the current title (idempotent no-op when absent; GETs the MR first; mutually exclusive with --title/--wip)")
	codeupMrsUpdateCmd.Flags().String("target-branch", "", "requested new target branch; OpenAPI cannot change targetBranch (fails with subtype target_branch_unsupported and a web-UI hint)")
	codeupMrsUpdateCmd.Flags().Bool("full", false, "print full MR object instead of brief summary")
	codeupMrsLinkCmd.Flags().String("repo", "", "repository id, alias, org/repo path, or bare name (required)")
	codeupMrsLinkCmd.Flags().String("local-id", "", "MR local id (required)")
	codeupMrsLinkCmd.Flags().String("work-item", "", "work item serial(s) or id(s), comma-separated")
	codeupMrsUnlinkCmd.Flags().String("repo", "", "repository id, alias, org/repo path, or bare name (required)")
	codeupMrsUnlinkCmd.Flags().String("local-id", "", "MR local id (required)")
	codeupMrsUnlinkCmd.Flags().String("work-item", "", "work item serial(s) or id(s), comma-separated")
	codeupMrsDiffsCmd.Flags().String("repo", "", "repository id, alias, org/repo path, or bare name (required)")
	codeupMrsDiffsCmd.Flags().String("local-id", "", "MR local id (required)")
	codeupMrsReopenCmd.Flags().String("repo", "", "repository id, alias, org/repo path, or bare name (required)")
	codeupMrsReopenCmd.Flags().String("local-id", "", "MR local id (required)")
	codeupCompareCmd.Flags().String("repo", "", "repository id, alias, org/repo path, or bare name (required)")
	codeupCompareCmd.Flags().String("from", "", "from ref (required)")
	codeupCompareCmd.Flags().String("to", "", "to ref (required)")
	codeupCompareCmd.Flags().String("source-type", "", "branch|tag")
	codeupCompareCmd.Flags().String("target-type", "", "branch|tag")
	codeupCompareCmd.Flags().String("straight", "", "straight compare flag")
	codeupMrsCommentsListCmd.Flags().String("repo", "", "repository id, alias, org/repo path, or bare name (required)")
	codeupMrsCommentsListCmd.Flags().String("local-id", "", "MR local id (required)")
	codeupMrsCommentsListCmd.Flags().String("comment-type", "GLOBAL_COMMENT", "GLOBAL_COMMENT|INLINE_COMMENT")
	codeupMrsCommentsListCmd.Flags().String("state", "OPENED", "OPENED|DRAFT")
	codeupMrsCommentsListCmd.Flags().Bool("resolved", false, "filter resolved")
	codeupMrsCommentsListCmd.Flags().String("file-path", "", "filter by file path")
	codeupMrsCommentsListCmd.Flags().String("patchset-biz-ids", "", "comma-separated patchset biz ids")
	addSortFlag(codeupMrsCommentsListCmd)
	codeupMrsCommentsCreateCmd.Flags().String("repo", "", "repository id, alias, org/repo path, or bare name (required)")
	codeupMrsCommentsCreateCmd.Flags().String("local-id", "", "MR local id (required)")
	codeupMrsCommentsCreateCmd.Flags().String("content", "", "comment content (required)")
	codeupMrsCommentsCreateCmd.Flags().String("comment-type", "GLOBAL_COMMENT", "GLOBAL_COMMENT|INLINE_COMMENT")
	codeupMrsCommentsCreateCmd.Flags().String("patchset-biz-id", "", "patchset biz id (GLOBAL_COMMENT: default latest MERGE_SOURCE patchset; INLINE_COMMENT: required)")
	codeupMrsCommentsCreateCmd.Flags().Bool("draft", false, "create as draft")
	codeupMrsCommentsCreateCmd.Flags().Bool("resolved", false, "mark resolved")
	codeupMrsCommentsCreateCmd.Flags().String("file-path", "", "inline: file path")
	codeupMrsCommentsCreateCmd.Flags().Int("line-number", 0, "inline: line number")
	codeupMrsCommentsCreateCmd.Flags().String("from-patchset-biz-id", "", "inline: from patchset")
	codeupMrsCommentsCreateCmd.Flags().String("to-patchset-biz-id", "", "inline: to patchset")
	codeupMrsCommentsCreateCmd.Flags().String("parent-comment-biz-id", "", "reply to comment")
	codeupMrsLabelsListCmd.Flags().String("repo", "", "repository id, alias, org/repo path, or bare name (required)")
	codeupMrsLabelsListCmd.Flags().String("local-id", "", "MR local id (required)")
	codeupMrsLabelsAttachCmd.Flags().String("repo", "", "repository id, alias, org/repo path, or bare name (required)")
	codeupMrsLabelsAttachCmd.Flags().String("local-id", "", "MR local id (required)")
	codeupMrsLabelsAttachCmd.Flags().String("label-ids", "", "comma-separated label ids (required)")
	codeupMrsReviewersAddCmd.Flags().String("repo", "", "repository id, alias, org/repo path, or bare name (required)")
	codeupMrsReviewersAddCmd.Flags().String("local-id", "", "MR local id (required)")
	codeupMrsReviewersAddCmd.Flags().String("reviewer", "", "reviewer userId(s), comma-separated (OpenAPI person/REVIEWER body userIds)")
	codeupMrsCommentsResolveCmd.Flags().String("repo", "", "repository id, alias, org/repo path, or bare name (required)")
	codeupMrsCommentsResolveCmd.Flags().String("local-id", "", "MR local id (required)")
	codeupMrsCommentsResolveCmd.Flags().String("comment-biz-id", "", "comment biz id from comments list (required)")
	codeupMrsCommentsReopenCmd.Flags().String("repo", "", "repository id, alias, org/repo path, or bare name (required)")
	codeupMrsCommentsReopenCmd.Flags().String("local-id", "", "MR local id (required)")
	codeupMrsCommentsReopenCmd.Flags().String("comment-biz-id", "", "comment biz id from comments list (required)")
	codeupMrsCommentsCmd.AddCommand(codeupMrsCommentsListCmd, codeupMrsCommentsCreateCmd, codeupMrsCommentsResolveCmd, codeupMrsCommentsReopenCmd)
	codeupMrsLabelsCmd.AddCommand(codeupMrsLabelsListCmd, codeupMrsLabelsAttachCmd)
	codeupMrsReviewersCmd.AddCommand(codeupMrsReviewersAddCmd)
	codeupMrsCmd.AddCommand(codeupMrsListCmd, codeupMrsGetCmd, codeupMrsUpdateCmd, codeupMrsLinkCmd, codeupMrsUnlinkCmd, codeupMrsDiffsCmd, codeupMrsCommentsCmd, codeupMrsLabelsCmd, codeupMrsReviewersCmd, codeupMrsCreateCmd, codeupMrsMergeCmd, codeupMrsCloseCmd, codeupMrsReviewCmd, codeupMrsReopenCmd)
	codeupCmd.AddCommand(codeupReposCmd, codeupBranchesCmd, codeupFilesCmd, codeupCommitsCmd, codeupCompareCmd, codeupMrsCmd, codeupOpenMrsShortcut)
}
