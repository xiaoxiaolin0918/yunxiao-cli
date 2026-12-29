# 流水线分组（pipeline groups，#457）

OpenAPI（中心版，Flow 域）。路径段是驼峰 `pipelineGroups`，写成 `pipeline-groups` 会 404。

- 列分组：`GET /oapi/v1/flow/organizations/{orgId}/pipelineGroups?perPage=30`。`perPage` 最大 30，分页信息在响应头 `x-total` / `x-next-page`。
- 组内流水线：`GET .../pipelineGroups/pipelines?groupId=<id>`。`groupId=0` 表示未分组。支持 `pipelineName`、`statusList`、`createStartTime`、`createEndTime` 等过滤。
- 迁移：`POST .../pipelineGroups/join?pipelineIds=<逗号分隔>&groupId=<id>`，只走 query，无 body。`groupId=0` 表示移出分组（可用于回滚）。
- 建组：`POST .../pipelineGroups?name=<名>`，本次未封装。

## CLI

```bash
yunxiao pipeline groups list [--page N] [--per-page N] [--all]
yunxiao pipeline groups pipelines --group-id <id> [--name <s>] [--status-list <s>] [--create-start-time <t>] [--create-end-time <t>] [--all]
yunxiao pipeline groups move --pipeline-ids 1,2,3 --group-id <id> --dry-run
yunxiao pipeline groups move --pipeline-ids 1,2,3 --group-id <id> --yes
yunxiao pipeline groups move --pipeline-ids 1,2,3 --group-id 0 --yes
```

## 行为与边界

- `list`：默认 `perPage=30`；`--per-page` 超过 30 截到 30 并写 `meta.warnings`。本页之后还有数据时提示用 `--all` 或 `--page N`。`--all` 以每页 30 翻页，上限 50 页。
- `pipelines`：`--group-id` 必填，必须是非负整数；`0` 时 `meta.group` 为 `ungrouped`。每条流水线补控制台 `url`。
- `move`：high-risk-write。没有 `--yes` 时 exit 10，不发任何请求；`--dry-run` 只预览 POST，不回读。
- **静默部分失败**：批量 join 会跳过当前账号无权限的流水线，接口仍返回 `true`。`move` 在 POST 之后翻完 `pipelineGroups/pipelines?groupId=<目标>`（每页 30）回读，输出 `data.verification`：
  - `expected`：请求的流水线数（去重后），即应迁；
  - `moved` / `moved_ids`：回读时已在目标组的 id，即实迁；移动前已在目标组的也计入；
  - `skipped` / `skipped_ids`：回读时不在目标组的 id，即被跳过（无权限，或 id 不存在）。
  - `--group-id 0` 移出分组时，目标是未分组列表（`groupId=0`），`verification.target` 为 `ungrouped`。
  - 回读失败时给出 `unverified` 和 `read_back_error`。
  - 有 skipped 或 unverified 时仍打印报告，退出码为 1。
- **权限**：需要分组权限和逐条流水线权限。`NotHavePermissionToOperatePipelineGroupError` 实际可能是缺流水线权限；错误 hint 指向 `yunxiao pipeline resource-members list --resource-type pipeline --resource-id <id>`（对无读权限的流水线也能查成员）。
