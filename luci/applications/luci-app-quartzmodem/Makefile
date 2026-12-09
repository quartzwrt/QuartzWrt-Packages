#
# luci-app-quartzmodem — QuartzWrt 5G modem console
#
# 设计: docs/DESIGN.md v0.8（6 段式 IA / 状态甲板 / quartz-modem-api 适配 API）
# 前端: frontend/（Vue 3 + Vite），产物提交到 root/www/luci-static/resources/quartzmodem/
#       —— 放 root/www/ 以绕开 luci.mk 对 htdocs/ CSS 的 csstidy（主题先例）
# 数据: 只依赖 ubus 对象 quartz-modem-api（utils/quartz-modem-api），不散调 qmodem
#

include $(TOPDIR)/rules.mk

LUCI_TITLE:=QuartzWrt 5G modem console
LUCI_DESCRIPTION:=Modern LuCI console for 5G/LTE modems (qmodem backend, quartz-modem-api adapter); 0.2.2 adds neighbor scan, cell lock and Fibocom FM350-GL (MediaTek) support.
LUCI_DEPENDS:=+luci-base +qmodem +qmodem-smsd +sms-forwarder-next +quartz-modem-api
LUCI_CATEGORY:=QuartzWrt
LUCI_SUBMENU_FORCED:=2. Advanced
LUCI_PKGARCH:=all

# i18n 去冲突：luci.mk 默认从包名剥出 "quartzmodem"，与 qmodem 系列不冲突；
# 显式固定 basename，po/lmo 命名稳定。
LUCI_BASENAME:=quartzmodem
LUCI_MAINTAINER:=QuartzWrt
LUCI_URL:=https://github.com/quartzwrt/QuartzWrt-Packages

PKG_VERSION:=0.2.2
PKG_RELEASE:=1
PKG_PO_VERSION:=0.2.2
PKG_LICENSE:=Apache-2.0
PKG_MAINTAINER:=QuartzWrt

# 接替 qmodem-next 的同一路由（admin/modem/qmodem）；二者互斥。
CONFLICTS:=luci-app-qmodem-next
PKG_PROVIDES:=qmodem-luci-ui

include $(TOPDIR)/feeds/luci/luci.mk

# call BuildPackage - OpenWrt buildroot signature
