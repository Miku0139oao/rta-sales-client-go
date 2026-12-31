#!/usr/bin/env bash
# Build the MyGo native desktop app for the current OS into release/.
# Windows users should run scripts/build-desktop.ps1 instead (signing + portable exe).
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
release="$root/release"
goos="${GOOS:-$(go env GOOS)}"
goarch="${GOARCH:-$(go env GOARCH)}"

if ! command -v go >/dev/null; then
  echo "Go is not on PATH" >&2
  exit 1
fi

version="$(sed -n 's/.*"version"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "$root/mygo.json" | head -n 1)"
if [ -z "$version" ]; then
  echo "cannot read productVersion from mygo.json" >&2
  exit 1
fi

mkdir -p "$release"
(
  cd "$root"
  MYGO_LDFLAGS="-X github.com/Miku0139oao/rta-sales-client-go/internal/buildinfo.Version=$version" \
    go tool mygo build -platform "${goos}/${goarch}" -skip-installer -version "$version"
)

built="$root/build/${goos}-${goarch}/RTA-Excel-Filler"
if [ "$goos" = windows ]; then
  built="${built}.exe"
fi
if [ ! -f "$built" ]; then
  echo "go tool mygo build did not produce $built" >&2
  exit 1
fi

name="RTA-Excel-Filler-${goos}-${goarch}"
out="$release/$name"
if [ "$goos" = windows ]; then
  out="${out}.exe"
fi
cp "$built" "$out"

(
  cd "$release"
  if command -v sha256sum >/dev/null; then
    sha256sum "$(basename "$out")" > SHA256SUMS.txt
  else
    shasum -a 256 "$(basename "$out")" > SHA256SUMS.txt
  fi
)

echo "Desktop artifact written to $out"
