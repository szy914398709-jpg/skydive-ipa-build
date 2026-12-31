#!/bin/bash
set -euo pipefail
root="$(pwd)"
cd "$(dirname "$0")/Proxy"
case "$(uname -m)" in
 arm64) arch=arm64; sha=fc3e42ad253316ca380b8c79650e5949a2070035240bcba14020400eef19d2b0 ;;
 x86_64) arch=amd64; sha=830cfc7aa9cac957f03908131bee2a0e0e5d5b22f1596e2b5dcdd8740e1ee597 ;;
 *) exit 1 ;;
esac
tmp="$(mktemp -d)"
curl --retry 3 -fsSL "https://dl.google.com/go/go1.27.5.darwin-$arch.tar.gz" -o "$tmp/go.tar.gz"
echo "$sha  $tmp/go.tar.gz" | shasum -a 256 -c -
tar -xzf "$tmp/go.tar.gz" -C "$tmp"
export GOROOT="$tmp/go" PATH="$tmp/go/bin:$PATH" GOTOOLCHAIN=local
go version
go mod download
go mod verify
go test -mod=readonly -v .
export GOOS=ios GOARCH=arm64 CGO_ENABLED=1
export CC="$(xcrun --sdk iphoneos -f clang)"
export CGO_CFLAGS="-isysroot $(xcrun --sdk iphoneos --show-sdk-path) -arch arm64 -miphoneos-version-min=27.0"
export CGO_LDFLAGS="$CGO_CFLAGS"
mkdir -p "$root/.build"
go build -mod=readonly -trimpath -buildmode=c-archive -ldflags="-s -w" -o "$root/.build/libSkydiveProxy.a" .
go list -deps -mod=readonly -f '{{if .Module}}{{.Module.Path}} {{.Module.Version}} {{.Module.Dir}}{{end}}' . | sort -u > "$tmp/modules"
python3 ../notices.py "$tmp/modules" "$root/THIRD_PARTY_NOTICES.md" "$GOROOT"
git diff --exit-code -- go.mod go.sum
