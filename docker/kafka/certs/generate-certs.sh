#!/usr/bin/env bash
# 生成 tls、mtls 两套环境用的本机测试证书（PEM），只需要 openssl。重复运行会换掉整套证书，
# 换完重启正在用它的 Kafka，并让客户端改信新的 CA。生成的文件不进 Git。
set -euo pipefail
umask 077
cd "$(dirname "${BASH_SOURCE[0]}")"

readonly CA_DAYS=3650
# macOS 不接受有效期超过 825 天的服务端证书，到期重新生成。
readonly LEAF_DAYS=825
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

# Kafka 只认 PKCS#8 私钥，genpkey 在 OpenSSL 和 macOS 自带的 LibreSSL 上都输出这种格式。
new_key() { openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -out "$1" 2>/dev/null; }

# issue <名称> <CN> <扩展>：用 CA 签发一张证书。
issue() {
  new_key "$work/$1.key"
  openssl req -new -key "$work/$1.key" -subj "/CN=$2" -out "$work/$1.csr"
  printf '%s\n' "$3" >"$work/$1.ext"
  openssl x509 -req -in "$work/$1.csr" -CA "$work/ca.crt" -CAkey "$work/ca.key" -CAcreateserial \
    -days "$LEAF_DAYS" -sha256 -extfile "$work/$1.ext" -out "$work/$1.crt" 2>/dev/null
}

new_key "$work/ca.key"
openssl req -new -key "$work/ca.key" -subj '/CN=vogo-kafka-local-ca' -out "$work/ca.csr"
printf '%s\n' 'basicConstraints=critical,CA:TRUE' 'keyUsage=critical,keyCertSign,cRLSign' >"$work/ca.ext"
openssl x509 -req -in "$work/ca.csr" -signkey "$work/ca.key" -days "$CA_DAYS" -sha256 \
  -extfile "$work/ca.ext" -out "$work/ca.crt" 2>/dev/null

issue server kafka $'subjectAltName=DNS:localhost,DNS:kafka,IP:127.0.0.1\nextendedKeyUsage=serverAuth'
issue client vogo 'extendedKeyUsage=clientAuth'

# CA 私钥随临时目录删除，不落盘。容器里的 Kafka 以 uid 1001 运行，挂载的文件要能被它读到。
cat "$work/server.crt" "$work/ca.crt" >kafka.keystore.pem
cp "$work/server.key" kafka.keystore.key
cp "$work/ca.crt" kafka.truststore.pem
cp "$work/client.crt" client.crt
cp "$work/client.key" client.key
cat "$work/client.key" "$work/client.crt" "$work/ca.crt" >client.keystore.pem
chmod 644 ./*.pem ./*.key ./*.crt

echo "Kafka 测试证书已生成：$PWD"
