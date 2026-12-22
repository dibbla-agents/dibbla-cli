# Dibbla CLI

A command-line tool to scaffold and manage Dibbla worker projects.

## Installation

### Homebrew (macOS / Linux)

```bash
brew install dibbla-agents/dibbla/dibbla
```

### macOS / Linux (curl)

```bash
curl https://install.dibbla.com -fsS | sh
```

### Windows (PowerShell)

```powershell
irm https://install.dibbla.com/install.ps1 | iex
```

Both script installers talk to `install.dibbla.com` and nothing else — the
version list, the archive and `checksums.txt` are all served from that one
origin, and the archive's SHA-256 is verified before anything is written to
disk. That matters beyond tidiness: inside AI coding-agent sandboxes such as
**Claude Cowork** and Claude Code on the web, GitHub returns 403, so an
installer that fetched its binary from GitHub Releases could not run there at
all. This one can.

### Go developers

```bash
go install github.com/dibbla-agents/dibbla-cli/cmd/dibbla@latest
```

> **Note:** Make sure `$(go env GOPATH)/bin` is in your `PATH`.

### Manual download

Download the latest binary for your platform from [GitHub Releases](https://github.com/dibbla-agents/dibbla-cli/releases),
which remains the archive of record — it is also where the `.deb`/`.rpm`
packages and every historical version live. `install.dibbla.com` mirrors the
**latest** release only.

### CI/CD (container image)

In a pipeline, use the published image rather than installing the CLI at build
time. Woodpecker, GitLab CI and most other runners execute every step inside a
container, so an image is the native shape there — and it means a step holding
your deploy token no longer pipes a remote install script into a shell.

```yaml
# Woodpecker
steps:
  deploy:
    image: ghcr.io/dibbla-agents/dibbla-cli:latest
    environment:
      DIBBLA_API_TOKEN:
        from_secret: dibbla_api_token
    commands:
      - dibbla deploy . --port 80 --update
```

On GitHub Actions, run it as a container from a step rather than as the job's
`container:` — the image ships no Node.js, which a job container needs in order
to run JavaScript actions such as `actions/checkout`:

```yaml
- uses: actions/checkout@v7
- name: Deploy
  env:
    DIBBLA_API_TOKEN: ${{ secrets.DIBBLA_API_TOKEN }}
  run: |
    docker run --rm -v "$PWD:/w" -w /w -e DIBBLA_API_TOKEN \
      ghcr.io/dibbla-agents/dibbla-cli:latest deploy . --port 80 --update
```

**Tags.** `X.Y.Z` is published for every release, prereleases included.
`latest` only ever moves to a stable release. The examples above use `latest`
for readability; **in CI, pin by digest** — a tag is mutable by definition, and
a deploy step holds a credential:

```bash
docker buildx imagetools inspect ghcr.io/dibbla-agents/dibbla-cli:latest \
  --format '{{.Manifest.Digest}}'
# then pin: ghcr.io/dibbla-agents/dibbla-cli@sha256:...
```

**What is in it.** The CLI, a shell, and CA certificates — on Alpine. The shell
is there because CI runners do not invoke the image's entrypoint: they compile a
step's `commands:` into `["/bin/sh","-c", ...]` and run your commands inside it.
An image without a shell cannot be driven that way at all.

`clone`, `create` and the preflight checks shell out to git, go and npm, which
the image does not carry; they say so explicitly rather than failing with a
confusing PATH error. The API-backed commands — `deploy`, `apps`, `secrets`,
`db` — are what the image is for.

#### The `-distroless` variant

`ghcr.io/dibbla-agents/dibbla-cli:X.Y.Z-distroless` is the same binary with no
shell and no package manager. Smaller, and no scripting surface in a container
that holds a deploy token.

The cost is that `commands:` cannot be used with it — there is no shell for the
runner to generate a script into. A step must be a single invocation, passed as
the container's argv:

```yaml
# Woodpecker — note: entrypoint, and no `commands:` key at all
steps:
  deploy:
    image: ghcr.io/dibbla-agents/dibbla-cli:latest-distroless
    entrypoint: [/usr/local/bin/dibbla, deploy, ., --port, "80", --update]
    environment:
      DIBBLA_API_TOKEN:
        from_secret: dibbla_api_token
```

Reach for it when a step is one CLI call and you want the smaller surface. Use
the default image when the pipeline needs to loop, pipe, or check something
between calls.

> **Images published before v1.2.63 were distroless-only** and have no shell,
> so `commands:` does not work with them regardless of tag. Use `latest`, or a
> version from v1.2.63 onward, for the shell-bearing default.

## Usage

### First-time setup

After installing dibbla, run:

```bash
dibbla init
```

This is a one-shot wizard that runs three steps in order, each as a child of the running binary so each step picks up the current code:

1. `dibbla update --yes` — make sure you're on the latest release.
2. `dibbla login` — store your API token in the OS keyring (skipped if a token is already configured; force with `--re-login`).
3. `dibbla skills install dibbla` — install the AI-agent skill into the current project (or `$HOME` with `--user`).

Failure policy: `update` and `skill install` warn and continue; `login` is a hard stop because everything else needs auth. The command is safe to re-run — each step detects "already done."

| Flag | Description |
|------|-------------|
| `-y`, `--yes` | Skip prompts where possible (forwarded to `update`) |
| `--skip-update` | Skip the update step |
| `--skip-skill` | Skip installing the skill |
| `--user` | Install the skill into `$HOME` instead of the current project |
| `--re-login` | Run `login` even if a token is already configured |
| `--api-url <url>` | API endpoint forwarded to `login` |

To pre-set the token without an interactive prompt, export `DIBBLA_API_TOKEN=<token>` before running `dibbla init`. Don't pass tokens via flag — they end up in `ps` output.

### Authentication

For local use, log in once; your API token is stored securely in the OS credential store (e.g. macOS Keychain):

```bash
dibbla login                    # default: https://api.dibbla.com (browser, code or token)
dibbla login --device           # no browser here (SSH, container): approve a code on another device
dibbla login --api-key TOKEN    # pass token on the command line
dibbla login api.example.com    # use a different API endpoint
dibbla logout                   # remove stored credentials
```

On a machine without a browser — over SSH, in a container — `dibbla login` logs in with a code:
it prints a short code and an address. Open the address on your laptop or phone, sign in,
check the code and approve; the terminal finishes on its own.

In CI and other automation, where nobody is there to approve a login, set environment variables instead of using `login`:

- `DIBBLA_API_TOKEN` (required for API commands)
- `DIBBLA_API_URL` (optional; default is `https://api.dibbla.com`)

Get your API token at [app.dibbla.com/api-keys](https://app.dibbla.com/api-keys).

### Upgrade from Hobby to Business

`dibbla upgrade` prints a Stripe Checkout link that moves the organization the CLI acts as from Hobby (free) to Business — the same link the console's Plan tab and a connected agent give you. Nothing changes until the payment goes through; right after it does, Business applies, with no limit on apps or databases. Running apps and data are untouched either way.

```bash
dibbla upgrade            # print the payment link
dibbla upgrade --open     # print it and open it in your browser
dibbla upgrade --json     # {"status":"checkout_ready","checkout_url":"https://checkout.stripe.com/…",…}
```

Only an owner or admin can upgrade. Anyone else — and an organization already on Business, on an Enterprise agreement or billed by Dibbla directly — gets a short explanation and no link (`"status":"not_available"` with a `reason` in `--json`). `dibbla status` names the command under the `Plan:    Hobby` line, and a deploy or create refused at the Hobby plan's limit ends with it too. Managing or cancelling a subscription stays in the console (Org settings → Plan → Manage billing).

### Update notifications

On interactive terminals, `dibbla` checks for new releases in the background at most once every 24 hours. The check is non-blocking, so fast commands like `--help` and `--version` return immediately.

If the update request fails (for example due to network issues or blocked GitHub access), the check timestamp is still refreshed to avoid repeated slow retries on every invocation.

Set `DIBBLA_NO_UPDATE_NOTIFIER=1` to disable update notifications.

### Self-update

When the notifier reports a newer version, run `dibbla update` to upgrade in place:

```bash
dibbla update                  # latest, with confirmation
dibbla update --check          # only report drift; non-zero exit if behind
dibbla update --version v1.4.2 # pin / downgrade to a specific tag (needs GitHub, see below)
dibbla update --yes            # skip the confirmation prompt
```

`dibbla update` detects how the binary was installed:

- **Homebrew / apt / rpm / scoop / choco**: prints the right upgrade command for your package manager (`brew upgrade dibbla`, etc.). It does not run the command itself, so there's no implicit `sudo`.
- **Script install** (from `install.dibbla.com`, lands in `~/.local/bin` or `%LOCALAPPDATA%\dibbla`): downloads the matching release archive, verifies its SHA-256, and atomically replaces the binary. Verification prefers the per-asset `digest` in `latest.json` and falls back to `checksums.txt`; with neither available it refuses rather than installing unverified. The **first** install verifies too — that used to be true only of `dibbla update`, because `checksums.txt` was one more GitHub asset the bootstrap script could not reach.
- **`go install` / development builds (`Version == "dev"`)**: refuses to self-replace; rebuild from source instead.

**One asymmetry worth knowing.** An unpinned `dibbla update` resolves against
`install.dibbla.com`, so it works in the same restricted environments the
installer now works in. A pinned `dibbla update --version <tag>` still resolves
against the GitHub API, because the mirror carries the latest release only — all
12 assets of a single release are 44.7 MB against the platform's 50 MB upload
limit, so more than one version does not fit. Where GitHub is blocked, a pinned
update fails with a message that says so and names the unpinned command as the
way out.

Re-running the `curl … | sh` (or `irm … | iex`) installer also picks up `dibbla update` automatically: if a working dibbla is already on `PATH` and recognizes the `update` subcommand, the installer delegates to it instead of overwriting the binary in place. That way running the installer on a Homebrew or apt install prints the right `brew upgrade` / `apt-get install --only-upgrade` command rather than silently replacing the package-manager copy.

To skip the delegation and reinstall from scratch — useful when the existing `dibbla update` is broken or when installing into a different `DIBBLA_INSTALL_DIR` — set `DIBBLA_INSTALLER_FORCE=1`. Note that the variable has to be set on the **sh** side of the pipe (env vars don't cross `|`):

```bash
# Right — env var reaches sh
curl -fsS https://install.dibbla.com | DIBBLA_INSTALLER_FORCE=1 sh

# Wrong — env var is set for curl, sh never sees it
DIBBLA_INSTALLER_FORCE=1 curl -fsS https://install.dibbla.com | sh
```

On Windows it's simpler since there's no pipe-to-shell idiom: `$env:DIBBLA_INSTALLER_FORCE=1; irm https://install.dibbla.com/install.ps1 | iex`.

### Create a Go Worker Project

```bash
dibbla create go-worker my-worker
```

Or run without arguments for interactive mode:

```bash
dibbla create go-worker
```

### Publish a tool server as an MCP

A Go worker deployed as an app becomes an MCP of its own with one line in its
`dibbla.yaml` — `mcp: my-tools` on the service (see the skill's manifest
reference, § 13.5). Every deploy with that line says whether it was published
(`published as MCP: my-tools` / `mcp_published` in `--json`) or why not
(`mcp_notice`), and `dibbla mcp server my-tools` prints the client
configuration for `mcp.<domain>/platform/servers/my-tools`.

### Deploy an Application

```bash
dibbla deploy
dibbla deploy ./myapp
dibbla deploy --alias my-api       # Custom alias (default: directory name)
dibbla deploy --force             # Recreate existing alias after a successful build (brief restart; failed build leaves the app running)
dibbla deploy --cpu 500m --memory 512Mi --port 3000
dibbla deploy -e NODE_ENV=production -e LOG_LEVEL=info
dibbla deploy --env-file ../secrets/.env.prod -e LOG_LEVEL=debug  # bulk-load env vars (file < -e)
```

#### When someone else has deployed (starting version)

Dibbla refuses a deploy from a copy that is behind the app's latest version, so
nobody replaces a colleague's newer code without knowing. Nothing is deployed,
the refusal says who deployed what and when, and the exit code is `22`
(`--json` carries `api_error_code` and `latest_version`).

- **A folder linked with `dibbla clone` or `dibbla link`** is checked by its git
  history.
- **Any other folder** is asked about once, at its first deploy to an app that
  already has a version: *"Ada Lovelace deployed this app on 21 Dec 2026 at 14:03
  UTC. Is your copy up to date?"* After that the CLI remembers which version the
  folder was deployed as. Without a terminal (CI, agents) that first deploy is
  refused.
- **A CI job that deploys from its own checkout** is refused as well, unless it
  names the version its code started from: `dibbla deploy --starting-version
  <commit>`. Save `commit_sha` from the `--json` output of the job's last
  successful deploy and pass that. Do not look up the latest version right before
  the deploy and pass it: the check then checks nothing, and a colleague's newer
  code is replaced without a trace. Easiest is to make GitHub the app's code
  source (`dibbla apps source set <app> github`).

To catch up:

```bash
dibbla clone my-api --into ../my-api-latest   # the latest version, in a new folder
# bring your changes over, test, then from that folder:
dibbla deploy -m "feat: my change"
```

`--force-overwrite` is dangerous: it replaces the newer version with yours. It
asks you to type the app's name and cannot be used without a terminal. It is not
related to `--force`, which only recreates the running app.

#### Follow a deploy started by `git push`

Where the platform has opened `main` for push (apps under *immediate*
governance), an accepted `git push origin main` starts the deploy on the
platform and answers at once with an operation id:

```
remote: Dibbla: deploying 4f2a9c1e0b7d to myapp
remote:   operation: deployment:2b1c…
remote:   app:       https://myapp.dibbla.com
remote:   follow:    dibbla deploy status deployment:2b1c… --follow
```

```bash
dibbla deploy status deployment:2b1c…            # current phase
dibbla deploy status deployment:2b1c… --follow   # stream build log + rollout; exit code is the deploy's
dibbla deploy status deployment:2b1c… --follow --json
```

A finished deploy ends with the same notices a `dibbla deploy` prints — a
secret-looking `dibbla.yaml` entry, paths left out of version control, a
support setting the manifest overrode — and needs a platform that records
them on the operation; an older one simply has none to show.

A failed build leaves `main` on the pushed commit and the running app on its
previous revision (`dibbla apps get` shows the running commit); fix it with
the next commit.

#### Deploy a multi-service app (`dibbla.yaml`)

Bundle multiple containers into one alias by adding a `dibbla.yaml` at the deploy root. Detection is automatic: present ⇒ multi-service path; absent ⇒ legacy single-`Dockerfile` path. Min example:

```yaml
# dibbla.yaml
version: 1
services:
  web:
    build: ./web
    port: 3000
    public: true
    environment:
      REDIS_URL: ${DIBBLA_SVC_REDIS_URL}     # service-discovery substitution
  worker:
    build: ./worker
  redis:
    image: redis:7
    port: 6379

support:                                  # optional: per-app end-user tickets
  enabled: true
  visibility: app                         # app (default) | own
```

```bash
dibbla deploy --alias myapp -m "feat: ship multi-service"
dibbla deploy --alias myapp --target-env staging --profile mailcatcher -m "deploy: staging"
dibbla deploy --alias daily --no-public -m "feat: cron-only deploy"
```

The whole graph is built and applied atomically (rollback-on-failure). For env-aware fields, profiles, init containers, healthchecks, custom domains, cron jobs, multiple public services, per-service auth, build-time secrets, per-app support tickets (`support:`), shell variable substitution, and the runtime contract for service discovery + NetworkPolicy, see [`.claude/skills/dibbla/manifest.md`](.claude/skills/dibbla/manifest.md).

**Multiple public URLs.** Two services with `public: true` get one URL each — the lex-first one at `https://<alias>.dibbla.com` (bare alias for backcompat); subsequent ones at `https://<alias>-<service>.dibbla.com`. Per-service auth (`auth.app_users` / `auth.app_type`, or the older `auth.require_login`, `auth.access_policy`) is env-aware so `pgadmin` can be open in dev and locked down in prod with one manifest. `auth.app_users` takes the same values as `--app-users` below and is not combined with `require_login`/`access_policy` in one block.

**Shell variable substitution.** Compose-style `${VAR}` and `${VAR:-default}` placeholders in `dibbla.yaml` are resolved from your shell env when `dibbla deploy` runs. `DIBBLA_*` is reserved for server-side discovery vars and passes through unchanged.

#### Validate and preview before deploying

```bash
dibbla manifest validate                        # local schema check (no network)
dibbla manifest validate ./myapp --json         # CI / pre-commit hook friendly
dibbla preview --target-env prod                # server-authoritative dry run
dibbla preview --profile mailcatcher --json     # raw PreviewResponse for jq
```

`manifest validate` covers parse + schema only. `preview` resolves env-aware fields, applies profiles, and runs the org quota check — server-side, no build, no apply. It also prints the *effective* support setting and where it came from (`support: enabled, visibility=app (from dibbla.yaml)` vs `(set in the console — dibbla.yaml is silent)`): support can be switched on from the console too, and an explicit `support:` block always wins while it is present.

#### Operate a multi-service app

```bash
dibbla apps restart myapp --service worker     # rolling restart of one service
dibbla logs myapp --service web -f              # filter Loki to one service
dibbla logs myapp --service web --pod-stream -f # K8s-direct stream when Loki isn't set up
dibbla secrets set NPM_TOKEN -d myapp -s web      # per-service secret (only web sees it); paste the value, then Ctrl-D
dibbla secrets list -d myapp                     # deployment-wide entries (service_name='')
```

### Manage Applications

```bash
dibbla apps list                            # APP USERS column, e.g. "External · Anyone who signs in"; --json for the raw document
dibbla apps update my-app -e NODE_ENV=production --replicas 2
dibbla apps update my-app --cpu 500m --memory 512Mi --port 3000
dibbla apps releases my-app                 # saved images you can roll back to
dibbla apps rollback my-app                 # previous release, rolling update, no build
dibbla apps rollback my-app --to dep_k3f9a  # a specific release
dibbla apps delete my-app
```

### Who can open an app: App type and App users

Every app is **Internal** or **External**. Internal is the organization's own
tool: it always asks for sign-in and only members of the organization get in
(Business plan). External is a service for the organization's customers (every
plan, Hobby included): the organization's owners and admins always get in, and
other people who sign in are Customer users. App users is who can open the app
within its type; `--app-users` on `dibbla apps update` and `dibbla deploy` sets
it, and the type with it:

| App type | `--app-users` | App users |
|---|---|---|
| External | `anyone` | Anyone (no sign-in) |
| External | `anyone_who_signs_in` | Anyone who signs in: whoever creates an account or signs in on the app's sign-in page gets in, as a Customer user |
| External | `invited_people_only` | Invited people only: people invited one by one by email (no teams) |
| Internal | `everyone_in_the_organization` | Everyone in the organization |
| Internal | `teams_and_people` | Teams and people |

```bash
dibbla apps update my-app --app-users anyone_who_signs_in       # let people sign up (replaces `dibbla apps sign-up my-app on`)
dibbla apps update my-app --app-type internal --app-users teams_and_people
dibbla deploy --alias my-app --app-users everyone_in_the_organization -m "deploy"
dibbla apps get my-app                                          # App users: Internal · Everyone in the organization
```

`--app-type internal|external` alone changes only the type; with `--app-users`
it must match. A wrong value is refused before anything is sent. The older
`--require-login` / `--access-policy` keep working but cannot be combined with
`--app-users`. In `dibbla.yaml` the same values go in a public service's
`auth.app_users` (and `auth.app_type`). An organization that has turned off
Allow external apps refuses External; Internal on Hobby is refused with the plan.

### Roll back without a build

Every deploy pushes one immutable image (`dep_…` id) and the platform keeps the
newest ones. `dibbla apps releases <alias>` lists them — digest, when, which is
running, and whether one is `gone` (removed by retention). `dibbla apps rollback
<alias> [--to <dep-id>]` switches the running app to that image as a rolling
update: no build, so it works while the build service or registry writes are
broken, and the app answers with the earlier version within about a minute. If
the deployment itself is missing (a `--force` deploy removed it and the build
failed), rollback recreates it from the release's image with the port, env and
resources the platform saved. A release retention has swept answers
`RELEASE_GONE` naming the ones still available.

### Verify an App Still Works (`dibbla-checks.yaml`)

A green deploy and a working app are different facts. Ship a `dibbla-checks.yaml`
next to `dibbla.yaml` and the platform runs its assertions against the app the way
a user reaches it — nightly, or on demand.

```bash
dibbla apps checks list my-app                  # definitions in the promoted snapshot
dibbla apps checks enable my-app --yes          # start the schedule (owner/admin)
dibbla apps checks run my-app --check home-page # exit 0 = pass, 8 = fail, 9 = error
dibbla apps checks history my-app --since 24h   # typed results, newest first
```

`run` exits with the **product outcome** (`0` pass, `8` fail, `9` error, `10`
indeterminate), so CI gates on the exit code rather than scraping output. The file
ships with the app and is promoted by a successful deploy; shipping it does not
start the schedule — `enable` does. This is not the same thing as a `healthcheck:`
probe in `dibbla.yaml`, which only asks whether the container is alive. For the
file's schema and the runtime model see
[`.claude/skills/dibbla/manifest.md` § 22](.claude/skills/dibbla/manifest.md) and
[`.claude/skills/dibbla/platform.md` § 8.7](.claude/skills/dibbla/platform.md).

### Check Gardener status and review proposals

Ask Gardener a read-only question about the apps you can access with
Maintenance and Support (AI) turned on.

```bash
dibbla apps maintenance ask "How are my apps?"
# Use the conversation ID printed with the first answer.
dibbla apps maintenance ask "Which one should I check first?" --conversation gcv_…
dibbla apps maintenance ask "How many visits did we have?" --app my-app --json
```

Gardener looks things up before the CLI prints the answer. Allow up to
three minutes. To continue, use the follow-up command printed after the
answer and replace the question. Without `--conversation` you start a new
conversation. If Gardener suggests a change, open the link in Dibbla to
review it. Asking a question never confirms a purchase.

The CLI prints a complete answer or exits with an error. Use `--quiet` for
the exit code alone. In JSON, `details.observations` shows coverage for the
last seven full UTC days. Missing totals are null. Owners, admins and
developers can ask up to ten questions per person in a rolling minute
across the CLI, API and connector. If you reach the limit the CLI shows
how many seconds to wait.

Run `dibbla apps maintenance status my-app` to see what Gardener does and
whether Maintenance and Support (AI) is off, on or active through a final
paid day. Where available, the answer shows the monthly price per app in
the billing currency, including VAT and AI inference, or says that the
service is included at no extra cost. Only an owner or admin can confirm
in Dibbla. Reading status and opening the link are free of side effects.

Use `--json` for the API document or `--quiet` to suppress standard output.
Older servers may return settings alone or `MAINTENANCE_AGENT_NOT_FOUND`
(exit 4).

The CLI exposes the same maintenance run, observation receipt, proposal diff,
decision capability and audit fields as the console API. Approval eligibility
stays server-owned; the CLI never calculates or stores it.

```bash
dibbla apps maintenance status my-app --json
dibbla apps maintenance run my-app --follow --json
dibbla apps maintenance run my-app --async --idempotency-key nightly-2026-08-31
dibbla apps maintenance runs my-app --limit 25 --json

dibbla apps proposals list my-app --pending --json
dibbla apps proposals show my-app pr_0123456789abcdef0123 --diff --json
```

For Gardener, read the change, impact, any stated cost and who may decide.
Follow the review link in Dibbla or run `dibbla apps proposals approve my-app
<proposal-id>` or `deny` in your own terminal. Check the full diff, then type
the action and ID shown. Enter cancels. Scripts, CI, `--yes`, `--json` and
`--quiet` cannot confirm a Gardener decision. Use `--quiet` on list or show
for IDs only. Read the proposal again for the actual rollout status.

`maintenance run --follow --json` emits NDJSON ending in exactly one
`type: "summary"` object with the terminal `outcome`, complete execution read
model and `exit_code`. Reusing an idempotency key returns and follows the same
execution; it does not start another run.

Maintenance product exit codes are `0` for found nothing, proposed, budget
exhausted and deliberate skips, and `11` for a recorded actionable finding.
All maintenance and proposal commands keep the shared transport ladder: `3`
authentication/permission, `4` not found, `5` validation, `6` conflict, `7`
timeout and `1` unexpected or `run_error`. This lets automation distinguish an
actionable finding from a failed command without parsing prose.

### View Logs

```bash
dibbla logs my-app                            # Last 15 minutes (default), then exit
dibbla logs my-app --since 24h                # Last 24 hours
dibbla logs my-app --since 10m -f             # Backfill 10 min, then stream new lines
dibbla logs my-app -n 200                     # Last 200 lines
dibbla logs my-app --grep "timeout"           # Server-side regex filter
dibbla logs my-app --json | jq .              # Raw NDJSON for tooling
```

| Flag | Description |
|------|-------------|
| `--since <duration>` | Window to fetch (Go duration; default `15m`, server cap `24h`) |
| `-f`, `--follow` | Stream new log lines as they arrive |
| `-n`, `--tail <N>` | Show only the last N lines (instead of the `--since` window) |
| `--grep <regex>` | Server-side regex line filter |
| `--limit <N>` | Cap lines fetched in range mode |
| `--json` | Emit raw NDJSON instead of the formatted human output |
| `--no-color` | Disable color (auto-disabled when stdout isn't a TTY) |

### Manage Databases

```bash
dibbla db list
dibbla db list -q              # names only, one per line (for scripting)
dibbla db create mydb
dibbla db create --name mydb
dibbla db delete mydb
dibbla db delete mydb --yes
dibbla db delete mydb --yes -q # quiet: no progress or success output
dibbla db restore mydb --file backup.dump
dibbla db dump mydb
dibbla db dump mydb --output mydb.dump
```

| Command | Description |
|---------|-------------|
| `db list` | List all managed databases (`-q`: names only, one per line) |
| `db create [name]` | Create a new database (name via argument or `--name`) |
| `db delete <name>` | Delete a database (`-y` skip confirmation, `-q` quiet output) |
| `db restore <name> -f <file>` | Restore from a dump file (e.g. pg_dump custom format) |
| `db dump <name> [-o file]` | Download a database dump (default: `<name>.dump`) |

### Manage Secrets

Secrets can be global or scoped to a deployment. Omit `--deployment` for global secrets.

```bash
dibbla secrets list
dibbla secrets list --deployment myapp
dibbla secrets set API_KEY                      # paste the value, then Ctrl-D — never as an argument
dibbla secrets set API_KEY --deployment myapp < key.txt
dibbla secrets import ../secrets/.env.prod --deployment myapp   # bulk-load a .env file (no redeploy)
dibbla secrets import .env --dry-run                            # preview keys, no values, no network
dibbla secrets delete API_KEY
dibbla secrets delete API_KEY --deployment myapp --yes
```

A secret is write-only: Dibbla never hands out its value — not to the CLI, not
to an API, not to an AI assistant. The running app gets it in its environment;
to change one, set a new value.

Bulk loading: `secrets import` reads a `.env`-style file (the base layer) and
repeatable `-e KEY=value` flags override individual keys. Every key is validated
against `^[a-zA-Z][a-zA-Z0-9_]{0,127}$` up front (nothing is sent if any is
invalid); values are never printed. Keep the `.env` file **outside** the deploy
directory — a `.env` in the deploy root is stripped from VCS. The same
`--env-file` flag is available on `dibbla deploy` and `dibbla apps update` to
seed env vars at deploy/update time.

| Command | Description |
|---------|-------------|
| `secrets list [-d deployment]` | List secrets (global or for one deployment) |
| `secrets set <name> [value] [-d deployment]` | Create or update a secret (value from arg or stdin) |
| `secrets import <file> [-e KEY=value] [-d deployment] [--dry-run]` | Bulk-load a `.env` file into secrets (no redeploy) |
| `secrets get <name>` | Removed: a secret is write-only, its value cannot be read back (exits 1) |
| `secrets delete <name> [-d deployment]` | Delete a secret (`-y` to skip confirmation) |

### Local environment (`env pull`)

Values live in Dibbla, names live in the code. `.env.example` in the repo lists
the variables the app needs (the one `.env*` file the platform keeps);
`dibbla env pull` writes the variables with their values and the secrets by
name only — including the platform's `DATABASE_URL_*` and `STORAGE_*` — to a
local `.env.local`, and adds that file to `.gitignore` so it never goes back.
Each secret arrives as an empty `NAME=` line for a development value of your
own; a secret line you filled in is never overwritten, not even by `--replace`.

```bash
dibbla env pull                          # in a folder from dibbla clone / dibbla link
dibbla env pull -d myapp --service worker
dibbla env pull --replace                # rewrite .env.local instead of updating it in place
eval "$(dibbla env pull --stdout)"       # into the current shell
dibbla env pull --json                   # variables with values, secrets by name, and their layers
```

For the app's database from your machine, `dibbla db connect <name>` gives a
connection of your own. A new secret goes in with `dibbla secrets set` first,
then its name into `.env.example`, then `dibbla env pull` again.

### Export an App (leave Dibbla with everything)

`dibbla export <alias>` writes everything the app keeps on Dibbla into one
directory, in formats other tools read: the source as a git repository,
`pg_dump` archives of its databases, one file per bucket object, dotenv files
with the environment, the app's `dibbla.yaml`, and a `docker-compose.yml` that
runs it all locally (Postgres restored from the dumps, MinIO seeded from the
buckets). Read-only — the app keeps running.

```bash
dibbla export myapp                       # → ./myapp-export/
dibbla export myapp --out /tmp/myapp      # elsewhere (must be empty or absent)
cd myapp-export && docker compose up --build
```

Secret values are not part of an export — a secret is write-only on Dibbla — so
the env files list every name with a blank to fill in. `dibbla-export.json` is a
machine-readable inventory of what was exported.

### Prompts

| Prompt | Required | Default |
|--------|----------|---------|
| Project name | Yes (if not provided as arg) | - |
| Hosting type | Yes | Dibbla Cloud |
| API Token | No | Placeholder in .env |
| Include frontend | No | No |

### Example Session

```
$ dibbla create go-worker
>> Dibbla Go Worker Generator

Checking prerequisites...
  [OK] Go: go1.23.4

? Project name: my-worker
? Hosting type: Dibbla Cloud
? API Token (from app.dibbla.com/settings/api-keys): ****
? Include frontend? No

Creating project...
  Cloning template...
  Configuring module path...
  Creating .env...
  Removing frontend (not selected)...
  Cleaning up...
  Running go mod tidy...

[*] Ready! Run your worker:
   cd my-worker
   go run ./cmd/worker
```

## Development

```bash
# Run locally
go run ./cmd/dibbla create go-worker test-project

# Build
go build -o dibbla ./cmd/dibbla

# Test
go test ./...
```

### Releasing

Releases are automated via GitHub Actions. To publish a new version:

```bash
git tag v1.0.0
git push origin v1.0.0
```

This triggers GoReleaser to build binaries for all platforms and create a GitHub Release.

## Project Structure

```
dibbla-cli/
├── .claude/skills/dibbla/   # Claude Code skill (reference + examples for LLMs)
│   ├── SKILL.md             # Skill entrypoint
│   ├── reference.md         # Full command/flag reference
│   └── examples.md          # Copy-paste examples
├── cmd/dibbla/
│   └── main.go              # Entry point
├── internal/
│   ├── cmd/
│   │   ├── root.go          # Root command + version
│   │   ├── login.go         # Login command (store API token in OS keychain)
│   │   ├── logout.go        # Logout command (remove stored credentials)
│   │   ├── skill.md         # Embedded for --skill-prompt (synced from SKILL.md)
│   │   ├── create.go        # Create commands
│   │   ├── deploy/          # Deploy-related commands
│   │   │   ├── register.go  # Command registration + requireToken
│   │   │   ├── deploycmd.go # Deploy command
│   │   │   ├── apps.go      # Apps management
│   │   │   ├── apps_releases.go # apps releases / apps rollback (DIB-809)
│   │   │   ├── db.go        # Database management (list, create, delete, restore, dump)
│   │   │   └── secrets.go   # Secrets management (list, set, get, delete)
│   │   ├── logs/            # Per-app log streaming command (`dibbla logs <app>`)
│   │   └── wf/              # Workflow commands
│   ├── apiclient/
│   │   └── client.go        # HTTP API client + token validation
│   ├── config/
│   │   └── config.go        # CLI config (env, .env, keychain)
│   ├── credential/
│   │   └── store.go         # OS credential store (keyring)
│   ├── create/
│   │   └── goworker.go      # Go worker generator logic
│   ├── db/
│   │   └── db.go            # Database API client
│   ├── deploy/
│   │   └── deploy.go        # Deploy API client + archive build
│   ├── apps/
│   │   ├── apps.go          # Apps (deployments) API client
│   │   └── releases.go      # Releases + rollback client (DIB-809)
│   ├── applogs/
│   │   └── applogs.go       # Streaming client for the per-app /logs endpoint
│   ├── secrets/
│   │   └── secrets.go       # Secrets API client
│   ├── platform/
│   │   └── platform.go      # Cross-platform helpers (icons, exec)
│   ├── preflight/
│   │   └── checks.go        # Pre-flight checks
│   └── prompt/
│       └── prompt.go        # Interactive prompts
├── docs/
│   ├── install.sh           # macOS/Linux installer (served at install.dibbla.com)
│   └── install.ps1          # Windows installer
├── installer-site/          # the app that serves install.dibbla.com
│   ├── Caddyfile            # the origin contract: /, /latest.json, /latest/*
│   ├── Dockerfile
│   └── stage.sh             # stages public/ for one release tag
├── scripts/e2e/             # shell E2E (install with GitHub unreachable)
├── .goreleaser.yml          # Cross-platform build config
└── go.mod
```

`docs/` holds the installer *content*; it is no longer a deploy source. The
scripts reach users when the `mirror` job (on a release tag) or
`mirror-redeploy.yml` (on a push to `main` touching them) copies them into the
`installer-site` app. See CLAUDE.md.

## Security scan

Read all existing Security scan findings with `dibbla apps findings myapp --all --json`.

The Dibbla MCP connector can perform the same temporary source scan,
comparison and end workflow through `platform_files action=security_scan`.
Use the connector's skill for that surface; archive bytes travel through its
authenticated upload client, never tool arguments. CLI commands below keep
their complete JSON responses and require no local scanning tools. Neither
surface changes the running revision or promotes test results into a deploy.
For individual pages, use `--limit` and pass `next_cursor` as `--cursor` until
`has_more=false`. Filters: `--min-severity`, `--fixable-only`, `--kind`, `--service`,
`--deployment-id`. See `dibbla apps findings --help` for semantics. Always inspect
status/errors and whether the report applies to the running revision; a read
succeeding does not mean a scan is clean. Changed reports fail with `SCAN_CHANGED`
(exit 6); discard previous pages and restart. This command never starts scans.

### Gardener tips in the terminal

After `dibbla apps get myapp` or `dibbla apps findings myapp`, you may see a
single line about Gardener with the monthly price per app. It appears only
when Gardener is off and the running revision has a package update that
addresses a finding. The CLI checks the existing Security scan, including any
nightly rematch, and skips results that are incomplete or at least 48 hours old.
The tip never starts a scan, asks a question or turns anything on.

- Use `--quiet` to skip tips once and keep the result. JSON, CI, pipes and
  redirected streams are always quiet. These reads leave the next tip available.
- Run `dibbla apps findings myapp --no-gardener-tips` (or add the same flag
  to `apps get`) to stop tips permanently for your account on this computer,
  across all apps and organizations on that server. You can still ask for
  `dibbla apps maintenance status myapp`.

Both commands and all pages share a limit of one tip per app in seven days.
The CLI stores an `off` marker and per-app timestamps under `gardener-tips/`
in its configuration directory (on Linux, `$XDG_CONFIG_HOME/dibbla` or
`~/.config/dibbla`, on macOS, `~/Library/Application Support/dibbla`, on
Windows, `%AppData%\dibbla`). It hashes server and user IDs for the directory
name and organization ID and app alias for each timestamp. Changing tokens or
restarting the CLI keeps your choice. Clearing those local settings resets it.

### Temporary source scans

Test submitted source for secrets and vulnerable dependencies without building or deploying:

```sh
dibbla apps scan start myapp --archive source.tar.gz --json
dibbla apps scan status myapp <scan-id> --json
dibbla apps scan result myapp <scan-id> --json
dibbla apps scan compare myapp <base-scan-id> <head-scan-id> [--image] --json
dibbla apps scan end myapp <scan-id> --json
```

`compare` puts a report before your change (base) next to one after it (head)
and classifies every finding as `new`, `persisting`, `not_detected`,
`unverifiable` (head could not check it: absence proves nothing) or
`newly_covered` (base did not read that file). Dependencies are matched by
service, package and advisory across version changes. A different
vulnerability database or scanner version is listed under `limitations` and the
change is not attributed to the code alone. `--image` re-matches the running
app's stored image SBOM and shows it separately with its revision and database
date; image/OS findings are never resolved by a source report. Nothing is
stored: compare while both runs exist, then end both.

Keep the request ID printed on stderr; retry `start` with the same archive and
`--request-id <request-id>` after a lost response. The same request never starts
a second scan. A changed archive needs a new ID. Read results repeatedly until
`end` or the absolute TTL (default 60 minutes from creation). End deletes all
server copies; expired/deleted results fail explicitly. A failed scan exits 1
and never returns an empty success report. Exit 0 does not mean no findings.

Coverage is **secrets and lock-file dependencies** (`coverage:
secrets_and_dependencies`). Dependency versions are read from lock files, never
installed: `package-lock.json`, `pnpm-lock.yaml`, `bun.lock`, `go.mod`, `uv.lock`
and `requirements*.txt` with exact `==` pins are verified with real files.
Everything else is listed per file and service under `dependencies.gaps`
(`bun.lockb`, a `package.json` without a lock file, unpinned requirements,
unverified formats, scanner or database failures). Only `dependencies.status:
complete` covers every examined file. Image/OS packages, the language runtime
and anything resolved during a build are never checked here, nor are git
history, nested archives or encoded secrets. The deployed revision, its
Security scan and notifications stay unchanged. Tar.gz must contain only
regular files/directories: up to 50 MiB compressed, 200 MiB expanded and 10,000
entries. See `dibbla apps scan start --help` for limits and retry semantics.
