Language: English | [中文](README.zh-CN.md)

# yunxiao-cli

Yunxiao (Alibaba Cloud DevOps) CLI redesigned like Feishu/Lark CLI: progressive discovery, `+shortcuts`, typed API commands, raw `api` escape hatch, risk gates, and agent skills.

CLI binary name: **`yunxiao`**.

## Human 30-second quickstart

1. Install: open [https://github.com/xiaoxiaolin0918/yunxiao-cli/releases/latest](https://github.com/xiaoxiaolin0918/yunxiao-cli/releases/latest), download the archive for your OS, put `yunxiao` on PATH.
2. Login: `yunxiao auth login --browser` (CI: `--token`).
3. Smoke: `yunxiao whoami` · `yunxiao doctor` · `yunxiao status` · `yunxiao codeup +open-mrs`.
4. Open console: `yunxiao browse pipeline --pipeline-id <id> --print-only`.
5. Completion: `yunxiao completion bash|zsh|powershell` (see [usage index](docs/wiki/01-usage/README.md)).

GitHub Releases is the only install channel. The npm wrapper (`sanzhi-yunxiao-cli`) is retired: private npm registries froze it at old versions and left machines without the `update` command (#115).

Writes: `--dry-run` first; high-risk needs `--yes` after confirmation.

More: [docs/wiki/01-usage/README.md](docs/wiki/01-usage/README.md) · migrate from gh/`yx`: [docs/wiki/00-process/gh-yx-migration.md](docs/wiki/00-process/gh-yx-migration.md)

---

## For AI agents

Paste the following into an AI agent (install → auth → skills → list projects read-only → user picks a project → **local-only** profile init):

```text
Install and init yunxiao CLI with a LOCAL profile:

1) Install from GitHub Releases (primary):
   https://github.com/xiaoxiaolin0918/yunxiao-cli/releases/latest
   Download the archive for the user's OS/arch, extract, put `yunxiao` on PATH.
   yunxiao --version   # should match GitHub latest Release

2) Auth — prefer browser OAuth; use PAT only for CI/headless (never print/paste raw tokens into chat):
   Recommended: yunxiao auth login --browser
   WARNING: OAuth consent = full account API capability (no module scopes; broader than fine-grained PAT).
   After login: yunxiao auth probe-oauth
   Note: oat- tokens are short-lived (~1 day). Login success prints the human-readable
   expiry (expires_at_local) + renew command; `auth status` / `doctor` warn when <24h
   remains and no refresh_token is stored — renew via yunxiao auth login --browser (#122).
   Silent refresh when refresh_token is stored (or: yunxiao auth refresh [--dry-run]); on failure re-run auth login --browser. Logout: yunxiao auth logout clears that slot access+refresh (= other CLIs' logout --forget; no separate --forget / no OS password store). doctor exposes can_refresh (baseline can_auto_login equivalent).
   PAT fallback:
     Console: https://account-devops.aliyun.com/settings/personalAccessToken
     Help: https://help.aliyun.com/zh/yunxiao/user-guide/personal-access-token
     yunxiao auth login --token "<PAT>"
   yunxiao whoami && yunxiao doctor && yunxiao auth status

3) yunxiao skills install

4) Read-only: yunxiao project list — ask the user to pick a project/space_id

5) Init a LOCAL profile under ~/.config/yunxiao/profiles/:
   Prefer: yunxiao +onboard
   Or: yunxiao +onboard --space-id <id> --profile <name>

6) export YUNXIAO_PROFILE=<name> ; yunxiao profile show ; yunxiao profile doctor ; yunxiao doctor

7) Risk: --dry-run before writes; high-risk needs user confirm then --yes; long JSON via --data-file.
```

## Quick start

```bash
# 1) Install from GitHub Releases (primary)
#    https://github.com/xiaoxiaolin0918/yunxiao-cli/releases/latest
#    Download the archive for your OS/arch, extract, put `yunxiao` on PATH.
yunxiao --version   # should match GitHub latest Release

yunxiao auth login --browser    # or: yunxiao auth login --token "<PAT>"
yunxiao auth probe-oauth         # after browser login
yunxiao whoami && yunxiao doctor

yunxiao organization +whoami
yunxiao pipeline list
yunxiao codeup repos list
```

Start writes with `--dry-run`, confirm high-risk writes before adding `--yes`, and use `--data-file ./body.json` for long JSON. Install companion skills with `yunxiao skills install` (wizard supports multiple selections; or `--skill ...`).

## CLI vs MCP

| Aspect | `yunxiao-cli` | Yunxiao/Alibaba Cloud DevOps MCP |
|--------|---------------|----------------------------------|
| Form factor | Local command-line executable | MCP server exposing tools to an MCP client |
| Typical use | Scripts, CI, terminals, and copy-paste commands | Conversational workflows in an IDE or chat agent |
| Install | Download a release binary or build from source; install skills separately when needed | Configure the MCP server in an MCP-capable client |
| Auth | CLI profiles, environment variables, PAT, or browser OAuth | Credentials and authorization are managed through the MCP server/client setup |
| Discovery | `--help`, `schema`, typed commands, `+shortcuts`, and companion skills | Tool catalog and input schemas surfaced by the MCP client |
| Output | stdout/stderr, structured JSON, exit codes, and shell filters such as `--jq` | Structured tool results rendered by the client |
| Write safety | Explicit `--dry-run`; high-risk writes require `--yes` after confirmation | Depends on the tool and MCP client confirmation controls rather than universal CLI flags |
| Reproducibility | Commands can be copied, versioned, scripted, and audited | Calls depend more on client context and settings, so auditability and reproducibility are typically weaker |
| IDE dependency | None | Requires an MCP-capable IDE, agent, or other client |

Use the CLI for scripts, CI, and copy-paste commands; use MCP for chat in an IDE; many teams use both.

**Weekly quality / date-window reports** (date range → Req/Bug → JSON → scripts): prefer the typed CLI (`workitem search` with `--created-after` / `--created-before`, `--updated-*`, `--finish-*`, plus `--status` / `--status-stage`, `--all` to follow pages, and opt-in `--as-items` for `{items, pagination}` in `data`). Use MCP chat only as a fallback when you are already in an IDE agent. Filtering by `finishTime` via conditions may work; oapi SearchWorkitems / get responses omit `finishTime` (schemas list `gmtCreate` / `gmtModified` / `updateStatusAt`) — the CLI does **not** invent or enrich `finishTime` from `updateStatusAt`. OpenAPI `perPage` max is 200: use `meta.total` / `has_more` / `--all`, not `len(data)`. Server-side date conditions may still return out-of-window rows — client-filter on `gmtCreate` / `gmtModified` / `customFieldValues` as needed. Typed `workitem search` and raw `api POST …/workitems:search` are **read** (no `--yes`). Raw `api` bodies that pass MCP-like `createdAfter` / `updatedAfter` / `finishTimeAfter` (etc.) at top level are normalized into official `conditions` (see `meta.request`).

### MCP → CLI mapping (weekly / discovery)

| MCP-style intent | CLI |
|------------------|-----|
| `search_workitems` + `createdAfter` / `createdBefore` | `yunxiao workitem search --created-after … --created-before …` (+ `--all`, optional `--as-items`) |
| same for updated / finish windows | `--updated-after/before`, `--finish-after/before` |
| work item comments | `yunxiao workitem comments list --id <id>` |
| list orgs / projects (spaces) | `yunxiao organization list`, `yunxiao project list` |
| inspect search params | `yunxiao schema workitem.search` |
| `finishTime` on response | **Gap:** filter may work; oapi search/get responses usually omit `finishTime` |

### Agent / scripts on Windows

**Prefer `*-file`; beware inline Chinese and complex `--jq` (#370).** On Windows PowerShell, put Chinese subjects/descriptions/comments/custom-fields in UTF-8 files (`--subject-file` / `--title-file` / `--description-file` / `--content-file` / `--custom-fields-file`; BOM stripped). Avoid complex inline `--jq` (nested braces/quotes often break before the CLI sees them)—omit `--jq` and filter with Node/Python, or pipe to external `jq`. When `--jq` fails, stderr carries `error.subtype=jq_failed` plus an actionable `hint`. Details: [windows-shell-hints.md](docs/wiki/01-usage/windows-shell-hints.md). `yunxiao doctor` on Windows sets `meta.windows_shell_hint`.

Prefer **Node or Python subprocess** (capture stdout as a Buffer/bytes, then `JSON.parse`) over PowerShell `>` redirects when consuming CLI JSON — redirects can alter encoding and break parsers. Use `yunxiao doctor` to print the resolved executable path and active profile (`organization_id`, `space_id`).

**git-bash / MSYS path mangling (#117):** MSYS rewrites arguments that start with `/` into Windows paths before the CLI sees them, so `yunxiao api GET "/oapi/v1/platform/user"` can arrive as `C:/Program Files/Git/oapi/v1/platform/user`. The CLI detects this shape, restores `/oapi/...` automatically and prints a `note:` line on stderr (`YUNXIAO_API_NO_UNMANGLE=1` disables it; the `//oapi/...` double-slash escape is collapsed too). When a restore is not possible, non-JSON (HTML) responses surface as `error.subtype=non_json_response` with the final request URL, HTTP status, content-type and a short body preview — check `error.details.url` for a `<drive>:/` segment. Shell-side workarounds: `MSYS_NO_PATHCONV=1`, `MSYS2_ARG_CONV_EXCL='*'`, or quote a double slash (`//oapi/v1/...`).

For AI agents, the CLI workflow is Agent paste followed by `yunxiao …`; the MCP workflow is tool-based. MCP reduces command memorization, but it often provides weaker auditability and reproducibility than the CLI.

## Install

**Recommended — [GitHub Releases](https://github.com/xiaoxiaolin0918/yunxiao-cli/releases/latest):**

Download the archive for your OS/arch, extract it, and add the `yunxiao` binary to `PATH`.

**Windows (PowerShell):**

```powershell
# from a clone, or download install.ps1 from the repo
irm https://raw.githubusercontent.com/xiaoxiaolin0918/yunxiao-cli/main/install.ps1 | iex
# or pinned:
# .\install.ps1 -Version 0.16.40
```

Installs into `%USERPROFILE%\.local\bin` (plus `skills/` / `profiles/` when present) and prepends that dir to the user `PATH`. Later upgrades: `yunxiao update --yes`.


```bash
yunxiao --version   # should match GitHub latest Release
```

This project is maintained on **GitHub only** (`xiaoxiaolin0918/yunxiao-cli`; the old `sliverTwo/yunxiao-cli` name relies on GitHub's redirect).

**From source (secondary):**

```bash
make build                 # produces ./yunxiao (injects Version via -ldflags)
# or (without ldflags, Version falls back to the package default in internal/version/version.go)
go build -o yunxiao .
# pin version explicitly:
# go build -ldflags "-X github.com/yunxiao-cli/yunxiao/internal/version.Version=<release>" -o yunxiao .
make install               # installs to ~/.local/bin/yunxiao
# or
go install github.com/yunxiao-cli/yunxiao@latest   # when published
```

Requires Go 1.24.4+. `make build` / `make ci` set `-ldflags -X …version.Version=$(VERSION)` (`VERSION` defaults to `git describe` or the `internal/version` package default).

**Known limitation:** `go install` / a lone binary does **not** ship the repo `skills/` tree, so `yunxiao skills list|read|install` will not find skills unless you run from a source checkout (or an installer that extracts `skills/`), or copy/`npx skills add` the tree. Prefer `make build` from a checkout, then `yunxiao skills install`, for skills-aware workflows.


## Update
See also [docs/smoke-checklist.md](docs/smoke-checklist.md) for a post-release play-sandbox smoke list.


Releases iterate quickly — use `yunxiao update` to upgrade. The CLI may also print a short **stderr** hint when a newer GitHub Release exists (at most one network check per 24h, cached under `~/.config/yunxiao/update_check.json`). The hint is printed for every `--format`, including the default `--format json`, because it goes to stderr and stdout (the JSON envelope) is unchanged. Hints are skipped for `update` / `self-update` / `completion` and when disabled via env. Scripts or CI that collect stderr and do not want this line can set `YUNXIAO_UPDATE_CHECK=0`. Check failures never block or fail your command; nothing is auto-downloaded.

The hint itself is printed in Chinese, for example: `发现新版本 yunxiao：0.16.28 → 0.16.29。运行：yunxiao update`.

**Binary (GitHub Releases) — recommended:**

```bash
yunxiao update --check     # report only; exit 2 if a newer release exists (CI/Agent-friendly)
yunxiao update             # TTY: confirm before replacing this binary
yunxiao update --yes       # non-interactive apply (scripts)
# alias: yunxiao self-update
```

`yunxiao update` downloads the matching platform archive from [GitHub Releases](https://github.com/xiaoxiaolin0918/yunxiao-cli/releases) (`yunxiao-cli-<ver>-<os>-<arch>.tar.gz|.zip`), verifies SHA-256 when `checksums.txt` is present, replaces the running binary (write-beside then rename; on Windows you may need to restart the process if `--version` still shows the old build), and refreshes `skills/` and `profiles/` next to that binary when present in the archive (full directory replace so `yunxiao skills list|install` tracks the new version). Gate: `--dry-run` / `--check` never writes; applying requires TTY confirm or `--yes`.

Optional doctor probe (still opt-in; no download):

```bash
yunxiao doctor --check-update
```

Disable opportunistic hints and doctor `--check-update`:

Maintainers: `python scripts/bump_release.py <new> --notes "..."` (rewrites `version.go`, `cli.manifest.json`, bilingual Changelog, and a wiki stub; `--commit --tag` is local only; push the tag to trigger `release.yml`).


```bash
export YUNXIAO_UPDATE_CHECK=0   # also: false | off | no
```

Download source overrides: `YUNXIAO_CLI_GITHUB_REPO`, `YUNXIAO_CLI_DOWNLOAD_BASE`.

## Auth

1. Create a Personal Access Token in the Yunxiao console (primary):  
   https://account-devops.aliyun.com/settings/personalAccessToken  
   Help: https://help.aliyun.com/zh/yunxiao/user-guide/personal-access-token

   Recommended module checkboxes for this CLI: Organization/members **read**; Projex/Codeup/Flow **read+write** (or read-only if preferred); Packages/Testhub/AppStack as needed. Token name tip: `yunxiao-cli`.
2. Prefer env (CI / shells):

```bash
export YUNXIAO_ACCESS_TOKEN="<PAT>"
# optional
export YUNXIAO_ORGANIZATION_ID="<orgId>"
export YUNXIAO_API_BASE_URL="https://openapi-rdc.aliyuncs.com"   # default
export YUNXIAO_EDITION="central"   # or region
```

Or store in config (`~/.config/yunxiao/config.json`, mode 0600):

```bash
yunxiao auth login --token "<PAT>"
yunxiao auth status
yunxiao whoami
yunxiao doctor
```

Token precedence (highest first): `YUNXIAO_ACCESS_TOKEN` env → `~/.config/yunxiao/credentials.json` (last successful `auth login`, browser or token) → active profile `access_token` → legacy `config.json`. OAuth tokens live only in `credentials.json` (mode 0600), not in profile JSON. `yunxiao auth status` reports `token_source` / `token_kind` (`pat`|`oauth`) without printing raw tokens.
**Browser OAuth:** `yunxiao auth login --browser` (authorization code + PKCE + DCR via `/.well-known/oauth-authorization-server`). Consent = **full account API capability** (platform has no module scopes). CI/headless: keep `--token` / env. Probe gate: `yunxiao auth probe-oauth`. Does **not** use legacy `CreateOAuthToken`.


## Agent quickstart

```text
Browse:     yunxiao <domain> --help
Inspect:    yunxiao schema <id>          # e.g. codeup.mrs.create
Prefer:     +shortcuts over typed over raw api
Risk:       read | write | high-risk-write
            high-risk-write needs --yes after user confirms
Preview:    --dry-run   Filter: --jq '...'
```

## Agent Skills

Companion skills live under `skills/yunxiao-*` (each has `SKILL.md`):

| Skill | Use for |
|-------|---------|
| `yunxiao-shared` | Auth, config, doctor, JSON contract, `--dry-run` / `--yes` |
| `yunxiao-organization` | Orgs, members, departments, roles |
| `yunxiao-project` | Projex projects & work items |
| `yunxiao-codeup` | Repos, branches, files, MRs |
| `yunxiao-pipeline` | Flow pipelines, runs, jobs, YAML |
| `yunxiao-packages` | Artifact repositories & artifacts |
| `yunxiao-testhub` | Test plans, results, plan comments |
| `yunxiao-appstack` | Apps, change-orders, orchestrations, tags, variable groups |
| `yunxiao-zhiyi-ops` | Zhiyi-tenant ops: sprint/bug-create/transition/MR + profile (optional) |

**Install** (so AI tools can discover them; default dir `~/.agents/skills`):

```bash
# 1) Recommended — local CLI install (copy into ~/.agents/skills)
yunxiao skills install
yunxiao skills install --skill yunxiao-shared --skill yunxiao-codeup
yunxiao skills install --dir /custom/skills --dry-run
yunxiao skills install --symlink --force

# 2) Via skills CLI from a local checkout
npx skills add /path/to/yunxiao-cli -y -g

# 3) From GitHub (URL must end in .git)
npx skills add https://github.com/xiaoxiaolin0918/yunxiao-cli.git -y -g
```

Then restart / reload your AI tool so skills are picked up.

Inspect without installing:

```bash
yunxiao skills list
yunxiao skills path
yunxiao skills read yunxiao-shared
```

Contributors and AI agents editing this repo: see **[AGENTS.md](AGENTS.md)**.

## Examples by domain

Long JSON bodies: prefer `--data-file path.json` or `--data @path.json` (avoids shell quoting limits).


```bash
# organization
yunxiao organization +whoami
yunxiao organization list
yunxiao organization members search --query alice

# project / work items
yunxiao project list --name demo
yunxiao project labels list --space-id <id>   # id/name/color (#141)
yunxiao project +my-open-items
yunxiao project +created-by-me --status-stage 1,2
yunxiao search workitem --q login --category Bug   # #352 thin router; same as workitem search --subject
yunxiao workitem search --assigned-to self --category Req --priority <id>
yunxiao workitem search --category Req --created-after "2026-09-01 00:00:00" --created-before "2026-09-07 23:59:59"
yunxiao workitem search --category Bug --finish-after "2026-09-01 00:00:00" --finish-before "2026-09-07 23:59:59"
yunxiao workitem get --id <id>                 # brief (CLI >=0.16.34): key fields; status is only {id,displayName}
yunxiao workitem get --id <id> --full          # raw work item (status.name / nameEn / description / customFieldValues)
yunxiao workitem get --id <id> --fields subject,description,customFieldValues
YUNXIAO_WORKITEM_GET_VIEW=full yunxiao workitem get --id <id>   # compat switch: raw on old+new CLIs (old ignores env)
# compat (mixed CLI versions): try --full, fall back when flag unknown
yunxiao workitem get <id> --full 2>/dev/null || yunxiao workitem get <id>
yunxiao workitem comments list --id <id>
yunxiao workitem comment --id <id> --content "note" --dry-run
yunxiao workitem create --space-id <sid> --type-id <tid> --subject "title" --assigned-to self --dry-run
yunxiao workitem update --id <id> --assigned-to self --dry-run
yunxiao workitem +transition --id <id|serial> --to <alias|statusId> --dry-run
yunxiao workitem +transition --id <id> --to <alias> --fields '{"<fieldId>":"<value>"}' --yes
# +transition success prints a brief result (serialNumber, from_status→to_status displayNames,
# url, refresh_ok; item is a brief projection — same convention as create/get, #114);
# --full (or YUNXIAO_WORKITEM_GET_VIEW=full) returns the raw refreshed work item.
# Status-entry required fields are not in any OpenAPI config (fields only marks type-level
# required); if the PUT fails 400 "xx必填", the CLI maps the Chinese names back to fieldIds
# with a copy-paste --fields draft (error.subtype=transition_required_fields, #113).

# codeup
# --repo accepts: numeric id | profile alias | org[/group]/repo path (CLI URL-encodes it —
# pass plain slashes, not %2F) | bare repo name (resolved by one read-only search when
# unique in the org; #125). Register a stable alias once:
yunxiao profile repo-add zhiyi_doc sanzhi/zhiyi/zhiyi_doc --profile zhiyi
yunxiao codeup repos list
yunxiao codeup branches list --repo <repoId>
yunxiao codeup tags list --repo <repoId>
yunxiao codeup tags create --repo <repoId> --tag-name v1.0 --ref master --dry-run
yunxiao codeup protected-branches list --repo <repoId>
yunxiao codeup protected-branches create --repo <repoId> --branch master --allow-push-roles 40,30 --dry-run
yunxiao codeup files tree --repo <repoId> --ref master
yunxiao codeup commits list --repo <repoId> --ref master
yunxiao codeup files create --repo <id> --path a.txt --branch master --message "add" --content "hi" --dry-run
yunxiao codeup files delete --repo <id> --path a.txt --branch master --message "rm" --dry-run
yunxiao codeup mrs merge --repo <id> --local-id 1 --merge-type no-fast-forward --dry-run   # on API rejection: subtype merge_rejected + current_status/state_gap/suggested_actions + error.details.mr (#124/#127)
yunxiao codeup mrs merge --repo <id> --local-id 1 --merge-type no-fast-forward --dry-run
#        ^ merge prechecks the MR first (#130): status/conflict/mergeable + --merge-type vs the
#          repo's merge settings; unsupported type -> exit 1 merge_type_not_supported (no POST)
yunxiao codeup mrs close --repo <id> --local-id 1 --dry-run
yunxiao codeup mrs review --repo <id> --local-id 1 --opinion PASS --dry-run

yunxiao codeup mrs get --repo <id> --local-id 1
yunxiao codeup mrs list --state opened --source feat/x --repo <id> --all   # client-side branch filter, meta.filtered_by=client (#96)
yunxiao codeup mrs update --repo <id> --local-id 1 --unwip   # strip WIP: title prefix; --wip adds it; idempotent (#97)
yunxiao codeup mrs list --state opened --status UNDER_DEV   # client-side push-review status filter; items carry injected status/wip (#132)
yunxiao codeup mrs +push-review-status --repo <id>          # open MRs: status/wip/ahead/behind/mergeable/review (#132)
yunxiao codeup mrs get --repo <id> --local-id 1 --full    # raw object; default is the summary view
#   views (#130): default summary = brief + mergeable/conflictCheckStatus/checkList/reviewers
#   [{name, opinion}]; --brief minimal; --full raw; env YUNXIAO_MRS_GET_VIEW=full|summary|brief
yunxiao codeup mrs diffs --repo <id> --local-id 1   # per-item latest + meta.latest_patchset_biz_id (#94)
yunxiao codeup mrs comments list --repo <id> --local-id 1
yunxiao codeup mrs comments create --repo <id> --local-id 1 --content "LGTM" --dry-run   # GLOBAL: latest patchset by default (#93)
yunxiao codeup mrs labels list --repo <id> --local-id 1
yunxiao codeup mrs labels attach --repo <id> --local-id 1 --label-ids 1,2 --dry-run
yunxiao codeup mrs reopen --repo <id> --local-id 1 --dry-run
yunxiao codeup compare --repo <id> --from master --to feature
yunxiao pipeline job retry --pipeline-id <id> --run-id <r> --job-id <j> --dry-run
yunxiao pipeline job pass --pipeline-id <id> --run-id <r> --job-id <j> --dry-run
yunxiao pipeline job refuse --pipeline-id <id> --run-id <r> --job-id <j> --dry-run
yunxiao packages artifacts delete --repo-id <id> --repo-type GENERIC --id <aid> --dry-run
yunxiao workitem types list --space-id <sid>            # default: all categories merged, Bug included (#99)
yunxiao workitem types list --space-id <sid> --category Bug
yunxiao workitem statuses --space-id <sid> --type-id <tid>   # type status table + meta.default_status_id (#118)
yunxiao workitem create --space-id <sid> --type-id <tid> --subject "t" --assigned-to self --custom-fields '{"fid":"v"}' --dry-run
# create prechecks required fields first (one read GET, also under --dry-run): all missing fields in one error
# (error.details.missing[]: field_id / name / pass_via / options); --no-precheck skips it (#95). `+bug-create` reuses the same precheck (#107). `--priority` / list custom-fields accept display values (#126)
# a not-enabled type id errors with error.details.available_types (id/name/category) attached (#99)
yunxiao workitem relations list --id <id> --relation-type ASSOCIATED
yunxiao workitem relations create --id <id> --related-id <rid> --relation-type ASSOCIATED --dry-run
yunxiao workitem delete --id <id> --dry-run
yunxiao testhub results update --plan-id <p> --testcase-id <t> --status PASSED --dry-run
yunxiao testhub plan-comments list --plan-id <p> --testcase-id <t>
yunxiao appstack change-orders job-logs --app my-app --sn <sn> --job-sn <jsn>
yunxiao appstack orchestrations list --app my-app
yunxiao appstack change-orders create --app my-app --data '{...}' --dry-run
yunxiao appstack change-orders create --app my-app --data-file order.json --dry-run
yunxiao codeup +open-mrs
yunxiao codeup mrs create --repo <id> --source feat --target master --title "x" --dry-run
yunxiao codeup mrs create --repo <id> --source feat --target master --title "x" --yes   # after user OK

# pipeline
yunxiao pipeline list
yunxiao pipeline +status --pipeline-id <id>
yunxiao pipeline run list --pipeline-id <id>
yunxiao pipeline run latest --pipeline-id <id>
yunxiao pipeline +failed --pipeline-id <id>
yunxiao pipeline job log --pipeline-id <id> --run-id <rid> --job-id <jid>
yunxiao pipeline run trigger --pipeline-id <id> --branch master --dry-run
# Runtime vars belong in params.envs; prefer --params-file on Windows (#404)
yunxiao pipeline run trigger --pipeline-id <id> --branch master --params-file params.json --dry-run
yunxiao pipeline run cancel --pipeline-id <id> --run-id <rid> --dry-run

# packages (upload skipped — see Known gaps)
yunxiao packages repos list
yunxiao packages artifacts list --repo-id <id> --repo-type GENERIC

# testhub / appstack
yunxiao testhub plans list --project-id <id>
yunxiao testhub plans progress --plan-id <id>
yunxiao testhub plans create --name <n> --project-id <id> --manager <uid> --dry-run
yunxiao testhub plans add-cases --plan-id <id> --case-id <caseId> --dry-run
yunxiao appstack apps list
yunxiao appstack change-orders versions --app my-app
yunxiao appstack change-orders job-logs --app my-app --sn <sn> --job-sn <jsn>
yunxiao appstack orchestrations list --app my-app


# v0.7
yunxiao pipeline get --id <id>
yunxiao pipeline create --name ci --file ./pipeline.yaml --dry-run
yunxiao pipeline copy --id <src> --name <new> --dry-run
yunxiao pipeline update --id <id> --name ci --file ./pipeline.yaml --dry-run
yunxiao workitem attachments list --id <id>
yunxiao workitem attachments create --id <id> --file ./shot.png --dry-run
yunxiao appstack tags search --search demo
yunxiao appstack tags create --name t --color "#4676e5" --dry-run
yunxiao appstack tags bind --app my-app --tag-names t --dry-run
yunxiao appstack variable-groups list --app my-app
yunxiao appstack variable-groups revision --app my-app

# v0.8
yunxiao organization departments list
yunxiao organization roles list
yunxiao project get --id <id>
yunxiao sprint list --space-id <id>
yunxiao versions list --space-id <id>
yunxiao workitem fields --space-id <s> --type-id <t>
yunxiao pipeline service-connections list --type codeup
yunxiao pipeline host-groups list
yunxiao pipeline groups list
yunxiao pipeline groups pipelines --group-id 0
yunxiao pipeline groups move --pipeline-ids 1,2,3 --group-id <id> --dry-run
yunxiao pipeline flow-variable-groups list
yunxiao pipeline flow-variable-groups bind --pipeline-id <id> --id <vgId> --dry-run
yunxiao pipeline flow-variable-groups unbind --pipeline-id <id> --id <vgId> --dry-run
yunxiao codeup repos get --repo <id>
yunxiao codeup branches create --repo <id> --branch feat --ref master --dry-run
yunxiao appstack apps create --name demo --dry-run
yunxiao appstack change-requests list --app my-app
yunxiao appstack global-vars list
yunxiao testhub cases search --repo-id <id>
yunxiao testhub directories create --repo-id <id> --name folder --dry-run

# v0.9
yunxiao appstack release-workflows list --app my-app
yunxiao appstack release-workflows stage execute --app a --workflow-sn w --stage-sn s --dry-run
yunxiao appstack deploy machine-log --tunnel-id 1 --machine-sn sn
yunxiao appstack deploy add-hosts --instance n --host-sns a,b --dry-run
yunxiao pipeline vm-deploy get --pipeline-id p --deploy-id d
yunxiao pipeline vm-deploy stop --pipeline-id p --deploy-id d --dry-run
yunxiao pipeline resource-members create --resource-type pipeline --resource-id id --role-name viewer --user-id u --dry-run
yunxiao workitem efforts list --id <id>
yunxiao workitem efforts mine --start-date 2026-01-01 --end-date 2026-01-31
yunxiao workitem estimated-efforts create --id <id> --owner self --spent-time 4 --dry-run
yunxiao programs search --name demo
yunxiao codeup repos create --name my-repo --path my-repo --dry-run
# escape hatch
yunxiao api GET /oapi/v1/platform/user
yunxiao schema
```
```bash
yunxiao status                      # open work items + open MRs (pending gates with --pipeline-id)
yunxiao status --category Bug --repo <id>
yunxiao status --pipeline-id <id>   # also scan manual gates
```



## Profiles: play vs zhiyi (optional)
`yunxiao +onboard` creates a generic local profile from a chosen `space_id` under `~/.config/yunxiao/profiles/`.


Tenant-specific Projex constants live in a **profile JSON**, not hardcoded CLI defaults.
Profiles are **project-scoped** (`space_id`); discovered workitem graphs live under `workflows` keyed by **`type_id`**.
`workitem_defaults` (keyed by **`type_id`**) stores OpenAPI field defaults + create-required ids for create payloads; `workitem create`, `+bug-create` and the `+risk-create` / `+req-create` shortcuts (#128) apply those field defaults (priority/trackers/QA-owner/acceptance-owner, …) unless overridden by flags / `--custom-fields` or `--no-defaults`. `yunxiao profile doctor` reports which types have them and checks those field ids against live fields. `allowed_environments` / `allowed_modules` are **snapshots** of the live field options (they gate `+bug-create --environment` / `--module`); `profile doctor` diffs them against the live options and reports drift as `enum_stale_in_profile` / `enum_missing_in_profile` findings (#121) — keep them in sync or empty the list to disable the gate. Findings carry live status displayName/nameEn and field names; `--fix-suggest` (default on) adds alias backfill suggestions for live statuses missing from the profile, and `--write` applies those suggestions to the profile file (edges untouched; #120).

| Profile | Purpose |
|---------|---------|
| **zhiyi** | Zhiyi-oriented full field set (`module` / `environment` / `ExpCompletionTime` + rich `bug_transition_required`); optional |
| **play** | **Generic first** / sandbox·YXCLI regression — minimal `bug_create_fields` (priority + seriousLevel only); `bug_transition_required` = `{"100010":["80"]}` only; sandbox bug statuses |

```bash
yunxiao profile install-example play   # generic first; optional: install-example zhiyi
# placeholders only: edit org/space/type ids in the installed file, then refresh graphs
yunxiao profile path zhiyi              # -> ~/.config/yunxiao/profiles/zhiyi.json
export YUNXIAO_PROFILE=zhiyi            # or play (or pass --profile zhiyi per command)
# or set it once as the default for new shells (#130): precedence --profile > YUNXIAO_PROFILE > config default
yunxiao profile use zhiyi               # writes "profile" into ~/.config/yunxiao/config.json; --unset clears
yunxiao profile show
# Refresh the state graph. WRITES data: creates a probe workitem, moves it through states,
# and --cleanup deletes it. Real runs are gated (#412): only a YXCLI sandbox
# (serial_prefix=YXCLI, or profile name play with an empty prefix). --cleanup is required
# when the command creates the probe. --id needs --i-know-this-mutates-real-item (real
# status PUTs may reach a terminal status that cannot be reverted via CLI/API).
# A non-sandbox space (zhiyi / ZYPT) also needs --allow-non-sandbox; do not use that on production.
# --dry-run only prints the plan (offline); to write back, drop --dry-run and add --yes.
yunxiao workitem +explore-workflow --profile play --type-id <type-id> --category Bug --cleanup --write-profile --dry-run
yunxiao profile doctor                 # diff profile vs live fields/workflow + allowed_* enums (read);
                                       # findings carry live displayName/nameEn/fieldName + --fix-suggest (#120)
yunxiao profile doctor --write --dry-run  # preview backfilling suggested status ids into the profile
yunxiao profile doctor --write         # backfill bug_statuses[alias] + workflows[type].statuses (edges untouched)
yunxiao workitem get YXCLI-1         # zhiyi serials; play uses YXCLI-…
yunxiao sprint +current --dry-run
# Zhiyi full create:
yunxiao workitem +bug-create --title "title" --description "description" \
  --expected-completion 2026-09-20 --sprint <id> --dry-run
# Sandbox / non-Zhiyi (omit module/env/ExpCompletionTime):
yunxiao workitem +bug-create --profile play --title "title" --description "description" \
  --sprint <id> --dry-run
yunxiao workitem +bug-create --minimal --title "…" --description "…" --sprint <id> --dry-run
# Risk / Req shortcuts (#128): profile-mapped type id (risk_type_id / req_type_id or a
# unique category entry) + priority (alias / 显示值 / option id), #95 precheck, no sprint
# by default; --assignee resolves an organization member display name:
yunxiao workitem +risk-create --title "risk" --description "impact" --priority high --dry-run
yunxiao workitem +req-create --assignee "displayName" --title "req" --description "…" --dry-run
yunxiao workitem +bug-transition --id YXCLI-1 --to processing \
yunxiao workitem +bug-transition（BFS 无路时 direct_fallback / --direct，#123） --id YXCLI-1 --to processing \
  --plan-due-date 2026-09-20 --developer <uid> --dry-run
yunxiao workitem +explore-workflow --profile play --type-id <bug_type_id> --cleanup --dry-run
yunxiao workitem relations create --id <id> --related-id <rid> --relation-type ASSOCIATED --dry-run
# Codeup --content-file accepts cwd-relative or absolute paths
# codeup --repo aliases live in profile.repositories; register with
# `yunxiao profile repo-add <alias> <repo-id|org/repo-path|repo-name>` (#125)
yunxiao codeup files update --repo sandbox --path README.md --branch x \
  --message "…" --content-file /tmp/note.md --dry-run
yunxiao codeup mrs +create --repo iipmes_gy --source feat/x \
  --title "fix" --work-item YXCLI-1 --wip --dry-run
```

See skill `yunxiao-zhiyi-ops`, `profiles/zhiyi.example.json`, and `profiles/play.example.json`. Both examples are embedded in the binary and also ship inside the GitHub Release archives (next to the binary), so `install-example` works from any install; an on-disk `profiles/<name>.example.json` takes precedence (#92). The installed profile only has placeholders: fill org/space/type ids by editing the file (`yunxiao profile path <name>`) and refresh workflow graphs with `workitem +explore-workflow --profile play --cleanup --write-profile --yes` (writes: creates/moves/deletes a probe workitem. Real runs are gated, #412: YXCLI/play sandbox only; `--cleanup` is required for self-created probes; `--id` needs `--i-know-this-mutates-real-item` because a terminal status cannot be reverted via CLI/API; non-sandbox/ZYPT also needs `--allow-non-sandbox`. `--dry-run` only prints the plan — fully offline, zero API requests, #110); check with `yunxiao profile doctor` — its `unknown_in_profile` findings include live displayName/nameEn and `--fix-suggest` alias suggestions, and `--write` (after `--dry-run`) backfills them into the profile (#120).

**Usage constraints (wrapped, not gaps):** Topic / Risk types that do not enable the sprint field return `未启用此字段【迭代】` (sprint field not enabled) — omit `--sprint` (CLI surfaces a hint). Relation types that work: `ASSOCIATED`, `DEPEND_ON`; `RELATED` / `PARENT_SUB` often fail type constraints; Task parent via `--parent-id` on create.

## Risk / dry-run / --yes

| Level | Rule |
|-------|------|
| read | Safe to run |
| write | Confirm intent; use `--dry-run` when available |
| high-risk-write | Exit **10** + `confirmation_required` without `--yes`. Ask the user; only then append `--yes`. Never auto-confirm. |

## Build & test

```bash
make test
make build
./yunxiao --help
```


## Known gaps

**Auth / dual-surface:** personal-token **OAPI** still has no workitem comment delete/update (raw DELETE 404). CLI wraps AccessKey RPC instead: workitem comments delete / update (same ALIBABA_CLOUD_ACCESS_KEY_* as --include-aliyun-uid). See [docs/wiki/02-domains/workitem-comments-oapi-gaps.md](docs/wiki/02-domains/workitem-comments-oapi-gaps.md).

Surfaces intentionally **not** wrapped (use `yunxiao api` when you have a confirmed OpenAPI path):

| Gap | Reason |
|-----|--------|
| Packages **upload** / repo create-delete | Not clear in MCP `operations/packages` / no OpenAPI for upload |
| Codeup **blame**, **cherry-pick** | No solid OpenAPI confirmed — do not invent |
| Projex **Topic / Risk** type enable on a project | Org may define types; project must enable them in **project settings UI**. Create returns `工作项类型未启用！` (work item type not enabled); no OpenAPI to enable — CLI cannot enable Topic/Risk |
| MR label **detach** | No OpenAPI in MCP |
| AppStack full CR lifecycle beyond list/create surfaces already shipped | Expand only when MCP is unambiguous |
| Flow structured pipeline YAML generator (`createPipelineWithOptions`) | MCP helper only; CLI takes raw YAML `--file` |

v0.9 landed deferred clears: AppStack release-workflows + deploy host mutations, Flow VM deploy orders, Projex efforts/programs, Flow resource-member writes, Codeup `repos create` (high-risk).

## Development

```bash
make test && make build
make ci                 # go build -ldflags … ./... && go test ./... && go vet ./...
./scripts/ci.sh         # same checks, POSIX (local / any CI runner)
```

CI/CD is **GitHub Actions only** (this repo is maintained on GitHub, not mirrored to Codeup Flow):

- `.github/workflows/ci.yml` — CI on pushes to `main` and on pull requests with any base branch (incl. stacked PRs), on an `ubuntu-latest` + `windows-latest` matrix (#108/#109)
- `.github/workflows/release.yml` — build platform archives and publish a GitHub Release when a `v*` tag is pushed

See [AGENTS.md](AGENTS.md) for contributor / AI-agent conventions.


### Flow variable-group relations (#421)

`yunxiao pipeline create` and `pipeline copy` write YAML only and **do not** attach organization variable groups. After creating a pipeline, bind with the integer id from `flow-variable-groups list` / `get`:

```bash
yunxiao pipeline flow-variable-groups bind --pipeline-id <new> --id 37325,29044 --dry-run
yunxiao pipeline flow-variable-groups bind --pipeline-id <new> --id 37325,29044 --yes
yunxiao pipeline flow-variable-groups get --id 37325   # relatedPipelines should include the pipeline
yunxiao pipeline flow-variable-groups unbind --pipeline-id <id> --id 37325 --yes
```

Prefer `bind` for new pipelines. Encrypted variable values stay ciphertext; do not copy them into YAML `variables`.

### YAML variableGroups ids (#420)

`flow-variable-groups list` / `get` return an integer `id`. Official YAML docs say to put that id in `variableGroups`, but the platform currently rejects those ids and group names (`HTTP 400` / `1209300` 「不存在」). OpenAPI does not return the UI「变量组 ID」slug, so the CLI cannot invent a second YAML-usable id.

The integer `id` **is** the correct id for Add/DeletePipelineRelations. After `pipeline create` / `copy`, use `bind` as shown above (#421). If YAML `variables` has an empty same-named key (for example `NACOS_PASSWORD: ""`), it will mask the bound variable-group secret; the CLI warns on create/update when it can see those empty keys.

## Changelog

- **0.16.51** — fix: print the update hint on stderr for the default json output, and skip it for completion subcommands and shell completion (#446); extend the opportunistic update-hint timeout from 2s to 5s; feat: check GitHub and the Gitee mirror for the latest release and fall back to Gitee when downloading
- **0.16.50** — fix: mrs link / mrs update --work-item send decimal projectId when --repo is a path, no longer scientific notation (#443); mrs comments resolve/reopen send back the original content (#433); workitem relations create/delete resolve serials to internal ids (#430); dateTime custom fields on workitem create and +risk-create / +req-create (not +bug-create) are normalized to YYYY-MM-DD HH:MM:SS (Asia/Shanghai) (#431); --recent-days works on Windows by embedding tzdata (#432); redundant already-linked relation POST is reported as a note (#429); host-groups list url, --all pagination, local --ids filter, and get (#434); testhub plans list url includes the plan directory fragment (#423)
- **0.16.49** — fix: +bug-transition --dry-run required_fields is now an array of {fieldId,name,format,flag} objects (intentional break; required_field_ids and required_fields_compat remain) (#422); ResolveTypedCreatePriority accepts non-default display values such as 高 instead of sending them as option ids (#419); feat: pipeline flow-variable-groups bind|unbind (#421); docs: YAML variableGroups warns and adds error.hint when the platform rejects list/get integer ids or names (HTTP 400 / 1209300); create-then-bind remains the supported path, #420 stays open
- **0.16.48** — fix: +explore-workflow real writes default to the YXCLI sandbox; non-sandbox create-probe / --id / --write-profile are refused (#412); testhub links use TestHub console URLs, not logged-in white-screen or 404 Projex templates (#415); +bug-transition warns and prints a restore command if the platform changed assignedTo or other personnel fields (#414)
- **0.16.47** — mrs merge --ensure-approved aligns with the web approve-and-merge path (#408); surface push-review retarget gap and --target-branch (OpenAPI cannot retarget) (#407); mrs link --dry-run already-linked fields from extRelationRecords (#402); pipeline trigger runtime vars wrap into params.envs (#404); WorkBuddy/non-TTY bare auth URL (#394); workitem browse uses serial_url (#400); merge-type repo fallback and directory profile (#399); precheck mrs review when the current identity is the MR author (#395); yunxiao update hints YUNXIAO_CLI_DOWNLOAD_BASE when mirrors fail (#397); cli-manager manifest (#391 #392 #393); auth doctor honesty and invalid_grant refresh (#389); packages redact, types.space_id, request assignee self (#386 #385 #387)
- **0.16.46** — feat: per-profile credentials (#380); packages artifacts upload GENERIC/MAVEN (#379); dry-run rejects display names on user-typed transition fields (#378); member-resolve / serial_url / search subject-all+recent-days / status null refresh / mrs path projectId / Windows *-file+jq hints (#367 #371 #368 #369 #366 #370)
- **0.16.45** — fix: mrs get branches + strip null comment counts (#358); pipeline +status compact summary / --full (#359); workitem comments author normalize (#360); testhub cases create --assigned-to + customCode refresh (#357); testhub meta.url (#361)
- **0.16.44** — feat: `yunxiao pipeline copy` / `clone` — same-org get YAML + create; no CopyPipeline API; high-risk-write + `--dry-run` GET preview; YAML refs reused by ID (#356)
- **0.16.43** — `yunxiao search <type>` thin router (#352): workitem/issue, mr/mrs, repo/repos, case/cases, app-tag, pipeline; `--q`/`--query` maps to domain keyword flags; wiki + yx migration updated
- **0.16.42** — Neutralize +bug-create Zhiyi hard defaults: empty --module/--environment; send/gate only when set; play-first profile examples; neutral serials in docs/help.
- **0.16.41** — doctor/whoami silent OAuth refresh before /platform/user with auth_refresh + access_expired fields; new `yunxiao auth refresh [--dry-run]`; near-expiry hints prefer auth refresh when refresh_token present (#170); CSDN series outreach wiki outline (#169)
- **0.16.40** — `yunxiao update` also refreshes `skills/` and `profiles/` beside the binary (#160); Windows one-line install via `install.ps1` (#161); `scripts/bump_release.py` for version + bilingual Changelog + wiki stub (#162); play-sandbox smoke checklist (#163); Linux CI `go test -race` + `make test-race` / `make ci` (#164); read-only `yunxiao status` aggregating workitems / open MRs / optional pipeline gates (#165); `profile doctor --write` syncs `allowed_modules` / `allowed_environments` drift (#166); retired npm OIDC publish docs trimmed (#167)
- **0.16.39** — `codeup mrs merge`: when the API rejects a merge, best-effort GET of current MR attaches `subtype:"merge_rejected"` with `details.current_status` / `state_gap` / `suggested_actions` / `diagnose.source` / `mr` (status table aligned with #127); keeps #124/#130 gates and diagnose-failure pass-through (#157)
- **0.16.38** — Batch since v0.16.37: `+bug-create` reuses MissingRequired precheck (`--no-precheck` skip) (#107); workitem create resolves list/multiList option display values to option ids via the same precheck GET (#126); `+bug-transition` falls back to a direct PUT when BFS has no path (`--direct` forces it), errors distinguish no-edge vs platform rejection (#123); `workitem +risk-create` / `+req-create` profile-mapped shortcuts aligned with `+bug-create` (#128); codeup `--repo` accepts org[/group]/repo paths and bare names with unique auto-discovery + `profile repo-add` (#125); `project labels list|create` and `workitem search --labels` (#141); OAuth near-expiry reminder on `auth status` / `doctor` when <24h remains without refresh_token (#122); `profile doctor` diffs `allowed_*` snapshots vs live options (`enum_stale` / `enum_missing` fail) (#121); doctor findings carry live displayName/nameEn/fieldName + default `--fix-suggest` / `--write` backfill (#120); release archives ship `profiles/` example profiles next to the binary like `skills/` (#116)
- **0.16.37** — Batch: `codeup mrs list --source/--target` branch filters (client-side, `meta.filtered_by:"client"`; pair with `--all` to filter the full set) (#96); `codeup mrs update --wip/--unwip` idempotent title-prefix toggles, mutually exclusive with `--title` (#97); `workitem types list` merges all categories by default (`--category all`; explicit `--category <one>` keeps the old single-category query — the default output now includes Bug/Task/Risk/Topic types, each item tagged `category`) and create/`+bug-create` `工作项类型未启用` errors now carry `error.details.available_types[]{id,name,category}` (#99); new `workitem statuses` read command (status table projected from the type workflow, `default:true` on the default entry) (#118); `+explore-workflow` validates `--write-profile` before any request and `--dry-run` is fully offline (zero API calls, `plan.network_reads:0`; category resolves from the profile only — pass `--category` explicitly) (#110); `skills install` truthfully reports skipped existing skills (`installed_count`/`skipped_count`, `skipped[].reason:"exists"` + `--force` hint) (#119); CI runs on `windows-latest` too and the 3 Windows-only test failures are fixed (incl. a real `assertRelativePath` drive-root escape: `/etc/passwd`-style paths resolved outside cwd on Windows), `.gitattributes` enforces LF (#108); stacked PRs (base ≠ main) get CI again and superseded runs auto-cancel (#109); repo slug canonicalized to `xiaoxiaolin0918/yunxiao-cli` (update/self-update target + docs; the old `sliverTwo` name relies on GitHub redirect) and Makefile `VERSION` fallback derives from `internal/version` instead of a hardcoded number
- **0.16.36** — npm-publish: checkout checksums-refreshed ref (default `main`), not the release tag; verify package.json + checksums vs Release asset; optional `dry_run`; docs + `scripts/npm-publish-verify.sh` (#105)
- **0.16.35** — `profile install-example`: validate on-disk examples (reject empty/truncated/name-mismatch; fall back to embedded); drop cwd/`runtime.Caller` search dirs; raw hint URL pins `v<version>`; sync-profiles fails if repo `profiles/` missing; npm/profiles drift test (#104)
- **0.16.34** — **BREAKING (output):** `workitem get` prints a brief view by default (id/serialNumber/subject/status/`{id,displayName}` only/assignedTo/sprint/priority/workitemType/categoryId/gmtModified + `description_summary`; `meta.url` kept). `.data.status.name` / `nameEn` / `.data.description` / `.data.customFieldValues` need `--full` (or `YUNXIAO_WORKITEM_GET_VIEW=full`); CLI ≥0.16.34. Compat: `yunxiao workitem get X --full 2>/dev/null || yunxiao workitem get X`. After pull, refresh companion skills with `yunxiao skills install --force` (#98)
- **0.16.33** — workitem create: one-shot required-field precheck before POST (also dry-run); lists every missing field with field_id / options; `--no-precheck` (#95). **Compatibility:** (1) `--dry-run` now needs credentials + network (one GET) and exits 1 when required fields are missing; (2) a missing-field failure changes from the server's `type:"api"` 400 to `type:"cli"` + `subtype:"missing_required_fields"`; (3) one extra GET per create; (4) if the field config can't be read it degrades after at most 1 retry (backoff ≤1s, not the default ~90s GET retry policy) with a warning in `meta.precheck` plus one `warning:` line on stderr (the whole read is capped at 10s), and 401 fails; (5) `--no-precheck` restores the old behavior (use it offline); (6) root-level fields (subject, assignedTo, sprint, labels, …) count as filled only via their flags, so passing them inside `--custom-fields` does not count; (7) if the precheck was skipped and the POST then fails, `error.hint` includes `precheck skipped: <reason>`
- **0.16.32** — mrs diffs: marks the latest patchset (per-item `latest: true|false`, `meta.latest_patchset_biz_id` / `meta.latest_version_no`; same rule as #93; fields and order unchanged) (#94)
- **0.16.31** — mrs comments create: `--patchset-biz-id` optional for GLOBAL_COMMENT (defaults to latest MERGE_SOURCE patchset; dry-run `request.resolved`; INLINE still required); `--comment-type` is now validated (case-insensitive; invalid values error) (#93)
- **0.16.30** — npm package ships `profiles/*.example.json` and the binary embeds zhiyi/play examples, so `profile install-example` works from npm / GitHub Release installs (#92)
- **0.16.29** — workitem +bug-create `--title-file` / `--description-file` (UTF-8, BOM strip; Windows-safe Chinese; align #85) (#89)
- **0.16.28** — workitem create `--subject-file` / `--description-file` / `--custom-fields-file` (UTF-8, BOM strip; Windows-safe Chinese) (#85)
- **0.16.27** — dry-run classifies against hinted_edges when verified edges empty (#82); #81 confirms no CLI clear CSI, Configure gate enough
- **0.16.26** — non-TTY/`YUNXIAO_NO_TUI` clear-screen guard (#76); transition dry-run edges∪hinted validation (#75); `+bug-create --verifier` + serious-level synonym (#77)
- **0.16.25** — workitem comments delete|update via AccessKey RPC (OAPI still list/create only) (#71)
- **0.16.24** — document OAPI workitem comment delete/update gap; workitem comment --content-file UTF-8 (#69)
- **0.16.23** — +explore-workflow splits verified vs hinted edges; --custom-fields/--fields/--from  (edges = verified only; hinted separate) (#61)
- **0.16.22** — mrs update --repo <numeric id> rejects ids outside profile/org allowlist (#63)
- **0.16.21** — +explore-workflow resolves category from --type-id (auto-overrides default; errors on explicit mismatch) (#60)
- **0.16.20** — +transition --dry-run validates workflow edges when cached, otherwise marks skipped (#59).
- **0.16.19** — workitem create success keeps serialNumber/status (brief; re-GET when create returns null) (#62)
- **0.16.18** — mrs comments resolve/reopen (#56)
- **0.16.17** — `codeup mrs link|unlink` and `mrs update --work-item` for existing MRs (#54)
- **0.16.16** — write network failures include dedupe search hint; GET already retries transport errors (#47)
- **0.16.15** — bug-create alias validation; mrs get `--brief` + status→state; mrs update title/description; create brief output (#45–#46, #48–#51)
- **0.16.14** — `yunxiao alias` (no embedded `--yes`); command-docs CI check; npm/OIDC publish eval (#38–#40)
- **0.16.13** — `yunxiao browse` (pipeline/workitem/mr/repo/url, `--print-only`); human 30s README; usage index + gh/yx migration; completion docs (#34–#37)
- **0.16.12** — Codeup MR workItemIds as OpenAPI string + fail if link missing
- **0.16.11** — +pending --all-pipelines soft-fail meta; update --validate noop only when full YAML+name match; --check (#29/#30)
- **0.16.10** — pipeline queue observability: +queue, runner-groups, run meta.queue, 403 hints (#23)
- **0.16.9** — pipeline change safety: get --yaml, diff, update --validate, 1209300 details (#21)
- **0.16.8** — Codeup MR workItemIds precheck + list ignored-param WARNING (#24)
- **0.16.7** — Manual gate loop: `pipeline +pending`, `run watch`, `job pass|refuse --yes` / `+approve|+refuse` (#22)
- **0.16.6** — organization members list|search --include-aliyun-uid for ManualValidate Aliyun UIDs (#19)
- **0.16.5** — yunxiao codeup mrs reviewers add for existing MRs (#18)
- **0.16.4** — Chinese `update --help` + yunxiao-shared skill self-update (#15); `codeup mrs create --reviewer` (Fixes #16) + `+create` reviewerUserIds fix (#17)
- **0.16.3** — opportunistic update hint on CLI use (Chinese stderr, 24h cache, `YUNXIAO_UPDATE_CHECK=0`)
- **0.16.2** — workitem search date filters + `--all` + read-only `:search`; weekly followups (`--as-items`, doctor path, MCP mapping); `yunxiao update` / `self-update`
- **0.16.1** — Smoke fixes: `appstack apps list` sends required `pagination=keyset`; `workitem search` / `project +my-open-items` use profile `space_id` or clear CLI error; friendlier hint when `programs search` is blocked on non-Advanced orgs
- **0.16.0** — Browser OAuth (`auth login --browser` / `--dry-run`), `credentials.json` (0600), `auth probe-oauth` (O1 header gate), auto refresh for `token_kind=oauth`, For AI agents section prefers browser OAuth; PAT `--token` kept for CI
- **0.15.7** — `yunxiao +onboard` writes a **generic local** profile under `~/.config/yunxiao/profiles/` (TTY project pick or `--space-id`); README For AI agents prompts (EN + zh-CN); missing-token hints include PAT console URL + module permission checklist
- **0.15.6** — default newest-first for comment/activity/history-style lists (`--sort asc|desc`; invalid values rejected); comments sort by **create** time; activity/MR/runs/efforts prefer update/modified; client-side `--sort` is **page-local** when the list is paginated (`--all` sorts across collected pages)
- **0.15.5** — `--data-file` and `--data @file.json` for long JSON payloads (`api`, appstack, testhub, …)
- **0.15.2** — companion skills refresh for CLI 0.15.x (`has_more` / `meta.url` / `refresh_ok`); `client.ListAll` + `--all` on `pipeline list` & `codeup mrs list`; `scripts/flow-ci.sh` (Alibaba golang mirror + `GOPROXY=goproxy.cn`)
- **0.15.1** — B5 wave2: more cmds on `runRead`/`runJSONMutating` (workitem update/relations list; codeup writes; pipeline mutations + remaining reads; org/project/sprint/versions/packages/testhub/appstack/effort/programs reads + simple writes). Still custom: multipart attachments, cancel-reason soft-warn dry-run envelope, pipeline create/update YAML redaction preview, multi-step shortcuts (+transition/+bug*/+explore-workflow, MR create, testhub results fallback, sprint +bugs aggregate)
- **0.15.0** — structural: B5 `runRead`/`runJSONMutating` cmd helpers (partial migration); C1 split `workitem.go`; C2 precompiled date regex; C3 `Do` returns headers (lists use `Do`+`MetaWithPagination`); C4 ldflags Version injection
- **0.14.11** — pipeline/run responses include Flow console `url` (`meta.url`; list items) via `https://flow.aliyun.com/pipelines/{id}` and `.../builds/{runId}`
- **0.14.10** — A1: document accept of git-history residual (≤v0.14.5 example IDs); D1: Retry-After sleep capped at 30s; C5: README duplicate EN examples cleaned; note `go install` vs skills-tree discovery
- **0.14.9** — B1: HTTP client `context.Context` + GET/HEAD retry (429/5xx/network, Retry-After); P2: `has_more` via total/page/per_page; more lists use MetaWithPagination
- **0.14.8** — cobra Execute→exit 10 E2E; `refreshAfterTransition` + warning/`refresh_ok` unit tests; list `meta.has_more`/`total`/`page` via MetaWithPagination (MR list wired)
- **0.14.7** — help/skills sanitize real IDs to placeholders; B3 Write/gate contract tests + PostMultipart httptest; transition `refresh_ok` in success JSON
- **0.14.6** — sanitize example profiles (placeholders only); `go mod tidy`; `make ci` / `scripts/ci.sh`; transition refresh-fail stderr warning
- **0.14.4** — workitem/MR responses include clickable `url` (`meta.url`; list items get `url`); builders in `internal/zhiyi`
- **0.14.3** — optional per-profile `access_token`; token precedence env > profile > config; `auth status` / doctor report `token_source`
- **0.14.2** — `workitem create` / `+bug-create` apply profile `workitem_defaults` (priority/trackers/QA-owner/acceptance-owner) unless overridden or `--no-defaults`
- **0.14.1** — `workitem_defaults` in profiles (per-`type_id` field defaults + create_required); `profile doctor` reports/verifies them
- **0.14.0** — Sandbox-accurate `play` profile; `+bug-create --minimal` / omit disabled fields; `profile doctor`; relation-type docs (`ASSOCIATED`/`DEPEND_ON`); sprint/field-not-enabled hints; `--content-file` absolute paths
- **0.13.1** — Codeup `--repo` alias resolution for branches/files/commits/compare/mrs/repos (reuse `resolveCodeupRepo`)
- **0.13.0** — `workitem +transition` (any type via `workflows`); Codeup `tags` + `protected-branches`; Topic/Risk enable is UI-only
- **0.12.1** — profiles store per-`type_id` `workflows`; `--write-profile` fills that map (legacy `bug_*` kept for Bug)
- **0.12.0** — `workitem +explore-workflow` auto-discovers status transition graphs; profile `--write-profile` merge
- **0.11.0** — Zhiyi `sprint +current`, `workitem +bug-create`, `codeup mrs +create`; profile repos/create-fields
- **0.10.0** — Zhiyi tenant profile; ZYPT workitem get; `workitem +bug-transition`; skill `yunxiao-zhiyi-ops`
- **0.9.1** — `yunxiao skills install`; AGENTS.md; README skills install docs
- **0.9.0** — AppStack RW + deploy; Flow vm-deploy + resource-members write; efforts/programs; repos create
- **0.8.0** — org dept/roles; sprint/versions; Flow SC/HG/VG/RM list; codeup repos/branches; AppStack apps/CR/global-vars; testhub cases
- **0.7.0** — pipeline YAML get/create/update; AppStack tags + variable-groups; workitem attachments
- **0.6.0** — MR comments/labels; pipeline pass/refuse; testhub results; workitem relations; AppStack job-logs

## License

MIT — see [LICENSE](LICENSE).
