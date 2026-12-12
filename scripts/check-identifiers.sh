#!/usr/bin/env bash
# Fails when a tracked file holds the account or user name from connections.toml.
set -euo pipefail
cd "$(dirname "$0")/.."

toml=${SNOWFLAKE_HOME:-$HOME/.snowflake}/connections.toml
ids=$(sed -nE 's/^(account|user) *= *"([^"]+)".*/\2/p' "$toml")
if [ -z "$ids" ]; then
	echo "check-identifiers: no account or user in $toml" >&2
	exit 1
fi
# The organization and account parts are also identifying on their own.
patterns=$(tr '.-' '\n\n' <<<"$ids" | awk 'length($0) >= 6'; echo "$ids")
if git grep -nIiF -f <(sort -u <<<"$patterns"); then
	echo "check-identifiers: the lines above hold a Snowflake identifier" >&2
	exit 1
fi
echo "check-identifiers: ok"
