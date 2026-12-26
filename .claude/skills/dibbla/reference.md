# Dibbla CLI — Command reference

Complete usage, arguments, and flags for all commands.

---

## context

Named login targets, one per API server. Requires the CLI release carrying P-0011.

A **context** is a `(name, API URL, token, organization)` tuple. Several exist at
once, so logging in to a customer instance no longer destroys your production
login — which is what a second `dibbla login` used to do.

| Item | Details |
|------|---------|
| **Usage** | `dibbla context` or `dibbla context list` (alias `ls`) — list the contexts, marking the one in use |
| | `dibbla context use <name>` — talk to that server from now on |
| | `dibbla context current` — print the name the next command would use |
| | `dibbla context rename <old> <new>` — rename, re-keying the stored token |
| | `dibbla context rm <name>` — remove the context and its token |
| **Flags** | `--json` (on `list`) — machine-readable; each row carries `current` and `logged_in` |
| | `--force` (on `rm`) — required to remove the context in use |
| | `--context <name>` — global flag on *every* command; that invocation only, nothing stored |
| **Resolution order** | `DIBBLA_API_TOKEN`/`DIBBLA_API_URL` (shell or `./.env`) > `--context` > `DIBBLA_CONTEXT` > the context selected with `context use` > `https://api.dibbla.com`. **With `DIBBLA_API_TOKEN` set, or in CI, no config file and no keyring is read at all** — env-driven and CI usage is unchanged by contexts. |
| **Storage** | The list is a plain, editable YAML file at `~/.config/dibbla/config.yaml`, holding **no secrets**. Tokens stay in the OS keyring under per-context keys, falling back to a per-context `~/.config/dibbla/credentials.<name>.env` on hosts without a keyring. A file rather than keyring-only because no OS offers a portable "enumerate everything under this service" API, so `context list` could not otherwise be trusted. Each context also records `store: keyring\|file` — which store its token actually went to — so a keyring-less host stops looking for a keyring on every command. |
| **Which store, on Linux** | macOS (Keychain) and Windows (Credential Manager) always use the OS store. On Linux the CLI first checks whether a D-Bus session bus is addressable at all (`$DBUS_SESSION_BUS_ADDRESS`, or `/run/user/<uid>/bus`). **No session bus → the file store, without contacting D-Bus.** That is the normal state on a headless server: nothing there implements `org.freedesktop.secrets`, and probing would only fork a `dbus-daemon` before failing. With a session bus the keyring is tried, time-boxed at 2s for a read and 10s for a write; a timeout or any error falls back to the file. A keyring prompt the user actively *dismisses* is kept as a failure — that is a decision, not a missing keyring. |
| **Overriding it** | `DIBBLA_CREDENTIAL_STORE=keyring\|file\|auto` (default `auto`). Set `file` to skip the keyring on a host where one is reachable but unwanted; set `keyring` to force it where the probe guesses wrong. An unrecognised value is an error from `dibbla login` and `dibbla status` rather than a silent fall back to `auto`. |
| **Legacy compatibility** | The context in use is mirrored into the legacy single slot — `credentials.env` on a keyring-less host, the old keyring keys otherwise. A `dibbla` binary older than contexts, and any script that sources `credentials.env`, therefore follows `dibbla context use` instead of staying on the previous server. No host gains a plaintext token it did not already have. |
| **Upgrading** | An existing login is imported into a context automatically on first run, keeping its organization pin. **No re-login, and nothing to do.** The derived name is `prod` for the default endpoint, otherwise the first label after `api.` (`api.haja.example.com` → `haja`). Names are renameable. |
| **Not context-aware** | `dibbla update` and the installer are deliberately machine-wide, not per-server. |
| **Errors** | A `--context` naming a context that does not exist is an error, and so is a `config.yaml` that will not parse — neither falls back to production silently. |

**Examples:**

```bash
dibbla login --context prod --api-key=<t>                                  # first server
dibbla login --context lab  --api-url https://api.your-domain.com --api-key=<t2>
dibbla context list                                                        # both, one marked
dibbla apps list --context prod                                            # one invocation
DIBBLA_CONTEXT=lab dibbla apps list                                        # this shell
dibbla context use lab                                                     # change the selection
dibbla context list --json | jq -r '.[] | select(.current) | .api_url'
```

---

## login

Authenticate with a Dibbla API server and store the token as a named context.

| Item | Details |
|------|---------|
| **Usage** | `dibbla login [api_url]` |
| **Arguments** | `api_url` (optional) — API endpoint (e.g. `api.your-domain.com` or `https://api.your-domain.com`). If omitted, the URL resolves in this order: `$DIBBLA_API_URL` → `$DIBBLA_AUTH_SERVICE_URL` → **the API URL of the context you are currently on** → default `https://api.dibbla.com`. Both env names are read from `./.env` (CWD) as well as the shell environment. The context step means a bare `dibbla login` while working against a customer instance re-authenticates *there* rather than silently re-targeting production. |
| **Flags** | `--browser` — skip the interactive menu; go directly to browser OAuth. Works in non-TTY contexts (Claude Code `!` prefix, agent shells) because the flow uses a localhost callback, not stdin. |
|  | `--api-key <token>` — pass a pre-generated token; works in any context |
|  | `--api-url <url>` — explicit API endpoint URL (alternative to the positional arg; **mutually exclusive** with it — specifying both is an error). Useful in long command lines like yaml steps where positional args are easy to miss. |
|  | `--write-env` — after successful validation, write `DIBBLA_API_TOKEN` + `DIBBLA_API_URL` to `./.env` in the current working directory and ensure `.env` is listed in `./.gitignore`. Writes are atomic (tmp-file → rename) and merge in place — existing keys and comments are preserved; only the two DIBBLA keys are replaced. Unix file perms are 0600. Requires CLI ≥ v1.2.4. |
|  | `--no-keychain` — skip *all* machine-wide persistence: neither the OS keyring nor the user-level credentials file (see below) is written. Token is validated only. Combine with `--write-env` to persist to `./.env` instead. From CLI ≥ v1.2.21, plain `dibbla login` already auto-falls back to the user-level file when the keyring is unavailable, so this flag is now mainly used to *opt out* of disk persistence entirely. Requires CLI ≥ v1.2.4. |
|  | `--context <name>` — name the context to create or refresh. Without it, the context is keyed on the API URL: **the same URL refreshes the existing context, a new URL creates a new one**, so re-logging in never accumulates duplicates. **This flag shadows the global `--context`** — theirs names the context to *read*, this one names the context to *write*, so `dibbla login --context x` does not set a read override for that invocation. |
|  | `--no-switch` — store the login without making it the context in use |
|  | **Auto-fallback** (no flag) — when the OS keyring is unavailable (a headless Linux host: no session bus, or nothing providing `org.freedesktop.secrets`), `dibbla login` writes credentials to a per-context file at `~/.config/dibbla/credentials.<name>.env` (mode 0600), and mirrors the context in use to the legacy `~/.config/dibbla/credentials.env`. Both are read regardless of cwd, mirroring keychain semantics. `dibbla logout` and `dibbla uninstall` clean them up. The login output names the file **and** says the token is stored in plaintext; see the security note below. |
|  | **Security of the file store** — the file is mode 0600 in a 0700 directory and the token in it is **not encrypted**. That keeps out other users on the host; it does not keep out root, a backup or disk image, or anything running as the same user (a postinstall script, a CI step, a dependency in a repo you `cd` into). There is no encrypted-at-rest option on a headless host: any key the CLI could decrypt with unattended would have to sit next to the file. **For a server, prefer not persisting at all** — supply `DIBBLA_API_TOKEN` per invocation from systemd `LoadCredential=`, a secrets manager or the CI store, which bypasses every local store (see Resolution order). |
| **Organization** | Re-authenticating against the same server **keeps** that context's organization pin — a re-login is not a request to change which organization you act as. Pointing an existing context at a *different* server **drops** it, because an organization id only means anything on the server that issued it. |
| **Token page** | The "create one at …" hint names the **instance you are logging in to** (`app.<its-domain>/api-keys`), not Dibbla's production portal. A token minted on the wrong instance would not work there. |
| **Interactive** | Real TTY only: picker for "Log in with browser" or "Paste an API token" |
| **Note** | In CI or sandbox sessions, set `DIBBLA_API_TOKEN` (and optionally `DIBBLA_API_URL`) in the shell environment or `./.env` — the CLI reads both, and `login` is not required. Use `DIBBLA_API_URL` as the canonical name; `DIBBLA_AUTH_SERVICE_URL` is an internal compat alias. |

**Canonical flag combinations:**

| Context | Command |
|---|---|
| Laptop (keychain only, default) | `dibbla login` (interactive) or `dibbla login --browser` |
| Laptop with project `.env` as well | `dibbla login --browser --write-env` or `dibbla login --api-key=<t> --write-env` |
| Cloud VM / SSH / Docker (no keyring), CLI ≥ v1.2.21 | `dibbla login --api-key=<t> --api-url=<url>` (auto-falls back to user-level file, plaintext 0600) |
| Long-lived server, nothing persisted on disk | `DIBBLA_API_TOKEN` in the unit's environment (systemd `LoadCredential=`) — no `dibbla login` at all |
| Cloud VM / SSH / Docker (no keyring), CLI < v1.2.21 | `dibbla login --api-key=<t> --api-url=<url> --write-env --no-keychain` |
| Bootstrap yaml step (agent-invoked) | `dibbla login --api-key=$DIBBLA_API_TOKEN --api-url=$DIBBLA_AUTH_SERVICE_URL --write-env --no-keychain` |

### logout

| Item | Details |
|------|---------|
| **Usage** | `dibbla logout [--context <name>] [--all]` |
| **Flags** | `--context <name>` — log out of that context instead of the one in use. **Shadows the global `--context`**, in the same way `login`'s does. |
| | `--all` — log out of every context, remove every per-context credentials file, and delete `~/.config/dibbla/config.yaml` |
| **Output** | Removes that context's token from the OS credential store and from its credentials file, removes the context, and reports which contexts you are still logged in to. Other contexts are untouched — logging out of production does not log you out of a customer instance. |
| **Note** | With nothing configured this is a success, not an error: "log me out" on a machine that is already logged out has done its job. |

---

## org

Show and switch the organization the CLI acts as. Requires CLI ≥ v1.2.55.

On a given server your API token belongs to your **user**, not to one
organization, so switching needs no new login and no new token — the selected
organization travels with each request as an `X-Org-ID` header, and the API
verifies your membership before honoring it. With nothing selected, the API uses
your account's default organization: the one the console opens on, and no
`X-Org-ID` header is sent at all.

That is true **per server and false across servers**. An organization id is
issued by, and only means anything on, the server that issued it, so the
selection is stored **on the active context** and `org list` shows the
organizations on **that context's server**. Switching context switches
organization with it.

| Item | Details |
|------|---------|
| **Usage** | `dibbla org` or `dibbla org list` — list the organizations you belong to, marking the active one |
| | `dibbla org use <name\|slug\|id>` — act as that organization from now on |
| | `dibbla org clear` — go back to your account's default |
| **Flags** | `--json` (on `list`) — emit machine-readable JSON; each entry carries `active`, and `plan` when the org has one (installs without billing omit it) |
| | `--org <id>` — global flag on *every* command; applies to that one invocation only |
| **Resolution order** | `--org` > `DIBBLA_ORG_ID` > the **active context's** pin > account default |
| **Storage** | `org use` writes the pin onto the active context in `~/.config/dibbla/config.yaml`, and mirrors it into the legacy machine-wide slot so an older binary follows. The selection survives `cd` and persists until changed — but it belongs to one context, not to the machine. On a machine with no context at all (nothing stored, env-driven usage), it falls back to the old machine-wide slot, which is what the next command would read. |
| **Matching** | `use` accepts a name, slug, or id, case-insensitively. Ids and slugs are unique so they resolve directly; a **name** shared by two organizations is reported as ambiguous rather than guessed at — pass the slug or id in that case. |
| **Exit codes** | `3` — not logged in. `4` — no organization matched what you typed. |

**Examples:**

```bash
dibbla org                              # list; → marks the active one
dibbla org use acme                     # by slug
dibbla org use "Acme Corp"              # by name
dibbla org clear                        # back to the account default

dibbla --org <id> apps list             # one invocation only, nothing stored
DIBBLA_ORG_ID=<id> dibbla deploy .      # this shell only

dibbla org list --json | jq -r '.[] | select(.active) | .slug'
```

**Errors:** acting as an organization you are not a member of fails every
command with `FORBIDDEN: Not a member of this organization`. If that appears
after someone removed you from an org you had selected, `dibbla org list` still
works — it deliberately ignores the selection so it can show you what to
switch to — and flags the stale selection in its output.

`ACCOUNT_PAUSED` on every command means Dibbla has paused the organization's
account. Nothing is deleted, and neither a new login nor a new API key helps.
Stop retrying and give the user the link in the message: an owner or admin
reads the reason there, downloads the organization's data and appeals.

**Agent guidance:** for a user in more than one organization, confirm which one
before deploying or deleting anything — `dibbla status` prints the active
organization, and `dibbla org list` shows the alternatives. Prefer `--org <id>`
over `org use` when acting on one organization as a one-off: it leaves the
user's stored selection alone.

---

## status

Print the CLI version, the API server this CLI will talk to, and whether a valid login is configured. Useful for "where is this CLI pointing?" diagnostics — particularly across multiple shells where one has `DIBBLA_API_URL` exported and another doesn't, or after editing `.env`.

| Item | Details |
|------|---------|
| **Usage** | `dibbla status` |
| **Flags** | `--json` — emit a machine-readable JSON report instead of human text |
| | `--no-validate` — skip the live token validation request (report only what's stored locally) |
| **Validation** | When a token is configured, `status` calls `POST /api/auth/v1/tokens/validate` against the resolved API URL so "logged in" reflects the *live* state of the token (revoked / expired tokens show as not logged in). Skip with `--no-validate` for offline use. |
| **Resolution order** | API URL: `DIBBLA_API_URL` > `DIBBLA_AUTH_SERVICE_URL` > keyring > credentials file > default (`https://api.dibbla.com`). Token: `DIBBLA_API_TOKEN` > keyring > credentials file > none. Org: `--org` > `DIBBLA_ORG_ID` > keyring > credentials file > account default. The `source` annotation in the output identifies which won. |
| **Linked folder** | Run inside a folder connected with `dibbla clone` / `dibbla link` (any subdirectory), `status` adds `Folder:` (repo root), `App:` (`<app>  (org <slug>, remote origin)`, read from the remote URL), `Sync:` (`in sync with Dibbla`, `N commit(s) ahead of Dibbla`, `N commit(s) behind Dibbla — git pull to catch up`, or `N ahead, M behind — histories have diverged`; `; uncommitted changes on disk` when dirty) and `Running:` (`✅ <sha> — the commit the app runs is this folder's HEAD`, `⚠ <sha> — not this folder's HEAD (<local>)`, or `unknown`). The counts follow a `git fetch`; `--no-validate` skips the fetch and the running-commit lookup and says `(as of the last fetch)`. In `--json` this is the `folder` object (`app`, `org`, `remote`, `branch`, `head_sha`, `ahead`, `behind`, `fetched`, `dirty`, `running_sha`, `running_is_head`); absent outside a linked folder. |
| **Exit codes** | `0` — logged in, or `--no-validate` and a token is configured. `3` — not logged in / token rejected. `1` — unexpected error (network, malformed response). The folder lines never change the exit code. |

**Human output:**

```
Dibbla CLI 1.2.24
API:     https://api.dibbla.com  (default)
Token:   configured  (source: keyring)
Org:     Acme (a1b2c3d4-...) (keyring, source: keyring)
Plan:    standard
Folder:  /Users/me/projects/my-app
App:     my-app  (org acme, remote origin)
Sync:    1 commit(s) ahead of Dibbla
Running: ⚠ 3f2a9c1 — not this folder's HEAD (8b1c2d3)
Status:  ✅ logged in
```

The `Folder`/`App`/`Sync`/`Running` lines appear only inside a linked folder.

The `Plan` line appears only when the validated organization has a plan
(P-0027): `Plan:    Hobby`, `Plan:    Business` or `Plan:    Enterprise`.
Hobby is free and does not end; it adds
`upgrade: run dibbla upgrade to move to Business` on the next line. Under
`--no-validate` no network call is made, so no plan is shown.

The `Org` line reads `account default (none selected)` when no organization has
been selected — see [org](#org).

**JSON shape:**

```json
{
  "version": "1.2.24",
  "api_url": "https://api.dibbla.com",
  "api_url_source": "default",
  "token_configured": true,
  "token_source": "keyring",
  "org_id": "a1b2c3d4-...",
  "org_name": "Acme",
  "org_source": "keyring",
  "validated": true,
  "logged_in": true,
  "plan": "standard"
}
```

`validation_error` is added when a token was rejected; omitted otherwise.
`plan` is present only when validation ran and the organization has a plan:
the stored name — `hobby`, `standard` (shown as Business) or `enterprise`. A
Hobby organization adds `upgrade_url` (the console's upgrade page, when the
server names it) and `upgrade_command` (`"dibbla upgrade"`).
`org_id` / `org_name` are omitted when no organization is selected, in which
case `org_source` reads `none (account default)`. `org_name` is also absent
when the organization came from `--org` or `DIBBLA_ORG_ID`, which carry an id
but no name.

**Examples:**

```bash
dibbla status                          # human text + live validation
dibbla status --no-validate            # offline; skips network
dibbla status --json | jq '.api_url'   # script-friendly endpoint extraction
```

**Agent guidance:** before running anything that depends on a working login (`deploy`, `wf execute`, etc.), you can use `dibbla status --json` to detect a missing/invalid token and surface a clear error rather than waiting for the downstream 401. In CI, `DIBBLA_API_TOKEN` always wins over any cached keyring/file credential — `status` will report `source: env (DIBBLA_API_TOKEN)` so you can confirm CI is using the token you think it is.

---

## upgrade

Print a Stripe Checkout link that upgrades the organization the CLI acts as
from Hobby to Business — the same link the console's
Plan tab and a connected agent (`platform_whoami upgrade=true`) hand out.
Nothing changes until the payment goes through: the link opens Stripe's
checkout and expires unused after 24 hours. Right after payment, Business
applies, with no limit on apps or databases; running apps and data are
untouched either way.

| Item | Details |
|------|---------|
| **Usage** | `dibbla upgrade` — print the link with a short explanation |
| **Flags** | `--open` — also open the link in the browser |
| | `--json` — `{"status":"checkout_ready","checkout_url":"https://checkout.stripe.com/…","message":…,"org_id":…,"org_name":…}`, or `{"status":"not_available","reason":…,"message":…}` with no link |
| | `--org <id>` — upgrade another organization you belong to |
| **Who gets a link** | An owner or admin. Everyone else gets `reason: ROLE_REQUIRED` and is told who can upgrade. |
| **No link, by design** | `ALREADY_SUBSCRIBED` (already on Business — manage billing in the console), `ENTERPRISE_PLAN` and `EXTERNALLY_BILLED` (contact Dibbla), `BILLING_DISABLED` (an installation without card payments) |
| **Exit codes** | `0` — answered, with or without a link. `3` — not logged in. `1` — the link could not be created; nothing has changed. |
| **Not here** | Managing or cancelling an existing subscription: console → Org settings → Plan → Manage billing. |

For an agent: show the user `checkout_url` exactly as it is and let them pay;
do not open it for them unless they ask, and do not retry a `not_available`
answer — it will say the same thing.

---

## run

Run a `dibbla-task.yaml` pipeline locally using the dibbla-tasks steprunner.

| Item | Details |
|------|---------|
| **Usage** | `dibbla run [path-or-url]` |
| **Arguments** | (omitted) — runs `./dibbla-task.yaml` from the current directory |
|  | `<local-path>` — runs the given file (work_dir defaults to the yaml's parent directory) |
|  | `<https-url>` — fetches the yaml (5 MB max, 30 s timeout) and runs it with work_dir = your invocation CWD |
| **Flags** | `--preview` — parse and print the execution plan without running anything |
|  | `--env KEY=VAL` — set/override an env var for all steps (repeatable) |
|  | `--env-file <path>` — load env vars from a `.env`-style file |
|  | `--work-dir <dir>` — override working directory for command steps |
|  | `--format plain\|gh` — output format (default `plain`; `gh` emits GitHub Actions workflow commands) |
| **Env injected into steps** | `DIBBLA_API_TOKEN`, `DIBBLA_AUTH_SERVICE_URL` (both when logged in); `DIBBLA_CMD` (path to the running dibbla binary — used by bootstrap yamls for recursive invocation regardless of PATH state) |
| **Security** | URL-fetched yamls become shell commands on the user's machine. Treat them as `curl \| bash` — only run yamls from trusted sources (e.g. `github.com/dibbla-agents/*`). |
| **Exit code** | `0` on success; `1` on step failure or setup error |

---

## template

Discover and install Dibbla templates from the hosted manifest.

Manifest URL (default): `https://raw.githubusercontent.com/dibbla-agents/dibbla-public-templates/master/templates.json`. Override with `DIBBLA_TEMPLATES_URL` to point at a staging or local manifest.

Cache lives at `~/.dibbla/templates-cache.json`. Resolution is simple: a fresh cache (fetched less than 1 h ago) is used silently; otherwise the CLI fetches the manifest from the URL and rewrites the cache. If the fetch fails (offline, 404, etc.), `dibbla template list / install` returns the error — there is no stale-cache or embedded-fallback tier. Pass `--refresh` to bypass the fresh-cache short-circuit and force a network fetch.

### template list

| Item | Details |
|------|---------|
| **Usage** | `dibbla template list` |
| **Flags** | `--refresh` — force re-fetch of the manifest, bypassing fresh cache |
|  | `-v`, `--verbose` — print the manifest source used (cache / network / embedded) |
| **Output** | Table: `ID  NAME  CATEGORY  DESCRIPTION` |

### template install

| Item | Details |
|------|---------|
| **Usage** | `dibbla template install <id> [<dir>]` |
| **Arguments** | `id` (required) — template slug from the manifest (e.g. `getting-started`, `expense-reporter`, `crm`, `presentation`) |
|  | `dir` (optional) — destination directory; defaults to the manifest's `template_path` for that id (e.g. `./expense-reporter-template-1`) |
| **Flags** | `--force` — overwrite (reuse) the destination directory if it already exists |
|  | `--refresh` — force re-fetch of the manifest before installing |
| **Behavior** | `mkdir` destination → `chdir` into it → run the template's `bootstrap_url`. The bootstrap clones the project subtree from the templates repo into CWD and recursively invokes `dibbla run ./dibbla-task.yaml` inside the cloned directory. |
| **Refuses** | If the destination directory already exists and `--force` is not passed |
| **Exit code** | `0` on success; `1` on any failure (manifest lookup, mkdir, bootstrap pipeline) |

---

## skills

Install AI-coding-agent skills embedded in this CLI into a project (or the user's home dir). Skills are compiled into the binary via `//go:embed`, so **this command requires no network** and the installed skill always matches the version of `dibbla` the user has on `PATH`.

**Getting the skill without the CLI.** The same files are published over HTTP for agents that have no `dibbla` binary:

```bash
curl -s https://dibbla.com/.well-known/agent-skills/index.json
# → { "skills": [ { "name": "dibbla", "type": "archive",
#                   "url": ".../dibbla.tar.gz", "digest": "sha256:…" }, … ] }

# Verify before use — the digest is why it is there:
curl -sL https://dibbla.com/.well-known/agent-skills/dibbla.tar.gz -o dibbla.tar.gz
sha256sum dibbla.tar.gz          # must equal the index's `digest`
tar -xzf dibbla.tar.gz

# Just the entry point, uncompressed:
curl -s https://dibbla.com/.well-known/agent-skills/dibbla/SKILL.md
```

The published bytes are mirrored from a **tagged** CLI release, and the index's `_source.ref` names that tag — so a fetch still maps to one specific `dibbla` version rather than a floating latest. The version-locking story is the same; only the transport differs.

Coverage: Claude Code reads `.claude/skills/<id>/SKILL.md` natively (gives a `/<id>` slash command). Cursor, Opencode, Codex, Copilot, Windsurf, Aider, Zed, Warp, and RooCode read `AGENTS.md` at project root (the 2026 open standard). Gemini CLI defaults to `GEMINI.md`, which the install also writes (same content as `AGENTS.md`) so Gemini works without editing `.gemini/settings.json`.

### skills list

| Item | Details |
|------|---------|
| **Usage** | `dibbla skills list` |
| **Output** | Table: `ID  DESCRIPTION` — one row per skill bundled with this CLI version |
| **Note** | The list is version-locked to the binary; upgrade the CLI to get newer skills. The HTTP mirror at `dibbla.com/.well-known/agent-skills/` is likewise pinned to a tagged release |

### skills install

| Item | Details |
|------|---------|
| **Usage** | `dibbla skills install <id>` |
| **Arguments** | `<id>` (required) — id from `dibbla skills list` (currently only `dibbla`) |
| **Flags** | `--user` — install into `$HOME` instead of the current working directory |
|  | `--force` — overwrite skill files that have been edited locally. Only the embedded filenames are touched; user-added files inside `.claude/skills/<id>/` are always preserved |
|  | `--no-agents` — skip writing `AGENTS.md` and `GEMINI.md` at the target root (Claude Code only) |
| **Writes** | `<root>/.claude/skills/<id>/{SKILL.md,examples.md,guardrails.md,reference.md}` |
|  | `<root>/AGENTS.md` — marker-delimited pointer block (`<!-- >>> dibbla skill >>> -->` … `<!-- <<< dibbla skill <<< -->`). Content outside the markers is preserved byte-for-byte across reruns |
|  | `<root>/GEMINI.md` — same block, for Gemini CLI's default context filename |
| **Idempotent** | Re-running is safe. Identical bytes are no-ops (no mtime bump). CRLF vs LF line endings on AGENTS.md / GEMINI.md are preserved |
| **Atomic** | Each file is written via temp-file + `rename`. No partial skill dir if the process is killed mid-install |
| **Offline** | Yes — the skill is compiled into the binary; version always matches `dibbla --version` |
| **Exit code** | `0` on success; `1` on conflict without `--force` or any write failure |

**Canonical invocations:**

| Context | Command |
|---|---|
| Project-local install (default) | `dibbla skills install dibbla` |
| Machine-wide (every project sees it) | `dibbla skills install dibbla --user` |
| Claude Code only, no AGENTS.md / GEMINI.md | `dibbla skills install dibbla --no-agents` |
| Restore skill files after local edits | `dibbla skills install dibbla --force` |
| Inside a `dibbla-task.yaml` bootstrap step | `dibbla skills install dibbla` (with `depends_on: ["update-dibbla"]` so the CLI is fresh enough) |

---

## feedback

Send, list, and manage feedback.

| Item | Details |
|------|---------|
| **Usage** | `dibbla feedback <message>` |
| **Arguments** | `message` (required) — all arguments are joined into one message |
| **Output** | `Feedback <id> received. Thank you!` |

### feedback list

| Item | Details |
|------|---------|
| **Usage** | `dibbla feedback list` |
| **Output** | Table: ID, USER, DATE, MESSAGE |

### feedback delete

| Item | Details |
|------|---------|
| **Usage** | `dibbla feedback delete <feedback-id>` |
| **Arguments** | `feedback-id` (required) — the feedback UUID |
| **Flags** | `--yes`, `-y` — skip confirmation |

---

## deploy

Deploy a containerized app from a directory. App URL: `https://<alias>.dibbla.com`.

### What your deploy directory needs

- **A `Dockerfile` at the root.** The CLI does not auto-detect languages, doesn't run buildpacks, and doesn't generate a Dockerfile. If the Dockerfile is missing, the backend rejects the build at the build step with logs in the error. The templates in `dibbla-agents/dibbla-public-templates` all ship a working Dockerfile — copy a pattern from one when scaffolding.
- **Whatever your Dockerfile expects** (e.g. `go.mod` + `main.go` for Go, `package.json` + source for Node, etc.). No minimum file set is enforced by the CLI.
- **An exposed port + entrypoint in the Dockerfile.** The CLI's `--port` flag only tells the platform which container port to route to; the Dockerfile's `EXPOSE` and `CMD`/`ENTRYPOINT` are what actually bind and serve traffic.

### What's excluded from the upload archive

The CLI tar.gz's the deploy directory and excludes a hardcoded list, matched on the **basename at any depth**: `.git`, `node_modules`, `.env.production`, `.env.prod`, `credentials.json`, `service-account.json`, and the four SSH private keys by **exact name** — `id_rsa`, `id_ed25519`, `id_ecdsa`, `id_dsa` (these are exact basenames, not `*_rsa`-style globs). By extension it also drops `.pem`, `.key`, `.exe`, `.dll`, `.so`, `.dylib`, `.bat`, `.cmd`, `.com`, `.msi`, `.scr`, `.pif`. `.DS_Store` is **not** on either list. `.dockerignore` is not read by the CLI (but your templates can still have one — it's honored by the backend's Docker build).

This is only the first of three filters. See "Build-context strip (`skippedDirs`)" below for the one that decides what your `Dockerfile` can actually `COPY`.

### `.dibblaignore` (server-side VCS filter)

When the deploy archive arrives at the backend, a second filter decides which files get committed to Dibbla-managed version control (the bare repo and optional GitHub mirror tied to the app). **This filter only affects VCS history — it does not change what the Docker build sees.** A file excluded from VCS by *this* filter still ships in the build context.

**That is a statement about this filter, not about the build context.** A *third*, independent filter does strip directories out of the build context during archive extraction — see "Build-context strip (`skippedDirs`)" immediately below. `.dibblaignore` neither triggers it nor exempts anything from it.

| Item | Details |
|------|---------|
| **Location** | `.dibblaignore` at the root of the deploy directory (same level as `Dockerfile`). The file itself is committed to VCS — keep it under version control. |
| **Syntax** | gitignore-style globs (powered by `sabhiram/go-gitignore`). Supports `**`, directory suffixes (`build/`), negation, etc. Example: `build/`, `**/*.log`, `coverage/`, `*.tmp`. |
| **Platform denylist (always-on)** | `node_modules/`, `dist/`, `.venv/`, `.git/`, `.env`, `.env.*`, `*.pem`, `*.key`. These are **always** filtered from VCS regardless of `.dibblaignore`, and each hit produces a warning returned in the deploy response under `vcs_filtered`. The CLI surfaces these as a recommendation to add the path to `.dibblaignore` to silence the warning. **Two exceptions:** `.env.example` and `.env.sample` (exact names) are kept — they carry the *names* of the variables the app needs, never values, and a `dibbla clone` must bring that list along. The pre-receive hook on `git push` applies the same list: a pushed `.env`/`.env.local`/`.env.*` is refused with a message saying secrets belong in `dibbla secrets` and the file in `.gitignore`; `.env.example`/`.env.sample` pass. |
| **Suppressing warnings** | Add a path that hits the platform denylist (e.g. `.env`) to `.dibblaignore` and the warning goes away — same file is still excluded from VCS, but silently. User-ignored entries are checked **before** the platform denylist, so `.dibblaignore` always wins on the warning channel. |
| **Hard rejections** | The server enforces per-file and per-commit size caps. If any file exceeds the per-file cap, or the kept set exceeds the total cap, the **entire deploy fails** with `VCS_FILTERED` (HTTP 400) and a message naming the offending path. Limits are server-configured (`GitMaxFileSize`, `GitMaxCommitDelta`); typical cause is committing a generated artifact, dataset, or build output. Fix by adding the path to `.dibblaignore`. |
| **Symlinks / non-regular files** | Skipped silently. Only regular files are committed. |
| **Disabled mode** | If the platform's `VCSEnabled` flag is off for an app/org, the filter doesn't run and `.dibblaignore` has no effect. The deploy still succeeds either way. |
| **What deploy returns** | `DeployResponse.vcs_commit` — SHA written for this deploy (empty if tree unchanged or VCS disabled); `DeployResponse.vcs_filtered` — paths the platform denylist excluded; `DeployResponse.vcs_error` — non-empty if the deploy went live but the VCS commit step failed (best-effort side channel). |

**Typical contents:**

```gitignore
# Build outputs
build/
dist/
*.tsbuildinfo

# Test/coverage artifacts
coverage/
.nyc_output/

# Local env (also matched by platform denylist — listing here silences the warning)
.env
.env.local

# Editor / OS noise
.vscode/
.idea/
*.swp
.DS_Store

# Large binaries / datasets the Docker build needs but shouldn't be in VCS
data/*.parquet
fixtures/*.bin
```

**Rule of thumb:** if it's generated, secret, or large, put it in `.dibblaignore`. If the deploy response surfaces a `vcs_filtered` entry on every deploy, add it to `.dibblaignore` to clean up the log.

### Build-context strip (`skippedDirs`)

**This is the filter that decides what your `Dockerfile` can `COPY`.** It is a different mechanism from `.dibblaignore` above, with a different purpose, and it is the one that produces build failures.

**The durable rule:** the build context is your source tree **minus a set of regenerable directories**. Treat dependency and build-output directories as **absent** at `docker build` time and produce them in a build step.

While extracting the uploaded archive, `deploy-api` drops these eight directories entirely. Anything inside them is gone before `docker build` ever runs:

`node_modules/` · `.git/` · `__pycache__/` · `.venv/` · `vendor/` · `.next/` · `dist/` · `.cache/`

| Item | Details |
|------|---------|
| **When it happens** | During archive extraction, before the build context is handed to Docker — and before the file is even counted against the deploy's file budget. |
| **What you see** | **Nothing, until the build breaks.** The strip itself is silent: no warning, no `vcs_filtered` entry, no line in the build log. The first sign is `BUILD_FAILED` on the `copy-source` step, with a buildkit message ending `"/vendor": not found`. |
| **Why it exists** | The extractor enforces hard budget caps — 50 MB archive, 200 MB extracted, **1000 files and folders**, 10 path levels. The first three answer `ARCHIVE_TOO_LARGE` and name the largest file or the fullest folder. A Go `vendor/` or JS `node_modules/` tree routinely holds thousands of files and would pass the file cap before your real source was counted. Skipping them is what keeps ordinary projects under the cap. |
| **Matching** | Prefix match on path components: a directory at the archive root or nested at any depth (`svc/vendor/…`) is stripped. Near-misses are safe — `vendored/`, `mydist/`, `distribution/`, `src/dist.go` and `vendor.json` all survive. One sharp edge: a **regular file** named exactly `dist` or `vendor` (no extension) is also stripped, because the match is on the name, not on the entry type. |
| **Scope** | Global and constant. It does not vary by org, by plan or by instance — plan entitlements bound only app and database counts. There is no opt-out, no `.dibblakeep`, and `.dibblaignore` has no influence over it. |
| **Source of truth** | `app-hosting-service/deploy-api/internal/extractor/extractor.go`, `skippedDirs`. List as of **2026-08-23**; a test pins the exact contents, so it cannot change silently. |

**The two that actually bite: `vendor/` and `dist/`.** The CLI's own exclusion list already strips `.git` and `node_modules` before upload, so those never arrive either way and their absence surprises nobody. The other six are stripped **server-side only** — they leave your machine, and then vanish.

```dockerfile
# ✗ FAILS on the platform, builds fine locally.
#   BUILD_FAILED on step copy-source, ending: "/vendor": not found
COPY vendor/ ./vendor/
RUN go build -mod=vendor -o /app ./cmd/server

# ✓ Regenerate in the build instead.
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go build -o /app ./cmd/server
```

```dockerfile
# ✗ FAILS — dist/ was stripped from the upload.
COPY dist/ /usr/share/nginx/html

# ✓ Build it in a stage. COPY --from=<stage> reads from an earlier
#   build stage, NOT from the upload archive, so it is unaffected.
FROM node:20 AS build
COPY package*.json ./
RUN npm ci
COPY . .
RUN npm run build          # produces /app/dist inside the stage

FROM nginx:alpine
COPY --from=build /app/dist /usr/share/nginx/html
```

The same applies to Python (`pip install -r requirements.txt` rather than shipping `.venv/`) and to Next.js (`npm run build` rather than shipping `.next/`).

**Pre-deploy check:** `guardrails.md` Check 10 catches this before a deploy is attempted.

### Flags

| Item | Details |
|------|---------|
| **Usage** | `dibbla deploy [path]` |
| **Arguments** | `path` (optional) — directory to deploy; default `.` |
| **Flags** | `--alias`, `-a` — custom alias name (default: directory name) |
| | `--message`, `-m` — Deploy message, used verbatim as the VCS commit subject (local bare repo and GitHub mirror). Max 500 chars; API returns 400 if exceeded. **Agents must always pass this** — treat it like a git commit subject (imperative mood, ≤72 chars). |
|| | `--force`, `-f` — recreate the deployment after a successful build if the alias exists (brief restart; a failed build leaves the running app untouched) |
| | `--update`, `-u` — rolling update of existing deployment (zero downtime) |
| | `--env`, `-e` — env var `KEY=value` (repeatable). Values that are not secret only: a name that is one of the app's secrets (`ENV_SHADOWS_SECRET`) or a name or value that looks like a secret (`ENV_LOOKS_LIKE_SECRET`) is refused. On a first deploy the person sets the app's secrets beforehand — `dibbla secrets set NAME -d <alias>` works before the alias exists. |
| | `--env-file <path>` — bulk-load env vars from a `.env`-style file. The file is the base layer; `-e` flags override individual keys (file < `-e`, same precedence as `dibbla run`). Keep the file **outside** the deploy directory (a `.env` in the deploy root is a guardrail blocker). These become **plain env vars**: a file of keys and passwords belongs in `dibbla secrets import <file> -d <alias>` instead. |
| | `--allow-secret-env` — send env vars that look like secrets anyway, because they are not. Without it the server refuses them (`ENV_LOOKS_LIKE_SECRET`, exit non-zero, names the variables, never the values). It never covers a name that is one of the app's secrets (`ENV_SHADOWS_SECRET` — an env var of that name would replace the secret), and the server ignores it from an AI agent. **An agent does not pass this flag:** a value that looks like a secret goes in as a secret, entered by the person. |
| | `--cpu` — CPU request (e.g. `500m`) |
| | `--memory` — Memory request (e.g. `512Mi`) |
| | `--port` — Container port (e.g. `3000`) |
| | `--favicon` — Favicon URL (e.g. `https://example.com/favicon.ico`) |
| | `--app-users <choice>` — who can open the app (App users); sets the App type too. External: `anyone` (Anyone — no sign-in), `anyone_who_signs_in` (Anyone who signs in — whoever creates an account or signs in on the app's sign-in page gets in, as a Customer user; every plan, Hobby included), `invited_people_only` (Invited people only — people invited one by one by email, no teams). Internal: `everyone_in_the_organization` (Everyone in the organization), `teams_and_people` (Teams and people). A wrong value or a value for the other type is refused before anything is sent (exit 5). Cannot be combined with `--require-login` / `--access-policy`. External while the organization has turned off Allow external apps is refused (conflict); Internal on Hobby is refused with the plan (Business) |
| | `--app-type internal\|external` — App type. Internal: the organization's own tool — always sign-in, members only (Business). External: a service for the organization's customers; owners and admins always get in, others who sign in are Customer users. With `--app-users` it must match; alone it changes only the type |
| | `--require-login` — Require authentication to access the app (older; `--app-users` is the newer way) |
| | `--access-policy` — Access policy: `all_members` or `invite_only` (older; `--app-users` is the newer way) |
| | `--google-scopes` — Google OAuth scope URL (repeatable) |
| | `--target-env <name>` — Manifest env block to resolve (defaults to `prod` server-side). Only meaningful when a `dibbla.yaml` is at the deploy root. |
| | `--profile <name>` — Activate a manifest profile (repeatable). Skipped services appear in the deploy event stream. |
| | `--no-public` — Allow a deploy with no `public: true` service (worker- or cron-only deploy). |
| **Note** | `--force` and `--update` are mutually exclusive |
| | `--starting-version <commit>` — the version of the app's code this copy started from, 7–40 hex characters. For a CI job that deploys from its own checkout; refused if it is not the latest version. Pass the version of that job's **last successful deploy** (`commit_sha` in its `--json` output). Looking up the latest version right before the deploy and passing that makes the check do nothing: it is a forced deploy that leaves no trace. GitHub as the code source is the better choice for CI. An agent never sets this flag itself. Not for linked folders pushed with git, whose history says it |
| | `--force-overwrite` — **DANGEROUS.** Deploys although someone deployed a newer version, and replaces their code. Shows who deployed what, asks for the app's name to be typed, needs a terminal, and is recorded in the app's version history. For a person, never for an agent. Not related to `--force` |
| **Starting version** | Dibbla refuses a deploy from a copy that is behind the app's latest version: exit `22`, nothing deployed, and a text saying who deployed, when and what to do. With `--json` the same as `api_error_code` + `message` + `latest_version` (`sha`, `author_name`, `author_email`, `deployed_at`). *Linked folder:* the git history says which version it started from. *Any other folder:* after a deploy the CLI remembers, on this computer, which version the folder became, and the next deploy is checked against it. The first deploy from such a folder to an app that already has a version asks "`<name>` deployed this app on `<date>`. Is your copy up to date?" and goes on only on yes; without a terminal it is refused. A new app has nothing to check. A platform without the check deploys as before |
| **Linked folder (git mode)** | In a folder linked to its app (`dibbla clone` / `dibbla link`; the deploy root is the repo root and a remote points at Dibbla) `deploy` is sugar for commit + push so the history stays one: everything tracked and untracked (`.gitignore` honoured) is committed with `-m` as the subject, `HEAD` is pushed to `main`, and the deploy the push started is followed to the end (same output and exit code as `dibbla deploy status --follow`). `-m` is required whenever there is something to commit. **`--update`** is the default and needs no flag: a push is always a rolling update. **`--force`** means *redeploy even though nothing changed*: with local `HEAD` = Dibbla's `main` the CLI otherwise says `Nothing new to deploy` (exit 0); `--force -m "redeploy: …"` records an empty commit and pushes it, so the redeploy is visible in the history. Dibbla's `main` ahead of the folder (an MCP patch, another machine) → refused as a starting version that is outdated (exit `22`, nothing deployed, the local change is already committed). Where the user may not push to the app, and with `--force-overwrite`, the folder is uploaded instead: nothing is committed, `.gitignore` still holds, and the flags below are allowed. `--alias` must name the linked app; `--env`, `--env-file`, `--cpu`, `--memory`, `--port`, `--favicon`, `--app-type`, `--app-users`, `--require-login`, `--access-policy`, `--google-scopes`, `--microsoft-scopes`, `--target-env`, `--profile`, `--no-public` are refused (the push deploys with the app's stored configuration — `dibbla apps update` or `dibbla.yaml`). A folder without git, a repo with only a GitHub remote, or a subdirectory of a linked repo takes the tarball path exactly as before. |

### Multi-service path vs single-Dockerfile path

`dibbla deploy` picks the path automatically:

- **Multi-service:** `dibbla.yaml` (or `dibbla.yml`) at the deploy root. The deploy-api parses + resolves the manifest, runs quota, builds every `build:` service in parallel, and applies the rendered K8s graph atomically (rollback-on-failure). The deploy event stream tags each event with the service name; the success response carries a `services:` map describing what got deployed.
- **Single-Dockerfile (legacy):** no manifest at the root. Behaves exactly as before: one `Dockerfile`, `--cpu` / `--memory` / `--port` flags shape the single container, response shape unchanged. Backward compatible byte-for-byte.

The two paths are mutually exclusive; the CLI fails fast (`MANIFEST_AMBIGUOUS`) if both `dibbla.yaml` and `dibbla.yml` are present.

For the manifest schema, env-aware fields, profiles, service discovery, NetworkPolicy, init containers, healthchecks, custom domains, cron jobs, and build-time secrets — see [manifest.md](manifest.md).

### Errors specific to manifest deploys

| Code | Meaning | Fix |
|---|---|---|
| `MANIFEST_AMBIGUOUS` | Both `dibbla.yaml` and `dibbla.yml` are present | Remove one |
| `MANIFEST_INVALID` | Schema violation | Read the `path:` and `detail:` in the response |
| `MANIFEST_UNSUPPORTED` | Reserved top-level key (`volumes`, `networks`, `secrets`, `cron`, `init`) | Use the per-service equivalent |
| `SERVICE_NAME_INVALID` | Service name fails regex `^[a-z][a-z0-9-]{0,29}$` or is reserved | Rename |
| `BUILD_CONTEXT_MISSING` / `DOCKERFILE_MISSING` | Path inside the archive is missing | Check `build.context` / `build.dockerfile` against the archive |
| `PUBLIC_SERVICE_MISSING` | No `public: true` service and `--no-public` not set | Mark a service `public: true` or pass `--no-public` |
| `PUBLIC_MISSING_PORT` | A `public: true` service has no `port:` | Add `port:` |
| `QUOTA_EXCEEDED` | Resolved set exceeds an org quota | Trim `replicas` / `cpu` / `memory` / `volumes`, or talk to the platform operator |
| `BUILD_FAILED` | A build step failed | Check the deploy event log; if it's a missing build secret, request it — `dibbla secrets request <NAME> -d <alias> --title "…"`, the person enters it on the linked page, `--status <id> --wait` — then deploy again |
| `REGISTRY_UNAVAILABLE` | Dibbla's container registry answered 5xx, ran out of disk or did not answer while the image was pushed (HTTP 503, exit `20`) | Platform fault: change nothing, the running app was not touched. Retry in a few minutes; escalate to Dibbla support if it persists |
| `BUILD_SERVICE_UNAVAILABLE` | Dibbla's build service (BuildKit) could not be reached (HTTP 503, exit `20`) | Same as `REGISTRY_UNAVAILABLE` |
| `DEPLOY_IN_PROGRESS` | Another deploy is in-flight for this alias — often one whose connection dropped and that still runs on the server | `dibbla deploy cancel <alias>`, then deploy again (`--force` cancels it for you) |
| `CONNECTION_LOST` | The CLI lost the deploy's stream before it finished (exit `21`). **Not a failed deploy**: it may still be running on the server and holds the app until it ends | `dibbla apps get <alias>` to see where it stands; `dibbla deploy cancel <alias>` to stop it |
| `ROLLOUT_STALLED` | A Deployment passed its progress deadline, or a stateful service's pod of the previous version is not ready and could not be replaced | Read the message; the deploy normally replaces such a pod itself (`rollout · replaced pod …`) |
| `PATCH_AMBIGUOUS` | `dibbla apps update --replicas N` against a multi-service deploy | Edit `dibbla.yaml` and redeploy with `--update` |
| `ALIAS_HOSTNAME_COLLISION` | Multi-public deploy would produce a hostname `<alias>-<service>.<base>` that another existing alias in the org owns | Rename either deploy |
| `ALIAS_EXISTS` | Alias is already in use; pass `--update` (rolling) or `--force` (recreate) | Pick the right mode |
| `STARTING_VERSION_OUTDATED` | Someone deployed after your copy was taken (exit `22`); nothing was deployed | `dibbla clone <app> --into <new folder>`, bring your changes over, test, ask the user, deploy from there. Do not retry; never `--force-overwrite` on your own |
| `STARTING_VERSION_UNKNOWN` | First deploy from a folder Dibbla does not know, to an app that already has a version, and nobody confirmed that the copy is up to date (exit `22`) | Same as `STARTING_VERSION_OUTDATED`. If the message says the check itself failed, try again |
| `FORCE_OVERWRITE_NOT_CONFIRMED` | `--force-overwrite` without a terminal, or the typed name did not match (exit `22`) | Get the latest version instead, as above |
| `RESERVED_ALIAS` | The chosen alias matches a platform-reserved name | Rename |
| `DEPENDS_ON_UNKNOWN` | `depends_on:` references a non-existent service | Fix the service name reference |
| `VOLUME_UNSUPPORTED` | Top-level `volumes:` block is reserved for a future schema version | Use per-service `volumes:` instead |
| `IMAGE_REGISTRY_DENIED` | `image:` references a registry not on the platform's allowlist | Pull from an allowlisted registry, or push to the org's registry |
| `INVALID_HEALTHCHECK` / `MISSING_HEALTHCHECK` | Healthcheck declaration violates the schema (multiple probes / missing required fields) | See manifest.md § 12 |
| `HEALTHCHECK_FAILED` / `HEALTHCHECK_TIMEOUT` | Probe didn't pass at deploy time | Check pod logs; relax `failure_threshold` / `initial_delay_seconds` for slow boots |
| `SERVICE_NAME_TOO_LONG` | Computed K8s name `{alias}-{service}` exceeds 63 chars | Shorten the alias or service name |
| `PLAN_LIMIT_EXCEEDED` | The org is on Hobby and at its app or database limit (checked BEFORE any upload/build) — an at-limit org can always still redeploy its existing apps, and what already runs keeps running | Remove an app/database, or upgrade to Business: show the user the link the error names (`upgrade_url` in `--json`) — do not retry; the error's `Docs:` line links https://docs.dibbla.com/reference/plans. The message ends with `Or get the payment link right here: dibbla upgrade` (`upgrade_command` in `--json`): run [`dibbla upgrade`](#upgrade) to hand an owner/admin a Stripe Checkout link directly. Also refuses `git push` to main (same text on the `remote:` lines) |

**Secret-looking `environment:` (not an error, not fine either).** When a
`dibbla.yaml` `environment:` entry looks like a secret, a person's deploy goes
ahead and ends with an `env ·` line per entry — the variable and the reason,
never the value — and one line on how to move it (`env_warnings` in
`--json`). The entry is still a plain env var, readable by anyone who can read
the app's source. Tell the person; the fix is to remove the line, have them
enter a new value through `dibbla secrets request NAME -d <alias>`, and deploy
again (`dibbla env promote` refuses a `dibbla.yaml` entry — the next deploy
would put it back).

---

## clone / link

Connect a local folder to the Dibbla-managed git repo of a deployed app. Every `dibbla deploy` writes one commit to a platform-managed bare repo (subject = the deploy's `-m` message, `Deploy-Id:` trailer = the deployment). `clone` fetches that history so you — or a coding agent on a machine that has never seen the code — can pick up exactly what is running. Dibbla is the app's `origin`; the command **looks at the folder first and does what fits**, so never run `git clone` by hand and never answer `destination path '.' already exists` by working around it.

| Item | Details |
|------|---------|
| **Usage** | `dibbla clone <app> [--into <dir>]` or `dibbla link <app>` (= `clone --into .`, link the folder you are in). `<org>/<app>` is accepted; the org still comes from the active context. |
| **Flags** | `--into <dir>` — destination (default `./<app>`; `link` defaults to `.`). `--yes` / `-y` — link a folder that has its own git history without the prompt (agents: always pass it when you mean it). `--ref <sha>` — fresh clones only: commit to check out after cloning. |
| **Folder states** | *Empty or missing* → `git clone`; origin = Dibbla, `main` checked out. *Files but no `.git`* → without `--into` the app is cloned into `./<app>/` and the CLI says so; with `--into .` the folder is linked in place (files kept). *A repo with no commits* (Codex's `git init`) → remote added, `main` fetched and checked out; no git clone error. *A repo with its own history and no Dibbla remote* → the CLI explains that the files on disk are kept but the history starts over from Dibbla's `main`, asks for confirmation (`--yes` for agents), moves the old commits to a `pre-dibbla-<timestamp>` branch, and leaves `git status` showing disk vs Dibbla as changes to commit. Two histories are never merged. *Already linked to this app* → `git pull --ff-only`, "already linked — updated". `dibbla clone <app>` with no `--into` in a folder already linked to that app does the same. |
| **Existing `./<app>`** | If `./<app>` exists and is not a fresh clone target (files, or a repo), `clone` without `--into` refuses with a hint: `--into ./<app>` to link it in place, or `--into <other>`. Nothing is touched. |
| **Behavior** | 1. Requires a token (`dibbla login` or `DIBBLA_API_TOKEN`) and `git` on `PATH`. 2. Resolves the canonical clone URL with `GET /api/deploy/deployments/<app>/vcs/info`. 3. git authenticates through the `dibbla git-credential` helper that `dibbla login` registers for Dibbla's git host (`credential.https://<api-host>/git.helper`) — the token never lands in `.git/config`, the remote URL or `~/.git-credentials`, and `git pull`/`git fetch` in the folder use the same login. 4. If `origin` already points somewhere else (GitHub), Dibbla is added as remote `dibbla` and the CLI says so. |
| **After linking** | `dibbla status` in the folder shows the app, org, `N commit(s) ahead / behind Dibbla` and whether the commit the app runs is this folder's HEAD. |
| **Delivering changes** | `dibbla deploy -m "…"` from the folder: it commits, pushes to the app's `main` on Dibbla and follows the deploy. `git push origin main` does the same where you may push to the app; where you may not, the push is refused and `dibbla deploy` uploads the folder instead. Do not answer a refused push by proposing a GitHub/GitLab remote. Behind the latest version → refused either way; see `deploy` → Starting version. |
| **What is in the clone** | Exactly the files the deploy uploaded, minus the server-side VCS filter (`.env`, `.env.*`, `node_modules/`, `dist/`, `.venv/`, `.git/`, `*.pem`, `*.key`, plus anything in `.dibblaignore`). So: no secrets or env files — they live on the platform and are already attached to the app. No original git history either: the commits are Dibbla's deploy commits. |
| **What is NOT in the clone** | Anything that was never deployed: uncommitted or undeployed edits on the machine that last deployed, local branches, build outputs. |
| **Output** | `✅ Cloned to <dir>  (origin = Dibbla, main checked out)` / `✅ Linked <dir> to <app>  (remote origin = Dibbla, main tracks origin/main)` / `✅ <dir> is already linked to <app> — updated to Dibbla's main (git pull --ff-only).`, each followed by `latest: <short-sha>  <subject>`. A link also reports files checked out from Dibbla and the `pre-dibbla-*` branch when there was history. With no deploy-written commits yet: `⚠️ Nothing to clone: the app has no deploy-written commits yet.` (exit 0). |
| **Errors** | Not logged in → `API token is required. Run 'dibbla login' or set DIBBLA_API_TOKEN.` (exit 1). Token rejected → `Authentication failed. …` (401). `Access denied for organization <name> (<id>). If the app lives in another organization: dibbla org list, then dibbla org use <name>` (403) and `App not found in organization <name> (<id>) (or version control is not enabled for this environment). …` (404) — both name the org the CLI acted as, because a wrong org pin is the usual cause. Own history without `--yes` on a non-TTY → `not linked. Re-run with --yes to link without a prompt` (exit 1, nothing changed). Already linked but diverged → `git pull --ff-only failed`; see `dibbla status`. |
| **When to use** | The code is not on this machine and its only copy is what is deployed (an agent continues work from another laptop, a CI box or a sandbox); or the agent already made a folder/repo and the user says "work on <app> here". If the team already keeps the source on GitHub/GitLab, clone from there and use `dibbla clone` to inspect what is running — but never set up GitHub just to save or share a Dibbla app. |

**Version control API** (same data, for scripting): `GET /api/deploy/deployments/<app>/vcs/info`, `…/vcs/commits?limit=<n>&before=<sha>` (newest first, `deploy_id` per commit), `…/vcs/commits/<sha>` (file list at that tree). `Authorization: Bearer $DIBBLA_API_TOKEN`. Prefer `dibbla clone` over a hand-written `git clone` — it resolves the URL via `/vcs/info`, so it keeps working if the git host moves.

---

## export

Take everything an app keeps on Dibbla with you, in formats other tools read. One directory, no lock-in: a git repository, pg_dump archives, plain files per bucket object, dotenv files, the app's own `dibbla.yaml`, and a docker compose sketch that runs them together. This is the Data Act exit path (`dibbla-docs` → "Moving away from Dibbla"); it is also a fine offline backup.

| Item | Details |
|------|---------|
| **Usage** | `dibbla export <alias> [--out <dir>]` |
| **Flags** | `--out`, `-o` — destination (default `./<alias>-export`); must not exist or be empty — nothing is ever overwritten. `--include-secrets` and `--yes` were removed: secret values cannot be exported (a secret is write-only on Dibbla). Both are still accepted, hidden, so an old script hears why — `--include-secrets` is refused with exit 5 before anything is written, `--yes` does nothing. |
| **Layout** | `source/` — git clone of the app's Dibbla repo (every deploy is a commit; latest SHA in the summary). `dibbla.yaml` — copied from the source when it has one, else generated from the deployed configuration (`dibbla-export.json` says which). `databases/<name>.dump` — one pg_dump custom archive per managed database bound to this app (`pg_restore`). `buckets/<name>/` — every object of each bucket bound to this app, the key as the relative path. `env/app.env` — the environment the container sees, resolved global < app; `env/<service>.env` — the per-service secrets (by name) where a service has its own. `docker-compose.yml` + `compose/restore-databases.sh` — the local run. `README.md` — what is here, how to start it, how to move each piece elsewhere. `dibbla-export.json` — machine-readable inventory (format `dibbla-export/v1`): every file, size, commit, variable **names** and sources, warnings. |
| **Env files** | Variables (inline, from `dibbla.yaml` / `-e`) keep their values. Secrets are listed by name only — `# <scope> secret; value not exported` over a blank `NAME=` — because Dibbla never hands out a secret's value; the README says secret values are not part of an export. Platform-generated names (`DATABASE_URL_*`, `STORAGE_*`, `DIBBLA_*`) stay commented out — they point at Dibbla; the compose file sets local replacements (`postgres://postgres:postgres@postgres:5432/<db>?sslmode=disable`, `http://minio:9000` with `minioadmin`/`minioadmin`, `DIBBLA_SVC_<NAME>_HOST/PORT/URL` as compose DNS). |
| **Behavior** | Requires a token and `git` on `PATH`. 1. `GET /deployments/<alias>` (404 → exit 4, "check `dibbla apps list`"). 2. Source via `/vcs/info` and the credential helper; no version control → recorded as `source_unavailable`, not an error. 3. `GET /databases/info` and `GET /buckets/info`, filtered on `deployment_alias`; dumps via `GET /databases/<name>/dump`, objects via `GET /buckets/<name>/objects` (paginated) and `…/objects/<key>`. 4. `GET /deployments/<alias>/env` (needs the deploy roles, like `env pull`). A key that cannot be a file path (`..` segments) is skipped and named in `skipped_keys` and the README. On any failure the partial directory is left for inspection and named on stderr. |
| **Run it** | `cd <dir> && docker compose up --build`. Postgres (`pgvector/pgvector:pg17`, since Dibbla databases carry the vector extension) restores every dump on the first start of the `pgdata` volume; `minio-seed` mirrors `buckets/` on every start; public services are published from `localhost:8080` upwards in name order. Not there: login and `X-User-*` headers, custom domains/TLS, scheduled jobs. |
| **Output** | `📦 Exporting <alias> → <dir>`, a line per database/bucket/env file, then `✅ Exported <alias> to <abs dir>` with `source: source (<sha>)` (or `not exported — <reason>`), counts, a line saying secret values are not part of an export (`env/` lists the names), warnings, and the compose one-liner. Exit 0. |
| **Errors** | Invalid alias → exit 5. `<dir> exists and is not empty` → exit 1 (pick another `--out`). `--include-secrets` → `secret values cannot be exported` exit 5, nothing written. Transport errors follow the ladder (401 → 3, 403 → 4 with the org named, 404 → 4). |
| **When to use** | The user is leaving Dibbla, wants to run the app somewhere else, or wants a complete offline copy including data. For code alone, `dibbla clone`; for the environment alone, `dibbla env pull`; for one database, `dibbla db dump`. Never run it "to have a look" at a database — `apps get`, `db list` and the console answer questions without moving the customer's data around. |

---

## manifest

Local-only schema validation for `dibbla.yaml`. No server roundtrip; useful in CI, pre-commit hooks, and editor integrations.

### manifest validate

| Item | Details |
|------|---------|
| **Usage** | `dibbla manifest validate [path]` |
| **Arguments** | `path` (optional) — path to a directory (looks for `dibbla.yaml` / `dibbla.yml`) or a manifest file directly. Defaults to `.`. |
| **Flags** | `--target-env <name>` — informational; resolution runs server-side. |
| | `--profile <name>` — repeatable; informational. |
| | `--no-public` — informational; the local check accepts both. |
| | `--json` — emit a structured JSON report instead of human text. |
| **Exit codes** | `0` valid (or no manifest — legacy single-Dockerfile path); `1` invalid (first error printed). |
| **Local coverage** | Schema version, service-name regex + reserved names, build/image XOR, image-must-have-tag, port range, ambiguous yaml/yml. |
| **NOT covered locally** | Env-aware resolution, quota, multi-public, cross-service references, cycle detection. Use `dibbla preview` for those. |

**Examples:**
```bash
dibbla manifest validate                 # validate ./dibbla.yaml
dibbla manifest validate ./myapp         # validate ./myapp/dibbla.yaml
dibbla manifest validate ./dibbla.yaml   # validate the file directly
dibbla manifest validate --json          # machine-readable
```

---

## preview

Server-authoritative dry run. Uploads the archive, lets the server resolve the manifest + run quota, returns the resolved shape — no build, no apply, no deploy slot consumed.

| Item | Details |
|------|---------|
| **Usage** | `dibbla preview [path]` |
| **Arguments** | `path` (optional) — directory; default `.` |
| **Flags** | `-a`, `--alias <name>` — override directory-name alias. |
| | `--target-env <name>` — manifest env (defaults to `prod` server-side). |
| | `--profile <name>` — repeatable manifest profile. |
| | `--no-public` — allow worker- or cron-only deploys. |
| | `--port <N>` — forwarded as `port` field; used by the no-manifest synthesizer. |
| | `--json` — emit raw `PreviewResponse` JSON. |
| **Exit codes** | `0` valid; `1` invalid (errors printed) or HTTP/transport failure. |
| **Output** | Active services + replica counts, public service name, env-aware-resolved values, skipped services with reason, quota-check result. |

**Examples:**
```bash
dibbla preview                                          # ./, env=prod
dibbla preview ./myapp --target-env staging
dibbla preview --profile mailcatcher --profile metrics
dibbla preview --no-public                              # cron-only deploy is OK
dibbla preview --json | jq '.active_services'
```

---

## apps

### apps list

| Item | Details |
|------|---------|
| **Usage** | `dibbla apps list [--json]` |
| **Output** | First a line naming where it looked: `Showing apps in Fernwood Labs (context prod, https://api.dibbla.com).` — the organization's name (its id when only `--org`/`DIBBLA_ORG_ID` gave one and the name cannot be looked up; `your account's default organization` when none is selected), the context, the server, and any override in play (`org from --org`, `org from DIBBLA_ORG_ID`, `context from --context`, `context from DIBBLA_CONTEXT`, `token from DIBBLA_API_TOKEN`). An empty list says `No applications in <org> yet.` Both end with `Not finding the app you're looking for? It may be in another organization or context:` and `dibbla org list · dibbla apps list --org <id> · dibbla context list`. `--json` carries none of this. Then the table: ALIAS, NAME, URL, STATUS, LAST DEPLOYED, APP USERS. APP USERS is the App type and who can open the app, e.g. `External · Anyone who signs in`, `Internal · Teams and people`; an app whose settings are none of the five App users choices (an approved email domain, say) shows its type and its sign-in setting instead (`Internal · sign-in required (email_domain)`). `--json` prints the server's document verbatim, with `app_type` and `app_users` (absent for such an app) on each app |

### apps update

| Item | Details |
|------|---------|
| **Usage** | `dibbla apps update <alias>` |
| **Arguments** | `alias` (required) — deployment alias |
| **Flags** | `--env`, `-e` — env var `KEY=value` (repeatable). Values that are not secret only — checked as on `deploy`; a secret gets a new value through `dibbla secrets request NAME -d <alias>`, and a plain env var that should be a secret through `dibbla env promote NAME -d <alias>` |
| | `--env-file <path>` — bulk-load env vars from a `.env`-style file (base layer; `-e` overrides individual keys, file < `-e`) |
| | `--allow-secret-env` — as on `deploy`: send changed env vars that look like secrets anyway. Only the keys the update changes are checked. A person's flag; an agent never passes it. |
| | `--replicas` — desired replica count |
| | `--cpu` — CPU request/limit (e.g. `500m`, `1`) |
| | `--memory` — Memory request/limit (e.g. `256Mi`, `512Mi`) |
| | `--port` — Container port (1–65535) |
| | `--favicon` — Favicon URL (use `""` to clear) |
| | `--app-users <choice>` — who can open the app (App users); sets the App type too. External: `anyone` (Anyone — no sign-in), `anyone_who_signs_in` (Anyone who signs in — whoever creates an account or signs in on the app's sign-in page gets in, as a Customer user; every plan, Hobby included), `invited_people_only` (Invited people only — people invited one by one by email, no teams). Internal: `everyone_in_the_organization` (Everyone in the organization), `teams_and_people` (Teams and people). A wrong value or a value for the other type is refused before anything is sent (exit 5). Cannot be combined with `--require-login` / `--access-policy`. External while the organization has turned off Allow external apps is refused (conflict); Internal on Hobby is refused with the plan (Business) |
| | `--app-type internal\|external` — App type. Internal: the organization's own tool — always sign-in, members only (Business). External: a service for the organization's customers; owners and admins always get in, others who sign in are Customer users. With `--app-users` it must match; alone it changes only the type |
| | `--require-login` — Require login: `true` or `false` (older; `--app-users` is the newer way) |
| | `--access-policy` — Access policy: `all_members`, `invite_only`, or `""` to clear (older; `--app-users` is the newer way) |
| | `--google-scopes` — Google OAuth scope URL (repeatable, use `""` to clear) |
| | `--name "<app name>"` / `--name ""` — app name (removes it with `""`); `--icon <file>` / `--remove-icon` — app icon |
| | Sign-in appearance — how a login-protected app's sign-in page looks; each flag changes one field, `""` sets it back to the default: `--login-title` (≤ 80 chars), `--login-welcome` (≤ 200 chars), `--login-primary-color`, `--login-background-color`, `--login-text-color` (`"#RRGGBB"`, quoted), `--login-button-style` (`rounded`, `square`, `pill`), `--login-terms-url`, `--login-privacy-url` (`https://`), `--login-language` (`en` or `sv`: the sign-in pages and the account mails in English, the default, or Swedish; the app's own title, welcome text and mail texts stay as written). `--login-reset` sets every field back to the default except those `dibbla.yaml` sets. Text must reach 4.5:1 contrast against the background, so change `--login-background-color` and `--login-text-color` together; the main button's text turns black or white by itself. A refused value names the flag and why and changes nothing (exit 5); a field `dibbla.yaml` (`login:`) sets can only be changed there (exit 6). `dibbla apps get` shows it under `Sign-in:` |
| | The app's own mail texts — the account mails the app's sign-in sends: `verify` (confirm the address after signing up), `existing` (someone signed up with an address that already has an account), `reset` (forgot password). `--login-email-<mail>-subject` (one line, ≤ 120 chars, `{app_name}` only) and `--login-email-<mail>-body` (plain text, ≤ 2000 chars, never HTML; **must contain `{link}`** — on a line of its own it becomes the mail's button; may use `{app_name}`, plus `{expires_at}` for verify/reset or `{sign_in_methods}` for existing). Pass line breaks with `$'…\n\n{link}'`. `""` puts a part back to the mail's standard words; `--login-reset` resets the mail texts too. Every wrong text is named at once with its flag and reason (exit 5); a text `dibbla.yaml` sets under `login.email` names the path to change there (exit 6). Example: `dibbla apps update shop --login-email-verify-subject "Welcome to {app_name}" --login-email-verify-body $'Confirm your address to get started.\n\n{link}'` |
| **Rule** | At least one of: `--name`, `--icon`, `--remove-icon`, a `--login-*` flag, `--login-reset`, `--env`, `--env-file`, `--replicas`, `--cpu`, `--memory`, `--port`, `--favicon`, `--app-type`, `--app-users`, `--require-login`, `--access-policy`, `--google-scopes` required |

### apps delete

| Item | Details |
|------|---------|
| **Usage** | `dibbla apps delete <alias>` |
| **Arguments** | `alias` (required) |
| **Flags** | `--yes`, `-y` — skip confirmation |
| **Non-interactive** | Without a terminal on stdin and without `--yes`, the command refuses with exit 5 and makes zero requests, rather than printing `Deletion cancelled.` and exiting 0. Always pass `--yes` from scripts, CI and coding agents. |

### apps restart

Trigger a K8s rolling restart of one service in a multi-service deployment. Idempotent — calling twice in a row produces two pod rollouts. For single-service / legacy deployments, the conventional service name is `app`.

| Item | Details |
|------|---------|
| **Usage** | `dibbla apps restart <alias> --service <name>` |
| **Arguments** | `alias` (required) — deployment alias |
| **Flags** | `-s`, `--service <name>` (required) — service to restart; regex `^[a-z][a-z0-9-]{0,29}$` |
| | `-q`, `--quiet` — print only the alias on success (script-friendly) |
| | `--json` — print the JSON response body |
| **Output** | Default: `✓ rolling restart triggered for <alias>/<service>`. JSON: full response. |
| **Errors** | `404` (service not found) prints a hint naming the organization, context and server it looked in, and `dibbla org list · dibbla apps list --org <id> · dibbla context list`. `SERVICE_NAME_INVALID` is caught locally before the HTTP call. |

**Examples:**
```bash
dibbla apps restart myapp --service worker
dibbla apps restart myapp -s web --quiet
dibbla apps restart myapp -s redis --json
```

### apps releases

List the app's saved releases: one immutable image per successful deploy (`dep_…` id), newest first.

| Item | Details |
|------|---------|
| **Usage** | `dibbla apps releases <alias>` |
| **Arguments** | `alias` (required) — deployment alias |
| **Flags** | `--json` — print the raw API document verbatim |
| **Output** | Table: `RELEASE`, `DEPLOYED`, `DIGEST` (12 hex), `STATE` (`running`, `available`, `gone`; `+config` when port/env/resources are saved), `AUTHOR`. Ends with the rollback commands. A missing deployment is called out with the `--to <dep-id>` recreate hint. |
| **Errors** | `404 NOT_FOUND` — neither a deployment nor a saved release exists for the alias in your organization |
| **Exit codes** | `0` ok · `4` not found · `5` bad alias (no request made) · `3` auth · `1` other |

**Examples:**
```bash
dibbla apps releases myapp
dibbla apps releases myapp --json | jq '.previous_deployment_id'
```

### apps top

What each pod of an app uses of CPU and memory **right now**, next to its request (what is reserved for it) and limit (the most it may use). The numbers to size `cpu` and `memory` on, instead of guessing or copying someone else's values.

| Item | Details |
|------|---------|
| **Usage** | `dibbla apps top <alias> [--json]` |
| **Arguments** | `alias` (required) — deployment alias |
| **Flags** | `--json` — print the raw API document verbatim |
| **Output** | One row per pod: `SERVICE`, `POD`, `AGE`, then CPU (`CPU` used, `REQ`, `LIM`, `%REQ`) and memory (`MEM` used, `REQ`, `LIM`, `%REQ`, `%LIM`). CPU in millicores (`1000m` = one core). `-` = not set (no limit). `?` = no usage reading. `START-UP` marks a pod whose container started under 5 minutes ago. |
| **Errors** | `404 NOT_FOUND` — no such app in your organization |
| **Exit codes** | `0` ok · `4` not found · `5` bad alias (no request made) · `3` auth · `1` other |

**How to read it:**

- **`%REQ` far below 100 on a steady pod** — the service reserves capacity it does not use (e.g. `11m` used of `1000m` = `1.1%`). Lower `cpu` / `memory`; the reservation counts against the plan and against what the cluster can schedule, the usage does not.
- **`%REQ` above 100** — it uses more than it reserves (allowed up to the limit).
- **Memory `%LIM` near 100** — risk of out-of-memory kills. Raise `memory`.
- **`START-UP`** — the reading still includes the boot cost and is **not** steady state. A service can use several times its steady CPU while it starts. Read again after 5 minutes before sizing on it.
- It is one reading (the cluster's average over its last ~15–30 s), **no history**: a peak that happened an hour ago is not visible. If the cluster's metrics are unavailable the command still prints requests and limits and says usage is unavailable.

**Examples:**
```bash
dibbla apps top myapp
dibbla apps top myapp --json | jq '.pods[] | {service, cpu: .cpu.usage, req: .cpu.request}'
```

### apps rollback

Switch the app to an earlier release's image **without a build**: a rolling update to an image that is already in the registry. Works while BuildKit or registry writes are broken. Env, resources and login gate are inherited from the running app; secrets are untouched. With the deployment missing (a `--force` deploy removed it and the build failed) the deployment is recreated from the release's image with the saved configuration.

| Item | Details |
|------|---------|
| **Usage** | `dibbla apps rollback <alias> [--to <dep-id>] [-y] [--json]` |
| **Arguments** | `alias` (required) — deployment alias |
| **Flags** | `--to <dep-id>` — release to roll back to; default: the previous release (newest not running) |
| | `-y`, `--yes` — skip the confirmation prompt |
| | `--json` — print the JSON response body verbatim |
| **Output** | `✅ <alias> rolled back to <dep-id> (no build)` with the previous release and the image; `recreated from release <dep-id>` when the deployment was rebuilt; `already runs <dep-id>` when `--to` names the running release. |
| **Errors** | `RELEASE_GONE` (410) — swept by retention; the message lists the releases still available. `RELEASE_NOT_FOUND` (404) — not a release of this app / no previous release. `RELEASE_CONFIG_UNKNOWN` (409) — deployment gone and no saved config: `dibbla deploy`. `ROLLBACK_UNSUPPORTED` (409) — multi-service or stateful app: redeploy the earlier source. |
| **Exit codes** | `0` ok · `4` not found · `5` bad alias / bad `--to` / no terminal without `-y` (no request made) · `6` conflict · `1` other (incl. 410) |
| **Rule** | The image is verified in the registry before the running app is touched — a failed rollback leaves the app as it was. |
| **Non-interactive** | Pass `-y`; without a terminal the confirmation cannot be shown and the command refuses with exit 5. |

**Examples:**
```bash
dibbla apps rollback myapp -y                   # previous release
dibbla apps rollback myapp --to dep_k3f9a -y    # a specific release
dibbla apps rollback myapp --json -y
```

### apps get

In an interactive terminal, a Gardener tip may follow the card. Use `--quiet`
to skip it once. See [Security scan findings](#complete-security-scan-findings)
for the shared limit and how to stop tips permanently.

Show one deployment's record — the app's card, as the console and the connector's app card show it. `dibbla apps card <alias>` is an alias of the same command. This is also the command `logs --pod-stream` 404s point at ("check `dibbla apps get <alias>`") to see which services exist.

| Item | Details |
|------|---------|
| **Usage** | `dibbla apps get <alias>` / `dibbla apps card <alias>` |
| **Arguments** | `alias` (required) — regex `^[a-z][a-z0-9-]{2,62}[a-z0-9]$`, validated locally (zero requests on failure, exit 5) |
| **Flags** | `--json` — print the raw API document verbatim. `--review` — print the REVIEW.md the running app was deployed with, and nothing else (exit 1 when there is none) |
| **Output** | Default: URL, status, deployed/updated times, the commit the app runs (`Commit:`), replicas, size, health, `App users: External · Anyone who signs in` (an app whose settings are none of the five choices shows `App type:` and the older `Login:` line instead; `--json` carries `app_type` and `app_users`), then a **Security** section: `Review:` the guardrails status (OK / warnings / blockers found / none) with **the version it was written for** and when, plus a warning when the running version is newer than the review; `Scan:` the build-time scan's findings (leaked secrets, then critical/high/medium/low) with when the finding set last changed; `Agent:` whether maintenance is on and whether anything has changed since it last looked, its last run, and proposals waiting for a decision. For multi-service apps a per-service breakdown with ready/replica counts and a `stateful` marker. When the app's `main` is ahead of the running commit (a `git push` whose deploy failed or is still building), a `Main: <sha> — NOT running` block follows with the failure (`BUILD_FAILED — …`) and the `dibbla deploy status <id>` to read; the fix is a new commit, never a rewind |
| **Errors** | `404` exit 4 with a hint naming the organization, context and server it looked in, and pointing at `dibbla org list`, `--org <id>` and `dibbla context list` (the app may be in another organization or context); `401/403` exit 3 |
| **Notes** | The Security section is absent on a server that predates it (it is not "no review"). "Nothing has changed since the agent last looked" means neither the running version nor the scan's finding set is newer than the last maintenance run. Findings **per severity and per package** are in `--json` under `security.scan` only as a tally; read the complete list with `dibbla apps findings <alias> --all --json` |

**Examples:**
```bash
dibbla apps get myapp
dibbla apps card myapp                       # same thing
dibbla apps get myapp --review               # the deployed REVIEW.md
dibbla apps get myapp --json | jq '.security'
dibbla apps get myapp --json | jq '.services[].name'
```

---

## apps checks

Inspect and run an app's application checks (`dibbla-checks.yaml`). Alias is always positional; the check id is always a `--check` flag (same shape as `apps restart <alias> --service <name>`).

These commands **operate** checks; they do not author them. For the file's schema — the four kinds, the `identity_grant` rule that `click`/`fill` depend on, `judge.output` as a type declaration, `secret_ref`, and why this is not a `healthcheck:` — see [manifest.md § 22](manifest.md). For what the platform does with the file at runtime (snapshot promotion, the two enablement switches, `nightly` jitter, isolation, result codes, the four notification events, emergency disable) see [platform.md § 8.7](platform.md).

**Exit codes are the product outcome, not just success/failure** — `run` exits 0 pass, 8 fail, 9 error, 10 indeterminate, 12 canceled, 13 skipped_concurrent, so CI gates on the code without scraping output. Transport failures keep the CLI-wide ladder: 3 auth/permission, 4 not found, 5 request validation, 6 conflict, 7 timeout, 1 unexpected. A check that *finds* a problem (exit 8) is the check working, not the command failing.

### apps checks list

| Item | Details |
|------|---------|
| **Usage** | `dibbla apps checks list <alias>` |
| **Flags** | `--json` — print the raw API document (one JSON document) |
| **Output** | Runtime enabled state, config revision, one table row per definition (ID, KIND, SCHEDULE, CLASSIFICATION, ENABLED, NAME) |
| **Notes** | `configured: false` (org enabled, no dibbla-checks.yaml) is exit 0 — "no checks" is an answer. Org capability disabled is a 404 (exit 4) with code `APPLICATION_CHECKS_DISABLED` |

### apps checks run

| Item | Details |
|------|---------|
| **Usage** | `dibbla apps checks run <alias>` |
| **Arguments** | `alias` (required) |
| **Flags** | `--check <id>` — run only this check (default all); regex `^[a-z][a-z0-9-]{0,62}$`, validated locally (exit 5, zero requests) |
| | `--async` \| `--follow` — return once accepted, or poll and stream. Mutually exclusive |
| | `-q`, `--quiet` \| `--json` — mutually exclusive |
| **Output** | Default: polls to terminal, prints `✅ pass — execution acx_…` (or the matching outcome), terminal code, duration. `--quiet`: `<execution-id> [outcome]`. `--json` (sync): one document with `outcome` + `exit_code` + the final `execution`. `--async --json`: the parent execution object as answered by the run endpoint. `--follow --json`: NDJSON — one `execution_created` line, one `execution_status` line per status change, exactly one terminal `summary` line carrying `outcome` and `exit_code` |
| **Errors** | Product outcomes per the table above; transport ladder otherwise; poll timeout exits 7 and names the execution id (it keeps running server-side) |

**Examples:**
```bash
dibbla apps checks run myapp --check home-page        # exit 0 = pass, 8 = fail
dibbla apps checks run myapp --async --quiet          # prints the execution id
dibbla apps checks run myapp --follow --json | jq -c 'select(.type=="summary")'
```

### apps checks history

| Item | Details |
|------|---------|
| **Usage** | `dibbla apps checks history <alias>` |
| **Flags** | `--check <id>` — one check's page (default: every configured check, merged newest-first) |
| | `--since <duration>` — client-side window filter, e.g. `24h` |
| | `--limit <N>` — client-side cap; also sent as the server-side page size |
| | `--json` — one JSON document. With `--check`: the server page verbatim (`runs` + `next_cursor`). Without: the CLI's own envelope (`schema_version`, `deployment_alias`, `runs`) around **the server's own run documents**, key for key — the envelope differs because N pages cannot share one `next_cursor`, the runs do not differ. **First release after `v1.2.65`**; on `v1.2.65` and earlier the merged path re-serialised through a smaller struct, silently dropping `execution_id`, `transport_status`, `assertion_status`, `check_fingerprint`, `evidence_refs`, `evidence_gaps` and inventing `finished_at: 0001-01-01` / `duration_ms: 0` for unfinished runs. Tell the user to check `dibbla --version`, and on the older build to use `--check` per check when they need every field |
| **Output** | Default: table of STARTED, CHECK, OUTCOME, CODE, SUMMARY (typed result documents — stable `code`, bounded prose `summary`) |

### apps checks enable / disable

| Item | Details |
|------|---------|
| **Usage** | `dibbla apps checks enable <alias>` / `dibbla apps checks disable <alias>` |
| **Flags** | `-y`, `--yes` — skip confirmation. `--check` — **rejected** (exit 5, zero requests): enablement is app-wide until the API grows per-check enablement |
| **Requires** | owner/admin. Enable also requires configured checks (a 400 with the server's code otherwise, exit 5) |
| **Output** | `✓ application checks enabled for <alias> (settings version N)` |
| **Errors** | Version conflict on concurrent edits is 409 → exit 6 |
| **Non-interactive** | Without a terminal on stdin and without `--yes`, the command **refuses**: exit 5, zero requests, message naming `--yes`. It does not silently cancel — a script that was never asked must not be told the work succeeded. Scripts, CI and coding agents should always pass `--yes`. |

---

## apps maintenance

Read Gardener status and manage maintenance for one app. Use `--app` with `ask`. Other subcommands take a positional alias. The runtime model is
[platform.md § 8.8](platform.md).

**Exit codes are the product outcome.** `run` exits 0 for
found_nothing/proposed/budget_exhausted/skipped/cancelled, 11 for
finding_recorded, 1 for run_error/assessment_blocked/unknown_outcome. Transport
keeps 3 auth, 4 not found (`MAINTENANCE_AGENT_NOT_FOUND` included — not "unknown
alias"), 5 validation, 6 conflict, 7 timeout.

### apps maintenance ask

Use `dibbla apps maintenance ask "How are my apps?"` for an overview or
`dibbla apps maintenance ask "Any recent errors?" --app myapp` for one app.
Owners, admins and developers can ask about accessible apps with Gardener on.
Send only the question. Gardener looks things up itself and suggests next
steps, but changes nothing: a suggested change comes with a link to confirm
it in Dibbla. Pass the link on. Never claim the change was made.
Allow up to three minutes for Gardener to finish its lookups and answer.
If `limit` is true, tell the person what Gardener could check and ask a
narrower follow-up in the same conversation.

- **Follow-ups.** Send only the new question with
  `--conversation <conversation_id>` and keep the same `--app` if used.
  Plain output prints the follow-up command on stderr. Gardener remembers
  recent messages for 30 days after the last question. An expired or
  unknown ID exits 4 with "no longer available". Omit `--conversation`
  to start a new conversation.
- Plain output contains the complete answer. `--json` prints one object with
  `conversation_id`, `channel`, `apps`, optional `app`, `details`, `text`,
  `stop_reason` and `limit` (true when Gardener stopped at the limit for one
  answer and says so). `details.lookups` lists what Gardener looked up. Read `details.observations` for status and visits over the last
  seven full UTC days. Check `complete_days`. A null total means unavailable.
- `--quiet` suppresses the answer. Choose either `--quiet` or `--json`.
  Scripts and CI never need to respond to a prompt. Errors go to stderr.
- Only exit 0 means success. Exit 1 covers incomplete replies, 3 sign-in or
  permission, 4 unavailable selection, 5 invalid input, 6 rate limit,
  7 timeout and 130 interruption. Do not retry with a broader selection.
- Ten questions per person per rolling minute are shared by CLI, API and
  connector. On exit 6 wait for the displayed delay before retrying.

### apps maintenance status

| Item | Details |
|------|---------|
| **Usage** | `dibbla apps maintenance status <alias>` |
| **Flags** | `--json` — print the raw API document (unknown fields preserved) |
| **Quiet mode** | `--quiet` suppresses standard output. Checking status never prompts or makes a purchase. |
| **Output** | Effective settings and last run. When present, `gardener` explains Maintenance and Support (AI) and gives `status` (off, on or ending), `active_until` for the final paid day, `offer`, `price_line` and `confirm_url` where available. |
| **Price** | Use the returned monthly price per app including VAT and AI inference. For `included` there is no extra charge. Never guess a missing price or link. |
| **Confirmation** | An owner or admin confirms in Dibbla. Opening the link or cancelling changes nothing. |

### apps maintenance enable / disable

| Item | Details |
|------|---------|
| **Usage** | `dibbla apps maintenance enable <alias>` / `dibbla apps maintenance disable <alias>` |
| **Flags** | `-y`, `--yes` — skip confirmation. `--json` — raw acknowledgement |
| **Requires** | owner/admin. The write carries the server's `app_version` |
| **Errors** | Gardener requires personal confirmation in Dibbla. Stop on `CONFIRMATION_REQUIRED`. Maintenance unavailable → 404 `MAINTENANCE_AGENT_NOT_FOUND` exit 4. Concurrent edit → 409 exit 6 |
| **Non-interactive** | Without a TTY and without `--yes`: exit 5, zero requests |

### apps maintenance run

| Item | Details |
|------|---------|
| **Usage** | `dibbla apps maintenance run <alias>` |
| **Flags** | `--async` \| `--follow` — mutually exclusive. `-q`/`--quiet` \| `--json` — mutually exclusive. `--mode nightly\|check-triage` (default nightly). `--check-run <id>` required for check-triage, rejected on nightly. `--idempotency-key <key>` — reuse to replay the same execution |
| **Output** | Default: poll to terminal, print outcome + summary/fingerprint/proposal. `--follow --json`: NDJSON with `execution_created`, `execution_status` lines, exactly one terminal `summary` carrying `outcome` + `exit_code`. Sync `--json`: one document with those fields next to `execution` |
| **Replay** | Same key → `replayed: true`, original execution_id, no second spend |

**Examples:**
```bash
dibbla apps maintenance run myapp --follow --json | jq -c 'select(.type=="summary")'
dibbla apps maintenance run myapp --async --idempotency-key nightly-2026-09-01
```

### apps maintenance runs

| Item | Details |
|------|---------|
| **Usage** | `dibbla apps maintenance runs <alias>` |
| **Flags** | `--limit <N>` 1–100 (default 25; out of range exit 5). `--json` — raw API page |

---

## apps proposals

Review and decide deployment proposals. Approval eligibility is **never**
derived by the CLI: `show` renders the API `decision` object;
approve/deny/retry use the server's decision rules.

**Gardener.** List pending changes, then use `show --diff` to explain the
specific change, impact and any stated cost. Give the person the review link
from the result. Only an eligible owner or admin other than the author can
decide. Never run approval, denial or retry on their behalf. Opening the
link records nothing. Read the proposal again before reporting a decision.
A queued change is approved and still awaits deployment.

A person using their own interactive terminal can run approve or deny,
review the full comparison and type the action and proposal ID. Enter
cancels. CI, piped input, `--yes`, `--quiet` and `--json` cannot confirm a
Gardener proposal (exit 5). If the comparison is incomplete, use Dibbla.

### apps proposals list

| Item | Details |
|------|---------|
| **Usage** | `dibbla apps proposals list <alias>` |
| **Flags** | `--pending` selects ready proposals. `--json` returns the document. `--quiet` prints only IDs. |
| **Notes** | Empty queue is exit 0 |

### apps proposals show

| Item | Details |
|------|---------|
| **Usage** | `dibbla apps proposals show <alias> <proposal-id>` |
| **Flags** | `--diff` — include the exact server-generated diff and evidence. `--json` or `--quiet` for the ID alone |
| **JSON** | `--json` alone: proposal API document. `--diff --json`: `{"schema_version":1,"type":"proposal_review","proposal":{…},"diff":{…}}` with unmodified API objects |
| **Validation** | proposal id must match `pr_[a-zA-Z0-9_-]{1,128}` (exit 5, zero requests) |

### apps proposals approve / deny / retry

| Item | Details |
|------|---------|
| **Usage** | `dibbla apps proposals approve\|deny\|retry <alias> <proposal-id>` |
| **Flags** | `-y`, `--yes`. `--json` — proposal document after the decision |
| **Errors** | typed conflict e.g. `PROPOSAL_NOT_READY` → exit 6. Author approving own maintenance proposal is refused by the server |
| **Non-interactive** | Without a TTY and without `--yes`: exit 5, no decision |

---

## domains

Serve a deployed app on your own hostname (`www.example.com`) — bring your own
domain. The platform registers the hostname at its edge and issues the
certificate automatically once your DNS points at it. The app keeps its
`https://<alias>.dibbla.com` address; the custom domain is added alongside it,
and login/sessions work on the custom hostname too.

There is exactly one DNS record to create, and every command prints it:

```
Type:   CNAME
Host:   www              (the label your registrar asks for; @ for a bare domain)
Target: cname.dibbla.com
```

**Bare domain (apex) rule.** Most registrars (One.com, Loopia, GoDaddy,
Namecheap) cannot put a CNAME on the bare domain `example.com`. Connect
`www.example.com` and set up an **HTTP redirect from the bare domain to
www** at the registrar. On DNS hosts that flatten CNAMEs (Cloudflare) a
CNAME on the apex works; the API flags an apex hostname with `is_apex` and
repeats this advice.

Statuses come from the edge provider and are refreshed on **every read**
(`list` and `verify`), so "pending" turns into "active" without anyone
writing. The two fields are the hostname status (`pending` → `active`) and
the certificate status (`initializing` → `pending_validation` →
`pending_issuance` → `pending_deployment` → `active`); `active: true` is
the only pair that means the hostname serves. Anything with `pending` in it
is the edge waiting — for the CNAME until validation has passed, then for
the certificate (a minute or two). `errors` carries the provider's own
reason. A hostname the provider has forgotten shows `missing`: remove and add
it again.

On an installation without custom domains configured, `add` and `remove`
fail with `DOMAINS_NOT_CONFIGURED` (503) — the feature is off, not a CLI bug.

### domains add

| Item | Details |
|------|---------|
| **Usage** | `dibbla domains add <alias> <hostname> [--json]` |
| **Arguments** | `alias` (required) — the app; `hostname` (required) — e.g. `www.example.com`, lower-cased, trailing dot dropped, **no scheme or path** |
| **Flags** | `--json` — print the API document verbatim (`hostname`, `status`, `ssl_status`, `active`, `errors`, `dns.{type,name,target,record}`, `is_apex`, `apex_advice`) |
| **Output** | The CNAME to create (Type/Host/Target plus the one-line record), the apex advice, the current status and the `verify` command to run next |
| **Errors** | `DOMAIN_TAKEN` (409, exit 6) — the hostname is already connected to an app, in this organization or another; the message never says whose. If it is yours, remove it from that app first. `DOMAIN_INVALID` (400, exit 5) — not a bare DNS name, a wildcard, an IP address, or one of the platform's own domains. `NOT_FOUND` (404, exit 4) — no such app in the active organization. Adding a hostname the same app already holds is a no-op that returns the row refreshed (200). |
| **Role** | Needs the deploy role in the organization |

### domains list

| Item | Details |
|------|---------|
| **Usage** | `dibbla domains list <alias> [--json]` |
| **Output** | One row per hostname: hostname, status, certificate status, active yes/no; under the table, one line per not-yet-active hostname saying what the edge is waiting for, and the CNAME target. `--json` is the API document verbatim (`domains[]`, `cname_target`, `apex_advice`). |

### domains verify

| Item | Details |
|------|---------|
| **Usage** | `dibbla domains verify <alias> <hostname> [--json]` |
| **Behaviour** | Asks the edge to **check the hostname again now** (at most once a minute per hostname), then shows its live status and what it means in one line: `waiting for DNS — create the CNAME …`, `issuing certificate — …`, `active — serving with a valid certificate`, or `error (…)` with the provider's reason. Not active → a **Next step** line (the record expected, what the edge reports, when to verify again) and the CNAME instruction. Verify *is* the re-check: when DNS is right but an old error remains, run it again after the wait it names — never send the user to Dibbla support to trigger one. Run it after creating the record; DNS changes can take a few minutes (rarely up to an hour) to propagate. |
| **Exit** | 0 whether or not the hostname is active yet (the status is the answer, read it); 4 when the hostname is not connected to the app (`hint: dibbla domains add …`) |
| **JSON** | `--json` prints that one hostname's document |

### domains remove

| Item | Details |
|------|---------|
| **Usage** | `dibbla domains remove <alias> <hostname> [--yes | -y]` |
| **Flags** | `--yes`, `-y` — skip confirmation |
| **Behaviour** | Disconnects the hostname from the app; the app stops answering on it. Your DNS record is untouched, and the hostname is *parked* rather than deleted: while the CNAME still points at the platform, visitors see Dibbla's "This site isn't connected" page instead of an edge error, `domains list`/`verify` show status `disconnected`, and `domains add` connects it again at once without a new certificate (to this or another of your apps). The platform releases it when the CNAME no longer points here, or 30 days after disconnecting — delete the CNAME at the registrar when you no longer need the domain. `DOMAIN_NOT_FOUND` (404, exit 4) when the hostname is not connected to this app. |
| **Non-interactive** | Without a terminal on stdin and without `--yes`, the command refuses with exit 5 and makes zero requests. Always pass `--yes` from scripts, CI and coding agents. |

---

## customer-users

Your organization's **customer users** are its own customers: people you let
into your apps without making them members of the organization. They sign in
on the app's sign-in page and go straight into the app — no Dibbla organization
of their own, no seat, and only the apps you give them. Access is per app.
Every plan, Hobby included; owners and admins manage them.

| Command | Details |
|------|---------|
| `dibbla customer-users list [--app <alias>] [--json]` | Every customer user with email, name, last sign-in, how they came (`invited` / `signed up`) and their apps (`(admin)` marks an admin role), then the addresses invited but not signed in yet. `--app` narrows to one app. |
| `dibbla customer-users invite <email> --app <alias> [--app <alias>…] [--role user\|admin] [--json]` | Invite an address to one or more apps. Someone with a Dibbla account gets access at once (`access now`), anyone else on their first sign-in (`invited`). A member of the organization is refused (exit 6) — members get app access on the app's Users tab. |
| `dibbla customer-users grant <email> --app <alias> [--role user\|admin]` | Give a customer user one more app. For someone not signed in yet it adds an invitation to that app. |
| `dibbla customer-users revoke <email> --app <alias>` | Take one app away (or withdraw the pending invitation to it); they keep their other apps. Exit 4 when they do not have it. |
| `dibbla customer-users remove <email> [--yes \| -y]` | Remove them from your customer users: access to every app and every invitation in the organization goes; their Dibbla account is kept. Without a terminal and without `--yes`: exit 5, zero requests. |
| **Exit codes** | 3 role, 4 not found, 5 invalid request, 6 conflict |

### apps sign-up

| Item | Details |
|------|---------|
| **Usage** | `dibbla apps sign-up <alias> [on\|off] [--json]` |
| **Newer way** | `dibbla apps update <alias> --app-users anyone_who_signs_in` — External with Anyone who signs in, every plan, Hobby included; `--app-users invited_people_only` turns sign-up off and keeps everyone who signed up. `apps sign-up` keeps working for scripts that use it |
| **Behaviour** | **Let people sign up**: with `on`, anyone who signs in on the app's sign-in page (Google, Microsoft or a new email and password account) gets access to that app as a user and becomes one of your customer users — not a member, not a seat, only this app. `off` stops new sign-ups; everyone who already signed up keeps access. Without `on`/`off` the current setting is shown. |
| **Requires** | The app set to its list of invited people — otherwise `ACCESS_POLICY_NOT_INVITE_ONLY` (exit 6), and the command names `dibbla apps update <alias> --app-users anyone_who_signs_in`, which does it in one step. Changed by the organization's owners and admins and the app's owner. |

---

## notifications

Where Dibbla's alerts go — failing checks, maintenance findings and
proposals, new security findings, failed deploys, pipelines that stopped — and
whether they arrived. Owners and admins get the organization's app alerts by
email without setting anything up; these commands show and change that.
Aliases: `notification`, `notify`.

```bash
dibbla notifications list [--app <alias>] [--json]
dibbla notifications events [--json]
dibbla notifications add <event-type> --app <alias> [--severity info|attention|critical] [--channel email|slack] [--digest immediate|hourly|daily] [--test] [--json]
dibbla notifications add <event-type> --org-wide [--app <alias>] [--channel email|slack|teams|discourse|webhook] [--target <email>] [--severity …] [--test]
dibbla notifications test <id> [--json]
dibbla notifications remove <id> [--yes]
dibbla notifications history [--app <alias>] [--limit 1-100] [--json]
```

- **`list`** — the subscriptions that reach you (*Yours*: personal rows,
  including the owner/admin default on `application.*`) and, for owners and
  admins, *The organization's*. `--app` keeps the rows for that app and the
  rows for every app. Each row shows an 8-character id, the event type with its
  label, the app (or *every app*), the severity floor and the destination.
- **`events`** — the catalog: every event type and family you can subscribe
  to, with its default severity. `add` refuses anything else.
- **`add`** — personal by default: needs `--app` (an app you build, maintain
  or administer), goes to your own email address, or with `--channel slack`
  to your linked Slack account; no `--target`. `--org-wide` (owners and
  admins) adds the organization's subscription: `--app` optional (omit for
  every app), `--target` required for email, other channels use the
  organization's connected integration. Pipeline and other organization events
  are not about one app, so they are `--org-wide` only. Adding an existing subscription again
  updates its severity and digest (and re-enables an unsubscribed one).
  `--test` sends a test straight after.
- **`--severity`** — the lowest severity delivered: `info` < `attention`
  (default) < `critical`. `info` includes maintenance runs that found nothing.
- **`test`** — sends one real notification through the subscription now,
  whatever its digest or severity, and prints the channel's answer: `sent`, or
  `failed`/`dropped` with the reason. Exit 1 when not delivered. At most a few
  tests per person per ten minutes (429, exit 1).
- **`remove`** — your own subscription, or (owners and admins) one of the
  organization's. Another member's personal subscription is theirs. Removing
  the owner/admin default is final; it is not re-created.
- **`history`** — recent events, newest first, each with its deliveries
  (`sent`, `pending`, `failed`, `dropped` + reason). Owners and admins see the
  whole organization; others see what was delivered to them, or with `--app`
  that app's events and their own deliveries.
- **ids** — every command that takes an id accepts the 8 characters `list`
  prints, or the full id.

Exit codes: 0 ok, 1 not delivered / other, 3 not allowed (e.g. `--org-wide`
as a developer), 4 no such app or subscription, 5 invalid request (unknown
event type, missing `--app`, bad severity).


Print runtime logs for a deployed app, sourced from the platform's Loki backend. By default returns the last 15 minutes and exits. **This is the primary way to debug a deployed app without redeploying** — when a deploy succeeds but the app 500s, errors out, or behaves unexpectedly, run `dibbla logs <app>` first rather than adding `console.log` and redeploying.

**Two scopes, controlled by `--service`:**

- **Accumulated / deployment-wide (default — omit `--service`):** returns lines from every service in the deployment, interleaved by timestamp. Each `--json` entry carries a `labels.service` field so you can attribute lines to the originating container. Use this as the entry point — "what is the whole deployment doing?" or "which service is producing this error?".
- **Single service (`-s <name>` / `--service <name>`):** filters server-side to one named service from a multi-service `dibbla.yaml`. Use this once the aggregated view points at a specific service.

For a single-service deployment the two scopes return the same lines.

| Item | Details |
|------|---------|
| **Usage** | `dibbla logs <app>` |
| **Arguments** | `app` (required) — alias of the deployed app whose logs to fetch |
| **Flags** | `--since <duration>` — window to fetch (Go duration; default `15m`, server cap `24h`) |
| | `-f`, `--follow` — stream new lines as they arrive (after the `--since` backfill, if any) |
| | `-n`, `--tail <N>` — show only the last N lines instead of the `--since` window |
| | `--grep <regex>` — server-side regex line filter (LogQL `|~`) |
| | `--limit <N>` — cap lines fetched in range mode (server caps the value) |
| | `--json` — emit raw NDJSON (one Loki entry per line) instead of the human format |
| | `--no-color` — disable colour in the human format (set this for non-TTY callers) |
| | `-s`, `--service <name>` — filter to a single service in a multi-service deployment (forwarded as `?service=`) |
| | `--pod-stream` — stream pod logs via the K8s API instead of Loki (requires `--service`); output is text/plain with `[<pod>] ` line prefixes |
| **Errors** | Returns 404 for apps outside your organisation, or for `--pod-stream` when no pods match the service. Returns 503 if Loki isn't configured (`LOKI_URL` unset) or `--pod-stream` is used and Kubernetes isn't configured. |

### Two log sources

`dibbla logs` has two backends; pick based on what's available and what you need:

| | Loki (default) | K8s pod-stream (`--pod-stream`) |
|---|---|---|
| Server requirement | `LOKI_URL` configured | Kubernetes clientset configured |
| Output format | NDJSON entries with `ts`, `line`, `labels` | text/plain, one `[<pod>] ` line per row |
| Cross-service | Yes (omit `--service` to see all) | No (`--service` is required) |
| Multi-pod | Merged by Loki | Merged client-side; line ordering is per-pod |
| Time range | `--since`, `--tail` | `--tail` only |
| Grep | Yes (LogQL `|~`) | No (filter client-side) |
| Long retention | Yes (Loki retention) | No (just current pod logs) |

**Examples:**

```bash
dibbla logs expense-reporter                         # last 15 min, ALL services merged
dibbla logs expense-reporter --since 24h             # last 24 hours, all services
dibbla logs expense-reporter --since 10m -f          # backfill 10 min, then follow (all services)
dibbla logs expense-reporter -n 200                  # last 200 lines, all services
dibbla logs expense-reporter --grep "timeout"        # server-side filter, all services
dibbla logs expense-reporter --json | jq '{svc: .labels.service, line}'  # attribute lines per service
dibbla logs expense-reporter --service worker -f     # narrow to one service after triage
```

**Agent guidance:** when a deploy succeeds but the app misbehaves, the debugging loop is `dibbla logs <app> --since 30m --grep <error-substring>` → identify the failure → fix code → redeploy with `--update`. Only resort to "redeploy with extra logging" if the existing logs don't surface the issue.

---

## db

### db list

| Item | Details |
|------|---------|
| **Usage** | `dibbla db list [--quiet | -q]` |
| **Flags** | `--quiet`, `-q` — names only, one per line (scripting) |

### db create

| Item | Details |
|------|---------|
| **Usage** | `dibbla db create [name]` or `dibbla db create --name <name>` |
| **Arguments** | `name` (optional as position) — database name |
| **Flags** | `--name` — database name (alternative to argument) |
| | `--deployment <alias>` — scope the database and the auto-created secret to a specific deployment (omit for global) |
| **Rule** | Name required via argument or `--name` |
| **Name rules** | Lowercase letters, digits, and underscores only; must start with a letter; max 63 chars. Pattern: `^[a-z][a-z0-9_]{0,62}$`. Hyphens and uppercase are rejected. |
| **Secret name** | The auto-created secret is **always** `DATABASE_URL_<UPPERCASED_UNDERSCORED_NAME>` — the database name uppercased with every non-alphanumeric character turned into `_` (e.g. `DATABASE_URL_NEXTJS_TODO_DB` for database `nextjs_todo_db`). This holds **regardless of scope**: `--deployment` changes only whether the database and its secret are org-wide or scoped to one deployment, never the secret's name shape — it is never a bare `DATABASE_URL`. App code must read `DATABASE_URL_<NAME>`. |

### db delete

| Item | Details |
|------|---------|
| **Usage** | `dibbla db delete <name>` |
| **Arguments** | `name` (required) |
| **Flags** | `--yes`, `-y` — skip confirmation |
| | `--quiet`, `-q` — errors only (scripting) |
| **Non-interactive** | Without a terminal on stdin and without `--yes`, the command refuses with exit 5 and makes zero requests, rather than printing `Deletion cancelled.` and exiting 0. Always pass `--yes` from scripts, CI and coding agents. |

### db dump

| Item | Details |
|------|---------|
| **Usage** | `dibbla db dump <name> [--output <file> | -o <file>]` |
| **Arguments** | `name` (required) |
| **Flags** | `--output`, `-o` — output path; default `<name>.dump` |
| **Output** | Custom-format pg_dump archive |

### db restore

| Item | Details |
|------|---------|
| **Usage** | `dibbla db restore <name> --file <path>` or `-f <path>` |
| **Arguments** | `name` (required) — target database |
| **Flags** | `--file`, `-f` (required) — path to dump file |

### db connect

| Item | Details |
|------|---------|
| **Usage** | `dibbla db connect <name> [--quiet | -q]` |
| **Arguments** | `name` (required) — database name |
| **Flags** | `--quiet`, `-q` — print only the connection string (scripting) |
| **Output** | psql-compatible connection string via the Dibbla database proxy, authenticated with your **personal API token** as the password (for human/CLI use). That token is an account-wide credential: a person may print the URL at their terminal, but an AI agent uses `db connect` only inside `$(...)` — `psql "$(dibbla db connect <name> -q)"`, `export DATABASE_URL_<NAME>="$(dibbla db connect <name> -q)"` — and never prints its output, echoes it or writes it to a file. Deployed apps don't use this — they read the auto-injected `DATABASE_URL_<NAME>` secret. **This is the URL for running an app on your own machine against its Dibbla database:** the injected value is a secret, so `env pull` leaves `DATABASE_URL_<NAME>` empty and points here (see env pull → "Database from your machine"). Host and `sslmode` are derived from `DIBBLA_API_URL`: the `api.` host maps to the matching `db.` host on the same base domain, so `api.dibbla.com` → `db.dibbla.com` (`sslmode=require`). `localhost`/`127.0.0.1` map to `sslmode=disable`. Override any of it with `DIBBLA_DB_HOST`, `DIBBLA_DB_PORT`, `DIBBLA_DB_SSLMODE`. |


### TLS for application database clients

The injected `DATABASE_URL_<NAME>` has one of two shapes, depending on the Dibbla instance. **dibbla.com (Dibbla Cloud) uses the second one.**

| Host in the URL | What it is | Certificate |
|---|---|---|
| `db.<base-domain>` or a `dbproxy` Service | the Dibbla database proxy, with a managed per-database proxy secret | publicly valid, or plain in-cluster (`sslmode=disable`) |
| `…-db-rw.<namespace>.svc.cluster.local:5432?sslmode=require` | the Postgres cluster itself, reached only inside the cluster | issued by the **cluster's own private CA** — encrypted, but no public chain to verify against |

**Use the injected value as-is** and do not hardcode either shape — the code below works on both. What differs is how drivers read `sslmode=require` against a private-CA certificate:

| Driver | `sslmode=require` means | Against the cluster-internal URL |
|---|---|---|
| Go (`pgx`, `lib/pq`), Python (`psycopg2`, `psycopg`), `postgres` (postgres.js), Prisma CLI (`migrate`, `db push`) | encrypt, don't verify the chain (libpq) | works as-is |
| Node `pg` (node-postgres) 8.x — also `@prisma/adapter-pg`, Drizzle/Kysely/Knex on `pg` | **verify-full** | **crashes at the first query:** `self-signed certificate in certificate chain` |

For Node `pg`, add `uselibpqcompat=true` when the host is cluster-internal. That switches `pg` to the libpq meaning of `require` — what every other driver already does — and leaves full verification on for the public proxy hostname.

Do **not**:
- strip `sslmode` from the URL, or set `sslmode=disable` — that drops encryption,
- set `ssl: { rejectUnauthorized: false }` or `sslmode=no-verify` — that also turns verification off for the public proxy hostname, where the certificate is valid,
- pass an `ssl` option to `pg` next to the URL — it overrides the URL's `sslmode`, and `ssl: true` is verify-full again.

The proxy speaks standard Postgres TLS negotiation (in-band SSL upgrade), so **every** driver works — you do **not** need PostgreSQL 17 "direct TLS" (`sslnegotiation=direct`).

#### Node.js — `pg`

```js
import { Pool } from "pg";

// Cluster-internal Postgres presents a certificate from the cluster's own CA:
// encrypt without verifying the chain (libpq semantics). Public proxy
// hostnames keep pg's full verification.
export function pgConnectionString(raw) {
  const url = new URL(raw);
  if (url.hostname.endsWith(".svc.cluster.local")) {
    url.searchParams.set("uselibpqcompat", "true");
  }
  return url.toString();
}

export const pool = new Pool({
  connectionString: pgConnectionString(process.env.DATABASE_URL_MY_DB),
});
```

No `ssl:` key in the config. The same `pgConnectionString(...)` goes into `new PrismaPg({ connectionString })`, Drizzle's `drizzle(pool)` and any other library that builds a `pg` pool.

#### Node.js — `postgres` (postgres.js)

```js
import postgres from "postgres";

export const sql = postgres(process.env.DATABASE_URL_MY_DB);
```

postgres.js reads `sslmode=require` the libpq way — no extra parameter.

#### Python — `psycopg2` / `psycopg`

```python
import os
import psycopg2

conn = psycopg2.connect(os.environ["DATABASE_URL_MY_DB"])
```

The `sslmode=require` in the URL is honoured directly; `psycopg` v3 is the same.

#### Prisma

The Prisma CLI (`prisma migrate deploy`, `prisma db push`) takes the injected value unchanged — no `?sslmode=no-verify`:

```env
DATABASE_URL="${DATABASE_URL_MY_DB}"
```

At runtime, Prisma 7's `@prisma/adapter-pg` is Node `pg`: give it `pgConnectionString(process.env.DATABASE_URL_MY_DB)` from the `pg` section above.

> Through the proxy, the injected credential is a **Dibbla-managed per-database proxy secret**, not your Postgres role password, and only works through the proxy. Either way the URL is a secret only the running app sees — from your own machine, use `dibbla db connect <name> -q` (always the proxy, publicly valid certificate).

---

## storage

Managed S3-compatible object storage — buckets provisioned and operated like
databases. Alias: `dibbla buckets`. Creating a bucket provisions credentials
**scoped to exactly that bucket** (they cannot read or list any other bucket)
plus a **hard quota**, and injects four secrets automatically:
`STORAGE_<NAME>_ENDPOINT`, `STORAGE_<NAME>_BUCKET`,
`STORAGE_<NAME>_ACCESS_KEY_ID`, `STORAGE_<NAME>_SECRET_ACCESS_KEY` — where
`<NAME>` is the bucket name uppercased with hyphens turned into underscores
(bucket `my-uploads` → `STORAGE_MY_UPLOADS_*`). App code reads those env vars
and speaks plain S3 (any SDK; path-style, region `us-east-1`).

On an instance without managed storage configured, every command fails with
`STORAGE_NOT_CONFIGURED` (503) — that's the server saying the feature is off,
not a CLI bug.

### storage list

| Item | Details |
|------|---------|
| **Usage** | `dibbla storage list [--quiet | -q]` |
| **Flags** | `--quiet`, `-q` — names only, one per line (scripting) |

### storage create

| Item | Details |
|------|---------|
| **Usage** | `dibbla storage create [name]` or `dibbla storage create --name <name>` |
| **Arguments** | `name` (optional as position) — bucket name |
| **Flags** | `--name` — bucket name (alternative to argument) |
| | `--deployment <alias>` — scope the bucket and its `STORAGE_*` secrets to a specific deployment (omit for org-global) |
| | `--size <quota>` — hard quota, e.g. `5Gi`, `500Mi` (default 5Gi; server-side ceiling applies) |
| | `--expire-days <n>` — auto-delete objects older than n days (0 = never) |
| **Name rules** | 3–48 chars, lowercase letters, digits and hyphens; must start **and** end alphanumeric. Pattern: `^[a-z0-9][a-z0-9-]{1,46}[a-z0-9]$`. Underscores and uppercase are rejected. Reserved names (`workflows`, `files`, `cnpg-backups`, `workflow-artifacts`) are refused. |
| **Quota** | The quota is **hard** — uploads beyond it fail with an S3 error. Choose `--size` for real usage. |

### storage delete

| Item | Details |
|------|---------|
| **Usage** | `dibbla storage delete <name>` |
| **Arguments** | `name` (required) |
| **Flags** | `--yes`, `-y` — skip confirmation |
| | `--force` — delete even if the bucket still holds objects (irreversible) |
| | `--quiet`, `-q` — errors only (scripting) |
| **Behaviour** | Deletes the bucket, its scoped credentials **and** the four injected secrets. A non-empty bucket is refused without `--force`. |
| **Non-interactive** | Without a terminal on stdin and without `--yes`, the command refuses with exit 5 and makes zero requests, rather than printing `Deletion cancelled.` and exiting 0. Always pass `--yes` from scripts, CI and coding agents. |

### storage rotate

| Item | Details |
|------|---------|
| **Usage** | `dibbla storage rotate <name> [--no-restart]` |
| **Arguments** | `name` (required) |
| **Flags** | `--no-restart` — skip restarting the bound deployment's services |
| **Behaviour** | Re-mints the scoped credentials and re-syncs the injected secrets. **Rotation is restart-coupled**: pods read secrets via env at start, so the bound deployment's services are restarted automatically to pick up the new key. With `--no-restart`, running pods keep the old — now invalid — key until you restart them yourself (`dibbla apps restart`). |

### storage info

| Item | Details |
|------|---------|
| **Usage** | `dibbla storage info` |
| **Output** | Table of every bucket: size, object count, quota. Size figures come from the store's usage accounting and can lag by a scan cycle. |

### storage credentials

A key of your own for one bucket, for your own tools (aws CLI, mc, rclone, SDKs). Dibbla mints it for the person running the command: it reads and writes that one bucket's objects and nothing else — not the bucket's settings, not another bucket — and it expires after an hour. It is the bucket counterpart of `db connect`, which uses your own login rather than the app's password.

It is **not** the app's key. The app's `STORAGE_<NAME>_*` secrets are write-only and are neither read nor changed; your key expiring never affects the app, and `storage rotate` never affects your key.

| Item | Details |
|------|---------|
| **Usage** | `dibbla storage credentials <name> [-q]` |
| **Flags** | `-q`, `--quiet` — print only the export lines, for `eval`. (`--deployment` is accepted and ignored: a key is per bucket.) |
| **Output** | `export` lines for `AWS_ENDPOINT_URL`, `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, `AWS_SESSION_TOKEN` and `DIBBLA_BUCKET`; without `-q`, also when the key expires. Errors go to stderr, so `eval` never runs one. |
| **Use** | `eval "$(dibbla storage credentials my-uploads -q)" && aws --endpoint-url "$AWS_ENDPOINT_URL" s3 ls "s3://$DIBBLA_BUCKET"` — or `mc`, or `rclone … --s3-env-auth --s3-no-check-bucket --s3-endpoint "$AWS_ENDPOINT_URL"` (rclone would otherwise try to create the bucket, which the key may not). Expired? Run it again. |
| **For an AI agent** | The output carries a secret key. Run it only inside `eval "$(…)"`, in the same command as the tool that uses it; never print it, write it to a file or show it to the person. |
| **Who** | Developer, admin or owner — a viewer is refused. Every key is recorded on the platform (who, which bucket, until when), never the key itself. |
| **Local run of the app** | The key carries a session token, so it fits the app's `STORAGE_<NAME>_*` lines only if the app's S3 client also sends `AWS_SESSION_TOKEN`. Otherwise point those lines at a local S3-compatible store, or run without the bucket. |

---

## secrets

Secrets have three scopes:

- **Global** (no `--deployment`) — visible to every deployment in the org.
- **Deployment-wide** (`--deployment <alias>` or `-d <alias>`, no `--service`) — visible to every service in the deployment.
- **Per-service** (`-d <alias> --service <name>` or `-s <name>`) — visible only to the named service container, not to its peers.

Precedence at deploy time (highest wins): per-service > deployment-wide > global. So a `DATABASE_URL` set globally can be overridden for one deployment by `dibbla secrets set DATABASE_URL -d myapp`, and that in turn can be overridden for the worker container by `dibbla secrets set DATABASE_URL -d myapp --service worker` (each run by the person, value pasted at the hidden prompt — or, if they prefer a link, `dibbla secrets request` with the same flags, where the value is entered in the browser).

`--service` requires `--deployment`. Setting `--service` without `-d` is rejected client-side. Service names follow the regex `^[a-z][a-z0-9-]{0,29}$`.

### secrets list

| Item | Details |
|------|---------|
| **Usage** | `dibbla secrets list [--deployment <alias> | -d <alias>] [--service <name> | -s <name>]` |
| **Flags** | `--deployment`, `-d` — list secrets for this deployment; omit for global |
| | `--service`, `-s` — scope to a single service (requires `-d`) |
| **Output** | Table: NAME, DEPLOYMENT, SERVICE, UPDATED. Service `(all)` means deployment-wide; deployment `(global)` means org-global. |

### secrets set

| Item | Details |
|------|---------|
| **Usage** | `dibbla secrets set <name> [value] [-d <alias>] [-s <service>] [--multiline]` |
| **Arguments** | `name` (required), `value` (optional — leave it out) |
| **Flags** | `--deployment`, `-d` — attach to deployment; omit for global. Works for an alias that has not been deployed yet, so an app's secrets are set before its first deploy. |
| | `--service`, `-s` — scope to a single service (requires `-d`) |
| | `--multiline` — at the prompt, a value on several lines, ended by an empty line |
| **The value** | Leave the argument out. At a terminal the CLI asks `Value for NAME (hidden): paste it and press Enter.` and reads without echo: one Enter saves. It shows none of the value — only a count (`42 characters received`) that grows as a paste arrives — and answers `Saved NAME (42 characters)`. Enter with nothing pasted asks again; Ctrl-C cancels and saves nothing. A paste on several lines is kept whole, so nothing is left for the shell; to type or paste a value line by line, add `--multiline` and end it with an empty line. Without a terminal it reads stdin to its end: a pipe, or a file — `dibbla secrets set TLS_KEY -d myapp < tls.key`. Surrounding whitespace is trimmed. A value given as the argument still works but prints a warning on stderr: it is in the shell history, and if an AI assistant ran the command, in its transcript. The value is never printed. |
| **Who runs it** | The person, in their own terminal — or the console's Secrets page. An agent never supplies the value: it says so, and offers this command first and a `secrets request` link second — creating the link only when the person chooses it. |
| **Example** | `dibbla secrets set STRIPE_API_KEY -d myapp` · `dibbla secrets set NPM_TOKEN -d myapp -s web` |
| **When it takes effect** | The running app gets the value on its next restart; the output ends with `Takes effect on restart: dibbla apps restart <alias>` (with `--service` for a service's secret). A global secret reaches each app on its next deploy: `Reaches each app on its next deploy.` The same goes for `secrets import`. |
| **Notes** | Per-service secrets stack on top of deployment-wide and global; the higher-precedence value wins inside the service container. |

### secrets request

A link where the person enters a secret's value in the browser, signed in to the console. The value goes straight into the secrets store; it never passes through the terminal, the shell history or an AI assistant's transcript, and the command never sees it. The second of the two ways an agent offers, after the person's own `secrets set` — run only when the person chooses a link (DIB-1343, DIB-2029).

| Item | Details |
|------|---------|
| **Usage** | `dibbla secrets request <name> [-d <alias>] [-s <service>] [--title "…"] [--why "…"] [--wait] [--json]` |
| | `dibbla secrets request --status <id> [--wait] [--json]` — a request made earlier (also a promotion from `env promote`) |
| **Flags** | `--deployment`, `-d` / `--service`, `-s` — scope as for `secrets set`: omit `-d` for org-global; an alias that has not been deployed yet is fine |
| | `--title` — the page's heading: what the secret is. Plain text, one line, at most 80 bytes; without it the page shows the name |
| | `--why` — the page's paragraph: why the app needs it, where to find it. Plain text, at most 600 bytes |
| | `--wait` — read the request every 3 s until it ends; stops a minute past the expiry at the latest. A few failed reads in a row (network, 5xx) are retried |
| | `--status <id>` — read an earlier request instead of creating one; takes no name, `-d`, `-s`, `--title` or `--why` |
| | `--json` — the server's document: `request_id`, `state`, `name`, `deployment_alias`, `service_name`, `title`, `explanation`, `replaces_existing`, `promotes_env`, `entry_url`, `created_at`, `expires_at`, `completed_at`, `cancelled_at`. Never a value. With `--wait`, one document per line: the request as created, then as it ended (`--status --wait`: only the end) |
| **Output** | `Secret entry request for NAME (deployment shop).`, the sentence for the person — *Open this link and enter the value; it never passes through this terminal* — the link, `Request: sreq_…`, `Expires: <UTC time> (in 15 min)`, `Replaces: the current value of NAME.` when it does, and the `--status` command to check it |
| **States** | `pending` (waiting for the person) → `saving` (they pressed Save) → `completed`; or `cancelled` (on the page) or `expired` (15 minutes). Only `completed` stored anything |
| **Exit codes** | Create, or `--status` without `--wait`: `0` when the call succeeded, whatever the state. With `--wait`: `0` completed, `1` cancelled, `7` expired (or still not ended a minute past expiry). `3` `ROLE_FORBIDDEN` (a viewer), `4` `--status` of a request that is not yours, `5` bad name/scope/title/why — refused before any call |
| **Who can open the link** | Only the person who made the request: signed in to the console, in the same organization, with a role that may write secrets at that moment. Anyone else sees "not found" — the link names nothing about the tenant |
| **For an agent** | Run it **without** `--wait`, give the person the link (an agent's shell call shows output only when the command ends), then `dibbla secrets request --status <id> --wait`. Exit `0` → the secret is there; deploy or restart as the task needs. Exit `7` → ask whether to make a new request |
| **Example** | `dibbla secrets request STRIPE_API_KEY -d shop --title "Stripe secret key" --why "Shop charges cards with it. Stripe dashboard → Developers → API keys."` · `dibbla secrets request --status sreq_… --wait` |

### secrets import

| Item | Details |
|------|---------|
| **Usage** | `dibbla secrets import <file> [-e KEY=value ...] [-d <alias>] [-s <service>] [--dry-run]` |
| **Arguments** | `file` (required) — a `.env`-style file |
| **Flags** | `--env`, `-e` — override a single `KEY=value` on top of the file (repeatable; file < `-e`). The value is typed on the command line, so this is a person's flag; an agent never passes it. |
| | `--deployment`, `-d` — import into a deployment; omit for global |
| | `--service`, `-s` — scope to a single service (requires `-d`) |
| | `--dry-run` — list the keys that would be set (names + scope only, no values, no network) |
| **Behaviour** | Bulk-loads every `KEY=value` into the secrets store **without a redeploy**. Every key is validated up front against `^[a-zA-Z][a-zA-Z0-9_]{0,127}$`; if any is invalid, nothing is sent. The server upserts, so import is idempotent and re-runnable. On a mid-loop API error it stops and reports how many succeeded and which key failed. **Values are never printed** — output is key names + a count. |
| **Notes** | Keep the `.env` file **outside** the deploy directory (or in `.dibblaignore`): a `.env` in the deploy root is a pre-deploy guardrail blocker, stripped from VCS. The file is one the person wrote: an agent may run the import, since it prints no value, but never opens the file. |

### `.env` file grammar (`--env-file`, `secrets import`)

Files are parsed by `godotenv`, the same parser `dibbla run --env-file` uses.
The accepted grammar, exactly:

| Form | Result |
|---|---|
| `KEY=value` | the basic form |
| `export KEY=value` | accepted; `export ` is ignored |
| `# comment` | whole-line comments are skipped |
| `KEY=value # trailing` | trailing comments are stripped → `value` |
| blank lines | skipped |
| `KEY=` | empty string, not "unset" |
| `KEY=a=b=c` | split on the **first** `=` → `a=b=c` |
| `KEY="has spaces"` | quotes are stripped |
| `KEY="line1\nline2"` | double-quoted values may span lines |
| `KEY="pre ${OTHER} post"` | **`${VAR}` is expanded** inside double quotes |
| `KEY='no ${EXPANSION}'` | single quotes are **literal** — nothing expands |

Two things that bite:

- **A `$` in a double-quoted value is expansion syntax, not a literal.** A
  password like `"p$assw0rd"` loses `$assw0rd` (an undefined variable expands to
  empty). Single-quote values that contain `$`: `KEY='p$assw0rd'`.
- **A `-` in a *name* is a parse error**, not an invalid-name error: godotenv
  fails the whole file with `unexpected character "-" in variable name`. Names
  that parse but break the secret rule (leading digit, `.`, space, leading `_`)
  are caught by `secrets import`'s own up-front validation instead.

### secrets get

Removed. A secret is write-only: Dibbla never hands out its value — not to the CLI, not to any API, not to an AI assistant or MCP. The running app gets it in its environment.

| Item | Details |
|------|---------|
| **Usage** | `dibbla secrets get <name>` still exists only to explain this: it prints `a secret's value cannot be read back — secrets are write-only on Dibbla` and exits `1`. |
| **Server** | `GET /secrets/{name}` answers `410 SECRET_VALUE_NOT_READABLE` to every client, older CLIs included. |
| **Instead** | `dibbla secrets list [-d <alias>]` — which secrets exist; `dibbla secrets set <name> [-d <alias>]` — change one in your own terminal. When a task needs a secret's value, do not look for a way to read it: the person enters it — their own `dibbla secrets set <name> -d <alias>`, or a link they chose (`dibbla secrets request <name> -d <alias>`). Never have a secret value pasted through an AI assistant. |

## env

Values live in Dibbla, names live in the code. Variables and secrets are injected into the app when it runs; `.env.example` in the repository lists the names the app needs. An **env var** is not sensitive: stored as-is, its value may be read and used freely. A **secret** is write-only: Dibbla never hands out its value — not to the CLI, not to any API, not to an AI assistant; only the running app gets it. `dibbla env pull` fetches the variables' values and the secrets' names to a local `.env.local` so the app can run on this machine — that file never goes back: `.gitignore`, the VCS filter and the push hook all refuse it.

### env pull

| Item | Details |
|------|---------|
| **Usage** | `dibbla env pull [-d <alias>] [-s <service>] [--replace] [--stdout] [--json]` |
| **App** | The app this folder is linked to (`dibbla clone` / `dibbla link` — the folder must be the repository root), or `--deployment <alias>` / `-d`. |
| **Flags** | `--service`, `-s` — resolve one service's view of a multi-service app (its per-service secrets on top; `DIBBLA_SVC_*` as that container sees them) |
| | `--replace` — rewrite `.env.local` from scratch instead of updating it in place; it still keeps every secret line you filled in |
| | `--stdout` — print the variables as `KEY=value` lines and each secret as a comment `# NAME is a secret: Dibbla never hands out its value`, instead of writing a file (`eval "$(dibbla env pull --stdout)"`); nothing is written, `.gitignore` is not touched |
| | `--json` — print the API document: `{deployment_alias, service, variables:[{name, value, source}], secrets:[{name, source}]}` — `variables[].source` ∈ `inline` / `platform`, `secrets[].source` ∈ `global` / `deployment` / `service`; a secret never has a value |
| **What it resolves** | Exactly what the running container gets, same precedence: global secrets < deployment-wide < per-service (`-s`) < inline env (`deploy -e`, manifest `environment:`) < injected `DIBBLA_*` (`DIBBLA_ALIAS`, `DIBBLA_ENV`, `DIBBLA_AI_GATEWAY_URL`, `DIBBLA_SVC_*` …). A name that is a secret in any scope is listed only as a secret, by name. `DATABASE_URL_*` and `STORAGE_*` are secrets the platform created, so they come by name only. `DIBBLA_IDENTITY_TOKEN_FILE` is left out — it names a file that exists only inside the pod. |
| **Database from your machine** | `DATABASE_URL_<NAME>` is a secret, so it arrives as an empty line under the hint `# DATABASE_URL_<NAME>: for a connection of your own, use "$(dibbla db connect <name> -q)" in the start command — it carries your API token, so not in this file`. For a local run against the app's database, take the URL from `dibbla db connect <name> -q` — the same database through the public proxy, authenticated with your own login — and set it in the start command, where it wins over the file: `docker run --env-file .env.local -e DATABASE_URL_MY_DB="$(dibbla db connect my_db -q)" …` (`-e` overrides `--env-file`), or `export DATABASE_URL_MY_DB="$(dibbla db connect my_db -q)"` before `npm run dev` / `go run .` (dotenv loaders — `dotenv`, `godotenv`, Next.js, Vite — do not override a variable that is already set). That is the app's real data; for isolation, put a local Postgres URL on the line in `.env.local` instead — a secret line you filled in is never overwritten by a pull. A bucket's `STORAGE_<NAME>_*` keys are the app's and cannot be fetched; point those lines at a local S3-compatible store (`storage credentials` mints a person's own one-hour key for their tools — see there for when it fits these lines). |
| **The file** | `.env.local` in the current folder, mode 0600, first line `# Pulled from Dibbla — lives only on this machine; run 'dibbla env pull' again to refresh.` Variables come with their values. Without `--replace` an existing file is updated in place: variables Dibbla knows are refreshed where they stand, every other line (a local override, a comment) survives, new variables are appended sorted. |
| **Secrets** | By name only, under `# Secrets: Dibbla never hands out a secret's value. Set a development value for each one here.` — one empty `NAME=` line per secret the file does not name yet. Fill in development values of your own (a test key, a local database). A secret line that already has a value is the developer's own and is never overwritten, not even by `--replace`. The command names every such line it kept: a `.env.local` from a pull made before secrets became write-only holds the app's real secrets there — replace them with development values. |
| **.gitignore** | If `.gitignore` in the folder has no `.env.local` line, one is appended (created if missing) and the command says so. The VCS filter strips the file from tarball deploys and the push hook refuses it on `git push` — three locks on the same door. |
| **Output** | Names and counts only, never values: `3 variable(s) from Dibbla (app shop) — 2 inline, 1 platform`, then `2 secret(s) by name only — Dibbla never hands out a secret's value; fill in development values (N already set here)`, the plain variables that look like secrets (`STRIPE_SECRET_KEY look like secrets but are plain env vars … Promote each to a secret with a new value: 'dibbla env promote NAME -d shop'`), the secret lines it kept with your values, and the `.gitignore` line if it added one. |
| **Roles** | Owner, admin or developer. A viewer gets `403 ROLE_FORBIDDEN`. |
| **Exit codes** | `0` written; `5` not a linked folder and no `-d`, or `--stdout` together with `--json`; API errors map like every other command (`403`/`404` → non-zero with the server's message). |
| **New secret** | The person enters the value — their own `dibbla secrets set NAME -d <alias>`, a `dibbla secrets request` link they chose, or the console; never pasted through an AI assistant → add `NAME= # what it is` to `.env.example` → `dibbla env pull` adds the empty line → fill in a development value. Never `.env.local` by hand as the only place: the running app would not have it. |

### env promote

Turns a plain env var into a secret (DIB-1340). A plain env var is readable by anyone who can read the app's configuration, so its current value counts as exposed: the person rotates it where it was issued and enters the **new** value on the page the command links to. Dibbla then stores the secret, removes the env var and restarts the app. The value never passes through the terminal.

| Item | Details |
|------|---------|
| **Usage** | `dibbla env promote <name> [-d <alias>] [-s <service>] [--title "…"] [--why "…"] [--wait] [--json]` |
| **App** | The app this folder is linked to, or `--deployment <alias>` / `-d`. `--service`, `-s` — the service whose variable it is, in a multi-service app |
| **Flags** | `--title`, `--why`, `--wait`, `--json` as on `secrets request`. Without `--why` the page says the old value is exposed and asks for a new one. The state is read later with `dibbla secrets request --status <id> [--wait]` |
| **Candidates** | The variables `dibbla env pull` names as looking like secrets |
| **Output** | `Promotion requested: NAME (deployment shop) becomes a secret.`, that the value is to be treated as exposed, *Rotate it where it was issued, then open this link and enter the NEW value; it never passes through this terminal*, the link, request id, expiry, and `Then: the env var NAME is removed and the app restarts with the secret. The page refuses the unchanged value.` With `--wait` and completion: `NAME … is a secret now: the env var is removed and the app restarts with the new value.` |
| **Refusals** | `ENV_VAR_NOT_FOUND` (404, exit `4`) — no plain env var of that name on the app/service: check the case, and `--service`. `ENV_FROM_MANIFEST` (409, exit `6`) — the variable is in `dibbla.yaml` `environment:`, where the next deploy would put it back: remove the line, `dibbla secrets request <name> -d <alias>` for a new value, then deploy. `ROLE_FORBIDDEN` (exit `3`) — a viewer. On a Dibbla server without promotion the command says so and hands out no link (exit `1`) |
| **Exit codes** | As `secrets request`; `5` also for a folder that is not linked when `-d` is not given |
| **Example** | `dibbla env promote STRIPE_SECRET_KEY -d shop --title "Stripe secret key" --why "Roll the key in the Stripe dashboard first: the old one was visible as a setting."` |

### secrets delete

| Item | Details |
|------|---------|
| **Usage** | `dibbla secrets delete <name> [-d <alias>] [-s <service>] [--yes | -y]` |
| **Arguments** | `name` (required) |
| **Flags** | `--deployment`, `-d` — for deployment-scoped secret |
| | `--service`, `-s` — for per-service secret (requires `-d`) |
| | `--yes`, `-y` — skip confirmation |
| **Non-interactive** | Without a terminal on stdin and without `--yes`, the command refuses with exit 5 and makes zero requests, rather than printing `Deletion cancelled.` and exiting 0. Always pass `--yes` from scripts, CI and coding agents. |

---

## admin

Platform-admin commands gated by `DIBBLA_ADMIN_TOKEN`. The user's normal API token is **not** used; admin endpoints require a separate static token configured by the platform operator. If the token isn't configured server-side, the endpoints don't exist (the CLI will see a 404).

### admin reconcile

Force one synchronous orphan-resource sweep on the deploy-api instance. The reconciler normally runs on a periodic schedule; this command runs one tick immediately and prints the names of the K8s objects it deleted (or would have, depending on operator config).

| Item | Details |
|------|---------|
| **Usage** | `DIBBLA_ADMIN_TOKEN=<tok> dibbla admin reconcile` |
| **Flags** | `--json` — emit the raw JSON sweep result instead of human text |
| **Auth** | Reads `DIBBLA_ADMIN_TOKEN` from env. The user's API token is NOT used. `DIBBLA_API_URL` (or default) selects the deploy-api instance. |
| **Output** | `deployments`, `services`, `ingresses` — counts plus the names of the swept objects. |
| **Errors** | Missing token → exit 1 with prompt. 401 → "unauthorized; check DIBBLA_ADMIN_TOKEN". 404 → "admin endpoints not enabled on this deploy-api instance". 503 → "reconciler not configured". |

**Examples:**
```bash
DIBBLA_ADMIN_TOKEN=$ADMIN_TOKEN dibbla admin reconcile
DIBBLA_ADMIN_TOKEN=$ADMIN_TOKEN dibbla admin reconcile --json | jq '.deployments'
```

---

## workflows

Alias: `wf`. All workflow commands support these persistent flags:

| Flag | Description |
|------|-------------|
| `--output`, `-o` | Output format: `yaml`, `json`, or `table` |
| `--quiet`, `-q` | Minimal output |
| `--verbose`, `-v` | Show HTTP request/response details |

Every command in the workflow family (`workflows`/`wf`, `nodes`, `edges`, `inputs`, `tools`, `revisions`, `functions`) exits with a code that identifies the failure class, so a script can branch without scraping stderr:

| Code | Meaning |
|------|---------|
| `0` | Success |
| `1` | Everything else — network failure, unreadable file, bad flags |
| `3` | Not authorised (401/403) |
| `4` | Not found (404) |
| `5` | Validation or patch failure (422) |
| `6` | Already exists (409) |
| `7` | Timeout (408) |

Validation failures are printed grouped by rule, with the offending YAML location and the command that resolves it.

> **What is a workflow?** A typed DAG of function calls authored in slim YAML. A *workflow* is a stable name; a *revision* is an immutable snapshot of its YAML. `HEAD` is the mutable working revision that every command below modifies unless `--revision` is passed. See [workflows.md](workflows.md) for the model, the YAML format, node-type roles, validator errors, and canonical shapes.

### workflows list

| Item | Details |
|------|---------|
| **Usage** | `dibbla workflows list` |
| **Output** | Table: NAME, LABEL, NODES, HAS_API (default); or JSON/YAML with `-o` |

### workflows get

| Item | Details |
|------|---------|
| **Usage** | `dibbla workflows get <name>` |
| **Arguments** | `name` (required) — workflow name |
| **Flags** | `--revision` — get a specific revision |
| **Output** | YAML (default) or JSON with `-o json` |

### workflows create

| Item | Details |
|------|---------|
| **Usage** | `dibbla workflows create --file <path>` or `-f <path>` |
| **Flags** | `--file`, `-f` (required) — workflow definition file (YAML or JSON) |

### workflows update

Full replacement of HEAD — not a merge. The CLI sends an `If-Match` header containing the current ETag (fetched automatically from the existing workflow), so concurrent edits return `412` instead of silently clobbering whoever wrote last.

| Item | Details |
|------|---------|
| **Usage** | `dibbla workflows update <name> --file <path>` |
| **Arguments** | `name` (required) — workflow to replace |
| **Flags** | `--file`, `-f` (required) — workflow definition file (YAML or JSON) |
|  | `--force` — override the optimistic-concurrency check; overwrite even if HEAD has moved since the CLI last read it. Skip the `If-Match` precondition. |
| **Errors** | `412 Precondition Failed` with a JSON body of shape `{"error":"…","current_etag":"…","received_etag":"…"}` when another writer modified HEAD between the CLI's pre-update `wf get` and the `PUT`. Re-fetch with `wf get`, re-apply your changes, and retry — or pass `--force` to overwrite. |

**Agent guidance:** prefer the pull-merge-retry path over `--force`. The 412 is the system telling you a teammate (or the browser editor) shipped a change you didn't see; overriding it with `--force` may delete their work. Use `--force` only for known-overwrite cases (e.g. a CI job re-applying a stable golden definition).

### workflows delete

| Item | Details |
|------|---------|
| **Usage** | `dibbla workflows delete <name>` |
| **Arguments** | `name` (required) |
| **Flags** | `--yes` — skip confirmation |

### workflows validate

| Item | Details |
|------|---------|
| **Usage** | `dibbla workflows validate --file <path>` or `-f <path>` |
| **Flags** | `--file`, `-f` (required) — workflow definition to validate (not saved) |
| **Behavior** | Pure validation — never persists. Safe to run repeatedly during authoring. Returns the list of validation rule violations (`UNSATISFIED_INPUT`, `UNKNOWN_FUNCTION`, etc. — see [workflows.md](workflows.md) §10). |
| **Exit codes** | `0` valid; `5` invalid (findings printed grouped by rule); `1` on a transport or file error. Usable directly as a CI gate. |

### workflows execute

Execute a workflow over HTTP. Synchronous by default — the call blocks until the workflow's `api_response` node fires (server-side timeout: 30 min). For long-running or fire-and-forget runs, use `--async` to detach, or `--follow` to detach and tail logs in one command.

| Item | Details |
|------|---------|
| **Usage** | `dibbla workflows execute <name>` |
| **Arguments** | `name` (required) — workflow to execute |
| **Flags** | `--data` — inline JSON data to send |
| | `-F`, `--file` — JSON data file (note: short flag is `-F`, not `-f`, to free `-f` for `--follow`) |
| | `--node` — target a specific API node ID (only required when the workflow has multiple `api` nodes) |
| | `--async` — fire-and-forget: return `response_metadata` immediately and let the run continue in background |
| | `-f`, `--follow` — implies `--async`. Tail live logs to stdout until the run completes, then print the api_response payload. Exits 0 on the server-emitted `run_completed` sentinel |
| **Body shape** | JSON object **keyed by the `inputs:` names declared on the target `api` node** (e.g. `{"question":"…"}` if the api node has `inputs: [question]`). |
| **Response shape (sync, default)** | JSON object keyed by the `inputs:` names declared on the linked `api_response` node, plus `response_metadata: {run, node, workflow, timestamp}`. |
| **Response shape (`--async`)** | `{"response_metadata": {"run":"…", "node":"…", "workflow":"…"}}` only — the run is still in flight. Pair with `wf logs <runId> --follow` and/or `wf runs output <runId>` to retrieve progress and final output. |
| **Response shape (`--follow`)** | NDJSON log lines streamed to stdout, then a final JSON object identical to the sync response once the run finishes. |

**Examples:**
```
dibbla wf execute weather --data '{"question":"Berlin?"}'
dibbla wf execute weather --data '{"question":"…"}' --async       # returns immediately
dibbla wf execute weather --data '{"question":"…"}' --follow      # tail + final output
dibbla wf execute weather --file payload.json --follow
```

**Agent guidance:** prefer `--follow` for interactive debugging — you get live operational logs and the final api_response payload in one command. Use `--async` when dispatching many runs to inspect later via `wf runs list` + `wf runs output`. The default sync mode is fine for short, deterministic workflows but blocks the agent's terminal until the api_response fires.

### workflows url

| Item | Details |
|------|---------|
| **Usage** | `dibbla workflows url <name>` |
| **Arguments** | `name` (required) |
| **Flags** | `--revision` — URL for a specific revision |
| **Output** | Plain URL (default); JSON/YAML with `-o` |

### workflows api-docs

| Item | Details |
|------|---------|
| **Usage** | `dibbla workflows api-docs <name>` |
| **Arguments** | `name` (required) |
| **Flags** | `--revision` — docs for a specific revision |
| **Output** | Human-readable endpoint docs (default); JSON/YAML with `-o` |

### workflows logs

Tail structured operational logs for a workflow run. Logs are emitted by both `workflow-server` (orchestration) and `go-toolserver` (function/agent execution) and tagged with `run`, `workflow`, `node`, `level`, and `src`. Wire format matches `dibbla logs` (NDJSON over chunked HTTP) so the same renderer is reused.

| Item | Details |
|------|---------|
| **Usage** | `dibbla workflows logs <runId>` |
| **Arguments** | `runId` (required) — run id from a previous `wf execute` response or `wf runs list` |
| **Flags** | `--since <duration>` — backfill window for persisted entries (default `15m`) |
| | `-f`, `--follow` — keep the connection open; live entries stream until the run completes (server emits a `run_completed` sentinel) or you Ctrl-C |
| | `-n`, `--tail <N>` — show only the last N persisted entries (instead of the `--since` window) |
| | `--level <debug\|info\|warn\|error>` — minimum level to print (default `info`) |
| | `--json` — emit raw NDJSON instead of the human format |
| | `--no-color` — disable color output |
| **Behavior** | Finished runs short-circuit to historic-only and exit immediately — no waiting on a stream that has nothing to deliver. Live runs follow until `run_completed`. |
| **Persistence model** | WARN/ERROR + the `run_completed` sentinel are persisted to the database. INFO/DEBUG are live-only (no DB row). Tailing a quiet finished run will show essentially just `run completed`. |
| **Errors** | 404 if the run is not in the caller's organisation. |

**Examples:**
```
dibbla wf logs 020b1341-…                     # historic backfill (mostly WARN/ERROR)
dibbla wf logs 020b1341-… --follow             # live tail until the run completes
dibbla wf logs 020b1341-… --level debug -f     # see everything, including INFO/DEBUG
dibbla wf logs 020b1341-… --json | jq '.line'  # NDJSON for scripting
```

**Agent guidance:** for an in-flight run, `--follow` is the equivalent of `dibbla logs -f` for deployed apps — it's the primary "what is the workflow doing right now" view. For a finished run, the most useful artefact is usually `wf runs output <runId>` (the api_response payload), not the logs — INFO/DEBUG aren't persisted, so a clean run's historic tail is essentially empty.

---

## runs

Inspect workflow runs independent of any specific workflow command — useful when you have a run id but don't want to look up the workflow first, or when listing recent runs across all workflows.

### runs list

| Item | Details |
|------|---------|
| **Usage** | `dibbla wf runs list` |
| **Flags** | `-w`, `--workflow <name>` — filter by workflow name (matches both `name` and the `name/HEAD` canonical form) |
| | `-n`, `--limit <N>` — max rows (default 50, server caps at 500) |
| **Output** | Table (`ID`, `WORKFLOW`, `STARTED`) by default; JSON or YAML with `-o`. |

**Examples:**
```
dibbla wf runs list                       # 50 most recent runs across all workflows
dibbla wf runs list -w chat_agent         # only chat_agent runs
dibbla wf runs list -n 200 -o json        # raw JSON, scriptable
```

### runs output

| Item | Details |
|------|---------|
| **Usage** | `dibbla wf runs output <runId>` |
| **Arguments** | `runId` (required) — id of a finished run |
| **Output** | JSON object: the api_response payload merged with `response_metadata`. Same shape as a synchronous `wf execute` response. |
| **Errors** | 404 if the run isn't in the caller's organisation, hasn't reached an api_response yet, or the workflow has no api_response node. |

**Examples:**
```
dibbla wf runs output 020b1341-…
dibbla wf runs output 020b1341-… -o yaml
```

**Agent guidance:** the canonical async loop is `wf execute --async` → capture the run id from `response_metadata.run` → `wf logs <runId> -f` for live progress → `wf runs output <runId>` for the final payload. When the user asks "what did this run actually return", this is the command — `wf logs` is operational, not product output.

---

## nodes

> All `nodes` / `edges` / `inputs` / `tools` commands patch the workflow's HEAD revision. They do **not** auto-snapshot — pair risky patch sequences with `dibbla revisions create <workflow>` before and after for safe rollback.

### nodes add

| Item | Details |
|------|---------|
| **Usage** | `dibbla nodes add <workflow>` |
| **Arguments** | `workflow` (required) — target workflow name |
| **Flags** | `--file`, `-f` — node definition file (YAML/JSON) |
| | `--inline` — inline node definition (JSON string) |
| **Rule** | Either `--file` or `--inline` is required |

### nodes remove

| Item | Details |
|------|---------|
| **Usage** | `dibbla nodes remove <workflow> <node_id>` |
| **Arguments** | `workflow` (required), `node_id` (required) |
| **Flags** | `--yes` — skip confirmation |

---

## edges

### edges add

| Item | Details |
|------|---------|
| **Usage** | `dibbla edges add <workflow> "<src.port -> tgt.port>"` |
| **Arguments** | `workflow` (required), edge spec (required) |

### edges remove

| Item | Details |
|------|---------|
| **Usage** | `dibbla edges remove <workflow> "<src.port -> tgt.port>"` |
| **Arguments** | `workflow` (required), edge spec (required) |

### edges list

| Item | Details |
|------|---------|
| **Usage** | `dibbla edges list <workflow>` |
| **Arguments** | `workflow` (required) |
| **Output** | Table (default); JSON/YAML with `-o` |

---

## inputs

### inputs set

| Item | Details |
|------|---------|
| **Usage** | `dibbla inputs set <workflow> <node> <input> <value>` |
| **Arguments** | `workflow`, `node`, `input`, `value` (all required) |
| **Flags** | `--null` — set value to null instead of string |

---

## tools

### tools add

| Item | Details |
|------|---------|
| **Usage** | `dibbla tools add <workflow> <agent> <tool>` |
| **Arguments** | `workflow`, `agent` (node ID), `tool` (all required) |

### tools remove

| Item | Details |
|------|---------|
| **Usage** | `dibbla tools remove <workflow> <agent> <tool>` |
| **Arguments** | `workflow`, `agent` (node ID), `tool` (all required) |

---

## revisions

Alias: `rev`.

### revisions list

| Item | Details |
|------|---------|
| **Usage** | `dibbla revisions list <workflow>` |
| **Arguments** | `workflow` (required) |
| **Output** | Table: ID, TIMESTAMP, LABEL (default); JSON/YAML with `-o` |

### revisions create

| Item | Details |
|------|---------|
| **Usage** | `dibbla revisions create <workflow>` |
| **Arguments** | `workflow` (required) |
| **Output** | Revision ID (with `-q` prints only the ID) |

### revisions restore

| Item | Details |
|------|---------|
| **Usage** | `dibbla revisions restore <workflow> <revision_id>` |
| **Arguments** | `workflow` (required), `revision_id` (required) |
| **Behavior** | Makes `<revision_id>` the new HEAD by overwriting the current HEAD. **Not** a checkout — once HEAD is overwritten, the previous HEAD is lost unless it had been snapshotted. Always run `revisions create` first if the current HEAD is worth keeping. |

---

## functions

Alias: `fn`.

### functions list

| Item | Details |
|------|---------|
| **Usage** | `dibbla functions list` |
| **Flags** | `--server` — filter by server name |
| | `--tag` — filter by tag |
| **Output** | Table: NAME, SERVER, DESCRIPTION, TOOLS (default); JSON/YAML with `-o` |

### functions get

| Item | Details |
|------|---------|
| **Usage** | `dibbla functions get <server> <name>` |
| **Arguments** | `server` (required), `name` (required) |
| **Output** | YAML (default) or JSON with `-o json`. The `inputs` and `outputs` blocks include each field's actual Go-reflected type: `boolean`, `integer`, `float`, or `string`. |

**Agent guidance:** since the field-types fix, `fn get` is the **trusted source of truth** for input/output types. Older cached output (or pre-fix workflow YAML files saved to disk) may report everything as `string`; treat post-fix `fn get` as authoritative, and reach for the function source at `go-toolserver/functions/<name>/function.go` if `fn get` and a workflow's hardcoded type still disagree. Mismatched types fail at runtime with `cannot unmarshal X into Go struct field Inputs.Y of type Z`.


### functions exposed

| Item | Details |
|------|---------|
| **Usage** | `dibbla functions exposed` |
| **Output** | Table: NAME, SERVER, MIN ROLE, ENABLED, REGISTERED, EXPOSABLE (default); JSON/YAML with `-o` |
| **Behavior** | Lists the organization's function exposures — the functions members (and their agents) can call directly: as `platform_tools` on the Dibbla MCP connector, with `dibbla fn invoke`, or over the API. REGISTERED `false` means the function's worker is not connected right now; the exposure stays and the tool is offered again when it registers. EXPOSABLE `false` on a registered function means it is not available as a tool (agents and platform-internal functions): nothing can call it, and `dibbla fn unexpose` removes the row. `-` means the server did not say. |

### functions expose

| Item | Details |
|------|---------|
| **Usage** | `dibbla functions expose <server> <name> [--min-role viewer\|developer\|admin\|owner] [--disabled]` |
| **Arguments** | `server` (required), `name` (required) — a function currently in `functions list` |
| **Flags** | `--min-role` — lowest organization role that may call the tool (default `viewer`, i.e. any member; there is no `member` role) |
| | `--disabled` — record the exposure but do not offer the tool yet |
| **Role** | admin or owner (enforced server-side) |
| **Behavior** | Upsert: running it again on an exposed function updates its min role and enabled state. Prints the resulting exposure. Refusals: a function that is not available as a tool — agents, and platform built-ins that are not opted in for direct calls — cannot be exposed (400); your organization's own non-agent functions can; an unregistered function is 404; the 101st enabled exposure is refused (409 `EXPOSURE_LIMIT`, exit 6) — unexpose one first. |

### functions unexpose

| Item | Details |
|------|---------|
| **Usage** | `dibbla functions unexpose <server> <name> [-y]` |
| **Role** | admin or owner |
| **Behavior** | Removes the exposure; members lose the tool at their next tool listing. Recorded invocations are kept. Prompts unless `--yes`. To hide the tool without forgetting the policy, use `expose … --disabled` instead. |

### functions invocations

| Item | Details |
|------|---------|
| **Usage** | `dibbla functions invocations [--server <s>] [--function <name>] [--source mcp\|api\|cli] [--user <id>] [--since <RFC3339\|unix>] [-n <N>]` |
| **Output** | Table: ID, WHEN, FUNCTION (`server/name`), SOURCE, USER, STATUS, DURATION, ERROR (default, newest first); JSON/YAML with `-o` |
| **Behavior** | Every call to an exposed function — through the MCP connector or the API — is recorded as a **tool invocation**, a sibling of a workflow run that never appears in `wf runs list`. ERROR shows the failure summary, or the error code when there is none. |

### functions invocation

| Item | Details |
|------|---------|
| **Usage** | `dibbla functions invocation <id> [--logs]` |
| **Output** | YAML (default) or JSON with `-o json`: caller, source, status, duration, input/output sizes and digests, result preview |
| **Flags** | `--logs` — also print the log lines the function emitted during the call, in the same format as `dibbla wf logs` |

### functions invoke

| Item | Details |
|------|---------|
| **Usage** | `dibbla functions invoke <server> <name> [--input '<json object>' \| -f <file\|->]` |
| **Arguments** | `server`, `name` — an exposed function from `functions exposed` |
| **Flags** | `--input` — the function's inputs as a JSON object; `-f` reads the same JSON from a file, `-` for stdin. Neither means `{}`. |
| **Output** | YAML (default) or JSON with `-o json`: `invocation_id`, `status`, `duration_ms` and the function's `result` |
| **Behavior** | Calls the function directly, outside any workflow, synchronously (the engine waits up to 30 s) and records a tool invocation with source `cli`. Same endpoint and body as the connector's `platform_tools action=invoke`. Refusals: not registered / not exposed / disabled are one 404 (exit 4) on purpose; a min role above yours is 403 (exit 3); a function that fails is 502 with its error, recorded in the ledger (`fn invocation <id> --logs`); a timeout is 504 and the invocation is recorded as timed out; inputs over 64 KiB are 400. |

**Agent guidance:** exposing is a policy decision for an admin, not a step in workflow authoring — a function does not need to be exposed to be used in a workflow. Reach for `fn exposed` / `fn invocations` when someone asks "which of our functions can agents call directly" or "who called this tool, and what happened".

---

---

## Summary table

| Area | Command | Purpose |
|------|---------|---------|
| Auth | `dibbla login [api_url]` | Interactive browser/paste login (real TTY) |
| Auth | `dibbla login --browser` | Non-TTY browser OAuth (Claude Code, agent shells) |
| Auth | `dibbla login --api-key <token>` | Headless token login (CI, scripted) |
| Auth | `dibbla login --context <name>` | Add a second server without replacing the first |
| Auth | `dibbla logout` | Log out of the context in use (`--all` for every context) |
| Auth | `dibbla context list` | List the API servers you are logged in to |
| Auth | `dibbla context use <name>` | Talk to that server from now on |
| Auth | `dibbla context current` | Print the context the next command would use |
| Auth | `dibbla context rm <name>` | Remove a context and its stored token |
| Auth | `dibbla --context <name> <cmd>` | Use that server for one invocation |
| Auth | `dibbla org list` | Organizations you belong to on the active context's server |
| Auth | `dibbla org use <name>` | Act as that organization on the active context |
| Auth | `dibbla org clear` | Back to your account's default organization |
| Auth | `dibbla --org <id> <cmd>` | Act as that organization for one invocation |
| Run | `dibbla run [path\|url]` | Execute a dibbla-task.yaml pipeline locally |
| Run | `dibbla run --preview <arg>` | Parse + print execution plan (no execution) |
| Template | `dibbla template list` | List available templates from the hosted manifest |
| Template | `dibbla template install <id> [<dir>]` | Materialize a template into a directory and run its bootstrap |
| Feedback | `dibbla feedback <message>` | Send feedback |
| Feedback | `dibbla feedback list` | List feedback |
| Feedback | `dibbla feedback delete <id>` | Delete feedback |
| Deploy | `dibbla deploy [path]` | Deploy app from directory |
| Deploy | `dibbla deploy cancel <alias>` | Stop the deploy in progress for an app and free it for the next deploy (the one a dropped connection left running) |
| Deploy | `dibbla deploy status <operation-id> [--follow] [--json]` | Show or follow a deploy the platform started from an accepted `git push` to `main` (the push prints the id as `operation: deployment:…`); `--follow` streams build log + rollout and exits with the deploy's code |
| Clone | `dibbla clone <app> [--ref <sha>] [--into <dir>]` | Clone the deploy history of an app (changes go back with `dibbla deploy`) |
| Apps | `dibbla apps list` | List deployments |
| Apps | `dibbla apps update <alias> ...` | Update env, replicas, cpu, memory, port, login guard |
| Apps | `dibbla apps delete <alias>` | Delete deployment |
| Apps | `dibbla apps maintenance status\|enable\|run\|runs <alias>` | Maintenance and Support (AI) |
| Apps | `dibbla apps proposals list\|show\|approve\|deny\|retry` | Change queue |
| Db | `dibbla db list [-q]` | List databases |
| Db | `dibbla db create [name]` | Create database |
| Db | `dibbla db delete <name>` | Delete database |
| Db | `dibbla db dump <name> [-o file]` | Download dump |
| Db | `dibbla db restore <name> -f <file>` | Restore from dump |
| Db | `dibbla db connect <name> [-q]` | Connection string — its password is your API token; an agent uses it only inside `$(...)` |
| Secrets | `dibbla secrets list [-d alias]` | List global or app secrets |
| Secrets | `dibbla secrets request <name> [-d alias] [--title …] [--why …]` | A one-time link where the person enters the value in Dibbla Console — when they chose it; `--status <id> --wait` to wait |
| Secrets | `dibbla secrets set <name> [-d alias]` | Create/update secret — run by the person: paste, one Enter (`--multiline` for several lines); shows a character count, never the value |
| Env | `dibbla env promote <name> [-d alias]` | Plain env var → secret, with a new value entered on a page; env var removed, app restarted |
| Secrets | `dibbla secrets import <file> [-d alias] [--dry-run]` | Bulk-load a `.env` file into secrets (no redeploy) |
| Secrets | `dibbla secrets get <name>` | Removed — secrets are write-only; explains and exits 1 |
| Secrets | `dibbla secrets delete <name> [-d alias]` | Delete secret |
| Workflows | `dibbla workflows list` | List all workflows |
| Workflows | `dibbla workflows get <name>` | Get workflow definition |
| Workflows | `dibbla workflows create -f <file>` | Create workflow from file |
| Workflows | `dibbla workflows update <name> -f <file>` | Replace workflow definition |
| Workflows | `dibbla workflows delete <name>` | Delete workflow |
| Workflows | `dibbla workflows validate -f <file>` | Validate without saving |
| Workflows | `dibbla workflows execute <name>` | Execute workflow |
| Workflows | `dibbla workflows url <name>` | Get UI URL |
| Workflows | `dibbla workflows api-docs <name>` | Show API endpoint docs |
| Nodes | `dibbla nodes add <wf> -f <file>` | Add node to workflow |
| Nodes | `dibbla nodes remove <wf> <id>` | Remove node |
| Edges | `dibbla edges add <wf> "<edge>"` | Add edge |
| Edges | `dibbla edges remove <wf> "<edge>"` | Remove edge |
| Edges | `dibbla edges list <wf>` | List edges |
| Inputs | `dibbla inputs set <wf> <node> <input> <val>` | Set node input |
| Tools | `dibbla tools add <wf> <agent> <tool>` | Add tool to agent |
| Tools | `dibbla tools remove <wf> <agent> <tool>` | Remove tool from agent |
| Revisions | `dibbla revisions list <wf>` | List revisions |
| Revisions | `dibbla revisions create <wf>` | Create snapshot |
| Revisions | `dibbla revisions restore <wf> <id>` | Restore revision |
| Functions | `dibbla functions list` | List available functions |
| Functions | `dibbla functions get <server> <name>` | Get function details |
| Functions | `dibbla functions exposed` | List functions exposed as MCP tools |
| Functions | `dibbla functions expose <server> <name> [--min-role <role>] [--disabled]` | Expose a function as an MCP tool (admin) |
| Functions | `dibbla functions unexpose <server> <name> [-y]` | Stop exposing a function (admin) |
| Functions | `dibbla functions invocations [filters]` | List calls made to exposed functions |
| Functions | `dibbla functions invocation <id> [--logs]` | Show one call, optionally with its logs |
| Functions | `dibbla functions invoke <server> <name> [--input <json> \| -f <file>]` | Call an exposed function directly (source `cli`) |

### Complete Security scan findings

`dibbla apps findings <alias> --all --json` reads every finding from the existing
Security scan. It does not start a scan or change anything. Report `status`,
`errors`, revision, timestamps and `running` with the findings. A missing,
unavailable, running, partial or failed scan is never clean, and an older report
with `running=false` says nothing definitive about the running revision.

For manual pagination use `--limit 1..200` (default 50), then pass `next_cursor`
as `--cursor` until `has_more=false`. Keep the filters unchanged. `--min-severity`
keeps that severity and above including secrets; `--fixable-only` keeps fixable
vulnerabilities plus secrets. `--kind vulnerability|secret`, `--service <name>`
(excludes source secrets) and `--deployment-id <revision>` narrow the request.
The JSON contains all package/version/service/severity/advisory/fix facts and
safe secret locations. Never infer completeness from the first page's count.

`SCAN_CHANGED` (exit 6) requires discarding all pages and starting again.
`--all` buffers pages and emits nothing if one fails; it cannot be combined with
`--cursor`. Exit 0 means successful reading, not a clean scan. No local scanning
software, build or deployment is needed for this read.

In an interactive terminal, `apps get` and `apps findings` can show one
Gardener tip after the result when a current finding has a package update.
It includes the monthly price per app. Both commands and all pages share
one tip per app in seven days. CI, `--quiet`, `--json`, pipes and redirection
skip it. Only at the user's request, add `--no-gardener-tips` to either
command to stop tips for their account across apps and organizations on
this server. The choice persists in the local CLI configuration directory.
It leaves `dibbla apps maintenance status <alias>` available.

### Temporary Security scan of source

For the complete correction loop, first read all deployed findings with
`dibbla apps findings myapp --all --json`, then scan the unchanged local source
as a baseline. Make only the change the user authorized, scan the changed
source, compare the two still-available reports and end both runs. Keep coverage,
database changes and what needs a build in the explanation. No local scanner
installation is needed. The MCP connector has the same lifecycle for clients
with file access; use its own connector skill for the upload procedure.
An ordinary deployment remains a separate action and creates a fresh image and
secret report, rather than promoting either test result.

For an existing app, test an archive without deployment:

```sh
dibbla apps scan start myapp --archive source.tar.gz --json
dibbla apps scan status myapp <scan-id> --json
dibbla apps scan result myapp <scan-id> --json
dibbla apps scan compare myapp <base-scan-id> <head-scan-id> [--image] --json
dibbla apps scan end myapp <scan-id> --json
```

Create a tar.gz of the code to inspect, containing regular files/directories
only. Do not install packages or execute project scripts to prepare it. Keep the
request ID printed on stderr: after a lost response, repeat `start` with the
same archive and `--request-id <request-id>`. Changed code needs a new ID.
An interrupted or failed scan is not clean; read `status` and `error_code` and
use a new request ID if another scan is needed. `--json` includes API errors.

Coverage is secrets and lock-file dependencies. Secrets report file, line and
rule, never the value. Dependencies are read from the archive's lock files
without installing anything; each vulnerability names `package`, `version`,
`fixed_in`, the `file` it was declared in and the `service`. Verified with real
files: `package-lock.json`, `pnpm-lock.yaml`, `bun.lock`, `go.mod`, `uv.lock`,
and `requirements*.txt` with exact `==` pins. Read `dependencies.status` and
`dependencies.gaps` before concluding anything: `partial`, `failed` or
`no_dependency_files` means some files were not checked (for example
`bun.lockb`, a `package.json` without a lock file, unpinned requirements). To
check a fix, update the lock file (not only the manifest), make a new archive,
start a new scan, and run `compare` (below). Image/OS packages, the language
runtime and dependencies resolved during a build, nested archives, encoded
secrets and git history are not checked. Do not call existing deployed findings
resolved because they are absent here. This does not build or deploy and does not change
the running app's report, finding status or notifications. Ordinary deployment
still produces the deployed revision's full Security scan.

**Comparing two scans (the fix loop).** Scan before the change (base), change
the code and lock files, scan again (head), then while both runs still exist:
`dibbla apps scan compare myapp <base-id> <head-id> --json`. Each entry in
`findings` has a `change`:

- `new` / `persisting` / `not_detected` — only where both reports fully read the
  file. A dependency is matched by service, package and advisory, not version:
  a bump that still carries the advisory is `persisting` with
  `base_dependency.versions` and `head_dependency.versions`; bump further to
  `fixed_in`.
- `unverifiable` — in base, but head could not check it (`reason`: the file is
  gone, a gap code such as `INCOMPLETE_VERSIONS`, or a failed dependency part).
  It is **not fixed**; restore coverage and scan again.
- `newly_covered` — head found it in a file base did not fully read; it was not
  introduced by your change.

`attribution` on `new`/`not_detected` is `submitted_code` only when
`comparable.database` is `same` (or not needed) and the scanners match;
otherwise it is `submitted_code_or_database` / `submitted_code_or_scanner`, and
`limitations` explains why. Report those as "not detected, possibly because the
vulnerability database changed", never as fixed by you. A `not_detected` secret
may still be valid and in git history: tell the owner to rotate it.

`--image` adds `image`: the running app's stored image SBOM re-matched against
today's database, with `origin.deployment_id`/`commit_sha` and the database
date. These are the deployed images' findings, not your submitted code's.
`in_head_source: present` means the head source report still shows the same
advisory; `absent` or `os_package` means only a deployment and its Security
scan can verify it. **Image/OS findings are never resolved by a source report.**
`image.status: missing_sbom` says no SBOM is kept — then nothing about the
images is known. Nothing is built or deployed, and the app's Security scan,
findings and notifications are unchanged.

The comparison is not stored. A missing, expired, ended or unfinished report
fails with `SCAN_GONE` (410) or `SCAN_NOT_COMPLETED` (409) naming `base` or
`head` — never an empty comparison; start a new scan. When you have the result,
end both runs.

Read the report as often as needed, then **always run `end`**. End removes all
server copies. The default absolute TTL is 60 minutes from creation; polling
and retries do not extend it. Gone/expired reports are errors, never empty
findings. There is no permanent test history. Limits: 50 MiB compressed,
200 MiB expanded including headers, 10,000 entries, two minutes for upload and
scan, two simultaneous scans globally, four unclosed runs per organization.
A successful command is not a guarantee that no secrets were found.
