# 《潮汐弈》（Tidefall）素材索引 `ASSETS_INDEX.md`

> 供 OpenCode / 编码代理直接检索 `assets/` 目录资源使用。除 `assets/fonts/` 下的 Fusion Pixel 字体（SIL OFL 1.1）外，本目录下的其余图像与音频素材（ICO/窗口图标、图块、棋子、敌人、Boss、卷轴、节点、UI、遗物、刻印、WAV/OGG）均由 Google Gemini 生成；3 张全幅背景（`keyart/menu_bg_640x360.png`、`keyart/battle_bg_400x360.png`、`keyart/map_bg_640x360.png`）来自项目配套背景素材（原外部素材包已移除，PNG 本体保留在本目录并内嵌进二进制），为不透明整幅海面/海图底图，并非透明抠图。其余 PNG 均已抠除纯色背景为 RGBA 透明底，风格统一为深海低饱和像素风（背景参考 `#1A3647`，玩家钴蓝 `#2F80ED`，敌方珊瑚红 `#EB5757`，预警红 `#FF6B6B`）。逻辑分辨率基准为 `640×360`（默认 2× 启动窗口 `1280×720`）。

## 1. 应用图标与背景主视觉

| 路径 | 尺寸 | 用途 / 对应位置 |
| :--- | :--- | :--- |
| `tidefall.ico` | 16/32/48/64/128/256 | Windows 可执行文件图标（打包时嵌入 `tidefall.exe`） |
| `tidefall_icon.png` | 256×256 | 运行时窗口图标（`ebiten.SetWindowIcon`） |
| `keyart/menu_bg_640x360.png` | 640×360 | 主界面全屏背景（左侧暗静区承接菜单，右侧浅滩光晕托住 6×6 动态岛屿） |
| `keyart/battle_bg_400x360.png` | 400×360 | 战斗 / 每日残局 / 教程 / Boss 战中央棋盘区背景（绘制于 `x=148, y=0`） |
| `keyart/map_bg_640x360.png` | 640×360 | 航程海图、舰队、图鉴、设置、奖励、刻印、避风港/神龛、战斗结算与通关页统一海图背景（失败页叠暗红/深暗遮罩） |

## 2. 地形图块（`tiles/`）

| 路径 | 尺寸 | 对应 `core.Terrain` / 状态 | 建议渲染 |
| :--- | :--- | :--- | :--- |
| `tiles/land.png` | 160×160 | `Land` (1) 平地 | 按画家算法 `row 0 → 5` 绘制，缩放至单格宽约 `48px` |
| `tiles/high.png` | 160×160 | `High` (2) 高地 | 顶面相对 `Land` 上移 `10px` |
| `tiles/water.png` | 160×160 | `Water` (0) 深水 | 叠加微弱波纹呼吸动画 |
| `tiles/land_warning.png` | 160×160 | 涨潮预警平地（`TideWarning`） | `FullTurn % 3 == 0` 期间闪烁叠绘 |

## 3. 玩家棋子（`pieces/`）

| 路径 | 尺寸 | 对应 `core.PieceKind` | 中文名 |
| :--- | :--- | :--- | :--- |
| `pieces/anchor.png` | 128×128 | `Anchor` | 锚卫（带盾时可叠绘 `ui/armor_shield.png` 角标） |
| `pieces/ram.png` | 128×128 | `Ram` | 撞角 |
| `pieces/skip.png` | 128×128 | `Skip` | 跃迁 |
| `pieces/wave.png` | 128×128 | `Wave` | 汐师 |

## 4. 常规敌方与中立机关（`enemies/`）

| 路径 | 尺寸 | 对应单位 | 中文名 |
| :--- | :--- | :--- | :--- |
| `enemies/cannon.png` | 128×128 | `EnemyCannon` | 藤壶炮手 |
| `enemies/crab.png` | 128×128 | `EnemyCrab` | 礁壳蟹 |
| `enemies/strider.png` | 128×128 | `EnemyStrider` | 潮行者 |
| `enemies/sea_mine.png` | 128×128 | `SeaMine` | 浮雷（中立机关） |

## 5. 海域 Boss（`bosses/`）

| 路径 | 尺寸 | 所属海域 | 中文名 |
| :--- | :--- | :--- | :--- |
| `bosses/boss_pincer.png` | 128×128 | Act 1 浅滩礁群 | 裂礁巨钳 |
| `bosses/boss_vortex.png` | 128×128 | Act 2 漩涡裂谷 | 漩涡母体（占中心 2×2 深水） |
| `bosses/boss_eye.png` | 128×128 | Act 3 渊潮祭坛 | 渊潮之眼 |

## 6. 潮汐术卷轴（`scrolls/`）

| 路径 | 尺寸 | 对应卷轴 | 放置位置 |
| :--- | :--- | :--- | :--- |
| `scrolls/scroll_raise.png` | 128×128 | 抬升之石 | 战斗左栏潮汐术槽位 |
| `scrolls/scroll_swap.png` | 128×128 | 换位漩涡 | 战斗左栏潮汐术槽位 |
| `scrolls/scroll_ebb.png` | 128×128 | 退潮令 | 战斗左栏潮汐术槽位 |
| `scrolls/scroll_quake.png` | 128×128 | 海震 | 战斗左栏潮汐术槽位 |

## 7. 海域节点图（`nodes/`）

| 路径 | 尺寸 | 对应节点类型 | 备注 |
| :--- | :--- | :--- | :--- |
| `nodes/node_battle.png` | 128×128 | 常规海战 | 分叉节点图可达高亮 |
| `nodes/node_elite.png` | 128×128 | 精英暗礁 | 必掉稀有遗物 |
| `nodes/node_harbor.png` | 128×128 | 避风港 | 修复 `Hull +2` / 镶嵌刻印 |
| `nodes/node_shrine.png` | 128×128 | 潮汐神龛 | 卷轴 / `Hull > 1` 献祭换诅咒遗物 |
| *(Boss 节点)* | — | 海域 Boss | 直接复用对应 `bosses/boss_*.png` |

## 8. UI 状态与意图预览（`ui/`）

| 路径 | 尺寸 | 用途 / 对应事件 |
| :--- | :--- | :--- |
| `ui/tide_shell.png` | 128×128 | `潮汐贝` 货币图标（右上角常驻与结算） |
| `ui/hull.png` | 128×128 | `Hull` 船壳格（左栏显示 `5/5`，损失时降饱和/半透明） |
| `ui/armor_shield.png` | 128×128 | 护盾角标（`Armor > 0`） |
| `ui/armor_broken.png` | 128×128 | 破盾预览与动画（`EvtArmorBroken`） |
| `ui/drown_skull.png` | 128×128 | 溺死红骷髅预览（`EvtDrowned`） |
| `ui/sound_on.png` | 128×128 | 声音开启图标（右上角） |
| `ui/sound_off.png` | 128×128 | 静音图标（右上角） |
| `ui/boss_crown.png` | 128×128 | 海域 Boss 节点 / Boss 血条皇冠角标 |

## 9. 遗物与刻印流派徽章（`relics/` & `sigils/`）

| 路径 | 尺寸 | 适用分类 |
| :--- | :--- | :--- |
| `relics/relic_impact.png` | 128×128 | 撞击推挤流遗物通用徽章 |
| `relics/relic_control.png` | 128×128 | 控场地形流遗物通用徽章 |
| `relics/relic_sacrifice.png` | 128×128 | 孤岛献祭流遗物通用徽章 |
| `relics/relic_curse.png` | 128×128 | 潮汐神龛诅咒遗物徽章 |
| `sigils/sigil_slot.png` | 128×128 | 棋子刻印通用徽章 |

## 10. 音效与背景音乐（`audio/`，WAV + OGG）

| 路径 | 用途 / 触发事件 |
| :--- | :--- |
| `audio/sfx/tile_place.wav` | 棋子落子 / 移动完成（`EvtMoved`） |
| `audio/sfx/bump.wav` | 撞击 / 推挤阻挡（`EvtBumped`） |
| `audio/sfx/armor_break.wav` | 护盾碎裂（`EvtArmorBroken`） |
| `audio/sfx/splash.wav` | 落水 / 溺死（`EvtDrowned`、`Land → Water`） |
| `audio/sfx/tide_rise.wav` | 潮汐推进 / 海啸扫波（`EvtTideRising`） |
| `audio/sfx/mine_explode.wav` | 浮雷引爆 |
| `audio/sfx/ui_click.wav` | 界面按钮 / 选子点击 |
| `audio/sfx/spell_cast.wav` | 释放潮汐术卷轴 / 锚卫筑高（`EvtTerrainRaise`） |
| `audio/sfx/victory.wav` | 单场 / 通关胜利 |
| `audio/sfx/defeat.wav` | 战斗失败 / 航程结束 |
| `audio/sfx/terrain_raise.wav` | 锚卫筑高 / 地块抬升（`EvtTerrainRaise`） |
| `audio/sfx/terrain_drop.wav` | 地块降级 `High → Land`（`EvtTerrainDrop`） |
| `audio/sfx/turn_end.wav` | 结束回合 / 换手提示 |
| `audio/sfx/undo.wav` | 悔棋撤销（`Z` / 右键） |
| `audio/sfx/relic_pick.wav` | 领取遗物 / 刻印 / 避风港强化 |
| `audio/sfx/boss_roar.wav` | 海域 Boss 登场 / 半血换阶段 |
| `audio/bgm/tidefall_bgm_loop.wav` | 轻量无缝循环环境战术 BGM（~23s，D Dorian，WAV 单声道） |
| `audio/bgm/tidefall_theme_main.ogg` | 主界面 / 战斗氛围主题曲（~2m58s，44.1kHz 立体声 OGG Vorbis，Ebitengine 原生纯 Go 解码） |

## 11. 需由代码绘制或外部补齐的资源

- **程序化绘制（无需 PNG）**：实线白移动箭头、虚线黄推挤箭头、虚线红敌方意图箭头与顺序角标（`1/2/3`）、地形升降 `▼/▲` 角标、橙色撞击星芒、白色水花/碎屑粒子；连击变调基于 `audio/sfx/*.wav` 动态调整播放速率。
- **外部字体（需自行放入 `assets/fonts/`）**：直接使用**完整**开源轻量像素中文字体（推荐 **Fusion Pixel 缝合像素字体** `.ttf`），无需手工裁剪子集，直接通过 `//go:embed` 打包，避免后续改文案漏字。
