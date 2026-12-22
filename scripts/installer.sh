#!/bin/sh
# Prints an install.sh that carries the digests of one release.
set -eu

usage='usage: installer.sh <vX.Y.Z> <checksums.txt> <install.sh>'
tag=${1:?$usage}
sums=${2:?$usage}
script=${3:?$usage}

fail() {
	printf 'installer.sh: %s\n' "$*" >&2
	exit 1
}

printf '%s\n' "$tag" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$' || fail "$tag is not a version like v1.2.3"
[ "$(grep -c '^# BEGIN PINNED$' "$script")" = 1 ] && [ "$(grep -c '^# END PINNED$' "$script")" = 1 ] ||
	fail "$script needs one BEGIN PINNED and one END PINNED"

lines=''
for platform in darwin_amd64 darwin_arm64 linux_amd64 linux_arm64; do
	name=dcode_${tag#v}_$platform.tar.gz
	digest=$(awk -v name="$name" '$2 == name { print $1; exit }' "$sums")
	[ -n "$digest" ] || fail "$sums has nothing about $name"
	printf '%s\n' "$digest" | grep -Eq '^[0-9a-f]{64}$' || fail "what $sums has for $name is not a digest"
	lines="$lines$digest  $name
"
done

sed '/^# BEGIN PINNED$/q' "$script"
printf "pinned_version='%s'\npinned_sums='%s'\n" "$tag" "$lines"
sed -n '/^# END PINNED$/,$p' "$script"
