#!/usr/bin/env bash
# Ar-Net Control Panel — Instalator dla sieci lokalnej (Ubuntu 22.04 / 24.04)
# Wersja uproszczona: tylko TLS internal, domyślne dane admin/admin, sieci prywatne RFC1918
# Użycie: sudo ./install-local.sh [ADRES_IP_LUB_DOMENA]
#       sudo ./install-local.sh --skip-checksums   # pomiń weryfikację sum (NIEZALECANE)
set -euo pipefail
umask 027

SRC_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ARNET_PKG_VERSION="$(tr -d '[:space:]' < "$SRC_DIR/VERSION")"
VERSION="$ARNET_PKG_VERSION"
ARNET_HOME="${ARNET_HOME:-/opt/arnet}"
LOG_FILE="/var/log/arnet-install-local.log"

# ---------- argumenty wiersza poleceń ----------
SKIP_CHECKSUMS="no"
for arg in "$@"; do
  case "$arg" in
    --skip-checksums|--no-checksums) SKIP_CHECKSUMS="yes" ;;
    -h|--help)
      echo "Użycie: sudo ./install-local.sh [ADRES_IP_LUB_DOMENA] [--skip-checksums]"
      echo "  ADRES_IP_LUB_DOMENA  — adres IP lub nazwa hosta panelu (domyślnie: pierwszy adres LAN)"
      echo "  --skip-checksums     — pomiń weryfikację checksums.sha256 (NIEZALECANE, tylko awaryjnie)"
      exit 0 ;;
    *)
      # Pierwszy argument nie-flagowy = DOMAIN
      if [[ -z "${ARNET_DOMAIN:-}" && "$arg" != -* ]]; then
        ARNET_DOMAIN="$arg"
      fi ;;
  esac
done

# ---------- parametry domyślne (lokalne) ----------
DOMAIN="${ARNET_DOMAIN:-}"
ADMIN_EMAIL="${ARNET_ADMIN_EMAIL:-admin@local}"
ADMIN_PASSWORD="${ARNET_ADMIN_PASSWORD:-admin}"
# RFC1918 + bieżący adres SSH (SSH_CLIENT może być nieustawiony przy set -u)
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
warn() { echo "${c_yel}UWAGA:${c_off} $*" >&2; }
die()  { echo "${c_red}BŁĄD:${c_off} $*" >&2; exit 1; }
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
  for c in "${arr[@]}"; do valid_cidr "$c" || die "Nieprawidłowy lub zbyt szeroki wpis allowlist: '$c' (min. /8 IPv4, /16 IPv6)"; done
}

caddy_host() { local h="$1"; [[ "$h" == *:* && "$h" != \[* ]] && echo "[$h]" || echo "$h"; }

# ---------- 0. wymagania ----------
[[ $EUID -eq 0 ]] || die "Uruchom jako root: sudo ./install-local.sh"
mkdir -p "$(dirname "$LOG_FILE")"; touch "$LOG_FILE"; chmod 600 "$LOG_FILE"
exec 3>&1
exec > >(tee -a "$LOG_FILE") 2>&1
echo "---- $(date -Is) install-local.sh ${VERSION} ----"

step "Sprawdzam system"
. /etc/os-release
VERSION="$ARNET_PKG_VERSION"
SUPPORTED_UBUNTU="22.04 24.04"
if [[ "${ID:-}" == "ubuntu" && " $SUPPORTED_UBUNTU " == *" ${VERSION_ID:-} "* ]]; then
  info "System: ${PRETTY_NAME} — wspierany."
elif [[ "${ID:-}" == "ubuntu" ]]; then
  ver_major="${VERSION_ID%%.*}"
  if [[ "$ver_major" =~ ^[0-9]+$ && "$ver_major" -ge 22 ]]; then
    warn "Wykryto ${PRETTY_NAME}. Wspierane wydania: Ubuntu 22.04 / 24.04 LTS. Nowsze wydania zwykle działają."
  else
    die "Wymagane Ubuntu 22.04 lub nowsze — starsze wydania nie są wspierane."
  fi
else
  die "Instalator przeznaczony dla Ubuntu Server 22.04 / 24.04 LTS. Wykryto: ${PRETTY_NAME:-nieznany system}."
fi
[[ "$(uname -m)" == "x86_64" ]] || die "Wymagana architektura amd64 (x86_64)."

cd "$SRC_DIR"

# Weryfikacja sum kontrolnych (tylko paczka release; w klonie git pomijamy — źródła są w repo)
if [[ "$SKIP_CHECKSUMS" == "yes" ]]; then
  step "Weryfikacja sum kontrolnych — pominięta (--skip-checksums)"
  warn "Pominięto weryfikację integralności paczki."
elif [[ -f "checksums.sha256" && ! -d ".git" ]]; then
  step "Weryfikuję sumy kontrolne paczki"
  bad=0; miss=0; ok=0
  while read -r sum path; do
    [[ -z "${sum:-}" || "${sum:0:1}" == "#" ]] && continue
    path="${path#\*}"
    if [[ ! -e "$path" ]]; then
      case "$path" in
        ./agent-windows/dist/*|agent-windows/dist/*|./docs/zrzuty/*|./bin/*) ;;
        *) miss=$((miss+1)); echo "BRAK: $path" >&2 ;;
      esac
      continue
    fi
    if [[ "$(sha256sum "$path" | cut -d' ' -f1)" == "$sum" ]]; then ok=$((ok+1)); else bad=$((bad+1)); echo "NIEZGODNA SUMA: $path" >&2; fi
  done < "checksums.sha256"
  if (( bad > 0 || miss > 0 )); then
    die "Suma kontrolna paczki niezgodna (złe: $bad, brakujące: $miss). Użyj --skip-checksums tylko awaryjnie."
  fi
  info "Sumy kontrolne OK ($ok plików)."
else
  step "Weryfikacja sum kontrolnych — pominięta (klon git / brak checksums.sha256)"
  info "Instalacja ze źródeł git — integralność weryfikowana przez git, nie przez checksums.sha256."
fi

# ---------- 1. parametry ----------
step "Parametry instalacji (lokalna)"

# Domena/adres IP — domyślnie pierwszy adres LAN
if [[ -z "$DOMAIN" ]]; then
  DOMAIN="$(hostname -I 2>/dev/null | awk '{print $1}')"
  [[ -n "$DOMAIN" ]] || DOMAIN="$(hostname -f 2>/dev/null || hostname)"
fi
[[ -n "$DOMAIN" ]] || die "Nie wykryto adresu IP ani nazwy hosta. Podaj ARNET_DOMAIN."
[[ "$DOMAIN" =~ ^[A-Za-z0-9.:-]+$ ]] || die "Nieprawidłowa domena/IP: $DOMAIN"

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
    [[ "$_a" =~ ^[A-Za-z0-9.:-]+$ ]] || die "Nieprawidłowy alias domeny/IP: $_a"
  done
fi

info "Domena/adres:     $DOMAIN"
[[ -n "$DOMAIN_ALIASES" ]] && info "Aliasy (IP):      $DOMAIN_ALIASES"
info "Tryb TLS:         internal (własne CA Caddy)"
info "Allowlist panel:  $ALLOW"
info "Allowlist agent:  $AGENT_ALLOW"
info "Admin email:      $ADMIN_EMAIL"
info "Hasło:            jednorazowe, wypisane na końcu instalacji"
info "Budowanie:        $BUILD_MODE"

ALLOW="$(normalize_list "$ALLOW")"
AGENT_ALLOW="$(normalize_list "$AGENT_ALLOW")"
validate_list "$ALLOW"
validate_list "$AGENT_ALLOW"

# ---------- 2. pakiety i Docker ----------
step "Instaluję pakiety systemowe i Docker"
export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
apt-get install -y -qq ca-certificates curl openssl gnupg tzdata >/dev/null

if command -v docker >/dev/null 2>&1 && docker compose version >/dev/null 2>&1; then
  info "Docker już zainstalowany: $(docker --version)"
else
  step "Instaluję Docker Engine + Compose plugin ($DOCKER_SOURCE)"
  CODENAME="${UBUNTU_CODENAME:-${VERSION_CODENAME:-}}"
  if [[ "$DOCKER_SOURCE" == "docker" ]] && ! curl -fsSL --max-time 20 -o /dev/null "https://download.docker.com/linux/ubuntu/dists/${CODENAME}/Release"; then
    warn "Repozytorium download.docker.com nie ma gałęzi '${CODENAME}' — używam pakietów Ubuntu (docker.io + docker-compose-v2)."
    DOCKER_SOURCE="ubuntu"
  fi
  if [[ "$DOCKER_SOURCE" == "ubuntu" ]]; then
    apt-get install -y -qq docker.io >/dev/null
    apt-get install -y -qq docker-compose-v2 >/dev/null || die "Brak pakietu docker-compose-v2 — włącz 'universe' lub użyj repozytorium Docker."
    apt-get install -y -qq docker-buildx >/dev/null 2>&1 || warn "Pakiet docker-buildx niedostępny."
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
docker compose version >/dev/null || die "Brak 'docker compose' (plugin Compose v2)."

# ---------- 3. katalogi i pliki ----------
step "Przygotowuję $ARNET_HOME"
install -d -m 0750 "$ARNET_HOME" "$ARNET_HOME/deploy" "$ARNET_HOME/bin" "$ARNET_HOME/src" "$ARNET_HOME/tls" "$ARNET_HOME/pki"
install -d -m 0700 "$ARNET_HOME/secrets" "$ARNET_HOME/backups"
# Katalog na nagrania sesji pulpitu zdalnego (lokalny dysk)
install -d -m 0750 "$ARNET_HOME/recordings"
install -d -m 0750 "$ARNET_HOME/data/uploads"
cp -f compose.yaml Dockerfile .dockerignore VERSION "$ARNET_HOME/"
rm -rf "$ARNET_HOME/tools"; cp -r tools "$ARNET_HOME/tools"; chmod 0755 "$ARNET_HOME/tools/"*.sh
cp -rf deploy/. "$ARNET_HOME/deploy/"
# bin/arnet-server nie istnieje w repo (jest budowany w Dockerze) — pomijamy kopiowanie
rm -rf "$ARNET_HOME/src/server"; cp -r src/server "$ARNET_HOME/src/server"
# Official postgres image re-execs as uid 999 before reading init scripts.
# umask 027 leaves this directory 0750 root:root, so that ls exits 2 and the container restart-loops.
chmod 0755 "$ARNET_HOME/deploy/db-init" "$ARNET_HOME/deploy/db-init/"*.sh 2>/dev/null || true
install -m 0750 deploy/scripts/arnetctl /usr/local/sbin/arnetctl
chmod +x /usr/local/sbin/arnetctl
for f in docs/*.md README.md INSTALL.md SECURITY.md; do [[ -f "$f" ]] && install -D -m 0640 "$f" "$ARNET_HOME/docs/$(basename "$f")"; done

# ---------- 4. sekrety ----------
step "Generuję sekrety (tylko jeśli nie istnieją)"
gen_secret() {
  local f="$ARNET_HOME/secrets/$1"
  if [[ ! -s "$f" ]]; then
    if [[ "$2" == "hex" ]]; then openssl rand -hex 32 > "$f"; else openssl rand -base64 32 > "$f"; fi
    info "  wygenerowano: $1"
  else
    info "  istnieje:     $1"
  fi
  chown "$3" "$f"; chmod "$4" "$f"
}
gen_secret db_owner_password hex 999:65532 0440
gen_secret db_app_password   hex 999:65532 0440
gen_secret master_key        b64 65532:65532 0400
gen_secret backup_passphrase hex 0:0 0400

# CA agentów (ECDSA P-256, 10 lat)
if [[ ! -s "$ARNET_HOME/secrets/agent_ca.key" || ! -s "$ARNET_HOME/pki/agent-ca.pem" ]]; then
  [[ -s "$ARNET_HOME/pki/agent-ca.pem" ]] && cp -a "$ARNET_HOME/pki/agent-ca.pem" "$ARNET_HOME/pki/agent-ca.pem.orphan.$(date +%s)"
  openssl ecparam -name prime256v1 -genkey -noout -out "$ARNET_HOME/secrets/agent_ca.key"
  openssl req -x509 -new -key "$ARNET_HOME/secrets/agent_ca.key" -sha256 -days 3650 \
    -subj "/O=Ar-Net/OU=Ar-Net/CN=Ar-Net Agent CA $(hostname -s)" \
    -addext "basicConstraints=critical,CA:TRUE,pathlen:0" -addext "keyUsage=critical,keyCertSign,cRLSign" \
    -addext "subjectKeyIdentifier=hash" -out "$ARNET_HOME/pki/agent-ca.pem"
  info "  wygenerowano: CA agentów"
else
  info "  istnieje:     CA agentów"
fi
chown 65532:65532 "$ARNET_HOME/secrets/agent_ca.key"; chmod 0400 "$ARNET_HOME/secrets/agent_ca.key"
chown 0:0 "$ARNET_HOME/pki/agent-ca.pem"; chmod 0644 "$ARNET_HOME/pki/agent-ca.pem"

# Command-signing key
if [[ ! -s "$ARNET_HOME/secrets/command_sign.key" ]]; then
  openssl ecparam -name prime256v1 -genkey -noout -out "$ARNET_HOME/secrets/command_sign.key"
  info "  wygenerowano: klucz podpisu komend"
fi
chown 65532:65532 "$ARNET_HOME/secrets/command_sign.key"; chmod 0400 "$ARNET_HOME/secrets/command_sign.key"

# ---------- 5. konfiguracja ----------
step "Zapisuję konfigurację (.env, Caddyfile)"
ARNET_IMAGE_TAG="$(echo "${ARNET_PKG_VERSION:-0.5.0}" | tr -cd 'A-Za-z0-9._-')"
[[ -n "$ARNET_IMAGE_TAG" ]] || ARNET_IMAGE_TAG="0.5.0"

cat > "$ARNET_HOME/.env" <<ENV
# Ar-Net Control Panel — konfiguracja lokalna (wygenerowano $(date -Is))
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
# Session recording (remote desktop) — local storage on disk
ARNET_RECORDING_ENABLED=true
ARNET_RECORDING_STORAGE=local
ARNET_RECORDING_LOCAL_PATH=/var/lib/arnet/recordings
ARNET_RECORDING_CHUNK_DURATION=30
ARNET_RECORDING_MAX_DURATION=28800
ARNET_RECORDING_REQUIRE_CONSENT=false
ARNET_RECORDING_MIME_TYPE=video/webm
ARNET_RECORDING_VIDEO_CODEC=vp9
ARNET_RECORDING_AUDIO_CODEC=opus
ENV
chmod 600 "$ARNET_HOME/.env"

# Generuj Caddyfile z szablonu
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

# ---------- 6. obraz i start ----------
cd "$ARNET_HOME"
# Eksportuj wszystkie zmienne z .env do środowiska — compose.yaml interpoluje
# ${ARNET_DOMAIN}, ${ARNET_ALLOWLIST_CIDRS} itd. także przy `docker compose config/up`,
# a samo --env-file NIE podstawia ich do interpolacji (tylko do kontenerów).
set -a
# shellcheck disable=SC1091
source "$ARNET_HOME/.env"
set +a
dc() { docker compose --project-directory "$ARNET_HOME" -f "$ARNET_HOME/compose.yaml" --env-file "$ARNET_HOME/.env" "$@"; }

step "Pobieram obrazy bazowe (postgres, caddy)"
dc pull db caddy

step "Buduję obraz arnet-server ($BUILD_MODE)"
if ! dc build server; then
  if [[ "$BUILD_MODE" == "source" ]]; then
    warn "Kompilacja ze źródeł nie powiodła się — używam binarki z paczki (prebuilt)."
    BUILD_MODE=prebuilt; sed -i 's/^ARNET_BUILD_MODE=.*/ARNET_BUILD_MODE=prebuilt/' .env
    dc build server
  else
    die "Budowanie obrazu nie powiodło się."
  fi
fi

step "Uruchamiam bazę danych"
dc up -d db
for i in $(seq 1 60); do
  [[ "$(docker inspect -f '{{.State.Health.Status}}' "$(dc ps -q db)" 2>/dev/null)" == "healthy" ]] && break
  sleep 2
  if [[ $i -eq 60 ]]; then
    dc logs --tail 80 db >&2 || true
    die "PostgreSQL nie wystartował."
  fi
done

step "Uruchamiam serwer (migracje) i Caddy"
dc up -d --remove-orphans server caddy
for i in $(seq 1 60); do
  st="$(docker inspect -f '{{.State.Health.Status}}' "$(dc ps -q server)" 2>/dev/null || echo starting)"
  [[ "$st" == "healthy" ]] && break
  sleep 2; [[ $i -eq 60 ]] && { dc logs --tail 50 server; die "arnet-server nie jest zdrowy."; }
done
dc exec -T server /arnet-server version

# ---------- 7. pierwszy administrator (tylko gdy konto jeszcze nie istnieje) ----------
# Never reset an existing password on reinstall — that wiped production logins.
# admin create prints a one-time password (policy min 12 chars; literal "admin" is rejected).
step "Konto administratora (${ADMIN_EMAIL})"
ADMIN_EXISTS="$(dc exec -T server /arnet-server admin list 2>/dev/null | awk -v e="$ADMIN_EMAIL" 'BEGIN{IGNORECASE=1} $2==e {print "yes"; exit}' || true)"
if [[ "$ADMIN_EXISTS" == "yes" ]]; then
  info "Administrator ${ADMIN_EMAIL} już istnieje — hasło i MFA bez zmian."
  ADMIN_PASSWORD="(bez zmian — konto już było w bazie)"
else
  CREATED_PW="$(dc exec -T server /arnet-server admin create --email "$ADMIN_EMAIL" --role admin --quiet 2>/dev/null | tr -d '\r\n' || true)"
  if [[ -n "$CREATED_PW" ]]; then
    ADMIN_PASSWORD="$CREATED_PW"
  else
    warn "Nie utworzono admina. Ręcznie: arnetctl admin create --email ${ADMIN_EMAIL}"
    ADMIN_PASSWORD="(utwórz ręcznie)"
  fi
fi

# ---------- 8. certyfikat CA (tryb internal) ----------
step "Pobieram certyfikat CA Caddy"
for i in $(seq 1 30); do
  if dc cp caddy:/data/caddy/pki/authorities/local/root.crt "$ARNET_HOME/caddy-local-root.crt" >/dev/null 2>&1; then
    chmod 644 "$ARNET_HOME/caddy-local-root.crt"; break
  fi
  sleep 2
done

# Pin TLS dla agentów
if [[ -f "$ARNET_HOME/caddy-local-root.crt" ]]; then
  NEW_PIN="$(openssl x509 -in "$ARNET_HOME/caddy-local-root.crt" -pubkey -noout | openssl pkey -pubin -outform der | sha256sum | cut -d' ' -f1)"
  sed -i "s/^ARNET_AGENT_SERVER_PIN=.*/ARNET_AGENT_SERVER_PIN=${NEW_PIN}/" "$ARNET_HOME/.env"
  dc up -d server >/dev/null 2>&1 || true
  SERVER_PIN="$NEW_PIN"
fi

# ---------- 8b. Trigger default tenant agent builds via API ----------
# After successful installation, trigger agent builds for the default tenant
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
  
  # Trigger builds for all platforms via database
  dc exec -T db psql -U arnet_owner -d arnet -c "
    INSERT INTO tenant_agent_builds (tenant_id, platform, status, build_config, triggered_by, retry_count)
    VALUES 
      ('$default_tenant_id', 'windows-zip', 'pending', '{}', NULL, 0),
      ('$default_tenant_id', 'windows-msi', 'pending', '{}', NULL, 0),
      ('$default_tenant_id', 'android-apk', 'pending', '{}', NULL, 0),
      ('$default_tenant_id', 'android-aab', 'pending', '{}', NULL, 0)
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

trigger_default_tenant_agent_builds

# ---------- 9. firewall (opcjonalnie) ----------
install -m 0755 deploy/firewall/arnet-docker-user.sh /usr/local/sbin/arnet-docker-user 2>/dev/null || true
if [[ "$FIREWALL" == "yes" ]]; then
  step "Włączam filtr DOCKER-USER"
  install -m 0644 deploy/systemd/arnet-firewall.service /etc/systemd/system/arnet-firewall.service 2>/dev/null || true
  systemctl daemon-reload
  systemctl enable --now arnet-firewall.service 2>/dev/null || true
  /usr/local/sbin/arnet-docker-user status || true
fi

# ---------- 10. backup ----------
if [[ "$BACKUP_TIMER" == "yes" ]]; then
  step "Instaluję codzienny backup (systemd timer, 02:30)"
  install -m 0644 deploy/systemd/arnet-backup.service deploy/systemd/arnet-backup.timer /etc/systemd/system/ 2>/dev/null || true
  systemctl daemon-reload
  systemctl enable --now arnet-backup.timer >/dev/null 2>&1 || true
fi

# ---------- 11. podsumowanie ----------
URL="https://${DOMAIN}"
CA_FINGERPRINT=""
if [[ -f "$ARNET_HOME/caddy-local-root.crt" ]]; then
  CA_FINGERPRINT="$(openssl x509 -in "$ARNET_HOME/caddy-local-root.crt" -noout -fingerprint -sha256 2>/dev/null | cut -d= -f2)"
fi

echo
echo "${c_mag}=====================================================================${c_off}"
echo " Ar-Net Control Panel ${VERSION} — zainstalowano (wersja lokalna)"
echo "${c_mag}=====================================================================${c_off}"
echo " Adres panelu:   ${URL}"
if [[ -n "$DOMAIN_ALIASES" ]]; then
  for _a in $(echo "$DOMAIN_ALIASES" | tr ',' ' '); do
    [[ -n "$_a" ]] || continue
    echo " Alias (IP):     https://${_a}"
  done
fi
echo " Dostęp z sieci: ${ALLOW}"
echo
echo " Login:          ${ADMIN_EMAIL}"
echo " Hasło:          ${ADMIN_PASSWORD}"
echo
if [[ -n "$CA_FINGERPRINT" ]]; then
  echo " TLS: własne CA Caddy. Zaimportuj do przeglądarek/urządzeń:"
  echo "      ${ARNET_HOME}/caddy-local-root.crt"
  echo "      SHA-256: ${CA_FINGERPRINT}"
fi
echo
echo " Status / logi:  arnetctl status | arnetctl logs [server|caddy|db]"
echo " Backup teraz:   arnetctl backup"
echo " Klucz backupu:  ${ARNET_HOME}/secrets/backup_passphrase  ← SKOPIUJ POZA SERWER"
echo " Allowlist CLI:  arnetctl allowlist list | arnetctl allowlist add --scope panel --cidr X"
echo " Log instalacji: ${LOG_FILE}"
echo
echo " Agenci Windows (F2):"
echo "   API agentów:   https://${DOMAIN}:9443  (mTLS, allowlist: ${AGENT_ALLOW})"
echo "   Token:         panel → Agenci → Tokeny rejestracji  (lub: arnetctl agent token --tenant default)"
echo "   CA agentów:    ${ARNET_HOME}/pki/agent-ca.pem"
[[ -n "${SERVER_PIN:-}" ]] && echo "   ServerPin:     ${SERVER_PIN}"
echo "   Paczka agenta: ${ARNET_HOME}/downloads/ArNetAgent-*-win-x64.zip (zawsze z caddy-local-root.crt)"
echo
echo "${c_grn}Instalacja zakończona pomyślnie!${c_off}"
echo " Panel dostępny pod: ${URL}"
echo " Loguj się jako: ${ADMIN_EMAIL} / ${ADMIN_PASSWORD}"
echo "${c_yel}Pierwsze logowanie wymusi konfigurację TOTP (Google Authenticator, Aegis, itp.) i zmianę hasła.${c_off}"
