# Source this after setting src to files/third_party.
if [[ -z ${QUECTEL_SRC:-} ]]; then
    candidates=("$src"/../../../../build_dir/target-*/modemd-pro-*/third_party/quectel-cm)
    quectel=${candidates[0]}
else
    quectel=$QUECTEL_SRC
fi
if [[ ! -f $quectel/QMIThread.c ]]; then
    echo 'Run make package/modem-pro/prepare with the OpenFi defconfig first.' >&2
    exit 1
fi
