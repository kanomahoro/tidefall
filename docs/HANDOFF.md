# 新会话交接文档（HANDOFF）

> 适用基线：**v1.0.0**（2026-12-27 完成）。新会话开始先读 `AGENTS.md`，再读本文；规则细节看 `docs/RULES.md`，数值看 `docs/BALANCE.md`，改动记录看 `CHANGELOG.md`。

## 1. 当前状态一句话

原设计基线的 M1–M4 已全部落地为可运行、可构建的完整版本《潮汐弈》Tidefall：规则内核、内容系统、三幕 Run、三 Boss、每日残局、五关教程、UI/动画/音频、存读档、QA 巡检验收工具与双平台单文件产物均已存在；当前没有已知失败的测试。

- 工作区：`/home/kanomahoro/projects/tidefall`（本地 Git 仓库，默认分支 `main`；基线提交见 `git log`）。
- 版本号：`internal/game/scene_main_menu.go` 的 `const Version = "v1.0.0"`。
- 工具链：Go `1.27.5`；Ebitengine `v2.10.7`；`golang.org/x/image v0.49.0`。
- 当前可交付产物：
  - `dist/tidefall.exe`（Windows amd64，28,704,256 字节 / 约 27.4 MiB，`CGO_ENABLED=0 -trimpath -ldflags="-s -w -H=windowsgui"`，内嵌 `tidefall.ico` 与 PerMonitorV2 DPI 清单，PE 有 `.rsrc` 段）。
  - `dist/tidefall-linux-amd64`（Linux amd64，27,951,367 字节 / 约 26.7 MiB，已做零 CGo QA 巡检）。

## 2. 最近验证记录（2026-12-27）

| 验证项 | 命令 | 结果 |
| :--- | :--- | :--- |
| 单元/集成测试 | `go test -count=1 ./...` | 通过，85 个 `Test` 函数全绿（cmd 2 / core 39 / enemy 6 / run 19 / puzzle 3 / game 16） |
| 竞态 | `go test -race -count=1 ./...` | cmd、core、enemy、game、puzzle、run 全包通过 |
| 静态检查 | `go vet ./...` | 无告警 |
| 字体缺字 | `go test ./internal/game -run TestFontGlyphCoverage` | 通过（UI 使用的特殊符号均在字体内） |
| 嵌入资源/音频 | `go test ./internal/game -run TestEmbedded` | 40 PNG（含 3 张背景、已移除旧 keyart）、16 WAV SFX、2 BGM 均能解码；OGG/WAV 44100Hz |
| 构建 | `bash scripts/build.sh` | 成功生成 `dist/tidefall.exe`（28,704,256 B）与 `dist/tidefall-linux-amd64`（27,951,367 B） |
| QA 巡检 | `bash scripts/qa_tour.sh /tmp/opencode/qa-overflow`；随后对最终发布二进制直接巡检 | 均 `exit=0`，真实 Ebitengine 窗口与合成鼠标点击，产出 27 张 PNG；最终二进制输出已覆盖 `docs/screenshots/` |
| 零 CGo Linux 二进制完整巡检 | `TIDEFALL_QA_TOUR=/tmp/opencode/qa-overflow-final2 ./dist/tidefall-linux-amd64 -config-dir /tmp/opencode/tidefall-overflow-final2-cfg -seed 24680 -daily-date 20261227` | `exit=0`，27 张 PNG；确认 `CGO_ENABLED=0` 的最终 Linux 二进制真实跑完所有场景/合成点击，含真实两步每日残局解法、通关页/神龛/失败结算补拍 |
| Linux 启动冒烟 | 直接运行 `dist/tidefall-linux-amd64 -config-dir /tmp/...` 数秒 | 正常开窗不崩溃（用 `timeout` 主动结束） |
| 音频实测 | 用户在 Windows 宿主/WSLg 环境实际运行并确认 | **有声音**（BGM/音效可听，WSLg PulseAudio 路径；不依赖缺失的 `libasound.so.2`） |
| Windows 资源 | `objdump -h dist/tidefall.exe`、`go version -m` | 有 `.rsrc` 段；`CGO_ENABLED=0`，依赖见 `go version -m` |
| 三 Boss 脚本 | `go test ./internal/run -run 'TestPincerBossSolvable|TestEyeBossSolvable|TestVortexBossSolvable'` | 全通过：巨钳 5 回合、母体 3 回合、渊潮之眼 6 回合 |

### 完整验收修复复验（2026-12-27）

对照原设计基线与 59 个原始素材文件（验收时确认 SHA-256 与 `assets/` 全部一致、全部运行时资源已内嵌）逐项复核后修复：

- **规则/流程**：卷轴消耗同步回 `RunState.Scrolls`（动作/撤销/读档/跨战/神龛槽位）；同一次结算地块最多降 1 级（跨爆炸/连锁波次也生效，碎礁之角 ExtraDrop 例外并保留 cause）；`BeforePush` 后钳制 `IgnoreArmor`；多步 `MovePush` 整路径预校验、`LeapPush` 使用 `Path[0]`；无动作且无卷轴不可手动 `EndTurn`；`WaveStrike` 不再伪造 `EvtScrollUsed`；`AfterTerrainDrop` 按读取顺序统一回调；`WarningCells` 过滤退潮令延迟格；Boss 撞“有棋子占位的高地”按普通阻挡结算；巨钳震击覆盖 8 邻格；炮手意图补全近者优先；`嗜血冲锋` 每回合限 1 次；锚卫不能抬升存活漩涡中心；A10 给漩涡母体护甲。
- **表现/交互**：真正渲染 4px 衰减震屏（此前 `AnimFx.ShakeX/Y` 未消费）；补地形下沉淡出、320ms 涨潮扫波、独立破盾顿帧震屏；`turn_end.wav` 触发；实现 ±1 半音连击变调；修复右栏模式文字压按钮与每日/教程左栏步数溢出；UTF-8 按 rune 截断；教程第 2 关必须真正阻挡/走位；每日残局 `←/→` 切日期、通关默认重试、QA 用真实两步解法；刻印/图鉴解锁/舰队数字键键盘操作；主菜单继续项显示 `Hull`、已通关每日加勾标；通关页加“再开一局”；海图节点标签避让信息条；图鉴 toast 不压底栏。
- **存档/设置**：0% 音量可持久化（`LoadSave` 以默认值为底合并，`Normalize` 只钳制范围）。
- **素材复核**：40 PNG / 16 SFX / 2 BGM 全部解码通过；WAV 均为 44.1kHz 16-bit mono、OGG 为 44.1kHz stereo；`tidefall.exe` 含 `.rsrc`、`tidefall-linux-amd64` 仅依赖 libc/libdl/libpthread；`keyart/` 三张 PNG 为运行时全幅背景（主界面、棋盘区、海图/卡片/结算页），缺失时由 `drawBackdrop` 回退纯色。
- 最新 QA 截图目视复核：主界面、舰队、海图、战斗/选子/筑高预览、结算、奖励、刻印、避风港、每日/结算、图鉴/解锁、设置、教程、三 Boss、暂停与敌方回合均无文字溢出或按钮遮挡。

### 棋盘可读性与 5 关教程优化（2027-01-01）

- 完成棋盘可读性、操作提示与教程优化清单并修正实施细节：棋子 38/48px + 脚底投影与脚底基线统一参数；意图线双层衬底、悬停聚焦压暗、失效 `×` 固定原格；地面高亮/悬停移入逐格层且保留高台遮挡；涨潮改蓝青框/水波并改用普通地面底图；HUD/技能角标与徽章锚点随尺寸收紧；`PickCell` 收紧到 `|dx|≤22, -26<dy≤14`。
- 已行动棋子始终带脚边灰勾，有 `ResetTokens` 时改金色 `+`；四枚棋子描述统一行动经济与离开坍塌口径，按钮标 `(1)` 消耗；新增推远/拉近/直击/不推挤/移动/筑高/水流的顶部说明条悬停提示；左栏统一“潮汐术卷轴/卷轴”；右栏空闲提示按合法动作动态切换；教程补 `1-4 选子`、去掉重复句；每日右栏只留目标规则。
- 核心修 `processExplosion` 浮雷坐标死代码、`MoveNoCollapse` 边界顺序与 `IntentLeapPush` 预览取 `Path[0]`。
- 教程扩为 5 关（碰撞降级与高地、意图打断与拉偏、跃迁与浮雷连锁、潮汐/重甲/卷轴），并用 `len(tutorialDefs)` 驱动关卡数；简单左栏在带卷轴关卡真实渲染卷轴槽（此前只开点击判定不显示）。
- 验证：`go test -count=1 ./...`（98 个 Test 函数）与 `go test -race -count=1 ./...` 全绿；`go vet ./...` 无告警；`bash scripts/qa_tour.sh` 产出 28 张 PNG（新增 `28_tutorial_scroll.png`），目视复核 04/05/06/07/13/18/19/20/22/24/28 截图与新增宽度测试通过；`bash scripts/build.sh` 成功重建双平台产物并整批覆盖 `docs/screenshots/`。

### v1.0 修复与视觉升级复验（2026-12-27）

v1.0 修复与视觉升级（F1–F6、V1–V3、E1）逐项修复并验收；原外部修复清单与背景素材压缩包已移除，关键结论与素材映射保存在本节、`CHANGELOG.md` 与 `assets/ASSETS_INDEX.md`：

- **F1 路径颜色**：`vg.FillPath` / `vg.StrokePath` 统一设置 `ColorScale`；替换全部 5 处直接 `vector.FillPath/StrokePath`（水域微光菱形、筑高/目标高亮、意图虚线与实线箭头、跳跃弧线不再变纯白）。
- **F2/F3 Boss HUD**：HP 标签、皇冠、顺位徽章统一走 `bossHUDLayout`（带小型名牌底板）；徽章移至 HP 右侧并留间距。漩涡母体精灵 `92 → 78px`，在棋盘第 3/4 行之间绘制，前景锚点/汐师不再被遮挡；三 Boss 截图无互压。
- **F4/F5 间距**：主菜单主标题 `Y+1`、副标题 `Y+14`；奖励卡提示 `H-21`、避风港/神龛提示 `H-25`，不再贴底。
- **F6 WSL 标题**：新增可测试的 `isWSLWith`（`WSL_DISTRO_NAME` 或 `/proc/version` 含 `microsoft`/`wsl`，忽略大小写）；WSL 下标题为 `"Tidefall"`，其他平台为 `"潮汐弈 Tidefall"`。
- **V1 背景接入**：`assets/keyart/` 新增 `menu_bg_640x360.png`、`battle_bg_400x360.png`、`map_bg_640x360.png`；主界面、战斗/每日/教程/Boss 棋盘区、海图/舰队/图鉴/设置/奖励/刻印/避风港/神龛/结算/通关页全部改用 `drawBackdrop`，失败页叠暗红遮罩。
- **V2 通透度**：主菜单左栏 `0.94 → 0.84`；可选卡片统一 `cardPanelFill()`（`alpha(ColPanel, 0.85)`）；`ColMuted` 提亮为 `#B8CBD6`。
- **V3 瘦身**：移除未再使用的旧 `keyart/tidefall_keyart_640x360.png` 与 `tidefall_keyart_1280x720.png`（约 1.33 MiB）；嵌入 PNG 总数 40。
- **E1 优雅退出**：主菜单退出只保存设置、停 BGM 并置 `Game.quitRequested`，`Game.Update` 返回 `ebiten.Termination`，不再用 `os.Exit(0)`；QA 巡检仍保留独立自动退出。
- **像素文字清晰度**：`DrawText` 经 `snapTextOrigin` 统一取整到整数像素（覆盖所有居中/右对齐标题、按钮、卡片、底栏与棋盘徽章/提示字）；`drawButton` 使用整数纵向位置；`StyleGhost` 改为深色半透明底；全部页面底栏提示改为不透明 `ColMuted` + `DrawTextShadowed`，提高舰队/奖励/图鉴次要文字不透明度；Toast 底板改用整数矩形 `toastPanelRect`，海图 Toast 显示时替换底栏提示不再叠压。
- **排版与窄栏修复**：战斗/每日/教程右栏改为人工短句/显式分行，消除 “Space 结束回 / 合。”、“Z 可撤 / 销。”、“提示”拆字及所有 `modeLabel` 孤行；战斗左栏底栏 `点击卷轴施放 · 不占行动`（原宽 144px 超出 138px 可用区）改为 `点卷轴施放，不占行动`（120px，留足 10px 右边距），右栏 `点击高亮格行动` / `Space 结束回合` 同步缩短为 `点高亮格行动` / `Space 结束`；教程左栏使用 `LeftHeader()` 两行目标标题与均衡说明；避风港/神龛刻印描述缩短为 `（需选棋子与槽位）`，服务卡高度 `190 → 200` 避免神龛长描述撞提示；暂停面板加高并下移底栏提示，每日结算按钮上移/提示下留白，奖励页跳过按钮上移；`runVictory` 面板加宽到 `W=448` 解决按钮左右越界并缩短无尽说明；失败结算长文案改写；舰队描述显式分行并修正专有名词/孤字断行。
- **自动化验证**：85 个 Test 函数全绿（新增 `cmd/tidefall/main_test.go` 2 项、`TestMainMenuExitRequestsQuit`、`TestSnapTextOrigin`、`TestRightPanelCopyFits`、`TestBattlePanelCopyFits`、`TestRewardCardCopyFits`、`TestFleetDescriptionsFitCards`、`TestServiceCopyFitsCards`）、`go test -race -count=1 ./...` 全绿、`go vet ./...` 无告警、`TestFontGlyphCoverage` 通过、`TestEmbedded` 40 PNG 通过；`scripts/build.sh` 双平台产物成功；最终 Linux 二进制零 CGo QA 巡检 `exit=0` 并产出 27 张截图（新增 `25_run_victory`、`26_shrine`、`27_result_defeat`），已同步 `docs/screenshots/` 与 README 引用截图；对设置页左上角/底栏及全部场景文字与排版做了目视复核。
- **人工未覆盖项**：Windows 真机运行/DPI/图标/音频未实测（仅交叉编译）；真人全通关与高进阶平衡试玩未做。

### Linux 运行依赖实测（当前环境）

- 静态 ELF 依赖（`ldd dist/tidefall-linux-amd64`）只有 `libdl.so.2`、`libpthread.so.0`、`libc.so.6`；Ebitengine/oto 通过 `purego.Dlopen` 在运行时加载图形/窗口/音频库，因此 `ldd` 不显示它们，编译也不需要 `-dev` 包。
- 对照 Ebitengine v2.10.7 官方安装文档核对后，当前环境具备全部**必需**与**可选推荐**运行库：`libX11.so.6`、`libGL.so.1`、`libGLX.so.0`、`libXcursor.so.1`、`libXi.so.6`、`libXinerama.so.1`、`libXrandr.so.2`、`libXrender.so.1`、`libXext.so.6`，以及 WSLg 的 PulseAudio socket（`/run/user/<uid>/pulse/native`）。
- 当前环境**缺少** `libasound.so.2`：官方文档中它只属于可选的 ALSA 回退后端；Oto 首选 PulseAudio 兼容服务（纯 Go 客户端，不需要 `libpulse`）。用户已实际运行确认**声音正常输出**，因此这是可选回退缺失，不是必需依赖缺失；无音频设备时游戏也会降级为无声而不崩溃。迁移到其他最小化 Linux 机器时，需保证显示服务 + libX11/libGL(或 libGLX) + 推荐 X11 扩展库 + PulseAudio/PipeWire 或 `libasound2` 至少一项音频后端可用。
- 项目自身没有引入任何额外系统库、CGo 或非 Ebitengine 官方体系的图形/窗口/音频依赖：`go.mod` 直接依赖只有 `github.com/hajimehoshi/ebiten/v2 v2.10.7` 与它本就依赖的 `golang.org/x/image`（我们直接用于纹理预滤与字体测试，版本 v0.49.0），其余 Go 模块全部是 Ebitengine/oto/text 的传递依赖。
- 无可用桌面显示（纯 headless/无 X11/XWayland/GL）的环境无法运行 Ebitengine 桌面窗口；自动化请在有显示服务的环境使用 QA 巡检。

**尚未验证的事项（开新会话后若涉及请优先补）**

- `dist/tidefall.exe` 没有在真实 Windows 桌面上启动/操作过；音频设备、窗口缩放、图标与 DPI 清单仅做了交叉编译与静态确认（Linux/WSLg 侧音频已由用户实测有声）。
- 人类完整通关（3 幕 12 战 + 无尽 + 高 Ascension）与各舰队平衡手感尚未系统试玩；现有 Bot 测试只保证不 panic/不软锁/状态合法，Boss 脚本测试仅覆盖默认均衡舰队的主线策略。

## 3. 目录导览：改什么去哪里

| 需求 | 位置 |
| :--- | :--- |
| 规则、结算顺序、动作合法性、预览 | `internal/core/`（重点 `engine.go` `push.go` `legal.go` `intents.go` `tide.go`）及 `internal/core/*_test.go` |
| 遗物/刻印/卷轴定义与效果 | `internal/relic/relic.go`（新效果：先查 `core/ids.go`，Hook 在 `core/rules.go`） |
| 敌人在想什么、Boss 出招/回调 | `internal/enemy/enemy.go`、`internal/enemy/enemy_test.go` |
| 地图生成/节点类型/舰队/解锁/难度 | `internal/run/defs.go`、`map.go`、`run.go`、`storage.go` |
| 遭遇、棋盘字符串、Boss 出生位 | `internal/run/encounters.go`（`playerSpawnsFor`、`boardDefs`、`bossEncounterDefs`） |
| 每日残局生成/BFS | `internal/puzzle/puzzle.go` |
| UI 场景/按钮/布局 | `internal/game/scene_*.go`、`scenes_flow.go` |
| 战斗输入、模式机、预览、右侧操作面板 | `internal/game/battle_controller.go` |
| 棋盘投影/渲染/意图/预览箭头 | `internal/game/board.go`、`internal/game/ui.go`、`internal/game/vg/` |
| 动画队列/粒子/震屏/顿帧 | `internal/game/animation.go`（事件→beat→`AnimView`；不存在第二套状态机） |
| 资源预滤/字体/文本换行 | `internal/game/assets.go`（`WrapText` 已做 ASCII 词不拆行 + 标点不落行首） |
| 音频初始化/播放/音量 | `internal/game/audio.go` |
| 存读档/续档启动结算 | `internal/run/storage.go`、`internal/game/game.go`（`finishBattleFlow`、Update 初始化段） |
| 自动巡检与截图脚本 | `internal/game/qa_tour.go`、`scripts/qa_tour.sh` |
| 截图 | `docs/screenshots/01…28_*.png`（28 张） |
| 规则/默认设计/数值 | `docs/RULES.md`、`docs/BALANCE.md` |
| 构建 | `scripts/build.sh`、`cmd/tidefall/rsrc_windows_amd64.syso`、`cmd/tidefall/tidefall.exe.manifest` |
| 素材/字体 | `assets/`、`assets/fonts/README.md`、`assets/embed.go` |

## 4. 不可回退的关键实现决策

这些是本次实现中为避免 bug 或保证可玩性做的决定，改动相关代码前务必阅读并保持测试：

1. **规则预览单一真源**：预览必须是 `core.Apply(state.Clone(), action, rules)` 的输出事件；UI 只做事件到图标的映射。不要另写“快速判断”。
2. **结算顺序与一次性集合**：`core/push.go` 的 mark/extraDrops/explodeQueue 顺序、护盾阻挡、潮汐无视护盾、浮雷“被推/地形变化/落地”触发、Boss 水域回调都在测试里锁死；`ReefHorn` 通过 `ExtraDrop` 覆盖单次只降一级。
3. **积分点击命中 `PickCell`**：先判定所有格子顶面菱形（前排优先），再判定棋子本体范围盒。若改回单次遍历，前排棋子会抢走对后排格子的点击（曾出现点击 (3,1) 选中前排撞角的 bug）。
4. **Boss 场地与按种类出生位**（`encounters.go`）：
   - 巨钳 `P` 棋盘：巨钳 (1,2)，上方 (0,2) 深水；出生位 Anchor(4,3)、首个 Wave(4,2)（R1 可走到 (3,2) 连续向上推）。
   - 母体 `V` 棋盘：中心 2×2 深水；`(4,3)` 与 `(5,3)` 为双 High 栖架；Wave 在 (5,3) 可隔空直击幽灵锚点 (2,3)，偶数回合被拉上 (4,3)（High→High 合法）。(4,3) 若是 Land 会被 Land→High 规则挡住反而致死。
   - 渊潮之眼 `X` 棋盘：眼睛在 (1,2)，(0,2) 深水；Anchor 在 (4,3)，Wave 在 (4,2)（走到 (3,2) 反复推眼睛入水）。眼睛没有普通攻击意图；压力是半场潮汐 + 半血后每 3 回合召唤。这是让带 Wave 舰队可通关的默认设计，若给眼睛加回攻击需重做三 Boss 脚本测试与平衡。
   - 三套脚本测试 `internal/run/boss_test.go` 必须继续全绿；改 Boss 机制/场地/出生位/潮汐时先跑它们。
5. **存档与退出恢复**：`validateRun` 允许 `PhaseBattle` 且战斗 `Outcome != Ongoing`；`Game.Update` 首次初始化会调用 `finishBattleFlow` 自动结算（胜利→Result/Reward，失败→Result 并清 run.json）。不要恢复旧的“拒绝已结束战斗读档”校验，否则玩家在胜利/失败动画期间关应用会丢档。`BattleSave.ActionLog` 与 `Undo` 会被持久化，读档后 `run.BattleRules()` 重建 Hook。
6. **字体缺字**：Fusion Pixel 12px 没有 `✓ ⚠ ✦ ✔ ␣ ✕` 等字形；UI 统一用矢量绘制或 `● ※ ＊ ×`。新增文案后跑 `TestFontGlyphCoverage`，并可用任意非 ASCII rune 扫描脚本检查。
7. **文本换行**：`Assets.WrapText` 已按 token 处理（`Space`/`F11` 等 ASCII 串不被拆行）；改 UI 宽度/字号后看 QA 截图防溢出。
8. **动画期间输入锁**：`battleController.Update` 在 `anim != nil` 时只推进 `AnimPlayer`；所有动作（含 EndTurn）的视图变化由 beat 推进的 `AnimView` 驱动，`Draw` 在动画中读 `AnimView + Fx`，空闲时读权威 `BattleState`。
9. **卷轴库存真源**：卷轴是一次性消耗品；`RunState.ApplyAction`/`Undo`/`FinishBattle` 与 `Store.LoadRun` 都以 `Battle.State.Scrolls` 为准同步 `RunState.Scrolls`。新增卷轴动作或读档路径时必须保持这一同步，否则消耗的卷轴会在下一战/读档后复活。
10. **0% 音量**：`Store.LoadSave` 必须先以 `DefaultSave()` 为底再 JSON 反序列化，`SaveData.Normalize` 只钳制到 `[0,1]` 而不能把 0 改回默认音量。
11. **路径颜色与背景回退**：所有 `vector.FillPath/StrokePath` 必须经 `vg.FillPath` / `vg.StrokePath`（内部 `ColorScale.ScaleWithColor`），否则默认纯白；全屏底图统一用 `drawBackdrop`（缺图自动回退纯色），卡片统一 `cardPanelFill()`；Boss HUD 用 `bossHUDLayout` 统一摆位，徽章在 HP 右侧，漩涡固定 `78px` 并在第 3/4 行之间绘制。
12. **优雅退出**：主菜单退出设置 `Game.quitRequested`，由 `Game.Update` 返回 `ebiten.Termination`；不要恢复 `os.Exit(0)`（`qa_tour.go` 的独立自动退出除外）。
13. **文字整数像素与底栏提示**：所有 UI 文本必须走 `Assets.DrawText` / `DrawTextShadowed`（内部 `snapTextOrigin` 取整），避免 12px 像素字体在半像素发虚；底栏提示使用不透明 `ColMuted` + 1px 暗影，禁止用低透明度文字直接压海图背景；Toast 底板使用 `toastPanelRect` 整数矩形。
14. **窄栏与卡片文案**：战斗右栏 82px、左栏 128px 等窄栏禁止依赖自由折行，固定提示走 `idleTipLines` / `modeLinesFor` / 人工短句并用 `TestRightPanelCopyFits`、`TestBattlePanelCopyFits` 约束宽度；舰队/奖励/服务卡片描述改动后跑 `TestFleetDescriptionsFitCards`、`TestRewardCardCopyFits`、`TestServiceCopyFitsCards` 并核对 QA；服务卡高度 200 为神龛长描述留足空间。

## 5. 测试资产清单

- `internal/core/core_test.go`：12 个必测边界、打点等基础契约。
- `internal/core/advanced_test.go`：碎礁之角、怒涛回响、反冲靴、借力水跃、末日锚链、连锁惯性、滞潮之镜、巨钳/漩涡/眼睛关键行为，以及占位高地阻挡、巨钳 8 邻格震击、漩涡中心禁止抬升、单结算跨爆炸波次只降 1 级、多步意图回滚、LeapPush Path[0]、BeforePush 负护盾穿透钳制。
- `internal/core/more_test.go`：嗜血冲锋（含每回合 1 次上限）、沉船余烬、卷轴（抬升/换位/海震/退潮令含预警延迟）、自动跳过与无动作禁止手动结束回合。
- `internal/enemy/enemy_test.go`：规划、炮手近距优先、召唤延迟、祝福距离、蟹、漩涡偶数回合。
- `internal/run/run_test.go` / `storage_test.go` / `fuzz_test.go`：地图、全遭遇/舰队/Ascension 组建（含 A10 母体护甲）、12 战主流程、无尽入口、失败银行、奖励池枯竭兜底、解锁与定价、原子存读档与损坏/未来版本备份、0% 音量持久化、卷轴消耗跨战/撤销同步、结束战斗恢复、随机 Bot 全状态机。
- `internal/run/boss_test.go`：三个 Boss 的具体通关脚本与奖励结算。
- `internal/puzzle/puzzle_test.go`：日期帮助函数、确定性、BFS 两步约束、30 连续日期、模板兜底。
- `internal/game/tutorial_test.go`：教程五关规则层通过/失败条件（碰撞降级、意图打断与汐师拉偏、跃迁跨水、浮雷连锁、卷轴不占行动、重甲不防潮汐），以及教程标题/顶部说明条宽度与关卡卷轴开关测试。
- `internal/game/font_test.go`：特殊符号字体覆盖。
- `internal/game/assets_test.go`：40 PNG（含 3 张背景尺寸与旧 keyart 移除断言）/ 音频解码、±半音 PCM 变调重采样。
- `internal/game/ui_test.go`：UTF-8 截断、主菜单续档/日报信息、退出菜单置位 `quitRequested`、文字整数像素取整 `snapTextOrigin`、右栏/战斗左右栏文案宽度 `TestRightPanelCopyFits` / `TestBattlePanelCopyFits`、奖励/舰队/刻印服务描述宽度 `TestRewardCardCopyFits` / `TestFleetDescriptionsFitCards` / `TestServiceCopyFitsCards`。
- `cmd/tidefall/main_test.go`：WSL 环境/`/proc/version` 检测与窗口标题回退。
- QA 巡检（非 Go test，真实 Ebitengine）：`scripts/qa_tour.sh` 的 28 个截图步骤覆盖主界面、舰队、海图、战斗、选子、筑高预览、筑高执行、结算、奖励、刻印镶嵌、镶嵌后地图、避风港、每日残局/结算、图鉴/解锁、设置、教程、三 Boss、教程第一关真实点击通关、暂停菜单、真实玩家移动 + 结束回合 + 敌方回合、通关页、潮汐神龛、失败结算，以及教程第 5 关的蓝框涨潮与卷轴槽。

## 6. 新会话建议工作流

1. 读 `AGENTS.md`、本文、`CHANGELOG.md` 的 `Unreleased`、必要时 `docs/RULES.md`/`docs/BALANCE.md` 对应章节。
2. 改代码前先确认是否触碰第 4 节关键决策；若触碰，先列影响面（core/relic/enemy/run/game 与存档兼容）。
3. 每次改动：
   - 规则/数值同步改相应文档与测试；
   - 在 `CHANGELOG.md` 的 `## [Unreleased]` 写 Added/Changed/Fixed/Docs/Verification；
   - 跑 `go test ./...`、`go vet ./...`，改 core 跑 `-race`；改交付代码/资源后跑 `bash scripts/build.sh`；改 UI 跑 `bash scripts/qa_tour.sh dist/qa` 并把新截图覆盖到 `docs/screenshots/`（若需要）。
4. 如果用户报告“启动测试卡住/窗口关不掉”：先查是否有残留 `tidefall` 进程，并确认是否用了 `go run` + `kill $!`/`timeout`（见 `AGENTS.md` 第 2 节）。不要直接删用户配置目录；先看它用的是哪个 `-config-dir`。
5. 发布新版本时：更新 `game.Version`、把 `Unreleased` 移入带日期的新版本、更新本文件第 2 节、运行 build 脚本。

## 7. 可选改进 / 待排期（不是已知缺陷）

- **Windows 真机验收**：在一台 Windows 10/11 上运行 `dist/tidefall.exe`，确认窗口图标、PerMonitorV2 缩放 125%/150%、F11、音频设备与 `%AppData%\tidefall\` 写入；如遇问题优先记入 `CHANGELOG.md` 的 Fixed。
- **悬浮提示卡片**：当前固定棋盘上方说明条；若要做鼠标跟随卡片，必须避开 6×6 棋盘格区域，不可遮挡意图/预览，并相应更新 QA 截图。
- **已确认的设计基线偏离（不影响验收，均为项目约定）**：悬浮说明采用棋盘上方说明条；海图五层静态展示无横向滚动；全屏结算/通关/每日/教程页沿用各自布局，不额外叠加全局顶栏；设置页以鼠标/触控板操作为主。`keyart/` 三张 PNG 为运行时全幅背景，通过 `drawBackdrop` 绘制并在缺图时回退纯色。
- **平衡试玩**：以人类试玩评估 `Vortex` 在无 Wave 舰队（破浪强攻队）与高 Ascension 下的难度；需要时改 `encounters.go` 的场地/浮雷/小兵布局或 A 表，并同步 Boss 脚本测试和 `docs/BALANCE.md`。改数值时保留三 Boss 脚本测试的语义（可以改脚本动作，但要重新验证真实通关）。
- **可选体验**：海图横向滚动动画（目前五层静态完整展示）、更多战斗快速跳过动画选项、设置中键盘调节音量等；均不属于已承诺的验收缺口。
- **手动可玩性清单**（未来若加人工通测）：Act1 巨钳→Act2 母体→Act3 眼睛→通关页→无尽一轮；每套舰队至少打到 Act2 Boss；checkpoint 保存返回/继续；每日历史切题；清空存档二次确认；存读档损坏恢复。

## 8. 已知环境与临时文件约定

- QA/冒烟测试用临时配置目录：`/tmp/opencode/...`（如 `/tmp/opencode/tidefall-qa-final`、`/tmp/opencode/qa-script`），不涉及用户真实配置目录 `os.UserConfigDir()/tidefall/`。
- 巡检生成截图可用 `bash scripts/qa_tour.sh <输出目录>`；正式截图在 `docs/screenshots/`。
- 旧的 QA 截图与运行日志在 `/tmp/opencode/`，新会话不需要依赖它们；以仓库内 `docs/screenshots/` 与脚本可重新生成的结果为准。
- `go run` 临时的 `go-build*` 可执行文件留在 `/tmp` 无妨；**不要**用会遗留游戏子进程的方式做冒烟，直接运行已构建二进制或 QA 脚本。
