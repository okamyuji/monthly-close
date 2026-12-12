#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

image=eclipse-temurin:21-jre@sha256:29a28010cbba870b62ada5c495c258393aef8476c9ba886059de4901024bbd6b
jar=tools/tla/tla2tools.jar
url=https://github.com/tlaplus/tlaplus/releases/download/v1.7.4/tla2tools.jar
sha256=936a262061c914694dfd669a543be24573c45d5aa0ff20a8b96b23d01e050e88

if [ ! -f "$jar" ]; then
	mkdir -p "$(dirname "$jar")"
	curl -fsSL -o "$jar.tmp" "$url"
	mv "$jar.tmp" "$jar"
fi
echo "$sha256  $jar" | shasum -a 256 -c - >/dev/null

failed=0
# check <config> <expected line>...
check() {
	local cfg=$1
	shift
	local out
	# Files go in over stdin because some Docker VMs do not share this directory.
	out=$(COPYFILE_DISABLE=1 tar -cf - -C tla MonthlyClose.tla "$cfg.cfg" -C ../tools/tla tla2tools.jar |
		docker run --rm -i "$image" sh -c "mkdir /w && cd /w && tar xf - && java -XX:+UseParallelGC -cp tla2tools.jar tlc2.TLC -config $cfg.cfg MonthlyClose.tla" 2>&1) || true
	local want
	for want in "$@"; do
		if grep -qF "$want" <<<"$out"; then
			echo "ok   $cfg: $want"
		else
			echo "FAIL $cfg: expected \"$want\"" >&2
			echo "$out" | tail -n 20 >&2
			failed=1
		fi
	done
}

check fixed "No error has been found" "13539 distinct states found"
check double "Invariant NoDouble is violated"
check overwrite "Invariant ClosedStable is violated"
check drop "Invariant NothingVanishes is violated"
exit "$failed"
