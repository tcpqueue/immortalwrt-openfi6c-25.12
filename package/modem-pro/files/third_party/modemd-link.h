/* QMI reports IPv4 and IPv6 separately. Keep a working family up while
 * the other connects or disconnects, and publish the whole lease each time. */
#ifndef MODEMD_LINK_H
#define MODEMD_LINK_H

#include "modemd-netifd.h"

static int modemd_managed(void)
{
    const char *iface = getenv("MODEMD_INTERFACE");
    return iface && *iface;
}

static void modemd_link_change(PROFILE_T *profile, const char *device,
        UCHAR status4, UCHAR status6, int *previous,
        void (*start)(PROFILE_T *), void (*stop)(PROFILE_T *))
{
    enum { V4 = 1, V6 = 2 };
    int old = *previous;
    int link = 0;

    /* Query only new sessions. A failed query for the joining family must
     * not erase addresses or DNS from the established one. */
    if (status4 == QWDS_PKT_DATA_CONNECTED) {
        if (old <= 0 || !(old & V4))
            requestGetIPAddress(profile, IpFamilyV4);
        if (profile->ipv4.Address)
            link |= V4;
    }
    if (status6 == QWDS_PKT_DATA_CONNECTED) {
        if (old <= 0 || !(old & V6))
            requestGetIPAddress(profile, IpFamilyV6);
        if (memcmp(profile->ipv6.Address, (unsigned char[16]){0}, 16))
            link |= V6;
    }
    if (!(link & V4))
        memset(&profile->ipv4, 0, sizeof(profile->ipv4));
    if (!(link & V6))
        memset(&profile->ipv6, 0, sizeof(profile->ipv6));

    if (link == old)
        return;
    *previous = link;
    if (!link)
        stop(profile);
    else if (old <= 0)
        start(profile);
    else
        modemd_event(device, profile); /* Do not cycle the live interface. */
}
#endif
