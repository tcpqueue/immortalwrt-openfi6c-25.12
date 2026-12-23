#!/bin/sh
[ -n "$INCLUDE_ONLY" ] || {
	. /lib/functions.sh
	. ../netifd-proto.sh
	init_proto "$@"
}

proto_modemd_init_config() {
	# modemd owns the dialer. Wait for its address event on the configured device.
	no_proto_task=1
	proto_config_add_defaults
	proto_config_add_boolean ipv6
	proto_config_add_boolean delegate
}

proto_modemd_setup() {
	/usr/lib/modemd/netifd-event setup "$1" "$2"
}

proto_modemd_teardown() {
	# netifd withdraws addresses and routes when teardown completes.
	/usr/lib/modemd/netifd-event teardown "$1" "$2"
}

[ -n "$INCLUDE_ONLY" ] || add_protocol modemd
