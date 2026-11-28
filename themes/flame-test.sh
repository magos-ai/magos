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
	local out
	out=$(rive inspect "$dir" --summary 2>/dev/null)
	grep -qF '"problems": []' <<<"$out" || fail "rive inspect: problems"
}

case_contract() {
	local d want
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
	local d want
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
	local line want
	line=$(grep -m1 '<Artboard ' "$dir/scene.rml") || fail "no <Artboard"
	for want in 'name="Agent"' 'width="144"' 'height="144"' 'clip="true"' 'defaultStateMachineId="'; do
		grep -qF "$want" <<<"$line" || fail "artboard: no $want"
	done
}

case_no_account() {
	! grep -Eq '^[[:space:]]*(push|pages|illustrate)' "$dir/rive.yaml" || fail "rive.yaml holds an account key"
}

# The drawing. Points are artboard pixels at 144 px: the body point lies in
# every shape, outside the glow and the eyes; the eye point is the left eye.
body=42,94
eye=62,86
still=(--data=reduceMotion=true --advance=0.5s)
details=(one crown twin curl ember blaze)

case_body_colour() {
	local c
	for c in FFEF4560 FFF5A623 FF3D7BF0; do
		probe "$c" "$body" --data=color="$c" "${still[@]}"
	done
}

case_eye_colour() {
	probe FFFFFFFF "$eye" --data=color=FF3D7BF0 --data=onColor=FFFFFFFF "${still[@]}"
	probe FF1E2030 "$eye" --data=color=FFF5A623 --data=onColor=FF1E2030 "${still[@]}"
}

case_transparent() {
	probe FF1D1D1D 4,4 "${still[@]}"
}

case_details_differ() {
	local a b i j n size
	for size in 144 18; do
		for a in "${details[@]}"; do
			shot "detail-$a-$size" --data=detail="$a" "${still[@]}" --viewport="${size}x$size"
		done
		for ((i = 0; i < ${#details[@]}; i++)); do
			for ((j = i + 1; j < ${#details[@]}; j++)); do
				a=${details[i]} b=${details[j]}
				n=$(differ "$tmp/detail-$a-$size.png" --data=detail="$b" "${still[@]}" --viewport="${size}x$size")
				if [ "$size" = 144 ]; then
					[ "$n" -gt 207 ] || fail "details $a and $b differ in $n pixels at 144 px, not more than 207"
				else
					[ "$n" -gt 0 ] || fail "details $a and $b look the same at 18 px"
				fi
			done
		done
	done
}

case_detail_change() {
	local n
	shot detail-twin --data=detail=twin "${still[@]}"
	n=$(differ "$tmp/detail-twin.png" --data=reduceMotion=true --data=detail=crown --advance=1 --data=detail=twin --advance=1)
	[ "$n" = 0 ] || fail "crown then twin differs from twin in $n pixels"
}

# The states. Each case runs every state and names it when it fails.
states=(idle working waiting prOpen merged failed stuck off)

case_still() {
	local s n
	for s in "${states[@]}"; do
		shot "still-$s" --data=state="$s" --data=reduceMotion=true --advance=1s
		n=$(differ "$tmp/still-$s.png" --data=state="$s" --data=reduceMotion=true --advance=2s)
		[ "$n" = 0 ] || fail "$s with reduce motion moves: $n pixels in one second"
	done
}

case_moves() {
	local s n
	for s in "${states[@]}"; do
		shot "moves-$s" --data=state="$s" --advance=1
		n=$(differ "$tmp/moves-$s.png" --data=state="$s" --advance=1 --advance=0.3s)
		[ "$n" -gt 0 ] || fail "$s does not move"
	done
}

case_pose() {
	local s n
	shot pose-idle --data=state=idle "${still[@]}"
	for s in "${states[@]:1}"; do
		n=$(differ "$tmp/pose-idle.png" --data=state="$s" "${still[@]}")
		[ "$n" -gt 62 ] || fail "$s looks like idle: $n pixels differ, not more than 62"
	done
}

case_body() {
	local s
	for s in "${states[@]}"; do
		if [ "$s" = off ]; then
			probe FFA3A8B4 "$body" --data=color=FF3D7BF0 --data=state="$s" "${still[@]}"
		else
			probe FF3D7BF0 "$body" --data=color=FF3D7BF0 --data=state="$s" "${still[@]}"
		fi
	done
}

case_state_chain() {
	local n
	shot chain-idle --data=state=idle "${still[@]}"
	n=$(differ "$tmp/chain-idle.png" --data=reduceMotion=true --data=state=working --advance=0.2s \
		--data=state=waiting --advance=0.2s --data=state=idle --advance=1s)
	[ "$n" = 0 ] || fail "working, waiting, idle ends $n pixels away from idle"
}

case_reduce_mid_run() {
	local n
	shot reduce-mid --data=state=working --advance=1s --data=reduceMotion=true --advance=0.2s
	n=$(differ "$tmp/reduce-mid.png" --data=state=working --advance=1s --data=reduceMotion=true --advance=0.5s)
	[ "$n" = 0 ] || fail "reduce motion in the middle of working leaves $n pixels moving"
}

# The nudge fires one second into a state. nudged <name> <state> <after> [flags]:
# a shot <after> the nudge, and how many pixels it differs from no nudge. A
# --data mid-run also runs a frame, so the calm shot sets onColor to its own
# value at the same moment.
nudged() {
	local name=$1 s=$2 after=$3
	shift 3
	shot "calm-$name" --data=state="$s" "$@" --advance=1s --data=onColor=FFFFFFFF --advance="$after"
	differ "$tmp/calm-$name.png" --data=state="$s" "$@" --advance=1s --data=nudge=1 --advance="$after"
}

case_nudge_plays() {
	local n
	n=$(nudged plays idle 0.15s)
	[ "$n" -gt 0 ] || fail "the nudge does not show in idle"
}

case_nudge_returns() {
	local n
	n=$(nudged returns idle 1.5s)
	[ "$n" = 0 ] || fail "1.5 s after the nudge, idle is $n pixels away from no nudge"
}

case_nudge_off() {
	local n
	n=$(nudged off off 0.15s)
	[ "$n" = 0 ] || fail "the nudge shows in off: $n pixels"
}

case_nudge_reduced() {
	local n
	n=$(nudged reduced idle 0.15s --data=reduceMotion=true)
	[ "$n" = 0 ] || fail "the nudge shows with reduce motion: $n pixels"
}

case_nudge_merged() {
	local n
	n=$(nudged merged merged 0.15s)
	[ "$n" -gt 0 ] || fail "the nudge does not show in merged"
	# 0.1 s in, the bounce is at its top: the spark centre is 8 px above (112, 22).
	probe FFF5BE3C 112,14 --data=state=merged --advance=1s --data=nudge=1 --advance=0.1s
}

for test in $(grep -o '^case_[a-z0-9_]*' "$0"); do
	"$test"
	echo "ok ${test#case_}"
done
