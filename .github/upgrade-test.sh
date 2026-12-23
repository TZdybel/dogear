#!/bin/bash
# upgrade-test.sh <old image> <new image> [port]
# Writes a recipe and a link with one version of Dogear and checks that another
# one finds them. The data is in a volume of its own, which is deleted afterwards.
set -euo pipefail
old="$1" new="$2" port="${3:-8081}"
name="dogear-upgrade-$$"
url="http://127.0.0.1:$port"
answer="$(mktemp)"

cleanup() {
  docker rm -f "$name" > /dev/null 2>&1 || true
  docker volume rm "$name" > /dev/null 2>&1 || true
  rm -f "$answer"
}
trap cleanup EXIT

fail() {
  echo "$1" >&2
  docker logs "$name" >&2 || true
  exit 1
}

start() {
  docker run -d --name "$name" -p "127.0.0.1:$port:8443" -v "$name:/data" "$1" > /dev/null
  for _ in $(seq 60); do
    if curl -fs -o /dev/null "$url/"; then return; fi
    sleep 0.5
  done
  fail "$1 does not answer"
}

# has <path> <text>
has() {
  curl -fsS -o "$answer" "$url$1" || fail "$1 can't be opened"
  grep -qF "$2" "$answer" || fail "$1 lacks \"$2\""
}

start "$old"
curl -fsS -o /dev/null "$url/recipes" --data-urlencode "title=Upgrade soup" \
  -d row_kind=ingredient -d row_id= --data-urlencode "row_text=2 tbsp butter" -d step_id= --data-urlencode "step=Cook at 180°C."
curl -fsS -o /dev/null "$url/links" --data-urlencode "link=https://example.com/upgrade"
has /recipes/1 "Upgrade soup"
docker stop "$name" > /dev/null
docker rm "$name" > /dev/null

start "$new"
has / "Upgrade soup"
has /recipes/1 "butter"
has /recipes/1 "Cook at"
has /review "https://example.com/upgrade"
docker logs "$name" > "$answer" 2>&1
if grep -q "level=ERROR" "$answer"; then fail "errors after the update"; fi
echo "Data of $old opens in $new."
