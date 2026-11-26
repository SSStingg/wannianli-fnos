#!/bin/bash
# 万年历飞牛版一键构建：Go 静态二进制 -> package/app/bin -> fnpack 打 fpk
set -e
cd "$(dirname "$0")"
GO=${GO:-$HOME/go-tool/go/bin/go}
FNPACK=${FNPACK:-$HOME/workspace/tools/fnpack}
echo "== build Go binary =="
cd src && CGO_ENABLED=0 "$GO" build -trimpath -o ../package/app/bin/wannianli . && cd ..
chmod +x package/app/bin/wannianli
echo "== binary: $(ls -la package/app/bin/wannianli | awk '{print $5}') bytes, sha256: $(sha256sum package/app/bin/wannianli | cut -d' ' -f1 | head -c 16)..."
echo "== fnpack build =="
"$FNPACK" build -d package
echo "== done: $(ls -la wannianli.fpk | awk '{print $5}') bytes =="
