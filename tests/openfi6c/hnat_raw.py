"""Run the patched qmi_wwan raw-IP path on host packet fixtures."""
import os
from pathlib import Path
import re
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[2]
DRIVER = os.getenv('HNAT_RAW_SOURCE')
if not DRIVER:
    KERNEL = next((ROOT / 'build_dir/target-aarch64_cortex-a53_musl/linux-mediatek_filogic').glob('linux-6.12.*'))
    DRIVER = KERNEL / 'drivers/net/ethernet/mediatek/mtk_hnat'
source = (Path(DRIVER) / 'hnat_nf_hook.c').read_text()
header = (Path(DRIVER) / 'nf_hnat_mtk.h').read_text()
probe = (Path(DRIVER) / 'hnat.c').read_text()


def function(name):
    return re.search(r'^static [^\n]+ ' + name + r'\(.*?\n}', source, re.M | re.S).group() + '\n'


assert 'module_param_named(rawip, hnat_rawip, bool, 0444)' in probe
assert 'of_machine_is_compatible("openfi,6c")' in probe
assert source.count('!hnat_ext_prepare(skb, state->in)') == 3
assert '!hnat_rawip_mtu_ok(skb, out)' in source
assert 'hnat_rawip_l2(hw_path.eth_dest, hw_path.eth_src' in source
assert 'return hnat_rawip_xmit(skb, dev)' in function('do_hnat_ge_to_ext')
assert 'foe_clear_all_bind_entries()' in source.split('case NETDEV_CHANGEMTU:')[1].split('break;')[0]

program = r"""
#include <arpa/inet.h>
#include <assert.h>
#include <linux/if_arp.h>
#include <linux/ip.h>
#include <linux/ipv6.h>
#include <stdbool.h>
#include <stdint.h>
#include <stdio.h>
#include <string.h>

typedef uint8_t u8;
typedef uint16_t u16;
typedef uint32_t u32;
#define __packed __attribute__((packed))
#undef htons
#define htons(v) __builtin_bswap16(v)
#define READ_ONCE(v) (v)
#define unlikely(v) (v)
#define FOE_MAGIC_EXT 3
#define VLAN_CFI_MASK 0x1000
#define VLAN_VID_MASK 0xfff
#define debug_level 0
#define trace_printk(...) printf(__VA_ARGS__)
enum { HNAT_USB_RAW_RX, HNAT_USB_RAW_TX, HNAT_USB_RAW_FALLBACK, HNAT_USB_LOOKUP_MISS };
static int count[4], cow_calls, ppd_ret, ppd_calls, xmit_ret, xmit_calls, vlan_calls;
static u8 ext_slot = 5;
#define hnat_usb_count(c) (++count[c])
static bool hnat_rawip = true;
struct device_driver { const char *name; };
struct device { struct device *parent; struct device_driver *driver; };
struct net_device {
    struct device dev;
    int type, flags, hard_header_len, addr_len, ifindex;
    unsigned mtu;
    u8 dev_addr[6];
    const char *name;
};
struct sk_buff {
    u8 *data, *head, *network, *mac;
    unsigned len, gso, transport, mac_len;
    int pkt_type, skb_iif;
    u16 protocol, vlan_tci, vlan_proto;
    bool frag_list, shared, encapsulation, nomem;
    _Alignas(8) u8 cb[48];
};
static struct device_driver driver = {"qmi_wwan"};
static struct device usb = {.driver = &driver};
static struct net_device raw = {
    .dev.parent = &usb, .flags = IFF_POINTOPOINT | IFF_NOARP | IFF_UP,
    .type = ARPHRD_NONE, .ifindex = 0x12345678, .mtu = 1420, .name = "wwan0"
};
static struct net_device lan = {
    .flags = IFF_UP, .type = ARPHRD_ETHER, .mtu = 1500, .ifindex = 7,
    .dev_addr = {2, 3, 4, 5, 6, 7}, .name = "eth0"
};
static struct net_device *g_rx_ppdev = &lan;
static struct { struct net_device *g_ppdev; } priv = {&lan}, *hnat_priv = &priv;

#define ether_addr_copy(a,b) memcpy(a,b,6)
#define put_unaligned_be32(v,p) do { u32 n = htonl(v); memcpy(p,&n,4); } while (0)
#define dev_get_by_index_rcu(ns,i) ((i) == lan.ifindex ? &lan : NULL)
#define get_index_from_dev(d) ext_slot
#define skb_shinfo(s) (s)
#define skb_shared(s) ((s)->shared)
#define skb_is_gso(s) ((s)->gso)
#define skb_gso_validate_network_len(s,m) ((s)->gso <= (m))
#define skb_headroom(s) ((s)->data - (s)->head)
#define skb_headlen(s) ((s)->len)
#define skb_network_offset(s) ((s)->network - (s)->data)
#define skb_reset_network_header(s) ((s)->network = (s)->data)
#define skb_set_network_header(s,n) ((s)->network = (s)->data + (n))
#define skb_set_transport_header(s,n) ((s)->transport = (n))
#define skb_reset_mac_header(s) ((s)->mac = (s)->data)
#define skb_reset_mac_len(s) ((s)->mac_len = (s)->network - (s)->mac)
#define skb_push(s,n) do { (s)->data -= (n); (s)->len += (n); } while (0)
#define pskb_may_pull(s,n) ((s)->len >= (n))
#define pskb_trim_rcsum(s,n) ((s)->len = (n), 0)
#define skb_vlan_tag_present(s) ((s)->vlan_tci)
#define skb_vlan_tag_get_id(s) ((s)->vlan_tci & VLAN_VID_MASK)
#define vlan_insert_tag(s,p,t) (vlan_calls++, NULL)
#define __vlan_hwaccel_clear_tag(s) ((s)->vlan_tci = 0)
#define ip_hdr(s) ((struct iphdr *)(s)->network)
#define ipv6_hdr(s) ((struct ipv6hdr *)(s)->network)
#define ip_is_fragment(ip) (ntohs((ip)->frag_off) & 0x3fff)
#define ipv4_is_multicast(a) ((ntohl(a) >> 28) == 14)
#define ipv4_is_lbcast(a) ((a) == UINT32_MAX)
#define ipv6_addr_is_multicast(a) ((a)->s6_addr[0] == 0xff)
#define dev_queue_xmit(s) (xmit_calls++, xmit_ret)
#define net_xmit_eval(n) ((n) == 2 ? 0 : (n))
#define hnat_ppd_xmit(s,p) (ppd_calls++, ppd_ret)
#define fix_skb_packet_type(s,d,e) assert(0)

static int skb_cow(struct sk_buff *s, unsigned n) {
    cow_calls++;
    if (s->nomem) return -1;
    n = (n + 3) & ~3U;
    if (skb_headroom(s) < n) {
        memmove(s->head + n, s->data, s->len);
        s->data = s->network = s->head + n;
    }
    return 0;
}
"""
program += header[header.index('#define HNAT_SKB_CB2'):header.index('#define MODEM_TO_CPU')]
program += ''.join(function(name) for name in (
    'hnat_rawip_dev', 'hnat_rawip_l2', 'hnat_rawip_flow', 'hnat_rawip_mtu_ok',
    'hnat_ext_prepare', 'hnat_rawip_xmit', 'do_hnat_ext_to_ge'))
learn = function('do_hnat_ext_to_ge2')
program += 'static void restore(struct sk_buff *skb, const struct net_device *dev) {\n'
program += learn[learn.index('set_from_extge(skb)'):learn.index('netif_rx(skb)')] + '}\n'
program += r"""
int main(void) {
    _Static_assert(sizeof(struct hnat_desc) <= FOE_INFO_LEN, "descriptor overlaps L2");
    u32 buf[1024] = {0};
    u8 *base = (u8 *)buf;
    struct sk_buff s = {.data = base, .head = base, .network = base, .len = 40,
                        .protocol = htons(ETH_P_IP), .skb_iif = 7};
    *ip_hdr(&s) = (struct iphdr){.version = 4, .ihl = 5, .protocol = IPPROTO_TCP, .tot_len = htons(40)};
    assert(hnat_rawip_dev(&raw) && !hnat_rawip_dev(&lan));
    hnat_rawip = false;
    assert(!hnat_rawip_dev(&raw));
    hnat_rawip = true;
    driver.name = "cdc_mbim";
    assert(!hnat_rawip_dev(&raw));
    driver.name = "qmi_wwan";
    raw.hard_header_len = 14;
    assert(!hnat_rawip_dev(&raw));
    raw.hard_header_len = 0;

    /* Small UDP flows must not bypass a smaller WAN MTU. */
    assert(hnat_rawip_flow(&s,&raw) && hnat_rawip_mtu_ok(&s,&raw));
    ip_hdr(&s)->protocol = IPPROTO_UDP;
    assert(hnat_rawip_flow(&s,&raw) && !hnat_rawip_mtu_ok(&s,&raw));
    lan.mtu = raw.mtu;
    assert(hnat_rawip_mtu_ok(&s,&raw));
    s.skb_iif = 0;
    assert(!hnat_rawip_mtu_ok(&s,&raw));
    ip_hdr(&s)->protocol = IPPROTO_ICMP;
    assert(!hnat_rawip_flow(&s,&raw));
    ip_hdr(&s)->protocol = IPPROTO_TCP;
    ip_hdr(&s)->daddr = htonl(0xe0000001);
    assert(!hnat_rawip_flow(&s,&raw));
    ip_hdr(&s)->daddr = 0;
    ip_hdr(&s)->frag_off = htons(0x2000);
    assert(!hnat_rawip_flow(&s,&raw));
    ip_hdr(&s)->frag_off = 0;
    s.len = 1421;
    assert(!hnat_rawip_flow(&s,&raw));
    s.len = 40;
    s.gso = 1200;
    assert(!hnat_ext_prepare(&s,&raw));
    s.gso = 0;
    s.vlan_tci = 1;
    assert(!hnat_ext_prepare(&s,&raw));
    s.vlan_tci = 0;
    s.shared = true;
    assert(!hnat_ext_prepare(&s,&raw));
    s.shared = false;
    s.nomem = true;
    assert(!hnat_ext_prepare(&s,&raw));
    assert(count[HNAT_USB_RAW_FALLBACK] == 4 && s.data == base);
    s.nomem = false;
    assert(hnat_ext_prepare(&s,&raw) && is_magic_tag_valid((&s)));
    assert(hnat_ext_prepare(&s,&raw) && cow_calls == 3); /* even with headroom */
    assert(hnat_ext_prepare(&s,&lan) && cow_calls == 3); /* ECM retains L2 */
    ext_slot = 0;
    u8 *data = s.data;
    assert(do_hnat_ext_to_ge(&s,&raw,"test") && s.data == data);
    assert(count[HNAT_USB_LOOKUP_MISS] == 1 && !ppd_calls);
    ext_slot = 5;
    struct sk_buff copy = s;
    copy.vlan_tci = 1;
    assert(!do_hnat_ext_to_ge(&copy,&lan,"test") && vlan_calls == 1 && !ppd_calls);
    copy = s;
    ppd_ret = -1;
    assert(!do_hnat_ext_to_ge(&copy,&raw,"test") && ppd_calls == 1 && !count[HNAT_USB_RAW_RX]);
    ppd_ret = 0;
    assert(!do_hnat_ext_to_ge(&s,&raw,"test"));
    assert(s.vlan_tci == (VLAN_CFI_MASK | ext_slot) && ppd_calls == 2);
    assert(count[HNAT_USB_RAW_RX] == 1 && s.mac_len == ETH_HLEN);
    struct ethhdr *eth = (void *)s.data;
    assert(!memcmp(eth->h_dest,lan.dev_addr,6) && eth->h_proto == htons(ETH_P_IP));
    assert(!memcmp(eth->h_source,"\x02\x51\x12\x34\x56\x78",6));
    assert(s.network[0] == 0x45 && s.data + ETH_HLEN == s.network);

    /* Model eth_type_trans + VLAN removal on the PPE learning return. */
    s.data += ETH_HLEN; s.len -= ETH_HLEN; s.vlan_tci = 0;
    skb_hnat_entry((&s)) = 113;
    skb_hnat_reason((&s)) = 15;
    restore(&s,&raw);
    assert(s.mac == s.data && s.network == s.data && !s.mac_len);
    assert(hnat_ext_prepare(&s,&raw) && cow_calls == 3);
    assert(skb_hnat_entry((&s)) == 113 && skb_hnat_reason((&s)) == 15);
    skb_hnat_iface((&s)) = FOE_MAGIC_EXT;
    assert(!do_ext2ge_fast_try(&raw,(&s)));

    /* Bound Ethernet return must leave USB as an untagged, unpadded IP packet. */
    s.len = 46; s.vlan_tci = 5; s.pkt_type = 3;
    assert(!hnat_rawip_xmit(&s,&raw) && xmit_calls == 1 && count[HNAT_USB_RAW_TX] == 1);
    assert(s.len == 40 && s.transport == 20 && s.data[0] == 0x45);
    assert(s.pkt_type == PACKET_HOST && !s.vlan_tci && !s.mac_len);
    s.len = 35;
    assert(hnat_rawip_xmit(&s,&raw) < 0 && xmit_calls == 1);
    s.len = 48; s.protocol = htons(ETH_P_IPV6);
    *ipv6_hdr(&s) = (struct ipv6hdr){.version = 6, .nexthdr = IPPROTO_UDP, .payload_len = htons(8)};
    assert(hnat_rawip_flow(&s,&raw));
    ipv6_hdr(&s)->daddr.s6_addr[0] = 0xff;
    assert(!hnat_rawip_flow(&s,&raw));
    ipv6_hdr(&s)->daddr.s6_addr[0] = 0;
    ipv6_hdr(&s)->nexthdr = IPPROTO_FRAGMENT;
    assert(!hnat_rawip_flow(&s,&raw));
    ipv6_hdr(&s)->nexthdr = IPPROTO_TCP;
    ipv6_hdr(&s)->payload_len = htons(2800); s.len = 2840;
    assert(hnat_rawip_xmit(&s,&raw) < 0);
    s.gso = 1421;
    assert(hnat_rawip_xmit(&s,&raw) < 0);
    s.gso = 1420; xmit_ret = 2;
    assert(!hnat_rawip_xmit(&s,&raw) && xmit_calls == 2 && count[HNAT_USB_RAW_TX] == 2);
    assert(s.transport == 40 && s.protocol == htons(ETH_P_IPV6));
    xmit_ret = -1;
    assert(!hnat_rawip_xmit(&s,&raw) && xmit_calls == 3 && count[HNAT_USB_RAW_TX] == 2);
    puts("HNAT raw-IP device, MTU, framing, learning, GSO and ownership tests passed");
}
"""
with tempfile.TemporaryDirectory(dir=ROOT) as work:
    out = Path(work) / 'hnat_raw'
    subprocess.run(['cc', '-std=gnu11', '-O2', '-Wall', '-Werror', '-fno-strict-aliasing',
                    '-fsanitize=undefined', '-fno-sanitize-recover=all', '-x', 'c', '-', '-o', out],
                   input=program, text=True, check=True)
    subprocess.run([out], check=True)
