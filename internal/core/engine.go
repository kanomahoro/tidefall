package core

import (
	"errors"
	"fmt"
)

// Sentinel validation errors. UI code mainly checks err != nil.
var (
	ErrBattleOver       = errors.New("battle is already over")
	ErrIllegalAction    = errors.New("illegal action")
	ErrNotEnoughActions = errors.New("no actions remaining")
	ErrPieceCannotAct   = errors.New("piece cannot act")
	ErrMustActFirst     = errors.New("must act at least once before ending the turn")
)

func newEngine(s BattleState, r Rules) *Engine {
	st := s.Clone()
	if st.Counters == nil {
		st.Counters = map[string]int{}
	}
	if st.ActionsLimit == 0 {
		st.ActionsLimit = 2
	}
	return &Engine{
		State:    &st,
		Rules:    &r,
		exploded: map[int]bool{},
		dropped:  map[Pos]bool{},
	}
}

// Apply validates and executes one player action on a clone of s. It never
// mutates the input state. On error the original state is returned unchanged.
func Apply(s BattleState, a Action, r Rules) (BattleState, []Event, error) {
	if s.Outcome != Ongoing {
		return s, nil, ErrBattleOver
	}
	if err := ValidateAction(&s, a, r); err != nil {
		return s, nil, err
	}
	e := newEngine(s, r)
	if a.Type == ActionEndTurn {
		e.applyEndTurn()
		return *e.State, e.Events, nil
	}
	info := &ActionInfo{DrownedBefore: e.drownedCount()}
	if err := e.applyAction(a, info); err != nil {
		return s, nil, err
	}
	info.DrownedAfter = e.drownedCount()
	if e.Rules.AfterAction != nil {
		e.Rules.AfterAction(e, a, info)
	}
	e.flush()
	e.checkOutcome()
	return *e.State, e.Events, nil
}

// PrepareBattle resets per-round resources, asks the ruleset for its opening
// intents, emits RoundStarted and auto-skips only when the player truly has no
// legal action at all. Call it once after building a fresh BattleState.
func PrepareBattle(s BattleState, r Rules) (BattleState, []Event) {
	e := newEngine(s, r)
	e.State.ActionsUsed = 0
	e.State.ResetTokens = 0
	e.State.ActionsLimit = baseActionLimit(e.State)
	e.State.Round = 1
	if e.State.NextTideRound == 0 {
		e.State.NextTideRound = 3
	}
	e.planAndStartRound(true)
	e.autoSkipLoop()
	return *e.State, e.Events
}

func (e *Engine) emit(ev Event) { e.Events = append(e.Events, ev) }

func (e *Engine) planAndStartRound(first bool) {
	if e.Rules.PlanIntents != nil {
		planned := e.Rules.PlanIntents(e.State)
		intents := make([]Intent, 0, len(planned))
		for _, in := range planned {
			if in.ActorID != 0 {
				p := e.State.PieceByID(in.ActorID)
				if p == nil || !p.Alive {
					continue
				}
			}
			in.Seq = len(intents) + 1
			intents = append(intents, in)
		}
		e.State.Intents = intents
	} else {
		e.State.Intents = nil
	}
	if e.Rules.OnTurnStart != nil {
		e.Rules.OnTurnStart(e)
	}
	txt := "回合开始"
	if first {
		txt = "战斗开始"
	}
	e.emit(Event{Type: EvtRoundStarted, Amount: e.State.Round, Text: txt})
}

func (e *Engine) applyAction(a Action, info *ActionInfo) error {
	switch a.Type {
	case ActionMove:
		return e.applyMove(a, info)
	case ActionRaise:
		return e.applyRaise(a)
	case ActionWave:
		return e.applyWave(a, info)
	case ActionScrollRaise, ActionScrollSwap, ActionScrollEbb, ActionScrollQuake:
		return e.applyScroll(a, info)
	default:
		return ErrIllegalAction
	}
}

func (e *Engine) consumeScroll(id ScrollID) {
	for i, x := range e.State.Scrolls {
		if x == id {
			e.State.Scrolls = append(e.State.Scrolls[:i], e.State.Scrolls[i+1:]...)
			return
		}
	}
}

// beginPieceAction validates and consumes the shared action budget for a
// player piece. It handles Doom Chain's second Anchor action and reset tokens.
func (e *Engine) beginPieceAction(p *Piece) error {
	if p.Team != TeamPlayer || !p.Alive {
		return fmt.Errorf("%w: not a living player piece", ErrIllegalAction)
	}
	if e.State.ActionsUsed >= e.State.ActionsLimit {
		return ErrNotEnoughActions
	}
	limit := 1
	if e.State.HasRelic(RelicDoomChain) && p.Kind == PieceAnchor && e.State.OnlyAnchorAlive() {
		limit = 2
	}
	if p.Acted >= limit {
		if e.State.ResetTokens <= 0 {
			return ErrPieceCannotAct
		}
		e.State.ResetTokens--
		p.Acted = 0
		e.emit(Event{Type: EvtExtraAction, PieceID: p.ID, Pos: p.Pos, Kind: p.Kind, Text: "重置行动"})
	}
	p.Acted++
	e.State.ActionsUsed++
	return nil
}

func (e *Engine) applyMove(a Action, info *ActionInfo) error {
	p := e.State.PieceByID(a.PieceID)
	from := p.Pos
	if err := e.beginPieceAction(p); err != nil {
		return err
	}

	// Capture enemies crossed by a Skip before moving; this drives 借力水跃.
	var crossed []int
	if p.Kind == PieceSkip && a.To != from {
		crossed = e.crossedEnemies(from, a.To)
	}

	p.Pos = a.To
	e.emit(Event{Type: EvtMoved, Cause: CauseMove, PieceID: p.ID, Kind: p.Kind, Team: p.Team, From: from, To: a.To})
	e.leaveTile(p.ID, from)

	if p.Kind == PieceSkip && e.State.HasRelic(RelicLeapStrike) {
		for _, id := range crossed {
			en := e.State.PieceByID(id)
			if en == nil || !en.Alive {
				continue
			}
			e.emit(Event{Type: EvtLeapStrike, Cause: CauseLeapStrike, PieceID: id, OtherID: p.ID, Pos: en.Pos, Kind: en.Kind})
			e.markDrop(en.Pos, CauseLeapStrike, 0)
		}
	}

	if p.Kind == PieceRam && a.TargetID != 0 {
		target := e.State.PieceByID(a.TargetID)
		if target == nil || !target.Alive {
			return ErrIllegalAction
		}
		dir, _ := UnitDir(p.Pos, target.Pos)
		pc := PushContext{
			ActorID:     p.ID,
			TargetID:    target.ID,
			Dir:         dir,
			Steps:       1,
			Cause:       CauseRam,
			IgnoreArmor: p.SigilCount(SigilPierce),
			ExplodeMine: true,
			IsMelee:     true,
		}
		if e.State.HasRelic(CurseGluttonCoral) || e.State.HasRelic(CurseRustTip) {
			pc.Steps++
		}
		res := e.push(&pc)
		if res.Outcome != PushFixed {
			info.PushResolved = true
			info.PushResult = res
		}
	}
	return nil
}

// leaveTile applies voluntary departure decay with Floating Buoy / Light Body
// protection. Buoy is always consumed first when both apply.
func (e *Engine) leaveTile(pieceID int, old Pos) {
	p := e.State.PieceByID(pieceID)
	if p == nil {
		return
	}
	if e.State.Board[old.R][old.C] != Land {
		e.markDrop(old, CauseMove, 0)
		return
	}
	if e.State.HasRelic(RelicFloatingBuoy) && old.IsCenter() && e.State.Counter("buoy_used") < 3 {
		e.State.AddCounter("buoy_used", 1)
		e.emit(Event{Type: EvtTileProtected, Cause: CauseMove, Pos: old, PieceID: p.ID, TileID: string(RelicFloatingBuoy), Text: "浮动浮标"})
		return
	}
	light := p.SigilCount(SigilLight)
	if light > 0 {
		key := fmt.Sprintf("light_%d", p.ID)
		if e.State.Counter(key) < 2*light {
			e.State.AddCounter(key, 1)
			e.emit(Event{Type: EvtTileProtected, Cause: CauseMove, Pos: old, PieceID: p.ID, TileID: string(SigilLight), Text: "轻身"})
			return
		}
	}
	e.markDrop(old, CauseMove, 0)
}

func (e *Engine) crossedEnemies(from, to Pos) []int {
	d, ok := UnitDir(from, to)
	if !ok {
		return nil
	}
	dist := max(Abs(to.R-from.R), Abs(to.C-from.C))
	if dist < 2 {
		return nil
	}
	var ids []int
	for step := 1; step < dist; step++ {
		pos := from.Add(Pos{d.R * step, d.C * step})
		if p := e.State.PieceAt(pos); p != nil && p.Team == TeamEnemy {
			ids = append(ids, p.ID)
		}
	}
	return ids
}

func (e *Engine) applyRaise(a Action) error {
	p := e.State.PieceByID(a.PieceID)
	if err := e.beginPieceAction(p); err != nil {
		return err
	}
	e.raiseAt(a.To, CauseRaise)
	for _, ex := range a.Extras {
		e.raiseAt(ex, CauseRaise)
	}
	if e.State.HasRelic(RelicDoubleBedrock) {
		self := p.Pos
		if e.State.Board[self.R][self.C] == Land && e.State.PieceAt(self) == p {
			e.State.Board[self.R][self.C] = High
			e.emit(Event{Type: EvtTerrainRaise, Cause: CauseRaise, Pos: self, PieceID: p.ID, Terrain: Land, NewTerrain: High, TileID: string(RelicDoubleBedrock)})
		}
	}
	if e.State.HasRelic(CurseGreedyBase) {
		e.emit(Event{Type: EvtCurseBacklash, Cause: CauseCurse, Pos: p.Pos, PieceID: p.ID, TileID: string(CurseGreedyBase), Text: "贪潮基座"})
		e.markDrop(p.Pos, CauseCurse, 0)
	}
	return nil
}

func (e *Engine) raiseAt(pos Pos, cause Cause) bool {
	if !pos.Valid() {
		return false
	}
	t := e.State.Board[pos.R][pos.C]
	if t >= High || e.State.PieceAt(pos) != nil {
		return false
	}
	e.State.Board[pos.R][pos.C] = t + 1
	e.emit(Event{Type: EvtTerrainRaise, Cause: cause, Pos: pos, Terrain: t, NewTerrain: t + 1})
	return true
}

func (e *Engine) applyWave(a Action, info *ActionInfo) error {
	p := e.State.PieceByID(a.PieceID)
	target := e.State.PieceByID(a.TargetID)
	if target == nil || !target.Alive {
		return ErrIllegalAction
	}
	if err := e.beginPieceAction(p); err != nil {
		return err
	}
	if a.WaveMode == WaveStrike {
		e.DamageBoss(target.ID, 1, "wave")
		return nil
	}
	ray, _ := UnitDir(p.Pos, target.Pos) // direction from Wave toward target
	moveDir := ray
	if a.WaveMode == WavePull {
		moveDir = Pos{-ray.R, -ray.C}
	}
	origin := target.Pos

	// 怒涛回响: capture the unit one cell behind the target before moving it.
	echoID := 0
	if e.State.HasRelic(RelicWaveEcho) {
		behind := origin.Add(ray)
		if bp := e.State.PieceAt(behind); bp != nil && bp.ID != target.ID {
			echoID = bp.ID
		}
	}

	pc := PushContext{
		ActorID:     p.ID,
		TargetID:    target.ID,
		Dir:         moveDir,
		Steps:       1,
		Cause:       CauseWave,
		MarkOrigin:  true,
		ExplodeMine: true,
	}
	res := e.push(&pc)
	if res.Outcome != PushFixed && res.Outcome != PushSavedByArmor && res.Outcome != PushHandled {
		e.markDrop(origin, CauseWave, 0)
	}
	if res.Outcome != PushFixed {
		info.PushResolved = true
		info.PushResult = res
	}

	if echoID != 0 {
		if ep := e.State.PieceByID(echoID); ep != nil && ep.Alive && !ep.Fixed {
			e.emit(Event{Type: EvtWaveEcho, Cause: CauseWaveEcho, PieceID: ep.ID, Pos: ep.Pos, TileID: string(RelicWaveEcho)})
			epc := PushContext{
				ActorID:     p.ID,
				TargetID:    ep.ID,
				Dir:         moveDir,
				Steps:       1,
				Cause:       CauseWaveEcho,
				ExplodeMine: true,
			}
			e.push(&epc)
		}
	}
	return nil
}

func (e *Engine) applyScroll(a Action, info *ActionInfo) error {
	switch a.Type {
	case ActionScrollRaise:
		e.consumeScroll(ScrollRaise)
		e.emit(Event{Type: EvtScrollUsed, Cause: CauseScroll, Pos: a.To, TileID: string(ScrollRaise), Text: "抬升之石"})
		e.raiseAt(a.To, CauseScroll)
	case ActionScrollSwap:
		e.consumeScroll(ScrollSwap)
		p1, p2 := e.State.PieceByID(a.PieceID), e.State.PieceByID(a.TargetID)
		pos1, pos2 := p1.Pos, p2.Pos
		p1.Pos, p2.Pos = pos2, pos1
		e.emit(Event{Type: EvtScrollUsed, Cause: CauseScroll, Pos: pos1, To: pos2, PieceID: p1.ID, OtherID: p2.ID, TileID: string(ScrollSwap), Text: "换位漩涡"})
		e.emit(Event{Type: EvtMoved, Cause: CauseScroll, PieceID: p1.ID, Kind: p1.Kind, Team: p1.Team, From: pos1, To: pos2})
		e.emit(Event{Type: EvtMoved, Cause: CauseScroll, PieceID: p2.ID, Kind: p2.Kind, Team: p2.Team, From: pos2, To: pos1})
	case ActionScrollEbb:
		e.consumeScroll(ScrollEbb)
		cells := NextTideCells(e.State)
		e.emit(Event{Type: EvtScrollUsed, Cause: CauseScroll, TileID: string(ScrollEbb), Text: "退潮令"})
		for _, c := range cells {
			e.State.TideDelay[c.R][c.C] += 2
			e.emit(Event{Type: EvtTideDelayed, Cause: CauseScroll, Pos: c, Amount: e.State.TideDelay[c.R][c.C], Text: "退潮令"})
		}
	case ActionScrollQuake:
		e.consumeScroll(ScrollQuake)
		e.emit(Event{Type: EvtScrollUsed, Cause: CauseScroll, Dir: a.Dir, Text: "海震"})
		ids := e.linePieceIDs(a.LineAxis, a.LineIndex, a.Dir)
		for _, id := range ids {
			p := e.State.PieceByID(id)
			if p == nil || !p.Alive || p.Fixed || p.Kind == PieceAnchor {
				continue
			}
			steps := 1
			if e.State.HasRelic(CurseRustTip) {
				steps++
			}
			pc := PushContext{
				ActorID:     0,
				TargetID:    p.ID,
				Dir:         a.Dir,
				Steps:       steps,
				Cause:       CauseQuake,
				ExplodeMine: true,
			}
			res := e.push(&pc)
			if res.Outcome != PushFixed {
				info.PushResolved = true
				info.PushResult = res
			}
		}
	}
	return nil
}

// linePieceIDs returns non-anchor pieces on the selected line ordered from the
// front edge (in the shove direction) toward the back.
func (e *Engine) linePieceIDs(axis uint8, index int, dir Pos) []int {
	type ent struct {
		id  int
		key int
	}
	var es []ent
	for _, p := range e.State.Pieces {
		if !p.Alive || p.Fixed || p.Kind == PieceAnchor {
			continue
		}
		if axis == 0 {
			if p.Pos.R != index {
				continue
			}
			key := p.Pos.C
			if dir.C < 0 {
				key = -key
			}
			es = append(es, ent{p.ID, key})
		} else {
			if p.Pos.C != index {
				continue
			}
			key := p.Pos.R
			if dir.R < 0 {
				key = -key
			}
			es = append(es, ent{p.ID, key})
		}
	}
	// front-first: if moving toward higher indices, larger coordinate first.
	for i := 1; i < len(es); i++ {
		for j := i; j > 0; j-- {
			if es[j].key > es[j-1].key {
				es[j], es[j-1] = es[j-1], es[j]
			} else {
				break
			}
		}
	}
	out := make([]int, len(es))
	for i, en := range es {
		out[i] = en.id
	}
	return out
}

func (e *Engine) drownedCount() int {
	n := 0
	for _, ev := range e.Events {
		if ev.Type == EvtDrowned || ev.Type == EvtPieceDied {
			n++
		}
	}
	return n
}

// --- death, damage, outcome -------------------------------------------------

func (e *Engine) drownPiece(id int, pos Pos, dest Pos, cause Cause, tide bool) {
	p := e.State.PieceByID(id)
	if p == nil || !p.Alive {
		return
	}
	p.Alive = false
	p.Armor = 0
	e.emit(Event{Type: EvtDrowned, Cause: cause, PieceID: p.ID, Pos: pos, To: dest, Kind: p.Kind, Team: p.Team, Tide: tide})
	rec := DrownRecord{PieceID: p.ID, Kind: p.Kind, Team: p.Team, Pos: pos, Dest: dest, Cause: cause, Tide: tide}
	snapshot := *p
	if e.Rules.AfterDrown != nil {
		e.Rules.AfterDrown(e, rec)
	}
	if snapshot.Team == TeamPlayer {
		if snapshot.Kind == PieceAnchor {
			e.setDefeat("锚卫阵亡")
		} else {
			e.State.Hull = max(0, e.State.Hull-1)
			e.emit(Event{Type: EvtHullLost, PieceID: snapshot.ID, Kind: snapshot.Kind, Amount: 1, Text: "棋子阵亡"})
			if e.State.Hull <= 0 {
				e.setDefeat("船壳耗尽")
			}
		}
	}
}

// KillUnit removes a unit without the drowning pipeline (boss HP depletion).
func (e *Engine) killUnit(p *Piece, cause Cause) {
	if p == nil || !p.Alive {
		return
	}
	p.Alive = false
	p.Armor = 0
	e.emit(Event{Type: EvtPieceDied, Cause: cause, PieceID: p.ID, Pos: p.Pos, Kind: p.Kind, Team: p.Team})
	wasBoss := p.Kind.IsBoss()
	snap := *p
	if p.Team == TeamPlayer {
		if snap.Kind == PieceAnchor {
			e.setDefeat("锚卫阵亡")
		} else {
			e.State.Hull = max(0, e.State.Hull-1)
			e.emit(Event{Type: EvtHullLost, PieceID: snap.ID, Kind: snap.Kind, Amount: 1})
			if e.State.Hull <= 0 {
				e.setDefeat("船壳耗尽")
			}
		}
	}
	if wasBoss && e.Rules.OnBossDefeated != nil {
		e.Rules.OnBossDefeated(e, snap)
	}
}

// DamageBoss applies direct HP damage, bypassing Armor. It is exported for
// enemy/relic hook implementations.
func (e *Engine) DamageBoss(id int, n int, reason string) {
	p := e.State.PieceByID(id)
	if p == nil || !p.Alive || n <= 0 {
		return
	}
	p.HP -= n
	if p.HP < 0 {
		p.HP = 0
	}
	e.emit(Event{Type: EvtBossDamaged, PieceID: p.ID, Pos: p.Pos, Kind: p.Kind, Amount: n, HP: p.HP, Text: reason})
	if p.HP <= 0 {
		e.killUnit(p, CauseBossHPDepleted)
	}
}

// CauseBossHPDepleted marks a boss removed by reaching zero HP.
const CauseBossHPDepleted Cause = "boss_hp_depleted"

func (e *Engine) setDefeat(reason string) {
	if e.State.Outcome == Ongoing {
		e.State.Outcome = Defeat
		e.State.LossReason = reason
	}
}

func (e *Engine) checkOutcome() {
	if e.State.Outcome != Ongoing {
		return
	}
	anchor := e.State.Anchor()
	if anchor == nil {
		e.setDefeat("锚卫阵亡")
		return
	}
	if e.State.Hull <= 0 {
		e.setDefeat("船壳耗尽")
		return
	}
	for _, p := range e.State.Pieces {
		if p.Alive && p.Team == TeamEnemy {
			return
		}
	}
	e.State.Outcome = Victory
	if e.State.WinReason == "" {
		e.State.WinReason = "敌方核心全灭"
	}
}
