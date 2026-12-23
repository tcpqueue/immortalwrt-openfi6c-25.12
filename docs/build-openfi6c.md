# 编译 OpenFi 6C 固件

建议使用 **Ubuntu 24.04 / WSL2**，16GB 内存并预留足够的 Linux 磁盘空间。WSL 下将项目放在 `~/project/` 等 Linux 原生目录，`/mnt/...` 仅用于与 Windows 传输文件。

## 构建依赖

```sh
sudo apt update
sudo apt install -y build-essential clang flex bison g++ gawk gcc-multilib \
  g++-multilib gettext git libncurses-dev libssl-dev libelf-dev zlib1g-dev \
  python3 python3-dev python3-setuptools python3-pyelftools python3-ply \
  rsync unzip file wget curl ca-certificates subversion swig cmake ninja-build \
  autoconf automake libtool pkgconf ccache help2man patch time xsltproc \
  zstd liblz4-tool libzstd-dev device-tree-compiler lua5.1 nodejs
```

## 获取源码

请预先安装 [uv](https://docs.astral.sh/uv/getting-started/installation/) 和 Node.js 22，项目使用 Python 3.12.14。

```sh
mkdir -p ~/project
cd ~/project
git clone -b 25.12 https://github.com/tcpqueue/immortalwrt-openfi6c-25.12.git
cd immortalwrt-openfi6c-25.12
uv venv --python 3.12.14 .venv
source scripts/openfi-env.sh
```

## 加载固定版本的 feeds 和设备配置

```sh
./scripts/feeds update -a
./scripts/feeds install -a
cp defconfig/mt7981-ax3000-openfi6c.config .config
make defconfig
uv run --no-project --python .venv/bin/python python scripts/check-openfi-packages.py
```

源码中已有的插件会优先使用。不要用 `feeds install -f` 覆盖它们，也不需要另加 PassWall2、OpenList 或 Tailscale feed。

## 下载与编译

移远 QConnectManager 1.6.8 由构建系统按固定 SHA-256 下载并应用仓库补丁。

```sh
make download -j"$(nproc)"
make -j"$(nproc)"
```

产物位于 `bin/targets/mediatek/filogic/`，升级文件名为 `immortalwrt-mediatek-filogic-openfi_6c-squashfs-sysupgrade.bin`。

## 回归测试

```sh
make target/linux/prepare
make package/modem-pro/prepare
bash package/modem-pro/tests/qmi-format.sh
bash package/modem-pro/tests/netifd-vendor.sh
bash package/modem-pro/tests/netifd.sh
bash scripts/check-openfi6c.sh
```

检查覆盖设备树、风扇控制、表单整数校验、旧版 WAN 迁移与 modem-pro 默认配置、**160 组 HNAT 收包分派用例**、Raw-IP 收发、外部接口槽位、PPD 错误处理和 LuCI 状态页。装有 ucode 和 fs 模块时，另运行 `ucode tests/openfi6c/hnat_status.uc` 检查状态后端。Go 1.27.5 编译配方已直接放入源码，供 Xray / OpenList 使用。

## 源码布局

| 路径 | 内容 |
| --- | --- |
| `defconfig/mt7981-ax3000-openfi6c.config` | 完整设备与插件配置 |
| `target/linux/mediatek/dts/mt7981b-openfi-6c.dts` | OpenFi 6C 设备树 |
| `target/linux/mediatek/patches-6.12/999-zzz-5119-*` | 单 MAC 与 WDMA 内部回送修正 |
| `target/linux/mediatek/patches-6.12/999-zzz-512[01]-*` | QMI Raw-IP、外部接口槽位和回送统计 |
| `package/mtk/applications/luci-app-openfi/` | 风扇、实体开关及 HNAT 状态页 |
| `package/modem-pro/` | 5G 模块管理、自动组网和 LuCI 页面 |
| `package/passwall2/`、`package/passwall-packages/` | PassWall2 与依赖源码 |
| `package/tailscale-community/`、`package/openlist/` | Tailscale 社区版、OpenList |
| `package/user-apps/`、`package/luci-theme-aurora/` | 其他应用及主题源码 |
| `tests/openfi6c/` | 适配回归检查 |
