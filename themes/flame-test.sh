#!/usr/bin/env bash
# The test of the built-in theme themes/flame: it drives the Rive CLI headless
# and checks the view model contract, the drawing and the motion.
# Run it from anywhere: bash themes/flame-test.sh
set -euo pipefail

dir="$(cd "$(dirname "$0")" && pwd)/flame"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

# The pixel limits below were tuned on this version of the Rive CLI.
version=$(rive --version 2>/dev/null) || version=none
[ "$version" = "rive 1.11.0" ] || echo "note: tuned on rive 1.11.0; this is $version" >&2

fail() {
	echo "FAIL: $*" >&2
	exit 1
}

# The view model dump, on one line with no spaces, so a test can grep it.
dump() {
	local out
	out=$(rive "$dir" --data-dump=- "$@" 2>/dev/null) || fail "dump: rive failed ($*)"
	tr -d ' \n' <<<"$out"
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
	got=$(rive "$dir" --viewport=144x144 --fit=contain --screenshot="$tmp/probe.png" --probe="$point" "$@" 2>/dev/null) ||
		fail "probe $point: rive failed ($*)"
	got=$(awk -v p="$point" '$1 == "probe" && $2 == p { print $3 }' <<<"$got")
	[ "$got" = "$want" ] || fail "probe $point: want $want, got ${got:-nothing} ($*)"
}

# differ <ref.png> <rive flags...>: prints how many pixels differ from ref.png.
differ() {
	local ref=$1 n
	shift
	n=$(rive "$dir" --viewport=144x144 --fit=contain --screenshot="$tmp/compare.png" --compare="$ref" "$@" 2>&1) ||
		fail "differ: rive failed ($*)"
	n=$(sed -n 's/^compare .*(\([0-9]*\) of [0-9]*)$/\1/p' <<<"$n")
	[ -n "$n" ] || fail "differ: no compare line ($*)"
	echo "$n"
}

case_inspect() {
	local out
	out=$(rive inspect "$dir" --summary 2>/dev/null) || fail "rive inspect failed"
	grep -qF '"problems": []' <<<"$out" || fail "rive inspect: problems"
}

case_contract() {
	local d want
	d=$(dump --advance=1)
	for want in \
		'"artboard":"Agent"' \
		'"stateMachine":"Agent"' \
		'"viewModel":"Agent"' \
		'"name":"color","path":"color","type":"color"' \
		'"name":"onColor","path":"onColor","type":"color"' \
		'"name":"detail","path":"detail","type":"enum","enumType":"AgentDetail"' \
		'"name":"state","path":"state","type":"enum","enumType":"AgentState"' \
		'"name":"reduceMotion","path":"reduceMotion","type":"boolean"' \
		'"name":"nudge","path":"nudge","type":"trigger"' \
		'"name":"lookX","path":"lookX","type":"number"' \
		'"name":"lookY","path":"lookY","type":"number"' \
		'"name":"hovered","path":"hovered","type":"boolean"' \
		'"name":"poke","path":"poke","type":"trigger"' \
		'"values":["idle","working","waiting","prOpen","merged","failed","stuck","off"]' \
		'"values":["one","crown","twin","curl","ember","blaze"]'; do
		grep -qF "$want" <<<"$d" || fail "contract: no $want"
	done
}

case_manifest_matches() {
	local m details enum palette pair
	python3 -c 'import json, sys; json.load(open(sys.argv[1]))' "$dir/manifest.json" 2>/dev/null ||
		fail "manifest.json is not valid JSON"
	m=$(tr -d ' \n' <"$dir/manifest.json")
	details=$(sed 's/.*"details":\[\([^]]*\)\].*/\1/' <<<"$m" | grep -o '"key":"[a-z]*"' | cut -d'"' -f4 | paste -sd, -)
	enum=$(dump --advance=1 | grep -o '"enumType":"AgentDetail"[^]]*]' | sed 's/.*"values":\[//; s/[]"]//g')
	[ "$details" = "$enum" ] || fail "manifest details ($details) differ from AgentDetail ($enum)"
	palette=$(grep -oE '\{"key":"[a-z]+","hex":"#[0-9A-F]{6}","on":"#[0-9A-F]{6}"\}' <<<"$m" | cut -d'"' -f4 | paste -sd, -)
	[ "$(tr ',' '\n' <<<"$palette" | wc -l | tr -d ' ')" = 9 ] || fail "manifest palette: not nine entries of key, hex and on ($palette)"
	for pair in $(sed 's/.*"order":\[\(.*\)\]}.*/\1/' <<<"$m" | grep -oE '\["[a-z]+","[a-z]+"\]' | tr -d '[]"'); do
		grep -qw "${pair%,*}" <<<"${details//,/ }" || fail "manifest order: no detail ${pair%,*}"
		grep -qw "${pair#*,}" <<<"${palette//,/ }" || fail "manifest order: no colour ${pair#*,}"
	done
}

case_artboard() {
	local line want
	line=$(grep -m1 '<Artboard ' "$dir/scene.rml") || fail "no <Artboard"
	for want in 'name="Agent"' 'width="144"' 'height="144"' 'clip="true"' 'defaultStateMachineId="'; do
		grep -qF "$want" <<<"$line" || fail "artboard: no $want"
	done
}

# Data only: no script, shader, font or image goes into the build, also not one
# that a file dropped into the folder adds with no RML (I-8 reads the RML only).
case_no_assets() {
	local out
	out=$(rive "$dir" --verify --format=json 2>/dev/null) || fail "rive --verify --format=json failed"
	grep -qF '"embeddedAssets": []' <<<"$out" || fail "the build embeds assets: $(grep -o '"embeddedAssets": \[[^]]*\]' <<<"$out")"
	out=$(rive inspect "$dir" --summary 2>/dev/null) || fail "rive inspect failed"
	! grep -qE '"[A-Za-z]*(Asset|CodeFile|CodeComponent)":' <<<"$out" ||
		fail "the scene names an asset or code: $(grep -oE '"[A-Za-z]*(Asset|CodeFile|CodeComponent)": [0-9]+' <<<"$out" | head -3)"
}

case_no_account() {
	! grep -Eq '^[[:space:]]*(push|pages|illustrate|libraries)' "$dir/rive.yaml" || fail "rive.yaml holds an account key"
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
	# the glow: white at 20 % over the body, below the eyes
	probe FF6495F3 72,105 --data=color=FF3D7BF0 "${still[@]}"
}

case_eye_colour() {
	probe FFFFFFFF "$eye" --data=color=FF3D7BF0 --data=onColor=FFFFFFFF "${still[@]}"
	probe FF1E2030 "$eye" --data=color=FFF5A623 --data=onColor=FF1E2030 "${still[@]}"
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

case_details_own() {
	local pair
	for pair in twin:58,28 curl:86,22 blaze:40,40; do
		probe FF3D7BF0 "${pair#*:}" --data=detail="${pair%%:*}" "${still[@]}"
		probe FF1D1D1D "${pair#*:}" --data=detail=one "${still[@]}"
	done
}

case_detail_change() {
	local n
	shot detail-twin --data=detail=twin "${still[@]}"
	n=$(differ "$tmp/detail-twin.png" --data=reduceMotion=true --data=detail=crown --advance=1 --data=detail=twin --advance=1)
	[ "$n" = 0 ] || fail "crown then twin differs from twin in $n pixels"
	shot detail-one --data=detail=one "${still[@]}"
	n=$(differ "$tmp/detail-one.png" --data=reduceMotion=true --data=detail=crown --advance=1 --data=detail=one --advance=0.5s)
	[ "$n" = 0 ] || fail "crown then one differs from one in $n pixels"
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

case_load() {
	local s n
	for s in "${states[@]}"; do
		shot "load-$s" --data=state="$s" --data=reduceMotion=true --advance=1s
		n=$(differ "$tmp/load-$s.png" --data=state="$s" --data=reduceMotion=true --advance=4)
		[ "$n" = 0 ] || fail "$s loads with a blend: $n pixels at frame 4"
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
	probe FFFFFFFF 62,79 --data=state=idle "${still[@]}"
	probe FF6495F3 62,79 --data=state=working "${still[@]}"
	probe FFF2A93B 110,40 --data=state=waiting "${still[@]}"
	probe FFFFFFFF 111,37 --data=state=prOpen "${still[@]}"
	probe FF2FB45A 72,10 --data=state=merged "${still[@]}"
	probe FF7CC7FF 112,55 --data=state=failed "${still[@]}"
}

case_body() {
	local s d
	for s in "${states[@]}"; do
		if [ "$s" = off ]; then
			for d in "${details[@]}"; do
				probe FFA3A8B4 "$body" --data=color=FF3D7BF0 --data=state=off --data=detail="$d" "${still[@]}"
			done
			probe FFA3A8B4 "$body" --data=color=FF3D7BF0 --data=state=off --advance=1s
		else
			probe FF3D7BF0 "$body" --data=color=FF3D7BF0 --data=state="$s" "${still[@]}"
		fi
	done
}

case_mark_colour() {
	probe FF1E2030 62,84 --data=state=merged --data=color=FFF5A623 --data=onColor=FF1E2030 "${still[@]}"
	probe FFEF4560 72,12 --data=state=stuck --data=color=FFEF4560 "${still[@]}"
}

case_state_chain() {
	local n
	shot chain-idle --data=state=idle "${still[@]}"
	n=$(differ "$tmp/chain-idle.png" --data=reduceMotion=true --data=state=working --advance=0.05s \
		--data=state=waiting --advance=0.05s --data=state=idle --advance=1s)
	[ "$n" = 0 ] || fail "working, waiting, idle ends $n pixels away from idle"
	# with motion, back from working: the eyes open again
	probe FFFFFFFF 62,81 --data=state=working --advance=1s --data=state=idle --advance=1s
}

case_reduce_mid_run() {
	local n
	shot reduce-mid --data=state=working --advance=1s --data=reduceMotion=true --advance=0.2s
	n=$(differ "$tmp/reduce-mid.png" --data=state=working --advance=1s --data=reduceMotion=true --advance=0.5s)
	[ "$n" = 0 ] || fail "reduce motion in the middle of working leaves $n pixels moving"
}

# A trigger fires one second into a state. fired <trigger> <name> <state> <after> [flags]:
# a shot <after> the trigger, and how many pixels it differs from none. A
# --data mid-run also runs a frame, so the calm shot sets onColor to its own
# value at the same moment.
fired() {
	local trigger=$1 name=$2 s=$3 after=$4
	shift 4
	shot "calm-$name" --data=state="$s" "$@" --advance=1s --data=onColor=FFFFFFFF --advance="$after"
	differ "$tmp/calm-$name.png" --data=state="$s" "$@" --advance=1s --data="$trigger"=1 --advance="$after"
}

case_nudge() {
	local n
	n=$(fired nudge plays idle 0.15s)
	[ "$n" -gt 0 ] || fail "the nudge does not show in idle"
	n=$(fired nudge returns idle 1.5s)
	[ "$n" = 0 ] || fail "1.5 s after the nudge, idle is $n pixels away from no nudge"
	n=$(fired nudge off off 0.15s)
	[ "$n" = 0 ] || fail "the nudge shows in off: $n pixels"
	n=$(fired nudge reduced idle 0.15s --data=reduceMotion=true)
	[ "$n" = 0 ] || fail "the nudge shows with reduce motion: $n pixels"
	# 0.1 s in, the bounce is at its top: the spark centre is 4 px above (112, 22);
	# in merged, its green sparks show at the same moment.
	probe FFF5BE3C 112,18 --data=state=merged --advance=1.533s --data=nudge=1 --advance=0.1s
	probe FF2FB45B 72,28 --data=state=merged --advance=1.533s --data=nudge=1 --advance=0.1s
}

# The reaction to the pointer.
case_look() {
	local n
	shot look-0 "${still[@]}"
	shot look-right --data=lookX=1 "${still[@]}"
	n=$(differ "$tmp/look-0.png" --data=lookX=1 "${still[@]}")
	[ "$n" -gt 0 ] || fail "lookX 1 does not turn the character"
	n=$(differ "$tmp/look-right.png" --data=lookX=-1 "${still[@]}")
	[ "$n" -gt 0 ] || fail "lookX -1 looks like lookX 1"
	n=$(differ "$tmp/look-0.png" --data=lookY=1 "${still[@]}")
	[ "$n" -gt 0 ] || fail "lookY 1 does not turn the eyes"
	n=$(differ "$tmp/look-right.png" --data=lookX=5 "${still[@]}")
	[ "$n" = 0 ] || fail "lookX 5 goes $n pixels past lookX 1"
	shot look-left --data=lookX=-1 "${still[@]}"
	n=$(differ "$tmp/look-left.png" --data=lookX=-5 "${still[@]}")
	[ "$n" = 0 ] || fail "lookX -5 goes $n pixels past lookX -1"
	shot look-down --data=lookY=1 "${still[@]}"
	n=$(differ "$tmp/look-down.png" --data=lookY=5 "${still[@]}")
	[ "$n" = 0 ] || fail "lookY 5 goes $n pixels past lookY 1"
	# +x is the pointer to the right: the tip leans right
	probe FF3D7BF0 82,26 --data=lookX=1 "${still[@]}"
	probe FF1D1D1D 82,26 --data=lookX=-1 "${still[@]}"
}

case_hover() {
	local n
	shot hover-calm --data=state=idle --advance=1s
	n=$(differ "$tmp/hover-calm.png" --data=state=idle --data=hovered=true --advance=1s)
	[ "$n" -gt 0 ] || fail "hovered does not show"
	shot hover-still "${still[@]}"
	n=$(differ "$tmp/hover-still.png" --data=hovered=true "${still[@]}")
	[ "$n" = 0 ] || fail "hovered shows with reduce motion: $n pixels"
	shot hover-off --data=state=off --advance=1s
	n=$(differ "$tmp/hover-off.png" --data=state=off --data=hovered=true --advance=1s)
	[ "$n" = 0 ] || fail "hovered shows in off: $n pixels"
}

case_poke() {
	local n
	n=$(fired poke poke-plays idle 0.1s)
	[ "$n" -gt 0 ] || fail "the poke does not show"
	n=$(fired poke poke-returns idle 1.5s)
	[ "$n" = 0 ] || fail "1.5 s after the poke, idle is $n pixels away"
	n=$(fired poke poke-off off 0.1s)
	[ "$n" = 0 ] || fail "the poke shows in off: $n pixels"
	n=$(fired poke poke-reduced idle 0.1s --data=reduceMotion=true)
	[ "$n" = 0 ] || fail "the poke shows with reduce motion: $n pixels"
}

# Nothing leaves the artboard: each pixel of the outer ring stays the capture
# background at the peaks of the motion, with the row hovered, the pointer to
# the side, and a nudge at its top. edge <label> <rive flags...>
edge() {
	local label=$1 out probes=() i lines
	shift
	for ((i = 0; i < 144; i++)); do
		probes+=(--probe="$i,0" --probe="$i,143" --probe="0,$i" --probe="143,$i")
	done
	out=$(rive "$dir" --viewport=144x144 --fit=contain --screenshot="$tmp/edge.png" "$@" "${probes[@]}" 2>/dev/null) ||
		fail "edge $label: rive failed"
	lines=$(grep -c '^probe ' <<<"$out" || true)
	[ "$lines" = 576 ] || fail "edge $label: $lines probe lines, not 576"
	out=$(awk '$1 == "probe" && $3 != "FF1D1D1D" { print $2 }' <<<"$out" | head -3 | paste -sd' ' -)
	[ -z "$out" ] || fail "edge $label: drawn at $out"
}

case_edges() {
	local d t
	for d in "${details[@]}"; do
		# the peak of the jump of merged and of the hop of waiting, and prOpen with its badge
		edge "merged $d" --data=state=merged --data=detail="$d" --data=hovered=true --data=lookX=1 --advance=1.717s --data=nudge=1 --advance=0.1s
		edge "waiting $d" --data=state=waiting --data=detail="$d" --data=hovered=true --data=lookX=-1 --advance=2.15s --data=nudge=1 --advance=0.1s
		edge "prOpen $d" --data=state=prOpen --data=detail="$d" --data=hovered=true --data=lookX=1 --advance=1.4s --data=nudge=1 --advance=0.1s
	done
	edge "idle" --data=state=idle --data=detail=blaze --data=hovered=true --data=lookX=1 --advance=1.5s --data=nudge=1 --advance=0.1s
	edge "working" --data=state=working --data=detail=ember --data=hovered=true --data=lookX=-1 --advance=1.25s --data=nudge=1 --advance=0.1s
	edge "failed" --data=state=failed --data=detail=curl --data=hovered=true --data=lookX=1 --advance=1.4s --data=nudge=1 --advance=0.1s
	edge "off" --data=state=off --data=detail=one --advance=2.9s
	# the swirl of stuck spins: check it through one turn, 1.2 s
	local i=0
	for t in 0.9s 1.1s 1.3s 1.5s 1.7s 1.9s 2.1s; do
		d=${details[i % ${#details[@]}]}
		edge "stuck $d $t" --data=state=stuck --data=detail="$d" --data=hovered=true --data=lookX=$((i % 2 * 2 - 1)) --advance="$t" --data=nudge=1 --advance=0.1s
		i=$((i + 1))
	done
}

# The nudge lifts the flame only: at its top, the ring of waiting is where it
# is with no nudge (a patch of its upper left, which the flame never covers).
case_marks_still() {
	local probes=() x y calm nudged
	for x in 30 32 34 36 38; do for y in 38 40 42; do probes+=(--probe="$x,$y"); done; done
	calm=$(rive "$dir" --viewport=144x144 --fit=contain --screenshot="$tmp/ring.png" --data=state=waiting \
		--advance=2.15s --data=onColor=FFFFFFFF --advance=0.1s "${probes[@]}" 2>/dev/null | grep '^probe ') || fail "marks_still: rive failed"
	nudged=$(rive "$dir" --viewport=144x144 --fit=contain --screenshot="$tmp/ring.png" --data=state=waiting \
		--advance=2.15s --data=nudge=1 --advance=0.1s "${probes[@]}" 2>/dev/null | grep '^probe ') || fail "marks_still: rive failed"
	grep -q -v FF1D1D1D <<<"$calm" || fail "marks_still: the probes miss the ring"
	[ "$calm" = "$nudged" ] || fail "the nudge moves the ring of waiting"
}

# A click comes with the pointer over the row: the poke starts from the perk,
# so its first frame moves as little as a poke with no hover (about 680 pixels).
case_poke_hovered() {
	local n
	shot poke-hovered --data=hovered=true --advance=1s --data=onColor=FFFFFFFF --advance=1
	n=$(differ "$tmp/poke-hovered.png" --data=hovered=true --advance=1s --data=poke=1 --advance=1)
	[ "$n" -lt 1000 ] || fail "a poke on a hovered row jumps: $n pixels in its first frame"
}

# A poke or a nudge that plays stops when reduce motion or off comes: 0.25 s
# later the frame is the one with no trigger at all (off has its own motion).
case_triggers_stop() {
	local t change n ref
	for change in hovered=false reduceMotion=true state=off; do
		ref=$change
		[ "$change" = hovered=false ] && ref=onColor=FFFFFFFF
		shot "unhover" --advance=1s --data="$ref" --advance=0.25s
		n=$(differ "$tmp/unhover.png" --data=hovered=true --advance=1s --data="$change" --advance=0.25s)
		[ "$n" = 0 ] || fail "the perk stays after $change: $n pixels"
	done
	for t in poke nudge; do
		for change in reduceMotion=true state=off; do
			shot "stop-$t" --advance=1s --data=onColor=FFFFFFFF --advance=2 --data="$change" --advance=0.25s
			n=$(differ "$tmp/stop-$t.png" --advance=1s --data="$t"=1 --advance=2 --data="$change" --advance=0.25s)
			[ "$n" = 0 ] || fail "$t plays on after $change: $n pixels"
		done
	done
}

for test in $(grep -o '^case_[a-z0-9_]*' "$0"); do
	"$test"
	echo "ok ${test#case_}"
done
