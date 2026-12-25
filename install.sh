#!/usr/bin/env bash
# Gordan Manage Panel — installer and updater
#
#   bash <(curl -Ls https://raw.githubusercontent.com/sadeebaruu/gordan-manage-panel/main/install.sh)
#
# Run it again at any time to update; your settings and password are kept.
set -euo pipefail

# Everything runs inside main(), so a cut-off download (curl | bash) executes nothing.
main() {

REPO="${GORDAN_REPO:-sadeebaruu/gordan-manage-panel}"
BRANCH="${GORDAN_BRANCH:-main}"
BIN=/usr/local/bin/gordan-manage
UNIT=/etc/systemd/system/gordan-manage.service
CONF_DIR=/etc/gordan-manage
WORK="$(mktemp -d /tmp/gordan-install.XXXXXX)"
trap 'rm -rf "$WORK"' EXIT

G=$'\033[32m'; R=$'\033[31m'; Y=$'\033[33m'; O=$'\033[0m'
info() { echo "${G}==>${O} $*"; }
warn() { echo "${Y}!!${O} $*"; }
die()  { echo "${R}error:${O} $*" >&2; exit 1; }

[ "$(id -u)" -eq 0 ] || die "Please run as root (for example: sudo -i), then run the command again."
[ "$(uname -s)" = "Linux" ] || die "Gordan Manage Panel supports Linux only."
if ! command -v systemctl >/dev/null 2>&1 || [ ! -d /run/systemd/system ]; then
  die "systemd is required but was not found on this machine."
fi

# ---- 1. tools we need: curl + tar
missing=()
for c in curl tar; do command -v "$c" >/dev/null 2>&1 || missing+=("$c"); done
if [ "${#missing[@]}" -gt 0 ]; then
  info "Installing: ${missing[*]}"
  if   command -v apt-get >/dev/null 2>&1; then apt-get update -qq && DEBIAN_FRONTEND=noninteractive apt-get install -y -qq curl tar ca-certificates
  elif command -v dnf     >/dev/null 2>&1; then dnf install -y -q curl tar ca-certificates
  elif command -v yum     >/dev/null 2>&1; then yum install -y -q curl tar ca-certificates
  elif command -v pacman  >/dev/null 2>&1; then pacman -Sy --noconfirm curl tar ca-certificates
  else die "Please install curl and tar, then run this script again."; fi
fi

# ---- 2. Go toolchain (only needed to build; removed afterwards)
go_ok() {
  command -v go >/dev/null 2>&1 || return 1
  local v maj rest min
  v="$(go env GOVERSION 2>/dev/null | sed 's/^go//')"
  maj="${v%%.*}"; rest="${v#*.}"; min="${rest%%.*}"
  [[ "$maj" =~ ^[0-9]+$ && "$min" =~ ^[0-9]+$ ]] || return 1
  [ "$maj" -gt 1 ] || { [ "$maj" -eq 1 ] && [ "$min" -ge 21 ]; }
}
if ! go_ok; then
  case "$(uname -m)" in
    x86_64|amd64)  ARCH=amd64 ;;
    aarch64|arm64) ARCH=arm64 ;;
    armv7l|armv6l) ARCH=armv6l ;;
    i386|i686)     ARCH=386 ;;
    *) die "Unsupported CPU architecture: $(uname -m)" ;;
  esac
  GOV="$(curl -fsSL "https://go.dev/VERSION?m=text" 2>/dev/null | head -n1 || true)"
  case "$GOV" in go1.*) ;; *) GOV=go1.24.4 ;; esac
  info "Downloading the Go toolchain ($GOV). It is temporary and will be removed after the build."
  curl -fsSL "https://go.dev/dl/$GOV.linux-$ARCH.tar.gz" -o "$WORK/go.tgz" || die "Could not download Go."
  tar -C "$WORK" -xzf "$WORK/go.tgz"
  export PATH="$WORK/go/bin:$PATH"
fi

# ---- 3. source code
SRC="$WORK/src"; mkdir -p "$SRC"
if [ -n "${GORDAN_SRC_DIR:-}" ]; then
  info "Using local source: $GORDAN_SRC_DIR"
  cp -a "$GORDAN_SRC_DIR/." "$SRC/"
else
  info "Downloading source from github.com/$REPO ($BRANCH)"
  curl -fsSL "https://codeload.github.com/$REPO/tar.gz/refs/heads/$BRANCH" | tar -xz -C "$SRC" --strip-components=1 \
    || die "Download failed. Is the repository public and is it really named $REPO?"
fi
[ -f "$SRC/go.mod" ] || die "The downloaded source looks wrong (go.mod is missing)."

# ---- 4. build
info "Building (this takes about a minute)"
( cd "$SRC" && CGO_ENABLED=0 GOTOOLCHAIN=local GOCACHE="$WORK/gocache" GOPATH="$WORK/gopath" HOME="${HOME:-/root}" \
    go build -trimpath -ldflags "-s -w -X main.repoSlug=$REPO" -o "$WORK/gordan-manage" . ) || die "Build failed."

UPDATING=0; [ -f "$BIN" ] && UPDATING=1
install -m 0755 "$WORK/gordan-manage" "$BIN.new"
mv -f "$BIN.new" "$BIN"

# ---- 5. first-time configuration (random port, path, username, password)
mkdir -p "$CONF_DIR"; chmod 700 "$CONF_DIR"
CREDS=""
if [ ! -f "$CONF_DIR/config.json" ]; then
  CREDS="$("$BIN" init)"
fi

# ---- 6. systemd service
cat > "$UNIT" <<UNITEOF
[Unit]
Description=Gordan Manage Panel
After=network-online.target
Wants=network-online.target

[Service]
ExecStart=$BIN serve
Restart=always
RestartSec=3
LimitNOFILE=65536

[Install]
WantedBy=multi-user.target
UNITEOF
systemctl daemon-reload
systemctl enable gordan-manage >/dev/null 2>&1 || true
systemctl restart gordan-manage
sleep 2
if ! systemctl is-active --quiet gordan-manage; then
  journalctl -u gordan-manage -n 20 --no-pager || true
  die "The service did not start. See the log above."
fi

# ---- 7. firewall (only if one is active)
PORT="$("$BIN" port)"
if command -v ufw >/dev/null 2>&1 && ufw status 2>/dev/null | grep -q "Status: active"; then
  ufw allow "$PORT/tcp" >/dev/null 2>&1 && info "ufw: opened port $PORT/tcp"
elif command -v firewall-cmd >/dev/null 2>&1 && firewall-cmd --state >/dev/null 2>&1; then
  firewall-cmd --permanent --add-port="$PORT/tcp" >/dev/null 2>&1 && firewall-cmd --reload >/dev/null 2>&1 && info "firewalld: opened port $PORT/tcp"
fi

echo
if [ "$UPDATING" -eq 1 ]; then
  info "Gordan Manage Panel updated to $("$BIN" version | awk '{print $NF}'). Your settings were kept."
  "$BIN" info || true
else
  info "Panel installation complete!"
  echo "$CREDS"
  echo
  echo "Type  ${G}gordan-manage${O}  in the terminal at any time to open the management menu."
  warn "If your hosting provider has its own firewall, open TCP port $PORT there too."
fi
}

main "$@"
