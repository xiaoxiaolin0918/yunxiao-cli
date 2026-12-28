---
name: yunxiao-codeup
version: 1.2.8
description: "云效 Codeup：列仓库/分支/MR、评论/标签/评审人、创建/合并/关闭合并请求、推送评审状态感知。用户问代码库、分支、MR 时使用。创建/合并等为 high-risk-write。"
metadata:
  requires:
    bins: ["yunxiao"]
  cliHelp: "yunxiao codeup --help"
---

# codeup

开始前先读 [`../yunxiao-shared/SKILL.md`](../yunxiao-shared/SKILL.md)。

> List `meta` 可能含 `has_more`；`codeup mrs list --all` 可跟页（ListAll，上限 50）。

## Shortcuts（优先）

| Shortcut | 说明 | Risk |
|----------|------|------|
| `+open-mrs` | 列出 opened 合并请求（每条注入 `status` / `wip`） | read |
| `mrs +push-review-status` | 某仓 open MR 的推送评审状态（status/wip/ahead/behind/mergeable/评审） | read |

```bash
yunxiao status                 # includes +open-mrs section
yunxiao codeup +open-mrs
yunxiao codeup +open-mrs --repo <numericRepoId>
yunxiao codeup mrs +push-review-status --repo <repoId>
yunxiao codeup mrs +push-review-status --repo <repoId> --local-id 139   # 单查一条
```

## 推送评审 WIP / 状态感知（#124 / #132）

推送评审模式 push 自动建的 MR 初始状态为「开发中」（服务端状态 `UNDER_DEV`，非标题前缀）。
此时 `mrs merge` 会 405 `SYSTEM_FORBIDDEN_ERROR`（评审 PASS 也无效）。**没有 OpenAPI 能取消
WIP**（`UpdateChangeRequest` 仅 title/description）——需网页操作：MR 页「…」→ **取消 WIP**
（转 `TO_BE_MERGED` 待合并），再 merge。

- `mrs list` / `+open-mrs` 每条注入 `status`（`newVersionState` 优先：UNDER_DEV/
  UNDER_REVIEW/TO_BE_MERGED/CLOSED/MERGED）与 `wip`；`mrs get`（含 `--brief`）也带 `wip`。
- `mrs list --status UNDER_DEV`：**客户端过滤**（服务端可能忽略 status 参数），配 `--all` 才是全量。
- `mrs merge` 失败时错误自动带 `error.details.mr`（status/wip/todo…）+ hint（UNDER_DEV → 网页
  取消 WIP + 重试命令；`WIP: ` 标题前缀 → 提示改名，注意改名**不能**解除 UNDER_DEV）。
- 典型闭环：push → `+push-review-status` 先看 `cannot_merge_to_master` / `next_step`（为真则不要合入 master，按 `next_step` 处理）→ 看到 `wip:true` 再网页取消 WIP → `mrs merge`。
- 若 targetBranch 等于源分支，或 sourceBranch 为 commit SHA 且目标不是 master/main/develop（推送评审新分支偶发异常，#407）：条目会带 `cannot_merge_to_master: true` 与中文 `next_step`（「不可直接合入 master」，并提示 `mrs update --target-branch master`）。`mergeable` 仍是 API 的 `allRequirementsPass`，不要只看它就当成可合入 master。


## MR `url`（CLI 0.15.x）

`codeup mrs list` / `+open-mrs` 会为每条 MR 注入可点击 `url`（优先 API `detailUrl`，否则拼控制台链接）与 CLI 计算的 `status` / `wip`（#132）。`mrs get` / `create` / `+create` / `update` 写入 `meta.url`。`get` 将 OpenAPI `status` 同步为脚本友好的 `state`，并加 `wip`；`--brief` 只出 localId/title/status/state/wip/url。`create` / `+create` / `update` **默认 brief 摘要**（破坏性：依赖完整 MR JSON 的脚本请加 `--full`）。
`codeup mrs list` / `+open-mrs` 会为每条 MR 注入可点击 `url`（优先 API `detailUrl`，否则拼控制台链接）。`mrs get` / `create` / `+create` / `update` 写入 `meta.url`。`get` 将 OpenAPI `status` 同步为脚本友好的 `state`。

`mrs get` 输出三档（#130）：默认 **summary**（brief 字段 + `mergeable` / `conflictCheckStatus` / `checkList`(含 `requirementRuleItems`) / `supportMergeFastForwardOnly` / `allRequirementsPass` / `ahead` / `behind` / `reviewers` 摘要 `[{name, opinion}]`；若 API 真有关联工作项则含精简 `relatedWorkItems`；API 未返回的键省略，`meta.projection="summary"`）；`--brief` 只出 localId/title/status/state/detailUrl/url；`--full` 为完整原始对象（#130 之前的默认输出；会剥掉误导性的 `relatedWorkItems:null`）。**勿依赖** `relatedWorkItems` 判是否挂单（#354）；看 `meta.related_work_items` 与 `mrs link --dry-run`。兼容开关 `YUNXIAO_MRS_GET_VIEW=full|summary|brief`（flag > env > 默认 summary，非法值在发请求前报错；`--dry-run` 在 `request.projection` 显示所选档位）——新旧 CLI 通吃的脚本设 `YUNXIAO_MRS_GET_VIEW=full` 即可。`create` / `+create` / `update` **默认 brief 摘要**（破坏性：依赖完整 MR JSON 的脚本请加 `--full`）。 Also sourceBranch/targetBranch; strips null comment counts (#358).

```bash
yunxiao codeup mrs list --state opened
yunxiao codeup mrs list --state opened --all
yunxiao codeup mrs list --state opened --source feat/x --repo <repoId> --all   # 客户端按源分支过滤（#96）
yunxiao codeup mrs list --state opened --status UNDER_DEV   # 客户端过滤（#132）
yunxiao codeup +open-mrs
```

`mrs list --source/--target`（#96）按 `sourceBranch`/`targetBranch` **精确**过滤；OpenAPI 无对应 query 参数，过滤在客户端完成（`meta.filtered_by=client`，`meta.total`/`has_more` 仍是服务端过滤前的口径）。不带 `--all` 时只过滤当前页——要全量请配 `--all`。无匹配返回空列表（`ok:true`）。

## Typed commands

```bash
yunxiao codeup repos list --search demo
yunxiao codeup branches list --repo <repoId>
yunxiao codeup files tree --repo <repoId> --ref master
yunxiao codeup files get --repo <repoId> --path README.md --ref master
yunxiao codeup files create --repo <repoId> --path docs/a.md --branch master --message "add" --content "x" --dry-run
yunxiao codeup files update --repo <repoId> --path docs/a.md --branch master --message "upd" --content-file ./a.md --dry-run
yunxiao codeup commits list --repo <repoId> --ref master
yunxiao codeup mrs list --state opened
yunxiao schema codeup.mrs.create
```

## `--repo` 引用形态（#125）

`--repo` 按顺序接受：

1. 数字 `repositoryId`；
2. `profile.repositories` 别名 —— 注册：`yunxiao profile repo-add <别名> <repo-id|org/repo路径|仓库名> [--force]`（写本地 profile 文件，`--dry-run` 只预览）；
3. `org/repo` / `org/group/repo` 路径 —— **直接写斜杠**，CLI 负责 URL 编码（不要自己转 `%2F`，bash/PowerShell 里极易踩坑）；
4. 裸仓库名 —— 未注册别名时 CLI 发一次只读 `GET .../repositories?search=<name>`（`--dry-run` 也会发）：组织内唯一命中 → 解析为该仓数字 id；多命中 → 报错并列出候选 id/path；零命中 → 报错并附可复制的 `yunxiao profile repo-add` 一行。

脚本/agent 优先用 1 或 2（稳定、无额外网络请求）；3/4 适合交互调试。

## 创建 MR（high-risk-write）

**MUST**：先 `--dry-run` → 向用户确认 → 用户同意后再加 `--yes`。

```bash
yunxiao codeup mrs create \
  --repo <repoId> --source feature/x --target master \
  --title "feat: x" --description "..." --reviewer <userId1,userId2> --dry-run

# 用户明确同意后：
yunxiao codeup mrs create \
  --repo <repoId> --source feature/x --target master \
  --title "feat: x" --reviewer <userId1,userId2> --yes
```

`--repo` 可为数字 id、别名、`org/repo` 路径（含深层路径）或裸仓库名（#125）；非数字形态时 CLI 会在 `--dry-run` 前 GET 仓库，用十进制数字写入 `sourceProjectId`/`targetProjectId`（#366，避免路径串或 float64 科学计数法）。

`--reviewer`：逗号分隔 userId，写入 OpenAPI `reviewerUserIds`；与 `mrs +create --reviewer` 语义一致。

缺 `--yes` → exit **10** + `confirmation_required`（见 shared skill）。


## MR 评论与标签

```bash
yunxiao codeup mrs comments list --repo <id> --local-id 1   # newest first; --sort asc
yunxiao codeup mrs comments create --repo <id> --local-id 1 --content "LGTM" --dry-run   # GLOBAL：缺省最新 patchset（0.16.31+；更早版本仍必填 --patchset-biz-id）
yunxiao codeup mrs comments create --repo <id> --local-id 1 --content "LGTM" --patchset-biz-id <biz> --dry-run   # 显式指定优先，且不发解析 GET
# INLINE（行内）：以下参数全部必填，不做自动解析；patchset_biz_id 取 from/to 之一；官方文档：from=比较的起始版本，to=比较的目标版本（与 MERGE_TARGET / MERGE_SOURCE 的对应关系未经验证）
yunxiao codeup mrs comments create --repo <id> --local-id 1 --comment-type INLINE_COMMENT \
  --content "这里需要判空" --patchset-biz-id <to-biz> \
  --from-patchset-biz-id <from-biz> --to-patchset-biz-id <to-biz> \
  --file-path src/main/App.java --line-number 42 --dry-run
yunxiao codeup mrs comments resolve --repo <id> --local-id 1 --comment-biz-id <biz> --dry-run
yunxiao codeup mrs comments reopen --repo <id> --local-id 1 --comment-biz-id <biz> --dry-run
# --comment-biz-id 取自 comments list 每条的 comment_biz_id（JSON 里也可能是 commentBizId）
yunxiao codeup mrs labels list --repo <id> --local-id 1
yunxiao codeup mrs labels attach --repo <id> --local-id 1 --label-ids 1,2 --dry-run
yunxiao codeup mrs reviewers add --repo <id> --local-id 1 --reviewer <userId1,userId2> --dry-run
```

`comments create` / `comments resolve` / `comments reopen` / `labels attach` / `reviewers add` 为 **write**（`--dry-run` 可预览）。

**comments resolve / reopen 回传原 content（#433）：** 平台会以 HTTP 400 `Invalid param value [null]: "content" not given` 拒绝只带 `resolved` 的 UpdateChangeRequestComment 请求体（官方文档虽把 `content` 标为可选）。因此 CLI 在 PUT 前先发只读 `POST …/changeRequests/{localId}/comments/list` 读取该评论当前 content：先带 `comment_biz_id_list: [<biz>]`，未找到再列全部；`comment_type=GLOBAL_COMMENT,INLINE_COMMENT`、`state=DRAFT,OPENED`，不带 `resolved` 过滤（reopen 也能找到已解决评论）；回复在 `child_comments_list` 中递归查找。然后 PUT `{"content": <原 content>, "resolved": true|false}`，content 原样回传、不修改。

- `--dry-run` 也会发这次只读列表 POST（需要凭证与网络，不发 PUT），预览的 `request.body` 即完整 PUT 体；`request.resolved` 与成功时的 `meta` 带 `comment_biz_id` / `content_source`。
- 读不到原 content（评论未找到、content 缺失或为 null、评论已删除、列表请求失败）时报错并**不发 PUT**，不会退回只发 `resolved`；错误 hint 提示用 `mrs comments list` 核对 `--comment-biz-id`。

**GLOBAL_COMMENT 缺省 patchset（0.16.31+；更早版本仍必填 `--patchset-biz-id`，#93）：** 省略 `--patchset-biz-id` 时，CLI 直接 `GET …/changeRequests/{localId}/diffs/patches`（与 `mrs diffs` 同一端点，只读）选最新 patchset：

1. 候选：`relatedMergeItemType=MERGE_SOURCE` 的条目；**仅当**返回里**完全没有带类型的条目**（任何 `relatedMergeItemType` 值——MERGE_TARGET 或其他未知值——都会关闭回退）时，才退而使用**未带** `relatedMergeItemType` 的条目；有带类型条目但没有 MERGE_SOURCE → 报错；`MERGE_TARGET` 永不选中。
2. 排序（全序，与返回顺序无关）：`versionNo` 最大（字符串按数值比，`"10"` > `"9"`；`"3.0"` 视为 3）→ 有可解析 `createTime` 的优先 → `createTime` 最新（RFC3339 带时区比较；无时区按 UTC；≥10 位纯数字按 epoch 秒/毫秒，`"20260929"` 这类短数字视为无法解析）→ 仍完全并列时取返回顺序中**靠后**的一条。

- `--comment-type` 大小写不敏感，只接受 `GLOBAL_COMMENT` / `INLINE_COMMENT`；只有 GLOBAL 自动解析（`inline_comment` 缺 `--patchset-biz-id` 照样报必填）。
- 这次 GET 在 `--dry-run` 下**也会发出**：需要有效凭证与网络；GET 失败或没有候选时直接报错 `resolve latest patchset for MR <n>: …`（不回退、不发评论；HTTP 错误仍为 `type:"api"` + 状态码），hint 里带实际的 `mrs diffs --repo <你传的值> --local-id <n>` 或提示显式传 `--patchset-biz-id`。
- dry-run 在 `request.resolved` 展示 `patchset_biz_id` / `patchset_source=latest` / `resolved_via`（`GET …/diffs/patches`）/ `version_no`（缺失时省略）；成功时 `meta.patchset_biz_id` + `meta.patchset_source=latest`。
- 显式传 `--patchset-biz-id` 始终优先，且**跳过**这次 GET。
- 回复（`--parent-comment-biz-id`）未显式传 patchset 时同样挂到**最新** patchset，而不是父评论所在版本（官方文档未说明回复是否须与父评论同一 patchset）；需要同版本时请显式传入父评论所在的 patchset。`related_patchset.patchSetBizId` 只在 CreateChangeRequestComment **响应**的评论对象中有文档记载，`comments list` 是否返回该字段未经验证——拿不到时，对照父评论的时间来确定它所在的 patchset（不要自行按 `createTime` 给 patchset 排序来找「最新」）。

**INLINE_COMMENT（所有版本）：** 必须同时给出 `--comment-type INLINE_COMMENT`、`--patchset-biz-id`、`--from-patchset-biz-id`、`--to-patchset-biz-id`、`--file-path`、`--line-number`（>0），缺任何一项都在请求前报错，不做自动解析。

patchset biz id 可从 `mrs diffs` 取得（0.16.32+：`meta.latest_patchset_biz_id` 或 `data[]` 中 `latest:true` 的一项即最新，规则同上，无需自行按 createTime 排序；无候选时省略该 meta、全部 `latest:false`；`latest` 由 CLI 注入，会覆盖 API 同名字段；`--jq '.data[] | select(.latest)'` 假设 `data` 为数组，#94）；`--comment-biz-id` 取自 `comments list` 的 `comment_biz_id`。

`reviewers add`：逗号分隔 userId → OpenAPI `POST …/person/REVIEWER` body `userIds`（与 create 的 `reviewerUserIds` 字段名不同；CLI `--reviewer` 语义一致）。

> **Label detach**：公开 OpenAPI / MCP 仅有 Get + Attach，无 Detach/Delete labels；CLI 不封装。

## 不负责

工作项 → `yunxiao-project`；流水线 → `yunxiao-pipeline`。

## 文件写操作

`files create` / `files update` / `files delete` 为 **high-risk-write**：先 `--dry-run`，用户确认后再 `--yes`。

## MR 写操作

### high-risk-write（需 `--dry-run` → 确认 → `--yes`）

```bash
yunxiao codeup mrs review --repo <id> --local-id 1 --opinion PASS --dry-run

作者不能自评（#395）：当前身份 == MR `author.userId` 时 CLI 本地拒绝（`subtype=review_as_author`），提示 `mrs reviewers add --reviewer <otherUserId>` 或换身份；服务端 403 `can not submit review opinion as the author` 同样包装。`mrs merge` 在 UNDER_REVIEW 时也会提示作者勿自评。

yunxiao codeup mrs merge --repo <id> --local-id 1 --merge-type no-fast-forward --dry-run
yunxiao codeup mrs merge --repo <id> --local-id 1 --merge-type no-fast-forward --ensure-approved --dry-run  # #408：预览 add → PASS → merge，不写
yunxiao codeup mrs close --repo <id> --local-id 1 --dry-run
yunxiao codeup mrs reopen --repo <id> --local-id 1 --dry-run
```

均为 **high-risk-write**（尤其 merge 会改写目标分支）。

merge 被拒（405 `SYSTEM_FORBIDDEN_ERROR`「该状态下的评审不允许合并」）多为推送评审 MR 卡
「开发中」(`UNDER_DEV`)：CLI 会自动在 `error.details.mr` 带出当前 status/wip/todo 并给
hint。取消 WIP 需网页（MR 页「…」→ 取消 WIP）——没有 OpenAPI；改标题去 `WIP: ` 前缀对
UNDER_DEV 无效（标题前缀是另一套 WIP 信号，见 #135）。
**close 预检（#454）**：真正 POST 前（`--dry-run` 下也会做只读 GET）CLI 先取一次 MR 详情。status 为 `MERGED` 或 `CLOSED` 时本地拒绝，不发 close POST，避免平台只回 HTTP 400 `can not close merge request`。错误带结构化 `subtype`（`mr_already_merged` / `mr_closed`）和中文下一步（「该 MR 已合入，无需关闭」/「该 MR 已关闭」），并提示 `mrs get`。详情 GET 失败则拒绝关闭（fail closed）。通过时成功输出带 `meta.precheck`（含 `mr_status`；dry-run 为 `request.precheck`）。无 `--yes` 时确认门仍先行（exit 10，不发任何请求）。

**merge 预检（#130）**：真正 POST 前（`--dry-run` 下也会做只读 GET）CLI 先取一次 MR 详情，校验状态一致性（MERGED/CLOSED 直接拒绝）、`conflictCheckStatus`（HAS_CONFLICT / CHECKING）、`mergeable=false`，并在详情携带合并方式配置时校验 `--merge-type`（详情缺省时回退 `GET .../repositories/{id}`）（`mergeTypes` / `supportedMergeTypes` / `mergeSetting`，或 `supportMergeFastForwardOnly=false` 拒 ff-only；网页端「创建合并节点」等写法会归一化）。不满足时 exit 1 + 结构化错误（`merge_type_not_supported` 等）+ 可行动 hint（列出可用方式，如 `available: ff-only, no-fast-forward`），**不发 POST**；通过时成功输出带 `meta.precheck`（dry-run 为 `request.precheck`）。详情 GET 失败则拒绝合并（fail closed）。无 `--yes` 时确认门仍先行（exit 10，不发任何请求）。

`--ensure-approved`（#408，默认关闭）：预检通过且 `--yes` 后，对齐网页合入路径。PASS **始终由当前登录账号提交**；是否需要 PASS 只看当前账号是否已 PASS，或 MR 是否已是 `TO_BE_MERGED`。`--reviewer` 只决定要加入的评审人，不会代为提交 PASS，也不能让作者绕过自评限制。若指定的 `--reviewer` 与当前账号不同且仍需 PASS，当前账号也会被加入评审人列表。当前账号是作者且仍需 PASS 时，即使带了 `--reviewer` 也会 `subtype=review_as_author`，不会合入。缺评审人则 `reviewers add`；已是评审人 / 已 PASS 则跳过。`--dry-run` 在 `request.ensure_approved.steps` 打印将要执行的步骤（`action` 为 `reviewers_add` / `review_pass` 等，`status` 为 `will_run` / `skip_*`），不写。`--reviewer` 只能与 `--ensure-approved` 一起用。合入仍失败时区分审批闸（`merge_rejected` / `rejection_class=approval_gate`）与推送/保护分支权限（`subtype=merge_push_permission`，如 403「无权限推送」），避免误以为还缺 PASS。不绕过保护分支；现有 precheck 对冲突 / 已合并 / 已关闭等的拒绝不变。

`mrs merge` 若遇服务端拒绝（405「该状态下的评审不允许合并」等）时做可行动诊断（#127）：`error.subtype=merge_rejected`；`error.details` 含 `current_status`（失败后 best-effort GET 一次 MR 详情）、`state_gap`（状态机差距，如 `UNDER_DEV(开发中/WIP)` 需先清 WIP）、`suggested_actions`（下一步：`CLOSED`→`mrs reopen`，`UNDER_REVIEW`→`mrs review --opinion PASS`，`UNDER_DEV`→网页「更多」菜单→「取消 WIP」——尚无 OpenAPI，#124）、以及可复制的重试命令）、`mr`（localId/title/status/url）与 `diagnose.source`；`hint` 汇总差距+下一步。诊断 GET 失败时原样透传平台错误（不编造状态）。

### write（`--dry-run` 即可预览；非 high-risk，一般不需 `--yes`）

```bash
yunxiao codeup mrs update --repo <id> --local-id 1 --title "WIP: docs" --dry-run
yunxiao codeup mrs update --repo <id> --local-id 1 --work-item ZYPT-5573 --dry-run
yunxiao codeup mrs update --repo <id> --local-id 1 --wip --dry-run    # 加 WIP: 前缀（#97）
yunxiao codeup mrs update --repo <id> --local-id 1 --unwip            # 去掉 WIP:/WIP 前缀（#97）
yunxiao codeup mrs update --repo <id> --local-id 194 --target-branch master  # #407：旗标存在，但 OpenAPI 不能改目标分支
yunxiao codeup mrs link --repo <id> --local-id 1 --work-item ZYPT-5573 --dry-run
yunxiao codeup mrs unlink --repo <id> --local-id 1 --work-item ZYPT-5573 --dry-run
```

`update` / `link` / `unlink` 为 **write**（标题/描述或工作项关联变更），不是 high-risk-write。

`mrs update --wip/--unwip`（#97）：WIP 前缀 = 行首 `WIP`（大小写不敏感）后跟冒号（冒号两侧空格可选）或空白（`WIP: x` / `wip x` / `Wip:x`；`WIPfix` 不算）。两者都需要先 GET 当前标题（`--dry-run` 下也会发这次 GET）；前缀已加/已无 → 幂等无操作（不发 PUT，`meta.wip_changed=false`）；成功路径 `meta.wip_action` + `meta.wip_changed`，dry-run `request.resolved.{before,after,changed}`。与 `--title` 互斥（`--wip` 与 `--unwip` 也互斥）；可与 `--description` / `--work-item` 组合。

`mrs update` 的数字 `--repo` 会校验是否属于当前 organization/profile 可达仓（profile.repositories ∪ org GET）；不匹配直接报错（无 `--yes` 放行）。别名未注册仍按 #49 失败。

`mrs update --target-branch`（#407）：旗标已注册，可作为「把目标分支改回 master」的命名入口。官方 `UpdateChangeRequest` **只接受 title/description**，CLI **不会**编造 `targetBranch` 请求体；传该旗标（含与 `--title`/`--wip` 组合、含 `--dry-run`）会本地失败，`error.subtype=target_branch_unsupported`，hint 指向 Codeup 网页改目标分支。不要用 `mrs +create` 绕过已开推送评审模式的仓库规范。

### read

```bash
yunxiao codeup mrs get --repo <id> --local-id 1 --brief   # 含 wip（UNDER_DEV 时 true）
yunxiao codeup mrs +push-review-status --repo <id>        # open MR 状态巡检（#132）
yunxiao codeup mrs get --repo <id> --local-id 1            # 默认 summary：够判断能不能合
yunxiao codeup mrs get --repo <id> --local-id 1 --brief      # 最小 6 键
yunxiao codeup mrs get --repo <id> --local-id 1 --full       # 完整原始对象
yunxiao codeup mrs diffs --repo <id> --local-id 1   # 每项 latest:true|false + meta.latest_patchset_biz_id（0.16.32+）
yunxiao codeup mrs diffs --repo <id> --local-id 1 --jq '.meta.latest_patchset_biz_id'
yunxiao codeup compare --repo <id> --from master --to feature
```

## 分支

```bash
yunxiao codeup repos get --repo <id>
yunxiao codeup branches get --repo <id> --branch master
yunxiao codeup branches create --repo <id> --branch feat --ref master --dry-run
yunxiao codeup branches delete --repo <id> --branch feat --dry-run
```

create/delete 为 **high-risk-write**。

## Tags / protected branches (v0.13)

```bash
yunxiao codeup tags list --repo <id|alias>
yunxiao codeup tags create --repo <id> --tag-name v1.0 --ref master --dry-run
yunxiao codeup tags delete --repo <id> --tag-name v1.0 --yes

yunxiao codeup protected-branches list --repo <id|alias>
yunxiao codeup protected-branches get --repo <id> --id <ruleId>
yunxiao codeup protected-branches create --repo <id> --branch master \
  --allow-push-roles 40,30 --allow-merge-roles 40,30 --dry-run
yunxiao codeup protected-branches delete --repo <id> --id <ruleId> --yes
```

`--repo` 支持 profile.repositories 别名。tags/protect create|delete 为 **high-risk-write**。

## Create repository (v0.9, high-risk-write)

```bash
yunxiao codeup repos create --name my-repo --path my-repo --visibility private --dry-run
# 用户确认后加 --yes
```

来源：`createRepositoryFunc`（query `createParentPath=true`）。

## Known gaps

- Blame / cherry-pick：无扎实 OpenAPI，勿臆造；需要时用 `yunxiao api`。
- MR label detach：无 OpenAPI。

## Merge requests

### Silent traps (#24 / #32 / #366)
- Wiki: [codeup-mr-silent-traps.md](../../docs/wiki/02-domains/codeup-mr-silent-traps.md)
- Path/`org/repo` `--repo` on mrs create / +create: older builds may send path string or scientific-notation projectId → HTTP 500 (#366). Prefer numeric `--repo` (or `repos get` → id) on 0.16.45 and earlier; current CLI normalizes before dry-run.
- Pass --work-item on mrs create / mrs +create: CLI GETs each id before create.
- From 0.16.12: body sends comma-separated workItemIds string; after create verifies/repairs via extRelationRecords; **fails (ok=false)** if links still missing (see "MR work-item link" below). Older releases only warned.
- Prefer --repo / --state on mrs list (server may ignore repositoryId / status).


## MR work-item link (0.16.12+)

- --work-item on mrs create / mrs +create: body sends comma-separated workItemIds string.
- After create: verify via workitem extRelationRecords (category codeupMergeRequest); repair once if missing; **fail** if still missing.
- Remediation when failed (0.16.17+): `yunxiao codeup mrs link --repo <id> --local-id <n> --work-item <id|serial>` (or `mrs update --work-item`); older: close/recreate or Codeup web UI.
- summary includes sourceBranch/targetBranch; null totalCommentCount/unResolvedCommentCount are stripped (#358). **Do not rely on `mrs get` `relatedWorkItems`** (#354): GetChangeRequest does not document it and often returns null/absent even when Projex links exist. CLI strips null keys, surfaces a digest in summary only when the API returns real items, and sets `meta.related_work_items.reliable=false` with a verify hint. Title/branch `ZYPT-xxxx` ≠ formal link. Verify with `mrs link --dry-run` or workitem `extRelationRecords?category=codeupMergeRequest`.

## Link / unlink existing MR (0.16.17+ / #54)

- Detail: [codeup-mr-silent-traps.md](../../docs/wiki/02-domains/codeup-mr-silent-traps.md)
- Push-created MRs cannot carry workItemIds; use `mrs link` / `mrs unlink` / `mrs update --work-item`.
- API: Projex extRelationRecords create/list/delete (`category=codeupMergeRequest`); **not** UpdateChangeRequest.
- Idempotent; prefer `--dry-run` first.

## Browse

- `yunxiao browse mr --repo-url <web> --local-id <n> --print-only`
- `yunxiao browse repo --repo-url <web> --print-only`

## mrs link dry-run 已挂判定（#402）

`yunxiao codeup mrs link --dry-run` 以工作项 `GET .../extRelationRecords?category=codeupMergeRequest` 为准，匹配 `businessId` / `bizId` / `mergeRequestId` / URL（`/change/{localId}` 或 `repo!localId`），并正确处理 JSON 数字型 `projectId`。已正式关联的 WI **不会**出现在 `to_link`。字段要按情况读：全部已挂时，`request.body.alreadyLinked` 为布尔 `true`（另有 `body.linked` 为已挂 ID 列表），请求体上没有 `to_link`；部分已挂时，已挂 ID 在与 `to_link` 同级的 `already_linked`（蛇形、数组），`body` 只是即将 POST 的关系体，不含 `alreadyLinked`。`meta.already_linked` / `meta.to_link` 是计数，不是 ID 列表。不要用 `mrs get` 的 `relatedWorkItems` 判定是否挂单（#354 仍是上游问题）。
版本：dry-run 的 `alreadyLinked` 输出自 CLI **0.16.17** 起就有；按 `bizId` / URL 可靠匹配是 **0.16.47**（#402）才修好的，0.16.46 及更早可能漏判。
正式写入时若对已挂工作项补发的 POST 被平台以 400 `save ext relation to appshell failed` 拒绝，CLI 在复查后打印 `note: work item <id> already linked; relationship is effective (...)`，关联已生效、不必重试；只有复查后仍缺失的才是 `warning: ... failed`（#429）。

## 推送评审目标分支异常（#407）

部分仓在首次 `git push -o review=new` 后，自动评审 MR 的 targetBranch 会指向被 push 的源分支（或 sourceBranch 变成 commit SHA、目标不是 master）。`+push-review-status` 会标注 `cannot_merge_to_master` + 中文 `next_step`。`mrs update --target-branch master` 是命名入口，但 OpenAPI 无法改目标分支，需到 Codeup 网页修改；不要为此再 `mrs +create`。

## mrs merge --ensure-approved（#408）

自动化只需一条 merge 时，加 `--ensure-approved --yes`：CLI 会按需补齐「加评审人 → PASS」再合入，已具备则跳过。默认不加该旗标，以免意外以当前身份提交 PASS。PASS 只由当前登录账号提交；`--reviewer` 只加评审人、不提交 PASS。作者即使带 `--reviewer` 也不能自评合入。保护分支 403 会标成 `merge_push_permission`，不是审批问题。
