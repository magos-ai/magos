#!/usr/bin/env bash
# The test of the built-in theme themes/flame: it drives the Rive CLI headless
# and checks the view model contract, the drawing and the motion.
# Run it from anywhere: bash themes/flame-test.sh
set -euo pipefail

dir="$(cd "$(dirname "$0")" && pwd)/flame"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

fail() {
	echo "FAIL: $*" >&2
	exit 1
}

# The view model dump, on one line with no spaces, so a test can grep it.
dump() {
	rive "$dir" --data-dump=- "$@" 2>/dev/null | tr -d ' \n'
}

# shot <name> <rive flags...>: writes $tmp/<name>.png. A later --viewport wins.
shot() {
	local name=$1
	shift
	rive "$dir" --viewport=144x144 --fit=contain --screenshot="$tmp/$name.png" "$@" >/dev/null 2>&1 ||
		fail "shot $name: rive failed ($*)"
}

# probe <AARRGGBB> <x,y> <rive flags...>: the colour of one pixel at 144 x 144.
probe() {
	local want=$1 point=$2 got
	shift 2
	got=$(rive "$dir" --viewport=144x144 --fit=contain --screenshot="$tmp/probe.png" --probe="$point" "$@" 2>/dev/null |
		awk -v p="$point" '$1 == "probe" && $2 == p { print $3 }')
	[ "$got" = "$want" ] || fail "probe $point: want $want, got ${got:-nothing} ($*)"
}

# differ <ref.png> <rive flags...>: prints how many pixels differ from ref.png.
differ() {
	local ref=$1 n
	shift
	n=$(rive "$dir" --viewport=144x144 --fit=contain --screenshot="$tmp/compare.png" --compare="$ref" "$@" 2>&1 |
		sed -n 's/^compare .*(\([0-9]*\) of [0-9]*)$/\1/p')
	[ -n "$n" ] || fail "differ: no compare line ($*)"
	echo "$n"
}

case_verify() {
	rive "$dir" --verify >/dev/null 2>&1 || fail "rive --verify"
}

case_inspect() {
	rive inspect "$dir" --summary 2>/dev/null | grep -q '"problems": \[\]' || fail "rive inspect: problems"
}

case_contract() {
	local d
	d=$(dump --advance=1)
	for want in \
		'"viewModel":"Agent"' \
		'"name":"color","path":"color","type":"color"' \
		'"name":"onColor","path":"onColor","type":"color"' \
		'"name":"detail","path":"detail","type":"enum","enumType":"AgentDetail"' \
		'"name":"state","path":"state","type":"enum","enumType":"AgentState"' \
		'"name":"reduceMotion","path":"reduceMotion","type":"boolean"' \
		'"name":"nudge","path":"nudge","type":"trigger"' \
		'"values":["idle","working","waiting","prOpen","merged","failed","stuck","off"]' \
		'"values":["one","crown","twin","curl","ember","blaze"]'; do
		grep -qF "$want" <<<"$d" || fail "contract: no $want"
	done
}

case_values() {
	local d
	d=$(dump --data=color=FFEF4560 --data=onColor=FF1E2030 --data=detail=crown \
		--data=state=waiting --data=reduceMotion=true --advance=1)
	for want in \
		'"name":"color","path":"color","type":"color","value":"FFEF4560"' \
		'"name":"onColor","path":"onColor","type":"color","value":"FF1E2030"' \
		'"enumType":"AgentDetail","value":"crown"' \
		'"enumType":"AgentState","value":"waiting"' \
		'"name":"reduceMotion","path":"reduceMotion","type":"boolean","value":true'; do
		grep -qF "$want" <<<"$d" || fail "values: no $want"
	done
}

case_manifest_matches() {
	local m details enum palette
	m=$(tr -d ' \n' <"$dir/manifest.json")
	details=$(sed 's/.*"details":\[\([^]]*\)\].*/\1/' <<<"$m" | grep -o '"key":"[a-z]*"' | cut -d'"' -f4 | paste -sd, -)
	enum=$(dump --advance=1 | grep -o '"enumType":"AgentDetail"[^]]*]' | sed 's/.*"values":\[//; s/[]"]//g')
	[ "$details" = "$enum" ] || fail "manifest details ($details) differ from AgentDetail ($enum)"
	palette=$(grep -o '"hex":' <<<"$m" | wc -l | tr -d ' ')
	[ "$palette" = 9 ] || fail "manifest palette has $palette entries, not 9"
}

case_artboard() {
	local line
	line=$(grep -m1 '<Artboard ' "$dir/scene.rml") || fail "no <Artboard"
	for want in 'name="Agent"' 'width="144"' 'height="144"' 'clip="true"' 'defaultStateMachineId="'; do
		grep -qF "$want" <<<"$line" || fail "artboard: no $want"
	done
}

case_no_account() {
	! grep -Eq '^[[:space:]]*(push|pages|illustrate)' "$dir/rive.yaml" || fail "rive.yaml holds an account key"
}

for c in $(grep -o '^case_[a-z0-9_]*' "$0"); do
	"$c"
	echo "ok ${c#case_}"
done
