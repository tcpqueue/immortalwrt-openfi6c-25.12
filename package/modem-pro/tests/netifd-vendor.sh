#!/bin/bash
# Test the bundled dialers without touching the host network.
set -eu
src="$(cd "$(dirname "$0")/../files/third_party" && pwd)"
test -r "$src/modemd-netifd.h"
. "$(dirname "$0")/quectel-source.sh"
work=$(mktemp -d "${TMPDIR:-/tmp}/modemd-vendor.XXXXXXXX")
trap 'rm -rf "$work"' EXIT
export TMPDIR="$work"
cat > "$work/event" <<'SH'
#!/bin/sh
printf '%s %s\n' "$#" "$*" >> "$RECORD"
exit "${EVENT_EXIT:-0}"
SH
chmod +x "$work/event"
export RECORD="$work/record"
unset MODEMD_INTERFACE MODEMD_NETIFD_DHCP
sed -n '/^static .* mbim2qmi_ipv[46]addr(/,/^}/p' "$quectel/mbim-cm.c" > "$work/mbim-convert.h"
wraps=()
for sym in system access open socket ioctl popen pthread_create update_resolv_conf \
    if_set_network_v4 if_set_network_v6 if_flush_v4_addr if_flush_v6_addr if_link_down if_set_mtu \
    fibo_bridge_mode_detect meig_bridge_mode_detect ql_bridge_mode_detect ql_get_netcard_carrier_state \
    mask_to_prefix_v4 ipaddr_to_string_v4 ipaddr_to_string_v6; do
    wraps+=("-Wl,--wrap=$sym")
done
for dir in quectel-cm simcom-cm/src fibocom-dial/src meig-cm/src; do
    vendor=${dir%%-*}
    source_dir="$src/$dir"
    if [ "$vendor" = quectel ]; then source_dir="$quectel"; fi
    srcfile=udhcpc.c
    protocols=(qmi)
    names=(plain mux)
    case "$vendor" in
        quectel) protocols+=(mbim) ;;
        simcom) names=(plain) ;;
        fibocom) srcfile=udhcpc_netlink.c ;;
    esac
    gcc -O2 -w -ffunction-sections -fdata-sections -Wl,--gc-sections -DGHT_FEATURE_PCIE_AUTO \
        -I"$work" -I"$source_dir" "-D${vendor^^}" "-DMODEMD_EVENT_PATH=\"$work/event\"" \
        "$source_dir/$srcfile" "$(dirname "$0")/netifd-vendor.c" "${wraps[@]}" -o "$work/test"
    for proto in "${protocols[@]}"; do
        for name in "${names[@]}"; do
            dev=fake0
            [ "$name" = plain ] || dev=fake0_1
            for family in 4 6 46; do
                ipv4='100.71.38.217 27 100.71.38.193 192.0.2.7 203.0.113.19'
                ipv6='2001:db8:cafe:12::37 64 fe80::2 2001:db8::a 2001:db8::b'
                [ "$family" != 6 ] || ipv4='0.0.0.0 0 0.0.0.0 0.0.0.0 0.0.0.0'
                [ "$family" != 4 ] || ipv6=':: 0 :: :: ::'
                printf '%s\n' "13 up modem7 $dev $ipv4 $ipv6" "3 down modem7 $dev" > "$work/want"
                : >"$RECORD"
                MODEMD_INTERFACE=modem7 "$work/test" "$name" "$proto" "$family" >/dev/null
                diff -u "$work/want" "$RECORD"
                : >"$RECORD"
                MODEMD_NETIFD_DHCP=1 "$work/test" "$name" "$proto" "$family" >/dev/null
                test ! -s "$RECORD"
            done
            echo "$vendor $proto $name: event parameters and DHCP handoff passed"
        done
    done
    : >"$RECORD"
    EVENT_EXIT=7 MODEMD_INTERFACE=modem7 "$work/test" plain qmi 46 > /dev/null 2>"$work/event-errors"
    test "$(grep -c 'failed (7)' "$work/event-errors")" -eq 2
    [ "$vendor" != quectel ] || continue
    gcc -std=gnu89 -O2 -w -ffunction-sections -fdata-sections -Wl,--gc-sections -DGHT_FEATURE_PCIE_AUTO \
        -I"$source_dir" "-D${vendor^^}" "-DMODEMD_EVENT_PATH=\"$work/event\"" \
        "$(dirname "$0")/netifd-link.c" -o "$work/link"
    : >"$RECORD"
    "$work/link"
    MODEMD_NETIFD_DHCP=1 "$work/link"
    test ! -s "$RECORD"
    MODEMD_INTERFACE=modem7 "$work/link"
    dev=fake0_1
    [ "$vendor" != simcom ] || dev=fake0
    v4='192.0.2.10 0 0.0.0.0 203.0.113.11 0.0.0.0'
    v6='2001:: 0 :: 2002:: ::'
    only4="13 up modem7 $dev $v4 :: 0 :: :: ::"
    only6="13 up modem7 $dev 0.0.0.0 0 0.0.0.0 0.0.0.0 0.0.0.0 $v6"
    dual="13 up modem7 $dev $v4 $v6"
    printf '%s\n' "$only4" "$dual" "$only4" "$dual" "$only6" "$dual" "3 down modem7 $dev" > "$work/want"
    diff -u "$work/want" "$RECORD"
    echo "$vendor: partial dual-stack transitions passed"
done
