package game

import (
	"testing"

	"golang.org/x/image/font/sfnt"

	"tidefall/assets"
)

func TestFontGlyphCoverage(t *testing.T) {
	data, err := assets.FS.ReadFile(assets.FontPath)
	if err != nil {
		t.Fatal(err)
	}
	f, err := sfnt.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	// Special symbols actually used by the UI (after substituting glyphs the
	// font lacks, e.g. ✓→✔, ⚠→※, ✦→＊). Any missing glyph would render as tofu.
	chars := "潮汐弈★●○◀▶←→↑↓×※＊▼▲·…「」【】▸？！：；、。，（）％"
	var buf sfnt.Buffer
	var missing []rune
	for _, r := range chars {
		idx, err := f.GlyphIndex(&buf, r)
		if err != nil || idx == 0 {
			missing = append(missing, r)
		}
	}
	if len(missing) > 0 {
		t.Fatalf("embedded font is missing UI glyphs: %q", string(missing))
	}
}
