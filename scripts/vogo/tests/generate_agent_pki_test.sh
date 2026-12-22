#!/usr/bin/env bash

set -euo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd -- "$SCRIPT_DIR/../../.." && pwd)"
PKI_SCRIPT="$REPO_ROOT/scripts/vogo/generate-agent-pki.sh"

fail() {
  printf 'FAIL: %s\n' "$1" >&2
  exit 1
}

assert_contains() {
  local haystack="$1"
  local needle="$2"
  [[ "$haystack" == *"$needle"* ]] || fail "expected output to contain: $needle"
}

file_mode() {
  local path="$1"
  stat -f '%Lp' "$path" 2>/dev/null || stat -c '%a' "$path"
}

[[ -x "$PKI_SCRIPT" ]] || fail "Agent PKI generator is missing or not executable"
bash -n "$PKI_SCRIPT"
command -v openssl >/dev/null 2>&1 || fail "openssl is required"

fixture_root="$(mktemp -d "${TMPDIR:-/tmp}/vogo-agent-pki-test.XXXXXX")"
cleanup() {
  rm -rf -- "$fixture_root"
}
trap cleanup EXIT

output_dir="$fixture_root/pki with spaces"
output="$($PKI_SCRIPT \
  --out-dir "$output_dir" \
  --server-name gateway.example.test \
  --dns agent-gateway.example.test \
  --ip 192.0.2.10 \
  --ca-days 30 \
  --server-days 7)"

for name in server-ca.crt server-ca.key server.crt server.key server-fullchain.crt agent-client-ca.crt agent-client-ca.key; do
  [[ -f "$output_dir/$name" ]] || fail "missing generated file: $name"
done
[[ ! -e "$output_dir/agent-client.crt" ]] || fail "Agent leaf certificates must be issued by Server enrollment"
[[ "$(file_mode "$output_dir")" == "700" ]] || fail "PKI output directory must use mode 0700"
for name in server-ca.key server.key agent-client-ca.key; do
  [[ "$(file_mode "$output_dir/$name")" == "600" ]] || fail "$name must use mode 0600"
done
for name in server-ca.crt server.crt server-fullchain.crt agent-client-ca.crt; do
  [[ "$(file_mode "$output_dir/$name")" == "644" ]] || fail "$name must use mode 0644"
done

openssl verify -CAfile "$output_dir/server-ca.crt" "$output_dir/server.crt" >/dev/null
openssl verify -CAfile "$output_dir/agent-client-ca.crt" "$output_dir/agent-client-ca.crt" >/dev/null
openssl ec -in "$output_dir/server-ca.key" -noout >/dev/null
openssl ec -in "$output_dir/server.key" -noout >/dev/null
openssl ec -in "$output_dir/agent-client-ca.key" -noout >/dev/null

server_text="$(openssl x509 -in "$output_dir/server.crt" -noout -text)"
assert_contains "$server_text" "CA:FALSE"
assert_contains "$server_text" "TLS Web Server Authentication"
assert_contains "$server_text" "DNS:gateway.example.test"
assert_contains "$server_text" "DNS:agent-gateway.example.test"
assert_contains "$server_text" "IP Address:192.0.2.10"

client_ca_text="$(openssl x509 -in "$output_dir/agent-client-ca.crt" -noout -text)"
assert_contains "$client_ca_text" "CA:TRUE"
assert_contains "$client_ca_text" "Certificate Sign"

certificate_count="$(grep -c -- 'BEGIN CERTIFICATE' "$output_dir/server-fullchain.crt")"
[[ "$certificate_count" == "2" ]] || fail "server full chain must contain leaf and CA certificates"

assert_contains "$output" "agentManager.tls.certFile"
assert_contains "$output" "Agent UI client CA certificate"
[[ "$output" != *"BEGIN PRIVATE KEY"* ]] || fail "script output must not print private key material"

if "$PKI_SCRIPT" --out-dir "$output_dir" >/dev/null 2>&1; then
  fail "generator must not overwrite existing keys without --force"
fi

"$PKI_SCRIPT" --out-dir "$output_dir" --server-name gateway.example.test --force >/dev/null

if "$PKI_SCRIPT" --out-dir "$fixture_root/invalid" --server-days 0 >/dev/null 2>&1; then
  fail "invalid certificate validity must be rejected"
fi

printf 'PASS: scripts/vogo/generate-agent-pki.sh contract\n'
