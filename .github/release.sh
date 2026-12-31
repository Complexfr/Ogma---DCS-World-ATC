#!/usr/bin/env bash
# Publishes the version of main.go, unless it is already published. Run by release.yml.
# usage: release.sh <address of the repository>
set -euo pipefail
V=$(grep -oP '^const version = "\K[0-9.]+' main.go)
if gh release view "v$V" >/dev/null 2>&1; then
  echo "Ogma $V is already published: nothing to do."
  exit 0
fi
tmp=$(mktemp -d)
awk -v v="## $V " 'index($0,v)==1{f=1;next} /^## /{f=0} f' CHANGELOG.md > "$tmp/notes.md"
grep -q '[^[:space:]]' "$tmp/notes.md" || { echo "CHANGELOG.md says nothing about $V"; exit 1; }
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -buildvcs=false -trimpath -ldflags "-s -w -H windowsgui" -o "$tmp/Ogma.exe" .
sum=$(sha256sum "$tmp/Ogma.exe" | cut -d' ' -f1)

git clone -q --depth 1 -b telechargement "$1" "$tmp/dl"
cd "$tmp/dl"
if [ "$(jq -r .version version.json)" = "$V" ]; then
  # A run that stopped halfway, or a program put there by hand.
  [ "$(jq -r .sha256 version.json)" = "$sum" ] || { echo "telechargement already has another Ogma.exe for $V"; exit 1; }
else
  # Two commits without history, so that the repository does not grow by 16 MB each time:
  # version.json names the commit of the program.
  git config user.name "github-actions[bot]"
  git config user.email "41898282+github-actions[bot]@users.noreply.github.com"
  git checkout -q --orphan next
  git rm -q --cached version.json
  cp "$tmp/Ogma.exe" Ogma.exe
  git add Ogma.exe
  git commit -q -m "Ogma $V, program"
  jq -cn --arg v "$V" --arg c "$(git rev-parse HEAD)" --arg s "$sum" --argjson n "$(stat -c %s Ogma.exe)" \
    '{version: $v, commit: $c, sha256: $s, taille: $n}' > version.json
  git add version.json
  git commit -q -m "Ogma $V, version.json"
  git push -q --force origin next:telechargement
fi
cd - >/dev/null
gh release create "v$V" "$tmp/Ogma.exe" --target "$(git rev-parse HEAD)" --title "Ogma $V" --notes-file "$tmp/notes.md" --latest
