#!/bin/sh
# Installs dcode from a published release:
#
#   curl -fsSL https://raw.githubusercontent.com/aguinelo/dcode/main/install.sh | sh
#
#   DCODE_VERSION      the version to install; the latest one by default
#   DCODE_INSTALL_DIR  where to put it; ~/.local/bin by default
#   DCODE_UPDATE_URL   a mirror to take it from, laid out as the GitHub project
#
# Nothing runs before the last line, so a download cut short does nothing.
set -eu

# The release pipeline writes the digests of its release between these marks.
# They live in the history of the repository, where a change leaves a trace.
# BEGIN PINNED
pinned_version='v0.24.0'
pinned_sums='2877e20da6f9824ead8b0fb735110ce432b3b75796af7206028067f6f01f020a  dcode_0.24.0_darwin_amd64.tar.gz
0b16615143313bfbeed41d909f14d791ba8737802bce13b941808bf575074c56  dcode_0.24.0_darwin_arm64.tar.gz
7297f6a44ec994ad1d79a718a5ed17d7c99348655afdd7f36dea7f4838466c38  dcode_0.24.0_linux_amd64.tar.gz
2209004a2c21e12c41d806c1a629362efa2ebc683124739dafb72a7db79f6a74  dcode_0.24.0_linux_arm64.tar.gz
'
# END PINNED

platforms='darwin_amd64, darwin_arm64, linux_amd64, linux_arm64'
workflow='https://github.com/aguinelo/dcode/.github/workflows/release.yml'
temp=''
staged=''

say() { printf 'dcode: %s\n' "$*"; }

fail() {
	printf 'dcode: %s\n' "$*" >&2
	exit 1
}

cleanup() {
	[ -z "$staged" ] || rm -f "$staged"
	[ -z "$temp" ] || rm -rf "$temp"
}

has() { command -v "$1" >/dev/null 2>&1; }

# get <url> <file>
get() { curl -fsSL --proto "$protocols" --retry 2 -o "$2" "$1"; }

sha256() {
	if has sha256sum; then
		sha256sum "$1" | cut -d ' ' -f 1
	else
		shasum -a 256 "$1" | cut -d ' ' -f 1
	fi
}

# digest_of <name>, from lines of "digest  name"
digest_of() { awk -v name="$1" '$2 == name { print $1; exit }'; }

platform() {
	system=$(uname -s)
	processor=$(uname -m)
	case $system in
	Darwin) os=darwin ;;
	Linux) os=linux ;;
	*) os='' ;;
	esac
	case $processor in
	x86_64 | amd64) arch=amd64 ;;
	arm64 | aarch64) arch=arm64 ;;
	*) arch='' ;;
	esac
	# A shell translated by Rosetta says Intel on an Apple processor.
	if [ "$os" = darwin ] && [ "$(sysctl -n sysctl.proc_translated 2>/dev/null || :)" = 1 ]; then
		arch=arm64
	fi
	if [ -z "$os" ] || [ -z "$arch" ]; then
		fail "there is no release for $system/$processor; there is for $platforms"
	fi
}

valid_version() {
	case $1 in
	*[!0-9A-Za-z.-]*) return 1 ;;
	esac
	printf '%s\n' "$1" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$'
}

choose_version() {
	tag=${DCODE_VERSION:-}
	[ "$tag" != latest ] || tag=''
	if [ -n "$tag" ]; then
		tag=v${tag#v}
		valid_version "$tag" || fail "DCODE_VERSION has to look like v1.2.3, not $DCODE_VERSION"
	elif [ -n "$pinned_version" ]; then
		tag=$pinned_version
	else
		page=$(curl -fsSLI --proto "$protocols" -o /dev/null -w '%{url_effective}' "$base/releases/latest") ||
			fail "could not find the latest release at $base/releases/latest"
		tag=${page##*/}
		valid_version "$tag" || fail "no release is published at $base yet"
	fi
	version=${tag#v}
}

# check_signature covers the whole release when this machine has a cosign that
# reads the bundle. Without one there is nothing to ask for.
check_signature() {
	has cosign || return 0
	case $(cosign version 2>/dev/null || :) in
	*v3.*) ;;
	*) return 0 ;;
	esac
	get "$from/checksums.txt.sigstore.json" "$temp/bundle" ||
		fail "could not download checksums.txt.sigstore.json, the signature of $tag; nothing was installed"
	cosign verify-blob --bundle "$temp/bundle" \
		--certificate-identity "$workflow@refs/tags/$tag" \
		--certificate-oidc-issuer https://token.actions.githubusercontent.com \
		"$temp/checksums.txt" >/dev/null 2>&1 ||
		fail "the signature of $tag does not match; nothing was installed"
	covered=yes
}

check_digests() {
	got=$(sha256 "$temp/$name")
	if [ "$tag" = "$pinned_version" ]; then
		want=$(printf '%s\n' "$pinned_sums" | digest_of "$name")
		[ "$got" = "$want" ] ||
			fail "the SHA-256 of $name is not the one this installer carries; nothing was installed"
		covered=yes
	elif [ -n "$pinned_version" ]; then
		say "this installer carries the digests of $pinned_version, not of $tag"
	fi
	want=$(digest_of "$name" <"$temp/checksums.txt")
	[ -n "$want" ] || fail "checksums.txt of $tag has nothing about $name; nothing was installed"
	[ "$got" = "$want" ] || fail "the SHA-256 of $name does not match checksums.txt; nothing was installed"
}

# put runs the new binary before it takes the place of the old one, and moves it
# inside one directory, so there is never half a binary.
put() {
	tar -xzf "$temp/$name" -C "$temp" dcode || fail "$name has no dcode inside"
	mkdir -p "$dir" || fail "could not create $dir; choose another with DCODE_INSTALL_DIR"
	staged=$(mktemp "$dir/.dcode.XXXXXX") || fail "could not write to $dir; choose another with DCODE_INSTALL_DIR"
	cat "$temp/dcode" >"$staged"
	chmod 755 "$staged"
	said=$("$staged" --version </dev/null 2>&1) || fail "the binary of $tag does not run on this machine: $said"
	case $said in
	"dcode $version" | "dcode $version "*) ;;
	*) fail "the binary of $tag says it is \"$said\"; nothing was installed" ;;
	esac
	mv -f "$staged" "$dir/dcode"
	staged=''
}

main() {
	for tool in curl tar awk mktemp; do
		has "$tool" || fail "$tool is needed to install and was not found"
	done
	has sha256sum || has shasum || fail "sha256sum or shasum is needed to check the download and neither was found"

	base=${DCODE_UPDATE_URL:-https://github.com/aguinelo/dcode}
	base=${base%/}
	case $base in
	https://*) protocols='=https' ;;
	*) protocols='=http,https' ;;
	esac
	dir=${DCODE_INSTALL_DIR:-$HOME/.local/bin}
	covered=no

	platform
	choose_version
	name=dcode_${version}_${os}_${arch}.tar.gz
	from=$base/releases/download/$tag

	trap cleanup EXIT
	trap 'exit 130' INT TERM HUP
	temp=$(mktemp -d)

	say "downloading $tag for $os/$arch"
	get "$from/$name" "$temp/$name" || fail "could not download $from/$name"
	get "$from/checksums.txt" "$temp/checksums.txt" || fail "could not download checksums.txt of $tag"
	check_signature
	check_digests
	warning="could not check that the release was not replaced; its own installer does: $from/install.sh"
	[ "$covered" = yes ] || say "$warning"
	put

	say "installed $said in $dir"
	case :$PATH: in
	*":$dir:"*) ;;
	*) say "$dir is not in your PATH; add it to use the command dcode" ;;
	esac
	[ "$covered" = yes ] || say "$warning"
}

main "$@"
