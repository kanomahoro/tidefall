package game

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/hajimehoshi/ebiten/v2/audio/vorbis"
	"github.com/hajimehoshi/ebiten/v2/audio/wav"

	"tidefall/assets"
)

func TestEmbeddedAssetsDecode(t *testing.T) {
	a, err := NewAssets()
	if err != nil {
		t.Fatalf("NewAssets: %v", err)
	}
	if len(a.raw) != 40 {
		t.Fatalf("expected 40 embedded PNGs to decode, got %d", len(a.raw))
	}
	for _, name := range []string{
		"tiles/land.png", "tiles/high.png", "tiles/water.png", "tiles/land_warning.png",
		"pieces/anchor.png", "enemies/sea_mine.png", "bosses/boss_eye.png", "ui/tide_shell.png",
		"nodes/node_battle.png", "relics/relic_impact.png", "scrolls/scroll_raise.png", "sigils/sigil_slot.png",
		"keyart/menu_bg_640x360.png", "keyart/battle_bg_400x360.png", "keyart/map_bg_640x360.png",
	} {
		if _, ok := a.raw[name]; !ok {
			t.Errorf("missing embedded image %s", name)
		}
	}
	wantBackdrops := map[string][2]int{
		"keyart/menu_bg_640x360.png":   {640, 360},
		"keyart/battle_bg_400x360.png": {400, 360},
		"keyart/map_bg_640x360.png":    {640, 360},
	}
	for name, dims := range wantBackdrops {
		img, ok := a.raw[name]
		if !ok {
			continue
		}
		if b := img.Bounds(); b.Dx() != dims[0] || b.Dy() != dims[1] {
			t.Errorf("%s is %dx%d, want %dx%d", name, b.Dx(), b.Dy(), dims[0], dims[1])
		}
	}
	for _, old := range []string{"keyart/tidefall_keyart_640x360.png", "keyart/tidefall_keyart_1280x720.png"} {
		if _, ok := a.raw[old]; ok {
			t.Errorf("retired keyart %s is still embedded", old)
		}
	}
}

func TestPitchShiftPCM(t *testing.T) {
	frames := 8
	pcm := make([]byte, frames*4)
	for i := 0; i < frames; i++ {
		for ch := 0; ch < 2; ch++ {
			v := int16(1000)
			if ch == 1 {
				v = -1000
			}
			off := i*4 + ch*2
			pcm[off] = byte(uint16(v))
			pcm[off+1] = byte(uint16(v) >> 8)
		}
	}
	if got := pitchShiftPCM(pcm, 0); len(got) != len(pcm) {
		t.Fatalf("0 semitones should return original length, got %d", len(got))
	}
	up := pitchShiftPCM(pcm, 12) // one octave up: half as many frames
	if len(up) != frames*4/2 {
		t.Fatalf("+12 semitones should halve frame count: got %d bytes want %d", len(up), frames*4/2)
	}
	down := pitchShiftPCM(pcm, -12) // one octave down: twice as many frames
	if len(down) != frames*4*2 {
		t.Fatalf("-12 semitones should double frame count: got %d bytes want %d", len(down), frames*4*2)
	}
	first := int16(binary.LittleEndian.Uint16(up[0:2]))
	second := int16(binary.LittleEndian.Uint16(up[2:4]))
	if first != 1000 || second != -1000 {
		t.Fatalf("pitch shift changed the sample values: got %d,%d", first, second)
	}
}

func TestEmbeddedAudioDecodes(t *testing.T) {
	if len(sfxNames) != 16 {
		t.Fatalf("expected 16 SFX names, got %d", len(sfxNames))
	}
	for _, name := range sfxNames {
		data, err := assets.FS.ReadFile("audio/sfx/" + name + ".wav")
		if err != nil {
			t.Fatalf("read sfx %s: %v", name, err)
		}
		st, err := wav.DecodeWithoutResampling(bytes.NewReader(data))
		if err != nil {
			t.Fatalf("decode sfx %s: %v", name, err)
		}
		if st.SampleRate() != 44100 || st.Length() == 0 {
			t.Fatalf("sfx %s unexpected format: rate=%d length=%d", name, st.SampleRate(), st.Length())
		}
	}
	// WAV ambience loop.
	if data, err := assets.FS.ReadFile("audio/bgm/tidefall_bgm_loop.wav"); err != nil {
		t.Fatal(err)
	} else if st, err := wav.DecodeWithoutResampling(bytes.NewReader(data)); err != nil {
		t.Fatalf("decode bgm wav: %v", err)
	} else if st.SampleRate() != 44100 || st.Length() < 44100*20*4 {
		t.Fatalf("bgm wav unexpected format: rate=%d length=%d", st.SampleRate(), st.Length())
	}
	// OGG theme stream.
	if data, err := assets.FS.ReadFile("audio/bgm/tidefall_theme_main.ogg"); err != nil {
		t.Fatal(err)
	} else if st, err := vorbis.DecodeWithoutResampling(bytes.NewReader(data)); err != nil {
		t.Fatalf("decode bgm ogg: %v", err)
	} else if st.SampleRate() != 44100 || st.Length() < 44100*120*4 {
		t.Fatalf("bgm ogg unexpected format: rate=%d length=%d", st.SampleRate(), st.Length())
	}
}
