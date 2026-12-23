/* Compile each dialer's actual static link handler. The modem and physical
 * link are stubs. All lease notifications still use the recording helper. */
#define main vendor_main
#include "main.c"
#undef main
#include <assert.h>

static int starts, stops, reads4, reads6, no_ipv6;
static const char *device;

int requestGetIPAddress(PROFILE_T *p, int family) {
    if (family == IpFamilyV4) {
        ++reads4;
        p->ipv4.Address = 0xc000020a;
        p->ipv4.DnsPrimary = 0xcb00710b;
    } else {
        assert(family == IpFamilyV6);
        ++reads6;
        if (no_ipv6)
            return -1;
        p->ipv6.Address[0] = 0x20;
        p->ipv6.Address[1] = 1;
        p->ipv6.DnsPrimary[0] = 0x20;
        p->ipv6.DnsPrimary[1] = 2;
    }
    return 0;
}
void udhcpc_start(PROFILE_T *p) { ++starts; modemd_event(device, p); }
void udhcpc_stop(PROFILE_T *p) { ++stops; modemd_event(device, NULL); }
#ifdef FIBOCOM
void udhcpc_start_pcie(PROFILE_T *p) { abort(); }
void udhcpc_stop_pcie(PROFILE_T *p) { abort(); }
#endif
#ifndef MEIG
void dbg_time(const char *fmt, ...) {}
#endif

int main(void) {
    PROFILE_T p = {0};
    const UCHAR up = QWDS_PKT_DATA_CONNECTED, down = QWDS_PKT_DATA_DISCONNECTED;
    p.qmichannel = "dummy";
    p.usbnet_adapter = "fake0";
#ifdef SIMCOM
    device = p.usbnet_adapter;
#else
    device = p.qmapnet_adapter = "fake0_1";
#endif
#ifdef FIBOCOM
    p.ipv4_flag = p.ipv6_flag = 1;
#else
    p.IsDualIPSupported = 1 << IpFamilyV6;
#endif
    usbnet_link_change(up, down, &p);
    if (!modemd_managed()) {
        usbnet_link_change(up, up, &p);
        usbnet_link_change(up, down, &p);
        usbnet_link_change(down, down, &p);
        assert(starts == 1 && stops == 1 && reads4 == 1 && reads6 == 1);
        return 0;
    }
    assert(starts == 1 && stops == 0 && reads4 == 1 && reads6 == 0);
    no_ipv6 = 1;
    usbnet_link_change(up, up, &p);
    no_ipv6 = 0;
    usbnet_link_change(up, up, &p);
    usbnet_link_change(up, up, &p);
    assert(reads4 == 1 && reads6 == 2);
    usbnet_link_change(up, down, &p);
    usbnet_link_change(up, up, &p);
    usbnet_link_change(down, up, &p);
    usbnet_link_change(0, up, &p); /* IPv4 redial */
    usbnet_link_change(up, up, &p);
    assert(starts == 1 && stops == 0 && reads4 == 2 && reads6 == 3);
    usbnet_link_change(0, 0, &p);
    usbnet_link_change(0, 0, &p);
    assert(stops == 1);
    return 0;
}
