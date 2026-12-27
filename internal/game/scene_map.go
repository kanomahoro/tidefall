package game

import (
	"fmt"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"tidefall/internal/core"
	"tidefall/internal/game/vg"
	"tidefall/internal/relic"
	"tidefall/internal/run"
)

type mapScene struct {
	g        *Game
	choices  []int
	sel      int
	hoverID  int
	time     float64
	backRect Rect
	muteRect Rect
	toastMsg string
	toastT   float64
}

func newMapScene(g *Game) *mapScene {
	s := &mapScene{g: g, hoverID: -1, backRect: Rect{X: 8, Y: 6, W: 92, H: 24}, muteRect: Rect{X: 602, Y: 6, W: 28, H: 24}}
	s.refreshChoices()
	return s
}

func (s *mapScene) Enter(g *Game) { g.audio.PlayBGM(bgmTheme) }

func (s *mapScene) refreshChoices() {
	if s.g.run != nil {
		s.choices = s.g.run.Choices()
	}
	if s.sel < 0 || s.sel >= len(s.choices) {
		s.sel = 0
	}
}

func (s *mapScene) toMenu() {
	s.g.persistRun()
	s.g.toMainMenu()
}

func mapLayerX(layer int) float64 {
	xs := []float64{76, 204, 332, 460, 588}
	if layer < 0 || layer >= len(xs) {
		return 0
	}
	return xs[layer]
}

func (s *mapScene) nodeYPositions(layer, count int) []float64 {
	switch count {
	case 1:
		return []float64{206}
	case 2:
		return []float64{160, 244}
	default:
		// Leave room above the top node for the "当前" label below the info bar,
		// and below the bottom node for its label above the footer hint.
		return []float64{142, 218, 294}
	}
}

func (s *mapScene) nodeCenter(node run.MapNode) (float64, float64) {
	count := len(s.g.run.Map.Layers[node.Layer])
	ys := s.nodeYPositions(node.Layer, count)
	y := 206.0
	if node.Slot >= 0 && node.Slot < len(ys) {
		y = ys[node.Slot]
	}
	return mapLayerX(node.Layer), y
}

func mapNodeIcon(n run.MapNode, act int) string {
	switch n.Type {
	case run.NodeBattle:
		return "nodes/node_battle.png"
	case run.NodeElite:
		return "nodes/node_elite.png"
	case run.NodeHarbor:
		return "nodes/node_harbor.png"
	case run.NodeShrine:
		return "nodes/node_shrine.png"
	case run.NodeBoss:
		switch run.BossKindForAct(act) {
		case core.PiecePincer:
			return "bosses/boss_pincer.png"
		case core.PieceVortex:
			return "bosses/boss_vortex.png"
		default:
			return "bosses/boss_eye.png"
		}
	}
	return "nodes/node_battle.png"
}

func (s *mapScene) isChoice(id int) bool {
	for _, c := range s.choices {
		if c == id {
			return true
		}
	}
	return false
}

func (s *mapScene) Update(g *Game, dt float64) {
	s.time += dt
	if s.toastT > 0 {
		s.toastT -= dt
		if s.toastT <= 0 {
			s.toastMsg = ""
		}
	}
	r := g.run
	if r == nil {
		g.toMainMenu()
		return
	}
	s.refreshChoices()
	s.hoverID = -1
	if _, ok := s.nodeAt(g.mx, g.my); ok {
		for _, n := range r.Map.Nodes {
			cx, cy := s.nodeCenter(n)
			dx, dy := g.mx-cx, g.my-cy
			if dx*dx+dy*dy <= 32*32 {
				s.hoverID = n.ID
				break
			}
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) || (g.mouseLeftJust && s.backRect.Contains(g.mx, g.my)) {
		if g.mouseLeftJust && s.backRect.Contains(g.mx, g.my) {
			g.audio.PlaySfx("ui_click")
		}
		s.toMenu()
		return
	}
	if g.mouseLeftJust && s.muteRect.Contains(g.mx, g.my) {
		g.ToggleMute()
		return
	}
	if len(s.choices) > 0 {
		if inpututil.IsKeyJustPressed(ebiten.KeyArrowLeft) || inpututil.IsKeyJustPressed(ebiten.KeyArrowUp) {
			s.sel = (s.sel + len(s.choices) - 1) % len(s.choices)
			g.audio.PlaySfx("ui_click")
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyArrowRight) || inpututil.IsKeyJustPressed(ebiten.KeyArrowDown) {
			s.sel = (s.sel + 1) % len(s.choices)
			g.audio.PlaySfx("ui_click")
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeySpace) {
			s.choose(s.choices[s.sel], g)
			return
		}
	}
	if g.mouseLeftJust && s.hoverID >= 0 && s.isChoice(s.hoverID) {
		s.choose(s.hoverID, g)
	}
}

func (s *mapScene) nodeAt(mx, my float64) (int, bool) {
	r := s.g.run
	if r == nil {
		return 0, false
	}
	for _, n := range r.Map.Nodes {
		cx, cy := s.nodeCenter(n)
		dx, dy := mx-cx, my-cy
		if dx*dx+dy*dy <= 31*31 {
			return n.ID, true
		}
	}
	return 0, false
}

func (s *mapScene) choose(id int, g *Game) {
	if !s.isChoice(id) {
		return
	}
	if err := g.run.ChooseNode(id); err != nil {
		s.toastMsg = "无法前往：" + err.Error()
		s.toastT = 2.2
		g.audio.PlaySfx("ui_click")
		return
	}
	g.audio.PlaySfx("relic_pick")
	g.persistRun()
	node := g.run.CurrentNode()
	if node != nil && node.Type == run.NodeBoss {
		// Boss roar accompanies the encounter intro; the battle scene plays BGM.
		g.audio.PlaySfx("boss_roar")
	}
	g.routeRun()
}

func (s *mapScene) Draw(g *Game, dst *ebiten.Image) {
	a := g.assets
	r := g.run
	if r == nil {
		return
	}
	drawBackdrop(dst, a, "keyart/map_bg_640x360.png", 0, 0, LogicalW, LogicalH, ColDeep)
	// Subtle sea-chart grid.
	for i := 0; i < 9; i++ {
		x := float32(i * 80)
		vg.StrokeLine(dst, x, 96, x, 336, 1, alpha(ColMuted, 0.045), false)
	}
	for i := 0; i < 5; i++ {
		y := float32(112 + i*52)
		vg.StrokeLine(dst, 0, y, LogicalW, y, 1, alpha(ColMuted, 0.045), false)
	}

	// Top bar.
	drawButton(a, dst, s.backRect, "← 返回 Esc", StyleGhost, s.backRect.Contains(g.mx, g.my), false, true)
	a.DrawText(dst, run.ActNameWithCycle(r.Act, r.Cycle), 320, 7, 12, ColGold, 1)
	shells := Rect{X: 486, Y: 6, W: 110, H: 24}
	drawPanelSoft(dst, shells, alpha(ColDeepDark, 0.7), alpha(ColMuted, 0.22))
	a.DrawAsset(dst, "ui/tide_shell.png", shells.X+14, shells.Y+12, 18)
	a.DrawText(dst, fmtShells(g.totalShells()), shells.X+28, shells.Y+5, 12, ColCream, 0)
	asset := "ui/sound_on.png"
	if g.save.Settings.Muted {
		asset = "ui/sound_off.png"
	}
	drawIconButton(a, dst, s.muteRect, asset, s.muteRect.Contains(g.mx, g.my), false)

	// Status strip: hull, act, relics.
	strip := Rect{X: 8, Y: 34, W: 624, H: 26}
	drawPanelSoft(dst, strip, alpha(ColPanel, 0.75), alpha(ColPanelLight, 0.6))
	a.DrawText(dst, "船壳", 16, 40, 12, ColMuted, 0)
	for i := 0; i < r.HullMax && i < 5; i++ {
		al := 0.28
		if i < r.Hull {
			al = 1
		}
		a.DrawAssetAlpha(dst, "ui/hull.png", 62+float64(i)*21, 47, 20, 1, 0, al)
	}
	a.DrawText(dst, fmt.Sprintf("%d/%d", r.Hull, r.HullMax), 170, 40, 12, ColCream, 0)
	a.DrawText(dst, "遗物", 214, 40, 12, ColMuted, 0)
	if len(r.Relics) == 0 {
		a.DrawText(dst, "无", 250, 40, 12, alpha(ColMuted, 0.8), 0)
	}
	for i, rid := range r.Relics {
		if i >= 9 {
			a.DrawText(dst, "+", 580, 40, 12, ColMuted, 0)
			break
		}
		d := relic.MustRelic(rid)
		a.DrawAsset(dst, d.Icon, 258+float64(i)*27, 47, 22)
	}
	a.DrawText(dst, fmt.Sprintf("战斗 %d", r.BattlesWon), 548, 40, 12, ColMuted, 2)

	// Hover/info panel above graph.
	info := Rect{X: 8, Y: 64, W: 624, H: 28}
	drawPanelSoft(dst, info, alpha(ColDeepDark, 0.6), alpha(ColMuted, 0.16))
	infoText := "选择下一层可达节点：每幕 3 场战斗 + 1 次服务 + Boss。"
	var hoverNode *run.MapNode
	if s.hoverID >= 0 {
		if n, ok := r.Map.Node(s.hoverID); ok {
			hoverNode = n
		}
	} else if len(s.choices) > 0 {
		if n, ok := r.Map.Node(s.choices[s.sel]); ok {
			hoverNode = n
		}
	}
	if hoverNode != nil {
		infoText = hoverNode.Name + "：" + hoverNode.Desc
		if s.isChoice(hoverNode.ID) {
			infoText += "  [可前往]"
		}
	}
	a.DrawText(dst, clipToWidth(a, infoText, 604), info.X+10, info.Y+7, 12, ColCream, 0)

	// Edges.
	reach := map[int]bool{}
	for _, id := range s.choices {
		reach[id] = true
	}
	for _, n := range r.Map.Nodes {
		if n.Layer >= len(r.Map.Layers)-1 {
			continue
		}
		x1, y1 := s.nodeCenter(n)
		for _, nid := range n.Next {
			nx, ok := r.Map.Node(nid)
			if !ok {
				continue
			}
			x2, y2 := s.nodeCenter(*nx)
			hot := nid == s.hoverID && reach[nid] && n.ID == r.Position
			if r.Position == -1 {
				hot = n.Layer == 0 && reach[nid] && nid == s.hoverID
			}
			col := alpha(ColPanelLight, 0.38)
			w := 1.4
			if n.Cleared || r.Position == n.ID || r.Position == -1 && n.Layer == 0 {
				if reach[nid] {
					col = alpha(ColGold, 0.55)
				}
			}
			if hot {
				col = ColGold
				w = 2.4
			}
			vg.StrokeLine(dst, float32(x1), float32(y1), float32(x2), float32(y2), float32(w), col, true)
		}
	}
	// Current position indicator edges.
	if r.Position >= 0 {
		if cur, ok := r.Map.Node(r.Position); ok {
			x1, y1 := s.nodeCenter(*cur)
			for _, id := range s.choices {
				nx, ok := r.Map.Node(id)
				if !ok {
					continue
				}
				x2, y2 := s.nodeCenter(*nx)
				col := alpha(ColGold, 0.85)
				w := 2.0
				if id == s.hoverID {
					col = ColCream
					w = 2.8
				}
				vg.StrokeLine(dst, float32(x1), float32(y1), float32(x2), float32(y2), float32(w), col, true)
			}
		}
	} else {
		// Start marker.
		vg.FillCircle(dst, 32, 206, 9, ColGold, true)
		vg.StrokeCircle(dst, 32, 206, 10, 1.5, ColCream, true)
		a.DrawText(dst, "出发", 32, 220, 12, ColMuted, 1)
		for _, id := range s.choices {
			nx, ok := r.Map.Node(id)
			if !ok {
				continue
			}
			x2, y2 := s.nodeCenter(*nx)
			col := alpha(ColGold, 0.85)
			if id == s.hoverID {
				col = ColCream
			}
			vg.StrokeLine(dst, 42, 206, float32(x2), float32(y2), 2, col, true)
		}
	}

	// Nodes.
	pulse := 0.5 + 0.5*math.Sin(s.time*4.5)
	for _, n := range r.Map.Nodes {
		cx, cy := s.nodeCenter(n)
		reachable := reach[n.ID]
		selected := len(s.choices) > 0 && s.choices[s.sel] == n.ID
		hovered := s.hoverID == n.ID
		current := r.Position == n.ID
		radius := 24.0
		fill := ColPanel
		border := alpha(ColPanelLight, 0.7)
		iconAlpha := 0.50
		if n.Cleared || (!reachable && !current) {
			fill = alpha(ColDeepDark, 0.9)
			iconAlpha = 0.42
		}
		if reachable {
			fill = ColPanelHi
			border = ColAqua
			iconAlpha = 1
			if selected || hovered {
				border = ColGold
				fill = brighten(ColPanelHi, 15)
			}
		}
		if current {
			border = ColCream
			iconAlpha = 1
		}
		if n.Type == run.NodeBoss {
			radius = 28
			if reachable {
				border = ColWarn
			}
		}
		if reachable {
			rr := radius + 4 + 3*pulse
			vg.StrokeCircle(dst, float32(cx), float32(cy), float32(rr), 2, alpha(border, float32(0.35+0.35*pulse)), true)
		}
		vg.FillCircle(dst, float32(cx), float32(cy), float32(radius), ColDeepDark, true)
		vg.FillCircle(dst, float32(cx), float32(cy), float32(radius-2), fill, true)
		vg.StrokeCircle(dst, float32(cx), float32(cy), float32(radius-1), 2.2, border, true)
		icon := mapNodeIcon(n, r.Act)
		iconSize := 40
		if n.Type == run.NodeBoss {
			iconSize = 50
		}
		if n.Cleared {
			// Cleared seal with checkmark over a dimmed icon.
			a.DrawAssetAlpha(dst, icon, cx, cy, iconSize, 1, 0, 0.35)
			vg.FillCircle(dst, float32(cx+15), float32(cy-15), 9, ColGreen, true)
			// Vector checkmark (the embedded font has no check glyph).
			vg.StrokeLine(dst, cx+10, cy-15, cx+14, cy-11, 2.2, ColDeepDark, true)
			vg.StrokeLine(dst, cx+14, cy-11, cx+20, cy-19, 2.2, ColDeepDark, true)
		} else {
			a.DrawAssetAlpha(dst, icon, cx, cy, iconSize, 1, 0, iconAlpha)
		}
		if current {
			a.DrawText(dst, "当前", cx, cy-radius-16, 12, ColCream, 1)
		}
		if n.Type == run.NodeBoss && reachable {
			a.DrawText(dst, "BOSS", cx, cy-radius-17, 12, ColWarn, 1)
		}
		lblCol := ColMuted
		if reachable {
			lblCol = ColCream
		}
		if selected || hovered {
			lblCol = ColGold
		}
		a.DrawTextShadowed(dst, n.Name, cx, cy+radius+5, 12, lblCol, 1)
	}
	a.DrawText(dst, "←→ 选择可达节点 · Enter 前往 · Esc 保存并返回", 320, 342, 12, alpha(ColMuted, 0.7), 1)
	if s.toastMsg != "" && s.toastT > 0 {
		al := float32(clampF(s.toastT*2.5, 0, 1))
		w := a.TextWidth(s.toastMsg, 12) + 24
		r := Rect{X: 320 - w/2, Y: 328, W: w, H: 22}
		drawPanelSoft(dst, r, alpha(ColBlack, 0.9*al), alpha(ColGold, 0.8*al))
		a.DrawText(dst, s.toastMsg, 320, 332, 12, alpha(ColCream, al), 1)
	}
}

func (s *mapScene) mouseJustMute(rect Rect) bool {
	if s.g.mouseLeftJust && rect.Contains(s.g.mx, s.g.my) {
		return true
	}
	return false
}

func clipToWidth(a *Assets, text string, maxW float64) string {
	lines := a.WrapText(text, 12, maxW)
	if len(lines) == 0 {
		return ""
	}
	if len(lines) == 1 {
		return lines[0]
	}
	if len(lines[1]) > 1 {
		return lines[0] + "…"
	}
	return lines[0] + lines[1]
}
