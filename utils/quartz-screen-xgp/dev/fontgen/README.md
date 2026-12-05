# fontgen — quartz-screen 位图字体生成器

**开发机工具，非构建依赖**。生成结果已提交到
`src/internal/render/fontdata/*.bin`，路由器构建不需要 Python/Chromium。

## 依赖

- Python 3 + Playwright（Chromium）
- MiSans VF（官方 MiSans 字体包 4.009，安装到 fontconfig；UI 与 GB2312 兜底）
- Noto Sans Mono CJK SC（SIL OFL 1.1；等宽/时钟，MiSans 无等宽字面）

## 用法

```sh
python3 gen_font.py
```

- UI 字体：**MiSans VF** 子集 + ASCII（9/11/13/16/22/28px，4bpp 覆盖率）；
- 等宽/时钟：Noto Sans Mono CJK（11/13/16/22px + 40/64px 时钟数字；保持等宽，避免数字抖动）；
- 兜底：MiSans VF 渲染的 GB2312 6763 字（14px，1bpp），用于任意 SSID/便签文本；
- 浏览器 4x 渲染 → 盒式降采样 → 二进制 atlas。

## 二进制格式（little endian）

```
magic "QZF1"
u8 version=1
u8 bpp (4|1)
u8 ascent
u8 line_height
u16 glyph_count
per glyph:
  u32 codepoint
  i16 bearing_x, i16 bearing_y
  u16 advance_1/16px
  u8 w, u8 h
  bitmap: ceil(w*h*bpp/8)
```

4bpp 两像素/字节（高 nibble 在前）；1bpp 行内 MSB 在前。空格等无墨字形以
`w=0,h=0` 记录，仅贡献 advance。

## 许可

- UI/兜底位图由 **MiSans VF** 渲染而来，遵循 MiSans 字体知识产权许可协议
  （`src/internal/render/fontdata/MiSans-LICENSE.pdf`）：免费商用，嵌入软件须注明
  使用了 MiSans 字体；不得单独再分发字体软件。位图 atlas 随包附带该协议。
- 等宽/时钟位图由 Noto Sans Mono CJK SC 渲染而来，遵循 SIL OFL 1.1
  （`src/internal/render/fontdata/OFL.txt`），修改/再分发请保留 OFL 声明。
