#!/usr/bin/env bash
set -euo pipefail
release=${1:?usage: package.sh v1.6.2+custom.2 output-directory}
output=${2:?missing output directory}
[[ $release =~ ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\+custom\.[1-9][0-9]*$ ]]
mkdir -p "$output"
output=$(cd "$output" && pwd)
cd "$(dirname "$0")/../.."
test ! -e "$output/image.tar.gz"
test ! -e "$output/dujiao-next"
tag="localhost/dujiao-next:${release#v}"
tag=${tag/+/-}
grep -q __DJ_ADMIN_BASE__ internal/web/dist/admin/index.html
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -tags release,fullstack \
  -ldflags="-s -w -X github.com/dujiao-next/internal/version.Version=$release -X github.com/dujiao-next/internal/version.BuildType=custom" \
  -o "$output/dujiao-next" ./cmd/server
docker buildx build --platform linux/amd64 --network none --provenance=false --load \
  --build-arg "APP_VERSION=$release" -t "$tag" -f scripts/custom-channel/Dockerfile "$output"
docker image save "$tag" | gzip -1 > "$output/image.tar.gz"
docker image inspect "$tag" --format '{{.Id}}' > "$output/image.id"
echo "$release" > "$output/version"
