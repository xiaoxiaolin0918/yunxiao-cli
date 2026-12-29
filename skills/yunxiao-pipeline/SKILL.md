---
name: yunxiao-pipeline
version: 1.2.7
description: "云效 Flow 流水线：列表/详情、YAML、运行 list/get/trigger/cancel/watch、+pending 人工卡点、job pass/refuse --yes。"
metadata:
  requires:
    bins: ["yunxiao"]
  cliHelp: "yunxiao pipeline --help"
---

# pipeline (Flow)

开始前先读 [`../yunxiao-shared/SKILL.md`](../yunxiao-shared/SKILL.md)。

## Shortcuts（优先）

| Shortcut | 说明 | Risk |
|----------|------|------|
| `+failed` | 某流水线最近失败运行摘要（需 `--pipeline-id`） | read |
| `+status` | 最近一次运行状态摘要（默认精简无 globalParams；`--full` 全量；runId 已归一化 #359） | read |
| `+pending` | 列出 WAITING（可选 RUNNING）中未处理人工卡点 | read |
| `+approve` / `+refuse` | 通过/拒绝人工卡点（等同 job pass/refuse，需 `--yes`） | high-risk-write |

```bash
yunxiao pipeline +failed --pipeline-id <id>
yunxiao pipeline +status --pipeline-id <id>
yunxiao pipeline +status --pipeline-id <id> --full   # raw run incl. globalParams (#359)
yunxiao pipeline list
yunxiao pipeline list --all                    # 跟页（ListAll，上限 50）
yunxiao pipeline get --id <id>
```

## 控制台 URL（CLI 0.15.x）

| 对象 | 模式 | 出现位置 |
|------|------|----------|
| 流水线 | `https://flow.aliyun.com/pipelines/{id}` | `data[].url`（list）/ `meta.url`（get） |
| 运行 | `https://flow.aliyun.com/pipelines/{id}/builds/{runId}` | `data[].url` / `meta.url` |

Agents 展示结果时优先附上这些可点击链接。

## 运行（run）

```bash
yunxiao pipeline run list --pipeline-id <id>
yunxiao pipeline run list --pipeline-id <id> --status FAIL
yunxiao pipeline run list --pipeline-id <id> --status WAITING
yunxiao pipeline run latest --pipeline-id <id>
yunxiao pipeline run get --pipeline-id <id> --run-id <rid>
yunxiao pipeline run watch --pipeline-id <id> --run-id <rid>   # exit 0/1/2/3(gate)/4(timeout)
yunxiao pipeline run trigger --pipeline-id <id> --dry-run
# 用户确认后：
yunxiao pipeline run trigger --pipeline-id <id> --yes
yunxiao pipeline run trigger --pipeline-id <id> --branch test --params-file params.json --dry-run
yunxiao pipeline run cancel --pipeline-id <id> --run-id <rid> --dry-run
yunxiao pipeline run cancel --pipeline-id <id> --run-id <rid> --yes
```

`trigger` / `cancel` 为 **high-risk-write**，真发必须 `--yes`。

List 分页：`meta.has_more` / `total` / `page`；完整集用 `pipeline list --all`（见 shared）。缺省单页不得当成全集。

## 任务 / 卡点

```bash
yunxiao status --pipeline-id <id>   # dashboard includes +pending section
yunxiao pipeline +pending --pipeline-id <id>
yunxiao pipeline +pending --all-pipelines --include-running
yunxiao pipeline job log --pipeline-id <id> --run-id <rid> --job-id <jid>
yunxiao pipeline job pass --pipeline-id <id> --run-id <rid> --job-id <jid> --dry-run
yunxiao pipeline job pass --pipeline-id <id> --run-id <rid> --job-id <jid> --yes   # or -y
yunxiao pipeline +approve --pipeline-id <id> --run-id <rid> --job-id <jid> --yes
yunxiao pipeline job refuse --pipeline-id <id> --run-id <rid> --job-id <jid> --dry-run
yunxiao pipeline +refuse --pipeline-id <id> --run-id <rid> --job-id <jid> --yes
```

`pass` / `refuse` / `+approve` / `+refuse` 为 **high-risk-write**，真发必须 `--yes`（或 `-y`）。

`run watch` exit codes：0 success · 1 fail · 2 canceled · 3 gate_paused · 4 timeout。

## YAML 创建 / 更新（high-risk-write）

```bash
yunxiao pipeline create --name ci --file ./pipeline.yaml --dry-run
yunxiao pipeline copy --id <src> --name <new> --dry-run
yunxiao pipeline update --id <id> --name ci --file ./pipeline.yaml --dry-run
# 用户确认后加 --yes
```

`copy` / `clone`：同企业 get YAML + create（无官方 CopyPipeline）。服务连接、代码源、主机组等 YAML 引用按 ID 原样带走。**变量组关联不会被 copy**（关联在 YAML 之外，走 AddPipelineRelations）。新流水线需：

```bash
yunxiao pipeline flow-variable-groups bind --pipeline-id <new> --id <vgId>[,<vgId>...] --yes
yunxiao pipeline flow-variable-groups unbind --pipeline-id <id> --id <vgId> --yes
```

`list`/`get` 的整数 id 用于 bind / AddPipelineRelations，不是目前可被 YAML `variableGroups` 接受的引用（平台会以 HTTP 400 / 1209300「不存在」拒绝这些数字 id 和名称，#420）。创建时不要指望 YAML `variableGroups` 自动带上变量组。不要把加密变量抄进 YAML `variables`；空值同名键会盖住变量组，create/update 会提示。

`--file` 必须是 cwd 下相对路径。

## Flow extras

```bash
yunxiao pipeline service-connections list --type codeup
yunxiao pipeline host-groups list
yunxiao pipeline host-groups list --all                 # 翻完所有页
yunxiao pipeline host-groups list --ids 262334,M6WqqLrLIrPh9KcK   # 按整数 id 或 uuid 过滤（CLI 本地过滤）
yunxiao pipeline host-groups get --id 262334            # 含 hostInfos（主机 IP/状态）；--id 也可传 uuid
yunxiao pipeline groups list [--page N] [--all]       # 流水线分组（pipelineGroups）
yunxiao pipeline groups pipelines --group-id <id>     # 组内流水线；0 = 未分组
yunxiao pipeline groups move --pipeline-ids 1,2,3 --group-id <id> --yes   # 0 = 移出分组
yunxiao pipeline flow-variable-groups list
yunxiao pipeline flow-variable-groups bind --pipeline-id <id> --id <vgId> --dry-run
yunxiao pipeline flow-variable-groups unbind --pipeline-id <id> --id <vgId> --dry-run
yunxiao pipeline resource-members list --resource-type PIPELINE --resource-id <id>
```

`host-groups`（#434）：`list` 每条带 `url: https://flow.aliyun.com/setting/deploy/{id}`。ListHostGroups 分页，`perPage` 默认 10、最大 30；`--per-page` 超过 30 会被 CLI 截到 30（平台对更大值会退回 10）。本页之后还有数据时（`meta.has_more=true`）会给 `meta.warnings`，用 `--all` 翻完。官方文档列了 `ids` 查询参数，但中心版实测被忽略，所以 `--ids`（整数 id 或 uuid）由 CLI 翻完所有页后本地过滤，结果见 `meta.ids_filter`。`list` 的 `hostInfos` 为 null；看主机成员用 `host-groups get --id <整数 id|uuid>`（GetHostGroup，uuid 先经列表解析成整数 id）。

`groups`（#457）封装 Flow 流水线分组 `pipelineGroups`（路径是驼峰，写成 `pipeline-groups` 会 404）。`list` 调 `GET .../pipelineGroups`，`perPage` 最大 30，超过会被截到 30，分页看 `x-total` / `x-next-page`（`meta.total` / `meta.has_more`），`--all` 翻完。`pipelines --group-id <id>` 调 `GET .../pipelineGroups/pipelines?groupId=<id>`，`--group-id 0` 列未分组流水线；可选 `--name`、`--status-list`、`--create-start-time`、`--create-end-time`。`move` 是 high-risk-write，需 `--yes`，没有时 exit 10 且不发请求；调 `POST .../pipelineGroups/join?pipelineIds=<csv>&groupId=<id>`（只走 query，无 body），`--group-id 0` 表示移出分组。平台批量 join 会静默跳过当前账号无权限的流水线，仍返回 `true`，所以 `move` 执行后会翻完目标组（移出时是 `groupId=0` 未分组列表）回读核对，在 `data.verification` 给出 `expected`（应迁）、`moved`（实迁）、`skipped`（被跳过）及对应 id；移动前已在目标组的 id 计入实迁。有被跳过或回读失败（`unverified`）时仍输出报告，但退出码为 1。报错 `NotHavePermissionToOperatePipelineGroupError` 实际可能是缺某条流水线的权限，hint 会指向 `yunxiao pipeline resource-members list --resource-type pipeline --resource-id <id>`。建组（`POST .../pipelineGroups?name=`）暂未封装。

`flow-variable-groups` 是 **Flow 组织级**变量组，与 AppStack `variable-groups` 不同。`list`/`get` 的整数 id 用于 bind / AddPipelineRelations，不是目前可被 YAML `variableGroups` 接受的引用（#420）。`create`/`copy` 不自动关联变量组，新流水线需 `bind`；校验可用 `get --id` 看 `relatedPipelines`。加密变量不要抄进 YAML `variables`。

## Flow 公共 runner 与 Go 镜像（可选）

组织 CI / Flow 公共 runner 上访问 `proxy.golang.org` / `go.dev` 可能 SSL 不稳定。推荐：

- `GOPROXY=https://goproxy.cn,direct`（或企业代理）
- 安装 Go 时优先阿里云镜像，例如：
  `curl -fsSL -o /tmp/go.tgz https://mirrors.aliyun.com/golang/go1.24.4.linux-amd64.tar.gz`

仓库内参考脚本：[`../../scripts/flow-ci.sh`](../../scripts/flow-ci.sh)（父流程可把同内容 `pipeline update` 进 Flow YAML）。

## VM deploy / resource-members write

```bash
yunxiao pipeline vm-deploy get --pipeline-id <id> --deploy-id <did>
yunxiao pipeline vm-deploy stop --pipeline-id <id> --deploy-id <did> --dry-run
yunxiao pipeline resource-members create --resource-type pipeline --resource-id <id> --role-name viewer --user-id <uid> --dry-run
```

`vm-deploy` mutations 与 `resource-members` create|update|delete|transfer-owner 为 **high-risk-write**。
## ManualValidate / 阿里云 UID

人工卡点 `ManualValidate` 在 `validatorType: users` 时，`validators` **只认数字型阿里云 UID**，不认组织成员 hex `userId`、也不认邮箱。

取 UID（需 `ALIBABA_CLOUD_ACCESS_KEY_ID` / `SECRET`）：

```bash
yunxiao organization members list --include-aliyun-uid
yunxiao organization members search --query <name> --include-aliyun-uid
```

用返回的 `aliyunUid`（或 `accountId`）填 YAML。流水线 **resource-members** 权限仍用 hex `userId`，与卡点审批不是同一套 ID。概念见 `docs/wiki/02-domains/pipeline.md`。

## Change safety (#21)
- `pipeline get --id <id> --yaml out.yaml` — write `pipelineConfig.flow` to a file
- `pipeline diff --id <id> --file new.yaml` — stage/job/step summary; `high_risk` on removals/deploy edits
- `pipeline update --validate ...` — GET+diff before PUT; high-risk needs `--yes`; `--validate --dry-run` is diff-only
- Bare `--dry-run` (no `--validate`) only previews the local PUT body (no GET)
- Rename of stage/job/step = remove+add and often `high_risk`; review before `--yes`
- API YAML validation (`errorCode=1209300`) surfaces `error.details.issues` with path + errorMessage

## Queue observability (#23)
- `pipeline +queue [--pipeline-id] [--group private/xxx]` — RUNNING/WAITING across pipelines (cap 50) with wait_seconds
- `pipeline runner-groups list` — discover `runsOn.group` from YAML
- `pipeline runner-groups status --group private/xxx` — waiting/running counts for that group
- `pipeline run get` → `meta.queue` for WAITING/RUNNING
- Note: OpenAPI has no online-executor / queue-depth fields

## 0.16.11 notes

- `+pending --all-pipelines`: mid-scan 403/5xx do not abort; see `meta.scanned`, `meta.skipped_no_permission`, `meta.errors` (and `meta.degraded=true` when any error). Single `--pipeline-id` still hard-fails. Same *idea* as `+queue` partial success; `+queue` still uses its own meta fields.
- `pipeline update --validate`: still writes unless `--dry-run` / `--check`, or noop. Noop (`mode=validate_noop`) only when structural diff is empty **and** full YAML matches (including sources/triggers) **and** `--name` matches current. `--check` = `--validate --dry-run`.

## Browse

- `yunxiao browse pipeline --pipeline-id <id> [--run-id <id>] --print-only`

## trigger 运行变量（#404）

CreatePipelineRun 的自定义 / 运行时变量必须放在 `params.envs` 下，不能与 `branchModeBranchs` / `comment` 平级。平台会静默忽略未知顶层键，流水线回落默认 `APP_NAME`（例如误部署 blade-auth）。

CLI 会把 `--params` 里非保留顶层键自动迁入 `envs`（已有 `envs` 不二次包装），并打印中文 hint。也可用 `--envs`。Windows PowerShell 请用 `--params-file`（UTF-8，可带 BOM）。

保留顶层键：`branchModeBranchs`、`comment`、`envs`、`runningBranchs`、`runningTags`、`runningPipelineArtifacts`、`runningAcrArtifacts`、`runningPackagesArtifacts`。

```bash
# params.json
# {"envs":{"APP_NAME":"blade-gateway","MOUDULE_NAME":"/"}}
yunxiao pipeline run trigger --pipeline-id <id> --branch test --params-file params.json --dry-run
yunxiao pipeline run trigger --pipeline-id <id> --envs '{"APP_NAME":"blade-gateway","MOUDULE_NAME":"/"}' --dry-run
```

## PAC 流水线的 --branch（#442）

PAC 流水线（`pipeline get` 返回 `type: PIPELINEASCODE`）按 YAML `sources.<id>.branch` 克隆代码。`--branch` 只写入 `branchModeBranchs`（分支模式运行分支），不会改变 PAC 的克隆分支。CLI 不能让 `--branch` 对 PAC 生效。

带 `--yes` 真正提交运行时，若请求里有 `branchModeBranchs`，CLI 会先 GET 该流水线。确认是 PAC、未开启分支模式、且请求分支与 YAML 代码源分支不一致时，向 stderr 打印警告，提示先用 `pipeline update` 修改 sources 的 branch。运行仍会继续，不会因此拒跑。`--dry-run` 不额外请求流水线，也不打印这条警告。
