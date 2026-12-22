#!/bin/sh
# Makes slate-commerce.zip, which WordPress installs. Pass a version, such as v0.1.0.
set -eu
cd "$(dirname "$0")"

version="${1:-v0.0.0}"
version="${version#v}"
target="$PWD/slate-commerce.zip"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

npm run build
cp -R slate-commerce "$work/slate-commerce"
cp ../../LICENSE "$work/slate-commerce/LICENSE"
cd "$work"

for file in slate-commerce/slate-commerce.php slate-commerce/readme.txt; do
    sed "s/0\.0\.0/$version/" "$file" > stamped
    grep -qF "$version" stamped
    mv stamped "$file"
done

rm -f "$target"
zip -qr "$target" slate-commerce
echo "$target"
