<h1 align="center">Cloudflareded</h1>

<p align="center">
  <strong>English</strong> · <a href="README.vi.md" lang="vi">Tiếng Việt</a>
</p>

Cloudflareded is a Linux application with a web panel for managing TCP and HTTP
connections, browsing files, and running commands on the host. The application
and panel ship as a single executable.

The host opens an outbound tunnel to serve the panel over HTTPS. If the
connection drops, the application reconnects automatically. The panel URL
may change when it does.

## How Cloudflareded uses `cloudflared`

[`cloudflared`](https://github.com/cloudflare/cloudflared) is Cloudflare’s
open-source connector for [Cloudflare Tunnel](https://developers.cloudflare.com/cloudflare-one/networks/connectors/cloudflare-tunnel/).
It opens an outbound connection from the host to Cloudflare’s network and
forwards requests to local services.

Cloudflareded is an independent fork. It uses `cloudflared` for the tunnel and
adds a web panel with its own authentication, file manager, and command runner.
The official Cloudflare release does not include this panel.

<details>
<summary>Architecture diagram</summary>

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

</details>

## Admin panel

| Connections | Files |
| :---: | :---: |
| ![Services listed by name, type, and address](docs/screenshots/panel-dashboard.png) | ![Files and directories on the Linux host](docs/screenshots/panel-files.png) |

*The Connections tab lists services and their token controls. The Files tab shows files and directories on the host.*

| Commands | Sign-in |
| :---: | :---: |
| ![Command output and exit code](docs/screenshots/panel-exec.png) | ![Panel password form](docs/screenshots/panel-login.png) |

*The Commands tab shows program output and exit codes. The sign-in page limits failed login attempts.*

## Sessions and host activity

The application keeps sessions and connection settings in memory. Restarting
it clears that state. Files modified on the host and changes made by commands
can persist after a restart.

The Linux process runs from memory, attempts to delete its executable, and
can appear under another service’s name. It suppresses terminal output and
restricts access to process information.

> **Security note**
>
> The application writes the panel URL to a status file. Host and network logs
> may also retain records of activity. Treat the URL, access tokens, and build
> logs as sensitive data.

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

## Stop the tunnel (kill switch)

On the Linux host, stop the agent to close the tunnel and disconnect all
clients. Closing the browser leaves the agent running.

**Find the agent’s PID.** Run `sudo ss -ntup` and look for `pid=` beside the
outbound tunnel connection. The displayed process name can match a system
service, so avoid `pkill` and `killall`. Replace `PID` below with the numeric
process ID (greater than 1). Check the owner and start time against your records.
If you have the original build’s SHA-256 hash, compare it with the hash below.
**If you cannot verify the process, do not send a signal.**

```bash
ps -p PID -o pid,user,lstart,stat,comm
sudo sha256sum /proc/PID/exe
```

**Stop the verified process.** Run this as the process owner or an authorized
administrator.

```bash
kill -TERM -- PID
```

Allow time for shutdown, then repeat the `ps` check. If it shows no process,
the agent has exited. If the same agent is still running, verify the PID again
before forcing it to stop. Linux can reuse PIDs, and `SIGKILL` skips cleanup.

```bash
kill -KILL -- PID
```

## Options

| Option | Default | Description |
| :--- | :--- | :--- |
| `--endpoint <url>` | `https://api.trycloudflare.com` | quick tunnel API endpoint |
| `--password <pw>` | baked into the build | overrides the baked password (env `CFDED_PASSWORD`) |
| `--token-header <name>` | `X-Session-Id` | header carrying per-connection tokens |
| `--protocol <p>` | `auto` | `auto` = http2 first, quic after an attempt that died fast; or force `http2` / `quic` |

The application manages local ports, retry delays, and connection health
checks. It also accepts some `cloudflared` options that do not appear in
the help text.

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

`build.sh` combines the upstream source with this project’s changes to
produce a single executable.

The executable contains the admin password, and the build prints it to the
terminal. Sharing the executable or a saved build log can expose the password.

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

A session can stay active without transferring data. The application checks
whether the client still responds before closing a connection it considers
unreachable.

## Repository layout

| Path | Contents |
| :--- | :--- |
| `overlay/servicehub/` | Web interface, authentication, sessions, TCP and HTTP connections, files, and commands |
| `overlay/proc/` | Linux process lifecycle, executable deletion, and process name changes |
| `overlay/cmd/cloudflared/` | Command-line interface, tunnel management, and client code |
| `overlay/ingress/` | Integration between the tunnel and the panel |
| `patches/` | Changes to the upstream source code |
| `build.sh` | Build script |
| `docs/deploy.md` | Operations guide |
| `docs/design.md` | Design notes |

## System requirements and resource use

| Item | Details |
| :--- | :--- |
| Platform | Linux on `amd64` or `arm64` |
| Executable | About 25 MB, statically linked |
| Resident memory | About 40 MB while connected, depending on workload |
| Local listeners | The panel and metrics endpoint both listen on the loopback interface |

Use Cloudflareded only on hosts you own or have permission to administer.

## License

Apache-2.0
