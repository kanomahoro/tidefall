package game

import (
	"fmt"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"tidefall/internal/game/vg"

	"tidefall/internal/relic"
	"tidefall/internal/run"
)

type fleetSelectScene struct {
	g        *Game
	fleets   []run.FleetDef
	selected int // fleet index, always an unlocked fleet
	asc      int
	tutorial bool
	time     float64
	msg      string
	msgT     float64
	hover    int // 0..3 fleet card, 10 asc-left, 11 asc-right, 12 unlock asc, 13 tutorial, 14 start, 15 back, 16 mute
}

func newFleetSelectScene(g *Game) *fleetSelectScene {
	s := &fleetSelectScene{g: g, fleets: run.FleetDefs(), hover: -1}
	// Default to the previously played unlocked fleet if any.
	if g.save != nil {
		for i, f := range s.fleets {
			if string(f.ID) == g.save.FirstFleet && g.save.HasFleet(f.ID) {
				s.selected = i
			}
		}
	}
	s.tutorial = !g.save.FirstFleetSelected()
	s.asc = 0
	return s
}

func (s *fleetSelectScene) Enter(g *Game) { g.audio.PlayBGM(bgmTheme) }

func (s *fleetSelectScene) toast(msg string) {
	s.msg = msg
	s.msgT = 2.4
}

func fleetCardRect(i int) Rect {
	return Rect{X: 12 + float64(i)*156, Y: 54, W: 148, H: 204}
}

func (s *fleetSelectScene) ascLeftRect() Rect  { return Rect{X: 120, Y: 278, W: 26, H: 24} }
func (s *fleetSelectScene) ascRightRect() Rect { return Rect{X: 188, Y: 278, W: 26, H: 24} }
func (s *fleetSelectScene) unlockAscRect() Rect {
	return Rect{X: 300, Y: 278, W: 168, H: 24}
}
func (s *fleetSelectScene) tutorialRect() Rect { return Rect{X: 12, Y: 323, W: 290, H: 22} }
func (s *fleetSelectScene) startRect() Rect    { return Rect{X: 474, Y: 320, W: 154, H: 32} }
func (s *fleetSelectScene) backRect() Rect     { return Rect{X: 8, Y: 6, W: 92, H: 24} }
func (s *fleetSelectScene) muteRect() Rect     { return Rect{X: 602, Y: 6, W: 28, H: 26} }

func (s *fleetSelectScene) Update(g *Game, dt float64) {
	s.time += dt
	if s.msgT > 0 {
		s.msgT -= dt
		if s.msgT <= 0 {
			s.msg = ""
		}
	}
	s.hover = -1
	if s.backRect().Contains(g.mx, g.my) {
		s.hover = 15
	} else if s.muteRect().Contains(g.mx, g.my) {
		s.hover = 16
	} else if s.tutorialRect().Contains(g.mx, g.my) {
		s.hover = 13
	} else if s.startRect().Contains(g.mx, g.my) {
		s.hover = 14
	} else if s.ascLeftRect().Contains(g.mx, g.my) {
		s.hover = 10
	} else if s.ascRightRect().Contains(g.mx, g.my) {
		s.hover = 11
	} else if s.unlockAscRect().Contains(g.mx, g.my) {
		s.hover = 12
	} else {
		for i := range s.fleets {
			if fleetCardRect(i).Contains(g.mx, g.my) {
				s.hover = i
				break
			}
		}
	}

	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		g.toMainMenu()
		return
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyArrowLeft) {
		s.cycleFleet(-1)
		g.audio.PlaySfx("ui_click")
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyArrowRight) {
		s.cycleFleet(1)
		g.audio.PlaySfx("ui_click")
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyT) {
		s.tutorial = !s.tutorial
		g.audio.PlaySfx("ui_click")
	}
	for i, key := range []ebiten.Key{ebiten.Key1, ebiten.Key2, ebiten.Key3, ebiten.Key4} {
		if inpututil.IsKeyJustPressed(key) && i < len(s.fleets) {
			s.clickFleet(i, g)
			// Keep the unlock toast visible for the rest of this frame's draw.
			break
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeySpace) {
		s.start(g)
		return
	}
	if !g.mouseLeftJust {
		return
	}
	switch {
	case s.hover == 15:
		g.audio.PlaySfx("ui_click")
		g.toMainMenu()
	case s.hover == 16:
		g.ToggleMute()
	case s.hover == 13:
		s.tutorial = !s.tutorial
		g.audio.PlaySfx("ui_click")
	case s.hover == 14:
		s.start(g)
	case s.hover == 10:
		s.changeAsc(-1, g)
	case s.hover == 11:
		s.changeAsc(1, g)
	case s.hover == 12:
		s.tryUnlockAsc(g)
	case s.hover >= 0 && s.hover < len(s.fleets):
		s.clickFleet(s.hover, g)
	}
}

func (s *fleetSelectScene) cycleFleet(delta int) {
	n := len(s.fleets)
	for step := 1; step <= n; step++ {
		i := (s.selected + delta*step%n + n) % n
		if s.g.save.HasFleet(s.fleets[i].ID) {
			s.selected = i
			return
		}
	}
}

func (s *fleetSelectScene) changeAsc(delta int, g *Game) {
	next := s.asc + delta
	if next < 0 || next > g.save.AscensionUnlocked {
		return
	}
	s.asc = next
	g.audio.PlaySfx("ui_click")
}

func (s *fleetSelectScene) tryUnlockAsc(g *Game) {
	if g.save.AscensionUnlocked >= 10 {
		s.toast("已解锁全部进阶难度")
		return
	}
	next := g.save.AscensionUnlocked + 1
	if err := g.save.UnlockNextAscension(); err != nil {
		s.toast(fmt.Sprintf("潮汐贝不足：解锁 A%d 需要 %d 枚", next, run.AscensionCost(next)))
		g.audio.PlaySfx("ui_click")
		return
	}
	s.asc = next
	g.persistSave()
	g.audio.PlaySfx("relic_pick")
	s.toast(fmt.Sprintf("已解锁进阶难度 A%d（%s）", next, run.AscensionLabel(next)))
}

func (s *fleetSelectScene) clickFleet(i int, g *Game) {
	f := s.fleets[i]
	if g.save.HasFleet(f.ID) {
		s.selected = i
		g.audio.PlaySfx("ui_click")
		return
	}
	if err := g.save.UnlockFleet(f.ID); err != nil {
		need := f.UnlockCost - g.save.Shells
		if need < 0 {
			need = 0
		}
		s.toast(fmt.Sprintf("解锁「%s」需要 %d 潮汐贝，还差 %d", f.Name, f.UnlockCost, need))
		g.audio.PlaySfx("ui_click")
		return
	}
	s.selected = i
	g.persistSave()
	g.audio.PlaySfx("relic_pick")
	s.toast(fmt.Sprintf("已解锁「%s」！", f.Name))
}

func (s *fleetSelectScene) start(g *Game) {
	f := s.fleets[s.selected]
	if !g.save.HasFleet(f.ID) {
		s.toast("请先解锁该舰队")
		return
	}
	seed := g.seedFlag
	if seed == 0 {
		seed = time.Now().UnixNano() & 0x7fffffffffffffff
		if seed == 0 {
			seed = 1
		}
	}
	r, err := run.StartRun(g.save, f.ID, s.asc, seed)
	if err != nil {
		s.toast("无法启航：" + err.Error())
		return
	}
	g.save.FirstFleet = string(f.ID)
	g.run = r
	g.hasRun = true
	g.persistRun()
	g.audio.PlaySfx("relic_pick")
	if s.tutorial {
		g.SetScene(newTutorialScene(g, func() { g.routeRun() }))
	} else {
		g.routeRun()
	}
}

func (s *fleetSelectScene) Draw(g *Game, dst *ebiten.Image) {
	a := g.assets
	drawBackdrop(dst, a, "keyart/map_bg_640x360.png", 0, 0, LogicalW, LogicalH, ColDeep)
	// Soft radial-like grid lines for depth.
	for i := 0; i < 8; i++ {
		x := float32(i * 96)
		vg.StrokeLine(dst, x, 0, x-80, LogicalH, 1, alpha(ColMuted, 0.04), false)
	}

	// Global top bar.
	backHover := s.hover == 15
	drawButton(a, dst, s.backRect(), "← 返回 Esc", StyleGhost, backHover, false, true)
	a.DrawText(dst, "出发选舰队 · 第 1 幕 浅滩礁群", 320, 8, 12, ColGold, 1)
	a.DrawText(dst, "每幕：3 场战斗 + 避风港/神龛 + Boss · 三幕共 12 战", 320, 26, 12, alpha(ColMuted, 0.9), 1)
	shells := Rect{X: 486, Y: 6, W: 110, H: 26}
	drawPanelSoft(dst, shells, alpha(ColDeepDark, 0.7), alpha(ColMuted, 0.22))
	a.DrawAsset(dst, "ui/tide_shell.png", shells.X+14, shells.Y+13, 20)
	a.DrawText(dst, fmtShells(g.save.Shells), shells.X+28, shells.Y+6, 12, ColCream, 0)
	asset := "ui/sound_on.png"
	if g.save.Settings.Muted {
		asset = "ui/sound_off.png"
	}
	drawIconButton(a, dst, s.muteRect(), asset, s.hover == 16, false)

	// Fleet cards.
	for i, f := range s.fleets {
		r := fleetCardRect(i)
		unlocked := g.save.HasFleet(f.ID)
		selected := i == s.selected && unlocked
		hovered := i == s.hover
		fill := cardPanelFill()
		border := alpha(ColPanelLight, 0.8)
		if !unlocked {
			fill = alpha(ColDeepDark, 0.9)
			border = alpha(ColDim, 0.45)
		}
		if hovered {
			fill = brighten(fill, 12)
			border = ColCream
		}
		if selected {
			fill = alpha(mustHex("#1E4762"), 0.92)
			border = ColGold
		}
		drawPanelSoft(dst, r, fill, border)
		if selected {
			vg.StrokeRect(dst, float32(r.X)+3, float32(r.Y)+3, float32(r.W)-6, float32(r.H)-6, 1.2, alpha(ColGold, 0.55), false)
		}
		nameCol := ColCream
		if selected {
			nameCol = ColGold
		}
		if !unlocked {
			nameCol = alpha(ColMuted, 0.9)
		}
		a.DrawText(dst, f.Name, r.X+10, r.Y+7, 12, nameCol, 0)
		a.DrawText(dst, f.Tagline, r.X+10, r.Y+23, 12, alpha(ColMuted, 0.9), 0)
		// Piece icons row.
		px := r.X + 14
		for j, fp := range f.Pieces {
			if j >= 4 {
				break
			}
			al := 1.0
			if !unlocked {
				al = 0.45
			}
			a.DrawAssetAlpha(dst, PieceAsset(string(fp.Kind)), px+float64(j)*31, r.Y+58, 30, 1, 0, al)
			if len(fp.Sigils) > 0 {
				vg.FillCircle(dst, float32(px+float64(j)*31+11), float32(r.Y+44), 3, ColGold, true)
			}
		}
		// Built-in trait line.
		trait := "无自带特性"
		if f.BuiltInRelic != "" {
			d := relic.MustRelic(f.BuiltInRelic)
			trait = "自带：" + d.Name
		} else if f.ID == run.FleetScholars {
			trait = "双汐师自带：斜流"
		} else if f.ID == run.FleetWatch {
			trait = "锚卫护盾 2 · 沉船余烬"
		}
		a.DrawText(dst, trait, r.X+10, r.Y+82, 12, ColGold, 0)
		descCol := ColCream
		if !unlocked {
			descCol = alpha(ColMuted, 0.85)
		}
		a.DrawParagraph(dst, f.Desc, r.X+10, r.Y+96, r.W-20, 12, 14, descCol)
		// Footer status.
		fy := r.Y + r.H - 28
		vg.FillRect(dst, float32(r.X)+8, float32(fy-6), float32(r.W)-16, 1, alpha(ColMuted, 0.25), false)
		if unlocked {
			if selected {
				a.DrawText(dst, "● 已选择", r.X+r.W/2, fy, 12, ColGold, 1)
			} else {
				a.DrawText(dst, "已解锁", r.X+r.W/2, fy, 12, ColMuted, 1)
			}
		} else {
			costCol := ColWarn
			if g.save.Shells >= f.UnlockCost {
				costCol = ColCream
			}
			a.DrawText(dst, fmt.Sprintf("未解锁 · %d 贝", f.UnlockCost), r.X+r.W/2, fy, 12, costCol, 1)
			a.DrawText(dst, "点击解锁", r.X+r.W/2, fy+14, 12, alpha(ColMuted, 0.85), 1)
		}
	}

	// Lower control band.
	drawPanelSoft(dst, Rect{X: 8, Y: 264, W: 624, H: 92}, alpha(ColDeepDark, 0.72), alpha(ColPanelLight, 0.65))
	// Ascension selector.
	a.DrawText(dst, "进阶难度", 16, 283, 12, ColMuted, 0)
	drawButton(a, dst, s.ascLeftRect(), "<", StyleSecondary, s.hover == 10, false, s.asc > 0)
	ascText := "A0 标准"
	if s.asc > 0 {
		ascText = fmt.Sprintf("A%d", s.asc)
	}
	a.DrawText(dst, ascText, 167, 283, 12, ColGold, 1)
	drawButton(a, dst, s.ascRightRect(), ">", StyleSecondary, s.hover == 11, false, s.asc < g.save.AscensionUnlocked)
	// Unlock next ascension.
	if g.save.AscensionUnlocked < 10 {
		next := g.save.AscensionUnlocked + 1
		cost := run.AscensionCost(next)
		enabled := g.save.Shells >= cost
		label := fmt.Sprintf("解锁 A%d（%d 贝）", next, cost)
		drawButton(a, dst, s.unlockAscRect(), label, StyleTab, s.hover == 12, false, enabled)
	} else {
		a.DrawText(dst, "已解锁 A1–A10 全部进阶", 308, 283, 12, ColGold, 0)
	}
	// Active ascension description (cumulative last rule highlighted).
	desc := "标准难度：无进阶修正。"
	if s.asc > 0 {
		desc = fmt.Sprintf("当前 A%d 累计效果：%s", s.asc, run.AscensionLabel(s.asc))
	}
	a.DrawParagraph(dst, desc, 16, 305, 590, 12, 13, alpha(ColCream, 0.9))

	// Tutorial checkbox.
	checked := s.tutorial
	box := Rect{X: 16, Y: 323, W: 14, H: 14}
	drawPanelSoft(dst, box, ColPanel, alpha(ColMuted, 0.9))
	if checked {
		vg.StrokeLine(dst, 19, 330, 22, 333, 2, ColGold, true)
		vg.StrokeLine(dst, 22, 333, 28, 325, 2, ColGold, true)
	}
	a.DrawText(dst, "1 分钟上手（3 关互动教程）", 36, 323, 12, ColCream, 0)
	a.DrawText(dst, "T 切换 · ←→ 选舰队 · Enter 启航", 16, 338, 12, alpha(ColMuted, 0.7), 0)

	// Start button.
	startHover := s.hover == 14
	drawButton(a, dst, s.startRect(), "启航 ▶", StylePrimary, startHover, false, true)
	if s.msg != "" && s.msgT > 0 {
		al := float32(clampF(s.msgT*2.5, 0, 1))
		w := a.TextWidth(s.msg, 12) + 24
		r := Rect{X: 320 - w/2, Y: 236, W: w, H: 22}
		drawPanelSoft(dst, r, alpha(ColBlack, 0.9*al), alpha(ColGold, 0.8*al))
		a.DrawText(dst, s.msg, 320, 240, 12, alpha(ColCream, al), 1)
	}
}
