# QuartzWrt 元数据包：跨双 Feed 的依赖聚合入口（docs/TDD.md §3.2）
#
# 用法：随发行版默认携带的包（quartz feed 核心组件 + thirdparty feed
# 第三方包 + Bridge 适配层）统一追加到下方 DEPENDS，并保持
# "quartz 在前、thirdparty 在后" 的书写顺序便于评审。

include $(TOPDIR)/rules.mk

PKG_NAME:=quartz-defaults
PKG_VERSION:=0.1.0
PKG_RELEASE:=10
# r4（2026-10-16）：files/quartz-release 改为兜底文案——实际版本串由 Builder 构建期写入
# （覆盖本包文件，见 QuartzWrt-Builder scripts/build-local.sh 步骤 5d）。
# r5（2026-11-01）：新增 /etc/uci-defaults/99-quartz-hostname——把 base-files 的默认
# hostname（ImmortalWrt）改为 quartzwrt；仅替换发行版默认值，保留用户自定义主机名。
# r7（2026-11-22）：quartz-ota-update 支持 per-device 清单
# （<url>/ota/<target>/<device>.json 优先，共享清单回退；镜像名按设备 token 过滤）。
# r8（2026-11-22）：quartz-feed.list 补 themes 源（此前只生成 quartz/thirdparty/targets，
# 导致主题 feed 已发布但固件不消费）。
# r9（2026-12-05）：预装 luci-app-quartz-update（WP-19 专属更新页：GitHub 检测 +
# 复用本包 quartz-ota-update 的官方签名 OTA 升级）。
# r10（2026-12-20）：升级后自动重装用户安装的软件包——quartz-ota-update 在
# --keep-config 时传 sysupgrade -k；新增 /usr/libexec/quartz-package-restore 与
# /etc/init.d/quartz-package-restore，新固件首启读取 /etc/backup/installed_packages.txt
# 的 overlay 条目并 apk add（跳过已安装包；不阻塞启动）。

include $(INCLUDE_DIR)/package.mk

define Package/quartz-defaults
  SECTION:=meta
  CATEGORY:=QuartzWrt
  SUBMENU:=1. Base
  TITLE:=QuartzWrt Default Configuration and Packages
  URL:=https://github.com/quartzwrt/QuartzWrt-Packages
  PKGARCH:=all
  # 依赖清单随核心组件落地逐步追加（quartz 在前、thirdparty 在后）：
  #   +luci-theme-quartz +luci-app-dashboard +quartz-daemon +quartz-app-api（核心）
  #   +quartz-bandix-bridge（Bridge 适配层，WP-8；契约 quartz.bandix + 默认开启 bandix）
  #   +bandix +luci-app-bandix（thirdparty 受控 Fork 镜像；WP-7 D5 预装）
  #   +quartz-runtime-resources（thirdparty；运行时资源清单 + 探针描述符，WP-7 D2）
  #   +quartz-ddns-bridge +luci-app-ddns（Bridge + thirdparty，模式 B）
  # 当前 DEPENDS 来源：luci-app-openclash 来自基座 luci feed
  # （thirdparty 不收录同名包，会被基座遮蔽，docs/TDD.md §3.1）。
  # docker 栈（luci-app-dockerman / luci-lib-docker）已按用户拍板移出预装
  # （2026-10-12，WORKPLAN §1；docker 与 fw4 冲突的安装配方见坑位 #24）。
  DEPENDS:= \
    +luci-theme-quartz \
    +luci-app-quartz-config \
    +luci-app-dashboard \
    +luci-app-quartz-update \
    +quartz-daemon \
    +quartz-app-api \
    +quartz-bandix-bridge \
    +luci-app-openclash \
    +bandix \
    +luci-app-bandix \
    +quartz-runtime-resources
endef

# WP-9 签名与 OTA 接入（Builder/docs/SIGNING-OTA.md）：
#   QUARTZ_FEED_BASE_URL —— QuartzWrt 自有 apk feed 根 URL（D10 阶段 1 开关）。
#     留空（默认）= 不写 feed 行（安全默认：feed 未发布前不引入死链，坑位 #41 不复现）；
#     发布后填 https://<托管根>（如 R2 域名）→ 安装 /etc/apk/repositories.d/quartz-feed.list，
#     设备即从自有源取 quartz/thirdparty/目标包（索引签名由预置公钥 quartz.pem 校验）。
#     阶段 2（全量自包含）另配 CONFIG_VERSION_REPO + CONFIG_FEED_{quartz,thirdparty}=y。
define Package/quartz-defaults/config
	config QUARTZ_FEED_BASE_URL
		string "QuartzWrt apk feed base URL (empty = disabled)"
		default ""
endef

define Package/quartz-defaults/description
  QuartzWrt 元数据包：统一声明发行版对 quartz 与 thirdparty 双 Feed 中
  软件包的依赖，并承载默认配置。
endef

define Build/Compile
	true
endef

define Package/quartz-defaults/install
	$(INSTALL_DIR) $(1)/etc
	# 发行版标识：quartz-daemon 读取为 host.release（WP-4 DESIGN §9-D7；
	# 缺失时 daemon 回退 /etc/openwrt_release 的 DISTRIB_DESCRIPTION）
	$(INSTALL_DATA) ./files/quartz-release $(1)/etc/quartz-release
	# 默认主机名：base-files 的 config_generate 用 ImmortalWrt，这里改为 quartzwrt
	# （仅替换发行版默认值；用户自定义 hostname 保留）
	$(INSTALL_DIR) $(1)/etc/uci-defaults
	$(INSTALL_BIN) ./files/etc/uci-defaults/99-quartz-hostname $(1)/etc/uci-defaults/99-quartz-hostname
	# WP-9：稳定签名公钥随固件预置（feed 索引签名信任根；apk 按内容 id 匹配，
	# 文件名任意，与 base-files 自动投放的 public-key.pem 并存）
	$(INSTALL_DIR) $(1)/etc/apk/keys
	$(INSTALL_DATA) ./files/etc/apk/keys/quartz.pem $(1)/etc/apk/keys/quartz.pem
	# WP-9：OTA 清单验签公钥（usign/Ed25519；设备端 usign 随基座自带）
	$(INSTALL_DATA) ./files/etc/quartz-ota.pub $(1)/etc/quartz-ota.pub
	# WP-9：OTA 通道原型（检查/执行固件升级；信任链 = 清单签名 → 镜像 sha256）
	$(INSTALL_DIR) $(1)/usr/sbin
	$(INSTALL_BIN) ./files/usr/sbin/quartz-ota-update $(1)/usr/sbin/quartz-ota-update
	# r10：升级后用户软件包恢复（sysupgrade -k 清单 + 首启 procd 服务）
	$(INSTALL_DIR) $(1)/usr/libexec
	$(INSTALL_BIN) ./files/usr/libexec/quartz-package-restore $(1)/usr/libexec/quartz-package-restore
	$(INSTALL_DIR) $(1)/etc/init.d
	$(INSTALL_BIN) ./files/etc/init.d/quartz-package-restore $(1)/etc/init.d/quartz-package-restore
	# D10 阶段 1：自有 feed 接入（仅当配置了根 URL；留空则不落文件，防死链 #41）
	# 同根生成 /etc/quartz-ota.url（quartz-ota-update 缺省读它；uci quartz.ota.url 可覆盖）
	# 注意：本块是 `\` 续行的 shell 命令，**不得在中间插入 `#` 注释行**——shell 会把
	# 注释后的续行命令整段吞掉（if 未闭合 → install 规则挂起；实测踩中）
	if [ -n "$(CONFIG_QUARTZ_FEED_BASE_URL)" ]; then \
		$(INSTALL_DIR) $(1)/etc/apk/repositories.d; \
		{ echo "# QuartzWrt 自有 feed（D10 阶段 1；由 quartz-defaults 生成）"; \
		  echo "$(CONFIG_QUARTZ_FEED_BASE_URL)/packages/$(ARCH_PACKAGES)/quartz/packages.adb"; \
		  echo "$(CONFIG_QUARTZ_FEED_BASE_URL)/packages/$(ARCH_PACKAGES)/thirdparty/packages.adb"; \
		  echo "$(CONFIG_QUARTZ_FEED_BASE_URL)/packages/$(ARCH_PACKAGES)/themes/packages.adb"; \
		  echo "$(CONFIG_QUARTZ_FEED_BASE_URL)/targets/$(BOARD)/$(SUBTARGET)/packages/packages.adb"; \
		} > $(1)/etc/apk/repositories.d/quartz-feed.list; \
		echo "$(CONFIG_QUARTZ_FEED_BASE_URL)" > $(1)/etc/quartz-ota.url; \
	fi
endef

$(eval $(call BuildPackage,quartz-defaults))
