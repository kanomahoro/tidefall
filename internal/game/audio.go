package game

import (
	"bytes"
	"encoding/binary"
	"io"
	"math"
	"time"

	"github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/hajimehoshi/ebiten/v2/audio/vorbis"
	"github.com/hajimehoshi/ebiten/v2/audio/wav"

	"tidefall/assets"
	"tidefall/internal/run"
)

// sfxBank holds pre-decoded pitch variants for one sound. Variant 0 is the
// original PCM; variants 1/2 are +1/-1 semitone pre-resampled copies (created
// once at startup, no runtime resampling). Rapid repeats cycle variants for the
// spec's combo pitch modulation.
type sfxBank struct {
	variants [3][]*audio.Player
	next     [3]int
	last     time.Time
	streak   int
}

const (
	sfxPitchWindow = 550 * time.Millisecond
	// Three voices for the normal pitch keep rapid UI clicks from cutting each
	// other off; the two pitch variants use two voices each.
	sfxVoiceNormal = 3
	sfxVoicePitch  = 2
)

// Audio owns the single 44.1 kHz context, pre-decoded SFX PCM pools and the two
// looped BGM players (only one ever plays at a time).
type Audio struct {
	ctx     *audio.Context
	sfx     map[string]*sfxBank
	bgm     map[string]*audio.Player
	current string
	bgmVol  float64
	sfxVol  float64
	muted   bool
	ok      bool
}

var sfxNames = []string{
	"tile_place", "bump", "armor_break", "splash", "tide_rise", "mine_explode",
	"ui_click", "spell_cast", "victory", "defeat", "terrain_raise", "terrain_drop",
	"turn_end", "undo", "relic_pick", "boss_roar",
}

const (
	bgmTheme = "theme"
	bgmLoop  = "loop"
)

// NewAudio initialises the audio context. Failures degrade gracefully to a
// silent no-op audio manager so headless/unsupported machines can still play.
func NewAudio(settings run.Settings) (a *Audio) {
	a = &Audio{
		sfx:    map[string]*sfxBank{},
		bgm:    map[string]*audio.Player{},
		bgmVol: settings.BGMVolume,
		sfxVol: settings.SFXVolume,
		muted:  settings.Muted,
	}
	defer func() {
		if r := recover(); r != nil {
			a.ok = false
		}
	}()
	ctx := audio.NewContext(44100)
	a.ctx = ctx
	// Pre-decode every WAV SFX into stereo 16-bit PCM and create 3 voices each.
	for _, name := range sfxNames {
		data, err := assets.FS.ReadFile("audio/sfx/" + name + ".wav")
		if err != nil {
			continue
		}
		st, err := wav.DecodeWithoutResampling(bytes.NewReader(data))
		if err != nil {
			continue
		}
		pcm, err := io.ReadAll(st)
		if err != nil || len(pcm) < 4 {
			continue
		}
		bank := &sfxBank{}
		variants := [3][]byte{
			pcm,
			pitchShiftPCM(pcm, 1),  // +1 semitone, rising combo
			pitchShiftPCM(pcm, -1), // -1 semitone, falling combo
		}
		counts := [3]int{sfxVoiceNormal, sfxVoicePitch, sfxVoicePitch}
		for v, data := range variants {
			if len(data) < 4 {
				continue
			}
			for i := 0; i < counts[v]; i++ {
				p := ctx.NewPlayerFromBytes(data)
				if p == nil {
					continue
				}
				p.SetVolume(0)
				bank.variants[v] = append(bank.variants[v], p)
			}
		}
		if len(bank.variants[0]) > 0 {
			a.sfx[name] = bank
		}
	}
	// Streaming OGG theme with InfiniteLoop.
	if data, err := assets.FS.ReadFile("audio/bgm/tidefall_theme_main.ogg"); err == nil {
		if st, err := vorbis.DecodeWithoutResampling(bytes.NewReader(data)); err == nil {
			if p, err := ctx.NewPlayer(audio.NewInfiniteLoop(st, st.Length())); err == nil {
				p.SetVolume(0)
				a.bgm[bgmTheme] = p
			}
		}
	}
	// WAV ambience loop, also streamed through InfiniteLoop.
	if data, err := assets.FS.ReadFile("audio/bgm/tidefall_bgm_loop.wav"); err == nil {
		if st, err := wav.DecodeWithoutResampling(bytes.NewReader(data)); err == nil {
			if p, err := ctx.NewPlayer(audio.NewInfiniteLoop(st, st.Length())); err == nil {
				p.SetVolume(0)
				a.bgm[bgmLoop] = p
			}
		}
	}
	a.ok = true
	a.ApplyVolumes()
	return a
}

func (a *Audio) trackGain(name string) float64 {
	if name == bgmLoop {
		return 1.4
	}
	return 1.0
}

// ApplyVolumes pushes current volumes/mute state into every player without
// recreating them.
func (a *Audio) ApplyVolumes() {
	if a == nil {
		return
	}
	for name, p := range a.bgm {
		v := 0.0
		if !a.muted {
			v = clampF(a.bgmVol*a.trackGain(name), 0, 1)
		}
		p.SetVolume(v)
	}
	for _, bank := range a.sfx {
		for _, players := range bank.variants {
			for _, p := range players {
				v := 0.0
				if !a.muted {
					v = clampF(a.sfxVol, 0, 1)
				}
				p.SetVolume(v)
			}
		}
	}
}

// SetSettings updates gain/mute live.
func (a *Audio) SetSettings(s run.Settings) {
	if a == nil {
		return
	}
	a.bgmVol = s.BGMVolume
	a.sfxVol = s.SFXVolume
	a.muted = s.Muted
	a.ApplyVolumes()
}

// PlayBGM switches the single active background track. Re-requesting the
// already-playing track is a no-op.
func (a *Audio) PlayBGM(name string) {
	if a == nil || !a.ok {
		return
	}
	p, ok := a.bgm[name]
	if !ok {
		return
	}
	if a.current == name && p.IsPlaying() {
		return
	}
	if cur, ok := a.bgm[a.current]; ok && a.current != name {
		cur.Pause()
	}
	a.current = name
	_ = p.Rewind()
	v := 0.0
	if !a.muted {
		v = clampF(a.bgmVol*a.trackGain(name), 0, 1)
	}
	p.SetVolume(v)
	p.Play()
}

// StopBGM pauses the active BGM (used only when the app is leaving gameplay).
func (a *Audio) StopBGM() {
	if a == nil || !a.ok {
		return
	}
	if p, ok := a.bgm[a.current]; ok {
		p.Pause()
	}
	a.current = ""
}

// PlaySfx plays a pooled WAV sound, rotating voices to avoid cut-offs. Rapid
// repeats of the same sound cycle the pre-generated +1/-1 semitone variants.
func (a *Audio) PlaySfx(name string) {
	if a == nil || !a.ok {
		return
	}
	bank := a.sfx[name]
	if bank == nil || len(bank.variants[0]) == 0 {
		return
	}
	now := time.Now()
	variant := 0
	if !bank.last.IsZero() && now.Sub(bank.last) < sfxPitchWindow {
		bank.streak++
		switch bank.streak % 3 {
		case 1:
			variant = 1
		case 2:
			variant = 2
		default:
			variant = 0
		}
	} else {
		bank.streak = 0
	}
	bank.last = now
	if len(bank.variants[variant]) == 0 {
		variant = 0
	}
	voices := bank.variants[variant]
	idx := bank.next[variant] % len(voices)
	// Prefer a voice that is not currently audible.
	for i := 0; i < len(voices); i++ {
		j := (idx + i) % len(voices)
		if !voices[j].IsPlaying() {
			idx = j
			break
		}
	}
	bank.next[variant] = (idx + 1) % len(voices)
	p := voices[idx]
	_ = p.Rewind()
	p.SetVolume(0)
	if !a.muted {
		p.SetVolume(clampF(a.sfxVol, 0, 1))
	}
	p.Play()
}

// pitchShiftPCM resamples 16-bit stereo little-endian PCM by the given number
// of semitones (linear interpolation). The result stays 44.1kHz stereo so it
// can be played by the single shared audio.Context without runtime resampling.
func pitchShiftPCM(pcm []byte, semitones float64) []byte {
	if semitones == 0 || len(pcm) < 4 {
		return pcm
	}
	frames := len(pcm) / 4
	if frames < 1 {
		return nil
	}
	ratio := math.Pow(2, semitones/12)
	outFrames := int(math.Floor(float64(frames) / ratio))
	if outFrames < 1 {
		return nil
	}
	out := make([]byte, outFrames*4)
	sampleAt := func(frame, ch int) float64 {
		if frame < 0 {
			frame = 0
		}
		if frame >= frames {
			frame = frames - 1
		}
		i := frame*4 + ch*2
		return float64(int16(binary.LittleEndian.Uint16(pcm[i : i+2])))
	}
	for i := 0; i < outFrames; i++ {
		src := float64(i) * ratio
		f0 := int(src)
		frac := src - float64(f0)
		for ch := 0; ch < 2; ch++ {
			v := sampleAt(f0, ch)*(1-frac) + sampleAt(f0+1, ch)*frac
			iv := int(math.Round(v))
			if iv > 32767 {
				iv = 32767
			} else if iv < -32768 {
				iv = -32768
			}
			binary.LittleEndian.PutUint16(out[i*4+ch*2:], uint16(int16(iv)))
		}
	}
	return out
}
