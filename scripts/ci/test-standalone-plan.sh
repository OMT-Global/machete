#!/usr/bin/env bash
# Manual, read-only smoke check of an already trusted standalone executable.
# No build, download, permission change, setup, or release operation.
set -euo pipefail
export PATH=/usr/bin:/bin:/usr/sbin:/sbin LC_ALL=C
unset CDPATH
umask 077
die() { printf '%s\n' "$*" >&2; exit 1; }
[[ $# == 3 ]] || die 'usage: test-standalone-plan.sh /absolute/binary vX.Y.Z full-lowercase-commit'
bin=$1
tag=$2
commit=$3
[[ $bin == /* && -f $bin && -x $bin ]] || die 'need an absolute path to an already trusted executable'
[[ $tag =~ ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]] || die 'need an exact stable vX.Y.Z tag'
[[ $commit =~ ^[0-9a-f]{40}$ ]] || die 'need a full lowercase commit ID'
platform=$(uname -s)
case $platform in Linux|Darwin) ;; *) die 'only Linux and Darwin are supported' ;; esac
root=$(mktemp -d '/tmp/machete standalone.XXXXXX')
trap 'rm -rf -- "$root"' EXIT
live="$root/live fixture"
baseline="$root/clean baseline"
make_fixture() {
  local fixture=$1
  mkdir -p "$fixture/isolated home/.machete" "$fixture/unrelated cwd" \
    "$fixture/no tools" "$fixture/temporary files" \
    "$fixture/profile checkout/.machete" \
    "$fixture/profile checkout/profiles/sample/packages" \
    "$fixture/profile checkout/profiles/sample/defaults"
  printf 'default\n' > "$fixture/isolated home/.machete/profile"
  printf 'default\n' > "$fixture/profile checkout/.machete/profile"
  printf 'smoke-package-one\nsmoke-package-two\n' > "$fixture/profile checkout/profiles/sample/packages/apt.txt"
  # Inert, empty, non-executable; plan must only report its presence on Darwin.
  : > "$fixture/profile checkout/profiles/sample/defaults/macos-defaults.sh"
}
make_fixture "$live"
make_fixture "$baseline"
observe() {
  local label=$1 expected=$2 status=0
  shift 2
  (
    cd "$live/unrelated cwd" || exit 1
    # Empty PATH contains no Go, wrapper, package manager or developer tools.
    env -i HOME="$live/isolated home" PATH="$live/no tools" \
      TMPDIR="$live/temporary files" LC_ALL=C \
      MACHETE_REPO_DIR="$live/profile checkout" "$bin" "$@"
  ) > "$root/$label.out" 2> "$root/$label.err" || status=$?
  # Include both active-selection locations and detect new/deleted fixture files.
  diff -r "$baseline" "$live" > "$root/$label.diff" || die "$label changed the synthetic fixture"
  [[ $status == "$expected" ]] || die "$label returned $status, expected $expected"
}
observe version 0 --version
printf 'machete version %s+%s\n' "$tag" "$commit" > "$root/expected-version"
cmp -s "$root/expected-version" "$root/version.out" || die 'version stamp does not match exactly'
[[ ! -s "$root/version.err" ]] || die 'version wrote stderr'
observe sample 0 plan --profile sample
[[ ! -s "$root/sample.err" ]] || die 'plan wrote stderr'
grep -Fxq '==> Setup plan for profile "sample"' "$root/sample.out" || die 'wrong plan header'
case $platform in
  Linux)
    grep -Fxq "     [will] Reconcile 2 apt package(s) from $live/profile checkout/profiles/sample/packages/apt.txt" \
      "$root/sample.out" || die 'missing Linux package evidence'
    ;;
  Darwin)
    grep -Fxq '     [will] Apply managed macOS defaults' "$root/sample.out" || die 'missing Darwin defaults evidence'
    ;;
esac
grep -Fq 'No changes were made.' "$root/sample.out" || die 'missing read-only plan message'
observe missing 1 plan --profile absent
grep -Fq 'unknown profile: absent' "$root/missing.err" || die 'missing unknown-profile diagnostic'
printf 'Standalone version and read-only plan smoke passed on %s; not release acceptance.\n' "$platform"
