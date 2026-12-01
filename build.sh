#!/bin/bash
# 万年历飞牛版一键构建：Go 静态二进制(x86 + ARM64) -> fnpack 打双架构 fpk
# 产物：wannianli.fpk (x86)、wannianli-arm.fpk (ARM)
set -e
cd "$(dirname "$0")"
GO=${GO:-$HOME/go-tool/go/bin/go}
FNPACK=${FNPACK:-$HOME/workspace/tools/fnpack}
echo "== build Go binary (x86) =="
cd src && CGO_ENABLED=0 "$GO" build -trimpath -o ../package/app/bin/wannianli . && cd ..
chmod +x package/app/bin/wannianli
echo "== build Go binary (ARM64) =="
cd src && CGO_ENABLED=0 GOOS=linux GOARCH=arm64 "$GO" build -trimpath -o ../package-arm/app/bin/wannianli . && cd ..
chmod +x package-arm/app/bin/wannianli
echo "== sync ARM package from x86 package (scripts/config, keep ARM binary + manifest) =="
rsync -a --delete --exclude '/app/bin/wannianli' --exclude '/manifest' --exclude '/wannianli.fpk' package/ package-arm/
sed -i 's/^platform[[:space:]]*= x86$/platform              = arm/' package-arm/manifest
echo "== fnpack build (x86) =="
(cd package && "$FNPACK" build -d .)
echo "== fnpack build (ARM) =="
(cd package-arm && "$FNPACK" build -d .)
cp package/wannianli.fpk ./wannianli.fpk
cp package-arm/wannianli.fpk ./wannianli-arm.fpk
echo "== done: x86 $(ls -la wannianli.fpk | awk '{print $5}') bytes, ARM $(ls -la wannianli-arm.fpk | awk '{print $5}') bytes =="
