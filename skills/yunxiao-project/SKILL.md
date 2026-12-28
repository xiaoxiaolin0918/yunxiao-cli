---
name: yunxiao-project
version: "1.4.17"
description: "云效 Projex：列项目、搜/看/建工作项、评论、关联、自定义字段、附件上传。用户问需求/任务/缺陷/主题/风险/关联/项目列表时使用。"
metadata:
  requires:
    bins: ["yunxiao"]
  cliHelp: "yunxiao project --help"
---

# project / workitem (Projex)

开始前先读 [`../yunxiao-shared/SKILL.md`](../yunxiao-shared/SKILL.md)。

> List / search 的 `meta` 可能含 `has_more`；缺席 ≠ 全集完整（见 shared）。

## Shortcuts（优先）

| Shortcut | 说明 | Risk |
|----------|------|------|
| `yunxiao status` | 聚合：指派给我的未完成工作项 + 开放 MR（可选 pending gates） | read |
| `project +my-open-items` | 指派给我且未完成的工作项（默认 category=Req，statusStage=1,2） | read |
| `project +created-by-me` | 我创建的工作项（可用 `--status-stage` 过滤未完成） | read |

```bash
yunxiao status
yunxiao project +my-open-items
yunxiao project +my-open-items --category Task --space-id <projectId>
```

## Typed commands

```bash
yunxiao project list --name demo
yunxiao project labels list --space-id <id>   # id/name/color (#141)；缺省可用 profile.space_id
yunxiao project labels create --name "快速通道" --color "#4676E5" --dry-run  # write；真发需 --yes
yunxiao workitem search --assigned-to self --category Req
yunxiao workitem search --category Req --labels <label-id>[,id2] --all  # CONTAINS；CSV label ids (#141)
yunxiao workitem search --subject "登录" --status-stage 1,2
yunxiao workitem search --category Bug --subject-all "清空,筛选" --recent-days 30  # AND 标题 + 近 N 天 gmtModified (#368)
# 周报日期窗口 + 跟页（meta.total / --all；oapi 响应可能无 finishTime）
yunxiao workitem search --category Req --created-after "2026-09-01 00:00:00" --created-before "2026-09-07 23:59:59" --all
yunxiao workitem search --category Bug --status 100005,100010 --status-stage 1,2
yunxiao workitem get --id <workItemId>                      # 默认 brief（0.16.34+）
yunxiao workitem get --id <workItemId> --fields description  # 只要描述全文
yunxiao workitem get --id <workItemId> --full               # 原始完整对象（customFieldValues 等）
yunxiao workitem comments list --id <id>   # newest first; --sort asc for oldest
# OAPI 仅 list+create；delete/update 走 AccessKey RPC（需 ALIBABA_CLOUD_ACCESS_KEY_*）
yunxiao workitem comments delete --id <id|serial> --comment-id <cid> --dry-run

See wiki: [workitem-comments-oapi-gaps.md](../../docs/wiki/02-domains/workitem-comments-oapi-gaps.md)（OAPI vs AccessKey RPC）。
yunxiao workitem comments delete --id <id|serial> --comment-id <cid> --yes   # high-risk-write
yunxiao workitem comments update --id <id> --comment-id <cid> --content-file ./note.md --dry-run
yunxiao workitem search --creator self --category Task --status-stage 1,2
yunxiao workitem comment --id <id> --content "进度更新" --dry-run   # write
yunxiao workitem comment --id <id> --content "进度更新"             # write
# Windows 中文：勿依赖 PowerShell --content；写 UTF-8 文件后：
yunxiao workitem comment --id <id> --content-file ./note.md --dry-run
# Windows 中文：subject/description/custom-fields 优先写 UTF-8 文件（去 BOM），勿依赖 WinPS 内联 argv
yunxiao workitem create --space-id <sid> --type-id <tid> --assigned-to self \
  --subject-file ./title.txt --description-file ./desc.md --custom-fields-file ./cf.json --dry-run
yunxiao workitem create --space-id <sid> --type-id <tid> --subject "t" --assigned-to self --custom-fields '{"fid":"v"}' --dry-run
yunxiao workitem types list [--space-id <sid>]                # 缺省合并全部类别（含缺陷）（#99）
yunxiao workitem statuses --space-id <sid> --type-id <tid>    # 类型状态表 + meta.default_status_id（#118）
yunxiao workitem relations list --id <id> --relation-type ASSOCIATED
yunxiao workitem relations create --id <id> --related-id <rid> --relation-type ASSOCIATED --dry-run
yunxiao workitem create --space-id <sid> --type-id <tid> --subject "title" --assigned-to self --dry-run
yunxiao workitem update --id <id> --assigned-to self --dry-run      # write
yunxiao workitem update --id <id> --labels <id1>,<id2> --dry-run    # write；REPLACE 整表 (#141)
yunxiao workitem update --id <id> --status <statusId>               # write
yunxiao workitem update --id <id> --status <cancelStatusId> --cancel-reason "不再需要" --dry-run
```

| Command | Risk |
|---------|------|
| `project list` / `project labels list` / `workitem search` / `workitem get` / `workitem comments list` | read |
| `project labels create` | write（先 `--dry-run`；真发 `--yes`） |
| `workitem types list` / `workitem statuses` | read |
| `workitem create` / `workitem comment` / `workitem update` | write（先 `--dry-run` 预览） |
| `workitem comments update` | write（AccessKey RPC；先 `--dry-run`） |
| `workitem comments delete` | high-risk-write（AccessKey RPC；`--yes`；勿用 OAPI raw DELETE） |
| `workitem delete` | high-risk-write（`--yes`） |

## 参数提示

- `--category`：`Req` | `Task` | `Bug` | `Topic` | `Risk` 等；`workitem types list` 缺省（或 `--category all`）会**并发拉全部类别合并**（每项注入 `category`，`meta.categories` 注明；个别类别失败只 warning + `meta.categories_failed`）（#99）
- `--assigned-to`：**仅** `workitem create` / `update` / `+bug-create` / `+risk-create` / `+req-create` 支持 `self`、ASCII userId，或中文显示名（#367，与 `organization +member-resolve` 同一精确匹配；重名报错）。`workitem search --assigned-to` **只**解析 `self` / userId，**不要**传显示名。
- `--space-id`：Projex 项目/空间 id；`workitem types list` 可缺省回落 `profile.space_id`（#385）
- `project labels`（#141）：`list` 只读返回 id/name/color；`create` 需 `--name`（`--color` 默认 `#A773E0`），先 `--dry-run` 再 `--yes`；`--space-id` 可缺省为 `profile.space_id`
- `workitem search --labels`（#141）：CSV label id，映射官方 tag 过滤器（`fieldIdentifier/className=tag`，`multiList`，`CONTAINS`），可与 `--assigned-to` / `--status` 等组合
- `workitem search --subject-all` / `--recent-days`（#368）：多词标题 **AND**（同组多个 subject CONTAINS；支持中文逗号）；`--recent-days N` → `--updated-after`=(今天-N) 00:00:00 Asia/Shanghai，与显式 `--updated-after` 互斥。现场对账优先「多词 + 近 N 天」降噪声。`--rank` / `--as-items` 字段精简本版未做，见 wiki [workitem-search-noise.md](../../docs/wiki/02-domains/workitem-search-noise.md)。
- `workitem update --labels`（#141）：**REPLACE** 整表标签（非追加）；安全做法：先 `workitem get`，合并 id 后再 `--labels a,b,c`；id 发现用 `project labels list`。create 也可用 `--labels`
- `workitem update --description`（#448）：不带 `--format-type` 时先 GET 工作项，把当前 `formatType` 原样放进 PUT（`--dry-run` 也会读），避免服务端把 MARKDOWN 描述改成 RICHTEXT。`--format-type MARKDOWN|RICHTEXT` 显式指定格式；只传 `--format-type` 时会把当前描述一起重发。读不到工作项时停止更新，不发 PUT。工作项没有 `formatType` 且新描述含 Markdown 语法时，stderr 给中文 warning，dry-run 信封 `request.hint` 给出 `--format-type MARKDOWN` 的下一步命令。`--custom-fields` 里带 `description` 时同样保留原格式。
- `--content-file`：评论正文 UTF-8 文件（自动去 BOM）；Windows 写中文评论优先用此，避免 PowerShell 编码乱码
- `workitem create` 的 `--subject-file` / `--description-file` / `--custom-fields-file`：同上（UTF-8 去 BOM；与内联 flag 互斥）；Windows 含中文建单优先用文件入参（#85）
- `workitem create` 必填预检；`--priority`/list 自定义字段支持显示值→option id（#126）（0.16.33+，#95）：POST 前（`--dry-run` 也会）读一次类型字段配置，缺失字段**一次性**报出：`error.subtype=missing_required_fields`，按 `error.details.missing[]` 的 `field_id` / `pass_via` / `options` 一次补齐（通常写进 `--custom-fields-file`），不要逐个试错。字段配置读不到 / 为空时只告警（`meta.precheck.status=skipped|empty`，看 `meta.precheck.warning`）照常创建，401 直接失败；带服务端 `defaultValue` 的字段不检查（列在 `skipped_default`）。实测验证只在 **play 沙箱**做（ZYPT 只允许 `--dry-run`）。**不要默认加 `--no-precheck`**；怀疑误报时，把 `error.details.missing` 报告给用户并询问，而不是绕过。
- `workitem create` dateTime 自定义字段归一化（#431）：`format=dateTime` 的自定义字段可传 epoch 秒（10 位）/ 毫秒（13 位，数字或数字字符串）、`YYYY-MM-DD HH:MM:SS`、`YYYY-MM-DD HH:MM`、`YYYY-MM-DDTHH:MM[:SS]`、`YYYY-MM-DD`（补 00:00:00）或带时区的 RFC3339；CLI 按 Asia/Shanghai 归一化为 `YYYY-MM-DD HH:MM:SS` 后再发送 / 预览（`--dry-run` 同样）。无法识别的值（如 `next tuesday`、非 10/13 位数字）客户端拒绝：`error.subtype=invalid_datetime_value`，`error.details` 含 `field_id` / `value` / `expected_format` / `example`，不 POST。归一化与 #126 显示值解析共用同一次 fields GET，发生在必填预检判断之前，所以 `--no-precheck` 下也会归一化；字段配置读不到 / 为空时无法判断字段类型，保持原值照常发送。范围：`workitem create` 总会归一化；`+risk-create` / `+req-create` 只在会走字段配置读取时归一化（未加 `--no-precheck`，或 `--priority` 仍是待解析的显示值；dateTime 只能来自 profile `workitem_defaults`）；`+bug-create`、`workitem update`、`workitem transition` **不**做归一化。`format=date` 的字段不受影响。
- `workitem create` / `+bug-create` 遇 `工作项类型未启用`（#99）：报错自动附带该 space 已启用类型 `error.details.available_types[]`（`id` / `name` / `category`，`subtype=workitem_type_not_enabled`），直接挑一个 id 重试，不必再跑一次 types list
- `workitem +bug-create`（必填预检同 create / #107，`--no-precheck` 可跳过） 的 `--title-file` / `--description-file`：同上；对齐 create（#89）；租户快捷建缺陷见 skill `yunxiao-zhiyi-ops`
- `workitem +risk-create` / `+req-create`（#128 / #419）：`--title-file` / `--description-file` 同上；`--priority` 支持 别名 / `workitem_defaults` 显示值 / 类型字段配置里的唯一显示值（如 `高`，经 `yunxiao workitem fields --type-id <risk>` 同一 GET 解析为 option id）/ option id（`--priority ""` 整体省略）。解析失败客户端拦截（`error.subtype=invalid_option_value`，hint 指向 `workitem fields`），不把显示值交给平台吃 400。`--no-precheck` 跳过必填预检，但仍会解析 `高` 这类显示值。`--assignee <显示名|self>` 与 `--assigned-to <userId|self>` 二选一（#387）；需 profile（`space_id` + type 解析）；默认不带 `--sprint`
- 不确定 schema 时：`yunxiao schema workitem.comment` / `workitem.search`

## 主题 / 风险 (Topic / Risk)

- **只能在项目设置 UI 启用类型**：没有用于启用 Topic/Risk 的 OpenAPI；未启用时 create 会返回 `工作项类型未启用！`（CLI 会附 `error.details.available_types` 可用类型清单，#99）。
- **不要传 `--sprint`**：Topic/Risk 通常没有迭代字段；API 会返回 `未启用此字段【迭代】`。`yunxiao workitem create --help` 也会提示这一点。
- 风险 / 需求优先用快捷创建（#128 / #419）：`workitem +risk-create` / `+req-create` 从 profile 解析 type id（`risk_type_id` / `req_type_id`，缺省时取 workitem_defaults/workflows 里唯一的对应 category 条目；多个会报候选），优先级支持 别名 / 显示值（含字段配置 options，不只是 workitem_defaults 里那一条默认显示值）/ option id，解析失败客户端拦截并提示 `workitem fields --type-id <type>`，默认**不**带 sprint，`--assignee` 可传组织成员显示名或 `self`（#387；显示名走 members:search 精确解析，歧义报候选）；复用 #95 必填预检（`--no-precheck` 跳过预检，但仍解析显示值）。无 profile 时仍用手拼 `workitem create`。
- 创建后用 `profile.workflows` 对应 `type_id` 的状态别名做 `+transition`；类别使用 `Topic` 或 `Risk`。

```bash
# 先按 Topic 类别找到已启用的 type_id；创建时不要带 --sprint
yunxiao workitem types list [--space-id <sid>] --category Topic
yunxiao workitem create --space-id <sid> --type-id <topicTypeId> \
  --subject "产品主题" --assigned-to self --dry-run
# Risk / Req 有 profile 时优先快捷创建（type id 与优先级来自 profile；默认不带 sprint）
yunxiao workitem +risk-create --title "风险" --description "影响" --priority high --dry-run
yunxiao workitem +req-create --assignee "成员显示名" --title "需求" --dry-run
yunxiao workitem +transition --id <topicId> --to <alias> --profile play --dry-run

# Topic ↔ Req 关联：ASSOCIATED（sandbox 与 ZYPT 均已验证）
yunxiao workitem relations create --id <topicId> --related-id <reqId> \
  --relation-type ASSOCIATED --dry-run
yunxiao workitem relations list --id <topicId> --relation-type ASSOCIATED
```

Task 的父子层级在创建时用 `--parent-id <taskId>`；不要用 `PARENT_SUB` 关系类型。工作项关联优先用 `ASSOCIATED`，依赖关系用 `DEPEND_ON`（`RELATED` 常失败）。

创建工作项时 profile 中的 `workitem_defaults` 会自动补齐默认字段（如 priority 等）；要跳过默认值时加 `--no-defaults`。`workitem get/create/update` 在 CLI 0.14.4+ 的结果含可点击的 `meta.url`。

## 通用状态流转 / 智衣缺陷

```bash
# any type via profile.workflows[<type_id>] (fallback: bug_* when type=bug_type_id)
yunxiao workitem +transition --id <id|serial> --to <alias|statusId> --dry-run
yunxiao workitem +transition --id <id> --to 处理中 --fields '{"80":"2026-09-20T00:00:00+08:00"}' --yes
```

Risk: **write**（真发需 `--yes`）。缺图时先在 YXCLI 沙箱跑 `+explore-workflow --profile play --cleanup --write-profile --yes`（#412 硬门禁：自建探针必须 `--cleanup`；业务空间默认拒绝，勿对生产 ZYPT / 智衣自动执行）。
`--dry-run`（#75/#82）：按 edges∪hinted_edges 分类——实证边 → `validated`；仅 hinted（**含 verified `edges` 为空但 `hinted_edges` 非空**）→ `hinted`+warning；两边皆有图但目标不在并集（含源不在边表）→ `ok:false`。仅当 **edges 与 hinted_edges 皆空**（或 `direct_status`）→ `edge_validation=skipped` + `warning`（#59）。勿把 `skipped`/`hinted` 当成必能流转。
`--write-profile`：`MergeWorkflow` 对 verified `edges` 做**并集**（保留手工回填实证边）；`hinted_edges` 若写入方非空则**整表替换**（非并集）。
+explore-workflow：--category 默认 Bug；会按 type-id 自动覆盖（勿对 Req 硬塞 Bug）（#60）。
+explore-workflow 边契约（#61 MVP）：`edges`/`verified_edges` = 实测成功；`hinted_edges`+`required_hints`/`missing_fields` = needs_fields 假阳性（勿当 verified 消费）。可用 `--custom-fields`（create）与 `--fields`（每次 PUT）补齐字段，`--from` 先定位再探。`--write-profile` 写入 `workflows[].edges`（verified）与 `hinted_edges`。逐状态必填表（通用化 bug_transition_required）仍待做。
+explore-workflow 安全门禁（#412）：真实写入默认只允许 YXCLI 沙箱（`serial_prefix=YXCLI`，或 profile 名为 `play` 且前缀为空）。自建探针必须带 `--cleanup`，禁止跑完留下 `[cli-explore] workflow probe …`。`--id` 会真实改状态，终态可能不可回退，默认拒绝，需同时传 `--i-know-this-mutates-real-item`。业务空间（zhiyi / `serial_prefix=ZYPT`）的创建探针、`--id`、`--write-profile` 一律拒绝，除非显式 `--allow-non-sandbox`（**禁止**对生产 ZYPT / 智衣使用）。`--dry-run` 仍完全离线，计划里带 `sandbox` / `real_run_blocked`。

**成功输出默认 brief（#114，对齐 create/get）**：`data.item` 为简要投影（id/serialNumber/status`{id,displayName}`/subject，无 description），并新增 `from_status` / `to_status`（`{id,displayName}`）；`serial_number` / `steps` / `applied` / `refresh_ok` / `url` 保留。`--full` 输出刷新后的完整对象（旧版行为）；`YUNXIAO_WORKITEM_GET_VIEW=full|brief` 同 `workitem get` 的兼容开关（flag > env > 默认 brief；非法值在任何请求前报 `invalid_env`）。`+bug-transition（BFS 无路时 direct_fallback / --direct，#123）` 同样适用。


**用户型字段 dry-run（#378）：** `--developer` / `--responsible-person` / `--fields` 中已知用户字段须为 userId；显示名在 dry-run 即拒绝。查 id：`organization +member-resolve --name <显示名>`。
**状态入场必填（#113 / #422）**：profile `bug_transition_required` 在 `+bug-transition --dry-run` 里展开为 `required_fields[]` 对象（`fieldId` / `name` / `format` / `flag`，例如 `--responsible-person`），名字来自 `GET .../projects/{space}/workitemTypes/{type}/fields`（同 `yunxiao workitem fields --space-id <space> --type-id <type>`；**不要**打没有 `/projects/{space}` 的路径，会 404）。这是**有意破断**：旧版 `required_fields` 是裸 fieldId **字符串数组**；现在是 `{fieldId, name, format, flag}` **对象数组**，**不能再按字符串数组解析**。旧脚本必须改读 `required_field_ids`（仍为裸 id 数组）。当该列表存在时，dry-run 还会带 `required_fields_compat` 提示改读这个 key。字段配置读失败时对象仍带 `fieldId`+`flag`，`required_fields_note` 指向 `workitem fields`。profile 之外的状态入场必填仍无 OpenAPI 配置，dry-run 无法预判（空列表时 `required_fields_note` 会提示）。真实 PUT 若 HTTP 400「xx必填」中文字段名列表，CLI 自动 GET 字段配置把名字映射回 fieldId：`error.subtype=transition_required_fields`，`error.details.fields[]`（field_id / name / current_value / 可枚举 options / pass_via / draft）+ `details.fields_draft`（可直接复制的 `--fields` 骨架；迭代等系统字段走具名根键 sprint ≠ customFields）；无匹配名字原文透出（`unmapped_names`，不猜测），映射失败降级（`mapping.source=fields_endpoint_error|empty`）。

ZYPT / 缺陷命名必填字段 → 见 [`../yunxiao-zhiyi-ops/SKILL.md`](../yunxiao-zhiyi-ops/SKILL.md)（`workitem +bug-transition` + profile）。


## meta.url / relations 富化（CLI 0.15.x）

- `workitem get` / `create` / `update` 成功时 `meta` 常含深链 `url`，以及 `serial_number` / `serial_url`（#371 短链，`/projex/{bug|req|risk|task|topic}/…`，由 category 映射）/ `resolved_id`。`+transition` / `+bug-transition` 成功时有 `meta.url` 与 `serial_number`，**尚未**写 `serial_url`。
- `browse workitem --serial`（无 `--id`）输出同上 `serial_url`（`/projex/{seg}/{SERIAL}#`，#400）；`--id` 用 `#openWorkitemIdentifier=`；`--category`→path segment（Bug/Req/Task/Risk/Topic），缺省 `req`。
- `+transition` / `+bug-transition` 成功默认 brief（#114，同 create/get 惯例）：`data.item` 简要投影 + `from_status`/`to_status` 显示名；`--full` / `YUNXIAO_WORKITEM_GET_VIEW=full` 取回完整对象。核对字段落值才需要 `--full`。`+bug-transition` 成功 refresh 后若 `assignedTo` / `verifier` / developer / responsible person 有变化，会在 stderr 与 `data.personnel_changes` 提示（#414），并给出恢复命令 `yunxiao workitem update --id <serial> --assigned-to <原来的 uid>`；CLI 自身不会在未声明时把 `assignedTo` 改成 verifier。brief 在这些人员字段有值时会带上，避免显示成 None。
- `workitem get` 默认 brief（0.16.34+，#98）：`data` 只含 id / serialNumber / subject / **status 仅 `{id,displayName}`** / assignedTo / verifier（有值时） / sprint / priority / workitemType / categoryId / gmtModified，description 以 `description_summary`（字符数）占位；`.data.status.name` / `nameEn`、描述全文、customFieldValues 等用 `--full`（或 `--fields` / `YUNXIAO_WORKITEM_GET_VIEW=full`）。`--full` / `--brief` / `--fields` 互斥；`--fields` 名字大小写敏感：GetWorkitem 字段在该工作项上缺失时为 `null`（列入 `meta.absent_fields`），完全未知的名字报 `unknown_fields` 并列出 `details.available`。兼容示例：`yunxiao workitem get X --full 2>/dev/null || yunxiao workitem get X`。详见 [workitem-get-views.md](../../docs/wiki/02-domains/workitem-get-views.md)。简报缺可展示 status（null 或无 name/displayName）时会 Search 补齐，失败则 `meta.status_refresh_failed=true`（#369；仅 brief，`--fields` 不补）。**先用默认视图，确需时再 `--full`**，避免把长描述塞进上下文。
- `workitem create` 创建前必填预检（0.16.33+，#95 / #103）：缺字段一次列全；详见 [workitem-create-precheck.md](../../docs/wiki/02-domains/workitem-create-precheck.md)。
- `workitem create` 默认 brief：`data` 保留 `id` / `serialNumber` / `status.displayName` / `subject`（create API 若返回 null 会再 GET 补齐）；`--full` 输出完整对象（#62）。依赖完整 create JSON 的脚本请加 --full。
- `workitem relations list` 会尽力为每条关联补齐 `serial_number` / `subject` / `url`（及 category）。
- 取消态更新可用 `--cancel-reason <text>`（自动查找「取消原因」字段）；dry-run 可能带 soft-warn 提示。

## 不负责

Codeup MR → `yunxiao-codeup`；流水线 → `yunxiao-pipeline`。

## 附件

```bash
yunxiao workitem attachments list --id <id>
yunxiao workitem attachments create --id <id> --file ./note.png --dry-run
```

`--file` 仅允许 cwd 相对路径。Risk: list=**read**；create=**write**（multipart）。来源：`operations/projex/attachment.ts`。

## Sprint / versions / fields

```bash
yunxiao project get --id <id>
yunxiao sprint list --space-id <id>
yunxiao versions list --space-id <id>
yunxiao workitem fields --space-id <s> --type-id <t>
yunxiao workitem workflow --space-id <s> --type-id <t>       # 原始 workflows 载荷
yunxiao workitem statuses --space-id <s> --type-id <t>       # 状态表（含 default 标记）（#118）
yunxiao workitem activities --id <id>
```

`workitem statuses` 从同一 workflows 端点投影状态表（`id` / `name` / `displayName` / `nameEn` + 默认态 `default:true`，`meta.default_status_id`）——配置 `profile.workflows[].statuses` / `bug_statuses` 别名时的只读数据源，不再需要 `yunxiao api` 逃生口。

## Efforts / programs (v0.9)

```bash
yunxiao workitem efforts list --id <id>
yunxiao workitem efforts mine --start-date 2026-01-01 --end-date 2026-01-31
yunxiao workitem efforts create --id <id> --actual-time 2 --gmt-start 2026-01-01 --gmt-end 2026-01-01 --dry-run
yunxiao workitem estimated-efforts list --id <id>
yunxiao programs search --name demo
```

efforts create/update = **write**。来源：`operations/projex/effort.ts`、`searchProgramsFunc`。
