#!/usr/bin/env bash
# Fails when a tracked file or the history holds the account or user name from connections.toml.
set -euo pipefail
cd "$(dirname "$0")/.."

toml=${SNOWFLAKE_HOME:-$HOME/.snowflake}/connections.toml
keys=$(grep -cE '^[[:space:]]*(account|user)[[:space:]]*=' "$toml" || true)
ids=$(sed -nE "s/^[[:space:]]*(account|user)[[:space:]]*=[[:space:]]*[\"']([^\"']+)[\"'].*/\2/p" "$toml")
if [ -z "$ids" ] || [ "$(wc -l <<<"$ids")" -ne "$keys" ]; then
	echo "check-identifiers: cannot read every account and user in $toml" >&2
	exit 1
fi
# The organization and account parts are also identifying on their own.
patterns=$(tr '.-' '\n\n' <<<"$ids" | awk 'length($0) >= 6'; echo "$ids")
patterns=$(sort -u <<<"$patterns")
# A pushed leak stays in the history, so the history is searched too.
if git grep -nIiF -f <(echo "$patterns") || git log --all -p | grep -iF -f <(echo "$patterns"); then
	echo "check-identifiers: the lines above hold a Snowflake identifier" >&2
	exit 1
fi
echo "check-identifiers: ok"
