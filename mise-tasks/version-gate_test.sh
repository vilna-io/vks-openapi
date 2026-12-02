#!/bin/sh
set -eu
script_dir=$(CDPATH='' cd -- "$(dirname "$0")" && pwd -P)
repo_root=$(CDPATH='' cd -- "$script_dir/.." && pwd -P)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT HUP INT TERM
mkdir -p "$tmp/mise-tasks" "$tmp/signer/contract"
cp "$script_dir/version-gate" "$tmp/mise-tasks/"
cp "$repo_root/signer/public.gen.yaml" "$tmp/signer/"
printf '1.0.0\n' >"$tmp/signer/contract/VERSION"
git -C "$tmp" init -q
git -C "$tmp" add .
git -C "$tmp" -c user.name=Probe -c user.email=probe@example.invalid commit -qm baseline
base=$(git -C "$tmp" rev-parse HEAD)
gate() { BASELINE_REF= mise exec -C "$repo_root/signer" -- "$tmp/mise-tasks/version-gate" signer "$1"; }
gate "$base"
gate ""
if gate 0000000000000000000000000000000000000000; then
  echo 'missing immutable baseline unexpectedly accepted' >&2
  exit 1
fi
export NODE_PATH="$(mise where npm:yaml)/node_modules"
node - "$tmp/signer/public.gen.yaml" <<'NODE'
const fs = require('node:fs');
const YAML = require('yaml');
const path = process.argv[2];
const spec = YAML.parse(fs.readFileSync(path, 'utf8'));
if (!spec.paths['/status']) throw new Error('missing mutation target /status');
delete spec.paths['/status'];
fs.writeFileSync(path, YAML.stringify(spec));
NODE
printf '1.0.1\n' >"$tmp/signer/contract/VERSION"
if gate "$base"; then
  echo 'breaking path removal with patch version unexpectedly accepted' >&2
  exit 1
fi
git -C "$tmp" add .
git -C "$tmp" -c user.name=Probe -c user.email=probe@example.invalid commit -qm removal
if gate ""; then
  echo 'committed breaking change against the initial baseline unexpectedly accepted' >&2
  exit 1
fi
git -C "$tmp" tag signer/v1.9.0 "$base"
git -C "$tmp" tag signer/v1.10.0
git -C "$tmp" tag unrelated/v99.0.0 "$base"
gate ""
printf '2.0.0\n' >"$tmp/signer/contract/VERSION"
gate "$base"
