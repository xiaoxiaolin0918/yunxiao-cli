package cmd

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"github.com/yunxiao-cli/yunxiao/internal/client"
	"github.com/yunxiao-cli/yunxiao/internal/output"
	"github.com/yunxiao-cli/yunxiao/internal/pipelineyaml"
	"github.com/yunxiao-cli/yunxiao/internal/risk"
	"github.com/yunxiao-cli/yunxiao/internal/zhiyi"
)

var pipelineCmd = &cobra.Command{
	Use:     "pipeline",
	Aliases: []string{"flow"},
	Short:   "Flow pipelines and run summaries",
	Long: `Pipeline / Flow domain.

+shortcuts:
  yunxiao pipeline +failed --pipeline-id <id>
  yunxiao pipeline +status --pipeline-id <id>
  yunxiao pipeline +pending [--pipeline-id <id>|--all-pipelines]
  yunxiao pipeline +approve|--refuse --pipeline-id <id> --run-id <id> --job-id <id> --yes

Typed:
  yunxiao pipeline list
  yunxiao pipeline run list|latest|get|failed|trigger|cancel|watch
  yunxiao pipeline job log|stop|retry|skip|rerun|pass|refuse --pipeline-id <id> --run-id <id> --job-id <id>

Risk: reads are read; trigger/cancel/job mutations/gates are high-risk-write.
Typed pipeline lifecycle:
  yunxiao pipeline get --id <id>
  yunxiao pipeline create --name <n> --file pipeline.yaml|--content '...'
  yunxiao pipeline copy --id <src> --name <new>
  yunxiao pipeline update --id <id> --name <n> --file pipeline.yaml|--content '...'
  yunxiao pipeline flow-variable-groups bind|unbind --pipeline-id <id> --id <vgId> --yes

Risk: get/list=read; create/copy/update=high-risk-write (YAML replaces pipeline definition).
create/copy do not attach variable-group relations; bind after create (high-risk-write).`,
}

var pipelineListCmd = &cobra.Command{
	Use:   "list",
	Short: "List pipelines",
	Long:  "Risk: read\nHTTP: GET .../pipelines\n\nUse --all to follow pages via client.ListAll (cap 50).",
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		name, _ := cmd.Flags().GetString("name")
		statusList, _ := cmd.Flags().GetString("status-list")
		page, _ := cmd.Flags().GetInt("page")
		perPage, _ := cmd.Flags().GetInt("per-page")
		allPages, _ := cmd.Flags().GetBool("all")
		c, _, err := mustClient()
		if err != nil {
			handleErr(err)
			return
		}
		path, err := c.FlowPath(cmd.Context(), "/pipelines")
		if err != nil {
			handleErr(err)
			return
		}
		q := client.PageQuery(page, perPage)
		if name != "" {
			q["pipelineName"] = name
		}
		if statusList != "" {
			q["statusList"] = statusList
		}
		after := func(out any, meta map[string]any) (any, map[string]any) {
			return zhiyi.AttachPipelineURLs(out), meta
		}
		if allPages {
			handleErr(runReadAll(cmd.Context(), c, "GET", path, q, perPage, map[string]any{"risk": risk.Read}, after))
			return
		}
		handleErr(runRead(cmd.Context(), c, "GET", path, q, nil, map[string]any{"risk": risk.Read}, after))
	},
}
var pipelineRunCmd = &cobra.Command{
	Use:   "run",
	Short: "Pipeline run queries",
}

var pipelineJobCmd = &cobra.Command{
	Use:   "job",
	Short: "Pipeline job queries",
}

var pipelineRunListCmd = &cobra.Command{
	Use:   "list",
	Short: "List pipeline runs",
	Long:  "Risk: read\nHTTP: GET .../pipelines/{id}/runs\n\nDefault order: newest first by update/create time. Client-side --sort applies within the current page. Use --sort asc for oldest first.",
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		pid, _ := cmd.Flags().GetString("pipeline-id")
		status, _ := cmd.Flags().GetString("status")
		page, _ := cmd.Flags().GetInt("page")
		perPage, _ := cmd.Flags().GetInt("per-page")
		if err := requireFlags("pipeline-id", pid); err != nil {
			handleErr(err)
			return
		}
		c, _, err := mustClient()
		if err != nil {
			handleErr(err)
			return
		}
		path, err := c.FlowPath(cmd.Context(), "/pipelines/"+pid+"/runs")
		if err != nil {
			handleErr(err)
			return
		}
		q := client.PageQuery(page, perPage)
		if status != "" {
			q["status"] = status
		}
		sortFlag, _ := cmd.Flags().GetString("sort")
		after, err := afterSortByTime(sortFlag, func(out any, meta map[string]any) (any, map[string]any) {
			return zhiyi.AttachPipelineRunURLs(out, pid), meta
		})
		if err != nil {
			handleErr(err)
			return
		}
		handleErr(runRead(cmd.Context(), c, "GET", path, q, nil, map[string]any{"risk": risk.Read}, after))
	},
}

var pipelineRunLatestCmd = &cobra.Command{
	Use:   "latest",
	Short: "Get latest pipeline run",
	Long:  "Risk: read\nHTTP: GET .../pipelines/{id}/runs/latestPipelineRun",
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		pid, _ := cmd.Flags().GetString("pipeline-id")
		if err := requireFlags("pipeline-id", pid); err != nil {
			handleErr(err)
			return
		}
		c, _, err := mustClient()
		if err != nil {
			handleErr(err)
			return
		}
		path, err := c.FlowPath(cmd.Context(), "/pipelines/"+pid+"/runs/latestPipelineRun")
		if err != nil {
			handleErr(err)
			return
		}
		handleErr(runRead(cmd.Context(), c, "GET", path, nil, nil, map[string]any{"risk": risk.Read}, func(out any, meta map[string]any) (any, map[string]any) {
			zhiyi.EnrichPipelineRunMeta(meta, asStringMap(out), pid)
			return out, meta
		}))
	},
}

var pipelineRunGetCmd = &cobra.Command{
	Use:   "get",
	Short: "Get a pipeline run by ID",
	Long:  "Risk: read\nHTTP: GET .../pipelines/{id}/runs/{runId}\n\nFor WAITING/RUNNING runs, meta.queue adds wait_seconds, runner_groups (from pipeline YAML runsOn.group), and waiting_jobs when present.",
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		pid, _ := cmd.Flags().GetString("pipeline-id")
		rid, _ := cmd.Flags().GetString("run-id")
		if err := requireFlags("pipeline-id", pid, "run-id", rid); err != nil {
			handleErr(err)
			return
		}
		c, _, err := mustClient()
		if err != nil {
			handleErr(err)
			return
		}
		path, err := c.FlowPath(cmd.Context(), "/pipelines/"+pid+"/runs/"+rid)
		if err != nil {
			handleErr(err)
			return
		}
		handleErr(runRead(cmd.Context(), c, "GET", path, nil, nil, map[string]any{"risk": risk.Read}, func(out any, meta map[string]any) (any, map[string]any) {
			rm := asStringMap(out)
			zhiyi.EnrichPipelineRunMeta(meta, rm, pid)
			enrichRunQueueMeta(cmd.Context(), c, pid, rm, meta)
			return out, meta
		}))
	},
}

var pipelineRunFailedCmd = &cobra.Command{
	Use:   "failed",
	Short: "Summarize latest failed pipeline run(s)",
	Long:  "Risk: read\nHTTP: GET .../pipelines/{id}/runs?status=FAIL",
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		pid, _ := cmd.Flags().GetString("pipeline-id")
		perPage, _ := cmd.Flags().GetInt("per-page")
		if err := requireFlags("pipeline-id", pid); err != nil {
			handleErr(err)
			return
		}
		c, _, err := mustClient()
		if err != nil {
			handleErr(err)
			return
		}
		path, err := c.FlowPath(cmd.Context(), "/pipelines/"+pid+"/runs")
		if err != nil {
			handleErr(err)
			return
		}
		q := map[string]string{"status": "FAIL", "page": "1", "perPage": strconv.Itoa(perPage)}
		if globalDryRun {
			handleErr(output.DryRunResult(string(risk.Read), c.Preview("GET", path, q, nil)))
			return
		}
		var runs any
		if err := c.Get(cmd.Context(), path, q, &runs); err != nil {
			handleErr(err)
			return
		}
		runs = zhiyi.AttachPipelineRunURLs(runs, pid)
		summary := map[string]any{"pipeline_id": pid, "status": "FAIL", "runs": runs}
		lpath, err := c.FlowPath(cmd.Context(), "/pipelines/"+pid+"/runs/latestPipelineRun")
		if err == nil {
			var latest any
			if err := c.Get(cmd.Context(), lpath, nil, &latest); err == nil {
				summary["latest_run"] = zhiyi.AttachPipelineRunURLs(latest, pid)
			}
		}
		meta := map[string]any{"risk": risk.Read}
		if lm, ok := summary["latest_run"].(map[string]any); ok {
			zhiyi.EnrichPipelineRunMeta(meta, lm, pid)
		} else if u := zhiyi.PipelineURL(pid); u != "" {
			meta["url"] = u
		}
		handleErr(output.Success(summary, meta))
	},
}

var pipelineJobLogCmd = &cobra.Command{
	Use:   "log",
	Short: "Get job run log",
	Long:  "Risk: read\nHTTP: GET .../pipelines/{id}/runs/{runId}/job/{jobId}/log",
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		pid, _ := cmd.Flags().GetString("pipeline-id")
		rid, _ := cmd.Flags().GetString("run-id")
		jid, _ := cmd.Flags().GetString("job-id")
		if err := requireFlags("pipeline-id", pid, "run-id", rid, "job-id", jid); err != nil {
			handleErr(err)
			return
		}
		c, _, err := mustClient()
		if err != nil {
			handleErr(err)
			return
		}
		path, err := c.FlowPath(cmd.Context(), "/pipelines/"+pid+"/runs/"+rid+"/job/"+jid+"/log")
		if err != nil {
			handleErr(err)
			return
		}
		handleErr(runRead(cmd.Context(), c, "GET", path, nil, nil, map[string]any{"risk": risk.Read}, nil))
	},
}

var pipelineRunTriggerCmd = &cobra.Command{
	Use:   "trigger",
	Short: "Trigger a pipeline run (high-risk-write)",
	Long: `Risk: high-risk-write

HTTP: POST .../pipelines/{id}/runs

Optional --params is a JSON object (or string) passed as API params.
Runtime / runningConfig variables (APP_NAME, MOUDULE_NAME, ...) must live
under params.envs — the platform silently ignores unknown top-level keys
and falls back to pipeline defaults (#404). This command moves non-reserved
top-level keys into envs (reserved: branchModeBranchs, comment, envs,
runningBranchs, runningTags, runningPipelineArtifacts, runningAcrArtifacts,
runningPackagesArtifacts) without wrapping an existing envs object again,
and prints a Chinese hint when it does so.

Optional --envs is a JSON object merged into params.envs (wins on conflict).
Optional --params-file reads the same JSON as --params (UTF-8, BOM stripped;
preferred on Windows PowerShell where inline quotes are often stripped).
Optional --branch sets branchModeBranchs via params shorthand.
PAC pipelines (type PIPELINEASCODE) clone the branch in YAML sources, so --branch does not change that clone branch (#442).
When the run is submitted with --yes and the requested branch differs from the YAML source branch, a warning is printed on stderr.
--dry-run does not look up the pipeline and does not print this warning.

Use --dry-run to print the final request body before --yes.

  yunxiao pipeline run trigger --pipeline-id <id> --branch test --params-file params.json --dry-run
  yunxiao pipeline run trigger --pipeline-id <id> --envs '{"APP_NAME":"blade-gateway","MOUDULE_NAME":"/"}' --dry-run`,
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		pid, _ := cmd.Flags().GetString("pipeline-id")
		branch, _ := cmd.Flags().GetString("branch")
		paramsJSON, _ := cmd.Flags().GetString("params")
		paramsFile, _ := cmd.Flags().GetString("params-file")
		envsJSON, _ := cmd.Flags().GetString("envs")
		comment, _ := cmd.Flags().GetString("comment")
		if err := requireFlags("pipeline-id", pid); err != nil {
			handleErr(err)
			return
		}
		c, _, err := mustClient()
		if err != nil {
			handleErr(err)
			return
		}
		path, err := c.FlowPath(cmd.Context(), "/pipelines/"+pid+"/runs")
		if err != nil {
			handleErr(err)
			return
		}
		paramsField, ok, hint, err := preparePipelineRunTriggerParams(paramsJSON, paramsFile, envsJSON, branch, comment)
		if err != nil {
			handleErr(err)
			return
		}
		if hint != "" {
			fmt.Fprintln(output.Stderr, hint)
		}
		warnIfPACIgnoresBranch(cmd.Context(), c, pid, paramsField, ok)
		body := map[string]any{}
		if ok {
			body["params"] = paramsField
		}
		handleErr(runJSONMutating(cmd.Context(), c, "pipeline run trigger", risk.HighRiskWrite, "POST", path, nil, body, func(out any, meta map[string]any) (any, map[string]any) {
			meta["pipeline_id"] = pid
			zhiyi.EnrichPipelineRunMeta(meta, asStringMap(out), pid)
			return out, meta
		}))
	},
}

var pipelineJobStopCmd = &cobra.Command{
	Use:   "stop",
	Short: "Stop a pipeline job run (high-risk-write)",
	Long:  "Risk: high-risk-write\nHTTP: PUT .../pipelineRuns/{runId}/jobs/{jobId}/stop",
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		pid, _ := cmd.Flags().GetString("pipeline-id")
		rid, _ := cmd.Flags().GetString("run-id")
		jid, _ := cmd.Flags().GetString("job-id")
		if err := requireFlags("pipeline-id", pid, "run-id", rid, "job-id", jid); err != nil {
			handleErr(err)
			return
		}
		c, _, err := mustClient()
		if err != nil {
			handleErr(err)
			return
		}
		path, err := c.FlowPath(cmd.Context(), "/pipelines/"+pid+"/pipelineRuns/"+rid+"/jobs/"+jid+"/stop")
		if err != nil {
			handleErr(err)
			return
		}
		handleErr(runJSONMutating(cmd.Context(), c, "pipeline job stop", risk.HighRiskWrite, "PUT", path, nil, nil, nil))
	},
}

var pipelineRunCancelCmd = &cobra.Command{
	Use:   "cancel",
	Short: "Cancel / stop an entire pipeline run (high-risk-write)",
	Long:  "Risk: high-risk-write\nHTTP: PUT .../pipelines/{id}/runs/{runId}  (UpdatePipelineRun / 终止流水线运行)",
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		pid, _ := cmd.Flags().GetString("pipeline-id")
		rid, _ := cmd.Flags().GetString("run-id")
		if err := requireFlags("pipeline-id", pid, "run-id", rid); err != nil {
			handleErr(err)
			return
		}
		c, _, err := mustClient()
		if err != nil {
			handleErr(err)
			return
		}
		path, err := c.FlowPath(cmd.Context(), "/pipelines/"+pid+"/runs/"+rid)
		if err != nil {
			handleErr(err)
			return
		}
		handleErr(runJSONMutating(cmd.Context(), c, "pipeline run cancel", risk.HighRiskWrite, "PUT", path, nil, nil, func(out any, meta map[string]any) (any, map[string]any) {
			meta["pipeline_id"] = pid
			meta["run_id"] = rid
			m := asStringMap(out)
			if m == nil {
				m = map[string]any{"pipelineId": pid, "pipelineRunId": rid}
			}
			zhiyi.EnrichPipelineRunMeta(meta, m, pid)
			return out, meta
		}))
	},
}

var pipelineJobRetryCmd = &cobra.Command{
	Use: "retry", Short: "Retry a pipeline job (high-risk-write)",
	Long: "Risk: high-risk-write\nHTTP: PUT .../jobs/{jobId}/retry",
	Run:  pipelineJobAction("pipeline job retry", "retry", "PUT", risk.HighRiskWrite),
}
var pipelineJobSkipCmd = &cobra.Command{
	Use: "skip", Short: "Skip a pipeline job (high-risk-write)",
	Long: "Risk: high-risk-write\nHTTP: PUT .../jobs/{jobId}/skip",
	Run:  pipelineJobAction("pipeline job skip", "skip", "PUT", risk.HighRiskWrite),
}
var pipelineJobRerunCmd = &cobra.Command{
	Use: "rerun", Short: "Rerun a pipeline job (deploy jobs; high-risk-write)",
	Long: "Risk: high-risk-write\nHTTP: PUT .../jobs/{jobId}/rerun",
	Run:  pipelineJobAction("pipeline job rerun", "rerun", "PUT", risk.HighRiskWrite),
}

var pipelineJobPassCmd = &cobra.Command{
	Use: "pass", Short: "Pass a manual validation gate (high-risk-write)",
	Long: "Risk: high-risk-write\nHTTP: POST .../jobs/{jobId}/pass",
	Run:  pipelineJobAction("pipeline job pass", "pass", "POST", risk.HighRiskWrite),
}
var pipelineJobRefuseCmd = &cobra.Command{
	Use: "refuse", Short: "Refuse a manual validation gate (high-risk-write)",
	Long: "Risk: high-risk-write\nHTTP: POST .../jobs/{jobId}/refuse",
	Run:  pipelineJobAction("pipeline job refuse", "refuse", "POST", risk.HighRiskWrite),
}

var pipelineFailedShortcut = &cobra.Command{
	Use:   "+failed",
	Short: "Shortcut: latest failed run summary",
	Long:  "Risk: read",
	Run: func(cmd *cobra.Command, args []string) {
		pipelineRunFailedCmd.Run(cmd, args)
	},
}

var pipelineStatusShortcut = &cobra.Command{
	Use:   "+status",
	Short: "Shortcut: latest run status summary for a pipeline",
	Long: `Risk: read
HTTP: GET .../pipelines/{id}/runs/latestPipelineRun

Default output is a compact projection (#359): pipeline_id, top-level status /
resultStatus / runId, and latest_run with runId (normalized from pipelineRunId),
timing, url, and stages/jobs status digest. Omits globalParams and other bulky
config that often carries plaintext credentials/paths. Use --full for the raw
latestPipelineRun object (pre-#359 shape).`,
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		pid, _ := cmd.Flags().GetString("pipeline-id")
		full, _ := cmd.Flags().GetBool("full")
		if err := requireFlags("pipeline-id", pid); err != nil {
			handleErr(err)
			return
		}
		c, _, err := mustClient()
		if err != nil {
			handleErr(err)
			return
		}
		path, err := c.FlowPath(cmd.Context(), "/pipelines/"+pid+"/runs/latestPipelineRun")
		if err != nil {
			handleErr(err)
			return
		}
		if globalDryRun {
			preview := any(c.Preview("GET", path, nil, nil))
			if !full {
				preview = requestPreviewWithProjection{
					RequestPreview: c.Preview("GET", path, nil, nil),
					Projection:     map[string]any{"mode": "summary", "source": "default"},
				}
			}
			handleErr(output.DryRunResult(string(risk.Read), preview))
			return
		}
		var latest map[string]any
		if err := c.Get(cmd.Context(), path, nil, &latest); err != nil {
			handleErr(err)
			return
		}
		meta := map[string]any{"risk": risk.Read}
		zhiyi.EnrichPipelineRunMeta(meta, latest, pid)
		if full {
			latestAny := zhiyi.AttachPipelineRunURLs(latest, pid)
			// #359: API returns pipelineRunId; agents often read runId — normalize both ways.
			if m, ok := latestAny.(map[string]any); ok {
				zhiyi.EnsurePipelineRunID(m)
			}
			summary := map[string]any{
				"pipeline_id": pid,
				"latest_run":  latestAny,
			}
			for _, k := range []string{"status", "resultStatus", "pipelineRunId", "runId", "startTime", "endTime"} {
				if m, ok := latestAny.(map[string]any); ok {
					if v, ok := m[k]; ok {
						summary[k] = v
						continue
					}
				}
				if v, ok := latest[k]; ok {
					summary[k] = v
				}
			}
			handleErr(output.Success(summary, meta))
			return
		}
		runSummary := zhiyi.SummaryPipelineRun(latest, pid)
		summary := map[string]any{
			"pipeline_id": pid,
			"latest_run":  runSummary,
		}
		meta["projection"] = "summary"
		for _, k := range []string{"status", "resultStatus", "runId", "pipelineRunId", "startTime", "endTime"} {
			if v, ok := runSummary[k]; ok {
				summary[k] = v
			}
		}
		handleErr(output.Success(summary, meta))
	},
}

var pipelineGetCmd = &cobra.Command{
	Use:   "get",
	Short: "Get pipeline detail (includes pipelineConfig)",
	Long:  "Risk: read\nHTTP: GET .../pipelines/{id}\nSource: operations/flow/pipeline.ts getPipelineFunc\n\nUse --yaml <file> to write pipelineConfig.flow to a local YAML file.",
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		id, _ := cmd.Flags().GetString("id")
		yamlOut, _ := cmd.Flags().GetString("yaml")
		if err := requireFlags("id", id); err != nil {
			handleErr(err)
			return
		}
		c, _, err := mustClient()
		if err != nil {
			handleErr(err)
			return
		}
		path, err := c.FlowPath(cmd.Context(), "/pipelines/"+id)
		if err != nil {
			handleErr(err)
			return
		}
		if yamlOut != "" {
			var raw map[string]any
			if globalDryRun {
				handleErr(output.DryRunResult(string(risk.Read), c.Preview("GET", path, nil, nil)))
				return
			}
			if err := c.Get(cmd.Context(), path, nil, &raw); err != nil {
				handleErr(err)
				return
			}
			flow, err := pipelineyaml.ExtractFlowYAML(raw)
			if err != nil {
				handleErr(err)
				return
			}
			if err := writePipelineYAMLFile(yamlOut, flow); err != nil {
				handleErr(err)
				return
			}
			meta := map[string]any{"risk": risk.Read, "yaml_file": yamlOut, "bytes": len(flow)}
			zhiyi.EnrichPipelineMeta(meta, raw)
			if _, ok := meta["url"]; !ok {
				if u := zhiyi.PipelineURL(id); u != "" {
					meta["url"] = u
				}
			}
			handleErr(output.Success(map[string]any{
				"pipeline_id": id,
				"yaml_file":   yamlOut,
				"bytes":       len(flow),
			}, meta))
			return
		}
		handleErr(runRead(cmd.Context(), c, "GET", path, nil, nil, map[string]any{"risk": risk.Read}, func(out any, meta map[string]any) (any, map[string]any) {
			zhiyi.EnrichPipelineMeta(meta, asStringMap(out))
			if _, ok := meta["url"]; !ok {
				if u := zhiyi.PipelineURL(id); u != "" {
					meta["url"] = u
				}
			}
			return out, meta
		}))
	},
}

var pipelineCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create a pipeline from YAML (high-risk-write)",
	Long: `Risk: high-risk-write
HTTP: POST .../pipelines  body {name, content}
Source: operations/flow/pipeline.ts createPipelineFunc / CreatePipelineSchema
Provide YAML via --file (relative) or --content.

The platform currently rejects YAML variableGroups that use the integer id from list/get, and group names, with HTTP 400 / 1209300 「不存在」 (#420). OpenAPI does not return the UI「变量组 ID»; the CLI does not invent a second id.
Empty YAML variables mask same-named keys in a bound variable group. Prefer bind after create (#421).
Encrypted variable values must not be copied into YAML variables.`,
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		name, _ := cmd.Flags().GetString("name")
		contentFlag, _ := cmd.Flags().GetString("content")
		file, _ := cmd.Flags().GetString("file")
		if err := requireFlags("name", name); err != nil {
			handleErr(err)
			return
		}
		content, err := readContentOrFile(contentFlag, file)
		if err != nil {
			handleErr(err)
			return
		}
		vgReport := pipelineyaml.AnalyzeYAMLVariables(content)
		c, _, err := mustClient()
		if err != nil {
			handleErr(err)
			return
		}
		path, err := c.FlowPath(cmd.Context(), "/pipelines")
		if err != nil {
			handleErr(err)
			return
		}
		body := map[string]any{"name": name, "content": content}
		preview := c.Preview("POST", path, nil, map[string]any{
			"name": name, "content_bytes": len(content), "content_preview": truncateStr(content, 200),
		})
		if globalDryRun {
			meta := attachYAMLVariableWarnings(map[string]any{"risk": risk.HighRiskWrite}, vgReport)
			handleErr(output.DryRunResultWithMeta(string(risk.HighRiskWrite), preview, meta))
			return
		}
		handleErr(runMutating("pipeline create", risk.HighRiskWrite, false, globalYes, preview, func() error {
			var out any
			if err := c.Post(cmd.Context(), path, body, &out); err != nil {
				return err
			}
			meta := attachYAMLVariableWarnings(map[string]any{"risk": risk.HighRiskWrite}, vgReport)
			zhiyi.EnrichPipelineMeta(meta, asStringMap(out))
			return output.Success(out, meta)
		}))
	},
}

var pipelineCopyCmd = &cobra.Command{
	Use:     "copy",
	Aliases: []string{"clone"},
	Short:   "Copy a pipeline (get YAML + create; high-risk-write)",
	Long: `Risk: high-risk-write
HTTP: GET .../pipelines/{id} then POST .../pipelines  body {name, content}
No official CopyPipeline OpenAPI; client-side get+create in the same organization.

YAML references (service connections, code sources, host groups) are reused by
ID as-is — they must exist in the current org. Cross-org copy is not supported.

Variable-group *relations* are not copied: copy is get YAML + create, and
associations live outside the YAML (AddPipelineRelations). After copy, bind:
  yunxiao pipeline flow-variable-groups bind --pipeline-id <new> --id <vgId> --yes
The platform currently rejects YAML variableGroups that use list/get integer
ids or group names (HTTP 400 / 1209300 「不存在」, #420).

  yunxiao pipeline copy --id <src> --name <new> --dry-run
  yunxiao pipeline copy --id <src> --name <new> --yes
  yunxiao pipeline clone --id <src> --name <new> --yes`,
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		id, _ := cmd.Flags().GetString("id")
		name, _ := cmd.Flags().GetString("name")
		if err := requireFlags("id", id, "name", name); err != nil {
			handleErr(err)
			return
		}
		c, _, err := mustClient()
		if err != nil {
			handleErr(err)
			return
		}
		srcName, content, err := fetchPipelineNameAndFlow(cmd.Context(), c, id)
		if err != nil {
			handleErr(fmt.Errorf("pipeline copy: get source %s: %w", id, err))
			return
		}
		path, err := c.FlowPath(cmd.Context(), "/pipelines")
		if err != nil {
			handleErr(err)
			return
		}
		body := map[string]any{"name": name, "content": content}
		preview := c.Preview("POST", path, nil, map[string]any{
			"name":               name,
			"content_bytes":      len(content),
			"content_preview":    truncateStr(content, 200),
			"source_pipeline_id": id,
			"source_name":        srcName,
		})
		handleErr(runMutating("pipeline copy", risk.HighRiskWrite, globalDryRun, globalYes, preview, func() error {
			var out any
			if err := c.Post(cmd.Context(), path, body, &out); err != nil {
				return err
			}
			meta := map[string]any{
				"risk":               risk.HighRiskWrite,
				"source_pipeline_id": id,
				"source_name":        srcName,
				"content_bytes":      len(content),
				"refs_note":          "YAML refs (service connections / host groups / sources) reused by ID; same org only. Variable-group relations are not copied. The platform currently rejects YAML variableGroups that use list/get integer ids or names (HTTP 400 / 1209300, #420). Bind after copy (#421).",
			}
			zhiyi.EnrichPipelineMeta(meta, asStringMap(out))
			return output.Success(out, meta)
		}))
	},
}

var pipelineUpdateCmd = &cobra.Command{
	Use:   "update",
	Short: "Update pipeline name + YAML content (high-risk-write)",
	Long: `Risk: high-risk-write
HTTP: PUT .../pipelines/{id}  body {name, content}
Source: operations/flow/pipeline.ts updatePipelineFunc / UpdatePipelineSchema
Both --name and YAML (--file|--content) are required by the OpenAPI.

--validate: diff-then-write (STILL WRITES unless paired with --dry-run, or when the structural diff is empty).
Upstream has no dedicated validate endpoint; this is the client-side safety net.
High-risk diffs (removed stages/jobs, deploy/script-like edits) require --yes.
Noop (mode=validate_noop) only when structural diff is empty AND full YAML matches (incl. sources/triggers) AND --name matches current; otherwise still PUTs.
With --validate --dry-run (or --check), only the diff is returned (no PUT).
Bare --dry-run (without --validate) still only previews the local PUT body (no GET).`,
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		id, _ := cmd.Flags().GetString("id")
		name, _ := cmd.Flags().GetString("name")
		contentFlag, _ := cmd.Flags().GetString("content")
		file, _ := cmd.Flags().GetString("file")
		validate, _ := cmd.Flags().GetBool("validate")
		check, _ := cmd.Flags().GetBool("check")
		if check {
			validate = true
			globalDryRun = true
		}
		if err := requireFlags("id", id, "name", name); err != nil {
			handleErr(err)
			return
		}
		content, err := readContentOrFile(contentFlag, file)
		if err != nil {
			handleErr(err)
			return
		}
		vgReport := pipelineyaml.AnalyzeYAMLVariables(content)
		c, _, err := mustClient()
		if err != nil {
			handleErr(err)
			return
		}
		path, err := c.FlowPath(cmd.Context(), "/pipelines/"+id)
		if err != nil {
			handleErr(err)
			return
		}
		var diffResult any
		if validate {
			curName, cur, err := fetchPipelineNameAndFlow(cmd.Context(), c, id)
			if err != nil {
				handleErr(fmt.Errorf("validate/diff: get current flow: %w", err))
				return
			}
			diff, err := pipelineyaml.DiffYAML(cur, content)
			if err != nil {
				handleErr(err)
				return
			}
			diffResult = diff
			if globalDryRun {
				meta := attachYAMLVariableWarnings(map[string]any{"risk": risk.Read, "validate": true}, vgReport)
				if u := zhiyi.PipelineURL(id); u != "" {
					meta["url"] = u
				}
				handleErr(output.Success(map[string]any{
					"pipeline_id": id,
					"name":        name,
					"diff":        diff,
					"mode":        "validate_dry_run",
				}, meta))
				return
			}
			// Noop only when structural units, full YAML (incl. sources/triggers), and name all match.
			if diff.Unchanged() && pipelineyaml.EqualFlowContent(cur, content) && strings.TrimSpace(name) == strings.TrimSpace(curName) {
				meta := attachYAMLVariableWarnings(map[string]any{"risk": risk.Read, "validate": true, "noop": true}, vgReport)
				if u := zhiyi.PipelineURL(id); u != "" {
					meta["url"] = u
				}
				handleErr(output.Success(map[string]any{
					"pipeline_id": id,
					"name":        name,
					"diff":        diff,
					"mode":        "validate_noop",
					"message":     "no-op: flow and name unchanged, version not bumped",
				}, meta))
				return
			}
			if diff.HighRisk && !globalYes {
				handleErr(fmt.Errorf("validate: high-risk pipeline changes detected (%s); re-run with --yes after review", diff.Summary))
				return
			}
		}
		body := map[string]any{"name": name, "content": content}
		preview := c.Preview("PUT", path, nil, map[string]any{
			"name": name, "content_bytes": len(content), "content_preview": truncateStr(content, 200), "diff": diffResult,
		})
		if globalDryRun {
			meta := attachYAMLVariableWarnings(map[string]any{"risk": risk.HighRiskWrite, "diff": diffResult}, vgReport)
			handleErr(output.DryRunResultWithMeta(string(risk.HighRiskWrite), preview, meta))
			return
		}
		handleErr(runMutating("pipeline update", risk.HighRiskWrite, false, globalYes, preview, func() error {
			var out any
			if err := c.Put(cmd.Context(), path, body, &out); err != nil {
				return err
			}
			meta := attachYAMLVariableWarnings(map[string]any{"risk": risk.HighRiskWrite}, vgReport)
			if diffResult != nil {
				meta["diff"] = diffResult
				meta["validated"] = validate
			}
			zhiyi.EnrichPipelineMeta(meta, asStringMap(out))
			if _, ok := meta["url"]; !ok {
				if u := zhiyi.PipelineURL(id); u != "" {
					meta["url"] = u
				}
			}
			return output.Success(out, meta)
		}))
	},
}

func truncateStr(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

var pipelineSCCmd = &cobra.Command{Use: "service-connections", Aliases: []string{"sc"}, Short: "Flow service connections"}
var pipelineHGCmd = &cobra.Command{Use: "host-groups", Short: "Flow host groups"}
var pipelineFlowVGCmd = &cobra.Command{
	Use:     "flow-variable-groups",
	Aliases: []string{"flow-vg"},
	Short:   "Flow org-level variable groups (distinct from AppStack VG)",
	Long: `Flow organization-level variable groups (not AppStack variable-groups).

list/get/create/update/delete manage the group itself.
bind/unbind associate an existing group with a pipeline (Add/DeletePipelineRelations).

pipeline create and copy do not attach variable-group relations. Bind after creating
a new pipeline. The --id used here is the integer id from list/get.

  yunxiao pipeline flow-variable-groups bind --pipeline-id <id> --id <vgId>[,<vgId>...] --dry-run
  yunxiao pipeline flow-variable-groups bind --pipeline-id <id> --id <vgId>[,<vgId>...] --yes
  yunxiao pipeline flow-variable-groups unbind --pipeline-id <id> --id <vgId> --dry-run
  yunxiao pipeline flow-variable-groups unbind --pipeline-id <id> --id <vgId> --yes
  yunxiao pipeline flow-variable-groups get --id <vgId>   # verify relatedPipelines`,
}
var pipelineRMCmd = &cobra.Command{Use: "resource-members", Short: "Flow resource members"}

var pipelineSCListCmd = &cobra.Command{
	Use:   "list",
	Short: "List service connections",
	Long:  "Risk: read\nHTTP: GET .../flow/.../serviceConnections?sericeConnectionType=\nNote: query key spelling matches OpenAPI typo (sericeConnectionType).\nSource: operations/flow/serviceConnection.ts",
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		typ, _ := cmd.Flags().GetString("type")
		if err := requireFlags("type", typ); err != nil {
			handleErr(err)
			return
		}
		c, _, err := mustClient()
		if err != nil {
			handleErr(err)
			return
		}
		path, err := c.FlowPath(cmd.Context(), "/serviceConnections")
		if err != nil {
			handleErr(err)
			return
		}
		q := map[string]string{"sericeConnectionType": typ}
		handleErr(runRead(cmd.Context(), c, "GET", path, q, nil, map[string]any{"risk": risk.Read}, nil))
	},
}

var pipelineHGListCmd = &cobra.Command{
	Use:   "list",
	Short: "List host groups",
	Long: "Risk: read\nHTTP: GET .../flow/.../hostGroups (ListHostGroups)\nSource: operations/flow/hostGroup.ts\n\n" +
		"Each item gets url: https://flow.aliyun.com/setting/deploy/{id} (#434).\n" +
		"Pagination: page/perPage (API default perPage 10, max 30; --per-page above 30 is clamped to 30 because the API falls back to 10).\n" +
		"Use --all to follow every page. When meta.has_more is true a warning says so.\n" +
		"--ids accepts comma-separated integer ids or uuids: the CLI follows all pages and filters locally,\n" +
		"because the live ListHostGroups ignored the ids query. meta.ids_filter reports matched/missing.\n" +
		"list leaves hostInfos null; use host-groups get --id <id|uuid> for hosts.",
	Run: func(cmd *cobra.Command, args []string) {
		handleErr(runHostGroupsList(cmd))
	},
}

var pipelineFlowVGListCmd = &cobra.Command{
	Use:   "list",
	Short: "List Flow variable groups",
	Long: `Risk: read
HTTP: GET .../flow/.../variableGroups
Source: operations/flow/variableGroups.ts

The integer id is the OpenAPI / AddPipelineRelations id (same as ListPipelineRelations
refObjectId). Official YAML docs say to put that id in variableGroups, but the platform
currently returns 1209300 「不存在」 for those ids and for group names (#420). The UI
「变量组 ID」is not returned by this API. After create, associate groups with
AddPipelineRelations (yunxiao pipeline flow-variable-groups bind --pipeline-id <id> --id <vgId> --yes, #421).
Encrypted variable values stay ciphertext; do not copy them into YAML variables.`,
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		page, _ := cmd.Flags().GetInt("page")
		perPage, _ := cmd.Flags().GetInt("per-page")
		c, _, err := mustClient()
		if err != nil {
			handleErr(err)
			return
		}
		path, err := c.FlowPath(cmd.Context(), "/variableGroups")
		if err != nil {
			handleErr(err)
			return
		}
		q := map[string]string{}
		if page > 0 {
			q["page"] = strconv.Itoa(page)
		}
		if perPage > 0 {
			q["perPage"] = strconv.Itoa(perPage)
		}
		handleErr(runRead(cmd.Context(), c, "GET", path, q, nil, map[string]any{"risk": risk.Read}, attachFlowVGIDUsageNote))
	},
}

var pipelineFlowVGGetCmd = &cobra.Command{
	Use:   "get",
	Short: "Get a Flow variable group",
	Long: `Risk: read
HTTP: GET .../variableGroups/{id}

The integer id is the OpenAPI / AddPipelineRelations bind id, not a YAML variableGroups
id the platform currently accepts. See list help and #420. Encrypted values stay ciphertext.`,
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		id, _ := cmd.Flags().GetString("id")
		if err := requireFlags("id", id); err != nil {
			handleErr(err)
			return
		}
		c, _, err := mustClient()
		if err != nil {
			handleErr(err)
			return
		}
		path, err := c.FlowPath(cmd.Context(), "/variableGroups/"+id)
		if err != nil {
			handleErr(err)
			return
		}
		handleErr(runRead(cmd.Context(), c, "GET", path, nil, nil, map[string]any{"risk": risk.Read}, attachFlowVGIDUsageNote))
	},
}

func attachFlowVGIDUsageNote(out any, meta map[string]any) (any, map[string]any) {
	if meta == nil {
		meta = map[string]any{}
	}
	meta["yaml_variable_groups"] = pipelineyaml.ListGetIDUsageNote()
	return out, meta
}

func attachYAMLVariableWarnings(meta map[string]any, report pipelineyaml.YAMLVariableReport) map[string]any {
	if meta == nil {
		meta = map[string]any{}
	}
	if len(report.Warnings) == 0 {
		return meta
	}
	meta["warnings"] = report.Warnings
	if len(report.EmptyVariableKeys) > 0 {
		meta["empty_variable_keys"] = report.EmptyVariableKeys
	}
	if len(report.VariableGroups) > 0 {
		meta["variable_groups"] = report.VariableGroups
	}
	return meta
}

var pipelineFlowVGCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create Flow variable group (high-risk-write)",
	Long: `Risk: high-risk-write
HTTP: POST .../variableGroups with query params name, variables (JSON string), optional description
Source: createFlowVariableGroupFunc — OpenAPI uses query, not JSON body.`,
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		name, _ := cmd.Flags().GetString("name")
		varsJSON, _ := cmd.Flags().GetString("variables")
		desc, _ := cmd.Flags().GetString("description")
		if err := requireFlags("name", name, "variables", varsJSON); err != nil {
			handleErr(err)
			return
		}
		// validate JSON array
		var raw any
		if err := json.Unmarshal([]byte(varsJSON), &raw); err != nil {
			handleErr(fmt.Errorf("invalid --variables JSON: %w", err))
			return
		}
		c, _, err := mustClient()
		if err != nil {
			handleErr(err)
			return
		}
		path, err := c.FlowPath(cmd.Context(), "/variableGroups")
		if err != nil {
			handleErr(err)
			return
		}
		q := map[string]string{"name": name, "variables": varsJSON}
		if desc != "" {
			q["description"] = desc
		}
		handleErr(runJSONMutating(cmd.Context(), c, "pipeline flow-variable-groups create", risk.HighRiskWrite, "POST", path, q, nil, nil))
	},
}

var pipelineFlowVGUpdateCmd = &cobra.Command{
	Use:   "update",
	Short: "Update Flow variable group (high-risk-write)",
	Long:  "Risk: high-risk-write\nHTTP: PUT .../variableGroups/{id} with query name,variables[,description]",
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		id, _ := cmd.Flags().GetString("id")
		name, _ := cmd.Flags().GetString("name")
		varsJSON, _ := cmd.Flags().GetString("variables")
		desc, _ := cmd.Flags().GetString("description")
		if err := requireFlags("id", id, "name", name, "variables", varsJSON); err != nil {
			handleErr(err)
			return
		}
		var raw any
		if err := json.Unmarshal([]byte(varsJSON), &raw); err != nil {
			handleErr(fmt.Errorf("invalid --variables JSON: %w", err))
			return
		}
		c, _, err := mustClient()
		if err != nil {
			handleErr(err)
			return
		}
		path, err := c.FlowPath(cmd.Context(), "/variableGroups/"+id)
		if err != nil {
			handleErr(err)
			return
		}
		q := map[string]string{"name": name, "variables": varsJSON}
		if desc != "" {
			q["description"] = desc
		}
		handleErr(runJSONMutating(cmd.Context(), c, "pipeline flow-variable-groups update", risk.HighRiskWrite, "PUT", path, q, nil, nil))
	},
}

var pipelineFlowVGDeleteCmd = &cobra.Command{
	Use:   "delete",
	Short: "Delete Flow variable group (high-risk-write)",
	Long:  "Risk: high-risk-write\nHTTP: DELETE .../variableGroups/{id}",
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		id, _ := cmd.Flags().GetString("id")
		if err := requireFlags("id", id); err != nil {
			handleErr(err)
			return
		}
		c, _, err := mustClient()
		if err != nil {
			handleErr(err)
			return
		}
		path, err := c.FlowPath(cmd.Context(), "/variableGroups/"+id)
		if err != nil {
			handleErr(err)
			return
		}
		handleErr(runJSONMutating(cmd.Context(), c, "pipeline flow-variable-groups delete", risk.HighRiskWrite, "DELETE", path, nil, nil, nil))
	},
}

var pipelineFlowVGBindCmd = &cobra.Command{
	Use:   "bind",
	Short: "Bind variable groups to a pipeline (high-risk-write)",
	Long: `Risk: high-risk-write
HTTP: POST .../pipelines/{pipelineId}/pipelineObjRel/add?relObjectType=VARIABLE_GROUP&relObjectIds=
Source: AddPipelineRelations — associates existing Flow variable groups with a pipeline.

pipeline create / copy only write YAML and do not copy UI/OpenAPI variable-group
relations. Bind after creating a new pipeline. --id is the OpenAPI integer id
from list/get (comma-separated for multiple groups).

The platform currently rejects YAML variableGroups that use those same
list/get ids or group names (HTTP 400 / 1209300 「不存在」, #420). Prefer bind
for new pipelines.

  yunxiao pipeline flow-variable-groups bind --pipeline-id <id> --id <vgId>[,<vgId>...] --dry-run
  yunxiao pipeline flow-variable-groups bind --pipeline-id <id> --id <vgId>[,<vgId>...] --yes

Verify with: yunxiao pipeline flow-variable-groups get --id <vgId> (relatedPipelines)`,
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		pipelineID, _ := cmd.Flags().GetString("pipeline-id")
		idFlag, _ := cmd.Flags().GetString("id")
		if err := requireFlags("pipeline-id", pipelineID, "id", idFlag); err != nil {
			handleErr(err)
			return
		}
		ids, err := parseCSVIds(idFlag)
		if err != nil {
			handleErr(err)
			return
		}
		c, _, err := mustClient()
		if err != nil {
			handleErr(err)
			return
		}
		path, err := c.FlowPath(cmd.Context(), "/pipelines/"+pipelineID+"/pipelineObjRel/add")
		if err != nil {
			handleErr(err)
			return
		}
		q := map[string]string{
			"relObjectType": "VARIABLE_GROUP",
			"relObjectIds":  strings.Join(ids, ","),
		}
		handleErr(runJSONMutating(cmd.Context(), c, "pipeline flow-variable-groups bind", risk.HighRiskWrite, "POST", path, q, nil, func(out any, meta map[string]any) (any, map[string]any) {
			if meta == nil {
				meta = map[string]any{}
			}
			meta["pipeline_id"] = pipelineID
			meta["variable_group_ids"] = ids
			meta["verify"] = "yunxiao pipeline flow-variable-groups get --id " + ids[0]
			return out, meta
		}))
	},
}

var pipelineFlowVGUnbindCmd = &cobra.Command{
	Use:   "unbind",
	Short: "Unbind a variable group from a pipeline (high-risk-write)",
	Long: `Risk: high-risk-write
HTTP: DELETE .../pipelines/{pipelineId}/pipelineObjRel/VARIABLE_GROUP/remove/{vgId}
Source: DeletePipelineRelations — removes one variable-group association.

unbind accepts a single --id (the official path takes one relObjectId).

  yunxiao pipeline flow-variable-groups unbind --pipeline-id <id> --id <vgId> --dry-run
  yunxiao pipeline flow-variable-groups unbind --pipeline-id <id> --id <vgId> --yes`,
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		pipelineID, _ := cmd.Flags().GetString("pipeline-id")
		idFlag, _ := cmd.Flags().GetString("id")
		if err := requireFlags("pipeline-id", pipelineID, "id", idFlag); err != nil {
			handleErr(err)
			return
		}
		ids, err := parseCSVIds(idFlag)
		if err != nil {
			handleErr(err)
			return
		}
		if len(ids) != 1 {
			handleErr(fmt.Errorf("unbind accepts one variable group --id (got %d); official DeletePipelineRelations removes a single relObjectId", len(ids)))
			return
		}
		c, _, err := mustClient()
		if err != nil {
			handleErr(err)
			return
		}
		path, err := c.FlowPath(cmd.Context(), "/pipelines/"+pipelineID+"/pipelineObjRel/VARIABLE_GROUP/remove/"+ids[0])
		if err != nil {
			handleErr(err)
			return
		}
		handleErr(runJSONMutating(cmd.Context(), c, "pipeline flow-variable-groups unbind", risk.HighRiskWrite, "DELETE", path, nil, nil, func(out any, meta map[string]any) (any, map[string]any) {
			if meta == nil {
				meta = map[string]any{}
			}
			meta["pipeline_id"] = pipelineID
			meta["variable_group_id"] = ids[0]
			return out, meta
		}))
	},
}

func parseCSVIds(s string) ([]string, error) {
	var ids []string
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		ids = append(ids, part)
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf("missing --id")
	}
	return ids, nil
}

var pipelineRMListCmd = &cobra.Command{
	Use:   "list",
	Short: "List members of a Flow resource",
	Long:  "Risk: read\nHTTP: GET .../resourceMembers/resourceTypes/{type}/resourceIds/{id}\nSource: listResourceMembersFunc",
	Run: func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		rtype, _ := cmd.Flags().GetString("resource-type")
		rid, _ := cmd.Flags().GetString("resource-id")
		if err := requireFlags("resource-type", rtype, "resource-id", rid); err != nil {
			handleErr(err)
			return
		}
		c, _, err := mustClient()
		if err != nil {
			handleErr(err)
			return
		}
		path, err := c.FlowPath(cmd.Context(), "/resourceMembers/resourceTypes/"+rtype+"/resourceIds/"+rid)
		if err != nil {
			handleErr(err)
			return
		}
		handleErr(runRead(cmd.Context(), c, "GET", path, nil, nil, map[string]any{"risk": risk.Read}, nil))
	},
}

func pipelineJobAction(action, suffix, method string, level risk.Level) func(*cobra.Command, []string) {
	return func(cmd *cobra.Command, args []string) {
		flagOrg(globalOrg)
		pid, _ := cmd.Flags().GetString("pipeline-id")
		rid, _ := cmd.Flags().GetString("run-id")
		jid, _ := cmd.Flags().GetString("job-id")
		if err := requireFlags("pipeline-id", pid, "run-id", rid, "job-id", jid); err != nil {
			handleErr(err)
			return
		}
		c, _, err := mustClient()
		if err != nil {
			handleErr(err)
			return
		}
		path, err := c.FlowPath(cmd.Context(), "/pipelines/"+pid+"/pipelineRuns/"+rid+"/jobs/"+jid+"/"+suffix)
		if err != nil {
			handleErr(err)
			return
		}
		handleErr(runJSONMutating(cmd.Context(), c, action, level, method, path, nil, nil, nil))
	}
}

func init() {
	pipelineGetCmd.Flags().String("id", "", "pipeline id (required)")
	pipelineGetCmd.Flags().String("yaml", "", "write pipelineConfig.flow to this file path")
	pipelineCreateCmd.Flags().String("name", "", "pipeline name (required, max 60)")
	pipelineCreateCmd.Flags().String("content", "", "pipeline YAML content")
	pipelineCreateCmd.Flags().String("file", "", "relative path to YAML file")
	pipelineCopyCmd.Flags().String("id", "", "source pipeline id (required)")
	pipelineCopyCmd.Flags().String("name", "", "new pipeline name (required, max 60)")
	pipelineUpdateCmd.Flags().String("id", "", "pipeline id (required)")
	pipelineUpdateCmd.Flags().String("name", "", "pipeline name (required)")
	pipelineUpdateCmd.Flags().String("content", "", "pipeline YAML content")
	pipelineUpdateCmd.Flags().String("file", "", "relative path to YAML file")
	pipelineUpdateCmd.Flags().Bool("validate", false, "diff-then-write (STILL WRITES; pair with --dry-run for check-only; empty diff skips PUT)")
	pipelineUpdateCmd.Flags().Bool("check", false, "alias for --validate --dry-run (check-only, never PUT)")
	pipelineListCmd.Flags().String("name", "", "pipeline name filter")
	pipelineListCmd.Flags().String("status-list", "", "comma-separated status list")
	pipelineListCmd.Flags().Int("page", 1, "page")
	pipelineListCmd.Flags().Int("per-page", 20, "per page")
	pipelineListCmd.Flags().Bool("all", false, "follow all pages (ListAll, max 50)")
	pipelineRunListCmd.Flags().String("pipeline-id", "", "pipeline id (required)")
	pipelineRunListCmd.Flags().String("status", "", "run status filter e.g. FAIL|SUCCESS|RUNNING")
	pipelineRunListCmd.Flags().Int("page", 1, "page")
	pipelineRunListCmd.Flags().Int("per-page", 20, "per page")
	addSortFlag(pipelineRunListCmd)
	pipelineRunLatestCmd.Flags().String("pipeline-id", "", "pipeline id (required)")
	pipelineRunGetCmd.Flags().String("pipeline-id", "", "pipeline id (required)")
	pipelineRunGetCmd.Flags().String("run-id", "", "pipeline run id (required)")
	pipelineRunFailedCmd.Flags().String("pipeline-id", "", "pipeline id (required)")
	pipelineRunFailedCmd.Flags().Int("per-page", 5, "how many failed runs to return")
	pipelineJobLogCmd.Flags().String("pipeline-id", "", "pipeline id (required)")
	pipelineJobLogCmd.Flags().String("run-id", "", "pipeline run id (required)")
	pipelineJobLogCmd.Flags().String("job-id", "", "job id (required)")
	pipelineFailedShortcut.Flags().String("pipeline-id", "", "pipeline id (required)")
	pipelineFailedShortcut.Flags().Int("per-page", 5, "how many failed runs")
	pipelineStatusShortcut.Flags().String("pipeline-id", "", "pipeline id (required)")
	pipelineStatusShortcut.Flags().Bool("full", false, "return raw latestPipelineRun (includes globalParams); default is compact summary (#359)")

	pipelinePendingShortcut.Flags().String("pipeline-id", "", "pipeline id (optional with --all-pipelines)")
	pipelinePendingShortcut.Flags().Bool("all-pipelines", false, "ListAll pipelines when --pipeline-id empty (page budget ~50 pages; hard-cap 50 pipelines)")
	pipelinePendingShortcut.Flags().Bool("include-running", false, "also scan RUNNING runs (default WAITING only)")
	pipelinePendingShortcut.Flags().Int("page", 1, "run list page")
	pipelinePendingShortcut.Flags().Int("per-page", 20, "run list per page")

	pipelineRunWatchCmd.Flags().String("pipeline-id", "", "pipeline id (required)")
	pipelineRunWatchCmd.Flags().String("run-id", "", "pipeline run id (required)")
	pipelineRunWatchCmd.Flags().Duration("interval", 0, "poll interval (default 5s)")
	pipelineRunWatchCmd.Flags().Duration("timeout", 0, "overall timeout (default 30m)")

	for _, sc := range []*cobra.Command{pipelineApproveShortcut, pipelineRefuseShortcut} {
		sc.Flags().String("pipeline-id", "", "pipeline id (required)")
		sc.Flags().String("run-id", "", "pipeline run id (required)")
		sc.Flags().String("job-id", "", "job id (required)")
	}

	pipelineRunTriggerCmd.Flags().String("pipeline-id", "", "pipeline id (required)")
	pipelineRunTriggerCmd.Flags().String("branch", "", "optional branch (branchModeBranchs)")
	pipelineRunTriggerCmd.Flags().String("params", "", "JSON params object or string; runtime vars belong in envs")
	pipelineRunTriggerCmd.Flags().String("params-file", "", "UTF-8 file for --params JSON (BOM stripped; preferred on Windows)")
	pipelineRunTriggerCmd.Flags().String("envs", "", "JSON object of runtime variables, merged into params.envs")
	pipelineRunTriggerCmd.Flags().String("comment", "", "run comment")
	pipelineJobStopCmd.Flags().String("pipeline-id", "", "pipeline id (required)")
	pipelineJobStopCmd.Flags().String("run-id", "", "pipeline run id (required)")
	pipelineJobStopCmd.Flags().String("job-id", "", "job id (required)")
	for _, jc := range []*cobra.Command{pipelineJobRetryCmd, pipelineJobSkipCmd, pipelineJobRerunCmd, pipelineJobPassCmd, pipelineJobRefuseCmd} {
		jc.Flags().String("pipeline-id", "", "pipeline id (required)")
		jc.Flags().String("run-id", "", "pipeline run id (required)")
		jc.Flags().String("job-id", "", "job id (required)")
	}
	pipelineJobCmd.AddCommand(pipelineJobLogCmd, pipelineJobStopCmd, pipelineJobRetryCmd, pipelineJobSkipCmd, pipelineJobRerunCmd, pipelineJobPassCmd, pipelineJobRefuseCmd)
	pipelineRunCancelCmd.Flags().String("pipeline-id", "", "pipeline id (required)")
	pipelineRunCancelCmd.Flags().String("run-id", "", "pipeline run id (required)")
	pipelineRunCmd.AddCommand(pipelineRunListCmd, pipelineRunLatestCmd, pipelineRunGetCmd, pipelineRunFailedCmd, pipelineRunTriggerCmd, pipelineRunCancelCmd, pipelineRunWatchCmd)
	pipelineSCListCmd.Flags().String("type", "", "service connection type (required; query key sericeConnectionType)")
	pipelineHGListCmd.Flags().String("name", "", "host group name filter")
	pipelineHGListCmd.Flags().String("ids", "", "comma-separated host group integer ids or uuids (filtered locally across all pages)")
	pipelineHGListCmd.Flags().Int("page", 1, "page")
	pipelineHGListCmd.Flags().Int("per-page", 20, "per page (API max 30)")
	pipelineHGListCmd.Flags().Bool("all", false, "follow all pages")
	pipelineHGGetCmd.Flags().String("id", "", "host group integer id or uuid (required)")
	pipelineFlowVGListCmd.Flags().Int("page", 1, "page")
	pipelineFlowVGListCmd.Flags().Int("per-page", 10, "per page (max 30)")
	pipelineFlowVGGetCmd.Flags().String("id", "", "variable group id (required)")
	pipelineFlowVGCreateCmd.Flags().String("name", "", "name (required)")
	pipelineFlowVGCreateCmd.Flags().String("variables", "", "JSON array [{name,value,isEncrypted}] (required)")
	pipelineFlowVGCreateCmd.Flags().String("description", "", "description")
	pipelineFlowVGUpdateCmd.Flags().String("id", "", "id (required)")
	pipelineFlowVGUpdateCmd.Flags().String("name", "", "name (required)")
	pipelineFlowVGUpdateCmd.Flags().String("variables", "", "JSON array (required)")
	pipelineFlowVGUpdateCmd.Flags().String("description", "", "description")
	pipelineFlowVGDeleteCmd.Flags().String("id", "", "id (required)")
	pipelineFlowVGBindCmd.Flags().String("pipeline-id", "", "pipeline id (required)")
	pipelineFlowVGBindCmd.Flags().String("id", "", "variable group id(s), comma-separated (required)")
	pipelineFlowVGUnbindCmd.Flags().String("pipeline-id", "", "pipeline id (required)")
	pipelineFlowVGUnbindCmd.Flags().String("id", "", "variable group id (required; single)")
	pipelineRMListCmd.Flags().String("resource-type", "", "resource type (required)")
	pipelineRMListCmd.Flags().String("resource-id", "", "resource id (required)")
	pipelineSCCmd.AddCommand(pipelineSCListCmd)
	pipelineHGCmd.AddCommand(pipelineHGListCmd, pipelineHGGetCmd)
	pipelineFlowVGCmd.AddCommand(pipelineFlowVGListCmd, pipelineFlowVGGetCmd, pipelineFlowVGCreateCmd, pipelineFlowVGUpdateCmd, pipelineFlowVGDeleteCmd, pipelineFlowVGBindCmd, pipelineFlowVGUnbindCmd)
	pipelineRMCmd.AddCommand(pipelineRMListCmd)
	pipelineCmd.AddCommand(pipelineListCmd, pipelineGetCmd, pipelineCreateCmd, pipelineCopyCmd, pipelineUpdateCmd, pipelineDiffCmd, pipelineRunCmd, pipelineJobCmd, pipelineSCCmd, pipelineHGCmd, pipelineFlowVGCmd, pipelineRMCmd, pipelineRunnerGroupsCmd, pipelineFailedShortcut, pipelineStatusShortcut, pipelinePendingShortcut, pipelineQueueShortcut, pipelineApproveShortcut, pipelineRefuseShortcut)
}
