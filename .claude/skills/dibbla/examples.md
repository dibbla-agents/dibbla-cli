# Dibbla CLI — Examples

Copy-paste examples for common workflows. For full usage and flags see [reference.md](reference.md).

---

## Installing dibbla

```bash
# macOS — Homebrew
brew install dibbla-agents/tap/dibbla

# macOS / Linux — shell installer (drops binary into ~/.local/bin)
curl -fsSL https://install.dibbla.com/install.sh | sh

# Windows — PowerShell
powershell -NoProfile -ExecutionPolicy Bypass -Command "irm https://install.dibbla.com/install.ps1 | iex"

# Verify
dibbla --version

# Upgrade (same command as install — replaces in place)
curl -fsSL https://install.dibbla.com/install.sh | sh

# Everything above talks to install.dibbla.com only: version list, archive and
# checksums.txt come from that one origin, and the SHA-256 is verified before
# anything lands on disk. Inside agent sandboxes (Claude Cowork, Claude Code on
# the web) GitHub returns 403, so this is the install path that works there.
# …or on macOS Homebrew:
brew upgrade dibbla
```

---

## Login (including Claude Code / agentic tools)

```bash
# Interactive (real TTY — picks between browser OAuth and paste-token)
dibbla login

# From inside Claude Code's `!` prefix, an agent shell, or any non-TTY context
! dibbla login --browser
# Opens your default browser via localhost callback. No stdin needed.

# Headless (no browser available — CI, SSH, containers)
dibbla login --api-key ak_...
# or:
export DIBBLA_API_TOKEN=ak_...
export DIBBLA_API_URL=https://api.dibbla.com
dibbla deploy .          # reads env vars directly; no login needed

# Cloud VM / SSH / Docker (no keyring service installed) — CLI >= v1.2.21
# `dibbla login` auto-detects a missing keyring and falls back to a user-level
# credentials file at ~/.config/dibbla/credentials.env (mode 0600). Behaves
# like the keyring: machine-wide, persists across `cd`. No flags needed.
#
# NOTE: that file holds the token in PLAINTEXT. 0600 keeps out other users on
# the host; it does not keep out root, a backup, or anything running as you.
# On a long-lived server prefer DIBBLA_API_TOKEN from your secrets manager
# (see the block above) so nothing is written to disk at all.
dibbla login --api-key=ak_... --api-url=https://api.dibbla.com

# Force the file store even where a keyring is reachable, or force the keyring
# where the auto-detection guesses wrong:
DIBBLA_CREDENTIAL_STORE=file dibbla login --api-key=ak_...
DIBBLA_CREDENTIAL_STORE=keyring dibbla login --api-key=ak_...

# `dibbla status` names which store the active token came from, and flags it
# when that store is the plaintext file.
dibbla status

# Add --write-env if you also want credentials materialized in ./.env (e.g.
# for `docker compose` to pick them up):
dibbla login --api-key=ak_... --write-env

# CLI < v1.2.21 (no auto-fallback): use --no-keychain --write-env so the CLI
# skips the failing keyring write and lands creds in ./.env instead.
dibbla login --api-key=ak_... --api-url=https://api.dibbla.com --write-env --no-keychain

# Afterwards, every dibbla command from any directory reads credentials:
dibbla deploy .
dibbla apps list

# Log out (clears keyring AND user-level credentials file)
dibbla logout
```

---

## Status (which API server, am I logged in, what version?)

```bash
# Human-readable: version + API URL + token + live validation
dibbla status

# Skip the network validation call (offline / fast diagnostic)
dibbla status --no-validate

# Machine-readable for scripts and CI gates
dibbla status --json | jq '.logged_in'
dibbla status --json | jq -r '.api_url'

# Use as a precondition before commands that require login
if ! dibbla status --json | jq -e '.logged_in' >/dev/null; then
  echo "Not logged in" >&2; exit 1
fi
```

Output annotates each value with the source it was read from (`env (DIBBLA_API_URL)`, `env (DIBBLA_API_TOKEN)`, `keyring`, `credentials file`, `default`, `none`). Useful for diagnosing "this shell deploys somewhere different from that one" — it's almost always a stray `DIBBLA_API_URL` in one shell's environment shadowing the keyring value.

Exit codes: `0` when logged in (or `--no-validate` and a token is configured), `3` when not logged in or the token was rejected.

---

## Running task files locally

```bash
# Run ./dibbla-task.yaml in the current directory
dibbla run

# Run a specific local task file
dibbla run ./setup/dibbla-task.yaml

# Preview (parse + print plan, do not execute)
dibbla run --preview ./dibbla-task.yaml

# Run a bootstrap yaml from GitHub — clones into your CWD and runs setup
mkdir my-project && cd my-project
dibbla run https://raw.githubusercontent.com/dibbla-agents/dibbla-public-templates/master/getting-started.dibbla-task.yaml

# Override env vars and working directory
dibbla run --env PORT=3000 --env-file .env.local --work-dir ./build ./dibbla-task.yaml

# Switch output format for CI / GitHub Actions
dibbla run --format gh ./dibbla-task.yaml
```

---

## Discovering and installing templates

```bash
# See what's available
dibbla template list

# Force re-fetch + show manifest source (cache / network / embedded)
dibbla template list --refresh -v

# Install a template into its default-named directory
dibbla template install expense-reporter
# → creates ./expense-reporter-template-1 and runs the bootstrap pipeline

# Install a template into a custom directory
dibbla template install getting-started my-starter-app

# Reuse an existing destination directory
dibbla template install crm --force
```

---

## Skills (teach AI coding agents about the CLI)

Install the bundled `dibbla` skill so every coding agent in the project reads it automatically. The skill content is embedded in the CLI binary, so this command needs no network and the skill version is locked to your installed `dibbla` version. (The same files are also fetchable over HTTP from `https://dibbla.com/.well-known/agent-skills/` if you have no CLI — see reference.md.)

```bash
# see what skills are bundled (one for now: 'dibbla')
dibbla skills list

# install into the current project
dibbla skills install dibbla
# → writes .claude/skills/dibbla/{SKILL.md,examples.md,guardrails.md,reference.md}
#   and an AGENTS.md + GEMINI.md pointer block at the project root

# install into $HOME once so every project picks up the skill
dibbla skills install dibbla --user

# Claude Code only (skip AGENTS.md and GEMINI.md)
dibbla skills install dibbla --no-agents

# re-run is a clean no-op if nothing changed;
# use --force to restore skill files that were edited locally
dibbla skills install dibbla --force
```

**What each output does:**

| File | Used by |
|------|---------|
| `.claude/skills/dibbla/SKILL.md` | Claude Code (native skill format, gives `/dibbla` slash command) |
| `AGENTS.md` | Cursor, Opencode, Codex, Copilot, Windsurf, Aider, Zed, Warp, RooCode (AGENTS.md open standard) |
| `GEMINI.md` | Gemini CLI (its default context filename) |

`AGENTS.md` and `GEMINI.md` use a marker-delimited block (`<!-- >>> dibbla skill >>> -->` … `<!-- <<< dibbla skill <<< -->`). Running `dibbla skills install dibbla` again replaces only that block — any other content you've added to those files is preserved byte-for-byte.

**Inside a `dibbla-task.yaml` bootstrap step:**

```yaml
- id: install-skills
  name: "Install Dibbla Skill"
  type: command
  run: "dibbla skills install dibbla"
  depends_on: ["update-dibbla"]
```

The `depends_on: ["update-dibbla"]` ensures the CLI is fresh enough to have the `skills` command before this step runs.

---

## Feedback

```bash
dibbla feedback "The deploy took too long"
dibbla feedback Everything is on fire
dibbla feedback "Why does the database keep disappearing?"

# List all feedback
dibbla feedback list

# Delete feedback
dibbla feedback delete 550e8400-e29b-41d4-a716-446655440000
dibbla feedback delete 550e8400-e29b-41d4-a716-446655440000 --yes
```

---

## Deploy

```bash
dibbla deploy
dibbla deploy ./my-app
dibbla deploy --alias my-api       # Custom alias instead of directory name
dibbla deploy --force
dibbla deploy --update             # Rolling update (zero downtime)
dibbla deploy -e NODE_ENV=production -e LOG_LEVEL=info
dibbla deploy --cpu 500m --memory 512Mi --port 3000
dibbla deploy --favicon https://example.com/favicon.ico
dibbla deploy ./ --cpu 500m --memory 512Mi -e NODE_ENV=production

# Who can open the app (App type and App users)
dibbla deploy --alias my-app --app-users anyone_who_signs_in            # External: anyone who signs in gets in, as a Customer user
dibbla deploy --alias my-app --app-users invited_people_only            # External: only people invited by email
dibbla deploy --alias my-app --app-users everyone_in_the_organization   # Internal: every member of the organization
dibbla deploy --alias my-app --app-users teams_and_people               # Internal: the teams and people on its list

# Older login guard flags (still work; not together with --app-users)
dibbla deploy --alias my-app --require-login
dibbla deploy --alias my-app --require-login --access-policy invite_only   # then invite people in the console: Access & users → Invite by email (app access only, no org membership)
dibbla deploy --alias my-app --require-login --google-scopes https://www.googleapis.com/auth/drive.readonly
```

### Deploy troubleshooting

#### Cloudflare 524 / "timeout occurred" during deploy

`dibbla deploy` holds a single HTTP connection to the backend while the container image is built. Builds that take longer than ~100 seconds (common for Next.js, Rails, or large monorepos) may return a Cloudflare 524 on the client side **even though the backend build is still running and often succeeds.** A 524 is not necessarily a failure.

Recovery:

1. Wait 2–5 minutes for the backend build to finish.
2. Run `dibbla apps list` and look for the alias.
3. If it appears with `running` status, the deploy succeeded — you are done.
4. If the alias does not appear after ~10 minutes, retry with `dibbla deploy --update` (rolling, zero downtime if the previous attempt did quietly succeed). Avoid `--force`, which recreates the deployment (brief restart) if the deploy actually worked.

---

## Clone / link (connect a folder to an app's deploy history)

```bash
dibbla clone my-app                       # → ./my-app, checked out at the latest deploy
dibbla clone my-app --into ./checkout     # custom directory (empty or missing)
dibbla clone my-app --ref abc1234         # fresh clone at an older deploy by commit SHA
dibbla clone acme/my-app                  # org prefix accepted; the org still comes from the active context

# The folder you are in — whatever state it is in. Never run git clone by hand.
dibbla link my-app                        # empty folder → clone in place; `git init`ed repo with no
                                          #   commits → remote added, main checked out
dibbla link my-app --yes                  # repo with its own commits: files on disk are kept, history
                                          #   starts over from Dibbla's main (old commits → pre-dibbla-* branch);
                                          #   git status then shows disk vs Dibbla as changes to commit
dibbla link my-app                        # already linked → git pull --ff-only, "already linked — updated"
dibbla status                             # in a linked folder: app, org, N commits ahead/behind Dibbla,
                                          #   and whether the running commit is this folder's HEAD

# Inside the clone: each commit is one deploy, subject = the deploy's -m message
git -C my-app log --oneline
git -C my-app diff HEAD~1 --stat          # what changed between the last two deploys

# Dibbla is the app's history: the way to add a commit is to deploy.
cd my-app && dibbla deploy -m "fix: …"    # commits, pushes to Dibbla and follows the deploy
# `git push origin main` does the same where you may push to the app. Where you may not, the push is
# refused and `dibbla deploy` uploads the folder instead — so use deploy, which works in both cases.

# Someone deployed after you cloned → the deploy is refused (exit 22) and nothing changes.
# Get their version, bring your changes over, test, ask the user, deploy from the new folder:
dibbla clone my-app --into ../my-app-latest
```

### Saving work from a local git repo with no remote

The same rule applies to a directory that was never cloned from Dibbla — a project the user (or an agent) started locally, committed a few times, and has no `origin` for. "Save", "spara", "ship": deploy. Nothing needs to be set up on GitHub first.

```bash
git commit -am "feat: add invoice export"        # optional — local bookkeeping only
dibbla deploy . --alias my-app -m "feat: add invoice export" --update
# Not needed to save or share:  git remote add origin https://github.com/…
```

The two-machine version of this — deploy on A, continue on B — is under [Agent workflows](#continue-work-on-another-machine-clone--deploy---update).

---

## Multi-service deployments (`dibbla.yaml`)

For the schema and runtime contract see [manifest.md](manifest.md). The transcripts below are the day-to-day shapes.

### A minimal multi-service app

```yaml
# dibbla.yaml
version: 1
services:
  web:
    build: ./web
    port: 3000
    public: true
    environment:
      REDIS_URL: ${DIBBLA_SVC_REDIS_URL}     # service discovery
  worker:
    build: ./worker
  redis:
    image: redis:7
    port: 6379
```

```bash
dibbla deploy --alias myapp -m "feat: ship multi-service"
```

The deploy-api builds web + worker in parallel, pulls redis, applies the K8s graph atomically, and rolls back on any failure. The success line names every active service.

### Local iteration with docker-compose

The Dibbla platform doesn't run `dibbla.yaml` locally — `dibbla preview` is a server-side dry run, not a local stack. For tight inner-loop dev (edit code → see it live in seconds), mirror the manifest into a `docker-compose.yml` next to it.

```yaml
# dibbla.yaml — what runs on Dibbla
version: 1
services:
  web:
    build: ./web
    port: 80
    public: true
    environment:
      MONGO_URL: mongodb://${DIBBLA_SVC_MONGO_HOST}:${DIBBLA_SVC_MONGO_PORT}/
    depends_on: [mongo]
  mongo:
    image: mongo:7
    port: 27017
    expose_to: [web]
    volumes:
      - { path: /data/db, size: 1Gi }
```

```yaml
# docker-compose.yml — what runs on your laptop
services:
  web:
    build: ./web
    ports:
      - "8080:80"                                  # bind to host port (avoid clashes)
    environment:
      MONGO_URL: mongodb://mongo:27017/            # compose DNS uses the service name
    depends_on:
      - mongo
  mongo:
    image: mongo:7
    volumes:
      - mongo-data:/data/db
volumes:
  mongo-data:
```

Mapping cheat-sheet — the two formats line up almost field-for-field:

| `dibbla.yaml` | `docker-compose.yml` | Notes |
|---|---|---|
| `services.<name>` | `services.<name>` | Same |
| `build: ./dir` | `build: ./dir` | Same |
| `image: foo:tag` | `image: foo:tag` | Same |
| `port: 80` | `ports: ["8080:80"]` | Compose binds container port to a host port; pick an unused one |
| `environment:` | `environment:` | Same shape (compose has no env-aware maps) |
| `${DIBBLA_SVC_MONGO_HOST}` | `mongo` (service name) | Compose uses Docker DNS — no substitution layer |
| `${DIBBLA_SVC_MONGO_URL}` | `http://mongo:<port>` | Spell out protocol + port locally |
| `volumes: [{path: /data/db, size: 1Gi}]` | named volume + `mongo-data:/data/db` | Compose has no size enforcement |
| `expose_to: [...]` | (omit) | No NetworkPolicy equivalent; default open |
| `profiles: [dev]` | (omit, or compose's own `profiles:`) | Run all locally, or use compose profiles for parity |
| `public: true` | (omit) | The `ports:` host binding is your local "public" |
| `auth:` / `domain:` | (omit) | Platform-only |
| `init:` containers | compose has no native init | Use `depends_on` + a healthcheck, or run the init manually |
| Cron `jobs:` | (move to a shell script or compose `command`) | Compose has no native CronJob |
| Build-time secrets (`build.secrets`) | shell env / `.env` next to compose | Compose passes `.env` automatically |

Run it:

```bash
docker compose up --build -d
docker compose logs -f web
docker compose down       # stop, keep volumes
docker compose down -v    # stop and wipe volumes
```

When the app behaves locally, `dibbla preview --target-env <env>` is the right next step (server-authoritative env-aware/profile/quota check), then deploy:

```bash
dibbla deploy . --alias myapp -m "feat: ..."
```

**Caveats — the two stacks are similar but not identical:**

- No `${DIBBLA_SVC_*}` substitution locally — compose uses plain Docker DNS.
- No NetworkPolicy locally — `expose_to:` is silently relaxed.
- No env-aware resolution or profile filtering locally — you run whatever is in the compose file.
- No build-time secrets injected from `dibbla secrets` — set them via shell env or `.env` instead.
- No TLS, public URLs, custom `domain:`, or `auth:` gating — those are platform-only.

So compose is the inner loop; `dibbla preview` is the right outer-loop check before the actual deploy.

### Validate a manifest locally (no network)

```bash
dibbla manifest validate                       # ./dibbla.yaml
dibbla manifest validate ./apps/myapp          # validate ./apps/myapp/dibbla.yaml
dibbla manifest validate --json | jq '.services[] | select(.public)'
```

CI use:
```bash
dibbla manifest validate --json > validate.json && jq -e '.valid' validate.json
```

Local check covers schema only: parse, version, service-name regex, build/image XOR, image-must-have-tag, port range. Env-aware resolution and quota run server-side — for those, use `dibbla preview`.

### Server-authoritative preview before a real deploy

```bash
dibbla preview --target-env prod
dibbla preview --target-env staging --profile mailcatcher
dibbla preview --no-public                    # cron-only or worker-only is OK
dibbla preview --json | jq '.active_services[] | {name, replicas}'
```

The server resolves env-aware fields, applies profiles, runs quota, and reports the final shape — no build, no apply, no deploy slot used.

### Target a specific environment block

```yaml
# dibbla.yaml fragment
services:
  web:
    build: ./web
    port: 3000
    public: true
    replicas:
      default: 1
      staging: 2
      prod: 5
    environment:
      default: { LOG_LEVEL: info }
      prod:    { LOG_LEVEL: warn, API_BASE_URL: "https://api.example.com" }
```

A secret never goes in `environment:` — not literally, not through `${VAR}`.
The person enters it (their own `dibbla secrets set SENTRY_DSN -d myapp`, or a `dibbla secrets request` link they chose) and it reaches
every service without a line here; an `environment:` entry of the same name is
refused (`ENV_SHADOWS_SECRET`).

```bash
dibbla deploy --alias myapp --target-env staging -m "deploy: staging"
dibbla deploy --alias myapp --target-env prod    -m "release: v2.4"
```

Env-aware fields resolve in this order: explicit env-key → `default:` → field's documented default. The CLI's `--target-env prod` is the same string the manifest resolver uses.

### Activate manifest profiles

```yaml
services:
  web:
    build: ./web
    port: 3000
    public: true
  mailcatcher:
    image: mailhog/mailhog:v1.0.1
    port: 8025
    profiles: [dev]                           # only deployed when profile is active
  metrics-shipper:
    image: prom/prometheus:v2.50
    port: 9090
    profiles: [observability]
```

```bash
dibbla deploy --alias myapp --profile dev --profile observability -m "feat: ship"
```

Profiles are additive. Skipped services appear in the deploy event stream and in `dibbla preview` output.

### Worker-only deploy (`--no-public`)

```yaml
services:
  worker:
    build: .                                  # no public service
```

```bash
dibbla deploy --alias background-jobs --no-public -m "feat: nightly job runner"
```

Without `--no-public` the validator emits `PUBLIC_SERVICE_MISSING`. Cron-only deploys (top-level `jobs:` only, no `services:`) also need `--no-public`.

### Cron-only deploy (top-level `jobs:`)

```yaml
version: 1
jobs:
  daily-report:
    schedule: "0 9 * * *"
    image: alpine:3.20
    command: [sh, -c, "/run-report.sh"]
    environment:
      # jobs: get ONLY the literal environment values rendered here. ${VAR} is
      # resolved from your DEPLOY SHELL at deploy time (not from a Dibbla secret)
      # and baked into the manifest literally — that is the only way to get
      # config into a jobs: container, and why it carries no secrets.
      REPORT_TZ: ${REPORT_TZ:-Europe/Stockholm}
```

```bash
export REPORT_TZ=Europe/Stockholm   # read by ${REPORT_TZ} at deploy time
dibbla deploy --alias daily --no-public -m "feat: daily report job"
```

> **`jobs:` containers get no Dibbla secrets.** `envFrom` secret injection is
> attached to `services:` only; the renderer builds a `CronJob` for each `jobs:`
> entry with **literal `environment:` values and no `envFrom`**, so a cron cannot
> read any managed secret — including a managed-DB `DATABASE_URL_<NAME>` secret.
> `${...}` values are interpolated from your deploy shell, not from
> `dibbla secrets`, and written into the manifest as plain text — so never a
> secret (a webhook URL, an API key, a database URL). A scheduled job that needs
> one runs as a **pipeline** on an **sdk-go worker** (which connects to the
> runtime and can use OAuth/RPC) — which is why the tutorial's stage 5 does —
> not as a `jobs:` cron.

### Inspect per-service status

```bash
dibbla apps list                              # alias, URL, status, last deployed
dibbla apps update myapp --replicas 3         # rejected with PATCH_AMBIGUOUS on multi-service
                                              # (edit dibbla.yaml + redeploy --update instead)
```

### Restart a single service (rolling)

```bash
dibbla apps restart myapp --service worker
dibbla apps restart myapp -s web --quiet
dibbla apps restart myapp -s redis --json | jq '.status'
```

Idempotent — calling twice in a row produces two pod rollouts.

### Inspect one app in full

```bash
dibbla apps get myapp                # status, running commit, size, health, login policy + per-service breakdown
dibbla apps get myapp --json | jq '.services[].name'
dibbla apps card myapp               # the same, as the app card: adds review / scan / agent
dibbla apps get myapp --review       # the REVIEW.md the running app was deployed with
```

`apps get` is what `logs --pod-stream` 404s point at when the service name doesn't match a pod.

### Run application checks and gate on the outcome

```bash
dibbla apps checks list myapp                       # definitions, classification, enabled state
dibbla apps checks run myapp --check home-page      # exit 0 = pass, 8 = fail, 9 = error, 10 = indeterminate
dibbla apps checks run myapp --async --quiet        # prints the execution id, returns immediately
dibbla apps checks run myapp --follow --json \
  | jq -c 'select(.type=="summary")'                # one terminal line: outcome + exit_code
dibbla apps checks history myapp --since 24h        # typed results: outcome, stable code, summary
dibbla apps checks enable myapp --yes               # turn the checks runtime on (owner/admin)
dibbla apps checks disable myapp --yes              # turn it off, keep definitions + history
```

The exit code **is** the product outcome (0/8/9/10/12/13), so a CI step fails exactly when the app fails its own assertions — no output scraping. Transport problems keep the CLI-wide codes (3 auth, 4 not found, 5 bad request, 6 conflict, 7 timeout, 1 other).

### Check Gardener status and review a proposal

```bash
dibbla apps maintenance status myapp --json
dibbla apps maintenance ask "How are my apps?"
dibbla apps maintenance ask "Which of them changed last?" --conversation gcv_…   # id from the answer
dibbla apps maintenance ask "Any recent errors?" --app myapp --json
dibbla apps maintenance run myapp --follow --json \
  | jq -c 'select(.type=="summary")'          # outcome + exit_code; 0 calm, 11 finding
dibbla apps maintenance run myapp --async --idempotency-key nightly-2026-09-01
dibbla apps maintenance runs myapp --limit 10 --json

dibbla apps proposals list myapp --pending --json
dibbla apps proposals show myapp pr_0123456789abcdef0123 --diff --json
```

When Gardener is off, show the app's returned price or say it is included,
and share the confirmation link if provided. Only an owner or admin can
confirm in Dibbla. A `404` with `MAINTENANCE_AGENT_NOT_FOUND` (exit 4)
means maintenance is unavailable. Check the returned reason.

Reusing `--idempotency-key` follows the
original execution; it does not start a second run. The CLI never computes who
may approve: `show` prints the server `decision` object, and the author of a
maintenance proposal cannot approve it. For Gardener, give the person the review link and read the status again after their decision.

### Tail logs for the whole deployment (all services merged)

```bash
dibbla logs myapp                       # last 15 min, every service in the deployment
dibbla logs myapp -f --since 10m        # backfill 10 min then follow, all services
dibbla logs myapp --grep "ERROR" --since 1h
dibbla logs myapp --json | jq '{svc: .labels.service, line}'
```

Omit `--service` and Loki returns lines from every container in the deployment, interleaved by timestamp. Each NDJSON entry carries a `labels.service` field so you can attribute lines to the originating service when reading `--json`. This is the default and the right starting point for "what is my deployment doing right now" or "where's the error coming from across services".

### Follow one service's logs

```bash
dibbla logs myapp --service web -f --since 5m
dibbla logs myapp --service worker --grep "ERROR"
dibbla logs myapp --service redis --json | jq '.line'
```

Server forwards `?service=worker` to the existing Loki backend (cross-service, retained, supports `--grep`). Use this once the aggregated view points you at a specific service.

### Stream pod logs without Loki

```bash
dibbla logs myapp --service web --pod-stream -f --tail 100
```

When Loki isn't configured (or you specifically want the K8s-direct stream), `--pod-stream` switches to the K8s API endpoint. Each line is prefixed with `[<pod>] ` — useful for tracing which replica produced an error.

### Scope a secret to one service

```bash
# Each request prints a link; the person enters the value on that page —
# an agent names the secret, never the value.

# Per-service secret: only the web container sees this
dibbla secrets request NPM_TOKEN -d myapp --service web --title "npm token for the web build"

# Deployment-wide: every service sees this
dibbla secrets request DATABASE_URL -d myapp --title "Connection URL of the external database"

# Org-global: every deployment sees this
dibbla secrets request SHARED_API_KEY --title "Shared API key"

# The same scopes in the person's own terminal (value at a hidden prompt):
dibbla secrets set NPM_TOKEN -d myapp --service web

# List by scope — names only, never values
dibbla secrets list -d myapp                  # deployment-wide entries (service_name='')
dibbla secrets list -d myapp --service web    # per-web entries only
dibbla secrets list                           # global only
```

Precedence inside the web container at runtime: per-web (`NPM_TOKEN`) > deployment-wide (`DATABASE_URL`) > global (`SHARED_API_KEY`).

### Init container

```yaml
services:
  api:
    build: ./api
    port: 8080
    public: true
    init:
      - name: wait-for-redis
        image: busybox:1.36
        command: [sh, -c, "until nc -z $REDIS_HOST 6379; do sleep 1; done"]
        environment:
          REDIS_HOST: ${DIBBLA_SVC_REDIS_HOST}   # service discovery, filled in server-side
  redis:
    image: redis:7
    port: 6379
    expose_to: [api]
```

```bash
dibbla deploy --alias api -m "feat: wait for redis before starting"
```

The init runs to completion before the main `api` container starts on every pod.

**An init container gets no Dibbla secrets** — only the literal `environment:`
written under it, and a `${VAR}` there is filled in from the deploy shell, so a
secret would be written into the manifest as plain text. A migration that needs
the database URL therefore runs at the start of the service's own container
(`CMD ["sh", "-c", "migrate up && exec node server.js"]`), where the
`DATABASE_URL_<NAME>` secret is injected.

### Healthchecks (liveness / readiness / startup)

```yaml
services:
  api:
    build: ./api
    port: 8080
    public: true
    healthcheck:
      liveness:
        http_get: { path: /healthz, port: 8080 }
        period_seconds: 10
        failure_threshold: 3
      readiness:
        http_get: { path: /ready }
        period_seconds: 5
      startup:
        tcp_socket: { port: 8080 }
        failure_threshold: 30
```

`startup` lets a slow-booting container have 30 × 10s = 5 minutes before liveness kicks in — protects JVM/Rails-style apps from being killed at second 10.

### Multiple public services (hyphenated host)

```yaml
services:
  web:
    build: ./web
    port: 3000
    public: true                              # https://myapp.dibbla.com (lex-first → bare alias)
  api:
    build: ./api
    port: 8080
    public: true                              # https://myapp-api.dibbla.com
```

URL shape:

- The lex-first public service ("primary") owns the bare `<alias>.<base-domain>` for backwards compatibility — here `api` (alphabetical), so `https://myapp.dibbla.com` serves the API. Edit: with `web` lex-first, the bare alias would serve `web` instead.
- Other public services get `<alias>-<service>.<base-domain>` — one DNS label deep so the existing `*.dibbla.com` wildcard cert covers them without per-deploy wildcard issuance.
- Want a specific service at the bare alias regardless of lex order? Give it a `domain:` field with a custom hostname, or just rename the service so it's first alphabetically.

If your alias plus a service name would collide with another existing alias (e.g. you deploy `myapp` with a `web` service while `myapp-web` already exists), the deploy fails with `ALIAS_HOSTNAME_COLLISION` before any side effects.

### Per-service auth — open web + locked-down pgadmin

The canonical pattern for the dev-vs-prod admin UI question. Web is open to the world; pgadmin is reachable but only for invited users. Env-aware fields make the manifest one file across environments.

```yaml
version: 1
services:
  web:
    build: ./web
    port: 3000
    public: true                              # always open
  pgadmin:
    image: dpage/pgadmin4:latest
    port: 80
    public:
      default: false                          # not deployed in unspecified envs
      dev: true
      prod: true
    auth:
      require_login:
        dev: false                            # anyone in your Dibbla org can reach it in dev
        prod: true                            # locked down in prod
      access_policy:
        prod: invite_only                     # only specifically-invited users in prod
```

Resulting URLs after deploy:

```bash
dibbla deploy . --alias myapp --target-env dev -m "deploy dev"
# https://myapp.dibbla.com              (web — open)
# https://myapp-pgadmin.dibbla.com      (pgadmin — open within Dibbla)

dibbla deploy . --alias myapp --target-env prod -m "deploy prod"
# https://myapp.dibbla.com              (web — open)
# https://myapp-pgadmin.dibbla.com      (pgadmin — login + invite_only)
```

A public service without an `auth:` block falls back to the deploy-level `--require-login` / `--access-policy` flags, so existing single-public deploys keep working without changes.

**Precedence rule:** `require_login` is the master gate. `require_login: false` overrides any `access_policy` value — including one set in the same block. So you can write the equivalent variant with `access_policy: { default: invite_only }` instead of `prod: invite_only` and the dev override still works:

```yaml
auth:
  require_login: { default: true, dev: false }    # false in dev, true elsewhere
  access_policy: { default: invite_only }         # applies in every env
# In dev: require_login=false → policy is cleared, service open.
# In prod: require_login=true + invite_only → service gated.
```

### Custom domain

Not a manifest setting — connect the hostname with the CLI after the app is deployed:

```bash
dibbla domains add myapp www.example.com
# ✅ www.example.com is connected to 'myapp'.
#   Create this DNS record at your registrar:
#     Type:   CNAME
#     Host:   www
#     Target: cname.dibbla.com
#   Bare domain: most registrars cannot put a CNAME on the bare domain;
#   set up an HTTP redirect from it to www.example.com at your registrar instead.
#   Status: waiting for DNS — create the CNAME www.example.com → cname.dibbla.com, then run verify again

# after creating the record (propagation: minutes, occasionally up to an hour)
dibbla domains verify myapp www.example.com
# ✅ www.example.com: active — serving with a valid certificate

dibbla domains list myapp
dibbla domains remove myapp www.example.com --yes
# ✅ www.example.com is disconnected from 'myapp'.
#    Visitors now see Dibbla's "not connected" page while your DNS record still points here.
#    (reserved for 30 days; `dibbla domains add myapp www.example.com` connects it again at once)
```

The app keeps `https://myapp.dibbla.com` alongside the custom hostname. The manifest's `domain:` field is the older ingress-level path that replaces the alias host; leave it unset.

### Build-time secret

```yaml
services:
  web:
    build:
      context: ./web
      dockerfile: Dockerfile
      secrets:
        - id: npm_token
          source: NPM_TOKEN_SECRET
    port: 3000
    public: true
```

```dockerfile
# web/Dockerfile fragment
RUN --mount=type=secret,id=npm_token \
    NPM_TOKEN=$(cat /run/secrets/npm_token) npm ci
```

```bash
dibbla secrets request NPM_TOKEN_SECRET -d myapp --title "npm token for private packages"   # the person enters it on the linked page
dibbla secrets request --status <request-id> --wait                                           # exit 0 once it is entered
dibbla deploy --alias myapp -m "feat: private dep added"
```

The secret value is mounted into the BuildKit Solve via the named id and never lands in the image layer. After `dibbla deploy`, `kubectl exec deploy/myapp-web -- ls /run/secrets/` will be empty in the running container — the secret only existed during the build step that referenced it.

### Shell variable substitution (`${VAR}` in dibbla.yaml)

Compose-style shell-env substitution lets you parametrize the manifest from CI or your local shell without committing values to the file:

```yaml
# dibbla.yaml
services:
  web:
    image: ghcr.io/example/web:${BUILD_VERSION:-dev}
    port: 3000
    public: true
    environment:
      APP_VERSION: ${BUILD_VERSION:-dev}
      RELEASE_CHANNEL: ${RELEASE_CHANNEL:-stable}
      USER_HOME:   ${HOME}
      REDIS_URL:   ${DIBBLA_SVC_REDIS_URL}
```

```bash
BUILD_VERSION=v1.2.3 RELEASE_CHANNEL=beta dibbla deploy . --alias myapp -m "release v1.2.3"
```

Rules:

- `${VAR}` is substituted from the shell env at the moment `dibbla deploy` runs.
- `${VAR:-default}` provides a fallback when the var is unset.
- `${VAR}` with no shell value AND no default — the CLI errors before upload, naming the variable. Catches typos like `${DAATBASE_URL}`.
- Variables starting with `DIBBLA_` are **reserved** — they pass through to the server unchanged, regardless of your shell. Lets `${DIBBLA_SVC_REDIS_URL}` and friends work as documented (server fills them in at render time).
- Use `$$` to escape — `$${LITERAL}` ships as the literal text `${LITERAL}` in the YAML the server sees.
- **Never a secret.** The substituted value is written into the `dibbla.yaml` that is uploaded, as an env var: a name or value that looks like a secret is refused from an agent (`ENV_LOOKS_LIKE_SECRET`), and a name that is one of the app's secrets is refused from anyone (`ENV_SHADOWS_SECRET`). A secret is entered by the person — their own `dibbla secrets set NAME -d myapp`, or a `dibbla secrets request` link they chose — and reaches the container without a line in `environment:`.

CI integration with GitHub Actions:

```yaml
# .github/workflows/deploy.yml
env:
  BUILD_VERSION: ${{ github.sha }}
  RELEASE_CHANNEL: ${{ vars.RELEASE_CHANNEL }}
steps:
  - uses: actions/checkout@v4
  - run: dibbla deploy . --alias myapp --target-env prod -m "deploy ${{ github.sha }}"
```

### Re-running a failed deploy

```bash
dibbla deploy --alias myapp --update -m "fix: handle null org in /api/me"   # rolling, zero downtime
dibbla deploy --alias myapp --force  -m "redeploy: nuke and restart"        # tears down + recreates
```

`--update` and `--force` are mutually exclusive. Prefer `--update`. `--force` is appropriate when you've corrupted state and want the deployment recreated from scratch.

### Admin: force an orphan sweep

```bash
DIBBLA_ADMIN_TOKEN=$ADMIN_TOKEN dibbla admin reconcile
DIBBLA_ADMIN_TOKEN=$ADMIN_TOKEN dibbla admin reconcile --json | jq .deployments
```

Reads `DIBBLA_ADMIN_TOKEN` from env (NOT the user's API token). Reaches the deploy-api at `DIBBLA_API_URL`. Prints the K8s objects the reconciler swept (Deployments, Services, Ingresses). The endpoint only exists if the operator configured it; you'll see a 404 otherwise.

---

## Apps

```bash
dibbla apps list
dibbla apps update myapp -e NODE_ENV=production
dibbla apps update myapp -e NODE_ENV=production -e LOG_LEVEL=info
dibbla apps update myapp --replicas 3
dibbla apps update myapp --cpu 500m --memory 512Mi --port 3000
dibbla apps update myapp --replicas 2 --cpu 1 --memory 512Mi -e NODE_ENV=production
dibbla apps update myapp --favicon https://example.com/favicon.ico
dibbla apps update myapp --favicon ""   # Clear favicon

# Who can open the app (App type and App users)
dibbla apps update myapp --app-users anyone                       # External, no sign-in
dibbla apps update myapp --app-users anyone_who_signs_in          # External, let people sign up
dibbla apps update myapp --app-type internal --app-users teams_and_people
dibbla apps update myapp --app-type external                      # change only the type

# Older login guard settings (still work; not together with --app-users)
dibbla apps update myapp --require-login true
dibbla apps update myapp --require-login false          # Disable login guard
dibbla apps update myapp --access-policy invite_only
dibbla apps update myapp --access-policy ""             # Clear access policy
dibbla apps update myapp --google-scopes https://www.googleapis.com/auth/drive.readonly
dibbla apps update myapp --google-scopes https://www.googleapis.com/auth/drive.readonly --google-scopes https://www.googleapis.com/auth/calendar.readonly
dibbla apps delete my-old-app
dibbla apps delete my-old-app -y
```

---

## Db

```bash
dibbla db list
dibbla db list -q
dibbla db create my-new-db
dibbla db create --name my-new-db
dibbla db create mydb --deployment myapp   # Scope DB + DATABASE_URL secret to a deployment
dibbla db delete my-old-db
dibbla db delete my-old-db --yes
dibbla db delete my-old-db --yes -q
dibbla db dump my-production-db
dibbla db dump my-production-db -o backup.dump
dibbla db restore my-staging-db --file backup.dump
dibbla db restore my-staging-db -f /tmp/backup.dump
psql "$(dibbla db connect myapp -q)"                 # connect; the URL never reaches the screen
export DATABASE_URL="$(dibbla db connect myapp -q)"  # into this shell's environment, for a local run
dibbla db connect myapp   # a person at a terminal only: prints the URL with tips
```

The password in that URL is the person's own Dibbla API token — an
account-wide credential, not a database password. An AI agent uses
`db connect` only inside `$(...)`, as in the first two lines, and never prints
its output, echoes it or writes it to a file.

---

## Secrets

**When the app needs a secret, the person chooses how to enter it.** An agent
says first that it does not handle the value — it goes from the person straight
to Dibbla — and then offers two ways, the terminal first. It creates a link only
when the person chooses one.

**1. In the person's own terminal (`secrets set`):**

```bash
dibbla secrets set API_KEY -d myapp                  # paste the value, press Enter once → Saved API_KEY (N characters)
dibbla secrets set TLS_KEY -d myapp --multiline      # several lines: paste them, then Enter on an empty line
dibbla secrets set TLS_KEY -d myapp < tls.key        # or from a file the person keeps
dibbla secrets set API_KEY                           # without -d: an org-wide secret
dibbla secrets set DATABASE_URL --deployment myapp   # an external database; `db create` makes its own
dibbla secrets list -d myapp
dibbla secrets delete API_KEY -d myapp -y
```

The prompt shows no part of the value. It counts the characters as they
arrive, so a paste is visibly taken, and the answer says how many were saved.
Enter with nothing pasted asks again; Ctrl-C cancels and saves nothing. It
works before the app's first deploy.

**These `set` commands are the person's.** They run them in their own terminal
(or use the console's Secrets page) and the value goes from their clipboard or
file straight to Dibbla. An agent never supplies the value — not as the
argument (`dibbla secrets set API_KEY "…"`), not through `echo "…" |`; either
puts the secret into the agent's transcript and the shell history, and the CLI
warns when a value arrives as an argument.

**2. A one-time link in Dibbla Console (`secrets request`) — when the person chose it:**

```bash
# A link for the person. --title and --why are what they read on the page.
dibbla secrets request STRIPE_API_KEY -d myapp --title "Stripe secret key" \
  --why "The shop charges cards with it. Stripe dashboard → Developers → API keys."
#    → prints the link, the request id (sreq_…) and when it expires (15 min)

# Give the person the link. Then wait — exit 0 once the value is entered,
# 1 if they cancelled it on the page, 7 if it expired:
dibbla secrets request --status <request-id> --wait
```

The person opens the link signed in to Dibbla Console and types the value
there; the page names the app and the secret, and says the value goes straight
to Dibbla and never to the assistant. It never passes through the terminal,
the shell history or the agent's transcript, and the command never sees it.
Only the person who made the request can open the page — in the same
organization, with a role that may write secrets; anyone else sees "not found".
It works before the app's first deploy. Run the request without `--wait`: an
agent's shell call shows its output only when the command ends, so the link
would arrive after the wait. A person at their own terminal can add `--wait` to
the request itself. `--json` gives the server's document (`request_id`,
`entry_url`, `expires_at`, `state`), never a value.

A secret is write-only: there is no command that prints its value.
`dibbla secrets get` was removed — it explains that and exits 1. The running
app gets its secrets in its environment. (`dibbla storage credentials` prints
no secret either: it mints a one-hour key of the person's own for one bucket,
and the app's `STORAGE_*` secrets stay unread.) When a task needs a secret's value, the person enters
it — `dibbla secrets set` in their terminal, or a `dibbla secrets request` link
they chose; never have a secret value pasted through an AI assistant.

**A plain env var that should have been a secret (`env promote`):**

```bash
dibbla env pull -d myapp      # names the plain variables that look like secrets, e.g. STRIPE_SECRET_KEY
dibbla env promote STRIPE_SECRET_KEY -d myapp --title "Stripe secret key" \
  --why "Roll the key in the Stripe dashboard first: the old one was visible as a setting."
dibbla secrets request --status <request-id> --wait
```

The value has been readable as configuration, so it counts as exposed: the
person rotates it where it was issued and enters the **new** value on the page
(the page refuses the unchanged one). Dibbla then stores the secret, removes
the env var and restarts the app. `ENV_FROM_MANIFEST` means the variable is in
`dibbla.yaml` `environment:` — remove the line, request the secret with
`dibbla secrets request`, then deploy. `ENV_VAR_NOT_FOUND` means there is no
plain env var of that name (check the case, and `--service` in a multi-service
app).

**Bulk import from a `.env` file (no redeploy):**

```bash
# A file the person wrote. Keep it OUTSIDE the deploy dir — a .env in the
# deploy root is a guardrail blocker and is stripped from VCS. Reference it by
# path; an agent may run the import but never opens the file:
dibbla secrets import ../secrets/.env.prod -d myapp

# Preview the keys that would be set (no values, no network):
dibbla secrets import ../secrets/.env.prod -d myapp --dry-run

# Per-service scope:
dibbla secrets import .env -d myapp -s web
```

Every key is validated against `^[a-zA-Z][a-zA-Z0-9_]{0,127}$` before anything
is sent; if any key is invalid, nothing is imported. The server upserts, so a
re-run is safe. Output is key names + a count only — values are never printed.

### Set up a local development environment (env pull)

Values live in Dibbla, names live in the code. Variables come down with their
values; secrets come down by name only — Dibbla never hands out a secret's
value, so each one gets a development value of your own. In a folder linked to
the app (`dibbla clone` / `dibbla link`), the whole setup is:

```bash
cat .env.example                 # 1. the names the app needs, one comment each — nothing to fill in
dibbla env pull                  # 2. variables → .env.local (0600), secrets as empty NAME= lines; .env.local added to .gitignore if missing
#    ✅ .env.local: 3 variable(s) from Dibbla (app my-app) — 2 inline, 1 platform
#       2 secret(s) by name only — Dibbla never hands out a secret's value; fill in development values (0 already set here)
#       added .env.local to .gitignore so git never sees it
#       This file lives only on this machine.
#                                # 3. the person puts a development value on each empty secret line (a test key, a sandbox account) — you do not open the file
git status --short               # 4. no .env.local here — ever
docker build -t my-app . && docker run --rm -p 3000:3000 --env-file .env.local \
  -e DATABASE_URL_MY_APP_DB="$(dibbla db connect my_app_db -q)" my-app
#                                # 5. or `npm run dev` / `go run .` with the file loaded — whatever the Dockerfile/template does
```

The secret lines sit under one comment, with a hint above each database URL:

```bash
# Secrets: Dibbla never hands out a secret's value. Set a development value for each one here.
# DATABASE_URL_MY_APP_DB: for a connection of your own, use "$(dibbla db connect my_app_db -q)" in the start command — it carries your API token, so not in this file
DATABASE_URL_MY_APP_DB=
STRIPE_API_KEY=
```

A secret line you filled in is yours: no later `env pull` overwrites it, not
even `--replace`. If the command lists lines it "kept" and the file comes from
a pull made before secrets became write-only, those values are the app's real
secrets — replace them with development values.

**The database URL comes from `db connect`, or from a local Postgres.**
`DATABASE_URL_*` is a secret, so the pull leaves it empty.
`dibbla db connect <name> -q` returns the app's database through the public
proxy, signed in with your own Dibbla login, so it works everywhere — and since
the URL's password is that login's API token, it goes into `$(...)` and nowhere
else (not into `.env.local`, not onto the screen). Set it in
the start command as above (`-e` wins over `--env-file`), or run
`export DATABASE_URL_MY_APP_DB="$(dibbla db connect my_app_db -q)"` before
`npm run dev` / `go run .` — dotenv loaders do not override a variable that is
already set. A bucket's `STORAGE_<NAME>_*` keys are the app's and cannot be
fetched; point those lines at a local S3-compatible store, or run without the
bucket. To look into the real bucket with your own tools, see "Use a bucket
from your machine" below.

Then tell the person, in one sentence and their own language: *the app's
settings were fetched from Dibbla and live only on this computer; the secrets
need development values of their own* — and, for the database, offer a local
Postgres (the `postgres` image in Docker, its URL on the
`DATABASE_URL_*` line) or `db connect` if they want the real data, in which
case say that the app then runs against the same database as the real app. Do
not ask them to understand git, secrets or environment variables; they said
"set up a local environment" and that is all they need to know.

**The app needs a new secret** (an API key for a new integration, say):

```bash
# 1. The person enters the value — not through you. Offer their own terminal first:
#      dibbla secrets set STRIPE_API_KEY -d my-app
#    or, if they choose a link:
dibbla secrets request STRIPE_API_KEY -d my-app --title "Stripe secret key"   # the person enters the value in Dibbla Console
dibbla secrets request --status <request-id> --wait                               # exit 0 once it is entered
printf 'STRIPE_API_KEY= # Stripe secret key\n' >> .env.example   # 2. the name goes into the code
dibbla env pull                                        # 3. an empty STRIPE_API_KEY= line here — fill in a test key
dibbla deploy -m "Stripe integration" --update         # the running app gets the real value from Dibbla
```

**`env pull` names a plain variable that looks like a secret** (it says
`STRIPE_SECRET_KEY look like secrets but are plain env vars`): offer to
promote it. It has been readable as configuration, so the person rotates it at
the provider and enters the new value on the page; the env var is removed and
the app restarted.

```bash
dibbla env promote STRIPE_SECRET_KEY --title "Stripe secret key" \
  --why "Roll the key in the Stripe dashboard first: the old one was visible as a setting."
dibbla secrets request --status <request-id> --wait
```

Never write the value into `.env.local` by hand as the only place: the file
does not travel, so the deployed app would start without it.

**One service of a multi-service app**, and the two other output modes:

```bash
dibbla env pull -d my-app --service worker   # the worker's view: its per-service secrets, its DIBBLA_SVC_*
eval "$(dibbla env pull --stdout)"            # variables into the current shell; secrets only as comments, no file written
dibbla env pull --json | jq '.entries[] | {name, kind, scope, origin, effective, live}'   # where each name is set, which one the app gets, and whether it is live
```

A viewer (read role) is refused.

**Use a bucket from your machine** (`storage credentials`). The key is the
person's own — minted when the command runs, that one bucket's objects only,
valid for an hour — never the app's. Its output is a secret key, so it goes
straight into `eval`, in the same command as the tool that uses it:

```bash
eval "$(dibbla storage credentials my-uploads -q)" && aws --endpoint-url "$AWS_ENDPOINT_URL" s3 ls "s3://$DIBBLA_BUCKET"
eval "$(dibbla storage credentials my-uploads -q)" && rclone copy ./seed ":s3:$DIBBLA_BUCKET/seed" --s3-env-auth --s3-no-check-bucket --s3-endpoint "$AWS_ENDPOINT_URL"
```

rclone needs `--s3-no-check-bucket`: the key may use the bucket, not create
one. When it expires, run the command again. A person at a terminal may run it
without `-q` to see the lines and the expiry; an agent never does.

> **Quote values containing `$` with single quotes.** The `.env` parser expands
> `${VAR}` inside double quotes, so `PASSWORD="p$assw0rd"` silently imports as
> `p`. Write `PASSWORD='p$assw0rd'` instead. Full grammar in `reference.md`
> under "`.env` file grammar".

**Bulk seed env vars at deploy / update time (`--env-file`):**

```bash
# Settings that are not secret. File is the base layer; -e overrides individual keys (file < -e):
dibbla deploy . --env-file ../config/app.env -m "feat: initial deploy"
dibbla apps update myapp --env-file ../config/app.env -e LOG_LEVEL=debug
```

Every key in the file is checked like `-e`: a name that is one of the app's
secrets, or a name or value that looks like a secret, is refused. A file of
keys and passwords is `dibbla secrets import <file> -d <alias>`, not `--env-file`.

---

## Workflows

```bash
# List and inspect
dibbla workflows list
dibbla workflows list -o json
dibbla wf list                        # alias

# Get a workflow definition
dibbla workflows get my-workflow
dibbla workflows get my-workflow -o json
dibbla workflows get my-workflow --revision abc123

# Create, update, validate
dibbla workflows create -f workflow.yaml
dibbla workflows update my-workflow -f workflow.yaml
dibbla workflows validate -f workflow.yaml

# Delete
dibbla workflows delete my-workflow
dibbla workflows delete my-workflow --yes

# Execute
dibbla workflows execute my-workflow
dibbla workflows execute my-workflow --data '{"query": "hello"}'
dibbla workflows execute my-workflow -f input.json
dibbla workflows execute my-workflow --node api_node_1

# URL and API docs
dibbla workflows url my-workflow
dibbla workflows api-docs my-workflow
dibbla workflows api-docs my-workflow -o json
```

---

## Nodes

```bash
# Add a node from a file
dibbla nodes add my-workflow -f node.yaml

# Add a node inline
dibbla nodes add my-workflow --inline '{"id":"transform","type":"code","code":"return input"}'

# Remove a node
dibbla nodes remove my-workflow transform
dibbla nodes remove my-workflow transform --yes
```

---

## Edges

```bash
# Add an edge between nodes
dibbla edges add my-workflow "input.output -> transform.input"

# Remove an edge
dibbla edges remove my-workflow "input.output -> transform.input"

# List all edges
dibbla edges list my-workflow
dibbla edges list my-workflow -o json
```

---

## Inputs

```bash
# Set a node input value
dibbla inputs set my-workflow agent1 system_prompt "You are a helpful assistant"
dibbla inputs set my-workflow agent1 temperature 0.7

# Set to null
dibbla inputs set my-workflow agent1 max_tokens ignored --null
```

---

## Tools

```bash
# Add a tool to an agent node
dibbla tools add my-workflow agent1 web_search
dibbla tools add my-workflow agent1 calculator

# Remove a tool
dibbla tools remove my-workflow agent1 web_search
```

---

## Revisions

```bash
# List revisions
dibbla revisions list my-workflow
dibbla rev list my-workflow           # alias
dibbla revisions list my-workflow -o json

# Create a snapshot
dibbla revisions create my-workflow
dibbla revisions create my-workflow -q   # prints only the revision ID

# Restore
dibbla revisions restore my-workflow abc123
```

---

## Functions

```bash
# List available functions
dibbla functions list
dibbla fn list                        # alias
dibbla functions list --server my-server
dibbla functions list --tag search
dibbla functions list -o json

# Get function details
dibbla functions get my-server web_search
dibbla functions get my-server web_search -o json
```

---

## Scripting tips

- Use `-y` / `--yes` to skip confirmations: `apps delete`, `db delete`, `secrets delete`, `workflows delete`, `nodes remove`.
- Use `-q` / `--quiet` on `db list`, `db delete`, `db connect`, and workflow commands for minimal output. `db connect -q` prints the person's API token inside the URL, so it only ever runs inside `$(...)`.
- Use `-o json` on workflow commands for machine-readable output.
- Use `db list -q` for name-only loops. There is no command that prints a secret's value: `secrets get` was removed, because secrets are write-only.
- `revisions create -q` prints only the revision ID for scripting.

```bash
# Save a revision and capture the ID
REV=$(dibbla revisions create my-workflow -q)
echo "Created revision: $REV"

# Loop over databases
for db in $(dibbla db list -q); do echo "$db"; done

# Validate before deploying a workflow
dibbla workflows validate -f workflow.yaml && dibbla workflows update my-workflow -f workflow.yaml
```

---

## Agent workflows

Step-by-step patterns for AI agents deploying and managing apps non-interactively.

### Pre-deploy guardrails workflow

```bash
# 1. Code is ready — run guardrails checks by reviewing the source code
#    Check for: security issues, database anti-patterns, unsafe API calls, external write safety
#    See guardrails.md for the full checklist

# 2. Present the guardrails report to the user (example):
#
#    ## Pre-deploy guardrails report
#    - [x] Security (OWASP Top 10): OK
#    - [x] Database usage: OK
#    - [x] REST/API calls: 1 warning
#      - WARNING: No retry logic on payment API call in src/services/payment.js:23
#    - [x] External writes: OK
#    **Result: PASSED with 1 warning**
#
#    Ask: "There is 1 warning. Should I fix this before deploying, or proceed as-is?"

# 3. Wait for user confirmation before deploying or fixing anything

# 4. Deploy only after explicit user approval
dibbla deploy . --alias my-app --update
```

### Deploy a new app (first time)

```bash
# 0. The directory must contain a Dockerfile — dibbla does NOT autodetect
#    languages or run buildpacks. Minimal example:
#
#    FROM node:20-alpine AS build
#    WORKDIR /app
#    COPY package*.json ./
#    RUN npm ci --omit=dev
#    COPY . .
#    EXPOSE 3000
#    CMD ["node", "server.js"]
#
# 1. Check if the app already exists
dibbla apps list

# 2. If NOT listed, secrets first. Request each one the app reads — a secret
#    can be set for an alias that has not been deployed yet. Give the person
#    the link it prints; they enter the value on that page, then wait:
dibbla secrets request API_KEY -d my-app --title "API key for the payment provider"
dibbla secrets request --status <request-id> --wait
#    A managed database brings its own DATABASE_URL_<NAME> secret:
dibbla db create my_app_db --deployment my-app

# 3. Deploy, with -e only for values that are not secret
dibbla deploy . --alias my-app -m "feat: initial deploy" \
  -e NODE_ENV=production \
  -e PORT=3000

# 4. Verify it's running
dibbla apps list
```

### Update an existing app (zero downtime)

```bash
# Rolling update — re-deploys the code, keeps existing env vars
dibbla deploy . --alias my-app --update

# To change env vars without redeploying code (values that are not secret;
# a secret gets a new value through: dibbla secrets request NAME -d my-app)
dibbla apps update my-app -e LOG_LEVEL=debug -e NEW_VAR=value
```

### Continue work on another machine (clone → deploy --update)

The app was built and deployed from machine A; you are an agent on machine B, which has never seen the code. **There is no sync service between machines — the deploy history is the sync.** Each `dibbla deploy` is a commit in the app's Dibbla-managed repo, so B gets exactly what A last deployed and A gets B's work back the same way.

```bash
# ── Machine A (earlier) ────────────────────────────────────────────
dibbla deploy . --alias my-app -m "feat: add /export endpoint" --update
# Anything A did NOT deploy (uncommitted edits, local branches, build
# outputs, .env files) does not travel. If it matters, deploy it first.

# ── Machine B ──────────────────────────────────────────────────────
# 1. Log in (same account; the org pin decides which apps you see)
dibbla login --browser                    # or: dibbla login --api-key <token>
dibbla org list                           # confirm the org that owns the app
dibbla apps list                          # my-app should be listed

# 2. Clone the deployed state — never `git clone` a URL by hand; the CLI
#    resolves it via /vcs/info and git reads the login through the helper.
#    Already standing in the folder you want (empty, `git init`ed, or with
#    your own commits)? `dibbla link my-app` instead — it picks the right
#    git steps for the folder's state.
dibbla clone my-app --into ./my-app
cd my-app
git log --oneline -5                      # one line per deploy; HEAD = what is running

# 3. Work as usual (edit, run tests, commit locally if you like —
#    local commits are fine, they just never leave this machine via git)
$EDITOR src/export.js

# 4. Ship it back with a deploy: it commits, pushes to Dibbla and follows. The
#    app keeps its env vars and secrets, which were never in the clone anyway.
#    Guardrails still apply: review, REVIEW.md, user confirmation.
dibbla deploy -m "fix: paginate /export"

# ── Machine A (later) ──────────────────────────────────────────────
# A's working copy is now behind. In A's linked folder:
dibbla status                             # "1 commit(s) behind Dibbla"
dibbla link my-app                        # already linked → git pull --ff-only
```

Picking an **older deploy** instead of the latest — for a bisect, a rollback build, or to see what a customer was running:

```bash
curl -sS -H "Authorization: Bearer $DIBBLA_API_TOKEN" \
  https://api.dibbla.com/api/deploy/deployments/my-app/vcs/commits?limit=10
dibbla clone my-app --ref 3f2a9c1 --into ./my-app-3f2a9c1
```

Things that trip agents up here:

- **`git push` is refused?** Not everyone may push to an app directly. Do not work around it and do not answer it by proposing a GitHub/GitLab remote — Dibbla already holds the history. Run `dibbla deploy -m "…"` in the linked folder: it uploads the folder where a push is not allowed. A push refused with `fetch first` is something else: your copy is behind the latest version, see below.
- **The deploy is refused with exit `22`** — a colleague (or another agent) deployed after this copy was taken, or Dibbla cannot tell which version an unlinked folder started from. Nothing was deployed. `dibbla clone my-app --into ../my-app-latest`, bring the changes over without dropping theirs, test, tell the user who deployed what, and deploy from the new folder when they agree. Never use `--force-overwrite` on your own.
- **Only deployed state syncs.** If the user says "the change I made this morning is missing", it was never deployed from the other machine — ask them to deploy from there, then re-clone.
- **No secrets in the clone — but the list of names is.** `.env`, `.env.local`, `*.pem`, `*.key` are filtered from VCS; `.env.example` is kept, so the clone tells you what the app needs. The app already has its values on the platform (`deploy --update` preserves them); to run it here, `dibbla env pull` writes the variables and the secrets' names to `.env.local`, and you fill in development values — see "Set up a local development environment".
- **The team already keeps the code on GitHub/GitLab?** Then clone from there — branches, collaborators — and use `dibbla clone` to inspect what was actually deployed (`git diff` between the two answers "is prod behind main?"). Never *introduce* GitHub for the sake of saving; a missing remote is not a problem.
- **"Where does this app's code live?" / "Is GitHub the source?"** `dibbla apps get my-app` has a `Code:` line, `dibbla apps mirror show my-app` the details. Dibbla Git — the app's own history at Dibbla, one commit per deploy — is always the source of truth. A **GitHub mirror** copies each new deploy one way to a repository; pushing to that GitHub branch deploys nothing, and a commit made there makes the next copy fail (`Last copy to GitHub failed … non-fast-forward`). Fix: move the GitHub branch back, then `dibbla apps mirror retry my-app`. Owners and admins link one with `dibbla apps mirror link my-app owner/name [--branch main]` (GitHub must be connected once in the console under Organization settings → Integrations; the command says so when it is not), and `unlink | pause | resume` it the same way.
- **"Deploy every time I push to GitHub."** Link the mirror first, then `dibbla apps source set my-app github` (owners and admins; it shows in the Audit log). From then on each push to the linked branch deploys exactly that commit, and `dibbla apps source show my-app` names the last commit deployed. `dibbla deploy` answers `CODE_SOURCE_IS_GITHUB: The code for this app is managed from GitHub acme/my-app@main — push there.` — commit and push to that branch instead. `dibbla apps source set my-app dibbla` makes Dibbla Git the source again.

### Deploy-or-update pattern

```bash
# Check if app exists, then deploy or update accordingly
if dibbla apps list 2>/dev/null | grep -q "my-app"; then
  dibbla deploy . --alias my-app --update
else
  # first deploy: the app's secrets are already entered (dibbla secrets request NAME -d my-app)
  dibbla deploy . --alias my-app \
    -e NODE_ENV=production
fi
```

### Full setup: app + database + secrets

```bash
# 1. Create the database (scoped to the deployment).
#    The auto-created secret is ALWAYS named DATABASE_URL_<UPPERCASED_NAME>,
#    e.g. DATABASE_URL_MY_APP_DB here — regardless of scope. --deployment only
#    controls whether the db + secret are org-wide or scoped to this deployment,
#    never the secret name (it is never a bare DATABASE_URL).
dibbla db create my_app_db --deployment my-app

# 2. Additional secrets: a link for the person, who enters the key there
#    (works before the app's first deploy); wait until it is entered
dibbla secrets request API_KEY -d my-app --title "API key for the payment provider"
dibbla secrets request --status <request-id> --wait

# 3. Deploy, with -e only for values that are not secret
dibbla deploy . --alias my-app \
  -e NODE_ENV=production

# 4. Verify — names only, never values
dibbla apps list
dibbla secrets list -d my-app

# For a local run against the same database (the URL carries your API token — never print it)
export DATABASE_URL_MY_APP_DB="$(dibbla db connect my_app_db -q)"
```

### Tear down an app

```bash
# Always use --yes to avoid interactive prompt
dibbla apps delete my-app --yes
dibbla db delete my_app_db --yes
dibbla secrets delete API_KEY -d my-app --yes
```

### Install a template and start iterating

```bash
# 1. Show available templates to the user
dibbla template list

# 2. Install the one they picked (default destination — ./<template_path>)
dibbla template install expense-reporter

# 3. The bootstrap yaml does the rest automatically:
#    - tool checks (git, node, go, dibbla)
#    - dibbla self-update (auto-installs latest dibbla)
#    - clones the template project into CWD
#    - dibbla login via env-var (DIBBLA_AUTH_SERVICE_URL picked up from parent)
#    - npm install, go build, start dev servers (ports per template)
#    - opens the app in the default browser
#
#    End state: a live local project the user can edit.

# 4. Iteration: re-run the inner dibbla-task.yaml any time
cd expense-reporter-template-1
dibbla run
# idempotent — existing installs skip, stale dev servers are reclaimed
```

### Run a bootstrap yaml directly (without dibbla template install)

```bash
# Same end state, one command:
mkdir my-app && cd my-app
dibbla run https://raw.githubusercontent.com/dibbla-agents/dibbla-public-templates/master/getting-started.dibbla-task.yaml
```

## Workflows

These three transcripts cover the lifecycle: build a new workflow from scratch, iterate on it via patches, and roll back when something goes wrong. The full mental model is in [workflows.md](workflows.md); this page is for copy-paste shape.

### Build an agent + tool workflow from scratch

The canonical "ask an LLM a question, let it call a weather tool" shape. Validate before sending, smoke-test after.

```bash
# 1. Discover what's available — registry, not YAML, is the source of truth
dibbla fn list --tag accepts_tools                  # agent-eligible functions
dibbla fn list --server function-server         # all functions on the server
dibbla fn get function-server reasoning_agent_function   # full schema

# 2. Author the slim YAML
cat > /tmp/weather.yaml <<'EOF'
name: weather_assistant
label: "Weather Assistant"
description: "Asks an LLM the weather, with one tool wired in"
nodes:
  - id: api_input
    type: api
    inputs: [question]
    outputs: [question]

  - id: system_prompt
    type: function
    function: handlebars_template
    server: function-server
    inputs:
      script: |
        You are a helpful weather assistant.
        Use the get_weather tool whenever the user asks about a location.
    outputs: [error, output]

  - id: agent
    type: function
    function: reasoning_agent_function
    server: function-server
    inputs:
      model: "claude-sonnet-5-5"
      prompt_message: ~
      system_message: ~
    tools:
      - weather_tool
    outputs: [response]

  - id: weather_tool
    type: function
    function: get_weather_function
    server: function-server
    inputs:
      query: ~
    outputs: [result]

  - id: api_response
    type: api_response
    linked_to: api_input
    inputs: [response]

edges:
  - api_input.question -> agent.prompt_message
  - system_prompt.output -> agent.system_message
  - agent.response -> api_response.response
EOF

# 3. Validate — safe, never persists
dibbla wf validate -f /tmp/weather.yaml

# 4. Create on HEAD
dibbla wf create -f /tmp/weather.yaml

# 5. Print the HTTP endpoint and a curl example
dibbla wf api-docs weather_assistant

# 6. Smoke-test from the CLI
dibbla wf execute weather_assistant --data '{"question":"What is the weather in Berlin?"}'

# 7. Snapshot the working version before any edits
dibbla revisions create weather_assistant
```

### Today's date in the system prompt (no cycle)

A frequent need: inject "today's date" (or any other live value) into an agent's system prompt. The shape that does **not** create a cycle is `data_source -> handlebars_template -> agent.system_message`, with the data source kept out of the agent's `tools:` list.

```yaml
name: dated_assistant
nodes:
  - id: api_input
    type: api
    inputs: [message]
    outputs: [message]

  - id: today
    type: function
    function: todays_date
    server: function-server
    inputs: { triggered: true }    # native YAML bool — not "true"
    outputs: [date]

  - id: prompt
    type: function
    function: handlebars_template
    server: function-server
    inputs:
      script: "Today is {{date}}.\n\nYou are a helpful assistant. Answer the user's message clearly and briefly."
      date: ~                       # filled at runtime by today.date
    outputs: [output]

  - id: agent
    type: function
    function: reasoning_agent_function
    server: function-server
    inputs:
      model: "claude-sonnet-5-5"
      system_message: ~
      prompt_message: ~
    # NOTE: `today` is NOT listed in tools: — it's a pure data input.
    # Listing it here AND wiring today.date -> prompt.date would create
    # the tool+data-edge cycle described in workflows.md §6.

  - id: api_response
    type: api_response
    linked_to: api_input
    inputs: [response]
    # `error` is deliberately NOT wired in — a wired input gates the response
    # node, and a successful run never produces `error`, so the workflow would
    # hang. See workflows.md §6. Read failures from `wf logs <runId>` instead.

edges:
  - api_input.message -> agent.prompt_message
  - today.date        -> prompt.date
  - prompt.output     -> agent.system_message
  - agent.response    -> api_response.response
```

Verify with a follow-mode smoke test, which surfaces watchdog WARNs immediately if anything fails to fire:

```bash
dibbla wf create -f /tmp/dated_assistant.yaml
dibbla wf execute dated_assistant --data '{"message":"What date is it?"}' --follow
```

### Iterate on an existing workflow with patches

Smaller changes are faster as patch operations against HEAD than as full updates. Each command applies one operation; pair the sequence with `revisions create` snapshots so you can roll back.

```bash
# Always snapshot before a patch sequence
dibbla revisions create weather_assistant

# Add a date tool (a plain function node — no inputs needed)
dibbla nodes add weather_assistant --inline '{
  "id":"date_tool",
  "type":"function",
  "function":"todays_date",
  "server":"function-server",
  "outputs":["date"]
}'

# Or from a file when the spec is bigger
cat > /tmp/news_tool.json <<'EOF'
{
  "id": "news_tool",
  "type": "function",
  "function": "news_search_function",
  "server": "function-server",
  "inputs": {"query": null},
  "outputs": ["headlines"]
}
EOF
dibbla nodes add weather_assistant -f /tmp/news_tool.json

# Wire the date_tool's output into the agent's system message
# (the existing edge from system_prompt → agent.system_message must be removed first
# — an input port can only have one incoming edge)
dibbla edges remove weather_assistant "system_prompt.output -> agent.system_message"
dibbla edges add    weather_assistant "date_tool.date -> agent.system_message"

# Pin a specific model on the agent (overrides the YAML hardcode without rewriting it)
dibbla inputs set weather_assistant agent model "claude-sonnet-5-5"

# Attach the new tools to the agent — these are by node id, not function name
dibbla tools add weather_assistant agent date_tool
dibbla tools add weather_assistant agent news_tool

# List edges to confirm the wiring
dibbla edges list weather_assistant

# Snapshot the new known-good state
dibbla revisions create weather_assistant

# Re-run the smoke test
dibbla wf execute weather_assistant --data '{"question":"What is the weather in Berlin today?"}'
```

### Roll back a bad change

When a patch sequence broke something, restore the most recent good revision. Note that `restore` overwrites HEAD — it is not a checkout you can return from without re-restoring.

```bash
# See available revisions, newest first
dibbla revisions list weather_assistant
# ID     TIMESTAMP             LABEL
# 87f3   2026-05-05T13:42:18Z
# 1td9   2026-05-05T13:08:42Z
# 9k3q   2026-05-04T18:11:00Z

# Snapshot the (broken) HEAD before restoring — so you can recover the
# broken state if you change your mind, or diff to understand what went wrong
dibbla revisions create weather_assistant

# Restore the known-good revision; HEAD now equals 1td9
dibbla revisions restore weather_assistant 1td9

# Confirm by re-running the smoke test
dibbla wf execute weather_assistant --data '{"question":"What is the weather in Berlin?"}'

# If you need a copy of the broken state for inspection without affecting HEAD:
dibbla wf get weather_assistant --revision <broken_id> -o yaml > /tmp/broken.yaml
```

### Calling a workflow from production code

Two paths exist; pick the right one. From a Dibbla-deployed app with a `WORKFLOW_API_KEY` (an `ak_…` Bearer token), use the **gateway URL** — not the URL `wf api-docs` prints. The api-docs URL is the workflow-server's internal/direct address and rejects `ak_` tokens at the gateway with "Missing authentication headers."

```bash
# What `wf api-docs` shows (internal — do NOT paste into production code):
#   https://workflow-server.<internal>/api/execute/weather_assistant/ni3xl724
# What production code should call (gateway, accepts `ak_` Bearer):
#   https://api.dibbla.com/api/wf/execute/weather_assistant/ni3xl724

# Get the urlid from api-docs, then rewrite the host
URL_ID=$(dibbla wf api-docs weather_assistant -o json | jq -r '.url_id')
GATEWAY_URL="https://api.dibbla.com/api/wf/execute/weather_assistant/${URL_ID}"
echo "$GATEWAY_URL"
```

A robust JavaScript caller. Always use `AbortController` with a short timeout — Node's undici defaults to a 5-minute headers timeout, and a stale `<urlid>` (see footguns) hangs silently for the full 5 minutes before throwing `UND_ERR_HEADERS_TIMEOUT`. Log before and after so failures don't look like hangs.

```javascript
// One workflow call, fail-fast and visible in logs.
async function askWeatherAgent(question) {
  const url = `https://api.dibbla.com/api/wf/execute/weather_assistant/${process.env.WEATHER_WF_URL_ID}`;
  const ctrl = new AbortController();
  const timer = setTimeout(() => ctrl.abort(), 60_000); // 60s — workflow calls behave like external HTTP

  console.log("[wf] → weather_assistant", { question });
  const t0 = Date.now();
  try {
    const r = await fetch(url, {
      method: "POST",
      headers: {
        Authorization: `Bearer ${process.env.WORKFLOW_API_KEY}`,
        "Content-Type": "application/json",
      },
      body: JSON.stringify({ question }),
      signal: ctrl.signal,
    });
    console.log("[wf] ← weather_assistant", { status: r.status, ms: Date.now() - t0 });
    if (!r.ok) throw new Error(`weather_assistant returned ${r.status}: ${await r.text()}`);
    const json = await r.json();
    // Always check the agent's error field — see workflows.md §6 on silent-empty agents
    if (json.error) throw new Error(`weather_assistant error: ${json.error}`);
    return json.response;
  } catch (err) {
    if (err.name === "AbortError") throw new Error("weather_assistant timed out after 60s");
    throw err;
  } finally {
    clearTimeout(timer);
  }
}
```

If the gateway call hangs while `dibbla wf execute weather_assistant --data '…'` against the same workflow works, the `<urlid>` has gone stale after too many `wf update` iterations. Recreate the workflow before debugging auth/path/header issues:

```bash
# Snapshot first so you can inspect the old YAML if needed
dibbla wf get weather_assistant -o yaml > /tmp/weather_pre_recreate.yaml
dibbla wf delete weather_assistant --yes
dibbla wf create -f /tmp/weather_pre_recreate.yaml
dibbla wf api-docs weather_assistant      # ← fresh urlid; update WEATHER_WF_URL_ID env in the app
```

### Bind a custom capability provider (advanced — rare)

**This is the advanced path.** For ordinary memory or tool discovery, use the built-in `memory:` / `tool_search:` keys — see the agent example in [workflows.md](workflows.md) §3 and the decision gate in §6 → Capability providers. A capability provider replaces the platform's built-in implementation and requires an org worker (sdk-go ≥ v0.0.20) that registers it — see [sdk-go.md](sdk-go.md) §10 for the worker side.

```bash
# 0. The provider must already be registered by a connected worker.
#    Discover what's available:
dibbla fn providers
# NAME               SEAT         SERVER        VERSION
# org-memory-ranker  memory       org-worker    1.0.0
# org-ranker         tool_search  org-worker    1.0.0

# 1. Author the workflow — bind by seat name on a toolbox agent node.
cat > /tmp/wf.yaml <<'YAML'
name: assistant_custom_memory
nodes:
  - id: api_input
    type: api
    inputs: [question, thread_id]
    outputs: [question, thread_id]
  - id: agent
    type: function
    function: reasoning_agent_with_toolbox
    server: function-server
    inputs:
      model: "claude-sonnet-5-5"
      prompt_message: ~
      system_message: "You are a helpful assistant."
      thread_id: ~                       # wired from the caller — one thread per user/conversation
    capability_providers:
      memory: org-memory-ranker          # NO history_policy line — binding implies "custom"
    outputs: [response]
  - id: api_response
    type: api_response
    linked_to: api_input
    inputs: [response]
edges:
  - api_input.question -> agent.prompt_message
  - api_input.thread_id -> agent.thread_id
  - agent.response -> api_response.response
YAML

# 2. Validate, create, run with the log tail
dibbla wf validate -f /tmp/wf.yaml
dibbla wf create -f /tmp/wf.yaml
dibbla wf execute assistant_custom_memory --data '{"question":"hi","thread_id":"user-123"}' --follow
# The run log shows a capability_provider_call entry when the provider ran.

# Footguns:
# - Never hardcode `thread_id` in the workflow YAML for a multi-caller workflow:
#   a literal thread means every caller shares ONE conversation — each user sees
#   the previous users' history (cross-user leakage). Wire it from the api node
#   as above so each caller supplies its own thread key. Hardcoding is only
#   legitimate for single-tenant/demo workflows; the validator flags the pattern
#   with a SHARED_THREAD_ACROSS_API_CALLERS warning (non-blocking).
# - Setting `history_policy: tiered` (or anything non-custom) next to the binding
#   fails the node at run time: "memory capability provider … is bound but
#   history_policy is … — remove the provider binding, or set history_policy to
#   \"custom\" (or leave it unset)".
# - The validator does not yet check the seat name or that the provider is
#   registered — a typo passes validation and misbehaves at run time. Check
#   `dibbla fn providers` first.
