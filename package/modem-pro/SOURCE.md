# OpenFi 6C modem-pro

Upstream: https://github.com/tcpqueue/modem-pro.git
Commit: 9866ff4bc14be4d359899194b700c6a6d8fcab20

The OpenFi starting point is the modem-pro directory from firmware commit
4bf1202d, version 0.2.300-29. It adds the MT5700M-CN USB and NDIS support,
split DHCP and DHCPv6, LuCI authentication and optional TLS. It omits the
vendor diagnostics, signing material and unrelated build tools.

Revision 30 incorporates the local modem-pro fixes for dialing, UCI, saves,
scheduling and shutdown, plus the missing LuCI views. On OpenFi, modemd
handles USB Ethernet without an AT port, skips uplinks already in use,
and uses the fw4 WAN zone without legacy firewall.user DNS redirection.
The separate TP-Link adb-enablemodem service is not required on this board.

Shared fixes are also recorded in local tcpqueue/modem-pro commits
3866b18 and 185ccd1c454ad237a61abb508367f71d39868b45 (standalone release 27).
This firmware keeps the separate OpenFi integration described above.

For bundled QMI/MBIM sessions in auto mode, the new modemd protocol
reports both address families through netifd. The event handoff takes
inspiration from FUjr/QModem at cf4185da37e4b4c55d91508b359baaccb0ed8a86.
It has no dependency on QModem. Existing netifd route and DNS settings are
preserved. DHCP Ethernet and FM350 static configuration stay separate.
