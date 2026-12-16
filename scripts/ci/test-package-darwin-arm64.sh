#!/usr/bin/env bash
# Exercise real Go VCS stamping in a disposable, offline, dependency-free fixture.
set -euo pipefail
script="$(git rev-parse --show-toplevel)/scripts/ci/package-darwin-arm64.sh"
fixture=$(mktemp -d)
trap 'rm -rf -- "$fixture"' EXIT
cd "$fixture"
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 GOPROXY=off
git init -q -b fixture
git config user.name Fixture
git config user.email fixture@example.invalid
mkdir -p cmd/machete
printf 'module example.invalid/fixture\n\ngo 1.21\n' >go.mod
printf 'package main\nvar buildVersion = "dev"\nfunc main(){println(buildVersion)}\n' >cmd/machete/main.go
git add .
git commit -qm fixture
git tag v2.0.0
git commit -q --allow-empty -m second
git tag -a v2.0.1 -m fixture
reject() {
  if bash "$script" "$1" || [[ -e dist ]]; then echo "unexpected acceptance: $1" >&2; exit 1; fi
}
reject v2
reject v2.0.01
reject v2.0.2
reject v2.0.0
touch untracked
reject v2.0.1
rm untracked
echo '// dirty' >>cmd/machete/main.go
reject v2.0.1
git restore cmd/machete/main.go
for flag in assume-unchanged skip-worktree; do
  git update-index "--$flag" cmd/machete/main.go
  echo '// unreported edit' >>cmd/machete/main.go
  reject v2.0.1
  git update-index "--no-$flag" cmd/machete/main.go
  git restore cmd/machete/main.go
done
git worktree add -q --detach linked v2.0.1
(cd linked && reject v2.0.1)
git worktree remove linked
# Check the release environment on the real Git and Go command paths.
(
  unset GIT_NO_REPLACE_OBJECTS
  wrappers=$(mktemp -d)
  trap 'rm -rf -- "$wrappers"' EXIT
  cat > "$wrappers/git" <<'CHECK'
#!/bin/sh
[ "${GIT_NO_REPLACE_OBJECTS:-}" = 1 ] || { echo "expected original Git objects" >&2; exit 1; }
# Remove the checker's directory before forwarding to the real command.
PATH=${PATH#*:}
export PATH
exec "${0##*/}" "$@"
CHECK
  chmod +x "$wrappers/git"
  cp "$wrappers/git" "$wrappers/go"
  PATH="$wrappers:$PATH" bash "$script" v2.0.1
)
cd dist
name=machete-v2.0.1-darwin-arm64
shasum -a 256 -c "$name.pre-sign.sha256"
grep -aFq "v2.0.1+$(git rev-parse HEAD)" "$name"
printf x >>"$name"
if shasum -a 256 -c "$name.pre-sign.sha256"; then exit 1; fi
echo 'Package tests passed'
