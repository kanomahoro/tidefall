// Package game contains Tidefall's Ebitengine presentation layer: scenes,
// asset pipeline, animation queue, audio pools, battle UI and menus.
package game

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"math"
	"strings"
	"sync"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	xdraw "golang.org/x/image/draw"

	"tidefall/assets"
)

// Logical resolution constants.
const (
	LogicalW = 640
	LogicalH = 360
)

// Palette follows the colour-blind-friendly specification.
var (
	ColDeep       = mustHex("#1A3647")
	ColDeepDark   = mustHex("#102533")
	ColPanel      = mustHex("#173243")
	ColPanelHi    = mustHex("#21465D")
	ColPanelLight = mustHex("#2B5873")
	ColCream      = mustHex("#F1E9D8")
	ColMuted      = mustHex("#B8CBD6")
	ColDim        = mustHex("#637C8C")
	ColPlayer     = mustHex("#2F80ED")
	ColEnemy      = mustHex("#EB5757")
	ColWarn       = mustHex("#FF6B6B")
	ColGold       = mustHex("#F2C94C")
	ColGreen      = mustHex("#6FCF97")
	ColAqua       = mustHex("#56CCF2")
	ColOrange     = mustHex("#F2994A")
	ColLandTop    = mustHex("#D8D2C5")
	ColLandSide   = mustHex("#8F8A7E")
	ColHighTop    = mustHex("#9FB0B8")
	ColHighSide   = mustHex("#5D6E78")
	ColBlack      = mustHex("#08131C")
)

func mustHex(s string) color.NRGBA {
	c := color.NRGBA{A: 255}
	_, _ = fmt.Sscanf(s, "#%02x%02x%02x", &c.R, &c.G, &c.B)
	return c
}

func alpha(c color.Color, a float32) color.NRGBA {
	out := color.NRGBAModel.Convert(c).(color.NRGBA)
	out.A = uint8(clampF(float64(a), 0, 1) * 255)
	return out
}

func clampF(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// Assets holds every decoded image, the font source and filtered size caches.
type Assets struct {
	raw     map[string]image.Image
	full    map[string]*ebiten.Image
	sized   map[string]*ebiten.Image
	fontSrc *text.GoTextFaceSource
	faces   map[float64]*text.GoTextFace
	mu      sync.Mutex
	ready   bool
}

// NewAssets decodes all embedded PNGs and parses the embedded font. Ebiten
// images are created later in InitGraphics once the graphics context exists.
func NewAssets() (*Assets, error) {
	a := &Assets{
		raw:   map[string]image.Image{},
		full:  map[string]*ebiten.Image{},
		sized: map[string]*ebiten.Image{},
		faces: map[float64]*text.GoTextFace{},
	}
	err := fs.WalkDir(assets.FS, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if strings.HasSuffix(strings.ToLower(p), ".png") {
			data, err := assets.FS.ReadFile(p)
			if err != nil {
				return err
			}
			img, err := png.Decode(bytes.NewReader(data))
			if err != nil {
				return fmt.Errorf("decode %s: %w", p, err)
			}
			a.raw[p] = img
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	fb, err := assets.FS.ReadFile(assets.FontPath)
	if err != nil {
		return nil, fmt.Errorf("read embedded font: %w", err)
	}
	src, err := text.NewGoTextFaceSource(bytes.NewReader(fb))
	if err != nil {
		return nil, fmt.Errorf("parse embedded font: %w", err)
	}
	a.fontSrc = src
	return a, nil
}

// WindowIcon decodes the embedded runtime window icon.
func WindowIcon() (image.Image, error) {
	data, err := assets.FS.ReadFile("tidefall_icon.png")
	if err != nil {
		return nil, err
	}
	return png.Decode(bytes.NewReader(data))
}

// InitGraphics creates all full-size Ebiten images after the game loop starts.
func (a *Assets) InitGraphics() {
	if a.ready {
		return
	}
	for name, img := range a.raw {
		a.full[name] = ebiten.NewImageFromImage(img)
	}
	a.ready = true
}

// Image returns the full-size cached Ebiten image for name.
func (a *Assets) Image(name string) *ebiten.Image {
	if img, ok := a.full[name]; ok {
		return img
	}
	return nil
}

// Sized returns a prefiltered copy of name scaled to w×h. Filtering happens
// once (area/Catmull-Rom style), so runtime draws stay crisp 1:1 or integer
// nearest-neighbour blits rather than point-sampling a large source sprite.
func (a *Assets) Sized(name string, w, h int) *ebiten.Image {
	if w <= 0 || h <= 0 {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	key := fmt.Sprintf("%s@%dx%d", name, w, h)
	if img, ok := a.sized[key]; ok {
		return img
	}
	src, ok := a.raw[name]
	if !ok {
		return nil
	}
	sb := src.Bounds()
	if sb.Dx() == w && sb.Dy() == h {
		img := a.full[name]
		a.sized[key] = img
		return img
	}
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	// CatmullRom gives crisp, balanced downscales for the high-res pixel-style
	// source art; at 40–80px it avoids the aliasing of naive nearest sampling.
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, sb, xdraw.Over, nil)
	img := ebiten.NewImageFromImage(dst)
	a.sized[key] = img
	return img
}

// SizedSquare returns a square filtered copy.
func (a *Assets) SizedSquare(name string, size int) *ebiten.Image {
	return a.Sized(name, size, size)
}

// Face returns the shared 12px-family font face at the requested logical size.
// Integer sizes (12, 24) stay on the pixel grid and look crispest.
func (a *Assets) Face(size float64) *text.GoTextFace {
	if f, ok := a.faces[size]; ok {
		return f
	}
	f := &text.GoTextFace{Source: a.fontSrc, Size: size}
	a.faces[size] = f
	return f
}

// TextWidth measures a single line.
func (a *Assets) TextWidth(s string, size float64) float64 {
	if s == "" {
		return 0
	}
	return text.Advance(s, a.Face(size))
}

// snapTextOrigin converts an alignment-relative text position into an integer
// pixel origin. Pixel fonts blur when glyph origins land on half pixels, so all
// text drawing goes through this helper.
func snapTextOrigin(x, y, width float64, align int) (float64, float64) {
	switch align {
	case 1:
		x -= width / 2
	case 2:
		x -= width
	}
	return math.Round(x), math.Round(y)
}

// DrawText draws single-line text on integer pixels. align: 0 left, 1 center,
// 2 right; y is top.
func (a *Assets) DrawText(dst *ebiten.Image, s string, x, y, size float64, clr color.Color, align int) {
	if s == "" {
		return
	}
	sx, sy := snapTextOrigin(x, y, a.TextWidth(s, size), align)
	op := &text.DrawOptions{}
	op.GeoM.Translate(sx, sy)
	op.ColorScale.ScaleWithColor(clr)
	text.Draw(dst, s, a.Face(size), op)
}

// DrawTextShadowed draws text with a 1px dark offset for contrast over art.
func (a *Assets) DrawTextShadowed(dst *ebiten.Image, s string, x, y, size float64, clr color.Color, align int) {
	a.DrawText(dst, s, x+1, y+1, size, color.NRGBA{A: 200}, align)
	a.DrawText(dst, s, x, y, size, clr, align)
}

func splitWrapTokens(para string) []string {
	var tokens []string
	var ascii strings.Builder
	flush := func() {
		if ascii.Len() > 0 {
			tokens = append(tokens, ascii.String())
			ascii.Reset()
		}
	}
	for _, r := range para {
		if r == ' ' {
			flush()
			tokens = append(tokens, " ")
			continue
		}
		if r >= 33 && r <= 126 {
			ascii.WriteRune(r)
			continue
		}
		flush()
		tokens = append(tokens, string(r))
	}
	flush()
	return tokens
}

func noLineStart(tok string) bool {
	switch tok {
	case "，", "。", "！", "？", "；", "：", "、", "）", "】", "》", "」", "”", "’", ",", ".", "!", "?", ";", ":", ")", "]", "%":
		return true
	}
	return false
}

// WrapText wraps text token by token: Chinese characters can break anywhere,
// but contiguous ASCII words/numbers (Space, HP, F11, Z) stay intact, and
// closing punctuation never starts a line.
func (a *Assets) WrapText(s string, size, maxW float64) []string {
	var lines []string
	face := a.Face(size)
	for _, para := range strings.Split(s, "\n") {
		if para == "" {
			lines = append(lines, "")
			continue
		}
		cur := ""
		curW := 0.0
		pushLine := func() {
			lines = append(lines, strings.TrimRight(cur, " "))
			cur = ""
			curW = 0
		}
		for _, tok := range splitWrapTokens(para) {
			if tok == " " && cur == "" {
				continue
			}
			tw := text.Advance(tok, face)
			if curW+tw > maxW && cur != "" {
				if noLineStart(tok) && curW+tw <= maxW+14 {
					cur += tok
					curW += tw
					pushLine()
					continue
				}
				pushLine()
				if tok == " " {
					continue
				}
			}
			if tw > maxW && cur == "" {
				// Extremely long ASCII token: fall back to per-rune breaks.
				for _, r := range tok {
					rw := text.Advance(string(r), face)
					if curW+rw > maxW && cur != "" {
						pushLine()
					}
					cur += string(r)
					curW += rw
				}
				continue
			}
			cur += tok
			curW += tw
		}
		if cur != "" {
			pushLine()
		}
	}
	return lines
}

// DrawParagraph draws wrapped text and returns the consumed height.
func (a *Assets) DrawParagraph(dst *ebiten.Image, s string, x, y, maxW, size, lineH float64, clr color.Color) float64 {
	lines := a.WrapText(s, size, maxW)
	if lineH <= 0 {
		lineH = size + 4
	}
	for i, ln := range lines {
		a.DrawText(dst, ln, x, y+float64(i)*lineH, size, clr, 0)
	}
	return float64(len(lines)) * lineH
}

// DrawAsset draws a filtered square asset centered at (cx, cy).
func (a *Assets) DrawAsset(dst *ebiten.Image, name string, cx, cy float64, size int) {
	img := a.SizedSquare(name, size)
	if img == nil {
		return
	}
	b := img.Bounds()
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(cx-float64(b.Dx())/2, cy-float64(b.Dy())/2)
	dst.DrawImage(img, op)
}

// DrawAssetAlpha draws a square asset with alpha and scale (1 = normal).
func (a *Assets) DrawAssetAlpha(dst *ebiten.Image, name string, cx, cy float64, size int, scale, rot, al float64) {
	img := a.SizedSquare(name, size)
	if img == nil || al <= 0 {
		return
	}
	b := img.Bounds()
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(-float64(b.Dx())/2, -float64(b.Dy())/2)
	op.GeoM.Scale(scale, scale)
	if rot != 0 {
		op.GeoM.Rotate(rot)
	}
	op.GeoM.Translate(cx, cy)
	op.ColorScale.ScaleAlpha(float32(clampF(al, 0, 1)))
	dst.DrawImage(img, op)
}

// DrawImageFull draws a non-square full-size asset at top-left (x,y).
func (a *Assets) DrawImageFull(dst *ebiten.Image, name string, x, y float64) {
	img := a.Image(name)
	if img == nil {
		return
	}
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(x, y)
	dst.DrawImage(img, op)
}

// PieceAsset returns the sprite path for a piece kind.
func PieceAsset(kind string) string {
	switch kind {
	case "anchor":
		return "pieces/anchor.png"
	case "ram":
		return "pieces/ram.png"
	case "skip":
		return "pieces/skip.png"
	case "wave":
		return "pieces/wave.png"
	case "cannon":
		return "enemies/cannon.png"
	case "crab":
		return "enemies/crab.png"
	case "strider":
		return "enemies/strider.png"
	case "sea_mine":
		return "enemies/sea_mine.png"
	case "boss_pincer":
		return "bosses/boss_pincer.png"
	case "boss_vortex":
		return "bosses/boss_vortex.png"
	case "boss_eye":
		return "bosses/boss_eye.png"
	default:
		return "ui/boss_crown.png"
	}
}
