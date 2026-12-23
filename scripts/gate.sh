#!/bin/sh
# Runs every check of a commit on this machine, on macOS and on Linux, and
# keeps the evidence in refs/gate/<commit>. GitHub runs none of them: it only
# reads the evidence, with scripts/gate-verify.sh.
set -eu

# A hook inherits these, and the git commands of the tests would then work on
# this repository.
# shellcheck disable=SC2046
unset $(git rev-parse --local-env-vars)

fail() { echo "gate: $*" >&2; exit 1; }

commit=$(git rev-parse --verify -q "${1:-HEAD}^{commit}") || fail "there is no commit ${1:-HEAD}"
here=$(cd "$(dirname "$0")" && pwd)
if sh "$here/gate-verify.sh" "$commit" >/dev/null 2>&1; then
	echo "gate: $commit already passed"
	exit 0
fi
[ "$(uname)" = Darwin ] || fail "the macOS check needs a Mac"
docker info >/dev/null 2>&1 || fail "the Linux check needs Docker, and it is not running"

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
trap 'exit 130' INT TERM

# The commit is what is tested, and not the directory with what was not
# committed. Each system has a clone of its own.
source=$(git rev-parse --path-format=absolute --git-common-dir)
for system in macos linux; do
	git clone -q --no-checkout "$source" "$work/$system"
	git -C "$work/$system" -c advice.detachedHead=false checkout -q "$commit"
done
go=$(awk '$1 == "go" { print $2 }' "$work/linux/go.mod")
cache=$HOME/Library/Caches/dcode-gate
mkdir -p "$cache"

# DCODE_TEST_SANDBOX makes a test of the sandbox fail where it would skip.
macos() { cd "$work/macos" && DCODE_TEST_SANDBOX=1 make check; }

# The sandbox of Linux makes namespaces inside the container, which the profile
# of Docker does not let it do.
linux() {
	docker build -q --build-arg "GO=$go" -t "dcode-gate:$go" - <"$work/linux/scripts/gate.Dockerfile" || return
	docker run --rm --init --security-opt seccomp=unconfined --security-opt systempaths=unconfined --user "$(id -u):$(id -g)" \
		-v "$work/linux:/src" -v "$cache:/cache" -w /src \
		-e HOME=/tmp -e GOCACHE=/cache/build -e GOMODCACHE=/cache/mod -e GOTOOLCHAIN=local \
		-e DCODE_TEST_SANDBOX=1 "dcode-gate:$go" make check
}

secrets() {
	docker run --rm -v "$work/linux/.git:/repo:ro" zricethezav/gitleaks:v8.30.1 \
		git /repo --no-banner --redact --log-opts="$commit"
}

# run NAME runs one check and notes how it ended.
run() {
	start=$(date +%s)
	if ("$1") >"$work/$1.log" 2>&1; then result=pass; else result=fail; fi
	echo "$result $1 $(($(date +%s) - start))s" >"$work/$1.result"
	echo "gate: $(cat "$work/$1.result")"
}

echo "gate: checking $commit"
run macos & run linux & run secrets &
wait

failed=
for check in macos linux secrets; do
	case $(cat "$work/$check.result" 2>/dev/null) in
	pass*) ;;
	*)
		failed="$failed $check"
		echo "--- $check"
		grep -vE '^ok |^\s*$' "$work/$check.log" | tail -60
		;;
	esac
done
[ -z "$failed" ] || fail "failed:$failed. Nothing was recorded"

{
	echo "gate 1"
	echo "commit $commit"
	echo "tree $(git rev-parse "$commit^{tree}")"
	echo "date $(date -u +%Y-%m-%dT%H:%M:%SZ)"
	echo "go $go"
	cat "$work/macos.result" "$work/linux.result" "$work/secrets.result"
	for system in macos linux; do
		echo
		echo "# $system"
		grep -E '^(ok|coverage:)' "$work/$system.log"
	done
} >"$work/gate.txt"
blob=$(git hash-object -w "$work/gate.txt")
tree=$(printf '100644 blob %s\tgate.txt\n' "$blob" | git mktree)
git update-ref "refs/gate/$commit" "$(git commit-tree -m "gate: $commit" "$tree")"
echo "gate: passed, and recorded in refs/gate/$commit"
