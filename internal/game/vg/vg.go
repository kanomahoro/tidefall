// Package vg is a tiny numeric-conversion wrapper around Ebitengine's vector
// primitives so UI code can freely mix int, float32 and float64 logical pixels.
package vg

import (
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

func f(v any) float32 {
	switch n := v.(type) {
	case float32:
		return n
	case float64:
		return float32(n)
	case int:
		return float32(n)
	case int64:
		return float32(n)
	case uint8:
		return float32(n)
	default:
		return 0
	}
}

func anti(a []bool) bool {
	if len(a) == 0 {
		return true
	}
	return a[0]
}

func FillRect(dst *ebiten.Image, x, y, w, h any, clr color.Color, a ...bool) {
	vector.FillRect(dst, f(x), f(y), f(w), f(h), clr, anti(a))
}

func StrokeRect(dst *ebiten.Image, x, y, w, h, sw any, clr color.Color, a ...bool) {
	vector.StrokeRect(dst, f(x), f(y), f(w), f(h), f(sw), clr, anti(a))
}

func FillCircle(dst *ebiten.Image, cx, cy, r any, clr color.Color, a ...bool) {
	vector.FillCircle(dst, f(cx), f(cy), f(r), clr, anti(a))
}

func StrokeCircle(dst *ebiten.Image, cx, cy, r, sw any, clr color.Color, a ...bool) {
	vector.StrokeCircle(dst, f(cx), f(cy), f(r), f(sw), clr, anti(a))
}

func StrokeLine(dst *ebiten.Image, x0, y0, x1, y1, sw any, clr color.Color, a ...bool) {
	vector.StrokeLine(dst, f(x0), f(y0), f(x1), f(y1), f(sw), clr, anti(a))
}

func pathOpts(clr color.Color, a []bool) *vector.DrawPathOptions {
	op := &vector.DrawPathOptions{AntiAlias: anti(a)}
	op.ColorScale.ScaleWithColor(clr)
	return op
}

// FillPath fills path with clr. vector.FillPath defaults to opaque white when
// ColorScale is not set, so path drawing must go through this helper.
func FillPath(dst *ebiten.Image, path *vector.Path, clr color.Color, a ...bool) {
	vector.FillPath(dst, path, &vector.FillOptions{}, pathOpts(clr, a))
}

// StrokePath strokes path with clr and the given width.
func StrokePath(dst *ebiten.Image, path *vector.Path, sw any, clr color.Color, a ...bool) {
	vector.StrokePath(dst, path, &vector.StrokeOptions{Width: f(sw)}, pathOpts(clr, a))
}
