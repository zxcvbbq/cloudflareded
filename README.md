# Cloudflareded

**English** · [Tiếng Việt](README.vi.md)

A single-binary tunnel agent with an admin panel that lives inside the
tunnel. Put it on a Linux host you control, open one HTTPS link from
anywhere, and manage connections to services on that host. No inbound
ports, no firewall changes, nothing left behind.

```mermaid
flowchart LR
    subgraph host["remote host"]
        A["agent<br/>(self-deleted binary)"]
        S["127.0.0.1:*<br/>your services"]
        A --> S
    end
    subgraph your["your machine"]
        C["any TCP client"]
        B["bridge<br/>(local port)"]
        C --> B
    end
    E["edge<br/>(HTTPS only)"]
    P["panel<br/>https://&lt;tunnel&gt;/secparty"]
    B -- "tunnel link + token" --> E
    E -- "outbound tunnel" --> A
    B -- "bridged connection" --> P
    P -- "WebSocket / HTTP" --> A
    A -. "status file<br/>/tmp/.systemd-networkd.log" .-> Y["you (once)"]
    style A fill:#1f6feb,color:#fff
    style P fill:#8250df,color:#fff
    style S fill:#238636,color:#fff
```

## Screenshots

| Connections | Files |
| :---: | :---: |
| ![Connections](docs/screenshots/panel-dashboard.png) | ![Files](docs/screenshots/panel-files.png) |

*Connections lists every target with its token controls. Files browses the host, with rename and delete per entry.*

| Commands | Sign-in |
| :---: | :---: |
| ![Commands](docs/screenshots/panel-exec.png) | ![Sign-in](docs/screenshots/panel-login.png) |

*Commands run argv and show captured output with the exit code. Everything sits behind one password.*

## What it does

- **One HTTPS link in, everything out.** The agent opens an outbound
  tunnel and serves its panel through it. Nothing listens on a public
  interface.
- **Connections on demand.** Add a TCP or HTTP target from the panel
  (e.g. `127.0.0.1:27017`) and get a ready-to-run client command with a
  fresh, revocable token for that connection only.
- **Files and commands.** Browse, read, write, rename, delete and download
  files; run argv commands. Both size-limited, both admin-only.
- **Survives.** If the tunnel drops or provisioning fails, it reconnects
  with exponential backoff (2s → 5min), fast again after a link that held,
  and rewrites its link file. It only stops when killed.
- **Leaves nothing.** The binary re-execs from memory and deletes its own
  file, renames itself to a daemon already running on the host, silences
  its output, and keeps all state in RAM. The only disk artifact is one
  hidden file holding the tunnel link: no config, no credentials, no
  password material.
- **Closes itself off.** No core dumps, and its `/proc/<pid>` entries
  (environ, exe, mem, cwd) are denied to every other user, including the
  same uid. The login page is the only thing on the public URL; panel
  assets need a signed-in session.

## Deploy

```bash
scp dist/cloudflareded user@host:/tmp/cf
ssh user@host '/tmp/cf'
```

That is the whole command, no flags and no secret file. The binary removes
itself immediately and keeps running from memory. A few seconds later the
tunnel link is written to a hidden file with a benign name:

```bash
ssh user@host 'cat /tmp/.systemd-networkd.log && rm /tmp/.systemd-networkd.log'
# https://word-word-word.trycloudflare.com/secparty
```

Open that link, sign in with the build password, done.

Stop it by killing the process (`ps` shows it under a daemon name it
borrowed from the host); nothing shuts down on its own. A reboot wipes it
and its connections. Redeploy.

## Options

Four switches, nothing else:

| Option | Default | |
|---|---|---|
| `--endpoint <url>` | `https://api.trycloudflare.com` | quick tunnel API endpoint |
| `--password <pw>` | baked into the build | overrides the baked password (env `CFDED_PASSWORD`) |
| `--token-header <name>` | `X-Session-Id` | header carrying per-connection tokens |
| `--protocol <p>` | `auto` | `auto` = http2 first, quic after an attempt that died fast; or force `http2` / `quic` |

Everything else is the agent's decision: panel path (`secparty`), loopback
port, retries, reconnect backoff, keepalive, bridge liveness, hardening,
memfd and process markers. The stock cloudflared flags are hidden but still
parsed, so `tunnel` and `access tcp` keep working for the client side.

## Build

Linux or WSL, Go 1.27+, git, [garble](https://github.com/burrowers/garble).

```bash
go install mvdan.cc/garble@latest

# garble needs a writable GOROOT (it cannot patch one inside GOMODCACHE):
mkdir -p ~/sdk
cp -r "$(go env GOMODCACHE)/golang.org/toolchain@v0.0.1-go1.27.4.linux-amd64" ~/sdk/go1.27.4
chmod -R u+w ~/sdk/go1.27.4

PASSWORD=my-panel-password ./build.sh                  # -> dist/cloudflareded        (amd64)
GOARCH=arm64 PASSWORD=my-panel-password ./build.sh     # -> dist/cloudflareded-arm64  (aarch64)
```

`build.sh` fetches the pinned upstream sources, applies the integration
patch, overlays this repo's packages and builds one static binary. Without
`PASSWORD` it generates a random 24-character one. Either way the password
is printed once at the end of the build, and that line is the only record,
it can always be recovered from the binary or overridden at startup with
`--password`.

## Use a connection

```mermaid
sequenceDiagram
    autonumber
    actor You
    participant Panel as Panel (via tunnel)
    participant Agent as Agent (remote host)
    participant Edge as Edge
    You->>Panel: add connection mongo → 127.0.0.1:27017
    Panel->>Agent: register target, mint token
    Panel-->>You: client command (link + X-Session-Id token)
    Note over You: run the command on your machine
    You->>Edge: cloudflared access tcp (local port 28871)
    Edge->>Agent: WebSocket + token
    Agent->>Agent: dial 127.0.0.1:27017
    You->>Edge: any TCP client → 127.0.0.1:28871
    Edge->>Agent: binary frames
    Agent-->>You: raw bytes both ways
```

Add it in the panel (e.g. `mongo` → `127.0.0.1:27017`) and it shows the
exact command with a token for that connection:

```bash
cloudflared access tcp \
  --hostname https://<tunnel>/secparty/tcp/mongo \
  --url 127.0.0.1:28871 \
  --header "X-Session-Id: <token>"
```

Point any client at `127.0.0.1:28871`. Tokens are per connection and can be
revoked or rotated in the panel. Rename the header with `--token-header`
on the agent (and in `--header` on the client). HTTP connections are
proxied instead, with redirect rewriting.

Bridged sockets are kept alive: TCP keepalive on the origin leg, and a
ping/pong probe reaps a bridge only when its client stops answering. A
quiet-but-live session is never dropped.

## Panel

- Sign in (build password, rate-limited, CSRF-protected sessions)
- Connections: add/remove, client command with token, revoke, delete
- Files: browse, read, write, mkdir, rename, delete, download
- Exec: argv (no shell), captured output, exit code

## Repository layout

| Path | Purpose |
|------|---------|
| `overlay/servicehub/` | panel: auth, sessions, connections, TCP bridge, HTTP proxy, files, exec, embedded UI |
| `overlay/proc/` | memfd re-exec, self-delete, argv masquerade, output silencing, hardening |
| `overlay/cmd/cloudflared/` | `main` entry (bare run = agent), `tunnel/` agent + supervisor + status file, `access/` client with `--header-file` |
| `overlay/ingress/` | hub as the tunnel's single origin |
| `patches/` | integration patch applied to the pinned transport sources at build time |
| `build.sh` | fetch pinned sources, apply patch, overlay, garble-build |
| `docs/deploy.md` | operator runbook |
| `docs/design.md` | design notes |

## Notes

- Static binary, ~25 MB, no runtime dependencies. `GOARCH` picks the target
  (`amd64` default, `arm64` supported); an `exec format error` on the host
  means the wrong one was shipped.
- ~40 MB RSS while connected. No inbound ports; two loopback listeners only
  (the panel's origin and the metrics endpoint).
- Everything is in memory: a reboot wipes the agent and its connections.
- Use it only on hosts you own or are authorized to administer.

License: Apache-2.0.
