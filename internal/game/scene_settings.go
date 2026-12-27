package game

import (
	"fmt"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"tidefall/internal/game/vg"

	"tidefall/internal/run"
)

type settingsScene struct {
	g        *Game
	returnTo func()
	dragging int
	hover    int
	confirm  bool
	msg      string
	msgT     float64
	backRect Rect
	muteRect Rect
}

func newSettingsScene(g *Game, returnTo func()) *settingsScene {
	if returnTo == nil {
		returnTo = func() { g.toMainMenu() }
	}
	return &settingsScene{g: g, returnTo: returnTo, hover: -1, dragging: -1, backRect: Rect{X: 8, Y: 6, W: 92, H: 24}, muteRect: Rect{X: 602, Y: 6, W: 28, H: 24}}
}

func (s *settingsScene) Enter(g *Game) { g.audio.PlayBGM(bgmTheme) }

func bgmSliderRect() Rect                      { return Rect{X: 220, Y: 88, W: 250, H: 16} }
func sfxSliderRect() Rect                      { return Rect{X: 220, Y: 128, W: 250, H: 16} }
func (s *settingsScene) fullscreenRect() Rect  { return Rect{X: 220, Y: 162, W: 120, H: 26} }
func (s *settingsScene) muteToggleRect() Rect  { return Rect{X: 220, Y: 198, W: 120, H: 26} }
func (s *settingsScene) clearRect() Rect       { return Rect{X: 220, Y: 242, W: 190, H: 28} }
func (s *settingsScene) cancelClearRect() Rect { return Rect{X: 420, Y: 242, W: 70, H: 28} }

func (s *settingsScene) Update(g *Game, dt float64) {
	if s.msgT > 0 {
		s.msgT -= dt
		if s.msgT <= 0 {
			s.msg = ""
		}
	}
	s.hover = -1
	if s.backRect.Contains(g.mx, g.my) {
		s.hover = 11
	} else if s.muteRect.Contains(g.mx, g.my) {
		s.hover = 12
	} else if s.fullscreenRect().Contains(g.mx, g.my) {
		s.hover = 1
	} else if s.muteToggleRect().Contains(g.mx, g.my) {
		s.hover = 2
	} else if s.clearRect().Contains(g.mx, g.my) {
		s.hover = 3
	} else if s.confirm && s.cancelClearRect().Contains(g.mx, g.my) {
		s.hover = 4
	} else if bgmSliderRect().Contains(g.mx, g.my) || (s.dragging == 0 && ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft)) {
		s.hover = 0
	} else if sfxSliderRect().Contains(g.mx, g.my) || (s.dragging == 1 && ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft)) {
		s.hover = 0
	}

	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		if s.confirm {
			s.confirm = false
			g.audio.PlaySfx("ui_click")
			return
		}
		g.audio.PlaySfx("ui_click")
		s.returnTo()
		return
	}
	// Slider dragging.
	if g.mouseLeftJust {
		br, sr := bgmSliderRect(), sfxSliderRect()
		if br.Inset(-6).Contains(g.mx, g.my) {
			s.dragging = 0
		} else if sr.Inset(-6).Contains(g.mx, g.my) {
			s.dragging = 1
		} else {
			s.dragging = -1
		}
	}
	if s.dragging >= 0 {
		if !ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
			s.dragging = -1
			g.persistSave()
		} else {
			r := bgmSliderRect()
			if s.dragging == 1 {
				r = sfxSliderRect()
			}
			v := clampF((g.mx-r.X)/r.W, 0, 1)
			// Snap to 5% steps for comfortable control.
			v = float64(int(v*20+0.5)) / 20.0
			if s.dragging == 0 {
				g.save.Settings.BGMVolume = v
			} else {
				g.save.Settings.SFXVolume = v
			}
			if g.audio != nil {
				g.audio.SetSettings(g.save.Settings)
			}
		}
	}

	if !g.mouseLeftJust {
		return
	}
	switch s.hover {
	case 11:
		g.audio.PlaySfx("ui_click")
		s.returnTo()
	case 12:
		g.ToggleMute()
	case 1:
		on := !ebiten.IsFullscreen()
		ebiten.SetFullscreen(on)
		g.save.Settings.Fullscreen = on
		g.persistSave()
		g.audio.PlaySfx("ui_click")
	case 2:
		g.ToggleMute()
	case 3:
		if !s.confirm {
			s.confirm = true
			g.audio.PlaySfx("ui_click")
		} else {
			settings := g.save.Settings
			ns := run.DefaultSave()
			ns.Settings = settings
			g.save = ns
			g.clearRun()
			g.persistSave()
			s.confirm = false
			s.msg = "存档已清空，进度、解锁与残局记录已重置"
			s.msgT = 3
			g.audio.PlaySfx("defeat")
		}
	case 4:
		s.confirm = false
		g.audio.PlaySfx("ui_click")
	}
}

func (s *settingsScene) Draw(g *Game, dst *ebiten.Image) {
	a := g.assets
	drawBackdrop(dst, a, "keyart/map_bg_640x360.png", 0, 0, LogicalW, LogicalH, ColDeep)
	drawButton(a, dst, s.backRect, "← 返回 Esc", StyleGhost, s.hover == 11, false, true)
	a.DrawText(dst, "设置", 320, 8, 12, ColGold, 1)
	shells := Rect{X: 486, Y: 6, W: 110, H: 24}
	drawPanelSoft(dst, shells, alpha(ColDeepDark, 0.7), alpha(ColMuted, 0.22))
	a.DrawAsset(dst, "ui/tide_shell.png", shells.X+14, shells.Y+12, 18)
	a.DrawText(dst, fmtShells(g.save.Shells), shells.X+28, shells.Y+5, 12, ColCream, 0)
	asset := "ui/sound_on.png"
	if g.save.Settings.Muted {
		asset = "ui/sound_off.png"
	}
	drawIconButton(a, dst, s.muteRect, asset, s.hover == 12, false)

	panel := Rect{X: 100, Y: 46, W: 440, H: 276}
	drawPanel(dst, panel, ColPanel, ColPanelLight)
	a.DrawText(dst, "声音", 120, 62, 12, ColMuted, 0)

	// BGM slider.
	a.DrawText(dst, "BGM 音量", 120, 88, 12, ColCream, 0)
	s.drawSlider(dst, bgmSliderRect(), g.save.Settings.BGMVolume, ColAqua, s.dragging == 0 || s.hover == 0)
	a.DrawText(dst, fmt.Sprintf("%d%%", int(g.save.Settings.BGMVolume*100+0.5)), 486, 88, 12, ColCream, 0)
	// SFX slider.
	a.DrawText(dst, "音效音量", 120, 128, 12, ColCream, 0)
	s.drawSlider(dst, sfxSliderRect(), g.save.Settings.SFXVolume, ColGold, s.dragging == 1 || s.hover == 0)
	a.DrawText(dst, fmt.Sprintf("%d%%", int(g.save.Settings.SFXVolume*100+0.5)), 486, 128, 12, ColCream, 0)

	// Fullscreen toggle.
	a.DrawText(dst, "全屏显示", 120, 168, 12, ColCream, 0)
	fsLabel := "关闭（窗口）"
	if ebiten.IsFullscreen() {
		fsLabel = "开启（F11）"
	}
	drawButton(a, dst, s.fullscreenRect(), fsLabel, StyleTab, s.hover == 1, ebiten.IsFullscreen(), true)
	// Mute toggle.
	a.DrawText(dst, "静音", 120, 204, 12, ColCream, 0)
	muteLabel := "声音开启"
	if g.save.Settings.Muted {
		muteLabel = "已静音"
	}
	drawButton(a, dst, s.muteToggleRect(), muteLabel, StyleTab, s.hover == 2, g.save.Settings.Muted, true)

	// Clear save inline confirmation (no nested dialog).
	vg.FillRect(dst, 112, 234, 416, 1, alpha(ColMuted, 0.22), false)
	a.DrawText(dst, "清空存档", 120, 250, 12, ColWarn, 0)
	if !s.confirm {
		drawButton(a, dst, s.clearRect(), "清空存档…", StyleDanger, s.hover == 3, false, true)
	} else {
		drawButton(a, dst, s.clearRect(), "再次点击确认清空", StyleDanger, s.hover == 3, true, true)
		drawButton(a, dst, s.cancelClearRect(), "取消", StyleSecondary, s.hover == 4, false, true)
	}
	hint := "将清空潮汐贝、舰队/进阶解锁、每日记录与当前航程。"
	if s.confirm {
		hint = "此操作不可恢复！再次点击红色按钮确认。"
	}
	a.DrawParagraph(dst, hint, 120, 278, 400, 12, 15, alpha(ColMuted, 0.9))

	a.DrawText(dst, "拖动滑块调节音量 · 设置即时保存 · Esc 返回", 320, 334, 12, alpha(ColMuted, 0.75), 1)
	if s.msg != "" && s.msgT > 0 {
		al := float32(clampF(s.msgT*2.5, 0, 1))
		w := a.TextWidth(s.msg, 12) + 24
		r := Rect{X: 320 - w/2, Y: 300, W: w, H: 22}
		drawPanelSoft(dst, r, alpha(ColBlack, 0.9*al), alpha(ColGold, 0.8*al))
		a.DrawText(dst, s.msg, 320, 304, 12, alpha(ColCream, al), 1)
	}
}

func (s *settingsScene) drawSlider(dst *ebiten.Image, r Rect, v float64, clr interface {
	RGBA() (uint32, uint32, uint32, uint32)
}, hot bool) {
	vg.FillRect(dst, float32(r.X), float32(r.Y+4), float32(r.W), 8, ColDeepDark, false)
	vg.FillRect(dst, float32(r.X), float32(r.Y+4), float32(r.W*v), 8, clr, false)
	vg.StrokeRect(dst, float32(r.X)+0.5, float32(r.Y+4.5), float32(r.W)-1, 7, 1, alpha(ColCream, 0.35), false)
	kx := r.X + r.W*v
	col := ColCream
	if hot {
		col = ColGold
	}
	vg.FillRect(dst, float32(kx-4), float32(r.Y-1), 8, 18, ColDeepDark, false)
	vg.FillRect(dst, float32(kx-3), float32(r.Y), 6, 16, col, false)
}
