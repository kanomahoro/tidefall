# AGENTS.md — 《潮汐弈》Tidefall 项目工作规范

本文件是 OpenCode 在本仓库的持久化工作指引。开始任何修改前先读本文件，再按顺序阅读：

1. `docs/HANDOFF.md`（当前状态、最近验证记录、遗留事项）
2. `CHANGELOG.md`（历史改动与 `Unreleased` 记录区）
3. `docs/RULES.md`（规则裁决与实现契约）
4. `docs/BALANCE.md`（数值、解锁、难度与掉落表）
5. `README.md`（运行、操作、构建与截图）

> 用户口头可能写作 “AGNTS.md”，按 OpenCode 规范实际文件名是 **`AGENTS.md`**。

## 1. 项目基线

- 纯单机、零联机、纯 Go + Ebitengine 的 Roguelike 抽象战棋；逻辑分辨率 `640×360`，默认窗口 `1280×720`，F11 全屏，支持自由缩放与 DPI 感知。
- 当前版本：`game.Version = "v1.0.0"`（位于 `internal/game/scene_main_menu.go`）。M1–M4 全量已实现，详见 `CHANGELOG.md` 与 `docs/HANDOFF.md`。
- 工具链：Go `1.27.x`（已验证 `go1.27.5`），`github.com/hajimehoshi/ebiten/v2 v2.10.7`，`golang.org/x/image v0.49.0`（纹理预滤与字体缺字测试）。发布构建必须 `CGO_ENABLED=0`。
- 工作区是本地 Git 仓库（默认分支 `main`）；可正常使用 `git status` / `git diff` / `git log`。`dist/` 构建产物与临时文件由 `.gitignore` 忽略，源码、素材、字体与 Windows 资源 `.syso` 纳入版本管理。
- 运行时禁止联网、禁止 CGo、禁止引入外部脚本引擎或需要外置资源文件的依赖；所有运行时图片/音频/字体必须通过 `//go:embed` 打进单文件。

## 2. 常用命令

在仓库根目录执行：

```bash
# 运行（开发）
go run ./cmd/tidefall -config-dir /tmp/opencode/tidefall-dev -seed 24680

# 测试 / 竞态 / 静态检查
go test ./...
go test -race ./internal/core/...        # 也可对所有内部包跑 -race
go vet ./...

# 一键测试 + 双平台构建（Linux 与 Windows 单文件）
bash scripts/build.sh

# 仅重新生成 Windows 图标/DPI 清单资源
REGEN_ICON=1 bash scripts/build.sh

# 真实 Ebitengine 窗口 + 合成点击巡检（自动退出，输出 35 张 PNG）
bash scripts/qa_tour.sh dist/qa
```

命令行参数（`cmd/tidefall/main.go`）：

- `-seed N`：固定新 Run 种子；`0` 时取时间戳。
- `-config-dir DIR`：覆盖配置/存档目录（默认 `os.UserConfigDir()/tidefall/`）。自动化与手测尽量用 `/tmp/opencode/...` 临时目录，别碰用户真实存档。
- `-daily-date YYYYMMDD`：覆盖“今日”日期（QA 每日残局/历史切换用）。

### 运行测试进程的纪律（重要）

- **不要**用 `go run ./cmd/tidefall` 直接做“启动后 `timeout` / `kill $!`”的冒烟测试：被杀掉的常常只是 `go run` 父进程，编译出的游戏子进程/窗口会留在后台，看起来像“测试卡住了”。
- 需要无人值守启动验证时，优先直接运行已构建二进制（`./dist/tidefall-linux-amd64` 或 `go build -o /tmp/...` 后的二进制），用 `timeout --kill-after=2s ...`，或把进程组一起终止。
- 需要自动截图/交互验证时用 `scripts/qa_tour.sh`：`TIDEFALL_QA_TOUR=<dir>` 会让游戏按脚本走完场景并 `os.Exit(0)`，不要依赖人工关窗口。
- QA 巡检使用真实桌面显示（当前环境 `DISPLAY=:0` 可用）。QA 配置目录必须是临时的。

## 3. 架构与依赖方向

```text
cmd/tidefall           入口、flag、窗口初始化
assets                 运行时素材 + Fusion Pixel 字体 + assets/embed.go（//go:embed）
internal/core          纯 Go 规则内核：零第三方依赖、不引用 Ebitengine/其他内部包
internal/relic         遗物/刻印/卷轴注册表；通过 Hook 安装规则改写
internal/enemy         意图规划器、常规敌人、礁壳蟹反震、三 Boss 回调
internal/run           地图、遭遇、Run 状态机、奖励/服务、A1–A10、无尽、存读档
internal/puzzle        每日残局生成器 + BFS 校验器
internal/game          Ebitengine 表现层：资源/音频/棋盘/动画/场景/控制器/QA
internal/game/vg       仅 UI 层使用的矢量 float 包装（不要引入 core）
```

关键边界：

- `internal/core` 不能 import `relic`/`enemy`/`run`/`game` 或任何 Ebitengine 包。
- 规则内容包（`relic`、`enemy`）通过 `core.Rules` 的 Hook 与 `core.State` 中的 ID 字符串协作；`run.BattleRules()` 负责重建 Hook 链。读档后也必须能重建。
- 结算契约：`core.Apply(state, action, rules) -> nextState, []Event, error` 是纯函数式入口；预览=克隆状态后执行同一 `Apply`。UI 不得复制/另写任何规则判断。
- 事件类型驱动动画/音频（`internal/game/animation.go` 将 `[]core.Event` 分组成 beat 并推进 `AnimView`）；表现层不改写权威状态。
- 三个 Boss 的默认场地、按棋子种类分配出生位在 `internal/run/encounters.go`（`playerSpawnsFor`、`bossEncounterDefs`、`boardDefs`）。改 Boss 场地/出生位/数值时务必跑 `internal/run/boss_test.go` 的脚本化通关测试。

## 4. 修改守则（必须遵守）

### 4.1 每次改动都更新 CHANGELOG

- 在 `CHANGELOG.md` 的 `## [Unreleased]` 下追加一条，按 `Added / Changed / Fixed / Removed / Docs / Verification` 分类；写清楚改了什么、为什么、怎么验证。
- 发布时才把 `Unreleased` 内容移到新版本标题下并更新日期、`game.Version`、对应 tag。
- 不要写空泛的“优化体验”；写可核对的事实（例如“修复 X：现在 Y”）。

### 4.2 规则 / 数值 / 内容

- 任何规则裁决或结算顺序变化：同步更新 `docs/RULES.md`，并在 `internal/core/*_test.go` 增加/修改测试；`go test -race ./internal/core/...` 必须全绿。
- 任何数值、解锁定价、掉落、A1–A10、无尽缩放、诅咒/词缀变化：同步更新 `docs/BALANCE.md` 与相关测试（`internal/run/storage_test.go`、`boss_test.go`、`fuzz_test.go` 等）。
- 新遗物/刻印/卷轴/舰队/敌人：补注册表定义、图鉴数据、奖励池/兼容性校验与测试；确保所有 ID 可被存档解析、图标路径存在。
- 保持确定性：所有随机必须来自显式种子（`run.Seed`、哈希、`enemy.planRNG`），不要用全局 `math/rand` 或时间做规则随机。
- 修改推挤/坍塌/潮汐/浮雷/护盾时，至少复查并跑通 `internal/core/core_test.go`、`advanced_test.go`、`more_test.go` 以及三个 Boss 脚本测试。

### 4.3 UI 与表现层

- 所有界面必须留在 `640×360` 安全区（边距约 12px，文本请用 12px/24px 整数尺寸以贴合像素网格）；改布局后运行 `scripts/qa_tour.sh` 并目视检查对应 PNG。
- 改 UI 后同步更新 `docs/screenshots/`（从 QA 输出整批覆盖）与 README 中引用的截图（若涉及）。
- 棋子/地块点击命中用 `PickCell`（先判定顶面菱形，再判定棋子本体范围），不要改回“先到先得”的简单遍历，否则前排棋子会劫持后排格子的点击。
- 悬浮说明统一显示在棋盘上方说明条（`drawTopStrip`），禁止覆盖棋盘上的意图/预览；新增提示请沿用 `tooltip()` 与 `host.Header()` 机制。
- 新增中文/符号前检查字体覆盖：`go test ./internal/game -run TestFontGlyphCoverage`。Fusion Pixel 12px **没有** `✓ ⚠ ✦ ✔ ␣ ✕` 等字形；已用矢量勾号、`●`、`※`、`＊`、`×` 等替代。不要在 UI 文案中引入未验证的特殊符号或彩色 emoji。
- 动画/输入锁：`battleController.Update` 在 `anim != nil` 时只推进动画并忽略输入；不要绕过这一层让操作在事件播放期间生效。
- 颜色/按钮/面板请复用 `ui.go` 与调色板（`Col*`）；矢量绘制优先经 `internal/game/vg` 包装（它接受 int/float32/float64 混用）。路径填充/描边必须走 `vg.FillPath` / `vg.StrokePath`（内部已设置 `ColorScale`），直接调用 `vector.FillPath` / `vector.StrokePath` 时也必须自行设置 `DrawPathOptions.ColorScale`，否则默认会画成纯白。
- 全屏背景统一用 `drawBackdrop`（带图片缺失回退纯色）；可选项卡片统一用 `cardPanelFill()`，避免各页面透明度与回退行为漂移。
- 所有 UI 文本必须走 `Assets.DrawText` / `DrawTextShadowed`（内部统一取整到整数像素，像素字体在 .5 坐标会发虚）；底栏提示使用不透明 `ColMuted` + `DrawTextShadowed`，不要在复杂背景上使用低透明度提示字；Toast 底板用 `toastPanelRect` 保证整数坐标。
- 窄栏（战斗右栏 82px、左栏 128px 可用宽等）禁止依赖自由折行，必须使用人工短句/显式分行并用 `TextWidth` 单测约束每行宽度；修改卡片描述后跑 `TestRightPanelCopyFits`、`TestBattlePanelCopyFits`、`TestRewardCardCopyFits`、`TestFleetDescriptionsFitCards`、`TestServiceCopyFitsCards` 与全量 QA 截图。

### 4.4 资源、字体与嵌入

- `assets/embed.go` 的 `//go:embed` 每条必须单行且使用 `//go:embed` 前缀；不能换行续行，不能把 `\` 写进模式。
- 资源文件路径必须与 `ASSETS_INDEX.md`/代码一致；删除或重命名 PNG/音频前先全局 grep。
- 不要更换 `assets/fonts/fusion-pixel-12px-proportional-zh_hans.ttf` 而不更新 `assets/fonts/README.md`（版本、SHA-256、OFL 许可证）与 `font_test.go`。
- Windows 图标/DPI 清单：源是 `assets/tidefall.ico` 与 `cmd/tidefall/tidefall.exe.manifest`，生成 `cmd/tidefall/rsrc_windows_amd64.syso`（`github.com/akavel/rsrc@v0.10.2`，见 `scripts/build.sh` 的 `REGEN_ICON=1`）。不要手改 `.syso`。
- 音频：全局唯一 `audio.Context(44100)`；WAV 启动期预解码进三路轮换 `Player` 池；两首 BGM 用 `InfiniteLoop` 流式播放且同一时刻只允许一首在播；静音只调音量不销毁 Player。修改音频池时注意 `TestEmbeddedAudioDecodes`。

### 4.5 存档与确定性

- `save.json` / `run.json` schema 版本在 `internal/run`（当前 `SaveData.Version=1`、`RunVersion=1`）。新增字段优先向后兼容；破坏性变更必须加迁移/回退测试（`internal/run/storage_test.go`）。
- 写入必须保持“先写 `.tmp` → `fsync` → 原子改名”；解析失败/未来版本要备份 `.corrupt-<nano>` 并回退，不能崩游戏。
- 战斗每次动作后 `RunState.ApplyAction` 记录 `ActionLog` 与撤销栈，`BattleController` 调用 `AfterMutation -> persistRun`。若战斗已带 `Outcome` 时应用退出，启动时 `Game.Update` 会调用 `finishBattleFlow` 自动结算，不要删掉这段逻辑或重新收紧 `validateRun` 对已结束战斗的拒绝。
- `F10` 复现导出（`replays/replay-<nano>.json`）与 `-seed` 是排障入口；改动状态结构时确认 `core.BattleState`、`run.BattleSave` 仍可 JSON round-trip。

### 4.6 UI 资源与场景入口

- 主要场景构造器：`newMainMenuScene`、`newFleetSelectScene`、`newMapScene`、`newBattleScene`、`newResultScene`、`newRewardScene`、`newSigilScene`、`newServiceScene`、`newRunVictoryScene`、`newDailyScene`、`newTutorialScene`、`newSettingsScene`、`newCodexScene`。
- 场景切换统一走 `Game.SetScene`（会调用可选的 `Enter(g)` 播放 BGM/音效）。不要在场景外直接改 `g.scene`（`qa_tour.go` 除外）。
- 共享战斗输入/预览/面板：`internal/game/battle_controller.go` + `internal/game/board.go`；`Run` 战斗、每日残局、教程三处都复用同一个 `BattleHost` 接口（`runBattleHost` / `sandboxHost`）。改输入逻辑要同时考虑三种 host。

## 5. 验证门禁（完成任何任务前）

最低要求：

1. `gofmt -w internal cmd assets`（或保证修改文件已 gofmt）。
2. `go test ./...` 全绿。
3. 改过 `internal/core` 必跑 `go test -race ./internal/core/...`。
4. `go vet ./...` 无告警。
5. `CHANGELOG.md` 的 `Unreleased` 已记录。
6. 如果改了可交付代码/资源：`bash scripts/build.sh` 成功产出 `dist/tidefall.exe` 与 `dist/tidefall-linux-amd64`。
7. 如果改了 UI/布局/输入/动画：`bash scripts/qa_tour.sh dist/qa` 正常 `exit 0` 并检查相关截图；必要时同步 `docs/screenshots/`。

当前测试资产（共 102 个 Test 函数；`bosslab` 构建标签下的评估工具不计入）：

- `cmd/tidefall`：WSL 检测与窗口标题回退、默认中文标题。
- `internal/core`：规则内核（含 12 个必测边界 + 遗物/卷轴/Boss 机制）。
- `internal/enemy`：意图规划、召唤延后、嗜水/推挤距离、蟹移动；碎礁之角使漩涡吞噬任意溺死小兵/浮雷。
- `internal/run`：流程/存档/解锁/奖励兜底、随机 Bot 全状态机、三个 Boss 的脚本化通关测试（均衡舰队；漩涡母体另有破浪强攻队碎礁之角路线，`boss_test.go`）。
- `internal/puzzle`：确定性、BFS 校验、兜底模板。
- `internal/game`：5 关教程真实规则流程、字体缺字检查、嵌入资源/音频解码（40 PNG / 16 SFX / 2 BGM）、主菜单续档、优雅退出、文字整数像素对齐、窄栏文案与卡片描述宽度测试、玩家预览配色对比度测试。

已知边界与取舍（详见 `docs/HANDOFF.md`）：

- Windows 可执行文件在 Linux 上交叉编译并确认含 `.rsrc`；**尚未在真实 Windows 机器上启动验收**。
- 音效采用并发音效池（原调 3 路 + 预生成 ±1 半音变体各 2 路）与动态音量；连击动态变调 PCM 变体已实现（550ms 内同名音效连击按 +1 → -1 → 原调循环，运行时零重采样）。
- 悬浮提示在棋盘上方固定说明条显示；海图五层在 640px 内完整展示，无横向滚动。
- 渊潮之眼没有普通攻击意图（压力来自半场潮汐与半血后召唤）；这是为了让三套带 Wave 舰队都可用简单策略通关而做的默认设计，并已有脚本测试保护。

## 6. 打包 / 发布

- 先更新 `CHANGELOG.md`、`game.Version`，必要时 `docs/HANDOFF.md` 的“最近验证记录”。
- `bash scripts/build.sh`（`REGEN_ICON=1` 仅在图标/清单改动时需要）。
- 产物：`dist/tidefall.exe`（Windows amd64，`CGO_ENABLED=0 -trimpath -ldflags="-s -w -H=windowsgui"`，内嵌图标 + PerMonitorV2 清单）与 `dist/tidefall-linux-amd64`。
- 不要提交/保留 `/tmp` 以外的调试配置目录；`dist/qa` 若为临时巡检输出，按需保留或清理，不要覆盖 `docs/screenshots` 以外的正式文档。
- 已初始化本地 Git 仓库（`main` 分支）；`.gitignore` 忽略 `dist/`、临时文件与本地 replays。UI/教程基线包含 5 关新手教程、35 张 QA 截图与 102 个默认 Test 函数（另有 `bosslab` 构建标签评估工具）。

## 7. 棋盘与教程实现约定（2027-01-01 增补）

- 棋盘保持逐格画家顺序：地块 → 该格地面高亮/悬停/投影 → 该格棋子 → 顶层 `▲`/意图/预览，不要把所有棋子和地块拆成两趟，否则前排 `High` 会失去对后排棋子的遮挡。
- 棋子绘制尺寸与脚底基线集中由 `pieceRenderSize` / `pieceCenterOffsetY` 提供；调尺寸时必须同时检查投影、护盾/精英角标、Boss HUD 与意图徽章锚点。
- 棋盘反馈分层：涨潮预警用带暗衬底的青蓝框/水波（`drawTideWarningOverlay`），敌方攻击用红橙意图线与箭头（目标框同样带随 `lineAlpha` 缩放的暗衬底）；已行动棋子始终带脚边标记，`ResetTokens` 可用时改金色 `+`。玩家操作层（候选格、悬停框、移动/推挤/水流/卷轴预览）统一加 `ColDeepDark` 暗色衬底，使用 `drawOutlinedDiamond` / `drawOutlinedDiamondA` / `solidOutlinedArrowBetween` / `dashedOutlinedArrowBetween` / `dashedOutlinedLine`；`HlMove` 为亮蓝、悬停框为金色。禁用按钮与次要提示不要用 `ColDim` 正文，改用 `alpha(ColMuted, 0.8+)`。
- 新手教程按 `tutorialDefs` 驱动（当前 5 关），关卡数一律用 `len(tutorialDefs)`；第 5 关带卷轴，`host.allowScroll = len(state.Scrolls) > 0` 且简单左栏必须渲染真实卷轴槽，不能只开输入判定。
- 战斗顶部说明条只容纳 2 行 tooltip；`pieceDisplayDesc`、按钮提示与教程顶栏文案改动后跑 `TestPieceDescriptionsFitTooltip`、`TestTutorialHeadersFitTopStrip` 与 `TestRightPanelCopyFits`。
