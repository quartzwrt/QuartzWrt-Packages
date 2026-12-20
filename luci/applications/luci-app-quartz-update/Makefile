#
# luci-app-quartz-update — QuartzWrt 更新中心（WP-19）
#
# 专属 LuCI 页面：检测 GitHub Releases（QuartzWrt-Builder）并展示版本/说明/
# 兼容性；升级动作复用已签名的官方 OTA 通道（quartz-ota-update，WP-9/WP-15），
# 不在本包内重写 usign/sha256/sysupgrade。
#
# 后端：/usr/libexec/quartz-update（ACL 只暴露 check/status/apply 固定子命令）。
# 预装：由 quartz-defaults 的 DEPENDS 带入；同时进 feed-only 清单，保证
#       所有架构的软件源都有本包可装。
#

include $(TOPDIR)/rules.mk

LUCI_TITLE:=QuartzWrt update center (GitHub check + signed OTA)
LUCI_DEPENDS:=+luci-base +curl +ca-bundle +jsonfilter
LUCI_CATEGORY:=QuartzWrt
LUCI_SUBMENU_FORCED:=1. Base
LUCI_BASENAME:=quartz-update

PKG_VERSION:=0.1.0
# r3：升级弹窗支持关闭“重装用户安装的软件包”；展示上次升级后的包恢复结果
PKG_RELEASE:=3
PKG_LICENSE:=Apache-2.0
PKG_MAINTAINER:=QuartzWrt

include $(TOPDIR)/feeds/luci/luci.mk

# call BuildPackage - OpenWrt buildroot signature
