#!/bin/sh
# Fails when line coverage is below the floor, in total or in any one package.
# cmd/ is left out: it is wiring. See docs/conventions/TESTING.md, section 3.
set -eu

profile=${1:?usage: coverage.sh <profile>}
floor=90

awk -v floor="$floor" '
NR == 1 { next }
{
	file = $1
	sub(/:[^:]*$/, "", file)
	pkg = file
	sub(/\/[^\/]*$/, "", pkg)
	if (pkg ~ /\/cmd\//) next
	total[pkg] += $2
	all += $2
	if ($3 > 0) { hit[pkg] += $2; allhit += $2 }
}
END {
	if (all == 0) { print "coverage: the profile has no statements"; exit 1 }
	for (pkg in total) {
		pct = 100 * hit[pkg] / total[pkg]
		low = pct < floor
		if (low) failed = 1
		printf "coverage: %5.1f%%  %s%s\n", pct, pkg, low ? "  BELOW " floor "%" : ""
	}
	pct = 100 * allhit / all
	if (pct < floor) failed = 1
	printf "coverage: %5.1f%%  total (floor %d%%)\n", pct, floor
	exit failed
}
' "$profile"
