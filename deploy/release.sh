#!/usr/bin/env bash
# Makes one package per module that a server can run without Go or Node:
#   deploy/release.sh [module...] [--arch amd64,arm64] [--version 1.0.0] [--out release] [--sample] [--skip-web]
# A module is a folder in configs/, so a new one needs nothing here. --sample adds its sample data, for a trial server.
# A folder with the demo switched on is a sample shop: its company, logo and pictures stay out of the package. Any other
# folder is a client's own and goes in whole, with the logo and icons in its public/.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."
export GOFLAGS="${GOFLAGS:--p=2} -buildvcs=false"

modules=() archs=amd64 version='' out=release sample='' web=1
while [ $# -gt 0 ]; do
  case $1 in
    --arch) archs=$2; shift 2 ;;
    --version) version=$2; shift 2 ;;
    --out) out=$2; shift 2 ;;
    --sample) sample=1; shift ;;
    --skip-web) web=''; shift ;;
    -*) sed -n '2,4p' deploy/release.sh >&2; exit 2 ;;
    *) modules+=("$1"); shift ;;
  esac
done
[ ${#modules[@]} -gt 0 ] || for f in configs/*/config.json; do modules+=("$(basename "$(dirname "$f")")"); done
for m in "${modules[@]}"; do [ -f "configs/$m/config.json" ] || { echo "không có configs/$m/config.json" >&2; exit 1; }; done
if [ -z "$version" ]; then
  version=$(TZ=UTC git log -1 --date=format-local:%Y.%m.%d --format=%cd-%h)
  [ -z "$(git status --porcelain)" ] || version=$version-dirty
fi
[[ $version =~ ^[A-Za-z0-9][A-Za-z0-9._-]*$ ]] || { echo "phiên bản không đúng: $version" >&2; exit 1; }

if [ -n "$web" ]; then
  [ -d web/node_modules ] || (cd web && npm ci --no-fund --no-audit)
  go run ./cmd/gentypes
  (cd web && npm run build)
fi
[ -f web/dist/index.html ] || { echo 'web/dist trống, bỏ --skip-web' >&2; exit 1; }

mkdir -p "$out"; out=$(cd "$out" && pwd -P)
work=$(mktemp -d "$out/.work.XXXXXX"); trap 'rm -rf "${work:?}"' EXIT
build() { CGO_ENABLED=0 GOOS=linux GOARCH=$1 go build -trimpath -ldflags="-s -w -X $(go list -m)/internal/platform/config.Version=$version" -o "$work/flint-$1" ./cmd/flint; }
here=$(go env GOHOSTARCH); build "$here" # makes the clean configurations, whatever the package is for
for arch in ${archs//,/ }; do
  [ "$arch" = "$here" ] || build "$arch"
  for m in "${modules[@]}"; do
    name=flint-$m-$version-linux-$arch; p=$work/$name; mkdir -p "$p/docker"
    title=$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["brand"]["name"])' "configs/$m/config.json")
    ln "$work/flint-$arch" "$p/flint"
    keep=(--keep); [ "$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1])).get("demo", {}).get("enabled", False))' "configs/$m/config.json")" = False ] || keep=()
    FLINT_CONFIG=configs/$m/config.json "$work/flint-$here" new "$work/clean-$m-$arch" --name "$title" "${keep[@]}" >/dev/null
    mv "$work/clean-$m-$arch/config.json" "$work/clean-$m-$arch/public" "$p/"
    printf '%s %s %s\n' "$m" "$version" "$arch" >"$p/VERSION"
    printf 'NAME=%s\n' "$title" >"$p/TITLE"
    cp deploy/install.sh deploy/flint-tool.sh LICENSE "$p/"
    cp docs/HUONG-DAN-CAI-DAT.md "$p/HUONG-DAN.md"
    cp deploy/docker/Dockerfile deploy/docker/start.sh "$p/docker/"
    sed -e "s|@MODULE@|$m|g" -e "s|@VERSION@|$version|g" -e "s|@TITLE@|$title|g" -e "s|@COOKIE@|${m//-/_}|g" deploy/docker/compose.yaml >"$p/docker/compose.yaml"
    if [ -n "$sample" ]; then
      mkdir "$p/mau"; cp "configs/$m/demo.json" "$p/mau/"
      [ ! -d "configs/$m/public" ] || cp -R "configs/$m/public" "$p/mau/public"
    fi
    chmod 755 "$p/install.sh" "$p/flint-tool.sh" "$p/docker/start.sh"
    (cd "$p" && find . -type f ! -name SHA256SUMS -printf '%P\0' | sort -z | xargs -0 sha256sum >SHA256SUMS)
    tar -C "$work" --owner=0 --group=0 --sort=name -czf "$out/$name.tar.gz" "$name"
    rm -rf "${p:?}"
    echo "$out/$name.tar.gz"
  done
done
(cd "$out" && sha256sum flint-*-"$version"-linux-*.tar.gz >"SHA256SUMS-$version")
