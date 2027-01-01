package game

import (
	"fmt"
	"math"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"tidefall/internal/core"
	"tidefall/internal/enemy"
	"tidefall/internal/game/vg"
	"tidefall/internal/relic"
)

// BattleHost decouples the shared battle UI controller from its owner: a
// roguelike run battle, a daily puzzle, or a tutorial sandbox.
type BattleHost interface {
	State() *core.BattleState
	Rules() core.Rules
	Apply(a core.Action) ([]core.Event, error)
	Undo() bool
	CanUndo() bool
	AfterMutation()
	AllowScrolls() bool
	AllowEndTurn() bool
	PanelMode() string // "run", "puzzle", "tutorial"
	Header() string
	OnOutcome(outcome core.Outcome)
	OnLimitReached()
	OnAnimDone()
}

type uiMode int

const (
	ModeIdle uiMode = iota
	ModePiece
	ModeRamPush
	ModeWaveDir
	ModeRaiseExtra
	ModeScrollRaise
	ModeScrollSwap1
	ModeScrollSwap2
	ModeScrollEbb
	ModeScrollQuake
)

type uiButton struct {
	id      string
	label   string
	rect    Rect
	enabled bool
	active  bool
	style   ButtonStyle
	icon    string
}

// battleController owns all battle presentation state and input handling. The
// authoritative battle state lives in the BattleHost.
type battleController struct {
	g    *Game
	host BattleHost

	anim *AnimPlayer
	time float64

	mode            uiMode
	selectedID      int
	anchorRaiseMode bool
	waveSkillMode   bool
	ramPendingDest  core.Pos
	waveTargetID    int
	raisePrimary    core.Pos
	raiseExtras     []core.Pos
	activeScroll    core.ScrollID
	swapFirst       int
	quakeCell       core.Pos
	hasQuakeCell    bool

	hoverCell    core.Pos
	hasHover     bool
	hoverPieceID int
	hoverRelic   core.RelicID
	hoverScroll  int

	buttons []uiButton
	preview *PreviewOverlay

	// Pause overlay.
	allowPause     bool
	pause          bool
	pauseSel       int
	pauseHover     int
	onOpenSettings func()
	onSaveReturn   func()
	onAbandon      func()
	onEscapeIdle   func()

	toastMsg       string
	toastT         float64
	outcomeHandled bool

	// Daily puzzle navigation buttons (optional; only drawn for puzzle mode).
	dailyNav *DailyNav
}

func newBattleController(g *Game, host BattleHost, allowPause bool) *battleController {
	c := &battleController{
		g: g, host: host, allowPause: allowPause,
		hoverRelic: "", hoverScroll: -1, hoverPieceID: 0, swapFirst: 0,
		pauseHover: -1,
	}
	return c
}

func (c *battleController) setToast(msg string) {
	c.toastMsg = msg
	c.toastT = 2.2
}

func (c *battleController) legal() []core.Action {
	return core.LegalActions(c.host.State(), c.host.Rules())
}

func (c *battleController) findAction(match func(core.Action) bool) (core.Action, bool) {
	for _, a := range c.legal() {
		if match(a) {
			return a, true
		}
	}
	return core.Action{}, false
}

func (c *battleController) pieceCanAct(id int) bool {
	_, ok := c.findAction(func(a core.Action) bool {
		return a.PieceID == id && a.Type < core.ActionEndTurn && a.Type != core.ActionRaise && a.Type != core.ActionWave
	})
	if ok {
		return true
	}
	_, ok = c.findAction(func(a core.Action) bool {
		return a.PieceID == id && (a.Type == core.ActionRaise || a.Type == core.ActionWave)
	})
	return ok
}

func (c *battleController) cancelMode(playClick bool) {
	c.mode = ModeIdle
	c.selectedID = 0
	c.anchorRaiseMode = false
	c.waveSkillMode = false
	c.ramPendingDest = core.Pos{}
	c.waveTargetID = 0
	c.raisePrimary = core.Pos{}
	c.raiseExtras = nil
	c.activeScroll = ""
	c.swapFirst = 0
	c.preview = nil
	if playClick {
		c.g.audio.PlaySfx("ui_click")
	}
}

// ---- update loop -----------------------------------------------------------

func (c *battleController) Update(dt float64) {
	c.time += dt
	if c.toastT > 0 {
		c.toastT -= dt
		if c.toastT <= 0 {
			c.toastMsg = ""
		}
	}
	if c.anim != nil {
		c.anim.Update(dt)
		if c.anim.Done() {
			c.anim = nil
			c.preview = nil
			c.afterAnimation()
		} else {
			c.preview = nil
		}
		return
	}
	if c.pause {
		c.updatePause()
		return
	}
	g := c.g
	st := c.host.State()
	if st.Outcome != core.Ongoing {
		return
	}
	c.updateHover(st)
	c.updatePanelHover(st)
	c.buttons = c.computeButtons(st)

	justClick := g.mouseLeftJust
	justRight := g.mouseRightJust
	hoverBtn, hasBtn := c.buttonAt(g.mx, g.my)

	// Keyboard shortcuts (work regardless of which contextual mode is open).
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		if c.mode != ModeIdle {
			c.cancelMode(true)
			c.refreshAfterInput()
			return
		}
		if c.allowPause {
			c.openPause()
		} else if c.onEscapeIdle != nil {
			c.onEscapeIdle()
		}
		return
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyZ) || justRight {
		if c.doUndo() {
			return
		}
		c.setToast("没有可撤销的动作")
		return
	}
	if inpututil.IsKeyJustPressed(ebiten.KeySpace) && c.host.AllowEndTurn() && c.mode != ModeRaiseExtra {
		if a, ok := c.findAction(func(a core.Action) bool { return a.Type == core.ActionEndTurn }); ok {
			c.applyAction(a)
			return
		}
	}
	for i, key := range []ebiten.Key{ebiten.Key1, ebiten.Key2, ebiten.Key3, ebiten.Key4} {
		if inpututil.IsKeyJustPressed(key) {
			ps := st.PlayerPieces()
			if i < len(ps) {
				c.selectPiece(ps[i])
				c.refreshAfterInput()
				return
			}
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyTab) && c.mode == ModePiece {
		if p := st.PieceByID(c.selectedID); p != nil {
			if p.Kind == core.PieceAnchor {
				c.anchorRaiseMode = !c.anchorRaiseMode
				c.refreshAfterInput()
				return
			}
			if p.Kind == core.PieceWave {
				c.waveSkillMode = !c.waveSkillMode
				c.refreshAfterInput()
				return
			}
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEnter) {
		if c.mode == ModeRaiseExtra {
			c.onButton("raise_confirm")
			c.refreshAfterInput()
			return
		}
		if c.mode == ModeWaveDir {
			if a, ok := c.waveActionFor(c.selectedID, c.waveTargetID, core.WavePush); ok {
				c.applyAction(a)
				return
			}
			if a, ok := c.waveActionFor(c.selectedID, c.waveTargetID, core.WaveStrike); ok {
				c.applyAction(a)
				return
			}
		}
		if c.mode == ModeScrollEbb {
			c.onButton("scroll_confirm")
			c.refreshAfterInput()
			return
		}
	}

	// Mouse clicks on buttons first.
	if justClick && hasBtn {
		c.onButton(hoverBtn.id)
		c.refreshAfterInput()
		return
	}
	// Scroll slot clicks (left panel).
	if justClick && c.host.AllowScrolls() {
		if idx, ok := c.scrollSlotAt(g.mx, g.my, st); ok && idx < len(st.Scrolls) {
			c.startScroll(st.Scrolls[idx])
			c.refreshAfterInput()
			return
		}
	}
	// Board click.
	if justClick && c.hasHover && c.hoverCell.Valid() {
		c.handleBoardClick(c.hoverCell)
		c.refreshAfterInput()
		return
	}
	// Hover preview update for the next Draw.
	c.updateHover(st)
	c.updatePanelHover(st)
	c.buttons = c.computeButtons(st)
	c.preview = c.computePreview(st, hoverBtn, hasBtn)
}

func (c *battleController) refreshAfterInput() {
	c.updateHover(c.host.State())
	c.updatePanelHover(c.host.State())
	c.buttons = c.computeButtons(c.host.State())
	hoverBtn, hasBtn := c.buttonAt(c.g.mx, c.g.my)
	c.preview = c.computePreview(c.host.State(), hoverBtn, hasBtn)
}

func (c *battleController) updateHover(st *core.BattleState) {
	g := c.g
	c.hasHover = false
	c.hoverPieceID = 0
	if g.mx >= 148 && g.mx <= 548 && g.my >= 60 && g.my <= 330 {
		if pos, ok := PickCell(g.mx, g.my, &st.Board); ok {
			c.hoverCell = pos
			c.hasHover = true
			if p := st.PieceAt(pos); p != nil {
				c.hoverPieceID = p.ID
			} else if pos.IsCenter() {
				if v := st.VortexAlive(); v != nil {
					c.hoverPieceID = v.ID
				}
			}
			if c.mode == ModeScrollQuake {
				c.quakeCell = pos
				c.hasQuakeCell = true
			}
		}
	}
}

func relicRect(i int) Rect {
	return Rect{X: 8 + float64(i%4)*34, Y: 166 + float64(i/4)*27, W: 30, H: 25}
}

func scrollSlotRect(i int) Rect {
	return Rect{X: 10 + float64(i)*46, Y: 270, W: 40, H: 36}
}

func (c *battleController) updatePanelHover(st *core.BattleState) {
	c.hoverRelic = ""
	c.hoverScroll = -1
	g := c.g
	// Relic grid (only meaningful in run mode, but harmless when empty).
	for i, id := range st.Relics {
		if i >= 12 {
			break
		}
		if relicRect(i).Contains(g.mx, g.my) {
			c.hoverRelic = id
		}
	}
	// Scroll slots.
	if c.host.AllowScrolls() {
		for i := 0; i < 2; i++ {
			if scrollSlotRect(i).Contains(g.mx, g.my) {
				c.hoverScroll = i
			}
		}
	}
}

func (c *battleController) scrollSlotAt(mx, my float64, st *core.BattleState) (int, bool) {
	for i := 0; i < 2; i++ {
		if scrollSlotRect(i).Contains(mx, my) {
			return i, true
		}
	}
	return 0, false
}

// ---- pause overlay ---------------------------------------------------------

type pauseItem struct {
	label string
	style ButtonStyle
}

func (c *battleController) pauseItems() []pauseItem {
	return []pauseItem{
		{"继续", StylePrimary},
		{"设置", StyleSecondary},
		{"保存并返回主界面", StyleSecondary},
		{"放弃本局", StyleDanger},
	}
}

func (c *battleController) pauseRect(i int) Rect {
	return Rect{X: 230, Y: 136 + float64(i)*38, W: 180, H: 30}
}

func (c *battleController) openPause() {
	c.pause = true
	c.pauseSel = 0
	c.pauseHover = -1
	c.cancelMode(false)
	c.g.audio.PlaySfx("ui_click")
}

func (c *battleController) updatePause() {
	g := c.g
	items := c.pauseItems()
	c.pauseHover = -1
	for i := range items {
		if c.pauseRect(i).Contains(g.mx, g.my) {
			c.pauseHover = i
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		c.pause = false
		g.audio.PlaySfx("ui_click")
		return
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyArrowUp) {
		c.pauseSel = (c.pauseSel + len(items) - 1) % len(items)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyArrowDown) {
		c.pauseSel = (c.pauseSel + 1) % len(items)
	}
	if g.mouseLeftJust && c.pauseHover >= 0 {
		c.pauseSel = c.pauseHover
		c.activatePause(c.pauseSel)
		return
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEnter) {
		c.activatePause(c.pauseSel)
	}
}

func (c *battleController) activatePause(idx int) {
	g := c.g
	g.audio.PlaySfx("ui_click")
	switch idx {
	case 0:
		c.pause = false
	case 1:
		c.pause = false
		if c.onOpenSettings != nil {
			c.onOpenSettings()
		}
	case 2:
		c.pause = false
		if c.onSaveReturn != nil {
			c.onSaveReturn()
		}
	case 3:
		c.pause = false
		if c.onAbandon != nil {
			c.onAbandon()
		}
	}
}

// ---- buttons ---------------------------------------------------------------

func (c *battleController) computeButtons(st *core.BattleState) []uiButton {
	if c.pause || c.anim != nil || st.Outcome != core.Ongoing {
		return nil
	}
	var out []uiButton
	// Top icon buttons.
	if c.allowPause {
		out = append(out, uiButton{id: "top_pause", rect: Rect{X: 553, Y: 8, W: 34, H: 26}, enabled: true})
	}
	out = append(out, uiButton{id: "top_mute", rect: Rect{X: 595, Y: 8, W: 34, H: 26}, enabled: true})
	// Daily puzzle navigation (left-panel buttons, handled uniformly by buttonAt).
	if c.dailyNav != nil && c.host.PanelMode() == "puzzle" {
		nav := c.dailyNav
		out = append(out,
			uiButton{id: "daily_prev", label: "◀", rect: Rect{X: 8, Y: 212, W: 26, H: 24}, enabled: nav.OnPrev != nil, style: StyleSecondary},
			uiButton{id: "daily_next", label: "▶", rect: Rect{X: 114, Y: 212, W: 26, H: 24}, enabled: nav.OnNext != nil && nav.Date < nav.Today, style: StyleSecondary},
			uiButton{id: "daily_retry", label: "重试", rect: Rect{X: 8, Y: 312, W: 62, H: 26}, enabled: nav.OnRetry != nil, style: StyleSecondary},
			uiButton{id: "daily_back", label: "返回", rect: Rect{X: 76, Y: 312, W: 64, H: 26}, enabled: nav.OnBack != nil, style: StyleGhost},
		)
	}
	// Contextual buttons.
	x, w, h := 553.0, 82.0, 26.0
	// Start below the maximum two-line mode instruction (drawn at y=106 and
	// y=119) so contextual buttons never overlap the instruction text.
	y := 134.0
	add := func(id, label string, enabled, active bool, style ButtonStyle) {
		out = append(out, uiButton{id: id, label: label, rect: Rect{x, y, w, h}, enabled: enabled, active: active, style: style})
		y += h + 3
	}
	hasAction := func(match func(core.Action) bool) bool {
		_, ok := c.findAction(match)
		return ok
	}
	switch c.mode {
	case ModePiece:
		if p := st.PieceByID(c.selectedID); p != nil {
			if p.Kind == core.PieceAnchor {
				add("anchor_move", "移动 (1)", true, !c.anchorRaiseMode, StyleTab)
				add("anchor_raise", "筑高 (1)", true, c.anchorRaiseMode, StyleTab)
				add("cancel", "取消", true, false, StyleGhost)
			} else if p.Kind == core.PieceWave {
				add("wave_move", "移动 (1)", true, !c.waveSkillMode, StyleTab)
				add("wave_skill", "水流 (1)", true, c.waveSkillMode, StyleTab)
				add("cancel", "取消", true, false, StyleGhost)
			} else {
				add("cancel", "取消", true, false, StyleGhost)
			}
		}
	case ModeRamPush:
		add("ram_skip", "不推挤", true, false, StyleSecondary)
		add("cancel", "取消", true, false, StyleGhost)
	case ModeWaveDir:
		pushOK := hasAction(func(a core.Action) bool {
			return a.Type == core.ActionWave && a.PieceID == c.selectedID && a.TargetID == c.waveTargetID && a.WaveMode == core.WavePush
		})
		pullOK := hasAction(func(a core.Action) bool {
			return a.Type == core.ActionWave && a.PieceID == c.selectedID && a.TargetID == c.waveTargetID && a.WaveMode == core.WavePull
		})
		strikeOK := hasAction(func(a core.Action) bool {
			return a.Type == core.ActionWave && a.PieceID == c.selectedID && a.TargetID == c.waveTargetID && a.WaveMode == core.WaveStrike
		})
		if pushOK {
			add("wave_push", "推远", true, true, StylePrimary)
		}
		if pullOK {
			add("wave_pull", "拉近", true, false, StylePrimary)
		}
		if strikeOK {
			add("wave_strike", "直击", true, true, StylePrimary)
		}
		add("wave_back", "重选目标", true, false, StyleSecondary)
	case ModeRaiseExtra:
		add("raise_confirm", "确认筑高", true, false, StylePrimary)
		add("cancel", "取消", true, false, StyleGhost)
	case ModeScrollRaise, ModeScrollSwap1, ModeScrollSwap2:
		add("cancel", "取消", true, false, StyleGhost)
	case ModeScrollEbb:
		add("scroll_confirm", "施放退潮令", true, false, StylePrimary)
		add("cancel", "取消", true, false, StyleGhost)
	case ModeScrollQuake:
		cellOK := c.hasQuakeCell
		row, col := 2, 2
		if cellOK {
			row, col = c.quakeCell.R, c.quakeCell.C
		}
		add("quake_left", "行 ← 推", cellOK && hasAction(func(a core.Action) bool {
			return a.Type == core.ActionScrollQuake && a.LineAxis == 0 && a.LineIndex == row && a.Dir == core.DirLeft
		}), false, StyleSecondary)
		add("quake_right", "行 → 推", cellOK && hasAction(func(a core.Action) bool {
			return a.Type == core.ActionScrollQuake && a.LineAxis == 0 && a.LineIndex == row && a.Dir == core.DirRight
		}), false, StyleSecondary)
		add("quake_up", "列 ↑ 推", cellOK && hasAction(func(a core.Action) bool {
			return a.Type == core.ActionScrollQuake && a.LineAxis == 1 && a.LineIndex == col && a.Dir == core.DirUp
		}), false, StyleSecondary)
		add("quake_down", "列 ↓ 推", cellOK && hasAction(func(a core.Action) bool {
			return a.Type == core.ActionScrollQuake && a.LineAxis == 1 && a.LineIndex == col && a.Dir == core.DirDown
		}), false, StyleSecondary)
		add("cancel", "取消", true, false, StyleGhost)
	}
	// Persistent bottom buttons.
	canUndo := c.host.CanUndo()
	out = append(out, uiButton{id: "undo", label: "撤销 Z", rect: Rect{X: 553, Y: 298, W: 82, H: 24}, enabled: canUndo, style: StyleSecondary})
	if c.host.AllowEndTurn() {
		endOK := hasAction(func(a core.Action) bool { return a.Type == core.ActionEndTurn })
		out = append(out, uiButton{id: "end_turn", label: "结束回合", rect: Rect{X: 553, Y: 325, W: 82, H: 25}, enabled: endOK, style: StylePrimary})
	}
	return out
}

func (c *battleController) buttonAt(mx, my float64) (uiButton, bool) {
	for i := len(c.buttons) - 1; i >= 0; i-- {
		b := c.buttons[i]
		if b.rect.Contains(mx, my) {
			return b, true
		}
	}
	return uiButton{}, false
}

func (c *battleController) onButton(id string) {
	st := c.host.State()
	g := c.g
	switch id {
	case "top_pause":
		c.openPause()
	case "top_mute":
		g.ToggleMute()
	case "undo":
		if !c.doUndo() {
			c.setToast("没有可撤销的动作")
		}
	case "end_turn":
		if c.host.AllowEndTurn() {
			if a, ok := c.findAction(func(a core.Action) bool { return a.Type == core.ActionEndTurn }); ok {
				c.applyAction(a)
			} else {
				c.setToast("至少行动 1 次后才能结束回合")
			}
		}
	case "cancel":
		c.cancelMode(true)
	case "anchor_move":
		c.anchorRaiseMode = false
		g.audio.PlaySfx("ui_click")
	case "anchor_raise":
		c.anchorRaiseMode = true
		g.audio.PlaySfx("ui_click")
	case "wave_move":
		c.waveSkillMode = false
		c.waveTargetID = 0
		g.audio.PlaySfx("ui_click")
	case "wave_skill":
		c.waveSkillMode = true
		g.audio.PlaySfx("ui_click")
	case "ram_skip":
		if a, ok := c.findAction(func(a core.Action) bool {
			return a.Type == core.ActionMove && a.PieceID == c.selectedID && a.To == c.ramPendingDest && a.TargetID == 0
		}); ok {
			c.applyAction(a)
		}
	case "wave_push", "wave_pull", "wave_strike":
		mode := core.WavePush
		if id == "wave_pull" {
			mode = core.WavePull
		} else if id == "wave_strike" {
			mode = core.WaveStrike
		}
		if a, ok := c.waveActionFor(c.selectedID, c.waveTargetID, mode); ok {
			c.applyAction(a)
		} else {
			c.setToast("该方向不可用")
		}
	case "wave_back":
		c.mode = ModePiece
		c.waveTargetID = 0
		c.waveSkillMode = true
		g.audio.PlaySfx("ui_click")
	case "raise_confirm":
		if c.mode != ModeRaiseExtra {
			return
		}
		a := core.Action{Type: core.ActionRaise, PieceID: c.selectedID, To: c.raisePrimary, Extras: append([]core.Pos(nil), c.raiseExtras...)}
		c.applyAction(a)
	case "scroll_confirm":
		if c.mode == ModeScrollEbb {
			c.applyAction(core.Action{Type: core.ActionScrollEbb})
		}
	case "quake_left", "quake_right", "quake_up", "quake_down":
		if a, ok := c.quakeActionForButton(id); ok {
			c.applyAction(a)
		} else {
			c.setToast("该方向没有可用目标")
		}
	case "daily_prev":
		if c.dailyNav != nil && c.dailyNav.OnPrev != nil {
			c.dailyNav.OnPrev()
		}
	case "daily_next":
		if c.dailyNav != nil && c.dailyNav.OnNext != nil && c.dailyNav.Date < c.dailyNav.Today {
			c.dailyNav.OnNext()
		}
	case "daily_retry":
		if c.dailyNav != nil && c.dailyNav.OnRetry != nil {
			c.dailyNav.OnRetry()
		}
	case "daily_back":
		if c.dailyNav != nil && c.dailyNav.OnBack != nil {
			c.dailyNav.OnBack()
		}
	default:
		_ = st
	}
}

// ---- board interactions ----------------------------------------------------

func (c *battleController) selectPiece(p core.Piece) {
	if p.Team != core.TeamPlayer || !p.Alive {
		return
	}
	if !c.pieceCanAct(p.ID) {
		c.setToast("该棋子本回合无法行动")
		return
	}
	c.cancelMode(false)
	c.mode = ModePiece
	c.selectedID = p.ID
	c.anchorRaiseMode = false
	c.waveSkillMode = false
	c.ramPendingDest = core.Pos{}
	c.waveTargetID = 0
	c.g.audio.PlaySfx("ui_click")
}

func (c *battleController) waveActionFor(pieceID, targetID int, mode core.WaveMode) (core.Action, bool) {
	return c.findAction(func(a core.Action) bool {
		return a.Type == core.ActionWave && a.PieceID == pieceID && a.TargetID == targetID && a.WaveMode == mode
	})
}

func (c *battleController) waveTargetAt(st *core.BattleState, cell core.Pos, wantPush bool) (int, bool) {
	for _, a := range c.legal() {
		if a.Type != core.ActionWave || a.PieceID != c.selectedID {
			continue
		}
		if wantPush && a.WaveMode == core.WaveStrike {
			continue
		}
		if !wantPush && a.WaveMode != core.WaveStrike {
			continue
		}
		t := st.PieceByID(a.TargetID)
		if t == nil {
			continue
		}
		if t.Kind == core.PieceVortex {
			if cell.IsCenter() {
				return t.ID, true
			}
		} else if t.Pos == cell {
			return t.ID, true
		}
	}
	return 0, false
}

func (c *battleController) pushVictimAt(st *core.BattleState, dest core.Pos, cell core.Pos) (int, bool) {
	for _, id := range core.PushVictims(st, dest) {
		p := st.PieceByID(id)
		if p != nil && p.Pos == cell {
			return id, true
		}
	}
	return 0, false
}

func (c *battleController) raiseExtraCandidates(st *core.BattleState, anchor *core.Piece, primary core.Pos) ([]core.Pos, int) {
	cap := core.RaiseExtraCapacity(st, *anchor)
	if cap <= 0 {
		return nil, 0
	}
	var out []core.Pos
	for _, t := range core.RaiseTargets(st, *anchor) {
		if t != primary {
			out = append(out, t)
		}
	}
	return out, cap
}

func (c *battleController) handleBoardClick(cell core.Pos) {
	st := c.host.State()
	g := c.g
	switch c.mode {
	case ModeIdle:
		if p := st.PieceAt(cell); p != nil {
			if p.Team == core.TeamPlayer {
				c.selectPiece(*p)
			}
		}
	case ModePiece:
		p := st.PieceByID(c.selectedID)
		if p == nil || !p.Alive {
			c.cancelMode(false)
			return
		}
		// Clicking another own piece switches selection.
		if occ := st.PieceAt(cell); occ != nil && occ.ID != p.ID && occ.Team == core.TeamPlayer {
			c.selectPiece(*occ)
			return
		}
		if p.Kind == core.PieceWave && c.waveSkillMode {
			if tid, ok := c.waveTargetAt(st, cell, true); ok {
				c.mode = ModeWaveDir
				c.waveTargetID = tid
				g.audio.PlaySfx("ui_click")
				return
			}
			if tid, ok := c.waveTargetAt(st, cell, false); ok {
				c.mode = ModeWaveDir
				c.waveTargetID = tid
				g.audio.PlaySfx("ui_click")
			}
			return
		}
		if p.Kind == core.PieceAnchor && c.anchorRaiseMode {
			if a, ok := c.findAction(func(a core.Action) bool {
				return a.Type == core.ActionRaise && a.PieceID == p.ID && a.To == cell
			}); ok {
				_ = a
				extras, cap := c.raiseExtraCandidates(st, p, cell)
				if cap > 0 && len(extras) > 0 {
					c.mode = ModeRaiseExtra
					c.raisePrimary = cell
					c.raiseExtras = nil
					g.audio.PlaySfx("ui_click")
					return
				}
				c.applyAction(core.Action{Type: core.ActionRaise, PieceID: p.ID, To: cell})
			}
			return
		}
		// Movement.
		if a, ok := c.findAction(func(a core.Action) bool {
			return a.Type == core.ActionMove && a.PieceID == p.ID && a.To == cell && a.TargetID == 0
		}); ok {
			if p.Kind == core.PieceRam && len(core.PushVictims(st, cell)) > 0 {
				c.mode = ModeRamPush
				c.ramPendingDest = cell
				g.audio.PlaySfx("ui_click")
				return
			}
			c.applyAction(a)
		}
	case ModeRamPush:
		if vid, ok := c.pushVictimAt(st, c.ramPendingDest, cell); ok {
			if a, ok := c.findAction(func(a core.Action) bool {
				return a.Type == core.ActionMove && a.PieceID == c.selectedID && a.To == c.ramPendingDest && a.TargetID == vid
			}); ok {
				c.applyAction(a)
			}
		}
	case ModeWaveDir:
		if tid, ok := c.waveTargetAt(st, cell, true); ok {
			c.waveTargetID = tid
			g.audio.PlaySfx("ui_click")
			return
		}
		if tid, ok := c.waveTargetAt(st, cell, false); ok {
			c.waveTargetID = tid
			g.audio.PlaySfx("ui_click")
		}
	case ModeRaiseExtra:
		p := st.PieceByID(c.selectedID)
		if p == nil {
			c.cancelMode(false)
			return
		}
		if cell == c.raisePrimary {
			return
		}
		extras, cap := c.raiseExtraCandidates(st, p, c.raisePrimary)
		valid := false
		for _, ex := range extras {
			if ex == cell {
				valid = true
				break
			}
		}
		if !valid {
			return
		}
		for i, ex := range c.raiseExtras {
			if ex == cell {
				c.raiseExtras = append(c.raiseExtras[:i], c.raiseExtras[i+1:]...)
				return
			}
		}
		if len(c.raiseExtras) >= cap {
			c.setToast("额外筑高目标已满")
			return
		}
		c.raiseExtras = append(c.raiseExtras, cell)
		g.audio.PlaySfx("ui_click")
	case ModeScrollRaise:
		if a, ok := c.findAction(func(a core.Action) bool {
			return a.Type == core.ActionScrollRaise && a.To == cell
		}); ok {
			c.applyAction(a)
		}
	case ModeScrollSwap1:
		if p := st.PieceAt(cell); p != nil && !p.Fixed {
			c.swapFirst = p.ID
			c.mode = ModeScrollSwap2
			g.audio.PlaySfx("ui_click")
		}
	case ModeScrollSwap2:
		if p := st.PieceAt(cell); p != nil && !p.Fixed {
			if p.ID == c.swapFirst {
				c.mode = ModeScrollSwap1
				c.swapFirst = 0
				return
			}
			// Swapping is symmetric: either selection order is legal.
			c.applyAction(core.Action{Type: core.ActionScrollSwap, PieceID: c.swapFirst, TargetID: p.ID})
		}
	case ModeScrollQuake:
		c.quakeCell = cell
		c.hasQuakeCell = true
	}
}

// ---- scrolls ---------------------------------------------------------------

func (c *battleController) startScroll(sid core.ScrollID) {
	st := c.host.State()
	if !c.host.AllowScrolls() || !st.HasScroll(sid) {
		return
	}
	if c.mode != ModeIdle && c.activeScroll == sid {
		c.cancelMode(true)
		return
	}
	// Ensure at least one legal action exists for this scroll.
	typ := core.ActionScrollRaise
	switch sid {
	case core.ScrollSwap:
		typ = core.ActionScrollSwap
	case core.ScrollEbb:
		typ = core.ActionScrollEbb
	case core.ScrollQuake:
		typ = core.ActionScrollQuake
	}
	has := false
	for _, a := range c.legal() {
		if a.Type == typ {
			has = true
			break
		}
	}
	if !has {
		c.setToast("当前没有可用的施放目标")
		return
	}
	c.cancelMode(false)
	c.activeScroll = sid
	c.g.audio.PlaySfx("ui_click")
	switch sid {
	case core.ScrollRaise:
		c.mode = ModeScrollRaise
	case core.ScrollSwap:
		c.mode = ModeScrollSwap1
	case core.ScrollEbb:
		c.mode = ModeScrollEbb
	case core.ScrollQuake:
		c.mode = ModeScrollQuake
		c.hasQuakeCell = c.hasHover
		if c.hasHover {
			c.quakeCell = c.hoverCell
		} else {
			c.quakeCell = core.Pos{R: 2, C: 2}
			c.hasQuakeCell = true
		}
	}
}

// ---- previews --------------------------------------------------------------

func (c *battleController) quakeActionForButton(id string) (core.Action, bool) {
	cell := c.quakeCell
	if !c.hasQuakeCell {
		return core.Action{}, false
	}
	return c.findAction(func(a core.Action) bool {
		if a.Type != core.ActionScrollQuake {
			return false
		}
		switch id {
		case "quake_left":
			return a.LineAxis == 0 && a.LineIndex == cell.R && a.Dir == core.DirLeft
		case "quake_right":
			return a.LineAxis == 0 && a.LineIndex == cell.R && a.Dir == core.DirRight
		case "quake_up":
			return a.LineAxis == 1 && a.LineIndex == cell.C && a.Dir == core.DirUp
		case "quake_down":
			return a.LineAxis == 1 && a.LineIndex == cell.C && a.Dir == core.DirDown
		}
		return false
	})
}

func (c *battleController) candidateForButton(id string) (core.Action, bool) {
	switch id {
	case "wave_push", "wave_pull", "wave_strike":
		mode := core.WavePush
		if id == "wave_pull" {
			mode = core.WavePull
		} else if id == "wave_strike" {
			mode = core.WaveStrike
		}
		return c.waveActionFor(c.selectedID, c.waveTargetID, mode)
	case "ram_skip":
		return c.findAction(func(a core.Action) bool {
			return a.Type == core.ActionMove && a.PieceID == c.selectedID && a.To == c.ramPendingDest && a.TargetID == 0
		})
	case "raise_confirm":
		if c.mode == ModeRaiseExtra {
			return core.Action{Type: core.ActionRaise, PieceID: c.selectedID, To: c.raisePrimary, Extras: append([]core.Pos(nil), c.raiseExtras...)}, true
		}
	case "scroll_confirm":
		if c.mode == ModeScrollEbb {
			return core.Action{Type: core.ActionScrollEbb}, true
		}
	case "quake_left", "quake_right", "quake_up", "quake_down":
		return c.quakeActionForButton(id)
	}
	return core.Action{}, false
}

func (c *battleController) candidateForHover(st *core.BattleState) (core.Action, bool) {
	if !c.hasHover || !c.hoverCell.Valid() {
		return core.Action{}, false
	}
	cell := c.hoverCell
	switch c.mode {
	case ModePiece:
		p := st.PieceByID(c.selectedID)
		if p == nil {
			return core.Action{}, false
		}
		if p.Kind == core.PieceWave && c.waveSkillMode {
			if tid, ok := c.waveTargetAt(st, cell, true); ok {
				if a, ok := c.waveActionFor(p.ID, tid, core.WavePush); ok {
					return a, true
				}
				if a, ok := c.waveActionFor(p.ID, tid, core.WavePull); ok {
					return a, true
				}
			}
			if tid, ok := c.waveTargetAt(st, cell, false); ok {
				return c.waveActionFor(p.ID, tid, core.WaveStrike)
			}
			return core.Action{}, false
		}
		if p.Kind == core.PieceAnchor && c.anchorRaiseMode {
			return c.findAction(func(a core.Action) bool {
				return a.Type == core.ActionRaise && a.PieceID == p.ID && a.To == cell && len(a.Extras) == 0
			})
		}
		return c.findAction(func(a core.Action) bool {
			return a.Type == core.ActionMove && a.PieceID == p.ID && a.To == cell && a.TargetID == 0
		})
	case ModeRamPush:
		if vid, ok := c.pushVictimAt(st, c.ramPendingDest, cell); ok {
			return c.findAction(func(a core.Action) bool {
				return a.Type == core.ActionMove && a.PieceID == c.selectedID && a.To == c.ramPendingDest && a.TargetID == vid
			})
		}
	case ModeRaiseExtra:
		p := st.PieceByID(c.selectedID)
		if p == nil {
			return core.Action{}, false
		}
		extras, cap := c.raiseExtraCandidates(st, p, c.raisePrimary)
		selected := append([]core.Pos(nil), c.raiseExtras...)
		valid := false
		for _, ex := range extras {
			if ex == cell {
				valid = true
				break
			}
		}
		if valid && len(selected) < cap {
			already := false
			for _, ex := range selected {
				if ex == cell {
					already = true
				}
			}
			if !already {
				selected = append(selected, cell)
			}
		}
		return core.Action{Type: core.ActionRaise, PieceID: p.ID, To: c.raisePrimary, Extras: selected}, true
	case ModeScrollRaise:
		return c.findAction(func(a core.Action) bool {
			return a.Type == core.ActionScrollRaise && a.To == cell
		})
	case ModeScrollSwap2:
		if p := st.PieceAt(cell); p != nil && p.ID != c.swapFirst && !p.Fixed {
			return core.Action{Type: core.ActionScrollSwap, PieceID: c.swapFirst, TargetID: p.ID}, true
		}
	case ModeScrollEbb:
		return core.Action{Type: core.ActionScrollEbb}, true
	}
	return core.Action{}, false
}

func (c *battleController) computePreview(st *core.BattleState, hoverBtn uiButton, hasBtn bool) *PreviewOverlay {
	if hasBtn {
		if a, ok := c.candidateForButton(hoverBtn.id); ok {
			return c.buildPreview(st, a)
		}
		return nil
	}
	if a, ok := c.candidateForHover(st); ok {
		return c.buildPreview(st, a)
	}
	return nil
}

func (c *battleController) buildPreview(st *core.BattleState, a core.Action) *PreviewOverlay {
	if err := core.ValidateAction(st, a, c.host.Rules()); err != nil {
		return nil
	}
	_, evs, err := core.Apply(st.Clone(), a, c.host.Rules())
	if err != nil {
		return nil
	}
	return &PreviewOverlay{Action: a, Events: evs}
}

// ---- applying actions, undo and animation completion -----------------------

func (c *battleController) applyAction(a core.Action) {
	if c.anim != nil {
		return
	}
	old := c.host.State().Clone()
	evs, err := c.host.Apply(a)
	if err != nil {
		c.setToast("无法执行：" + humanizeErr(err))
		c.g.audio.PlaySfx("ui_click")
		return
	}
	if a.Type == core.ActionEndTurn {
		c.g.audio.PlaySfx("turn_end")
	}
	c.cancelMode(false)
	c.anim = NewAnimPlayer(old, *c.host.State(), evs)
	c.anim.SetBeatCallback(c.onBeat)
	c.host.AfterMutation()
	c.preview = nil
	c.outcomeHandled = false
}

func (c *battleController) doUndo() bool {
	if c.anim != nil || c.pause {
		return false
	}
	if !c.host.Undo() {
		return false
	}
	c.cancelMode(false)
	c.preview = nil
	c.outcomeHandled = false
	c.host.AfterMutation()
	c.g.audio.PlaySfx("undo")
	return true
}

func (c *battleController) afterAnimation() {
	st := c.host.State()
	if st.Outcome != core.Ongoing {
		if !c.outcomeHandled {
			c.outcomeHandled = true
			c.host.OnOutcome(st.Outcome)
		}
		return
	}
	if !c.host.AllowEndTurn() && st.ActionsUsed >= st.ActionsLimit {
		c.host.OnLimitReached()
		return
	}
	c.host.OnAnimDone()
}

func (c *battleController) onBeat(kind string, evs []core.Event) {
	play := func(name string) { c.g.audio.PlaySfx(name) }
	switch kind {
	case "move":
		play("tile_place")
	case "bump":
		play("bump")
	case "armor":
		play("armor_break")
	case "drop":
		play("terrain_drop")
		for _, e := range evs {
			if e.NewTerrain == core.Water {
				play("splash")
				break
			}
		}
	case "raise":
		play("terrain_raise")
	case "drown", "died":
		play("splash")
	case "mine":
		play("mine_explode")
	case "tide":
		play("tide_rise")
	case "frozen":
		play("spell_cast")
	case "boss":
		play("bump")
	case "summon":
		play("boss_roar")
	case "scroll":
		play("spell_cast")
	case "extra":
		play("relic_pick")
	case "echo", "reef", "leap":
		play("bump")
	case "curse":
		play("bump")
	}
}

func humanizeErr(err error) string {
	s := err.Error()
	switch {
	case strings.Contains(s, "at least once"):
		return "至少行动 1 次后才能结束回合"
	case strings.Contains(s, "no actions remaining"):
		return "本回合行动次数已用尽"
	case strings.Contains(s, "cannot act"):
		return "该棋子本回合已行动"
	}
	return "当前无法这样做"
}

// ---- drawing ---------------------------------------------------------------

func (c *battleController) Draw(dst *ebiten.Image) {
	a := c.g.assets
	st := c.host.State()
	// Background.
	vg.FillRect(dst, 0, 0, LogicalW, LogicalH, ColDeep, false)
	drawBackdrop(dst, a, "keyart/battle_bg_400x360.png", 148, 0, 400, LogicalH, mustHex("#173646"))

	// BoardUI.
	u := c.buildBoardUI(st)
	if u.Fx != nil && (math.Abs(u.Fx.ShakeX) > 0.01 || math.Abs(u.Fx.ShakeY) > 0.01) && c.g.scratch != nil {
		// Render the board to the shared scratch layer, then blit it offset by
		// the decaying shake amplitude so panels/top strip stay stable.
		layer := c.g.scratch
		layer.Clear()
		BoardRenderer{}.Draw(layer, a, u)
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(u.Fx.ShakeX, u.Fx.ShakeY)
		dst.DrawImage(layer, op)
	} else {
		BoardRenderer{}.Draw(dst, a, u)
	}
	c.drawTideSweep(dst)

	// Floating animation particles live in screen space.
	if c.anim != nil {
		for _, p := range c.anim.Particles() {
			al := clampF(p.life/p.maxLife, 0, 1)
			vg.FillRect(dst, float32(p.x), float32(p.y), float32(p.size), float32(p.size), alpha(p.clr, float32(al)), false)
		}
	}

	c.drawTopStrip(dst, st)
	c.drawLeftPanel(dst, st)
	c.drawRightPanel(dst, st)
	if c.toastMsg != "" && c.toastT > 0 {
		alphaT := math.Min(1, c.toastT*2.5)
		r := toastPanelRect(a, c.toastMsg, 348, 328, 24, 24)
		drawPanelSoft(dst, r, alpha(ColBlack, 0.86*float32(alphaT)), alpha(ColGold, 0.8*float32(alphaT)))
		a.DrawText(dst, c.toastMsg, 348, 333, 12, alpha(ColCream, float32(alphaT)), 1)
	}
	if c.pause {
		c.drawPause(dst)
	}
}

func (c *battleController) buildBoardUI(st *core.BattleState) BoardUI {
	u := BoardUI{Time: c.time, SelectedID: 0, IntentActor: c.hoverPieceID, ActedIDs: map[int]bool{}}
	if c.anim != nil {
		v := c.anim.View()
		u.Board = v.Board
		u.Pieces = v.Pieces
		u.Intents = v.Intents
		fx := c.anim.Fx()
		u.Fx = &fx
	} else {
		u.Board = st.Board
		u.Pieces = st.Pieces
		u.Intents = st.Intents
		u.Warnings = map[core.Pos]bool{}
		for _, p := range core.WarningCells(st) {
			u.Warnings[p] = true
		}
		if th, ok := c.host.(interface{ TargetID() int }); ok {
			u.TargetID = th.TargetID()
		}
	}
	if c.anim == nil && !c.pause {
		u.SelectedID = c.selectedID
		u.HoverCell = c.hoverCell
		u.HasHover = c.hasHover
		u.Highlights = c.buildHighlights(st)
		if c.mode == ModeRaiseExtra {
			u.HasFirst = true
			u.RaiseFirst = c.raisePrimary
			for _, ex := range c.raiseExtras {
				u.Highlights[ex] = HlExtra
			}
		}
		u.Preview = c.preview
		u.ResetTokens = st.ResetTokens
		// Mark every spent player piece, including when a reset token can give
		// it another action; the renderer switches the marker to gold.
		anchorOnly := st.OnlyAnchorAlive()
		for _, p := range st.Pieces {
			if !p.Alive || p.Team != core.TeamPlayer {
				continue
			}
			allowance := 1
			if p.Kind == core.PieceAnchor && st.HasRelic(core.RelicDoomChain) && anchorOnly {
				allowance = 2
			}
			if p.Acted >= allowance {
				u.ActedIDs[p.ID] = true
			}
		}
	}
	return u
}

func (c *battleController) buildHighlights(st *core.BattleState) map[core.Pos]HighlightKind {
	hl := map[core.Pos]HighlightKind{}
	set := func(pos core.Pos, k HighlightKind) {
		if pos.Valid() {
			hl[pos] = k
		}
	}
	switch c.mode {
	case ModePiece:
		p := st.PieceByID(c.selectedID)
		if p == nil || !p.Alive {
			return hl
		}
		if p.Kind == core.PieceWave && c.waveSkillMode {
			for _, a := range c.legal() {
				if a.Type != core.ActionWave || a.PieceID != p.ID {
					continue
				}
				t := st.PieceByID(a.TargetID)
				if t == nil {
					continue
				}
				if t.Kind == core.PieceVortex {
					for _, cp := range core.SideCenterCells() {
						set(cp, HlTarget)
					}
				} else {
					set(t.Pos, HlTarget)
				}
			}
			return hl
		}
		if p.Kind == core.PieceAnchor && c.anchorRaiseMode {
			for _, t := range core.RaiseTargets(st, *p) {
				set(t, HlRaise)
			}
			return hl
		}
		for _, t := range core.MoveTargets(st, *p) {
			set(t, HlMove)
		}
		if p.Kind == core.PieceRam && c.hasHover {
			for _, id := range core.PushVictims(st, c.hoverCell) {
				if v := st.PieceByID(id); v != nil {
					set(v.Pos, HlTarget)
				}
			}
		}
	case ModeRamPush:
		set(c.ramPendingDest, HlMove)
		for _, id := range core.PushVictims(st, c.ramPendingDest) {
			if p := st.PieceByID(id); p != nil {
				set(p.Pos, HlTarget)
			}
		}
	case ModeRaiseExtra:
		p := st.PieceByID(c.selectedID)
		if p != nil {
			extras, _ := c.raiseExtraCandidates(st, p, c.raisePrimary)
			for _, ex := range extras {
				set(ex, HlRaise)
			}
		}
	case ModeScrollRaise:
		for _, a := range c.legal() {
			if a.Type == core.ActionScrollRaise {
				set(a.To, HlScroll)
			}
		}
	case ModeScrollSwap1:
		for _, p := range st.Pieces {
			if p.Alive && !p.Fixed {
				set(p.Pos, HlTarget)
			}
		}
	case ModeScrollSwap2:
		for _, a := range c.legal() {
			if a.Type == core.ActionScrollSwap && (a.PieceID == c.swapFirst || a.TargetID == c.swapFirst) {
				other := a.TargetID
				if a.TargetID == c.swapFirst {
					other = a.PieceID
				}
				if other != c.swapFirst {
					if p := st.PieceByID(other); p != nil {
						set(p.Pos, HlTarget)
					}
				}
			}
		}
		if p := st.PieceByID(c.swapFirst); p != nil {
			set(p.Pos, HlScroll)
		}
	case ModeScrollEbb:
		for _, pos := range core.NextTideCells(st) {
			set(pos, HlScroll)
		}
	case ModeScrollQuake:
		if c.hasQuakeCell {
			if c.preview == nil {
				for cc := 0; cc < core.BoardSize; cc++ {
					set(core.Pos{R: c.quakeCell.R, C: cc}, HlScroll)
				}
				for rr := 0; rr < core.BoardSize; rr++ {
					set(core.Pos{R: rr, C: c.quakeCell.C}, HlScroll)
				}
			}
		}
	}
	return hl
}

func (c *battleController) drawTopStrip(dst *ebiten.Image, st *core.BattleState) {
	a := c.g.assets
	r := Rect{X: 154, Y: 5, W: 388, H: 54}
	title, desc, isTip := c.tooltip(st)
	drawPanelSoft(dst, r, alpha(ColDeepDark, 0.72), alpha(ColMuted, 0.22))
	if isTip {
		// Tooltip: title in gold then wrapped body, capped at 3 lines.
		a.DrawText(dst, title, r.X+8, r.Y+5, 12, ColGold, 0)
		lines := a.WrapText(desc, 12, r.W-16)
		if len(lines) > 2 {
			lines = lines[:2]
			lines[1] = ellipsizeLastRune(lines[1])
		}
		for i, ln := range lines {
			a.DrawText(dst, ln, r.X+8, r.Y+21+float64(i)*15, 12, ColCream, 0)
		}
		return
	}
	header := c.host.Header()
	lines := a.WrapText(header, 12, r.W-16)
	if len(lines) > 3 {
		lines = lines[:3]
		lines[2] = ellipsizeLastRune(lines[2])
	}
	for i, ln := range lines {
		clr := ColCream
		if i == 0 {
			clr = ColGold
		}
		a.DrawText(dst, ln, r.X+8, r.Y+6+float64(i)*15, 12, clr, 0)
	}
}

func ellipsizeLastRune(s string) string {
	r := []rune(s)
	if len(r) <= 1 {
		return "…"
	}
	return string(r[:len(r)-1]) + "…"
}

// drawTideSweep renders the 320ms tide wave sweeping across the board diamond.
// Eye-side tides sweep along their side axis; the ring tide sweeps top→bottom.
func (c *battleController) drawTideSweep(dst *ebiten.Image) {
	if c.anim == nil {
		return
	}
	kind, p := c.anim.CurrentBeatKind()
	if kind != "tide" {
		return
	}
	side := -1
	if st := c.host.State(); st != nil && st.TideMode == core.TideEyeSides {
		side = ((st.TideCycle-1)%4 + 4) % 4
	}
	const (
		cx, cy    = 348.0, 180.0
		halfW     = 180.0
		halfH     = 93.0
		edgeLeft  = 168.0
		edgeRight = 528.0
		topY      = 87.0
		bottomY   = 273.0
		band      = 30.0
	)
	fade := float32(0.30 * (1 - 0.35*p))
	bright := fade * 1.8
	if bright > 1 {
		bright = 1
	}
	if side == 0 || side == 1 {
		var x float64
		if side == 0 {
			x = edgeLeft + p*(edgeRight-edgeLeft)
		} else {
			x = edgeRight - p*(edgeRight-edgeLeft)
		}
		bx0, bx1 := x-band/2, x+band/2
		for xi := math.Floor(bx0/4) * 4; xi <= bx1; xi += 4 {
			if xi < edgeLeft || xi > edgeRight {
				continue
			}
			dx := math.Abs(xi - cx)
			if dx >= halfW {
				continue
			}
			hh := halfH * (1 - dx/halfW)
			vg.FillRect(dst, xi-2, cy-hh, 4, hh*2, alpha(ColAqua, fade), false)
		}
		edge := bx1
		if side == 1 {
			edge = bx0
		}
		if edge >= edgeLeft && edge <= edgeRight {
			dx := math.Abs(edge - cx)
			if dx < halfW {
				hh := halfH * (1 - dx/halfW)
				vg.FillRect(dst, edge-1, cy-hh, 2, hh*2, alpha(ColCream, bright), false)
			}
		}
		return
	}
	var y float64
	switch side {
	case 2:
		y = topY + p*(bottomY-topY)
	case 3:
		y = bottomY - p*(bottomY-topY)
	default:
		y = topY + p*(bottomY-topY)
	}
	by0, by1 := y-band/2, y+band/2
	for yi := math.Floor(by0/4) * 4; yi <= by1; yi += 4 {
		if yi < topY || yi > bottomY {
			continue
		}
		dy := math.Abs(yi - cy)
		if dy >= halfH {
			continue
		}
		hw := halfW * (1 - dy/halfH)
		vg.FillRect(dst, cx-hw, yi-2, hw*2, 4, alpha(ColAqua, fade), false)
	}
	edge := by1
	if side == 3 {
		edge = by0
	}
	if edge >= topY && edge <= bottomY {
		dy := math.Abs(edge - cy)
		if dy < halfH {
			hw := halfW * (1 - dy/halfH)
			vg.FillRect(dst, cx-hw, edge-1, hw*2, 2, alpha(ColCream, bright), false)
		}
	}
}

func modeButtonTooltip(id string) (title, desc string, ok bool) {
	switch id {
	case "ram_skip":
		return "不推挤", "只完成撞角移动，不推挤相邻敌人。", true
	case "wave_push":
		return "推远", "沿水流方向把首个目标推远 1 格，其原格降 1 级。", true
	case "wave_pull":
		return "拉近", "沿水流方向把首个目标拉近 1 格，其原格降 1 级。", true
	case "wave_strike":
		return "直击", "不移动目标，直接造成 1 点伤害（用于漩涡等 Boss）。", true
	case "anchor_move", "wave_move":
		return "移动 (1)", "消耗 1 次行动移动这枚棋子；离开起点会使其降 1 级。", true
	case "anchor_raise":
		return "筑高 (1)", "消耗 1 次行动，把相邻空地或浅水抬升 1 级。", true
	case "wave_skill":
		return "水流 (1)", "消耗 1 次行动施放水流：选择目标后决定推远/拉近/直击。", true
	}
	return "", "", false
}

// previewMoveCollapses reports whether hovering a move candidate would drop
// the moving piece's origin tile.
func previewMoveCollapses(pv *PreviewOverlay, st *core.BattleState) bool {
	if pv == nil || st == nil || pv.Action.Type != core.ActionMove {
		return false
	}
	p := st.PieceByID(pv.Action.PieceID)
	if p == nil {
		return false
	}
	for _, ev := range pv.Events {
		if ev.Type == core.EvtTerrainDrop && ev.Pos == p.Pos {
			return true
		}
	}
	return false
}

func (c *battleController) tooltip(st *core.BattleState) (title, desc string, ok bool) {
	if c.anim != nil || c.pause {
		return "", "", false
	}
	// Contextual action-button help takes priority while hovering the button.
	if b, has := c.buttonAt(c.g.mx, c.g.my); has {
		if t, d, ok := modeButtonTooltip(b.id); ok {
			return t, d, true
		}
	}
	// Hover relic > scroll > enemy/piece > preview note > header.
	if c.hoverRelic != "" {
		d := relic.MustRelic(c.hoverRelic)
		return d.Name, d.Category.Label() + " · " + d.Desc, true
	}
	if c.hoverScroll >= 0 && c.host.AllowScrolls() && c.hoverScroll < len(st.Scrolls) {
		d := relic.MustScroll(st.Scrolls[c.hoverScroll])
		return d.Name + "（点击施放）", d.Desc, true
	}
	if c.hoverPieceID != 0 {
		if p := st.PieceByID(c.hoverPieceID); p != nil && p.Alive {
			title = pieceDisplayName(*p)
			desc = pieceDisplayDesc(*p)
			if p.Armor > 0 {
				desc = fmt.Sprintf("护盾 %d/%d。", p.Armor, p.MaxArmor) + desc
			}
			if ins := st.IntentsFor(p.ID); len(ins) > 0 {
				var strs []string
				for _, in := range ins {
					strs = append(strs, fmt.Sprintf("#%d %s", in.Seq, intentSummary(in)))
				}
				desc += " 意图：" + strings.Join(strs, "；")
			}
			if len(p.Sigils) > 0 {
				var names []string
				for _, s := range p.Sigils {
					names = append(names, relic.MustSigil(s).Name)
				}
				desc += " 刻印：" + strings.Join(names, "、") + "。"
			}
			return title, desc, true
		}
	}
	if previewMoveCollapses(c.preview, st) {
		return "移动预览", "离开后，起点地块会降 1 级。", true
	}
	return "", "", false
}

func pieceDisplayName(p core.Piece) string {
	if p.Kind == core.PieceVortex || p.Kind == core.PiecePincer || p.Kind == core.PieceEye {
		if d, ok := enemy.LookupBoss(p.Kind); ok {
			return d.Name
		}
	}
	if d, ok := enemy.LookupUnit(p.Kind); ok {
		return d.Name
	}
	switch p.Kind {
	case core.PieceAnchor:
		return "锚卫"
	case core.PieceRam:
		return "撞角"
	case core.PieceSkip:
		return "跃迁"
	case core.PieceWave:
		return "汐师"
	}
	return "棋子"
}

func pieceDisplayDesc(p core.Piece) string {
	if p.Kind.IsBoss() {
		if d, ok := enemy.LookupBoss(p.Kind); ok {
			return d.Desc
		}
	}
	if d, ok := enemy.LookupUnit(p.Kind); ok {
		return d.Desc
	}
	switch p.Kind {
	case core.PieceAnchor:
		return "【二选一】十字走 1 格或筑高相邻空地，耗 1 行动。离开起点降 1 级。重甲挡 1 次非潮汐致命伤，不防潮汐。"
	case core.PieceRam:
		return "【移动+推挤】十字走 1–2 格，耗 1 行动；落点旁可推敌 1 格。离开起点降 1 级。"
	case core.PieceSkip:
		return "【移动】斜走 1 格或直跳 2 格，耗 1 行动。直跳可越过 1 格；落点须为空陆地，仅离开的起点降 1 级。"
	case core.PieceWave:
		return "【二选一】十字走 1 格，或施放水流，耗 1 行动。水流推远/拉近首个目标并使其原格降 1 级；离开起点也降 1 级。"
	}
	return ""
}

func intentSummary(in core.Intent) string {
	switch in.Kind {
	case core.IntentPush:
		return fmt.Sprintf("向%s推挤 %d 格", dirName(in.Dir), maxInt(1, in.Amount))
	case core.IntentMovePush:
		if in.Note == "move" {
			return "移动"
		}
		return fmt.Sprintf("移动后向%s推挤 %d 格", dirName(in.Dir), maxInt(1, in.Amount))
	case core.IntentLeapPush:
		if in.Note == "move" {
			return "跃迁换位"
		}
		return fmt.Sprintf("跃迁后向%s推挤 %d 格", dirName(in.Dir), maxInt(1, in.Amount))
	case core.IntentRowSweep:
		return fmt.Sprintf("横扫整行并向%s推挤 1 格", dirName(in.Dir))
	case core.IntentSlam:
		return fmt.Sprintf("砸裂 %d 格平地", len(in.Cells))
	case core.IntentVortexPull:
		return "向心拉拽全场 1 格"
	case core.IntentSummon:
		return "召唤 1 名藤壶炮手"
	}
	return "未知意图"
}

func dirName(d core.Pos) string {
	switch d {
	case core.DirUp:
		return "上"
	case core.DirDown:
		return "下"
	case core.DirLeft:
		return "左"
	case core.DirRight:
		return "右"
	}
	return "?"
}

func (c *battleController) drawLeftPanel(dst *ebiten.Image, st *core.BattleState) {
	a := c.g.assets
	vg.FillRect(dst, 0, 0, 148, LogicalH, ColDeepDark, false)
	vg.FillRect(dst, 147, 0, 1, LogicalH, alpha(ColMuted, 0.25), false)

	if c.host.PanelMode() != "run" {
		c.drawSimpleLeftPanel(dst, st)
		return
	}
	// Hull.
	a.DrawText(dst, "船壳", 10, 7, 12, ColMuted, 0)
	a.DrawText(dst, fmt.Sprintf("%d/%d", st.Hull, st.HullMax), 138, 7, 12, ColCream, 2)
	for i := 0; i < st.HullMax && i < 6; i++ {
		al := 0.28
		if float64(i) < float64(st.Hull) {
			al = 1
		}
		a.DrawAssetAlpha(dst, "ui/hull.png", 20+float64(i)*23, 30, 22, 1, 0, al)
	}
	// Tide panel.
	drawPanelSoft(dst, Rect{X: 8, Y: 44, W: 132, H: 60}, alpha(ColPanel, 0.85), alpha(ColPanelLight, 0.9))
	a.DrawText(dst, "潮汐", 14, 49, 12, ColMuted, 0)
	pipsX := 52.0
	for i := 0; i < 3; i++ {
		clr := alpha(ColDim, 0.55)
		if i < st.TideLevel {
			clr = ColAqua
		}
		vg.FillCircle(dst, float32(pipsX+float64(i)*14), 55, 4.5, clr, true)
		if i >= st.TideLevel {
			vg.StrokeCircle(dst, float32(pipsX+float64(i)*14), 55, 4.5, 1.3, alpha(ColAqua, 0.65), true)
		}
	}
	if st.TideMode == core.TideEyeSides {
		side := ((st.TideCycle % 4) + 4) % 4
		a.DrawText(dst, fmt.Sprintf("下次沉没：%s半场", core.TideSideNames[side]), 14, 67, 12, ColCream, 0)
	} else {
		a.DrawText(dst, fmt.Sprintf("Lv.%d  ·  %d 回合后", st.TideLevel, core.RoundsUntilTide(st)), 14, 67, 12, ColCream, 0)
	}
	warn := core.WarningCells(st)
	if len(warn) > 0 {
		blink := 0.65 + 0.35*math.Sin(c.time*7)
		a.DrawText(dst, "※ 本回合结束涨潮！", 14, 84, 12, alpha(ColAqua, float32(blink)), 0)
	} else {
		a.DrawText(dst, "涨潮将吞没蓝框地块", 14, 84, 12, ColMuted, 0)
	}

	// Actions.
	a.DrawText(dst, "行动", 10, 111, 12, ColMuted, 0)
	a.DrawText(dst, fmt.Sprintf("%d/%d", st.ActionsUsed, st.ActionsLimit), 138, 111, 12, ColCream, 2)
	barW := 128.0
	drawBar(dst, Rect{X: 10, Y: 129, W: barW, H: 7}, float64(st.ActionsUsed)/float64(maxInt(1, st.ActionsLimit)), ColGold, ColDeepDark)
	if st.ResetTokens > 0 {
		a.DrawText(dst, fmt.Sprintf("含 %d 个行动重置", st.ResetTokens), 10, 140, 12, ColGold, 0)
	}

	// Relics.
	a.DrawText(dst, "遗物", 10, 150, 12, ColMuted, 0)
	a.DrawText(dst, fmt.Sprintf("%d", len(st.Relics)), 138, 150, 12, ColMuted, 2)
	if len(st.Relics) == 0 {
		a.DrawText(dst, "尚无遗物", 10, 180, 12, alpha(ColMuted, 0.8), 0)
	}
	shown := len(st.Relics)
	if shown > 12 {
		shown = 11
	}
	for i := 0; i < shown; i++ {
		d := relic.MustRelic(st.Relics[i])
		r := relicRect(i)
		if c.hoverRelic == st.Relics[i] {
			drawPanelSoft(dst, r, alpha(ColPanelHi, 0.9), alpha(ColGold, 0.9))
		} else {
			drawPanelSoft(dst, r, alpha(ColPanel, 0.55), alpha(ColPanelLight, 0.45))
		}
		a.DrawAsset(dst, d.Icon, r.X+r.W/2, r.Y+r.H/2, 23)
	}
	if len(st.Relics) > 12 {
		r := relicRect(11)
		drawPanelSoft(dst, r, alpha(ColPanel, 0.55), alpha(ColPanelLight, 0.45))
		a.DrawText(dst, fmt.Sprintf("+%d", len(st.Relics)-11), r.X+r.W/2, r.Y+6, 12, ColCream, 1)
	}

	// Scrolls.
	a.DrawText(dst, "潮汐术卷轴", 10, 251, 12, ColMuted, 0)
	if c.host.AllowScrolls() {
		c.drawScrollSlotRow(dst, a, st)
		a.DrawText(dst, "点卷轴施放，不占行动", 10, 311, 12, alpha(ColMuted, 0.9), 0)
	} else {
		a.DrawText(dst, "残局不携带卷轴/遗物", 10, 272, 12, alpha(ColMuted, 0.75), 0)
	}
	a.DrawText(dst, "1-4 选子 · 悬停预览", 10, 332, 12, alpha(ColMuted, 0.8), 0)
}

// drawScrollSlotRow renders the two shared scroll slots and their hover/active
// state. Tutorial sandboxes with a scroll use the same row in the simple panel.
func (c *battleController) drawScrollSlotRow(dst *ebiten.Image, a *Assets, st *core.BattleState) {
	for i := 0; i < 2; i++ {
		r := scrollSlotRect(i)
		active := c.activeScroll != "" && i < len(st.Scrolls) && st.Scrolls[i] == c.activeScroll && c.mode >= ModeScrollRaise
		if i < len(st.Scrolls) {
			d := relic.MustScroll(st.Scrolls[i])
			fill := alpha(ColPanel, 0.9)
			border := alpha(ColPanelLight, 0.9)
			if active {
				border = ColGold
				fill = alpha(ColPanelHi, 0.95)
			} else if c.hoverScroll == i {
				border = ColCream
				fill = alpha(ColPanelHi, 0.9)
			}
			drawPanelSoft(dst, r, fill, border)
			a.DrawAsset(dst, d.Icon, r.X+r.W/2, r.Y+r.H/2, 32)
		} else {
			drawPanelSoft(dst, r, alpha(ColPanel, 0.4), alpha(ColDim, 0.55))
			a.DrawText(dst, "+", r.X+r.W/2, r.Y+9, 12, alpha(ColMuted, 0.7), 1)
		}
	}
}

func (c *battleController) drawSimpleLeftPanel(dst *ebiten.Image, st *core.BattleState) {
	a := c.g.assets
	puzzleMode := c.host.PanelMode() == "puzzle"
	title := "每日残局"
	sub := ""
	if c.host.PanelMode() == "tutorial" {
		title = "1 分钟上手"
		sub = "按提示完成迷你残局"
	} else {
		sub = "一回合最多 2 步"
	}
	a.DrawText(dst, title, 10, 8, 12, ColGold, 0)
	if sub != "" {
		a.DrawText(dst, sub, 10, 26, 12, ColMuted, 0)
	}
	drawPanelSoft(dst, Rect{X: 8, Y: 46, W: 132, H: 60}, alpha(ColPanel, 0.85), alpha(ColPanelLight, 0.9))
	a.DrawText(dst, "行动步数", 14, 51, 12, ColMuted, 0)
	for i := 0; i < st.ActionsLimit; i++ {
		clr := alpha(ColDim, 0.6)
		if i < st.ActionsUsed {
			clr = ColGold
		}
		vg.FillCircle(dst, float32(22+float64(i)*16), 75, 5, clr, true)
		vg.StrokeCircle(dst, float32(22+float64(i)*16), 75, 5, 1.2, alpha(ColGold, 0.8), true)
	}
	a.DrawText(dst, fmt.Sprintf("已用 %d/%d 步", st.ActionsUsed, st.ActionsLimit), 66, 69, 12, ColCream, 0)

	if puzzleMode && c.dailyNav != nil {
		nav := c.dailyNav
		// Target card.
		drawPanelSoft(dst, Rect{X: 8, Y: 112, W: 132, H: 92}, alpha(ColPanel, 0.85), alpha(ColPanelLight, 0.9))
		a.DrawText(dst, "标星目标", 14, 117, 12, ColMuted, 0)
		targetText := "击沉 ★ 目标"
		if th, ok := c.host.(interface{ TargetID() int }); ok {
			if p := st.PieceByID(th.TargetID()); p != nil {
				targetText = "★ " + pieceDisplayName(*p)
				if p.Armor > 0 {
					targetText += fmt.Sprintf(" · 盾%d", p.Armor)
				}
			}
		}
		a.DrawText(dst, targetText, 14, 135, 12, ColGold, 0)
		a.DrawParagraph(dst, "步数用尽前让它落水，即通关。", 14, 155, 120, 12, 15, ColCream)
		// Date navigation row (buttons themselves are drawn with all uiButtons).
		a.DrawText(dst, nav.Date, 74, 217, 12, ColCream, 1)
		status := "未通关"
		col := ColMuted
		if nav.Cleared {
			status = "● 已通关"
			col = ColGreen
		}
		a.DrawText(dst, status, 74, 238, 12, col, 1)
		a.DrawText(dst, "历史日期 ←/→", 74, 262, 12, alpha(ColMuted, 0.85), 1)
		a.DrawText(dst, "标星目标落水即通关", 74, 282, 12, alpha(ColMuted, 0.85), 1)
		return
	}
	// Tutorial target card: level header plus a one-line nudge (full hint is
	// shown in the wide top strip above the board).
	drawPanelSoft(dst, Rect{X: 8, Y: 112, W: 132, H: 120}, alpha(ColPanel, 0.85), alpha(ColPanelLight, 0.9))
	a.DrawText(dst, "本关目标", 14, 117, 12, ColMuted, 0)
	head := c.host.Header()
	if i := strings.IndexByte(head, '\n'); i >= 0 {
		head = head[:i]
	}
	if lh, ok := c.host.(interface{ LeftHeader() string }); ok {
		if s := lh.LeftHeader(); s != "" {
			head = s
		}
	}
	hh := a.DrawParagraph(dst, head, 14, 137, 120, 12, 15, ColGold)
	ny := 137 + hh + 6
	if ny < 180 {
		a.DrawParagraph(dst, "按上方提示\n完成本关。", 14, ny, 120, 12, 15, ColCream)
	}
	if c.host.AllowScrolls() {
		a.DrawText(dst, "潮汐术卷轴", 10, 251, 12, ColMuted, 0)
		c.drawScrollSlotRow(dst, a, st)
		a.DrawText(dst, "点卷轴施放，不占行动", 10, 311, 12, alpha(ColMuted, 0.9), 0)
	}
	a.DrawText(dst, "Z 撤销 · Esc 退出", 10, 332, 12, alpha(ColMuted, 0.8), 0)
}

func (c *battleController) drawRightPanel(dst *ebiten.Image, st *core.BattleState) {
	a := c.g.assets
	vg.FillRect(dst, 548, 0, 92, LogicalH, ColDeepDark, false)
	vg.FillRect(dst, 548, 0, 1, LogicalH, alpha(ColMuted, 0.25), false)

	for _, b := range c.buttons {
		switch b.id {
		case "top_pause":
			hover := b.rect.Contains(c.g.mx, c.g.my)
			fill := alpha(ColDeepDark, 0.72)
			border := alpha(ColMuted, 0.25)
			if hover {
				fill = ColPanelHi
				border = ColCream
			}
			vg.FillRect(dst, b.rect.X, b.rect.Y, b.rect.W, b.rect.H, fill, false)
			vg.StrokeRect(dst, b.rect.X+1, b.rect.Y+1, b.rect.W-2, b.rect.H-2, 2, border, false)
			barCol := ColCream
			vg.FillRect(dst, b.rect.X+12, b.rect.Y+8, 4, b.rect.H-16, barCol, false)
			vg.FillRect(dst, b.rect.X+19, b.rect.Y+8, 4, b.rect.H-16, barCol, false)
		case "top_mute":
			hover := b.rect.Contains(c.g.mx, c.g.my)
			asset := "ui/sound_on.png"
			if c.g.save.Settings.Muted {
				asset = "ui/sound_off.png"
			}
			drawIconButton(a, dst, b.rect, asset, hover, false)
		default:
			hover := b.rect.Contains(c.g.mx, c.g.my)
			drawButton(a, dst, b.rect, b.label, b.style, hover, b.active, b.enabled)
		}
	}

	// Key hints tailored to the host mode.
	x := 553.0
	var hints []string
	switch c.host.PanelMode() {
	case "puzzle":
		hints = []string{"1-4 选子", "Z/右键 撤销", "点高亮格行动", "Esc 取消/退出"}
	case "tutorial":
		// Keep the full shortcut list; Z/Esc are also repeated on the left rail.
		hints = []string{"1-4 选子", "Z/右键 撤销", "Tab 切换模式", "Space 结束", "Esc 取消/退出"}
	default:
		hints = []string{"1-4 选子", "Z/右键 撤销", "Tab 切换模式", "Esc 取消/暂停"}
	}
	for i, h := range hints {
		a.DrawText(dst, h, x, 40+float64(i)*13, 12, alpha(ColMuted, 0.9), 0)
	}
	// Mode instruction, or a contextual idle tip. The rail is only 82px wide,
	// so copy is authored as explicit short lines instead of free wrapping.
	if lines := c.modeLabelLines(); len(lines) > 0 {
		if len(lines) > 2 {
			lines = lines[:2]
		}
		for i, ln := range lines {
			a.DrawText(dst, ln, x, 105+float64(i)*13, 12, ColGold, 0)
		}
	} else {
		lines := c.idleTipLines(st)
		if len(lines) > 5 {
			lines = lines[:5]
		}
		for i, ln := range lines {
			a.DrawText(dst, ln, x, 105+float64(i)*14, 12, alpha(ColMuted, 0.9), 0)
		}
	}
	// Turn banner only for real run battles (puzzles/tutorials don't track rounds in the same way).
	if c.host.PanelMode() == "run" && c.mode == ModeIdle && len(c.buttons) <= 4 {
		a.DrawText(dst, fmt.Sprintf("回合 %d", st.Round), x, 278, 12, alpha(ColMuted, 0.85), 0)
	}
}

// idleTipLines returns curated short lines for the 82px-wide right rail. The
// run tips follow the current action state instead of freezing at "行动 1 次".
func (c *battleController) idleTipLines(st *core.BattleState) []string {
	switch c.host.PanelMode() {
	case "run":
		return runIdleTips(st, core.LegalActions(st, c.host.Rules()))
	case "puzzle":
		return []string{"最多 2 步", "让 ★ 落水"}
	case "tutorial":
		// The left rail/top strip already carry the level goal; avoid repeating it.
		return nil
	}
	return nil
}

func runIdleTips(st *core.BattleState, legal []core.Action) []string {
	canPiece, canEnd, canScroll := false, false, false
	for _, a := range legal {
		switch {
		case a.Type == core.ActionEndTurn:
			canEnd = true
		case a.Type >= core.ActionScrollRaise:
			canScroll = true
		default:
			canPiece = true
		}
	}
	remaining := st.ActionsLimit - st.ActionsUsed
	switch {
	case remaining > 0 && canPiece && st.ActionsUsed == 0:
		return []string{"每子限 1 次", "点棋子行动", "行动后可结束"}
	case remaining > 0 && canPiece:
		return []string{"可再动 1 子", "或按 Space", "结束回合"}
	case canScroll && !canPiece:
		return []string{"可用卷轴", "或按 Space", "结束回合"}
	case canEnd && remaining > 0:
		return []string{"无棋子可动", "或按 Space", "结束回合"}
	case canEnd:
		return []string{"行动已用尽", "按 Space", "结束回合"}
	default:
		return []string{"等待行动", "结束回合"}
	}
}

// modeLinesFor returns curated two-line mode copy for the right rail.
func modeLinesFor(mode uiMode, kind core.PieceKind, anchorRaise, waveSkill bool) []string {
	switch mode {
	case ModePiece:
		switch kind {
		case core.PieceAnchor:
			if anchorRaise {
				return []string{"筑高：选", "相邻空地"}
			}
			return []string{"移动：选", "高亮落点"}
		case core.PieceWave:
			if waveSkill {
				return []string{"水流：选", "首个目标"}
			}
			return []string{"移动，或", "用水流"}
		case core.PieceRam:
			return []string{"移动 1–2 格", "可推挤"}
		default:
			return []string{"斜走 1 格", "或跳 2 格"}
		}
	case ModeRamPush:
		return []string{"选推挤目标", "或跳过"}
	case ModeWaveDir:
		return []string{"选推远、", "拉近或直击"}
	case ModeRaiseExtra:
		return []string{"选额外格", "后确认"}
	case ModeScrollRaise:
		return []string{"选 1 格", "空深水"}
	case ModeScrollSwap1:
		return []string{"选第 1 枚", "棋子"}
	case ModeScrollSwap2:
		return []string{"选第 2 枚", "棋子"}
	case ModeScrollEbb:
		return []string{"确认施放", "退潮令"}
	case ModeScrollQuake:
		return []string{"指向行列", "后选方向"}
	}
	return nil
}

func (c *battleController) modeLabelLines() []string {
	if c.mode == ModeIdle {
		return nil
	}
	var kind core.PieceKind
	if c.mode == ModePiece {
		p := c.host.State().PieceByID(c.selectedID)
		if p == nil {
			return nil
		}
		kind = p.Kind
	}
	return modeLinesFor(c.mode, kind, c.anchorRaiseMode, c.waveSkillMode)
}

func (c *battleController) drawPause(dst *ebiten.Image) {
	a := c.g.assets
	vg.FillRect(dst, 0, 0, LogicalW, LogicalH, alpha(ColBlack, 0.72), false)
	r := Rect{X: 200, Y: 78, W: 240, H: 230}
	drawPanel(dst, r, ColPanel, ColPanelLight)
	a.DrawText(dst, "暂停", 320, 90, 24, ColGold, 1)
	a.DrawText(dst, fmt.Sprintf("回合 %d · 进度已在本动作后自动保存", c.host.State().Round), 320, 118, 12, ColMuted, 1)
	items := c.pauseItems()
	for i, it := range items {
		pr := c.pauseRect(i)
		hover := c.pauseHover == i || c.pauseSel == i
		style := it.style
		if i == 1 {
			style = StyleTab
		}
		drawButton(a, dst, pr, it.label, style, hover, c.pauseSel == i, true)
	}
	a.DrawText(dst, "↑↓ 选择 · Enter 确认 · Esc 继续", 320, 288, 12, ColMuted, 1)
}
