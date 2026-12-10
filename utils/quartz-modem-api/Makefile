#
# quartz-modem-api — normalized modem contract for LuCI (rpcd exec plugin)
#
# 设计: luci-app-quartzmodem/docs/DESIGN.md §7
# 形态: 二进制装到 /usr/libexec/rpcd/quartz-modem-api（文件名即 ubus 对象名）；
#       无常驻进程，每调用 fork 一次；数据面调用 qmodem ubus 方法。
#

include $(TOPDIR)/rules.mk

PKG_NAME:=quartz-modem-api
PKG_VERSION:=0.2.2
PKG_RELEASE:=3

PKG_LICENSE:=GPL-2.0-only
PKG_MAINTAINER:=QuartzWrt

PKG_BUILD_DEPENDS:=golang/host
PKG_BUILD_PARALLEL:=1
PKG_BUILD_DIR:=$(BUILD_DIR)/$(PKG_NAME)-$(PKG_VERSION)

GO_PKG:=github.com/quartzwrt/quartz-modem-api
GO_PKG_BUILD_PKG:=$(GO_PKG)/cmd/quartz-modem-api
GO_PKG_LDFLAGS_X:= \
	main.version=$(PKG_VERSION) \
	main.release=$(PKG_RELEASE)
GO_PKG_INSTALL_BIN_PATH:=/usr/libexec/rpcd

include $(INCLUDE_DIR)/package.mk
include $(TOPDIR)/feeds/packages/lang/golang/golang-package.mk

define Package/quartz-modem-api
  SECTION:=utils
  CATEGORY:=QuartzWrt
  SUBMENU:=2. Advanced
  TITLE:=QuartzWrt modem adapter (rpcd plugin)
  URL:=https://github.com/quartzwrt/QuartzWrt-Packages
  DEPENDS:=$(GO_ARCH_DEPENDS) +ubus +uci +qmodem
endef

define Package/quartz-modem-api/description
  Normalized, versioned modem contract for LuCI (ubus object quartz-modem-api).
  Maps qmodem's vendor-specific ubus methods to a stable snapshot/signal shape:
  bandwidth in MHz, Quectel traffic counters in host view, absent fields omitted,
  partial errors reported in-band. M2 adds config/dial/lockband; M3 adds SMS;
  M4a adds masked diagnostics, dial log and AT console; M4b adds reboot/IMEI with confirmation; M4c adds SIM slot switching and modem scan/remove; 0.2.2 adds neighbor scan, cell lock, FM350-GL (MediaTek) ARFCN band fallback and UMTS/3G platform filtering.
endef

define Build/Prepare
	mkdir -p $(PKG_BUILD_DIR)
	$(CP) ./src/* $(PKG_BUILD_DIR)/
endef

define Package/quartz-modem-api/install
	$(INSTALL_DIR) $(1)/usr/libexec/rpcd
	$(INSTALL_BIN) $(GO_PKG_BUILD_BIN_DIR)/quartz-modem-api $(1)/usr/libexec/rpcd/quartz-modem-api
	$(INSTALL_DIR) $(1)/etc/init.d $(1)/etc/uci-defaults
	$(INSTALL_BIN) ./files/quartz-modem-api.init $(1)/etc/init.d/quartz-modem-api
	$(INSTALL_BIN) ./files/uci-defaults/99-quartz-modem-api $(1)/etc/uci-defaults/99-quartz-modem-api
endef

define Package/quartz-modem-api/postinst
#!/bin/sh
[ -n "$${IPKG_INSTROOT}" ] && exit 0
/etc/init.d/rpcd reload >/dev/null 2>&1
if [ -x /etc/uci-defaults/99-quartz-modem-api ]; then
	/etc/uci-defaults/99-quartz-modem-api
	rm -f /etc/uci-defaults/99-quartz-modem-api
fi
exit 0
endef

$(eval $(call BuildPackage,quartz-modem-api))
