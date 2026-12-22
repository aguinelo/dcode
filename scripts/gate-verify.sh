#!/bin/sh
# Reads the evidence of a commit and fails unless every check of it passed.
set -eu

fail() { echo "gate: $*" >&2; exit 1; }

commit=$(git rev-parse --verify -q "${1:-HEAD}^{commit}") || fail "there is no commit ${1:-HEAD}"
evidence=$(git show "refs/gate/$commit:gate.txt" 2>/dev/null) ||
	fail "there is no evidence for $commit. Run scripts/gate.sh, then: git push origin refs/gate/$commit"

has() { printf '%s\n' "$evidence" | sed '/^$/,$d' | grep -qE "^$1\$"; }

has "gate 1" || fail "the evidence is in a format this script does not know"
has "commit $commit" || fail "the evidence is of another commit"
has "tree $(git rev-parse "$commit^{tree}")" || fail "the evidence is of other files"
for check in macos linux secrets; do
	has "pass $check [0-9]+s" || fail "the check $check did not pass"
	if has "fail $check .*"; then fail "the check $check failed"; fi
done
printf '%s\n' "$evidence"
