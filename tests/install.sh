#!/usr/bin/env bash
# Offline regression tests. Only the temporary copy sees the Docker and network stubs.
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p tmp
work="$(mktemp -d "$PWD/tmp/installer.XXXXXX")"
trap 'rm -rf "$work"' EXIT
cp -R scripts compose*.yaml Dockerfile plugin.lock .env.example uninstall.sh "$work/"
# Substitute existing local paths for the two Linux filesystem probes.
sed -e 's|\[ -c /dev/net/tun \]|[ -c /dev/null ]|' \
    -e 's|\[ -e "/sys/class/net/$parent" \]|[ -e /dev/null ]|' install.sh > "$work/install.sh"
cd "$work"
mkdir bin vendor
cat > bin/docker <<'STUB'
#!/usr/bin/env bash
set -eu
echo "$*" >> "$TEST_ROOT/calls"
case "$*" in
    info|"compose version") ;;
    "compose version --short") echo 2.23.2 ;;
    "container inspect netease-uu-remote-play") test -f "$TEST_ROOT/relay" ;;
    "inspect -f "*" netease-uu-remote-play") echo netease-uu-remote-play ;;
    "rm -f netease-uu-remote-play") rm "$TEST_ROOT/relay" ;;
    "container inspect netease-uu"|"inspect --format "*" netease-uu") echo healthy ;;
    "inspect -f "*" netease-uu") echo "current healthy" ;;
    "compose --env-file "*" config uu") echo "DNS=$DNSMASQ_UPSTREAM" ;;
    "compose --env-file "*" up --detach --build uu") ;;
    "build -t netease-uu-remote-play:local "*) ;;
    "compose -p netease-uu-remote-play "*" remote-play check") test "$REMOTE_PLAY_ALLOWED_IPS" = 100.64.0.2 ;;
    "compose -p netease-uu-remote-play "*" up "*" remote-play") touch "$TEST_ROOT/relay" ;;
    "stop --time 20 netease-uu"|"rm netease-uu"|"image rm "*|"network rm "*) ;;
    "image inspect "*|"network inspect "*) ;;
    *) echo "Unexpected Docker call: $*" >&2; exit 1 ;;
esac
STUB
cat > bin/uname <<'STUB'
#!/bin/sh
case "$1" in
  -s) echo Linux ;;
  -m) echo x86_64 ;;
esac
STUB
printf '#!/bin/sh\necho "UP dev enp3s0"\n' > bin/ip
printf '#!/bin/sh\necho "unexpected download" >&2\nexit 1\n' > bin/curl
chmod +x bin/*
export TEST_ROOT="$PWD" PATH="$PWD/bin:$PATH"
# Package verification has separate tests. No network access or plugin needed.
cat >> scripts/lib.sh <<'STUB'
ensure_locked_plugin() { echo "ensure" >> "$TEST_ROOT/calls"; }
STUB
apply() {
    : > calls
    bash install.sh --apply "$@" >/dev/null
}
sed '/^REMOTE_PLAY_/d' .env.example > .env
bash install.sh >/dev/null
bash uninstall.sh >/dev/null
test ! -e calls
apply
grep -q 'up --detach --build uu' calls
if grep -q 'build -t netease-uu-remote-play' calls; then exit 1; fi
sed 's/^DNSMASQ_UPSTREAM=/UU_UPSTREAM_DNS=/' .env > old
mv old .env
apply
if grep -q 'up --detach --build uu' calls; then exit 1; fi
cat >> .env <<'VARS'
REMOTE_PLAY_ENABLED=true
REMOTE_PLAY_LISTEN_IP=100.64.0.1
REMOTE_PLAY_PS5_IP=10.0.0.11
REMOTE_PLAY_LAN_IP=10.0.0.80
REMOTE_PLAY_ALLOWED_IPS=100.64.0.2
VARS
export REMOTE_PLAY_ALLOWED_IPS=100.64.0.9
apply
test -e relay
if grep -q 'up --detach --build uu' calls; then exit 1; fi
echo 'DNSMASQ_UPSTREAM=10.0.0.3' >> .env
apply --remote-play-only
if grep -Eq 'ensure|compose.yaml| netease-uu$' calls; then exit 1; fi
apply
grep -q 'up --detach --build uu' calls
echo 'REMOTE_PLAY_ENABLED=false' >> .env
apply
test ! -e relay
if grep -q 'up --detach --build uu' calls; then exit 1; fi
touch relay
apply --remote-play-only
test ! -e relay
if grep -Eq 'ensure|compose.yaml| netease-uu$' calls; then exit 1; fi
echo 'REMOTE_PLAY_ENABLED=invalid' >> .env
if apply --remote-play-only 2>/dev/null; then exit 1; fi
test ! -s calls
touch relay
bash uninstall.sh --apply >/dev/null
test ! -e relay
test ! -e vendor/uu-install
if grep -q 'volume rm' calls; then exit 1; fi
echo "Installer tests passed"
