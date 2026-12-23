#!/bin/sh
# Offline test, using isolated UCI, netifd and ubus stand-ins.
set -eu
cd "$(dirname "$0")/.."
files=files/packaging/openwrt/files
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export tmp PATH="$tmp:$PATH" device=wwan0 proto=modemd
sed 's|^run=/var/run/modemd-netifd|run="$tmp/run"|
     s|^\. /lib/functions.sh|:|
     s|^\. /lib/netifd/netifd-proto.sh|. "$tmp/netifd-proto.sh"|' \
	"$files/usr/lib/modemd/netifd-event" > "$tmp/event"
sed 's|/usr/lib/modemd/netifd-event|"$tmp/event"|g' \
	"$files/lib/netifd/proto/modemd.sh" > "$tmp/modemd.sh"
cat > "$tmp/uci" <<'UCI'
#!/bin/sh
[ "$1 $2" = '-q get' ] || exit 1
case "$3" in
	network.modem0.proto) echo "$proto" ;;
	network.modem0.device) echo "$device" ;;
	network.modem0.metric) echo 23 ;;
	network.modem0.defaultroute) echo "$defaultroute" ;;
	network.modem0.peerdns) echo "$peerdns" ;;
	network.modem0.ipv6) echo "$ipv6" ;;
	network.modem0.delegate) echo "$delegate" ;;
	*) exit 1 ;;
esac
UCI
cat > "$tmp/netifd-proto.sh" <<'LIB'
add() { payload="$payload
$*"; }
proto_init_update() { payload="link $1 $2"; }
proto_add_ipv4_address() { add ip4 "$@"; }
proto_add_ipv6_address() { add ip6 "$@"; }
proto_add_ipv4_route() { add "route4 $1/$2 gw=$3 metric=$5"; }
proto_add_ipv6_route() { add "route6 $1/$2 gw=$3 metric=$4 source=$6"; }
proto_add_ipv6_prefix() { add prefix "$@"; }
proto_add_dns_server() { add dns "$@"; }
proto_send_update() { ubus call network.interface notify_proto "$1
$payload"; }
LIB
cat > "$tmp/ubus" <<'UBUS'
#!/bin/sh
[ "$1 $2 $3" = 'call network.interface notify_proto' ] || exit 1
printf '%s\n' "$4" > "$tmp/msg"
UBUS
chmod +x "$tmp/event" "$tmp/uci" "$tmp/ubus"
INCLUDE_ONLY=1
. "$tmp/modemd.sh"

dual() {
	"$tmp/event" up modem0 "$device" 10.2.3.4 32 10.0.0.1 1.1.1.1 0.0.0.0 \
		2001:db8::9 64 fe80::1 2001:db8::53 ::
}
reject() {
	if "$tmp/event" "$@"; then echo "Unexpected success: $*" >&2; exit 1; fi
}
expect() { diff -u - "$tmp/msg"; rm "$tmp/msg"; }

# Early leases wait for setup. An out-of-subnet gateway needs a host route.
dual
[ ! -e "$tmp/msg" ]
proto_modemd_setup modem0 wwan0
[ "$(cat "$tmp/run/modem0.enabled")" = wwan0 ]
expect <<'MSG'
modem0
link wwan0 1
ip4 10.2.3.4 32
route4 10.0.0.1/32 gw= metric=
route4 0.0.0.0/0 gw=10.0.0.1 metric=23
dns 1.1.1.1
ip6 2001:db8::9 128
prefix 2001:db8::9/64
route6 fe80::1/128 gw= metric= source=
route6 ::/0 gw=fe80::1 metric=23 source=2001:db8::9/64
dns 2001:db8::53
MSG
export defaultroute=0 peerdns=0 delegate=0
dual
expect <<'MSG'
modem0
link wwan0 1
ip4 10.2.3.4 32
ip6 2001:db8::9 128
MSG
unset defaultroute peerdns delegate

# Administrative down suppresses events. A real disconnect cancels replay.
proto_modemd_teardown modem0 wwan0
[ ! -e "$tmp/run/modem0.enabled" ]
dual
"$tmp/event" down modem0 wwan0
proto_modemd_setup modem0 wwan0
[ ! -e "$tmp/msg" ]
"$tmp/event" up modem0 wwan0 10.2.3.4 0 0.0.0.0 0.0.0.0 0.0.0.0 :: 0 :: :: ::
expect <<'MSG'
modem0
link wwan0 1
ip4 10.2.3.4 32
route4 0.0.0.0/0 gw= metric=23
MSG

# Rebinding must not replay or tear down another device's lease.
device=wwan1
proto_modemd_setup modem0 wwan1
proto_modemd_teardown modem0 wwan0
reject down modem0 wwan0
reject down wan wwan1
reject down modem0_6 wwan1
proto=dhcp
reject down modem0 wwan1
proto=modemd
reject up modem0 wwan1 10.2.3.4
reject up modem0 wwan1 10.2.3.4 33 0.0.0.0 0.0.0.0 0.0.0.0 :: 0 :: :: ::
[ ! -e "$tmp/msg" ]
[ "$(cat "$tmp/run/modem0.enabled")" = wwan1 ]
"$tmp/event" up modem0 wwan1 0.0.0.0 0 0.0.0.0 0.0.0.0 0.0.0.0 2001:db8::1 128 :: :: ::
expect <<'MSG'
modem0
link wwan1 1
ip6 2001:db8::1 128
route6 ::/0 gw= metric=23 source=
MSG
export ipv6=0
dual
expect <<'MSG'
modem0
link wwan1 1
ip4 10.2.3.4 32
route4 10.0.0.1/32 gw= metric=
route4 0.0.0.0/0 gw=10.0.0.1 metric=23
dns 1.1.1.1
MSG
"$tmp/event" down modem0 wwan1
expect <<'MSG'
modem0
link wwan1 0
MSG
[ ! -e "$tmp/run/modem0.lease" ]
"$tmp/event" down modem0 wwan1
[ ! -e "$tmp/msg" ]
echo 'netifd event tests passed'
