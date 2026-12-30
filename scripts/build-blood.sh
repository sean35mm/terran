#!/bin/sh
set -eu

cd "$(dirname "$0")/../blood"
case "$#:$*" in
    0:) ;;
    1:x86_64-apple-macos) set -- --target "$1" ;;
    *) echo 'usage: sh scripts/build-blood.sh [x86_64-apple-macos]' >&2; exit 2 ;;
esac
mkdir -p ../bin
blood check
blood lint
blood test
blood build native.main --release "$@" -o ../bin/terran
blood build native.server.main --release "$@" -o ../bin/terran-mcp
