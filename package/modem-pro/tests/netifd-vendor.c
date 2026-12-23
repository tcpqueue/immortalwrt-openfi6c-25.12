/* Invoke the actual dialer entry points with inert test doubles for OS effects. */
#include <arpa/inet.h>
#include <assert.h>
#include <errno.h>
#include <stdarg.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include "QMIThread.h"

/* Fail rather than accessing a real interface, launching a client, updating DNS
 * or setting an address/route. Only link-up requests on the fixture are allowed. */
static void unexpected(const char *what) {
    fprintf(stderr, "unexpected side effect: %s\n", what);
    exit(124);
}
int __wrap_system(const char *cmd) {
    if (strcmp(cmd, "ifconfig fake0 up") && strcmp(cmd, "ifconfig fake0_1 up") &&
        strcmp(cmd, "ip link set dev fake0 up") && strcmp(cmd, "ip link set dev fake0_1 up"))
        unexpected(cmd);
    return 0;
}
int __wrap_access(const char *name, int mode) { errno = ENOENT; return -1; }
int __wrap_open(const char *name, int flags, ...) { errno = ENOENT; return -1; }
int __wrap_socket(int domain, int type, int proto) { errno = ENODEV; return -1; }
#define REJECT(sym) void __wrap_##sym(void) { unexpected(#sym); }
REJECT(ioctl)
REJECT(popen)
REJECT(pthread_create)
REJECT(update_resolv_conf)
REJECT(if_set_network_v4)
REJECT(if_set_network_v6)
REJECT(if_flush_v4_addr)
REJECT(if_flush_v6_addr)
REJECT(if_link_down)
REJECT(if_set_mtu)
REJECT(fibo_bridge_mode_detect)
REJECT(meig_bridge_mode_detect)
REJECT(ql_bridge_mode_detect)
REJECT(ql_get_netcard_carrier_state)
REJECT(mask_to_prefix_v4)
REJECT(ipaddr_to_string_v4)
REJECT(ipaddr_to_string_v6)
FILE *logfilefp;
#if defined(QUECTEL) || defined(MEIG)
const char *get_time(void) { return "mock"; }
#else
void dbg_time(const char *fmt, ...) {}
#endif
#ifdef QUECTEL
#include "mbim-convert.h"
const struct request_ops qmi_request_ops = {0}, mbim_request_ops = {0}, atc_request_ops = {0};
void no_trunc_strncpy(char *dest, const char *src, size_t size) { snprintf(dest, size, "%s", src); }
#elif defined(FIBOCOM)
int if_link_up(const char *name) { assert(!strncmp(name, "fake0", 5)); return 0; }
#elif defined(SIMCOM)
char *qmichannel;
#endif

/* QMI runtime settings encode IPv4 as a little-endian integer. IPv6 fields
 * are network-order bytes. MBIM values use the dialer's own converters. */
static uint32_t ip4(const char *text, int mbim) {
    uint32_t value;
    assert(inet_pton(AF_INET, text, &value) == 1);
#ifdef QUECTEL
    if (mbim) return mbim2qmi_ipv4addr(value);
#endif
    return htole32(ntohl(value));
}
static void ip6(unsigned char *dst, const char *text, int mbim) {
    unsigned char bytes[16];
    assert(inet_pton(AF_INET6, text, bytes) == 1);
#ifdef QUECTEL
    if (mbim) { mbim2qmi_ipv6addr(bytes, dst); return; }
#endif
    memcpy(dst, bytes, 16);
}
int main(int argc, char **argv) {
    PROFILE_T profile = {0};
    int mux, mbim;
    assert(argc == 4);
    mux = !strcmp(argv[1], "mux");
    mbim = !strcmp(argv[2], "mbim");
#ifdef QUECTEL
    strcpy(profile.usbnet_adapter, "fake0");
    if (mux) strcpy(profile.qmapnet_adapter, "fake0_1");
    profile.request_ops = mbim ? &mbim_request_ops : &qmi_request_ops;
#else
    profile.usbnet_adapter = "fake0";
#if !defined(SIMCOM)
    if (mux) profile.qmapnet_adapter = "fake0_1";
#endif
#endif
    if (strcmp(argv[3], "6")) {
        profile.ipv4.Address = ip4("100.71.38.217", mbim);
        profile.ipv4.Gateway = ip4("100.71.38.193", mbim);
        profile.ipv4.DnsPrimary = ip4("192.0.2.7", mbim);
        profile.ipv4.DnsSecondary = ip4("203.0.113.19", mbim);
        profile.ipv4.SubnetMask = ip4("255.255.255.224", 0);
#ifdef QUECTEL
        if (mbim) profile.ipv4.SubnetMask = mbim2qmi_ipv4addr(0xffffffe0u);
#endif
    }
    if (strcmp(argv[3], "4")) {
        ip6(profile.ipv6.Address, "2001:db8:cafe:12::37", mbim);
        ip6(profile.ipv6.Gateway, "fe80::2", mbim);
        ip6(profile.ipv6.DnsPrimary, "2001:db8::a", mbim);
        ip6(profile.ipv6.DnsSecondary, "2001:db8::b", mbim);
        profile.ipv6.PrefixLengthIPAddr = 64;
    }
    udhcpc_start(&profile);
    udhcpc_stop(&profile);
    return 0;
}
