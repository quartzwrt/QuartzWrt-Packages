# luci-app-quartz-update — QuartzWrt 更新中心设计（WP-19）

**状态**：v1.1（2026-12-20）
**范围**：专属 LuCI 页面；GitHub Releases 检测；官方签名 OTA 一键升级；升级后自动重装用户安装的软件包（可选，默认开启）；App 自更新（另一仓库）
**相关**：`QuartzWrt-Builder/docs/SIGNING-OTA.md` §6/§7/§11、WORKPLAN WP-9/WP-15/WP-19

---

## 1. 目标与边界

页面解决三件事：

1. 让用户不用 SSH 就能看到**当前固件版本**与**GitHub 最新 Release**；
2. 明确展示 **GitHub Release 与官方 OTA 源是否同步**（避免“检测到新版本但刷不到”的误解）；
3. 一键触发**现有签名 OTA 通道**（`/usr/sbin/quartz-ota-update`），复用 WP-9/WP-15 的
   usign 清单验签 + 镜像 sha256 + `sysupgrade -T` 信任链；
4. 保留配置升级时默认记录用户安装的软件包（`sysupgrade -k`），新固件首启由
   `quartz-defaults` 的 `/usr/libexec/quartz-package-restore` 自动重装；弹窗可取消勾选，
   页面展示上次恢复结果。

**不做**：

- 不从 GitHub Release 直接下载镜像刷写（信任链与源布局不同，另立方案）；
- 不重写 `quartz-ota-update`；本包只在它外面做检测、展示与后台状态机；
- 不提供软件包升级 UI（已有 `luci-app-package-manager` / `quartz-app-api packages.*`）。

## 2. 组件

```
luci-app-quartz-update/
├── root/usr/libexec/quartz-update       # 后端助手（check/apply/status）
├── root/etc/uci-defaults/90-quartz-update
├── root/usr/share/luci/menu.d/…json     # 系统 → QuartzWrt 更新
├── root/usr/share/rpcd/acl.d/…json      # 固定子命令 ACL
├── htdocs/…/view/quartz-update/overview.js
└── po/zh_Hans/quartz-update.po
```

### 2.1 版本来源

| 值 | 来源 |
| :--- | :--- |
| 本机 build id | `/etc/quartz-build-id`（发布构建 = tag，CI tag 构建已对齐） |
| 版本描述 | `/etc/quartz-release` 的 `QUARTZ_DESCRIPTION` |
| target / arch | `/etc/openwrt_release` 的 `DISTRIB_TARGET` / `DISTRIB_ARCH` |
| device | `/tmp/sysinfo/board_name`（回退 `model`），逗号/空格归一为 `_` |
| OTA 源 | `uci quartz.ota.url` → `/etc/quartz-ota.url` |

### 2.2 GitHub 检测

- 端点：`<github_api>/repos/<github_repo>/releases/latest`；默认
  `https://api.github.com` + `quartzwrt/QuartzWrt-Builder`。
- 头：`User-Agent: QuartzWrt-Update/1.0`、`Accept: application/vnd.github+json`、
  `X-GitHub-Api-Version: 2022-11-28`；`curl -fsSL --connect-timeout 10 --max-time 30`。
- 缓存：`/tmp/quartz-update/release.json`，默认 6h（`check_ttl`）；`--force` 绕过。
  GitHub 失败时保留旧缓存并标记 `stale`，页面明确提示；无缓存则返回 `ok:false`。
- 版本比较：页面把 `/etc/quartz-build-id` 与 `tag_name` 做 semver 比较；
  非 semver（时间戳开发构建）显示“开发构建”，不猜测新旧。

### 2.2.1 Release notes Markdown 渲染

GitHub Release body 是 Markdown；页面用**安全子集渲染**（不执行 raw HTML）：

- 先转义 `& < > "`，再生成受控标签；标题/粗体/斜体/删除线/列表/行内代码/
  代码块/引用/链接/图片/分隔线；
- 链接与图片只允许 `http(s)`/`mailto`，链接 `target=_blank rel=noopener`；
- 不支持/不安全的语法按纯文本展示；不引入第三方 JS 解析器；
- `.qz-up-notes` 去掉 `white-space:pre-wrap`，为 heading/list/code/pre/blockquote/
  img 提供独立样式；容器仍限制最大高度并内部滚动。

### 2.3 官方 OTA 状态

`check` 同时执行一次 `quartz-ota-update --check`（不下载镜像），按退出码映射：

| 退出码 | 含义 | 页面 |
| :--- | :--- | :--- |
| 0 | 已是最新 | “OTA 源已是最新” |
| 10 | 有新版本 | “可升级” + 启用升级按钮 |
| 1/其他 | 清单下载/验签/配置失败 | “检查失败” + 日志 |

**升级按钮只由 OTA 状态决定**（不单凭 GitHub）：GitHub 仅用于“有新版本”的展示与说明。
这样即使 GitHub 可达而官方源尚未同步，也不会误刷。

### 2.3.1 非 QuartzWrt 固件提示

助手在 meta 的 `local.quartz` 里标记是否为 QuartzWrt（`/etc/quartz-release` 或
`/etc/quartz-build-id` 存在）。为 false 时：

- 页面顶部显示警告：「请在 LuCI「系统 → 备份与更新」中升级，并且不要勾选「保留配置」」；
- 官方签名 OTA 卡标记「不适用」，升级按钮禁用（避免误用本发行版的清单/密钥）；
- 首卡明确写「当前版本」，避免用户把 build id 误认为可更新版本。

### 2.4 升级状态机

`apply --keep-config [--no-restore-packages]|--no-keep-config` 加锁后 `setsid` 启动内部
`run`，立即返回；`run` 调用 `quartz-ota-update --apply [--keep-config]
[--no-restore-packages]`，通过轮询日志推进阶段：

```
starting → checking → downloading → verifying → flashing → rebooting
                                                   ↘ error / no_update
```

- 保留配置且未传 `--no-restore-packages` 时，`quartz-ota-update` 以 `sysupgrade -k`
  把已装包清单（`overlay` = 用户安装）写入备份；新固件首启服务读取
  `/etc/backup/installed_packages.txt`，跳过已安装包并逐个 `apk add`，结果写
  `/etc/quartz-package-restore.json`（`state`: running/waiting/success/partial/failed）。
  不保留配置（`sysupgrade -n`）没有备份，不会恢复。
- meta 的 `packages.user_installed` 给出 `/etc/apk/world` 相对 `/rom/etc/apk/world`
  的用户新增包数量，仅用于弹窗展示（`/rom` 不存在时为 0）。
- 状态：`/tmp/quartz-update/status.json`（state/stage/message/keep_config/
  restore_packages/时间戳）；
- 日志：`/tmp/quartz-update/apply.log`（页面读尾部 24 行）；
- 设备重启后 `/tmp` 清空，页面显示“连接中断/正在重启”，引导 2–3 分钟后重载；
- 锁：`/tmp/quartz-update/apply.lock`，防并发；陈旧锁 60s 后自动回收。

### 2.5 ACL 边界

只允许固定命令：

```
read  exec: /usr/libexec/quartz-update check
            /usr/libexec/quartz-update check --force
            /usr/libexec/quartz-update status
write exec: /usr/libexec/quartz-update apply --keep-config
            /usr/libexec/quartz-update apply --no-keep-config
            /usr/libexec/quartz-update apply --keep-config --no-restore-packages
read  file: /tmp/quartz-update/{release,meta,status}.json、ota-check.log、apply.log
            /etc/quartz-package-restore.json
uci:        read/write quartz；ubus uci get/set/changes/apply
```

- **不接受任意 URL/参数**；GitHub API/repo 只从 UCI 读取，镜像前缀仅用于页面链接；
- `run` 子命令不进 ACL，只能由 `apply` 内部启动；
- 页面只做“确认 + 触发”，真正的验签/刷写仍由 `quartz-ota-update` 承担。

### 2.6 配置（`/etc/config/quartz`，section `ota`）

| 选项 | 默认 | 说明 |
| :--- | :--- | :--- |
| `github_api` | `https://api.github.com` | 可替换为自建 API 镜像 |
| `github_repo` | `quartzwrt/QuartzWrt-Builder` | Release 来源 |
| `github_mirror` | 空 | 页面 Release 链接/下载前缀（`%s` 占位或直接前缀） |
| `check_ttl` | `21600` | 检测缓存秒数（≥300） |

`90-quartz-update` 幂等创建，不覆盖既有 `quartz.ota.url`。

## 3. 安全与运维

- **信任链不变**：usign 清单（`/etc/quartz-ota.pub`）+ 镜像 sha256 + `sysupgrade -T`；
- **配置保留**：页面默认勾选“保留配置”；取消勾选才走 `sysupgrade -n`，确认层明确警告；
- **用户软件包恢复**：弹窗默认勾选“更新后自动重装用户安装的软件包”，取消“保留配置”时联动禁用；
  恢复只重装新镜像中不存在的 `overlay` 包（裸包名、签名源、逐个失败隔离），网络/源不可用时
  保留清单待下次启动重试，单包失败写入结果 JSON 并在页面列出；不阻塞启动；
- **失败不隐藏**：OTA 检查失败、源未同步、下载/验签失败都写日志并在页面展示；
- **限流**：GitHub 未认证 60 次/小时/IP；默认 6h 缓存 + 手动强制刷新；
- **可配置镜像**：国内网络可用 UCI 替换 API 地址（页面高级设置）。

## 4. 验收

- `make package/feeds/quartz/luci-app-quartz-update/compile`；
- 真机（NL68K）热装：菜单/中文/ACL/检测/缓存/错误路径；
- mock GitHub（本机 HTTP）覆盖：有更新、已最新、本地较新、开发构建、限流/断网、无匹配资产；
- 升级状态机在 VM 用测试 OTA 脚本验证，不在测试路由器上执行 sysupgrade；
- 恢复流程：VM 模拟 `installed_packages.txt` 验证安装/跳过/失败/等待重试与幂等；sysupgrade
  演练验证 `-k` 清单、重启后恢复、`--no-restore-packages` 与 `-n` 不恢复；
- 页面证据：1440 与 9:18、明暗截图（`dev/shots/`）。
