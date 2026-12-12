#!/usr/bin/env bash

set -euo pipefail

umask 077

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd -- "$SCRIPT_DIR/../.." && pwd)"

output_dir="$REPO_ROOT/.vogo/pki"
server_name="localhost"
ca_days=3650
server_days=365
force=false
extra_dns_names=()
ip_addresses=()

usage() {
  cat <<'USAGE'
Generate the PKI required by the Vogo Agent mTLS gateway.

Usage:
  ./scripts/vogo/generate-agent-pki.sh [options]

Options:
  --out-dir PATH       Output directory (default: .vogo/pki)
  --server-name NAME   Gateway certificate common name and primary DNS SAN
                       (default: localhost)
  --dns NAME           Additional DNS SAN; may be repeated
  --ip ADDRESS         IP SAN; may be repeated (default: 127.0.0.1 when omitted)
  --ca-days DAYS       CA validity, 1..3650 days (default: 3650)
  --server-days DAYS   Server certificate validity, 1..3650 days (default: 365)
  --force              Replace an existing generated PKI set
  -h, --help           Show this help

Outputs:
  server-ca.crt / server-ca.key
  server.crt / server.key / server-fullchain.crt
  agent-client-ca.crt / agent-client-ca.key

The script intentionally does not generate Agent client leaf certificates.
Those certificates are issued and registered by Server during Agent enrollment.
USAGE
}

die() {
  printf 'ERROR: %s\n' "$1" >&2
  exit 1
}

require_value() {
  local option="$1"
  local value="${2:-}"
  [[ -n "$value" ]] || die "$option requires a value"
}

validate_days() {
  local option="$1"
  local value="$2"
  [[ "$value" =~ ^[0-9]+$ ]] || die "$option must be an integer between 1 and 3650"
  ((value >= 1 && value <= 3650)) || die "$option must be between 1 and 3650"
}

validate_dns_name() {
  local value="$1"
  [[ -n "$value" && ${#value} -le 253 ]] || die "invalid DNS name: $value"
  [[ "$value" =~ ^[A-Za-z0-9*][A-Za-z0-9.*-]*[A-Za-z0-9]$ || "$value" =~ ^[A-Za-z0-9]$ ]] ||
    die "invalid DNS name: $value"
  [[ "$value" != *".."* && "$value" != .* && "$value" != *. ]] || die "invalid DNS name: $value"
  if [[ "$value" == *"*"* && "$value" != \*.* ]]; then
    die "a wildcard DNS name must start with '*.'"
  fi
}

validate_ip_address() {
  local value="$1"
  [[ -n "$value" && "$value" =~ ^[0-9A-Fa-f:.]+$ ]] || die "invalid IP address: $value"
}

while (($# > 0)); do
  case "$1" in
    --out-dir)
      require_value "$1" "${2:-}"
      output_dir="$2"
      shift 2
      ;;
    --server-name)
      require_value "$1" "${2:-}"
      server_name="$2"
      shift 2
      ;;
    --dns)
      require_value "$1" "${2:-}"
      extra_dns_names+=("$2")
      shift 2
      ;;
    --ip)
      require_value "$1" "${2:-}"
      ip_addresses+=("$2")
      shift 2
      ;;
    --ca-days)
      require_value "$1" "${2:-}"
      ca_days="$2"
      shift 2
      ;;
    --server-days)
      require_value "$1" "${2:-}"
      server_days="$2"
      shift 2
      ;;
    --force)
      force=true
      shift
      ;;
    -h | --help)
      usage
      exit 0
      ;;
    *)
      die "unsupported option: $1"
      ;;
  esac
done

command -v openssl >/dev/null 2>&1 || die "openssl is required"
validate_dns_name "$server_name"
validate_days "--ca-days" "$ca_days"
validate_days "--server-days" "$server_days"

dns_names=("$server_name")
if [[ ${extra_dns_names[0]+configured} == "configured" ]]; then
  for candidate in "${extra_dns_names[@]}"; do
    validate_dns_name "$candidate"
    duplicate=false
    for existing in "${dns_names[@]}"; do
      if [[ "$candidate" == "$existing" ]]; then
        duplicate=true
        break
      fi
    done
    $duplicate || dns_names+=("$candidate")
  done
fi

if [[ ${ip_addresses[0]+configured} != "configured" ]]; then
  ip_addresses=("127.0.0.1")
fi
for address in "${ip_addresses[@]}"; do
  validate_ip_address "$address"
done

mkdir -p -- "$output_dir"
chmod 700 "$output_dir"
output_dir="$(cd -- "$output_dir" && pwd -P)"

generated_files=(
  server-ca.crt
  server-ca.key
  server.crt
  server.key
  server-fullchain.crt
  agent-client-ca.crt
  agent-client-ca.key
)

if ! $force; then
  for name in "${generated_files[@]}"; do
    [[ ! -e "$output_dir/$name" ]] || die "$output_dir/$name already exists; use --force to replace the PKI set"
  done
fi

temporary_dir="$(mktemp -d "${TMPDIR:-/tmp}/vogo-agent-pki.XXXXXX")"
cleanup() {
  rm -rf -- "$temporary_dir"
}
trap cleanup EXIT

cat >"$temporary_dir/ca.cnf" <<'EOF'
[req]
prompt = no
distinguished_name = distinguished_name
x509_extensions = v3_ca

[distinguished_name]
CN = Vogo Gateway Root CA
O = Vogo

[v3_ca]
basicConstraints = critical, CA:true, pathlen:0
keyUsage = critical, keyCertSign, cRLSign
subjectKeyIdentifier = hash
authorityKeyIdentifier = keyid:always, issuer
EOF

cat >"$temporary_dir/agent-client-ca.cnf" <<'EOF'
[req]
prompt = no
distinguished_name = distinguished_name
x509_extensions = v3_ca

[distinguished_name]
CN = Vogo Agent Client CA
O = Vogo

[v3_ca]
basicConstraints = critical, CA:true, pathlen:0
keyUsage = critical, keyCertSign, cRLSign
subjectKeyIdentifier = hash
authorityKeyIdentifier = keyid:always, issuer
EOF

cat >"$temporary_dir/server.cnf" <<EOF
[req]
prompt = no
distinguished_name = distinguished_name
req_extensions = request_extensions

[distinguished_name]
CN = $server_name
O = Vogo

[request_extensions]
subjectAltName = @alternative_names

[v3_server]
basicConstraints = critical, CA:false
keyUsage = critical, digitalSignature
extendedKeyUsage = serverAuth
subjectKeyIdentifier = hash
authorityKeyIdentifier = keyid, issuer
subjectAltName = @alternative_names

[alternative_names]
EOF

index=1
for name in "${dns_names[@]}"; do
  printf 'DNS.%d = %s\n' "$index" "$name" >>"$temporary_dir/server.cnf"
  ((index += 1))
done
index=1
for address in "${ip_addresses[@]}"; do
  printf 'IP.%d = %s\n' "$index" "$address" >>"$temporary_dir/server.cnf"
  ((index += 1))
done

openssl ecparam -name prime256v1 -genkey -noout -out "$temporary_dir/server-ca.key"
openssl req -new -x509 -sha256 \
  -key "$temporary_dir/server-ca.key" \
  -days "$ca_days" \
  -config "$temporary_dir/ca.cnf" \
  -extensions v3_ca \
  -out "$temporary_dir/server-ca.crt"

openssl ecparam -name prime256v1 -genkey -noout -out "$temporary_dir/server.key"
openssl req -new -sha256 \
  -key "$temporary_dir/server.key" \
  -config "$temporary_dir/server.cnf" \
  -out "$temporary_dir/server.csr"
openssl x509 -req -sha256 \
  -in "$temporary_dir/server.csr" \
  -CA "$temporary_dir/server-ca.crt" \
  -CAkey "$temporary_dir/server-ca.key" \
  -CAcreateserial \
  -days "$server_days" \
  -extfile "$temporary_dir/server.cnf" \
  -extensions v3_server \
  -out "$temporary_dir/server.crt"
cat "$temporary_dir/server.crt" "$temporary_dir/server-ca.crt" >"$temporary_dir/server-fullchain.crt"

openssl ecparam -name prime256v1 -genkey -noout -out "$temporary_dir/agent-client-ca.key"
openssl req -new -x509 -sha256 \
  -key "$temporary_dir/agent-client-ca.key" \
  -days "$ca_days" \
  -config "$temporary_dir/agent-client-ca.cnf" \
  -extensions v3_ca \
  -out "$temporary_dir/agent-client-ca.crt"

openssl verify -CAfile "$temporary_dir/server-ca.crt" "$temporary_dir/server.crt" >/dev/null
openssl verify -CAfile "$temporary_dir/agent-client-ca.crt" "$temporary_dir/agent-client-ca.crt" >/dev/null
openssl ec -in "$temporary_dir/server-ca.key" -noout >/dev/null
openssl ec -in "$temporary_dir/server.key" -noout >/dev/null
openssl ec -in "$temporary_dir/agent-client-ca.key" -noout >/dev/null

for name in server-ca.key server.key agent-client-ca.key; do
  cp -f -- "$temporary_dir/$name" "$output_dir/$name"
  chmod 600 "$output_dir/$name"
done
for name in server-ca.crt server.crt server-fullchain.crt agent-client-ca.crt; do
  cp -f -- "$temporary_dir/$name" "$output_dir/$name"
  chmod 644 "$output_dir/$name"
done

cat <<EOF
Vogo Agent PKI generated in: $output_dir

Server configuration:
  agentManager.tls.certFile: "$output_dir/server-fullchain.crt"
  agentManager.tls.keyFile:  "$output_dir/server.key"

Agent template build inputs:
  VOGO_AGENT_SERVER_CA:      "$output_dir/server-ca.crt"
  base server.tls.serverName: "$server_name"

Agent UI client CA certificate:
  certificate PEM file:     "$output_dir/agent-client-ca.crt"
  private key PEM file:     "$output_dir/agent-client-ca.key"

Keep all *.key files private. The Agent client CA key is imported through the
Agent Configuration UI and encrypted by Server before database storage.
Agent leaf certificates are generated only by the automatic enrollment flow.
EOF
