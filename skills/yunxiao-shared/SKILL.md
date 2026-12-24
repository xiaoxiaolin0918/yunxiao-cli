---
name: yunxiao-shared
version: 1.1.10
description: "Use for yunxiao CLI setup/auth: auth login/status/logout/refresh, config, doctor, whoami, self-update (yunxiao update), silent OAuth refresh + auth_refresh outcomes, JSON output contract (ok==true), list meta.has_more/total/page, meta.url, refresh_ok, --dry-run, high-risk --yes confirmation (exit 10), or handling error envelopes."
metadata:
  requires:
    bins: ["yunxiao"]
  cliHelp: "yunxiao --help"
---

# yunxiao 共享规则

所有 `yunxiao-*` skill 共享的底座：认证、输出契约与高风险操作。

## 通用准则

1. **调用前先确认用法**：执行前读对应 skill 或跑 `yunxiao <domain> --help` / `yunxiao schema <id>`，别猜 flag 盲调。
2. **优先 +shortcut**：有 `+` 快捷命令时优先于 typed API；typed 不够时再用 `yunxiao api METHOD /path`。
3. **默认 JSON 输出**：判断成功用 `ok == true`（或进程退出码 0），**不要**用 `code == 0`。

- Topic/Risk 创建不要带 `--sprint`；Topic ↔ Req 等普通关联优先使用 `ASSOCIATED`（依赖使用 `DEPEND_ON`）。

### Windows：`*-file` 优先；慎用内联中文与复杂 `--jq`（#370）

PowerShell 下：

- **写中文**（subject/title/description/content/custom-fields）：一律用对应 `--*-file`（UTF-8，去 BOM），不要内联 argv。
- **过滤 JSON**：慎用复杂内联 `--jq`（花括号/引号易被 shell 弄坏）。优先省略 `--jq`，用 Node/Python 解析 stdout；或管道到外部 `jq`。失败时看 stderr `error.subtype=jq_failed` 的 `hint`。
- 详情：[windows-shell-hints.md](../../docs/wiki/01-usage/windows-shell-hints.md)。`yunxiao doctor` 在 Windows 输出 `meta.windows_shell_hint`。

### Windows git-bash 的 MSYS 路径改写（#117）

git-bash/MSYS 会在 CLI 收到参数前，把以 `/` 开头的参数改写成 Windows 路径（`"/oapi/v1/..."` → `"C:/Program Files/Git/oapi/v1/..."`）。影响 `yunxiao api` 的 path 参数。

- 新 CLI 会自动还原 `/oapi/...` 并在 stderr 打一行 `note:`（`YUNXIAO_API_NO_UNMANGLE=1` 关闭）；`//oapi/...` 双斜杠写法也会被折叠成 `/oapi/...`。
- 还原不可用时，HTML 落地页报错为 `error.subtype=non_json_response`，带最终 URL / 状态码 / content-type / 截断正文；`error.details.url` 含 `<盘符>:/` 段即中招。
- Shell 侧规避：`MSYS_NO_PATHCONV=1`、`MSYS2_ARG_CONV_EXCL='*'`，或写双斜杠 `//oapi/v1/...`。

## 认证

```bash
export YUNXIAO_ACCESS_TOKEN="<PAT>"          # CI / 单身份强制覆盖
yunxiao auth login --token "<PAT>" --profile work      # #380：绑到 profile
yunxiao auth login --browser --profile work
yunxiao auth status --profile work            # 含 credential_profile / token_masked
yunxiao auth logout --profile work            # 只清该 profile 槽（含 access+refresh；= forget 等价）
# 无 auth logout --forget：yunxiao 不存 OS keychain / login.cred 密码；logout 已双清 session+refresh
yunxiao whoami
yunxiao doctor
yunxiao auth refresh [--dry-run]   # #170：主动刷新 oat-；dry-run 不写盘
yunxiao status          # open workitems + open MRs; optional pending gates
```

**Honesty (#389):** `can_refresh` / `auth status` only mean local `refresh_token` + `client_id` are present (`can_refresh_note=not_probed`). Empty doctor/status does **not** guarantee a ticket swap. Force probe: `yunxiao auth refresh` or `yunxiao doctor --probe-refresh`. Failures include machine-readable `oauth_error` (e.g. `invalid_grant`). doctor/whoami force-refresh once on 401 when silent outcome was `not_needed`. Agents on 401 should call a real API or `auth refresh` — do not trust `can_refresh` alone.

可选：`YUNXIAO_ORGANIZATION_ID`、`YUNXIAO_API_BASE_URL`（默认 `https://openapi-rdc.aliyuncs.com`）、`YUNXIAO_EDITION=central|region`。

**多身份（#380）：** Token 优先级：`YUNXIAO_ACCESS_TOKEN` env → `credentials.profiles[<active profile>]` → 无 profile 时的遗留 `credentials.active` → profile JSON `access_token` → `config.json`。有 profile 名时**不会**回落到全局 `active`。详情：[auth-profiles.md](../../docs/wiki/01-usage/auth-profiles.md)。profile 选择优先级：`--profile` > `YUNXIAO_PROFILE` > config.json 默认（`yunxiao profile use <name>`，#130）。**login / logout 不对称：** `auth login` 的分槽目标 = flag > env > config 默认（已 `profile use work` 时裸 login 写入 `profiles[work]`）；`auth logout` **只用** flag/env（不用 config 默认）。仅三者皆空时 login/logout 才碰全局 `active`。

PAT 控制台（首选）：https://account-devops.aliyun.com/settings/personalAccessToken
帮助：https://help.aliyun.com/zh/yunxiao/user-guide/personal-access-token

**基线 checklist 对照（cli-manager `baseline-checklist.md`，yunxiao = refresh 家）：**
- **不实现** `--remember` / `--store-password` / `--auto-login` / `--auto-renew` / `login.cred` / OS 凭据库存密（§3.5：有 refresh 不必硬套）。
- **自动续期条件**用 `can_refresh`（doctor / auth status；另有 `refresh_token_present` / `auth_refresh`）——等价基线字段 **`can_auto_login`**。
- **logout**：`yunxiao auth logout`（可选 `--profile`）清除该槽 access+refresh，等价其它 CLI 的 `logout --forget`；无单独 `--forget`。
- 续期失败 → exit **1** + ok:false；**勿**与缺 `--yes` 的 exit **10** 混淆。
**logout / forget（基线）：**`yunxiao auth logout`（可选 `--profile`）清除该槽全部本地凭证（`access_token` + `refresh_token`），等价于其它 CLI 的 `logout --forget`。本 CLI **无** `--remember` / `login.cred` / OS 凭据库存密，故**不**另加 `--forget` 开关。仅清「当前会话」、保留 refresh 以便自动续期——对 yunxiao 不适用（续期靠 refresh_token 文件槽，logout 即放弃自动续）。

**OAuth 短票与刷新（#122 / #170）：**`auth login --browser` 拿到的 oat- 大约 1 天有效；登录成功响应含 `expires_at_local`（本地可读过期时间）。业务命令经 `mustClient` 在到期前约 5 分钟会**静默刷新**（有 `refresh_token` + `client_id` 时）。`doctor` / `whoami` 同样走静默刷新，并在结果里给出 `auth_refresh`：`not_needed` | `skipped` | `refreshed` | `refresh_failed`。也可主动执行 `yunxiao auth refresh`（`--dry-run` 只预览、不写盘、不打 token 端点）。`auth status` / `doctor` 在剩余 **<24h** 且无法刷新（`can_refresh:false`）时打 `warning` + `hint`，指向 `yunxiao auth login --browser`。Agent 看到 `expiring:true` / `warning` / `auth_refresh:refresh_failed` 时应提示用户续期，而不是假装仍已登录。

推荐模块权限：组织/成员读；Projex/Codeup/Flow 读+写（试用可只读）；Packages/Testhub/AppStack 按需。令牌名建议 `yunxiao-cli`。无飞书式一键 OAuth（`CreateOAuthToken` 仍内测）。

**禁止**把完整 token 打到终端或回复里；只用 `token_masked` / `auth status`。

## 输出契约

成功（stdout，exit 0）：

```json
{ "ok": true, "data": { }, "meta": { } }
```

错误（stderr，exit ≠ 0）：

```json
{ "ok": false, "error": { "type": "...", "message": "...", "hint": "..." } }
```

`--jq '<expr>'` 过滤 JSON（Windows 慎用复杂内联，见上 #370）；`--format pretty` 缩进。

### 列表分页 meta（CLI 0.15.x）

List 响应的 `meta` 在有分页头时可能包含：

| 字段 | 含义 |
|------|------|
| `has_more` | 是否还有下一页 |
| `total` / `page` | 总数 / 当前页（有则出现） |
| `pagination` | 嵌套完整 `x-page`/`x-per-page`/`x-total`/`x-next-page` 等 |

**Agents 不得把第一页当成全集**：当 `has_more == true` 时必须继续翻页（或使用已接线的 `--all`）；当这些字段**缺席**时，也**不等于**已完整——只能说明本响应没有分页头。部分 list（如 `pipeline list --all`、`codeup mrs list --all`）会用 `client.ListAll` 自动跟页（上限 50 页）。

### 常见 `meta.url`

workitem get/create/update/transition、MR get/create、pipeline get/run 等常在 `meta.url`（或列表项 `url`）给出控制台深链。有则优先展示给用户。`workitem get` / `create` / `update`（不含 `+transition` / `+bug-transition`）另含 `meta.serial_url` 短链（`/projex/{bug|req|risk|task|topic}/ZYPT-xxxx#`，由 category 映射，缺省 `req`；#371）。 `yunxiao browse workitem --serial`（无 `--id`）打印同一 `serial_url` 形态（#400）；`--id` 仍用 `#openWorkitemIdentifier=`。`--category` 映射 path segment，缺省 `req`。

### `refresh_ok`（流转成功后）

`+transition` / `+bug-transition` 成功信封可能含 `refresh_ok`：流转 PUT 已成功；若随后 GET 刷新失败则为 `false`，并在 **stderr** 打 warning。**不要把 `refresh_ok:false` 当成流转失败**（`ok` 仍为 `true`）。


## 本地 Profile 初始化（+onboard）

同事/Agent 首次接入优先：

```bash
yunxiao +onboard                          # TTY：列项目并编号选择
yunxiao +onboard --space-id <id> --profile <name>   # 非交互
yunxiao +onboard --space-id <id> --dry-run
```

写入位置：`~/.config/yunxiao/profiles/<name>.json`（仅 `name` + `space_id` 的通用模板）。**不要**把智衣/沙箱租户 profile 提交进本公开仓库；也不要把 `profile install-example zhiyi|play` 当作同事默认路径。缺 token 时提示控制台：https://account-devops.aliyun.com/settings/personalAccessToken 并打印模块权限清单

## 风险与确认

| Risk | 行为 |
|------|------|
| `read` | 可直接执行 |
| `write` | 先确认用户意图；支持时先 `--dry-run` |
| `high-risk-write` | **必须**用户显式同意后再加 `--yes`；缺省时 exit **10** |

高风险缺 `--yes` 时 stderr 形如：

```json
{
  "ok": false,
  "error": {
    "type": "confirmation",
    "subtype": "confirmation_required",
    "message": "...",
    "hint": "add --yes to confirm",
    "risk": "high-risk-write",
    "action": "codeup mrs create"
  }
}
```

流程：识别 exit 10 → **向用户展示 action/risk/关键参数并等待同意** → 同意后再把 `--yes` 追加到原 argv 重试。**禁止**静默加 `--yes`。

`--dry-run` 只预览请求（URL/body），不触发确认门禁、不发写请求。

## 自更新

```bash
yunxiao update --check          # 仅检查；有新版本则 exit 2
yunxiao update                  # TTY：确认后替换本地二进制，并刷新同目录 skills/、profiles/
yunxiao update --yes            # 非交互直接更新（脚本/CI）
```

其他命令偶尔在 **stderr** 打印中文提示（最多每 24h 一次网络检查）：`发现新版本 yunxiao：x → y。运行：yunxiao update`。默认的 `--format json` 也会提示（只写 stderr，stdout 的 JSON 不变）。跳过：`update`/`self-update`/`completion`。关闭：`YUNXIAO_UPDATE_CHECK=0`。**禁止**静默加 `--yes`。

## Reference

- 输出与确认细节 → [`references/output-and-risk.md`](references/output-and-risk.md)


## Browse console

- `yunxiao browse pipeline|workitem|mr|repo|url` — open console; `--print-only` for CI/Agent. `browse workitem --serial` prints `serial_url` (`/projex/{seg}/{SERIAL}#`, #400); `--id` keeps `#openWorkitemIdentifier=`. Missing `--category` defaults path seg to `req`.
- Migration from gh/yx: `docs/wiki/00-process/gh-yx-migration.md`.

## Alias

- `yunxiao alias set <name> <cmd> [args...]` — must not embed `--yes`/`-y`
- File: `~/.config/yunxiao/aliases.json`

> **Network (#47):** GETs retry transient transport errors; create/write network failures print check before retry: with a list/search command on the error — run that search before re-POSTing (do not blindly retry create).

## Agent 捕获 / 非 TTY (#76)

Agent 或管道捕获输出时请导出：

```bash
export YUNXIAO_NO_TUI=1
# 或
export NO_COLOR=1
export TERM=dumb
```

非 TTY stdout 时 CLI 也会自动禁用清屏/花哨终端控制，避免 ESC 清屏序列污染捕获流。
