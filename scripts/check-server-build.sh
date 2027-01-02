#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."

go test -count=1 ./...
go test -tags server -count=1 ./...

deps_file="$(mktemp /tmp/opencode-server-deps.XXXXXX)"
trap 'rm -f "$deps_file"' EXIT
go list -tags server -deps -f '{{if not .Standard}}{{.ImportPath}}{{end}}' . > "$deps_file"
if grep -q 'github.com/wailsapp/wails' "$deps_file"; then
  echo "server build unexpectedly depends on Wails" >&2
  exit 1
fi
if grep -q '^github.com/egoist/mygo' "$deps_file"; then
  echo "server build unexpectedly depends on MyGo" >&2
  exit 1
fi
if grep -q '^anyzone/internal/desktopui$' "$deps_file"; then
  echo "server build unexpectedly depends on desktop UI package" >&2
  exit 1
fi
if grep -q '^anyzone/internal/core/assets$' "$deps_file"; then
  echo "server build unexpectedly depends on desktop assets package" >&2
  exit 1
fi

mkdir -p /tmp/opencode
server_bin=/tmp/opencode/anyzone-server-check
CGO_ENABLED=0 go build -tags server -mod=readonly -trimpath -ldflags="-s -w" -o "$server_bin" .

if readelf -l "$server_bin" | grep -q 'INTERP'; then
  echo "server binary must not contain an INTERP program header" >&2
  exit 1
fi
if readelf -d "$server_bin" 2>/dev/null | grep -q '(NEEDED)'; then
  echo "server binary must not have dynamic NEEDED entries" >&2
  exit 1
fi
if ! file "$server_bin" | grep -q 'statically linked'; then
  echo "server binary is not statically linked" >&2
  exit 1
fi

desktop_deps_file="$(mktemp /tmp/opencode-desktop-deps.XXXXXX)"
trap 'rm -f "$deps_file" "$desktop_deps_file"' EXIT
go list -deps . > "$desktop_deps_file"
if ! grep -q '^github.com/egoist/mygo$' "$desktop_deps_file"; then
  echo "desktop build is missing MyGo dependency" >&2
  exit 1
fi
if ! grep -q '^anyzone/internal/desktopui$' "$desktop_deps_file"; then
  echo "desktop build is missing native desktop UI package" >&2
  exit 1
fi
if grep -q 'github.com/wailsapp/wails' "$desktop_deps_file"; then
  echo "desktop build still depends on Wails" >&2
  exit 1
fi

echo "server build check passed: $server_bin"
