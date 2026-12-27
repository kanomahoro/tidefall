package game

import (
	"fmt"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"tidefall/internal/core"
	"tidefall/internal/enemy"
	"tidefall/internal/game/vg"
)

// Isometric-ish board projection constants. The 6x6 grid fits inside the
// 400x360 main board area (x 148..548).
const (
	TileSize    = 68
	StepX       = 30.0
	StepY       = 15.0
	GridCenterX = 348.0
	GridCenterY = 180.0
)

func cellAnchor(r, c int) (float64, float64) {
	return GridCenterX + float64(c-r)*StepX, GridCenterY + float64(r+c-5)*StepY
}

// posAnchor returns the fractional board anchor for interpolation.
func posAnchor(p PosF) (float64, float64) {
	return GridCenterX + (p.C-p.R)*StepX, GridCenterY + (p.R+p.C-5)*StepY
}

func cellLift(t core.Terrain) float64 {
	if t == core.High {
		return 10
	}
	return 0
}

// cellTopCenter returns the visual centre of a tile's top face.
func cellTopCenter(r, c int, t core.Terrain) (float64, float64) {
	x, y := cellAnchor(r, c)
	return x, y - cellLift(t)
}

// PickCell maps a logical mouse position to a board cell, accounting for the
// 10px High lift and piece bodies. Front cells win ties.
func PickCell(mx, my float64, board *[core.BoardSize][core.BoardSize]core.Terrain) (core.Pos, bool) {
	// Pass 1: top-face diamonds, front cells first. Doing this before the
	// looser sprite-body tolerance prevents a front piece's tall bounding box
	// from stealing clicks aimed at the top face of the cell behind it.
	for r := core.BoardSize - 1; r >= 0; r-- {
		for c := core.BoardSize - 1; c >= 0; c-- {
			ax, ay := cellAnchor(r, c)
			cy := ay - cellLift(board[r][c])
			dx, dy := mx-ax, my-cy
			if math.Abs(dx)/30.0+math.Abs(dy)/18.0 <= 1 {
				return core.Pos{R: r, C: c}, true
			}
		}
	}
	// Pass 2: side faces and sprite bodies (for clicks on upper parts of sprites).
	for r := core.BoardSize - 1; r >= 0; r-- {
		for c := core.BoardSize - 1; c >= 0; c-- {
			ax, ay := cellAnchor(r, c)
			cy := ay - cellLift(board[r][c])
			dx, dy := mx-ax, my-cy
			if math.Abs(dx) <= 25 && dy > -32 && dy <= 26 {
				return core.Pos{R: r, C: c}, true
			}
		}
	}
	return core.Pos{}, false
}

// HighlightKind styles candidate/action overlays.
type HighlightKind uint8

const (
	HlMove HighlightKind = iota + 1
	HlRaise
	HlTarget
	HlExtra
	HlScroll
	HlDanger
)

// PreviewOverlay holds a trial action and the event sequence it would produce.
type PreviewOverlay struct {
	Action core.Action
	Events []core.Event
}

// BoardUI describes everything the board renderer needs for one frame. When
// animating, Board/Pieces/Intents/Fx come from AnimPlayer.View(); otherwise
// they come directly from the authoritative state.
type BoardUI struct {
	Board       [core.BoardSize][core.BoardSize]core.Terrain
	Pieces      []core.Piece
	Intents     []core.Intent
	Warnings    map[core.Pos]bool
	Fx          *AnimFx
	Time        float64
	Idle        bool
	SelectedID  int
	HoverCell   core.Pos
	HasHover    bool
	Highlights  map[core.Pos]HighlightKind
	RaiseFirst  core.Pos
	HasFirst    bool
	Preview     *PreviewOverlay
	IntentActor int
	ActedIDs    map[int]bool
	TargetID    int // starred objective (daily puzzle)
}

// Vortex art geometry (shared by HUD layout and painter-order rendering).
const (
	vortexArtSize    = 78.0
	vortexArtCenterY = GridCenterY - 4
)

// BoardRenderer draws the board and its overlays with cached filtered sprites.
type BoardRenderer struct{}

// bossHUDLayout places the HP label above a boss's art box plus a centered
// crown to its left and sequence badges to its right, so none can overlap.
func bossHUDLayout(a *Assets, hp string, centerX, artTop float64) (hpTop, crownCX, crownCY, badgeX, badgeY float64) {
	w := a.TextWidth(hp, 12)
	hpTop = artTop - 16
	crownCX = centerX - w/2 - 4 - 8
	crownCY = hpTop + 5
	badgeX = centerX + w/2 + 8 + 8.5
	badgeY = hpTop + 6
	return
}

func drawBossHUD(dst *ebiten.Image, a *Assets, hp string, centerX, artTop float64) {
	hpTop, crownCX, crownCY, _, _ := bossHUDLayout(a, hp, centerX, artTop)
	w := a.TextWidth(hp, 12)
	plateX := centerX - w/2 - 24
	vg.FillRect(dst, float32(plateX), float32(hpTop-4), float32(w+28), 20, alpha(ColDeepDark, 0.78), false)
	vg.StrokeRect(dst, float32(plateX)+0.5, float32(hpTop-3.5), float32(w+27), 19, 1, alpha(ColGold, 0.45), false)
	a.DrawTextShadowed(dst, hp, centerX, hpTop, 12, ColGold, 1)
	a.DrawAsset(dst, "ui/boss_crown.png", crownCX, crownCY, 16)
}

func bossVisualAnchor(u BoardUI, p *core.Piece) (centerX, artTop float64) {
	if p.Kind == core.PieceVortex {
		return GridCenterX, vortexArtCenterY - vortexArtSize/2
	}
	x, yBase := posAnchor(PosF{R: float64(p.Pos.R), C: float64(p.Pos.C)})
	cy := yBase - cellLift(u.Board[p.Pos.R][p.Pos.C]) - 9
	return x, cy - 27
}

func drawVortexLayer(dst *ebiten.Image, a *Assets, u BoardUI) {
	for i := range u.Pieces {
		p := &u.Pieces[i]
		if !p.Alive || p.Kind != core.PieceVortex {
			continue
		}
		if u.Fx != nil && u.Fx.Hidden[p.ID] {
			continue
		}
		pulse := 1 + 0.035*math.Sin(u.Time*2.2)
		a.DrawAssetAlpha(dst, "bosses/boss_vortex.png", GridCenterX, vortexArtCenterY, int(vortexArtSize), pulse, 0, 1)
		drawBossHUD(dst, a, fmt.Sprintf("HP %d/%d", p.HP, p.MaxHP), GridCenterX, vortexArtCenterY-vortexArtSize/2)
		return
	}
}

func tileAsset(t core.Terrain, warning bool) string {
	switch t {
	case core.Water:
		return "tiles/water.png"
	case core.High:
		return "tiles/high.png"
	default:
		if warning {
			return "tiles/land_warning.png"
		}
		return "tiles/land.png"
	}
}

func (BoardRenderer) Draw(dst *ebiten.Image, a *Assets, u BoardUI) {
	// 1. Tiles and pieces in painter order row 0 → 5.
	// Collect active sprite visuals by rounded visual cell.
	type vis struct {
		p       core.Piece
		r, c    float64
		scale   float64
		alpha   float64
		ghost   bool
		rot     float64
		offsetY float64
	}
	byCell := map[core.Pos][]vis{}
	for _, p := range u.Pieces {
		if !p.Alive || p.Fixed {
			continue
		}
		if u.Fx != nil && u.Fx.Hidden[p.ID] {
			continue
		}
		r, c := float64(p.Pos.R), float64(p.Pos.C)
		if u.Fx != nil {
			if pf, ok := u.Fx.Pos[p.ID]; ok {
				r, c = pf.R, pf.C
			}
		}
		scale := 1.0
		if u.Fx != nil && u.Fx.Scale[p.ID] != 0 {
			scale = u.Fx.Scale[p.ID]
		}
		alpha := 1.0
		if u.ActedIDs[p.ID] && !u.Idle {
			alpha = 0.55
		}
		key := core.Pos{R: clampInt(int(math.Round(r)), 0, 5), C: clampInt(int(math.Round(c)), 0, 5)}
		byCell[key] = append(byCell[key], vis{p: p, r: r, c: c, scale: scale, alpha: alpha})
	}
	if u.Fx != nil {
		for _, g := range u.Fx.Ghosts {
			key := core.Pos{R: clampInt(int(math.Round(g.R)), 0, 5), C: clampInt(int(math.Round(g.C)), 0, 5)}
			byCell[key] = append(byCell[key], vis{
				p: core.Piece{Kind: g.Kind, Team: g.Team}, r: g.R, c: g.C, scale: g.Scale, alpha: g.Alpha, ghost: true, rot: g.Rot, offsetY: g.OffsetY,
			})
		}
	}

	for r := 0; r < core.BoardSize; r++ {
		// Vortex spans the central deep-water hole; draw it after the back rows
		// so foreground pieces on rows 4-5 are not covered by the sprite.
		if r == 4 {
			drawVortexLayer(dst, a, u)
		}
		for c := 0; c < core.BoardSize; c++ {
			pos := core.Pos{R: r, C: c}
			t := u.Board[r][c]
			ax, ay := cellAnchor(r, c)
			lift := cellLift(t)
			dropP := 0.0
			if u.Fx != nil {
				dropP = u.Fx.Drop[pos]
			}
			dropOff := dropP * 10
			name := tileAsset(t, u.Warnings[pos] && t != core.Water)
			if img := a.SizedSquare(name, TileSize); img != nil {
				op := &ebiten.DrawImageOptions{}
				op.GeoM.Translate(ax-TileSize/2, ay-31-lift+dropOff)
				if dropP > 0 {
					op.ColorScale.ScaleAlpha(float32(1 - 0.72*dropP))
				}
				dst.DrawImage(img, op)
			}
			// Water shimmer / warning pulse overlay.
			if t == core.Water && !u.Idle {
				pulse := 0.10 + 0.06*math.Sin(u.Time*1.6+float64(r+c)*0.8)
				drawDiamond(dst, ax, ay-1, 25, 12, alpha(ColAqua, float32(pulse)), nil, 0)
			}
			if u.Warnings[pos] {
				p := 0.65 + 0.35*math.Sin(u.Time*5+float64(r+c))
				drawDiamond(dst, ax, ay-lift, 29, 15, alpha(ColWarn, float32(0.10+0.10*p)), alpha(ColWarn, float32(0.55+0.4*p)), 2)
			}
			// Sprites sitting on this visual cell.
			for _, v := range byCell[pos] {
				x, yBase := posAnchor(PosF{R: v.r, C: v.c})
				vr := clampInt(int(math.Round(v.r)), 0, 5)
				vc := clampInt(int(math.Round(v.c)), 0, 5)
				vLift := cellLift(u.Board[vr][vc])
				isVortex := v.p.Kind == core.PieceVortex
				if isVortex {
					continue
				}
				size := 46
				if v.p.Kind == core.PiecePincer || v.p.Kind == core.PieceEye {
					size = 54
				}
				cx := x
				cy := yBase - vLift - 9 + v.offsetY + dropOff
				spriteAlpha := v.alpha
				if dropP > 0 && !v.ghost {
					spriteAlpha *= 1 - 0.45*dropP
				}
				// Hover/selected feet accent.
				if !v.ghost && v.p.ID == u.SelectedID {
					pulse := 0.7 + 0.3*math.Sin(u.Time*6)
					drawDiamond(dst, x, yBase-vLift+2, 25, 12, alpha(ColGold, float32(0.16*pulse)), alpha(ColGold, float32(0.9*pulse)), 2)
				}
				if v.p.Team == core.TeamPlayer && v.p.Armor > 0 && !v.ghost {
					vg.StrokeCircle(dst, float32(x), float32(yBase-vLift+3), 15, 2.2, alpha(ColGold, 0.9*float32(v.alpha)), true)
				}
				if !v.ghost && v.p.ID == u.TargetID && u.TargetID != 0 {
					pulse := 0.7 + 0.3*math.Sin(u.Time*6)
					drawDiamond(dst, x, yBase-vLift, 29, 15, alpha(ColGold, float32(0.10+0.10*pulse)), alpha(ColGold, float32(0.75+0.25*pulse)), 2.2)
				}
				asset := PieceAsset(string(v.p.Kind))
				a.DrawAssetAlpha(dst, asset, cx, cy, size, v.scale, v.rot, spriteAlpha)
				if v.ghost {
					continue
				}
				// Shield badge.
				if v.p.Armor > 0 {
					a.DrawAssetAlpha(dst, "ui/armor_shield.png", cx+16, cy-17, 19, 1, 0, spriteAlpha)
					if v.p.Armor > 1 {
						a.DrawTextShadowed(dst, fmt.Sprintf("%d", v.p.Armor), cx+20, cy-16, 12, ColCream, 1)
					}
				}
				// Elite affix badge.
				if v.p.Team == core.TeamEnemy && v.p.Elite {
					lbl := "精"
					if v.p.Affix == enemy.AffixHydro {
						lbl = "水"
					} else if v.p.Affix == enemy.AffixShield {
						lbl = "盾"
					}
					a.DrawTextShadowed(dst, lbl, cx-17, cy+12, 12, ColGold, 1)
				}
				if !v.ghost && v.p.ID == u.TargetID && u.TargetID != 0 {
					a.DrawTextShadowed(dst, "★", cx, cy-float64(size)/2-12, 12, ColGold, 1)
				}
				// Boss HP readout.
				if v.p.Kind.IsBoss() {
					hpTxt := fmt.Sprintf("HP %d/%d", v.p.HP, v.p.MaxHP)
					drawBossHUD(dst, a, hpTxt, cx, cy-float64(size)/2)
				}
			}
		}
	}

	if u.Idle {
		return
	}

	// 2. Highlights.
	for pos, kind := range u.Highlights {
		if !pos.Valid() {
			continue
		}
		ax, ay := cellTopCenter(pos.R, pos.C, u.Board[pos.R][pos.C])
		var fill, stroke color.NRGBA
		switch kind {
		case HlMove:
			fill = alpha(ColCream, 0.09)
			stroke = alpha(ColCream, 0.72)
		case HlRaise:
			fill = alpha(ColGreen, 0.14)
			stroke = alpha(ColGreen, 0.9)
		case HlTarget:
			fill = alpha(ColGold, 0.15)
			stroke = alpha(ColGold, 0.95)
		case HlExtra:
			fill = alpha(ColGreen, 0.26)
			stroke = ColCream
		case HlScroll:
			fill = alpha(ColAqua, 0.14)
			stroke = alpha(ColAqua, 0.9)
		default:
			fill = alpha(ColWarn, 0.12)
			stroke = alpha(ColWarn, 0.85)
		}
		drawDiamond(dst, ax, ay, 27, 14, fill, stroke, 1.8)
		if kind == HlRaise {
			a.DrawTextShadowed(dst, "▲", ax, ay-14, 12, ColGreen, 1)
		}
		if kind == HlTarget {
			pulse := 0.7 + 0.3*math.Sin(u.Time*7)
			drawDiamond(dst, ax, ay, 24+pulse*2, 12+pulse, nil, stroke, 2)
		}
	}
	if u.HasFirst && u.RaiseFirst.Valid() {
		ax, ay := cellTopCenter(u.RaiseFirst.R, u.RaiseFirst.C, u.Board[u.RaiseFirst.R][u.RaiseFirst.C])
		drawDiamond(dst, ax, ay, 27, 14, alpha(ColGold, 0.24), ColGold, 2.4)
		a.DrawTextShadowed(dst, "▲", ax, ay-14, 12, ColCream, 1)
	}

	// 3. Hover cell outline.
	if u.HasHover && u.HoverCell.Valid() {
		ax, ay := cellTopCenter(u.HoverCell.R, u.HoverCell.C, u.Board[u.HoverCell.R][u.HoverCell.C])
		drawDiamond(dst, ax, ay, 27, 14, nil, alpha(ColCream, 0.85), 1.5)
	}

	// 4. Locked enemy intents.
	drawIntents(dst, a, u)

	// 5. Hover candidate preview arrows and event iconography.
	if u.Preview != nil {
		drawPreview(dst, a, u, *u.Preview)
	}
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// ---- intent telegraphs ------------------------------------------------------

func drawSeqBadge(dst *ebiten.Image, a *Assets, x, y float64, n int, highlight bool, dim bool) {
	fill := ColEnemy
	if dim {
		fill = ColDim
	}
	if highlight && !dim {
		fill = mustHex("#FF8A5B")
	}
	vg.FillCircle(dst, float32(x), float32(y), 8.5, ColDeepDark, true)
	vg.FillCircle(dst, float32(x), float32(y), 7.5, fill, true)
	vg.StrokeCircle(dst, float32(x), float32(y), 8, 1.2, ColCream, true)
	a.DrawText(dst, fmt.Sprintf("%d", n), x, y-6.5, 12, ColCream, 1)
}

func clampBoardPoint(x, y float64) (float64, float64) {
	return clampF(x, 158, 538), clampF(y, 66, 314)
}

func drawArrowBetween(dst *ebiten.Image, x1, y1, x2, y2 float64, clr color.Color, width, dash, gap, head float64) {
	x2, y2 = clampBoardPoint(x2, y2)
	// Shorten the shaft slightly so the line starts inside the source cell.
	dx, dy := x2-x1, y2-y1
	l := math.Hypot(dx, dy)
	if l < 6 {
		return
	}
	sx, sy := x1+dx/l*8, y1+dy/l*8
	drawDashedLine(dst, sx, sy, x2, y2, dash, gap, width, clr, true, head)
}

func solidArrowBetween(dst *ebiten.Image, x1, y1, x2, y2 float64, clr color.Color, width, head float64) {
	x2, y2 = clampBoardPoint(x2, y2)
	dx, dy := x2-x1, y2-y1
	l := math.Hypot(dx, dy)
	if l < 2 {
		return
	}
	ux, uy := dx/l, dy/l
	sx, sy := x1, y1
	ex, ey := x2-ux*head*0.7, y2-uy*head*0.7
	vg.StrokeLine(dst, float32(sx), float32(sy), float32(ex), float32(ey), float32(width), clr, true)
	px, py := -uy*head*0.5, ux*head*0.5
	var p vector.Path
	p.MoveTo(float32(x2), float32(y2))
	p.LineTo(float32(x2-ux*head+px), float32(y2-uy*head+py))
	p.LineTo(float32(x2-ux*head-px), float32(y2-uy*head-py))
	p.Close()
	vg.FillPath(dst, &p, clr, true)
}

func drawIntents(dst *ebiten.Image, a *Assets, u BoardUI) {
	if len(u.Intents) == 0 {
		return
	}
	pulse := 0.72 + 0.28*math.Sin(u.Time*4.5)
	actors := map[int]*core.Piece{}
	for i := range u.Pieces {
		p := &u.Pieces[i]
		if p.Alive {
			actors[p.ID] = p
		}
	}
	badgeCount := map[int]int{}
	for _, in := range u.Intents {
		actor := actors[in.ActorID]
		valid := actor != nil && actor.Pos == in.Origin
		hot := in.ActorID == u.IntentActor
		clr := alpha(ColEnemy, 0.92)
		if hot {
			clr = mustHex("#FF9B85")
		}
		if !valid {
			clr = alpha(ColDim, 0.8)
		}
		// Sequence badge near the actor/origin.
		bx, by := cellTopCenter(in.Origin.R, in.Origin.C, u.Board[in.Origin.R][in.Origin.C])
		if actor != nil {
			bx, by = boardSpriteCenter(u, actor)
		}
		off := float64(badgeCount[in.ActorID]) * 18
		badgeCount[in.ActorID]++
		if actor != nil && actor.Kind.IsBoss() {
			hp := fmt.Sprintf("HP %d/%d", actor.HP, actor.MaxHP)
			centerX, artTop := bossVisualAnchor(u, actor)
			_, _, _, bx, by = bossHUDLayout(a, hp, centerX, artTop)
			bx += off
			drawSeqBadge(dst, a, bx, by, in.Seq, hot, !valid)
		} else {
			drawSeqBadge(dst, a, bx-20-off, by-24, in.Seq, hot, !valid)
		}
		if !valid {
			drawDiamond(dst, bx, by+8, 22, 11, nil, alpha(ColDim, 0.7), 2)
			a.DrawTextShadowed(dst, "×", bx, by+1, 12, ColCream, 1)
			continue
		}
		switch in.Kind {
		case core.IntentPush:
			tx, ty := cellTopCenter(in.Target.R, in.Target.C, u.Board[in.Target.R][in.Target.C])
			drawDiamond(dst, tx, ty, 25, 12.5, alpha(ColWarn, float32(0.14*pulse+0.08)), alpha(ColEnemy, 0.9), 1.8)
			dx, dy := float64(in.Dir.R), float64(in.Dir.C)
			ex, ey := tx+float64(in.Dir.C-in.Dir.R)*StepX*float64(max(1, in.Amount))*0.95, ty+float64(in.Dir.R+in.Dir.C)*StepY*float64(max(1, in.Amount))*0.95
			_ = dx
			_ = dy
			drawArrowBetween(dst, tx, ty, ex, ey, clr, 2.4, 5, 3, 9)
		case core.IntentMovePush:
			px, py := cellTopCenter(in.Origin.R, in.Origin.C, u.Board[in.Origin.R][in.Origin.C])
			for _, step := range in.Path {
				sx, sy := cellTopCenter(step.R, step.C, u.Board[step.R][step.C])
				drawDiamond(dst, sx, sy, 24, 12, alpha(ColEnemy, 0.07), alpha(ColEnemy, 0.55), 1.2)
				drawDashedLine(dst, px, py, sx, sy, 4, 3, 1.8, alpha(ColEnemy, 0.75), true, 7)
				px, py = sx, sy
			}
			if in.Note == "move" {
				if len(in.Path) > 0 {
					sx, sy := cellTopCenter(in.Path[len(in.Path)-1].R, in.Path[len(in.Path)-1].C, u.Board[in.Path[len(in.Path)-1].R][in.Path[len(in.Path)-1].C])
					drawDiamond(dst, sx, sy, 26, 13, alpha(ColWarn, float32(0.12+0.08*pulse)), alpha(ColEnemy, 0.85), 1.8)
				}
			} else {
				tx, ty := cellTopCenter(in.Target.R, in.Target.C, u.Board[in.Target.R][in.Target.C])
				drawDiamond(dst, tx, ty, 25, 12.5, alpha(ColWarn, float32(0.14*pulse+0.08)), alpha(ColEnemy, 0.9), 1.8)
				ex, ey := tx+float64(in.Dir.C-in.Dir.R)*StepX*float64(max(1, in.Amount))*0.95, ty+float64(in.Dir.R+in.Dir.C)*StepY*float64(max(1, in.Amount))*0.95
				drawArrowBetween(dst, tx, ty, ex, ey, clr, 2.4, 5, 3, 9)
			}
		case core.IntentLeapPush:
			ox, oy := cellTopCenter(in.Origin.R, in.Origin.C, u.Board[in.Origin.R][in.Origin.C])
			if len(in.Path) > 0 {
				lp := in.Path[len(in.Path)-1]
				lx, ly := cellTopCenter(lp.R, lp.C, u.Board[lp.R][lp.C])
				// Curved leap arc.
				var path vector.Path
				path.MoveTo(float32(ox), float32(oy))
				ctrlX, ctrlY := (ox+lx)/2, math.Min(oy, ly)-48
				path.QuadTo(float32(ctrlX), float32(ctrlY), float32(lx), float32(ly))
				vg.StrokePath(dst, &path, 1.8, clr, true)
				drawDiamond(dst, lx, ly, 25, 12.5, alpha(ColEnemy, 0.15), alpha(ColEnemy, 0.9), 1.8)
				if in.Note != "move" {
					tx, ty := cellTopCenter(in.Target.R, in.Target.C, u.Board[in.Target.R][in.Target.C])
					drawDiamond(dst, tx, ty, 25, 12.5, alpha(ColWarn, float32(0.14*pulse+0.08)), alpha(ColEnemy, 0.9), 1.8)
					ex, ey := tx+float64(in.Dir.C-in.Dir.R)*StepX*float64(max(1, in.Amount))*0.95, ty+float64(in.Dir.R+in.Dir.C)*StepY*float64(max(1, in.Amount))*0.95
					drawArrowBetween(dst, tx, ty, ex, ey, clr, 2.4, 5, 3, 9)
				}
			}
		case core.IntentRowSweep:
			row := in.Origin.R
			if len(in.Cells) > 0 {
				row = in.Cells[0].R
			}
			// Highlight the whole swept row.
			var sx1, sy1, sx2, sy2 float64
			for c := 0; c < core.BoardSize; c++ {
				x, y := cellTopCenter(row, c, u.Board[row][c])
				drawDiamond(dst, x, y, 27, 14, alpha(ColWarn, float32(0.08+0.06*pulse)), alpha(ColEnemy, 0.5), 1.3)
			}
			if in.Dir.C > 0 {
				sx1, sy1 = cellTopCenter(row, 0, u.Board[row][0])
				sx2, sy2 = cellTopCenter(row, 5, u.Board[row][5])
				sx2 += 20
			} else {
				sx1, sy1 = cellTopCenter(row, 5, u.Board[row][5])
				sx2, sy2 = cellTopCenter(row, 0, u.Board[row][0])
				sx2 -= 20
			}
			drawArrowBetween(dst, sx1, sy1-6, sx2, sy2-6, clr, 2.8, 7, 4, 10)
		case core.IntentSlam:
			for _, cpos := range in.Cells {
				if !cpos.Valid() {
					continue
				}
				x, y := cellTopCenter(cpos.R, cpos.C, u.Board[cpos.R][cpos.C])
				drawDiamond(dst, x, y, 26, 13, alpha(ColWarn, float32(0.18+0.12*pulse)), alpha(ColEnemy, 0.9), 2)
				// Starburst marker.
				for k := 0; k < 4; k++ {
					ang := float64(k)*math.Pi/4 + 0.2
					dx, dy := math.Cos(ang)*10, math.Sin(ang)*7
					vg.StrokeLine(dst, float32(x-dx), float32(y-dy), float32(x+dx), float32(y+dy), 1.6, alpha(ColGold, 0.9), true)
				}
				a.DrawTextShadowed(dst, "砸", x, y-20, 12, ColGold, 1)
			}
		case core.IntentVortexPull:
			a.DrawTextShadowed(dst, "向心拉拽", GridCenterX, GridCenterY-72, 12, ColWarn, 1)
			// Eight inward arrows along the four axes.
			for _, d := range []struct {
				x, y, tx, ty float64
			}{
				{176, 130, 290, 160}, {520, 130, 406, 160},
				{176, 242, 290, 196}, {520, 242, 406, 196},
			} {
				drawArrowBetween(dst, d.x, d.y, d.tx, d.ty, alpha(ColEnemy, 0.85), 2, 5, 3, 8)
			}
			_ = pulse
		case core.IntentSummon:
			sx, sy := boardSpriteCenter(u, actor)
			// Extra circular "召" badge next to the sequence badge.
			vector.FillCircle(dst, float32(sx+21), float32(sy-24), 8.5, ColDeepDark, true)
			vector.FillCircle(dst, float32(sx+21), float32(sy-24), 7.5, ColGold, true)
			vector.StrokeCircle(dst, float32(sx+21), float32(sy-24), 8, 1.2, ColCream, true)
			a.DrawText(dst, "召", sx+21, sy-30.5, 12, ColDeepDark, 1)
			a.DrawTextShadowed(dst, "召唤炮手", sx, sy-46, 12, ColGold, 1)
			drawDiamond(dst, GridCenterX, GridCenterY+58, 34, 17, nil, alpha(ColGold, 0.75), 2)
		}
	}
}

func findVortex(pieces []core.Piece) *core.Piece {
	for i := range pieces {
		if pieces[i].Alive && pieces[i].Kind == core.PieceVortex {
			return &pieces[i]
		}
	}
	return nil
}

func boardSpriteCenter(u BoardUI, p *core.Piece) (float64, float64) {
	if p.Kind == core.PieceVortex {
		return GridCenterX, GridCenterY - 10
	}
	x, y := cellTopCenter(p.Pos.R, p.Pos.C, u.Board[p.Pos.R][p.Pos.C])
	size := 46.0
	if p.Kind == core.PiecePincer || p.Kind == core.PieceEye {
		size = 54
	}
	return x, y - 9 - size*0.25
}

// ---- player preview rendering ----------------------------------------------

func drawPreview(dst *ebiten.Image, a *Assets, u BoardUI, pv PreviewOverlay) {
	act := pv.Action
	board := u.Board
	dirVec := func(from, to core.Pos) core.Pos {
		return core.Pos{R: core.Sign(to.R - from.R), C: core.Sign(to.C - from.C)}
	}
	pieceByID := func(id int) *core.Piece {
		for i := range u.Pieces {
			if u.Pieces[i].ID == id && u.Pieces[i].Alive {
				return &u.Pieces[i]
			}
		}
		return nil
	}
	arrowEnd := func(from core.Pos, dir core.Pos, steps int) (float64, float64) {
		x, y := cellTopCenter(from.R, from.C, board[from.R][from.C])
		return x + float64(dir.C-dir.R)*StepX*float64(steps)*0.95, y + float64(dir.R+dir.C)*StepY*float64(steps)*0.95
	}
	switch act.Type {
	case core.ActionMove:
		p := pieceByID(act.PieceID)
		if p != nil {
			x1, y1 := cellTopCenter(p.Pos.R, p.Pos.C, board[p.Pos.R][p.Pos.C])
			x2, y2 := cellTopCenter(act.To.R, act.To.C, board[act.To.R][act.To.C])
			solidArrowBetween(dst, x1, y1-12, x2, y2-12, ColCream, 2.4, 9)
			drawDiamond(dst, x2, y2, 27, 14, alpha(ColCream, 0.10), ColCream, 2)
			// Landing footprint marker.
			if p.Kind == core.PieceRam && act.TargetID != 0 {
				if t := pieceByID(act.TargetID); t != nil {
					d := dirVec(act.To, t.Pos)
					steps := 1
					if board[act.To.R][act.To.C] == core.Land {
						steps = 1
					}
					tx, ty := cellTopCenter(t.Pos.R, t.Pos.C, board[t.Pos.R][t.Pos.C])
					ex, ey := arrowEnd(t.Pos, d, steps)
					drawArrowBetween(dst, tx, ty, ex, ey, ColGold, 2.4, 5, 3, 9)
				}
			}
		}
	case core.ActionWave:
		p := pieceByID(act.PieceID)
		t := pieceByID(act.TargetID)
		if p != nil && t != nil {
			if act.WaveMode == core.WaveStrike {
				x1, y1 := cellTopCenter(p.Pos.R, p.Pos.C, board[p.Pos.R][p.Pos.C])
				drawDashedLine(dst, x1, y1-10, GridCenterX, GridCenterY-18, 6, 4, 2.2, alpha(ColAqua, 0.9), true, 9)
			} else {
				dir := dirVec(p.Pos, t.Pos)
				if act.WaveMode == core.WavePull {
					dir = core.Pos{R: -dir.R, C: -dir.C}
				}
				tx, ty := cellTopCenter(t.Pos.R, t.Pos.C, board[t.Pos.R][t.Pos.C])
				ex, ey := arrowEnd(t.Pos, dir, 1)
				drawArrowBetween(dst, tx, ty, ex, ey, ColGold, 2.4, 5, 3, 9)
				drawDiamond(dst, tx, ty, 26, 13, alpha(ColGold, 0.14), alpha(ColGold, 0.9), 2)
			}
		}
	case core.ActionRaise:
		x, y := cellTopCenter(act.To.R, act.To.C, board[act.To.R][act.To.C])
		drawDiamond(dst, x, y, 27, 14, alpha(ColGreen, 0.24), ColCream, 2.2)
		for _, ex := range act.Extras {
			exx, exy := cellTopCenter(ex.R, ex.C, board[ex.R][ex.C])
			drawDiamond(dst, exx, exy, 27, 14, alpha(ColGreen, 0.24), ColGreen, 2.2)
		}
	case core.ActionScrollRaise:
		x, y := cellTopCenter(act.To.R, act.To.C, board[act.To.R][act.To.C])
		drawDiamond(dst, x, y, 27, 14, alpha(ColAqua, 0.2), ColAqua, 2)
	case core.ActionScrollSwap:
		p1, p2 := pieceByID(act.PieceID), pieceByID(act.TargetID)
		if p1 != nil && p2 != nil {
			x1, y1 := cellTopCenter(p1.Pos.R, p1.Pos.C, board[p1.Pos.R][p1.Pos.C])
			x2, y2 := cellTopCenter(p2.Pos.R, p2.Pos.C, board[p2.Pos.R][p2.Pos.C])
			drawDashedLine(dst, x1, y1-8, x2, y2-8, 5, 3, 2.2, ColGold, true, 8)
			// Second head toward p1.
			drawDashedLine(dst, x2, y2-8, x1, y1-8, 5, 3, 2.2, ColGold, true, 8)
			drawDiamond(dst, x1, y1, 27, 14, nil, ColGold, 2)
			drawDiamond(dst, x2, y2, 27, 14, nil, ColGold, 2)
		}
	case core.ActionScrollQuake:
		// Draw the selected line and a long directional arrow.
		if act.LineAxis == 0 && act.LineIndex >= 0 && act.LineIndex < core.BoardSize {
			row := act.LineIndex
			var sx, sy, ex, ey float64
			if act.Dir.C > 0 {
				sx, sy = cellTopCenter(row, 0, board[row][0])
				ex, ey = cellTopCenter(row, 5, board[row][5])
				ex += 18
			} else {
				sx, sy = cellTopCenter(row, 5, board[row][5])
				ex, ey = cellTopCenter(row, 0, board[row][0])
				ex -= 18
			}
			for c := 0; c < core.BoardSize; c++ {
				x, y := cellTopCenter(row, c, board[row][c])
				drawDiamond(dst, x, y, 26, 13, alpha(ColGold, 0.08), alpha(ColGold, 0.6), 1.5)
			}
			drawArrowBetween(dst, sx, sy-8, ex, ey-8, ColGold, 2.4, 7, 4, 9)
		} else if act.LineAxis == 1 && act.LineIndex >= 0 && act.LineIndex < core.BoardSize {
			col := act.LineIndex
			var sx, sy, ex, ey float64
			if act.Dir.R > 0 {
				sx, sy = cellTopCenter(0, col, board[0][col])
				ex, ey = cellTopCenter(5, col, board[5][col])
				ey += 16
			} else {
				sx, sy = cellTopCenter(5, col, board[5][col])
				ex, ey = cellTopCenter(0, col, board[0][col])
				ey -= 16
			}
			for r := 0; r < core.BoardSize; r++ {
				x, y := cellTopCenter(r, col, board[r][col])
				drawDiamond(dst, x, y, 26, 13, alpha(ColGold, 0.08), alpha(ColGold, 0.6), 1.5)
			}
			drawArrowBetween(dst, sx, sy-8, ex, ey-8, ColGold, 2.4, 7, 4, 9)
		}
	}

	// Event-derived icons (the single source of truth for WYSIWYG previews).
	iconsAt := map[core.Pos][]string{}
	marksAt := map[core.Pos][]string{}
	for _, ev := range pv.Events {
		pos := ev.Pos
		if !pos.Valid() {
			if ev.Type == core.EvtMoved && ev.To.Valid() {
				pos = ev.To
			} else {
				continue
			}
		}
		switch ev.Type {
		case core.EvtDrowned, core.EvtPieceDied:
			iconsAt[pos] = append(iconsAt[pos], "ui/drown_skull.png")
		case core.EvtArmorBroken:
			iconsAt[pos] = append(iconsAt[pos], "ui/armor_broken.png")
		case core.EvtBossDamaged:
			iconsAt[pos] = append(iconsAt[pos], "ui/boss_crown.png")
			marksAt[pos] = append(marksAt[pos], fmt.Sprintf("-%d", maxInt(1, ev.Amount)))
		case core.EvtBumped:
			marksAt[pos] = append(marksAt[pos], "＊")
		case core.EvtTerrainDrop:
			marksAt[pos] = append(marksAt[pos], "▼")
		case core.EvtTerrainRaise:
			marksAt[pos] = append(marksAt[pos], "▲")
		case core.EvtMineExploded:
			marksAt[pos] = append(marksAt[pos], "爆")
		case core.EvtSummoned:
			marksAt[pos] = append(marksAt[pos], "召")
		case core.EvtCurseBacklash:
			marksAt[pos] = append(marksAt[pos], "※")
		}
	}
	for pos, icons := range iconsAt {
		cx, cy := cellTopCenter(pos.R, pos.C, board[pos.R][pos.C])
		total := len(icons)
		for i, ic := range icons {
			a.DrawAsset(dst, ic, cx+(float64(i)-(float64(total)-1)/2)*16, cy-8, 22)
		}
	}
	for pos, marks := range marksAt {
		cx, cy := cellTopCenter(pos.R, pos.C, board[pos.R][pos.C])
		// Stack marks upward from the lower edge of the cell so they stay readable.
		for i, m := range marks {
			clr := ColCream
			switch m {
			case "▼":
				clr = ColWarn
			case "▲":
				clr = ColGreen
			case "＊":
				clr = ColOrange
			case "爆", "※":
				clr = ColGold
			}
			a.DrawTextShadowed(dst, m, cx, cy+8+float64(i)*10, 12, clr, 1)
		}
	}
}
