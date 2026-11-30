# dev/fonts — MiSans VF 子集生成（dev-only）

生产文件：`root/www/luci-static/quartz/fonts/MiSansVF-GB2312.woff2`
（随包安装，`root/` 原样安装，不经过 csstidy/JsMin）。

## 来源

- 字体：MiSans VF（可变字体，wght 150–700），版本 **4.009**
- 版权：© 2020-2025 Beijing Xiaomi Mobile Software Co.,Ltd / 汉仪字库
- 官方下载：<https://hyperos.mi.com/font/zh/download/>（`MiSans.zip` → `可变字体/MiSansVF.ttf`）
- 许可：MiSans 字体知识产权许可协议（同目录字体旁的 `MiSans-LICENSE.pdf`）。
  免费商用；嵌入软件须在软件中注明使用了 MiSans 字体（主题页脚已注明）。
  **字体资产不属于本主题包 Apache-2.0 许可范围。**

## 字符集

`GB2312 全量（7445）+ ASCII + Latin-1 + 常用标点/符号 + CJK 标点 + 全角形式`
→ 7822 字符 / 7649 字形。QuartzWrt/LuCI 界面的全部中文用字均已包含在 GB2312
范围内（2026-11-30 用 371 个 po 文件 + 自有包源码核验，CJK 超出 GB2312 的数量为 0）。
子集外的生僻字（SSID/日志/备注等）由浏览器回退到系统 CJK 字体。

## 重新生成

```sh
python3 -m pip install fonttools brotli
./gen-misans-subset.py "/path/to/MiSans/可变字体/MiSansVF.ttf" \
    ../../root/www/luci-static/quartz/fonts/MiSansVF-GB2312.woff2
```

脚本固定 `recalcTimestamp=False`，同一输入两次生成字节一致（sha256 可对账）。
不要用第三方子集包替代官方字体包（第三方仓库的 Apache-2.0 只覆盖其脚本，
不覆盖 MiSans 字体本身）。
