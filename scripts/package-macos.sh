#!/bin/sh
set -eu

# Package an existing Mac build, or compile the current checkout.
root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root"
identity=
if [ "${1:-}" = "--identity" ]; then
    identity=${2:?missing signing identity}
    shift 2
else
    identity=$(security find-identity -v -p codesigning | awk '/"Apple Development:/{print $2;exit}')
fi
if [ -z "$identity" ]; then
    echo "No Apple Development identity available. For a local ad-hoc build use --identity -." >&2
    exit 1
fi
if [ "$#" -gt 1 ]; then echo "Usage: $0 [--identity SIGNER] [mach-o-executable]" >&2; exit 2; fi
mkdir -p dist
scratch=$(mktemp -d "$root/dist/.clipory-build.XXXXXX")
app="$scratch/Clipory.app"
trap 'rm -rf "$scratch"' EXIT
binary=${1:-"$scratch/clipory"}
if [ "$#" -eq 0 ]; then
    CGO_ENABLED=0 go build -o "$binary" ./cmd/clipory
fi
if ! file -b "$binary" | grep -q 'Mach-O.*executable'; then
    echo "Expected a macOS executable: $binary" >&2
    exit 1
fi

icons="$scratch/Clipory.iconset"
mkdir -p "$icons"
for size in 16 32 128 256 512; do
    for scale in 1 2; do
        pixels=$((size * scale))
        name="icon_${size}x${size}"
        if [ "$scale" -eq 2 ]; then name="$name@2x"; fi
        sips -z "$pixels" "$pixels" assets/Clipory-Logo.png --out "$icons/$name.png" >/dev/null
    done
done
iconutil -c icns "$icons" -o "$scratch/Clipory.icns"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
install -m 755 "$binary" "$app/Contents/MacOS/Clipory"
install -m 644 "$scratch/Clipory.icns" "$app/Contents/Resources/Clipory.icns"
install -m 644 packaging/macos/Info.plist "$app/Contents/Info.plist"
version=$(cat cmd/clipory/VERSION)
plutil -insert CFBundleShortVersionString -string "$version" "$app/Contents/Info.plist"
plutil -insert CFBundleVersion -string "$version" "$app/Contents/Info.plist"
codesign --force --sign "$identity" "$app"
codesign --verify --strict "$app"
arch=$(lipo -archs "$binary" | tr ' ' '-')
name="Clipory-$version-macOS-$arch-local"
dest="$root/dist/$name"
mkdir -p "$dest"
ditto -c -k --keepParent --sequesterRsrc "$app" "$scratch/$name.zip"
if [ -e "$dest/Clipory.app" ]; then mv "$dest/Clipory.app" "$scratch/previous.app"; fi
if ! mv "$app" "$dest/Clipory.app"; then
    if [ -e "$scratch/previous.app" ]; then mv "$scratch/previous.app" "$dest/Clipory.app"; fi
    exit 1
fi
mv -f "$scratch/$name.zip" "$root/dist/$name.zip"
echo "$dest/Clipory.app"
echo "$root/dist/$name.zip"
