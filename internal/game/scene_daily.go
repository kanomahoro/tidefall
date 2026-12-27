package game

import (
	"fmt"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"tidefall/internal/core"
	"tidefall/internal/game/vg"
	"tidefall/internal/puzzle"
)

// dailyScene owns one daily endgame date, including historical date navigation
// and its solved/failed overlay states.
type dailyScene struct {
	g      *Game
	date   string
	today  string
	pz     *puzzle.Puzzle
	host   *sandboxHost
	ctrl   *battleController
	result string // "", "solved", "failed"
	reason string
	reward int
	time   float64
	hover  int
	sel    int
}

func newDailyScene(g *Game, date string) *dailyScene {
	s := &dailyScene{g: g, hover: -1}
	s.today = puzzle.Today(time.Now())
	if g.dateFlag != "" {
		if _, err := puzzle.ParseDate(g.dateFlag); err == nil {
			s.today = g.dateFlag
		}
	}
	if _, err := puzzle.ParseDate(date); err != nil || date > s.today {
		date = s.today
	}
	s.date = date
	s.loadPuzzle()
	return s
}

func (s *dailyScene) Enter(g *Game) { g.audio.PlayBGM(bgmLoop) }

func (s *dailyScene) loadPuzzle() {
	g := s.g
	pz, err := puzzle.Generate(s.date)
	if err != nil {
		pz, _ = puzzle.Generate(s.today)
		s.date = s.today
	}
	s.pz = pz
	s.result = ""
	s.reason = ""
	s.reward = 0
	s.sel = 0
	s.hover = -1
	host := newSandboxHost(pz.State)
	host.panelMode = "puzzle"
	host.allowEnd = false
	host.allowScroll = false
	host.targetID = pz.TargetID
	host.rules = core.Rules{}
	s.host = host
	host.headerFn = func(h *sandboxHost) string {
		targetName := "目标"
		if p := h.state.PieceByID(pz.TargetID); p != nil {
			targetName = pieceDisplayName(*p)
		}
		return fmt.Sprintf("每日残局 %s · 步数 %d/%d · ★目标：%s\n%s", s.date, h.state.ActionsUsed, h.state.ActionsLimit, targetName, pz.Hint)
	}
	host.onOutcome = func(o core.Outcome) {
		if o == core.Victory {
			s.solve()
		} else {
			s.fail("锚卫阵亡，未能完成残局")
		}
	}
	host.onLimit = func() {
		s.fail("2 步已用尽，标星目标仍未落水")
	}
	ctrl := newBattleController(g, host, false)
	nav := &DailyNav{
		Date: s.date, Today: s.today, Cleared: g.save.HasDailyCleared(s.date),
		OnPrev:  func() { s.switchDate(-1) },
		OnNext:  func() { s.switchDate(1) },
		OnRetry: func() { s.retry() },
		OnBack:  func() { g.toMainMenu() },
	}
	ctrl.dailyNav = nav
	ctrl.onEscapeIdle = func() { g.toMainMenu() }
	s.ctrl = ctrl
}

func (s *dailyScene) switchDate(delta int) {
	if delta > 0 && s.date >= s.today {
		return
	}
	next, err := puzzle.ShiftDate(s.date, delta)
	if err != nil {
		return
	}
	if next > s.today {
		next = s.today
	}
	s.g.audio.PlaySfx("ui_click")
	s.g.SetScene(newDailyScene(s.g, next))
}

func (s *dailyScene) retry() {
	s.g.audio.PlaySfx("ui_click")
	s.g.SetScene(newDailyScene(s.g, s.date))
}

func (s *dailyScene) solve() {
	if s.result != "" {
		return
	}
	s.result = "solved"
	first := s.g.save.MarkDailyCleared(s.date)
	if first {
		s.reward = puzzle.FirstClearShells
		s.g.save.Shells += s.reward
	}
	s.g.persistSave()
	if s.ctrl.dailyNav != nil {
		s.ctrl.dailyNav.Cleared = true
	}
	s.g.audio.PlaySfx("victory")
	if first {
		s.g.audio.PlaySfx("relic_pick")
	}
	// Highlight the primary "重试本局" button (index 1 in overlayButtons order).
	s.sel = 1
}

func (s *dailyScene) fail(reason string) {
	if s.result != "" {
		return
	}
	s.result = "failed"
	s.reason = reason
	s.sel = 0
	s.g.audio.PlaySfx("defeat")
}

func (s *dailyScene) overlayButtons() []uiButton {
	var out []uiButton
	add := func(id, label string, r Rect, style ButtonStyle, enabled bool) {
		out = append(out, uiButton{id: id, label: label, rect: r, style: style, enabled: enabled})
	}
	if s.result == "solved" {
		add("prev", "上一题", Rect{X: 146, Y: 262, W: 164, H: 28}, StyleSecondary, true)
		add("retry", "重试本局", Rect{X: 330, Y: 262, W: 164, H: 28}, StylePrimary, true)
		add("next", "下一题", Rect{X: 146, Y: 298, W: 164, H: 28}, StyleSecondary, s.date < s.today)
		add("back", "返回主界面", Rect{X: 330, Y: 298, W: 164, H: 28}, StyleGhost, true)
	} else {
		add("undo", "撤销上一步", Rect{X: 146, Y: 262, W: 164, H: 28}, StylePrimary, s.host != nil && s.host.CanUndo())
		add("retry", "重试本局", Rect{X: 330, Y: 262, W: 164, H: 28}, StyleSecondary, true)
		add("prev", "上一题", Rect{X: 146, Y: 298, W: 164, H: 28}, StyleSecondary, true)
		add("back", "返回主界面", Rect{X: 330, Y: 298, W: 164, H: 28}, StyleGhost, true)
	}
	return out
}

func (s *dailyScene) overlayActivate(id string) {
	g := s.g
	if id == "undo" && s.host != nil {
		if s.ctrl.doUndo() {
			s.result = ""
			s.reason = ""
			s.sel = 0
		}
		return
	}
	g.audio.PlaySfx("ui_click")
	switch id {
	case "prev":
		s.switchDate(-1)
	case "next":
		s.switchDate(1)
	case "retry":
		s.retry()
	case "back":
		g.toMainMenu()
	}
}

func (s *dailyScene) Update(g *Game, dt float64) {
	s.time += dt
	if s.result == "" {
		// While playing, ←/→ switch historical dates as advertised in the panel.
		if s.ctrl.anim == nil {
			if inpututil.IsKeyJustPressed(ebiten.KeyArrowLeft) {
				s.switchDate(-1)
				return
			}
			if inpututil.IsKeyJustPressed(ebiten.KeyArrowRight) {
				s.switchDate(1)
				return
			}
		}
		s.ctrl.Update(dt)
		return
	}
	bs := s.overlayButtons()
	s.hover = -1
	for i, b := range bs {
		if b.enabled && b.rect.Contains(g.mx, g.my) {
			s.hover = i
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		g.audio.PlaySfx("ui_click")
		g.toMainMenu()
		return
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyZ) && s.result == "failed" {
		s.overlayActivate("undo")
		return
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyArrowLeft) || inpututil.IsKeyJustPressed(ebiten.KeyArrowUp) {
		s.sel = (s.sel + len(bs) - 1) % len(bs)
		g.audio.PlaySfx("ui_click")
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyArrowRight) || inpututil.IsKeyJustPressed(ebiten.KeyArrowDown) {
		s.sel = (s.sel + 1) % len(bs)
		g.audio.PlaySfx("ui_click")
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeySpace) {
		if s.sel >= 0 && s.sel < len(bs) && bs[s.sel].enabled {
			s.overlayActivate(bs[s.sel].id)
			return
		}
	}
	if g.mouseLeftJust && s.hover >= 0 {
		s.overlayActivate(bs[s.hover].id)
	}
}

func (s *dailyScene) Draw(g *Game, dst *ebiten.Image) {
	s.ctrl.Draw(dst)
	if s.result == "" {
		return
	}
	a := g.assets
	vg.FillRect(dst, 0, 0, LogicalW, LogicalH, alpha(ColBlack, 0.72), false)
	panel := Rect{X: 116, Y: 58, W: 408, H: 292}
	drawPanel(dst, panel, ColPanel, alpha(ColGold, 0.7))
	solved := s.result == "solved"
	title := "残局完成！"
	titleCol := ColGold
	if !solved {
		title = "未能通关"
		titleCol = ColWarn
	}
	a.DrawText(dst, title, 320, 72, 24, titleCol, 1)
	st := s.host.State()
	targetName := "目标"
	if p := st.PieceByID(s.pz.TargetID); p != nil {
		targetName = pieceDisplayName(*p)
	}
	if solved {
		a.DrawText(dst, fmt.Sprintf("每日残局 %s · 用 %d/%d 步击沉 ★%s", s.date, st.ActionsUsed, st.ActionsLimit, targetName), 320, 110, 12, ColCream, 1)
		if s.reward > 0 {
			drawPanelSoft(dst, Rect{X: 188, Y: 136, W: 264, H: 34}, alpha(ColDeepDark, 0.8), alpha(ColGold, 0.65))
			a.DrawAsset(dst, "ui/tide_shell.png", 210, 153, 24)
			a.DrawText(dst, fmt.Sprintf("首次通关奖励：潮汐贝 +%d", s.reward), 228, 147, 12, ColGold, 0)
		} else {
			a.DrawText(dst, "此日期此前已通关，可重复练习但不再发放首通奖励。", 320, 146, 12, ColMuted, 1)
		}
		a.DrawParagraph(dst, "可切换历史日期无限刷题，或重试本局寻找更短的解法。", 148, 190, 344, 12, 16, alpha(ColCream, 0.9))
	} else {
		a.DrawText(dst, clipToWidth(a, s.reason, 360), 320, 110, 12, ColCream, 1)
		a.DrawParagraph(dst, "残局要求在一回合内、最多 2 步击沉标星目标。可以撤销上一步重新推演，或重试本局。", 148, 144, 344, 12, 17, ColCream)
		a.DrawParagraph(dst, "提示：先看标星目标周围哪一格是深水，再寻找两步推挤路线。", 148, 204, 344, 12, 17, ColMuted)
	}
	bs := s.overlayButtons()
	for i, b := range bs {
		drawButton(a, dst, b.rect, b.label, b.style, s.hover == i, s.sel == i && b.enabled, b.enabled)
	}
	a.DrawText(dst, "←→ 选择 · Enter 确认 · Esc 返回主界面", 320, 331, 12, alpha(ColMuted, 0.75), 1)
}

// DebugPayload exposes puzzle date/seed for the F10 replay export.
func (s *dailyScene) DebugPayload() (string, int64) {
	if s.pz == nil {
		return s.date, 0
	}
	return s.date, s.pz.Seed
}
