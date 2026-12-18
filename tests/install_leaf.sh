#!/bin/sh
set -eu

root=$(CDPATH= cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d "${TMPDIR:-/tmp}/terran-installer-test.XXXXXX")
trap 'rm -rf "$tmp"' EXIT HUP INT TERM
fake="$tmp/fake-bin"
mkdir "$fake"

cat > "$fake/curl" <<'EOF'
#!/bin/sh
set -eu
out=
while [ "$#" -gt 0 ]; do
  if [ "$1" = "--output" ]; then
    out=$2
    shift 2
  else
    shift
  fi
done
case "$out" in
  */SHA256SUMS)
    set -- "$(dirname "$out")"/terran_*.tar.gz
    if command -v shasum >/dev/null 2>&1; then
      sum=$(shasum -a 256 "$1")
    else
      sum=$(sha256sum "$1")
    fi
    printf '%s  %s\n' "${sum%% *}" "$(basename "$1")" > "$out"
    ;;
  *) cp "$fixture" "$out" ;;
esac
EOF
chmod 0755 "$fake/curl"
export fixture="$tmp/archive.tar.gz"
printf '%s\n' binary > "$tmp/terran"
printf '%s\n' adapter > "$tmp/terran-mcp"
tar -czf "$fixture" -C "$tmp" terran

run_reject() {
  destination=$1
  if PATH="$fake:/usr/bin:/bin" sh "$root/install.sh" "$2" "$destination" >"$tmp/stdout" 2>"$tmp/stderr"; then
    printf '%s\n' "installer accepted unsafe leaf: $destination" >&2
    exit 1
  fi
}

destination="$tmp/regular"
mkdir "$destination"
printf '%s\n' old > "$destination/terran"
chmod 0755 "$destination/terran"
PATH="$fake:/usr/bin:/bin" sh "$root/install.sh" v0.4.6 "$destination" >/dev/null
[ "$(cat "$destination/terran")" = binary ]
[ ! -e "$destination/terran-mcp" ]

# A missing archive member must not replace the CLI.
printf '%s\n' previous > "$destination/terran"
run_reject "$destination" v0.5.0
[ "$(cat "$destination/terran")" = previous ]
tar -czf "$fixture" -C "$tmp" terran terran-mcp
printf '%s\n' previous > "$destination/terran-mcp"
PATH="$fake:/usr/bin:/bin" sh "$root/install.sh" v0.5.0 "$destination" >/dev/null
[ "$(cat "$destination/terran")" = binary ]
[ -x "$destination/terran" ]
[ "$(cat "$destination/terran-mcp")" = adapter ]
[ -x "$destination/terran-mcp" ]

for binary in terran terran-mcp; do
  other=terran
  if [ "$binary" = terran ]; then other=terran-mcp; fi
  for kind in symlink directory fifo hardlink unsafe-mode; do
    destination="$tmp/$binary-$kind"
    mkdir "$destination"
    printf '%s\n' previous > "$destination/$other"
    leaf="$destination/$binary"
    case "$kind" in
      symlink) ln -s missing "$leaf" ;;
      directory) mkdir "$leaf" ;;
      fifo) mkfifo "$leaf" ;;
      hardlink) ln "$fixture" "$leaf" ;;
      unsafe-mode) touch "$leaf"; chmod 0777 "$leaf" ;;
    esac
    run_reject "$destination" v0.5.0
    [ "$(cat "$destination/$other")" = previous ]
  done
done
