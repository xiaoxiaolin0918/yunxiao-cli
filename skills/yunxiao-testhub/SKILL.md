---
name: yunxiao-testhub
version: 1.0.5
description: "云效 Testhub：测试计划/结果/计划用例评论。用户问测试计划、执行结果、用例评论时使用。"
metadata:
  requires:
    bins: ["yunxiao"]
  cliHelp: "yunxiao testhub --help"
---

# testhub

开始前先读 [`../yunxiao-shared/SKILL.md`](../yunxiao-shared/SKILL.md)。

> List 响应 `meta` 可能含 `has_more` / `total` / `page`；`has_more==true` 时勿把首页当全集（见 yunxiao-shared）。

```bash
yunxiao testhub plans list --project-id <projectId>
yunxiao testhub plans progress --plan-id <planId>
yunxiao testhub plans directories --plan-id <planId>
yunxiao testhub plans create --name <n> --project-id <projectId> --manager <userId> --dry-run   # 只建计划，不挂用例
yunxiao testhub plans add-cases --plan-id <planId> --case-id <caseId> --case-id <caseId2> --dry-run
yunxiao testhub results list --plan-id <planId> --directory-id <dirId>
yunxiao testhub results update --plan-id <planId> --testcase-id <id> --status PASSED --dry-run
yunxiao testhub plan-comments list --plan-id <planId> --testcase-id <id>   # newest first; --sort asc
yunxiao testhub plan-comments create --plan-id <planId> --testcase-id <id> --content "note" --dry-run
yunxiao testhub repos list
```

Risk: list*=**read**；`results update` / `plan-comments create` / `plans create` / `plans add-cases`=**write**。

**plans create / add-cases (#445)**：`plans create` 只建计划、不挂用例。平台在创建/更新计划时会静默忽略 body 里的 `testcaseIds`（HTTP 200 但用例没挂上），所以 create 不发送该字段，成功输出的 `meta.note` / `meta.add_cases_hint` 会提示接着用 add-cases。`--manager` 必填，`--manager` / `--member` / `--version` 可重复或逗号分隔；日期 `yyyy-MM-dd`。

`plans add-cases` 走小写路径 `.../testPlans/{planId}/testcases`（大写 `testCases` 会 404），`--case-id` 可重复或逗号分隔，单次最多 500 个。成功后会读一次 `plans progress`，把计划内用例数（failureCount + paasCount + postponeCount + todoCount）写到 `data.planCaseCount`；读不到时给 `data.verifyHint`，请用 `testhub plans progress` 核对。非计划负责人调用通常返回 403，错误里会说明需要计划 manager（subtype `plan_manager_required`）。

## Cases / directories

```bash
yunxiao testhub directories list --repo-id <id>
yunxiao testhub directories create --repo-id <id> --name folder --dry-run
yunxiao testhub cases search --repo-id <id>   # item url = /testhub/case/{customCode} (#415)   # item url = /testhub/case/{customCode} (#415)
yunxiao testhub cases get --repo-id <id> --id <caseId>   # meta.url = /testhub/case/{customCode} (#415)
yunxiao testhub cases create --repo-id <id> --subject "case" --assigned-to <userId> --dry-run
```

**cases create (#357)**：`assignedTo` 实务必填（缺则平台 HTTP 400「负责人不能为空」）——用 `--assigned-to` 或 `--data` 里的 `assignedTo`；CLI 会预校验。成功响应会 refresh GET，带回 `customCode` / `subject`（裸 create 只回 `{id}`）。

`--data` 提示：`testSteps` 可用 `{"contentType":"TABLE","content":[{"step":"...","expected":"..."}]}`；`preCondition` 建议 RICHTEXT（`<article class="4ever-article">...</article>`）或 `preConditionFormat: TEXT`。

**meta.url (#415)**：用例/仓库/目录链接走 TestHub 控制台，不再拼 `/projex/project/{spaceId}/testcase`（登录后白屏）。

- 单条用例：`https://devops.aliyun.com/testhub/case/{customCode}`（控制台「复制链接」形态；`cases get` / `cases create` refresh 后 / `cases search` 列表项可拿到 `customCode`）。缺 `customCode` 时退到所属仓库页 `/testhub/repo/{repoId}/case`（内部 case id 暂无可靠官方 hash）。
- 目录：`https://devops.aliyun.com/testhub/repo/{repoId}/case#selectedTreeIdentifier={directoryId}`
- 仓库：`https://devops.aliyun.com/testhub/repo/{repoId}/case`
- 测试计划：`https://devops.aliyun.com/testhub/plan/{planId}/case`（`plans list` 的 item `url`）。有目录时加 `#selectedTreeIdentifier={directoryId}`（如 `plans directories`）。`plans list` 的列表项本身不带目录 id：CLI 会对每个计划读一次 `plans directories`，计划有目录时用根目录（「全部用例」）id 加 fragment，空计划（无目录）不带 fragment；目录读取失败时保留不带 fragment 的 url，并在 `meta.warnings` 说明（#423）。平台原始 `url` 是 `/projex/project/{spaceId}/testplan/{planId}`，登录后 404，CLI 会覆盖它。缺必要 id 时给 `meta.webPathHint`。`repos list` 另补 `id` 别名（= `testRepoIdentifier`）。
- `yunxiao browse testhub` 子命令仍未提供，后续再补。`results list` / `plan-comments` 本轮仍不挂 URL。`results list` / `plan-comments` 本轮仍不挂 URL。
