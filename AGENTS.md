# AGENTS.md — Yunxiao CLI

Practical rules for humans and AI agents working on **yunxiao-cli** (阿里云云效 CLI, Feishu-style progressive discovery).

## Purpose
- Bot handoff / migration revival packs live on the Windows machine at `D:\ai\grok-bot\yunxiao-cli\` (`HANDOFF.md` / `AGENT.md`; not in this git repo).
- Migrating from GitHub CLI or public npm `yx`? See [docs/wiki/00-process/gh-yx-migration.md](docs/wiki/00-process/gh-yx-migration.md).
- npm channel is RETIRED (#115): GitHub Releases is the only install channel; see [docs/wiki/00-process/npm-oidc-publish.md](docs/wiki/00-process/npm-oidc-publish.md) for the short retired notice (not a publish runbook).

- CLI binary: `yunxiao` — DevOps API client for Yunxiao (organization, Projex, Codeup, Flow, Packages, Testhub, AppStack).
- Designed for **humans + AI agents**: progressive discovery, risk gates, stable JSON envelopes.
- Prefer loading skill `yunxiao-shared` first, then domain skills as needed.

## Build & run

After changing the command surface or install docs, run `python scripts/check_command_docs.py` (also in CI).


```bash

# Go version: see go.mod (currently go 1.24.x; treat as minimum)
make build          # -> ./yunxiao (ldflags Version)
go build -o yunxiao .  # fallback default Version without ldflags
make test           # go test ./...
./yunxiao --version # 0.16.40+
```

Do **not** assume a published `go install` path works in every environment yet; local `make build` is the source of truth for this checkout. GitHub Releases is the only install channel (npm wrapper retired, #115).

## Recent (0.16.40 / #170)

- **#170 auth refresh path**: `doctor` / `whoami` use the same silent OAuth refresh as business commands (`mustClient` / ~5min skew). Outcomes surface as `auth_refresh`: `not_needed` | `skipped` | `refreshed` | `refresh_failed`. New command: `yunxiao auth refresh` (optional `--dry-run`).
- **0.16.40**: `yunxiao update` also refreshes sibling `skills/` + `profiles/` (#160); Windows one-line `install.ps1` (#161); `scripts/bump_release.py` for version + bilingual changelog + wiki stub (#162).
- **0.16.37–0.16.39**: merge-reject diagnostics, CI/docs hardening, wiki changelog catch-up (see README / `docs/wiki/changelog/`).
- Releases: GitHub Releases only (npm wrapper retired, #115). Default `version.Version` follows the bump script / ldflags on tagged builds.

## Prior (0.15.3 → 0.15.2)


- Companion skills refresh (shared 1.1.0, pipeline 1.1.0, project 1.2.0, codeup 1.1.0, yunxiao-zhiyi-ops 1.3.0; light-touch appstack/organization/packages/testhub 1.0.1): document list `meta.has_more`/`total`/`page`/`pagination`, common `meta.url`, transition `refresh_ok`, Flow console URLs, pipeline run examples + `--yes` on trigger, MR per-item `url`, relations enrich, `--cancel-reason`.
- `client.ListAll` (cap 50 pages) + unit tests; wired `--all` on `pipeline list` and `codeup mrs list`. Available for other callers.
- `scripts/flow-ci.sh`: install Go from `mirrors.aliyun.com/golang`, default `GOPROXY=goproxy.cn` — for Flow public runners / parent `pipeline update`.

## Prior (0.15.1)


- B5 wave2 (0.15.1): broader migration onto `runRead` / `runJSONMutating` — workitem update (+cancel-reason soft-warn dry-run preserved) & relations list enrich via after-hook; codeup files/branches/tags/protected-branches/mrs writes; pipeline trigger/cancel/job/flow-vg; org/project/sprint/versions/packages/testhub/appstack(+rw/deploy)/effort/programs/vm-deploy reads + simple writes. Still hand-rolled: attachments multipart, pipeline create/update (YAML dry-run redaction), MR create multi-step, workitem +shortcuts, testhub results fallback, sprint aggregate, `api` raw.
- B5 (0.15.0): helpers landed; initial workitem typed subset, codeup list/get, pipeline list/get migrated.
- C1: split `cmd/workitem.go` into `workitem_{search,get,comments,create,update,relations,attachments,meta,register}.go` (same package).
- C2: `expectedCompletionDateRe` precompiled in `workitem_bug_create.go`.
- C3: `client.Do` returns `(http.Header, error)`; typed Get/Post/… stay error-only; pagination call sites use `Do` + `MetaWithPagination` (DoRaw kept for status).
- C4: `version.Version` is a `var` default `"0.15.3"`; `make build`/`ci`/`scripts/ci.sh` inject via `-ldflags -X …Version=`.

## Prior (0.14.11)

- Pipeline/run responses attach Flow console `meta.url` / item `url` via `flow.aliyun.com` (`PipelineURL` / `PipelineRunURL` in `internal/zhiyi`).

## Prior (0.14.10)

- A1: accept git-history residual — commits ≤ v0.14.5 may contain old tenant org/space/status-machine IDs in example profiles; current tree is placeholderized; residual assessed acceptable (no `git filter-repo` rewrite).
- D1: `Retry-After` sleep capped at **30s** in `backoffDuration` (e.g. `86400` → sleep 30s); unit test locks the cap.
- C5: README duplicate EN examples removed; document `go install` vs skills-tree discovery limitation.

## Prior (0.14.9)

- B1: HTTP client methods take `context.Context` (`Get`/`Put`/`Post`/`Delete`/`Do`/`DoRaw`/`PostMultipart` + path builders); cmd call sites pass `cmd.Context()`.
- B1: idempotent GET/HEAD retry (up to 3 retries) on 429/5xx/network errors with exponential backoff; respects `Retry-After`; POST/PUT/DELETE not retried.
- P2: `has_more` also inferred from `page*per_page < total` (and total_pages) when `x-next-page` is omitted.
- P2: more list commands wired through `MetaWithPagination` (repos/branches/tags, sprints, versions, hostGroups, variableGroups, org departments, appstack change-orders/logs/executions).

## Prior (0.14.8)

- B3 E2E: cobra `Execute` high-risk path without `--yes` → exit 10 + `confirmation_required` (test intercepts `processExit`).
- B4: `refreshAfterTransition` helper; unit tests lock stderr warning + `refresh_ok` true/false on success path.
- B2: list envelope `meta` exposes `has_more` / `total` / `page` via `MetaWithPagination` (MR list now uses it); ListAll shipped in 0.15.2 (`--all` on pipeline list / codeup mrs list).

## Prior (0.14.7)

- Help/skills: copy-paste examples use `<type-id>` / `<repo-id>` placeholders (no real tenant IDs).
- B3: Write vs HighRiskWrite gate contracts locked in tests; PostMultipart error redaction httptest.
- Transition success JSON includes `refresh_ok` (stderr warning unchanged on refresh miss).

## Three-layer command model

Prefer in this order:

1. **`+shortcuts`** — high-level tasks (`yunxiao project +my-open-items`, `yunxiao codeup +open-mrs`, …)
2. **Typed domain commands** — one OpenAPI-shaped method (`yunxiao codeup mrs list --state opened`)
3. **`yunxiao api`** — raw escape hatch (`yunxiao api GET /oapi/v1/platform/user`)

Never invent endpoints. If a typed command does not exist, use `yunxiao api` only with a confirmed OpenAPI path, or skip.

## Progressive discovery

| Do | Don't |
|----|--------|
| `yunxiao --help` / `yunxiao <domain> --help` | Dump every flag/tool into context |
| `yunxiao schema <id>` (e.g. `codeup.mrs.create`) | Guess required params |
| `yunxiao skills list` / `skills read <name>` | Paste entire skill trees unless needed |
| Start from `yunxiao-shared` | Load all skills up front |

## Risk gates

Each mutating command documents risk in `--help` Long:

| Level | Behavior |
|-------|----------|
| `read` | Safe to run |
| `write` | Confirm intent; prefer `--dry-run` first |
| `high-risk-write` | Needs **user confirmation**, then retry with `--yes`. Without `--yes`: exit **10**, stderr `confirmation_required`. **Never** silently add `--yes`. |

Global `--dry-run` previews without executing (API or local write previews).

## JSON contract

- Success: stdout JSON with **`ok == true`** (and `data` / optional `meta`).
- Errors: stderr JSON with `ok == false` and `error` object.
- Dry-run success: `ok == true` and `dry_run == true` (request/preview payload).
- **Do not** treat Yunxiao OpenAPI body field `code == 0` as the CLI success signal — use the CLI envelope `ok`.
- `workitem get` prints a **brief view by default** (0.16.34+, #98): id/serialNumber/subject/status/assignedTo/verifier/sprint/priority/workitemType/categoryId/gmtModified + `description_summary` (`verifier` only when present); `--full` = raw object (old output), `--fields a,b,c` = top-level projection (GetWorkitem keys missing on the item → `null` + `meta.absent_fields`; truly unknown names → `error.subtype=unknown_fields`). Use `--full` when you need description / customFieldValues. Scripts that must run on CLIs before and after 0.16.34 set `YUNXIAO_WORKITEM_GET_VIEW=full` (old CLIs ignore it; flag > env > default).
- `workitem +bug-transition` does not write `assignedTo`. After a successful refresh it diffs `assignedTo` / `verifier` / developer / responsible person and warns when a field changed, with a restore command `yunxiao workitem update --id <id> --assigned-to <original uid>` (#414). Brief output includes `assignedTo` / `verifier` when present (omits empty values).
- `+bug-transition --dry-run` (#422, breaking): `required_fields` is now an object array `{fieldId,name,format,flag}`, not a bare fieldId string array. Scripts that parsed the old string array must read `required_field_ids` (still a bare id list). When that list is present the dry-run request also includes `required_fields_compat`.
- Workitem get/create/update (and transition shortcuts) include **`meta.url`** (Projex web link) plus `serial_number` / `resolved_id` when known. Shortcut composed results (e.g. `+bug-create`) also expose top-level `url`.
- Codeup MR get/create/`+create` set **`meta.url`**; list / `+open-mrs` inject per-item `url` (prefers API `detailUrl`, else constructs `…/change/{localId}`).
- Testhub `cases get` / `cases create` (after refresh) / `cases search` / `repos list` / `directories list` / `plans list` set **`meta.url`** / item `url` on the TestHub console (#415): `/testhub/case/{customCode}` for a case (fallback `/testhub/repo/{repoId}/case` if customCode is missing), `/testhub/repo/{repoId}/case#selectedTreeIdentifier={directoryId}` for a directory, and `/testhub/plan/{planId}/case` for a test plan (`#selectedTreeIdentifier=` when a directory id is known). `plans list` items carry no directory id, so it looks up each plan's directories and adds `#selectedTreeIdentifier={rootDirectoryId}` when the plan has directories; empty plans and failed lookups keep the url without a fragment (failures add `meta.warnings`) (#423). Do not use `/projex/.../testcase` (white-screens when logged in) or `/projex/.../testplan/{planId}` (404 when logged in). `results list` / `plan-comments` still do not attach URLs.
- `codeup mrs comments create` GLOBAL_COMMENT without `--patchset-biz-id` resolves the latest MERGE_SOURCE patchset via `diffs/patches` (`internal/mrpatchset` + `cmd/codeup_mrs_patchset.go`, reusable for #94); dry-run adds `request.resolved` (incl. `resolved_via`), success adds `meta.patchset_biz_id` / `meta.patchset_source=latest`. `--comment-type` is case-normalized and validated; only GLOBAL auto-resolves, INLINE_COMMENT still requires it. Resolution errors use `contextError` (a wrapped `*client.APIError` renders like an unwrapped one via `apiErrorBody`: `type:"api"`, code, subtype/details) (#93).
- `codeup mrs diffs` adds per-item `latest: true|false` and `meta.latest_patchset_biz_id` / `meta.latest_version_no` via `mrpatchset.MarkLatest` (same rule as #93; API fields/order untouched; `latest` is injected by the CLI and overwrites any same-named API field) (#94).
- `codeup mrs review` (#395): before POST, compares MR `author.userId` with `GET /oapi/v1/platform/user` id; same identity → local fail `subtype=review_as_author` + `suggested_actions` (`mrs reviewers add --reviewer <otherUserId>`, switch profile). A 403 `can not submit review opinion as the author` is enriched the same way. `mrs merge` UNDER_REVIEW suggested_actions also note the author self-review trap.
- `codeup mrs merge` rejected by the server (405「该状态下的评审不允许合并」etc.) best-effort GETs the MR (same path as `mrs get`) and enriches the error: `subtype="merge_rejected"` + `details.current_status` / `state_gap` / `suggested_actions` / `mr{localId,title,status,url}` / `diagnose.source`, hint names the next step (UNDER_DEV → web「取消 WIP」(#124, no OpenAPI), CLOSED → `mrs reopen`, UNDER_REVIEW → `mrs review`). Implemented via `contextError` `Subtype`/`Details` fields (`cmd/codeup_mrs_merge_diag.go`); gate (exit 10) and failed-diagnosis paths stay untouched (#127).

- `codeup mrs update --target-branch` (#407): the flag is registered so agents can name a retarget, but official UpdateChangeRequest only accepts title/description. The CLI fails locally with `subtype=target_branch_unsupported` (including `--dry-run`) and a Codeup web-UI hint; it does not invent a `targetBranch` body field. `mrs +push-review-status` labels `cannot_merge_to_master` plus a Chinese `next_step` when `targetBranch` equals `sourceBranch`, or when `sourceBranch` looks like a commit SHA and the target is not master/main/develop. `mergeable` remains `allRequirementsPass` — do not treat that alone as "ready to merge to master".

- `codeup mrs merge --ensure-approved` (#408, default off): after precheck and `--yes`, optionally adds the current/configured reviewer, submits PASS if needed, then POSTs merge (idempotent skips). `--dry-run` prints `request.ensure_approved.steps` and writes nothing. Author + needed PASS → `review_as_author`, no merge. A rejected merge is classified `approval_gate` (`merge_rejected`) vs `push_permission` (`merge_push_permission`, e.g. protected-branch 403); the CLI does not bypass branch protection. Existing precheck refusals stay.

Filter with `--jq '<expr>'`. Prefer `--format pretty` only for humans. On **Windows**, prefer `*-file` for Chinese text and avoid complex inline `--jq` (see [windows-shell-hints.md](docs/wiki/01-usage/windows-shell-hints.md), #370); `yunxiao doctor` prints `meta.windows_shell_hint`.

## Auth

- Env (preferred for CI / single identity): `YUNXIAO_ACCESS_TOKEN`, optional `YUNXIAO_ORGANIZATION_ID`
- **WorkBuddy / non-TTY auth**: `yunxiao auth login --browser` prints one bare `https://…` authorization URL on stderr as soon as the loopback listener is ready (whitespace-delimited, not JSON-quoted). Process then blocks until callback + token exchange — connectors should set `authWaitForExit: true`. Non-TTY never prompts for PAT; use `--browser` or `--token`.
- Per-profile identity (#380): `yunxiao auth login --token '<PAT>' --profile <name>` (or `--browser`) stores into `~/.config/yunxiao/credentials.json` → `profiles[<name>]`
- Then switch with `--profile` / `YUNXIAO_PROFILE` / `profile use` / project-local `.yunxiao-profile` (cwd↑; #130); `auth status` / `doctor` report `credential_profile`
- Login slot target (#380): `--profile` > `YUNXIAO_PROFILE` > config default from `profile use` (bare `auth login` after `profile use work` → `profiles[work]`, not global Active)
- Logout slot target: **only** `--profile` / `YUNXIAO_PROFILE` (does **not** use config default); global Active only when flag and env are both empty
- Optional legacy: `"access_token"` embedded in `~/.config/yunxiao/profiles/<name>.json` (mode 0600; never commit real tokens)
- Token precedence: `YUNXIAO_ACCESS_TOKEN` > `credentials.profiles[<name>]` > `credentials.active` (no profile) > profile JSON `access_token` > `config.json`
- `token_source`: `env` | `credentials` | `profile` | `config` | `none`
- Details: `docs/wiki/01-usage/auth-profiles.md`
- Header used by client: `x-yunxiao-token`
- **Never echo full tokens** in logs, commits, or chat. Redact to a short prefix if debugging.

## Agent skills

Source layout: `skills/yunxiao-*` (each has `SKILL.md`, optional `references/`).

| Skill | Focus |
|-------|--------|
| `yunxiao-shared` | Auth, config, doctor, JSON/`--dry-run`/`--yes` contract |
| `yunxiao-organization` | Orgs, members, departments, roles |
| `yunxiao-project` | Projex projects / workitems |
| `yunxiao-codeup` | Repos, branches, files, MRs |
| `yunxiao-pipeline` | Flow pipelines, runs, jobs, YAML |
| `yunxiao-packages` | Artifact repos / artifacts |
| `yunxiao-testhub` | Test plans / results / comments |
| `yunxiao-appstack` | Apps, change-orders, orchestrations, tags, VGs |
| `yunxiao-zhiyi-ops` | Zhiyi-tenant profile + sprint/bug-create/transition/MR shortcuts (optional) |

### Install into agent skills dir

Recommended local install (default target `~/.agents/skills`):

```bash
yunxiao skills install
yunxiao skills install --dir /path/to/skills
yunxiao skills install --skill yunxiao-shared --skill yunxiao-codeup
yunxiao skills install --symlink          # link instead of copy
yunxiao skills install --force            # replace existing
yunxiao skills install --dry-run          # preview
```

Alternatives:

```bash
# From a local checkout path
npx skills add /path/to/yunxiao-cli -y -g

# From GitHub (URL MUST end in .git)
npx skills add https://github.com/xiaoxiaolin0918/yunxiao-cli.git -y -g
```

Then **restart / reload** the AI tool so it picks up skills.

Inspect without installing: `yunxiao skills list|path|read <name>`.



## Security / tenancy notes (A1)

Git history **≤ v0.14.5** may contain old tenant org/space/status-machine IDs in example profiles; the **current tree is placeholderized**. Residual history is assessed acceptable (no `filter-repo` rewrite).

## Pagination meta

List/read paths that go through `runRead` / `Do` + `MetaWithPagination` automatically attach `has_more` / `total` / `page` when the API returns pagination headers; endpoints without those headers are a no-op (no false `has_more`). Use `--all` on `pipeline list` / `codeup mrs list` (via `ListAll`) when Agents need the full set.

## play / Zhiyi profiles (optional)

**Topic / Risk workitem types:** org may define them, but each project must enable them in project settings UI. There is **no OpenAPI** to enable types; create fails with `工作项类型未启用！` until enabled in UI. CLI cannot enable Topic/Risk. Some types also reject `--sprint` (`未启用此字段【迭代】`) — omit sprint.

**play vs zhiyi:** install **play** first for a generic/sandbox profile; `zhiyi` is Zhiyi-oriented (full field set). `play` is sandbox-accurate (minimal `bug_create_fields`, `bug_transition_required` only `{"100010":["80"]}`, sandbox bug statuses). Profiles may include `workitem_defaults` (per-`type_id` OpenAPI field defaults + `create_required`). Creates (`workitem create`, `+bug-create`) pull priority/trackers/测试负责人/验收负责人 from `workitem_defaults` unless overridden or `--no-defaults`. Use `yunxiao profile doctor` (read) to diff profile field/status ids vs live `fields` + `workflow` (also lists `workitem_defaults` type_ids); for the bug type it also diffs `allowed_environments`/`allowed_modules` snapshots against the live field options and reports drift as `enum_stale_in_profile`/`enum_missing_in_profile` findings (#121).

For a generic start: `yunxiao profile install-example play`. For 智衣 tenant bug workflow: `yunxiao profile install-example zhiyi` (zhiyi/play examples are embedded in the binary via `profiles/embed.go` and ship in the GitHub Release archives, valid on-disk copies win — #92/#104; empty/truncated/name-mismatch disk files fall back to embedded), set `YUNXIAO_PROFILE=zhiyi`, use `workitem get YXCLI-1` (or your space serial), `sprint +current`, `workitem +bug-create`, `workitem +bug-transition`, `workitem +transition` (any type via `workflows`), `codeup mrs +create`. For sandbox regression: `--profile play` / `YUNXIAO_PROFILE=play` and `+bug-create` without module/env (or `--minimal`). Profiles are project-scoped (`space_id`); `workflows` is keyed by `type_id`. Relation types that work in sims: `ASSOCIATED`, `DEPEND_ON` (`RELATED`/`PARENT_SUB` often fail; Task parent via `--parent-id`). Codeup `--content-file` accepts absolute or cwd-relative paths. `workitem create` likewise accepts `--subject-file` / `--description-file` / `--custom-fields-file` (UTF-8, BOM stripped; prefer on Windows for Chinese). `+bug-create` accepts `--title-file` / `--description-file` the same way (#89). `workitem create` prechecks required fields before POST (one read GET of the type's fields, also under `--dry-run`): all missing fields come back at once as `error.subtype=missing_required_fields` with `error.details.missing[]` (`field_id` / `pass_via` / `options`); 401 fails; an unreadable/empty field config only warns via `meta.precheck.warning` (`status=skipped|empty`, profile `create_required` fallback → `source=profile_fallback`); `--no-precheck` skips it (#95). To refresh graphs when OpenAPI workflows omit transitions: `workitem +explore-workflow --profile play --type-id <id> --category <Req|Bug|Task> --cleanup --write-profile --yes` (hard gate #412: real runs only in a YXCLI sandbox — `serial_prefix=YXCLI` or profile name `play` with an empty prefix; `--cleanup` is required when creating probes; `--id` is refused unless `--i-know-this-mutates-real-item` because a terminal status cannot be reverted via CLI/API; zhiyi/ZYPT and other non-sandbox spaces also need `--allow-non-sandbox` — do not use that on production). That writes `workflows[<type-id>]` with **verified** `edges` plus `hinted_edges` for needs_fields (#61); for the profile `bug_type_id` it also updates legacy `bug_edges` / `bug_statuses` used by `+bug-transition`. Prefer `verified_edges` / `edges` over `hinted_edges` when consuming graphs. See skill `yunxiao-zhiyi-ops`. Do not hardcode Zhiyi status/field IDs into shared defaults.

## Source layout

| Path | Role |
|------|------|
| `cmd/` | Cobra commands (domain packages + root/auth/skills/api) |
| `internal/client` | HTTP client + API errors |
| `internal/config` | Env + config file resolution |
| `internal/output` | JSON success/error/dry-run envelopes |
| `internal/risk` | Risk levels + high-risk confirmation gate |
| `internal/schema` | `yunxiao schema` descriptors |
| `internal/version` | `Version` var (ldflags-injectable) |
| `internal/profile` | Tenant profiles (`~/.config/yunxiao/profiles`) |
| `internal/workflow` | Status-transition probe / graph helpers |
| `internal/zhiyi` | Bug transition BFS, create-bug body, sprint aggregate, MR helpers |
| `profiles/` | Example tenant profiles (`zhiyi.example.json`, `play.example.json`); `embed.go` embeds them into the binary (#92) |
| `skills/` | Companion agent skills (`yunxiao-*`) |
| `testdata/` | Fixtures |

## Tests & quality bar

```bash
go test ./...
# or
make test
```

- Prefer asserting **dry-run** / gate behavior over live API calls.
- Temp dirs are fine for filesystem helpers (e.g. skills install).
- Keep Conventional Commits; English messages OK (`feat:`, `fix:`, `docs:`).

## Do / don't

**Do**

- Match existing command patterns in `cmd/` (flags, `runMutating`, `handleErr`).
- Document `Risk: read|write|high-risk-write` on mutating commands.
- Bump `internal/version` when releasing user-visible CLI changes.
- Update README.md (English) and README.zh-CN.md (Chinese) and skills when adding domains.

**Don't**

- Commit secrets, tokens, or private org/repo IDs.
- Invent OpenAPI paths not confirmed in docs/MCP.
- Bypass high-risk confirmation for agents.
- Overwrite unrelated skills under `~/.agents/skills` (install only touches `yunxiao-*` names it installs).

## Quick agent checklist

1. Auth present? `yunxiao doctor` / `auth status`
2. Right layer? shortcut → typed → `api`
3. Params unknown? `yunxiao schema <id>`
4. Mutating? `--dry-run` first; high-risk → ask user → `--yes`
5. Parse stdout `ok == true`; read errors from stderr
