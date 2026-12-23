/* The four bundled dialers expose the same PDP fields after link setup.
 * Leave address assignment, routes and DNS to netifd on managed links. */
#ifndef MODEMD_NETIFD_H
#define MODEMD_NETIFD_H

#include <arpa/inet.h>
#include <errno.h>
#include <spawn.h>
#include <stdio.h>
#include <stdlib.h>
#include <sys/wait.h>

#ifndef MODEMD_EVENT_PATH
#define MODEMD_EVENT_PATH "/usr/lib/modemd/netifd-event"
#endif

extern char **environ;

static int modemd_event(const char *device, const PROFILE_T *profile)
{
    char *iface = getenv("MODEMD_INTERFACE");
    char *args[15] = { MODEMD_EVENT_PATH, profile ? "up" : "down", iface, (char *)device };
    char ip4[4][INET_ADDRSTRLEN], ip6[4][INET6_ADDRSTRLEN], len4[4], len6[4];
    int rc, status, i;
    pid_t pid;

    if (!iface || !*iface)
        return getenv("MODEMD_NETIFD_DHCP") != NULL;

    if (profile) {
        const IPV4_T *v4 = &profile->ipv4;
        const IPV6_T *v6 = &profile->ipv6;
        uint32_t a4[] = { v4->Address, v4->Gateway, v4->DnsPrimary, v4->DnsSecondary };
        const void *a6[] = { v6->Address, v6->Gateway, v6->DnsPrimary, v6->DnsSecondary };
        snprintf(len4, sizeof(len4), "%d", __builtin_popcount(v4->SubnetMask));
        snprintf(len6, sizeof(len6), "%u", (unsigned)v6->PrefixLengthIPAddr);
        args[5] = len4;
        args[10] = len6;
        for (i = 0; i < 4; i++) {
            uint32_t addr = htonl(a4[i]);
            inet_ntop(AF_INET, &addr, ip4[i], sizeof(ip4[i]));
            inet_ntop(AF_INET6, a6[i], ip6[i], sizeof(ip6[i]));
            args[i ? 5 + i : 4] = ip4[i];
            args[i ? 10 + i : 9] = ip6[i];
        }
    }
    rc = posix_spawn(&pid, args[0], NULL, NULL, args, environ);
    if (rc == 0) {
        do {
            rc = waitpid(pid, &status, 0);
        } while (rc < 0 && errno == EINTR);
        /* A vendor SIGCHLD handler may already have reaped our child. */
        if (rc < 0 && errno == ECHILD)
            return 1;
        if (rc > 0)
            rc = WIFEXITED(status) ? WEXITSTATUS(status) : -1;
    }
    if (rc != 0)
        fprintf(stderr, "modemd: netifd %s for %s failed (%d)\n", args[1], iface, rc);
    return 1;
}
#endif
