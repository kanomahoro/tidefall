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
	title string
	hint  string
	build func() (core.BattleState, core.Rules, int)
}

var tutorialDefs = []tutorialDef{
	{
		title: "坍塌与推挤",
		hint:  "离开平地会沉没，撞敌入海即击沉。选【撞角】走到敌人身旁，把它推入深水。",
		build: buildTutorial1,
	},
	{
		title: "意图打断与筑高",
		hint:  "敌方红箭头瞄准了锚卫：用锚卫【筑高】挡住退路，或走出瞄准格，再按 Space 结束回合让意图落空。",
		build: buildTutorial2,
	},
	{
		title: "潮汐与重甲",
		hint:  "外环已亮起红框：重甲不防潮汐！在结束回合前让锚卫离开红框，再按 Space 迎接涨潮。",
		build: buildTutorial3,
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
	s.Hull, s.HullMax = 5, 5
	s.ActionsLimit = 2
	s.NextTideRound = 3
	s.AddPiece(core.Piece{Kind: core.PieceAnchor, Team: core.TeamPlayer, Pos: core.Pos{R: 1, C: 2}, Armor: 1, MaxArmor: 1})
	s.AddPiece(core.Piece{Kind: core.PieceCannon, Team: core.TeamEnemy, Pos: core.Pos{R: 1, C: 4}, HP: 1, MaxHP: 1})
	rules := core.Rules{}
	enemy.Install(&rules, enemy.Config{Encounter: "tutorial_intent", PushBonus: 0, SummonArmor: 0})
	prepared, _ := core.PrepareBattle(s, rules)
	return prepared, rules, 0
}

func buildTutorial3() (core.BattleState, core.Rules, int) {
	board := baseIslandBoard()
	s := core.NewBattleState()
	s.Board = board
	s.Hull, s.HullMax = 5, 5
	s.Round = 3
	s.NextTideRound = 3
	s.ActionsLimit = 2
	s.TideLevel = 0
	s.AddPiece(core.Piece{Kind: core.PieceAnchor, Team: core.TeamPlayer, Pos: core.Pos{R: 0, C: 2}, Armor: 1, MaxArmor: 1})
	s.AddPiece(core.Piece{Kind: core.PieceCannon, Team: core.TeamEnemy, Pos: core.Pos{R: 4, C: 4}, HP: 1, MaxHP: 1})
	return s, core.Rules{}, 0
}

type tutorialScene struct {
	g      *Game
	level  int // 1..3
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
	level = max(1, min(3, level))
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
	host.allowScroll = false
	host.targetID = targetID
	s.host = host
	host.headerFn = func(h *sandboxHost) string {
		return fmt.Sprintf("1 分钟上手 · 第 %d/3 关 · %s\n%s", level, def.title, def.hint)
	}
	host.leftHeader = fmt.Sprintf("第 %d/3 关\n%s", level, def.title)
	host.onOutcome = func(o core.Outcome) {
		if s.state != "playing" {
			return
		}
		if o == core.Victory {
			s.levelSolved()
			return
		}
		if level == 3 {
			s.levelFailed("锚卫被潮汐吞没了！重甲不防潮汐，涨潮前要离开红框。")
		} else {
			s.levelFailed("锚卫阵亡了，再试一次吧。")
		}
	}
	host.onAnimDone = func() {
		if s.state != "playing" {
			return
		}
		st := s.host.State()
		switch level {
		case 2:
			if s.host.lastAction.Type == core.ActionEndTurn && st.Round >= 2 && st.Outcome == core.Ongoing {
				// Simply letting the cannon shove the Anchor sideways is not a
				// pass: the intent must be blocked (High behind Anchor) or dodged.
				hit := false
				if anchor := st.Anchor(); anchor != nil {
					for _, ev := range s.host.lastEvents {
						if ev.Type == core.EvtMoved && ev.PieceID == anchor.ID {
							hit = true
							break
						}
					}
				}
				if hit {
					s.levelFailed("敌方意图命中了锚卫！用【筑高】堵住退路，或走出瞄准格，再结束回合。")
				} else {
					s.levelSolved()
				}
			}
		case 3:
			if s.host.lastAction.Type == core.ActionEndTurn && st.Round >= 4 && st.TideLevel >= 1 && st.Outcome == core.Ongoing && st.Anchor() != nil {
				s.levelSolved()
			}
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
	if s.level == 3 {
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
		if s.level >= 3 {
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
			if s.level >= 3 {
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
		if s.level >= 3 {
			title = "教程完成！"
		}
	} else {
		title = "再试一次"
		titleCol = ColWarn
	}
	a.DrawText(dst, title, 348, 156, 24, titleCol, 1)
	sub := fmt.Sprintf("第 %d/3 关 · %s", s.level, s.title)
	a.DrawText(dst, clipToWidth(a, sub, 328), 348, 192, 12, ColMuted, 1)
	if solved {
		msg := "做得好！继续下一关，或重试本关。"
		if s.level >= 3 {
			msg = "三关完成：坍塌、意图与潮汐规则都已掌握，可以启航了。"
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
