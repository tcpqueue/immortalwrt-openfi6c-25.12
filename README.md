# ImmortalWrt for OpenFi 6C

面向 OpenFi 6C 的社区固件，基于 [ImmortalWrt MT798x 25.12](https://github.com/chasey-dev/immortalwrt-mt798x-rebase/tree/25.12)。默认将唯一的千兆网口用作 LAN，通过 USB 蜂窝模块接入互联网。LuCI 集成模块管理、硬件加速统计、风扇曲线和实体开关设置。

**[下载固件](https://github.com/tcpqueue/immortalwrt-openfi6c-25.12/releases/latest)**　·　[版本记录](https://github.com/tcpqueue/immortalwrt-openfi6c-25.12/releases)　·　[编译指南](docs/build-openfi6c.md)　·　[问题反馈](https://github.com/tcpqueue/immortalwrt-openfi6c-25.12/issues/new/choose)

| 项目 | 当前版本 |
| --- | --- |
| 适用设备 | OpenFi 6C，设备标识 `openfi,6c`、`openfi,6c1` |
| 系统 | ImmortalWrt 25.12-SNAPSHOT · Linux 6.12.118 · mediatek/filogic |
| 硬件 | MediaTek MT7981B · 1 GB DDR4 · 256 MB NAND |
| 无线 | MediaTek MT WiFi 7.6.7.3 · 2.4 GHz / 5 GHz · WED |
| 蜂窝网络 | modem-pro 0.2.300-31 · QMI、MBIM、ECM、RNDIS、NCM |
| 管理界面 | LuCI · 中文 · Aurora / Bootstrap |

> [!IMPORTANT]
> 本版已完成编译、镜像校验及隔离环境测试。尚未在 OpenFi 6C 实机验证启动、运营商拨号和 QMI Raw-IP 双向硬件加速。升级前请备份配置并保留可用的旧版镜像。

## 安装与升级

发布文件为 **sysupgrade 升级镜像**，适用于已运行兼容系统、分区布局匹配的设备。首次从其他系统安装前，请先确认设备的引导方式与[分区布局](docs/openfi6c-25.12.md)。

1. 在同一版本的 [Release](https://github.com/tcpqueue/immortalwrt-openfi6c-25.12/releases/latest) 下载 `*-sysupgrade.bin` 和 `sha256sums`，核对 SHA-256。
2. 通过有线连接登录 LuCI，进入 **系统 → 备份 / 升级**，备份当前配置并上传镜像。机型校验失败时请停止升级。
3. 从 24.10 或 Linux 6.6 版本迁移时，实体网口名称和无线配置方式均有变化。建议保存 APN、无线及管理设置后取消保留配置，升级后重新设置。

保留配置升级时，迁移脚本仅停用仍带有旧 OpenFi 自动管理标记且设备和协议相符的 DHCP WAN 及其 WAN6。若原有手工接口已占用模块网卡，请先确认上行配置，避免两个接口重复申请地址。

## 首次使用

| 操作 | 入口与默认行为 |
| --- | --- |
| 连接设备 | 电脑连接唯一的网口并自动获取地址。全新配置的管理地址为 [192.168.1.1](http://192.168.1.1/)。首次登录请设置管理密码。 |
| 检查蜂窝网络 | 插入 SIM 卡并等待注册。在 **5G终端 → 设备中心** 检查模块状态，按运营商要求填写 APN。 |
| 检查上行接口 | 在 **网络 → 接口** 查看 `modem0` 的地址和网关。使用独立 DHCPv6 时还会出现 `modem0_6`。 |
| 管理硬件 | **OpenFi → OpenFi 6C** 提供四点温控曲线、风扇起转助推和实体开关设置。开关可控制模块电源或指示灯。 |
| 查看硬件加速 | **OpenFi → HNAT 状态** 显示驱动、网桥、全局流表绑定数、双向报文速率及异常计数。 |

设备中心默认使用 HTTP 9527 端口并要求 LuCI 登录。请在可信局域网内访问。无线默认配置关闭了 5 GHz DFS 雷达检测，使用前请根据当地要求设置地区、信道和带宽，详见[无线配置说明](docs/openfi6c-25.12.md#5g-雷达检测dfs)。

## 蜂窝网络

`eth0` 固定加入 `br-lan`。modem-pro 根据 USB 设备路径匹配控制口和数据网卡，创建蜂窝上行并加入防火墙的 `wan` 区。默认由 netifd 管理地址、路由和 DNS，新建上行的跃点数为 20。

| USB 工作模式 | 默认拨号或地址获取方式 |
| --- | --- |
| 移远 QMI | `quectel-CM` 建立数据连接，通过 `modemd` 协议上报地址 |
| 广和通 QMI | `fibocom-dial` 建立数据连接，通过 `modemd` 协议上报地址 |
| MBIM | `quectel-CM` 建立会话，部分模块需要显式配置 APN |
| ECM / RNDIS / NCM | 通常使用 DHCP 和 DHCPv6。无 AT 口时，仅在检测到唯一可用的 USB 以太网卡时自动配置。 |

具体协议取决于模块固件和 USB 工作模式。FM350 等机型保留专用配置。若需手工组网，在 `/etc/modemd/config.toml` 的 `[net]` 段设置 `auto_wan = false`，重启 `modemd` 并检查已有接口。详见 [modem-pro 配置](package/modem-pro/README-OpenWrt.md)。

### QMI Raw-IP 与硬件加速

主线 `qmi_wwan` 驱动下，移远和广和通默认单路 QMI 拨号使用 Raw-IP。拨号器根据网卡的实际模式向模块请求数据格式。若已启用 QMAP 复用，则保留原有复用路径。

本版为物理 Raw-IP 网卡增加双向 HNAT 适配。符合条件的 IPv4 / IPv6 TCP、UDP 单播流可交给 PPE 处理。USB 收发仍由 CPU 和驱动完成。`qmimux*` 等 QMAP 子接口不在本次适配范围内。UDP 上行的入口 MTU 大于出口 MTU 时，驱动跳过该方向的硬件绑定。

<details>
<summary>如何确认拨号路径和硬件命中</summary>

在路由器上执行以下只读命令。请按实际情况替换 `modem0` 和 `wwan0`。

```sh
ifstatus modem0
cat /sys/class/net/wwan0/qmi/raw_ip
cat /sys/class/net/wwan0/qmi/add_mux
ubus call luci.openfi hnat
```

若 `l3_device` 是物理网卡 `wwan0`，`raw_ip` 为 `Y` 且 `add_mux` 为空，符合默认单路 Raw-IP 路径。若上行使用 `qmimux0`，即使父口显示 `Y`，业务仍经过复用接口。

LuCI 每 3 秒采样，全局流表绑定数每 30 秒更新。下行计数包含学习包，上行计数为绑定回送后提交给网卡的包。确认单条连接是否双向命中，需要按地址和端口核对对应方向的硬件流表。详见 [HNAT 计数、实机测试与关闭方法](docs/openfi6c-usb-hnat.md)。

</details>

## 内置软件

| 类别 | 组件 |
| --- | --- |
| 网络与代理 | PassWall2 26.12.1、Xray 26.12.22、HAProxy 3.2.28、Tailscale 1.106.4 |
| 存储与共享 | OpenList 4.2.10、Samba4、DiskMan |
| 管理与监控 | LuCI Statistics、collectd、MTK EQoS、TurboACC、网页终端 |
| 模块维护 | ADB、QFirehose、Minicom、uqmi、umbim |

本版仅保留 PassWall2，默认关闭。完整版本及依赖见各 Release 的 `packages.manifest`。第三方软件来源和固定提交见[软件来源记录](docs/openfi6c-app-sources.txt)。

## 开发与反馈

- [从源码编译及运行测试](docs/build-openfi6c.md)
- [OpenFi 6C 设备树](target/linux/mediatek/dts/mt7981b-openfi-6c.dts) · [默认编译配置](defconfig/mt7981-ax3000-openfi6c.config) · [板级适配记录](docs/openfi6c-25.12.md)
- [USB HNAT 实现](docs/openfi6c-usb-hnat.md) · [风扇与开关](docs/openfi6c-fan-switch.md) · [LuCI 设备管理](package/mtk/applications/luci-app-openfi/)

提交问题时请提供固件版本、设备版本、模块型号和 USB 模式，并说明复现步骤。请先移除日志中的设备标识、手机号码、凭据和公网地址。

## 来源与许可

系统基于 [chasey-dev/immortalwrt-mt798x-rebase](https://github.com/chasey-dev/immortalwrt-mt798x-rebase/commit/6b6cb49719cc3ec228ee373fe767ddf48c525a70)，硬件适配参考 [OpenWrt01 的 24.10 分支](https://github.com/OpenWrt01/immortalwrt-mt798x-24.10/tree/openwrt-24.10-6.6)。各组件沿用原项目的版权声明和许可条款，详见 [LICENSES](LICENSES/) 和各组件的来源说明。
