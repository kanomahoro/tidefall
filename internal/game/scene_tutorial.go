package game

import (
	"fmt"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"tidefall/internal/core"
	"tidefall/internal/enemy"
	"tidefall/internal/game/vg"
)

type tutorialDef struct {
	title     string
	hint      string
	failMsg   string
	build     func() (core.BattleState, core.Rules, int)
	afterTurn func(st *core.BattleState, evs []core.Event) (solved bool, fail string)
}

var tutorialDefs = []tutorialDef{
	{
		title:   "坍塌与推挤",
		hint:    "离开平地会沉没，撞敌入海即击沉。选【撞角】走到敌人身旁，把它推入深水。",
		failMsg: "锚卫阵亡了，再试一次吧。",
		build:   buildTutorial1,
	},
	{
		title:   "碰撞降级与高地",
		hint:    "没深水时，把敌人撞向空高地：撞击会让它脚下坍塌。用【撞角】从旁边推炮手。",
		failMsg: "锚卫阵亡了，再试一次吧。",
		build:   buildTutorial2,
	},
	{
		title:   "意图打断与拉偏",
		hint:    "炮手瞄准了锚卫：用【筑高】堵住退路，或用【汐师】水流拉偏炮手，再按 Space 结束回合。",
		failMsg: "锚卫阵亡了，再试一次吧。",
		build:   buildTutorial3,
		afterTurn: func(st *core.BattleState, evs []core.Event) (bool, string) {
			anchor := st.Anchor()
			if anchor == nil {
				return false, "锚卫阵亡了，再试一次吧。"
			}
			for _, ev := range evs {
				if ev.Type == core.EvtMoved && ev.PieceID == anchor.ID {
					return false, "敌方意图命中了锚卫！用【筑高】堵住退路，或用【汐师】拉偏炮手。"
				}
			}
			if st.Round >= 2 {
				return true, ""
			}
			return false, ""
		},
	},
	{
		title:   "跃迁与浮雷连锁",
		hint:    "用【跃迁】跨水到 (1,2)，再用【汐师】拉近浮雷，让爆炸吞没炮手。",
		failMsg: "锚卫阵亡了，再试一次吧。",
		build:   buildTutorial4,
	},
	{
		title:   "潮汐、重甲与卷轴",
		hint:    "外环已亮起蓝框：重甲不防潮汐！可先用【潮汐术卷轴】抬升，再让锚卫离开蓝框并按 Space。",
		failMsg: "锚卫被潮汐吞没了！重甲不防潮汐，涨潮前要离开蓝框。",
		build:   buildTutorial5,
	},
}

func buildTutorial1() (core.BattleState, core.Rules, int) {
	board := baseIslandBoard()
	board[1][4] = core.Water
	s := core.NewBattleState()
	s.Board = board
	s.Round = 1
	s.Hull, s.HullMax = 5, 5
	s.ActionsLimit = 2
	s.NextTideRound = 3
	s.AddPiece(core.Piece{Kind: core.PieceAnchor, Team: core.TeamPlayer, Pos: core.Pos{R: 4, C: 4}, Armor: 1, MaxArmor: 1})
	s.AddPiece(core.Piece{Kind: core.PieceRam, Team: core.TeamPlayer, Pos: core.Pos{R: 1, C: 1}})
	target := s.AddPiece(core.Piece{Kind: core.PieceCannon, Team: core.TeamEnemy, Pos: core.Pos{R: 1, C: 3}, HP: 1, MaxHP: 1})
	return s, core.Rules{}, target
}

func buildTutorial2() (core.BattleState, core.Rules, int) {
	board := baseIslandBoard()
	s := core.NewBattleState()
	s.Board = board
	s.Round = 1
	s.Hull, s.HullMax = 5, 5
	s.ActionsLimit = 2
	s.NextTideRound = 3
	s.AddPiece(core.Piece{Kind: core.PieceAnchor, Team: core.TeamPlayer, Pos: core.Pos{R: 4, C: 4}, Armor: 1, MaxArmor: 1})
	s.AddPiece(core.Piece{Kind: core.PieceRam, Team: core.TeamPlayer, Pos: core.Pos{R: 1, C: 0}})
	target := s.AddPiece(core.Piece{Kind: core.PieceCannon, Team: core.TeamEnemy, Pos: core.Pos{R: 2, C: 1}, HP: 1, MaxHP: 1})
	return s, core.Rules{}, target
}

func buildTutorial3() (core.BattleState, core.Rules, int) {
	board := baseIslandBoard()
	s := core.NewBattleState()
	s.Board = board
	s.Hull, s.HullMax = 5, 5
	s.ActionsLimit = 2
	s.NextTideRound = 3
	s.AddPiece(core.Piece{Kind: core.PieceAnchor, Team: core.TeamPlayer, Pos: core.Pos{R: 1, C: 2}, Armor: 1, MaxArmor: 1})
	s.AddPiece(core.Piece{Kind: core.PieceWave, Team: core.TeamPlayer, Pos: core.Pos{R: 3, C: 4}})
	s.AddPiece(core.Piece{Kind: core.PieceCannon, Team: core.TeamEnemy, Pos: core.Pos{R: 1, C: 4}, HP: 1, MaxHP: 1})
	rules := core.Rules{}
	enemy.Install(&rules, enemy.Config{Encounter: "tutorial_intent", PushBonus: 0, SummonArmor: 0})
	prepared, _ := core.PrepareBattle(s, rules)
	return prepared, rules, 0
}

func buildTutorial4() (core.BattleState, core.Rules, int) {
	board := baseIslandBoard()
	board[1][1] = core.Water
	s := core.NewBattleState()
	s.Board = board
	s.Round = 1
	s.Hull, s.HullMax = 5, 5
	s.ActionsLimit = 2
	s.NextTideRound = 3
	s.AddPiece(core.Piece{Kind: core.PieceAnchor, Team: core.TeamPlayer, Pos: core.Pos{R: 5, C: 1}, Armor: 1, MaxArmor: 1})
	s.AddPiece(core.Piece{Kind: core.PieceSkip, Team: core.TeamPlayer, Pos: core.Pos{R: 1, C: 0}})
	s.AddPiece(core.Piece{Kind: core.PieceWave, Team: core.TeamPlayer, Pos: core.Pos{R: 4, C: 4}})
	s.AddPiece(core.Piece{Kind: core.PieceSeaMine, Team: core.TeamNeutral, Pos: core.Pos{R: 1, C: 4}})
	target := s.AddPiece(core.Piece{Kind: core.PieceCannon, Team: core.TeamEnemy, Pos: core.Pos{R: 2, C: 5}, HP: 1, MaxHP: 1})
	return s, core.Rules{}, target
}

func buildTutorial5() (core.BattleState, core.Rules, int) {
	board := baseIslandBoard()
	s := core.NewBattleState()
	s.Board = board
	s.Round = 3
	s.NextTideRound = 3
	s.Hull, s.HullMax = 5, 5
	s.ActionsLimit = 2
	s.TideLevel = 0
	s.AddPiece(core.Piece{Kind: core.PieceAnchor, Team: core.TeamPlayer, Pos: core.Pos{R: 0, C: 2}, Armor: 1, MaxArmor: 1})
	s.AddPiece(core.Piece{Kind: core.PieceCannon, Team: core.TeamEnemy, Pos: core.Pos{R: 0, C: 3}, Armor: 1, MaxArmor: 1, HP: 1, MaxHP: 1})
	s.Scrolls = []core.ScrollID{core.ScrollRaise}
	return s, core.Rules{}, 0
}

type tutorialScene struct {
	g      *Game
	level  int // 1..len(tutorialDefs)
	title  string
	host   *sandboxHost
	ctrl   *battleController
	state  string // "playing", "solved", "failed"
	reason string
	onDone func()
	time   float64
	hover  int
	sel    int
	parent *tutorialScene // unused placeholder to keep struct simple
}

func newTutorialScene(g *Game, onDone func()) *tutorialScene {
	if onDone == nil {
		onDone = func() { g.toMainMenu() }
	}
	s := &tutorialScene{g: g, level: 1, onDone: onDone, hover: -1}
	s.loadLevel(1)
	return s
}

func (s *tutorialScene) Enter(g *Game) { g.audio.PlayBGM(bgmLoop) }

func (s *tutorialScene) loadLevel(level int) {
	level = max(1, min(len(tutorialDefs), level))
	s.level = level
	def := tutorialDefs[level-1]
	s.title = def.title
	s.state = "playing"
	s.reason = ""
	s.hover = -1
	s.sel = 0
	state, rules, targetID := def.build()
	host := newSandboxHost(state)
	host.rules = rules
	host.panelMode = "tutorial"
	host.allowEnd = true
	host.allowScroll = len(state.Scrolls) > 0
	host.targetID = targetID
	s.host = host
	total := len(tutorialDefs)
	host.headerFn = func(h *sandboxHost) string {
		return fmt.Sprintf("1 分钟上手 · 第 %d/%d 关 · %s\n%s", level, total, def.title, def.hint)
	}
	host.leftHeader = fmt.Sprintf("第 %d/%d 关\n%s", level, total, def.title)
	host.onOutcome = func(o core.Outcome) {
		if s.state != "playing" {
			return
		}
		if o == core.Victory {
			s.levelSolved()
			return
		}
		if def.failMsg != "" {
			s.levelFailed(def.failMsg)
		} else {
			s.levelFailed("锚卫阵亡了，再试一次吧。")
		}
	}
	host.onAnimDone = func() {
		if s.state != "playing" {
			return
		}
		if def.afterTurn == nil || s.host.lastAction.Type != core.ActionEndTurn {
			return
		}
		st := s.host.State()
		if st.Outcome != core.Ongoing {
			return
		}
		solved, fail := def.afterTurn(st, s.host.lastEvents)
		if fail != "" {
			s.levelFailed(fail)
			return
		}
		if solved {
			s.levelSolved()
		}
	}
	ctrl := newBattleController(s.g, host, false)
	ctrl.onEscapeIdle = func() { s.exitTutorial() }
	s.ctrl = ctrl
}

func (s *tutorialScene) levelSolved() {
	if s.state != "playing" {
		return
	}
	s.state = "solved"
	s.sel = 0
	s.g.audio.PlaySfx("relic_pick")
	if s.level >= len(tutorialDefs) {
		s.g.audio.PlaySfx("victory")
	}
}

func (s *tutorialScene) levelFailed(reason string) {
	if s.state != "playing" {
		return
	}
	s.state = "failed"
	s.reason = reason
	s.sel = 0
	s.g.audio.PlaySfx("defeat")
}

func (s *tutorialScene) overlayButtons() []uiButton {
	if s.state == "solved" {
		primary := "下一关"
		if s.level >= len(tutorialDefs) {
			primary = "完成教程"
		}
		return []uiButton{
			{id: "primary", label: primary, rect: Rect{X: 196, Y: 250, W: 116, H: 30}, enabled: true, style: StylePrimary},
			{id: "retry", label: "重试本关", rect: Rect{X: 328, Y: 250, W: 116, H: 30}, enabled: true, style: StyleSecondary},
		}
	}
	return []uiButton{
		{id: "primary", label: "重试本关", rect: Rect{X: 196, Y: 250, W: 116, H: 30}, enabled: true, style: StylePrimary},
		{id: "exit", label: "退出教程", rect: Rect{X: 328, Y: 250, W: 116, H: 30}, enabled: true, style: StyleSecondary},
	}
}

func (s *tutorialScene) finishTutorial() {
	s.g.save.TutorialDone = true
	s.g.persistSave()
	if s.g.run != nil {
		s.g.persistRun()
	}
	s.onDone()
}

func (s *tutorialScene) exitTutorial() {
	s.g.audio.PlaySfx("ui_click")
	s.onDone()
}

func (s *tutorialScene) activate(id string) {
	g := s.g
	g.audio.PlaySfx("ui_click")
	if s.state == "solved" {
		if id == "primary" {
			if s.level >= len(tutorialDefs) {
				s.finishTutorial()
			} else {
				s.loadLevel(s.level + 1)
			}
		} else {
			s.loadLevel(s.level)
		}
		return
	}
	if s.state == "failed" {
		if id == "primary" {
			s.loadLevel(s.level)
		} else {
			s.exitTutorial()
		}
	}
}

func (s *tutorialScene) Update(g *Game, dt float64) {
	s.time += dt
	if s.state == "playing" {
		s.ctrl.Update(dt)
		return
	}
	bs := s.overlayButtons()
	s.hover = -1
	for i, b := range bs {
		if b.rect.Contains(g.mx, g.my) {
			s.hover = i
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		s.exitTutorial()
		return
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyArrowLeft) || inpututil.IsKeyJustPressed(ebiten.KeyArrowRight) ||
		inpututil.IsKeyJustPressed(ebiten.KeyArrowUp) || inpututil.IsKeyJustPressed(ebiten.KeyArrowDown) {
		s.sel = (s.sel + 1) % len(bs)
		g.audio.PlaySfx("ui_click")
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeySpace) {
		s.activate(bs[s.sel].id)
		return
	}
	if g.mouseLeftJust && s.hover >= 0 {
		s.activate(bs[s.hover].id)
	}
}

func (s *tutorialScene) Draw(g *Game, dst *ebiten.Image) {
	s.ctrl.Draw(dst)
	if s.state == "playing" {
		return
	}
	a := g.assets
	vg.FillRect(dst, 148, 60, 400, 300, alpha(ColBlack, 0.62), false)
	panel := Rect{X: 168, Y: 142, W: 360, H: 164}
	drawPanel(dst, panel, ColPanel, alpha(ColGold, 0.7))
	solved := s.state == "solved"
	title := "过关！"
	titleCol := ColGold
	if solved {
		if s.level >= len(tutorialDefs) {
			title = "教程完成！"
		}
	} else {
		title = "再试一次"
		titleCol = ColWarn
	}
	a.DrawText(dst, title, 348, 156, 24, titleCol, 1)
	sub := fmt.Sprintf("第 %d/%d 关 · %s", s.level, len(tutorialDefs), s.title)
	a.DrawText(dst, clipToWidth(a, sub, 328), 348, 192, 12, ColMuted, 1)
	if solved {
		msg := "做得好！继续下一关，或重试本关。"
		if s.level >= len(tutorialDefs) {
			msg = "全部完成：坍塌、意图、跃迁与潮汐规则都已掌握，可以启航了。"
		}
		a.DrawParagraph(dst, msg, 186, 212, 324, 12, 15, ColCream)
	} else {
		a.DrawParagraph(dst, s.reason, 186, 212, 324, 12, 15, ColCream)
	}
	bs := s.overlayButtons()
	for i, b := range bs {
		drawButton(a, dst, b.rect, b.label, b.style, s.hover == i, s.sel == i, b.enabled)
	}
}
