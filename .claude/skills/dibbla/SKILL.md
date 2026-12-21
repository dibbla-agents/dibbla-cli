---
name: dibbla
description: >-
  Dibbla CLI for scaffolding projects, deploying apps, managing apps/databases/secrets, custom domains (`dibbla domains add|list|verify|remove`: bring your own domain to an app, CNAME to `cname.dibbla.com`), alerts (`dibbla notifications list|events|add|test|remove|history`: see, set up and test where Dibbla's alerts go, and whether they arrived), application checks (dibbla-checks.yaml), Gardener and deployment proposals (`apps maintenance`, `apps proposals`), and multi-service `dibbla.yaml` manifests, authoring and operating workflows (slim YAML; `wf execute` sync/`--async`/`--follow`; `wf logs <runId>`, `wf runs list/output/cancel` for run monitoring), building Go workers via `github.com/dibbla-agents/sdk-go`, scheduled batch jobs (**pipelines**: a Go job on a cron with a concurrency policy and `pipeline.run.*` alerts), running `dibbla-task.yaml` task files (`dibbla run`), and the organization's Shared databases (ask its data first; offer once to share an app's new database with `dibbla db share`).
when_to_use: >-
  Trigger when someone asks a question the organization's own data could answer ("how many … last week", "top issues by …") or wants others in the organization to read an app's database (Shared databases, `dibbla db share`). Trigger when an app cannot be found or seems to be gone — "app not found", "404 on my app", "the app isn't in apps list", "I was invited but can't see the app", "wrong org", "wrong organization", "switch org", "which organization am I in", "dev vs prod", "wrong context", "switch context" (the section "Can't find the app?" below: `status`, `org list`, `context list`, `--org`/`--context`). Trigger on security and data-protection questions asked in the owner's words rather than a developer's — "is my app secure", "make my app more secure", "what do I tell my customers about security", "can another customer see my customers' data", "what does REVIEW.md prove" (secure-app.md), and "do I have a GDPR problem", "a customer sent a GDPR questionnaire", "a customer wants a DPA", "where is my data stored", "who are my sub-processors", "someone asked to be deleted or for a copy of their data", "am I allowed to keep this", "what do I put in my privacy policy" (gdpr.md). Also trigger on Dockerfile/.dibblaignore/deploy-readiness, build-time vs runtime env vars (Vite/Next/CRA), Postgres TLS, `X-User-*` auth headers, Google OAuth, 524 on deploy, BUILD_FAILED, dibbla.yaml multi-service manifest (services, jobs, env-aware fields, profiles, service discovery `DIBBLA_SVC_*`, `expose_to`/NetworkPolicy, init containers, healthchecks, cron, build secrets, ALIAS_HOSTNAME_COLLISION, `manifest validate`, `dibbla preview`, `apps restart --service`), stateful services + TCP routes (`stateful: true`, `routes:`, MongoDB/Redis/RabbitMQ on a public TLS endpoint, IngressRouteTCP, STATEFUL_NO_VOLUME, ROUTE_INVALID, `tls: edge`/`passthrough`, SNI routing, why Postgres/MySQL TCP routes don't work in v1, `dibbla apps delete` is destructive on PVCs), custom domains ("put my app on www.example.com", "connect my domain", CNAME / apex / www redirect, DOMAIN_TAKEN, `domains verify` statuses waiting-for-DNS/issuing-certificate/active), application checks (`apps checks list/run/history/enable/disable`, product exit codes 0/8/9/10/12/13, `--follow` NDJSON summary), Gardener and proposals (`apps maintenance status/enable/disable/run/runs`, `apps proposals list/show/approve/deny/retry`, product exit 0/11, `--follow` NDJSON summary, idempotency-key replay, four-eyes, MAINTENANCE_AGENT_NOT_FOUND), AI gateway (`ai.dibbla.com`, `DIBBLA_AI_GATEWAY_URL`, `X-Dibbla-App` header, OpenAI/Anthropic SDK base URL swap, per-user/per-app LLM call attribution), workflow authoring (slim YAML, agent+tool wiring, UNSATISFIED_INPUT/UNKNOWN_FUNCTION, revisions, functions registry, HTTP execution), workflow run monitoring (`wf execute --async`/`--follow`, `wf logs <runId> --follow`, `wf runs list`, `wf runs output`, `run_completed` sentinel), sdk-go Go workers (`sdk.New`, `RegisterFunction`, `RegisterJob`, SimpleFunction vs advanced Function, JobHandler progress, `gs.OAuth`, `internal/state` import footgun, capability providers — only when explicitly named: `RegisterCapabilityProvider`, `capability_providers:` binding, custom tool_search/memory *implementation*; plain memory/thread/tool-discovery requests use the built-in agent keys, not providers), login from CI/SSH/Docker (`--browser`/`--device`/`--api-key`/`--write-env`/`--no-keychain`), where an app's code lives / "is GitHub the source of truth" / mirror to GitHub / "pushed to GitHub but nothing deployed" / "deploy on every push to GitHub" / CODE_SOURCE_IS_GITHUB (`apps mirror`, `apps source`), continuing work on a deployed app from another machine (`dibbla clone` / `dibbla link`: connect any folder — empty, `git init`ed, or with its own commits — to the app's deploy history; sync via `deploy --update`, `--ref` for an older deploy), setting up a local development environment / running the app locally / `.env.local` / `.env.example` / "where do the secrets come from" (`dibbla env pull`: values live in Dibbla, names in the code), `dibbla uninstall`, and anything that runs on a schedule while nobody is watching — "a nightly job", "run this every night/hour", "scheduled batch", "cron job", "recurring import or report", "alert me when the scheduled job fails or stops running", "how do I know my batch still runs" (pipelines: schedule, concurrency policy Skip/Queue/Allow, and the four `pipeline.run.*` alerts).
---

# Dibbla CLI

The `dibbla` CLI scaffolds projects and manages **applications**, **databases**, **secrets**, and **workflows** on the Dibbla platform. Deployed apps are available at `https://<alias>.dibbla.com`.

## This skill is about the CLI. There is a second skill for the connector.

Dibbla is reachable two ways, and they have **separate skills**. Packaging the
wrong one is the mistake this section exists to prevent.

- **This skill — `dibbla`.** The command-line program. It assumes a shell, a
  filesystem and a CLI signed in on that machine. Everything below is written
  as commands to run.
- **The connector skill — `dibbla-platform`.** The Dibbla MCP connector at
  `https://mcp.dibbla.com/platform`, used by claude.ai, Claude Cowork, Claude
  Code, Codex CLI and ChatGPT. It is written for an agent that has tool calls
  and **may have no shell at all**: it covers connecting and consent, reading a
  running app's source and patching it without a filesystem, the durable
  operations long work returns, and the databases, storage, secrets and
  workflows tools. It gives no `dibbla` commands, because an agent connected
  over the connector often cannot run one. It is versioned with the platform
  capability contract, not with a CLI release, and it is served by the
  connector itself — it does not ship in this binary and is not published to
  `dibbla-agents/skills`.

**Pick by what the surface has, not by what the task is.** An agent with a
shell and a signed-in CLI is in this skill's territory. An agent whose only
Dibbla access is the `platform_*` tools needs the connector skill; handing it
this one gives it 6900 lines of commands it cannot run.

Both can be true at once. When an agent has both, the connector is the default
for anything on the platform, and this skill takes over for the work that is
genuinely local — packing a directory into an upload archive, cloning an app's
repository, scaffolding onto disk, running a task pipeline, dumping a database
to a file, bulk-loading a `.env`, pulling the app's environment into a local
`.env.local`, and printing a credential to a terminal.
Those are local because one end of them is the caller's own machine, which
nothing remote can reach.

For what the connector can do at all, see [platform.md](platform.md) §0.

## Can't find the app? Check where you are first

The server answers "not found" for an app in **another organization** on
purpose — it never reveals that an app exists elsewhere. A wrong organization or
a wrong context (dev instead of prod, your own org instead of the one you were
just invited to) therefore looks exactly like a missing app. `dibbla apps list`
names where it looked (`Showing apps in <org> (context <name>, <server>).`), and
every app "not found" says the same.

Before you conclude that an app does not exist, that an invitation did not go
through, or that you are logged in to the wrong account:

1. `dibbla status` — shows the context, the server, the organization and where
   each came from (`--org`, `DIBBLA_ORG_ID`, `--context`, `DIBBLA_CONTEXT`,
   `DIBBLA_API_TOKEN`).
2. `dibbla org list` — every organization you belong to on this server, read
   live, so one you were just invited to is there. Then `dibbla context list`
   for the other servers you are logged in to.
3. Look there **for this one command first**: `dibbla apps list --org <id>`,
   `dibbla apps get <alias> --context <name>`. Nothing is stored.
4. Only when it is found, and only after telling the user, switch for good:
   `dibbla org use <name>` or `dibbla context use <name>`. Switching changes
   where every later command — including deploys and deletes — acts.

The app is missing only when every organization and context has been checked.

## Secrets — rules for an AI agent

A secret's value never passes through you. Dibbla makes secrets write-only — no
command, API or tool hands one back — and these rules keep a value from coming
in by another door. Every example in this skill follows them.

- **Never read, print, echo, `cat`, `grep` or log a secret's value** — including
  the contents of `.env`, `.env.local`, `*.pem` and `*.key`. Read `.env.example`
  for the names the app needs.
- **Never type a secret's value into a command:** not `dibbla secrets set NAME value`,
  not a secret in `-e` / `--env-file` / `dibbla.yaml` `environment:`, not
  `echo "…" | dibbla secrets set NAME`.
- **When a task needs a secret, the person chooses how to enter it.** Say
  first that you do not handle the value — it goes from them straight to
  Dibbla, never through you. Then offer two ways, the terminal first:
  1. they run `dibbla secrets set NAME -d <alias>` in their own terminal, paste
     the value and press Enter (a value on several lines: add `--multiline`, or
     read it from a file with `< key.pem`). The prompt counts the characters it
     receives and shows none of them; it answers `Saved NAME (N characters)`.
  2. a one-time link where they enter the value in Dibbla Console. Only once
     they choose it, run `dibbla secrets request NAME -d <alias> --title "…" --why "…"`
     (it works before the app's first deploy), give them the link it prints,
     and wait with `dibbla secrets request --status <id> --wait` — it exits 0
     once the value is entered. `--title` and `--why` are what the person reads
     there: what the secret is, why the app needs it, where to find it.

  Do not create a link the person has not asked for. A file of secrets they
  wrote goes in with `dibbla secrets import <file> -d <alias>`, which never
  prints a value.
- **A plain env var that should be a secret is promoted, not copied.**
  `dibbla env pull` names the variables that look like secrets; for each, run
  `dibbla env promote NAME -d <alias> --title "…" --why "…"` and hand over the
  link. Its value has been readable, so the person rotates it where it was
  issued and enters the new one; the env var is then removed and the app
  restarted.
- **Never pass `--allow-secret-env`.** When the platform says an env var looks
  like a secret (`ENV_LOOKS_LIKE_SECRET`), it goes in as a secret the person
  enters — `dibbla secrets set` in their terminal, or a `dibbla secrets request`
  link they chose. `ENV_SHADOWS_SECRET` means the name already
  is one of the app's secrets: drop the env var — the app already gets the
  secret.
- **`dibbla db connect` prints the person's own Dibbla API token** as the URL's
  password — an account-wide credential. Use it only inside `$(...)`
  (`psql "$(dibbla db connect <name> -q)"`); never print, echo or save its output.
- **`dibbla storage credentials` prints a bucket key of the person's own** (one
  bucket, one hour). Use it only as `eval "$(dibbla storage credentials <name> -q)"`
  in the same command as the tool that needs it; never print, echo or save it.
- **A secret you come across anyway** — hardcoded in source, in a log — is
  reported by file, line and kind, never repeated. The person rotates it at its
  provider: a value that was exposed is not made safe by moving it.

## The organization's data: shared databases first

Three rules, all without being asked.

- **A question about the organization's own data goes to its Shared databases
  first.** "How many feedback tickets came in last week?", "top issues by
  unique reporters": a developer may already have shared a database that
  answers it, read-only, with the organization. Asking one is done through
  the Dibbla connector — `platform_shared_databases`: list, read the
  instructions and tables, one read-only SQL statement, every question
  recorded. If you have the connector, start there, before you read an app's
  code or say you cannot see the data. If you only have the CLI, say that the
  person can ask it from Claude with the Dibbla connector. Never answer a
  member's question by opening the database with `db connect`: that is the
  developer's own key with full write access, not the share.
- **Offer to share a new database, once.** When you have created a database
  for an app in this conversation (`db create … --deployment <alias>`) and the
  app's tables exist, ask once: *"Should others in the organization be able
  to read this?"* Yes → `dibbla db share <name> --tables … --instructions "…"`
  (propose the tables that hold what the app is about; leave out tables of
  passwords, sessions or tokens and say so). No → do not ask again for that
  app. Never offer it for a database that existed before this conversation,
  or one `dibbla db share <name>` already shows as shared. Before any share
  or added tables, draft the Instructions and one line per shared table on
  what one row is (from the columns `db share` lists, a few rows and the
  app's code); show the whole proposal in one message — Tables, Users, the
  texts, the tables left out — and run `db share` only after a yes.
- **Offer a shared database's new tables, once.** After a deploy of an app
  whose database is shared, run `dibbla db share <name>`. If it names new
  tables, ask once *"refunds and sessions are new and not shared — add
  them?"*, leaving out tables that look sensitive and saying which. Yes →
  `--tables` with the whole list; no → `--keep`, so they are not offered
  again.

## Prerequisites

**Install the CLI** if it isn't already on the user's `PATH`:

| Platform | Command |
|----------|---------|
| macOS (Homebrew) | `brew install dibbla-agents/tap/dibbla` |
| macOS / Linux (shell installer) | `curl -fsSL https://install.dibbla.com/install.sh \| sh` |
| Windows (PowerShell) | `powershell -NoProfile -ExecutionPolicy Bypass -Command "irm https://install.dibbla.com/install.ps1 \| iex"` |
| Verify | `dibbla --version` |

The shell installer drops the binary into `~/.local/bin` and adjusts `PATH` if needed. Self-update is available inside task files via the same installer URL.

**Installation needs `install.dibbla.com` and nothing else.** The version list, the archive and `checksums.txt` all come from that one origin, and the archive's SHA-256 is verified before anything is written to disk. This matters if you are an agent running in a sandbox: inside Claude Cowork and Claude Code on the web, **GitHub returns 403**, so anything that fetched the binary from GitHub Releases could not install at all. If `curl -fsSL https://install.dibbla.com/install.sh | sh` fails in such an environment, the problem is not GitHub access — report the actual error rather than trying to work around it via `git clone` or `go install`.

`dibbla update` follows the same origin. The one exception is a pinned `dibbla update --version <tag>`, which resolves against GitHub because only the latest release is mirrored; where GitHub is blocked, drop `--version`.

**Deploying requires a `Dockerfile`** at the root of the directory you pass to `dibbla deploy`. The CLI does **not** auto-detect languages or generate a Dockerfile — if it's missing, the backend rejects the build with log output. All bundled templates in `dibbla-agents/dibbla-public-templates` ship a working Dockerfile you can copy (typically multi-stage: Node → JS build → Go → binary → small runtime image, `EXPOSE 80`).

## Commands at a glance

| Area       | Commands |
|------------|----------|
| Run        | `run [path\|url]`, `run --preview`, `run --env KEY=VAL`, `run --env-file <file>`, `run --work-dir <dir>`, `run --format plain\|gh` |
| Template   | `template list [--refresh] [-v]`, `template install <id> [<dir>] [--force]` |
| Skills     | `skills list`, `skills install <id>` (`--user`, `--force`, `--no-agents`) — install AI-agent guidance into `.claude/skills/` + `AGENTS.md` + `GEMINI.md` |
| Setup      | `init` (interactive setup wizard: update → login → install dibbla skill), `update [--check] [--version vX.Y.Z]` (self-update; defers to brew/apt/rpm/scoop/choco when one owns the binary), `uninstall [--dry-run] [--keep-config] [--keep-skills] [--skill-only]` (removes binary on script installs, keychain creds **for every context**, the context list and every per-context credentials file, `~/.config/dibbla/`, `~/.dibbla/`, and skill files at every recorded install root; for package-manager installs prints the native uninstall command instead of touching the binary) |
| Context    | `context list` (alias `ls`; `--json`), `context use <name>`, `context current`, `context rename <old> <new>`, `context rm <name> [--force]` — named login targets, one per API server, so you can stay logged in to prod, a customer instance and dev at once. `--context <name>` is a global flag on every command for a one-off switch; `DIBBLA_CONTEXT` does the same per shell. Precedence: `DIBBLA_API_TOKEN`/`DIBBLA_API_URL` (and `./.env`) > `--context` > `DIBBLA_CONTEXT` > the selected context > `https://api.dibbla.com`. The non-secret list is an editable file at `~/.config/dibbla/config.yaml`; tokens stay in the keyring under per-context keys. `dibbla update` is deliberately NOT context-aware |
| Login      | `login [api_url]`, `login --browser`, `login --device`, `login --api-key <token>`, `login --api-url <url>`, `login --context <name>`, `login --no-switch`, `login --write-env`, `login --no-keychain`, `logout [--context <name>] [--all]` — `login` **adds or refreshes a context** rather than replacing the single stored credential, keyed on API URL: the same URL refreshes, a new URL creates a new context. A bare `login` with no target re-authenticates against the context you are on, not production. `logout` removes only the context in use unless `--all` |

| Org        | `org list` (organizations on the **active context's server**, active one marked), `org use <name\|slug\|id>` (switch; **stored on the active context**, no re-login needed), `org clear` (back to the account default on that context). `--org <id>` is a global flag on every command for a one-off switch; `DIBBLA_ORG_ID` does the same per shell. Precedence: `--org` > `DIBBLA_ORG_ID` > the context's pin > account default. The pin is per-context because an organization id only means anything on the server that issued it — switching context switches organization with it |
| Status     | `status` (CLI version + **active context and how many are configured** + resolved API URL with source + token presence with source + active organization with source + live token validation; **in a folder linked with `clone`/`link`: app, org, N commits ahead/behind Dibbla and whether the running commit is this folder's HEAD**), `status --no-validate` (skip the network call, the fetch and the running-commit lookup), `status --json` (machine-readable; linked folder under `folder`). Exits `0` when logged in or token is configured + validation skipped, `3` when not logged in or token rejected |
| Feedback   | `feedback <message>`, `feedback list`, `feedback delete <id>` |
| Deploy     | `deploy [path] -m "<msg>" [--alias name] [--update] [--env-file <file>] [--app-type internal\|external] [--app-users <choice>] [--google-scopes] [--target-env <env>] [--profile <p>]` — deploy from directory; `-m` becomes the VCS commit subject. `--env-file` bulk-loads env vars (file is the base layer, `-e` overrides per key). `--target-env` / `--profile` / `--no-public` only apply when a `dibbla.yaml` is at the deploy root |
| Clone      | `clone <app> [--into <dir>] [--yes] [--ref <sha>]`, `link <app>` (= `clone --into .`) — connect a folder to the Dibbla-managed git repo of an app: empty folder → clone; `git init`ed repo → remote + checkout; repo with own history → files kept, history restarts from Dibbla (asks; `--yes`); already linked → `git pull --ff-only`. Never `git clone` by hand. `status` in a linked folder shows ahead/behind. Needs `git` on `PATH`. Full table in `reference.md` → clone / link |
| Export     | `export <alias> [--out <dir>]` — everything the app keeps on Dibbla into one directory in standard formats: `source/` (git), `databases/<name>.dump` (pg_dump custom), `buckets/<name>/` (one file per object), `env/*.env` (variables with values, secrets by name only — secret values are not part of an export; `--include-secrets` is refused with exit 5), `dibbla.yaml`, a `docker-compose.yml` that runs it all locally (Postgres restored from the dumps, MinIO seeded from the buckets), `README.md`, `dibbla-export.json`. Read-only: the app keeps running. For leaving Dibbla or keeping an offline copy. Full table in `reference.md` → export |
| Manifest   | `manifest validate [path]` — local schema check for `dibbla.yaml` (no network) |
| Preview    | `preview [path] [--target-env <env>] [--profile <p>] [--no-public]` — server-authoritative dry run; full env-aware resolution + quota check, no build, no apply |
| Apps       | `apps scan start/status/result/compare/end` (temporary source scan of secrets and lock-file dependencies; `compare` tells what a change fixed from what only the scanning changed; read the lifecycle in [reference.md](reference.md#temporary-security-scan-of-source)), `apps list` (`NAME` = the app name, else the alias), `apps get <alias>` = `apps card <alias>` `[--json|--review]` (one app: app name, app icon and Sign-in appearance, URL, status, the git commit it runs, size, health, login policy, the security section — review and the version it applies to, scan findings and when they last changed, maintenance status, proposals waiting — per-service breakdown), `apps update <alias> [--env-file <file>]`, `apps update <alias> --name "Team todo"` / `--name ""` (app name, shown instead of the alias), `--icon ./icon.png` / `--remove-icon` (app icon: PNG, JPEG or WebP, ≤ 1 MB, ≥ 64 × 64 px; no SVG), `--login-primary-color "#1A73E8" --login-welcome "…"`, `--login-language sv` and the other `--login-*` flags / `--login-reset` (Sign-in appearance of a login-protected app, including the app's own subject and text for its account mails: `--login-email-verify|existing|reset-subject|body`, placeholders `{app_name}`, `{link}` (required in a body), `{expires_at}`, `{sign_in_methods}`; see [reference.md](reference.md#apps-update)) — a field `dibbla.yaml` sets (`name:`/`icon:`/`login:`) can only be changed there (exit 6), `apps delete <alias>`, `apps restart <alias> --service <name>` (per-service rolling restart), `apps top <alias>` (CPU and memory each pod uses now next to its request and limit — size `cpu`/`memory` on it; `START-UP` = still includes boot cost) |
| Checks     | `apps checks list <alias> [--json]`, `apps checks run <alias> [--check <id>] [--async\|--follow] [--quiet\|--json]`, `apps checks history <alias> [--check <id>] [--since 24h] [--limit N] [--json]`, `apps checks enable\|disable <alias> [--yes]` — application checks (dibbla-checks.yaml). Alias positional, check id via `--check`. `run` exits with the **product outcome**: 0 pass, 8 fail, 9 error, 10 indeterminate, 12 canceled, 13 skipped_concurrent (transport keeps 1/3/4/5/6/7) — gate CI on the code, not on output text. `run --follow --json` is NDJSON with exactly one terminal `summary` line carrying `outcome` + `exit_code` |
| GitHub mirror | `apps mirror show <alias> [--json]`, `apps mirror link <alias> <owner/name> [--branch main]`, `apps mirror unlink\|pause\|resume\|retry <alias>` — where the code lives (Dibbla Git, the source of truth) and its one-way copy to GitHub with the last sync. `apps get` shows it as `Code:`. Pushing to GitHub deploys nothing by itself; to deploy a branch, tag or commit pushed there: `dibbla deploy --from-github <ref> -a <alias> -m "…"` (developers too). A stopped mirror prints `Next step:` — follow it, then `apps mirror retry`. Link/unlink/pause/resume/retry: owners and admins; GitHub is connected once in the console. |
| Code source | `apps source show <alias> [--json]`, `apps source set <alias> github\|dibbla` — `github` makes the linked GitHub branch the app's code source: each push to it deploys that commit (through the org's deployment rules) and the deploy history shows the GitHub commit and author. Then `dibbla deploy`, git push to Dibbla and an assistant's deploy are refused with `CODE_SOURCE_IS_GITHUB` naming `owner/name@branch` — do not work around it: commit and push to that branch on GitHub. Restart, rollback and settings still work. `dibbla` switches back. Owners and admins; recorded in the Audit log. |
| Gardener | `apps maintenance ask "question" [--app alias] [--conversation id] [--json\|--quiet]` — ask Gardener about one app or all apps you and Gardener can access; follow up with `--conversation`. See [reference.md](reference.md#apps-maintenance-ask). |
| Maintenance | `apps maintenance status <alias> [--json\|--quiet]`, `apps maintenance enable\|disable <alias> [--yes]`, `apps maintenance run <alias> [--async\|--follow] [--quiet\|--json] [--mode nightly\|check-triage] [--check-run <id>] [--idempotency-key <key>]`, `apps maintenance runs <alias> [--limit N] [--json]` — overnight agent that reads logs, source and check history. Read Gardener status, price and the personal confirmation link when available. `MAINTENANCE_AGENT_NOT_FOUND` keeps exit 4. `run` product exits: 0 found_nothing/proposed/budget_exhausted/skipped/cancelled, 11 finding_recorded (transport 1/3/4/5/6/7). `--follow --json` is NDJSON with exactly one terminal `summary`. Reusing `--idempotency-key` replays the same execution |
| Proposals  | `apps proposals list <alias> [--pending] [--json\|--quiet]`, `apps proposals show <alias> <proposal-id> [--diff] [--json\|--quiet]`, `apps proposals approve\|deny\|retry <alias> <proposal-id> [--yes]` — For Gardener, give the person the review link. Only ordinary proposals accept `--yes`. Eligibility is the API `decision` object; the CLI never computes who may approve. Four-eyes: the maintenance author cannot approve its own proposal. `--diff --json` is one `type: proposal_review` document with unmodified `proposal` and `diff` API objects |
| Logs       | `logs <app>` (last 15m, **merged across all services in the deployment** by default), `logs <app> --since 24h`, `logs <app> -f` (follow), `logs <app> -n 200` (tail), `logs <app> --grep <regex>`, `logs <app> --json` — runtime logs from Loki; **omit `--service` for accumulated deployment-wide logs**, add `logs <app> --service <name>` to filter to one service; `logs <app> --service <name> --pod-stream` streams pod logs via the K8s API when Loki isn't available |
| Db         | `db list`, `db create`, `db delete`, `db dump`, `db restore`, `db connect`; `db share <name>` — show or change the Shared database (read-only for the organization): `--tables a,b`, `--users org\|team:<name>\|user:<email>`, `--instructions "…"`, `--keep` (new tables stay unshared, not offered again), `--off [--yes]` |
| Storage    | `storage list`, `storage create [--size 5Gi] [--deployment <alias>]`, `storage delete [--force]`, `storage rotate [--no-restart]`, `storage info` (alias `buckets`) — managed S3 buckets with bucket-scoped credentials injected as `STORAGE_<NAME>_*` secrets. `storage credentials <name> [-q]` — a one-hour key of the person's own for that one bucket, as export lines for aws/mc/rclone; never the app's key. An agent runs it only as `eval "$(dibbla storage credentials <name> -q)"` |
| Domains    | `domains add <alias> <hostname>`, `domains list <alias>`, `domains verify <alias> <hostname>`, `domains remove <alias> <hostname> [--yes]` — bring your own domain (`www.example.com`) to a deployed app. `add` prints the one CNAME to create (`Host www → Target cname.dibbla.com`) and the bare-domain advice; `verify` asks the edge for a fresh check and shows the live status (waiting for DNS / issuing certificate / active / disconnected / error with reason); `remove` parks the hostname (visitors see Dibbla's "not connected" page while the CNAME still points here; `add` reconnects at once). See **Custom domains** below |
| Customer users | `customer-users list [--app <alias>]`, `customer-users invite <email> --app <alias>`, `customer-users grant\|revoke <email> --app <alias>`, `customer-users remove <email> [--yes]`, `apps sign-up <alias> [on\|off]` — the people you let into your apps without making them members, and Let people sign up per app. See **Customer users** below |
| Notifications | `notifications list [--app <alias>]`, `notifications events`, `notifications add <event-type> --app <alias> [--severity info\|attention\|critical] [--channel email\|slack] [--test]`, `notifications add <event-type> --org-wide [--app <alias>] [--channel …] [--target <email>]` (owners/admins), `notifications test <id>`, `notifications remove <id> [--yes]`, `notifications history [--app <alias>] [--limit N]` — where Dibbla's alerts go. Event types come from the catalog (`events`), never free text. Personal = one app, to your own email/Slack; `--org-wide` = the organization's. `test` sends a real notification and exits 1 if it was not delivered. See **Alerts** below |
| Secrets    | `secrets list`, `secrets set` (the person's own terminal: paste the value, one Enter; `--multiline` or `< file` for several lines; the prompt counts characters and shows none), `secrets request <name> [--title "…"] [--why "…"] [--wait] [--json]` (a one-time link where the person enters the value in Dibbla Console — only when they chose it), `secrets request --status <id> [--wait]`, `secrets delete`, `secrets import <file> [-e KEY=VAL] [--dry-run]` (bulk-load a `.env` file, no redeploy) — all scoped global, `-d <alias>` for deployment-wide, or `-d <alias> --service <name>` for per-service. A secret is write-only: no command, API or AI assistant reads its value back. `secrets get` was removed — it explains and exits 1 (the server answers `410 SECRET_VALUE_NOT_READABLE`) |
| Env        | `env pull [-d <alias>] [-s <service>] [--replace] [--stdout] [--json]` — the app's Variables and Secrets (the same list as `apps get` and `secrets list -d`, each name with kind, scope, origin and whether the running app has it — `live` — or gets it at its next restart — `restart needed`), written to `.env.local` in a linked folder, with a `.env.local` line added to `.gitignore`: every variable with its value, every secret (resolved global < app < service, including `DATABASE_URL_*` and `STORAGE_*`) by name only, as an empty `NAME=` line to fill in with a development value. A secret line you filled in is never overwritten, not even by `--replace`; plain variables that look like secrets are named. A local run takes the database URL from `db connect`. Values live in Dibbla, names live in the code (`.env.example`). `env promote <name> [-d <alias>] [-s <service>] [--title "…"] [--why "…"] [--wait]` turns such a variable into a secret: the person rotates it and enters the new value on a page; the env var is removed and the app restarted. See **Secrets and the local environment** below |
| Admin      | `admin reconcile` — force one orphan-resource sweep on the deploy-api instance (gated by `DIBBLA_ADMIN_TOKEN`) |
| MCP        | Hosted toolsets on `mcp.dibbla.com`, one command each, same shape; none of these commands runs a server, they print client config. **Community:** `mcp community [--client claude\|codex\|gemini]` prints ready-to-paste client config for `mcp.dibbla.com/community` (Dibbla community over MCP acting as you; staff-oriented). Output references `$DIBBLA_API_TOKEN`, never the literal token. `mcp community --check` verifies the whole chain (token → initialize → whoami), names the token's source, and **fails (exit 1) when `DIBBLA_API_TOKEN` is not exported in the current shell** even if the keyring has a token — that is exactly the state where a configured MCP client gets 401. Reads need one prior sign-in at community.dibbla.com; posting needs write-group membership. **Platform:** `mcp platform [--client …]` prints config for `mcp.dibbla.com/platform` (your apps, deployments, logs… acting as you in ONE organization) — OAuth-protected, so the config carries **no token**; Claude Code / Codex / Gemini run the browser consent themselves on first use. `mcp platform --login` authorizes *this machine* (PKCE, loopback callback, grant stored in the OS keyring or the context's credentials file, never in a config file). `mcp platform --check` proves the chain link by link — endpoint → discovery → token status (valid / expired→refreshed / **revoked → "run --login"** / missing) → initialize → `platform_whoami` (user, org, role, scopes) — and exits 1 with the fix on the first broken link. `mcp platform --logout` revokes the grant server-side and forgets it. `--help` lists what is deliberately local-only (read from the vendored capability contract). First thing to run on any 401/403 from a platform MCP client. The Claude Code form carries `oauth.scopes` (every non-destructive scope), so the consent page offers the writes a coding agent needs as boxes to tick instead of a read-only grant that fails on the first deploy. **Per tool server:** `mcp server <tool-server-name> [--client claude\|codex\|gemini\|cursor\|opencode] [--login] [--check]` prints config for `mcp.dibbla.com/platform/servers/<name>` — that ONE tool server's functions as separate tools (same OAuth grant as `/platform`). A server gets there in one of two ways: its app **publishes** it with `mcp: <name>` in `dibbla.yaml` (any developer who may deploy the app; the tools go to the people the app's access list admits — all org members, or with `auth.access_policy: invite_only` the people under "Access & users" plus org owners/admins; never in `platform_tools`), or an org admin **exposes** single functions (`functions expose`). Any `sdk-go` worker becomes one: add the line, `deploy`, `mcp server <name>` — and every deploy with the line says whether the server was published (`published as MCP: <name>`, `mcp_published` in `--json`) or why not (`mcp_notice`), never silence. `--check` ends with the tool count — run it after connecting: "Connected" with 0 tools means a wrong name, nothing published or exposed, or an access list that does not include the caller, never "no functions". Use `mcp platform` for everything through one entry, `mcp server` when the person wants just one server's tools, switchable one by one. A published server's name is the `mcp:` line in its app's manifest; exposed ones are listed by `functions exposed`. Connect before logging in (add → start a session or `claude mcp list` → log in if asked) |
| Workflows  | `workflows list`, `get`, `create`, `update`, `delete`, `validate`, `execute [--async\|--follow]`, `url`, `api-docs`, `logs <runId> [-f]` |
| Runs       | `wf runs list [--workflow <name>] [--limit <N>]`, `wf runs output <runId>`, `wf runs cancel <runId>` — list past runs with their status, fetch the api_response payload of a finished run, stop a running one |
| Nodes      | `nodes add <wf>`, `nodes remove <wf> <id>` |
| Edges      | `edges add <wf> "<edge>"`, `edges remove`, `edges list` |
| Inputs     | `inputs set <wf> <node> <input> <value>` |
| Tools      | `tools add <wf> <agent> <tool>`, `tools remove` |
| Revisions  | `revisions list <wf>`, `revisions create`, `revisions restore` |
| Functions  | `functions list`, `functions get <server> <name>`; `functions exposed`, `functions expose <server> <name> [--min-role viewer\|developer\|admin\|owner] [--disabled]`, `functions unexpose <server> <name> [-y]` (admin/owner) — expose a registered function so members at or above the min role can call it directly, outside any workflow — from an agent as `platform_tools` on the Dibbla MCP connector, or with `functions invoke <server> <name> [--input JSON \| -f file]` from a shell; `functions invocations [--server --function --source --user --since -n]`, `functions invocation <id> [--logs]` — every direct call is a **tool invocation**, not a run |

## Agent guidelines

**Gardener decisions belong to the person.** Use `apps proposals list <alias>
--pending` and `apps proposals show <alias> <proposal-id> --diff` to explain
the change and any cost. Give the person the review link in Dibbla. Never
approve, deny or retry a Gardener proposal yourself. Re-read the result.

**Interactive prompts:** The following commands prompt for confirmation and will block if run non-interactively. Always pass `--yes` (or `-y`) when running these as an agent:
- `dibbla apps delete <alias> --yes`
- `dibbla apps maintenance enable <alias> --yes`
- `dibbla apps maintenance disable <alias> --yes`
- `dibbla db delete <name> --yes`
- `dibbla db share <name> --off --yes`
- `dibbla domains remove <alias> <hostname> --yes`
- `dibbla notifications remove <id> --yes`
- `dibbla secrets delete <name> --yes`
- `dibbla workflows delete <name> --yes`
- `dibbla nodes remove <wf> <id> --yes`
- `dibbla feedback delete <id> --yes`

**Deploying an app for the first time:**
1. Check if the app already exists: `dibbla apps list`
2. If it does **not** exist, secrets come first. List the ones the app reads (`.env.example`, or the code's environment reads) and request each on the alias — a secret can be set for an alias that has not been deployed yet, and the app gets it when it starts. A managed database brings its own: `dibbla db create <name> --deployment my-app` creates the `DATABASE_URL_<NAME>` secret.
   Tell the person you do not handle the values, and offer the two ways, the terminal first:
   ```bash
   # 1. The person runs it in their own terminal, pastes the value, presses Enter once:
   dibbla secrets set STRIPE_API_KEY -d my-app
   # 2. Or, only if they choose a link: the value is typed in Dibbla Console, never here.
   dibbla secrets request STRIPE_API_KEY -d my-app --title "Stripe secret key" \
     --why "The shop charges cards with it. Stripe dashboard → Developers → API keys."
   # Give the person the link it printed, then wait (exit 0 once the value is entered):
   dibbla secrets request --status <request-id> --wait
   ```
   Then deploy, with `-e` only for values that are not secret:
   ```bash
   dibbla deploy . --alias my-app -m "feat: initial deploy" -e NODE_ENV=production
   ```
3. If it **already** exists, use `--update` for a zero-downtime rolling update:
   ```bash
   dibbla deploy . --alias my-app -m "fix: resolve 500 on /search" --update
   ```
   To change env vars on an existing app, use `apps update` instead — values that are not secret only; a secret gets a new value from the person — their own `dibbla secrets set NAME -d my-app`, or, if they choose a link, `dibbla secrets request NAME -d my-app`, and a plain env var that should have been a secret through `dibbla env promote NAME -d my-app`:
   ```bash
   dibbla apps update my-app -e LOG_LEVEL=debug
   ```

**Key rules:**
- **Every `dibbla deploy` must include `-m "<message>"`.** The value becomes the git commit subject in the app's Dibbla-managed VCS history (and on the GitHub mirror, if configured). Treat it like a git commit: present-tense imperative, under ~72 chars, covering what changed and why — e.g. `-m "fix: handle null org in /api/me"`, `-m "feat: add nightly db backup workflow"`, `-m "chore: bump node to 20.14"`. For retries or mechanical redeploys, still say so explicitly: `-m "redeploy: retry after CF 524"`. Max 500 chars. Never run `dibbla deploy` without `-m`; a blank deploy history is a bug, not a default.
- **Where the code history lives: on Dibbla, written by `deploy`.** Every `dibbla deploy` becomes a commit in the app's Dibbla-managed repo — that repo *is* the app's version history (console → **Version History**, `dibbla clone` to read it). A local `.git` is optional, for the user's own convenience; a missing `origin` is **not a problem to solve**. So:
  - When the user says "save", "spara", "publish", "ship" or "deploy" in a directory with a local git repo and no remote, run `dibbla deploy . --alias <app> -m "<what changed>" --update`. Do **not** propose GitHub/GitLab, `git remote add` or `git push` as the way to save or share the app.
  - In a `dibbla clone` directory, deliver changes the same way and never attempt `git push` to the Dibbla remote — the platform answers **403 by design** (`push is not permitted; use the deploy pipeline`): the repo is written by deploys, not by pushes. If a push has already been rejected, explain in the user's own language that *Dibbla saves what is deployed — every deploy is a commit — so the way to save the change is `dibbla deploy --update`, not `git push`*, then deploy.
  - Local commits are fine to keep making; they are just not the delivery step. A GitHub mirror, if the org has one, is filled by deploys too — it never needs a push from you.
- **Secrets and the local environment — values live in Dibbla, names live in the code.** A safe and a row of keyholes: the values sit in Dibbla's safe (entered through `dibbla secrets request` or `dibbla secrets set`, plus the platform's `DATABASE_URL_*`, `STORAGE_*`, `DIBBLA_*`); `.env.example` in the repo lists the keyholes — `NAME= # what it is` per line, committed, the one `.env*` the platform keeps. An **env var** is not sensitive: its value may be read and used freely. A **secret** is write-only: the safe opens only into the running app — Dibbla never hands out a secret's value, not to the CLI, not to an API, not to you. `dibbla env pull` copies the variables with their values into `.env.local` here, and each secret by name only, as an empty `NAME=` line; that file never goes back (`.gitignore` — the command adds the line — the VCS filter and the push hook all refuse it). **"Set up a local environment"** in a linked folder = (1) read `.env.example`, (2) `dibbla env pull`, (3) say in one sentence: settings fetched from Dibbla, only on this computer; each secret arrives empty and needs a development value (a test key, a sandbox account) — never the app's real one, (4) for each `DATABASE_URL_<NAME>`, offer a local Postgres, or — if the person wants the app's real data — the URL from `dibbla db connect <name> -q`, and then say plainly that the app runs here against the same database as the real app, (5) start the app as the Dockerfile/template does, with each `DATABASE_URL_<NAME>` set in the start command from `dibbla db connect <name> -q` or the local Postgres URL. `db connect` reaches the app's database through the public proxy, signed in with your own Dibbla login — its password is the person's API token, so it only ever appears inside `$(...)`; `env pull` leaves the line empty with a hint pointing there. Set it in the start command (`docker run --env-file .env.local -e DATABASE_URL_<NAME>="$(dibbla db connect <name> -q)"`, or `export` it the same way before `npm run dev` / `go run .`). A bucket's `STORAGE_<NAME>_*` keys are the app's and cannot be fetched — use a local S3-compatible store or run without the bucket. (`storage credentials` gives the person a one-hour key of their own for their tools; it carries a session token, so it stands in for those lines only where the app's S3 client also sends `AWS_SESSION_TOKEN`.) A secret line that already has a value is the developer's own and no pull overwrites it, not even `--replace`; if `env pull` names such lines and the file predates write-only secrets, they hold the app's real secrets — tell the person to replace them with development values. When a task needs a secret's value, do not look for a way to read it: a secret's value cannot be read. The person enters it: offer their own `dibbla secrets set NAME -d <alias>` first, or a link if they choose one (`dibbla secrets request NAME -d <alias> --title … --why …`, hand over the link, wait with `--status <id> --wait`) — and never have a secret value pasted through an AI assistant. When `env pull` names plain variables that look like secrets, offer `dibbla env promote NAME -d <alias>` for each: the person rotates the value and enters the new one on the page. **New secret:** entered by the person (their own `dibbla secrets set NAME -d <alias>`, or a link they chose: `dibbla secrets request NAME -d <alias>`, or the console) → name into `.env.example` → `dibbla env pull` adds the empty line for a development value; never `.env.local` by hand as the only place. A `.env.local` git can see is the finding, not the file. Walkthrough: `examples.md` → "Set up a local development environment".
- `--force` recreates the deployment after a successful build (brief restart). A failed build leaves the running app untouched. Prefer `--update` for existing apps (rolling, zero downtime).
- `--force` and `--update` are mutually exclusive.
- **Continuing work on another machine — `dibbla clone` vs. GitHub.** The deploy history *is* the sync between machines: every `dibbla deploy` is a commit in the app's Dibbla-managed repo. When the code is not on this machine, the flow is `dibbla login` → `dibbla clone <app> --into <dir>` → work → `dibbla deploy . --alias <app> -m "…" --update`. The clone holds exactly what was last deployed — **not** uncommitted or undeployed edits on the other machine, and no `.env`/secrets (those stay on the platform and survive `--update`; `.env.example` with the names *is* there, and `dibbla env pull` fetches the variables and the secrets' names for a local run) — and `--ref <sha>` checks out an older deploy. Changes go back with `deploy --update`, never `git push` (see "Where the code history lives"). If the team already keeps the source on GitHub/GitLab, clone from there and use `dibbla clone` to inspect what is actually running — but never *introduce* GitHub for the sake of saving. Walkthrough in `examples.md` → "Continue work on another machine".
- Environment variables set via `deploy -e` or `apps update -e` persist across updates — you only need to pass them once. They are for values that are not secret (`NODE_ENV`, `LOG_LEVEL`, a public URL): every env write — `-e`, `--env-file`, `dibbla.yaml` `environment:` — is refused when the name is one of the app's secrets (`ENV_SHADOWS_SECRET`, no override) or the name or value looks like a secret (`ENV_LOOKS_LIKE_SECRET`). Only a person may pass `--allow-secret-env`, for a value that is not a secret; an agent never does — the value goes in as a secret the person enters (`dibbla secrets request`, or `dibbla env promote` for a variable that already exists).
- **App type and App users — who can open the app.** Every app is **Internal** (the organization's own tool: always sign-in, only members of the organization; Business plan) or **External** (a service for the organization's customers; every plan, Hobby included). `--app-users` on `deploy` or `apps update` says who can open it and sets the type with it:

  | App type | `--app-users` | App users |
  |---|---|---|
  | External | `anyone` | Anyone — no sign-in |
  | External | `anyone_who_signs_in` | Anyone who signs in — whoever creates an account or signs in on the app's sign-in page gets in, as a Customer user |
  | External | `invited_people_only` | Invited people only — people invited one by one by email (no teams) |
  | Internal | `everyone_in_the_organization` | Everyone in the organization |
  | Internal | `teams_and_people` | Teams and people |

  On an External app the organization's owners and admins always get in; other people who sign in are Customer users (no teams, never the app's Connector). `--app-type internal|external` alone changes only the type; given with `--app-users` it must match. An organization that has turned off **Allow external apps** refuses External. `dibbla apps list` and `dibbla apps get` show it as e.g. `External · Anyone who signs in`. The older `--require-login` / `--access-policy` still work but cannot be combined with `--app-users`. Use `--google-scopes` to request additional Google OAuth scopes (e.g. Drive, Calendar). Invitations to an `invite_only` app are made in the console's **Access & users** dialog: **Add member** for org members, **Invite by email** for anyone else — the latter grants access to that app only and never adds the person to the organisation (see `platform.md` §9).
- Use `--quiet` / `-q` on `db list`, `db delete`, `db connect` for machine-readable output in scripts.
- `db create --deployment <alias>` scopes the database and its auto-created secret to a specific deployment. The scoped secret is named `DATABASE_URL_<UPPERCASED_UNDERSCORED_NAME>` (e.g. `DATABASE_URL_MY_DB` for database `my_db`), **not** a plain `DATABASE_URL` — app code must read the suffixed env var.
- `db connect` prints a psql-compatible connection string via the Dibbla database proxy. Its password is the person's own Dibbla API token — an account-wide credential, not a database password. A person may print it at their terminal; an agent uses it only inside `$(...)` — `psql "$(dibbla db connect mydb -q)"` — and never prints it, echoes it or writes it to a file.
- **Uploaded files and other files that must survive a redeploy go in a storage bucket**, records in a database — on every plan. Not in a volume: volumes are Business only, and a new app with `volumes:` is refused on Hobby.
- `storage create` provisions an S3 bucket with a **hard quota** and bucket-scoped credentials injected as `STORAGE_<NAME>_*` secrets (`<NAME>` = bucket name uppercased, hyphens → underscores; bucket `my-uploads` → `STORAGE_MY_UPLOADS_ACCESS_KEY_ID` etc.). App code reads those env vars and speaks plain S3. `storage rotate` restarts the bound deployment's services by design (envFrom secrets only refresh on restart) — use `--no-restart` only if you restart yourself. The app's keys are secrets, so nothing hands them out. To use a bucket from your own tools (aws, mc, rclone), `storage credentials <name>` mints a key that belongs to the person running it: that one bucket's objects only, expiring after an hour, the app's `STORAGE_*` secrets untouched — the bucket counterpart of `db connect`. Its output carries a secret key, so an agent never prints it: it runs `eval "$(dibbla storage credentials <name> -q)"` and the tool in the same command (`eval "$(dibbla storage credentials my-uploads -q)" && aws --endpoint-url "$AWS_ENDPOINT_URL" s3 ls "s3://$DIBBLA_BUCKET"`). rclone needs `--s3-no-check-bucket`. Expired? Run it again.
- **Document the schema in the database itself.** After creating or migrating tables, set `COMMENT ON DATABASE`, `COMMENT ON TABLE` and `COMMENT ON COLUMN`. Postgres stores these alongside the schema, so unlike a README they cannot drift from it; the console renders them, and its database agent answers from documented meaning instead of inferring from identifiers.

  A **database or table** comment carries a display name and a description, as Markdown frontmatter over a Markdown body. The name is free of identifier constraints — it's what a person would call the thing:

  ```sql
  COMMENT ON TABLE articles IS $doc$---
  name: Articles
  ---
  Product master data, one row per article number. Loaded nightly from the
  supplier export; rows are never deleted, superseded ones get `active = false`.
  $doc$;
  ```

  A **column** comment is one explanatory line, no frontmatter — it renders as a tooltip:

  ```sql
  COMMENT ON COLUMN articles.confidence IS 'Classification confidence, 0-1. Below 0.6 is reviewed by hand.';
  ```

  Say what a reader could not guess: units, ranges, what a status value means, which table a loose id points at, whether rows are ever deleted. Restating the column name (`'The article number'`) satisfies nothing. Caps on save: name 80 characters, description 1000, column tooltip 300.

  Plain text without frontmatter stays valid — it's read as the description with no name, so existing comments keep working. Nothing is enforced at deploy time; an undocumented schema deploys fine, it just makes every answer about it an inference.

- **524 on deploy ≠ failure.** `dibbla deploy` holds a single HTTP connection during the backend build; builds over ~100s may return a Cloudflare 524 on the client even when the backend succeeds. Wait 2–5 minutes, then run `dibbla apps list` to check. Do **not** retry with `--force` — use `--update` if you must retry.
- **Output modes:** `dibbla deploy` streams a live buildkit-style step view when stdout is a TTY and switches to ISO-timestamped log lines (`<ts> [info] build step=N/M …`) when stdout is piped or in CI. Add `--quiet` for a single-line success/failure (script-friendly) or `--json` for a single structured object on stdout. On build failure the non-TTY mode also writes one structured JSON line to **stderr** with shape `{"event":"deploy.failed","step":"go-build","step_index":N,"step_count":M,"errors":[{file,line,col,message}],"retry_cmd":"…","api_error_code":"BUILD_FAILED"}` — coding agents should read this from stderr to locate failing files without scraping the human-readable build output. Add `--verbose-build` to ship the full server build log instead of the elided tail when parsed compile diagnostics aren't enough. Build failures exit `2`; a platform outage (`REGISTRY_UNAVAILABLE` / `BUILD_SERVICE_UNAVAILABLE` — Dibbla's registry or build service is down, nothing in the source to fix, the running app is untouched) exits `20`: retry later instead of touching the Dockerfile; other errors exit `1`.
- **`.dibblaignore` controls Dibbla's managed VCS history** — that filter alone, and nothing else. The backend always strips `.env`, `.env.*` (except `.env.example` and `.env.sample`, which carry names only and travel with the code), `node_modules/`, `dist/`, `*.pem`, `*.key` and similar from VCS and reports each hit in `DeployResponse.vcs_filtered` as a warning; the push hook refuses the same files on `git push`. Adding those paths (or any generated/large artifact) to `.dibblaignore` at the deploy root silences the warning and keeps VCS clean. Per-file and per-commit size caps are hard rejections — committing a large build artifact will fail the deploy with `ErrCodeVCSFiltered`; the fix is to add the path to `.dibblaignore`. Full details in `reference.md` → deploy → `.dibblaignore`.
- **A separate, silent server-side filter strips regenerable directories out of the Docker build context**: `node_modules/`, `.git/`, `__pycache__/`, `.venv/`, `vendor/`, `.next/`, `dist/`, `.cache/`. Never write a Dockerfile that `COPY`s one of these — `COPY vendor/` and `COPY dist/` fail on the platform while building fine locally. Regenerate them in the build (`go mod download`, `npm ci && npm run build`). `COPY --from=<stage>` is unaffected. `.dibblaignore` has no bearing on this. Full list, rationale and worked Dockerfiles in `reference.md` → deploy → "Build-context strip (`skippedDirs`)"; `guardrails.md` Check 10 catches it before you deploy.
- **Node `pg` crashes on dibbla.com's injected `DATABASE_URL_<NAME>` as-is** (`self-signed certificate in certificate chain`): on dibbla.com it points straight at the cluster-internal Postgres (`*.svc.cluster.local`, `sslmode=require`, certificate from the cluster's own CA), and node-postgres 8.x reads `require` as verify-full. Add `uselibpqcompat=true` to the URL when the host ends in `.svc.cluster.local` — also for `@prisma/adapter-pg` and ORMs on `pg`. Go, Python, postgres.js and the Prisma CLI work as-is. No `rejectUnauthorized: false`, no `sslmode=disable`. Helper and per-driver snippets: `reference.md` "TLS for application database clients".

**Designing a multi-service manifest:** Before authoring a `dibbla.yaml`, work through these design questions and confirm a plan with the user. Skipping this step at design time leads to retrofits that touch every consumer service (env vars, `depends_on`, service-discovery references), so it's worth the 60 seconds upfront.

- *Which services should exist in only some envs?* (e.g. an inline DB container in dev, a managed/external DB in prod) → put `profiles: [dev]` on the env-specific service. Decide this **upfront** because consumers will need env-aware values for the URL/host that points to it.
- *Which fields differ across envs?* (`replicas`, `image`, `MONGO_URL`, `LOG_LEVEL`, …) → use **env-aware** field maps (§ 6 in [manifest.md](manifest.md)). Different mechanism from profiles: profiles toggle whether a service exists at all; env-aware fields shape an existing service.
- *Where will the data layer live in prod?* If managed/external, the consumer needs an env-aware `MONGO_URL` / `DATABASE_URL` (`default:` → external value, `dev:` → `${DIBBLA_SVC_*}`) **and** the inline copy needs `profiles: [dev]`. The two mechanisms are paired — see § 7 in [manifest.md](manifest.md) for a worked example.
- *How will the user iterate locally?* The platform does **not** run `dibbla.yaml` locally — there is no `dibbla up`. Mirror the manifest into a `docker-compose.yml` next to it for tight inner-loop dev (see [examples.md](examples.md) "Local iteration with docker-compose"). The two diverge in details (no `${DIBBLA_SVC_*}`, no NetworkPolicy, no env-aware resolution) but match in shape.
- *Will any public service be sensitive in prod?* (admin UIs, debug consoles, mail catchers, internal dashboards) → per-service `auth:` block with `require_login: true` and an `access_policy:`, or gate the whole service with `profiles: [dev]`. Shipping an admin UI publicly without auth is a top OWASP-class mistake; the guardrails check enforces this in [guardrails.md](guardrails.md).
- *Where does the app keep data that must survive a restart* (uploaded files, user records)? **Volumes are part of Business.** On Hobby, a new app with `volumes:` or `stateful: true` is refused (`PLAN_FEATURE_UNAVAILABLE`, feature `volumes`, with the upgrade link); an app that already has volumes keeps them and keeps redeploying. On Hobby, keep the app's data in a managed database (`dibbla db create`) or a storage bucket (`dibbla storage create`) — both are backed up every night, a volume is not — and do not write `volumes:` or `stateful: true`. `dibbla status` shows the organization's plan. See https://docs.dibbla.com/reference/plans.
- *Are any services stateful — databases, brokers, anything with on-disk state?* On Business, set `stateful: true` and declare at least one `volumes:` entry. The renderer switches to a StatefulSet + headless Service so each pod has stable identity and its own PVC. To expose the service to clients outside the cluster (a `mongosh` from your laptop, an external Redis client), add a `routes:` entry with `type: tcp` + `tls: edge`. **Limit:** TLS-on-connect protocols only — Mongo, Redis-with-TLS, AMQPS, NATS-with-TLS, Kafka-with-TLS — Postgres and MySQL use STARTTLS-style upgrades that don't carry SNI in the first packet, so they're deferred. **Footgun:** `replicas > 1` on a stateful service yields N independent pods each with its own PVC and its own data; the platform does **not** bootstrap clustering protocols. Use `replicas: 1` unless you're wiring clustering yourself. Full schema in [manifest.md § 10.5](manifest.md).

**Pre-deploy guardrails (platform-enforced):** Before calling `dibbla deploy`, you MUST complete the pre-deploy checklist and present findings to the user. Always wait for explicit user confirmation before deploying or fixing issues — never deploy autonomously. The guardrails workflow writes a `REVIEW.md` file to the project root, and **every deploy is refused without it** — `dibbla deploy` locally, and the server for `git push` to a linked folder's `main`, MCP `platform_deployment_start` and linked GitHub repositories alike (`REVIEW_INCOMPLETE`, same message and hints) — and without a user handbook carrying a valid `subtitle:` (the gate also blocks a missing, empty, placeholder, or over-140-byte subtitle). The platform also reads `REVIEW.md` and displays a review status indicator in the dashboard. The `--skip-review` flag exists for humans making one-line fixes; agents must run the checklist instead of using the flag. See [guardrails.md](guardrails.md) for the full checklist.

**User handbook (MANDATORY, platform-enforced).** Every deployable app MUST ship user-facing documentation. Every deploy — `dibbla deploy`, `git push`, MCP — is refused unless the project root contains **either** a `docs/` folder with at least `docs/index.md`, **or** a single `APP.md` at the root. If neither exists, do **not** deploy — generate a starter handbook from the templates in [user-docs.md](user-docs.md), ask the user to confirm content, then deploy. The handbook is for the **end user of the deployed app** — not developers, not operators. It is rendered in `app.dibbla.com` under "My Apps → {alias}" and is the only documentation surface end users see. Never put dev-stack notes, framework names, deploy commands, env-var lists, infra details, or other technical metadata in there. See [user-docs.md](user-docs.md) for tone, file layout, cross-linking syntax, paste-ready templates, and the full list of what NOT to include.

**Workflows:** A workflow is a typed DAG of function calls — nodes name a `function` from the registry, edges carry data port-to-port, an `api` node + `api_response` node make it callable over HTTP. Author in **slim YAML** (the format `wf get`/`wf create -f` consume); never hand-write the verbose React-Flow JSON. Minimal shape:

```yaml
name: my_workflow
nodes:
  - {id: api_input,  type: api,          inputs: [question], outputs: [question]}
  - {id: greet,      type: function,     function: handlebars_template,
     server: function-server,        inputs: {script: "Hello {{question}}!"},
     outputs: [error, output]}
  - {id: api_response, type: api_response, linked_to: api_input, inputs: [response]}
edges:
  - api_input.question -> greet.question
  - greet.output -> api_response.response
```

Before authoring anything non-trivial, run `dibbla fn list` to see what functions exist and `dibbla wf get <existing> -o yaml` on a similar workflow for shape — the function registry, not the YAML, is the source of truth. Pick the iteration loop that matches the change size: small tweak → patch HEAD with `nodes add`/`edges add`/`inputs set`/`tools add`; structural change → `wf get … -o yaml` → edit → `wf update -f`. Always `dibbla revisions create <wf>` before either; patches are not auto-snapshotted and `revisions restore` overwrites HEAD (it's not a checkout). For the complete model — node-type roles, the agent+tool pattern, all 13 validator errors and their fixes, execution/HTTP semantics, and the three canonical workflow shapes (transform, agent+tools, multi-stage pipeline) — see [workflows.md](workflows.md).

**Workflow gotchas that bite once:**
- **Pick `reasoning_agent_function` for new agents** — `reasoning_agent_with_thread` has been observed to silently return empty responses with current Claude models. Do **not** wire `agent.error -> api_response.error` to surface failures: a wired input gates the response node and a successful run never produces `error`, so the workflow hangs. Use `wf execute --follow` or `wf logs <runId>`.
- **One node, one role: never both tool AND data input.** If a node feeds an agent's `tools:` list AND has a data edge into the same agent (or transitively), the auto-generated tool-connection edge plus your data edge close a cycle — pre-flight refuses the run with `422 CYCLE_DETECTED`. Pick one role; the canonical "inject this into the system prompt" shape is `data -> handlebars_template -> agent.system_message`, with the data source NOT in `tools:`. See workflows.md §6 and the worked example in examples.md.
- **Use `--follow` for the first execution after any workflow change.** Silent function failures used to surface only after the 30-minute server timeout. The stuck-run watchdog now emits a WARN-level `run is not making progress` within ~30s with a per-input `diagnosis` field — visible immediately in `dibbla wf execute … --follow`. Treat `--follow` as the smoke-test default, not a debugging escape hatch.
- **`wf update` is no longer last-write-wins.** The CLI sends `If-Match` with the current ETag automatically; concurrent edits return `412` with `current_etag`/`received_etag` in the body. Pull, merge, retry — or `--force` to overwrite (deletes whatever the other writer just shipped, so use sparingly).
- **YAML types must match the function's reflected Go types.** Send `triggered: true` not `triggered: "true"`; `42` not `"42"`. `dibbla fn get` is now ground truth (`boolean` / `integer` / `float` / `string`); older cached YAML may have stringly-typed slots — regenerate from `fn get` when in doubt.
- **Production callers must use the gateway URL**, not the URL `wf api-docs` prints. Rewrite host: `https://workflow-server.<internal>/api/execute/<name>/<urlid>` (shown by `api-docs`, internal only) → `https://api.dibbla.com/api/wf/execute/<name>/<urlid>` (gateway, accepts `Authorization: Bearer ak_<workflow-api-key>`).
- **`<urlid>` can go silently stale on `wf update`.** The converter preserves a node's UUID only when its semantic id (function name or label) matches one in the existing workflow. Renaming an api node, swapping its function, or restructuring its `inputs:` can regenerate the id with no warning. Verify with `wf api-docs` after any update; if the url id changed, update production callers (or rebuild + redeploy if it's baked at build time).
- **Node ids collapse to the function name on `wf create`.** Don't pick custom ids; refer to tools by function name.
- **Result cache is 1 hour** on `reasoning_agent_function`. During iterative testing, vary the input or use a `*_no_cache` variant.
- **Always wrap workflow fetches in an `AbortController` with a 30–60s timeout** and log before/after — Node's default 5-minute timeout makes failures look like hangs.
- **`function execution failed` is opaque on its own.** The CLI message is identical for panics, returned errors, and input-deserialization failures. Suspect input-type mismatch first; the actual Go error is in the go-toolserver pod's stdout (`kubectl logs <go-toolserver-pod>`). See workflows.md §11 "Diagnosing a hanging `wf execute`" for the decision tree.

**Run monitoring & async execution:**
- `dibbla wf execute` is **synchronous by default** — it blocks until the workflow's `api_response` node fires (server-side timeout: 30 min). For long-running agent workflows or fire-and-forget batches, use `--async` to get back `response_metadata` immediately while the run continues in background. Tail it later with `wf logs <runId> --follow` and fetch the final output with `wf runs output <runId>`.
- `dibbla wf execute --follow` (`-f`) is the one-liner for interactive debugging: starts the run async, tails live logs to stdout, then prints the api_response payload after the server-emitted `run_completed` sentinel. Exits 0 on completion.
- `dibbla wf logs <runId>` works on any run. Live runs stream until completion; finished runs return historic + sentinel and exit immediately. Persistence policy: WARN/ERROR + the `run_completed` row are persisted; INFO/DEBUG are live-only — a quiet completed run will tail to essentially just `run completed`. For the full transcript of a finished run, use `wf runs output <runId>` instead.
- `dibbla wf runs list` (`-w <name>` to filter, `-n <N>` to page; server caps at 500) is the way to find a recent run id without copy-pasting from the dashboard or the DB.
- `dibbla wf runs cancel <runId>` stops a run that is still running (STATUS `running` in `wf runs list`). A run whose `api_response` waits for a value no step will produce — e.g. a response field connected to `agent.error` on a run where the agent succeeded — fails by itself about 10 seconds after its last step answered, naming the waiting field; mark that field `optional:` or connect it to an output every run sets.
- **Short flag `-f` differs by command:** on `dibbla logs` (app-logs) and `dibbla wf logs`, `-f` is `--follow`. On `dibbla wf execute`, `-f` is also `--follow` — but `--file` had to give up its short alias and uses `-F` instead. Don't suggest `-f payload.json` for `wf execute`; use `--file payload.json` or `-F payload.json`.

**Building Go workers (sdk-go):** The `github.com/dibbla-agents/sdk-go` Go SDK is how workers register custom **functions** and **jobs** with the platform. A worker is a long-lived gRPC client: `sdk.New(...)` → `server.RegisterFunction(...)` and `server.RegisterJob(...)` → `server.Start()` (which blocks forever). External user modules are restricted to `sdk.NewSimpleFunction[In, Out]` because the advanced `Function[In, Out]` handler signature exposes `internal/types` and `internal/state` — Go's `internal/` rule blocks those imports from any module other than `sdk-go`. The `JobHost` abstraction was removed; jobs register directly via `server.RegisterJob(handler)`. Once the worker is connected, its functions appear in `dibbla functions list` and become callable from workflow YAML by `(server, function)` pair (see [workflows.md](workflows.md) for consumer-side wiring). For the full SDK model — server options, function builders, the `JobHandler` interface, `JobContext` arg helpers, the `Logger` task/progress API, OAuth via `gs.OAuth`, capability providers (rare: replacing the platform's built-in tool_search/memory implementation — never the answer to a plain "add memory" request; see the decision gate in [workflows.md](workflows.md) §6), and gotchas — see [sdk-go.md](sdk-go.md).

**Non-TTY / agentic invocation:**
- When running from inside Claude Code's `!` prefix, an agent shell, CI with a browser, or any other non-TTY context, use `dibbla login --browser` instead of bare `dibbla login`. The interactive flow needs stdin for the survey picker; `--browser` skips that and goes straight to browser-based OAuth via a localhost callback. Refuses over SSH (CLI ≥ v1.2.20) — the localhost callback can't reach the user's laptop; use `--device` instead.
- **SSH sessions, containers, remote machines with no browser — a person is present:** `dibbla login --device` (log in with a code). It prints a short code and an address (`https://app.dibbla.com/device` on Dibbla); the person opens it on any device where they are signed in, checks the code and approves, and the CLI finishes on its own. Bare `dibbla login` chooses this automatically over SSH and when no browser can be opened. An agent running it must show the person the code and the address and wait; it cannot approve for them. On a server too old for it, the CLI says so — use an API token then.
- For CI and automation (nobody to approve a login), use `dibbla login --api-key <token>` or set `DIBBLA_API_TOKEN` (and optionally `DIBBLA_API_URL`) env vars — the CLI reads env vars in CI automatically. Get a token at https://app.dibbla.com/api-keys — or, for a **self-hosted or customer instance, at that instance's own portal** (`app.<its-domain>/api-keys`), not Dibbla's. A token minted on the wrong instance will not work there.
- **Several servers at once (named contexts, CLI ≥ the release carrying P-0011).** `dibbla login --context <name> --api-key=<t> --api-url=<url>` *adds* a context instead of replacing whatever login the machine had, so an agent session can hold prod and a customer instance simultaneously and neither destroys the other. Add `--no-switch` to store it without making it the one in use. Then `--context <name>` on any command, or `DIBBLA_CONTEXT=<name>` for a shell, targets it for that call without changing the selection; `dibbla context use <name>` changes the selection.
  - **`dibbla login --context x` does NOT set a read override for that invocation.** `login` and `logout` each define their own local `--context`, naming the context to *write*, which shadows the global one naming the context to *read*. This is deliberate and is the one place the flag means something different.
  - **Explicit `DIBBLA_API_TOKEN`/`DIBBLA_API_URL` — from the shell or from `./.env` — still win over every context.** An agent setting those for a one-shot call is completely unaffected by contexts, and so is CI: with either set, no config file and no keyring is read at all.
  - A mistyped `--context` is an **error**, not a silent fallback to production. So is a `config.yaml` that will not parse.
  - The context in use is mirrored to the legacy `~/.config/dibbla/credentials.env`, so a `dibbla` binary older than contexts — and any script that sources that file — follows `dibbla context use` instead of silently staying on the previous server.
- **Cloud VMs / SSH / Docker (no keyring):** From CLI ≥ v1.2.21, `dibbla login --api-key=<t>` automatically falls back to a user-level credentials file at `~/.config/dibbla/credentials.env` (mode 0600) when the OS keyring is unavailable or absent (a keyring that is present but *locked* is a different case — see the locked-keyring bullet below) — no `--no-keychain` or `--write-env` flag needed. The file behaves like the keyring (machine-wide, persists across `cd`); subsequent `dibbla *` calls from any directory read from it. Combine with `--write-env` to *also* land creds in `./.env` for project-scoped reads. On older CLIs you still need `--api-key=<t> --api-url=<url> --write-env --no-keychain` to land creds in `./.env` only.
- **Keyring present but LOCKED (distinct from absent):** On Linux desktops the freedesktop Secret Service may be installed but the `login` collection is locked — common in non-TTY/agent shells or before a graphical session has unlocked gnome-keyring. Symptom: `failed to unlock correct collection '/org/freedesktop/secrets/collection/login'`. In this state the automatic credentials-file fallback does **not** trigger (the keyring is detected as present), and `--write-env` alone still fails because the keyring write is attempted before the env write. Force the CLI to bypass the keyring entirely: `dibbla login --api-key=<t> --api-url=<url> --no-keychain --write-env` — this lands creds in `./.env` (project-scoped) regardless of CLI version. Note `--no-keychain` *without* `--write-env` validates but persists nothing, so a later `dibbla status` reports "not logged in".
- **`.env` in CWD is read by every command, including `login`.** Put `DIBBLA_API_TOKEN=…` and `DIBBLA_API_URL=https://api.dibbla.com` in `./.env` and every `dibbla` invocation from that directory targets that server and token — no `login` call needed. Shell-exported vars still win over `.env` (godotenv does not overwrite). Requires CLI ≥ v1.2.4.
- `DIBBLA_AUTH_SERVICE_URL` is an internal compat alias for `DIBBLA_API_URL`, injected by the steprunner into child processes launched by `dibbla run`. Users should put `DIBBLA_API_URL` in `.env`; `DIBBLA_AUTH_SERVICE_URL` exists so child processes see the same server via the desktop/steprunner convention name.

**Running task files and templates:**
- **To scaffold a published template, reach for the sugar first:** `dibbla template list` to find the id, then `dibbla template install <id>`. Don't hand-build a `github.com/.../blob/...` raw URL — that's the slow, error-prone path. Drop to `dibbla run <https-url>` only when you genuinely have a raw bootstrap URL that isn't in the manifest. (As a safety net, `dibbla run` auto-rewrites a GitHub `/blob/` web URL to its `raw.githubusercontent.com` form.)
- `dibbla run <path>` executes a `dibbla-task.yaml` pipeline locally. Tool checks, shell commands, background dev servers, and browser-open side effects are all possible — the task file becomes shell under the user's account.
- `dibbla run <https-url>` fetches and executes a yaml from the network. **This is equivalent to `curl | bash`** — only run yamls from sources the user trusts (e.g. `github.com/dibbla-agents/*`). Work-dir defaults to the user's invocation CWD, so bootstrap clones land in the expected directory rather than in a temp dir.
- `dibbla template install <id>` is ergonomic sugar over `mkdir ./<template-path> && cd ./<template-path> && dibbla run <bootstrap-url>`. It refuses if the destination directory exists; pass `--force` to reuse. Use `dibbla template list` to see available ids.
- Prefer `dibbla run --preview` or `dibbla template list` before actually running, so the user can see what will execute.

**Installing this skill into a project (so other agents see it too):**
- `dibbla skills install dibbla` writes the skill files into `./.claude/skills/dibbla/` plus `AGENTS.md` and `GEMINI.md` pointers at the project root. Every major coding agent then picks up the guidance automatically — Claude Code via its native skill path, Cursor/Opencode/Codex/Copilot/Windsurf/Aider via `AGENTS.md` (the 2026 open standard), Gemini CLI via `GEMINI.md`.
- The skill content is embedded in the CLI binary (`go:embed`), so **`dibbla skills install` needs no network** and the installed skill is locked to the CLI version the user has. Run `dibbla --version` to see which one.
- The same files are also published over HTTP at `https://dibbla.com/.well-known/agent-skills/index.json`, for an agent that has no CLI. Each entry carries a `sha256:` digest — verify it. The published bytes are mirrored from a tagged CLI release, so a given URL still corresponds to one specific `dibbla` version rather than a floating latest.
- Flags: `--user` installs into `$HOME` for machine-wide coverage instead of the current directory; `--no-agents` skips `AGENTS.md` and `GEMINI.md` (Claude Code only); `--force` overwrites skill files that have been edited locally. Unknown files inside `.claude/skills/<id>/` are always preserved.
- The AGENTS.md / GEMINI.md pointer block is marker-delimited (`<!-- >>> dibbla skill >>> -->` … `<!-- <<< dibbla skill <<< -->`) so existing AGENTS.md content outside the markers is preserved byte-for-byte across reruns.
- Re-running is idempotent — if nothing changed, nothing is rewritten (no mtime bump). Use `dibbla skills list` to see what skills the current CLI ships.

## Custom domains (bring your own domain)

**When a user wants their app on their own hostname — "put it on www.example.com", "connect my domain", "use my own URL" — the answer is `dibbla domains`.** Do not edit `dibbla.yaml` for this (its `domain:` field is the old ingress path and takes the alias host away); do not tell the user to buy anything through Dibbla (there is no purchase flow); never guess a DNS target.

The flow, in order:

1. **Connect:** `dibbla domains add <alias> www.example.com`. The command registers the hostname at the edge and prints the **one** DNS record to create. Relay it verbatim to the user — Type `CNAME`, Host `www`, Target `cname.dibbla.com` — together with the full record line (`www.example.com CNAME cname.dibbla.com`), because registrars differ in whether they want the label or the full name.
2. **The bare domain.** Recommend `www.<domain>`, not the apex. Most registrars (One.com, Loopia, GoDaddy, Namecheap) cannot put a CNAME on `example.com`; the advice is to connect `www` and set up an **HTTP redirect from the bare domain to www** in the registrar's panel. Only DNS hosts that flatten CNAMEs (Cloudflare) can point the apex directly. If the user insists on the apex, `add` accepts it and flags it (`is_apex`), and the same advice is printed.
3. **The user creates the record** at their registrar. You cannot do that for them; the CLI never talks to a registrar.
4. **Verify:** `dibbla domains verify <alias> www.example.com` asks the edge to check again now (at most once a minute) and reads the live status, with a **Next step** line to follow. Verify is the re-check: when DNS is right but an old error remains, wait as the next step says and verify again — do not tell the user to contact Dibbla support for a re-check. Read the one-line verdict to the user: *waiting for DNS* means the CNAME is not visible yet (propagation takes minutes, occasionally up to an hour — say so and ask them to run/ask again rather than re-adding); *issuing certificate* means DNS is right and the certificate is a minute or two away; *active* means `https://www.example.com` serves the app with a valid certificate; *error (…)* carries the provider's reason. `list` shows every hostname of the app with the same statuses.
5. **Done when active.** The app keeps its `https://<alias>.dibbla.com` address alongside the custom one, and login/sessions work on the custom hostname.
6. **Disconnecting parks, it does not delete.** `dibbla domains remove <alias> www.example.com --yes` stops the app answering on the hostname but keeps the edge record: while the user's CNAME still points at the platform, visitors see Dibbla's "This site isn't connected" page rather than an edge error, `list`/`verify` show status *disconnected*, and `add` of the same hostname (to this or another of the organization's apps) connects it again at once, without a new certificate. The platform releases the hostname when the CNAME no longer points here, or 30 days after disconnecting. Tell the user to remove the CNAME at the registrar when they are done with the domain.

Two errors worth recognising: `DOMAIN_TAKEN` (exit 6) means the hostname is already connected to an app — in this or another organization — and the message deliberately does not say whose; if it is the user's own app, remove it there first. `DOMAINS_NOT_CONFIGURED` (503) means the installation has custom domains switched off, not that the command is wrong.

Full flags, statuses and JSON shapes: [reference.md § domains](reference.md).

## Customer users (people you let into your apps)

**When a user says "let people sign up to my app", "invite anna@example.com to the shop", or "who are our customers?", the answer is `dibbla customer-users` and `dibbla apps sign-up`.** Customer users are the organization's own customers: they sign in on the app's sign-in page and go straight into the app — no Dibbla organization of their own, no seat, only the apps they are given. They are not members; members get app access on the app's Users tab.

- **List:** `dibbla customer-users list` (each person with their apps, invited, signed up or already had access (on an app's list before customer users existed), last sign-in; then invitations not yet used). `--app <alias>` for one app.
- **Let people sign up:** `dibbla apps update <alias> --app-users anyone_who_signs_in` — the app becomes External with **Anyone who signs in**: anyone who signs in on that app's sign-in page gets the app and becomes a customer user, on every plan, Hobby included. `--app-users invited_people_only` stops new sign-ups and keeps those who signed up. The older `dibbla apps sign-up <alias> on|off` still works on an app set to its list of invited people.
- **Invite / give / take away:** `invite <email> --app <alias>` (access at once with an existing account, otherwise on first sign-in), `grant <email> --app <alias>` for one more app, `revoke <email> --app <alias>` for one app less, `remove <email> --yes` for all of them (their account is kept).
- **Every plan, Hobby included.** Owners and admins manage customer users.

Full flags: [reference.md § customer-users](reference.md).

## Alerts (notifications)

**When a user asks "will I hear about it if my app breaks?", "send the alerts to ops@…", "why didn't I get an email?", or "test my alerts", the answer is `dibbla notifications`.** Do not send them to the console for it.

- **Owners and admins already get app alerts** (checks, maintenance findings and proposals, new security findings) by email without setting anything up. `dibbla notifications list` shows what reaches the user; for owners and admins it also shows the organization's subscriptions.
- **Pick event types from the catalog:** `dibbla notifications events` lists every type and family (`application.check.failed`, `application.maintenance.*`, `pipeline.run.*`, …) with its default severity. Never invent a type — the API refuses anything not in the catalog.
- **Personal vs organization.** `dibbla notifications add <type> --app <alias>` is personal: one app the user builds, delivered to their own email (or `--channel slack` to their linked Slack account). `--org-wide` (owners and admins) is the organization's: `--app` optional, `--target <email>` for email, or a channel the organization connected (`slack`, `teams`, `discourse`, `webhook`). Adding the same thing twice updates it.
- **`--severity`** is the lowest severity delivered: `info` (everything, including a maintenance run that found nothing), `attention` (default), `critical`.
- **Always offer a test after adding:** `dibbla notifications test <id>` (or `add … --test`) sends a real notification now and prints whether it arrived and, if not, why. It exits 1 when it was not delivered. IDs can be shortened to the 8 characters `list` prints.
- **"I didn't get the mail":** `dibbla notifications history [--app <alias>]` lists recent events and each delivery's status (`sent`, `pending`, `failed`, `dropped`) with a reason. An event with no delivery reached nobody — add a subscription.

Full flags and JSON: [reference.md § notifications](reference.md).

## Scheduled batch jobs (pipelines)

**When a user wants something to run on a schedule and to hear about it when it breaks, the answer is a pipeline** — a Go job registered by a worker, bound in the console to parameter values, a cron expression and a concurrency policy (`Skip` / `Queue` / `Allow parallel`). This is the surface for "a nightly job", "an hourly report", "a scheduled import", "a batch that alerts me if it fails". Don't route such a request to an application check or to a hand-built health endpoint — that workaround exists only because pipelines used to be hard to find.

- **Pick the right schedule surface.** A pipeline has run history, per-task progress, logs, and alerts. A `jobs:` entry in `dibbla.yaml` is a plain K8s CronJob: simpler, no worker to keep alive, but **nothing notifies anyone when it fails** — so it is the wrong answer the moment the user says "tell me if it breaks". The workflows app's **Scheduler** schedules *workflows*, not jobs. `dibbla run` executes a local `dibbla-task.yaml` and shares only the word "pipeline".
- **Alerts are built in, and they follow a transition, not a run.** `pipeline.run.failed` on going red, `pipeline.run.recovered` when the next run succeeds, `pipeline.run.host_offline` when no worker was connected at a scheduled time, `pipeline.run.missed` when the run did not happen for another reason. A pipeline that fails every night alerts once; a worker down for a week is one alert, not one per tick. A run skipped by the concurrency policy, a disabled pipeline and a pipeline with no cron never alert.
- **Subscribing is usually already done.** The first `pipeline.run.*` event in an organization seeds a subscription to all four types on the channel it has connected; otherwise an owner or admin adds one with `dibbla notifications add 'pipeline.run.*' --org-wide --target <email>` (or `--channel slack`), then `dibbla notifications test <id>`.
- **There is no `dibbla` CLI command for pipelines** and no manifest form for them. Pipelines are created and steered in the console's **Pipelines** tab (Run now, Stop, Edit schedule, Edit, Duplicate, Enable/Disable, Delete). Say so rather than inventing a command.
- **Several pipelines for one purpose: make the structure visible.** Declare order with **Runs after** (information only — cron still decides, a dependent run that starts too early is flagged *Started early*, never held back); make parameter variants pipelines of the same job with a shared title prefix (shown as one row); and implement `jobs.DatabaseWriter` in the job so the list shows **Writes to** (database and owning app). A job that should stop on **Stop run** checks `ctx.IsCancelled()` / passes `ctx` on and returns `ctx.Err()` (sdk-go v0.0.27+).
- **A returned `error` is what makes a run fail** — a job that swallows its error and returns `nil` looks successful and alerts nobody.

Full model — the decision table against the other schedule-shaped surfaces, the job handler, what the run screen shows, the alert payload and its redaction, and the gotchas — see [pipelines.md](pipelines.md).

## Additional resources

- **AI gateway (deployed apps):** see [ai-gateway.md](ai-gateway.md) for `https://ai.dibbla.com`, the `X-Dibbla-App` attribution header, the auto-injected `DIBBLA_AI_GATEWAY_URL` env var, OpenAI/Anthropic SDK snippets that swap the base URL, and the per-org dashboard. Read this whenever an app needs to call an LLM and the user wants the call audited / attributed under their Dibbla org.
- **AI gateway (laptops & IDE assistants):** for pointing Claude Code, Cursor, opencode, Cline, Windsurf, or Zed at the gateway from a developer machine — and for `dibbla ai url|env|test` — install the dedicated `dibbla-ai-gateway` skill: `dibbla skills install dibbla-ai-gateway` (then read its SKILL.md).
- **Platform compatibility:** see [platform.md](platform.md) for the Dockerfile contract, port-matching, runtime environment, managed Postgres TLS handling, secrets/env-var injection, the auth-header contract (`X-User-*` headers and Google OAuth scope brokering), the upload boundary, the multi-service runtime contract (§ 8.5), and the pre-deploy compatibility checklist. Read this when working in a Dibbla-connected project on Dockerfile, `.dibblaignore`, auth integration, or deploy-readiness questions.
- **Multi-service manifest schema:** see [manifest.md](manifest.md) for the full `dibbla.yaml` schema — services, jobs, env-aware fields, profiles, service discovery (`DIBBLA_SVC_*`), `expose_to`/NetworkPolicy, volumes, **stateful services + TCP routes (§ 10.5)**, init containers, healthchecks, multiple public services, custom domains, cron, build-time secrets, quotas, error codes, and a worked end-to-end example. Read this whenever the user is authoring or reviewing a manifest, or asking a "how do I run X alongside Y in one deploy" question, or "how do I expose a database to my laptop".
- **Application checks (`dibbla-checks.yaml`):** see [manifest.md § 22](manifest.md) for the file's schema — the kinds it accepts (`http_sequence`, `browser_journey`, `semantic`, `composite`) of which **only `http_sequence` executes** — the rest validate, deploy, and return `indeterminate`/`CHECK_KIND_UNSUPPORTED`, the rule that `click`/`fill` require `identity_grant`, `judge.output` as a literal type declaration, `secret_ref` values, and § 22.6 for why this is **not** a `healthcheck:`; and [platform.md § 8.7](platform.md) for the runtime model — snapshot promotion, the org and per-app enablement switches, `nightly` jitter, isolation, result codes, the four `application.check.*` events and emergency disable. Read these whenever the user asks how to verify an app still works after deploy, is authoring or reviewing a `dibbla-checks.yaml`, or reports "I added the file and nothing runs".
- **Gardener and proposals** — For questions about AI Maintenance, start with `dibbla apps maintenance status <alias> --json`. See [platform.md § 8.8](platform.md) for Maintenance and Support (AI), pricing, included inference and personal confirmation. See [reference.md](reference.md) for commands, proposals and exit codes. Never confirm a purchase for the user.
- **Workflows:** see [workflows.md](workflows.md) for the complete workflow model — slim YAML format, the three node types and the roles `function` plays (agent / tool / script / data fetcher), the agent+tool wiring pattern, all 13 validator errors with fixes, edges and data flow, the functions registry, the three idiomatic authoring loops, revision semantics, HTTP execution, the canonical workflow shapes, the pre-flight checklist, and footguns. Read this whenever the user asks anything that touches `dibbla wf`/`nodes`/`edges`/`inputs`/`tools`/`revisions`/`functions`.
- **Scheduled batch (pipelines):** see [pipelines.md](pipelines.md) for the scheduled-batch model — which of the four schedule-shaped surfaces to use, the Go job handler and what its logging draws, cron + concurrency policy, the console's Pipelines tab, pipelines linked by Runs after (`runs_after`), variants and **Writes to**, the Stop/cancel contract, the four `pipeline.run.*` alerts with the transition rule and the three cases that deliberately never alert, what an alert carries, and how subscriptions are seeded. Read this whenever the user wants something to run on a schedule, mentions a nightly/hourly/recurring job, or asks how they would know a batch stopped working.
- **TypeScript SDK — exception, not the default:** new Connectors and workers are Go. Use [sdk-ts.md](sdk-ts.md) only when the person's existing code is Node/TypeScript and must stay so (e.g. porting their `@modelcontextprotocol/sdk` server).
- **Go SDK:** see [sdk-go.md](sdk-go.md) for the Dibbla Go SDK — `sdk.New` server bootstrap and options, `SimpleFunction` vs advanced `Function[In, Out]`, the `JobHandler` interface and `server.RegisterJob` (the old `JobHost` is gone), the `Logger` task/progress API, OAuth-on-behalf-of-user via `gs.OAuth`, TLS auto-detection, the `internal/` import footgun, and end-to-end deploy. Read this whenever the user is implementing a Dibbla function or job in Go.
- **Full command and flag reference:** see [reference.md](reference.md) for usage, arguments, and all flags.
- **Usage examples:** see [examples.md](examples.md) for copy-paste examples and scripting patterns.
- **Pre-deploy guardrails:** see [guardrails.md](guardrails.md) for the mandatory pre-deploy security checklist (Checks 1–5 always, where Check 5 is the personal-data inventory that becomes the owner's GDPR checklist; Check 6 for URL-fetched task files; Check 7 for multi-service manifests; Check 8 user handbook presence).
- **Explaining security to the app's owner:** see [secure-app.md](secure-app.md) — "Make your app more secure on Dibbla", the same ground as `guardrails.md` written for the non-technical person who owns the app: who does what (and the two things the platform deliberately does not do — egress filtering and rate limiting), ten risks in one sentence each, a paste-ready sentence to ask an agent for each, and what `REVIEW.md` should show afterwards. Read this when the user asks "is my app secure?", "how do I make this more secure?", "what do I tell my customers about security?", or wants a security answer they can read without being a developer — and when writing the report, keep the distinction it makes: `REVIEW.md` is an agent's judgement of the source, not a scan or a certification.
- **Data protection and GDPR:** see [gdpr.md](gdpr.md) — "GDPR-ready on Dibbla", the companion to `secure-app.md` for the question "what do you do with my data?". Names the three roles that get mixed up (the owner is controller of their app's data, Dibbla is their processor, and Dibbla is a *sub-processor* towards the owner's own customers; Dibbla is controller only of the owner's account data), states what the platform handles with figures — EU hosting in Germany and Finland, 180-day production log retention, 30-day AI-gateway body retention, 30-day backup bound, what app and organisation deletion remove — and gives seven situations with a paste-ready sentence each: the inventory, the privacy policy, a DPA for the owner's own customers, access requests, erasure, minimisation and retention, and personal data in logs and third parties. Read it when the user asks about GDPR, a DPA, sub-processors, customer users and who is responsible for them, a customer questionnaire, where data is stored, deletion or export of one person's data, or what to write in a privacy policy. Also says how Dibbla's published DPA binds Dibbla without a signature and what it commits to (EU storage, 48-hour breach notice, 30 days' notice of sub-processors, export and deletion), and how customer users are handled: the owner is their controller, Dibbla their processor, they never accept Dibbla's Terms unless they start building themselves. The published pages (`dibbla.com/dpa`, `/subprocessors`, `/privacy`, `/trust`) are the authority — check them before quoting a fact to a customer. Nothing here is legal advice.
- **User handbook (end-user docs):** see [user-docs.md](user-docs.md) for the `docs/` folder convention, `_nav.yaml` sidebar ordering, the single-file `APP.md` fallback, audience and tone rules, cross-linking syntax, paste-ready templates (Welcome / Getting Started / FAQ / Features), and the list of things that must **never** appear in user docs (dev stack, env vars, deploy commands, infra). Read this whenever you scaffold a new project, when you're about to call `dibbla deploy`, or when the user asks "how do I document this for end users".

When suggesting or generating `dibbla` commands, use the reference for exact syntax and the examples for typical workflows. For "is my app ready for Dibbla?" questions, start in `platform.md`. For "build / iterate / debug a workflow" questions, start in `workflows.md`. For "implement a Go function/job for the platform" questions, start in `sdk-go.md`.


## CPU and memory: request and limit

Use `cpu_request`, `cpu_limit`, `memory_request`, and `memory_limit` separately in each `dibbla.yaml` service or job. Example:

```yaml
services:
  web:
    image: nginx:alpine
    port: 80
    public: true
    cpu_request: 100m
    cpu_limit: '1'
    memory_request: 1Gi
    memory_limit: 2560Mi
```

The equivalent flags on `dibbla deploy` and `dibbla apps update <alias>` are `--cpu-request 100m --cpu-limit 1 --memory-request 1Gi --memory-limit 2560Mi`. Use `--service web` for an app with multiple services; one service is selected automatically. Deploy resource flags also work with a manifest. Use `dibbla apps top <alias>` to inspect current consumption, request, and limit before sizing.

For each value, explicit service settings win over organization resource defaults, which win over platform defaults (CPU request 50m / limit 1000m, memory request 64Mi / limit 512Mi, capped for your plan). When only request or only limit is supplied, the other half inherits these defaults; it does not keep the running app's previous value. Request must be no greater than limit. The shorthand `cpu` / `memory` (and `--cpu` / `--memory`) still sets both request and limit; combining a shorthand with either separate field for the same dimension is an error.

A service is throttled above its CPU limit; exceeding the memory limit can cause an out-of-memory kill. A memory request below a quarter of its limit warns about eviction risk under node memory pressure but does not block the deploy. Keep requests realistic for steady use and leave limits enough room for peaks.
