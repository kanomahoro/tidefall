package game

import (
	"fmt"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"tidefall/internal/core"
	"tidefall/internal/game/vg"
	"tidefall/internal/relic"
	"tidefall/internal/run"
)

// ---- battle result screen ---------------------------------------------------

type resultScene struct {
	g      *Game
	res    *run.BattleResult
	sel    int
	hover  int
	time   float64
	clicks int
}

func newResultScene(g *Game, res *run.BattleResult) *resultScene {
	return &resultScene{g: g, res: res, hover: -1}
}

func (s *resultScene) Enter(g *Game) {
	g.audio.PlayBGM(bgmTheme)
	if s.res != nil {
		if s.res.Outcome == core.Defeat {
			g.audio.PlaySfx("defeat")
		} else {
			g.audio.PlaySfx("victory")
		}
	}
}

func (s *resultScene) buttons() []uiButton {
	if s.res.Outcome == core.Defeat {
		return []uiButton{
			{id: "again", label: "再开一局", rect: Rect{X: 196, Y: 264, W: 116, H: 30}, enabled: true, style: StylePrimary},
			{id: "menu", label: "返回主界面", rect: Rect{X: 328, Y: 264, W: 116, H: 30}, enabled: true, style: StyleSecondary},
		}
	}
	return []uiButton{
		{id: "continue", label: "继续 · 查看战利品", rect: Rect{X: 182, Y: 264, W: 164, H: 30}, enabled: true, style: StylePrimary},
		{id: "menu", label: "保存并返回主界面", rect: Rect{X: 358, Y: 264, W: 140, H: 30}, enabled: true, style: StyleSecondary},
	}
}

func (s *resultScene) Update(g *Game, dt float64) {
	s.time += dt
	bs := s.buttons()
	s.hover = -1
	for i, b := range bs {
		if b.rect.Contains(g.mx, g.my) {
			s.hover = i
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		g.audio.PlaySfx("ui_click")
		s.activate("menu", g)
		return
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyArrowUp) || inpututil.IsKeyJustPressed(ebiten.KeyArrowLeft) {
		s.sel = (s.sel + len(bs) - 1) % len(bs)
		g.audio.PlaySfx("ui_click")
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyArrowDown) || inpututil.IsKeyJustPressed(ebiten.KeyArrowRight) {
		s.sel = (s.sel + 1) % len(bs)
		g.audio.PlaySfx("ui_click")
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeySpace) {
		s.activate(bs[s.sel].id, g)
		return
	}
	if g.mouseLeftJust && s.hover >= 0 {
		s.activate(bs[s.hover].id, g)
	}
}

func (s *resultScene) activate(id string, g *Game) {
	switch id {
	case "again":
		g.audio.PlaySfx("ui_click")
		g.toFleetSelect()
	case "menu":
		g.audio.PlaySfx("ui_click")
		if s.res.Outcome == core.Victory && g.run != nil {
			g.persistRun()
		}
		g.toMainMenu()
	case "continue":
		g.audio.PlaySfx("ui_click")
		if g.run == nil {
			g.toMainMenu()
			return
		}
		g.routeRun()
	}
}

func (s *resultScene) Draw(g *Game, dst *ebiten.Image) {
	a := g.assets
	res := s.res
	if res == nil {
		return
	}
	victory := res.Outcome == core.Victory
	bg := mustHex("#123344")
	if !victory {
		bg = mustHex("#2A1B25")
	}
	drawBackdrop(dst, a, "keyart/map_bg_640x360.png", 0, 0, LogicalW, LogicalH, bg)
	if victory {
		vg.FillRect(dst, 0, 0, LogicalW, LogicalH, alpha(ColDeepDark, 0.22), false)
	} else {
		vg.FillRect(dst, 0, 0, LogicalW, LogicalH, alpha(mustHex("#2A1B25"), 0.72), false)
	}
	for i := 0; i < 6; i++ {
		y := 290 + float32(i*6)
		vg.StrokeLine(dst, 0, y, LogicalW, y, 1, alpha(ColCream, 0.04), true)
	}
	panel := Rect{X: 136, Y: 36, W: 368, H: 276}
	drawPanel(dst, panel, alpha(ColDeepDark, 0.9), alpha(ColGold, 0.65))
	// Radiating rays behind title for victory.
	if victory {
		for i := 0; i < 12; i++ {
			ang := s.time*0.15 + float64(i)*3.14159/6
			x1 := 320 + cosf(ang)*60
			y1 := 86 + sinf(ang)*28
			x2 := 320 + cosf(ang)*110
			y2 := 86 + sinf(ang)*50
			vg.StrokeLine(dst, float32(x1), float32(y1), float32(x2), float32(y2), 1, alpha(ColGold, 0.12), true)
		}
	}
	title := "战斗胜利"
	titleCol := ColGold
	sub := "敌方核心已全部清除"
	if !victory {
		title = "航程结束"
		titleCol = ColWarn
		sub = res.Reason
		if sub == "" {
			sub = "锚卫阵亡或船壳耗尽"
		}
	}
	a.DrawText(dst, title, 320, 58, 24, titleCol, 1)
	a.DrawText(dst, sub, 320, 94, 12, ColCream, 1)
	if victory {
		icon := "ui/boss_crown.png"
		if res.NodeType == run.NodeBoss {
			icon = "ui/tide_shell.png"
		}
		a.DrawAsset(dst, icon, 320, 136, 52)
	} else {
		a.DrawAsset(dst, "ui/drown_skull.png", 320, 134, 48)
	}
	y := 168.0
	lines := []string{
		fmt.Sprintf("海域：%s · %s", run.ActNameWithCycle(res.Act, res.Cycle), res.EncounterName),
	}
	if victory {
		lines = append(lines, fmt.Sprintf("获得潮汐贝 +%d · 当前船壳 %d/%d", res.ShellsGained, res.Hull, res.HullMax))
		if res.BossDefeated {
			lines = append(lines, "Boss 已击破：船壳 +1，必得稀有遗物与大量潮汐贝。")
		}
	} else {
		lines = append(lines, fmt.Sprintf("已保留本局获得的潮汐贝 +%d", res.ShellsBanked))
		lines = append(lines, "普通棋子阵亡会扣 1 船壳并在下一战归队；锚卫阵亡立即失败。")
	}
	for i, ln := range lines {
		a.DrawText(dst, clipToWidth(a, ln, 336), 320, y+float64(i)*20, 12, ColCream, 1)
	}
	bs := s.buttons()
	for i, b := range bs {
		drawButton(a, dst, b.rect, b.label, b.style, s.hover == i, s.sel == i, b.enabled)
	}
	a.DrawText(dst, "Enter / 点击 继续 · Esc 返回主界面", 320, 326, 12, alpha(ColMuted, 0.75), 1)
}

// ---- reward screen ----------------------------------------------------------

type rewardScene struct {
	g     *Game
	sel   int
	hover int
	mute  Rect
	back  Rect
	msg   string
	msgT  float64
	time  float64
}

func newRewardScene(g *Game) *rewardScene {
	return &rewardScene{g: g, hover: -1, mute: Rect{X: 602, Y: 6, W: 28, H: 24}, back: Rect{X: 8, Y: 6, W: 92, H: 24}}
}

func (s *rewardScene) Enter(g *Game) { g.audio.PlayBGM(bgmTheme) }

func rewardCardRect(i, n int) Rect {
	w, gap := 184.0, 18.0
	total := float64(n)*w + float64(n-1)*gap
	x0 := (LogicalW - total) / 2
	return Rect{X: x0 + float64(i)*(w+gap), Y: 72, W: w, H: 212}
}

func (s *rewardScene) skipRect() Rect { return Rect{X: 270, Y: 314, W: 100, H: 26} }

func (s *rewardScene) Update(g *Game, dt float64) {
	s.time += dt
	if s.msgT > 0 {
		s.msgT -= dt
		if s.msgT <= 0 {
			s.msg = ""
		}
	}
	r := g.run
	if r == nil || r.Phase != run.PhaseReward {
		g.routeRun()
		return
	}
	n := len(r.Rewards)
	s.hover = -1
	if s.back.Contains(g.mx, g.my) || s.skipRect().Contains(g.mx, g.my) {
		s.hover = 100
	} else if s.mute.Contains(g.mx, g.my) {
		s.hover = 101
	} else {
		for i := 0; i < n; i++ {
			if rewardCardRect(i, n).Contains(g.mx, g.my) {
				s.hover = i
			}
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		g.audio.PlaySfx("ui_click")
		s.skip(g)
		return
	}
	if n > 0 {
		if inpututil.IsKeyJustPressed(ebiten.KeyArrowLeft) || inpututil.IsKeyJustPressed(ebiten.KeyArrowUp) {
			s.sel = (s.sel + n - 1) % n
			g.audio.PlaySfx("ui_click")
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyArrowRight) || inpututil.IsKeyJustPressed(ebiten.KeyArrowDown) {
			s.sel = (s.sel + 1) % n
			g.audio.PlaySfx("ui_click")
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeySpace) {
			s.pick(s.sel, g)
		}
	}
	if !g.mouseLeftJust {
		return
	}
	switch {
	case s.hover == 101:
		g.ToggleMute()
	case s.hover == 100:
		s.skip(g)
	case s.hover >= 0 && s.hover < n:
		s.sel = s.hover
		s.pick(s.hover, g)
	}
}

func (s *rewardScene) pick(idx int, g *Game) {
	if g.run == nil || idx < 0 || idx >= len(g.run.Rewards) {
		return
	}
	opt := g.run.Rewards[idx]
	if err := g.run.ApplyRewardChoice(g.save, idx); err != nil {
		s.msg = "无法领取：" + err.Error()
		s.msgT = 2.2
		return
	}
	g.audio.PlaySfx("relic_pick")
	g.persistRun()
	if opt.Kind == run.RewardSigil {
		g.SetScene(newSigilScene(g, nil))
		return
	}
	g.routeRun()
}

func (s *rewardScene) skip(g *Game) {
	if g.run == nil || g.run.Phase != run.PhaseReward {
		return
	}
	if err := g.run.SkipReward(g.save); err != nil {
		return
	}
	g.audio.PlaySfx("ui_click")
	g.persistRun()
	g.routeRun()
}

func (s *rewardScene) Draw(g *Game, dst *ebiten.Image) {
	a := g.assets
	r := g.run
	if r == nil {
		return
	}
	drawBackdrop(dst, a, "keyart/map_bg_640x360.png", 0, 0, LogicalW, LogicalH, ColDeep)
	// Semi-transparent deep-sea overlay pattern.
	for i := 0; i < 4; i++ {
		y := 56 + float32(i*72)
		vg.StrokeLine(dst, 0, y, LogicalW, y, 1, alpha(ColMuted, 0.05), false)
	}
	drawButton(a, dst, s.back, "← 跳过 Esc", StyleGhost, s.hover == 100, false, true)
	hdr := "战利品 · 三选一"
	nodeName := ""
	if n := r.CurrentNode(); n != nil {
		nodeName = n.Name
	}
	if nodeName != "" {
		a.DrawText(dst, hdr+" · "+nodeName, 320, 8, 12, ColGold, 1)
	} else {
		a.DrawText(dst, hdr, 320, 8, 12, ColGold, 1)
	}
	shells := Rect{X: 486, Y: 6, W: 110, H: 24}
	drawPanelSoft(dst, shells, alpha(ColDeepDark, 0.7), alpha(ColMuted, 0.22))
	a.DrawAsset(dst, "ui/tide_shell.png", shells.X+14, shells.Y+12, 18)
	a.DrawText(dst, fmtShells(g.totalShells()), shells.X+28, shells.Y+5, 12, ColCream, 0)
	asset := "ui/sound_on.png"
	if g.save.Settings.Muted {
		asset = "ui/sound_off.png"
	}
	drawIconButton(a, dst, s.mute, asset, s.hover == 101, false)

	subtitle := "选择 1 张卡牌；也可以跳过。精英与 Boss 必出稀有遗物。"
	if r.RewardNode == run.NodeBattle {
		subtitle = "常规海战：遗物 / 刻印 三选一；选择刻印后需指定承载棋子。"
	}
	a.DrawText(dst, subtitle, 320, 46, 12, alpha(ColMuted, 0.9), 1)

	n := len(r.Rewards)
	for i, opt := range r.Rewards {
		rect := rewardCardRect(i, n)
		hovered := s.hover == i
		selected := s.sel == i
		yOff := 0.0
		if hovered {
			yOff = -4
		}
		rr := Rect{rect.X, rect.Y + yOff, rect.W, rect.H}
		fill := cardPanelFill()
		border := alpha(ColPanelLight, 0.85)
		kindLabel := "遗物"
		accent := ColGold
		switch opt.Kind {
		case run.RewardSigil:
			kindLabel = "刻印"
			accent = ColAqua
		case run.RewardHeal:
			kindLabel = "船壳修复"
			accent = ColGreen
		case run.RewardShells:
			kindLabel = "潮汐贝"
			accent = ColGold
		}
		if selected || hovered {
			border = ColGold
			fill = brighten(fill, 10)
		}
		drawPanelSoft(dst, rr, fill, border)
		if selected || hovered {
			vg.StrokeRect(dst, float32(rr.X)+4, float32(rr.Y)+4, float32(rr.W)-8, float32(rr.H)-8, 1.2, alpha(ColGold, 0.45), false)
		}
		// Top kind ribbon.
		vg.FillRect(dst, float32(rr.X)+12, float32(rr.Y)+10, 58, 18, alpha(accent, 0.20), false)
		a.DrawText(dst, kindLabel, rr.X+41, rr.Y+13, 12, accent, 1)
		a.DrawAsset(dst, opt.Icon, rr.X+rr.W/2, rr.Y+62, 64)
		a.DrawText(dst, opt.Title, rr.X+rr.W/2, rr.Y+102, 12, ColGold, 1)
		vg.FillRect(dst, float32(rr.X)+16, float32(rr.Y)+120, float32(rr.W)-32, 1, alpha(ColMuted, 0.25), false)
		a.DrawParagraph(dst, opt.Desc, rr.X+14, rr.Y+128, rr.W-28, 12, 15, ColCream)
		// Bottom pick hint.
		hint := "点击选择"
		if opt.Kind == run.RewardSigil {
			hint = "点击选择并镶嵌"
		}
		a.DrawText(dst, hint, rr.X+rr.W/2, rr.Y+rr.H-21, 12, alpha(accent, 0.9), 1)
	}
	drawButton(a, dst, s.skipRect(), "跳过", StyleGhost, s.hover == 100, false, true)
	a.DrawText(dst, "←→ 选择 · Enter 确认 · Esc 跳过", 320, 344, 12, alpha(ColMuted, 0.7), 1)
	if s.msg != "" && s.msgT > 0 {
		al := float32(clampF(s.msgT*2.5, 0, 1))
		w := a.TextWidth(s.msg, 12) + 24
		rr := Rect{X: 320 - w/2, Y: 292, W: w, H: 22}
		drawPanelSoft(dst, rr, alpha(ColBlack, 0.9*al), alpha(ColGold, 0.8*al))
		a.DrawText(dst, s.msg, 320, 296, 12, alpha(ColCream, al), 1)
	}
}

// ---- sigil assignment screen ------------------------------------------------

type sigilScene struct {
	g      *Game
	sel    int
	hover  int // 100 back, 101 mute; else piece*10+slot
	time   float64
	mute   Rect
	back   Rect
	msg    string
	msgT   float64
	onDone func()
}

func newSigilScene(g *Game, onDone func()) *sigilScene {
	return &sigilScene{g: g, sel: -1, hover: -1, mute: Rect{X: 602, Y: 6, W: 28, H: 24}, back: Rect{X: 8, Y: 6, W: 92, H: 24}, onDone: onDone}
}

func (s *sigilScene) validTargets(r *run.RunState) []int {
	if r == nil || r.Phase != run.PhaseSigilAssign {
		return nil
	}
	var out []int
	for pi, rp := range r.Roster {
		for slot := 0; slot <= len(rp.Sigils) && slot < 2; slot++ {
			if r.CanAssignSigil(pi, slot, r.PendingSigil) {
				out = append(out, pi*10+slot)
			}
		}
	}
	return out
}

func (s *sigilScene) Enter(g *Game) { g.audio.PlayBGM(bgmTheme) }

func sigilCardRect(i int) Rect {
	return Rect{X: 18 + float64(i)*153, Y: 80, W: 144, H: 226}
}

func sigilSlotRect(pieceIdx, slot int) Rect {
	r := sigilCardRect(pieceIdx)
	return Rect{X: r.X + 8, Y: r.Y + 120 + float64(slot)*40, W: r.W - 16, H: 34}
}

func (s *sigilScene) Update(g *Game, dt float64) {
	s.time += dt
	if s.msgT > 0 {
		s.msgT -= dt
		if s.msgT <= 0 {
			s.msg = ""
		}
	}
	r := g.run
	if r == nil || r.Phase != run.PhaseSigilAssign {
		g.routeRun()
		return
	}
	s.hover = -1
	if s.back.Contains(g.mx, g.my) {
		s.hover = 100
	} else if s.mute.Contains(g.mx, g.my) {
		s.hover = 101
	} else {
		for pi, rp := range r.Roster {
			for slot := 0; slot < 2; slot++ {
				if slot > len(rp.Sigils) {
					continue
				}
				if sigilSlotRect(pi, slot).Contains(g.mx, g.my) {
					s.hover = pi*10 + slot
				}
			}
		}
	}
	cancel := func() {
		if err := r.CancelSigilAssignment(); err == nil {
			g.persistRun()
			g.audio.PlaySfx("ui_click")
			if s.onDone != nil {
				s.onDone()
			} else {
				g.routeRun()
			}
		}
	}
	targets := s.validTargets(r)
	foundSel := false
	for _, id := range targets {
		if id == s.sel {
			foundSel = true
			break
		}
	}
	if !foundSel {
		if len(targets) > 0 {
			s.sel = targets[0]
		} else {
			s.sel = -1
		}
	}
	assign := func(pi, slot int) {
		if !r.CanAssignSigil(pi, slot, r.PendingSigil) {
			s.msg = "该棋子不兼容此棋子刻印，或另一槽位已有同名刻印。"
			s.msgT = 2.2
			g.audio.PlaySfx("ui_click")
			return
		}
		if err := r.AssignSigil(g.save, pi, slot); err != nil {
			s.msg = "无法镶嵌：" + err.Error()
			s.msgT = 2.2
			return
		}
		g.audio.PlaySfx("relic_pick")
		g.persistRun()
		if s.onDone != nil {
			s.onDone()
		} else {
			g.routeRun()
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		cancel()
		return
	}
	if len(targets) > 0 {
		step := 0
		if inpututil.IsKeyJustPressed(ebiten.KeyArrowLeft) || inpututil.IsKeyJustPressed(ebiten.KeyArrowUp) {
			step = -1
		} else if inpututil.IsKeyJustPressed(ebiten.KeyArrowRight) || inpututil.IsKeyJustPressed(ebiten.KeyArrowDown) {
			step = 1
		}
		if step != 0 {
			cur := 0
			for i, id := range targets {
				if id == s.sel {
					cur = i
					break
				}
			}
			s.sel = targets[(cur+step+len(targets))%len(targets)]
			g.audio.PlaySfx("ui_click")
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeySpace) {
			pi, slot := s.sel/10, s.sel%10
			assign(pi, slot)
			return
		}
	}
	if g.mouseLeftJust {
		if s.hover == 100 {
			cancel()
			return
		}
		if s.hover == 101 {
			g.ToggleMute()
			return
		}
		if s.hover >= 0 {
			pi, slot := s.hover/10, s.hover%10
			assign(pi, slot)
			return
		}
	}
}

func (s *sigilScene) Draw(g *Game, dst *ebiten.Image) {
	a := g.assets
	r := g.run
	if r == nil {
		return
	}
	drawBackdrop(dst, a, "keyart/map_bg_640x360.png", 0, 0, LogicalW, LogicalH, ColDeep)
	drawButton(a, dst, s.back, "← 返回 Esc", StyleGhost, s.hover == 100, false, true)
	a.DrawText(dst, "镶嵌刻印 · 选择棋子与槽位", 320, 8, 12, ColGold, 1)
	shells := Rect{X: 486, Y: 6, W: 110, H: 24}
	drawPanelSoft(dst, shells, alpha(ColDeepDark, 0.7), alpha(ColMuted, 0.22))
	a.DrawAsset(dst, "ui/tide_shell.png", shells.X+14, shells.Y+12, 18)
	a.DrawText(dst, fmtShells(g.totalShells()), shells.X+28, shells.Y+5, 12, ColCream, 0)
	asset := "ui/sound_on.png"
	if g.save.Settings.Muted {
		asset = "ui/sound_off.png"
	}
	drawIconButton(a, dst, s.mute, asset, s.hover == 101, false)

	sd := relic.MustSigil(r.PendingSigil)
	info := Rect{X: 8, Y: 34, W: 624, H: 38}
	drawPanelSoft(dst, info, alpha(ColPanel, 0.88), alpha(ColPanelLight, 0.7))
	a.DrawAsset(dst, sd.Icon, info.X+24, info.Y+19, 30)
	a.DrawText(dst, "待镶嵌："+sd.Name, info.X+46, info.Y+3, 12, ColGold, 0)
	a.DrawText(dst, clipToWidth(a, sd.Desc, 540), info.X+46, info.Y+20, 12, ColCream, 0)

	for pi, rp := range r.Roster {
		card := sigilCardRect(pi)
		compatibleAny := false
		for slot := 0; slot <= len(rp.Sigils) && slot < 2; slot++ {
			if r.CanAssignSigil(pi, slot, r.PendingSigil) {
				compatibleAny = true
			}
		}
		drawPanelSoft(dst, card, cardPanelFill(), alpha(ColPanelLight, 0.8))
		a.DrawAssetAlpha(dst, PieceAsset(string(rp.Kind)), card.X+card.W/2, card.Y+44, 56, 1, 0, boolAlpha(compatibleAny || len(rp.Sigils) > 0))
		a.DrawText(dst, pieceDisplayName(core.Piece{Kind: rp.Kind}), card.X+card.W/2, card.Y+78, 12, ColCream, 1)
		a.DrawText(dst, fmt.Sprintf("%d 枚刻印 · 最多 2 槽", len(rp.Sigils)), card.X+card.W/2, card.Y+96, 12, alpha(ColMuted, 0.85), 1)
		for slot := 0; slot < 2; slot++ {
			if slot > len(rp.Sigils) {
				continue
			}
			rr := sigilSlotRect(pi, slot)
			filled := slot < len(rp.Sigils)
			can := r.CanAssignSigil(pi, slot, r.PendingSigil)
			hovered := s.hover == pi*10+slot
			label := "空槽 · 镶嵌"
			if filled {
				label = relic.MustSigil(rp.Sigils[slot]).Name + " · 替换"
			}
			if !can {
				if !relic.SigilCompatible(r.PendingSigil, rp.Kind) {
					label = "不兼容"
				} else if filled && rp.Sigils[slot] == r.PendingSigil {
					label = "已有 · " + relic.MustSigil(r.PendingSigil).Name
				} else if !filled {
					label = "不可用"
				} else {
					label = label + "（冲突）"
				}
			}
			style := StyleSecondary
			if can {
				style = StylePrimary
			}
			drawButton(a, dst, rr, label, style, hovered, can && s.sel == pi*10+slot, can)
		}
	}
	a.DrawText(dst, "点击或方向键 + Enter 镶嵌；Esc 返回上一页（不消耗奖励）", 320, 340, 12, alpha(ColMuted, 0.75), 1)
	if s.msg != "" && s.msgT > 0 {
		al := float32(clampF(s.msgT*2.5, 0, 1))
		w := a.TextWidth(s.msg, 12) + 24
		rr := Rect{X: 320 - w/2, Y: 314, W: w, H: 22}
		drawPanelSoft(dst, rr, alpha(ColBlack, 0.9*al), alpha(ColGold, 0.8*al))
		a.DrawText(dst, s.msg, 320, 318, 12, alpha(ColCream, al), 1)
	}
}

func boolAlpha(ok bool) float64 {
	if ok {
		return 1
	}
	return 0.4
}

// ---- harbor / shrine service screen -----------------------------------------

type serviceScene struct {
	g     *Game
	sel   int
	hover int
	time  float64
	back  Rect
	mute  Rect
	msg   string
	msgT  float64
}

func newServiceScene(g *Game) *serviceScene {
	return &serviceScene{g: g, hover: -1, back: Rect{X: 8, Y: 6, W: 92, H: 24}, mute: Rect{X: 602, Y: 6, W: 28, H: 24}}
}

func (s *serviceScene) Enter(g *Game) { g.audio.PlayBGM(bgmTheme) }

func serviceCardRect(i, n int) Rect {
	w, gap := 244.0, 24.0
	total := float64(n)*w + float64(n-1)*gap
	x0 := (LogicalW - total) / 2
	return Rect{X: x0 + float64(i)*(w+gap), Y: 102, W: w, H: 190}
}

func (s *serviceScene) Update(g *Game, dt float64) {
	s.time += dt
	if s.msgT > 0 {
		s.msgT -= dt
		if s.msgT <= 0 {
			s.msg = ""
		}
	}
	r := g.run
	if r == nil || (r.Phase != run.PhaseHarbor && r.Phase != run.PhaseShrine) {
		g.routeRun()
		return
	}
	n := len(r.Services)
	s.hover = -1
	if s.back.Contains(g.mx, g.my) {
		s.hover = 100
	} else if s.mute.Contains(g.mx, g.my) {
		s.hover = 101
	} else {
		for i := 0; i < n; i++ {
			if serviceCardRect(i, n).Contains(g.mx, g.my) {
				s.hover = i
			}
		}
	}
	back := func() {
		g.persistRun()
		g.audio.PlaySfx("ui_click")
		g.toMainMenu()
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		back()
		return
	}
	if n > 0 {
		if inpututil.IsKeyJustPressed(ebiten.KeyArrowLeft) || inpututil.IsKeyJustPressed(ebiten.KeyArrowUp) {
			s.sel = (s.sel + n - 1) % n
			g.audio.PlaySfx("ui_click")
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyArrowRight) || inpututil.IsKeyJustPressed(ebiten.KeyArrowDown) {
			s.sel = (s.sel + 1) % n
			g.audio.PlaySfx("ui_click")
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeySpace) {
			s.pick(s.sel, g)
			return
		}
	}
	if !g.mouseLeftJust {
		return
	}
	switch {
	case s.hover == 100:
		back()
	case s.hover == 101:
		g.ToggleMute()
	case s.hover >= 0 && s.hover < n:
		s.sel = s.hover
		s.pick(s.hover, g)
	}
}

func (s *serviceScene) pick(idx int, g *Game) {
	r := g.run
	if r == nil || idx < 0 || idx >= len(r.Services) {
		return
	}
	if !r.Services[idx].Enabled {
		s.msg = r.Services[idx].Desc
		s.msgT = 2.2
		g.audio.PlaySfx("ui_click")
		return
	}
	if err := r.ApplyServiceChoice(g.save, idx); err != nil {
		s.msg = "无法选择：" + err.Error()
		s.msgT = 2.2
		return
	}
	g.audio.PlaySfx("relic_pick")
	g.persistRun()
	if r.Phase == run.PhaseSigilAssign {
		g.SetScene(newSigilScene(g, nil))
		return
	}
	g.routeRun()
}

func (s *serviceScene) Draw(g *Game, dst *ebiten.Image) {
	a := g.assets
	r := g.run
	if r == nil {
		return
	}
	shore := r.Phase == run.PhaseShrine
	drawBackdrop(dst, a, "keyart/map_bg_640x360.png", 0, 0, LogicalW, LogicalH, ColDeep)
	// Decorative horizontal waves behind cards.
	for i := 0; i < 5; i++ {
		y := 60 + float32(i*62)
		vg.StrokeLine(dst, 0, y, LogicalW, y, 1, alpha(ColAqua, 0.05), false)
	}
	drawButton(a, dst, s.back, "← 返回 Esc", StyleGhost, s.hover == 100, false, true)
	title := "避风港 · 二选一"
	sub := "暂时安全：修复船壳，或为棋子镶嵌随机刻印。"
	if shore {
		title = "潮汐神龛 · 二选一"
		sub = "获取 1 个潮汐术卷轴，或献祭 1 点船壳换取强力诅咒遗物。"
	}
	if n := r.CurrentNode(); n != nil {
		title += " · " + n.Name
	}
	a.DrawText(dst, title, 320, 8, 12, ColGold, 1)
	shells := Rect{X: 486, Y: 6, W: 110, H: 24}
	drawPanelSoft(dst, shells, alpha(ColDeepDark, 0.7), alpha(ColMuted, 0.22))
	a.DrawAsset(dst, "ui/tide_shell.png", shells.X+14, shells.Y+12, 18)
	a.DrawText(dst, fmtShells(g.totalShells()), shells.X+28, shells.Y+5, 12, ColCream, 0)
	asset := "ui/sound_on.png"
	if g.save.Settings.Muted {
		asset = "ui/sound_off.png"
	}
	drawIconButton(a, dst, s.mute, asset, s.hover == 101, false)
	a.DrawText(dst, sub, 320, 50, 12, ColCream, 1)
	a.DrawText(dst, fmt.Sprintf("当前船壳 %d/%d · 潮汐术卷轴 %d/2", r.Hull, r.HullMax, len(r.Scrolls)), 320, 70, 12, ColMuted, 1)

	n := len(r.Services)
	for i, opt := range r.Services {
		rect := serviceCardRect(i, n)
		hovered := s.hover == i && opt.Enabled
		selected := s.sel == i
		yOff := 0.0
		if hovered {
			yOff = -4
		}
		rr := Rect{rect.X, rect.Y + yOff, rect.W, rect.H}
		fill := cardPanelFill()
		border := alpha(ColPanelLight, 0.85)
		if !opt.Enabled {
			fill = alpha(ColDeepDark, 0.9)
			border = alpha(ColDim, 0.5)
		}
		if selected && opt.Enabled {
			border = ColGold
		}
		if hovered {
			border = ColCream
			fill = brighten(fill, 10)
		}
		drawPanelSoft(dst, rr, fill, border)
		if selected && opt.Enabled {
			vg.StrokeRect(dst, float32(rr.X)+4, float32(rr.Y)+4, float32(rr.W)-8, float32(rr.H)-8, 1.2, alpha(ColGold, 0.45), false)
		}
		iconAlpha := 0.45
		if opt.Enabled {
			iconAlpha = 1
		}
		a.DrawAssetAlpha(dst, opt.Icon, rr.X+rr.W/2, rr.Y+52, 56, 1, 0, iconAlpha)
		titleCol := ColGold
		if !opt.Enabled {
			titleCol = ColDim
		}
		titleLines := a.WrapText(opt.Title, 12, rr.W-24)
		if len(titleLines) > 2 {
			titleLines = titleLines[:2]
		}
		for li, ln := range titleLines {
			a.DrawText(dst, ln, rr.X+rr.W/2, rr.Y+86+float64(li)*16, 12, titleCol, 1)
		}
		descCol := ColCream
		if !opt.Enabled {
			descCol = alpha(ColMuted, 0.7)
		}
		descY := rr.Y + 86 + float64(len(titleLines))*16 + 8
		a.DrawParagraph(dst, opt.Desc, rr.X+14, descY, rr.W-28, 12, 15, descCol)
		hint := "点击选择"
		if !opt.Enabled {
			hint = "当前不可用"
		}
		hintCol := ColAqua
		if !opt.Enabled {
			hintCol = ColDim
		}
		a.DrawText(dst, hint, rr.X+rr.W/2, rr.Y+rr.H-25, 12, hintCol, 1)
	}
	a.DrawText(dst, "←→ 选择 · Enter 确认 · Esc 保存并返回主界面", 320, 340, 12, alpha(ColMuted, 0.7), 1)
	if s.msg != "" && s.msgT > 0 {
		al := float32(clampF(s.msgT*2.5, 0, 1))
		w := a.TextWidth(s.msg, 12) + 24
		rr := Rect{X: 320 - w/2, Y: 300, W: w, H: 22}
		drawPanelSoft(dst, rr, alpha(ColBlack, 0.9*al), alpha(ColGold, 0.8*al))
		a.DrawText(dst, s.msg, 320, 304, 12, alpha(ColCream, al), 1)
	}
}

// ---- main-run victory screen ------------------------------------------------

type runVictoryScene struct {
	g     *Game
	sel   int
	hover int
	time  float64
}

func newRunVictoryScene(g *Game) *runVictoryScene { return &runVictoryScene{g: g, hover: -1} }
func (s *runVictoryScene) Enter(g *Game) {
	g.audio.PlayBGM(bgmTheme)
	g.audio.PlaySfx("victory")
}

func (s *runVictoryScene) buttons() []uiButton {
	return []uiButton{
		{id: "endless", label: "进入无尽潮汐", rect: Rect{X: 106, Y: 274, W: 150, H: 30}, enabled: true, style: StylePrimary},
		{id: "again", label: "再开一局", rect: Rect{X: 268, Y: 274, W: 104, H: 30}, enabled: true, style: StyleSecondary},
		{id: "finish", label: "完成航行 · 返回", rect: Rect{X: 384, Y: 274, W: 150, H: 30}, enabled: true, style: StyleSecondary},
	}
}

func (s *runVictoryScene) Update(g *Game, dt float64) {
	s.time += dt
	bs := s.buttons()
	s.hover = -1
	for i, b := range bs {
		if b.rect.Contains(g.mx, g.my) {
			s.hover = i
		}
	}
	n := len(bs)
	if inpututil.IsKeyJustPressed(ebiten.KeyArrowLeft) || inpututil.IsKeyJustPressed(ebiten.KeyArrowUp) {
		s.sel = (s.sel + n - 1) % n
		g.audio.PlaySfx("ui_click")
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyArrowRight) || inpututil.IsKeyJustPressed(ebiten.KeyArrowDown) {
		s.sel = (s.sel + 1) % n
		g.audio.PlaySfx("ui_click")
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeySpace) {
		s.activate(bs[s.sel].id, g)
		return
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		s.activate("finish", g)
		return
	}
	if g.mouseLeftJust && s.hover >= 0 {
		s.activate(bs[s.hover].id, g)
	}
}

func (s *runVictoryScene) activate(id string, g *Game) {
	r := g.run
	if r == nil {
		g.toMainMenu()
		return
	}
	switch id {
	case "endless":
		if err := r.EnterEndless(); err != nil {
			g.showToast(err.Error())
			return
		}
		g.audio.PlaySfx("relic_pick")
		g.persistRun()
		g.routeRun()
	case "again":
		g.audio.PlaySfx("ui_click")
		g.clearRun()
		g.persistSave()
		g.toFleetSelect()
	case "finish":
		g.audio.PlaySfx("ui_click")
		g.finishRun()
	}
}

func (s *runVictoryScene) Draw(g *Game, dst *ebiten.Image) {
	a := g.assets
	r := g.run
	if r == nil {
		return
	}
	drawBackdrop(dst, a, "keyart/map_bg_640x360.png", 0, 0, LogicalW, LogicalH, mustHex("#123344"))
	vg.FillRect(dst, 0, 0, LogicalW, LogicalH, alpha(ColDeepDark, 0.22), false)
	// Celebratory rays.
	for i := 0; i < 18; i++ {
		ang := s.time*0.12 + float64(i)*3.14159/9
		x1 := 320 + cosf(ang)*70
		y1 := 96 + sinf(ang)*36
		x2 := 320 + cosf(ang)*260
		y2 := 96 + sinf(ang)*120
		vg.StrokeLine(dst, float32(x1), float32(y1), float32(x2), float32(y2), 1, alpha(ColGold, 0.08), true)
	}
	panel := Rect{X: 112, Y: 34, W: 416, H: 286}
	drawPanel(dst, panel, alpha(ColDeepDark, 0.92), alpha(ColGold, 0.75))
	a.DrawText(dst, "航程完成！", 320, 52, 24, ColGold, 1)
	a.DrawText(dst, "三幕十二战已全部通关，主航程获得的潮汐贝已存入存档。", 320, 90, 12, ColCream, 1)
	a.DrawAsset(dst, "ui/tide_shell.png", 320, 132, 58)
	fleetName := string(r.Fleet)
	if f, ok := run.LookupFleet(r.Fleet); ok {
		fleetName = f.Name
	}
	asc := "标准"
	if r.Ascension > 0 {
		asc = fmt.Sprintf("A%d", r.Ascension)
	}
	lines := []string{
		fmt.Sprintf("舰队：%s · 进阶难度：%s", fleetName, asc),
		fmt.Sprintf("累计战斗胜利：%d 场 · 剩余船壳：%d/%d", r.BattlesWon, r.Hull, r.HullMax),
		fmt.Sprintf("图鉴进度：遗物 %d 件 · 潮汐术 %d 个", len(r.Relics), len(r.Scrolls)),
		"通关后仍可继续挑战「无尽潮汐」：每轮海域提升敌人护盾、Boss 生命与词缀。",
	}
	for i, ln := range lines {
		a.DrawText(dst, clipToWidth(a, ln, 380), 320, 170+float64(i)*21, 12, ColCream, 1)
	}
	bs := s.buttons()
	for i, b := range bs {
		drawButton(a, dst, b.rect, b.label, b.style, s.hover == i, s.sel == i, b.enabled)
	}
	a.DrawText(dst, "←→ 选择 · Enter 确认 · Esc 完成航行返回主界面", 320, 334, 12, alpha(ColMuted, 0.75), 1)
}
