# 潮汐弈 Tidefall

> 每一步离开都会让脚下岛屿沉没，每三回合潮汐吞没外环。看破敌方明牌意图，用推挤、拉拽与筑高把它们送进深渊。

纯单机、零联机、纯 Go + Ebitengine 的 Roguelike 抽象战棋。固定逻辑分辨率 640×360，默认 2× 窗口（1280×720），支持自由缩放、F11 全屏与 DPI 感知；全部图片、音频、像素中文字体通过 `//go:embed` 打进单文件可执行程序，零 CGo。

![主界面](docs/screenshots/01_main.png)

## 已实现内容

- **规则内核**（`internal/core`）：6×6 三层地形、四类玩家棋子（锚卫/撞角/跃迁/汐师）、统一推挤与坍塌管线、护盾/破盾、浮雷连锁、同心环潮汐与渊潮之眼半场循环、5 个规则 Hook、单回合撤销、零歧义事件流。
- **明牌意图**：藤壶炮手、礁壳蟹、潮行者、浮雷、三大海域 Boss（裂礁巨钳/漩涡母体/渊潮之眼）的完整规划器与 UI 预告，支持推离原位作废、路径阻挡作废、浮动落点按锁定方向空挥/命中。
- **构装系统**：11 件规则改写遗物 + 4 件诅咒遗物（神龛献祭）、6 种棋子刻印（每枚 2 槽位、兼容性/替换）、4 种一次性潮汐术卷轴（最多携带 2 个、不占行动次数）。
- **Roguelike 全流程**：4 套舰队（3 套贝壳解锁）、三幕每幕 5 层节点图（3 场战斗 + 避风港/神龛 + Boss，共 12 战）、常规/精英（带盾、嗜水）遭遇与 3 个 Boss、3 选 1 奖励、Boss 奖励、局内商店式服务节点、通关后无尽潮汐、Ascension 1–10（逐级贝壳解锁、累计生效）。
- **每日残局**：按本地日期确定性生成、BFS 验证（必须恰为 2 步、有解、非 1 步直推平庸局）、历史日期切换、离线首通奖励与完成记录。
- **新手教程**：5 关互动迷你残局（坍塌与推挤、碰撞降级与高地、意图打断与拉偏、跃迁与浮雷连锁、潮汐/重甲与卷轴），首次进入选舰队页默认勾选。
- **本地存档**：`save.json` + `run.json` 原子替换写入；损坏/未来版本备份 `.corrupt-<nano>` 后回退；战斗每次动作后自动存档，可“保存并返回主界面”续档，胜负动画期间关闭也不会丢档。
- **表现层**：等距伪 2.5D 棋盘、三张全幅像素海面/海图底图（主界面、战斗棋盘区与卡片/结算场景，缺图自动回退纯色）、启动期解码全部贴图并按目标尺寸一次预滤缓存（不放大的原始贴图 + 等比/整数缩放）、事件驱动动画队列（滑行 140ms + 回弹 60ms、50ms 顿帧 + 4px 衰减震屏、地形下沉淡出与水花、溺死旋转、320ms 涨潮扫波与半场方向波）、WAV 预解码 3 路轮播音效池 + 连击 ±1 半音变体、OGG 流式 `InfiniteLoop` 主题曲 + WAV 循环战术 BGM、静音/音量即调、全局 F11/F10。
- **测试与验收工具**：核心 30+ 边界/组合/卷轴/Boss 测试，随机 Bot 跑完整 Run 状态机，每日残局 30+ 日期 BFS 校验，存档损坏回退测试；内置开发用 `TIDEFALL_QA_TOUR` 真实 Ebitengine 场景截图/点击巡检脚本。

## 截图

| 舰队选择 | 海图 |
| :---: | :---: |
| ![舰队选择](docs/screenshots/02_fleet.png) | ![海图](docs/screenshots/03_map.png) |
| **战斗与悬停预览** | **Boss：漩涡母体** |
| ![战斗](docs/screenshots/06_battle_raise_preview.png) | ![漩涡母体](docs/screenshots/20_boss_vortex.png) |
| **奖励三选一** | **每日残局** |
| ![奖励](docs/screenshots/09_reward.png) | ![每日残局](docs/screenshots/13_daily.png) |

更多截图可由 `scripts/qa_tour.sh` 生成（覆盖主界面、舰队、海图、战斗、战斗/回合结算、奖励、刻印镶嵌、避风港、每日残局、图鉴、解锁、设置、教程、三 Boss、暂停与敌人回合、通关页、潮汐神龛、失败结算与教程第 5 关卷轴槽展示实测共 28 张）。

## 文档索引

| 文档 | 用途 |
| :--- | :--- |
| [`AGENTS.md`](AGENTS.md) | OpenCode 持久化工作规范（命令、架构、修改守则、验证门禁） |
| [`CHANGELOG.md`](CHANGELOG.md) | 版本变更记录；未来改动先写入 `Unreleased` |
| [`docs/HANDOFF.md`](docs/HANDOFF.md) | 新会话交接：当前状态、最近验证、关键决策、待排期事项 |
| [`docs/RULES.md`](docs/RULES.md) | 规则裁决与完整结算契约 |
| [`docs/BALANCE.md`](docs/BALANCE.md) | 数值、掉落、定价、Ascension 与无尽缩放表 |
| [`THIRD_PARTY_NOTICES.md`](THIRD_PARTY_NOTICES.md) | 第三方 Go 模块、Go 运行时与字体的许可证与声明原文 |
| [`assets/fonts/README.md`](assets/fonts/README.md) | 内嵌字体版本、校验和、OFL 与缺字说明 |
| `docs/screenshots/` | 28 张 QA 实测截图 |

## 快速开始

环境：Go `1.27.x`（当前验证于 `go1.27.5`），Ebitengine `v2.10.7`。

Linux 运行时说明（对照 Ebitengine v2.10.7 官方安装文档）：Ebitengine/oto 在运行时通过 `purego` 动态加载系统库，所以**编译阶段**不需要 C 编译器、开发头文件或 `pkg-config`，`CGO_ENABLED=0` 即可构建，`ldd` 只显示 `libc/libdl/libpthread`。**运行阶段**需要：

- 可用的显示服务（X11；WSLg/Wayland 环境走 XWayland）与 OpenGL（Mesa 或厂商驱动的 `libGL.so.1` / `libGLX.so.0`）；
- 必需：`libX11.so.6`、`libGL.so.1`（或 `libGLX.so.0`）；官方推荐扩展：`libXcursor.so.1`、`libXi.so.6`、`libXinerama.so.1`、`libXrandr.so.2`、`libXrender.so.1`、`libXext.so.6`；
- 音频：首选 PulseAudio 兼容服务（PulseAudio/PipeWire，WSLg 自带；Oto 用纯 Go 客户端，不需要 `libpulse`）；ALSA 的 `libasound.so.2` 只是可选回退。没有可用音频设备时游戏仍可运行，只是无声。

当前构建机已具备上述必需与推荐库；项目本身没有引入任何额外的系统库或 CGo 依赖。

```bash
# 运行 Linux 桌面版（首次会下载依赖）
go run ./cmd/tidefall

# 固定种子复现
go run ./cmd/tidefall -seed 24680

# 指定存档目录（默认使用 os.UserConfigDir()/tidefall）
go run ./cmd/tidefall -config-dir /tmp/tidefall-test
```

常用参数：

| 参数 | 说明 |
| :--- | :--- |
| `-seed N` | 固定新 Run 的随机种子（0 = 取时间戳）。 |
| `-config-dir DIR` | 覆盖配置/存档目录。 |
| `-daily-date YYYYMMDD` | 覆盖“今日”日期，便于 QA 每日残局与历史切换。 |

### 操作

- **全局**：`F11` 全屏；`M` 静音；`F10` 导出当前复现 JSON 到 `<config>/replays/`；鼠标 + 键盘均可操作。
- **菜单/列表/海图/图鉴/奖励/服务**：方向键移动、`Enter`/`Space` 确认、`Esc` 返回或跳过；`Tab` 在战斗中切换当前棋子的移动/技能子模式，在图鉴中切换分类；舰队页 `←/→` 选舰队、`T` 切换“1 分钟上手”、数字/点击解锁按钮。
- **战斗**：
  - `1–4` 或点击棋盘选择己方棋子；点击高亮格移动或筑高。锚卫/汐师在右侧按钮切换「移动 / 筑高」或「移动 / 水流」。
  - 撞角落点旁有敌人时进入推挤选择：点击目标敌人推挤，或点右侧「不推挤」。
  - 汐师水流：选目标 → 右侧「推远 / 拉近 / 直击」。
  - 左侧「潮汐术」槽位点击使用卷轴（抬升/换位/海震/退潮令均通过棋盘与方向按钮完成，`Esc` 取消）。
  - `Z` 或鼠标右键撤销本回合上一步；`Space` 或右侧「结束回合」结束回合；`Esc` 取消当前模式，空闲时打开暂停菜单（继续/设置/保存并返回主界面/放弃本局）。
  - 悬停任意棋子、遗物、卷轴槽或候选格：顶部说明条显示详情；候选动作会在棋盘上实时渲染箭头、▲▼ 地形变化、碎盾、骷髅等**与实际结算完全同源的事件预览**。
- **每日残局**：游玩中用 `←/→` 或点击左栏 `◀/▶` 切换历史日期（不能切到未来），`重试 / 返回` 按钮，或随时 `Esc` 返回主界面；结算覆盖层可用 `←→` + `Enter` 或鼠标选择上一题/重试/下一题/返回/撤销上一步（通关后默认高亮「重试本局」）。

## 构建与打包

```bash
# 一键测试 + 双平台构建
./scripts/build.sh

# 仅重新生成 Windows 图标/DPI 清单资源
REGEN_ICON=1 ./scripts/build.sh
```

产物：

- `dist/tidefall.exe`：Windows amd64 单文件、`-H=windowsgui` 无控制台黑框、`CGO_ENABLED=0`；图标与 PerMonitorV2 DPI 清单由 `cmd/tidefall/rsrc_windows_amd64.syso`（`rsrc` 从 `assets/tidefall.ico` 生成）嵌入。
- `dist/tidefall-linux-amd64`：Linux amd64 纯 Go 单文件。

> `dist/` 为构建产物，已由 `.gitignore` 忽略；克隆后运行 `bash scripts/build.sh` 即可重新生成。

手动构建命令与发布参数一致：

```bash
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w -H=windowsgui" -o dist/tidefall.exe ./cmd/tidefall
```

## 测试与质量验证

```bash
go test ./...
go test -race ./internal/core/...
go vet ./...

# 真实 Ebitengine 截图 + 合成鼠标点击巡检（需要可用的桌面显示；自动退出）
./scripts/qa_tour.sh dist/qa
```

覆盖要点：

- `internal/core`：12 个边界用例（重甲防推、防非潮汐崩塌、不防潮、筑高填水、撞角只塌起点、汐师视线阻挡、不叠降级、`MovePass`、自动跳过、礁壳蟹仅反震近战、浮漂优先于轻身、浮雷连爆）+ 连锁惯性、碎礁之角、怒涛回响、反冲靴、借力水跃、末日锚链、嗜血冲锋、沉船余烬、滞潮之镜、卷轴、Boss 机制、跨爆炸波次的单次结算降级上限与意图路径回滚等。
- `internal/enemy`：意图规划、召唤物延后一回合、嗜水/进阶推挤距离、锚卫/近距目标优先级、漩涡偶数回合拉拽、蟹/潮行者移动规则。
- `internal/run`：全遭遇/全舰队/多 Ascension 组建校验、五层地图、12 战全流程与无尽入口、失败保留贝壳、奖励池枯竭补位、解锁定价、原子存读档与损坏备份、随机合法动作 Bot 全状态机巡检，以及**三个 Boss 在默认均衡舰队下的逐步脚本化通关测试**（裂礁巨钳 5 回合、漩涡母体 3 回合、渊潮之眼 6 回合，真实经过遭遇、敌方规划、潮汐与结算）。
- `internal/puzzle`：多日期确定性、BFS 校验恰为 2 步、30 个连续日期与兜底模板。
- `internal/game`：教程五关真实规则流程（碰撞降级、意图打断/拉偏、跃迁跨水、浮雷连锁、卷轴不占行动与重甲不防潮汐）、内嵌字体缺字检查（UI 特殊符号全部存在于 Fusion Pixel）、音效 ±半音 PCM 重采样与连击池、UTF-8 截断与主菜单续档/日报信息测试。

## 目录结构

```text
cmd/tidefall/          入口与 Windows 资源（.syso + manifest）
assets/                运行时素材、字体（OFL）、embed 入口
internal/core/         零第三方依赖的纯 Go 规则内核与单测
internal/relic/        遗物/刻印/卷轴定义、Hook 安装
internal/enemy/        意图规划器、常规敌人与三 Boss 行为
internal/run/          地图、遭遇、Run 状态机、奖励/服务、存档
internal/puzzle/       每日残局生成与 BFS 求解校验
internal/game/         Ebitengine 表现层（资源、音频、棋盘、动画、场景）
internal/game/vg/      小型 UI 矢量绘制数值转换封装
docs/RULES.md          规则裁决与结算契约（含未写死规则的默认设计）
docs/BALANCE.md        默认数值、掉落、定价、Ascension/无尽缩放表
docs/HANDOFF.md        新会话交接（状态、验证记录、关键决策、待排期）
docs/screenshots/      QA 巡检验收截图
scripts/               构建与 QA 脚本
AGENTS.md              OpenCode 工作规范
CHANGELOG.md           变更记录（Unreleased 记录区 + v1.0.0）
```

## 默认设计与实现取舍备注

- 设计基线中未明确的规则/内容均给出可测试的默认设计，完整记录在 [`docs/RULES.md`](docs/RULES.md) 与 [`docs/BALANCE.md`](docs/BALANCE.md)：Boss 具体伤害与水域处理、诅咒遗物、精英词缀、A1–A10 修正、无尽缩放、解锁定价、节点图服务层位置、卷轴/退潮令按“2 次潮汐”延迟、每日残局不携带遗物/刻印/卷轴且目标必须落水等。
- 字体使用 **Fusion Pixel 12px 比例模式 zh_hans v2026.11.10**（OFL 1.1，完整 TTF 与许可证位于 `assets/fonts/`，校验和见 `assets/fonts/README.md`）。该字体缺少 `✓ ⚠ ✦ ✔` 等符号，界面已分别改为矢量勾号、`※` 与 `＊`，并有自动缺字测试守护。
- 源素材中棋子/敌人/图块/UI 图标为 128–160px 的像素风 RGBA 图；为避免运行时把大图直接最近邻缩小导致抽稀，首次使用某个尺寸时用一次 Catmull-Rom 预滤并缓存 20–92px 结果，之后在 640×360 画布上以 1:1 或最近邻放大绘制。三张全幅背景按原尺寸（640×360 / 400×360）直接绘制，缺图时自动回退纯色。窗口整体放大到 2× 采用 `FilterNearest`。
- 连击动态微调播放音高已实现：每个 WAV SFX 在启动期解码后预生成 ±1 半音 PCM 变体（仍是 44.1kHz 立体声、复用唯一 `audio.Context`，运行时不再重采样），550ms 内连续触发同名音效时按 +1 → -1 → 原调循环。
- 悬浮说明按项目约定固定在棋盘上方说明条（`drawTopStrip`）显示，确保不覆盖棋盘上的意图/预览；不采用跟随鼠标的浮动卡片。
- 海图五层在当前 640px 宽度内可完整显示，因此采用静态横向分叉布局（无溢出时不启用横向滚动）。

## 素材与许可

- 游戏内图像与音频素材（`assets/` 下的全部 PNG、ICO/窗口图标、WAV SFX 与 BGM）除以下 3 张背景外均由 **Google Gemini 生成**；`keyart/menu_bg_640x360.png`、`keyart/battle_bg_400x360.png`、`keyart/map_bg_640x360.png` 来自项目配套背景素材（原外部素材包已移除，运行所需 PNG 保留在 `assets/keyart/` 并内嵌进单文件二进制）。游戏不联网，也不在运行时加载外置素材包。
- 字体：Fusion Pixel Font © TakWolf 及上游作者，SIL Open Font License 1.1，详见 `assets/fonts/OFL.txt` 与 `assets/fonts/README.md`。
- 项目代码采用 MIT License，见根目录 [`LICENSE`](LICENSE)。
- 第三方 Go 模块、Go 运行时及构建期工具的许可证与声明原文见 [`THIRD_PARTY_NOTICES.md`](THIRD_PARTY_NOTICES.md)。
- 运行时不联网、不收集数据；唯一本地文件为配置/存档目录中的 `save.json`、`run.json`、可选 `replays/`。
