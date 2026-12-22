# Dibbla CLI — Platform compatibility

What your application must look like to build and run on Dibbla. Use this as the developer-facing mental model for Dockerfile shape, runtime expectations, env vars, and the upload boundary. Cross-links: [reference.md](reference.md) for full CLI flag/syntax detail, [guardrails.md](guardrails.md) for the pre-deploy **security** review (distinct from the compatibility checklist in §12 below).

---

## 0. Two surfaces, two skills

This file is about what an application must look like to build and run on
Dibbla, and it is written for a surface with a shell. The other way into Dibbla
is the **connector** — the MCP endpoint at `https://mcp.dibbla.com/platform`,
which claude.ai, Claude Cowork, Claude Code, Codex CLI and ChatGPT connect to
over OAuth. It has its own skill, `dibbla-platform`, served by the connector and
versioned with the platform capability contract rather than with a CLI release.

What is on that surface: applications and their configuration, the source of a
running app (find, search, read, and patch single files without downloading
anything), deploys — including sending a whole source tree inline in the tool
call, with no filesystem — preflight, deployment history and proposals, logs,
checks, secrets by name, databases, storage buckets, workflows, durable
operations, and a two-step human-approved path for every irreversible change.

What is not, and stays here: reading or writing the caller's filesystem,
executing anything on their machine, and returning credential material to a
terminal.

The Dockerfile and runtime rules in this file are true on **both** surfaces —
they are properties of the platform, not of the CLI. The commands are not.
Do not hand a `dibbla` command to an agent whose only access is the connector's
`platform_*` tools; it has no shell to run it in.

---

## 1. Scope check — is this even a Dibbla project?

Before applying any of this, confirm at least one Dibbla marker exists in the project:

- A `.dibblaignore` at the deploy root.
- A `dibbla-task.yaml` file (handled by `dibbla run`).
- An `AGENTS.md` or `GEMINI.md` containing the `<!-- >>> dibbla skill >>> -->` markers written by `dibbla skills install`.
- A `.claude/skills/dibbla/` directory in the project.

If none of those are present, this is probably not a Dibbla-connected project — surface that to the user and stop applying Dibbla-specific advice. Generic Dockerfile/security feedback is fine; platform-specific guidance below is not.

---

## 2. Mental model

Your repo is bundled into a tar.gz, your `Dockerfile` is built into a container image, and the image is started behind a public URL at `https://<alias>.dibbla.com`. The platform terminates TLS upstream — your app speaks plain HTTP on whatever port you tell it to listen on. That's the whole shape; everything below is detail.

---

## 3. Dockerfile contract

A `Dockerfile` at the deploy root is **required**. The platform does not run buildpacks or auto-detect languages; if there is no `Dockerfile`, the build fails with `Dockerfile not found in the root of the archive`. Bundled templates in `dibbla-agents/dibbla-public-templates` ship working multi-stage examples — copy a pattern when scaffolding rather than inventing one.

- **Multi-stage builds** keep runtime image size and attack surface small. Build in one stage, copy artifacts into a minimal runtime stage (`node:20-alpine`, `python:3.12-slim`, `gcr.io/distroless/*`, `golang:*` → `gcr.io/distroless/static`).
- **Port matching is mandatory.** Whatever port you `EXPOSE` and listen on inside the container must match the value passed to `dibbla deploy --port <N>`. If you skip `--port`, the platform's default (`80`) is used. So a Node app that `EXPOSE`s `3000` must deploy with `--port 3000` — otherwise traffic is routed to a port nothing is bound to and the public URL hangs or 502s.
- **Listen on `0.0.0.0`, not `127.0.0.1`.** The container's loopback is unreachable from the routing layer; binding to localhost makes the app appear dead.
- **Run as non-root, and work as any unprivileged user.** Add `RUN useradd -m app && USER app` (or equivalent in your base image) in the runtime stage. An install may also run every container as a fixed unprivileged user on a read-only filesystem, ignoring the image's `USER` (§4), so do everything that needs root in the Dockerfile: no `sudo`, `su`, `gosu` or `su-exec` at start, no package installs, no `chown` or `chmod`. Files the app reads must be readable by any user.
- **`HEALTHCHECK` is optional but useful.** The platform performs its own post-deploy health check; an in-Dockerfile `HEALTHCHECK` improves debuggability when the platform reports unhealthy.
- **Do not bake secrets in.** `ARG` values and bake-time `ENV` lines land in the image and registry. Use runtime secret injection (§5) instead.

---

## 4. Runtime contract

- **Filesystem is ephemeral.** Anything written to disk is gone on restart, scale-out, or redeploy. Persist via managed Postgres (§7) or external object storage. Do not write user-visible state to local files.
- **Single ingress port.** Only the port matched to `--port` (or `80` by default) is reachable from the public URL. Side-channel ports, sidecar listeners, and direct container-to-container networking are not exposed.
- **Plain HTTP inside the container.** TLS is terminated by the platform's routing layer; do **not** run your own TLS in the container — it'll only see plain HTTP from the proxy.
- **PID 1.** Whatever your `CMD`/`ENTRYPOINT` runs is PID 1 — forward signals correctly, or use a small init shim (`tini`, `dumb-init`) if you spawn children.
- **Write only where you may.** Write the app so it runs on a read-only filesystem. An install may run it that way, and then it can write only to `/tmp`, its volumes, and the paths its `dibbla.yaml` service lists under `writable_paths` (each starts empty and is cleared on restart). Never write into the app's own directory: not uploads, not a SQLite file next to the code, and not a framework cache such as `.next/cache`. An nginx image needs `writable_paths: [/var/cache/nginx, /run]`.
- **No Linux capabilities.** Port 80 still works. Ping, raw sockets, mounts and VPNs do not, and headless Chrome needs `--no-sandbox`.
- **How a violation shows.** The deploy succeeds; the app then exits, with the reason in `dibbla logs <alias>`:

  | In the logs | Cause | Fix |
  |---|---|---|
  | `read-only file system` (`EROFS`) | it writes outside `/tmp`, its volumes and `writable_paths` | add the directory to `writable_paths`, or write under `/tmp` |
  | `permission denied` on a file from the image | the file is readable by root only | make it world-readable in the Dockerfile |
  | `su`, `gosu` or `su-exec` fails | the entrypoint expects to start as root | use an image built to start as a non-root user |
  | `Operation not permitted` when the entrypoint starts the program | the program's binary carries file capabilities (seen with `bun`) | remove them in the Dockerfile (`setcap -r` on the binary), or use an image without them |

---

## 5. Environment variables your app can rely on

User-app environment variables come from three places:

- **Secrets** — entered by the person, never typed by an agent. The agent says it does not handle the value and offers two ways, the terminal first: `dibbla secrets set <name> [-d <alias>]` in their own terminal (paste, one Enter; `--multiline` or `< file` for several lines; the prompt counts characters and shows none), or — only when they choose it — `dibbla secrets request <name> -d <alias>`, which prints a one-time link where they type the value in Dibbla Console (omit `-d` for org-global; both work before the app's first deploy). A plain env var that should have been a secret becomes one with `dibbla env promote <name> -d <alias>` — a new value, the env var removed, the app restarted. Injected as env vars at runtime. A secret is write-only: Dibbla never hands its value out — not to the CLI, not to an API, not to an AI assistant; only the running app gets it. Secret name regex: `^[a-zA-Z][a-zA-Z0-9_]{0,127}$`. To load many at once from a `.env` file without a redeploy, use `dibbla secrets import <file> [-d <alias>]` (validates every key against that regex first; never prints values).
- **`--env KEY=VAL`** on `dibbla deploy` and `dibbla apps update`. An env var is not sensitive: stored as-is, its value may be read and used freely — anything sensitive is a secret. Persist across redeploys — set once, they stick. To seed them in bulk from a file, `--env-file <path>` reads a `.env`-style file as the base layer and `-e` overrides individual keys (file < `-e`). Every env write, `dibbla.yaml` `environment:` included, is checked: a name that is one of the app's secrets is refused (`ENV_SHADOWS_SECRET`), and a name or value that looks like a secret is refused (`ENV_LOOKS_LIKE_SECRET`) unless a person passes `--allow-secret-env` because it is not one — an agent never does.
- **Auto-injected database URL.** `dibbla db create <name>` creates a secret named `DATABASE_URL_<UPPERCASED_UNDERSCORED_NAME>` (e.g. `db create my-db` → `DATABASE_URL_MY_DB`). **There is no plain `DATABASE_URL`** unless you set one explicitly. App code must read the suffixed variable. Depending on the instance the URL points at the Dibbla database proxy or straight at the cluster-internal Postgres — use it as-is, plus one parameter for Node `pg` (§7).

Use these channels — never hardcode secrets in the image, in source files committed to VCS, or in `.env` files in the deploy directory (§8 strips them anyway).

**Running the app on your own machine — values live in Dibbla, names live in the code.** Think of it as a safe and a set of keyholes: the values sit in Dibbla's safe, and `.env.example` in the repository lists the keyholes (one `NAME= # what it is` per line, committed, kept by §8). `dibbla env pull` in a linked folder writes `.env.local`: every variable with its value (inline env, the platform's `DIBBLA_*`), and every secret — including the platform-generated `DATABASE_URL_*` and `STORAGE_*` — by name only, as an empty `NAME=` line. The safe opens only into the running app: Dibbla never hands out a secret's value, so each secret gets a development value of the developer's own, and a secret line that has a value is never overwritten by a later pull, not even with `--replace`. The command adds `.env.local` to `.gitignore` if it is missing, and the VCS filter and the push hook refuse it on top of that, so it can never travel back. For the database, `DATABASE_URL_<NAME>` arrives empty with a hint: a local run sets it in the start command from `dibbla db connect <name> -q` (public proxy, your own login) — that is the app's real data, so say so — or points it at a local Postgres for isolation. A bucket's `STORAGE_<NAME>_*` keys cannot be fetched with the CLI; a local run uses a local S3-compatible store or does without. Details: reference.md → env pull → "Database from your machine". A new secret is entered by the person (their own `dibbla secrets set NAME -d <alias>`, a `dibbla secrets request` link they chose, or the console — never pasted through an AI assistant) → the name in `.env.example` → `dibbla env pull`, never a hand-written `.env.local` as the only place.

---

## 6. Build-time vs runtime env vars (Vite, Next.js, CRA)

This trips up almost every frontend project on first deploy, so understand the distinction before scaffolding.

**The platform's `--env` and secret-injection channels are runtime only.** They set process env vars when the container starts — long after the bundler has finished compiling your JS. Frontend bundlers like **Vite (`VITE_*`)**, **Next.js (`NEXT_PUBLIC_*`)**, and **Create React App (`REACT_APP_*`)** all bake env vars into the JS bundle at **build time**. By the time `--env` arrives, the bundle is frozen — the value will not be there.

**The CLI does not currently expose `--build-arg`.** That means anything that needs to be present during `docker build` has to come from one of these patterns:

1. **Public values → commit them.** Vite/Next/CRA's `*_PUBLIC_*` / `VITE_*` / `REACT_APP_*` prefixes are explicit signals from the framework: *"this value will be visible in browser devtools after the build."* If the value is genuinely public (Supabase anon key, public API URL, feature flags, Sentry DSN), inline it in source or commit a `.env.production` to the repo. **No secret is leaking — it would be in the bundle either way.** Just be sure you're not committing a secret by mistake; the `*_PUBLIC_*` naming convention helps.
2. **Truly secret build-time inputs → don't put them in the bundle.** If a value would be a problem to expose to a logged-in user with devtools open, it doesn't belong in a Vite/Next/CRA build. Move the call server-side: route the request through your backend (read the secret from a Dibbla secret at runtime there) and have the frontend call your backend instead of the third-party API directly.
3. **Per-environment build-time toggles → use a runtime config endpoint.** If you need different values per deploy (staging vs prod) but they aren't *secret*, ship a small `/config.json` endpoint from your backend that returns `{ apiUrl, sentryDsn, ... }` populated from runtime env vars, and have the frontend fetch it on startup. The bundle stays the same across environments; the values come from `--env` at runtime.

What does **not** work:
- Putting `VITE_FOO=...` in `dibbla deploy --env` and expecting the frontend to see it. The bundle was built before that env var existed.
- Relying on a `.env.local` on your laptop as the *source* of a value. It never reaches Dibbla: the CLI strips `.env.production` and `.env.prod`, the server denylist strips `.env` and `.env.*` (§8), and the push hook refuses them. `.env.local` is the file `dibbla env pull` writes for local runs — variables with values, secrets by name with your development values; the value itself must be entered in Dibbla (`dibbla secrets request`, or `dibbla secrets set`).
- `ARG` directives in the Dockerfile expecting values from `--env` flags. `--env` becomes runtime env, not Docker build args.

Pattern (1) — inlining public values — is the right answer for the Lovable / Supabase / Firebase-frontend genre. Pattern (3) — runtime config endpoint — is the right answer when values genuinely differ across deploys but are still public.

---

## 7. Managed Postgres — TLS for the injected URL

The injected `DATABASE_URL_<NAME>` is one of two shapes, depending on the instance — **dibbla.com uses the second**:

- **The Dibbla database proxy** (`db.<base-domain>` or a `dbproxy` Service) with a managed per-database proxy secret. Publicly valid certificate, or plain in-cluster.
- **The Postgres cluster directly**, `…-db-rw.<namespace>.svc.cluster.local:5432?sslmode=require`. The certificate comes from the **cluster's own private CA**: encrypted, but there is no public chain to verify.

Rules that hold on both:

- **Use the injected URL; don't hardcode its shape.**
- **Node `pg` needs one parameter.** node-postgres 8.x reads `sslmode=require` as verify-full and crashes on the cluster-internal URL (`self-signed certificate in certificate chain`). Add `uselibpqcompat=true` when the host ends in `.svc.cluster.local` — the helper in `reference.md` → "TLS for application database clients". Same for `@prisma/adapter-pg` and ORMs on `pg`. Go, Python, postgres.js and the Prisma CLI work as-is.
- **Do not disable verification wholesale.** No `ssl: { rejectUnauthorized: false }`, no `sslmode=no-verify`, no `ssl` option next to the URL — they also switch it off for the public proxy hostname.
- **Never `sslmode=disable`.** That drops encryption.

Any driver works without PostgreSQL 17 "direct TLS". The value never leaves Dibbla (it is a secret, and secrets are write-only): from your own machine, connect with `dibbla db connect <name> -q` (always the proxy) (see §5).

---

## 8. Upload boundary — what gets shipped, what gets stripped

**The rule that survives the details:** the build context is your source tree **minus a set of regenerable directories**. Treat dependency and build-output directories as **absent** at `docker build` time, and produce them in a build step.

**Three** filtering layers sit between your working tree and the build. They are separate mechanisms with separate purposes, and only the third one changes what your Dockerfile can see:

1. **CLI-side exclusion list** strips, before the archive leaves your laptop. Matched on the *basename* at any depth, so `web/node_modules/` goes too:
   - VCS and dependency dirs: `.git`, `node_modules`
   - SSH keys: `id_rsa`, `id_ed25519`, `id_ecdsa`, `id_dsa` (exact names, not globs)
   - Service-account JSON: `credentials.json`, `service-account.json`
   - Production env files: `.env.production`, `.env.prod`
   - By extension: `.pem`, `.key`, `.exe`, `.dll`, `.so`, `.dylib`, `.bat`, `.cmd`, `.com`, `.msi`, `.scr`, `.pif`
2. **Server-side VCS denylist** additionally strips `.env`, `.env.*`, `node_modules/`, `dist/`, `.venv/`, `.git/`, `*.pem`, `*.key` from the managed VCS history and surfaces each match as a **warning** in `DeployResponse.vcs_filtered`. **Except `.env.example` and `.env.sample`** (exact names): they hold the *names* of the variables the app needs, never values, and travel with the code so a `dibbla clone` knows what to `dibbla env pull`. The pre-receive hook on `git push` enforces the same list — a pushed `.env.local` is refused with a message that says secrets belong in `dibbla secrets` and the file in `.gitignore`. This layer decides what gets committed to Dibbla's managed version control; it does not touch the build context.
3. **Build-context strip (server-side).** During archive extraction, `deploy-api` drops these directories entirely — they never reach `docker build`, and **nothing is reported when it happens**: `node_modules/`, `.git/`, `__pycache__/`, `.venv/`, `vendor/`, `.next/`, `dist/`, `.cache/`.

   They are treated as regenerable and are excluded to fit the per-deploy file-count cap (1000 files by default), which a `vendor/` or `node_modules/` tree blows through on its own. **Do not write a Dockerfile that depends on any of these being present** — `COPY vendor/`, `COPY dist/`, `COPY .next/` all fail the build even though the directory is right there in your working tree. The deploy exits with `BUILD_FAILED` on the `copy-source` step, and the message ends `"/vendor": not found` (the full text is buildkit's `failed to compute cache key: failed to calculate checksum of ref …: "/vendor": not found`). Regenerate them inside the build instead: `go mod download`, `npm ci && npm run build`, `pip install -r requirements.txt`.

   **In practice `vendor/` and `dist/` are the ones that bite.** The CLI already drops `.git` and `node_modules` before upload (layer 1), so those never arrive either way and nobody is surprised by them. The other six are stripped **server-side only** — a vendored Go service, or a project that builds `dist/` locally and expects to `COPY dist/`, loses those files with no warning and no message.

   A multi-stage `COPY --from=<stage>` is **not** affected: it copies from an earlier build stage, not from the upload archive, and is the pattern this guidance steers you towards.

   Source of truth: `app-hosting-service/deploy-api/internal/extractor/extractor.go`, `skippedDirs` (list as of 2026-08-23; a test pins it, so it cannot change silently).

The CLI enforces a **50 MB archive cap** before upload. The server also refuses a project over 200 MB unpacked or 1000 files and folders, with `ARCHIVE_TOO_LARGE`. Server-side per-file and per-commit size caps are hard rejections — exceeding them fails the deploy with `VCS_FILTERED`. Each message names what is too large, by how much and what to change. The same project gives the same answer every time, so change it before deploying again: leave out what the app does not need, such as build output, or move large files to a storage bucket. **`.dibblaignore` does not make the upload smaller.** It only helps with `VCS_FILTERED`.

Use `.dibblaignore` (gitignore syntax, at the deploy root) to silence layer-2 warnings on intentionally-excluded paths and to keep generated/large artifacts out of Dibbla's managed VCS history. Full syntax in `reference.md` (~line 178). Note: **`.dibblaignore` is a VCS filter only** — adding a path to it does not remove that path from the Docker build context, and leaving a path out of it does not guarantee the path reaches the build context either (layer 3 decides that, and `.dibblaignore` has no influence over it). If you need to keep something out of the image, use a `.dockerignore` as well.

---

## 8.5. Multi-service deployments (`dibbla.yaml`)

When the deploy archive contains a `dibbla.yaml` at the root, the platform applies a **multi-service** path: one deploy bundle ships multiple containers (e.g. `web + worker + redis`) under a single alias, applied atomically with rollback-on-failure. The single-Dockerfile path stays byte-stable for archives without a manifest.

The full schema lives in [manifest.md](manifest.md). This section covers what the *runtime* looks like under multi-service — the env-var contract, the cluster networking shape, and the anti-patterns that the legacy single-Dockerfile habits encourage.

### Runtime contract

Every service container in a multi-service deploy receives a fixed env-var set:

| Variable | Set on every service | Value |
|---|---|---|
| `DIBBLA_DEPLOYMENT_ID` | yes | Stable id across versions of this alias (`dep_<random>`) |
| `DIBBLA_ALIAS` | yes | Deployment alias (`myapp`) |
| `DIBBLA_ENV` | yes | Active env name (`prod`, `staging`, `dev`) |
| `DIBBLA_SERVICE_NAME` | yes | This container's own service name |
| `DIBBLA_SVC_<NAME>_HOST` | one per service in the deploy | Cluster DNS hostname |
| `DIBBLA_SVC_<NAME>_PORT` | one per service that declares `port:` | Container port |
| `DIBBLA_SVC_<NAME>_URL` | one per service that declares `port:` | `http://<host>:<port>` |

`<NAME>` is the service name uppercased with `-` → `_`. Use `${DIBBLA_SVC_*}` substitutions in the `environment:` block of your manifest — the platform substitutes them at render time, before the container starts.

### Cluster networking & exposure

- **Default open within deploy — until `expose_to:` is used anywhere.** When NO service declares `expose_to:`, the deploy is fully permissive: every service can reach every other service over the cluster network. As soon as ANY service declares `expose_to:`, a default-deny NetworkPolicy covers every pod in the deploy (`app: <alias>`) and reachability is gated by explicit allow rules from that point on.
- **There is no per-service "stays open" carve-out** once the switch is flipped. A service without `expose_to:` in a deploy where some other service uses it becomes silently unreachable from siblings. To keep a service callable, either drop `expose_to:` everywhere or declare it on every service that needs to receive traffic.
- **Public traffic is auto-allowed at the ingress edge.** Each `public: true` service gets an automatic allow rule for traffic from the ingress-controller namespace, so `https://<alias>.dibbla.com` keeps serving through the default-deny without any extra declaration. **Internal pod-to-pod calls to a public service are NOT auto-allowed** — if `worker` calls `http://web:3000` over cluster DNS, `web` must also declare `expose_to: [worker]`. NetworkPolicy enforcement requires a CNI that honors it (the platform's clusters do).
- **Internal-only services get no Service object.** A service without `port:` runs as a Deployment but has no K8s Service, so peers can't reach it. `DIBBLA_SVC_<NAME>_HOST` is still set so dependents can name it; `_PORT` and `_URL` are absent.

### Public URL shape

- **One public service:** `https://<alias>.dibbla.com` routes to that service. Backwards-compatible with the legacy single-Dockerfile path.
- **Multiple public services (F14):** the lex-first ("primary") public service serves at `https://<alias>.dibbla.com`; subsequent public services serve at `https://<alias>-<service>.dibbla.com` (one DNS label deep, covered by the existing `*.dibbla.com` wildcard cert). Use `domain:` to claim a custom hostname instead. Per-service auth (`auth.require_login` / `auth.access_policy` / `auth.google_scopes`) is supported and env-aware so a service can be open in dev and locked down in prod with one manifest.
- **Custom domain (`domain:`):** the platform's ingress uses your hostname directly, and the alias URL **stops serving the app** — one Ingress per public service, and the custom domain wins. Do not plan on having both. DNS (CNAME to the platform's ingress hostname) is the user's responsibility; cert provisioning is automatic via Let's Encrypt.

### Init containers and healthchecks

- **Init containers run sequentially before the main container.** v1 supports `image:` only (pulled images, no `build:`). Each init must exit cleanly — an init that runs forever blocks the rollout and times out.
- **Healthchecks map to K8s probes 1:1.** Three probe slots (`liveness`, `readiness`, `startup`); each probe is exactly one of `http_get` / `tcp_socket` / `exec`.
- **Skip the field entirely** to use the platform-default health check (the same one the legacy single-Dockerfile path uses).

### What does *not* work in a multi-service deploy

| Habit | What happens |
|---|---|
| `dibbla deploy --cpu 500m --memory 512Mi --port 3000` | CPU/memory flags set request and limit, including with a manifest; `--cpu-request/--cpu-limit/--memory-request/--memory-limit` set them separately. Select `--service` for multiple services. Set the port in the manifest. |
| `dibbla apps update --replicas N` | Returns `PATCH_AMBIGUOUS` (which service?). Edit `dibbla.yaml` and redeploy with `--update` instead. |
| `dibbla apps update --port N` | Same — port is per-service. Edit the manifest. |
| Hard-coding cluster DNS (`http://myapp-redis:6379`) in app source | Brittle across alias renames + breaks if the service name changes. Use `${DIBBLA_SVC_REDIS_URL}` instead. |
| Putting build-time secrets in `--env` | `--env` is runtime-only. Build-time secrets need `build.secrets:` in the manifest + BuildKit `--mount=type=secret`. |
| Expecting `<service>.<alias>.dibbla.com` (subdomain-of-subdomain) for multi-public | Two-label depth requires per-deploy wildcard certs; v1 uses the hyphenated `<alias>-<service>.dibbla.com` scheme that fits the existing `*.dibbla.com` wildcard. |
| `dibbla.yaml` AND `dibbla.yml` both present | `MANIFEST_AMBIGUOUS` — the deploy fails before the upload completes. |

### Resource sums and quotas

The deploy-api runs a quota check on the resolved set BEFORE building anything. Default org quotas: 8 services, 10 replicas/service, 20 replicas total, 8 CPU total, 16Gi memory total, 10Gi PVC/service, 50Gi PVC total. Quota errors surface as `QUOTA_EXCEEDED` with a `path:` like `services.worker.replicas`. See [manifest.md § 18](manifest.md) for the full table.

### Cross-references

- [manifest.md](manifest.md) — schema, env-aware fields, profiles, init, healthcheck, cron, build secrets, custom domains, **stateful services + TCP routes (§ 10.5)**.
- [examples.md](examples.md) — runnable transcripts for each pattern.
- [guardrails.md](guardrails.md) Check 7 — pre-deploy multi-service safety.

---

## 8.6. Stateful services + TCP routes — runtime model

`stateful: true` and per-service `routes:` are the F19 features that let users deploy databases (MongoDB, Redis), brokers (RabbitMQ, NATS), and other wire-protocol services and connect to them from outside the cluster over real TLS. The schema lives in [manifest.md § 10.5](manifest.md); this section covers the runtime — what K8s objects get created, how clients reach them, and the limits operators need to know.

### Workload shape

A service with `stateful: true` renders as:

- An `appsv1.StatefulSet` (instead of the default `Deployment`) with pod-template fields identical to what the Deployment path would produce — same env, image, probes, init containers — so behavior parity is maintained.
- A **headless** `Service` (`ClusterIP: None`) named `<alias>-<svc>-headless`. It has the same selector and ports as the regular Service but no virtual IP; that's what gives each pod stable DNS at `<sts>-<ordinal>.<headless>` (e.g. `myapp-db-0.myapp-db-headless...`).
- The regular `<alias>-<svc>` ClusterIP Service alongside the headless one, for clients that don't care which replica they hit.
- One `volumeClaimTemplate` per declared volume. K8s materializes a per-pod PVC named `<vct-name>-<sts>-<ordinal>` (e.g. `vol-0-myapp-db-0`) on first replica boot.

`replicas > 1` produces N independent pods each with its own PVC. The platform does **not** bootstrap clustering; there is no managed Mongo replica set, no Redis sentinel, no RabbitMQ join. Operators wiring this manually use init containers + headless DNS to discover peers.

### TCP route shape

Each `type: tcp` route renders as a Traefik `IngressRouteTCP` CRD on `traefik.io/v1alpha1`. Traffic flow:

```
client → <hostname>:443 → Traefik LB (TCP entrypoint) → IngressRouteTCP (HostSNI match)
       → ClusterIP Service → StatefulSet pod
```

The TLS choice is per-route:

- `tls: edge` → Traefik terminates TLS using `TraefikTLSCertSecret` (default: `wildcard-tls`). The platform's wildcard cert covers any single-label hostname under the base domain.
- `tls: passthrough` → Traefik does SNI-route-and-forward; the backend pod presents its own cert. Use when the user wants end-to-end TLS or mTLS.

Because routing is **SNI-based on a single shared port (`:443`)**, multiple databases can share that port — the Client Hello SNI value disambiguates. This is exactly why the v1 design only supports TLS-on-connect protocols (Mongo, Redis-TLS, AMQPS, NATS-TLS, Kafka-TLS): protocols that put a TLS Client Hello as the first bytes on the wire are routable; STARTTLS-style protocols (Postgres, MySQL) are not, because their first bytes aren't a TLS handshake. Postgres support requires a Postgres-aware proxy (à la Neon's pgproxy) and is deferred.

### The `:443` port is non-negotiable

Clients connect to the route hostname on **port 443**, not the database's native port. This is the cost of SNI multiplexing — every TCP route on the cluster shares one external port. The container still listens on its native port internally (e.g. Mongo on 27017), but external connection strings target 443. Use the hostname printed by the CLI in place of each placeholder.

- `mongodb://<mongo-hostname>:443/?tls=true`
- `redis-cli --tls -h "<cache-hostname>" -p 443`

Some legacy clients hardcode the protocol's default port. Newer ones (modern MongoDB drivers, redis-cli with `-p`, RabbitMQ ≥ 3.x) accept any port.

### Cloudflare Tunnel cannot carry TCP

Cloudflare Tunnel is HTTP/HTTPS only — it has no concept of L4/TCP forwarding. So when the cluster's `RoutingStrategy` is `cloudflare-tunnel` or `cloudflare-tunnel-ingress`, TCP routes **bypass the tunnel** and use a direct A record:

- HTTP/HTTPS routes still get tunnel ingress rules + CNAME-to-tunnel DNS (legacy behavior, unchanged).
- TCP routes get an A record pointing straight at `INGRESS_HOST_TARGET` (the cluster's TCP-capable LB IP). No Cloudflare in the path.

Operators on tunnel strategies need to ensure `INGRESS_HOST_TARGET` is set to a reachable LB IP. If they want Cloudflare protection for TCP, they need a Cloudflare Spectrum app (paid) — the platform does not stand that up automatically.

### Cluster requirements

- **Traefik as ingress controller.** The TCP route renderer emits `IngressRouteTCP` CRDs (Traefik-specific). Clusters with nginx-ingress or other controllers will see the CRDs go un-applied (the dynamic-client apply is skipped silently). Traefik is the production cluster's choice; alternative-controller support is a follow-up.
- **Default Traefik `TLSStore`** (`traefik.io/v1alpha1` kind `TLSStore`, name `default`, in any namespace Traefik watches) with a `defaultCertificate.secretName` pointing at a wildcard cert that covers `<base-domain>` and one-label subdomains. With this in place, the renderer emits `IngressRouteTCP` resources whose `tls:` block has **no `secretName`** — Traefik falls back to the default cert automatically. This is the recommended configuration because Traefik IngressRouteTCP `tls.secretName` requires the secret in the **same namespace** as the resource, and there's no cross-namespace reference; without a default TLSStore the platform would have to copy a wildcard cert into every tenant namespace on every deploy. If your cluster has no default TLSStore and you instead provision a per-tenant-namespace cert with a known name, set `TRAEFIK_TLS_CERT_SECRET=<name>` and the renderer will reference it explicitly.
- **`TraefikTCPEntrypoint`** (default `websecure`) is the Traefik entrypoint that terminates TCP+TLS. Reusing the standard 443 entrypoint is the v1 default — SNI disambiguates HTTPS vs database traffic on the same port.

If a TCP route is published but Traefik logs `Error configuring TLS error="secret <ns>/<name> does not exist"` repeatedly, the deploy succeeded at the K8s layer but the cert lookup is failing — almost always because the cluster has no default TLSStore AND `TRAEFIK_TLS_CERT_SECRET` was set to a name that doesn't exist in the tenant namespace. The fix is one of: provision a default TLSStore (preferred), unset `TRAEFIK_TLS_CERT_SECRET` so Traefik uses the default, or seed the named secret in every tenant namespace.

### Update semantics — what `--update` can and cannot change

K8s treats most of `StatefulSet.spec` as immutable after create. Allowed: `replicas`, `template` (image, env, resources, probes), `updateStrategy`, `revisionHistoryLimit`, `minReadySeconds`, `persistentVolumeClaimRetentionPolicy`. Forbidden: `volumeClaimTemplates`, `selector`, `serviceName`, `podManagementPolicy`.

Two implications:

1. The platform deliberately renders **stable labels** on `volumeClaimTemplates.metadata` — only the workload-identity set (`app`, `app-name`, `managed-by`, `service`, `role`, `organization-id`). Per-deploy stamps like `deployment-id` are NOT included on VCTs because they would roll on every redeploy and trigger an immutability rejection on something the user didn't actually change. Renderer code: `volumeClaimTemplateLabels()` in `internal/deployer/render/labels.go`.

2. When a deploy DOES touch an immutable field (volume size change, service rename), `applyStatefulSet` wraps the K8s 422 with a clear human-friendly message that points the user at `kubectl delete statefulset <name> --cascade=orphan` followed by a redeploy. The orphan cascade keeps the PVCs intact; the next deploy creates a fresh StatefulSet that adopts them by volumeClaimTemplate-name match.

### Delete semantics

`dibbla apps delete <alias>` removes everything the deploy created — including PVCs and IngressRouteTCP CRDs. There is no "preserve volumes" path in v1. The orchestration:

1. List IngressRouteTCP CRDs by `<base-domain>/app-name=<alias>` label, extract the SNI hostname from each spec, call `RemoveTCPRoute` (which deletes the DNS record), then delete the CRD.
2. Call the legacy `RemoveRoute` (HTTP route DNS cleanup).
3. Label-based delete of K8s objects: Ingresses, Services (both regular and headless), Deployments, StatefulSets, ConfigMaps, **PVCs**.
4. Remove local project files, the app's secrets, its git repository and its images in the registry.

The PVC delete step is the destructive part. Tell users to back up first if the data matters.

What `apps delete` does **not** remove: managed databases and buckets. They belong to the organization, not the app — a database created with `db create --deployment <alias>` survives the app's deletion and is reported in the command's output (`Database 'x' belongs to your organization and still exists — delete with dibbla db delete <name>`). Remove them with `dibbla db delete` / `dibbla storage delete`, or by deleting the organization, which removes everything it owns.

---

## 8.7. Application checks — the runtime model

The authoring format is in [manifest.md § 22](manifest.md); this is what the
platform does with it. The distinction that matters: a healthcheck is a kubelet
probe about the *container*, application checks are platform-run assertions about
the *app as a user reaches it*. Container truth is not application truth.

### Promotion — checks are pinned to a revision

`dibbla-checks.yaml` (≤ 256 KiB) ships with the app source. A **successful**
deploy promotes it into an immutable, content-addressed **check source
snapshot**; files it references — a `semantic` check's rubric, for example —
are promoted with it (≤ 32 files, ≤ 1 MiB total). The checks that run are
exactly the ones that shipped with that revision. A failed deploy never replaces
the snapshot already in flight, and editing the file in the repo changes nothing
until the next successful deploy. Snapshots are garbage-collected after 90 days.

### Two switches, both off by default

1. **Org capability.** Feature-gated per organization, off by default and
   especially on customer-specific instances. When it is off, every checks call
   is a `404` with `APPLICATION_CHECKS_DISABLED` (CLI exit 4) — and a disabled
   org spends **zero** tokens: nothing is scheduled, nothing is judged.
2. **Per-app enablement.** `dibbla apps checks enable <alias>` (owner/admin)
   turns the app's checks runtime on. Definitions existing is *not* activation —
   a file in the repo never silently starts running work. `disable` turns it off
   and keeps definitions and history readable. Note that enabling does not by
   itself produce a result: nothing runs on a cadence today, so `dibbla apps
   checks run` is what executes a check.

If a user reports "I added the file and nothing happens", the answer is almost
always one of these two switches, in that order.

### A deploy is never failed by its checks promotion

Checks are promoted onto the new revision **after** Kubernetes confirms the
rollout, so by then the app is already serving traffic. When that promotion
cannot complete — most often because this environment gates Application Checks
off on purpose and the store answers `503 APPLICATION_CHECKS_UNAVAILABLE` — the
deploy still reports **success with exit code 0**, and carries a
`checks_notice` explaining what was not updated (a `checks ·` line in the CLI,
`checks_notice` in `--json`). The checks state itself is fenced, so no stale
definitions stay attached to the new revision.

Read that notice as information, not as a failed deploy: **do not re-run, and
do not reach for `deploy --force`.** A genuine deploy failure still exits
non-zero and says so.

Before SLC-0129 this was a terminal `✗ APPLICATION_CHECKS_UNAVAILABLE` with
exit 1 on a deploy that had in fact succeeded — measured in production on three
consecutive live deploys. If you are reading CLI output from an older binary,
that red is what this describes.

### Scheduling

`schedule: nightly` is a product abstraction, not a cron string. The control
plane expands it to a concrete time with a stable per-app jitter — visible in
the API, console and CLI — so ten thousand apps do not all fire at 02:00. There
is no raw cron to get wrong, and `nightly` is the only value the schema accepts
today.

`dibbla apps checks run <alias>` runs the same execution path on demand,
recording the triggering identity instead of no actor.

### Isolation

Runs execute in a platform-owned runner, not in the app's pod and not from the
repo: no `evaluate`, no repository scripts, no package installs, no filesystem.
Requests are read-only (`GET`/`HEAD`/`OPTIONS`) against logical routes of the
deployment, so a definition cannot address an arbitrary host, and redirects are
re-validated at every hop against the app's authorised host set. A browser
journey that can mutate must name an `identity_grant` and mutates as that
isolated fixture, never as a real user.

### Results, thresholds and notifications

Every execution is immutable and typed: an outcome plus a stable machine code
and a bounded, redacted summary — never raw response bodies or logs. The runner's
codes are `ASSERTION_FAILED` (the app answered, the assertion did not hold),
`ROUTE_UNRESOLVED` (the logical route did not resolve for this deployment —
usually a `route:` that does not exist in the manifest), `STEP_METHOD_UNSUPPORTED`,
`CHECK_NOT_IN_BUNDLE` (the definition is not in the promoted snapshot — deploy
first) and `PROBE_EXECUTOR_FAILED` (the runner itself failed; that is an `error`,
not a failing app). Outcomes map to the CLI's product exit codes: `0` pass,
`8` fail, `9` error, `10` indeterminate, `12` canceled, `13` skipped_concurrent.

`failure_threshold` (default 2) means a check notifies only after that many
consecutive failing runs; `cooldown` (default 30m) keeps it quiet afterwards
even if it keeps failing. `run_deadline` (default 2m) bounds the whole run — a
hung check records `error` rather than hanging, and schedule lateness, the
whole-run deadline and a step timeout are three separate codes, never one
ambiguous "timeout".

Four notification events reach the notification surfaces:
`application.check.failed`, `application.check.error`,
`application.check.indeterminate` and `application.check.recovered`. `recovered`
is the one people forget to subscribe to — without it a fixed app is silent.

### Emergency disable

Turning the capability off atomically stops new occurrences, revokes active run
grants and lease epochs, and fences later result writes; queued work is
canceled (executions are marked `canceled` with `ORG_DISABLED` or
`RUNTIME_DISABLED`), running isolated jobs terminate and record `error`, and
definitions and history stay readable. Re-enabling creates no catch-up storm — there is no
backlog to drain.

---

## 8.8. Maintenance and Support (AI)

Gardener checks an app for security issues and failing checks. Depending on
the app's Small fixes setting, it can apply tested dependency patches itself.
It asks before doing anything that costs money or changes how the app works.

For app health, use `dibbla apps maintenance ask "How are my apps?"` or
select a single app with `--app myapp`. Gardener looks up the apps the person
and Gardener can access and suggests next steps; it changes nothing. Ask
follow-ups with `--conversation <id>` from the answer. Report missing
evidence explicitly.

For availability and pricing, start with `dibbla apps maintenance status <alias> --json`. A successful read
can say `off` even before the first app has been turned on.

- Read `gardener.status` for this app. For `ending`, renewal is off and the
  app stays covered through the Stockholm date of `active_until`.
- For `offer: available`, quote `price_line` as returned, including VAT, per
  app per month. AI inference is included. For `included` there is no extra
  charge. Never estimate a missing price or use another app's currency.
- For an off or ending app, give the person the returned `confirm_url` if
  available. Opening it does nothing by itself. An owner or admin confirms
  in Dibbla. A CLI command, including `enable --yes`, cannot confirm.
  Stop on `CONFIRMATION_REQUIRED`.
- With no `gardener` object, report the settings the server returned.
  Older installations may require organization-wide activation first.
  `MAINTENANCE_AGENT_NOT_FOUND` (exit 4) concerns maintenance availability.
  Follow the server's explanation. Never invent a link or price for a
  missing app, denied request or failed read.

See [reference.md](reference.md) for maintenance and proposal commands.

### Run contract

`dibbla apps maintenance run <alias>` starts one execution. Reuse
`--idempotency-key` to replay the same intent; a second call with the same key
returns and follows the original execution (`replayed: true`) instead of
starting another run and spending again.

`--follow --json` is NDJSON ending in exactly one `type: "summary"` object with
`outcome` and `exit_code`. Sync `--json` is one document with the same fields
next to `execution`.

Product exits: `0` for `found_nothing` / `proposed` / `budget_exhausted` /
`skipped` / `cancelled`; `11` for `finding_recorded`; `1` for `run_error` /
`assessment_blocked` / `unknown_outcome`. Transport keeps `3/4/5/6/7/1`.

The execution read model is the observation receipt: `summary`, `fingerprint`,
`evidence_refs`, `proposal_id`, `deduplicated`, `used_tokens`. A known
fingerprint can revalidate without pretending the night was empty.

`--mode check-triage` requires `--check-run`; `nightly` (the default) rejects
that flag. Unknown modes are exit 5 with zero requests.

### Proposals and four-eyes

A proposal is a server-owned change in the app's deploy queue. Show renders the
API `decision` object (`can_decide`, `reason`, `message`); the CLI never
computes eligibility. Approve/deny/retry POST to the decision endpoint. The
maintenance author cannot approve its own proposal. At most one proposal per
app per day: a second finding is recorded, it does not open a second change.

`--diff --json` emits one `type: "proposal_review"` document whose `proposal`
and `diff` fields are the unmodified API documents.

### What it never does

- Deploy on its own.
- Carry a user API token. The run uses a short-lived workload identity bound
  to this app, execution and lease.
- Publish raw logs, credential diffs or customer data in a result document.
- Spend past the shared budget as a policy.

---

## 9. Public URL & access control

- Default public URL: `https://<alias>.dibbla.com`.
- Choose who can open the app with `--app-users` on `dibbla deploy` or `dibbla apps update` (or `auth.app_users` in `dibbla.yaml`). Every app is **Internal** (the organization's own tool: always sign-in, members only; Business plan) — `everyone_in_the_organization` or `teams_and_people` — or **External** (a service for the organization's customers; every plan) — `anyone` (no sign-in), `anyone_who_signs_in` (whoever signs in on the app's sign-in page gets in, as a Customer user) or `invited_people_only` (people invited one by one by email). `--app-type internal|external` sets the type alone. The older `--require-login` plus `--access-policy invite_only|all_members` still work, but not together with `--app-users`.
- **Inviting people to an `invite_only` app** happens in the console (app card → ⋮ → **Access & users**), not the CLI. Two buttons: **Add member** picks an existing org member; **Invite by email** admits *anyone* by address — a client, a contractor, a tester — to **this app only**. An e-mail invite never makes the person an org member: if the address already has a Dibbla account, access is live at once; if not, it is granted the first time they sign in. Do **not** invite app end users to the *organisation* (portal → Members) just to let them into an app: org membership grants console access, not app access, and a viewer-role member who only needed one app is the wrong outcome.
- Request additional Google OAuth scopes (Drive, Calendar, etc.) via `--google-scopes`.
- TLS certificates and routing are managed by the platform — no app-side configuration needed.

---

## 10. Authentication contract — reading the user inside your app

When you deploy with `--require-login`, the platform proxy handles the OAuth flow upstream and only forwards the request to your container after the user is authenticated and authorised by the configured access policy. Your app never sees unauthenticated traffic and never has to validate a JWT itself — by the time a request reaches you, identity has been verified and access policy has been enforced. **You just read headers.**

### The injected headers

The proxy strips any inbound `X-User-*` / `X-Session-Id` headers from the client and replaces them with proxy-set values. Trust them as they arrive — they cannot be spoofed:

| Header | Meaning |
|---|---|
| `X-User-ID` | Stable unique user identifier — use this as the primary key in your DB |
| `X-User-Email` | User's email address |
| `X-User-Name` | Display name |
| `X-User-Org` | Organisation ID the user is acting as |
| `X-User-Org-Role` | Role within that org: `owner`, `admin`, `developer`, `viewer` (or `workload` for a pod identity). There is no `member` role. |
| `X-User-Org-Slug` | Organisation slug (URL-safe) |
| `X-User-GlobalAdmin` | `true` if the user is a Dibbla global admin (otherwise absent) |
| `X-Session-Id` | JWT `jti` for browser sessions; empty for API-token requests |

Minimal example (Node/Express):

```js
app.use((req, res, next) => {
  req.user = req.header('x-user-id') ? {
    id:    req.header('x-user-id'),
    email: req.header('x-user-email'),
    name:  req.header('x-user-name'),
    org:   req.header('x-user-org'),
    role:  req.header('x-user-org-role'),
  } : null;
  next();
});
```

Same pattern in any language — read the headers, hydrate a session/user object. **Never** verify, decode, or trust a JWT from the client for identity: the headers are the identity, and the `auth_token` cookie is only for calling Dibbla as the user (below).

### Access policy is proxy-enforced, not app-enforced

`--access-policy invite_only` / `all_members` / `email_domain` is enforced at the proxy. Unauthorised users see a platform-rendered 403 denial page and your container is never reached. Inside your app:

- If the request reached your app, the user is authorised — don't re-check org membership / invite status.
- Do still enforce **per-resource** authorisation in your app (e.g. "this user can view their own todos but not someone else's") using `X-User-ID` / `X-User-Org`.

### Google OAuth scopes (`--google-scopes`)

When the user lacks the requested scopes (e.g. `https://www.googleapis.com/auth/drive.readonly`), the proxy intercepts the request and redirects to a re-consent flow. By the time a request reaches your app with `--google-scopes` set, the user has already granted those scopes.

To **call Google APIs as the user from your backend**, do not try to manage tokens yourself. Call the platform-mediated endpoint pattern:

```
GET /_platform/google/<resource>
```

The proxy forwards these to the platform's Google broker, which retrieves a fresh access token from auth-service and proxies the call. This means **you never see, store, or refresh a Google access token** — refresh is handled transparently. Each call gets a fresh token.

### Calling Dibbla as the signed-in user

Every request from a signed-in user carries an `auth_token` cookie to your server. It is the user's **app session**: made for your app alone, it lasts at most 24 hours and ends when the user signs out of Dibbla. Use it only to call Dibbla as that user, forwarding it as it is (`Authorization: Bearer <auth_token>`):

- the AI gateway (`https://ai.dibbla.com`, with `X-Dibbla-App`), so the call is the user's and is attributed to your app;
- running a workflow: `POST https://api.dibbla.com/api/wf/execute/<name>/<urlid>`;
- calling a connector's function.

Anything else refuses it — another app, the Dibbla console and the platform API. Never decode it for identity (that is what the `X-User-*` headers are for), and never log, store or send it anywhere else.

### Logout

If you need to log the user out, redirect them to `/__auth/logout`. The proxy ends the user's session in your app and redirects back to `/`. The user stays signed in to Dibbla, and opening the app again signs them in without asking. Signing out of Dibbla ends the user's session in every app: their next page load goes to sign-in, and an API call answers 401. Implementing your own session cookies on top of the proxy auth is unnecessary — the proxy cookie is the auth boundary.

### Without `--require-login`

If you do not pass `--require-login`, the proxy injects **no** `X-User-*` headers, even if the user happens to be logged in to Dibbla. This prevents identity leaking into apps that don't expect auth. Either:
- Leave the app fully public, or
- Deploy with `--require-login` so the platform handles auth, or
- Implement your own auth from scratch (cookies/JWT/etc.) — the platform will not interfere.

Mixing modes (e.g. some routes public, others authed) is the app's job — the proxy is binary per deployment.

### Local development

Headers are not magically injected when you run `docker run` locally. Either:

- Mock them with `curl -H "X-User-ID: dev-user" -H "X-User-Email: dev@example.com" ...`, or
- Add a dev-mode bypass in your app (`if process.env.NODE_ENV === 'development' && !req.user) req.user = MOCK_USER`), or
- Run your app behind a local reverse proxy that injects the headers.

Never ship a dev bypass to production. Gate it behind a build flag or env-var check that is impossible to flip on Dibbla (e.g. only honoured when `NODE_ENV !== 'production'`, and ensure you set `NODE_ENV=production` via `--env` at deploy).

---

## 10.5. Workflow function server prerequisites

If you operate workflows that use **file-emitting functions** (`generate_image`, `transcribe_audio`, anything that produces an uploaded artefact via `/api/files/init`), the go-toolserver pod must have `API_TOKEN` set in its environment. The function calls workflow-server's file-init endpoint with that token; without it, the upload step 401s and the agent's reply surfaces as a generic `authentication error` — which is misleading because it's the **storage layer** failing, not the model API. The OpenAI / Whisper / image-model call already succeeded by that point.

| Symptom | What's happening |
|---|---|
| Workflow runs, model API call succeeds, agent reply ends with "authentication error" | go-toolserver lacks `API_TOKEN`; upload to `/api/files/init` returned 401 |
| Same workflow works in one environment, fails in another | The two go-toolserver deployments have different `API_TOKEN` values, or one is missing it |

Set `API_TOKEN` on the go-toolserver deployment as a prerequisite for any workflow that uses file-producing tools. This is independent of any user-app secrets and is **not** something workflow YAML can compensate for.

Cross-reference from [workflows.md](workflows.md) §15 footguns.

---

## 11. What the platform does *not* do for you

The platform is intentionally minimal at the container boundary. It does **not**:

- Force a non-root user (your Dockerfile owns this).
- Mount the root filesystem read-only.
- Filter outbound network egress.
- Apply request-size limits or rate limits.

It *does* scan every build once the rollout is live — SBOM, known
vulnerabilities and secrets in the source, stored on the revision and readable
with `dibbla apps get <alias>` — but the scan never blocks a deploy, so treat it
as a report, not a gate.

The rest are application-side concerns. For the security review before deploy, run the OWASP-driven checklist in `guardrails.md` — it is distinct from the compatibility checklist in §12.

---

## 12. Compatibility checklist (will it boot and serve traffic?)

**Compatibility, not security.** This list answers "will my app run on Dibbla?" — not "is my app safe to expose?" The security half lives in `guardrails.md` and must be run separately before any deploy.

- [ ] `Dockerfile` at the deploy root.
- [ ] Image `EXPOSE`s and listens on the same port passed to `--port` (or `80` if `--port` is omitted).
- [ ] App binds to `0.0.0.0`, not `127.0.0.1`.
- [ ] `USER` directive sets a non-root user in the runtime stage.
- [ ] All secrets come from `dibbla secrets request` / `dibbla secrets set` / `dibbla secrets import` (the value entered by the person) or the console — never `--env`, never hardcoded or baked into the image. A plain env var that holds one is promoted: `dibbla env promote NAME -d <alias>`.
- [ ] Postgres client uses the injected `DATABASE_URL_<NAME>` (see §7); Node `pg` (incl. `@prisma/adapter-pg`) adds `uselibpqcompat=true` for a `.svc.cluster.local` host; no `rejectUnauthorized: false`, no `ssl` option next to the URL, no `sslmode=disable`.
- [ ] For Vite/Next.js/CRA frontends, public values are inlined or fetched via a runtime config endpoint — not passed via `--env` (see §6).
- [ ] If `--require-login`, app reads `X-User-*` headers (see §10) and does not attempt JWT verification.
- [ ] No `.env`, `*.pem`, `*.key`, SSH keys, or `service-account.json` in the deploy directory.
- [ ] `.dibblaignore` covers build outputs and any large generated files.
- [ ] App tolerates an ephemeral local filesystem; persistent state lives in Postgres or external storage.
- [ ] Pre-deploy security review (`guardrails.md`) completed and `REVIEW.md` written before deploying.

---

## 13. `/platform` — doing the same things without a terminal

Everything in this file describes the CLI. The same platform is reachable over
MCP at the OAuth-protected `/platform` endpoint, and the rule binding the two is
one sentence:

> **What a signed-in human can do with the `dibbla` CLI, an OAuth grant with the
> right scope can do through `/platform`.**

Connect a client with `dibbla mcp platform` (writes the MCP client config and
runs the OAuth login). Then the same work — deploy, restart, configure, set
secrets, provision a database or bucket, apply a workflow, run checks, delete —
is a tool call rather than a shell command.

**Which `mcp` command to use.** `dibbla mcp platform` connects everything
through one entry: every platform flow, and the organization's exposed
functions as the single `platform_tools` tool (the official connector). `dibbla
mcp server <name>` connects one tool server's functions only, at
`/platform/servers/<name>`, as separate MCP tools the person can switch on and
off in their client — use it when they want just that server, modularly, and
nothing else from the platform. Same OAuth grant, same login. A server is on
its address either because the app that runs it publishes it (`mcp: <name>` in
`dibbla.yaml`, see [manifest.md](manifest.md) § 13.5) or because an org admin
exposed single functions;
find exposed names with `dibbla functions exposed`, and a published name in
the app's manifest or its deploy output. Neither command runs a server: both only print
client configuration. After connecting a client to a server address, run
`dibbla mcp server <name> --check`: the address answers "Connected" with **0
tools** for a wrong name, for a server with nothing published or exposed, and
for a published server whose app's access list does not include the caller, so an
empty tool list never means the platform has no functions.

### Parity is measured in capabilities, not in tools

The unit is the **contract row**, not the command. Several CLI commands may map
to one capability (`apps checks enable` and `apps checks disable` are two
commands and one row), and — far more often — **one tool delivers several
capabilities**. A full write grant lists **32 tools** for everything the
platform can do. So do not look for a tool per command; look for the flow, and
then for the parameter that names your step of it.

### The map: which tool owns which flow

A tool is a flow and a desired state. `alias`, `name` or another identifier
chooses the zoom level; `view`, `action`, `kind`, `depth` or `resource` chooses
the step.

| You want to | Tool | The parameter that says which step |
|---|---|---|
| Know who and where you are, and which organizations you belong to | `platform_whoami` | — |
| See what you can build with: templates, workflow functions, providers | `platform_catalog` | `kind` |
| List apps, read one, read its maintenance settings and runs, list or verify its custom domains, see what its pods use of CPU and memory (`apps top`) | `platform_apps` | omit `alias` to list; `view: maintenance` \| `domains` (+ `hostname` to verify one) \| `usage` |
| Read an app's logs | `platform_app_logs` | — |
| See an app's checks, or what they found | `platform_app_checks` | `view: definitions` \| `history` |
| Run checks now, or one maintenance run | `platform_app_run` | `kind: checks` \| `maintenance` |
| Change env vars, resources, scheduled maintenance, or connect/disconnect a custom domain | `platform_app_config_update` | `maintenance_enabled`; `domain_add` \| `domain_remove` |
| List customer users (`customer-users list`) or read an app's Let people sign up | `platform_apps` | `view: customer_users` (`alias` narrows to one app) |
| Let people sign up, invite, revoke or remove customer users (`apps sign-up`, `customer-users invite\|grant\|revoke\|remove`) | `platform_app_config_update` | `sign_up`; `customer_user_invite` \| `customer_user_revoke` \| `customer_user_remove` |
| Restart | `platform_app_restart` | — |
| Turn an app's checks runtime on or off | `platform_app_checks_set_enabled` | — |
| List databases, read one, see its phase | `platform_databases` | omit `name` to list |
| Read rows | `platform_database_rows_query` | — |
| Create a database | `platform_database_provision` | — |
| List buckets or read one | `platform_storage_buckets` | omit `name` to list |
| Create a bucket or rotate its credential | `platform_storage_bucket_write` | `action` |
| List secret names | `platform_secrets` | — |
| Ask the person to enter a secret's value, check on it, or remove a secret | `platform_secret_write` | `action: request` \| `status` \| `delete` |
| Read deployment history, one revision, or the running deploy's logs | `platform_deployments` | `sha`, `view: logs` |
| Check a `dibbla.yaml`, or preview what it would apply | `platform_deployment_preflight` | `depth: validate` \| `preview` |
| Deploy | `platform_deployment_start` | — |
| Propose a deploy, follow it, approve, deny or retry it | `platform_deployment_proposals` | `action` |
| List workflows, read one, its revisions, or its HTTP surface | `platform_workflows` | omit `name` to list; `view` |
| Check a workflow definition without saving it | `platform_workflow_validate` | — |
| Create, replace or roll back a workflow | `platform_workflow_apply` | `definition` or `revision` |
| Start a workflow | `platform_workflow_execute` | — |
| Follow anything long-running | `platform_operation` | `view: status` \| `events` \| `logs` \| `output` |
| Stop it | `platform_operation_cancel` | — |
| Read the files of a running app | `platform_files` | `action: glob` \| `grep` \| `read` |
| Move a file in or out | `platform_files` | `action: prepare_upload` \| `prepare_download` \| `status` \| `abort` |
| Tell Dibbla what is working and what is not | `platform_feedback` | `action` |
| Destroy something irreversibly | `platform_destructive_plan` → human approval → `platform_destructive_execute` | `resource` |

Two things this table does not say, and both matter:

- **You see only what your grant carries.** A tool whose scope you lack is not
  listed at all, and on a merged tool the `action`/`view`/`kind`/`resource` enum
  shows only the steps your scopes allow. An action you cannot see is not
  missing; it is not yours.
- **Approval has no tool.** `platform_destructive_plan` returns a console URL
  and an expiring `request_id`; a human opens that URL and approves; only then
  does `platform_destructive_execute` work. No sequence of tool calls adds up to
  an approval, and asking a user to paste the `request_id` back is not one
  either.

### What is deliberately *not* remote, and why

These are not gaps. Each is a `local-only` row in the platform capability
contract with a technical reason, and the reason is always the same shape —
something on the caller's own machine that no remote call can reach:

| Contract row | Commands | Why it can never be remote |
|---|---|---|
| `cli.deploy.archive` | `deploy` | Reads the caller's filesystem to build the upload archive. The **deploy itself** is remote (`platform.deployments.start`); only the archiving is local. |
| `cli.run` | `run` | Executes commands on the caller's machine. |
| `cli.manifest.validate` | `manifest validate` | A local file walk. Server-side validation of the same manifest is remote (`platform.manifests.validate`, which is `platform_deployment_preflight`). |
| `cli.credentials.reveal` | `db connect`, `storage credentials` | Each returns a credential of the caller's own, in plaintext to the terminal: `db connect` a connection string carrying their API token as its password, `storage credentials` a one-hour key minted for them for one bucket's objects (never the app's key). Keeping credentials out of a model's context window is an invariant, not a precaution — an agent uses either only inside `$(…)` / `eval "$(…)"`. `env pull` reveals no secret value: it writes `.env.local` on the caller's disk with the variables' values and the secrets' names only. `secrets get` reveals nothing at all any more — a secret is write-only, so it explains that and exits 1. |
| `cli.env.pull` | `env pull` | Writes `.env.local` and a `.gitignore` line in the caller's working directory, merging into what is there. `env pull` reveals no secret value: variables arrive with their values, secrets by name only. Reading the same environment remotely is not a `/platform` capability — tool results keep environment values out. |
| `cli.secrets.get` | `secrets get` | Reads nothing and calls nothing. A secret is write-only, so the command only says so and exits 1; there is no capability behind it to make remote, on any surface. |
| `platform.secrets.set` | `secrets set` | Takes the value as an argument or on stdin on the caller's machine. Since DIB-928 no tool takes a secret value at all: remotely an agent asks the person to enter it on a signed-in Dibbla page (`platform.secrets.request`, `platform_secret_write` action=request) and polls `platform.secrets.request_status`. The same page is what `dibbla secrets request` links to, for an agent in a terminal. |
| `cli.secrets.import` | `secrets import` | Reads a `.env` file from disk. Setting a value remotely goes through the request page above, never through a tool argument. |
| `cli.db.dump` | `db dump` | Needs the caller's `pg_dump` and writes to the caller's disk. |
| `cli.clone` | `clone` | Writes a git working copy locally. Reading the same source remotely is `platform.files.get`. |
| `cli.export` | `export` | Writes the whole app — source, database dumps, bucket objects, env files (variables with values, secrets by name only; secret values are not part of an export), compose sketch — to the caller's disk. The customer's data leaving the platform has no place in a model's context. |
| `cli.scaffold` | `create go-worker`, `create ts-connector`, `template install`, `skills install` | Materialises files in a directory on the caller's machine. |
| `cli.login`, `cli.context`, `cli.org.select` | `login`, `logout`, `context …`, `org use/clear` | The OS keyring, a TTY, and local config. Remotely, who you are and which org you act as are fixed by the grant — a model-controlled context or org switch is forbidden outright. |
| `cli.update` | `update`, `uninstall` | Replaces a binary on the caller's machine. |
| `cli.ai_gateway`, `cli.mcp_client_config` | `ai …`, `mcp …` | Answers about the calling machine's environment and its agent's config file. |
| `cli.admin` | `admin reconcile` | Gated by `DIBBLA_ADMIN_TOKEN`, an operator marker that lives outside the OAuth grant model entirely. |
| `cli.admin.models` | `admin models list`, `admin models set`, `admin models delete` | Edits the platform-wide model catalog in the AI gateway, which only a Dibbla global admin may do. That is an operator authority no OAuth scope carries, and the catalog is not a tenant's resource. |
| `cli.admin.costs` | `admin costs`, `admin hosting-cost list/set/delete` | Reads what every organization's AI calls and hosting cost Dibbla, and keeps what the cluster costs a month, which only a Dibbla global admin may do. The report spans every tenant, and an OAuth grant is consent for one organization. |

There is nothing else. Every other CLI capability is reachable through
`/platform` today; a gap is a `not-yet-available` row with an owner and a work
item, never silence — and there are none. The authoritative, always-current
table is the [platform capability contract](https://docs.dibbla.com/reference/platform-contract).

**This is enforced, not documented.** `dibbla-cli` fails its own build when a
command has no capability row, and `app-hosting-service` fails its own build
when a row claims a tool that is not in `tools/list`. A command added without a
decision cannot reach a release.
