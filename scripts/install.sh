#!/usr/bin/env bash
# Aelion Cloud installer and signed upgrader for Linux.
#
# All options are in usage() below, or run: install.sh --help
# Nothing runs before the last line, so a download that breaks off does nothing.

set -euo pipefail

REPO="${AELION_REPO:-Aelion-Solutions/aelion-cloud}"
API_BASE="${AELION_UPDATE_API_BASE:-https://api.github.com}"
COMPONENT=""
CHANNEL=""
# Set by the one-command setup: panel or node. Empty with --component.
MODE=""
GUIDED=0
# How the panel is reached: private, public, proxy or cert.
REACH=""
PANEL_HOST=""
PANEL_PORT=""
PANEL_HTTPS_PORT=""
ACME_EMAIL=""
PROXY_ADDRESSES=""
TLS_CERT_ARG=""
TLS_KEY_ARG=""
DATABASE_URL_ARG=""
REDIS_URL_ARG=""
OPEN_FIREWALL=1
NODE_PANEL_URL=""
NODE_TOKEN="${AELION_TOKEN:-}"
FORCE=0
VERSION=""
UPGRADE=0
INSTALL_DIR="/opt/aelion/bin"
RELEASE_PUBLIC_KEY="${AELION_RELEASE_PUBKEY:-${AELION_RELEASE_PUBLIC_KEY:-nxs46zrzWzGhUhfYgmpK3wUgBXNTp/iYLNUt0JWZmyw=}}"
ALLOW_UNSIGNED=0
ALLOW_DOWNGRADE=0
HEALTH_URL="${AELION_HEALTH_URL:-}"
HEALTH_RESOLVE=""
HEALTH_CA_CERT=""
NO_RESTART=0
INSTALL_SERVICE=0
START_SERVICE=0
DRY_RUN=0
HEALTH_TIMEOUT=15
HEALTH_INSECURE=0

WORK_DIR=""
STAGED_FILES=()
# Set once an error message was printed.
EXPLAINED=0

cleanup() {
  local status=$? f
  if [[ "${status}" -ne 0 && "${EXPLAINED}" -eq 0 ]]; then
    printf '[aelion-install] error: The installer stopped unexpectedly. Running the same command again is safe\n' >&2
  fi
  for f in "${STAGED_FILES[@]:-}"; do
    if [[ -n "${f}" && -e "${f}" ]]; then
      rm -f "${f}"
    fi
  done
  if [[ -n "${WORK_DIR}" && -d "${WORK_DIR}" ]]; then
    rm -rf "${WORK_DIR}"
  fi
}
trap cleanup EXIT
trap 'EXPLAINED=1; exit 130' INT
trap 'EXPLAINED=1; exit 143' TERM

curl_https() {
  curl --proto '=https' --proto-redir '=https' --tlsv1.2 -fsSL "$@"
}

validate_repo() {
  local repo="$1"
  if [[ ! "${repo}" =~ ^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$ ]] || [[ "${repo}" == *".."* ]]; then
    die "Invalid --repo '${repo}' (expected owner/repo)"
  fi
}

validate_version_tag() {
  local tag="$1"
  local label="$2"
  if [[ ! "${tag}" =~ ^v?[0-9]+\.[0-9]+\.[0-9]+([.-][0-9A-Za-z.-]+)?$ ]] || [[ "${tag}" == *".."* ]]; then
    die "Invalid ${label} '${tag}' (expected semver tag like v1.2.3)"
  fi
}

validate_health_url() {
  local url="$1"
  if [[ -z "${url}" ]]; then
    return 0
  fi
  if [[ ! "${url}" =~ ^https?://[^[:space:]]+$ ]]; then
    die "Invalid --health-url '${url}' (must start with http:// or https://)"
  fi
}

installed_version() {
  local raw_ver version
  raw_ver="$("$1" --version 2>/dev/null || "$1" version 2>/dev/null || true)"
  version="$(printf '%s\n' "${raw_ver}" | grep -Eo 'v?[0-9]+\.[0-9]+\.[0-9]+([.-][0-9A-Za-z.-]+)?' | head -n 1 || true)"
  # Published binaries can report 0.8.0-nightly.5-dev+<commit> for 0.8.0-nightly.5.
  if [[ "${version}" == *-*-dev ]]; then
    version="${version%-dev}"
  fi
  printf '%s' "${version}"
}

version_is_older() {
  # "~" sorts before the end of the string, so a prerelease is older than its release.
  local left right
  left="$(printf '%s' "${1#v}" | sed 's/-/~/')"
  right="$(printf '%s' "${2#v}" | sed 's/-/~/')"
  [[ "${left}" != "${right}" && "$(printf '%s\n%s\n' "${left}" "${right}" | sort -V | head -n 1)" == "${left}" ]]
}

check_not_downgrade() {
  local target_bin="$1"
  local target_tag="$2"
  if [[ "${ALLOW_DOWNGRADE}" -eq 1 ]] || [[ "${UPGRADE}" -ne 1 && -z "${MODE}" ]]; then
    return 0
  fi
  if [[ ! -x "${target_bin}" || -L "${target_bin}" ]]; then
    return 0
  fi
  local installed_ver
  installed_ver="$(installed_version "${target_bin}")"
  if [[ -z "${installed_ver}" ]]; then
    return 0
  fi
  if command -v python3 >/dev/null 2>&1; then
    if ! python3 - "${installed_ver}" "${target_tag}" <<'PY'
import sys
def key(v):
    s = v.lstrip("v").split("+", 1)[0]
    core, _, pre = s.partition("-")
    parts = core.split(".")
    if len(parts) != 3 or not all(p.isdigit() for p in parts):
        return None
    nums = tuple(int(p) for p in parts)
    if not pre:
        return nums + (1, ())
    pre_key = tuple((0, int(p)) if p.isdigit() else (1, p) for p in pre.split("."))
    return nums + (0, pre_key)
cur, tgt = key(sys.argv[1]), key(sys.argv[2])
if cur is not None and tgt is not None and tgt < cur:
    sys.exit(1)
PY
    then
      die "Refusing downgrade of ${target_bin} from ${installed_ver} to ${target_tag} (pass --allow-downgrade to override)"
    fi
  elif command -v node >/dev/null 2>&1; then
    if ! node - "${installed_ver}" "${target_tag}" <<'JS'
function parse(v) {
  const s = v.replace(/^v/, '').split('+', 1)[0];
  const [core, pre = ''] = s.split('-', 2);
  const parts = core.split('.').map((x) => (/^\d+$/.test(x) ? Number(x) : NaN));
  if (parts.length !== 3 || parts.some(Number.isNaN)) return null;
  return { parts, pre: pre ? pre.split('.') : [] };
}
function cmp(a, b) {
  for (let i = 0; i < 3; i++) if (a.parts[i] !== b.parts[i]) return a.parts[i] - b.parts[i];
  if (a.pre.length === 0 && b.pre.length === 0) return 0;
  if (a.pre.length === 0) return 1;
  if (b.pre.length === 0) return -1;
  const n = Math.min(a.pre.length, b.pre.length);
  for (let i = 0; i < n; i++) {
    if (a.pre[i] === b.pre[i]) continue;
    const an = /^\d+$/.test(a.pre[i]), bn = /^\d+$/.test(b.pre[i]);
    if (an && bn) return Number(a.pre[i]) - Number(b.pre[i]);
    if (an) return -1;
    if (bn) return 1;
    return a.pre[i] < b.pre[i] ? -1 : 1;
  }
  return a.pre.length - b.pre.length;
}
const cur = parse(process.argv[2]), tgt = parse(process.argv[3]);
if (cur && tgt && cmp(tgt, cur) < 0) process.exit(1);
JS
    then
      die "Refusing downgrade of ${target_bin} from ${installed_ver} to ${target_tag} (pass --allow-downgrade to override)"
    fi
  else
    if version_is_older "${target_tag}" "${installed_ver}"; then
      die "Refusing downgrade of ${target_bin} from ${installed_ver} to ${target_tag} (pass --allow-downgrade to override)"
    fi
  fi
}

log() {
  printf '[aelion-install] %s\n' "$*"
}

warn() {
  printf '[aelion-install] warning: %s\n' "$*" >&2
}

die() {
  EXPLAINED=1
  printf '[aelion-install] error: %s\n' "$*" >&2
  exit 1
}

usage() {
  cat <<'USAGE'
Aelion Cloud installer

Install or update the panel (sets up PostgreSQL and Redis on this machine):
  curl -fsSL <url>/install.sh | sudo bash
  curl -fsSL <url>/install.sh | sudo bash -s -- --host panel.example.com

Answer a few questions instead:
  curl -fsSL <url>/install.sh | sudo bash -s -- --guided

Add a node (copy this command from the panel under Nodes, Add Node):
  curl -fsSL <url>/install.sh | sudo bash -s -- node --panel-url <url> --token <token>

Setup options:
  --guided                Ask for every setting in the terminal
  --host <domain|ip>      Public address of the panel. Gets a free Let's Encrypt
                          certificate; ports 80 and 443 must be reachable
  --email <address>       Contact address for Let's Encrypt (optional)
  --port <port>           HTTP port of the panel (default: 80)
  --https-port <port>     HTTPS port of the panel (default: 443)
  --database-url <url>    Use this PostgreSQL 15+ instead of installing one
                          ("local" goes back to installing one)
  --redis-url <url>       Use this Redis 6+ instead of installing one
                          ("local" goes back to installing one)
  --no-firewall           Do not open the panel ports in ufw or firewalld
  --panel-url <url>       node: address of the panel
  --token <token>         node: one-time token from the panel (or AELION_TOKEN)
  --force                 node: register again although it already is a node.
                          Stops the servers it runs for its current panel

Release options:
  --channel <stable|rc|nightly>  Release channel (default: the most stable one
                                 that has a release)
  --version <tag>         Use this release, for example v0.8.0
  --allow-downgrade       Allow an older version than the installed one
  --dry-run               Download and verify only, change nothing

Binaries only, without any setup:
  --component <panel|daemon|all>  Component(s) to install or upgrade
  --upgrade               Back up, replace, restart, check health, roll back on failure
  --install-service       Create /etc/aelion/*.env if missing and the systemd unit
  --start                 With --install-service, start the service when configured
  --no-restart            Do not restart services after an upgrade
  --install-dir <dir>     Binary directory (default: /opt/aelion/bin)
  --health-url <url>      Panel health check URL
  --pubkey <key|file>     Ed25519 release public key (or AELION_RELEASE_PUBLIC_KEY)
  --allow-unsigned        Accept a release without signature (SHA256 is still checked)
  --repo <owner/repo>     GitHub repository
  -h, --help              Show this help
USAGE
}

parse_args() {
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --component|--channel|--version|--install-dir|--health-url|--repo|--host|--email|--port|--https-port|--database-url|--redis-url|--panel-url|--token)
        [[ $# -ge 2 && -n "$2" ]] || die "$1 needs a value"
        ;;
    esac
    case "$1" in
      panel|node)
        [[ -z "${MODE}" ]] || die "Choose either panel or node"
        MODE="$1"
        shift
        ;;
      --host)
        PANEL_HOST="$2"
        shift 2
        ;;
      --email)
        ACME_EMAIL="$2"
        shift 2
        ;;
      --port)
        PANEL_PORT="$2"
        shift 2
        ;;
      --https-port)
        PANEL_HTTPS_PORT="$2"
        shift 2
        ;;
      --database-url)
        DATABASE_URL_ARG="$2"
        shift 2
        ;;
      --redis-url)
        REDIS_URL_ARG="$2"
        shift 2
        ;;
      --panel-url)
        NODE_PANEL_URL="$2"
        shift 2
        ;;
      --token)
        NODE_TOKEN="$2"
        shift 2
        ;;
      --guided)
        GUIDED=1
        shift
        ;;
      --no-firewall)
        OPEN_FIREWALL=0
        shift
        ;;
      --force)
        FORCE=1
        shift
        ;;
      --component)
        COMPONENT="${2:-}"
        shift 2
        ;;
      --component=*)
        COMPONENT="${1#*=}"
        shift
        ;;
      --channel)
        CHANNEL="${2:-}"
        shift 2
        ;;
      --channel=*)
        CHANNEL="${1#*=}"
        shift
        ;;
      --version)
        VERSION="${2:-}"
        shift 2
        ;;
      --version=*)
        VERSION="${1#*=}"
        shift
        ;;
      --upgrade)
        UPGRADE=1
        shift
        ;;
      --install-dir)
        INSTALL_DIR="${2:-}"
        shift 2
        ;;
      --install-dir=*)
        INSTALL_DIR="${1#*=}"
        shift
        ;;
      --pubkey)
        [[ $# -ge 2 ]] || die "--pubkey requires a non-empty Ed25519 public key"
        RELEASE_PUBLIC_KEY="$2"
        [[ -n "${RELEASE_PUBLIC_KEY//[[:space:]]/}" ]] \
          || die "--pubkey cannot be empty (pass --allow-unsigned to bypass signature verification)"
        shift 2
        ;;
      --pubkey=*)
        RELEASE_PUBLIC_KEY="${1#*=}"
        [[ -n "${RELEASE_PUBLIC_KEY//[[:space:]]/}" ]] \
          || die "--pubkey cannot be empty (pass --allow-unsigned to bypass signature verification)"
        shift
        ;;
      --allow-unsigned)
        ALLOW_UNSIGNED=1
        shift
        ;;
      --allow-downgrade)
        ALLOW_DOWNGRADE=1
        shift
        ;;
      --health-url)
        HEALTH_URL="${2:-}"
        shift 2
        ;;
      --health-url=*)
        HEALTH_URL="${1#*=}"
        shift
        ;;
      --no-restart)
        NO_RESTART=1
        shift
        ;;
      --install-service)
        INSTALL_SERVICE=1
        shift
        ;;
      --start)
        START_SERVICE=1
        shift
        ;;
      --dry-run)
        DRY_RUN=1
        shift
        ;;
      --repo)
        REPO="${2:-}"
        shift 2
        ;;
      --repo=*)
        REPO="${1#*=}"
        shift
        ;;
      -h|--help)
        usage
        exit 0
        ;;
      *)
        die "Unknown argument: $1 (use --help for usage)"
        ;;
    esac
  done

  if [[ -n "${COMPONENT}" && ( -n "${MODE}" || "${GUIDED}" -eq 1 ) ]]; then
    die "--component only installs binaries and cannot be combined with panel, node or --guided"
  fi
  if [[ -z "${COMPONENT}" ]]; then
    COMPONENT="panel"
    if [[ "${UPGRADE}" -eq 0 && "${INSTALL_SERVICE}" -eq 0 ]]; then
      MODE="${MODE:-panel}"
      COMPONENT="${MODE/node/daemon}"
    fi
  fi

  case "${COMPONENT}" in
    panel|daemon|all) ;;
    *) die "Invalid --component '${COMPONENT}' (expected panel, daemon, or all)" ;;
  esac

  case "${CHANNEL}" in
    ""|stable|rc|nightly) ;;
    *) die "Invalid --channel '${CHANNEL}' (expected stable, rc, or nightly)" ;;
  esac

  if [[ "${GUIDED}" -eq 1 && -z "${MODE}" ]]; then
    die "--guided cannot be combined with --component, --upgrade or --install-service"
  fi

  if [[ "${START_SERVICE}" -eq 1 && "${INSTALL_SERVICE}" -eq 0 ]]; then
    die "--start requires --install-service"
  fi

  validate_repo "${REPO}"
  if [[ -n "${VERSION}" ]]; then
    validate_version_tag "${VERSION}" "--version"
  fi
  validate_health_url "${HEALTH_URL}"
}

require_cmd() {
  command -v "$1" >/dev/null 2>&1 || die "Required command '$1' not found in PATH"
}

detect_platform() {
  local os arch
  os="$(uname -s | tr '[:upper:]' '[:lower:]')"
  [[ "${os}" == "linux" ]] || die "Unsupported OS '${os}'. This script supports Linux hosts."

  arch="$(uname -m)"
  case "${arch}" in
    x86_64|amd64) ARCH="amd64" ;;
    aarch64|arm64) ARCH="arm64" ;;
    *) die "Unsupported architecture '${arch}' (expected amd64 or arm64)" ;;
  esac
}

# The value exactly as written, with quotes and spaces.
read_panel_env_line() {
  [[ -f /etc/aelion/panel.env ]] || return 0
  sed -nE "s/^(export[[:space:]]+)?$1=//p" /etc/aelion/panel.env | tail -n 1
}

read_panel_env_var() {
  local key="$1"
  [[ -f /etc/aelion/panel.env ]] || return 0
  grep -E "^(export[[:space:]]+)?${key}=" /etc/aelion/panel.env 2>/dev/null \
    | tail -n 1 \
    | sed -E "s/^(export[[:space:]]+)?${key}=//" \
    | tr -d "\"'[:space:]" || true
}

panel_env_is_true() {
  local value
  value="$(read_panel_env_var "$1")"
  [[ "${value}" == "true" || "${value}" == "1" ]]
}

panel_public_url() {
  local key value
  for key in API_URL BACKEND_URL AELION_PUBLIC_URL PUBLIC_URL; do
    value="$(read_panel_env_var "${key}")"
    if [[ -n "${value}" ]]; then
      printf '%s' "${value%/}"
      return
    fi
  done
}

detect_default_health_url() {
  if [[ -n "${HEALTH_URL}" ]]; then
    return
  fi

  local env_health_url
  env_health_url="$(read_panel_env_var "AELION_HEALTH_URL")"
  if [[ -n "${env_health_url}" ]]; then
    HEALTH_URL="${env_health_url}"
    return
  fi

  local tls_cert https_cert https_port tls_ca public_url host port bind
  bind="$(read_panel_env_var "HOST")"
  case "${bind}" in
    ""|0.0.0.0|::|localhost) bind="127.0.0.1" ;;
    *:*) bind="[${bind}]" ;;
  esac
  tls_cert="$(read_panel_env_var "TLS_CERT")"
  https_cert="$(read_panel_env_var "HTTPS_CERT")"
  if [[ -n "${tls_cert}" || -n "${https_cert}" ]]; then
    https_port="$(read_panel_env_var "HTTPS_PORT")"
    https_port="${https_port:-443}"
    tls_ca="$(read_panel_env_var "TLS_CA")"
    if [[ -n "${tls_ca}" && -f "${tls_ca}" ]]; then
      HEALTH_CA_CERT="${tls_ca}"
    else
      # The request stays on this machine and only asks whether the panel is
      # up. The certificate can be for another name or from a private CA.
      HEALTH_INSECURE=1
    fi
    public_url="$(panel_public_url)"
    host=""
    if [[ "${public_url}" == https://* ]]; then
      host="${public_url#https://}"
      host="${host%%/*}"
      host="${host%%:*}"
      # An IPv6 address needs no name lookup.
      if [[ "${host}" == "["* ]]; then
        host=""
        HEALTH_CA_CERT=""
        HEALTH_INSECURE=1
      fi
    fi
    if [[ -n "${host}" ]]; then
      HEALTH_RESOLVE="${host}:${https_port}:${bind}"
      if [[ "${https_port}" != "443" ]]; then
        HEALTH_URL="https://${host}:${https_port}/api/health"
      else
        HEALTH_URL="https://${host}/api/health"
      fi
    elif [[ "${https_port}" != "443" ]]; then
      HEALTH_URL="https://${bind}:${https_port}/api/health"
    else
      HEALTH_URL="https://${bind}/api/health"
    fi
    return
  fi

  port="$(read_panel_env_var "PORT")"
  if [[ -n "${port}" && "${port}" != "80" ]]; then
    HEALTH_URL="http://${bind}:${port}/api/health"
  else
    HEALTH_URL="http://${bind}/api/health"
  fi
}

fetch_release_json() {
  local out="$1"
  if [[ -n "${VERSION}" ]]; then
    local tag="${VERSION}"
    if ! curl_https -H 'Accept: application/vnd.github+json' -H 'User-Agent: aelion-install-script' \
      -o "${out}" -- "${API_BASE}/repos/${REPO}/releases/tags/${tag}" 2>/dev/null; then
      if [[ "${tag}" != v* ]]; then
        tag="v${tag}"
        curl_https -H 'Accept: application/vnd.github+json' -H 'User-Agent: aelion-install-script' \
          -o "${out}" -- "${API_BASE}/repos/${REPO}/releases/tags/${tag}" \
          || die "Release tag '${VERSION}' not found in ${REPO}"
      else
        die "Release tag '${VERSION}' not found in ${REPO}"
      fi
    fi
  else
    if [[ "${CHANNEL}" == "stable" ]]; then
      if ! curl_https -H 'Accept: application/vnd.github+json' -H 'User-Agent: aelion-install-script' \
        -o "${out}" -- "${API_BASE}/repos/${REPO}/releases/latest"; then
        curl_https -H 'Accept: application/vnd.github+json' -H 'User-Agent: aelion-install-script' \
          -o "${out}" -- "${API_BASE}/repos/${REPO}/releases?per_page=100" \
          || die "Failed to fetch releases from ${API_BASE}/repos/${REPO}/releases"
      fi
    else
      curl_https -H 'Accept: application/vnd.github+json' -H 'User-Agent: aelion-install-script' \
        -o "${out}" -- "${API_BASE}/repos/${REPO}/releases?per_page=100" \
        || die "Failed to fetch releases from ${API_BASE}/repos/${REPO}/releases"
    fi
  fi
}

resolve_release_tag() {
  local json_file="$1"
  if [[ -n "${VERSION}" ]]; then
    if command -v jq >/dev/null 2>&1; then
      jq -r '.tag_name // empty' "${json_file}"
    elif command -v python3 >/dev/null 2>&1; then
      python3 -c 'import json,sys; print(json.load(open(sys.argv[1])).get("tag_name",""))' "${json_file}"
    elif command -v node >/dev/null 2>&1; then
      node -e 'const d=JSON.parse(require("fs").readFileSync(process.argv[1],"utf8")); console.log(d.tag_name||"")' "${json_file}"
    else
      die "One of jq, python3, or node is required to parse GitHub release metadata"
    fi
    return
  fi

  if command -v python3 >/dev/null 2>&1; then
    python3 - "${json_file}" "${CHANNEL}" <<'PY'
import json, re, sys

raw = json.load(open(sys.argv[1]))
releases = raw if isinstance(raw, list) else [raw]
channel = sys.argv[2]

def matches(r):
    if r.get("draft"):
        return False
    tag = (r.get("tag_name") or "").strip()
    if not tag:
        return False
    lower = tag.lower()
    if channel == "stable":
        return (not r.get("prerelease")) and ("-" not in tag.lstrip("v"))
    if channel == "rc":
        return "-rc" in lower
    if channel == "nightly":
        return "-nightly" in lower
    return False

def semver_key(tag):
    s = tag.lstrip("v").split("+", 1)[0]
    core, _, pre = s.partition("-")
    parts = core.split(".")
    if len(parts) != 3 or not all(p.isdigit() for p in parts):
        return (0, 0, 0, 0, ())
    nums = tuple(int(p) for p in parts)
    if not pre:
        return nums + (1, ())
    pre_key = tuple((0, int(p)) if p.isdigit() else (1, p) for p in pre.split("."))
    return nums + (0, pre_key)

candidates = [r for r in releases if matches(r)]
if not candidates:
    sys.exit(1)
candidates.sort(key=lambda r: semver_key(r["tag_name"]), reverse=True)
print(candidates[0]["tag_name"])
PY
  elif command -v node >/dev/null 2>&1; then
    node - "${json_file}" "${CHANNEL}" <<'JS'
const fs = require('node:fs');
const raw = JSON.parse(fs.readFileSync(process.argv[2], 'utf8'));
const releases = Array.isArray(raw) ? raw : [raw];
const channel = process.argv[3];
const matched = releases.filter((r) => {
  if (r.draft || !r.tag_name) return false;
  const tag = r.tag_name.trim();
  const lower = tag.toLowerCase();
  if (channel === 'stable') return !r.prerelease && !tag.replace(/^v/, '').includes('-');
  if (channel === 'rc') return lower.includes('-rc');
  if (channel === 'nightly') return lower.includes('-nightly');
  return false;
});
if (matched.length === 0) process.exit(1);
function parseSemver(tag) {
  const s = tag.replace(/^v/, '').split('+', 1)[0];
  const dashIdx = s.indexOf('-');
  const core = dashIdx === -1 ? s : s.slice(0, dashIdx);
  const pre = dashIdx === -1 ? '' : s.slice(dashIdx + 1);
  const parts = core.split('.');
  if (parts.length !== 3 || parts.some((p) => !/^\d+$/.test(p))) {
    return { core: [0, 0, 0], stable: 0, pre: [] };
  }
  const preParts = pre
    ? pre.split('.').map((p) => (/^\d+$/.test(p) ? [0, Number(p)] : [1, p]))
    : [];
  return { core: parts.map(Number), stable: pre ? 0 : 1, pre: preParts };
}
function compareSemverDesc(a, b) {
  const ka = parseSemver(a.tag_name);
  const kb = parseSemver(b.tag_name);
  for (let i = 0; i < 3; i += 1) {
    if (ka.core[i] !== kb.core[i]) return kb.core[i] - ka.core[i];
  }
  if (ka.stable !== kb.stable) return kb.stable - ka.stable;
  const len = Math.max(ka.pre.length, kb.pre.length);
  for (let i = 0; i < len; i += 1) {
    const pa = ka.pre[i];
    const pb = kb.pre[i];
    if (!pa) return 1;
    if (!pb) return -1;
    if (pa[0] !== pb[0]) return pb[0] - pa[0];
    if (pa[1] !== pb[1]) return pa[1] < pb[1] ? 1 : -1;
  }
  return 0;
}
matched.sort(compareSemverDesc);
console.log(matched[0].tag_name);
JS
  elif command -v jq >/dev/null 2>&1; then
    case "${CHANNEL}" in
      stable)
        jq -r '[(if type == "array" then . else [.] end)[] | select(.draft == false and .prerelease == false and ((.tag_name | ltrimstr("v") | contains("-")) | not))][0].tag_name // empty' "${json_file}"
        ;;
      rc)
        jq -r '[(if type == "array" then . else [.] end)[] | select(.draft == false and (.tag_name | ascii_downcase | contains("-rc")))][0].tag_name // empty' "${json_file}"
        ;;
      nightly)
        jq -r '[(if type == "array" then . else [.] end)[] | select(.draft == false and (.tag_name | ascii_downcase | contains("-nightly")))][0].tag_name // empty' "${json_file}"
        ;;
    esac
  else
    die "One of python3, node, or jq is required to resolve releases for channel '${CHANNEL}'"
  fi
}

asset_download_url() {
  local json_file="$1"
  local tag="$2"
  local name="$3"
  if command -v python3 >/dev/null 2>&1; then
    python3 - "${json_file}" "${tag}" "${name}" <<'PY'
import json, sys
data = json.load(open(sys.argv[1]))
tag, name = sys.argv[2], sys.argv[3]
rels = data if isinstance(data, list) else [data]
for r in rels:
    if r.get("tag_name") == tag:
        for a in r.get("assets", []):
            if a.get("name") == name:
                print(a.get("browser_download_url", ""))
                sys.exit(0)
PY
  elif command -v jq >/dev/null 2>&1; then
    jq -r --arg tag "${tag}" --arg name "${name}" '
      (if type == "array" then . else [.] end)
      | map(select(.tag_name == $tag))[0].assets[]
      | select(.name == $name) | .browser_download_url // empty
    ' "${json_file}" | head -n 1
  elif command -v node >/dev/null 2>&1; then
    node - "${json_file}" "${tag}" "${name}" <<'JS'
const fs = require('node:fs');
const data = JSON.parse(fs.readFileSync(process.argv[2], 'utf8'));
const rels = Array.isArray(data) ? data : [data];
const rel = rels.find((r) => r.tag_name === process.argv[3]);
const asset = rel?.assets?.find((a) => a.name === process.argv[4]);
if (asset?.browser_download_url) console.log(asset.browser_download_url);
JS
  fi
}

prepare_pubkey_pem() {
  local input="$1"
  local out_pem="$2"

  if [[ -f "${input}" ]]; then
    if grep -q -- "-----BEGIN" "${input}"; then
      cp "${input}" "${out_pem}"
      return 0
    fi
    input="$(tr -d '[:space:]' < "${input}")"
  fi

  if [[ "${input}" == *"-----BEGIN"* ]]; then
    printf '%b\n' "${input}" > "${out_pem}"
    return 0
  fi

  local compact raw_len
  compact="$(printf '%s' "${input}" | tr -d '[:space:]')"
  printf '%s' "${compact}" | base64 -d > "${WORK_DIR}/pub.bin" 2>/dev/null \
    || die "Failed to base64-decode Ed25519 public key"
  raw_len="$(wc -c < "${WORK_DIR}/pub.bin" | tr -d '[:space:]')"

  if [[ "${raw_len}" -eq 32 ]]; then
    # Wrap raw 32-byte Ed25519 key with RFC 8410 SPKI DER header.
    {
      printf '\x30\x2a\x30\x05\x06\x03\x2b\x65\x70\x03\x21\x00'
      cat "${WORK_DIR}/pub.bin"
    } > "${WORK_DIR}/pub.der"
  elif [[ "${raw_len}" -eq 44 ]]; then
    cp "${WORK_DIR}/pub.bin" "${WORK_DIR}/pub.der"
  else
    die "Invalid Ed25519 public key length (${raw_len} bytes; expected 32 raw or 44 SPKI DER)"
  fi

  {
    printf '%s\n' '-----BEGIN PUBLIC KEY-----'
    base64 < "${WORK_DIR}/pub.der" | fold -w 64
    printf '%s\n' '-----END PUBLIC KEY-----'
  } > "${out_pem}"
}

prepare_raw_sig() {
  local sig_file="$1"
  local out_raw="$2"
  local sz
  sz="$(wc -c < "${sig_file}" | tr -d '[:space:]')"
  if [[ "${sz}" -eq 64 ]]; then
    cp "${sig_file}" "${out_raw}"
    return 0
  fi
  tr -d '[:space:]' < "${sig_file}" | base64 -d > "${out_raw}" 2>/dev/null \
    || die "Failed to base64-decode SHA256SUMS.sig"
  sz="$(wc -c < "${out_raw}" | tr -d '[:space:]')"
  [[ "${sz}" -eq 64 ]] || die "Invalid Ed25519 signature length (${sz} bytes; expected 64)"
}

verify_ed25519_signature() {
  local sums_file="$1"
  local sig_file="$2"
  local pubkey="$3"

  local pub_pem="${WORK_DIR}/release-pub.pem"
  local sig_raw="${WORK_DIR}/SHA256SUMS.sig.raw"
  prepare_pubkey_pem "${pubkey}" "${pub_pem}"
  prepare_raw_sig "${sig_file}" "${sig_raw}"

  if command -v openssl >/dev/null 2>&1; then
    if openssl pkeyutl -verify -pubin -inkey "${pub_pem}" -rawin -in "${sums_file}" -sigfile "${sig_raw}" >/dev/null 2>&1; then
      log "Verified SHA256SUMS Ed25519 signature (openssl)"
      return 0
    fi
    die "Ed25519 signature verification FAILED for SHA256SUMS"
  fi

  if command -v python3 >/dev/null 2>&1; then
    if python3 - "${pub_pem}" "${sums_file}" "${sig_raw}" <<'PY'
import sys
from cryptography.hazmat.primitives.serialization import load_pem_public_key

pub = load_pem_public_key(open(sys.argv[1], "rb").read())
payload = open(sys.argv[2], "rb").read()
sig = open(sys.argv[3], "rb").read()
pub.verify(sig, payload)
PY
    then
      log "Verified SHA256SUMS Ed25519 signature (python3)"
      return 0
    fi
    die "Ed25519 signature verification FAILED (python3 cryptography)"
  fi

  if command -v node >/dev/null 2>&1; then
    if node - "${pub_pem}" "${sums_file}" "${sig_raw}" <<'JS'
const crypto = require('node:crypto');
const fs = require('node:fs');
const pub = crypto.createPublicKey(fs.readFileSync(process.argv[2], 'utf8'));
const ok = crypto.verify(null, fs.readFileSync(process.argv[3]), pub, fs.readFileSync(process.argv[4]));
process.exit(ok ? 0 : 1);
JS
    then
      log "Verified SHA256SUMS Ed25519 signature (node)"
      return 0
    fi
    die "Ed25519 signature verification FAILED (node)"
  fi

  die "Cannot verify Ed25519 signature: install openssl, python3-cryptography, or node"
}

verify_sha256() {
  local sums_file="$1"
  local archive_file="$2"
  local archive_name="$3"

  local expected actual
  expected="$(awk -v target="${archive_name}" '
    {
      name = $2
      sub(/^\*/, "", name)
      sub(/^\.\//, "", name)
      if (name == target) {
        h = tolower($1)
        if (found != "" && found != h) {
          print "CONFLICT"
          exit
        }
        found = h
      }
    }
    END {
      if (found != "") {
        print found
      }
    }
  ' "${sums_file}")"

  [[ "${expected}" != "CONFLICT" ]] || die "Conflicting duplicate SHA256 entries found for '${archive_name}' in SHA256SUMS"
  [[ -n "${expected}" ]] || die "No SHA256 entry found for '${archive_name}' in SHA256SUMS"

  if command -v sha256sum >/dev/null 2>&1; then
    actual="$(sha256sum "${archive_file}" | awk '{print tolower($1)}')"
  elif command -v shasum >/dev/null 2>&1; then
    actual="$(shasum -a 256 "${archive_file}" | awk '{print tolower($1)}')"
  else
    die "Neither sha256sum nor shasum found in PATH"
  fi

  [[ "${actual}" == "${expected}" ]] \
    || die "SHA256 checksum mismatch for ${archive_name}: expected ${expected}, got ${actual}"
  log "Verified SHA256 for ${archive_name}"
}

safe_extract_tar() {
  local archive_file="$1"
  local dest_dir="$2"
  mkdir -p "${dest_dir}"

  # Inspect archive members before extracting to block traversal, drive letters, and non-file entries.
  while IFS= read -r entry; do
    case "${entry}" in
      /*|*/..|../*|..|*/../*|*\\*|*:*)
        die "Refusing unsafe archive entry path: ${entry}"
        ;;
    esac
  done < <(tar -tzf "${archive_file}")

  # Read the listing first: grep -q would end tar early, which pipefail reports
  # as "no match" and would let a bad archive through.
  local listing
  listing="$(tar -tvzf "${archive_file}")"
  if grep -Eqv '^[-d]' <<<"${listing}"; then
    die "Refusing archive containing symlinks, hardlinks, or special device entries"
  fi
  if grep -Eq ' (link to|->) ' <<<"${listing}"; then
    die "Refusing archive containing link entries"
  fi

  tar --no-same-owner --no-same-permissions -xzf "${archive_file}" -C "${dest_dir}"

  if [[ -n "$(find "${dest_dir}" -type l 2>/dev/null)" ]]; then
    die "Refusing extracted archive containing symlinks"
  fi
}

apply_selinux_context() {
  local target="$1"
  if command -v restorecon >/dev/null 2>&1; then
    restorecon -F "${target}" >/dev/null 2>&1 || true
  fi
  if command -v getenforce >/dev/null 2>&1 && [[ "$(getenforce 2>/dev/null || true)" == "Enforcing" ]]; then
    if command -v chcon >/dev/null 2>&1; then
      local current_ctx
      current_ctx="$(ls -Z "${target}" 2>/dev/null || true)"
      if [[ "${current_ctx}" != *":bin_t:"* ]]; then
        chcon -t bin_t "${target}" >/dev/null 2>&1 || true
      fi
    fi
  fi
}

install_binary_atomic() {
  local src="$1"
  local target="$2"
  local dir base mode staged bak bak_tmp

  [[ ! -L "${target}" ]] || die "Refusing to overwrite symlink binary target: ${target}"

  dir="$(dirname "${target}")"
  base="$(basename "${target}")"
  mkdir -p "${dir}"

  mode="0755"

  staged="$(mktemp "${dir}/.${base}.new.XXXXXX")"
  STAGED_FILES+=("${staged}")
  bak="${target}.bak"

  cp "${src}" "${staged}"
  chmod "${mode}" "${staged}"

  if [[ -f "${target}" ]]; then
    bak_tmp="$(mktemp "${dir}/.${base}.bak.XXXXXX")"
    STAGED_FILES+=("${bak_tmp}")
    cp -p "${target}" "${bak_tmp}"
    mv -f "${bak_tmp}" "${bak}"
  fi

  mv -f "${staged}" "${target}"
  apply_selinux_context "${target}"
  log "Installed ${target} (mode ${mode})"
}

rollback_binary() {
  local target="$1"
  local bak="${target}.bak"
  if [[ -f "${bak}" ]]; then
    local dir base rb_tmp
    dir="$(dirname "${target}")"
    base="$(basename "${target}")"
    rb_tmp="$(mktemp "${dir}/.${base}.rollback.XXXXXX")"
    STAGED_FILES+=("${rb_tmp}")
    cp -p "${bak}" "${rb_tmp}"
    mv -f "${rb_tmp}" "${target}"
    apply_selinux_context "${target}"
    log "Rolled back ${target} from ${bak}"
  fi
}

systemd_unit_exists() {
  local unit="$1"
  command -v systemctl >/dev/null 2>&1 && systemctl cat "${unit}.service" >/dev/null 2>&1
}

random_hex() {
  local hex
  hex="$(od -An -N32 -tx1 /dev/urandom | tr -d ' \n')" || true
  [[ "${hex}" =~ ^[0-9a-f]{64}$ ]] || die "Could not generate a random secret (is 'od' installed?)"
  printf '%s' "${hex}"
}

# The data directory depends on daemon.env: installs without that file keep
# credentials and servers directly under /var/lib/aelion.
daemon_credentials_path() {
  local data_dir=""
  if [[ -f /etc/aelion/daemon.env ]]; then
    data_dir="$(sed -nE 's/^[[:space:]]*(export[[:space:]]+)?AELION_DATA_DIR[[:space:]]*=[[:space:]]*//p' /etc/aelion/daemon.env | tail -n 1 | tr -d "\"'\r" | sed 's/[[:space:]]*$//')"
  fi
  printf '%s/daemon/daemon-credentials.ae' "${data_dir:-/var/lib/aelion}"
}

ensure_env_template() {
  local component="$1"
  local env_dir="/etc/aelion"
  local env_file="${env_dir}/${component}.env"

  mkdir -p "${env_dir}"
  chmod 0750 "${env_dir}"

  if [[ -f "${env_file}" ]]; then
    log "Preserving existing ${env_file} (never overwritten)"
    if [[ "${component}" == "daemon" && ! -f "$(daemon_credentials_path)" \
      && -f /var/lib/aelion/daemon/daemon-credentials.ae ]]; then
      warn "This daemon is registered in /var/lib/aelion, but ${env_file} points to another data directory."
      warn "Remove the AELION_DATA_DIR line from ${env_file} instead of registering again."
    fi
    return 0
  fi

  # A new data directory would hide the servers and registration of a daemon
  # that was set up without this file.
  if [[ "${component}" == "daemon" ]] \
    && { [[ -f /etc/systemd/system/aelion-daemon.service ]] || [[ -f "$(daemon_credentials_path)" ]]; }; then
    log "Existing daemon found, keeping its data directory (no ${env_file} created)"
    return 0
  fi

  local tmp_env
  tmp_env="$(mktemp "${env_dir}/.${component}.env.XXXXXX")"
  STAGED_FILES+=("${tmp_env}")
  chmod 0600 "${tmp_env}"
  if [[ "${component}" == "panel" ]]; then
    local jwt_secret jwt_refresh_secret two_factor_key
    jwt_secret="$(random_hex)"
    jwt_refresh_secret="$(random_hex)"
    two_factor_key="$(random_hex)"
    cat > "${tmp_env}" <<'EOF'
# Aelion Cloud Panel environment configuration
# Before starting aelion-panel.service, replace both CHANGE_ME values and choose
# how the panel is reached.
AELION_ENV=production
PORT=80
# Use only letters and digits in these passwords, or percent-encode them.
DATABASE_URL=postgresql://aelion:CHANGE_ME@127.0.0.1:5432/aelion
REDIS_URL=redis://:CHANGE_ME@127.0.0.1:6379

# How the panel is reached. It does not start until one of these is set.
# Behind Caddy or Nginx with HTTPS:
# TRUST_PROXY=true
# With a Let's Encrypt certificate that the panel gets itself:
# AUTO_HTTPS=true
# AUTO_HTTPS_HOSTS=panel.example.com
# With its own certificate:
# TLS_CERT=/etc/aelion/tls/panel.crt
# TLS_KEY=/etc/aelion/tls/panel.key
# Without HTTPS, only in a private network or VPN:
# DAEMON_RPC_ALLOW_CLEARTEXT=true

# Address of the panel, used for links.
# AELION_PUBLIC_URL=https://panel.example.com

# Generated for this installation. Keep a copy: without
# TWO_FACTOR_ENCRYPTION_KEY, two-factor logins stop working.
EOF
    {
      printf 'JWT_SECRET=%s\n' "${jwt_secret}"
      printf 'JWT_REFRESH_SECRET=%s\n' "${jwt_refresh_secret}"
      printf 'TWO_FACTOR_ENCRYPTION_KEY=%s\n' "${two_factor_key}"
    } >> "${tmp_env}"
  else
    cat > "${tmp_env}" <<'EOF'
# Aelion Cloud Daemon environment configuration
AELION_DATA_DIR=/var/lib/aelion/daemon
# LOG_LEVEL=info
EOF
  fi
  chmod 0600 "${tmp_env}"
  mv -f "${tmp_env}" "${env_file}"
  log "Created template ${env_file} (mode 0600)"
}

env_has_required_config() {
  local component="$1"
  if [[ "${component}" == "panel" ]]; then
    [[ -f /etc/aelion/panel.env ]] || return 1
    local key val
    for key in DATABASE_URL REDIS_URL JWT_SECRET JWT_REFRESH_SECRET TWO_FACTOR_ENCRYPTION_KEY; do
      val="$(read_panel_env_var "${key}")"
      if [[ -z "${val}" || "${val}" == *"CHANGE_ME"* ]]; then
        return 1
      fi
    done
    [[ -n "$(read_panel_env_var TLS_CERT)" || -n "$(read_panel_env_var HTTPS_CERT)" ]] \
      || panel_env_is_true AUTO_HTTPS || panel_env_is_true TRUST_PROXY || panel_env_is_true DAEMON_RPC_ALLOW_CLEARTEXT
    return
  fi
  [[ -f "$(daemon_credentials_path)" ]]
}

install_systemd_service() {
  local component="$1"
  local bin="aelion-${component}"
  local unit="aelion-${component}"
  local env_file="/etc/aelion/${component}.env"

  if [[ "${DRY_RUN}" -eq 1 ]]; then
    log "[dry-run] Would ensure ${env_file} (0600, preserving existing), run ${INSTALL_DIR}/${bin} install, and run systemctl daemon-reload"
    if [[ "${START_SERVICE}" -eq 1 ]]; then
      log "[dry-run] Would run systemctl enable --now ${unit} if required config is present"
    fi
    return 0
  fi

  [[ "$(id -u)" -eq 0 ]] || die "--install-service requires root privileges (re-run with sudo)"
  require_cmd systemctl

  ensure_env_template "${component}"
  if [[ -f "/etc/systemd/system/${unit}.service" ]]; then
    log "Keeping existing /etc/systemd/system/${unit}.service"
    local unit_bin
    unit_bin="$(sed -nE 's/^ExecStart=("([^"]+)"|([^ ]+)).*/\2\3/p' "/etc/systemd/system/${unit}.service" | head -n 1)"
    unit_bin="${unit_bin//\\x20/ }"
    if [[ -n "${unit_bin}" && "$(readlink -f "${unit_bin}")" != "$(readlink -f "${INSTALL_DIR}/${bin}")" ]]; then
      warn "${unit}.service does not run ${INSTALL_DIR}/${bin}, so it keeps using the old binary"
    fi
  else
    log "Registering systemd unit via ${INSTALL_DIR}/${bin} install..."
    "${INSTALL_DIR}/${bin}" install
  fi
  systemctl daemon-reload
  log "Registered ${unit}.service and reloaded systemd"

  if [[ "${START_SERVICE}" -eq 1 ]]; then
    if env_has_required_config "${component}"; then
      log "Enabling and starting ${unit}.service..."
      systemctl enable --now "${unit}"
      log "Service ${unit}.service is enabled and started"
    else
      warn "Skipping auto-start for ${unit}.service: required configuration is incomplete"
      if [[ "${component}" == "panel" ]]; then
        log "Next steps to start ${unit}:"
        printf '  1. sudo $EDITOR %s   # replace CHANGE_ME values, choose how the panel is reached\n' "${env_file}"
        printf '  2. sudo systemctl enable --now %s\n' "${unit}"
      else
        log "Next steps to start ${unit}:"
        printf '  1. sudo %s/daemonctl register --token <NODE_TOKEN> --panel-url <PANEL_URL>\n' "${INSTALL_DIR}"
        printf '  2. sudo systemctl enable --now %s\n' "${unit}"
      fi
    fi
  else
    log "Service ${unit}.service installed (not started; pass --start to auto-start when configured):"
    if [[ "${component}" == "panel" ]]; then
      printf '  1. sudo $EDITOR %s\n' "${env_file}"
      printf '  2. sudo systemctl enable --now %s\n' "${unit}"
    else
      printf '  1. sudo %s/daemonctl register --token <NODE_TOKEN> --panel-url <PANEL_URL>\n' "${INSTALL_DIR}"
      printf '  2. sudo systemctl enable --now %s\n' "${unit}"
    fi
  fi
}

poll_panel_health() {
  local url="$1"
  validate_health_url "${url}"
  local deadline=$((SECONDS + HEALTH_TIMEOUT))
  local curl_args=(--proto '=http,https' --proto-redir '=http,https' -fsS --max-time 3)
  if [[ -n "${HEALTH_RESOLVE}" ]]; then
    curl_args+=(--resolve "${HEALTH_RESOLVE}")
  fi
  if [[ -n "${HEALTH_CA_CERT}" ]]; then
    curl_args+=(--cacert "${HEALTH_CA_CERT}")
  fi
  if [[ "${HEALTH_INSECURE}" -eq 1 ]]; then
    curl_args+=(--insecure --noproxy '*')
  fi
  while (( SECONDS <= deadline )); do
    if curl "${curl_args[@]}" -- "${url}" >/dev/null 2>&1; then
      return 0
    fi
    sleep 1
  done
  return 1
}

poll_daemon_health() {
  local ctl_bin="$1"
  local deadline=$((SECONDS + HEALTH_TIMEOUT))
  while (( SECONDS <= deadline )); do
    if systemctl is-active --quiet aelion-daemon; then
      if [[ -f "$(daemon_credentials_path)" ]] && [[ -x "${ctl_bin}" ]]; then
        if "${ctl_bin}" health >/dev/null 2>&1; then
          return 0
        fi
      else
        return 0
      fi
    fi
    sleep 1
  done
  return 1
}

install_panel() {
  local tag="$1"
  local json_file="$2"
  local sums_file="$3"

  local target="${INSTALL_DIR}/aelion-panel"
  check_not_downgrade "${target}" "${tag}"
  local archive_name="aelion-panel-${tag}-linux-${ARCH}.tar.gz"
  local archive_url
  archive_url="$(asset_download_url "${json_file}" "${tag}" "${archive_name}")"
  [[ -n "${archive_url}" ]] || die "Release asset '${archive_name}' not found in ${tag}"

  local archive_path="${WORK_DIR}/${archive_name}"
  log "Downloading ${archive_name}..."
  curl_https -H 'User-Agent: aelion-install-script' -o "${archive_path}" -- "${archive_url}"
  verify_sha256 "${sums_file}" "${archive_path}" "${archive_name}"

  local extract_dir="${WORK_DIR}/extract-panel"
  safe_extract_tar "${archive_path}" "${extract_dir}"
  [[ -f "${extract_dir}/aelion-panel" && ! -L "${extract_dir}/aelion-panel" ]] \
    || die "Expected binary 'aelion-panel' not found inside ${archive_name}"

  if [[ "${DRY_RUN}" -eq 1 ]]; then
    log "[dry-run] Would install ${INSTALL_DIR}/aelion-panel from ${archive_name}"
    return 0
  fi

  install_binary_atomic "${extract_dir}/aelion-panel" "${target}"

  if [[ "${UPGRADE}" -eq 1 && "${NO_RESTART}" -eq 0 ]]; then
    if systemd_unit_exists "aelion-panel"; then
      log "Restarting aelion-panel service..."
      if ! systemctl restart aelion-panel; then
        warn "systemctl restart aelion-panel failed; rolling back"
        rollback_binary "${target}"
        systemctl restart aelion-panel || true
        die "Upgrade aborted and rolled back to ${target}.bak"
      fi
      log "Waiting up to ${HEALTH_TIMEOUT}s for panel health at ${HEALTH_URL}..."
      if ! poll_panel_health "${HEALTH_URL}"; then
        warn "Panel health check at ${HEALTH_URL} failed; rolling back"
        rollback_binary "${target}"
        systemctl restart aelion-panel || true
        die "Post-upgrade health check failed; rolled back to ${target}.bak"
      fi
      log "Panel health check passed (${HEALTH_URL})"
    else
      log "systemd unit aelion-panel.service not installed; restart manually if running"
    fi
  fi
}

install_daemon() {
  local tag="$1"
  local json_file="$2"
  local sums_file="$3"

  local daemon_target="${INSTALL_DIR}/aelion-daemon"
  local ctl_target="${INSTALL_DIR}/daemonctl"
  check_not_downgrade "${daemon_target}" "${tag}"
  local archive_name="aelion-daemon-${tag}-linux-${ARCH}.tar.gz"
  local archive_url
  archive_url="$(asset_download_url "${json_file}" "${tag}" "${archive_name}")"
  [[ -n "${archive_url}" ]] || die "Release asset '${archive_name}' not found in ${tag}"

  local archive_path="${WORK_DIR}/${archive_name}"
  log "Downloading ${archive_name}..."
  curl_https -H 'User-Agent: aelion-install-script' -o "${archive_path}" -- "${archive_url}"
  verify_sha256 "${sums_file}" "${archive_path}" "${archive_name}"

  local extract_dir="${WORK_DIR}/extract-daemon"
  safe_extract_tar "${archive_path}" "${extract_dir}"
  [[ -f "${extract_dir}/aelion-daemon" && ! -L "${extract_dir}/aelion-daemon" ]] \
    || die "Expected binary 'aelion-daemon' not found inside ${archive_name}"
  [[ -f "${extract_dir}/daemonctl" && ! -L "${extract_dir}/daemonctl" ]] \
    || die "Expected binary 'daemonctl' not found inside ${archive_name}"

  if [[ "${DRY_RUN}" -eq 1 ]]; then
    log "[dry-run] Would install ${INSTALL_DIR}/aelion-daemon and ${INSTALL_DIR}/daemonctl from ${archive_name}"
    return 0
  fi

  install_binary_atomic "${extract_dir}/aelion-daemon" "${daemon_target}"
  install_binary_atomic "${extract_dir}/daemonctl" "${ctl_target}"

  if [[ "${UPGRADE}" -eq 1 && "${NO_RESTART}" -eq 0 ]]; then
    if systemd_unit_exists "aelion-daemon"; then
      log "Restarting aelion-daemon service..."
      if ! systemctl restart aelion-daemon; then
        warn "systemctl restart aelion-daemon failed; rolling back both binaries"
        rollback_binary "${daemon_target}"
        rollback_binary "${ctl_target}"
        systemctl restart aelion-daemon || true
        die "Daemon upgrade aborted and rolled back"
      fi
      log "Waiting up to ${HEALTH_TIMEOUT}s for aelion-daemon health..."
      if ! poll_daemon_health "${ctl_target}"; then
        warn "Daemon health check failed; rolling back both binaries"
        rollback_binary "${daemon_target}"
        rollback_binary "${ctl_target}"
        systemctl restart aelion-daemon || true
        die "Post-upgrade daemon health check failed; rolled back both binaries"
      fi
      log "Daemon health check passed"
    else
      log "systemd unit aelion-daemon.service not installed; restart manually if running"
    fi
  fi
}

print_next_steps() {
  printf '\n'
  log "Next steps:"
  if [[ ":${PATH}:" != *":${INSTALL_DIR}:"* ]]; then
    printf '  • Add binaries to PATH:\n'
    printf '      export PATH="%s:$PATH"\n' "${INSTALL_DIR}"
  fi
  if [[ "${COMPONENT}" == "panel" || "${COMPONENT}" == "all" ]]; then
    printf '  • Register & configure the panel systemd service:\n'
    printf '      sudo %s/aelion-panel install\n' "${INSTALL_DIR}"
    printf '      sudo $EDITOR /etc/aelion/panel.env   # set DATABASE_URL, REDIS_URL, PORT, AELION_PUBLIC_URL / TLS\n'
    printf '      sudo systemctl enable --now aelion-panel\n'
    printf '  • Retrieve the one-time initial setup token from the panel logs:\n'
    printf '      sudo journalctl -u aelion-panel -n 50 --no-pager\n'
  fi
  if [[ "${COMPONENT}" == "daemon" || "${COMPONENT}" == "all" ]]; then
    printf '  • Register & start the daemon:\n'
    printf '      sudo %s/daemonctl register --token <NODE_TOKEN> --panel-url <PANEL_URL>\n' "${INSTALL_DIR}"
    printf '      sudo %s/aelion-daemon install\n' "${INSTALL_DIR}"
    printf '      sudo systemctl enable --now aelion-daemon\n'
    printf '      sudo %s/daemonctl status && sudo %s/daemonctl health\n' "${INSTALL_DIR}" "${INSTALL_DIR}"
  fi
  printf '\n'
}

# --- Terminal questions -----------------------------------------------------

BOLD="" DIM="" ACCENT="" RESET=""

open_terminal() {
  # With "curl | bash" stdin is the script itself, so read from the terminal.
  { exec 3<>/dev/tty; } 2>/dev/null \
    || die "This needs a terminal to ask questions. Pass the settings as options instead (see --help)"
  BOLD=$'\e[1m' DIM=$'\e[2m' ACCENT=$'\e[36m' RESET=$'\e[0m'
}

# choose <variable> <question> <value|label>...
choose() {
  local __var="$1" question="$2" selected=0 key rest i
  shift 2
  local options=("$@")
  printf '\n%s%s%s\n%sArrow keys or number, then Enter%s\n' "${BOLD}" "${question}" "${RESET}" "${DIM}" "${RESET}" >&3
  while true; do
    for i in "${!options[@]}"; do
      if [[ "${i}" -eq "${selected}" ]]; then
        printf '\e[2K%s> %d. %s%s\n' "${ACCENT}" "$((i + 1))" "${options[i]#*|}" "${RESET}" >&3
      else
        printf '\e[2K  %d. %s\n' "$((i + 1))" "${options[i]#*|}" >&3
      fi
    done
    IFS= read -rsn1 key <&3 || die "Cancelled"
    case "${key}" in
      "") break ;;
      $'\e')
        rest=""
        IFS= read -rsn2 -t 1 rest <&3 || true
        case "${rest}" in
          "[A"|"OA") selected=$(((selected + ${#options[@]} - 1) % ${#options[@]})) ;;
          "[B"|"OB") selected=$(((selected + 1) % ${#options[@]})) ;;
        esac
        ;;
      [1-9])
        if ((key <= ${#options[@]})); then selected=$((key - 1)); fi
        ;;
    esac
    printf '\e[%dA' "${#options[@]}" >&3
  done
  printf -v "${__var}" '%s' "${options[selected]%%|*}"
}

# ask <variable> <question> <default> [validator]
ask() {
  local __var="$1" question="$2" default="$3" check="${4:-}" answer problem
  while true; do
    printf '\n%s%s%s%s\n> ' "${BOLD}" "${question}" "${RESET}" "${default:+ ${DIM}[${default}]${RESET}}" >&3
    IFS= read -r answer <&3 || die "Cancelled"
    answer="${answer#"${answer%%[![:space:]]*}"}"
    answer="${answer%"${answer##*[![:space:]]}"}"
    answer="${answer:-${default}}"
    if [[ -z "${check}" ]] || problem="$("${check}" "${answer}")"; then
      printf -v "${__var}" '%s' "${answer}"
      return
    fi
    printf '%s\n' "${problem}" >&3
  done
}

# Validators print what is wrong. They also keep shell and env file syntax out
# of the values that end up in /etc/aelion/panel.env.
check_port() {
  if [[ "$1" =~ ^[1-9][0-9]{0,4}$ ]] && (($1 <= 65535)); then return 0; fi
  echo "That is not a port. Enter a number from 1 to 65535."
  return 1
}

check_host() {
  if is_ipv4 "$1" || is_ipv6 "$1"; then return 0; fi
  if [[ "$1" =~ ^([A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?\.)+[A-Za-z][A-Za-z0-9-]*$ ]]; then return 0; fi
  echo "Enter only the domain or IP address, for example panel.example.com, without http:// or a path."
  return 1
}

# A host that can get a certificate from Let's Encrypt.
check_public_host() {
  check_host "$1" || return 1
  if { is_ipv4 "$1" && is_private_ipv4 "$1"; } || { is_ipv6 "$1" && [[ ! "$1" =~ ^[23][0-9a-fA-F]{3}: ]]; }; then
    echo "$1 is a private address. Certificates are only issued for public ones."
    return 1
  fi
  if [[ "${1,,}" =~ \.(local|localhost|internal|lan|home|test|invalid|example|home\.arpa)$ ]]; then
    echo "$1 only works inside a private network. Certificates are only issued for public domains."
    return 1
  fi
}

is_ipv6() {
  local rest="$1" group groups=0
  [[ "${rest}" =~ ^[0-9a-fA-F:]+$ && "${rest}" == *:*:* && "${rest}" != *:::* && "${rest}" != *::*::* ]] || return 1
  [[ ! "${rest}" =~ ^:[^:] && ! "${rest}" =~ [^:]:$ ]] || return 1
  for group in ${rest//:/ }; do
    [[ "${#group}" -le 4 ]] || return 1
    groups=$((groups + 1))
  done
  if [[ "${rest}" == *::* ]]; then [[ "${groups}" -le 7 ]]; else [[ "${groups}" -eq 8 ]]; fi
}

check_proxy_addresses() {
  local entry address prefix part
  local -a entries parts
  IFS=, read -ra entries <<<"$1"
  for entry in "${entries[@]}"; do
    address="${entry%%/*}"
    prefix="${entry#"${address}"}"
    if is_ipv4 "${address}" && [[ "${prefix}" =~ ^(/([1-9]|[12][0-9]|3[0-2]))?$ ]]; then
      IFS=. read -ra parts <<<"${address}"
      for part in "${parts[@]}"; do
        if [[ ! "${part}" =~ ^(0|[1-9][0-9]*)$ ]] || ((part > 255)); then address=""; fi
      done
      if [[ -n "${address}" ]]; then continue; fi
    elif is_ipv6 "${address}" && [[ "${prefix}" =~ ^(/([1-9]|[1-9][0-9]|1[01][0-9]|12[0-8]))?$ ]]; then
      continue
    fi
    echo "Enter the IP address of the proxy, for example 192.168.1.10. Separate several with a comma, without spaces."
    return 1
  done
}

check_email() {
  if [[ -z "$1" || "$1" =~ ^[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+$ ]]; then return 0; fi
  echo "That is not an email address."
  return 1
}

url_is_plain() {
  local allowed='^[][A-Za-z0-9._~:/?@%=&+,!*;-]+$'
  [[ "$1" =~ ${allowed} ]]
}

check_database_url() {
  if [[ "$1" == "local" ]]; then return 0; fi
  if [[ "$1" =~ ^postgres(ql)?://. ]] && url_is_plain "$1"; then return 0; fi
  echo "Expected postgresql://user:password@host:5432/database (percent-encode special characters in the password)."
  return 1
}

check_redis_url() {
  if [[ "$1" == "local" ]]; then return 0; fi
  if [[ "$1" =~ ^rediss?://. ]] && url_is_plain "$1"; then return 0; fi
  echo "Expected redis://:password@host:6379/0 (percent-encode special characters in the password)."
  return 1
}

check_file() {
  if [[ "$1" =~ ^/[A-Za-z0-9._/@+-]+$ && -f "$1" && -r "$1" ]]; then return 0; fi
  echo "Cannot read that file. Enter its full path, without spaces."
  return 1
}

check_panel_url() {
  if [[ "$1" =~ ^https?://[^/]+/?$ ]] && url_is_plain "$1"; then return 0; fi
  echo "Expected the address of the panel, for example https://panel.example.com"
  return 1
}

check_token() {
  if [[ "$1" =~ ^[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+$ ]]; then return 0; fi
  echo "That is not a complete token. Copy it again in the panel under Nodes."
  return 1
}

run_guide() {
  open_terminal
  printf '\n%sAelion Cloud setup%s\nNothing changes on this machine until you confirm at the end.\n' "${BOLD}" "${RESET}" >&3
  if [[ "${MODE}" == "panel" ]]; then
    choose MODE "What do you want to install?" \
      "panel|Panel: the web interface that manages everything" \
      "node|Node: a machine that runs Minecraft servers for an existing panel"
  fi
  COMPONENT="${MODE/node/daemon}"
  if [[ "${MODE}" == "node" ]]; then
    ask_node_settings
    confirm_guide "Node for the panel at ${NODE_PANEL_URL}"
    return
  fi
  if panel_is_configured; then
    printf '\nThis machine already has a panel. Its settings in /etc/aelion/panel.env stay as they are.\n' >&3
    confirm_guide "Update the panel"
    return
  fi

  local address database redis reach_text="" suggestion="" saved_proxies=""
  address="$(primary_address)"
  choose REACH "How will you open the panel?" \
    "private|Home or private network, or VPN (http://${address:-this machine})" \
    "public|From the internet, with a domain or public IP (HTTPS is set up for you)" \
    "proxy|Through my own reverse proxy that handles HTTPS" \
    "cert|From the internet, with my own certificate files"
  case "${REACH}" in
    private)
      ask PANEL_PORT "Port of the panel" "$(free_port 80 8080 8088)" check_port
      reach_text="port ${PANEL_PORT}, private network"
      ;;
    public)
      if [[ -n "${address}" ]] && ! is_private_ipv4 "${address}"; then
        suggestion="${address}"
      else
        suggestion="$(cloud_public_address)"
      fi
      ask PANEL_HOST "Domain or public IP address of the panel" "${suggestion}" check_public_host
      ask ACME_EMAIL "Email address for Let's Encrypt (optional)" "" check_email
      reach_text="https://${PANEL_HOST} (certificate from Let's Encrypt)"
      ;;
    proxy)
      ask PANEL_PORT "Port the panel listens on for your proxy" "$(free_port 8080 8088)" check_port
      printf '\n%sSign-in only works if the panel trusts your proxy. Keep 127.0.0.1 if it runs on\nthis machine. For a proxy in Docker here, enter its network, such as 172.18.0.0/16%s\n' "${DIM}" "${RESET}" >&3
      saved_proxies="$(read_panel_env_var TRUSTED_PROXIES)"
      if [[ "${saved_proxies}" == "127.0.0.1,::1" ]]; then saved_proxies="127.0.0.1"; fi
      ask PROXY_ADDRESSES "IP address of your reverse proxy" "${saved_proxies:-127.0.0.1}" check_proxy_addresses
      reach_text="port ${PANEL_PORT}, behind your reverse proxy at ${PROXY_ADDRESSES}"
      # A proxy that connects to "localhost" may use IPv6.
      if [[ "${PROXY_ADDRESSES}" == "127.0.0.1" ]]; then PROXY_ADDRESSES="127.0.0.1,::1"; fi
      ;;
    cert)
      ask PANEL_HOST "Domain of the panel" "" check_host
      ask TLS_CERT_ARG "Certificate file (full chain)" "" check_file
      ask TLS_KEY_ARG "Private key file" "" check_file
      reach_text="https://${PANEL_HOST} (your certificate)"
      ;;
  esac
  choose database "PostgreSQL database" "local|Install it on this machine" "url|Use an existing server (version ${MIN_POSTGRES} or newer)"
  if [[ "${database}" == "url" ]]; then ask DATABASE_URL_ARG "Database URL" "" check_database_url; fi
  choose redis "Redis" "local|Install it on this machine" "url|Use an existing server"
  if [[ "${redis}" == "url" ]]; then ask REDIS_URL_ARG "Redis URL" "" check_redis_url; fi
  confirm_guide "Panel        ${reach_text}" \
    "PostgreSQL   $([[ "${database}" == "url" ]] && echo "your server" || echo "on this machine")" \
    "Redis        $([[ "${redis}" == "url" ]] && echo "your server" || echo "on this machine")"
}

confirm_guide() {
  local answer line
  printf '\n%sSummary%s\n' "${BOLD}" "${RESET}" >&3
  for line in "$@"; do printf '  %s\n' "${line}" >&3; done
  choose answer "Start the installation?" "yes|Yes, install" "no|No, change nothing"
  if [[ "${answer}" != "yes" ]]; then
    log "Cancelled, nothing was changed"
    exit 0
  fi
  printf '\n' >&3
}

ask_node_settings() {
  if [[ -z "${NODE_PANEL_URL}" ]]; then
    ask NODE_PANEL_URL "Address of the panel, as you open it in the browser" "" check_panel_url
  fi
  if [[ -z "${NODE_TOKEN}" ]]; then
    ask NODE_TOKEN "Token from the panel (Nodes, Add Node)" "" check_token
  fi
}

# --- Machine checks ---------------------------------------------------------

is_ipv4() {
  [[ "$1" =~ ^([0-9]{1,3}\.){3}[0-9]{1,3}$ ]]
}

is_private_ipv4() {
  [[ "$1" =~ ^(10\.|127\.|169\.254\.|192\.168\.|172\.(1[6-9]|2[0-9]|3[01])\.|100\.(6[4-9]|[7-9][0-9]|1[01][0-9]|12[0-7])\.) ]]
}

primary_address() {
  local addr=""
  if command -v ip >/dev/null 2>&1; then
    # Only looks up the route, sends nothing.
    addr="$(ip -4 route get 1.1.1.1 2>/dev/null | sed -n 's/.* src \([0-9.]*\).*/\1/p' | head -n 1 || true)"
  fi
  if [[ -z "${addr}" ]]; then
    addr="$(hostname -I 2>/dev/null | tr ' ' '\n' | grep -E '^[0-9.]+$' | head -n 1 || true)"
  fi
  printf '%s' "${addr}"
}

# AWS and Google Cloud only show the machine its private address. Their own
# metadata service knows the public one. Other machines are never asked.
cloud_public_address() {
  local vendor="" token addr=""
  vendor="$(cat /sys/class/dmi/id/sys_vendor /sys/class/dmi/id/bios_version 2>/dev/null || true)"
  case "${vendor}" in
    *"Amazon EC2"*|*amazon*)
      token="$(curl -fsS --noproxy '*' --max-time 2 -X PUT -H 'X-aws-ec2-metadata-token-ttl-seconds: 60' \
        http://169.254.169.254/latest/api/token 2>/dev/null || true)"
      addr="$(curl -fsS --noproxy '*' --max-time 2 -H "X-aws-ec2-metadata-token: ${token}" \
        http://169.254.169.254/latest/meta-data/public-ipv4 2>/dev/null || true)"
      ;;
    Google*)
      addr="$(curl -fsS --noproxy '*' --max-time 2 -H 'Metadata-Flavor: Google' \
        http://169.254.169.254/computeMetadata/v1/instance/network-interfaces/0/access-configs/0/external-ip 2>/dev/null || true)"
      ;;
  esac
  if is_ipv4 "${addr}" && ! is_private_ipv4 "${addr}"; then printf '%s' "${addr}"; fi
}

port_in_use() {
  # State 0A is LISTEN. /proc works on every distribution without extra tools.
  local hex
  printf -v hex ':%04X' "$1"
  # tcp6 is missing when IPv6 is off.
  { cat /proc/net/tcp /proc/net/tcp6 2>/dev/null || true; } \
    | awk -v p="${hex}" 'substr($2, length($2) - 4) == p && $4 == "0A" { found = 1 } END { exit !found }'
}

free_port() {
  local port
  for port in "$@"; do
    if ! port_in_use "${port}"; then
      printf '%s' "${port}"
      return
    fi
  done
  printf '%s' "$1"
}

panel_is_running() {
  [[ -f /etc/systemd/system/aelion-panel.service ]] && systemctl is-active --quiet aelion-panel
}

# A running panel is never set up again, wherever its settings come from.
panel_is_configured() {
  panel_is_running || env_has_required_config panel
}

PKG=""
detect_package_manager() {
  if command -v apt-get >/dev/null 2>&1; then
    PKG="apt"
  elif command -v dnf >/dev/null 2>&1; then
    PKG="dnf"
  fi
}

# Runs a command without output and shows the end of it only on failure.
quiet_run() {
  local out="${WORK_DIR}/command.log"
  if ! "$@" >"${out}" 2>&1 </dev/null; then
    tail -n 25 "${out}" >&2
    return 1
  fi
}

APT_UPDATED=0
apt_update() {
  if [[ "${APT_UPDATED}" -eq 0 ]]; then
    log "Updating the package list..."
    quiet_run apt-get -o DPkg::Lock::Timeout=300 update || warn "The package list could not be updated completely"
    APT_UPDATED=1
  fi
}

install_packages() {
  case "${PKG}" in
    apt)
      apt_update
      quiet_run env DEBIAN_FRONTEND=noninteractive NEEDRESTART_MODE=l \
        apt-get -o DPkg::Lock::Timeout=300 -y install "$@"
      ;;
    dnf) quiet_run dnf -y install "$@" ;;
    *) return 1 ;;
  esac
}

# Checks that something listens at the host and port of a database URL.
check_server_reachable() {
  local label="$1" default_port="$3" address="${2#*://}" host port
  address="${address%%[/?]*}"
  address="${address##*@}"
  host="${address%:*}"
  port="${address##*:}"
  if [[ "${address}" != *:* || "${address: -1}" == "]" ]]; then
    host="${address}"
    port="${default_port}"
  fi
  host="${host#[}"
  host="${host%]}"
  [[ -n "${host}" ]] || die "The ${label} URL has no host name"
  if ! timeout 10 bash -c 'exec 3<>"/dev/tcp/$1/$2"' _ "${host}" "${port}" 2>/dev/null; then
    die "Nothing answers at ${host} port ${port} (${label}). Check the address, the firewall, and that ${label} listens on the network"
  fi
}

# Prints the major version the system would install, or nothing.
package_major() {
  case "${PKG}" in
    apt) LC_ALL=C apt-cache policy "$1" 2>/dev/null | sed -n 's/^ *Candidate: \([0-9]*:\)\{0,1\}\([0-9][0-9]*\).*/\2/p' ;;
    dnf) dnf -q repoquery --latest-limit=1 --qf '%{version}\n' "$1" 2>/dev/null </dev/null | sed -n 's/^\([0-9][0-9]*\).*/\1/p' | tail -n 1 ;;
  esac || true
}

check_option() {
  local problem
  [[ -n "$3" ]] || return 0
  problem="$("$2" "$3")" || die "$1: ${problem}"
}

prepare_setup() {
  if [[ "${DRY_RUN}" -eq 0 ]]; then
    [[ "$(id -u)" -eq 0 ]] || die "Run this as root, for example: curl -fsSL <url> | sudo bash"
    [[ -d /run/systemd/system ]] \
      || die "This system does not run systemd (a container, Alpine, or WSL without systemd). Use Docker instead: https://github.com/${REPO}/tree/devel/examples/docker"
  fi

  if [[ "${MODE}" == "node" ]]; then
    if [[ -z "${NODE_PANEL_URL}" || -z "${NODE_TOKEN}" ]]; then
      open_terminal
      ask_node_settings
    fi
    check_option "--panel-url" check_panel_url "${NODE_PANEL_URL}"
    check_option "--token" check_token "${NODE_TOKEN}"
    NODE_PANEL_URL="${NODE_PANEL_URL%/}"
  else
    check_option "--port" check_port "${PANEL_PORT}"
    check_option "--https-port" check_port "${PANEL_HTTPS_PORT}"
    check_option "--host" check_public_host "${PANEL_HOST}"
    check_option "--email" check_email "${ACME_EMAIL}"
    check_option "--database-url" check_database_url "${DATABASE_URL_ARG}"
    check_option "--redis-url" check_redis_url "${REDIS_URL_ARG}"
  fi

  detect_package_manager
  [[ "${DRY_RUN}" -eq 0 ]] || return 0
  WORK_DIR="$(mktemp -d -t aelion-install-XXXXXX)"
  local missing=()
  command -v curl >/dev/null 2>&1 || missing+=(curl)
  command -v tar >/dev/null 2>&1 || missing+=(tar)
  command -v openssl >/dev/null 2>&1 || missing+=(openssl)
  command -v jq >/dev/null 2>&1 || command -v python3 >/dev/null 2>&1 || missing+=(jq)
  if [[ "${#missing[@]}" -gt 0 ]]; then
    log "Installing ${missing[*]}..."
    install_packages "${missing[@]}" || die "Could not install ${missing[*]}. Install them and run this again"
  fi
}

# --- Panel setup ------------------------------------------------------------

MIN_POSTGRES=15
REDIS_MARKER="/etc/aelion/.redis-install-unfinished"
SETUP_TOKEN_FILE="/var/lib/aelion/panel/setup.token"
PANEL_DATABASE_URL=""
PANEL_REDIS_URL=""
PANEL_ADDRESS=""
PANEL_URL=""
AUTO_HTTPS_HOSTS=""
# From an earlier run, see load_earlier_settings.
KEEP_DATABASE_URL=""
KEEP_REDIS_URL=""

# Nothing that already protects data may change when a failed installation is
# repeated with other options.
load_earlier_settings() {
  KEEP_DATABASE_URL="$(read_panel_env_line DATABASE_URL)"
  KEEP_REDIS_URL="$(read_panel_env_line REDIS_URL)"
  if [[ "${KEEP_DATABASE_URL}" == *CHANGE_ME* ]]; then KEEP_DATABASE_URL=""; fi
  if [[ "${KEEP_REDIS_URL}" == *CHANGE_ME* ]]; then KEEP_REDIS_URL=""; fi
  # "local" replaces an external server by one on this machine.
  if [[ "${DATABASE_URL_ARG}" == "local" ]]; then
    DATABASE_URL_ARG=""
    if [[ "${KEEP_DATABASE_URL}" != postgresql://aelion:*@127.0.0.1:*/aelion ]]; then KEEP_DATABASE_URL=""; fi
  fi
  if [[ "${REDIS_URL_ARG}" == "local" ]]; then
    REDIS_URL_ARG=""
    KEEP_REDIS_URL=""
  fi
}

# How the panel in /etc/aelion/panel.env is reached. Options win.
load_panel_access() {
  if [[ -z "${REACH}" && -z "${PANEL_HOST}" ]]; then
    local url
    url="$(panel_public_url)"
    if [[ -n "$(read_panel_env_var TLS_CERT)$(read_panel_env_var HTTPS_CERT)" ]]; then
      REACH="cert"
      TLS_CERT_ARG="$(read_panel_env_var TLS_CERT)"
      TLS_CERT_ARG="${TLS_CERT_ARG:-$(read_panel_env_var HTTPS_CERT)}"
      TLS_KEY_ARG="$(read_panel_env_var TLS_KEY)"
      TLS_KEY_ARG="${TLS_KEY_ARG:-$(read_panel_env_var HTTPS_KEY)}"
    elif panel_env_is_true TRUST_PROXY; then
      REACH="proxy"
    elif panel_env_is_true AUTO_HTTPS && [[ -n "$(read_panel_env_var AUTO_HTTPS_HOSTS)" ]]; then
      REACH="public"
      AUTO_HTTPS_HOSTS="$(read_panel_env_var AUTO_HTTPS_HOSTS)"
      PANEL_HOST="${AUTO_HTTPS_HOSTS%%,*}"
    elif panel_env_is_true AUTO_HTTPS || panel_env_is_true DAEMON_RPC_ALLOW_CLEARTEXT; then
      REACH="private"
    fi
    if [[ "${REACH}" == "cert" && "${url}" == https://* ]]; then
      PANEL_HOST="${url#https://}"
      PANEL_HOST="${PANEL_HOST%%/*}"
      if [[ "${PANEL_HOST}" =~ ^(.*):[0-9]+$ ]]; then PANEL_HOST="${BASH_REMATCH[1]}"; fi
      PANEL_HOST="${PANEL_HOST#[}"
      PANEL_HOST="${PANEL_HOST%]}"
    fi
  fi
  PANEL_PORT="${PANEL_PORT:-$(read_panel_env_var PORT)}"
  PANEL_HTTPS_PORT="${PANEL_HTTPS_PORT:-$(read_panel_env_var HTTPS_PORT)}"
  ACME_EMAIL="${ACME_EMAIL:-$(read_panel_env_var ACME_EMAIL)}"
}

keep_or_create_secret() {
  local value
  value="$(read_panel_env_var "$1")"
  if [[ "${#value}" -lt 32 || "${value}" == *CHANGE_ME* ]]; then value="$(random_hex)"; fi
  printf '%s=%s\n' "$1" "${value}"
}

has_panel_options() {
  [[ -n "${REACH}${PANEL_HOST}${PANEL_PORT}${PANEL_HTTPS_PORT}${ACME_EMAIL}${DATABASE_URL_ARG}${REDIS_URL_ARG}" ]]
}

as_postgres() {
  (cd / && runuser -u postgres -- "$@")
}

install_postgres() {
  local major
  log "Installing PostgreSQL..."
  case "${PKG}" in
    apt)
      apt_update
      major="$(package_major postgresql)"
      if [[ "${major:-0}" -ge "${MIN_POSTGRES}" ]]; then
        install_packages postgresql || die "Could not install PostgreSQL"
        return
      fi
      log "This system only offers PostgreSQL ${major:-0}, adding the official PostgreSQL repository"
      install_packages postgresql-common ca-certificates || die "Could not install postgresql-common"
      quiet_run /usr/share/postgresql-common/pgdg/apt.postgresql.org.sh -y \
        || die "Could not add the repository apt.postgresql.org. Pass --database-url to use your own PostgreSQL"
      install_packages postgresql-17 || die "Could not install PostgreSQL 17"
      ;;
    dnf)
      major="$(package_major postgresql-server)"
      if [[ "${major:-0}" -lt "${MIN_POSTGRES}" ]]; then
        quiet_run dnf -y module enable postgresql:16 \
          || die "This system offers no PostgreSQL ${MIN_POSTGRES} or newer. Pass --database-url to use your own"
      fi
      install_packages postgresql-server || die "Could not install PostgreSQL"
      ;;
    *)
      die "PostgreSQL can only be installed automatically on Debian, Ubuntu, Fedora, Rocky, AlmaLinux and RHEL. Pass --database-url and --redis-url to use your own"
      ;;
  esac
}

# postgresql-common alone brings the user and psql, but no server.
postgres_is_installed() {
  if postgres_answers; then return 0; fi
  id postgres >/dev/null 2>&1 && command -v psql >/dev/null 2>&1 \
    && compgen -G '/usr/lib/postgresql/*/bin/postgres' >/dev/null || [[ -x /usr/bin/postgres ]]
}

postgres_answers() {
  as_postgres psql -Atqc 'SELECT 1' >/dev/null 2>&1
}

wait_for() {
  local tries="$1"
  shift
  while ! "$@"; do
    tries=$((tries - 1))
    [[ "${tries}" -gt 0 ]] || return 1
    sleep 1
  done
}

setup_postgres() {
  if [[ -n "${DATABASE_URL_ARG}" ]]; then
    PANEL_DATABASE_URL="${DATABASE_URL_ARG}"
    return
  fi
  if [[ -n "${KEEP_DATABASE_URL}" ]]; then
    PANEL_DATABASE_URL="${KEEP_DATABASE_URL}"
    return
  fi
  if ! postgres_is_installed; then
    install_postgres
  fi
  if ! postgres_answers; then
    if [[ "${PKG}" == "dnf" && ! -s /var/lib/pgsql/data/PG_VERSION ]]; then
      command -v postgresql-setup >/dev/null 2>&1 || install_postgres
      quiet_run postgresql-setup --initdb || die "Could not create the PostgreSQL data directory"
    fi
    quiet_run systemctl enable --now postgresql || die "PostgreSQL does not start (see: journalctl -u postgresql)"
  fi
  wait_for 20 postgres_answers || die "PostgreSQL is installed but does not answer (see: journalctl -u postgresql)"

  local version port password role_comment db_owner tables=0 marker="Created by the Aelion Cloud installer"
  version="$(as_postgres psql -Atqc 'SHOW server_version_num')"
  if [[ "$((version / 10000))" -lt "${MIN_POSTGRES}" ]]; then
    die "This machine runs PostgreSQL $((version / 10000)), but the panel needs ${MIN_POSTGRES} or newer. Upgrade it, or pass --database-url to use another server"
  fi
  port="$(as_postgres psql -Atqc 'SHOW port')"
  password="$(random_hex)"
  role_comment="$(as_postgres psql -Atqc "SELECT 'role:' || coalesce(shobj_description(oid, 'pg_authid'), '') FROM pg_roles WHERE rolname = 'aelion'")"
  db_owner="$(as_postgres psql -Atqc "SELECT pg_get_userbyid(datdba) FROM pg_database WHERE datname = 'aelion'")"
  if [[ -n "${db_owner}" ]]; then
    tables="$(as_postgres psql -d aelion -Atqc "SELECT count(*) FROM pg_tables WHERE schemaname NOT IN ('pg_catalog', 'information_schema')")"
  fi
  if [[ "${tables}" -gt 0 ]]; then
    die "The database 'aelion' already holds data, but its password is not in /etc/aelion/panel.env. Restore that file (earlier versions are next to it as panel.env.before-install-*), or pass --database-url"
  fi
  # A run that stopped halfway leaves a marked user, which can be reused. Any
  # other user may belong to a program that needs its password.
  if [[ -n "${role_comment}" && "${role_comment}" != "role:${marker}" ]] || [[ -n "${db_owner}" && "${db_owner}" != "aelion" ]]; then
    die "PostgreSQL on this machine already has a user or database called 'aelion' that this installer did not create. Create an empty database for the panel and pass it with --database-url"
  fi
  # Passwords go through stdin so they never show up in the process list.
  if [[ -n "${role_comment}" ]]; then
    as_postgres psql -v ON_ERROR_STOP=1 -q <<<"ALTER ROLE aelion LOGIN PASSWORD '${password}'" || die "Could not update the database user"
  else
    as_postgres psql -v ON_ERROR_STOP=1 -q -1 <<<"CREATE ROLE aelion LOGIN PASSWORD '${password}'; COMMENT ON ROLE aelion IS '${marker}'" \
      || die "Could not create the database user"
  fi
  if [[ -z "${db_owner}" ]]; then
    as_postgres psql -v ON_ERROR_STOP=1 -q <<<"CREATE DATABASE aelion OWNER aelion ENCODING 'UTF8' TEMPLATE template0" || die "Could not create the database"
  fi
  PANEL_DATABASE_URL="postgresql://aelion:${password}@127.0.0.1:${port}/aelion"

  database_login_works() {
    PGPASSWORD="${password}" psql -h 127.0.0.1 -p "${port}" -U aelion -d aelion -Atqc 'SELECT 1' >/dev/null 2>&1
  }
  if ! database_login_works; then
    # Red Hat based systems refuse passwords on 127.0.0.1 by default.
    local hba rule='host aelion aelion 127.0.0.1/32 scram-sha-256'
    hba="$(as_postgres psql -Atqc 'SHOW hba_file')"
    if ! grep -qxF "${rule}" "${hba}"; then
      cp -p "${hba}" "${hba}.before-aelion"
      sed -i "1i ${rule}" "${hba}"
    fi
    as_postgres psql -Atqc 'SELECT pg_reload_conf()' >/dev/null
    wait_for 10 database_login_works || die "The panel's database user cannot sign in to PostgreSQL"
  fi
  log "Database ready"
}

# redis_ask <commands>: sends one command per line, prints the answers.
redis_ask() {
  { printf '%s\nQUIT\n' "$1" | sed 's/$/\r/' >&4; timeout 3 cat <&4; } 2>/dev/null 4<>/dev/tcp/127.0.0.1/6379 | tr -d '\r'
}

setup_redis() {
  if [[ -n "${REDIS_URL_ARG}" ]]; then
    PANEL_REDIS_URL="${REDIS_URL_ARG}"
    return
  fi
  if [[ -n "${KEEP_REDIS_URL}" ]]; then
    PANEL_REDIS_URL="${KEEP_REDIS_URL}"
    return
  fi
  local password="" answer i service="" conf="" package=""
  for i in /etc/redis/redis.conf /etc/redis.conf /etc/valkey/valkey.conf; do
    if [[ -f "${i}" ]]; then conf="${i}"; fi
  done
  # A run that stopped halfway already set a password.
  if [[ -n "${conf}" ]]; then
    password="$(sed -n '/^# Added by the Aelion Cloud installer$/{n;s/^requirepass //p}' "${conf}" | tail -n 1)"
  fi

  # Data means that another program has started to use it since then.
  if [[ -f "${REDIS_MARKER}" ]] && port_in_use 6379 && redis_ask 'INFO keyspace' | grep '^db[0-9]*:' >/dev/null; then
    rm -f "${REDIS_MARKER}"
  fi
  if [[ -n "${conf}" ]] && grep -Eq '^[[:space:]]*port[[:space:]]' "${conf}" && ! grep -Eq '^[[:space:]]*port[[:space:]]+6379[[:space:]]*$' "${conf}"; then
    rm -f "${REDIS_MARKER}"
  fi

  if [[ -z "${password}" && ! -f "${REDIS_MARKER}" ]] && port_in_use 6379; then
    if [[ "$(redis_ask PING | head -n 1)" != "+PONG" ]]; then
      die "Port 6379 is taken by a Redis with a password or by another program. Pass --redis-url redis://:<password>@127.0.0.1:6379/0"
    fi
    # Other programs may use this Redis, so take a database that is empty.
    for i in {0..15}; do
      answer="$(redis_ask "SELECT ${i}"$'\n'"DBSIZE" | sed -n 2p)"
      if [[ "${answer}" == ":0" ]]; then
        PANEL_REDIS_URL="redis://127.0.0.1:6379/${i}"
        log "Using the Redis that already runs on this machine (database ${i})"
        return
      fi
    done
    die "The Redis on this machine has no empty database. Pass --redis-url to use another one"
  fi

  if [[ ! -f "${REDIS_MARKER}" ]] && { command -v redis-server >/dev/null 2>&1 || command -v valkey-server >/dev/null 2>&1; }; then
    # Other programs may use this Redis in its own way, so leave it alone.
    if [[ -z "${password}" ]]; then
      die "Redis is installed on this machine but does not answer on port 6379. Start it there and run this again, or pass --redis-url"
    fi
  else
    log "Installing Redis..."
    # The package starts Redis without a password. If this run stops before one
    # is set, the next run knows that this Redis is its own.
    mkdir -p "${REDIS_MARKER%/*}"
    touch "${REDIS_MARKER}"
    case "${PKG}" in
      apt) package="redis-server" ;;
      dnf) if [[ -n "$(package_major redis)" ]]; then package="redis"; else package="valkey"; fi ;;
    esac
    if [[ -z "${package}" ]] || ! install_packages "${package}"; then
      rm -f "${REDIS_MARKER}"
      die "Redis could not be installed. Pass --redis-url to use your own"
    fi
    for i in /etc/redis/redis.conf /etc/redis.conf /etc/valkey/valkey.conf; do
      if [[ -f "${i}" ]]; then conf="${i}"; fi
    done
    [[ -n "${conf}" ]] || die "Redis is installed, but its configuration file was not found"
  fi
  for i in redis-server redis valkey; do
    if systemd_unit_exists "${i}"; then
      service="${i}"
      break
    fi
  done
  [[ -n "${service}" ]] || die "Redis is installed, but it has no systemd service. Pass --redis-url"

  if [[ -z "${password}" ]]; then
    if grep -Eq '^[[:space:]]*requirepass[[:space:]]' "${conf}"; then
      die "Redis already has a password in ${conf}. Start it and pass --redis-url"
    fi
    password="$(random_hex)"
    printf '\n# Added by the Aelion Cloud installer\nrequirepass %s\n' "${password}" >>"${conf}"
  fi
  rm -f "${REDIS_MARKER}"
  quiet_run systemctl enable "${service}" || die "Could not enable ${service}"
  quiet_run systemctl restart "${service}" || die "Redis does not start (see: journalctl -u ${service})"
  redis_login_works() {
    [[ "$(redis_ask "AUTH ${password}"$'\n'"PING" | sed -n 2p)" == "+PONG" ]]
  }
  wait_for 15 redis_login_works || die "Redis does not answer on port 6379 (see: journalctl -u ${service})"
  PANEL_REDIS_URL="redis://:${password}@127.0.0.1:6379/0"
  log "Redis ready"
}

warn_about_other_ports() {
  if [[ "${REACH}" == "public" && ( "${PANEL_PORT}" != 80 || "${PANEL_HTTPS_PORT}" != 443 ) ]]; then
    warn "Let's Encrypt checks ports 80 and 443. The panel uses ${PANEL_PORT} and ${PANEL_HTTPS_PORT}, so it only gets a certificate if your router forwards 80 and 443 to them"
  fi
}

choose_panel_access() {
  local requested
  PANEL_ADDRESS="$(primary_address)"
  load_panel_access
  if [[ -z "${REACH}" ]]; then
    if [[ -n "${PANEL_HOST}" ]]; then
      REACH="public"
    elif [[ -n "${PANEL_ADDRESS}" ]] && ! is_private_ipv4 "${PANEL_ADDRESS}"; then
      REACH="public"
      PANEL_HOST="${PANEL_ADDRESS}"
    else
      PANEL_HOST="$(cloud_public_address)"
      REACH="private"
      if [[ -n "${PANEL_HOST}" ]]; then
        REACH="public"
        log "Using the public address of this cloud server: ${PANEL_HOST}"
        log "Give the server a fixed IP address or use a domain (--host), because this address can change when the server is stopped"
      fi
    fi
  fi
  for requested in "${PANEL_PORT}" "${PANEL_HTTPS_PORT}"; do
    if [[ -n "${requested}" ]] && port_in_use "${requested}"; then
      die "Port ${requested} is already used by another program. Choose another one with --port or --https-port"
    fi
  done
  PANEL_PORT="${PANEL_PORT:-$(free_port 80 8080 8088)}"
  PANEL_HTTPS_PORT="${PANEL_HTTPS_PORT:-$(free_port 443 8443 9443)}"
  [[ "${PANEL_PORT}" != "${PANEL_HTTPS_PORT}" ]] || die "The HTTP and HTTPS port must differ"
  ! port_in_use "${PANEL_PORT}" || die "Ports 80, 8080 and 8088 are all in use. Choose one with --port"
  ! port_in_use "${PANEL_HTTPS_PORT}" || die "Ports 443, 8443 and 9443 are all in use. Choose one with --https-port"
  warn_about_other_ports
  PANEL_ADDRESS="${PANEL_ADDRESS:-localhost}"
}

panel_origin() {
  local host="${PANEL_HOST}"
  if [[ "${host}" == *:* ]]; then host="[${host}]"; fi
  if [[ "${PANEL_HTTPS_PORT:-443}" != "443" ]]; then host="${host}:${PANEL_HTTPS_PORT}"; fi
  printf 'https://%s' "${host}"
}

PANEL_ENV_BACKUP=""
write_panel_env() {
  local env_file="/etc/aelion/panel.env" tmp kept
  local managed='AELION_ENV|NODE_ENV|PORT|HTTPS_PORT|DATABASE_URL|REDIS_URL|AUTO_HTTPS|AUTO_HTTPS_HOSTS|ACME_EMAIL|TLS_CERT|TLS_KEY|HTTPS_CERT|HTTPS_KEY|TRUST_PROXY|DAEMON_RPC_ALLOW_CLEARTEXT|JWT_SECRET|JWT_REFRESH_SECRET|TWO_FACTOR_ENCRYPTION_KEY'
  if [[ -n "${PROXY_ADDRESSES}" ]]; then managed+='|TRUSTED_PROXIES'; fi
  if [[ -n "${PANEL_HOST}" ]]; then managed+='|API_URL|BACKEND_URL|AELION_PUBLIC_URL'; fi
  mkdir -p /etc/aelion
  chmod 0750 /etc/aelion
  if [[ -f "${env_file}" ]]; then
    PANEL_ENV_BACKUP="${env_file}.before-install-$(date +%Y%m%d%H%M%S)"
    cp -p "${env_file}" "${PANEL_ENV_BACKUP}"
    log "Kept the old configuration as ${PANEL_ENV_BACKUP}"
  fi
  tmp="$(mktemp /etc/aelion/.panel.env.XXXXXX)"
  STAGED_FILES+=("${tmp}")
  {
    echo "# Aelion Cloud panel, written by the installer. After a change run:"
    echo "#   systemctl restart aelion-panel"
    echo "AELION_ENV=production"
    echo "PORT=${PANEL_PORT}"
    echo "DATABASE_URL=${PANEL_DATABASE_URL}"
    echo "REDIS_URL=${PANEL_REDIS_URL}"
    echo
    case "${REACH}" in
      private)
        echo "# Plain HTTP is allowed because the panel is on a private network."
        echo "# HTTPS_PORT also answers, with a self-signed certificate."
        echo "HTTPS_PORT=${PANEL_HTTPS_PORT}"
        echo "AUTO_HTTPS=true"
        echo "# AUTO_HTTPS_HOSTS=panel.example.com"
        echo "DAEMON_RPC_ALLOW_CLEARTEXT=true"
        ;;
      public)
        echo "# The panel gets and renews a Let's Encrypt certificate for these hosts."
        echo "HTTPS_PORT=${PANEL_HTTPS_PORT}"
        echo "AUTO_HTTPS=true"
        echo "AUTO_HTTPS_HOSTS=${AUTO_HTTPS_HOSTS:-${PANEL_HOST}}"
        if [[ -n "${ACME_EMAIL}" ]]; then echo "ACME_EMAIL=${ACME_EMAIL}"; fi
        echo "AELION_PUBLIC_URL=$(panel_origin)"
        ;;
      proxy)
        echo "# Your reverse proxy handles HTTPS. If it runs on another machine, list it:"
        echo "TRUST_PROXY=true"
        if [[ -n "${PROXY_ADDRESSES}" ]]; then
          echo "TRUSTED_PROXIES=${PROXY_ADDRESSES}"
        else
          echo "# TRUSTED_PROXIES=192.168.1.10"
        fi
        ;;
      cert)
        echo "HTTPS_PORT=${PANEL_HTTPS_PORT}"
        echo "TLS_CERT=${TLS_CERT_ARG}"
        echo "TLS_KEY=${TLS_KEY_ARG}"
        if [[ -n "${PANEL_HOST}" ]]; then echo "AELION_PUBLIC_URL=$(panel_origin)"; fi
        ;;
    esac
    echo
    echo "# Generated for this installation. Keep a copy: without"
    echo "# TWO_FACTOR_ENCRYPTION_KEY, two-factor logins stop working."
    keep_or_create_secret JWT_SECRET
    keep_or_create_secret JWT_REFRESH_SECRET
    keep_or_create_secret TWO_FACTOR_ENCRYPTION_KEY
    if [[ -f "${env_file}" ]]; then
      kept="$(grep -E '^[[:space:]]*(export[[:space:]]+)?[A-Za-z_][A-Za-z0-9_]*=' "${env_file}" | grep -Ev "^[[:space:]]*(export[[:space:]]+)?(${managed})=" || true)"
      if [[ -n "${kept}" ]]; then printf '\n# Your other settings\n%s\n' "${kept}"; fi
    fi
  } >"${tmp}"
  chmod 0600 "${tmp}"
  mv -f "${tmp}" "${env_file}"
}

active_firewall() {
  if command -v ufw >/dev/null 2>&1 && [[ "$(LC_ALL=C ufw status 2>/dev/null)" == *"Status: active"* ]]; then
    echo ufw
  elif command -v firewall-cmd >/dev/null 2>&1 && firewall-cmd --state >/dev/null 2>&1; then
    echo firewalld
  fi
}

open_firewall_ports() {
  local port
  [[ "${OPEN_FIREWALL}" -eq 1 ]] || return 0
  case "$(active_firewall)" in
    ufw)
      for port in "$@"; do quiet_run ufw allow "${port}/tcp" || warn "Could not open port ${port} in ufw"; done
      log "Opened ports $* in ufw"
      ;;
    firewalld)
      for port in "$@"; do quiet_run firewall-cmd --permanent --add-port="${port}/tcp" || warn "Could not open port ${port} in firewalld"; done
      quiet_run firewall-cmd --reload || warn "Could not reload firewalld"
      log "Opened ports $* in firewalld"
      ;;
  esac
}

show_service_log() {
  warn "The last lines of its log:"
  # People paste this into bug reports, so leave out setup and node tokens.
  journalctl -u "$1" -n 25 --no-pager -o cat \
    | sed -E 's/[0-9a-fA-F]{64}/[hidden]/g; s/eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+/[hidden]/g' >&2 || true
}

# Signs in with new addresses before they are saved. Saved ones are left to
# the panel, because they can depend on its other settings.
check_new_services() {
  local bin="${INSTALL_DIR}/aelion-panel" help error
  [[ -n "${DATABASE_URL_ARG}${REDIS_URL_ARG}" ]] || return 0
  # An older panel would take the unknown command as a normal start.
  help="$("${bin}" --help 2>&1 || true)"
  [[ "${help}" == *check-services* ]] || return 0
  if ! error="$(DATABASE_URL="${DATABASE_URL_ARG}" REDIS_URL="${REDIS_URL_ARG}" timeout 30 "${bin}" check-services 2>&1 >/dev/null </dev/null)"; then
    printf '%s\n' "${error#fatal: }" >&2
    die "The panel cannot use this server. Correct the address and run the command again. The settings were not changed"
  fi
}

wait_for_panel_start() {
  local deadline=$((SECONDS + 90)) restarts
  HEALTH_TIMEOUT=2
  while ((SECONDS < deadline)); do
    if poll_panel_health "${HEALTH_URL}"; then return 0; fi
    restarts="$(systemctl show -p NRestarts --value aelion-panel 2>/dev/null || true)"
    if [[ "${restarts:-0}" -ge 2 ]]; then return 1; fi
  done
  return 1
}

# --host on a second run, before anyone finished the setup in the browser.
# Afterwards nodes and people already use the old address, so it stays.
can_change_address() {
  [[ -n "${PANEL_HOST}" && ( -z "${REACH}" || "${REACH}" == "public" ) && -f "${SETUP_TOKEN_FILE}" ]] || return 1
  [[ -z "${PANEL_PORT}${PANEL_HTTPS_PORT}${DATABASE_URL_ARG}${REDIS_URL_ARG}" ]] || return 1
  [[ -n "$(read_panel_env_line DATABASE_URL)" && -n "$(read_panel_env_line REDIS_URL)" ]] || return 1
  # Own certificates and reverse proxies stay as they are.
  [[ -z "$(read_panel_env_var TLS_CERT)$(read_panel_env_var HTTPS_CERT)" ]] && ! panel_env_is_true TRUST_PROXY
}

change_panel_address() {
  REACH="public"
  AUTO_HTTPS_HOSTS=""
  PANEL_PORT="$(read_panel_env_var PORT)"
  PANEL_PORT="${PANEL_PORT:-80}"
  PANEL_HTTPS_PORT="$(read_panel_env_var HTTPS_PORT)"
  PANEL_HTTPS_PORT="${PANEL_HTTPS_PORT:-$(free_port 443 8443 9443)}"
  ACME_EMAIL="${ACME_EMAIL:-$(read_panel_env_var ACME_EMAIL)}"
  PANEL_DATABASE_URL="$(read_panel_env_line DATABASE_URL)"
  PANEL_REDIS_URL="$(read_panel_env_line REDIS_URL)"
  warn_about_other_ports
  log "Changing the address of the panel to ${PANEL_HOST}"
  write_panel_env
  # Stop first, or the old process would answer the health check.
  quiet_run systemctl stop aelion-panel || true
  if ! port_in_use "${PANEL_HTTPS_PORT}"; then
    systemctl start --no-block aelion-panel
    HEALTH_URL=""
    detect_default_health_url
    if wait_for_panel_start; then return 0; fi
    show_service_log aelion-panel
  else
    warn "Port ${PANEL_HTTPS_PORT} is used by another program"
  fi
  cp -p "${PANEL_ENV_BACKUP}" /etc/aelion/panel.env
  systemctl restart --no-block aelion-panel
  die "The panel could not start with the new address, so it is back on its old settings. Fix the problem above and run the command again"
}

setup_panel() {
  if panel_is_running; then
    local new_address=0
    if can_change_address; then
      new_address=1
      log "This machine already runs the panel. Updating it"
    else
      log "This machine already runs the panel. Updating it, the settings stay as they are"
    fi
    if [[ "${new_address}" -eq 0 ]] && has_panel_options; then
      warn "To change settings of a running panel, edit /etc/aelion/panel.env and run: systemctl restart aelion-panel"
    fi
    HEALTH_TIMEOUT=60
    UPGRADE=1
    install_panel "$@"
    if [[ "${DRY_RUN}" -eq 0 ]]; then
      if [[ "${new_address}" -eq 1 ]]; then change_panel_address; fi
      # finish_panel_setup shows what is saved, not options that were ignored.
      REACH="" PANEL_HOST="" PANEL_PORT="" PANEL_HTTPS_PORT=""
      finish_panel_setup
    fi
    return
  fi
  if [[ "${DRY_RUN}" -eq 1 ]]; then
    install_panel "$@"
    log "[dry-run] Would set up PostgreSQL, Redis, /etc/aelion/panel.env and aelion-panel.service"
    return
  fi

  local fresh=1
  if panel_is_configured && ! has_panel_options; then
    fresh=0
    log "Using the existing settings in /etc/aelion/panel.env"
  else
    choose_panel_access
    load_earlier_settings
    [[ -z "${DATABASE_URL_ARG}" ]] || check_server_reachable PostgreSQL "${DATABASE_URL_ARG}" 5432
    [[ -z "${REDIS_URL_ARG}" ]] || check_server_reachable Redis "${REDIS_URL_ARG}" 6379
  fi
  install_panel "$@"
  if [[ "${fresh}" -eq 1 ]]; then
    setup_postgres
    setup_redis
    check_new_services
    write_panel_env
  fi
  install_systemd_service panel >/dev/null
  log "Starting the panel..."
  HEALTH_URL=""
  detect_default_health_url
  quiet_run systemctl enable aelion-panel || warn "The panel will not start by itself after a reboot"
  systemctl restart --no-block aelion-panel
  if ! wait_for_panel_start; then
    show_service_log aelion-panel
    die "The panel did not start. Fix the problem above, then run the command again. Options you pass then replace the settings in /etc/aelion/panel.env."
  fi
  finish_panel_setup
}

# Also runs after an update, because an earlier run may have stopped before it.
finish_panel_setup() {
  local bind ports
  load_panel_access
  PANEL_URL="$(panel_public_url)"
  PANEL_PORT="${PANEL_PORT:-80}"
  PANEL_ADDRESS="${PANEL_ADDRESS:-$(primary_address)}"
  PANEL_ADDRESS="${PANEL_ADDRESS:-localhost}"
  bind="$(read_panel_env_var HOST)"
  if [[ -f "${SETUP_TOKEN_FILE}" && -n "${REACH}" && "${REACH}" != "proxy" && ! "${bind}" =~ ^(127\.|localhost$|::1$) ]]; then
    ports=("${PANEL_PORT}")
    if [[ -n "${PANEL_HTTPS_PORT}" ]]; then ports+=("${PANEL_HTTPS_PORT}"); fi
    open_firewall_ports "${ports[@]}"
  fi
  print_panel_result
}

wait_for_trusted_certificate() {
  local deadline=$((SECONDS + 60))
  log "Waiting for the certificate from Let's Encrypt, up to a minute..."
  while ((SECONDS < deadline)); do
    if curl -fsS --noproxy '*' --max-time 5 --connect-to "::127.0.0.1:${PANEL_HTTPS_PORT:-443}" "$1/api/health" >/dev/null 2>&1; then
      return 0
    fi
    sleep 2
  done
  return 1
}

print_panel_result() {
  local url="${PANEL_URL}" token="" trusted=1
  if [[ -f "${SETUP_TOKEN_FILE}" ]]; then token="$(tr -d '[:space:]' <"${SETUP_TOKEN_FILE}")"; fi
  if [[ "$(read_panel_env_var HOST)" == 127.* ]]; then
    PANEL_ADDRESS="127.0.0.1"
    if [[ "${REACH}" == "public" ]]; then
      warn "HOST=127.0.0.1 in /etc/aelion/panel.env keeps the panel unreachable from outside. Remove that line and run: systemctl restart aelion-panel"
    fi
  fi
  case "${REACH}" in
    public)
      url="${url:-$(panel_origin)}"
      [[ -z "${token}" ]] || wait_for_trusted_certificate "${url}" || trusted=0
      ;;
    cert) if [[ -n "${PANEL_HOST}" ]]; then url="${url:-$(panel_origin)}"; fi ;;
    private)
      [[ -n "${url}" ]] || url="http://${PANEL_ADDRESS}"
      if [[ -z "${PANEL_URL}" && "${PANEL_PORT}" != "80" ]]; then url="${url}:${PANEL_PORT}"; fi
      ;;
  esac

  printf '\n  Aelion Cloud is running.\n\n'
  if [[ -n "${url}" && -n "${token}" ]]; then
    printf '  Finish the setup in your browser:\n\n    %s/setup#token=%s\n\n' "${url}" "${token}"
    printf '  Whoever has this link can create the admin account, so keep it to yourself.\n'
  elif [[ -n "${url}" ]]; then
    printf '  Open the panel:\n\n    %s\n' "${url}"
  else
    printf '  Open the panel at the address you set up for it.\n'
    if [[ -n "${token}" ]]; then printf '  Setup token: %s\n' "${token}"; fi
  fi
  if [[ "${trusted}" -eq 0 ]]; then
    printf '\n  There is no trusted certificate yet, so your browser will show a warning.\n'
    printf '  The panel keeps trying. Check that %s points to this machine and\n' "${PANEL_HOST}"
    printf '  that ports 80 and 443 are open at your provider. Nodes can connect as soon as\n'
    printf '  the certificate is there. Details: journalctl -u aelion-panel\n'
  fi
  if [[ -n "${token}" ]]; then
    case "${REACH}" in
      private)
        if [[ -n "${PANEL_HTTPS_PORT}" ]]; then
          printf '\n  https on port %s works too, but your browser will warn about its self-signed\n' "${PANEL_HTTPS_PORT}"
          printf '  certificate.\n'
        fi
        printf '\n  This address works inside your network. If this is a cloud server with a\n'
        printf '  public address, run the install command again with your domain or public IP:\n\n'
        printf '    curl -fsSL https://raw.githubusercontent.com/%s/devel/scripts/install.sh \\\n' "${REPO}"
        printf '      | sudo bash -s -- --host <domain or IP>\n'
        ;;
      proxy)
        local trusted_proxies proxy_target="${PANEL_ADDRESS}"
        trusted_proxies="$(read_panel_env_var TRUSTED_PROXIES)"
        # Connections to the network address would not come from 127.0.0.1.
        case "${trusted_proxies}" in ""|127.0.0.1|127.0.0.1,::1) proxy_target="127.0.0.1" ;; esac
        printf '\n  Point your proxy to http://%s:%s and pass on Host and X-Forwarded-Proto.\n' "${proxy_target}" "${PANEL_PORT}"
        if [[ "${proxy_target}" == "127.0.0.1" ]]; then
          printf '  If it runs on another machine or in Docker, use http://%s:%s there and\n' "${PANEL_ADDRESS}" "${PANEL_PORT}"
          printf '  set TRUSTED_PROXIES to its address in /etc/aelion/panel.env.\n'
        fi
        ;;
    esac
  fi
  printf '\n  Settings: /etc/aelion/panel.env   Log: journalctl -u aelion-panel\n\n'
}

# --- Node setup -------------------------------------------------------------

java_major() {
  command -v java >/dev/null 2>&1 || return 0
  java -version 2>&1 | sed -n 's/.*version "\(1\.\)\{0,1\}\([0-9]*\).*/\2/p' | head -n 1
}

ensure_java() {
  local current candidate name
  current="$(java_major)"
  if [[ "${current:-0}" -ge 21 ]]; then
    log "Using the installed Java ${current}"
    if [[ "${current}" -lt 25 ]]; then warn "The newest Minecraft versions and Velocity need Java 25"; fi
    return
  fi
  if [[ "${PKG}" == "apt" ]]; then apt_update; fi
  for candidate in 25 21 17; do
    [[ -n "${PKG}" && "${candidate}" -gt "${current:-0}" ]] || break
    if [[ "${PKG}" == "apt" ]]; then
      name="openjdk-${candidate}-jre-headless"
    else
      name="java-${candidate}-openjdk-headless"
    fi
    [[ -n "$(package_major "${name}")" ]] || continue
    log "Installing Java ${candidate}..."
    if install_packages "${name}"; then break; fi
  done
  current="$(java_major)"
  if [[ -z "${current}" ]]; then
    warn "Java could not be installed. Minecraft servers will not start without it: https://adoptium.net/installation/"
  elif [[ "${current}" -lt 25 ]]; then
    warn "This system only offers Java ${current}. The newest Minecraft versions and Velocity need Java 25: https://adoptium.net/installation/"
  fi
}

check_panel_reachable() {
  local error
  if error="$(curl -fsS --max-time 15 -o /dev/null "${NODE_PANEL_URL}/api/health" 2>&1)"; then
    return
  fi
  case "${NODE_PANEL_URL}" in
    *://localhost*|*://127.*)
      die "No panel answers at ${NODE_PANEL_URL}. That address only works on the panel's own machine. Open the panel under its network address and copy the command again"
      ;;
  esac
  if [[ "${error}" == *certificate* ]]; then
    die "The panel at ${NODE_PANEL_URL} has no trusted certificate. Behind a reverse proxy, add one there. Otherwise set AUTO_HTTPS_HOSTS to the domain or public IP in /etc/aelion/panel.env on the panel machine. Then run this again"
  fi
  die "Cannot reach the panel at ${NODE_PANEL_URL}: ${error}"
}

setup_node() {
  local ctl="${INSTALL_DIR}/daemonctl" out="${WORK_DIR}/register.log"
  local args=(register --panel-url "${NODE_PANEL_URL}")
  if [[ "${DRY_RUN}" -eq 1 ]]; then
    install_daemon "$@"
    log "[dry-run] Would install Java if it is missing, register at ${NODE_PANEL_URL} and start aelion-daemon.service"
    return
  fi
  if [[ -f "$(daemon_credentials_path)" ]]; then
    if [[ "${FORCE}" -eq 1 ]]; then
      warn "This machine is already a node. It moves to ${NODE_PANEL_URL}, and the servers it runs for its current panel stop"
      args+=(--force)
    elif systemctl is-active --quiet aelion-daemon; then
      die "This machine is already registered as a node. Add --force to register it again, which stops the servers it runs for its current panel. To only update it, use: --component daemon --upgrade"
    else
      log "This machine is already registered as a node, starting it with that registration. To connect it to ${NODE_PANEL_URL} with the new token instead, add --force, which stops the servers of its current panel"
      ensure_java
      install_daemon "$@"
      start_node
      return
    fi
  elif [[ -f /var/lib/aelion/daemon/daemon-credentials.ae ]]; then
    die "This machine is already registered in /var/lib/aelion, but /etc/aelion/daemon.env points to another data directory. Remove its AELION_DATA_DIR line and run: systemctl restart aelion-daemon"
  fi
  check_panel_reachable
  ensure_java
  install_daemon "$@"
  ensure_env_template daemon >/dev/null

  log "Registering at ${NODE_PANEL_URL}..."
  # The environment keeps the token out of the process list.
  if ! (
    if [[ -f /etc/aelion/daemon.env ]]; then
      set -a
      # shellcheck disable=SC1091
      . /etc/aelion/daemon.env
    fi
    AELION_TOKEN="${NODE_TOKEN}" "${ctl}" "${args[@]}"
  ) >"${out}" 2>&1 </dev/null; then
    tail -n 5 "${out}" >&2
    die "The registration failed. Tokens work once and expire, so create a new one in the panel under Nodes and run the new command"
  fi
  start_node
}

start_node() {
  local ctl="${INSTALL_DIR}/daemonctl"
  install_systemd_service daemon >/dev/null
  quiet_run systemctl enable aelion-daemon || warn "The node will not start by itself after a reboot"
  systemctl restart --no-block aelion-daemon
  log "Waiting for the connection to the panel..."
  HEALTH_TIMEOUT=60
  if ! poll_daemon_health "${ctl}"; then
    show_service_log aelion-daemon
    warn "If the panel is behind a reverse proxy, the proxy needs HTTP/2, and in nginx grpc_pass for /rpc/. Nodes can also use the panel's private address as --panel-url"
    die "The node is registered but does not connect. Check the log above, then run: systemctl restart aelion-daemon. If the panel no longer knows this node, run the command from the panel with --force"
  fi
  printf '\n  This node is connected to the panel.\n'
  printf '  You can now create servers on it in the panel.\n\n'
  printf '  Players connect to this machine directly. Open the port of your proxy, or of a\n'
  printf '  server without a proxy, in the firewall. For port 25565:\n\n'
  case "$(active_firewall)" in
    ufw) printf '    sudo ufw allow 25565/tcp\n' ;;
    firewalld) printf '    sudo firewall-cmd --permanent --add-port=25565/tcp && sudo firewall-cmd --reload\n' ;;
    *) printf '    No active firewall found on this machine. Check the one of your provider or router.\n' ;;
  esac
  printf '\n  Keep the ports of servers behind a proxy closed. Log: journalctl -u aelion-daemon\n\n'
}

main() {
  parse_args "$@"
  detect_platform
  if [[ -n "${MODE}" ]]; then
    if [[ "${GUIDED}" -eq 1 ]]; then
      run_guide
    fi
    prepare_setup
  fi
  require_cmd curl
  require_cmd tar
  detect_default_health_url

  WORK_DIR="${WORK_DIR:-$(mktemp -d -t aelion-install-XXXXXX)}"

  local release_json="${WORK_DIR}/releases.json"
  log "Fetching release metadata from ${REPO} (${VERSION:-${CHANNEL:-newest} release})..."
  fetch_release_json "${release_json}"

  local tag
  if [[ -n "${CHANNEL}" || -n "${VERSION}" ]]; then
    tag="$(resolve_release_tag "${release_json}" || true)"
  else
    # Stay on the channel of the installed version, an older stable release
    # could not read its database.
    local installed channels=(stable rc nightly)
    installed="$(installed_version "${INSTALL_DIR}/aelion-${COMPONENT}")"
    case "${installed}" in
      *-nightly.*) channels=(nightly) ;;
      *-rc.*) channels=(stable rc) ;;
    esac
    for CHANNEL in "${channels[@]}"; do
      tag="$(resolve_release_tag "${release_json}" || true)"
      # A release candidate moves on to the stable release once that is newer.
      if [[ "${installed}" == *-rc.* && "${CHANNEL}" == "stable" ]] && version_is_older "${tag}" "${installed}"; then
        tag=""
      fi
      [[ -z "${tag}" ]] || break
    done
    if [[ "${#channels[@]}" -lt 3 ]]; then
      log "Installed version: ${installed}, using the ${CHANNEL} channel"
    elif [[ "${CHANNEL}" != "stable" ]]; then
      log "There is no stable release yet, using the ${CHANNEL} channel"
    fi
  fi
  [[ -n "${tag}" ]] || die "No matching release found for channel '${CHANNEL}'"
  validate_version_tag "${tag}" "release tag"
  log "Selected release: ${tag} (linux/${ARCH})"

  local sums_url sums_file
  sums_url="$(asset_download_url "${release_json}" "${tag}" "SHA256SUMS")"
  [[ -n "${sums_url}" ]] || die "Release ${tag} is missing SHA256SUMS"
  sums_file="${WORK_DIR}/SHA256SUMS"
  curl_https -H 'User-Agent: aelion-install-script' -o "${sums_file}" -- "${sums_url}"

  local sig_url sig_file
  sig_url="$(asset_download_url "${release_json}" "${tag}" "SHA256SUMS.sig")"
  if [[ -n "${sig_url}" ]]; then
    if [[ -z "${RELEASE_PUBLIC_KEY//[[:space:]]/}" ]]; then
      die "Release ${tag} includes SHA256SUMS.sig but Ed25519 release public key is empty; refusing unverified signature"
    fi
    sig_file="${WORK_DIR}/SHA256SUMS.sig"
    curl_https -H 'User-Agent: aelion-install-script' -o "${sig_file}" -- "${sig_url}"
    verify_ed25519_signature "${sums_file}" "${sig_file}" "${RELEASE_PUBLIC_KEY}"
  elif [[ "${ALLOW_UNSIGNED}" -eq 1 ]]; then
    warn "Release ${tag} has no SHA256SUMS.sig; continuing under --allow-unsigned (SHA256 is still verified)"
  else
    die "Release ${tag} is missing SHA256SUMS.sig (pass --allow-unsigned only for unsigned releases)"
  fi

  if [[ -n "${MODE}" ]]; then
    "setup_${MODE}" "${tag}" "${release_json}" "${sums_file}"
    return
  fi

  case "${COMPONENT}" in
    panel)
      install_panel "${tag}" "${release_json}" "${sums_file}"
      if [[ "${INSTALL_SERVICE}" -eq 1 ]]; then
        install_systemd_service "panel"
      fi
      ;;
    daemon)
      install_daemon "${tag}" "${release_json}" "${sums_file}"
      if [[ "${INSTALL_SERVICE}" -eq 1 ]]; then
        install_systemd_service "daemon"
      fi
      ;;
    all)
      install_panel "${tag}" "${release_json}" "${sums_file}"
      install_daemon "${tag}" "${release_json}" "${sums_file}"
      if [[ "${INSTALL_SERVICE}" -eq 1 ]]; then
        install_systemd_service "panel"
        install_systemd_service "daemon"
      fi
      ;;
  esac

  if [[ "${DRY_RUN}" -eq 1 ]]; then
    log "Dry run complete for ${COMPONENT} (${tag})."
  else
    log "Completed ${COMPONENT} $([[ "${UPGRADE}" -eq 1 ]] && echo 'upgrade' || echo 'installation') (${tag})."
    if [[ "${UPGRADE}" -eq 0 && "${INSTALL_SERVICE}" -eq 0 ]]; then
      print_next_steps
    fi
  fi
}

main "$@"
