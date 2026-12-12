#!/usr/bin/env bash
# Build Cloudflareded from a pinned upstream cloudflared checkout:
#   1. fetch cloudflared at the pinned commit
#   2. apply our integration patch
#   3. overlay the added packages/files
#   4. garble-build one static linux/amd64 binary with the panel password baked in
#
# Run inside Linux/WSL. Requires Go 1.27+, git, garble, and a real GOROOT
# (garble cannot patch a toolchain inside GOMODCACHE).
set -euo pipefail
cd "$(dirname "$0")"

UPSTREAM_REPO="${UPSTREAM_REPO:-https://github.com/cloudflare/cloudflared}"
UPSTREAM_COMMIT="${UPSTREAM_COMMIT:-5849a9f0}"

GARBLE="$(command -v garble || echo "$HOME/go/bin/garble")"
export GOROOT="${GOROOT:-$HOME/sdk/go1.27.4}"
export PATH="$GOROOT/bin:$PATH"
export GOTOOLCHAIN=local
export CGO_ENABLED=0
# Target arch: GOARCH=amd64 (default) or arm64 — must match the target host
# (`ssh user@host uname -m`: x86_64 -> amd64, aarch64 -> arm64).
GOARCH="${GOARCH:-amd64}"
OUT="cloudflareded"
[ "$GOARCH" != "amd64" ] && OUT="cloudflareded-$GOARCH"

# Panel password: PASSWORD=<pw> overrides; otherwise a fresh random one is
# generated per build and baked in (never written to the host).
if [ -z "${PASSWORD:-}" ]; then
  # (head-then-filter avoids tr seeing SIGPIPE under pipefail)
  PASSWORD=$(head -c 256 /dev/urandom | tr -dc 'A-Za-z0-9' | head -c 24)
fi

# The patched source tree lives inside this folder, so one directory holds
# everything: our sources, the generated build tree, and the binary.
BUILD="$OLDPWD/build"
SRC="$BUILD/src"
rm -rf "$BUILD"
mkdir -p "$BUILD" "$OLDPWD/dist"

git clone --quiet --no-tags "$UPSTREAM_REPO" "$SRC"
git -C "$SRC" checkout -q "$UPSTREAM_COMMIT"
git -C "$SRC" apply --whitespace=nowarn "$OLDPWD/patches/0001-agent-integration.patch"
cp -r overlay/. "$SRC"/

# Obfuscate the password so it does not appear as plaintext in the binary
# (must match servicehub.passwordXORKey).
ENCODED=$(python3 - "$PASSWORD" <<'PY'
import base64, sys
key = b"cfded-static-key-v1"
pw = sys.argv[1].encode()
print(base64.b64encode(bytes(c ^ key[i % len(key)] for i, c in enumerate(pw))).decode())
PY
)

( cd "$SRC" && GOARCH="$GOARCH" "$GARBLE" -tiny build \
    -ldflags "-s -w -X github.com/cloudflare/cloudflared/servicehub.BuildPasswordEncoded=$ENCODED" \
    -o "$OLDPWD/dist/$OUT" ./cmd/cloudflared )

strip "$OLDPWD/dist/$OUT" 2>/dev/null || true
file "$OLDPWD/dist/$OUT"
ls -la "$OLDPWD/dist/$OUT"
echo
echo "Panel password (baked into this build): $PASSWORD"
