#!/usr/bin/env bash
# Ar-Net Control Panel — installer (Docker Compose) for Ubuntu Server 22.04+ LTS (amd64):
# 22.04 / 24.04 / 26.04 (other Ubuntu releases: warning and confirmation).
# Idempotent: re-run updates image/config, preserving secrets and data.
# Supports bilingual PL/EN via --lang flag or LANG env var.
set -euo pipefail
umask 027

SRC_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ARNET_PKG_VERSION="$(tr -d '[:space:]' < "$SRC_DIR/VERSION")"
VERSION="$ARNET_PKG_VERSION"
# Note: /etc/os-release also defines VERSION — we restore package version below.
ARNET_HOME="${ARNET_HOME:-/opt/arnet}"
LOG_FILE="/var/log/arnet-install.log"

# ---------- i18n support ----------
# Language: --lang en|pl > LANG env var > system locale > default en
INSTALL_LANG="${ARNET_INSTALL_LANG:-}"
if [[ -z "$INSTALL_LANG" ]]; then
  case "${LANG:-}" in
    pl*|pl_*) INSTALL_LANG="pl" ;;
    *) INSTALL_LANG="en" ;;
  esac
fi

# Load translations
load_translations() {
  local lang="$1"
  local trans_file="$SRC_DIR/install-translations/$lang.sh"
  if [[ -f "$trans_file" ]]; then
    # shellcheck source=/dev/null
    source "$trans_file"
  else
    # Fallback to embedded translations (English)
    source <(cat <<'EOF'
# English translations (embedded fallback)
TXT_TITLE="Ar-Net Control Panel"
TXT_VERSION="Installer"
TXT_USAGE="Usage: sudo ./install.sh [options]"
TXT_DOMAIN="Domain or IP address of panel (e.g. panel.company.com)"
TXT_DOMAIN_ALIAS="Additional hosts (IP/domains) comma-separated, same panel"
TXT_ADMIN_EMAIL="First administrator login"
TXT_ALLOW="Allowed panel addresses, e.g. \"203.0.113.10/32,10.0.0.0/8\""
TXT_AGENT_ALLOW="Allowed agent addresses (ports 9443/8443, F2)"
TXT_TLS_MODE="internal = Caddy's own CA (default, cert to import)\n  acme     = Let's Encrypt (requires domain and public port 80)\n  custom   = own cert: ${ARNET_HOME}/tls/cert.pem + key.pem"
TXT_ACME_EMAIL="E-mail for Let's Encrypt"
TXT_PREBUILT="Use binary from package instead of Docker build"
TXT_BUILD_SOURCE="Build in multi-stage Dockerfile (default)"
TXT_DEMO="Sample data on Dashboard (demos)"
TXT_FIREWALL="Enable DOCKER-USER filter (443/9443/8443 from allowlist)"
TXT_NO_BACKUP="Don't install daily backup (systemd timer)"
TXT_DOCKER_UBUNTU="Docker from Ubuntu repo (docker.io) instead of download.docker.com"
TXT_YES="Non-interactive mode"
TXT_SKIP_CHECKSUMS="EMERGENCY: skip checksums.sha256 verification (not recommended)"
TXT_EXAMPLE="Example:\n  sudo ./install.sh --domain panel.ar-net.info --admin-email admin@ar-net.info \\\n       --allow \"203.0.113.10/32,198.51.100.0/24\" --tls internal"
TXT_CHECK_SYSTEM="Checking system"
TXT_SYSTEM_SUPPORTED="System: %s — supported."
TXT_SYSTEM_UNSUPPORTED="Detected %s. Supported: Ubuntu 22.04 / 24.04 / 26.04 LTS. Newer usually work (all in Docker)."
TXT_SYSTEM_UNSUPPORTED_OLD="Detected %s. Ubuntu 22.04+ required — older not supported."
TXT_SYSTEM_UNKNOWN="Detected %s. Installer prepared for Ubuntu Server 22.04 / 24.04 / 26.04 LTS."
TXT_CONFIRM_CONTINUE="Continue anyway?"
TXT_ABORTED="Aborted."
TXT_ARCH_REQUIRED="amd64 (x86_64) architecture required."
TXT_VERIFY_CHECKSUMS="Verifying package checksums"
TXT_NO_CHECKSUMS_FILE="No checksums.sha256 — skipping verification."
TXT_CHECKSUM_OK="Checksums OK (%d files%s)."
TXT_CHECKSUM_MISMATCH="Checksum mismatch (bad: %d, missing: %d) — package corrupted or modified. Emergency: --skip-checksums (not recommended)."
TXT_SKIP_CHECKSUMS_WARN="Skipped checksum verification (--skip-checksums)."
TXT_INSTALL_PARAMS="Installation parameters"
TXT_ASK_DOMAIN="Domain or IP address of panel"
TXT_INVALID_DOMAIN="Invalid domain/address: %s"
TXT_ASK_ALLOW="Allowed panel addresses/CIDR (comma-separated)"
TXT_YOUR_SSH_IP="Your current SSH connection from: %s"
TXT_PANEL_ACCESS="Panel will be accessible ONLY from addresses on the list (fail-closed)."
TXT_ALLOW_EMPTY="Panel allowlist cannot be empty (--allow)."
TXT_INVALID_ALLOW="Invalid or too broad allowlist entry: '%s' (min. /8 IPv4, /16 IPv6)"
TXT_TLS_INTERNAL="internal = Caddy's own CA (default, cert to import)"
TXT_TLS_ACME="acme = Let's Encrypt (requires domain and public port 80)"
TXT_TLS_CUSTOM="custom = own cert: ${ARNET_HOME}/tls/cert.pem + key.pem"
TXT_ACME_REQUIRES_DOMAIN="acme mode requires domain name (not IP address)."
TXT_ASK_ACME_EMAIL="E-mail for Let's Encrypt"
TXT_ACME_EMAIL_REQUIRED="Provide --acme-email."
TXT_ACME_WARN_PORT80="ACME HTTP-01 requires Let's Encrypt access to port 80 from Internet (port 80 not in Caddy allowlist; with --firewall port 80 stays open)."
TXT_UNKNOWN_TLS="Unknown TLS mode: %s (internal|acme|custom)"
TXT_INVALID_BUILD_MODE="ARNET_BUILD_MODE must be source or prebuilt"
TXT_ASK_ADMIN_EMAIL="E-mail (login) of first administrator"
TXT_SUMMARY_DIR="Directory"
TXT_SUMMARY_DOMAIN="Domain/address"
TXT_SUMMARY_TLS="TLS"
TXT_SUMMARY_ALLOW_PANEL="Panel allowlist"
TXT_SUMMARY_ALLOW_AGENT="Agent allowlist"
TXT_SUMMARY_BUILD="Build mode"
TXT_SUMMARY_DEMO="Demo data"
TXT_SUMMARY_FIREWALL="Firewall"
TXT_SUMMARY_ADMIN="Admin"
TXT_CONFIRM_START="Start installation?"
TXT_INSTALL_PACKAGES="Installing system packages"
TXT_DOCKER_INSTALLED="Docker already installed: %s"
TXT_INSTALL_DOCKER="Installing Docker Engine + Compose plugin (%s)"
TXT_DOCKER_NO_BRANCH="download.docker.com has no branch '%s' — using Ubuntu packages (docker.io + docker-compose-v2)."
TXT_DOCKER_COMPOSE_MISSING="docker-compose-v2 package missing in Ubuntu %s — enable 'universe' or use Docker repo (without --docker-from-ubuntu)."
TXT_DOCKER_BUILDX_MISSING="docker-buildx package unavailable — building with classic Docker builder."
TXT_NO_DOCKER_COMPOSE="Missing 'docker compose' (Compose v2 plugin)."
TXT_PREPARE_DIR="Preparing %s"
TXT_CUSTOM_TLS_MISSING="Custom mode: place cert.pem and key.pem in %s/tls/ and re-run."
TXT_SECRETS="Secrets (generated only if missing)"
TXT_GENERATED="generated: %s"
TXT_EXISTS="exists: %s"
TXT_GENERATED_AGENT_CA="generated: Agent CA (pki/agent-ca.pem, secrets/agent_ca.key)"
TXT_EXISTS_AGENT_CA="exists: Agent CA"
TXT_GENERATED_CMD_KEY="generated: command signing key (secrets/command_sign.key)"
TXT_SAVE_CONFIG="Saving configuration (.env, Caddyfile)"
TXT_PULL_IMAGES="Pulling images (postgres, caddy)"
TXT_BUILD_IMAGE="Building arnet-server image (%s)"
TXT_BUILD_FAILED_SOURCE="Source build failed — using verified binary from package (prebuilt)."
TXT_BUILD_FAILED="Image build failed."
TXT_START_DB="Starting database"
TXT_DB_FAILED="PostgreSQL failed to start."
TXT_START_SERVER="Starting server (migrations run automatically) and Caddy"
TXT_SERVER_UNHEALTHY="arnet-server not healthy."
TXT_SERVER_VERSION="arnet-server version"
TXT_CREATE_ADMIN="Creating first administrator"
TXT_ADMIN_CREATE_FAILED="Provide --admin-email to create first administrator."
TXT_VERIFY_PASSWORDS="Verifying: password hashes unchanged after update"
TXT_PASSWORDS_CHANGED="FAIL: password hashes changed during update (post-deploy must NOT touch password hashes)."
TXT_PASSWORDS_OK="OK: password hashes unchanged."
TXT_FETCH_CA="Fetching Caddy CA certificate"
TXT_BUILD_AGENT_PKG="Building Windows agent package with caddy-local-root.crt"
TXT_AGENT_PKG_FAILED="Failed to build agent package with CA."
TXT_FIREWALL_DOCKER="DOCKER-USER filter (443/9443/8443 only from allowlist)"
TXT_FIREWALL_DISABLED="DOCKER-USER filter disabled. Protection: Caddy allowlist (403) + app allowlist. Enable: sudo ./install.sh --firewall"
TXT_BACKUP_TIMER="Daily backup (systemd timer, 02:30)"
TXT_INSTALLED="installed"
TXT_PANEL_URL="Panel URL"
TXT_ACCESS_FROM="Access from"
TXT_LOGIN="Login"
TXT_PASSWORD="Password"
TXT_ONETIME_PASSWORD="(shown below, outside install log)"
TXT_FIRST_LOGIN_TOTP="First login requires TOTP setup (QR) and password change."
TXT_TLS_CUSTOM_CA="TLS: custom Caddy CA. Import into admin browsers:"
TXT_TLS_SHA256="SHA-256: %s"
TXT_STATUS_LOGS="Status / logs: arnetctl status | arnetctl logs [server|caddy|db]"
TXT_BACKUP_NOW="Backup now: arnetctl backup (copies: %s/backups, encrypted)"
TXT_BACKUP_KEY="Backup key: %s/secrets/backup_passphrase  ← COPY OFF SERVER (password safe)"
TXT_ALLOWLIST_CLI="Allowlist CLI: arnetctl allowlist list | arnetctl allowlist add --scope panel --cidr X"
TXT_INSTALL_LOG="Install log: %s"
TXT_AGENTS_WIN="Windows Agents (F2):"
TXT_AGENT_API="Agent API: https://%s:9443 (mTLS; legacy :8443 still listens; allowlist: %s)"
TXT_AGENT_TOKEN="Token: panel → Agents → Registration Tokens (or: arnetctl agent token --tenant default)"
TXT_AGENT_CA="Agent CA: %s/pki/agent-ca.pem (key: secrets/agent_ca.key — in backup)"
TXT_SERVER_PIN="ServerPin: %s (+ CA file for agent: %s/caddy-local-root.crt)"
TXT_AGENT_PKG="Agent package: %s/downloads/ArNetAgent-*-win-x64.zip (always includes caddy-local-root.crt)"
TXT_TEST_AGENT="Test without Windows (from host in agent allowlist): tools/test-agent-enroll.sh --server https://%s:9443 --token TOKEN%s"
TXT_F2_VERSION="F2 version: panel + Agent API (enrollment, mTLS, heartbeat, inventory). Telemetry Event Log (F3), Nakivo (F4), Windows Update/restore/OTA (F5) — in future versions."
EOF
)
  fi
}

load_translations "$INSTALL_LANG"

# ---------- parameters (flags > env vars > existing .env > defaults) ----------
DOMAIN="${ARNET_DOMAIN:-}"
ADMIN_EMAIL="${ARNET_ADMIN_EMAIL:-}"
ALLOW="${ARNET_ALLOWLIST_CIDRS:-}"
AGENT_ALLOW="${ARNET_AGENT_ALLOWLIST_CIDRS:-}"
TLS_MODE="${ARNET_TLS_MODE:-}"
ACME_EMAIL="${ARNET_ACME_EMAIL:-}"
BUILD_MODE="${ARNET_BUILD_MODE:-}"
DEMO="${ARNET_DEMO_DATA:-}"
FIREWALL="${ARNET_FIREWALL:-no}"
BACKUP_TIMER="${ARNET_BACKUP_TIMER:-yes}"
DOCKER_SOURCE="${ARNET_DOCKER_SOURCE:-docker}"
ASSUME_YES="${ARNET_ASSUME_YES:-no}"

usage() {
  cat <<USAGE
${TXT_TITLE} ${VERSION} — ${TXT_VERSION} (Ubuntu 22.04 / 24.04 / 26.04 LTS)

${TXT_USAGE}: sudo ./install.sh [options]

  --domain NAME           ${TXT_DOMAIN}          [ARNET_DOMAIN]
  --domain-alias LIST     ${TXT_DOMAIN_ALIAS}  [ARNET_DOMAIN_ALIASES]
  --admin-email E         ${TXT_ADMIN_EMAIL}                         [ARNET_ADMIN_EMAIL]
  --allow CIDRS           ${TXT_ALLOW} [ARNET_ALLOWLIST_CIDRS]
  --agent-allow CIDRS     ${TXT_AGENT_ALLOW}           [ARNET_AGENT_ALLOWLIST_CIDRS]
  --tls internal|acme|custom
                          ${TXT_TLS_MODE}
  --acme-email E          ${TXT_ACME_EMAIL}                                [ARNET_ACME_EMAIL]
  --prebuilt              ${TXT_PREBUILT}     [ARNET_BUILD_MODE=prebuilt]
  --build-from-source     ${TXT_BUILD_SOURCE}
  --demo                  ${TXT_DEMO}           [ARNET_DEMO_DATA=true]
  --firewall              ${TXT_FIREWALL}    [ARNET_FIREWALL=yes]
  --no-backup-timer       ${TXT_NO_BACKUP}
  --docker-from-ubuntu    ${TXT_DOCKER_UBUNTU}
  --yes                   ${TXT_YES}
  --skip-checksums        ${TXT_SKIP_CHECKSUMS}
  -h, --help

${TXT_EXAMPLE}
USAGE
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --domain) DOMAIN="$2"; shift 2 ;;
    --domain-alias) DOMAIN_ALIASES="$2"; shift 2 ;;
    --admin-email) ADMIN_EMAIL="$2"; shift 2 ;;
    --allow) ALLOW="$2"; shift 2 ;;
    --agent-allow) AGENT_ALLOW="$2"; shift 2 ;;
    --tls) TLS_MODE="$2"; shift 2 ;;
    --acme-email) ACME_EMAIL="$2"; shift 2 ;;
    --prebuilt) BUILD_MODE="prebuilt"; shift ;;
    --build-from-source) BUILD_MODE="source"; shift ;;
    --demo) DEMO="true"; shift ;;
    --firewall) FIREWALL="yes"; shift ;;
    --no-backup-timer) BACKUP_TIMER="no"; shift ;;
    --docker-from-ubuntu) DOCKER_SOURCE="ubuntu"; shift ;;
    --yes|-y) ASSUME_YES="yes"; shift ;;
    --skip-checksums) SKIP_CHECKSUMS="yes"; shift ;;
    --lang) INSTALL_LANG="$2"; load_translations "$INSTALL_LANG"; shift 2 ;;
    -h|--help) usage; exit 0 ;;
    *) echo "Unknown option: $1" >&2; usage; exit 2 ;;
  esac
done

# ---------- helpers ----------
c_cyan=$'\e[36m'; c_mag=$'\e[35m'; c_yel=$'\e[33m'; c_red=$'\e[31m'; c_grn=$'\e[32m'; c_off=$'\e[0m'
[[ -t 1 ]] || { c_cyan=""; c_mag=""; c_yel=""; c_red=""; c_grn=""; c_off=""; }
step() { echo; echo "${c_cyan}==>${c_off} $*"; }
warn() { echo "${c_yel}WARNING:${c_off} $*" >&2; }
die()  { echo "${c_red}ERROR:${c_off} $*" >&2; exit 1; }
info() { echo "${c_grn}INFO:${c_off} $*"; }
confirm() {
  [[ "$ASSUME_YES" == "yes" ]] && return 0
  local ans; read -r -p "$1 [y/N] " ans || true
  [[ "$ans" =~ ^([yYtT]|yes|tak)$ ]]
}
ask() { # ask VAR "Question" "default"
  local __v="$1" q="$2" def="${3:-}" ans
  if [[ "$ASSUME_YES" == "yes" ]]; then printf -v "$__v" '%s' "$def"; return; fi
  read -r -p "$q${def:+ [$def]}: " ans || true
  printf -v "$__v" '%s' "${ans:-$def}"
}
env_get() { # read from existing .env
  [[ -f "$ARNET_HOME/.env" ]] || return 0
  grep -E "^$1=" "$ARNET_HOME/.env" | tail -n1 | cut -d= -f2- | sed -e 's/^"//' -e 's/"$//'
}

valid_cidr() { # IPv4/IPv6 adres lub CIDR; odrzuca zakresy zbyt szerokie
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
  for c in "${arr[@]}"; do valid_cidr "$c" || die "Nieprawidłowy lub zbyt szeroki wpis allowlist: '$c' (min. /8 IPv4, /16 IPv6)"; done
}

# ---------- 0. requirements ----------
[[ $EUID -eq 0 ]] || die "Run as root: sudo ./install.sh"
mkdir -p "$(dirname "$LOG_FILE")"; touch "$LOG_FILE"; chmod 600 "$LOG_FILE"
exec 3>&1   # fd 3 = terminal without logging (one-time password doesn't go to log)
exec > >(tee -a "$LOG_FILE") 2>&1
echo "---- $(date -Is) install.sh ${VERSION} ----"

step "${TXT_CHECK_SYSTEM}"
. /etc/os-release
VERSION="$ARNET_PKG_VERSION"
SUPPORTED_UBUNTU="22.04 24.04 26.04"
if [[ "${ID:-}" == "ubuntu" && " $SUPPORTED_UBUNTU " == *" ${VERSION_ID:-} "* ]]; then
  printf "${TXT_SYSTEM_SUPPORTED}\n" "${PRETTY_NAME}"
elif [[ "${ID:-}" == "ubuntu" ]]; then
  ver_major="${VERSION_ID%%.*}"
  if [[ "$ver_major" =~ ^[0-9]+$ && "$ver_major" -ge 22 ]]; then
    warn "$(printf "${TXT_SYSTEM_UNSUPPORTED}" "${PRETTY_NAME}")"
  else
    warn "$(printf "${TXT_SYSTEM_UNSUPPORTED_OLD}" "${PRETTY_NAME}")"
  fi
  confirm "${TXT_CONFIRM_CONTINUE}" || die "${TXT_ABORTED}"
else
  warn "$(printf "${TXT_SYSTEM_UNKNOWN}" "${PRETTY_NAME:-unknown system}")"
  confirm "${TXT_CONFIRM_CONTINUE}" || die "${TXT_ABORTED}"
fi
[[ "$(uname -m)" == "x86_64" ]] || die "${TXT_ARCH_REQUIRED}"
cd "$SRC_DIR"
verify_checksums() {
  # Optional files (e.g. prebuilt agent ZIP in agent-windows/dist/) may not exist in package
  # "panel" — missing file = warning, not error. Missing required file or bad checksum = error.
  # W klonie git (źródła deweloperskie) sumy są przestarzałe — weryfikację pomijamy automatycznie.
  local f="checksums.sha256" ok=0 bad=0 miss=0 optmiss=0 sum path
  [[ -f "$f" ]] || { warn "$(printf "${TXT_NO_CHECKSUMS_FILE}")"; return 0; }
  if [[ -d ".git" ]]; then
    warn "Klon git wykryty — pomijam weryfikację checksums.sha256 (integralność zapewnia git). Użyj paczki release dla pełnej weryfikacji."
    return 0
  fi
  while read -r sum path; do
    [[ -z "${sum:-}" || "${sum:0:1}" == "#" ]] && continue
    path="${path#\*}"
    if [[ ! -e "$path" ]]; then
      case "$path" in
        ./agent-windows/dist/*|agent-windows/dist/*|./docs/zrzuty/*|./bin/*) optmiss=$((optmiss+1)); warn "Skipping missing optional file: $path" ;;
        *) miss=$((miss+1)); echo "MISSING: $path" >&2 ;;
      esac
      continue
    fi
    if [[ "$(sha256sum "$path" | cut -d' ' -f1)" == "$sum" ]]; then ok=$((ok+1)); else bad=$((bad+1)); echo "CHECKSUM MISMATCH: $path" >&2; fi
  done < "$f"
  if (( bad > 0 || miss > 0 )); then
    die "$(printf "${TXT_CHECKSUM_MISMATCH}" "$bad" "$miss")"
  fi
  printf "${TXT_CHECKSUM_OK}\n" "$ok" "$( (( optmiss > 0 )) && echo ", optional skipped: $optmiss")"
}
if [[ "${SKIP_CHECKSUMS:-no}" == "yes" ]]; then
  warn "${TXT_SKIP_CHECKSUMS_WARN}"
else
  verify_checksums
fi

# ---------- 1. parameters ----------
step "${TXT_INSTALL_PARAMS}"
DOMAIN="${DOMAIN:-$(env_get ARNET_DOMAIN)}"
DOMAIN_ALIASES="${DOMAIN_ALIASES:-$(env_get ARNET_DOMAIN_ALIASES)}"
ALLOW="${ALLOW:-$(env_get ARNET_ALLOWLIST_CIDRS)}"
AGENT_ALLOW="${AGENT_ALLOW:-$(env_get ARNET_AGENT_ALLOWLIST_CIDRS)}"
TLS_MODE="${TLS_MODE:-$(env_get ARNET_TLS_MODE)}"; TLS_MODE="${TLS_MODE:-internal}"
ACME_EMAIL="${ACME_EMAIL:-$(env_get ARNET_ACME_EMAIL)}"
BUILD_MODE="${BUILD_MODE:-$(env_get ARNET_BUILD_MODE)}"; BUILD_MODE="${BUILD_MODE:-source}"
DEMO="${DEMO:-$(env_get ARNET_DEMO_DATA)}"; DEMO="${DEMO:-false}"

if [[ -z "$DOMAIN" ]]; then
  def_ip="$(hostname -I 2>/dev/null | awk '{print $1}')"
  ask DOMAIN "${TXT_ASK_DOMAIN}" "${def_ip:-}"
fi
[[ -n "$DOMAIN" ]] || die "$(printf "${TXT_ASK_DOMAIN}" | head -1)"
[[ "$DOMAIN" =~ ^[A-Za-z0-9.:-]+$ ]] || die "$(printf "${TXT_INVALID_DOMAIN}" "$DOMAIN")"
# When hostname given (not bare IP), add LAN IP as alias by default — panel also works via https://IP/
if [[ -z "$DOMAIN_ALIASES" && "$DOMAIN" =~ [A-Za-z] ]]; then
  lan_ip="$(hostname -I 2>/dev/null | awk '{print $1}')"
  if [[ "$lan_ip" =~ ^([0-9]{1,3}\.){3}[0-9]{1,3}$ && "$lan_ip" != "$DOMAIN" ]]; then
    DOMAIN_ALIASES="$lan_ip"
  fi
fi
DOMAIN_ALIASES="$(normalize_list "${DOMAIN_ALIASES:-}")"
if [[ -n "$DOMAIN_ALIASES" ]]; then
  for _a in $(echo "$DOMAIN_ALIASES" | tr ',' ' '); do
    [[ "$_a" =~ ^[A-Za-z0-9.:-]+$ ]] || die "$(printf "Invalid domain alias/IP: %s" "$_a")"
  done
fi

if [[ -z "$ALLOW" ]]; then
  ssh_ip="${SSH_CLIENT:-}"; ssh_ip="${ssh_ip%% *}"
  [[ -n "$ssh_ip" ]] || ssh_ip="$(who -m 2>/dev/null | sed -n 's/.*(\([0-9a-fA-F.:]*\)).*/\1/p' | head -n1)"
  echo "${TXT_PANEL_ACCESS}"
  [[ -n "$ssh_ip" ]] && printf "${TXT_YOUR_SSH_IP}\n" "$ssh_ip"
  ask ALLOW "${TXT_ASK_ALLOW}" "${ssh_ip:+$ssh_ip/32}"
fi
ALLOW="$(normalize_list "$ALLOW")"
[[ -n "$ALLOW" ]] || die "${TXT_ALLOW_EMPTY}"
validate_list "$ALLOW"
AGENT_ALLOW="$(normalize_list "$AGENT_ALLOW")"
[[ -z "$AGENT_ALLOW" ]] || validate_list "$AGENT_ALLOW"

case "$TLS_MODE" in
  internal) TLS_DIRECTIVE="internal"; GLOBAL_OPTS="skip_install_trust" ;;
  acme)
    [[ "$DOMAIN" =~ [A-Za-z] ]] || die "${TXT_ACME_REQUIRES_DOMAIN}"
    [[ -n "$ACME_EMAIL" ]] || ask ACME_EMAIL "${TXT_ASK_ACME_EMAIL}" "$ADMIN_EMAIL"
    [[ "$ACME_EMAIL" == *@* ]] || die "${TXT_ACME_EMAIL_REQUIRED}"
    TLS_DIRECTIVE="$ACME_EMAIL"; GLOBAL_OPTS="email $ACME_EMAIL"
    warn "${TXT_ACME_WARN_PORT80}" ;;
  custom)
    TLS_DIRECTIVE="/etc/arnet/tls/cert.pem /etc/arnet/tls/key.pem"; GLOBAL_OPTS="" ;;
  *) die "$(printf "${TXT_UNKNOWN_TLS}" "$TLS_MODE")" ;;
esac
[[ "$BUILD_MODE" == "source" || "$BUILD_MODE" == "prebuilt" ]] || die "${TXT_INVALID_BUILD_MODE}"

FIRST_INSTALL="yes"; [[ -f "$ARNET_HOME/.env" ]] && FIRST_INSTALL="no"
if [[ "$FIRST_INSTALL" == "yes" && -z "$ADMIN_EMAIL" ]]; then
  ask ADMIN_EMAIL "${TXT_ASK_ADMIN_EMAIL}" ""
fi

cat <<SUMMARY
  ${TXT_SUMMARY_DIR}:         $ARNET_HOME
  ${TXT_SUMMARY_DOMAIN}:    $DOMAIN
  ${TXT_SUMMARY_TLS}:             $TLS_MODE
  ${TXT_SUMMARY_ALLOW_PANEL}: $ALLOW
  ${TXT_SUMMARY_ALLOW_AGENT}: ${AGENT_ALLOW:-(none — agent API blocked)}
  ${TXT_SUMMARY_BUILD}:       $BUILD_MODE
  ${TXT_SUMMARY_DEMO}:       $DEMO
  ${TXT_SUMMARY_FIREWALL}:        $FIREWALL (DOCKER-USER)
  ${TXT_SUMMARY_ADMIN}:           ${ADMIN_EMAIL:-(unchanged)}
SUMMARY
confirm "${TXT_CONFIRM_START}" || die "${TXT_ABORTED}"

# ---------- 2. packages and Docker ----------
step "${TXT_INSTALL_PACKAGES}"
export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
apt-get install -y -qq ca-certificates curl openssl gnupg tzdata >/dev/null

if command -v docker >/dev/null 2>&1 && docker compose version >/dev/null 2>&1; then
  printf "${TXT_DOCKER_INSTALLED}\n" "$(docker --version)"
else
  step "$(printf "${TXT_INSTALL_DOCKER}" "$DOCKER_SOURCE")"
  CODENAME="${UBUNTU_CODENAME:-${VERSION_CODENAME:-}}"
  if [[ "$DOCKER_SOURCE" == "docker" ]] && ! curl -fsSL --max-time 20 -o /dev/null "https://download.docker.com/linux/ubuntu/dists/${CODENAME}/Release"; then
    warn "$(printf "${TXT_DOCKER_NO_BRANCH}" "${CODENAME}")"
    DOCKER_SOURCE="ubuntu"
  fi
  if [[ "$DOCKER_SOURCE" == "ubuntu" ]]; then
    apt-get install -y -qq docker.io >/dev/null
    apt-get install -y -qq docker-compose-v2 >/dev/null || die "$(printf "${TXT_DOCKER_COMPOSE_MISSING}" "${VERSION_ID}")"
    apt-get install -y -qq docker-buildx >/dev/null 2>&1 || warn "${TXT_DOCKER_BUILDX_MISSING}"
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
docker compose version >/dev/null || die "${TXT_NO_DOCKER_COMPOSE}"

# ---------- 3. directories and files ----------
step "$(printf "${TXT_PREPARE_DIR}" "$ARNET_HOME")"
install -d -m 0750 "$ARNET_HOME" "$ARNET_HOME/deploy" "$ARNET_HOME/bin" "$ARNET_HOME/src" "$ARNET_HOME/tls" "$ARNET_HOME/pki"
install -d -m 0700 "$ARNET_HOME/secrets" "$ARNET_HOME/backups"
cp -f compose.yaml Dockerfile .dockerignore VERSION "$ARNET_HOME/"
rm -rf "$ARNET_HOME/tools"; cp -r tools "$ARNET_HOME/tools"; chmod 0755 "$ARNET_HOME/tools/"*.sh
cp -rf deploy/. "$ARNET_HOME/deploy/"
install -m 0755 bin/arnet-server "$ARNET_HOME/bin/arnet-server"
rm -rf "$ARNET_HOME/src/server"; cp -r src/server "$ARNET_HOME/src/server"
# Official postgres image re-execs as uid 999 before reading init scripts.
# umask 027 leaves this directory 0750 root:root, so that ls exits 2 and the container restart-loops.
chmod 0755 "$ARNET_HOME/deploy/db-init" "$ARNET_HOME/deploy/db-init/"*.sh
install -m 0750 deploy/scripts/arnetctl /usr/local/sbin/arnetctl
for f in docs/*.md README.md INSTALL.md SECURITY.md; do [[ -f "$f" ]] && install -D -m 0640 "$f" "$ARNET_HOME/docs/$(basename "$f")"; done
if [[ "$TLS_MODE" == "custom" ]]; then
  [[ -f "$ARNET_HOME/tls/cert.pem" && -f "$ARNET_HOME/tls/key.pem" ]] || die "$(printf "${TXT_CUSTOM_TLS_MISSING}" "$ARNET_HOME")"
fi

# ---------- 4. secrets ----------
step "${TXT_SECRETS}"
gen_secret() { # file, format(hex|b64), uid:gid, mode
  local f="$ARNET_HOME/secrets/$1"
  if [[ ! -s "$f" ]]; then
    if [[ "$2" == "hex" ]]; then openssl rand -hex 32 > "$f"; else openssl rand -base64 32 > "$f"; fi
    printf "${TXT_GENERATED}\n" "$1"
  else
    printf "${TXT_EXISTS}\n" "$1"
  fi
  chown "$3" "$f"; chmod "$4" "$f"
}
# postgres in container = uid 999; arnet-server (distroless nonroot) = uid/gid 65532
gen_secret db_owner_password hex 999:65532 0440
gen_secret db_app_password   hex 999:65532 0440
gen_secret master_key        b64 65532:65532 0400
gen_secret backup_passphrase hex 0:0 0400

# F2 — Agent CA (ECDSA P-256, 10 years). Key: secrets/agent_ca.key (only arnet-server),
# cert: pki/agent-ca.pem (Caddy: trust_pool client_auth; arnet-server: sign CSR).
if [[ ! -s "$ARNET_HOME/secrets/agent_ca.key" || ! -s "$ARNET_HOME/pki/agent-ca.pem" ]]; then
  [[ -s "$ARNET_HOME/pki/agent-ca.pem" ]] && cp -a "$ARNET_HOME/pki/agent-ca.pem" "$ARNET_HOME/pki/agent-ca.pem.orphan.$(date +%s)"
  openssl ecparam -name prime256v1 -genkey -noout -out "$ARNET_HOME/secrets/agent_ca.key"
  openssl req -x509 -new -key "$ARNET_HOME/secrets/agent_ca.key" -sha256 -days 3650 \
    -subj "/O=Ar-Net/OU=Ar-Net/CN=Ar-Net Agent CA $(hostname -s)" \
    -addext "basicConstraints=critical,CA:TRUE,pathlen:0" -addext "keyUsage=critical,keyCertSign,cRLSign" \
    -addext "subjectKeyIdentifier=hash" -out "$ARNET_HOME/pki/agent-ca.pem"
  printf "${TXT_GENERATED_AGENT_CA}\n"
else
  printf "${TXT_EXISTS_AGENT_CA}\n"
fi
chown 65532:65532 "$ARNET_HOME/secrets/agent_ca.key"; chmod 0400 "$ARNET_HOME/secrets/agent_ca.key"
chown 0:0 "$ARNET_HOME/pki/agent-ca.pem"; chmod 0644 "$ARNET_HOME/pki/agent-ca.pem"

# Command-signing key (ECDSA P-256) — agents verify wu_*/self_update/network_probe envelopes.
if [[ ! -s "$ARNET_HOME/secrets/command_sign.key" ]]; then
  openssl ecparam -name prime256v1 -genkey -noout -out "$ARNET_HOME/secrets/command_sign.key"
  printf "${TXT_GENERATED_CMD_KEY}\n"
fi
chown 65532:65532 "$ARNET_HOME/secrets/command_sign.key"; chmod 0400 "$ARNET_HOME/secrets/command_sign.key"

# ---------- 5. configuration ----------
step "${TXT_SAVE_CONFIG}"
SERVER_PIN="$(env_get ARNET_AGENT_SERVER_PIN || true)"
ARNET_IMAGE_TAG="$(echo "${ARNET_PKG_VERSION:-0.5.0}" | tr -cd 'A-Za-z0-9._-')"
[[ -n "$ARNET_IMAGE_TAG" ]] || ARNET_IMAGE_TAG="0.5.0"
cat > "$ARNET_HOME/.env" <<ENV
# Ar-Net Control Panel — configuration (generated $(date -Is)). File 0600.
ARNET_VERSION=${ARNET_IMAGE_TAG}
ARNET_DOMAIN=${DOMAIN}
ARNET_DOMAIN_ALIASES=${DOMAIN_ALIASES}
ARNET_ALLOWLIST_CIDRS=${ALLOW}
ARNET_AGENT_ALLOWLIST_CIDRS=${AGENT_ALLOW}
ARNET_TLS_MODE=${TLS_MODE}
ARNET_ACME_EMAIL=${ACME_EMAIL}
ARNET_BUILD_MODE=${BUILD_MODE}
ARNET_DEMO_DATA=${DEMO}
ARNET_DB_IMAGE=postgres:16
ARNET_CADDY_IMAGE=caddy:2
ARNET_AGENT_SERVER_PIN=${SERVER_PIN:-}
ENV
chmod 600 "$ARNET_HOME/.env"

caddy_list() { echo "$1" | tr ',' ' '; }
PANEL_C="$(caddy_list "$ALLOW")"
AGENT_C="$(caddy_list "${AGENT_ALLOW:-127.0.0.1/32}")"
# Caddy host format: IPv6 in brackets.
caddy_host() { local h="$1"; [[ "$h" == *:* && "$h" != \[* ]] && echo "[$h]" || echo "$h"; }
SITE_BLOCK="https://$(caddy_host "$DOMAIN")"
# Primary agent port 9443; keep 8443 for existing agents with legacy server_url.
SITE_BLOCK_AGENT="https://$(caddy_host "$DOMAIN"):9443, https://$(caddy_host "$DOMAIN"):8443"
DEFAULT_SNI=""
if [[ "$DOMAIN" =~ ^[0-9.]+$ || "$DOMAIN" == *:* ]]; then
  DEFAULT_SNI="$DOMAIN"
fi
for _a in $(echo "$DOMAIN_ALIASES" | tr ',' ' '); do
  [[ -z "$_a" || "$_a" == "$DOMAIN" ]] && continue
  SITE_BLOCK+=", https://$(caddy_host "$_a")"
  SITE_BLOCK_AGENT+=", https://$(caddy_host "$_a"):9443, https://$(caddy_host "$_a"):8443"
  # Prefer IPv4 alias as default_sni (client without SNI / connection by IP).
  if [[ -z "$DEFAULT_SNI" && "$_a" =~ ^[0-9.]+$ ]]; then
    DEFAULT_SNI="$_a"
  fi
done
# default_sni: connections without SNI (often agents by IP) go to correct site + mTLS.
if [[ -n "$DEFAULT_SNI" ]]; then
  GLOBAL_OPTS="${GLOBAL_OPTS:+$GLOBAL_OPTS\n\t}default_sni $DEFAULT_SNI"
fi
# Escape & for sed replacement safety on site blocks (no & expected in hosts).
sed -e "s|__GLOBAL_OPTIONS__|${GLOBAL_OPTS}|" \
    -e "s|__SITE_BLOCK__|${SITE_BLOCK}|g" \
    -e "s|__SITE_BLOCK_AGENT__|${SITE_BLOCK_AGENT}|g" \
    -e "s|__TLS__|${TLS_DIRECTIVE}|g" \
    -e "s|__PANEL_CIDRS__|${PANEL_C}|" -e "s|__AGENT_CIDRS__|${AGENT_C}|" \
    "$ARNET_HOME/deploy/caddy/Caddyfile.tmpl" > "$ARNET_HOME/Caddyfile"
chmod 644 "$ARNET_HOME/Caddyfile"

# ---------- 6. image and start ----------
cd "$ARNET_HOME"
# Eksportuj .env do środowiska — compose.yaml interpoluje zmienne także przy `config/up`;
# samo --env-file podstawia je tylko do kontenerów, nie do interpolacji.
set -a
# shellcheck disable=SC1091
source "$ARNET_HOME/.env"
set +a
dc() { docker compose --project-directory "$ARNET_HOME" -f "$ARNET_HOME/compose.yaml" --env-file "$ARNET_HOME/.env" "$@"; }

step "${TXT_PULL_IMAGES}"
dc pull db caddy

step "$(printf "${TXT_BUILD_IMAGE}" "$BUILD_MODE")"
if ! dc build server; then
  if [[ "$BUILD_MODE" == "source" ]]; then
    warn "${TXT_BUILD_FAILED_SOURCE}"
    BUILD_MODE=prebuilt; sed -i 's/^ARNET_BUILD_MODE=.*/ARNET_BUILD_MODE=prebuilt/' .env
    dc build server
  else
    die "${TXT_BUILD_FAILED}"
  fi
fi

step "${TXT_START_DB}"
dc up -d db
for i in $(seq 1 60); do
  [[ "$(docker inspect -f '{{.State.Health.Status}}' "$(dc ps -q db)" 2>/dev/null)" == "healthy" ]] && break
  sleep 2
  if [[ $i -eq 60 ]]; then
    dc logs --tail 80 db >&2 || true
    die "${TXT_DB_FAILED}"
  fi
done

# Snapshot password hashes before restart on updates — post-deploy must NOT mutate them.
PW_HASH_BEFORE=""
if [[ "$FIRST_INSTALL" == "no" ]]; then
  PW_HASH_BEFORE="$(dc exec -T db psql -U arnet_owner -d arnet -At -c \
    "SELECT email || '=' || md5(password_hash) FROM users ORDER BY email;" 2>/dev/null || true)"
fi

step "${TXT_START_SERVER}"
dc up -d --remove-orphans server caddy
for i in $(seq 1 60); do
  st="$(docker inspect -f '{{.State.Health.Status}}' "$(dc ps -q server)" 2>/dev/null || echo starting)"
  [[ "$st" == "healthy" ]] && break
  sleep 2; [[ $i -eq 60 ]] && { dc logs --tail 50 server; die "${TXT_SERVER_UNHEALTHY}"; }
done
dc exec -T server /arnet-server version

# ---------- 7. first administrator ----------
ADMIN_PW=""
USERS="$(dc exec -T server /arnet-server admin list 2>/dev/null | wc -l)"
if [[ "$USERS" -eq 0 ]]; then
  [[ "$ADMIN_EMAIL" == *@* ]] || die "${TXT_ADMIN_CREATE_FAILED}"
  step "${TXT_CREATE_ADMIN}"
  ADMIN_PW="$(dc exec -T server /arnet-server admin create --email "$ADMIN_EMAIL" --role admin --quiet | tr -d '\r\n')"
else
  echo "Accounts already exist — skipping admin creation (reset manually: arnetctl admin reset-password --email ... --force)."
fi

# Assert: update/restart never rewrites password hashes (install/bootstrap must not call reset-password).
if [[ "$FIRST_INSTALL" == "no" && -n "$PW_HASH_BEFORE" ]]; then
  step "${TXT_VERIFY_PASSWORDS}"
  PW_HASH_AFTER="$(dc exec -T db psql -U arnet_owner -d arnet -At -c \
    "SELECT email || '=' || md5(password_hash) FROM users ORDER BY email;")"
  if [[ "$PW_HASH_BEFORE" != "$PW_HASH_AFTER" ]]; then
    die "${TXT_PASSWORDS_CHANGED}"
  fi
  printf "${TXT_PASSWORDS_OK}\n"
fi

# ---------- 8. CA certificate (internal mode) ----------
if [[ "$TLS_MODE" == "internal" ]]; then
  for i in $(seq 1 30); do
    if dc cp caddy:/data/caddy/pki/authorities/local/root.crt "$ARNET_HOME/caddy-local-root.crt" >/dev/null 2>&1; then
      chmod 644 "$ARNET_HOME/caddy-local-root.crt"; break
    fi
    sleep 2
  done
fi

# ---------- 8b. TLS pin for agents (internal mode) ----------
if [[ -f "$ARNET_HOME/caddy-local-root.crt" && "$TLS_MODE" == "internal" ]]; then
  NEW_PIN="$(openssl x509 -in "$ARNET_HOME/caddy-local-root.crt" -pubkey -noout | openssl pkey -pubin -outform der | sha256sum | cut -d' ' -f1)"
  if [[ "$NEW_PIN" != "$(env_get ARNET_AGENT_SERVER_PIN)" ]]; then
    sed -i "s/^ARNET_AGENT_SERVER_PIN=.*/ARNET_AGENT_SERVER_PIN=${NEW_PIN}/" "$ARNET_HOME/.env"
    dc up -d server >/dev/null 2>&1 || true
  fi
  SERVER_PIN="$NEW_PIN"
fi

# ---------- 8c. Windows agent package with caddy-local-root.crt ----------
# Every agent install package MUST include panel CA (Install-ArNetAgent.ps1 uses it by default).
pack_agent_with_ca() {
  local src_zip src_dir out_dir out_zip ver
  ver="$(tr -d '[:space:]' < "$ARNET_HOME/VERSION" 2>/dev/null || echo "$VERSION")"
  out_dir="$ARNET_HOME/downloads/ArNetAgent-${ver}-win-x64"
  out_zip="$ARNET_HOME/downloads/ArNetAgent-${ver}-win-x64.zip"
  install -d -m 0755 "$ARNET_HOME/downloads"
  rm -rf "$out_dir"
  mkdir -p "$out_dir"

  # Prefer newest ArNetAgent-*-win-x64.zip / dir (sort by version), never the first glob hit.
  src_zip="$(ls -1 "$SRC_DIR"/agent-windows/dist/ArNetAgent-*-win-x64.zip \
    "$ARNET_HOME"/agent-windows/dist/ArNetAgent-*-win-x64.zip \
    "$SRC_DIR"/agent-windows/dist/ArNetAgent-*.zip 2>/dev/null | sort -V | tail -1 || true)"
  src_dir=""
  for cand in $(ls -1d "$SRC_DIR"/agent-windows/dist/ArNetAgent-*-win-x64 \
      "$SRC_DIR"/agent-windows/dist/build-win-x64 2>/dev/null | sort -V | tac); do
    [[ -d "$cand" && -f "$cand/ArNetAgent.exe" ]] && src_dir="$cand" && break
  done

  if [[ -n "$src_zip" ]]; then
    unzip -qo "$src_zip" -d "$ARNET_HOME/downloads/_agent_unpack"
    # ZIP may have root dir or loose files
    if [[ -f "$ARNET_HOME/downloads/_agent_unpack/ArNetAgent.exe" ]]; then
      cp -a "$ARNET_HOME/downloads/_agent_unpack/." "$out_dir/"
    else
      local inner
      inner="$(find "$ARNET_HOME/downloads/_agent_unpack" -maxdepth 2 -type f -name ArNetAgent.exe | head -1)"
      [[ -n "$inner" ]] && cp -a "$(dirname "$inner")/." "$out_dir/"
    fi
    rm -rf "$ARNET_HOME/downloads/_agent_unpack"
    echo "  package source: $src_zip"
  elif [[ -n "$src_dir" ]]; then
    cp -a "$src_dir/." "$out_dir/"
    echo "  directory source: $src_dir"
  elif [[ -f "$SRC_DIR/agent-windows/scripts/Install-ArNetAgent.ps1" ]]; then
    # Minimal script package — exe may come later; CA still included.
    cp -f "$SRC_DIR/agent-windows/scripts/Install-ArNetAgent.ps1" \
         "$SRC_DIR/agent-windows/scripts/Uninstall-ArNetAgent.ps1" \
         "$SRC_DIR/agent-windows/scripts/Set-UpdatePublisherKey.ps1" "$out_dir/" 2>/dev/null || true
  else
    warn "No ready Windows agent package — skipping $out_zip (CA: $ARNET_HOME/caddy-local-root.crt)."
    return 0
  fi

  # Always refresh installer scripts from source (PS 5.1 needs UTF-8 BOM + ASCII-safe strings).
  if [[ -f "$SRC_DIR/agent-windows/scripts/Install-ArNetAgent.ps1" ]]; then
    for name in Install-ArNetAgent.ps1 Uninstall-ArNetAgent.ps1 Set-UpdatePublisherKey.ps1; do
      [[ -f "$SRC_DIR/agent-windows/scripts/$name" ]] || continue
      if command -v python3 >/dev/null 2>&1; then
        python3 -c "from pathlib import Path; bom=bytes.fromhex('efbbbf'); p=Path(r'''$SRC_DIR/agent-windows/scripts/$name'''); d=p.read_bytes(); d=d[3:] if d.startswith(bom) else d; Path(r'''$out_dir/$name''').write_bytes(bom+d)"
      else
        cp -f "$SRC_DIR/agent-windows/scripts/$name" "$out_dir/"
      fi
    done
  fi

  if [[ -f "$ARNET_HOME/caddy-local-root.crt" ]]; then
    cp -f "$ARNET_HOME/caddy-local-root.crt" "$out_dir/caddy-local-root.crt"
  else
    warn "No caddy-local-root.crt — agent package without CA (public TLS / custom)."
  fi
  # Public OTA publisher key (private stays in /opt/arnet/secrets/update-publisher/).
  local pub=""
  for cand in \
    "$ARNET_HOME/secrets/update-publisher/public.pem" \
    "$ARNET_HOME/downloads/update-publisher.pem" \
    "$SRC_DIR/agent-windows/update-publisher.pem" \
    "$SRC_DIR/agent-windows/dist/update-publisher.pem"
  do
    [[ -f "$cand" ]] && pub="$cand" && break
  done
  if [[ -n "$pub" ]]; then
    cp -f "$pub" "$out_dir/update-publisher.pem"
    echo "  publisher key: $pub → update-publisher.pem"
  else
    warn "No update-publisher.pem — OTA blocked until manual key install."
  fi
  # Pin to helper file (optional, not secret)
  [[ -n "${SERVER_PIN:-}" ]] && printf '%s\n' "$SERVER_PIN" > "$out_dir/server-pin.txt"
  (
    cd "$ARNET_HOME/downloads"
    # Repackaging changes the ZIP bytes, so an earlier publisher signature is invalid.
    rm -f "$out_zip.sig"
    rm -f "$out_zip"
    if command -v zip >/dev/null 2>&1; then
      (cd "$(basename "$out_dir")" && zip -qr "../$(basename "$out_zip")" .)
    else
      python3 -m zipfile -c "$(basename "$out_zip")" "$(basename "$out_dir")"
    fi
  )
  chmod 644 "$out_zip" "$out_dir/caddy-local-root.crt" 2>/dev/null || true
  echo "Agent package (with CA): $out_zip"

  # MSI (built on Windows: scripts/build.ps1 -Msi) — next to ZIP, with same CA inside.
  local out_msi="$ARNET_HOME/downloads/ArNetAgent-${ver}-x64.msi"
  local src_msi=""
  src_msi="$(ls -1 "$SRC_DIR"/agent-windows/dist/ArNetAgent-*-x64.msi \
    "$ARNET_HOME"/agent-windows/dist/ArNetAgent-*-x64.msi 2>/dev/null | sort -V | tail -1 || true)"
  if [[ -n "$src_msi" && -f "$src_msi" ]]; then
    cp -f "$src_msi" "$out_msi"
    chmod 644 "$out_msi" 2>/dev/null || true
    echo "MSI package: $out_msi (source: $src_msi)"
  else
    echo "  (no MSI in dist — build on Windows: agent-windows/scripts/build.ps1 -Msi)"
  fi
}
if [[ -f "$ARNET_HOME/caddy-local-root.crt" || -d "$SRC_DIR/agent-windows" ]]; then
  step "${TXT_BUILD_AGENT_PKG}"
  pack_agent_with_ca || warn "${TXT_AGENT_PKG_FAILED}"
fi

# ---------- 8d. Trigger default tenant agent builds via API ----------
# After successful installation, trigger agent builds for the default tenant
# This uses the new agent build API endpoints
trigger_default_tenant_agent_builds() {
  local max_wait=60
  local wait_interval=5
  
  # Wait for server to be fully ready
  for i in $(seq 1 $((max_wait / wait_interval))); do
    if dc exec -T server /arnet-server version >/dev/null 2>&1; then
      break
    fi
    sleep $wait_interval
  done
  
  # Get default tenant ID
  local default_tenant_id
  default_tenant_id="$(dc exec -T db psql -U arnet_owner -d arnet -At -c "SELECT id::text FROM tenants WHERE slug='default' LIMIT 1" 2>/dev/null | tr -d '[:space:]')"
  
  if [[ -z "$default_tenant_id" ]]; then
    warn "Default tenant not found, skipping agent build trigger."
    return 0
  fi
  
  info "Triggering agent builds for default tenant (ID: $default_tenant_id)..."
  
  # Trigger builds for all platforms via API
  # Note: This requires admin authentication. We'll use the arnetctl or direct API call
  # For now, we'll just enqueue the build jobs directly in the database
  dc exec -T db psql -U arnet_owner -d arnet -c "
    INSERT INTO tenant_agent_builds (tenant_id, platform, status, build_config, triggered_by, retry_count)
    VALUES 
      ('$default_tenant_id', 'windows-zip', 'pending', '{}', '00000000-0000-0000-0000-000000000000', 0),
      ('$default_tenant_id', 'windows-msi', 'pending', '{}', '00000000-0000-0000-0000-000000000000', 0),
      ('$default_tenant_id', 'android-apk', 'pending', '{}', '00000000-0000-0000-0000-000000000000', 0),
      ('$default_tenant_id', 'android-aab', 'pending', '{}', '00000000-0000-0000-0000-000000000000', 0)
    ON CONFLICT (tenant_id, platform) DO UPDATE SET
      status = 'pending',
      retry_count = 0,
      error_message = NULL,
      started_at = NULL,
      completed_at = NULL,
      artifact_path = NULL,
      artifact_sha256 = NULL,
      artifact_size = NULL
  " >/dev/null 2>&1 && info "Agent build jobs enqueued for default tenant." || warn "Failed to enqueue agent build jobs for default tenant."
}

if [[ "$FIRST_INSTALL" == "yes" ]]; then
  trigger_default_tenant_agent_builds
fi

# ---------- 9. firewall (optional) ----------
install -m 0755 deploy/firewall/arnet-docker-user.sh /usr/local/sbin/arnet-docker-user
if [[ "$FIREWALL" == "yes" ]]; then
  step "${TXT_FIREWALL_DOCKER}"
  install -m 0644 deploy/systemd/arnet-firewall.service /etc/systemd/system/arnet-firewall.service
  systemctl daemon-reload
  systemctl enable --now arnet-firewall.service
  /usr/local/sbin/arnet-docker-user status || true
else
  warn "${TXT_FIREWALL_DISABLED}"
fi

# ---------- 10. backup ----------
if [[ "$BACKUP_TIMER" == "yes" ]]; then
  step "${TXT_BACKUP_TIMER}"
  install -m 0644 deploy/systemd/arnet-backup.service deploy/systemd/arnet-backup.timer /etc/systemd/system/
  systemctl daemon-reload
  systemctl enable --now arnet-backup.timer >/dev/null
fi

# ---------- 11. summary ----------
URL="https://${DOMAIN}"
echo
echo "${c_mag}=====================================================================${c_off}"
printf "${TXT_TITLE} ${VERSION} — ${TXT_INSTALLED}\n"
echo "${c_mag}=====================================================================${c_off}"
printf "${TXT_PANEL_URL}:   %s\n" "$URL"
printf "${TXT_ACCESS_FROM}:       %s\n" "$ALLOW"
if [[ -n "$ADMIN_PW" ]]; then
  echo
  printf "${TXT_LOGIN}:            %s\n" "$ADMIN_EMAIL"
  printf "${TXT_PASSWORD}:    %s\n" "${TXT_ONETIME_PASSWORD}"
  sleep 0.3
  {
    echo
    echo " ┌───────────────────────────────────────────────────────────┐"
    echo "   One-time password: ${c_yel}${ADMIN_PW}${c_off}"
    echo "   Shown ONLY NOW — not saved anywhere."
    echo "   ${TXT_FIRST_LOGIN_TOTP}"
    echo " └───────────────────────────────────────────────────────────┘"
  } >&3
fi
if [[ "$TLS_MODE" == "internal" ]]; then
  echo
  printf "${TXT_TLS_CUSTOM_CA}\n"
  printf "      %s/caddy-local-root.crt\n" "$ARNET_HOME"
  CA_FP="$(openssl x509 -in "$ARNET_HOME/caddy-local-root.crt" -noout -fingerprint -sha256 2>/dev/null | cut -d= -f2)"
  printf "      ${TXT_TLS_SHA256}\n" "$CA_FP"
fi
echo
printf "${TXT_STATUS_LOGS}\n"
printf "${TXT_BACKUP_NOW}\n" "$ARNET_HOME"
printf "${TXT_BACKUP_KEY}\n" "$ARNET_HOME"
printf "${TXT_ALLOWLIST_CLI}\n"
printf "${TXT_INSTALL_LOG}\n" "$LOG_FILE"
echo
printf "${TXT_AGENTS_WIN}\n"
printf "${TXT_AGENT_API}\n" "$DOMAIN" "${AGENT_ALLOW:-none — add: arnetctl allowlist add --scope agent --cidr X and re-run install.sh --agent-allow X}"
printf "${TXT_AGENT_TOKEN}\n"
printf "${TXT_AGENT_CA}\n" "$ARNET_HOME"
[[ -n "${SERVER_PIN:-}" ]] && printf "${TXT_SERVER_PIN}\n" "$SERVER_PIN" "$ARNET_HOME"
printf "${TXT_AGENT_PKG}\n" "$ARNET_HOME"
printf "${TXT_TEST_AGENT}\n" "$DOMAIN" "${SERVER_PIN:+ --cacert caddy-local-root.crt}"
echo
printf "${TXT_F2_VERSION}\n"
