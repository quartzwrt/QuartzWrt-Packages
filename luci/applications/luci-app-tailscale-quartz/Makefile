# SPDX-License-Identifier: GPL-3.0-only
#
# luci-app-tailscale-quartz — LuCI for Tailscale（QuartzWrt 适配版；WP-20）
#
# 上游基线：asvow/luci-app-tailscale v1.2.6 (@534eb3f, GPL-3.0-only)
# 适配要点（详见 README.md / docs/DESIGN.md）：
#   - daemon 层依赖基座 tailscale 包（/usr/sbin/tailscaled + 其最简 init/config），
#     本包**不携带** /etc/init.d/tailscale 与 /etc/config/tailscale（零文件重叠）；
#   - 功能层（偏好应用/防火墙 zone/子网路由/MagicDNS 胶水/enabled 语义）由
#     /usr/sbin/tailscale_helper 幂等承接；boot 钩子 /etc/init.d/tailscale-quartz；
#   - 路由器端契约 quartz.tailscale 由 rpcd ucode 提供，App 经 app-api
#     tailscale.* 转发项调用（登录 URL / 状态 / apply / 配置白名单）。

include $(TOPDIR)/rules.mk

LUCI_TITLE:=LuCI for Tailscale (QuartzWrt)
LUCI_DEPENDS:=+luci-base +rpcd-mod-ucode +tailscale +ip
# 三层菜单（WP-14，2026-11-21 用户拍板）：归 QuartzWrt 基础层（远程管理）
LUCI_CATEGORY:=QuartzWrt
LUCI_SUBMENU_FORCED:=1. Base
LUCI_PKGARCH:=all
LUCI_BASENAME:=tailscale-quartz
LUCI_MAINTAINER:=QuartzWrt
LUCI_URL:=https://github.com/quartzwrt/QuartzWrt-Packages

PKG_VERSION:=2.0.0
PKG_RELEASE:=1
PKG_LICENSE:=GPL-3.0-only
PKG_MAINTAINER:=QuartzWrt
# 旧包名迁移：同机不可并存；首次安装新包前先卸载旧包。

include $(TOPDIR)/feeds/luci/luci.mk

# call BuildPackage - OpenWrt buildroot signature
