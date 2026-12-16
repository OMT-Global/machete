#!/usr/bin/env bash
# Build only. No tag creation, release upload, or floating ref changes.
set -euo pipefail
export LC_ALL=C
# Read the original tagged objects throughout, including Go VCS stamping.
export GIT_NO_REPLACE_OBJECTS=1
die() { echo "$*" >&2; exit 1; }
[[ $# == 1 ]] || die 'usage: package-darwin-arm64.sh vX.Y.Z'
tag=$1
[[ $tag =~ ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]] || die 'expected exact vX.Y.Z'
cd "$(git rev-parse --show-toplevel)" || exit 1
[[ -d .git ]] || die 'use a primary checkout: Go may omit VCS metadata in linked worktrees'
sha=$(git rev-parse --verify "refs/tags/$tag^{commit}")
check_source() {
  local head tagged changes flags
  head=$(git rev-parse --verify HEAD)
  tagged=$(git rev-parse --verify "refs/tags/$tag^{commit}")
  flags=$(git ls-files -v)
  # Normal cached entries are H; reject skip-worktree and assume-unchanged flags.
  if grep -qv '^H ' <<< "$flags"; then die 'need ordinary tracked entries only'; fi
  changes=$(git status --porcelain --untracked-files=all --ignored)
  [[ $head == "$sha" && $tagged == "$sha" && -z $changes ]] || die "need a pristine checkout of $tag"
}
check_source
name=machete-$tag-darwin-arm64
out=$(mktemp -d)
trap 'rm -rf -- "$out"' EXIT
export GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 GOWORK=off GOFLAGS='' GOENV=off
go build -mod=readonly -trimpath -buildvcs=true -ldflags "-X main.buildVersion=$tag+$sha" -o "$out/$name" ./cmd/machete
meta=$(go version -m "$out/$name")
for field in GOOS=darwin GOARCH=arm64 vcs=git "vcs.revision=$sha" vcs.modified=false; do
  grep -Fxq $'\tbuild\t'"$field" <<< "$meta" || die "missing build metadata: $field"
done
(
  cd "$out"
  shasum -a 256 "$name" > "$name.pre-sign.sha256"
  shasum -a 256 -c "$name.pre-sign.sha256"
)
check_source
mkdir dist
mv "$out/$name" "$out/$name.pre-sign.sha256" dist/
printf 'Built dist/%s at %s+%s; not published.\n' "$name" "$tag" "$sha"
