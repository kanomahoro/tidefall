// Package assets embeds every runtime asset shipped inside the Tidefall binary.
package assets

import "embed"

// FS contains all image, audio and font assets. Development-only files such as
// the Windows .ico and asset index are intentionally not embedded at runtime.
//
//go:embed tidefall_icon.png tiles/*.png pieces/*.png enemies/*.png bosses/*.png
//go:embed scrolls/*.png nodes/*.png ui/*.png relics/*.png sigils/*.png keyart/*.png
//go:embed audio/sfx/*.wav audio/bgm/*.wav audio/bgm/*.ogg fonts/*.ttf
var FS embed.FS

// FontPath is the pinned Fusion Pixel 12px proportional Simplified Chinese face.
const FontPath = "fonts/fusion-pixel-12px-proportional-zh_hans.ttf"
