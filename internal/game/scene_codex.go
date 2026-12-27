package game

import (
	"fmt"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"tidefall/internal/core"
	"tidefall/internal/enemy"
	"tidefall/internal/game/vg"
	"tidefall/internal/relic"
	"tidefall/internal/run"
)

type codexEntry struct {
	name   string
	sub    string
	desc   string
	icon   string
	accent bool
}

type codexScene struct {
	g         *Game
	returnTo  func()
	tab       int
	sel       [3]int
	hoverTab  int
	hoverEnt  int
	hoverBtn  int // fleet 0..3, 4 asc, 5 mute, 6 back
	unlockSel int // keyboard cursor on unlock tab: 0..3 fleet, 4 asc, -1 none
	backRect  Rect
	muteRect  Rect
	msg       string
	msgT      float64
}

func newCodexScene(g *Game) *codexScene {
	return &codexScene{
		g: g, returnTo: func() { g.toMainMenu() }, hoverTab: -1, hoverEnt: -1, hoverBtn: -1, unlockSel: -1,
		backRect: Rect{X: 8, Y: 6, W: 92, H: 24}, muteRect: Rect{X: 602, Y: 6, W: 28, H: 24},
	}
}

func (s *codexScene) Enter(g *Game) { g.audio.PlayBGM(bgmTheme) }

func (s *codexScene) tabRect(i int) Rect {
	return Rect{X: 10 + float64(i)*154, Y: 38, W: 148, H: 26}
}

func codexEntryRect(i int) Rect {
	return Rect{X: 10 + float64(i%3)*118, Y: 76 + float64(i/3)*48, W: 114, H: 44}
}

func codexFleetRect(i int) Rect {
	return Rect{X: 14 + float64(i)*152, Y: 78, W: 144, H: 146}
}

func codexFleetBtnRect(i int) Rect {
	r := codexFleetRect(i)
	return Rect{X: r.X + 8, Y: r.Y + 110, W: r.W - 16, H: 26}
}

func (s *codexScene) ascBtnRect() Rect { return Rect{X: 438, Y: 226, W: 178, H: 28} }

func (s *codexScene) entries(tab int) []codexEntry {
	switch tab {
	case 0:
		var out []codexEntry
		for _, d := range relic.RelicDefs() {
			base := "撞击"
			switch d.Category {
			case relic.CategoryControl:
				base = "控场"
			case relic.CategorySacrifice:
				base = "献祭"
			case relic.CategoryCurse:
				base = "诅咒"
			}
			sub := base + "·普通"
			if d.Curse {
				sub = "诅咒遗物"
			} else if d.Rarity == "rare" {
				sub = base + "·稀有"
			}
			out = append(out, codexEntry{name: d.Name, sub: sub, desc: d.Desc, icon: d.Icon, accent: d.Curse})
		}
		return out
	case 1:
		var out []codexEntry
		for _, d := range relic.SigilDefs() {
			sub := "刻印·通用"
			switch d.ID {
			case core.SigilDiagWave:
				sub = "刻印·汐师"
			case core.SigilPierce:
				sub = "刻印·撞角"
			case core.SigilEcho:
				sub = "刻印·锚卫"
			}
			out = append(out, codexEntry{name: d.Name, sub: sub, desc: d.Desc, icon: d.Icon})
		}
		for _, d := range relic.ScrollDefs() {
			out = append(out, codexEntry{name: d.Name, sub: "卷轴·一次性", desc: d.Desc, icon: d.Icon})
		}
		return out
	case 2:
		var out []codexEntry
		for _, d := range enemy.UnitDefs() {
			sub := "敌人"
			if d.Kind == core.PieceSeaMine {
				sub = "中立机关"
			}
			out = append(out, codexEntry{name: d.Name, sub: sub, desc: d.Desc, icon: d.Icon, accent: d.Kind == core.PieceSeaMine})
		}
		for _, d := range enemy.BossDefs() {
			out = append(out, codexEntry{name: d.Name, sub: fmt.Sprintf("首领·第%d幕", d.Act), desc: d.Desc, icon: d.Icon, accent: true})
		}
		return out
	}
	return nil
}

func (s *codexScene) clampSel() {
	ents := s.entries(s.tab)
	if len(ents) == 0 {
		return
	}
	if s.sel[s.tab] < 0 || s.sel[s.tab] >= len(ents) {
		s.sel[s.tab] = 0
	}
}

func (s *codexScene) toast(msg string) {
	s.msg = msg
	s.msgT = 2.6
}

func (s *codexScene) Update(g *Game, dt float64) {
	if s.msgT > 0 {
		s.msgT -= dt
		if s.msgT <= 0 {
			s.msg = ""
		}
	}
	s.hoverTab, s.hoverEnt, s.hoverBtn = -1, -1, -1
	if s.backRect.Contains(g.mx, g.my) {
		s.hoverBtn = 6
	} else if s.muteRect.Contains(g.mx, g.my) {
		s.hoverBtn = 5
	}
	for i := 0; i < 4; i++ {
		if s.tabRect(i).Contains(g.mx, g.my) {
			s.hoverTab = i
		}
	}
	if s.tab != 3 {
		for i := range s.entries(s.tab) {
			if codexEntryRect(i).Contains(g.mx, g.my) {
				s.hoverEnt = i
			}
		}
	} else {
		for i := 0; i < 4; i++ {
			if codexFleetBtnRect(i).Contains(g.mx, g.my) || codexFleetRect(i).Contains(g.mx, g.my) {
				s.hoverBtn = i
				break
			}
		}
		if s.ascBtnRect().Contains(g.mx, g.my) {
			s.hoverBtn = 4
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		g.audio.PlaySfx("ui_click")
		s.returnTo()
		return
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyTab) {
		s.tab = (s.tab + 1) % 4
		s.hoverEnt = -1
		g.audio.PlaySfx("ui_click")
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyBracketLeft) || inpututil.IsKeyJustPressed(ebiten.KeyQ) {
		s.tab = (s.tab + 3) % 4
		g.audio.PlaySfx("ui_click")
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyBracketRight) || inpututil.IsKeyJustPressed(ebiten.KeyE) {
		s.tab = (s.tab + 1) % 4
		g.audio.PlaySfx("ui_click")
	}
	if s.tab != 3 {
		ents := s.entries(s.tab)
		n := len(ents)
		if n > 0 {
			cur := s.sel[s.tab]
			if inpututil.IsKeyJustPressed(ebiten.KeyArrowLeft) {
				s.sel[s.tab] = (cur + n - 1) % n
				g.audio.PlaySfx("ui_click")
			}
			if inpututil.IsKeyJustPressed(ebiten.KeyArrowRight) {
				s.sel[s.tab] = (cur + 1) % n
				g.audio.PlaySfx("ui_click")
			}
			if inpututil.IsKeyJustPressed(ebiten.KeyArrowUp) {
				s.sel[s.tab] = (cur + n - 3) % n
				g.audio.PlaySfx("ui_click")
			}
			if inpututil.IsKeyJustPressed(ebiten.KeyArrowDown) {
				s.sel[s.tab] = (cur + 3) % n
				g.audio.PlaySfx("ui_click")
			}
		}
	} else {
		if inpututil.IsKeyJustPressed(ebiten.KeyArrowLeft) || inpututil.IsKeyJustPressed(ebiten.KeyArrowUp) {
			if s.unlockSel < 0 {
				s.unlockSel = 0
			} else {
				s.unlockSel = (s.unlockSel + 4) % 5
			}
			g.audio.PlaySfx("ui_click")
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyArrowRight) || inpututil.IsKeyJustPressed(ebiten.KeyArrowDown) {
			s.unlockSel = (s.unlockSel + 1) % 5
			g.audio.PlaySfx("ui_click")
		}
		if (inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeySpace)) && s.unlockSel >= 0 {
			s.activateUnlock(g, s.unlockSel)
			return
		}
	}
	if !g.mouseLeftJust {
		return
	}
	if s.hoverBtn == 6 {
		g.audio.PlaySfx("ui_click")
		s.returnTo()
		return
	}
	if s.hoverBtn == 5 {
		g.ToggleMute()
		return
	}
	if s.hoverTab >= 0 {
		s.tab = s.hoverTab
		s.clampSel()
		g.audio.PlaySfx("ui_click")
		return
	}
	if s.tab != 3 {
		if s.hoverEnt >= 0 {
			s.sel[s.tab] = s.hoverEnt
			g.audio.PlaySfx("ui_click")
		}
		return
	}
	// Unlock actions.
	if s.hoverBtn >= 0 && s.hoverBtn < 5 {
		s.unlockSel = s.hoverBtn
		s.activateUnlock(g, s.hoverBtn)
	}
}

func (s *codexScene) activateUnlock(g *Game, idx int) {
	if idx >= 0 && idx < 4 {
		f := run.FleetDefs()[idx]
		if g.save.HasFleet(f.ID) {
			s.toast("「" + f.Name + "」已解锁")
			g.audio.PlaySfx("ui_click")
			return
		}
		if err := g.save.UnlockFleet(f.ID); err != nil {
			need := f.UnlockCost - g.save.Shells
			if need < 0 {
				need = 0
			}
			s.toast(fmt.Sprintf("解锁「%s」需要 %d 贝，还差 %d", f.Name, f.UnlockCost, need))
			g.audio.PlaySfx("ui_click")
			return
		}
		g.persistSave()
		g.audio.PlaySfx("relic_pick")
		s.toast(fmt.Sprintf("已解锁「%s」！可在出发选舰队时使用。", f.Name))
		return
	}
	if idx == 4 {
		if g.save.AscensionUnlocked >= 10 {
			s.toast("已解锁全部进阶难度")
			g.audio.PlaySfx("ui_click")
			return
		}
		next := g.save.AscensionUnlocked + 1
		if err := g.save.UnlockNextAscension(); err != nil {
			s.toast(fmt.Sprintf("解锁 A%d 需要 %d 贝", next, run.AscensionCost(next)))
			g.audio.PlaySfx("ui_click")
			return
		}
		g.persistSave()
		g.audio.PlaySfx("relic_pick")
		s.toast(fmt.Sprintf("已解锁进阶难度 A%d：%s", next, run.AscensionLabel(next)))
	}
}

func (s *codexScene) Draw(g *Game, dst *ebiten.Image) {
	a := g.assets
	drawBackdrop(dst, a, "keyart/map_bg_640x360.png", 0, 0, LogicalW, LogicalH, ColDeep)
	drawButton(a, dst, s.backRect, "← 返回 Esc", StyleGhost, s.hoverBtn == 6, false, true)
	a.DrawText(dst, "图鉴 / 解锁", 320, 8, 12, ColGold, 1)
	shells := Rect{X: 486, Y: 6, W: 110, H: 24}
	drawPanelSoft(dst, shells, alpha(ColDeepDark, 0.7), alpha(ColMuted, 0.22))
	a.DrawAsset(dst, "ui/tide_shell.png", shells.X+14, shells.Y+12, 18)
	a.DrawText(dst, fmtShells(g.save.Shells), shells.X+28, shells.Y+5, 12, ColCream, 0)
	asset := "ui/sound_on.png"
	if g.save.Settings.Muted {
		asset = "ui/sound_off.png"
	}
	drawIconButton(a, dst, s.muteRect, asset, s.hoverBtn == 5, false)

	tabs := []string{"遗物", "刻印与潮汐术", "敌人与 Boss", "解锁进度"}
	for i, lbl := range tabs {
		drawButton(a, dst, s.tabRect(i), lbl, StyleTab, s.hoverTab == i, s.tab == i, true)
	}

	if s.tab == 3 {
		s.drawUnlockTab(g, dst)
	} else {
		s.drawEntriesTab(g, dst)
	}
	if s.msg != "" && s.msgT > 0 {
		// Replace the footer hint while a toast is visible so the two never overlap.
		al := float32(clampF(s.msgT*2.5, 0, 1))
		w := a.TextWidth(s.msg, 12) + 24
		r := Rect{X: 320 - w/2, Y: 334, W: w, H: 18}
		drawPanelSoft(dst, r, alpha(ColBlack, 0.9*al), alpha(ColGold, 0.8*al))
		a.DrawText(dst, s.msg, 320, 336, 12, alpha(ColCream, al), 1)
	} else {
		a.DrawText(dst, "Tab 切换分类 · 方向键选择条目 · Esc 返回", 320, 344, 12, alpha(ColMuted, 0.7), 1)
	}
}

func (s *codexScene) drawEntriesTab(g *Game, dst *ebiten.Image) {
	a := g.assets
	ents := s.entries(s.tab)
	for i, e := range ents {
		r := codexEntryRect(i)
		selected := i == s.sel[s.tab]
		hover := i == s.hoverEnt
		fill := cardPanelFill()
		border := alpha(ColPanelLight, 0.65)
		if e.accent {
			border = alpha(ColOrange, 0.6)
		}
		if selected {
			fill = alpha(ColPanelHi, 0.92)
			border = ColGold
		} else if hover {
			fill = alpha(ColPanelHi, 0.88)
			border = ColCream
		}
		drawPanelSoft(dst, r, fill, border)
		a.DrawAsset(dst, e.icon, r.X+20, r.Y+r.H/2, 30)
		a.DrawText(dst, e.name, r.X+38, r.Y+6, 12, ColCream, 0)
		a.DrawText(dst, e.sub, r.X+38, r.Y+24, 12, ColMuted, 0)
	}
	// Detail panel.
	panel := Rect{X: 368, Y: 72, W: 264, H: 256}
	drawPanel(dst, panel, ColPanel, ColPanelLight)
	s.clampSel()
	if len(ents) == 0 {
		return
	}
	e := ents[s.sel[s.tab]]
	a.DrawAsset(dst, e.icon, panel.X+42, panel.Y+44, 64)
	a.DrawText(dst, e.name, panel.X+82, panel.Y+20, 24, ColGold, 0)
	a.DrawText(dst, e.sub, panel.X+82, panel.Y+52, 12, ColMuted, 0)
	vg.FillRect(dst, float32(panel.X)+12, float32(panel.Y)+88, float32(panel.W)-24, 1, alpha(ColMuted, 0.25), false)
	a.DrawParagraph(dst, e.desc, panel.X+12, panel.Y+100, panel.W-24, 12, 17, ColCream)
	if e.accent {
		a.DrawText(dst, "※ 高风险 · 规则改写", panel.X+12, panel.Y+panel.H-24, 12, ColOrange, 0)
	}
}

func (s *codexScene) drawUnlockTab(g *Game, dst *ebiten.Image) {
	a := g.assets
	vg.FillRect(dst, 8, 72, 624, 260, alpha(ColPanel, 0.6), false)
	vg.StrokeRect(dst, 8, 72, 624, 260, 1.5, alpha(ColPanelLight, 0.7), false)
	fleets := run.FleetDefs()
	for i, f := range fleets {
		r := codexFleetRect(i)
		unlocked := g.save.HasFleet(f.ID)
		hover := s.hoverBtn == i
		selected := s.unlockSel == i
		fill := cardPanelFill()
		border := alpha(ColPanelLight, 0.8)
		if !unlocked {
			fill = alpha(ColDeepDark, 0.92)
			border = alpha(ColDim, 0.5)
		}
		if hover || selected {
			fill = brighten(fill, 12)
			border = ColCream
		}
		if selected {
			border = ColGold
		}
		drawPanelSoft(dst, r, fill, border)
		a.DrawText(dst, f.Name, r.X+8, r.Y+7, 12, ColGold, 0)
		a.DrawText(dst, f.Tagline, r.X+8, r.Y+23, 12, ColMuted, 0)
		a.DrawParagraph(dst, f.Desc, r.X+8, r.Y+41, r.W-16, 12, 14, alpha(ColCream, 0.9))
		br := codexFleetBtnRect(i)
		if unlocked {
			drawButton(a, dst, br, "已解锁", StyleTab, false, true, false)
		} else {
			drawButton(a, dst, br, fmt.Sprintf("解锁 · %d 贝", f.UnlockCost), StylePrimary, hover, false, g.save.Shells >= f.UnlockCost)
		}
	}
	// Ascension line.
	a.DrawText(dst, fmt.Sprintf("进阶难度  A%d / A10", g.save.AscensionUnlocked), 16, 232, 12, ColCream, 0)
	nextDesc := "已解锁全部进阶。"
	btnLabel := "已全部解锁"
	enabled := false
	if g.save.AscensionUnlocked < 10 {
		next := g.save.AscensionUnlocked + 1
		nextDesc = fmt.Sprintf("A%d：%s（累计生效）", next, run.AscensionLabel(next))
		btnLabel = fmt.Sprintf("解锁 A%d · %d 贝", next, run.AscensionCost(next))
		enabled = g.save.Shells >= run.AscensionCost(next)
	}
	drawButton(a, dst, s.ascBtnRect(), btnLabel, StylePrimary, s.hoverBtn == 4, s.unlockSel == 4, enabled)
	a.DrawParagraph(dst, nextDesc, 16, 258, 410, 12, 15, ColMuted)
	// Stats.
	vg.FillRect(dst, 16, 288, 600, 1, alpha(ColMuted, 0.2), false)
	a.DrawText(dst, fmt.Sprintf("累计启航 %d 次 · 通关 %d 次 · 无尽最佳第 %d 轮 · 每日残局完成 %d 天",
		g.save.TotalRuns, g.save.TotalWins, g.save.BestEndlessCycle, len(g.save.ClearedDaily)), 16, 294, 12, ColMuted, 0)
	a.DrawText(dst, fmt.Sprintf("当前潮汐贝：%d（解锁消耗潮汐贝，失败时已获得的部分仍会保留）", g.save.Shells), 16, 312, 12, ColCream, 0)
}
