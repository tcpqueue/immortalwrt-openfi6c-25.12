/* Run both vendors' QMAP detection and inspect the actual WDA wire message.
 * The test runner provides a synthetic sysfs and disables device ioctls. */
#include <assert.h>
#include <endian.h>
#include "QMIThread.c"

#ifdef QUECTEL
FILE *logfilefp;
void no_trunc_strncpy(char *out, const char *in, size_t size) { snprintf(out, size, "%s", in); }
const char *get_time(void) { return "test"; }
void ql_get_driver_rmnet_info(PROFILE_T *p, RMNET_INFO *info) { memset(info, 0, sizeof(*info)); }
#else
int __wrap_socket(int domain, int type, int protocol) { errno = EOPNOTSUPP; return -1; }
void dbg_time(const char *fmt, ...) {}
USHORT cpu_to_le16(USHORT x) { return htole16(x); }
UINT cpu_to_le32(UINT x) { return htole32(x); }
USHORT le16_to_cpu(USHORT x) { return le16toh(x); }
#endif

int main(int argc, char **argv)
{
    PROFILE_T p = {0};
    QMAP_SETTING settings = {0};
    PQCQMIMSG msg;
    const unsigned char *payload;
    unsigned char raw[] = { 0x10,1,0,0, 0x11,4,0,2,0,0,0,
                            0x12,4,0,0,0,0,0, 0x13,4,0,0,0,0,0 };
    int mux = !strcmp(argv[1], "mux");
    int ip = !strcmp(argv[1], "raw");

    p.pdp = CONFIG_DEFAULT_PDP;
#ifdef QUECTEL
    strcpy(p.usbnet_adapter, "wwan0");
    strcpy(p.qmichannel, "/dev/cdc-wdm0");
    p.hardware_interface = HARDWARE_USB;
    p.software_interface = SOFTWARE_QMI;
    ql_qmap_mode_detect(&p);
#else
    qmiclientId[QMUX_TYPE_WDS_ADMIN] = 1;
    p.usbnet_adapter = "wwan0";
    p.qmichannel = "/dev/cdc-wdm0";
    fibo_qmap_mode_detect(&p);
#endif
    assert(p.qmap_mode == mux);
    if (mux) {
        assert(!strcmp(p.qmapnet_adapter, "qmimux0") && p.muxid == 0x81);
        settings.rx_urb_size = p.qmap_size;
    }
    msg = ComposeQMUXMsg(QMUX_TYPE_WDS_ADMIN, QMIWDS_ADMIN_SET_DATA_FORMAT_REQ,
                         modemd_wda_format(&p), &settings);
    assert(msg);
    payload = (const unsigned char *)(&msg->MUXMsg.QMUXMsgHdr + 1);
    if (ip) {
        assert(le16_to_cpu(msg->MUXMsg.QMUXMsgHdr.Length) == sizeof(raw));
        assert(!memcmp(payload, raw, sizeof(raw)));
    } else if (mux) {
        assert(payload[7] == 2 && payload[11] == 0x12 && payload[14] >= 5);
        assert(payload[18] == 0x13 && payload[21] >= 5);
    } else {
        assert(payload[7] == 1 && payload[11] == 0x13 && payload[14] == 0);
    }
    free(msg);
    return 0;
}
