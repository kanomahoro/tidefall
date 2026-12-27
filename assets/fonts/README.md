# 内嵌字体

- 字体：**Fusion Pixel（缝合像素字体）12px 比例模式 · 简体中文（zh_hans）**
- 文件：`fusion-pixel-12px-proportional-zh_hans.ttf`
- 版本：`2026.11.10`
- 来源：<https://github.com/TakWolf/fusion-pixel-font/releases/tag/2026.11.10>
- 发布包：`fusion-pixel-font-12px-proportional-ttf-v2026.11.10.zip`
- TTF SHA-256：`7e93fedda2c55bb37badb2262aaf43b08e3cb5976a0e3de2d90986ce59fe902e`
- `OFL.txt` SHA-256：`bc518cf64b8032c07690f33cc270c35c179255a6ac8efa7c165ebae7e8f76a63`
- 许可：字体采用 SIL Open Font License 1.1，完整许可证见同目录 `OFL.txt`。

游戏通过 Ebitengine `text/v2` 在启动时解析一次 `assets/fonts/fusion-pixel-12px-proportional-zh_hans.ttf` 并复用同一个 `GoTextFaceSource`，全部文案使用 12px 或 24px（2× 整数倍）以保持像素网格清晰。构建产物内已嵌入完整字体，运行时不需要系统字体。

## 缺字检查

`internal/game/font_test.go` 会验证界面使用的特殊符号（`★ ● ◀ ▶ ← → ↑ ↓ × ※ ＊ ▼ ▲ · …` 等）均存在于字体中。Fusion Pixel 12px 不包含 `✓ ⚠ ✦ ✔` 等符号，因此界面分别改用矢量勾号、`※` 与 `＊`。
