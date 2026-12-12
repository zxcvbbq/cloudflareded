# Cloudflareded, Stealth Tunnel Agent, Design

Fork of upstream cloudflared (2026.12.0) rebuilt as a covert remote-access tunnel agent, reverse-engineered from the sample binary `cloudflared-linux-amd64-stealth` (a.k.a. `gcc`). No source exists for the sample; behavior was recovered from its string/symbol table and will be verified against the running binary in WSL (sample used as behavioral oracle).

## Intent and why

Operator needs to reach services on remote hosts (remote localhost) through a Cloudflare quick tunnel, controlled from a web admin panel served through the same tunnel, with the agent itself leaving minimal forensic traces on the remote host. The sample proved the concept; this fork reimplements it with the operator's own credentials, a non-fixed panel path, smaller footprint, and stronger OPSEC.

Flow: `operator client -> trycloudflare URL /<panel-path|/svc/<id>> -> agent on remote -> dial remote localhost:<port>`.

## Goals

- Full tunnel parity with the sample: quick tunnels (`trycloudflare.com`), dynamic TCP and HTTP service mapping to remote localhost targets, admin panel through the tunnel.
- Panel features: login (operator-chosen password), dashboard, service add/remove/update, file browser (ls/read/write/mkdir/rename/delete/download), exec, programmatic token API (`X-<name>-Token` style), CSRF protection.
- **Connection workflow:** adding a connection in the panel generates a ready-to-use client link, the full `cloudflared access tcp --hostname https://<tunnel>/<path>/tcp/<svc> --url 127.0.0.1:<localport> --header "X-Session-Id: <token>"` command, with a per-connection issued token, revocable from the panel.
- Stealth kit parity + improvements: self-delete of the on-disk binary, memfd re-exec, process name/argv masquerade, output silencing, daemonize.
- Operator's password delivered at deploy time (file or env), never baked into the binary.
- Panel path configurable per deployment (default: random, revealed once via secret file).
- Reduced footprint vs stock cloudflared (target: ≤ ~10 MB stripped binary, materially lower idle RAM than stock).
- **No remote-host traces:** no disk artifacts of any kind (no logs, config, state files); service registry, tokens, sessions all in-memory only (reboot clears); binary self-deletes after memfd re-exec; process name masqueraded from the host's live process list; all tunnel traffic appears as ordinary Cloudflare HTTPS.
- Single static linux/amd64 ELF, runs independently, no external files required at runtime.

## Non-goals

- Named tunnels / Cloudflare Zero Trust accounts (quick tunnels only, like the sample's default use).
- Windows/macOS agent targets (linux/amd64 only; build host is WSL).
- GUI desktop app, the panel is web UI served through the tunnel (matches sample and operator's confirmation).
- Hiding from EDR/kernels with eBPF monitoring; masquerade is userland (ps/top/argv), same as sample.

## Constraints

- Sample binaries at a private reference sample must not be modified or deleted; testing uses copies in WSL (copies self-delete on run).
- Admin page must be reachable from the operator machine via the tunnel link + panel path.
- All cloudflared edge-protocol behavior (QUIC/WebSocket to Cloudflare edge, reconnection, HA) stays untouched.

## Approaches considered

1. **Slim fork of upstream cloudflared (chosen).** Port stealth kit, rewrite panel, strip unused cloudflared subsystems. Proven edge behavior; moderate footprint. Selected because "keep every feature" and protocol fidelity dominate.
2. **Standalone minimal Go agent (http2 edge protocol only).** Smallest footprint but re-implements a semi-internal protocol; higher breakage risk. Deferred as a possible follow-up.
3. **Rust rewrite.** Rejected: cost vastly exceeds footprint gain over option 2.

## Architecture

### New/modified packages

- **`servicehub`** (new): embedded admin hub. Serves `/<hub-path>/…` through the tunnel proxy. Owns: session store (signed `__Host-…` cookie, CSRF), token store (issue/revoke, constant-time compare), service registry (TCP + HTTP origins, validate targets, forbid dialing the hub itself and forbidden CIDRs), reverse proxy for HTTP origins (path rewriting, response rewriting, host matching), TCP bridge over WebSocket for TCP origins, file API, exec API, audit log, body-size limits, login rate limiting. Assets (HTML/CSS/JS) embedded, neutral branding, no product-name strings.
- **`proc`** (new): stealth kit, linux-only. `selfDelete` (unlink `/proc/self/exe`, once), `launchFromMemfd` (memfd_create + fexecve re-exec, so the disk copy can be removed before the real process starts), `pickPname`/`applyPname`/`setCmdline` (argv masquerade; candidate names sampled from live `/proc/*/cmdline` at runtime, fallback to a built-in set), `silenceOutput` (fds to /dev/null), `legacyDaemonize` (re-exec daemonization), `WriteURL`/`CleanupURL`/`urlPath` (persist tunnel URL for local tooling, optional).
- **`cmd/cloudflared`**: new hidden top-level behavior/subcommand that composes: proc stealth setup → daemonize → quick tunnel up → hub serving through tunnel → apply masquerade. Stock subcommands remain but the agent entry is the default for this build.
- **Stripping**: metrics server, management log channel (outbound telemetry), hello server, ICMP proxies, WARP routing, DNS proxy, SSH/bastion/carrier, Access/OIDC SSO flows removed or compiled out; logger writes to memfd buffer or nowhere (no disk log files, improvement over sample's `/tmp/.systemd-networkd.log`).

### Panel protocol (parity with sample, verified against oracle)

- `GET  /<path>/` → login or dashboard
- `POST /<path>/login`, `POST /<path>/logout` (CSRF-checked, `__Host-` cookie, SameSite=Strict, Secure)
- `GET  /<path>/api/services` → list services
- `POST /<path>/admin/api/service.update|service.remove` (+ tcp open/close flow: `hub.tcp.open`, `hub.tcp.close`)
- `/<path>/tcp/<id>` → WebSocket bridge to `host:port` (token or session auth). **Client side**: readers bridge with stock `cloudflared access tcp --hostname https://<tunnel>/<path>/tcp/<svc> --url 127.0.0.1:<port> --header "X-Session-Id: <token>"`, i.e. WebSocket upgrade with the token in the `X-Session-Id` header, raw TCP bytes over binary WS frames. The bridge must accept exactly this (token header auth, binary stream both directions, no subprotocol requirements).
- `/<path>/http/<id>/` → reverse proxy to HTTP origin with location/response rewrite
- `/<path>/admin/files…`, `/<path>/admin/exec` → file ops + command exec (JSON APIs, size-limited)
- Programmatic auth via issued bearer token header; session auth for browser.

### Configuration & secrets

- Panel base path: fixed `secparty`, not a switch. Nothing needs to remember it between runs.
- Password: baked at build time (base64+XOR of the plaintext, fixed key), or overridden per run with `--password` / `CFDED_PASSWORD`. Nothing password-related is ever written to disk; `checkPassword` compares in constant time against the build password, falling back to the scrypt verifier only for the legacy secret-file form.
- No secret file, no config file: the status file (`/tmp/.systemd-networkd.log`, 0600) is the only disk artifact, and only while the tunnel is up.
- Bearer tokens for the TCP bridge are issued by the panel and revocable.

### Build & OPSEC hardening

- Build: `garble -tiny` + `-ldflags "-s -w"`; static (`CGO_ENABLED=0`), `GOARCH` selects amd64 (default) or arm64.
- No telemetry: management/argotunnel log channel and metrics disabled by default.
- Panel and hub listen only on loopback and only answer through the tunnel path; metrics/pprof endpoints removed.
- Login: scrypt verifier, constant-time compare, per-IP attempt rate limiting, no enumeration hints.
- Masquerade names runtime-sampled from real process table; spoofed argv set before tunnel start; cwd set to `/`.
- Per-launch markers: memfd name chosen from plausible cache names and `INVOCATION_ID` freshly random, so no two
  deployments share a string.
- `Harden()` at startup: `RLIMIT_CORE=0` and `PR_SET_DUMPABLE=0`, so no core dump can hold tokens and
  `/proc/<pid>/{environ,exe,mem,cwd}` are closed to other users, including the same uid.
- Public surface: only the login page and its stylesheet are served unauthenticated; no asset or response
  carries a tool-specific marker (session cookie `sid`, CSRF header `X-CSRF-Token`, metas `csrf`/`base`/
  `token-header`).
- Bridge liveness: TCP keepalive on the origin leg plus a ping/pong probe � a quiet-but-live client is never
  dropped, a vanished one is reaped within ~90s.
- Self-delete + memfd re-exec chain: on-disk path unlinked as soon as the memfd child is live.

## What's left to the builder

- Exact cloudflared seam for injecting the hub into the tunnel proxy (ingress vs origin wrapper), decide in implementation against the actual code.
- Final stripped feature list (grep-driven; keep anything the edge handshake needs).
- UI design of the panel (neutral, minimal, no branding).

## Verification

- Unit tests for servicehub (auth, CSRF, target validation, registry, proxy rewrite) and proc (selfDelete/memfd on a scratch binary).
- WSL integration run: launch built agent, confirm trycloudflare URL comes up, panel reachable through it, add TCP service to a local test listener, bridge data through, exec + file APIs work, process masquerade visible in `ps`, disk binary gone, no stray log files.
- Behavior diff against sample oracle for route shapes and headers where observable.
