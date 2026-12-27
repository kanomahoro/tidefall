package game

import (
	"image/color"
	"math"
	"math/rand"

	"tidefall/internal/core"
)

// PosF is a fractional board coordinate used while interpolating movement.
type PosF struct {
	R, C float64
}

// Ghost is a transient sprite (drowning, death, exploding mine).
type Ghost struct {
	Kind    core.PieceKind
	Team    core.Team
	R, C    float64
	Scale   float64
	Rot     float64
	Alpha   float64
	OffsetY float64
}

// AnimFx is the per-frame visual delta on top of AnimView.
type AnimFx struct {
	Pos    map[int]PosF
	Scale  map[int]float64
	Hidden map[int]bool
	Drop   map[core.Pos]float64 // 0..1 sinking progress for terrain-drop beats
	Ghosts []Ghost
	ShakeX float64
	ShakeY float64
}

// AnimView is the presentation state while events are being replayed. It starts
// as the pre-action state and advances one beat at a time until it equals the
// final authoritative BattleState.
type AnimView struct {
	Board   [core.BoardSize][core.BoardSize]core.Terrain
	Pieces  []core.Piece
	Intents []core.Intent
}

func (v AnimView) piece(id int) *core.Piece {
	for i := range v.Pieces {
		if v.Pieces[i].ID == id {
			return &v.Pieces[i]
		}
	}
	return nil
}

type beat struct {
	kind    string
	dur     float64
	events  []core.Event
	hitstop float64
	shake   float64
}

type particle struct {
	x, y, vx, vy, life, maxLife, size, gravity float64
	clr                                        color.NRGBA
}

// AnimPlayer replays an ordered event list over the pre-action snapshot.
type AnimPlayer struct {
	beats     []beat
	idx       int
	started   bool
	t         float64
	view      AnimView
	final     core.BattleState
	hitstop   float64
	shakeT    float64
	shakeAmp  float64
	shakeSeed uint64
	particles []particle
	rng       *rand.Rand
	onBeat    func(kind string, events []core.Event)
	done      bool
}

// SetBeatCallback installs a callback invoked whenever a new beat starts
// (used to trigger audio and hitstop-aware presentation).
func (a *AnimPlayer) SetBeatCallback(fn func(kind string, events []core.Event)) { a.onBeat = fn }

// NewAnimPlayer builds a replay queue from old -> final using events.
func NewAnimPlayer(old core.BattleState, final core.BattleState, events []core.Event) *AnimPlayer {
	oldC := old.Clone()
	a := &AnimPlayer{
		view: AnimView{
			Board:   oldC.Board,
			Pieces:  oldC.Pieces,
			Intents: append([]core.Intent(nil), oldC.Intents...),
		},
		final:     final.Clone(),
		rng:       rand.New(rand.NewSource(20261227)),
		shakeSeed: uint64(old.Round*97 + old.TurnSerial*13 + old.ActionsUsed + 1),
	}
	a.beats = buildBeats(events)
	if len(a.beats) == 0 {
		a.finishAll()
	}
	return a
}

func classifyEvent(ev core.Event) (kind string, dur float64, groupable bool) {
	switch ev.Type {
	case core.EvtMoved:
		return "move", 0.20, true
	case core.EvtTerrainDrop:
		return "drop", 0.18, true
	case core.EvtTerrainRaise:
		return "raise", 0.14, true
	case core.EvtBumped:
		return "bump", 0.12, true
	case core.EvtArmorBroken:
		return "armor", 0.09, true
	case core.EvtDrowned:
		return "drown", 0.20, true
	case core.EvtPieceDied:
		return "died", 0.20, true
	case core.EvtMineExploded:
		return "mine", 0.24, true
	case core.EvtTideRising:
		return "tide", 0.32, false
	case core.EvtTideFrozen:
		return "frozen", 0.20, false
	case core.EvtTideDelayed:
		return "delayed", 0.07, true
	case core.EvtBossDamaged:
		return "boss", 0.18, true
	case core.EvtSummoned:
		return "summon", 0.22, true
	case core.EvtScrollUsed:
		return "scroll", 0.10, false
	case core.EvtCurseBacklash:
		return "curse", 0.10, false
	case core.EvtExtraAction:
		return "extra", 0.10, true
	case core.EvtLeapStrike:
		return "leap", 0.09, true
	case core.EvtWaveEcho:
		return "echo", 0.09, false
	case core.EvtReefHorn:
		return "reef", 0.09, false
	case core.EvtTileProtected:
		return "protect", 0.08, true
	case core.EvtBossShock:
		return "shock", 0.10, false
	case core.EvtIntentSkipped, core.EvtIntentEmpty:
		return "skip", 0.07, true
	case core.EvtHullLost:
		return "hull", 0.12, true
	case core.EvtRoundStarted:
		return "round", 0, false
	case core.EvtTurnEnded:
		return "ended", 0, false
	default:
		return "misc", 0.05, false
	}
}

func buildBeats(events []core.Event) []beat {
	var beats []beat
	for _, ev := range events {
		kind, dur, groupable := classifyEvent(ev)
		if kind == "ended" {
			continue // turn-end marker has no visual beat
		}
		b := beat{kind: kind, dur: dur, events: []core.Event{ev}}
		switch kind {
		case "bump":
			b.hitstop = 0.05
			b.shake = 4
		case "mine":
			b.shake = 7
		case "boss":
			b.shake = 4
		case "shock":
			b.shake = 4
		}
		appended := false
		if groupable && len(beats) > 0 {
			last := &beats[len(beats)-1]
			if last.kind == kind {
				ok := true
				if kind == "move" {
					// Do not merge two steps of the same piece into one beat.
					ids := map[int]bool{}
					for _, e := range last.events {
						ids[e.PieceID] = true
					}
					ok = !ids[ev.PieceID]
				}
				if ok {
					last.events = append(last.events, ev)
					appended = true
				}
			}
		}
		if !appended {
			beats = append(beats, b)
		}
	}
	// Armor breaks normally pair with a following bump beat (which already
	// freezes/shakes); standalone armor saves (e.g. collapse protection) get
	// the same 50ms hitstop + 4px shake impact.
	for i := range beats {
		if beats[i].kind != "armor" {
			continue
		}
		if i+1 < len(beats) && beats[i+1].kind == "bump" {
			continue
		}
		beats[i].hitstop = 0.05
		beats[i].shake = 4
	}
	return beats
}

// Done reports whether all beats have finished.
func (a *AnimPlayer) Done() bool { return a.done }

// View returns the current presentation view.
func (a *AnimPlayer) View() AnimView { return a.view }

// CurrentBeatKind returns the active beat kind and normalized progress.
func (a *AnimPlayer) CurrentBeatKind() (string, float64) {
	if a.idx >= len(a.beats) || !a.started {
		return "", 0
	}
	b := a.beats[a.idx]
	if b.dur <= 0 {
		return b.kind, 1
	}
	return b.kind, clampF(a.t/b.dur, 0, 1)
}

// Update advances the replay and particles.
func (a *AnimPlayer) Update(dt float64) {
	if a.done {
		// Keep particles settling briefly after completion if still referenced.
		a.updateParticles(dt)
		return
	}
	if dt > 0.1 {
		dt = 0.1
	}
	remaining := dt
	for remaining > 0 || !a.started {
		if a.idx >= len(a.beats) {
			a.finishAll()
			return
		}
		b := &a.beats[a.idx]
		if !a.started {
			a.startBeat(b)
			if b.dur <= 0 && b.hitstop <= 0 {
				a.endBeat(b)
				a.idx++
				a.started = false
				continue
			}
			if b.dur <= 0 {
				// A hitstop without a visual duration still resolves immediately
				// after its freeze when possible.
				a.endBeat(b)
				a.idx++
				a.started = false
				continue
			}
		}
		if a.hitstop > 0 {
			if remaining <= 0 {
				break
			}
			step := math.Min(remaining, a.hitstop)
			a.hitstop -= step
			remaining -= step
			a.updateEffects(step)
			continue
		}
		step := remaining
		if step <= 0 {
			step = 0
		}
		a.t += step
		a.shakeT += step
		remaining -= step
		a.updateEffects(step)
		if a.t >= b.dur {
			a.endBeat(b)
			a.idx++
			a.started = false
			a.t = 0
			if remaining < 0 {
				remaining = 0
			}
			if a.idx >= len(a.beats) {
				a.finishAll()
				return
			}
		}
		if remaining <= 0 && a.started {
			break
		}
		if remaining <= 0 && !a.started {
			break
		}
	}
	a.updateParticles(dt)
}

func (a *AnimPlayer) startBeat(b *beat) {
	a.started = true
	a.t = 0
	a.hitstop = b.hitstop
	if b.shake > 0 {
		a.shakeAmp = b.shake
		a.shakeT = 0
	}
	if a.onBeat != nil {
		a.onBeat(b.kind, b.events)
	}
	a.spawnParticles(b)
	// Start-of-beat view updates.
	for _, ev := range b.events {
		if ev.Type == core.EvtSummoned {
			if a.view.piece(ev.PieceID) == nil {
				if p := a.final.PieceByID(ev.PieceID); p != nil {
					a.view.Pieces = append(a.view.Pieces, *p)
				}
			}
		}
	}
}

func (a *AnimPlayer) endBeat(b *beat) {
	for _, ev := range b.events {
		switch ev.Type {
		case core.EvtMoved:
			if p := a.view.piece(ev.PieceID); p != nil {
				p.Pos = ev.To
			}
		case core.EvtTerrainDrop, core.EvtTerrainRaise:
			if ev.Pos.Valid() {
				a.view.Board[ev.Pos.R][ev.Pos.C] = ev.NewTerrain
			}
		case core.EvtDrowned, core.EvtPieceDied:
			if p := a.view.piece(ev.PieceID); p != nil {
				p.Alive = false
				p.Armor = 0
			}
		case core.EvtMineExploded:
			if p := a.view.piece(ev.PieceID); p != nil {
				p.Alive = false
			}
		case core.EvtArmorBroken:
			if p := a.view.piece(ev.PieceID); p != nil {
				p.Armor = maxInt(0, p.Armor-ev.Amount)
			}
		case core.EvtBossDamaged:
			if p := a.view.piece(ev.PieceID); p != nil {
				p.HP = ev.HP
			}
		case core.EvtRoundStarted:
			a.view.Intents = append([]core.Intent(nil), a.final.Intents...)
		}
	}
}

func (a *AnimPlayer) finishAll() {
	a.done = true
	a.started = false
	a.view.Board = a.final.Board
	a.view.Pieces = append([]core.Piece(nil), a.final.Pieces...)
	a.view.Intents = append([]core.Intent(nil), a.final.Intents...)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func (a *AnimPlayer) updateEffects(dt float64) {
	if a.shakeT > 0.12 {
		a.shakeAmp = 0
	}
	_ = dt
}

func (a *AnimPlayer) updateParticles(dt float64) {
	n := 0
	for i := range a.particles {
		p := &a.particles[i]
		p.life -= dt
		if p.life <= 0 {
			continue
		}
		p.x += p.vx * dt
		p.y += p.vy * dt
		p.vy += p.gravity * dt
		a.particles[n] = *p
		n++
	}
	a.particles = a.particles[:n]
}

// Fx computes the current interpolation offsets, ghost sprites and shake.
func (a *AnimPlayer) Fx() AnimFx {
	fx := AnimFx{Pos: map[int]PosF{}, Scale: map[int]float64{}, Hidden: map[int]bool{}, Drop: map[core.Pos]float64{}}
	if a.done || !a.started || a.idx >= len(a.beats) {
		return fx
	}
	b := a.beats[a.idx]
	local := a.t
	if a.hitstop > 0 {
		local = 0
	}
	dur := math.Max(b.dur, 0.0001)
	p := clampF(local/dur, 0, 1)
	switch b.kind {
	case "move":
		slide := 0.14
		if dur < slide+0.06 {
			slide = dur * 0.7
		}
		for _, ev := range b.events {
			from := ev.From
			to := ev.To
			sp := clampF(local/slide, 0, 1)
			ease := 1 - math.Pow(1-sp, 3)
			fx.Pos[ev.PieceID] = PosF{R: float64(from.R) + float64(to.R-from.R)*ease, C: float64(from.C) + float64(to.C-from.C)*ease}
			if local > slide {
				bp := clampF((local-slide)/0.06, 0, 1)
				fx.Scale[ev.PieceID] = 1 + 0.15*(1-bp)
			} else {
				fx.Scale[ev.PieceID] = 1
			}
		}
	case "drown", "died":
		for _, ev := range b.events {
			fx.Hidden[ev.PieceID] = true
			pos := ev.Pos
			if vp := a.view.piece(ev.PieceID); vp != nil {
				pos = vp.Pos
			}
			g := Ghost{Kind: ev.Kind, Team: ev.Team, R: float64(pos.R), C: float64(pos.C), Scale: 0.75 + 0.25*(1-p), Rot: p * 1.1, Alpha: 1 - p*p, OffsetY: p * 10}
			fx.Ghosts = append(fx.Ghosts, g)
		}
	case "drop":
		for _, ev := range b.events {
			if ev.Type == core.EvtTerrainDrop && ev.Pos.Valid() {
				fx.Drop[ev.Pos] = p
			}
		}
	case "mine":
		for _, ev := range b.events {
			fx.Hidden[ev.PieceID] = true
			fx.Ghosts = append(fx.Ghosts, Ghost{Kind: core.PieceSeaMine, Team: core.TeamNeutral, R: float64(ev.Pos.R), C: float64(ev.Pos.C), Scale: 1 + 0.5*p, Alpha: 1 - p})
		}
	case "summon":
		// Newly summoned piece is in the view now; fade-in via hidden ghosts is
		// unnecessary, but a brief pop scale keeps it lively.
		for _, ev := range b.events {
			fx.Scale[ev.PieceID] = 0.7 + 0.3*(1-math.Pow(1-p, 3))
		}
	}
	if a.shakeAmp > 0 && a.shakeT < 0.12 {
		decay := 1 - a.shakeT/0.12
		phase := float64(a.shakeSeed%1000) * 0.01
		fx.ShakeX = math.Sin((a.shakeT*90)+phase) * a.shakeAmp * decay
		fx.ShakeY = math.Cos((a.shakeT*70)+phase) * a.shakeAmp * decay * 0.6
	}
	return fx
}

// Particles returns the live particle list for screen-space rendering.
func (a *AnimPlayer) Particles() []particle { return a.particles }

func (a *AnimPlayer) spawnParticles(b *beat) {
	for _, ev := range b.events {
		switch ev.Type {
		case core.EvtTerrainDrop:
			x, y := cellAnchor(ev.Pos.R, ev.Pos.C)
			y -= 6
			n := 5
			if ev.NewTerrain == core.Water {
				n = 8
			}
			for i := 0; i < n; i++ {
				ang := -math.Pi/2 + (a.rng.Float64()-0.5)*1.9
				sp := 35 + a.rng.Float64()*55
				clr := ColCream
				if ev.NewTerrain == core.Water {
					clr = ColAqua
					if i%2 == 0 {
						clr = mustHex("#E8FBFF")
					}
				}
				a.particles = append(a.particles, particle{
					x: x + (a.rng.Float64()-0.5)*22, y: y + (a.rng.Float64()-0.5)*8,
					vx: math.Cos(ang) * sp, vy: math.Sin(ang)*sp - 18,
					life: 0.32 + a.rng.Float64()*0.14, maxLife: 0.45, size: 2 + a.rng.Float64()*2, gravity: 190, clr: clr,
				})
			}
		case core.EvtDrowned:
			x, y := cellAnchor(ev.Pos.R, ev.Pos.C)
			y -= 4
			for i := 0; i < 8; i++ {
				ang := -math.Pi/2 + (a.rng.Float64()-0.5)*2.2
				sp := 45 + a.rng.Float64()*65
				a.particles = append(a.particles, particle{
					x: x + (a.rng.Float64()-0.5)*18, y: y,
					vx: math.Cos(ang) * sp, vy: math.Sin(ang)*sp - 20,
					life: 0.35 + a.rng.Float64()*0.15, maxLife: 0.5, size: 2 + a.rng.Float64()*2, gravity: 200, clr: ColCream,
				})
			}
		case core.EvtBumped, core.EvtArmorBroken:
			x, y := cellAnchor(ev.Pos.R, ev.Pos.C)
			for i := 0; i < 4; i++ {
				ang := a.rng.Float64() * 2 * math.Pi
				sp := 25 + a.rng.Float64()*40
				a.particles = append(a.particles, particle{
					x: x, y: y - 8, vx: math.Cos(ang) * sp, vy: math.Sin(ang)*sp - 10,
					life: 0.22, maxLife: 0.22, size: 2, gravity: 80, clr: ColOrange,
				})
			}
		case core.EvtTerrainRaise:
			x, y := cellAnchor(ev.Pos.R, ev.Pos.C)
			for i := 0; i < 5; i++ {
				a.particles = append(a.particles, particle{
					x: x + (a.rng.Float64()-0.5)*20, y: y - 4,
					vx: (a.rng.Float64() - 0.5) * 18, vy: -35 - a.rng.Float64()*30,
					life: 0.3, maxLife: 0.3, size: 2, gravity: 40, clr: ColAqua,
				})
			}
		case core.EvtMineExploded:
			x, y := cellAnchor(ev.Pos.R, ev.Pos.C)
			for i := 0; i < 12; i++ {
				ang := a.rng.Float64() * 2 * math.Pi
				sp := 35 + a.rng.Float64()*80
				clr := ColOrange
				if i%3 == 0 {
					clr = ColGold
				} else if i%3 == 1 {
					clr = ColCream
				}
				a.particles = append(a.particles, particle{
					x: x, y: y - 6, vx: math.Cos(ang) * sp, vy: math.Sin(ang)*sp - 25,
					life: 0.32 + a.rng.Float64()*0.2, maxLife: 0.5, size: 2 + a.rng.Float64()*2.5, gravity: 140, clr: clr,
				})
			}
		case core.EvtBossDamaged:
			x, y := cellAnchor(ev.Pos.R, ev.Pos.C)
			for i := 0; i < 7; i++ {
				ang := a.rng.Float64() * 2 * math.Pi
				sp := 30 + a.rng.Float64()*45
				a.particles = append(a.particles, particle{
					x: x, y: y - 14, vx: math.Cos(ang) * sp, vy: math.Sin(ang)*sp - 15,
					life: 0.28, maxLife: 0.28, size: 2.5, gravity: 100, clr: ColGold,
				})
			}
		}
	}
}
