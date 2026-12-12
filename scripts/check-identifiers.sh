#!/usr/bin/env bash
# Fails when a tracked file or the history holds the account or user name from connections.toml.
set -euo pipefail
cd "$(dirname "$0")/.."
# In a UTF-8 locale the macOS grep misses matches after an invalid byte.
export LC_ALL=C

toml=${SNOWFLAKE_HOME:-$HOME/.snowflake}/connections.toml
# The driver ignores case and underscores in keys and accepts nested ones.
# Whatever counts here but is not read below makes the check fail.
keys=$(sed "s/[_\"'[:space:]]//g" "$toml" | grep -ciE '(^|[.{,])(account|user(name)?)=' || true)
ids=$(sed -nE "s/^[[:space:]]*(account|user)[[:space:]]*=[[:space:]]*[\"']([^\"']+)[\"'].*/\2/p" "$toml")
if [ -z "$ids" ] || [ "$(wc -l <<<"$ids")" -ne "$keys" ]; then
	echo "check-identifiers: cannot read every account and user in $toml" >&2
	exit 1
fi
# The organization and account parts are also identifying on their own.
patterns=$(tr '.-' '\n\n' <<<"$ids" | awk 'length($0) >= 6'; echo "$ids")
patterns=$(sort -u <<<"$patterns")
# A pushed leak stays in the history, so the history is searched too.
# Both git commands run on their own, so that their failure stops the script.
history=$(git log --all -p)
tree=$(git grep -nI "")
found=0
printf '%s\n' "$tree" "$history" | grep -iF -f <(echo "$patterns") || found=$?
if [ "$found" -eq 0 ]; then
	echo "check-identifiers: the lines above hold a Snowflake identifier" >&2
fi
# Only 1 means that grep finished and found nothing.
[ "$found" -eq 1 ] || exit 1
echo "check-identifiers: ok"
