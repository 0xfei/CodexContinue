#!/bin/sh
# Build only local-relay fixtures into an empty staging directory.
set -eu
cd "$(dirname "$0")/../.."
dest=${1:?Pass a new directory outside the source tree}
mkdir -m 700 "$dest"
export GOOS=linux GOARCH=${GOARCH:-amd64} CGO_ENABLED=0 GOWORK=off GOFLAGS=''
go vet -mod=readonly -tags localtest ./linux
go build -mod=readonly -buildvcs=false -trimpath -ldflags='-s -w' -tags localtest -o "$dest/codetinue-host" ./pilot/live/mac
go build -mod=readonly -buildvcs=false -trimpath -ldflags='-s -w' -o "$dest/codetinue" ./linux
go test -mod=readonly -c -trimpath -ldflags='-s -w' -tags localtest -o "$dest/check" ./linux
cp linux/tests/lab.py "$dest/lab.py"
cp linux/tests/shared.py "$dest/shared.py"
