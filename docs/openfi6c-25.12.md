# OpenFi 6C：25.12 / Linux 6.12 迁移

硬件依据为 OpenWrt01/immortalwrt-mt798x-24.10 的 openwrt-24.10-6.6 分支，提交 e31e61fc2d6396f290e18cc8fef6f90d29bace61；采用第二版 defconfig/mt7981-ax3000-openfi6c.config。一、二版的关键引脚、分区一致，第二版增加 GPIO11 的 modem LED。

目标为 chasey-dev/immortalwrt-mt798x-rebase 的 25.12 分支，初始迁移基线为提交 dea037c4c6bb81acbf2d6e637c4e1f1abd4e9414（Linux 6.12.103）；2026-12-23 已同步至 6b6cb49719cc3ec228ee373fe767ddf48c525a70，Linux 6.12.118。迁移配置保留官方 MT7981 硬件选项，驱动采用目标仓库 MT WiFi 7.6.7.3 和 mt7981-fw-20260601 固件。

## 硬件迁移

- 使用目标仓库的 mt7981b.dtsi、6.12 公共补丁和 NVMEM fixed-layout 格式，不覆盖为旧 mt7981.dtsi。
- 保留原有 Flash 分区地址：Factory 位于 0x180000，大小 0x200000；UBI 位于 0x680000，大小 0xe980000。保留目标仓库对 Factory、引导及厂商配置分区的只读保护。
- WiFi 绑定 mediatek,wbsys，通过 mediatek,mtd-eeprom 从 Factory 偏移 0 读取。避免原 mt76 的 4 KiB NVMEM cell 限制闭源驱动读取范围。公共设备树已有 conninfra、WED 和保留内存支持。
- 双频 MAC 按原目标板定义，由 Factory+4 的基准 MAC 加 2、加 3 得到，写入 ra0/rax0 对应 DAT；已设置的有效 MAC 保留。
- 保留目标仓库 USB regulator 控制 GPIO8，替代旧 hub_reset 导出；同一引脚只由一个驱动持有。
- GPIO9/10/12 保持官方极性，并使用 lte_power、lte_reset、lte_reset_2 名称与管理插件对接。LED 使用 system、internet、wifi、modem。
- 禁用公共 pwm-fan 节点，启用 PWM0/PWM1 pinctrl。由 OpenFi 服务独占两路反向 25 kHz PWM。
- 使用此前修复的 LuCI 插件：CPU 四点曲线、5% 最低输出、启动助推、过热全速、PWM 初始化重试、表单校验修复、开关控制模块或 LED。2026.10.15-r1 起页面为 LuCI JavaScript 视图，只依赖 luci-base。
- 不迁移官方插件的旧 opkg 软件源和生产测试工具；不包含 qcserial，也不加入 PCIe 模块驱动。

## 网络预设与加速

本分支只注册实体网口对应的 GMAC1，Linux 将它编号为 eth0。旧固件同时注册 GMAC0/1，实体口编号为 eth1；因此不能直接沿用旧名称。

实体 eth0 只用于 br-lan。原 OpenFi 自动 WAN 服务与热插拔脚本已移除。modemd 在启动和轮询时发现模组，通过总线拓扑匹配串口、控制口和数据网卡。

- ECM、RNDIS 和 NCM 通常由 netifd 在 modem0、modem0_6 上运行 DHCP 和 DHCPv6。没有 AT 口时，只有一张符合条件的 USB 以太网卡才会启用 DHCP。排除 eth0、QMI、MBIM 和已有其他上行配置的网卡。
- 默认主机拨号模式下，移远 QMI 用 quectel-CM，广和通 QMI 用 fibocom-dial，MBIM 用 quectel-CM。厂商程序建立数据连接，modemd 协议把地址、网关和 DNS 交给 netifd。FM350 的静态地址特例保留。可在 LuCI 的网络接口中查看实际协议。
- 默认加入 fw4 的 wan 区，新建蜂窝接口的 metric 为 20。保留 modemN、modemN_6 名称给自动组网。手工接口请使用其它名称。完全手工管理时，在 /etc/modemd/config.toml 的 [net] 段设置 auto_wan = false 并重启服务，检查已有接口。
- 升级只停用带 openfi_usb_auto 标记且协议与设备仍匹配旧记录的自动 WAN 及其配套 WAN6。已经手工改变协议或设备的上行保留。

新仓库 hnat-detect 在接口上线后识别外部 WAN，选择实体 GMAC 作为 PPD，并建立 rxppd 加入 LAN 桥用于回送；不需要复制旧设备树中的空 GMAC0。已选择 kmod-mediatek_hnat、kmod-warp、hnat-detect 和 kmod-dummy。USB 收发及协议解封装仍由 CPU/驱动处理，符合条件的转发/NAT 才进入 PPE。接口注册或加入桥不等于已实测硬件流表绑定。

## 5G 雷达检测（DFS）

默认 5G 配置不做雷达检测：wifi-profile 的 mt7981.dbdc.b1.dat 为 DfsEnable=0，驱动的 DfsRadarChannelCheck 因此始终返回假，启动和切换信道时不进行 CAC 等待，也不会因雷达改变信道或带宽；CERegCacEn 未设置，同样不启用。无线后端默认 5G 为 HE160，国家码 CN 下使用 36–64，其中 52–64 在国内规定须做雷达检测，请按当地法规决定是否改为 HE80 或固定 36–48、149–161 信道。

编译选项 MTK_MT_DFS_SUPPORT 保持开启。该版本 MT WiFi SDK 在关闭此项时无法编译（WARP 与 WAPP 头文件引用 DFS_AVAILABLE_LIST_CH_NUM、PDFS_PARAM），运行时开关已足以关闭雷达检测。

## 构建

在现有 WSL Linux 原生项目目录执行（先按 README 创建 CPython 3.12.14 虚拟环境）：

```sh
source scripts/openfi-env.sh
cp defconfig/mt7981-ax3000-openfi6c.config .config
make defconfig
make download -j16
make -j16
```

## 软件组合

新增第三方源码直接保存在 package/modem-pro、package/passwall2、package/passwall-packages、package/qfirehose、package/tailscale-community、package/openlist、package/luci-theme-aurora 和 package/user-apps。没有添加第三方 feed；标准 feeds 继续提供公共库及构建工具。`./scripts/feeds install -a` 会保留 package 中已有的源码；不要添加 `-f` 强制覆盖。

- 仅选 PassWall2 26.12.1-r1、Xray 26.12.22 和 HAProxy 3.2.28，保留规则数据与所需依赖。标准 LuCI feed 中仍可选装 PassWall 一代，板级配置及固件不包含它。
- modem-pro 0.2.300-31 和 LuCI 设备中心。仅保留 ADB 客户端，不启用 TP-Link 的 adb-enablemodem 服务或独立 quectel-cm。
- 模组工具：adb 5.0.2、qfirehose 1.4.21（来自 QModem）、minicom 2.9。
- 社区版 Tailscale LuCI，核心 1.106.4，OpenList LuCI 4.2.4，核心及前端 4.2.10。
- DiskMan 0.2.13、SMART/分区工具；Samba4 4.22.7；TimeWOL 和 etherwake。
- MTK EQoS、TurboACC、HNAT、WED 相关模块；网页终端、uHTTPd 设置、HTTPS LuCI、nftables UPnP。
- LuCI Statistics 和 collectd：CPU、内存、负载、接口、无线、Ping、温度、运行时间及 RRD。接口采集排除 lo，其余接口自动覆盖；Ping 默认沿用上游 localhost，可在页面中改为需要监测的目标。RRD 默认写入 /tmp。
- 防火墙、APK 软件包管理、IPv6、PPPoE；Aurora 1.4.4、Bootstrap 和上述插件中文包。全新配置默认使用 Aurora。从使用 Orchard 的 2026-10-14 固件保留配置升级时，Aurora 重新注册为默认主题，残留的 Orchard 主题项被删除；所选主题已不存在时回到 Aurora（target/linux/mediatek/filogic/base-files/etc/uci-defaults/97-openfi-theme）。
- htop、nano、curl、tcpdump、tcping、ethtool、lscpu、lsof、lm-sensors、CoreMark、SFTP 服务。

源码提交和路径见 [软件来源记录](openfi6c-app-sources.txt)，各插件源码已直接包含在本仓库中。未复制官方仓库的旧软件源。当前源码的模组兼容性尚待实机验证。

直接复制的 LuCI 软件包及翻译使用显式版本号；没有上游发行版本号的插件采用源码提交日期和提交号，避免脱离原 Git 目录后自动版本变成 0。完整记录见 docs/openfi6c-app-sources.txt。

Xray、OpenList 和 Tailscale 使用 package/build-tools/golang 提供的 Go 1.27.5。标准 feeds 的 Go 1.26 保留供其他软件使用。

## 验证状态

已应用目标仓库全部内核准备补丁，并将新设备树编译为 DTB。检查覆盖闭源 WiFi 绑定、分区地址、GPIO/LED、PWM 所有权、双频 MAC 生成和保留手动值、旧版 WAN 迁移、手工上行保留、风扇控制及目标 25.12 CBI 解析器。

复查命令：先准备项目 .venv（uv venv --python 3.12.14 .venv），执行 make target/linux/prepare，再运行 bash scripts/check-openfi6c.sh。

2026-09-12 已完成 make download -j16 和 make -j16，工具链、Linux 6.12.103、MT WiFi 和 OpenFi 插件均构建通过。已解包 sysupgrade 固件核对驱动模块、插件、网络脚本、启动项、实际设备树和 SHA-256。mt_wifi.ko 的模块依赖包含 mtkhnat，启动加载 MT WiFi 时会解析加载 HNAT。qcserial 未编入。

同日完成上述完整软件组合的多线程下载和构建，最终 make -j16 返回 0。已核对固件 manifest、全部请求的插件和中文翻译、Xray/HAProxy/Tailscale/OpenList/Samba 等实际可执行文件及 collectd 模块。未包含独立 V2Ray、Shadowsocks、Sing-box 核心，LuCI 源码版本均非 0。

随后完成单 MAC USB HNAT 修正：在 MAC 有效性检查之前识别 QDMA/WDMA 回送，使用实际存在的硬件 MAC；NETSYS V2 解析完整四位源端口。设备树显式设置 LAN/PPD eth0、硬件 WAN/LAN2 不匹配占位“/”，防止 USB eth1/eth2 被误分类。160 组实际 RX 分派代码测试及完整构建通过；从升级包提取的内核与本次 Image 完全一致，实际 DTB 的上述属性核对通过。依据和边界见 openfi6c-usb-hnat.md。

当前 sysupgrade 的 SHA-256：e02a228bf4dd8ea2bf08670aef57f1f8d51d21ea2b02da1259b94ab68640e597。Release 文件名为 OpenFi6C-25.12-20260912-USBHNAT-sysupgrade.bin。

2026-09-12 已收到实机使用正常、USB 硬件加速可用的反馈；尚未记录标准化吞吐或射频测试数据。设备树编译的几项警告来自公共 SoC 节点；运行检查脚本后可在 `.build-local/dtc.log` 查看。

2026-10-13 同步上游 468e251 并更新 PassWall2 26.10.1、Xray 26.10.10、Tailscale LuCI d9a3954、OpenList OpenWrt 4bf7266、Go 1.27.2 及 OpenFi 插件 2026.10.13-r1，并以 Orchard 0.3.0-r1 替换 Aurora 后，make download -j16 和 make -j16 返回 0，Xray 实际由 Go 1.27.2 编译，check-openfi6c.sh 与软件包选择检查通过。5119 按上游新的收包代码重写，详见 openfi6c-usb-hnat.md。Orchard 已在 ImmortalWrt 25.12.2 x86 虚拟机检查登录、状态、系统、网络、防火墙和 OpenFi 页面的浅色、深色及手机布局。该版本升级包约 89.70 MiB，SHA-256 为 41a7e3ad09ae7e5813e27e4bba6ad2f8c6ae934691c584d5576c7dcbcd893f16，尚未实机验证。

2026-10-15 以 Aurora 1.4.0 替换 Orchard，OpenFi 插件改为 LuCI JavaScript 视图（2026.10.15-r1），在线软件源改用 mirrors.pku.edu.cn 并去掉 video 源后，make download -j16 和 make -j16 返回 0，check-openfi6c.sh 与软件包选择检查通过。解包 sysupgrade 核对 distfeeds、apk 签名公钥、主题、OpenFi 文件和 5G 默认 DfsEnable=0。软件清单与 2026-10-14 版相比仅 luci-app-openfi、其中文包版本及主题不同。升级包约 89.84 MiB，SHA-256 为 ba613a7f8dfa878eab9fb3e49384dc51a136efead25317ae20c1c090a80654aa，尚未实机验证。

2026-10-18 在 OpenFi 6C 实机（RM520N-EU，ECM）上运行 2026-10-15 版：启动、千兆网口、2.4G/5G WiFi、usb0 DHCP（IPv4/IPv6）、USB HNAT 上下行 BIND、风扇服务和 USB 存储挂载均正常，驱动读取的 EEPROM 与 Factory 分区一致。按实机 dmesg 为 MT WiFi 7.6.7.3 增加补丁 042（ACK/CTS 超时功能关闭时跳过设置）和 043（2.4G 查询 80/160MHz 信道组时不再报 invalid ch_band），l1profile 补充 INDEX0_debug_level=1 与 INDEX0_debug_option=1:0:0:1；补丁驱动已上机重启验证，上述误报均消失。make -j16 返回 0，软件清单与 2026-10-15 版一致。升级包约 89.84 MiB，SHA-256 为 0a99af39ca829640602d4082fba63792329a1fef9f35119bf8ce1f9538287590。

2026-10-18-r2 新增 adb、qfirehose、minicom 和 PassWall 26.10.16-r2（仅 Xray、nftables、HAProxy、Geoview，引入 dns2socks、microsocks、ipt2socks），PassWall2 同步至 e378885，openwrt-passwall-packages 同步至 3ab1385（Xray 26.10.17，仍用 golang1.27/host）。make download -j16 和 make -j16 返回 0，check-openfi6c.sh 与软件包选择检查通过；解包核对 adb、qfirehose、minicom、xray（go1.27.2）及两个 PassWall 的界面与中文包。升级包约 89.86 MiB，SHA-256 为 8cfde1440a6e6f373d09d6f3b7978bc7a36744f6f312ca6fb0dc5176e6ac1800，尚未实机刷写。

从此前 24.10 固件升级时，先备份配置，建议不保留旧配置。新版实体接口从旧 eth1 变为 eth0，并使用新的无线配置后端，直接保留旧 network/wireless 可能使网络预设无法生效。

## 2026-12-23 版本更新

- 基于本仓库默认分支的 efe82d21，将 chasey-dev/immortalwrt-mt798x-rebase 的 25.12 从 468e251661cb46face4ca0c961238282a6eaaa0a 同步至 6b6cb49719cc3ec228ee373fe767ddf48c525a70。内核 6.12.118，保留 OpenFi 的设备树、风扇和无线适配，按新版驱动上下文刷新 5119 补丁。
- 单独回移 [OpenWrt 87215b42](https://github.com/openwrt/openwrt/commit/87215b42ce7cfd2f43a9423788184a74e09917f0)，解决多提供者依赖在 Kconfig 中产生的递归。当前 feeds 提交见 feeds.conf.default。
- 移除自带 PassWall 一代及其翻译，仅保留 PassWall2，依赖清单见 openfi6c-app-sources.txt。
- 从本仓库 4bf1202d 提取 modem-pro、MT5700M-CN 适配、仅 LAN 的板级初始化及旧 WAN 迁移。固件版增量见 package/modem-pro/SOURCE.md。原 openfi-usb-wan 服务、热插拔脚本和初始化脚本均已移除。保留原有有线 LAN 与风扇、供电控制。
- 主机测试需进入 package/modem-pro，运行 go test -race ./... 和 go vet ./...。仅模拟 UCI、sysfs 和服务控制，未覆盖真实网络、运营商、硬件加速及刷写。
- 新增 [Raw-IP 双向回送适配和 LuCI 统计](openfi6c-usb-hnat.md)，保留原有以太网模式。
- modem-pro 0.2.300-31 对齐主线 qmi_wwan 网卡与移远、广和通的 WDA 请求。两家默认单路使用 Raw-IP，已配置 QMAP 时沿用厂商路径。见[编译与测试](build-openfi6c.md)。
