#!/bin/sh
# Build a distributable executable with the update feed for its target.
set -eu
root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root"
target_os=$(go env GOOS)
target_arch=$(go env GOARCH)
feed="https://github.com/D-xuanmo/Clipory/releases/latest/download/update-$target_os-$target_arch.json"
public_key=$(cat packaging/update-public.key)
flags="-s -w -X github.com/egoist/mygo.production=1 -X github.com/egoist/mygo.packageUpdateFeed=$feed -X github.com/egoist/mygo.packageUpdateKey=$public_key"
if [ "$target_os" = windows ]; then
    flags="$flags -H=windowsgui"
fi
CGO_ENABLED=0 go build -trimpath -ldflags "$flags" -o "${1:?output executable required}" ./cmd/clipory
