#!/usr/bin/env bash
# Fails when a tracked file or the history holds the account or user name from connections.toml.
set -euo pipefail
cd "$(dirname "$0")/.."

toml=${SNOWFLAKE_HOME:-$HOME/.snowflake}/connections.toml
key='^[[:space:]]*"?(account|user(_?name)?)"?[[:space:]]*='
# The driver also accepts other spellings of the keys. Those and unquoted values count as unreadable.
keys=$(grep -ciE "$key" "$toml" || true)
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
if grep -iF -f <(echo "$patterns") <<<"$tree
$history"; then
	echo "check-identifiers: the lines above hold a Snowflake identifier" >&2
	exit 1
fi
echo "check-identifiers: ok"
