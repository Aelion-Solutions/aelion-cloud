#!/usr/bin/env bash
# Official Aelion Cloud bare-metal installer and signed upgrader for Linux.
#
# Usage:
#   ./scripts/install.sh --component panel|daemon|all [options]
#
# Options:
#   --component <panel|daemon|all>  Component(s) to install or upgrade (default: panel)
#   --channel <stable|rc|nightly>   Release channel (default: stable)
#   --version <tag>                 Install/upgrade a specific release tag (e.g. v0.8.0)
#   --upgrade                       Upgrade existing installation with .bak backup,
#                                   service restart, health check, and automatic rollback
#   --install-dir <dir>             Destination binary directory (default: /opt/aelion/bin)
#   --pubkey <base64|pem|file>      Ed25519 release public key (or set AELION_RELEASE_PUBLIC_KEY)
#   --allow-unsigned                Bypass Ed25519 signature check (SHA256 is still required)
#   --health-url <url>              Panel health check URL (default: http://127.0.0.1/api/health)
#   --no-restart                    Do not restart systemd services after upgrade
#   --install-service               Create /etc/aelion/*.env template if missing, register
#                                   the systemd unit, and reload systemd
#   --start                         With --install-service, enable and start the service now
#                                   when required configuration is already present
#   --dry-run                       Download and verify checksums/signatures without modifying host
#   --repo <owner/repo>             GitHub repository (default: Aelion-Solutions/aelion-cloud)
#   -h, --help                      Show this help message

set -euo pipefail

REPO="${AELION_REPO:-Aelion-Solutions/aelion-cloud}"
API_BASE="${AELION_UPDATE_API_BASE:-https://api.github.com}"
COMPONENT="panel"
CHANNEL="stable"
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

WORK_DIR=""
STAGED_FILES=()

cleanup() {
  local f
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
trap 'exit 130' INT
trap 'exit 143' TERM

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

check_not_downgrade() {
  local target_bin="$1"
  local target_tag="$2"
  if [[ "${UPGRADE}" -ne 1 || "${ALLOW_DOWNGRADE}" -eq 1 ]]; then
    return 0
  fi
  if [[ ! -x "${target_bin}" || -L "${target_bin}" ]]; then
    return 0
  fi
  local raw_ver installed_ver
  raw_ver="$("${target_bin}" --version 2>/dev/null || "${target_bin}" version 2>/dev/null || true)"
  installed_ver="$(printf '%s\n' "${raw_ver}" | grep -Eo 'v?[0-9]+\.[0-9]+\.[0-9]+([.-][0-9A-Za-z.-]+)?' | head -n 1 || true)"
  if [[ -z "${installed_ver}" ]]; then
    return 0
  fi
  # Published binaries can report 0.8.0-nightly.5-dev+<commit> for 0.8.0-nightly.5.
  if [[ "${installed_ver}" == *-*-dev ]]; then
    installed_ver="${installed_ver%-dev}"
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
  fi
}

log() {
  printf '[aelion-install] %s\n' "$*"
}

warn() {
  printf '[aelion-install] warning: %s\n' "$*" >&2
}

die() {
  printf '[aelion-install] error: %s\n' "$*" >&2
  exit 1
}

usage() {
  sed -n '2,26p' "$0" | sed 's/^# \{0,1\}//'
}

parse_args() {
  while [[ $# -gt 0 ]]; do
    case "$1" in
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

  case "${COMPONENT}" in
    panel|daemon|all) ;;
    *) die "Invalid --component '${COMPONENT}' (expected panel, daemon, or all)" ;;
  esac

  case "${CHANNEL}" in
    stable|rc|nightly) ;;
    *) die "Invalid --channel '${CHANNEL}' (expected stable, rc, or nightly)" ;;
  esac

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

read_panel_env_var() {
  local key="$1"
  [[ -f /etc/aelion/panel.env ]] || return 0
  grep -E "^(export[[:space:]]+)?${key}=" /etc/aelion/panel.env 2>/dev/null \
    | tail -n 1 \
    | sed -E "s/^(export[[:space:]]+)?${key}=//" \
    | tr -d "\"'[:space:]" || true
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

  local tls_cert https_cert https_port tls_ca public_url host port
  tls_cert="$(read_panel_env_var "TLS_CERT")"
  https_cert="$(read_panel_env_var "HTTPS_CERT")"
  if [[ -n "${tls_cert}" || -n "${https_cert}" ]]; then
    https_port="$(read_panel_env_var "HTTPS_PORT")"
    https_port="${https_port:-443}"
    tls_ca="$(read_panel_env_var "TLS_CA")"
    if [[ -n "${tls_ca}" && -f "${tls_ca}" ]]; then
      HEALTH_CA_CERT="${tls_ca}"
    fi
    # Same order as the panel. PUBLIC_URL was in older templates.
    local url_key
    for url_key in API_URL BACKEND_URL AELION_PUBLIC_URL PUBLIC_URL; do
      public_url="$(read_panel_env_var "${url_key}")"
      [[ "${public_url}" != https://* ]] || break
    done
    host=""
    if [[ "${public_url}" == https://* ]]; then
      host="${public_url#https://}"
      host="${host%%/*}"
      if [[ "${host}" == \[* ]]; then
        host="${host%%]*}]"
      else
        host="${host%%:*}"
      fi
    fi
    if [[ -n "${host}" ]]; then
      HEALTH_RESOLVE="${host}:${https_port}:127.0.0.1"
      if [[ "${https_port}" != "443" ]]; then
        HEALTH_URL="https://${host}:${https_port}/api/health"
      else
        HEALTH_URL="https://${host}/api/health"
      fi
    elif [[ "${https_port}" != "443" ]]; then
      HEALTH_URL="https://127.0.0.1:${https_port}/api/health"
    else
      HEALTH_URL="https://127.0.0.1/api/health"
    fi
    return
  fi

  port="$(read_panel_env_var "PORT")"
  if [[ -n "${port}" && "${port}" != "80" ]]; then
    HEALTH_URL="http://127.0.0.1:${port}/api/health"
  else
    HEALTH_URL="http://127.0.0.1/api/health"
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

  if tar -tvzf "${archive_file}" | grep -Eqv '^[-d]'; then
    die "Refusing archive containing symlinks, hardlinks, or special device entries"
  fi
  if tar -tvzf "${archive_file}" | grep -Eq ' (link to|->) '; then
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
# With its own certificate:
# TLS_CERT=/etc/aelion/tls/panel.crt
# TLS_KEY=/etc/aelion/tls/panel.key
# Without HTTPS, only in a private network or VPN:
# DAEMON_RPC_ALLOW_CLEARTEXT=true

# Address of the panel, used for links and for the redirect to HTTPS.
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
    [[ -n "$(read_panel_env_var TLS_CERT)" || -n "$(read_panel_env_var HTTPS_CERT)" \
      || "$(read_panel_env_var TRUST_PROXY)" == "true" \
      || "$(read_panel_env_var DAEMON_RPC_ALLOW_CLEARTEXT)" == "true" ]]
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

main() {
  parse_args "$@"
  require_cmd curl
  require_cmd tar
  detect_platform
  detect_default_health_url

  WORK_DIR="$(mktemp -d -t aelion-install-XXXXXX)"

  local release_json="${WORK_DIR}/releases.json"
  log "Fetching release metadata from ${REPO} (channel=${CHANNEL}${VERSION:+, version=${VERSION}})..."
  fetch_release_json "${release_json}"

  local tag
  tag="$(resolve_release_tag "${release_json}")"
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
