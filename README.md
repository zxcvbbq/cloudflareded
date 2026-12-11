# Cloudflareded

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
    P["panel<br/>https://&lt;tunnel&gt;/&lt;random-path&gt;"]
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
  with exponential backoff (2s → 5min) and rewrites its link file. It only
  stops when killed.
- **Leaves nothing.** The binary re-execs from memory and deletes its own
  file, renames itself to a daemon already running on the host, silences
  its output, and keeps all state in RAM. The only disk artifact is one
  hidden file holding the tunnel link.

## Build

Linux or WSL, Go 1.27+, git, [garble](https://github.com/burrowers/garble).

```bash
go install mvdan.cc/garble@latest

# garble needs a writable GOROOT (it cannot patch one inside GOMODCACHE):
mkdir -p ~/sdk
cp -r "$(go env GOMODCACHE)/golang.org/toolchain@v0.0.1-go1.27.4.linux-amd64" ~/sdk/go1.27.4
chmod -R u+w ~/sdk/go1.27.4

./build.sh                              # -> dist/cloudflareded
PASSWORD=my-panel-password ./build.sh   # choose the panel password
```

`build.sh` generates a random 24-character panel password unless you pass
one, bakes it into the binary, and prints it once. The password exists only
in that build, keep the output if you want to log in later.

## Deploy

```bash
scp dist/cloudflareded user@host:/tmp/.s
ssh user@host '/tmp/.s agent --admin-secret-file /tmp/.s.k'
```

The binary removes itself immediately and keeps running from memory. After
a few seconds the tunnel link is written to a hidden file with a benign
name:

```bash
ssh user@host 'cat /tmp/.systemd-networkd.log && rm /tmp/.systemd-networkd.log /tmp/.s.k'
# https://word-word-word.trycloudflare.com/<panel-path>
```

Open that link and sign in with the build password. The panel path is
fixed to `secparty` by default; change it with `--hub-path` (pass an
empty value for a random one per deploy).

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

Or just add it in the panel (e.g. `mongo` → `127.0.0.1:27017`) and it
shows the exact command with a token for that connection:

```bash
cloudflared access tcp \
  --hostname https://<tunnel>/<panel-path>/tcp/mongo \
  --url 127.0.0.1:28871 \
  --header "X-Session-Id: <token>"
```

Point any client at `127.0.0.1:28871`. Tokens are per connection and can be
revoked or rotated in the panel. Rename the header with `--token-header`.
HTTP connections are proxied instead, with redirect rewriting.

## Panel

- Sign in (build password, rate-limited, CSRF-protected sessions)
- Connections: add/remove, client command with token, revoke, delete
- Files: browse, read, write, mkdir, rename, delete, download
- Exec: argv (no shell), captured output, exit code

## Repository layout

| Path | Purpose |
|------|---------|
| `overlay/servicehub/` | panel: auth, sessions, connections, TCP bridge, HTTP proxy, files, exec, embedded UI |
| `overlay/proc/` | memfd re-exec, self-delete, argv masquerade, output silencing |
| `overlay/cmd/cloudflared/tunnel/` | `agent` command, reconnect supervisor, status file |
| `overlay/ingress/` | hub as the tunnel's single origin |
| `patches/` | integration patch applied to the pinned transport sources at build time |
| `build.sh` | fetch pinned sources, apply patch, overlay, garble-build |
| `docs/deploy.md` | operator runbook |
| `docs/design.md` | design notes |

## Notes

- Static linux/amd64 binary, ~25 MB, no runtime dependencies.
- ~40 MB RSS while connected; no local listening ports except the panel's
  loopback origin.
- Everything is in memory: a reboot wipes the agent and its connections.
- Use it only on hosts you own or are authorized to administer.

License: Apache-2.0.
