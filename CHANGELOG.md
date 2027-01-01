# Changelog

本文件记录《潮汐弈》Tidefall 的所有重要更改。格式参考 [Keep a Changelog](https://keepachangelog.com/)，版本号与 `internal/game/scene_main_menu.go` 中的 `game.Version` 保持一致。

**维护约定（见 `AGENTS.md`）**

- 所有尚未发布的改动写在 `## [Unreleased]` 下，按 `Added / Changed / Fixed / Removed / Docs / Verification` 分类。
- 发布时把 `Unreleased` 移到新版本标题下并写上日期；同时更新 `game.Version`、`docs/HANDOFF.md` 的最近验证记录，并运行 `scripts/build.sh`。
- 规则变化同步 `docs/RULES.md`，数值/解锁/难度变化同步 `docs/BALANCE.md`，UI 变化同步 `docs/screenshots/` 与 README（如涉及）。

## [Unreleased]

<!-- 新改动写在这里。示例：
### Added
- ...
### Changed
- ...
### Fixed
- ...
### Docs
- ...
### Verification
- `go test ./...` / `bash scripts/build.sh` / `bash scripts/qa_tour.sh`
-->

### Added

- 接入三张由 Google Gemini 生成的像素背景（PNG 位于 `assets/keyart/` 并内嵌进二进制）：`assets/keyart/menu_bg_640x360.png`（主界面）、`battle_bg_400x360.png`（战斗/每日残局/教程/Boss 棋盘区 `x=148`）、`map_bg_640x360.png`（海图/舰队/图鉴/设置/奖励/刻印/避风港/神龛/结算/通关页）；新增 `drawBackdrop` 统一绘制并在图片缺失时回退纯色。
- 新增 `vg.FillPath` / `vg.StrokePath` 路径绘制辅助函数（强制设置 `ColorScale`），新增主菜单退出置位测试与 WSL 窗口标题回退测试。
- 音效连击动态变调：每个 SFX 启动期预解码后额外生成 ±1 半音 PCM 变体（仍为 44.1kHz 立体声，不创建第二个音频 Context），550ms 内连续触发同名音效时按 +1 → -1 → 原调循环，保持 3 路原调 + 2×2 路变调 Player 轮换。
- 新手教程扩充为 5 关互动残局：坍塌与推挤、碰撞降级与高地、意图打断与拉偏、跃迁与浮雷连锁、潮汐/重甲/卷轴；第 5 关在教程简单左栏中显示真实卷轴槽，并将 `allowScroll` 按关卡库存开启。
- 新增可选 Boss 评估工具 `internal/run/bosslab_test.go`（`//go:build bosslab`，普通 `go test ./...` 不编译）：用确定性有限束搜索参考玩家从真实地图/奖励/服务/战斗流程跑完整局，输出各舰队与 Ascension 的 Boss 方案找到率、回合/船壳/棋子成本及未找到方案时的战斗状态；支持 `steady` / `bold` / `scroll` 策略与 JSON 结果导出。

### Changed

- 视觉通透度与对比度：主菜单左栏底栏 `ColDeepDark` 透明度 `0.94 → 0.84`；舰队/奖励/刻印/避风港/神龛/图鉴等可选卡片统一 `cardPanelFill()`（`alpha(ColPanel, 0.85)`）；`ColMuted` 由 `#9BB0BD` 提亮为 `#B8CBD6`；战斗区、卡片页与结算页按新背景调整遮罩（失败页叠暗红遮罩）。
- 像素文字清晰度：所有 `DrawText` 经 `snapTextOrigin` 将左/中/右对齐起点取整到整数像素；`drawButton` 使用整数纵向坐标；`StyleGhost` 改为深色半透明底；所有页面底栏提示改为不透明 `ColMuted` + `DrawTextShadowed`（不再用低透明度文字压海图背景），舰队/奖励副标题与图鉴/刻印卡片次要文字同步提高不透明度；Toast 面板改用 `toastPanelRect` 输出整数矩形，海图 Toast 显示时替换底栏提示不再叠压。
- Boss HUD 统一布局：HP 文本、皇冠与顺位徽章由 `bossHUDLayout` 计算并加小型名牌底板，徽章移到 HP 右侧并与底板留 `4px` 间距；漩涡母体精灵 `92 → 78px`，改在棋盘第 3/4 行之间按画家顺序绘制，前景锚点/汐师不再被遮挡。
- 主菜单退出改为 `Game.quitRequested` → `Game.Update` 返回 `ebiten.Termination`，保存设置与停止 BGM 后优雅退出（QA 巡检仍保留独立自动退出）。
- 每日/教程/主菜单按钮与卡片底部提示留白：主菜单主标题 `r.Y+1`、副标题 `r.Y+14`；奖励卡提示 `H-21`、避风港/神龛提示 `H-25`。
- 排版与窄栏布局：战斗/每日/教程右栏改用 `idleTipLines` 与 `modeLinesFor` 人工短句/显式分行（配合 `TestRightPanelCopyFits` 约束 82px 宽度）；战斗左栏底提示缩短为 `点卷轴施放，不占行动`（原宽 144px 超出 138px 限宽，新文案 120px 留足 10px 右边距）；教程左栏用 `LeftHeader()` 输出两行目标标题与均衡说明；避风港/神龛刻印服务描述改为 `（需选棋子与槽位）`、服务卡加高到 `200`；暂停面板加高到 `230` 并下移底部提示；每日结算按钮上移/提示留白；奖励页“跳过”按钮上移；通关页面板加宽到 `W=448` 并缩短无尽说明；失败结算长句改写；舰队描述显式分行并消除专有名词/孤字断行。
- 棋盘可读性升级：棋子使用脚底椭圆投影与更小的 38px 普通/48px Boss 贴图（跃迁/潮行者单独校准脚底基线），高亮与悬停框移入逐格地面层、保留高台遮挡；敌方意图线全部加暗色衬底，悬停持有意图的敌人时其余意图线压暗；涨潮预警改为蓝青框+水波标记并改用普通地面底图，敌方攻击保持红橙框与箭头；失效意图的灰菱形和 `×` 固定在原格顶面；已行动棋子在脚边加灰勾，存在行动重置 token 时改为金色 `+` 标记。
- 战斗文案与提示：四枚棋子描述统一说明行动消耗、每子限动与离开起点坍塌；按钮补 `(1)` 消耗，推远/拉近/直击/不推挤/移动/筑高/水流在悬停时由顶部说明条解释；左栏标题统一为“潮汐术卷轴”，右栏空闲提示按行动状态动态切换（空闲/可再动/无棋可动/用尽/可用卷轴），教程右栏补 `1-4 选子` 并去掉与左栏重复的提示、每日右栏只保留目标规则。
- 玩家操作框与预览箭头对比度：新增 `drawOutlinedDiamond`、`solidOutlinedArrowBetween`、`dashedOutlinedArrowBetween`、`dashedOutlinedLine` 与 `colMoveBlue #1E6FE0` / `colMoveLine #4CA3FF`；`HlMove`、移动箭头/落点框改亮蓝 + `ColDeepDark` 双层描边；悬停框改为金色 `ColGold` + `ColDeepDark` 底；筑高、目标、卷轴、撞角推挤、汐师水流直击/推拉、换位漩涡与海震卷轴预览全部增加暗色衬底；`RaiseFirst`/筑高主格与额外格统一描边菱形。QA 巡检追加 29–35 号 7 张操作预览截图（QA 专用沙盒场景，不影响正常流程）。
- 实机图全场景二次可读性复核：禁用按钮文字由 `ColDim` 提亮为 `alpha(ColMuted, 0.85)`；战斗左栏“尚无遗物”、底栏操作提示、空卷轴槽 `+`、每日/教程辅助提示及不可用服务卡文案提亮；涨潮预警青蓝框与水波增加 `ColDeepDark` 衬底；敌方意图目标框/整行扫掠/砸击/召唤/失效标记及每日标星目标统一走暗色衬底菱形（暗底透明度随 `lineAlpha` 缩放以保留悬停聚焦压暗）；选中棋子金色脉冲框也补暗边。

### Removed

- 移除不再使用的旧参考图 `assets/keyart/tidefall_keyart_640x360.png` 与 `assets/keyart/tidefall_keyart_1280x720.png`（约 1.33 MiB），嵌入 PNG 总数调整为 40。
- 删除 `internal/game/scene_tutorial.go` 中未使用的 `tutorialScene.parent` 占位字段。

### Fixed

- 修复多场景文字排版问题：战斗左栏底提示 `点击卷轴施放 · 不占行动` 超出 148px 面板，改为 `点卷轴施放，不占行动` 并约束左栏文案 ≤128px；右栏提示 `点击高亮格行动` / `Space 结束回合` 超出 82px 宽度，缩短为 `点高亮格行动` / `Space 结束`；战斗/每日/教程右栏消除 `Space 结束回 / 合。`、`Z 可撤 / 销。`、`提示` 拆字与上下文指令孤行；教程左栏不再拆开 `第 1/3 关` 或留下 `本关。` 孤行；避风港右卡消除 `位）` 断行，神龛长描述不再压到“点击选择”，舰队/图鉴解锁卡消除“沉 / 船余烬”与“释 / 放。”等断词；暂停提示不再紧贴按钮与面板底边；每日结算覆盖层、奖励页底栏提示留白；修复通关页三个按钮左右超出面板 6px（面板加宽到 448px）；失败结算与通关页长句不再被截断成省略号。
- 修复设置页左上角“← 返回 Esc”、按钮文字及页面底部提示发虚：半像素文字坐标导致像素字体被重采样，现统一整数像素绘制；透明 Ghost 按钮在复杂海图上改为深色半透明底，底栏提示使用不透明 `ColMuted` + 1px 暗影；同时覆盖棋盘序列徽章数字、召唤提示、居中卡片标题与 Toast 等全部场景文本。
- 修复 5 处 `vector.FillPath/StrokePath` 漏设 `ColorScale` 导致纯白遮挡：`ui.go` 的菱形填充/描边与虚线箭头、`board.go` 的实线箭头与 `IntentLeapPush` 弧线现在均按传入颜色渲染（水域微光、筑高高亮与意图预览恢复正常透明度/颜色）。
- 修复 Boss HP/皇冠与顺位徽章重叠（裂礁巨钳、漩涡母体、渊潮之眼）；修复漩涡母体精灵过大遮挡周围单位。
- 修复 WSL 环境下中文窗口标题可能乱码：`isWSL()` 检测 `WSL_DISTRO_NAME` 或 `/proc/version` 中的 `microsoft`/`wsl`（忽略大小写），WSL 下标题回退为 `"Tidefall"`，其他平台保持 `"潮汐弈 Tidefall"`。
- 修复同一结算内地块跨爆炸/连锁波次被重复降级的问题：`Engine` 维护结算级 `dropped` 集合（每次 `flush` 重置），后续爆炸波次不会把已从 `High→Land` 的格子再降为 `Water`；`碎礁之角 ExtraDrop` 作为显式例外保留并正确传递 `cause`。
- 修复 `BeforePush` 设置负 `IgnoreArmor` 可白嫖护盾、`IntentLeapPush` 误用 `Path[last]` 与多步 `MovePush` 阻挡不回滚、无行动且无卷轴时仍允许手动 `EndTurn`、`WaveStrike` 伪造 `EvtScrollUsed`、`Protected` 与普通降级回调顺序不一致等规则内核边界。
- 修复潮汐术卷轴使用后未同步回 `RunState.Scrolls` 的问题：现在每次动作/撤销/读档/战斗结算都以战斗内剩余卷轴为准，消耗的卷轴不会在下一场战斗复活，神龛卷轴槽上限也能正确释放。
- 修复 0% 音量在重启后恢复默认：`LoadSave` 先以默认存档为底再反序列化，`Normalize` 只做 0..1 钳制并保留显式 0。
- `WarningCells` 现在跳过带 `TideDelay` 的格子：使用退潮令后，本回合不会沉没的格子不再显示红色涨潮预警。
- Boss 撞向“有棋子占位的高地”改为按普通棋子阻挡结算，不再误触发“撞空高地”直伤；裂礁巨钳坠海震击覆盖周围 8 格（含斜邻）。
- 藤壶炮手意图选择补全“锚卫优先、近者优先”排序（此前只按方向顺序）。
- `嗜血冲锋` 每回合最多触发一次（总行动数上限 3）；锚卫筑高不能抬升存活漩涡母体占据的中央 2×2 深水格；A10 也给漩涡母体 1 层护甲以匹配平衡表。
- 修复战斗右栏两行模式说明与首个上下文按钮重叠、每日残局/教程左栏“已用 x / y 步”溢出 148px 面板的问题。
- 修复顶部说明条/头部文本截断按字节切 UTF-8 的问题，改为按 rune 截断并追加省略号。
- 战斗棋盘震动现在真正渲染（此前 `AnimFx.ShakeX/Y` 计算后未应用）；补上地形下沉淡出、320ms 涨潮扫波可视化、独立破盾触发的 50ms 顿帧与 4px 震屏。
- `turn_end.wav` 现在会在玩家成功结束回合时播放（此前只加载未触发）。
- 教程第 2 关现在必须真正用筑高阻挡或走出瞄准格；单纯让炮手把锚卫推一格不再误判过关。
- 每日残局：游玩中 `←/→` 可切换历史日期（与左栏提示一致）；通关结算默认高亮“重试本局”；锚卫阵亡失败后也可撤销上一步；QA 截图改用真实两步解法。
- 主菜单“继续航程”显示当前海域与 `Hull x/y`（无尽轮次自动压缩显示），已通关每日残局条目增加矢量勾标并截断过长副标题；潮汐贝计数统一显示已入账余额。
- 刻印镶嵌页支持方向键 + Enter/Space 选择并镶嵌；图鉴解锁页支持方向键 + Enter 解锁舰队/进阶；舰队页支持数字键 1–4 选择/解锁；结算、奖励、服务与教程覆盖层补齐 ↑/↓ 导航。
- 通关页新增“再开一局”按钮；图鉴 toast 改为在显示时替换底部提示，避免与底栏文字重叠；海图三节点层纵坐标下移，避免“当前”标签压到节点信息条。
- 修复 `processExplosion` 在杀死浮雷后才读取真实坐标、导致记录位置兜底分支永远为假的死代码：现在先取存活棋子坐标再移除，并用包内回归测试锁定。
- 修复 `IntentLeapPush` 棋盘预览使用 `Path[last]` 与内核 `Path[0]` 契约不一致；抽出 `intentLeapLanding` 并测试。
- 修复 `MoveNoCollapse` 先查占用后判越界、`PickCell` 第二段本体判定过大导致前排抢占后排点击的问题；收紧为 `|dx|≤22, -26<dy≤14` 并补几何单测。
- 修复教程旧第 2 关“筑高/走位”与潮汐关文案沿用“红框”、教程右栏与左栏重复同一句话、每日残局右栏与快捷键提示重复、`gaze` 意图文案冗余分支等问题；界面术语统一为“潮汐术卷轴/卷轴”。
- 修复破浪强攻队在漩涡母体缺少稳定伤害来源：持有「碎礁之角」时，任意非 Boss 敌方小兵/浮雷溺死也会触发一次漩涡吞噬（每次 1 HP，浮雷直接入水不额外引爆，坍塌引爆照旧）；原中央 2×2 与汐师直击规则不变。同步更新碎礁之角/Boss 图鉴描述、`docs/RULES.md`、`docs/BALANCE.md`，新增 `TestReefHornRamDrownFeedsVortex`、`TestReefHornAnyDrownFeedsVortex` 与 `TestVortexBossSolvableByReefHornBreaker`；破浪队 A0 漩涡母体方案找到率由 0/97 升至 97/97。

### Docs

- 更新 `assets/ASSETS_INDEX.md`、`README.md` 与 `docs/HANDOFF.md` 的背景素材清单、来源说明与“全幅背景非透明抠图”表述；移除旧 `keyart` 引用，记录新验证结果与 85 个测试函数。
- `AGENTS.md` 补充 `vg.FillPath` / `vg.StrokePath`、`drawBackdrop`、`cardPanelFill`、文字整数像素对齐/底栏提示、窄栏文案宽度测试约定与优雅退出的实现约定，并更新测试资产数量。
- 覆盖 `docs/screenshots/` 全部 27 张 QA 截图（在主界面、舰队、海图、战斗/预览/结算、奖励、刻印、避风港、每日、图鉴、设置、教程、三 Boss 基础上新增通关页、潮汐神龛与失败结算）。
- 同步更新 `docs/RULES.md`、`docs/HANDOFF.md`、`README.md`、`AGENTS.md` 与 `docs/screenshots/` 验收截图。
- 移除根目录两份历史归档（原设计文档与原始素材压缩包），清理 `AGENTS.md`、`README.md`、`CHANGELOG.md`、`docs/RULES.md`、`docs/HANDOFF.md`、`assets/ASSETS_INDEX.md` 中的对应引用；运行时素材保留在 `assets/`。
- 初始化本地 Git 仓库（`main` 分支）：添加 `.gitignore`（忽略 `dist/`、临时文件与本地 replays），首次基线提交纳入源码、`assets/`（含字体）、`docs/` 与 Windows 资源 `.syso`；同步更新 `AGENTS.md`、`README.md`、`docs/HANDOFF.md` 中的仓库状态说明。
- 添加根目录 `LICENSE`（MIT）并在 `README.md` 的素材与许可章节注明：项目代码 MIT，内嵌字体为 SIL OFL 1.1。
- 补充素材来源与第三方许可证：`README.md` 与 `assets/ASSETS_INDEX.md` 注明游戏图像/音频素材（除 Fusion Pixel 字体外）均由 Google Gemini 生成；新增 `THIRD_PARTY_NOTICES.md`，收录全部 Go 模块、Go 运行时、构建期 `rsrc` 工具及 Ebitengine 捆绑库的许可证/声明原文，并在 README 文档索引与素材许可章节链接。
- 棋盘可读性与教程优化后更新 `README.md`、`AGENTS.md`、`docs/HANDOFF.md` 与 `docs/screenshots/`：教程改为 5 关，QA 截图扩为 28 张，记录 98 个 Test 函数与验证结果。
- 对比度修复后整批覆盖 `docs/screenshots/` 为 35 张（新增 `29_battle_move_preview` … `35_battle_scroll_raise_preview`），同步更新 `README.md`、`AGENTS.md`、`docs/HANDOFF.md` 的截图数量与验证记录。
- 移除外部临时修复清单文档；统一素材来源说明为“除 Fusion Pixel 字体外全部图像/音频（含 3 张全幅背景）均由 Google Gemini 生成”；精简重写 `docs/HANDOFF.md`，更新 `README.md` 测试概览与 `assets/ASSETS_INDEX.md` 的过时字体/绘制描述，并同步 `AGENTS.md` 测试基线为 99 个。
- 新增 `docs/BOSS_VERIFICATION.md` 并在 `README.md` 文档索引、`docs/HANDOFF.md` 最近验证/已知边界中登记：记录碎礁之角修复前后参考玩家 A0 100 种子主样本、A1–A10 与 A5/A6/A10 小样本、`bold`/`scroll` 敏感性结果、破浪队修复验证与剩余渊潮之眼观察点；同步 `bosslab` 复现命令。`README.md` 与 `AGENTS.md` 测试基线更新为 102 个默认 Test 函数。

### Verification

- 2027-01-01 Boss 可通关性评估与碎礁之角修复复测：`go test -tags bosslab ./internal/run -run TestBossLab -count=1 -v`（修复后 A0 四舰队各 100 种子；均衡 A0–A10 各 10 种子；四舰队 A5/A6/A10 各 10 种子；`bold` 20 种子与破浪 `scroll` 10 种子敏感性）；`go test -count=1 ./...`、`go test -race -count=1 ./internal/enemy/... ./internal/run/...`、`go vet ./...`、`go vet -tags bosslab ./internal/run` 通过；`bash scripts/build.sh` 通过；`bash scripts/qa_tour.sh /tmp/opencode/qa-bossfix` 产出 35 张 PNG（目视三 Boss 场景与图鉴）。结果：A0 均衡 98/100、破浪 90/100、控潮 97/100、守望 100/100 完整通关；破浪漩涡母体修复后 97/97（修复前 0/97），巨钳 97/100、渊潮之眼 90/97（`bold` 20 种子下破浪 19/20、眼 19/19 平均 7.6 回合；`scroll` 10/10）；未做真实输入整场 Boss 通关与人工手感验收。
- 2027-01-01 全场景可读性复核：`go test -count=1 ./...`、`go test -race -count=1 ./internal/game/...`、`go vet ./...` 通过；`bash scripts/qa_tour.sh /tmp/opencode/qa-color` 产出 35 张 PNG 并目视检查 01–35 全量截图（重点 05/13/14/16/19/20/24/28/32）；`bash scripts/build.sh` 生成 `dist/tidefall.exe`（28,757,504 字节）与 `dist/tidefall-linux-amd64`（28,004,615 字节）。
- 2027-01-01 文档整理与全量复验：`go test -count=1 ./...`、`go test -race -count=1 ./...`、`go vet ./...` 全部通过（99 个 Test 函数）；确认外部修复清单已移除且仓库内无残留引用。
- 2027-01-01 玩家操作框与预览箭头对比度修复：`go test -count=1 ./...`（99 个 Test 函数，新增 `TestPlayerPreviewColorsContrastWithDarkBacking`）、`go test -race -count=1 ./internal/game/...` 与 `go vet ./...` 全绿；`bash scripts/qa_tour.sh /tmp/opencode/qa-contrast` 产出 35 张 PNG 并目视核对 05/06 及 29–35 中候选框、悬停金框、移动/推挤/水流/卷轴箭头与落点框的暗色衬底；`bash scripts/build.sh` 生成 `dist/tidefall.exe`（28,756,480 字节）与 `dist/tidefall-linux-amd64`（28,000,519 字节）。
- 2027-01-01 棋盘可读性/操作提示/5 关教程优化：`go test -count=1 ./...`（98 个 Test 函数）与 `go test -race -count=1 ./...` 全绿；`go vet ./...` 无告警；`TestRightPanelCopyFits`、`TestBattlePanelCopyFits`、`TestPieceDescriptionsFitTooltip`、`TestModeButtonTooltipFits`、`TestTutorialHeadersFitTopStrip` 覆盖新增文案宽度；`bash scripts/qa_tour.sh` 产出 28 张截图（新增 `28_tutorial_scroll.png`），目视确认脚底投影、意图双层描边、地面高亮、蓝框潮汐与红框敌袭区分、动态右栏提示与教程第 5 关卷轴槽；`bash scripts/build.sh` 重新生成 `dist/tidefall.exe`（28,727,808 字节）与 `dist/tidefall-linux-amd64`（27,971,847 字节）。
- 2027-01-01 优化前基线：`go test -count=1 ./...`（85 个 Test 函数）与 `go test -race -count=1 ./...` 全绿；`go vet ./...` 无告警；`TestFontGlyphCoverage` 通过；`TestEmbeddedAssetsDecode` 确认 40 PNG 且旧 keyart 已移除；`TestSnapTextOrigin`、`TestRightPanelCopyFits`、`TestBattlePanelCopyFits`、`TestRewardCardCopyFits`、`TestFleetDescriptionsFitCards`、`TestServiceCopyFitsCards` 覆盖文字取整、左右栏文案与卡片描述宽度。
- `bash scripts/build.sh` 生成双平台单文件产物：`dist/tidefall.exe` 28,704,256 字节、`dist/tidefall-linux-amd64` 27,951,367 字节。
- `bash scripts/qa_tour.sh /tmp/opencode/qa-overflow` 与零 CGo 最终二进制巡检（`TIDEFALL_QA_TOUR=/tmp/opencode/qa-overflow-final2 ./dist/tidefall-linux-amd64 ...`）均 `exit=0`，各产出 27 张 PNG；目视确认战斗左栏 `点卷轴施放，不占行动` 不再越过 148px 面板、左右栏短句、教程左栏、避风港/神龛卡片、暂停/每日结算/奖励页间距、通关页按钮与失败结算长句、设置页左上角/底栏均清晰无发虚/无重叠，最终截图已同步 `docs/screenshots/` 与 README 引用截图。
- 早期验收：`go test ./...`（76 个 Test 函数）与 `go test -race ./...` 全绿；`go vet ./...` 无告警。
- 早期验收：`bash scripts/build.sh` 生成双平台单文件产物；`bash scripts/qa_tour.sh /tmp/opencode/qa-accept-final` 真实窗口巡检 `exit=0` 并目视核对 24 张截图。

## [1.0.0] - 2026-12-27

首个完整可运行版本：M1–M4 全部落地，含 Linux 与 Windows 单文件构建、自动化测试与真实 Ebitengine QA 巡检。

### Added — 规则内核（`internal/core`）

- 6×6 三层地形（`Water / Land / High`）、贴边坍塌与 10px 高地抬升投影。
- 四类玩家棋子：锚卫（重甲/筑高）、撞角（移动 + 可选推挤）、跃迁（斜走/直线跳）、汐师（水流的推远/拉近/直击）。
- 统一推挤/撞击/护盾/坍塌/溺死结算管线：同一次结算内同格最多降 1 级；护盾可挡非潮汐落水与坍塌但不挡潮汐；顺序事件流驱动表现层。
- 浮雷：阻挡、被推撞/地形变化/水流落地后引爆、十字相邻 4 格降级与连锁、漩涡吞噬特判（不爆炸并伤害 Boss）。
- 同心环潮汐与 `退潮令`、`滞潮之镜`；渊潮之眼半场循环潮汐（左→右→北→南）。
- 5 个规则 Hook（回合开始/推挤前/地形降级后/溺死后/涨潮前）+ 可选回调；每回合撤销栈；无合法动作自动跳过；每回合 2 次行动经济与各类重置/额外行动规则。
- 事件预览：候选动作通过克隆状态调用同一 `Apply` 试算，UI 直接以事件图标/箭头渲染。

### Added — 内容与 Roguelike 系统

- 11 件规则改写遗物：连锁惯性、碎礁之角、嗜血冲锋、反冲靴、双层基岩、怒涛回响、滞潮之镜、浮动浮标、沉船余烬、末日锚链、借力水跃。
- 4 件诅咒遗物（神龛献祭）：贪食珊瑚、贪潮基座、血祭王冠、锈蚀枪尖。
- 6 种刻印：重甲、疾风、斜流、破盾、轻身、回响；每枚棋子 2 槽位、兼容性/替换校验、同棋子不可重复。
- 4 种潮汐术卷轴（最多带 2，不占行动次数）：抬升之石、换位漩涡、退潮令、海震。
- 4 套舰队：均衡舰队（默认）、破浪强攻队（80 贝）、控潮学者队（140 贝）、孤岛守望队（200 贝）。
- 三幕（浅滩礁群/漩涡裂谷/渊潮祭坛）× 五层节点图（战斗→避风港/神龛→战斗→战斗→Boss），每幕 3 场战斗 + 1 次服务 + Boss，共 12 战；确定性遭遇选择（12 套常规 + 6 套精英 + 3 个 Boss 场地）。
- 精英词缀：带盾（额外护盾）、嗜水（意图推挤距离 +1）。
- 常规敌人：藤壶炮手、礁壳蟹、潮行者；Boss：裂礁巨钳、漩涡母体、渊潮之眼。
- 奖励系统：常规战 2 遗物 + 1 刻印三选一；精英/Boss 稀有遗物优先，池尽时以 `Hull +1`/20 贝补位；可跳过；刻印领取进入专门镶嵌页（可返回不消耗）。
- 服务节点：避风港（修复/随机刻印二选一）、潮汐神龛（随机卷轴/献祭 1 Hull 换诅咒遗物二选一，含不可用态与离开兜底）。
- 通关结算、主航程通关后进入无尽潮汐（每轮非 Boss 护盾、Boss 生命、推挤、贝壳倍率递增）、Ascension 1–10（逐级 50–230 贝解锁，累计修正）、失败/放弃保留已得潮汐贝。
- 每日残局：本地日期确定性种子、BFS 验证（最短解恰为 2 步、非 1 步平庸局、兜底模板）；历史日期切换；首通 25 贝且同日不重复发奖。
- 3 关互动教程（坍塌与推挤、意图打断与筑高、潮汐与重甲）；首次进选舰队页默认勾选。
- 本地存档：`save.json` + `run.json` 原子写入（`.tmp → fsync → rename`）；损坏/未来版本备份 `.corrupt-<nano>` 并回退；每次战斗动作/撤销后自动续档；胜负动画期间退出后启动自动结算；`F10` 导出复现 JSON、`-seed` 固定种子。

### Added — 表现层、资源与工具

- Ebitengine `v2.10.7` + `text/v2`；`640×360` 离屏画布、等比缩放/黑边、F11 全屏、抗锯齿关闭的最近邻合成、HiDPI 与窗口图标。
- 完整 UI 场景：主界面（实时呼吸的无人 6×6 孤岛）、选舰队、海图、战斗、战斗结算、奖励、刻印镶嵌、避风港、潮汐神龛、通关页、每日残局、教程、设置、图鉴/解锁、暂停覆盖层。
- 事件驱动动画队列：滑行 140ms + 回弹 60ms、撞击 50ms 顿帧 + 4px 衰减震屏、地形降级/水花粒子、溺死旋转下沉 200ms、涨潮 320ms、Boss 受击、浮雷爆炸粒子等。
- 音频：单一 `audio.Context(44100)`；16 个 WAV 启动期解码为 3 路轮换 `Player` 池；主题曲 OGG 与战术 BGM WAV 以 `InfiniteLoop` 流式循环且同一时刻仅播一首；静音/音量即时生效。
- Fusion Pixel 12px 比例 zh_hans `v2026.11.10`（OFL 1.1）完整内嵌，附许可证与 SHA-256；启动期一次性预滤缩放缓存替代运行时对大图做最近邻抽稀。
- 素材全部 `//go:embed`（39 PNG + 16 SFX + 2 BGM + 字体）；`assets/tidefall.ico` 经 `rsrc v0.10.2` 生成 `cmd/tidefall/rsrc_windows_amd64.syso`，附 PerMonitorV2 DPI 清单。
- 开发/验收工具：`TIDEFALL_QA_TOUR` 合成鼠标点击 + 截图巡检（24 张，`scripts/qa_tour.sh`）；`scripts/build.sh` 一键测试 + 双平台构建。

### Added — 默认设计与文档

- `docs/RULES.md`：记录设计基线未写死规则的默认裁决与完整结算契约（Boss 行为与场地、诅咒、词缀、退潮令按 2 次潮汐延迟、统一结算顺序、存档约定等）。
- `docs/BALANCE.md`：舰队、解锁定价、A1–A10、无尽缩放、贝壳公式、奖励池、遗物稀有度、遭遇概览。
- `docs/HANDOFF.md`：项目当前状态、验证记录、目录导览与新会话建议。
- `README.md`、`assets/fonts/README.md`、`AGENTS.md`；`docs/screenshots/` 24 张验收截图。

### Changed — 相对早期设计基线的默认取舍

- 每幕节点图固定为 5 层（战斗→服务→战斗→战斗→Boss），确保每局稳定 3 战 + 服务 + Boss。
- Boss 数值/场地与攻击方式按可玩性补全：裂礁巨钳在 `P` 场地 (1,2)（上方 (0,2) 深水缺口，2 枚浮雷）；漩涡母体在 `V` 场地（`(4,3)/(5,3)` 双 High 栖架）；渊潮之眼在 `X` 场地 (1,2)（上方 (0,2) 深水缺口），移除普通攻击意图、压力来自半场潮汐与半血后每 3 回合召唤。
- 按棋子种类分配 Boss 出生位（`playerSpawnsFor`）：锚卫在右侧安全位，首个汐师在关键输出位，其余按顺序补位；确保默认均衡舰队有脚本化的 3/5/6 回合通关路线，同时兼容其他舰队编制。
- `退潮令` 实现为对 `NextTideCells` 每格 +2 层，每次潮汐消耗 1 层（延后 2 次潮汐）。
- 汐师水流把目标推入水/溺死时仍使目标原格降级（护盾救下或 Boss 水域回调吞掉时除外）。
- 连锁惯性仅把推力传给非玩家挡路者，避免把己方棋子作为连锁目标推走。

### Known Limitations / 备注

- Windows `dist/tidefall.exe` 已交叉编译并确认含 `.rsrc` 资源段，但当前 Linux 环境未实际在 Windows 桌面启动验收。
- v1.0.0 未实现连击动态变调（已在 `Unreleased` 补齐）：当时音效池使用 3 路并发轮换与动态音量，不做运行时重采样。
- 悬浮说明固定在棋盘上方说明条显示，不跟随鼠标；海图五层在 `640×360` 内完整显示，无横向滚动。
- 随机 Bot 测试用于防 panic/软锁与状态一致性；人类试玩手感与各舰队在 Vortex/高 Ascension 下的精细平衡仍建议后续实测调优。

### Verification

- `go test ./...`：61 个 Test 函数全绿（core 31 + run/enemy/game/puzzle）。
- `go test -race ./internal/core/...` 与对 `internal/run`、`internal/enemy`、`internal/puzzle`、`internal/game` 的 `-race`：全绿。
- `go vet ./...`：无告警。
- `bash scripts/build.sh`：成功生成 `dist/tidefall.exe`（约 28MB）与 `dist/tidefall-linux-amd64`（约 28MB），均 `CGO_ENABLED=0`。
- `bash scripts/qa_tour.sh /tmp/opencode/qa-script`：真实 Ebitengine 窗口 + 合成点击，`exit=0`，产出 24 张 PNG；其中包括教程过关、暂停菜单、完整玩家动作 → 结束回合 → 敌方回合实测。
- 最终 `CGO_ENABLED=0` 的 `dist/tidefall-linux-amd64` 再次直接跑完整 QA 巡检：`exit=0`，24 张 PNG；`ldd` 仅依赖 `libdl/libpthread/libc`（X11/GL/Pulse 由 `purego` 运行时加载，当前环境均可用；`libasound.so.2` 是官方可选 ALSA 回退，缺失不阻塞运行）。
- 对照 Ebitengine v2.10.7 官方 Linux 安装文档核对：Go 1.25+、纯 Go 构建无需 C 编译器/开发头文件；运行环境必需 `libX11` + `libGL`/`libGLX` + 可用 X11/XWayland 显示，推荐扩展 `libXcursor/libXi/libXinerama/libXrandr/libXrender/libXext`，音频首选 PulseAudio 兼容服务（纯 Go 客户端，无需 `libpulse`），ALSA `libasound.so.2` 仅作回退。当前环境必需与推荐库全部就绪，用户已实际运行确认声音正常输出。
- 三个 Boss 脚本测试（`internal/run/boss_test.go`）：裂礁巨钳 5 回合、漩涡母体 3 回合、渊潮之眼 6 回合，默认均衡舰队通关并触发 Boss 奖励/通关流程。
- Linux 发布二进制启动冒烟通过；Windows PE 含 `.rsrc`（图标 + DPI 清单）。
