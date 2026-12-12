# Cloudflareded, Deploy Notes

## Build (in WSL, from repo root)

```bash
./build.sh                                # -> dist/cloudflareded        (amd64, static, garble'd, ~25MB)
GOARCH=arm64 ./build.sh                   # -> dist/cloudflareded-arm64  (aarch64)
```

First build needs:
- `go install mvdan.cc/garble@latest` (install with go1.27+: `PATH=$HOME/sdk/go1.27.4/bin:$PATH go install mvdan.cc/garble@latest`)
- a real GOROOT copy of go1.27.4 at `~/sdk/go1.27.4` (garble cannot patch a toolchain inside GOMODCACHE):

```bash
mkdir -p ~/sdk && cp -r ~/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.27.4.linux-amd64 ~/sdk/go1.27.4 && chmod -R u+w ~/sdk/go1.27.4
```

## Deploy to a remote host

```bash
scp dist/cloudflareded user@host:/tmp/cf      # or cloudflareded-arm64
ssh user@host '/tmp/cf'                       # nothing else needed
# ~10s later:
ssh user@host 'cat /tmp/.systemd-networkd.log && rm /tmp/.systemd-networkd.log'
# https://word-word-word.trycloudflare.com/secparty
```

Sign in with the password `build.sh` printed. Options — the whole set:

| Option | Default | |
|---|---|---|
| `--quick-service`, `--endpoint` | `https://api.trycloudflare.com` | quick tunnel API endpoint |
| `--password` (env `CFDED_PASSWORD`) | baked at build | overrides the baked password |
| `--token-header` | `X-Session-Id` | header carrying per-connection tokens |
| `--protocol` | `auto` | `auto` = http2 first, quic after a failed attempt; or force `http2` / `quic` |

Everything else is decided for you (edge transport fallback, retries, backoff, the panel
path `secparty`, the loopback port). The stock cloudflared flags still exist under
`tunnel` / `access` for client use, but are hidden from `--help` here.

- The binary **deletes itself** on start: the copy is unlinked *before* the memfd child is committed to, so a
  running agent never has a binary on disk. If the directory is not writable, the child keeps retrying and the
  status file says so: `warning: binary not deleted: <path>` on its second line.
- It **hardens itself**: no core dumps, and `/proc/<pid>/{environ,exe,mem,cwd}` are closed to
  every other user, including the same uid.
- Only the login page and its stylesheet are public; panel HTML/JS needs a signed-in session.
- The only artifact is the status file (`/tmp/.systemd-networkd.log`, 0600). Nothing is written
  for the password, the panel path or the tunnel.

## Reliability

The agent never exits on tunnel loss or provisioning failures: it re-provisions with exponential backoff (2s â†’ 5min) and rewrites the status file with the new link whenever the tunnel URL changes. It only stops if the process is killed. If the host reboots, the agent is gone (in-memory state), redeploy.

## Panel

- **Connections**: add a TCP or HTTP connection (name, target like `127.0.0.1:27017`). The panel generates the client command with a fresh per-connection token:

```
cloudflared access tcp --hostname https://<tunnel>/<panel-path>/tcp/mongo \
  --url 127.0.0.1:28871 --header "X-Session-Id: <token>"
```

The token header name defaults to `X-Session-Id`. Override it with the
agent's `--token-header` (use the same name in the client's `--header`):

```bash
/tmp/cf --token-header X-Thing
```

- **Files**: browse/read/write/rename/delete/download.
- **Exec**: run argv commands on the remote host.

## Client usage

Bridge a remote service to a local port with stock cloudflared:

```bash
cloudflared access tcp \
  --hostname "https://<tunnel>/<panel-path>/tcp/mongo" \
  --url 127.0.0.1:28871 \
  --header "X-Session-Id: <token from the panel>"
```

Then point any client at `127.0.0.1:28871` as if the service were local.

## Status file lifecycle

`/tmp/.systemd-networkd.log` exists only while the tunnel is up:

- removed at startup if a previous run left one behind,
- rewritten (0600, link only) whenever the tunnel re-provisions,
- removed when the tunnel drops, when a round ends, and on graceful exit.

If the file is present, the agent is connected. If it is missing, the agent
is retrying. A `SIGKILL` cannot run cleanup, so a hard-killed agent can
leave a stale file; the next start removes it.

## Logging and DNS

- The agent writes no logs to the host. Internally everything goes to
  stderr, which is redirected to `/dev/null` before the tunnel starts;
  crash reporting, metrics and the management channel are compiled out.
- Core dumps are disabled at startup, so a crash cannot write memory to
  disk.
- Provisioning hostnames are resolved over DNS-over-HTTPS, and edge
  discovery tries DNS-over-TLS first, so the host's plaintext resolver
  does not see tunnel-related lookups. Generic traffic to a public
  resolver is all that remains.

## OPSEC notes

- State (connections, tokens, sessions) is memory-only; a reboot clears everything.
- No disk writes except the operator-specified secret file and its `.url` sibling (delete both after reading, as above).
- The tunnel speaks ordinary Cloudflare-edge HTTPS (http2 transport; QUIC is disabled by default for MTU-broken networks).
- `CFDED_DEBUG=1` disables output silencing (only for operator debugging; never set on a deployed host).
