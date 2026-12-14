#!/usr/bin/env bash
# Ar-Net Control Panel — Local Network Installer (Ubuntu 22.04 / 24.04)
# Simplified version: internal TLS only, default admin/admin credentials, RFC1918 private networks
# Usage: sudo ./install-local-en.sh [IP_OR_DOMAIN]
#        sudo ./install-local-en.sh --skip-checksums   # skip checksums (emergency only)
set -euo pipefail
umask 027

SRC_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ARNET_PKG_VERSION="$(tr -d '[:space:]' < "$SRC_DIR/VERSION")"
VERSION="$ARNET_PKG_VERSION"
ARNET_HOME="${ARNET_HOME:-/opt/arnet}"
LOG_FILE="/var/log/arnet-install-local.log"

# ---------- command-line arguments ----------
SKIP_CHECKSUMS="no"
for arg in "$@"; do
  case "$arg" in
    --skip-checksums|--no-checksums) SKIP_CHECKSUMS="yes" ;;
    -h|--help)
      echo "Usage: sudo ./install-local-en.sh [IP_OR_DOMAIN] [--skip-checksums]"
      echo "  IP_OR_DOMAIN       — panel IP address or hostname (default: first LAN address)"
      echo "  --skip-checksums   — skip checksums.sha256 verification (EMERGENCY only, not recommended)"
      exit 0 ;;
    *)
      if [[ -z "${ARNET_DOMAIN:-}" && "$arg" != -* ]]; then
        ARNET_DOMAIN="$arg"
      fi ;;
  esac
done

# ---------- default parameters (local) ----------
DOMAIN="${ARNET_DOMAIN:-}"
ADMIN_EMAIL="${ARNET_ADMIN_EMAIL:-admin@local}"
ADMIN_PASSWORD="${ARNET_ADMIN_PASSWORD:-admin}"
# RFC1918 + current SSH address (SSH_CLIENT may be unset under set -u)
SSH_IP="${SSH_CLIENT:-}"
SSH_IP="${SSH_IP%% *}"
if [[ -z "$SSH_IP" ]]; then
  SSH_IP="$(who -m 2>/dev/null | sed -n 's/.*(\([0-9a-fA-F.:]*\)).*/\1/p' | head -n1)"
fi
DEFAULT_ALLOW="10.0.0.0/8,172.16.0.0/12,192.168.0.0/16${SSH_IP:+,${SSH_IP}/32}"
ALLOW="${ARNET_ALLOWLIST_CIDRS:-$DEFAULT_ALLOW}"
AGENT_ALLOW="${ARNET_AGENT_ALLOWLIST_CIDRS:-$ALLOW}"
TLS_MODE="internal"
BUILD_MODE="${ARNET_BUILD_MODE:-source}"
DEMO="${ARNET_DEMO_DATA:-false}"
FIREWALL="${ARNET_FIREWALL:-no}"
BACKUP_TIMER="${ARNET_BACKUP_TIMER:-yes}"
DOCKER_SOURCE="${ARNET_DOCKER_SOURCE:-docker}"
ASSUME_YES="yes"

# ---------- helpers ----------
c_cyan=$'\e[36m'; c_mag=$'\e[35m'; c_yel=$'\e[33m'; c_red=$'\e[31m'; c_grn=$'\e[32m'; c_off=$'\e[0m'
[[ -t 1 ]] || { c_cyan=""; c_mag=""; c_yel=""; c_red=""; c_grn=""; c_off=""; }
step() { echo; echo "${c_cyan}==>${c_off} $*"; }
warn() { echo "${c_yel}WARNING:${c_off} $*" >&2; }
die()  { echo "${c_red}ERROR:${c_off} $*" >&2; exit 1; }
info() { echo "${c_grn}INFO:${c_off} $*"; }

valid_cidr() {
  local c="$1" ip bits
  ip="${c%/*}"; bits=""; [[ "$c" == */* ]] && bits="${c#*/}"
  if [[ "$ip" =~ ^([0-9]{1,3})\.([0-9]{1,3})\.([0-9]{1,3})\.([0-9]{1,3})$ ]]; then
    for o in "${BASH_REMATCH[@]:1}"; do (( o <= 255 )) || return 1; done
    [[ -z "$bits" ]] && return 0
    [[ "$bits" =~ ^[0-9]+$ ]] && (( bits >= 8 && bits <= 32 ))
  elif [[ "$ip" =~ ^[0-9a-fA-F:]+$ && "$ip" == *:* ]]; then
    [[ -z "$bits" ]] && return 0
    [[ "$bits" =~ ^[0-9]+$ ]] && (( bits >= 16 && bits <= 128 ))
  else
    return 1
  fi
}

normalize_list() { echo "$1" | tr ' ;\n\t' ',,,,' | tr -s ',' | sed -e 's/^,//' -e 's/,$//'; }

validate_list() {
  local list="$1" c
  IFS=',' read -r -a arr <<< "$list"
  [[ ${#arr[@]} -gt 0 ]] || return 1
  for c in "${arr[@]}"; do valid_cidr "$c" || die "Invalid or too broad allowlist entry: '$c' (min. /8 IPv4, /16 IPv6)"; done
}

caddy_host() { local h="$1"; [[ "$h" == *:* && "$h" != \[* ]] && echo "[$h]" || echo "$h"; }

# ---------- 0. requirements ----------
[[ $EUID -eq 0 ]] || die "Run as root: sudo ./install-local-en.sh"
mkdir -p "$(dirname "$LOG_FILE")"; touch "$LOG_FILE"; chmod 600 "$LOG_FILE"
exec 3>&1
exec > >(tee -a "$LOG_FILE") 2>&1
echo "---- $(date -Is) install-local-en.sh ${VERSION} ----"

step "Checking system"
. /etc/os-release
VERSION="$ARNET_PKG_VERSION"
SUPPORTED_UBUNTU="22.04 24.04"
if [[ "${ID:-}" == "ubuntu" && " $SUPPORTED_UBUNTU " == *" ${VERSION_ID:-} "* ]]; then
  info "System: ${PRETTY_NAME} — supported."
elif [[ "${ID:-}" == "ubuntu" ]]; then
  ver_major="${VERSION_ID%%.*}"
  if [[ "$ver_major" =~ ^[0-9]+$ && "$ver_major" -ge 22 ]]; then
    warn "Detected ${PRETTY_NAME}. Supported releases: Ubuntu 22.04 / 24.04 LTS. Newer releases usually work."
  else
    die "Ubuntu 22.04 or newer required — older releases are not supported."
  fi
else
  die "Installer for Ubuntu Server 22.04 / 24.04 LTS only. Detected: ${PRETTY_NAME:-unknown system}."
fi
[[ "$(uname -m)" == "x86_64" ]] || die "amd64 (x86_64) architecture required."

cd "$SRC_DIR"

# Verify checksums (release package only; skipped in git clone — sources come from repo)
if [[ "$SKIP_CHECKSUMS" == "yes" ]]; then
  step "Checksum verification — skipped (--skip-checksums)"
  warn "Skipped package integrity verification."
elif [[ -f "checksums.sha256" && ! -d ".git" ]]; then
  step "Verifying package checksums"
  bad=0; miss=0; ok=0
  while read -r sum path; do
    [[ -z "${sum:-}" || "${sum:0:1}" == "#" ]] && continue
    path="${path#\*}"
    if [[ ! -e "$path" ]]; then
      case "$path" in
        ./agent-windows/dist/*|agent-windows/dist/*|./docs/zrzuty/*|./bin/*) ;;
        *) miss=$((miss+1)); echo "MISSING: $path" >&2 ;;
      esac
      continue
    fi
    if [[ "$(sha256sum "$path" | cut -d' ' -f1)" == "$sum" ]]; then ok=$((ok+1)); else bad=$((bad+1)); echo "CHECKSUM MISMATCH: $path" >&2; fi
  done < "checksums.sha256"
  if (( bad > 0 || miss > 0 )); then
    die "Package checksum mismatch (bad: $bad, missing: $miss). Emergency: --skip-checksums."
  fi
  info "Checksums OK ($ok files)."
else
  step "Checksum verification — skipped (git clone / no checksums.sha256)"
  info "Installing from git sources — integrity ensured by git, not checksums.sha256."
fi

# ---------- 1. parameters ----------
step "Installation parameters (local)"

# Domain/IP — default to first LAN address
if [[ -z "$DOMAIN" ]]; then
  DOMAIN="$(hostname -I 2>/dev/null | awk '{print $1}')"
  [[ -n "$DOMAIN" ]] || DOMAIN="$(hostname -f 2>/dev/null || hostname)"
fi
[[ -n "$DOMAIN" ]] || die "No IP address or hostname detected. Set ARNET_DOMAIN."
[[ "$DOMAIN" =~ ^[A-Za-z0-9.:-]+$ ]] || die "Invalid domain/IP: $DOMAIN"

# When hostname given (not bare IP), add LAN IP as alias — panel also works via https://IP/
DOMAIN_ALIASES="${ARNET_DOMAIN_ALIASES:-}"
if [[ -z "$DOMAIN_ALIASES" && "$DOMAIN" =~ [A-Za-z] ]]; then
  lan_ip="$(hostname -I 2>/dev/null | awk '{print $1}')"
  if [[ "$lan_ip" =~ ^([0-9]{1,3}\.){3}[0-9]{1,3}$ && "$lan_ip" != "$DOMAIN" ]]; then
    DOMAIN_ALIASES="$lan_ip"
  fi
fi
DOMAIN_ALIASES="$(normalize_list "${DOMAIN_ALIASES:-}")"
if [[ -n "$DOMAIN_ALIASES" ]]; then
  for _a in $(echo "$DOMAIN_ALIASES" | tr ',' ' '); do
    [[ "$_a" =~ ^[A-Za-z0-9.:-]+$ ]] || die "Invalid domain alias/IP: $_a"
  done
fi

info "Domain/address:   $DOMAIN"
[[ -n "$DOMAIN_ALIASES" ]] && info "Aliases (IP):     $DOMAIN_ALIASES"
info "TLS mode:         internal (custom Caddy CA)"
info "Panel allowlist:  $ALLOW"
info "Agent allowlist:  $AGENT_ALLOW"
info "Admin email:      $ADMIN_EMAIL"
info "Password:         one-time, printed at the end of the install"
info "Build mode:       $BUILD_MODE"

ALLOW="$(normalize_list "$ALLOW")"
AGENT_ALLOW="$(normalize_list "$AGENT_ALLOW")"
validate_list "$ALLOW"
validate_list "$AGENT_ALLOW"

# ---------- 2. packages and Docker ----------
step "Installing system packages and Docker"
export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
apt-get install -y -qq ca-certificates curl openssl gnupg tzdata >/dev/null

if command -v docker >/dev/null 2>&1 && docker compose version >/dev/null 2>&1; then
  info "Docker already installed: $(docker --version)"
else
  step "Installing Docker Engine + Compose plugin ($DOCKER_SOURCE)"
  CODENAME="${UBUNTU_CODENAME:-${VERSION_CODENAME:-}}"
  if [[ "$DOCKER_SOURCE" == "docker" ]] && ! curl -fsSL --max-time 20 -o /dev/null "https://download.docker.com/linux/ubuntu/dists/${CODENAME}/Release"; then
    warn "download.docker.com has no branch '${CODENAME}' — using Ubuntu packages (docker.io + docker-compose-v2)."
    DOCKER_SOURCE="ubuntu"
  fi
  if [[ "$DOCKER_SOURCE" == "ubuntu" ]]; then
    apt-get install -y -qq docker.io >/dev/null
    apt-get install -y -qq docker-compose-v2 >/dev/null || die "docker-compose-v2 package missing — enable 'universe' or use Docker repo."
    apt-get install -y -qq docker-buildx >/dev/null 2>&1 || warn "docker-buildx package unavailable."
  else
    install -m 0755 -d /etc/apt/keyrings
    curl -fsSL https://download.docker.com/linux/ubuntu/gpg -o /etc/apt/keyrings/docker.asc
    chmod a+r /etc/apt/keyrings/docker.asc
    echo "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/docker.asc] https://download.docker.com/linux/ubuntu ${CODENAME} stable" \
      > /etc/apt/sources.list.d/docker.list
    apt-get update -qq
    apt-get install -y -qq docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin >/dev/null
  fi
  systemctl enable --now docker
fi
docker compose version >/dev/null || die "Missing 'docker compose' (Compose v2 plugin)."

# ---------- 3. directories and files ----------
step "Preparing $ARNET_HOME"
install -d -m 0750 "$ARNET_HOME" "$ARNET_HOME/deploy" "$ARNET_HOME/bin" "$ARNET_HOME/src" "$ARNET_HOME/tls" "$ARNET_HOME/pki"
install -d -m 0700 "$ARNET_HOME/secrets" "$ARNET_HOME/backups"
cp -f compose.yaml Dockerfile .dockerignore VERSION "$ARNET_HOME/"
rm -rf "$ARNET_HOME/tools"; cp -r tools "$ARNET_HOME/tools"; chmod 0755 "$ARNET_HOME/tools/"*.sh
cp -rf deploy/. "$ARNET_HOME/deploy/"
# bin/arnet-server doesn't exist in repo (built in Docker) — skip copying
rm -rf "$ARNET_HOME/src/server"; cp -r src/server "$ARNET_HOME/src/server"
# Official postgres image re-execs as uid 999 before reading init scripts.
# umask 027 leaves this directory 0750 root:root, so that ls exits 2 and the container restart-loops.
chmod 0755 "$ARNET_HOME/deploy/db-init" "$ARNET_HOME/deploy/db-init/"*.sh 2>/dev/null || true
install -m 0750 deploy/scripts/arnetctl /usr/local/sbin/arnetctl
chmod +x /usr/local/sbin/arnetctl
for f in docs/*.md README.md INSTALL.md SECURITY.md; do [[ -f "$f" ]] && install -D -m 0640 "$f" "$ARNET_HOME/docs/$(basename "$f")"; done

# ---------- 4. secrets ----------
step "Generating secrets (only if missing)"
gen_secret() {
  local f="$ARNET_HOME/secrets/$1"
  if [[ ! -s "$f" ]]; then
    if [[ "$2" == "hex" ]]; then openssl rand -hex 32 > "$f"; else openssl rand -base64 32 > "$f"; fi
    info "  generated: $1"
  else
    info "  exists:    $1"
  fi
  chown "$3" "$f"; chmod "$4" "$f"
}
gen_secret db_owner_password hex 999:65532 0440
gen_secret db_app_password   hex 999:65532 0440
gen_secret master_key        b64 65532:65532 0400
gen_secret backup_passphrase hex 0:0 0400

# Agent CA (ECDSA P-256, 10 years)
if [[ ! -s "$ARNET_HOME/secrets/agent_ca.key" || ! -s "$ARNET_HOME/pki/agent-ca.pem" ]]; then
  [[ -s "$ARNET_HOME/pki/agent-ca.pem" ]] && cp -a "$ARNET_HOME/pki/agent-ca.pem" "$ARNET_HOME/pki/agent-ca.pem.orphan.$(date +%s)"
  openssl ecparam -name prime256v1 -genkey -noout -out "$ARNET_HOME/secrets/agent_ca.key"
  openssl req -x509 -new -key "$ARNET_HOME/secrets/agent_ca.key" -sha256 -days 3650 \
    -subj "/O=Ar-Net/OU=Ar-Net/CN=Ar-Net Agent CA $(hostname -s)" \
    -addext "basicConstraints=critical,CA:TRUE,pathlen:0" -addext "keyUsage=critical,keyCertSign,cRLSign" \
    -addext "subjectKeyIdentifier=hash" -out "$ARNET_HOME/pki/agent-ca.pem"
  info "  generated: Agent CA"
else
  info "  exists:    Agent CA"
fi
chown 65532:65532 "$ARNET_HOME/secrets/agent_ca.key"; chmod 0400 "$ARNET_HOME/secrets/agent_ca.key"
chown 0:0 "$ARNET_HOME/pki/agent-ca.pem"; chmod 0644 "$ARNET_HOME/pki/agent-ca.pem"

# Command-signing key
if [[ ! -s "$ARNET_HOME/secrets/command_sign.key" ]]; then
  openssl ecparam -name prime256v1 -genkey -noout -out "$ARNET_HOME/secrets/command_sign.key"
  info "  generated: command signing key"
fi
chown 65532:65532 "$ARNET_HOME/secrets/command_sign.key"; chmod 0400 "$ARNET_HOME/secrets/command_sign.key"

# ---------- 5. configuration ----------
step "Saving configuration (.env, Caddyfile)"
ARNET_IMAGE_TAG="$(echo "${ARNET_PKG_VERSION:-0.5.0}" | tr -cd 'A-Za-z0-9._-')"
[[ -n "$ARNET_IMAGE_TAG" ]] || ARNET_IMAGE_TAG="0.5.0"

cat > "$ARNET_HOME/.env" <<ENV
# Ar-Net Control Panel — local config (generated $(date -Is))
ARNET_VERSION=${ARNET_IMAGE_TAG}
ARNET_DOMAIN=${DOMAIN}
ARNET_DOMAIN_ALIASES=${DOMAIN_ALIASES}
ARNET_ALLOWLIST_CIDRS=${ALLOW}
ARNET_AGENT_ALLOWLIST_CIDRS=${AGENT_ALLOW}
ARNET_TLS_MODE=internal
ARNET_ACME_EMAIL=
ARNET_BUILD_MODE=${BUILD_MODE}
ARNET_DEMO_DATA=${DEMO}
ARNET_DB_IMAGE=postgres:16
ARNET_CADDY_IMAGE=caddy:2
ARNET_AGENT_SERVER_PIN=
ENV
chmod 600 "$ARNET_HOME/.env"

# Generate Caddyfile from template
caddy_list() { echo "$1" | tr ',' ' '; }
PANEL_C="$(caddy_list "$ALLOW")"
AGENT_C="$(caddy_list "$AGENT_ALLOW")"
SITE_BLOCK="https://$(caddy_host "$DOMAIN")"
SITE_BLOCK_AGENT="https://$(caddy_host "$DOMAIN"):9443, https://$(caddy_host "$DOMAIN"):8443"
for _a in $(echo "$DOMAIN_ALIASES" | tr ',' ' '); do
  [[ -n "$_a" ]] || continue
  SITE_BLOCK+=", https://$(caddy_host "$_a")"
  SITE_BLOCK_AGENT+=", https://$(caddy_host "$_a"):9443, https://$(caddy_host "$_a"):8443"
done
DEFAULT_SNI="$DOMAIN"
GLOBAL_OPTS="default_sni $DEFAULT_SNI"

sed -e "s|__GLOBAL_OPTIONS__|${GLOBAL_OPTS}|" \
    -e "s|__SITE_BLOCK__|${SITE_BLOCK}|g" \
    -e "s|__SITE_BLOCK_AGENT__|${SITE_BLOCK_AGENT}|g" \
    -e "s|__TLS__|internal|g" \
    -e "s|__PANEL_CIDRS__|${PANEL_C}|" -e "s|__AGENT_CIDRS__|${AGENT_C}|" \
    "$ARNET_HOME/deploy/caddy/Caddyfile.tmpl" > "$ARNET_HOME/Caddyfile"
chmod 644 "$ARNET_HOME/Caddyfile"

# ---------- 6. image and start ----------
cd "$ARNET_HOME"
# Export all vars from .env to the environment — compose.yaml interpolates
# ${ARNET_DOMAIN}, ${ARNET_ALLOWLIST_CIDRS} etc. also during `docker compose config/up`,
# while --env-file alone does NOT substitute them for interpolation (only for containers).
set -a
# shellcheck disable=SC1091
source "$ARNET_HOME/.env"
set +a
dc() { docker compose --project-directory "$ARNET_HOME" -f "$ARNET_HOME/compose.yaml" --env-file "$ARNET_HOME/.env" "$@"; }

step "Pulling base images (postgres, caddy)"
dc pull db caddy

step "Building arnet-server image ($BUILD_MODE)"
if ! dc build server; then
  if [[ "$BUILD_MODE" == "source" ]]; then
    warn "Build from source failed — using prebuilt binary."
    BUILD_MODE=prebuilt; sed -i 's/^ARNET_BUILD_MODE=.*/ARNET_BUILD_MODE=prebuilt/' .env
    dc build server
  else
    die "Image build failed."
  fi
fi

step "Starting database"
dc up -d db
for i in $(seq 1 60); do
  [[ "$(docker inspect -f '{{.State.Health.Status}}' "$(dc ps -q db)" 2>/dev/null)" == "healthy" ]] && break
  sleep 2
  if [[ $i -eq 60 ]]; then
    dc logs --tail 80 db >&2 || true
    die "PostgreSQL failed to start."
  fi
done

step "Starting server (migrations) and Caddy"
dc up -d --remove-orphans server caddy
for i in $(seq 1 60); do
  st="$(docker inspect -f '{{.State.Health.Status}}' "$(dc ps -q server)" 2>/dev/null || echo starting)"
  [[ "$st" == "healthy" ]] && break
  sleep 2; [[ $i -eq 60 ]] && { dc logs --tail 50 server; die "arnet-server is not healthy."; }
done
dc exec -T server /arnet-server version

# ---------- 7. first administrator (only when account is missing) ----------
# Never reset an existing password on reinstall — that wiped production logins.
step "Administrator account (${ADMIN_EMAIL})"
ADMIN_EXISTS="$(dc exec -T server /arnet-server admin list 2>/dev/null | awk -v e="$ADMIN_EMAIL" 'BEGIN{IGNORECASE=1} $2==e {print "yes"; exit}' || true)"
if [[ "$ADMIN_EXISTS" == "yes" ]]; then
  info "Administrator ${ADMIN_EMAIL} already exists — password and MFA left unchanged."
  ADMIN_PASSWORD="(unchanged — account already in database)"
else
  CREATED_PW="$(dc exec -T server /arnet-server admin create --email "$ADMIN_EMAIL" --role admin --quiet 2>/dev/null | tr -d '\r\n' || true)"
  if [[ -n "$CREATED_PW" ]]; then
    ADMIN_PASSWORD="$CREATED_PW"
  else
    warn "Admin was not created. Manually: arnetctl admin create --email ${ADMIN_EMAIL}"
    ADMIN_PASSWORD="(create manually)"
  fi
fi

# ---------- 8. CA certificate (internal mode) ----------
step "Fetching Caddy CA certificate"
for i in $(seq 1 30); do
  if dc cp caddy:/data/caddy/pki/authorities/local/root.crt "$ARNET_HOME/caddy-local-root.crt" >/dev/null 2>&1; then
    chmod 644 "$ARNET_HOME/caddy-local-root.crt"; break
  fi
  sleep 2
done

# TLS pin for agents
if [[ -f "$ARNET_HOME/caddy-local-root.crt" ]]; then
  NEW_PIN="$(openssl x509 -in "$ARNET_HOME/caddy-local-root.crt" -pubkey -noout | openssl pkey -pubin -outform der | sha256sum | cut -d' ' -f1)"
  sed -i "s/^ARNET_AGENT_SERVER_PIN=.*/ARNET_AGENT_SERVER_PIN=${NEW_PIN}/" "$ARNET_HOME/.env"
  dc up -d server >/dev/null 2>&1 || true
  SERVER_PIN="$NEW_PIN"
fi

# ---------- 9. firewall (optional) ----------
install -m 0755 deploy/firewall/arnet-docker-user.sh /usr/local/sbin/arnet-docker-user 2>/dev/null || true
if [[ "$FIREWALL" == "yes" ]]; then
  step "Enabling DOCKER-USER filter"
  install -m 0644 deploy/systemd/arnet-firewall.service /etc/systemd/system/arnet-firewall.service 2>/dev/null || true
  systemctl daemon-reload
  systemctl enable --now arnet-firewall.service 2>/dev/null || true
  /usr/local/sbin/arnet-docker-user status || true
fi

# ---------- 10. backup ----------
if [[ "$BACKUP_TIMER" == "yes" ]]; then
  step "Installing daily backup (systemd timer, 02:30)"
  install -m 0644 deploy/systemd/arnet-backup.service deploy/systemd/arnet-backup.timer /etc/systemd/system/ 2>/dev/null || true
  systemctl daemon-reload
  systemctl enable --now arnet-backup.timer >/dev/null 2>&1 || true
fi

# ---------- 11. summary ----------
URL="https://${DOMAIN}"
CA_FINGERPRINT=""
if [[ -f "$ARNET_HOME/caddy-local-root.crt" ]]; then
  CA_FINGERPRINT="$(openssl x509 -in "$ARNET_HOME/caddy-local-root.crt" -noout -fingerprint -sha256 2>/dev/null | cut -d= -f2)"
fi

echo
echo "${c_mag}=====================================================================${c_off}"
echo " Ar-Net Control Panel ${VERSION} — installed (local version)"
echo "${c_mag}=====================================================================${c_off}"
echo " Panel URL:      ${URL}"
if [[ -n "$DOMAIN_ALIASES" ]]; then
  for _a in $(echo "$DOMAIN_ALIASES" | tr ',' ' '); do
    [[ -n "$_a" ]] || continue
    echo " Alias (IP):     https://${_a}"
  done
fi
echo " Network access: ${ALLOW}"
echo
echo " Login:          ${ADMIN_EMAIL}"
echo " Password:       ${ADMIN_PASSWORD}"
echo
if [[ -n "$CA_FINGERPRINT" ]]; then
  echo " TLS: custom Caddy CA. Import into browsers/devices:"
  echo "      ${ARNET_HOME}/caddy-local-root.crt"
  echo "      SHA-256: ${CA_FINGERPRINT}"
fi
echo
echo " Status / logs:  arnetctl status | arnetctl logs [server|caddy|db]"
echo " Backup now:     arnetctl backup"
echo " Backup key:     ${ARNET_HOME}/secrets/backup_passphrase  ← COPY OFF SERVER"
echo " Allowlist CLI:  arnetctl allowlist list | arnetctl allowlist add --scope panel --cidr X"
echo " Install log:    ${LOG_FILE}"
echo
echo " Windows Agents (F2):"
echo "   Agent API:    https://${DOMAIN}:9443  (mTLS, allowlist: ${AGENT_ALLOW})"
echo "   Token:        panel → Agents → Enrollment Tokens  (or: arnetctl agent token --tenant default)"
echo "   Agent CA:     ${ARNET_HOME}/pki/agent-ca.pem"
[[ -n "${SERVER_PIN:-}" ]] && echo "   ServerPin:    ${SERVER_PIN}"
echo "   Agent pkg:    ${ARNET_HOME}/downloads/ArNetAgent-*-win-x64.zip (always with caddy-local-root.crt)"
echo
echo "${c_grn}Installation completed successfully!${c_off}"
echo " Panel available at: ${URL}"
echo " Log in as: ${ADMIN_EMAIL} / ${ADMIN_PASSWORD}"
echo "${c_yel}First login requires TOTP setup (Google Authenticator, Aegis, etc.) and password change.${c_off}"