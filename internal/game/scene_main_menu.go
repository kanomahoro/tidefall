package game

import (
	"fmt"
	"image/color"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"tidefall/internal/core"
	"tidefall/internal/game/vg"
	"tidefall/internal/puzzle"
	"tidefall/internal/run"
)

// Version is shown in the main-menu footer; bump alongside release builds.
const Version = "v1.0.0"

type menuItem struct {
	label  string
	sub    string
	rect   Rect
	accent bool
	done   bool
	action func()
}

type mainMenuScene struct {
	g        *Game
	items    []menuItem
	sel      int
	hover    int
	time     float64
	muteRect Rect
}

func newMainMenuScene(g *Game) *mainMenuScene {
	s := &mainMenuScene{g: g, hover: -1}
	s.rebuild()
	return s
}

func (s *mainMenuScene) Enter(g *Game) {
	if g.audio != nil {
		g.audio.PlayBGM(bgmTheme)
	}
	s.rebuild()
}

func (s *mainMenuScene) rebuild() {
	g := s.g
	var items []menuItem
	if g.hasRun && g.run != nil {
		sub := fmt.Sprintf("第 %d 幕 · %s · 船壳 %d/%d", g.run.Act, run.ActTitle(g.run.Act), g.run.Hull, g.run.HullMax)
		if g.run.Cycle > 0 {
			sub = fmt.Sprintf("无尽第%d轮 · %s · 船壳 %d/%d", g.run.Cycle, run.ActTitle(g.run.Act), g.run.Hull, g.run.HullMax)
		}
		if g.run.Phase == run.PhaseRunVictory {
			sub = "航程完成 · 查看结算"
		}
		items = append(items, menuItem{label: "继续航程", sub: sub, accent: true, action: func() { g.continueRun() }})
	}
	items = append(items, menuItem{label: "开始航程", sub: "出发选舰队 · 三幕十二战", action: func() {
		if g.run != nil {
			g.run.BankShells(g.save)
			g.persistSave()
			g.clearRun()
		}
		g.toFleetSelect()
	}})
	date := g.dateFlag
	if date == "" {
		date = puzzle.Today(time.Now())
	}
	dsub := "离线每日残局 · " + date
	cleared := g.save.HasDailyCleared(date)
	if cleared {
		dsub += " 已通关"
	}
	items = append(items, menuItem{label: "每日残局", sub: dsub, done: cleared, action: func() {
		g.SetScene(newDailyScene(g, date))
	}})
	items = append(items, menuItem{label: "玩法速览", sub: "3 关互动教程 · 1 分钟上手", action: func() {
		done := func() { g.toMainMenu() }
		g.SetScene(newTutorialScene(g, done))
	}})
	items = append(items, menuItem{label: "图鉴 / 解锁", sub: "遗物、敌人、舰队与进阶", action: func() {
		g.SetScene(newCodexScene(g))
	}})
	items = append(items, menuItem{label: "设置", sub: "音量 · 全屏 · 清空存档", action: func() {
		g.openSettings(func() { g.toMainMenu() })
	}})
	items = append(items, menuItem{label: "退出", sub: "保存设置并离开", action: func() {
		_ = g.store.SaveSave(g.save)
		if g.audio != nil {
			g.audio.StopBGM()
		}
		g.quitRequested = true
	}})
	y := 92.0
	for i := range items {
		items[i].rect = Rect{X: 14, Y: y, W: 212, H: 32}
		y += 34
	}
	s.items = items
	if s.sel >= len(items) {
		s.sel = 0
	}
}

func (s *mainMenuScene) Update(g *Game, dt float64) {
	s.time += dt
	s.hover = -1
	if s.muteRect.Contains(g.mx, g.my) {
		s.hover = -2
	} else {
		for i, it := range s.items {
			if it.rect.Contains(g.mx, g.my) {
				s.hover = i
				break
			}
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyArrowUp) {
		if s.sel > 0 {
			s.sel--
		} else {
			s.sel = len(s.items) - 1
		}
		g.audio.PlaySfx("ui_click")
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyArrowDown) {
		s.sel = (s.sel + 1) % len(s.items)
		g.audio.PlaySfx("ui_click")
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeySpace) {
		if s.sel >= 0 && s.sel < len(s.items) {
			g.audio.PlaySfx("ui_click")
			s.items[s.sel].action()
			return
		}
	}
	if g.mouseLeftJust {
		if s.muteRect.Contains(g.mx, g.my) {
			g.ToggleMute()
			return
		}
		if s.hover >= 0 && s.hover < len(s.items) {
			s.sel = s.hover
			g.audio.PlaySfx("ui_click")
			s.items[s.hover].action()
		}
	}
}

func (s *mainMenuScene) Draw(g *Game, dst *ebiten.Image) {
	a := g.assets
	// Sea backdrop with the living island on the right (unoccupied 6x6
	// diorama breathing in real time).
	drawBackdrop(dst, a, "keyart/menu_bg_640x360.png", 0, 0, LogicalW, LogicalH, ColDeep)
	if g.scratch != nil {
		g.scratch.Clear()
		board := baseIslandBoard()
		BoardRenderer{}.Draw(g.scratch, a, BoardUI{Board: board, Idle: true, Time: s.time})
		op := &ebiten.DrawImageOptions{}
		breathe := 1 + 0.008*(0.5+0.5*sinf(s.time*0.6))
		op.GeoM.Translate(-348, -180)
		op.GeoM.Scale(breathe, breathe)
		op.GeoM.Translate(440, 186)
		dst.DrawImage(g.scratch, op)
	}
	// Gentle ripples around the island.
	for i := 0; i < 6; i++ {
		ph := s.time*0.5 + float64(i)*1.1
		y := 120 + float64(i)*33 + 4*sinf(ph)
		x := 286 + 26*cosf(ph*0.8+float64(i))
		w := 34 + 10*sinf(ph*1.3)
		vg.StrokeLine(dst, float32(x), float32(y), float32(x+w), float32(y), 1, alpha(ColAqua, 0.10), true)
	}
	// Left menu panel.
	vg.FillRect(dst, 0, 0, 240, LogicalH, alpha(ColDeepDark, 0.84), false)
	vg.FillRect(dst, 239, 0, 1, LogicalH, alpha(ColMuted, 0.25), false)
	// Title block.
	a.DrawTextShadowed(dst, "潮汐弈", 136, 18, 24, ColCream, 1)
	a.DrawText(dst, "T I D E F A L L", 136, 50, 12, ColGold, 1)
	a.DrawText(dst, "每一步离开，脚下岛屿都会沉没", 136, 68, 12, ColMuted, 1)

	for i, it := range s.items {
		selected := i == s.sel
		hovered := i == s.hover
		r := it.rect
		fill := alpha(ColPanel, 0.88)
		border := alpha(ColPanelLight, 0.65)
		if it.accent {
			fill = mustHex("#1D4560")
			border = alpha(ColGold, 0.75)
		}
		if selected || hovered {
			fill = brighten(fill, 20)
			border = ColGold
		}
		drawPanelSoft(dst, r, fill, border)
		prefix := "  "
		if selected {
			prefix = "▸ "
		}
		lblCol := ColCream
		if it.accent {
			lblCol = ColGold
		}
		a.DrawText(dst, prefix+it.label, r.X+8, r.Y+1, 12, lblCol, 0)
		a.DrawText(dst, clipToWidth(a, it.sub, r.W-24), r.X+24, r.Y+14, 12, ColMuted, 0)
		if it.done {
			// Vector check mark for a cleared daily puzzle (font lacks ✓).
			cx, cy := r.Right()-14, r.Y+9
			vg.StrokeLine(dst, cx-4, cy, cx-1, cy+3, 2, ColGreen, true)
			vg.StrokeLine(dst, cx-1, cy+3, cx+4, cy-4, 2, ColGreen, true)
		}
		if it.accent && selected {
			pulse := 0.5 + 0.5*sinf(s.time*5)
			vg.StrokeRect(dst, float32(r.X)+1, float32(r.Y)+1, float32(r.W)-2, float32(r.H)-2, 2, alpha(ColGold, float32(0.5+0.5*pulse)), false)
		}
	}

	// Top-right shells and mute.
	shells := fmtShells(g.save.Shells)
	pill := Rect{X: 496, Y: 8, W: 100, H: 28}
	drawPanelSoft(dst, pill, alpha(ColDeepDark, 0.72), alpha(ColMuted, 0.22))
	a.DrawAsset(dst, "ui/tide_shell.png", pill.X+16, pill.Y+14, 22)
	a.DrawText(dst, shells, pill.X+32, pill.Y+7, 12, ColCream, 0)
	s.muteRect = Rect{X: 602, Y: 8, W: 28, H: 28}
	asset := "ui/sound_on.png"
	if g.save.Settings.Muted {
		asset = "ui/sound_off.png"
	}
	drawIconButton(a, dst, s.muteRect, asset, s.hover == -2, false)

	// Footer (bottom-left, under the title/menu panel).
	a.DrawText(dst, Version+" · F11 全屏", 14, 342, 12, alpha(ColMuted, 0.8), 0)
}

func fmtShells(n int) string { return itoa(n) }

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func sinf(x float64) float64 { return float64(sin(x)) }
func cosf(x float64) float64 { return float64(cos(x)) }

// DrawSparkle is a small helper used by several menu scenes for animated stars.
func DrawSparkle(dst *ebiten.Image, x, y, r float64, clr color.Color) {
	vg.StrokeLine(dst, float32(x-r), float32(y), float32(x+r), float32(y), 1.5, clr, true)
	vg.StrokeLine(dst, float32(x), float32(y-r), float32(x), float32(y+r), 1.5, clr, true)
}

// baseIslandBoard returns the canonical 6x6 island layout for the menu diorama.
func baseIslandBoard() [core.BoardSize][core.BoardSize]core.Terrain {
	var b [core.BoardSize][core.BoardSize]core.Terrain
	for r := 0; r < core.BoardSize; r++ {
		for c := 0; c < core.BoardSize; c++ {
			b[r][c] = core.Land
		}
	}
	for _, p := range []core.Pos{{R: 0, C: 0}, {R: 0, C: 5}, {R: 5, C: 0}, {R: 5, C: 5}} {
		b[p.R][p.C] = core.Water
	}
	for r := 2; r <= 3; r++ {
		for c := 2; c <= 3; c++ {
			b[r][c] = core.High
		}
	}
	return b
}
