#!/bin/sh
# Cross-compiles release archives of the quotes dashboard into dist/:
#
#   quotes-VERSION-linux-amd64.tar.gz
#   quotes-VERSION-macos-arm64.tar.gz
#   quotes-VERSION-windows-amd64.zip
#   quotes-VERSION-checksums.txt
#
# VERSION is the first argument, or else `git describe --tags --dirty`.
# The binaries are pure Go (CGO_ENABLED=0), so no C cross compilers are needed.
#
# To publish them as a GitHub release (needs the gh CLI):
#
#   git tag v1.0.0 && git push origin v1.0.0
#   ./build.sh v1.0.0
#   gh release create v1.0.0 dist/* --generate-notes
set -eu

cd "$(dirname "$0")"
version=${1:-$(git describe --tags --always --dirty)}
targets="linux/amd64 darwin/arm64 windows/amd64"

rm -rf dist
mkdir -p dist

for target in $targets; do
	goos=${target%/*}
	goarch=${target#*/}
	os=$goos
	[ "$goos" = darwin ] && os=macos
	name=quotes-$version-$os-$goarch
	exe=quotes
	[ "$goos" = windows ] && exe=quotes.exe

	echo "building $name"
	stage=dist/$name
	mkdir -p "$stage"
	CGO_ENABLED=0 GOOS=$goos GOARCH=$goarch go build -trimpath \
		-ldflags "-s -w -X main.version=$version" -o "$stage/$exe" ./cmd/quotes
	cp README.md LICENSE "$stage/"

	if [ "$goos" = windows ]; then
		if command -v zip >/dev/null; then
			(cd dist && zip -qr "$name.zip" "$name")
		else
			(cd dist && python3 -m zipfile -c "$name.zip" "$name")
		fi
	else
		tar -C dist -czf "dist/$name.tar.gz" "$name"
	fi
	rm -rf "$stage"
done

(cd dist && sha256sum quotes-* > "quotes-$version-checksums.txt")
echo "release archives in dist/:"
ls -l dist
