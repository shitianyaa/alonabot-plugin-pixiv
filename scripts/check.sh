#!/bin/sh
# 提交前的全部检查。CI 用 --fast 检查格式、依赖方向和静态错误。
set -eu
cd "$(dirname "$0")/.."

unformatted=$(gofmt -l .)
if [ -n "$unformatted" ]; then
  echo "以下文件需要运行 gofmt -w："
  echo "$unformatted"
  exit 1
fi
sh scripts/layers.sh
go vet ./...
if [ "${1:-}" = "--fast" ]; then
  exit 0
fi

go mod verify
go mod tidy -diff
sh scripts/test.sh -count=1
sh scripts/alonabot.sh check .
