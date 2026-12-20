---
name: yunxiao-zhiyi-ops
version: 1.3.12
description: "智衣云效运维：ZYPT 工作项查询、缺陷创建/流转、迭代建议、Codeup MR 挂单。触发词：开缺陷 / ZYPT / 智衣云效运维 / bug create / bug transition / sprint current / 建 MR。"
metadata:
  requires:
    bins: ["yunxiao"]
  cliHelp: "yunxiao workitem +bug-create --help"
---

# 智衣云效运维（Zhiyi / ZYPT）

开始前先读 [`../yunxiao-shared/SKILL.md`](../yunxiao-shared/SKILL.md)。通用 Projex 见 [`../yunxiao-project/SKILL.md`](../yunxiao-project/SKILL.md)。

本 skill 面向 **智衣租户** 的缺陷工作流常量（状态机、必填字段、仓库别名、ZYPT 编号）。常量在 **profile JSON**，不硬编码进 CLI 默认值。

## 安装 profile

```bash
yunxiao profile install-example zhiyi
export YUNXIAO_PROFILE=zhiyi          # 或每次 --profile zhiyi
yunxiao profile show

# 免每个 shell 手动 export（#130）：写进 config.json 当默认
yunxiao profile use zhiyi             # 优先级 --profile > YUNXIAO_PROFILE > 默认
yunxiao profile use --unset           # 清除默认
```

示例已内嵌进二进制（0.16.30 起，#92），任何安装方式都能 `install-example`。查找顺序是**有效磁盘副本优先**（#104）：npm 包或二进制旁的 `profiles/zhiyi.example.json` 须为合法 JSON 且 `name` 匹配，否则跳过并回退内嵌；cwd / `runtime.Caller` 不再参与查找。有效磁盘副本时 `--dry-run` 的 `from` 为该路径；否则为 `embedded:profiles/zhiyi.example.json`（GitHub Release / `go install` 等）。

装好后示例只有占位符：用 `yunxiao profile path zhiyi` 找到文件，手动填 org/space/type id，再用 `yunxiao profile doctor` 校验。doctor 的 finding 带线上元数据（状态 displayName/nameEn、字段名）与 `--fix-suggest` 别名回填建议（默认开）；`profile doctor --write`（先 `--dry-run` 预览）把建议的状态 id 回填进 profile（`bug_statuses[别名]` + `workflows[type].statuses`，不动 edges；#120）。

> ⚠️ `+explore-workflow` **会写数据**，且自 #412 起有硬门禁：真实运行默认只允许 YXCLI 沙箱（`serial_prefix=YXCLI`，或 profile 名为 `play` 且前缀为空）。推荐：`workitem +explore-workflow --profile play --type-id <id> --cleanup --write-profile --yes`。自建探针必须带 `--cleanup`（否则会留下 `[cli-explore] workflow probe …`）。`--id` 会真实改状态，终态可能无法经 CLI/API 回退，默认拒绝，需同时传 `--i-know-this-mutates-real-item`。`--profile zhiyi` / `serial_prefix=ZYPT` 会被拒绝，即使加了 `--yes`；只有在用户明确确认后才可加 `--allow-non-sandbox --cleanup`，**禁止**对生产 ZYPT / 智衣自动执行，也禁止把真实 ZYPT 单传给 `--id`。`--dry-run` 只打印计划（完全离线、零 API 请求，#110；计划含 `real_run_blocked`）。真正写回还需 `--yes` 且必须有 `--profile` / `YUNXIAO_PROFILE`（否则报 `--write-profile requires active --profile`）。

手动复制仅在**源码仓库**内可用：`cp profiles/zhiyi.example.json ~/.config/yunxiao/profiles/zhiyi.json`；其他环境可下载 https://raw.githubusercontent.com/xiaoxiaolin0918/yunxiao-cli/main/profiles/zhiyi.example.json。

有 `organization_id` 时，若未设 `YUNXIAO_ORGANIZATION_ID` / `--organization-id`，会用 profile 的 org。

Wave 2 profile 额外字段：`repositories`、`bug_create_fields`（priority/serious_level 别名 + module/environment/ExpCompletionTime）、`allowed_environments`、`allowed_modules`、`default_assigned_to`、`default_verifier`。`allowed_environments` / `allowed_modules` 是线上字段选项的**快照**（校验 `+bug-create --environment` / `--module`），租户改选项就会过期（#121）：`yunxiao profile doctor` 会与线上 options 比对并以 `enum_stale_in_profile` / `enum_missing_in_profile` findings 报漂移——保持同步，或清空列表停用该门禁。

## 产品主题与需求关联

产品主题与需求的关联使用 `ASSOCIATED`；创建主题/风险时不要带 `--sprint`（这类工作项通常未启用迭代字段）。正式空间先用 `--dry-run` 预览，再执行写操作。

`zhiyi` 的 `workitem_defaults` 会为产品类需求自动补齐默认字段，包括测试负责人、验收负责人（显式传值或 `--no-defaults` 可覆盖/跳过）。sandbox 回归使用 `--profile play`；`play` 与 `zhiyi` 的一行区别是：前者是沙箱配置，后者是智衣租户配置。

## 查工作项（ZYPT 或内部 id）

```bash
yunxiao workitem get ZYPT-<nnnn> --profile zhiyi
yunxiao workitem get --id ZYPT-<nnnn>
yunxiao workitem get --id <internalId>   # 无需 profile
```

成功时 `meta.resolved_id`（内部 id）、`meta.serial_number`（若有）、深链 `meta.url` 与短链 `meta.serial_url`（#371，`/projex/{bug|req|risk|task|topic}/ZYPT-xxxx#`，由 category 映射；get/create/update 有，`+transition` / `+bug-transition` 尚未写 `serial_url`）。 `browse workitem --serial` 同 `serial_url`（#400）；`--id` 仍 `#openWorkitemIdentifier=`；缺 `--category` 默认 `req`。0.16.34+ 默认 brief（状态 / 负责人 / 迭代 / 优先级 / 工作项类型等，description 只给字符数）；需要描述全文加 `--fields description`，需要 customFieldValues（如所属模块、测试负责人）加 `--full`（#98）。

## 当前迭代建议（`sprint +current`）

搜索最近 10 条 Bug，按 sprint 出现频次给出候选与 `suggested`。

```bash
yunxiao sprint +current --profile zhiyi
yunxiao sprint +current --profile zhiyi --dry-run
```

Risk: **read**。

## 创建缺陷（`workitem +bug-create`）

必填字段预检与 `workitem create` 相同（#107）：缺字段一次报全；`--no-precheck` 跳过；dry-run 含 `request.precheck`。


Windows 含中文时优先 `--title-file` / `--description-file`（UTF-8，去 BOM；与内联 `--title` / `--description` 互斥），对齐 `workitem create`（#85/#89）。

```bash
# 未带 --sprint 时会先查最近迭代并报错提示（不创建）
yunxiao workitem +bug-create --profile zhiyi \
  --title "标题" --description "描述" --expected-completion 2026-09-20

# 预览（Windows 中文推荐 *-file）
yunxiao workitem +bug-create --profile zhiyi \
  --title-file ./title.txt --description-file ./desc.md \
  --expected-completion 2026-09-20 \
  --sprint <id> --verifier <userId|self> --dry-run

# 真发：write，需 --yes
yunxiao workitem +bug-create --profile zhiyi \
  --title-file ./title.txt --description-file ./desc.md \
  --expected-completion 2026-09-20 --sprint <id> --yes
```

默认：`--environment 测试环境`、`--module MES`、`--priority high`、`--serious-level normal`；`--assigned-to` 默认 profile `default_assigned_to`（空则 `self`）。

## 创建风险 / 需求（`workitem +risk-create` / `+req-create`，#128）

对齐 `+bug-create` 的 profile 字段映射，免手拼 typeId / option id：

- **type id**：`--type-id` > profile `risk_type_id` / `req_type_id` > workitem_defaults / workflows 里**唯一** category=Risk/Req 条目；多条会报候选（设 profile key 或传 `--type-id`）。
- **优先级** `--priority`（默认 `medium`，#419）分两步：先走 profile 的 `ResolveTypedCreatePriority`（`workitem_defaults[<type>].fields.priority.display` 精确匹配，如默认显示值「中」→ 对应 option id；再共享 `bug_create_fields.priority` 别名；若输入仍是未映射的 `medium` 则回退该类型默认值；未映射的已知别名客户端报错；其余值包括显示值「高」和 raw option id 先原样写入 body），再经类型字段配置 GET（与 `yunxiao workitem fields --space-id <space> --type-id <risk>` / #95 预检同一条）把剩下的唯一显示值（如「高」）解析为 option id。仍解析不了则客户端拦截（`error.subtype=invalid_option_value`，hint 指向 `workitem fields`），不把「高」这类标签交给平台吃 400。`--priority ""` 整体省略（交给 defaults / 预检）。`--no-precheck` 跳过必填预检，但仍解析显示值。
- **默认不挂 sprint**（Risk 类型常 `未启用此字段【迭代】`）；确需时显式 `--sprint <id>`。
- `--assignee <显示名|self>`：`self` 解析为当前用户（#387，与 `+bug-create --assigned-to self` 一致，不走 members:search）；显示名经组织 `members:search` 精确解析为 userId（歧义报候选）。与 `--assigned-to <userId|self>` 二选一（默认 `default_assigned_to` / `self`）。
- `workitem_defaults[<type>]` 自动补 participants / trackers 等（`--no-defaults` 跳过）；创建前走 #95 必填预检（`--no-precheck` 跳过）；`formatType` 默认 MARKDOWN；`--title-file` / `--description-file` 同 `+bug-create`。dateTime 自定义字段（#431）：`+risk-create` / `+req-create` 只在会走字段配置读取时（未加 `--no-precheck`，或 `--priority` 仍是待解析的显示值）把来自 `workitem_defaults` 的 `format=dateTime` 值按 Asia/Shanghai 归一化为 `YYYY-MM-DD HH:MM:SS`（可传 epoch 秒/毫秒、`YYYY-MM-DD[ HH:MM[:SS]]`、RFC3339），无法识别报 `invalid_datetime_value`；加了 `--no-precheck` 且 priority 不是显示值时不归一化。`+bug-create` 与流转 / 更新**不**做 dateTime 归一化。

```bash
yunxiao workitem +risk-create --profile zhiyi --title "风险" --description "影响" --dry-run
yunxiao workitem +risk-create --profile zhiyi --title-file ./t.txt --description-file ./d.md \
  --priority 高 --yes
yunxiao workitem +req-create --profile zhiyi --assignee "崔健" --title "需求" --description "…" --dry-run
```

Risk: **write**（真发需 `--yes`）。风险/需求类型同样需项目 UI 先启用；Topic/Risk 无启用 OpenAPI。

通用任意类型流转（无智衣命名必填 flags）见 `workitem +transition`（profile.`workflows`）。

## 缺陷流转（`+bug-transition（BFS 无路时 direct_fallback / --direct，#123）`）

> **#378**：`--developer` / `--responsible-person`（以及 `+transition --fields` 中已知用户型字段）必须是 **userId**，不能传显示名。`--dry-run` 与实跑同源校验；查 id：`yunxiao organization +member-resolve --name <显示名>`。

按实证状态图 **BFS 多步 PUT**；途经每一态的必填字段取 **并集**（不只看终点）。

`--dry-run` 的 `required_fields`（#422）是对象数组：`fieldId` / `name` / `format` / 对应 flag（`--plan-due-date` / `--developer` / `--responsible-person` / `--bug-reason` / `--bug-impact-scope`）。名字来自 `yunxiao workitem fields --space-id <space> --type-id <bug>`（`GET .../projects/{space}/workitemTypes/{type}/fields`；没有 `/projects/{space}` 的路径会 404，CLI 不用那条）。这是**有意破断**：旧版 `required_fields` 是裸 fieldId 字符串数组，**不能再按字符串数组解析**；旧脚本必须改读 `required_field_ids`（仍为裸 id 数组）。dry-run 在发出该列表时还会带 `required_fields_compat` 提示。

| 途经状态 | 必填选项 |
|---|---|
| processing / testing | `--plan-due-date` `--developer` |
| deploy-test | `--responsible-person` `--bug-reason` `--bug-impact-scope` |

`confirm → testing` 必须五条都带。图内不可达（如已关闭→待确认）直接报错，不会单跳。

```bash
# 预览（推荐）
yunxiao workitem +bug-transition --profile zhiyi --id ZYPT-<nnnn> --to processing \
  --plan-due-date 2026-09-20 --developer <userId> --dry-run

# 真发：write 多步，需 --yes
yunxiao workitem +bug-transition --profile zhiyi --id ZYPT-<nnnn> --to processing \
  --plan-due-date 2026-09-20 --developer <userId> --yes
```

`--to` 可用别名：`confirm` / `processing` / `deploy-test` / `testing` / `deploy-prod` / `acceptance` / `fixed` / `regression` / `closed-fixed` / `reopen` / `deferred` / `wont-fix` / `cancelled-nofix` / `cancelled-wontfix` / `closed-unfixed`，或裸 statusId。

## 建 MR 挂单（`codeup mrs +create`）

不破坏既有 `codeup mrs create`；shortcut 支持仓库别名、WIP 标题、工作项解析。

```bash
yunxiao codeup mrs +create --profile zhiyi \
  --repo <repo-alias> --source feat/x --target master \
  --title "fix" --work-item ZYPT-<nnnn> --wip --dry-run

yunxiao codeup mrs +create --repo <repo-id> --source feat/x \
  --title "fix" --work-item ZYPT-<nnnn> --yes
```

Risk: **high-risk-write**（`--dry-run` / 真发需 `--yes`）。`--repo` 可为数字或 `<repo-alias>`（见 profile.`repositories`）；仅数字时可无 profile。


## `refresh_ok`（流转）

`workitem +bug-transition` / `+transition` 成功时信封可能含 `refresh_ok`。PUT 已成功；若随后刷新 GET 失败则为 `false` 并打 stderr warning——**不要当成流转失败**（见 yunxiao-shared）。

**assignedTo 联动提示（#414）**：`+bug-transition` **不会**在 PUT 里写 `assignedTo`（没有 `--assigned-to` 旗标）。但平台在流转到待测试等状态时，可能把 `assignedTo` 改成 verifier。成功并 refresh 后，CLI 会对比 `assignedTo` / `verifier` / developer / responsible person；有变化即在 stderr 与信封 `data.personnel_changes` / `meta.warnings` 提示「assignedTo 已由 X 变为 Y（平台或字段联动）」，并给出恢复命令 `yunxiao workitem update --id <serial> --assigned-to <原来的 uid>`。brief 投影在字段有值时会带上 `assignedTo` / `verifier`（空值省略，避免误判为 None）；`workitem get` 默认 brief 同样在有值时保留 `verifier`。

## 坑位

- A 旗标：`--dry-run` / `--yes`（**不是** B 的 `--no-dry-run`）。
- **date 自定义字段**（`plan_due_date`）发网为 ISO8601：`YYYY-MM-DDT00:00:00+08:00`。创建缺陷的 `ExpCompletionTime` 传 `YYYY-MM-DD`。
- 更新状态 PUT body 为摊平顶层 `{status, <fieldId>: value, …}`（与 `workitem update` 一致）。
- MR `workItemIds` 必须是内部 id；`+create` 会先 `workitem get` 再换。
- 写后用 `workitem get` 复核 `status.id`。

## 主线别名 → 状态（profile）

见 `profiles/zhiyi.example.json` 的 `bug_statuses` / `bug_edges` / `bug_transition_required` / `bug_create_fields` / `repositories`。

## +bug-create verifier (#77)

创建缺陷时必须带验证者（SOP）：

```bash
yunxiao workitem +bug-create --profile zhiyi   --title "…" --description "…" --expected-completion YYYY-MM-DD   --sprint <id> --verifier <userId|self> --yes
```

缺省顺序：`--verifier` → `profile.default_verifier` → `workitem_defaults[bug_type_id].verifier`。未设置会 stderr 告警。成功回显 `data.verifier`。
