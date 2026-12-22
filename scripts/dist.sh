#!/bin/sh
# Builds the archives of a release and their checksums in dist/.
set -eu

tag=${1:?usage: dist.sh <vX.Y.Z>}
version=${tag#v}
module=github.com/aguinelo/dcode/internal/version
commit=$(git rev-parse --short HEAD)
date=$(TZ=UTC git log -1 --format=%cd --date=format-local:%Y-%m-%d)

rm -rf dist
mkdir dist
for platform in darwin_amd64 darwin_arm64 linux_amd64 linux_arm64; do
	CGO_ENABLED=0 GOOS=${platform%_*} GOARCH=${platform#*_} ${GO:-go} build -trimpath \
		-ldflags "-s -w -X $module.Version=$version -X $module.Commit=$commit -X $module.Date=$date" \
		-o dist/dcode ./cmd/dcode
	tar -czf "dist/dcode_${version}_$platform.tar.gz" -C dist dcode -C .. LICENSE README.md
	rm dist/dcode
done
cd dist
if command -v sha256sum >/dev/null; then sha256sum ./*.tar.gz; else shasum -a 256 ./*.tar.gz; fi |
	sed 's, \./, ,' >checksums.txt
