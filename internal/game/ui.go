package game

import (
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/hajimehoshi/ebiten/v2/vector"
	"tidefall/internal/game/vg"
)

// Rect is an axis-aligned logical rectangle.
type Rect struct {
	X, Y, W, H float64
}

func (r Rect) Contains(x, y float64) bool {
	return x >= r.X && y >= r.Y && x < r.X+r.W && y < r.Y+r.H
}
func (r Rect) Inset(n float64) Rect {
	return Rect{r.X + n, r.Y + n, r.W - 2*n, r.H - 2*n}
}
func (r Rect) Right() float64  { return r.X + r.W }
func (r Rect) Bottom() float64 { return r.Y + r.H }

// ButtonStyle selects palette/emphasis for a button.
type ButtonStyle int

const (
	StyleSecondary ButtonStyle = iota
	StylePrimary
	StyleDanger
	StyleGhost
	StyleTab
)

// drawPanel fills a rectangle and outlines it with a crisp pixel border.
func drawPanel(dst *ebiten.Image, r Rect, fill, border color.Color) {
	vg.FillRect(dst, float32(r.X), float32(r.Y), float32(r.W), float32(r.H), fill, false)
	if border != nil {
		vg.StrokeRect(dst, float32(r.X)+1, float32(r.Y)+1, float32(r.W)-2, float32(r.H)-2, 2, border, false)
	}
}

// drawPanelSoft draws a translucent panel used over art/board.
func drawPanelSoft(dst *ebiten.Image, r Rect, fill, border color.Color) {
	vg.FillRect(dst, float32(r.X), float32(r.Y), float32(r.W), float32(r.H), fill, false)
	if border != nil {
		vg.StrokeRect(dst, float32(r.X)+1, float32(r.Y)+1, float32(r.W)-2, float32(r.H)-2, 1.5, border, false)
	}
}

// cardPanelFill is the shared translucent fill for selectable cards so the
// backdrop stays visible without hurting text contrast.
func cardPanelFill() color.NRGBA { return alpha(ColPanel, 0.85) }

// toastPanelRect builds an integer-aligned centered panel rect for transient
// toast messages so the border stays crisp.
func toastPanelRect(a *Assets, msg string, centerX, y, padX, h float64) Rect {
	w := math.Ceil(a.TextWidth(msg, 12) + padX)
	if int(w)%2 != 0 {
		w++
	}
	return Rect{X: centerX - w/2, Y: math.Round(y), W: w, H: h}
}

// drawBackdrop draws a full-bleed art backdrop, falling back to a solid fill
// when the embedded image is unavailable.
func drawBackdrop(dst *ebiten.Image, a *Assets, name string, x, y, w, h float64, fallback color.Color) {
	if a != nil && a.Image(name) != nil {
		a.DrawImageFull(dst, name, x, y)
		return
	}
	vg.FillRect(dst, x, y, w, h, fallback, false)
}

// drawButton renders a standard Chinese UI button.
func drawButton(a *Assets, dst *ebiten.Image, r Rect, label string, style ButtonStyle, hover, active, enabled bool) {
	fill := ColPanel
	border := ColPanelLight
	textCol := ColCream
	switch style {
	case StylePrimary:
		fill = ColPlayer
		border = mustHex("#8FC2FF")
		textCol = ColCream
	case StyleDanger:
		fill = mustHex("#5A2730")
		border = ColEnemy
		textCol = ColCream
	case StyleGhost:
		fill = alpha(ColDeepDark, 0.72)
		border = alpha(ColMuted, 0.5)
		textCol = ColMuted
	case StyleTab:
		fill = ColPanel
		border = ColPanelLight
		textCol = ColMuted
	}
	if active {
		fill = brighten(fill, 20)
		border = ColGold
		textCol = ColCream
	} else if style == StyleTab && hover {
		fill = ColPanelHi
		textCol = ColCream
	}
	if hover && enabled && !active {
		fill = brighten(fill, 26)
		border = ColCream
	}
	if !enabled {
		fill = alpha(ColDeepDark, 0.65)
		border = alpha(ColDim, 0.6)
		textCol = alpha(ColMuted, 0.85)
	}
	vg.FillRect(dst, float32(r.X), float32(r.Y), float32(r.W), float32(r.H), fill, false)
	// Top highlight and bottom shade give buttons a tactile pixel bevel.
	if enabled {
		vg.FillRect(dst, float32(r.X)+2, float32(r.Y)+2, float32(r.W)-4, 2, alpha(ColCream, 0.12), false)
		vg.FillRect(dst, float32(r.X)+2, float32(r.Y+r.H)-4, float32(r.W)-4, 2, alpha(ColBlack, 0.28), false)
	}
	vg.StrokeRect(dst, float32(r.X)+1, float32(r.Y)+1, float32(r.W)-2, float32(r.H)-2, 2, border, false)
	labelY := r.Y + math.Floor((r.H-12)/2)
	a.DrawText(dst, label, r.X+r.W/2, labelY, 12, textCol, 1)
}

// drawIconButton draws a small square icon button.
func drawIconButton(a *Assets, dst *ebiten.Image, r Rect, asset string, hover, active bool) {
	fill := alpha(ColDeepDark, 0.72)
	border := alpha(ColMuted, 0.25)
	if hover {
		fill = ColPanelHi
		border = ColCream
	}
	if active {
		border = ColGold
	}
	vg.FillRect(dst, float32(r.X), float32(r.Y), float32(r.W), float32(r.H), fill, false)
	vg.StrokeRect(dst, float32(r.X)+1, float32(r.Y)+1, float32(r.W)-2, float32(r.H)-2, 2, border, false)
	a.DrawAsset(dst, asset, r.X+r.W/2, r.Y+r.H/2, int(minf(r.W, r.H))-8)
}

func brighten(c color.Color, add int) color.NRGBA {
	n := color.NRGBAModel.Convert(c).(color.NRGBA)
	n.R = uint8(minInt(255, int(n.R)+add))
	n.G = uint8(minInt(255, int(n.G)+add))
	n.B = uint8(minInt(255, int(n.B)+add))
	return n
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func minf(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

func maxf(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

// drawDiamond draws/fills an isometric diamond, used for tile highlights.
func drawDiamond(dst *ebiten.Image, cx, cy, halfW, halfH float64, fill, stroke color.Color, strokeW float32) {
	if fill != nil {
		var p vector.Path
		p.MoveTo(float32(cx), float32(cy-halfH))
		p.LineTo(float32(cx+halfW), float32(cy))
		p.LineTo(float32(cx), float32(cy+halfH))
		p.LineTo(float32(cx-halfW), float32(cy))
		p.Close()
		vg.FillPath(dst, &p, fill, true)
	}
	if stroke != nil && strokeW > 0 {
		var p2 vector.Path
		p2.MoveTo(float32(cx), float32(cy-halfH))
		p2.LineTo(float32(cx+halfW), float32(cy))
		p2.LineTo(float32(cx), float32(cy+halfH))
		p2.LineTo(float32(cx-halfW), float32(cy))
		p2.Close()
		vg.StrokePath(dst, &p2, strokeW, stroke, true)
	}
}

// drawEllipseFill fills an axis-aligned ellipse with a vector polygon. It is
// used for soft ground-contact shadows under board pieces.
func drawEllipseFill(dst *ebiten.Image, cx, cy, rx, ry float64, clr color.Color) {
	const segments = 20
	var p vector.Path
	for i := 0; i < segments; i++ {
		ang := float64(i) * 2 * math.Pi / segments
		x, y := float32(cx+rx*math.Cos(ang)), float32(cy+ry*math.Sin(ang))
		if i == 0 {
			p.MoveTo(x, y)
		} else {
			p.LineTo(x, y)
		}
	}
	p.Close()
	vg.FillPath(dst, &p, clr, true)
}

// drawBar draws a horizontal progress bar.
func drawBar(dst *ebiten.Image, r Rect, frac float64, fill, back color.Color) {
	frac = clampF(frac, 0, 1)
	vg.FillRect(dst, float32(r.X), float32(r.Y), float32(r.W), float32(r.H), back, false)
	if frac > 0 {
		vg.FillRect(dst, float32(r.X), float32(r.Y), float32(r.W*frac), float32(r.H), fill, false)
	}
	vg.StrokeRect(dst, float32(r.X)+0.5, float32(r.Y)+0.5, float32(r.W)-1, float32(r.H)-1, 1, alpha(ColCream, 0.25), false)
}

// drawDashedLine draws a dashed segment with optional arrowhead.
func drawDashedLine(dst *ebiten.Image, x1, y1, x2, y2, dash, gap, width float64, clr color.Color, arrow bool, arrowSize float64) {
	dx, dy := x2-x1, y2-y1
	l := sqrt(dx*dx + dy*dy)
	if l < 1 {
		return
	}
	ux, uy := dx/l, dy/l
	// Stop short of the tip when drawing an arrowhead so the dash pattern
	// doesn't overshoot the triangle.
	end := l
	if arrow {
		end = maxf(0, l-arrowSize*0.8)
	}
	pos := 0.0
	for pos < end {
		e := minf(pos+dash, end)
		vg.StrokeLine(dst, float32(x1+ux*pos), float32(y1+uy*pos), float32(x1+ux*e), float32(y1+uy*e), float32(width), clr, true)
		pos += dash + gap
	}
	if arrow {
		tipX, tipY := x2, y2
		bx, by := x2-ux*arrowSize, y2-uy*arrowSize
		px, py := -uy*arrowSize*0.5, ux*arrowSize*0.5
		var p vector.Path
		p.MoveTo(float32(tipX), float32(tipY))
		p.LineTo(float32(bx+px), float32(by+py))
		p.LineTo(float32(bx-px), float32(by-py))
		p.Close()
		vg.FillPath(dst, &p, clr, true)
	}
}

func sqrt(x float64) float64 {
	if x <= 0 {
		return 0
	}
	// Newton's method keeps ui.go free of extra dependencies.
	z := x
	if z < 1 {
		z = 1
	}
	for i := 0; i < 20; i++ {
		z = 0.5 * (z + x/z)
	}
	return z
}
