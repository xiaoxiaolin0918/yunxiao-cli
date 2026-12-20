# 流水线主机组（host-groups，#434）

官方 OpenAPI：

- [ListHostGroups](https://help.aliyun.com/zh/yunxiao/developer-reference/listhostgroups)：`GET .../flow/.../hostGroups`，查询参数 `name`、`ids`、`page`、`perPage`（默认 10，最大 30）等；分页信息在响应头 `x-page` / `x-per-page` / `x-total` / `x-total-pages` / `x-next-page`。
- [GetHostGroup](https://help.aliyun.com/zh/yunxiao/developer-reference/gethostgroup)：`GET .../flow/.../hostGroups/{id}`，`id` 为整数；返回 `hostInfos`（`ip`、`instanceName`、`machineSn`、`status`）。

## CLI

```bash
yunxiao pipeline host-groups list
yunxiao pipeline host-groups list --all
yunxiao pipeline host-groups list --ids 262334,M6WqqLrLIrPh9KcK
yunxiao pipeline host-groups get --id 262334
yunxiao pipeline host-groups get --id M6WqqLrLIrPh9KcK
```

## 行为与边界

- **控制台链接**：`list` 每条、`get` 的 `data` 都补 `url: https://flow.aliyun.com/setting/deploy/{id}`（`get` 同时写 `meta.url`）。
- **分页**：`list` 默认发 `page=1&perPage=20`。中心版实测：`perPage` 大于 30 时平台不报错，而是退回每页 10 条；CLI 因此把大于 30 的 `--per-page` 截到 30，并在 `meta.warnings` 说明。本页之后还有数据（`meta.has_more=true`）时也会给 warning，提示用 `--all` 或 `--page`。`--all` 以每页 30 翻完所有页（上限 50 页）。
- **`--ids`**：官方文档列出 `ids` 查询参数，但 2026-12-20 中心版实测传整数 id 或 uuid 都被忽略，仍返回全部。CLI 仍把 `ids` 发给平台，同时翻完所有页，再按整数 `id` 或 `uuid` 本地过滤；`meta.ids_filter` 给出 `requested` / `matched` / `missing`，有未找到项时写 warning。带 `--ids` 的 `--dry-run` 仍只预览单页请求。
- **详情**：`list` 的 `hostInfos` 为 null。`host-groups get --id` 调 GetHostGroup 返回主机成员。`--id` 传 uuid 时，CLI 先翻完列表找到对应整数 id 再查详情（直接用 uuid 调详情接口平台返回 HTTP 400，要求 Long）；`meta.resolved_from_uuid` 记录原 uuid。不存在的整数 id 平台返回 HTTP 404 `InvalidHostGroup.NOTFOUND`。
- 以上均为只读接口。
