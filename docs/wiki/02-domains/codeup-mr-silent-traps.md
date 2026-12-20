# Codeup MR 静默失败陷阱（客户端缓解）

## workItemIds 类型与挂单校验（0.16.12+）

OpenAPI `CreateChangeRequest` 的 `workItemIds` 是 **逗号分隔的 string**，不是 JSON 数组。
CLI 0.16.11 及更早若发送 `[]string`，服务端会静默忽略，MR 建成但无关联。

CLI 0.16.12+：

- 创建前对每个 id/serial 做 `workitem get`（不存在则中止）。
- body 发送 `workItemIds: "id1,id2"`。
- 创建后通过 `workitems/{id}/extRelationRecords?category=codeupMergeRequest` 核对；缺失则尝试 `CreateWorkitemExtRelationRecord` 补挂。
- 仍缺失则 **ok=false / 非 0 退出**（不假装成功）。MR 可能已存在：关单重建，或在网页补挂。

`mrs get` / GetChangeRequest **勿依赖** `relatedWorkItems`（#354）：官方文档未列该字段，实测常为 `null` 或省略，即使 MR 已通过 Projex `extRelationRecords`（`category=codeupMergeRequest`）正式关联。标题或分支含 `ZYPT-xxxx` 也不等于正式关联。CLI 会：

- 去掉误导性的 `relatedWorkItems: null` / `workItemIds: null`（summary / `--full` 皆然）；
- 若 API **确实**返回了非空关联，summary 回显精简 `relatedWorkItems` 摘要；
- 在 `meta.related_work_items` 标明 `reliable:false`，并给出核对命令。

可靠核对：

```bash
yunxiao codeup mrs link --repo <id> --local-id <n> --work-item <id|serial> --dry-run
# 或：GET .../workitems/{id}/extRelationRecords?category=codeupMergeRequest
# 创建路径还可看 meta.work_item_linked
```

## list 端点忽略过滤参数

`GET .../changeRequests` 可能静默忽略 `repositoryId` / `status`。请用：

- `projectIds`（CLI：`--repo`）
- 小写 `state`（CLI：`--state`，如 `opened`）

`yunxiao codeup mrs list --help` 有 WARNING 说明。

## 已有 MR 补挂 / 解绑（0.16.17+ / #54）

推送评审仓自动创建的 MR、或建 MR 时漏传 `--work-item`，可用：

```bash
yunxiao codeup mrs link --repo <id> --local-id <n> --work-item ZYPT-5573 --dry-run
yunxiao codeup mrs unlink --repo <id> --local-id <n> --work-item ZYPT-5573 --dry-run
yunxiao codeup mrs update --repo <id> --local-id <n> --work-item ZYPT-5573 --dry-run
```

实现走 Projex `extRelationRecords`（`category=codeupMergeRequest`）：

| 操作 | HTTP |
|------|------|
| 挂单 | `POST .../workitems/{id}/extRelationRecords`（body: mergeRequestId / projectId / 可选 title、url、branches） |
| 列表 | `GET .../extRelationRecords?category=codeupMergeRequest` |
| 解绑 | `DELETE .../extRelationRecords/{relationRecordId}` |

**不要**用 `UpdateChangeRequest` / `mrs update` 的 title 字段去挂工作项；`mrs update --work-item` 内部同样走 extRelationRecords（加法、幂等）。

## 数字 --repo 归属校验（mrs update / #63）

`mrs update --repo <数字id>` 若传错其它项目的 repo id，旧版会直接对非预期仓库写入。

CLI 现对 **数字 id** 校验是否在当前 organization/profile 可达仓清单中：

- `profile.repositories` 已注册的 id；或
- 当前组织下 `GET .../repositories/{id}` 可达

不匹配 → **直接报错**（不提供 `--yes` 绕过）。别名路径仍走 #49（未注册即失败）。

## mrs get：summary 缺分支 / 评论计数恒 null（#358）

- summary 现含 `sourceBranch` / `targetBranch`（双目标 MR、WIP 约定不必再 `--full`）。
- `totalCommentCount` / `unResolvedCommentCount` 常为 API 返回的 null；CLI 剥离误导性 null，非 null 数字保留。核对未解决评论用 `mrs comments list`。

## comments create 缺省 patchset（0.16.31+ / #93）

`GLOBAL_COMMENT` 省略 `--patchset-biz-id` 时，CLI 发一次只读 `GET .../changeRequests/{localId}/diffs/patches`（`--dry-run` 也会发，需凭证与网络；失败直接报错 `resolve latest patchset for MR <n>: …`、不回退；HTTP 错误仍是 `type:"api"` 并带状态码，hint 提示显式传 `--patchset-biz-id`），按以下规则选版本：

1. 候选：`relatedMergeItemType=MERGE_SOURCE`；**仅当**返回里完全没有带类型的条目（整批都未带 `relatedMergeItemType`，如旧接口）时，才退而使用未带类型的条目；任何带类型条目（MERGE_TARGET 或其他未知值）都会关闭该回退，此时没有 MERGE_SOURCE 就直接报错（未带类型的条目不当作源版本）。`MERGE_TARGET`（目标分支快照）永不选中——它的 `createTime` 可能最新，单纯按时间排序会选错。
2. 排序（全序，结果与返回顺序无关，除非完全并列）：`versionNo` 最大（`"10"` > `"9"`，`"3.0"` 视为 3，小数/非数字视为无版本）→ 有可解析 `createTime` 的优先于无法解析的 → `createTime` 最新（RFC3339；无时区按 UTC；≥10 位纯数字按 epoch 秒/毫秒；`"20260929"` 等不足 10 位的数字视为无法解析）→ 仍完全并列时取返回顺序靠后。

`--comment-type` 大小写不敏感，只接受 `GLOBAL_COMMENT` / `INLINE_COMMENT`（其他值直接报错）；只有 GLOBAL 才会自动解析。dry-run 结果在 `request.resolved` 展示所选 `patchset_biz_id` / `patchset_source=latest` / `resolved_via`（`GET <diffs/patches 路径>`）/ `version_no`（缺失时省略，不显示 0）；显式 `--patchset-biz-id` 优先且跳过该 GET。回复（`--parent-comment-biz-id`）未显式传 patchset 时也挂到最新版本，而不是父评论所在版本（官方文档未说明回复是否须与父评论同一 patchset）；需要同版本请显式传入父评论所在的 patchset（`related_patchset.patchSetBizId` 仅在 CreateChangeRequestComment 响应的评论对象中有文档记载，`comments list` 是否返回未经验证）。`INLINE_COMMENT` 不做缺省：`--patchset-biz-id` / `--from-patchset-biz-id` / `--to-patchset-biz-id` / `--file-path` / `--line-number` 全部必填。

## mrs diffs 标记最新 patchset（0.16.32+ / #94）

`GET .../diffs/patches` 返回乱序、无「最新」标记。`yunxiao codeup mrs diffs` 保留 API 原字段与顺序，并追加：

- 每项 `latest: true|false`（至多一条为 true；该字段由 CLI 注入到 API 原始对象中，若 API 返回同名字段会被**覆盖**）；
- `meta.latest_patchset_biz_id`（无候选时省略）与 `meta.latest_version_no`（缺失时省略）。

「最新」与上文 comments create 缺省规则完全相同（共用 `internal/mrpatchset.Latest`）。无候选（空列表 / 仅 MERGE_TARGET / 有 MERGE_TARGET（或其他带类型条目）但无 MERGE_SOURCE——即使同时存在未带类型的条目）时全部 `latest:false`，命令仍 `ok:true`。不要再按 `createTime` 自行排序——`MERGE_TARGET` 的时间可能最新。

## 推送评审 WIP 状态：merge 405 与状态感知（#124 / #132）

推送评审（push review）模式下 `git push` 自动创建/累积更新的 MR，初始状态为「开发中」
（服务端状态，非标题前缀）。状态枚举（`ListMergeRequests` 的 `newVersionState`、
`GetChangeRequest` 的 `status`）：

| 状态 | 含义 | 可合并 |
|------|------|--------|
| `UNDER_DEV` | 开发中（WIP） | 否（405 `SYSTEM_FORBIDDEN_ERROR`「该状态下的评审不允许合并」，即使评审已 PASS） |
| `UNDER_REVIEW` | 评审中 | 否 |
| `TO_BE_MERGED` | 待合并 | 满足合并前置条件后可 |
| `CLOSED` / `MERGED` | 已关闭 / 已合并 | — |

**没有任何已确认的 OpenAPI 可以切换该服务端状态**：`UpdateChangeRequest` 仅接受
title/description（官方文档实证），官方 MCP server 也没有 WIP 工具。「取消 WIP」只存在于
网页（MR 页右上「…」→ **取消 WIP**，状态立即转「待合并」）。CLI 因此**不发明端点**，
而是：

- `mrs merge` 失败（API 错误）时，CLI 追加一次只读 `GET .../changeRequests/{localId}`，
  把当前状态挂进 `error.details.mr`（localId/title/status/state/wip/ahead/behind/
  mergeable/todo），并按状态给出可行动 hint：`UNDER_DEV` → 指向网页「取消 WIP」并给出
  重试命令；`allRequirementsPass=false` → 列出未通过的检查项
  （MERGE_CONFLICT_CHECK / COMMENTS_CHECK / CI_CHECK / REVIEWER_APPROVED_CHECK）；
  标题带 `WIP: ` 前缀 → 提示改名（标题前缀 WIP 是独立信号，PR #135 的 `--wip/--unwip`
  即针对它；改名**不能**解除 UNDER_DEV）。刷新失败时静默退化为原始 merge 错误。
- 状态感知（#132）：`mrs list` / `+open-mrs` 每条 MR 注入 CLI 计算的 `status`
  （newVersionState 优先，旧版 `state` 兜底）与 `wip`（UNDER_DEV 或 workInProgress；
  无信号时省略；注入会覆盖 API 同名字段，旧版小写 `state` 不动 —— 同 #94 `latest` 惯例）。
  `mrs get`（含 `--brief`）同样输出 `wip`。
- `mrs list --status UNDER_DEV`：**客户端过滤**（服务端可能忽略 status 参数，见上），
  回显 `meta.status_filter`；非 `--all` 时只过滤当前页。
- 新 shortcut `codeup mrs +push-review-status --repo <r>`：列出该仓 open MR（一次 list
  GET）并逐条 GET 详情，输出 status/wip/ahead/behind/mergeable/todo/reviewers（含
  review_opinion_status）+ `meta.count` / `meta.wip_count`；`--local-id` 单查一条（仅一次
  详情 GET）；`--all` 跟页（ListAll 上限 50）。典型闭环：
  push → `+push-review-status` 先看 `cannot_merge_to_master` / `next_step`（为真则不要合入 master，按 `next_step` 处理）→ 发现 `wip:true` → 网页取消 WIP → `mrs merge`。
  若目标分支等于源分支，或源为 commit SHA 且目标不是 master/main/develop（#407），输出会带
  `cannot_merge_to_master: true` 与中文 `next_step`（「该 MR 不可直接合入 master」，并提示
  `mrs update --target-branch master`）。`mergeable` 仍反映 `allRequirementsPass`，不能单独当作可合入 master。

## mrs merge 拒绝错误可行动化（0.16.36+ / #127）

服务端拒绝合并（405「该状态下的评审不允许合并，请刷新页面后重试」等）时，平台文案不含任何可行动信息。CLI 在合并失败后 best-effort 再 GET 一次 MR 详情（与 `mrs get` 同一端点；诊断失败则原样透传平台错误，不编造状态），并给错误信封附加：

- `error.subtype="merge_rejected"`（HTTP 层仍 `type:"api"` + 状态码，message 前缀 `merge MR <n> blocked:`）；
- `error.details.current_status`（当前状态，识别不出时省略）、`state_gap`（状态机差距一句话）、`suggested_actions`（下一步动作数组）、`mr`（localId/title/status/url）、`diagnose.source`（`GET <MR 详情路径>`）；
- `error.hint` 汇总差距与下一步。

状态 → 建议动作：

| 当前状态 | state_gap 要点 | suggested_actions |
|----------|----------------|-------------------|
| `UNDER_DEV`（开发中/WIP） | 需先解除 WIP 才能合并 | 网页 MR 页「…」菜单 →「取消 WIP」（暂无 OpenAPI，见 #124）；随后重试 merge 命令（附可复制命令，含 `--yes`） |
| `MERGED` | 已合并，无事可做 | `mrs get` 确认 |
| `CLOSED` | 需先重开 | `mrs reopen --dry-run`（确认后 `--yes`）；重试 merge |
| `UNDER_REVIEW` | 需评审通过（**作者不能自评**，#395） | 非作者：`mrs review --opinion PASS`；作者：`mrs reviewers add --reviewer <otherUserId>` 后请他人评审；重试 merge |
| 其他/未知 | 按原始状态提示 | `mrs get`；重试 merge |

注意：high-risk 门（缺 `--yes` → exit 10 `confirmation_required`）先于一切诊断，不产生任何 API 调用；合并成功也不发诊断 GET。重试命令里的 `--yes` 只是提示文本，仍需用户/agent 自行确认。

## mrs create / +create：路径 --repo 的 sourceProjectId（#366）

Codeup `CreateChangeRequest` 的 `sourceProjectId` / `targetProjectId` 必须是**十进制数字字符串**（如 `"4951320"`）。

陷阱（0.16.45 及更早）：

1. `mrs +create` 曾把 `resolveCodeupRepo()` 的路径串原样塞进 body → 服务端 HTTP 500。
2. `mrs create` 回查仓库时用 `fmt.Sprintf("%v", id)`，JSON `float64` 变成科学计数法（`4.95132e+06`）→ 同样 500。

CLI 现行为：路径 / alias / bare name 在发请求（含 `--dry-run` 预览）前会 GET 仓库，并用 `zhiyi.NormalizeRepositoryID` 填十进制 id；非法则直接报错，不等真发。

临时规避（旧版）：先 `yunxiao codeup repos get --repo <path> --jq .data.id` 取数字 id，再按命令拆开传：

- `mrs create`：可用数字 `--repo`，或显式 `--source-project-id` / `--target-project-id`。
- `mrs +create`（旧版）：**没有** `--source-project-id` / `--target-project-id`，只能传**数字** `--repo`（或先 `repos get` 取 id 再 `--repo <id>`）。



## mrs review：作者自评 403（#395）

Codeup 禁止 MR **作者**提交 `reviewOpinion`（`SYSTEM_FORBIDDEN_ERROR` / `can not submit review opinion as the author`）。CLI 在 POST 前用 `author.userId` vs `/platform/user` id 预检；命中则本地 `subtype=review_as_author`，并给出 `mrs reviewers add --reviewer <otherUserId>` / 换身份。服务端 403 原文也会被同样包装。`mrs merge` 在 `UNDER_REVIEW` 的 `suggested_actions` 会顺带提示作者勿自评。

## mrs link dry-run 已挂判定（#402）

`yunxiao codeup mrs link --dry-run` 必须以工作项侧 `GET .../workitems/{id}/extRelationRecords?category=codeupMergeRequest` 为准，而不是 `mrs get` 的 `relatedWorkItems`（该字段不可靠，见 #354）。

匹配时认 `businessId` / `bizId` / `mergeRequestId` / URL（`/change/{localId}`、`repo!localId`），并按十进制比较 `projectId`（JSON 数字不要用 `%v` 打成科学计数法）。已正式关联的工作项不得进入 `to_link`。dry-run 字段要按情况读：全部已挂时，`request.body.alreadyLinked` 为布尔 `true`（另有 `body.linked` 为已挂 ID 列表），请求体上没有 `to_link`；部分已挂时，已挂 ID 在与 `to_link` 同级的 `already_linked`（蛇形、数组），`body` 只是即将 POST 的关系体，不含 `alreadyLinked`。`meta.already_linked` / `meta.to_link` 是计数，不是 ID 列表。

版本：dry-run 的 `alreadyLinked` 输出自 CLI **0.16.17** 起就有；按 `bizId` / URL 可靠匹配、能稳定判定「已挂」是 **0.16.47**（#402）才修好的。0.16.46 及更早版本的 dry-run 可能漏判已挂关系。

### 已挂再补挂的 stderr（#429）

正式写入（`mrs link`、`mrs update --work-item`、创建后补挂）时，若预检没认出已有关系而再发一次 CreateWorkitemExtRelationRecord，平台可能返回 HTTP 400 `save ext relation to appshell failed`。CLI 会等 extRelationRecords 复查后再写 stderr：复查显示该工作项已挂上时，这次 POST 是多余的、关联其实已生效，打印 `note: work item <id> already linked; relationship is effective (...)`，不是失败，不必重试；只有复查后仍缺失的工作项才打印 `warning: CreateWorkitemExtRelationRecord for <id> failed: ...`。

## 推送评审 MR 目标分支指向源分支（#407）

已开推送评审模式的仓库，首次向新分支 `git push -o review=new` 时，自动创建的 MR 有时会出现：

- `targetBranch` 等于被 push 的源分支（而不是 master）；或
- `sourceBranch` 为 commit SHA，`targetBranch` 为特性分支。

这两种情况都**不能**把该 MR 直接合入 master。`yunxiao codeup mrs +push-review-status` 会打上 `cannot_merge_to_master` 与中文下一步提示。

`mrs update --target-branch` 旗标已提供，便于 Agent 找到「改目标分支」入口；但官方 `UpdateChangeRequest` 只接受 title/description（[文档](https://help.aliyun.com/zh/yunxiao/developer-reference/updatechangerequest-update-merge-request-basic-information)），CLI **不编造** `targetBranch` 字段，调用该旗标会本地失败（`subtype=target_branch_unsupported`，含 `--dry-run`），并提示到 Codeup 网页修改目标分支。壳仓 SOP 若禁止手动 `mrs +create`，不要用再建一个 MR 的方式绕过。

## mrs merge --ensure-approved（#408）

网页点「合入」时常会把加评审人、提交 PASS 一并走完。CLI 的 `mrs merge` 默认仍只 POST merge；加上可选的 `--ensure-approved`（默认关闭）且 `--yes`、预检通过后，会按需执行：

1. 把评审人加入列表（`POST .../person/REVIEWER`）：`--reviewer` 只影响「要加入谁」；若 `--reviewer` 与当前账号不同且仍需 PASS，当前账号也会被加入。已在则跳过；
2. 若仍需 PASS（只看**当前登录账号**是否已 PASS，或 MR 是否已是 `TO_BE_MERGED`）→ 由当前登录账号 `POST .../review`（`reviewOpinion=PASS`）；已 PASS 则跳过。`--reviewer` 不会代为提交 PASS，也不能让作者绕过自评限制；
3. 再 POST merge。

`--dry-run` 只打印 `request.ensure_approved.steps`（`action` 为 `reviewers_add` / `review_pass` 等，`status` 为 `will_run` / `skip_*`），不写。当前账号是作者且仍需 PASS 时，即使带了 `--reviewer` 也会本地拒绝（`review_as_author`），不会自评也不会合入。`--reviewer` 必须与 `--ensure-approved` 一起使用。

合入仍失败时：`error.details.rejection_class` 为 `approval_gate`（`subtype=merge_rejected`，如 WIP /「该状态下的评审不允许合并」）或 `push_permission`（`subtype=merge_push_permission`，如保护分支 403「无权限推送」）。后者不要再补 PASS。CLI **不绕过**保护分支。冲突 / 已合并 / 已关闭等仍由现有 precheck 拒绝。

## comments resolve / reopen 需回传原 content（#433）

`PUT .../changeRequests/{localId}/comments/{commentBizId}`（UpdateChangeRequestComment）在 body 只有 `{"resolved": true|false}` 时，平台返回 HTTP 400 `Invalid param value [null]: "content" not given`，尽管官方文档把 `content` 标为可选。

修复后 CLI 的 `mrs comments resolve` / `reopen`：

- PUT 前先发只读 `POST .../comments/list`（ListMergeRequestComments）取原评论 content：先带 `comment_biz_id_list`，未命中再列全部；请求 `comment_type=GLOBAL_COMMENT,INLINE_COMMENT`、`state=DRAFT,OPENED`，不带 `resolved` 过滤，因此 reopen 也能找到已解决的评论；回复在 `child_comments_list` 中递归查找（`comment_biz_id`，兼容 `commentBizId`）。
- PUT body 为 `{"content": <原 content>, "resolved": true|false}`，content 原样回传。
- `--dry-run` 同样会发这次只读列表 POST（需要凭证与网络），但不会发 PUT；预览 `request.body` 是完整 PUT 体，`request.resolved` 显示 `comment_biz_id` 与 `content_source`；成功时 `meta` 带同样字段。
- 取不到原 content（未找到、content 缺失或 null、`is_deleted=true`、列表请求失败）时报错退出，**不发 PUT**，不会只发 `resolved`；hint 提示用 `mrs comments list --repo <repo> --local-id <n>` 核对 `--comment-biz-id`。
- 若 PUT 仍因 content 被 4xx 拒绝，错误 hint 同样指向 #433 与 `mrs comments list`。
