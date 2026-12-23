from pathlib import Path
root = Path(__file__).resolve().parent.parent
config = (root / '.config').read_text().splitlines()
missing = [key for key in (root / 'defconfig/openfi6c-required-packages.txt').read_text().splitlines() if key + '=y' not in config]
assert not missing, missing
assert 'CONFIG_TARGET_mediatek_filogic_DEVICE_openfi_6c=y' in config
assert not (root / 'package/passwall').exists(), 'Unexpected PassWall 1 source'
for prefix in ('CONFIG_PACKAGE_luci-app-passwall=', 'CONFIG_PACKAGE_luci-i18n-passwall-',
               'CONFIG_PACKAGE_quectel-cm=', 'CONFIG_PACKAGE_adb-enablemodem='):
    assert not any(line.startswith(prefix) and line.endswith(('=y', '=m')) for line in config), prefix
for prefix in ('CONFIG_PACKAGE_shadowsocks', 'CONFIG_PACKAGE_v2ray-core=', 'CONFIG_PACKAGE_v2ray-plugin=', 'CONFIG_PACKAGE_sing-box='):
    assert not any(line.startswith(prefix) and line.endswith(('=y', '=m')) for line in config), prefix
for path in (root / 'package/user-apps').iterdir():
    assert not any((root / 'package/feeds').glob('*/' + path.name)), path.name
for parent in ('passwall2', 'passwall-packages', 'tailscale-community', 'openlist'):
    for file in (root / 'package' / parent).rglob('Makefile'):
        assert not any((root / 'package/feeds').glob('*/' + file.parent.name)), file
assert not any(word in (root / 'feeds.conf.default').read_text() for word in ('passwall', 'openlist', 'tailscale', 'aurora'))
# Online packages come from the PKU mirror; ImmortalWrt publishes no 25.12 video feed.
assert 'CONFIG_VERSION_REPO="https://mirrors.pku.edu.cn/immortalwrt/releases/25.12-SNAPSHOT"' in config
assert 'CONFIG_FEED_video=y' not in config and 'CONFIG_FEED_video=m' not in config
print('OpenFi 6C target, modemd, PassWall2 (Xray only), direct packages and mirror verified.')
