#!/bin/bash
set -eu
here=$(cd "$(dirname "$0")" && pwd)
src=$(cd "$here/../files/third_party" && pwd)
. "$here/quectel-source.sh"
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
cd "$dir"
net=sys/class/net
mkdir -p "$net/wwan0/device" "$net/wwan0/qmi"
for vendor in QUECTEL FIBOCOM; do
    code="$quectel"
    if [ "$vendor" = FIBOCOM ]; then code="$src/fibocom-dial/src"; fi
    sed 's|"/sys/|"sys/|g' "$code/qmap_bridge_mode.c" > qmap.c
    "${CC:-gcc}" -std=gnu11 -Wno-error=implicit-function-declaration -Wno-error=return-type -w -O2 -ffunction-sections -fdata-sections -Wl,--gc-sections \
        -DGHT_FEATURE_PCIE_AUTO -D"$vendor" -DMODEMD_NET_CLASS='"sys/class/net"' -I"$code" \
        -Wl,--wrap=socket "$here/qmi-format.c" qmap.c -o check -lpthread
    for mode in raw ethernet absent vendor mux; do
        driver=qmi_wwan
        [ "$mode" != vendor ] || driver=qmi_wwan_q
        ln -sfn "../../drivers/$driver" "$net/wwan0/device/driver"
        echo Y > "$net/wwan0/qmi/raw_ip"
        : > "$net/wwan0/qmi/add_mux"
        case "$mode" in
            ethernet) echo N > "$net/wwan0/qmi/raw_ip";;
            absent) rm "$net/wwan0/qmi/raw_ip";;
            mux) mkdir "$net/qmimux0"; echo 0x81 > "$net/wwan0/qmi/add_mux";;
        esac
        ${RUNNER:-} ./check "$mode"
        [ "$mode" != mux ] || mv "$net/qmimux0" "$dir/mux-$vendor"
        echo "$vendor $mode WDA OK"
    done
done
