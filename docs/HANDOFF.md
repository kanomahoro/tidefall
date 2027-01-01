# 新会话交接文档（HANDOFF）

> 基线：**v1.0.0**（2026-12-27），最近 UI 更新：2027-01-01。开始前先读 `AGENTS.md`；规则看 `docs/RULES.md`，数值看 `docs/BALANCE.md`，逐项改动记录看 `CHANGELOG.md`。

## 1. 当前状态

- 工作区：`/home/kanomahoro/projects/tidefall`（本地 Git 仓库，`main` 分支）；版本号 `internal/game/scene_main_menu.go` 的 `Version = "v1.0.0"`。
- 工具链：Go `1.27.5`、Ebitengine `v2.10.7`、`golang.org/x/image v0.49.0`；发布构建 `CGO_ENABLED=0`。
- M1–M4 已全部落地：规则内核与内容系统、三幕 Run 与三 Boss、每日残局、五关教程、UI/动画/音频、存读档、QA 巡检与双平台单文件产物。
- 规模与验证：**102 个默认 Test 函数**全绿（另有 `bosslab` 构建标签评估工具）；`scripts/qa_tour.sh` 产出 **35 张** QA 截图（`docs/screenshots/`）。
- 当前 `dist/` 产物：`tidefall.exe`（Windows amd64，28,757,504 B，含图标 + PerMonitorV2 清单 + `.rsrc`）与 `tidefall-linux-amd64`（28,004,615 B）。

## 2. 最近验证（2027-01-01）

- **Boss 可通关性与碎礁之角修复复测（`bosslab`）**：新增构建标签评估工具 `internal/run/bosslab_test.go` 与报告 `docs/BOSS_VERIFICATION.md`。修复「碎礁之角」持有者使任意非 Boss 小兵/浮雷溺死触发漩涡吞噬后，破浪队 A0 漩涡母体由 0/97 升至 **97/97**；修复后 A0 100 种子/舰队完整通关：均衡 98/100、破浪 90/100、控潮 97/100、守望 100/100（均无实际战败，stall 为搜索未找到方案）。剩余观察点：破浪队巨钳 97/100、渊潮之眼 90/97（steady 平均 20.3 回合；`bold` 19/19 平均 7.6 回合；`scroll` 10/10），以及 A6/A8–A10 小样本压力；QA 巡检 35 张（含三 Boss 场景）通过；真实点击整场 Boss 通关与人工手感仍未验收。
- 全量测试：`go test -count=1 ./...`、`go test -race -count=1 ./...`、`go vet ./...` 全部通过。
- 对比度与预览：玩家候选格改亮蓝双层描边、悬停框改金色双层描边、全部玩家预览箭头/落点框增加 `ColDeepDark` 衬底；新增 `TestPlayerPreviewColorsContrastWithDarkBacking`。
- 全场景实机图复核：禁用按钮/次要提示提亮，涨潮预警与敌方意图目标框统一加暗色衬底（保留悬停聚焦压暗）；QA `bash scripts/qa_tour.sh /tmp/opencode/qa-color` `exit=0` 产出 35 张 PNG，已全量目视并覆盖 `docs/screenshots/`。
- 构建：`bash scripts/build.sh` 成功生成上述双平台产物（`go test -count=1 ./...`、`-race ./internal/game/...`、`go vet ./...` 通过）。
- 历史修复与逐项验证细节见 `CHANGELOG.md`；已知边界见第 6 节。

## 3. 目录导览：改什么去哪里

| 需求 | 位置 |
| :--- | :--- |
| 规则、结算顺序、动作合法性 | `internal/core/`（重点 `engine.go` `push.go` `legal.go` `intents.go` `tide.go`）及 `*_test.go` |
| 遗物/刻印/卷轴与 Hook | `internal/relic/relic.go`、`internal/core/ids.go`、`internal/core/rules.go` |
| 敌人意图与 Boss 行为 | `internal/enemy/enemy.go`、`internal/enemy/enemy_test.go` |
| 地图、舰队、解锁、难度、遭遇/棋盘 | `internal/run/defs.go`、`map.go`、`run.go`、`storage.go`、`encounters.go` |
| 每日残局生成/BFS | `internal/puzzle/puzzle.go` |
| UI 场景/布局 | `internal/game/scene_*.go`、`scenes_flow.go` |
| 战斗输入/模式/预览/面板 | `internal/game/battle_controller.go`、`internal/game/board.go`、`ui.go`、`internal/game/vg/` |
| 动画/粒子/震屏 | `internal/game/animation.go`（事件→beat→`AnimView`，无第二套状态机） |
| 资源/字体/换行/音频 | `internal/game/assets.go`、`audio.go`；素材索引 `assets/ASSETS_INDEX.md` |
| 存读档与续档结算 | `internal/run/storage.go`、`internal/game/game.go`（`finishBattleFlow`、Update 初始化段） |
| QA 巡检/截图 | `internal/game/qa_tour.go`、`scripts/qa_tour.sh`、`docs/screenshots/01…35_*.png` |
| 规则/数值文档 | `docs/RULES.md`、`docs/BALANCE.md` |
| 构建 | `scripts/build.sh`、`cmd/tidefall/rsrc_windows_amd64.syso`、`tidefall.exe.manifest` |

## 4. 不可回退的关键实现决策

1. **预览单一真源**：预览必须执行 `core.Apply(state.Clone(), action, rules)` 并用返回的 `[]Event` 驱动图标；UI 不复制规则判断。
2. **结算顺序与一次性集合**：`core/push.go` 的 mark/extraDrops/explodeQueue 顺序、护盾/潮汐/浮雷触发与 Boss 回调由测试锁定；`ReefHorn` 通过 `ExtraDrop` 覆盖单次只降一级。
3. **点击命中 `PickCell`**：先判所有格子顶面菱形（前排优先），再判棋子本体范围；不能改回单次遍历，否则前排棋子抢后排点击。
4. **Boss 场地与按种类出生位**（`internal/run/encounters.go`）：
   - 巨钳：巨钳 (1,2)，上方 (0,2) 深水；出生位 Anchor(4,3)、首个 Wave(4,2)。
   - 母体：中心 2×2 深水；(4,3)/(5,3) 双 High 栖架；Wave (5,3) 可直击 (2,3)，偶数回合拉上 (4,3)。
   - 渊潮之眼：眼睛 (1,2)，(0,2) 深水；Anchor(4,3)、Wave(4,2)。眼睛没有普通攻击意图（压力来自半场潮汐与半血召唤）。改这些布局/机制必须跑通 `internal/run/boss_test.go` 三套脚本测试并同步 `docs/BALANCE.md`。
5. **存档与退出恢复**：`validateRun` 允许带 `Outcome` 的 `PhaseBattle`；`Game.Update` 初始化时调用 `finishBattleFlow` 自动结算。不要恢复“拒绝已结束战斗读档”，否则胜/负动画期间关闭会丢档；读档后由 `run.BattleRules()` 重建 Hook。
6. **卷轴库存真源**：`RunState.Scrolls` 始终与 `Battle.State.Scrolls` 同步（动作、撤销、跨战、读档/神龛槽位），否则卷轴会复活/丢失。
7. **字体与文本**：Fusion Pixel 缺少 `✓ ⚠ ✦ ✔ ␣ ✕`；用矢量绘制或 `● ※ ＊ ×` 替代，新增文案跑 `TestFontGlyphCoverage`。文本走 `DrawText`/`DrawTextShadowed`（整数像素对齐），窄栏使用人工短句并跑 `TestRightPanelCopyFits`、`TestBattlePanelCopyFits`、`TestTutorialHeadersFitTopStrip` 等宽度测试。
8. **动画与输入锁**：`battleController.Update` 在 `anim != nil` 时只推进动画并忽略输入；表现层读 `AnimView`，空闲时读权威 `BattleState`。
9. **0% 音量**：`LoadSave` 先以 `DefaultSave()` 为底再反序列化；`Normalize` 只钳制到 `[0,1]`，不能把显式 0 改回默认。
10. **绘制约定**：路径绘制走 `vg.FillPath`/`vg.StrokePath`（保证 `ColorScale`）；背景走 `drawBackdrop`（缺图回退纯色）；卡片走 `cardPanelFill()`；Boss HUD 走 `bossHUDLayout`（漩涡 `78px`，第 3/4 行之间绘制）；主菜单退出通过 `Game.quitRequested` 返回 `ebiten.Termination`，不要恢复 `os.Exit(0)`（QA 自动退出除外）。
11. **棋盘与玩家操作层**：保持逐格画家顺序（地块→地面高亮/悬停/投影→棋子→顶层意图/预览）。玩家操作预览统一走 `drawOutlinedDiamond`/`solidOutlinedArrowBetween`/`dashedOutlinedArrowBetween`/`dashedOutlinedLine` 的暗色衬底；`HlMove` 为亮蓝，悬停框为金色，敌袭保持红橙、涨潮保持青蓝、筑高绿、推挤/目标/卷轴交换金。

## 5. 测试与 QA 资产

- 单元/集成：`cmd/tidefall`、`internal/core`（基础/高级/更多边界）、`internal/enemy`、`internal/run`（流程/存档/Bot/三 Boss 脚本）、`internal/puzzle`、`internal/game`（教程五关、字体、资源/音频、主菜单、UI 宽度/取整、预览配色对比度）。
- QA 巡检（非 Go test，真实 Ebitengine）：`bash scripts/qa_tour.sh <输出目录>` 共 35 步/张，覆盖主界面、舰队、海图、战斗/选子/筑高、结算/奖励/刻印/避风港/每日/图鉴/解锁/设置、教程 1 与 5 关、三 Boss、暂停/敌方回合、通关页、神龛、失败结算，以及 29–35 号 7 类操作预览；使用 `TIDEFALL_QA_TOUR` 自动退出。
- 自动化命令：`go test ./...`、`go test -race ./internal/core/...`（或全部内部包）、`go vet ./...`、`bash scripts/build.sh`、`bash scripts/qa_tour.sh dist/qa`；Boss 评估用 `go test -tags bosslab ./internal/run -run TestBossLab -count=1 -v`（参数见 `docs/BOSS_VERIFICATION.md`，默认测试不编译）。

## 6. 已知边界、环境与待办

- **Windows 真机未验收**：`dist/tidefall.exe` 仅交叉编译并静态确认 `.rsrc`、`CGO_ENABLED=0`；尚未在真实 Windows 10/11 验证图标、DPI 缩放、F11、音频与 `%AppData%\tidefall\`。
- **Linux 运行依赖**：静态 ELF 仅依赖 `libc/libdl/libpthread`；运行需显示服务（X11/XWayland）与 OpenGL（`libX11.so.6`、`libGL.so.1` 或 `libGLX.so.0`）及推荐 X11 扩展库（`libXcursor/Xi/Xinerama/Xrandr/Xrender/Xext`）。音频首选用 PulseAudio/PipeWire（纯 Go 客户端，不需 `libpulse`）；ALSA `libasound.so.2` 仅为可选回退。无音频设备可无声运行，纯 headless 无显示则无法运行。
- **AI 生成素材说明**：除 `assets/fonts/` 的 Fusion Pixel 字体（OFL 1.1）外，全部图像与音频素材（含三张 `keyart/` 全幅背景）均由 Google Gemini 生成；字体已内嵌并经 `TestFontGlyphCoverage` 检查。
- **未做人工验收**：人类完整通关（3 幕 12 战 + 无尽 + 高 Ascension）与舰队/高进阶平衡手感尚未系统试玩；现有 Bot 与三 Boss 脚本覆盖默认均衡舰队，破浪队新增漩涡母体碎礁之角路线测试，但破浪队对渊潮之眼的实际人类体验、A6/A10 破浪压力与高进阶 A8–A10 的方案找到率下降仍需更强搜索/人工复核（`bosslab` 数据均无实际战败）。可选待排期：Windows 真机验收、高进阶平衡调整、更多键盘音量/跳过动画选项。
- **约定**：悬浮说明固定在棋盘上方说明条；海图五层静态完整展示无横向滚动；QA/手测使用 `/tmp/opencode/...` 临时配置目录，不碰用户真实存档；`dist/` 已忽略，重新运行 `bash scripts/build.sh` 生成。

## 7. 新会话工作流

1. 读 `AGENTS.md`、本文、`CHANGELOG.md` 的 `Unreleased`；按需查 `docs/RULES.md`/`docs/BALANCE.md`。
2. 改代码前确认是否触碰第 4 节决策与相关测试；规则/数值同步更新文档与测试，UI 同步 `docs/screenshots/`。
3. 在 `CHANGELOG.md` 的 `## [Unreleased]` 记录 Added/Changed/Fixed/Removed/Docs/Verification；提交前跑 `gofmt`、`go test ./...`、`go vet ./...`（改 core 跑 race；改交付代码/资源跑 `scripts/build.sh`；改 UI 跑 `scripts/qa_tour.sh dist/qa`）。
4. 发布版本时更新 `game.Version`，把 `Unreleased` 移入带日期的新版本并更新本文件验证记录。`go run` 切勿用会遗留游戏子进程的 `kill $!`/`timeout` 方式做冒烟，直接跑已构建二进制或 QA 脚本。
