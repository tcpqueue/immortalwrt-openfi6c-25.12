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
3866b18, 185ccd1 and 84b5dc5 (standalone release 27).
This firmware keeps the separate OpenFi integration described above.

For bundled QMI/MBIM sessions in auto mode, the new modemd protocol
reports both address families through netifd. The event handoff takes
inspiration from FUjr/QModem at cf4185da37e4b4c55d91508b359baaccb0ed8a86.
It has no dependency on QModem. Existing netifd route and DNS settings are
preserved. DHCP Ethernet and FM350 static configuration stay separate.

Revision 31 follows the mainline USB qmi_wwan link mode when encoding
the WDA Set Data Format request. Quectel and Fibocom request Raw IP
without aggregation on a plain raw_ip=Y device. An existing QMAP mux
continues to use the vendor encoder. See files/third_party/modemd-wda.h
and tests/qmi-format.sh for the request and wire-format checks.

The Quectel build uses the same archive and hash as the ImmortalWrt feed.
The package downloads the original archive and applies quectel-patches/
during preparation. Consult the archive's NOTICE and individual source
headers for the vendor's terms.

- https://sources.immortalwrt.org/quectel-cm-1.6.8.tar.gz
- SHA-256 30de214fe17c7930774dbb48113a26ffa3a68fd2918badc69b71e12dbd729032
