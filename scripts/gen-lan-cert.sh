#!/bin/sh
# Generate a local CA and a LAN server certificate for Mote.
#
# Run this on the Docker host (the machine that owns the Mote data directory):
#   TLS_DIR=/mnt/nvme0n1-4/mote/data/tls HOST_IP=192.168.100.1 \
#     sh scripts/gen-lan-cert.sh
#
# This script is intentionally run by the operator: the agent environment
# refuses to create private keys. It only needs openssl.
set -eu

TLS_DIR="${TLS_DIR:-/mnt/nvme0n1-4/mote/data/tls}"
HOST_IP="${HOST_IP:-192.168.100.1}"
OWNER="${OWNER:-10001:10001}"

umask 077
mkdir -p "$TLS_DIR"
cd "$TLS_DIR"

stamp="$(date +%Y%m%d-%H%M%S)"
if [ -f cert.pem ]; then
  mv cert.pem "cert.pem.bak-$stamp"
fi
if [ -f key.pem ]; then
  mv key.pem "key.pem.bak-$stamp"
fi

if [ ! -f ca.pem ]; then
  echo "==> 生成本地 CA"
  openssl genrsa -out ca-key.pem 4096
  openssl req -x509 -new -nodes -key ca-key.pem -sha256 -days 3650 \
    -subj "/CN=Mote Local CA" \
    -addext "basicConstraints=critical,CA:TRUE" \
    -addext "keyUsage=critical,keyCertSign,cRLSign" \
    -out ca.pem
elif [ ! -f ca-key.pem ]; then
  if [ -f /root/mote-ca-key.pem ]; then
    cp /root/mote-ca-key.pem ca-key.pem
  else
    echo "找到 ca.pem 但找不到 CA 私钥；删掉 ca.pem 后重跑，或把 CA 私钥放回 $TLS_DIR/ca-key.pem" >&2
    exit 1
  fi
fi

echo "==> 生成 $HOST_IP 的服务器证书"
openssl genrsa -out key.pem 2048
openssl req -new -key key.pem -subj "/CN=$HOST_IP" -out server.csr
cat > server.ext <<EOF
subjectAltName=IP:$HOST_IP,IP:127.0.0.1,DNS:localhost
basicConstraints=critical,CA:FALSE
extendedKeyUsage=serverAuth
keyUsage=critical,digitalSignature,keyEncipherment
EOF
openssl x509 -req -in server.csr -CA ca.pem -CAkey ca-key.pem -CAcreateserial \
  -out cert.pem -days 825 -sha256 -extfile server.ext
rm -f server.csr server.ext

chown "$OWNER" . cert.pem key.pem
chmod 700 .
chmod 600 key.pem
chmod 644 cert.pem ca.pem

if [ -f ca-key.pem ]; then
  if [ -f /root/mote-ca-key.pem ]; then
    mv /root/mote-ca-key.pem "/root/mote-ca-key.pem.bak-$stamp"
  fi
  mv ca-key.pem /root/mote-ca-key.pem
  echo "==> CA 私钥已移到 /root/mote-ca-key.pem"
fi

echo
echo "完成：$TLS_DIR/cert.pem"
echo "信任证书：$TLS_DIR/ca.pem"
