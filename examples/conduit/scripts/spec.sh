#!/usr/bin/env bash
# Runs the official RealWorld API tests (Hurl files) against a local server.
#
# The files are not vendored: they are downloaded at a pinned commit of
# gothinkster/realworld (MIT) into spec/hurl, which git ignores.
set -euo pipefail

cd "$(dirname "$0")/.."

SHA=4248dbe042138a357578c15a655a38c12abba353
PORT="${PORT:-8080}"
DIR=spec/hurl
HOST="http://localhost:${PORT}"
UID_VAL="$(date +%s)$$"

mkdir -p "$DIR" bin

echo "Downloading the Hurl files at gothinkster/realworld@${SHA:0:7}"

names="$(
	curl -fsSL "https://api.github.com/repos/gothinkster/realworld/contents/specs/api/hurl?ref=${SHA}" |
		grep -o '"name": *"[^"]*\.hurl"' |
		cut -d'"' -f4
)"

if [ -z "$names" ]; then
	echo "no .hurl files found at that commit" >&2
	exit 1
fi

for name in $names; do
	curl -fsSL -o "${DIR}/${name}" \
		"https://raw.githubusercontent.com/gothinkster/realworld/${SHA}/specs/api/hurl/${name}"
done

go build -o bin/conduit ./cmd/server

ADDR=":${PORT}" ./bin/conduit &
server=$!

trap 'kill "$server" 2>/dev/null || true' EXIT

for _ in $(seq 1 50); do
	if curl -fs "${HOST}/api/tags" >/dev/null; then
		break
	fi

	sleep 0.2
done

echo "Running Hurl tests against ${HOST} with uid=${UID_VAL}"

# $names is a word list on purpose: one argument per file.
# shellcheck disable=SC2086
if command -v hurl >/dev/null; then
	(cd "$DIR" && hurl --test --jobs 1 \
		--variable "host=${HOST}" \
		--variable "uid=${UID_VAL}" \
		$names)
else
	docker run --rm --network host \
		-v "${PWD}/${DIR}:/data" -w /data \
		ghcr.io/orange-opensource/hurl:latest \
		--test --jobs 1 \
		--variable "host=${HOST}" \
		--variable "uid=${UID_VAL}" \
		$names
fi
