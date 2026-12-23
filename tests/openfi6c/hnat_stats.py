"""Run prepared HNAT slot, PPD ownership and debugfs code with a mock netdev."""
import os
from pathlib import Path
import re
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[2]
KERNEL = next((ROOT / 'build_dir/target-aarch64_cortex-a53_musl/linux-mediatek_filogic').glob('linux-6.12.*'))
DRIVER = Path(os.environ.get('HNAT_STATS_SOURCE', KERNEL / 'drivers/net/ethernet/mediatek/mtk_hnat'))
header = (DRIVER / 'hnat.h').read_text()
source = (DRIVER / 'hnat_nf_hook.c').read_text()
debug = (DRIVER / 'hnat_debugfs.c').read_text()
netdev = (KERNEL / 'include/linux/netdevice.h').read_text()


def section(text, start, end):
    pos = text.index(start)
    return text[pos:text.index(end, pos)]


def function(text, name):
    return section(text, name, '\n}') + '\n}\n'


# Both directions must use the same compact ID, independent of the Linux ifindex.
assert 'in->ifindex & VLAN_VID_MASK' not in source
assert 'dev->ifindex & UDF_PINGPONG_IFIDX' not in source
assert 'get_dev_from_index(skb->vlan_tci & VLAN_VID_MASK)' in source
assert 'entry.ipv4_hnapt.act_dp |= HNAT_MAPE_ID' in source
assert 'skb->vlan_tci = VLAN_CFI_MASK | HNAT_MAPE_ID' in source
assert 'debugfs_create_file("usb_stats", 0444' in debug
down = section(source, 'case NETDEV_GOING_DOWN:', 'case NETDEV_UNREGISTER:')
assert down.index('extif_put_dev(dev)') < down.index('foe_clear_all_bind_entries()')

preamble = r"""
#include <assert.h>
#include <errno.h>
#include <stdbool.h>
#include <stdint.h>
#include <stdio.h>
#include <string.h>
typedef uint8_t u8;
typedef uint16_t u16;
typedef uint64_t u64;
#define GENMASK(h,l) ((~0U >> (31-(h))) & (~0U << (l)))
#define BIT(n) (1u << (n))
#define unlikely(x) (x)
#define likely(x) (x)
#define IFNAMSIZ 16
#define VLAN_CFI_MASK 0x1000u
#define VLAN_VID_MASK 0xfffu
#define READ_ONCE(x) (x)
#define WRITE_ONCE(x,y) ((x)=(y))
#define smp_load_acquire(p) (*(p))
#define smp_store_release(p,v) (*(p)=(v))
#define spin_lock_bh(lock) assert(!locked++)
#define spin_unlock_bh(lock) assert(!--locked)
#define dev_hold(d) ((d)->refs++)
#define dev_put(d) assert((d)->refs-- > 0)
#define dev_of_node(ptr) (dev->internal)
#define of_device_is_compatible(node,name) (node)
#define DECLARE_PER_CPU(type,name) static struct {type name;} stats[2]
#define this_cpu_inc(field) (++stats[cpu].field)
#define per_cpu(name,i) stats[i].name
#define for_each_possible_cpu(i) for (i=0; i<2; i++)
#define seq_printf(file,...) printf(__VA_ARGS__)
struct seq_file;
static int cpu, locked, mape_toggle;
struct netdev_queue { bool stopped; };
struct net_device {
    char name[IFNAMSIZ];
    int ifindex, refs, internal, real_num_tx_queues;
    struct netdev_queue q;
};
"""
defines = '\n'.join(re.findall(r'^#define (?:MAX_EXT_DEVS|MAX_EXT_PREFIX_NUM|UDF_PINGPONG_IFIDX|HNAT_EXT_GENERATION|HNAT_MAPE_ID|NET_XMIT_MASK)\s+.+', header + '\n' + netdev, re.M))
program = preamble + defines + '\n'
program += section(header, 'struct extdev_entry {', 'struct mtk_hnat {')
program += section(header, 'enum hnat_usb_counter', '#define HQOS_FLAG')
program += function(debug, 'static int usb_stats_show(')
program += r"""
struct mtk_hnat {
    struct extdev_entry ext_if[MAX_EXT_DEVS];
    const char *ext_if_prefix[MAX_EXT_PREFIX_NUM];
    u8 ext_count;
    struct net_device *g_wandev;
};
static struct mtk_hnat h = {.ext_if_prefix={"wwan","usb","eth"}}, *hnat_priv=&h;
"""
program += section(source, 'static inline u8 get_index_from_dev(', 'bool hnat_flow_entry_match(')
program += r"""
static void check_slot(struct net_device *dev) {
    u8 id = get_index_from_dev(dev);
    struct {struct {u8 act_dp;} ipv4_hnapt, ipv6_5t_route;} entry = {{128}, {128}};
    struct {u16 vlan_tci;} frame, *skb = &frame;
    assert(id && id != HNAT_MAPE_ID);
"""
program += re.search(r'skb->vlan_tci = VLAN_CFI_MASK \| id;', source).group()
for family in ('ipv4_hnapt', 'ipv6_5t_route'):
    program += re.search(rf'entry\.{family}\.act_dp &= ~UDF_PINGPONG_IFIDX;\s+entry\.{family}\.act_dp \|= id;', source).group()
    program += f'assert(entry.{family}.act_dp == (128 | id));\n'
    program += f'assert(get_dev_from_index(entry.{family}.act_dp & UDF_PINGPONG_IFIDX) == dev);\n'
program += r"""
    assert(get_dev_from_index(skb->vlan_tci & VLAN_VID_MASK) == dev);
}
static void test_slots(void) {
    struct net_device devices[MAX_EXT_DEVS + 1] = {0};
    struct net_device gmac = {.name="eth0", .internal=1}, wan = {.name="wan", .ifindex=7};
    struct net_device *a=&devices[0], *b=&devices[1];
    int indexes[] = {7, 127, 128, 135, 256, 4095, 4096, 65535, 100000};
    h.g_wandev = &wan;
    assert(!get_wandev_from_index(HNAT_MAPE_ID));
    mape_toggle = 1;
    assert(get_wandev_from_index(HNAT_MAPE_ID) == &wan);
    assert(!get_dev_from_index(HNAT_MAPE_ID));
    assert(!get_dev_from_index(0) && !get_dev_from_index(4095));
    assert(!extif_set_dev(&gmac, false));
    strcpy(h.ext_if[0].name, "fixed");
    h.ext_if[0].permanent = true;
    h.ext_count = 1;
    strcpy(a->name, "fixed");
    a->ifindex = 135;
    assert(extif_set_dev(a, false));
    assert(extif_set_dev(a, false) && a->refs == 1);
    check_slot(a);
    strcpy(b->name, "wwan0");
    b->ifindex = 7;
    assert(extif_set_dev(b, false));
    check_slot(b);
    u8 old=get_index_from_dev(b);
    assert(extif_put_dev(b) && !get_dev_from_index(old) && !b->refs);
    assert(!extif_put_dev(b));
    for (int i=0; i<256; i++) {
        snprintf(b->name, sizeof(b->name), "wwan%d", i);
        b->ifindex=indexes[i % (sizeof(indexes)/sizeof(indexes[0]))];
        assert(extif_set_dev(b, false));
        assert(!get_dev_from_index(old));
        assert(h.ext_count == 2);
        check_slot(a);
        check_slot(b);
        old=get_index_from_dev(b);
        assert(extif_put_dev(b) && !b->refs);
    }
    strcpy(b->name,"ra0");
    assert(!extif_set_dev(b,false));
    assert(extif_set_dev(b,true));
    check_slot(b);
    for (int i=2; i<MAX_EXT_DEVS; i++) {
        snprintf(devices[i].name, IFNAMSIZ, "usb%d", i);
        devices[i].ifindex=128*i+7;
        assert(extif_set_dev(&devices[i],false));
        check_slot(&devices[i]);
    }
    strcpy(devices[MAX_EXT_DEVS].name,"usb99");
    assert(!extif_set_dev(&devices[MAX_EXT_DEVS],false));
    assert(!devices[MAX_EXT_DEVS].refs);
    for (int i=0; i<MAX_EXT_DEVS; i++) {
        check_slot(&devices[i]);
        assert(extif_put_dev(&devices[i]) && devices[i].refs == 0);
    }
    assert(!locked);
}
#define NETDEV_TX_OK 0
#define NETDEV_TX_BUSY 16
#define HNAT_QDMA_NUM_QUEUES 16
#define min_t(t,a,b) ((a)<(b)?(a):(b))
#define skb_set_queue_mapping(s,q) assert((q)==3)
#define netif_running(d) ((d)->real_num_tx_queues != 0)
#define netdev_get_tx_queue(d,i) (&(d)->q)
#define netif_xmit_frozen_or_drv_stopped(q) ((q)->stopped)
#define dev_xmit_recursion() recurse
#define dev_xmit_recursion_inc() (++recurse)
#define dev_xmit_recursion_dec() (--recurse)
#define local_bh_disable()
#define local_bh_enable()
#define HARD_TX_LOCK(d,q,c)
#define HARD_TX_UNLOCK(d,q)
struct sk_buff {struct sk_buff *next; struct net_device *dev; int consumed;};
static struct sk_buff replacement, segment;
static int recurse, validation, result;
static void kfree_skb(struct sk_buff *s) { assert(s && !(s->consumed++)); }
static void kfree_skb_list(struct sk_buff *s) {
    for (; s; s=s->next) kfree_skb(s);
}
static struct sk_buff *validate_xmit_skb_list(struct sk_buff *s, struct net_device *d, bool *again) {
    if (validation == 1) {kfree_skb(s);return NULL;}
    if (validation == 2) {kfree_skb(s);return &replacement;}
    if (validation == 4) s->next = &segment;
    *again = validation == 3;
    return s;
}
"""
program += function(netdev, 'static inline bool dev_xmit_complete(')
program += r"""
static int netdev_start_xmit(struct sk_buff *s,struct net_device *d,struct netdev_queue *q,bool more) {
    if (dev_xmit_complete(result)) kfree_skb(s);
    return result;
}
"""
program += function(source, 'static int hnat_ppd_xmit(')
program += r"""
static void tx(int validation_case,int status,int stopped,int queues,int expected) {
    struct net_device dev = {.real_num_tx_queues=queues, .q.stopped=stopped};
    struct sk_buff pkt = {0};
    validation=validation_case;
    result=status;
    assert(hnat_ppd_xmit(&pkt,&dev)==expected);
    assert(pkt.consumed==1);
}
int main(void) {
    test_slots();
    tx(0,0,0,4,0);
    tx(0,NETDEV_TX_BUSY,0,4,-EBUSY);
    tx(0,0,1,4,-EBUSY);
    tx(0,-EIO,0,4,-EIO);
    tx(0,1,0,4,-EIO);
    tx(0,0,0,0,-ENETDOWN);
    tx(1,0,0,4,-ENOMEM);
    tx(2,0,0,4,-ENOMEM);
    assert(replacement.consumed==1);
    tx(3,0,0,4,-ENOMEM);
    tx(4,0,0,4,-ENOMEM);
    assert(segment.consumed==1);
    cpu=1;
    tx(0,0,0,4,0);
    recurse=1;
    tx(0,0,0,4,-ENETDOWN);
    return usb_stats_show(NULL,NULL);
}
"""
with tempfile.TemporaryDirectory(dir=ROOT / '.build-local') as tmp:
    binary = Path(tmp) / 'hnat-stats'
    subprocess.run(['gcc', '-std=gnu11', '-Wall', '-Werror', '-fsanitize=undefined',
                    '-fno-sanitize-recover=all', '-x', 'c', '-', '-o', binary],
                   input=program, text=True, check=True)
    lines = subprocess.check_output([binary], text=True).splitlines()
    actual = dict(line.split() for line in lines)
    expected = dict(raw_rx=0, raw_tx=0, raw_fallback=0, ppd_tx=2, ppd_busy=2,
                    ppd_validate_fail=4, ppd_error=4, lookup_miss=0, ext_full=1)
    assert actual == {key: str(value) for key, value in expected.items()}, actual

print('HNAT slots, VLAN/UDF, MAP-E, 256 reattachments, PPD ownership and counters passed')
