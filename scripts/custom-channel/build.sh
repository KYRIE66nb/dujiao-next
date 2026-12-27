#!/usr/bin/env bash
set -euo pipefail
release=${1:?usage: build.sh v1.6.2+custom.2 output-directory}
output=${2:?missing output directory}
[[ $release =~ ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\+custom\.[1-9][0-9]*$ ]]
mkdir -p "$output"
output=$(cd "$output" && pwd)
cd "$(dirname "$0")/../.."
test ! -e internal/web/dist
test ! -e frontend/admin/dist
test ! -e frontend/user/dist
test ! -e "$output/image.tar.gz"
test ! -e "$output/dujiao-next"
clean_build() {
  for path in internal/web/dist frontend/admin/dist frontend/user/dist; do
    if [[ -d $path && ! -L $path ]]; then
      find "$path" -depth -delete
    fi
  done
}
trap clean_build EXIT
go vet ./...
go test ./...
for app in admin user; do
  (
    cd "frontend/$app"
    test "$(pnpm --version)" = 10.34.3
    pnpm install --frozen-lockfile
    pnpm run test
    if [[ $app == admin ]]; then pnpm run build:fullstack; else pnpm run build; fi
  )
done
mkdir -p internal/web/dist
cp -R frontend/admin/dist internal/web/dist/admin
cp -R frontend/user/dist internal/web/dist/user
bash scripts/custom-channel/package.sh "$release" "$output"
