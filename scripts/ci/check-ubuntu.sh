#!/usr/bin/env bash
# Read-only companion for the Ubuntu profile; exit 0 clean, 2 drift, 1 inspection error.
set -eu
export LC_ALL=C
profile=${1:-profiles/ubuntu}
status=0
error() { echo "inspection failed: $*" >&2; exit 1; }
db_status=${DPKG_ADMINDIR:-${DPKG_ROOT:-}/var/lib/dpkg}/status
[[ -f $db_status && -r $db_status && -s $db_status ]] || error "package database"
for list in packages/apt.txt defaults/systemd-services.txt; do
  file=$profile/$list
  [[ -f $file && -r $file ]] || error "$file"
  count=0
  while IFS= read -r name || [[ -n $name ]]; do
    [[ -z $name || $name == '#'* ]] && continue
    [[ $name =~ ^[a-z0-9][a-z0-9.+-]*$ ]] || error "unsupported entry in $file: $name"
    count=$((count+1))
    rc=0
    if [[ $list == packages/* ]]; then
      state=$(dpkg-query -W -f='${db:Status-Status}:${db:Status-Eflag}' -- "$name") || rc=$?
      if [[ $rc == 0 && $state == installed:ok ]]; then continue; fi
      if [[ $rc == 1 && -z $state ]]; then state=missing
      elif [[ $rc != 0 || -z $state ]]; then error "package $name"; fi
      echo "package $name: $state"
    else
      state=$(systemctl is-enabled -- "$name.service") || rc=$?
      if [[ $rc == 0 && $state == enabled ]]; then continue; fi
      case "$state:$rc" in disabled:1|masked:1|not-found:4|enabled-runtime:0|static:0) ;; *) error "service $name ($state, $rc)" ;; esac
      echo "service $name: $state"
    fi
    status=2
  done < "$file"
  ((count > 0)) || error "empty list: $file"
done
if ((status == 0)); then echo 'All listed packages installed and services enabled.'; fi
exit "$status"
