package core

type explosion struct {
	id    int
	pos   Pos
	cause Cause
}

func (e *Engine) hasMarks() bool {
	for r := 0; r < BoardSize; r++ {
		for c := 0; c < BoardSize; c++ {
			if e.marks[r][c].set {
				return true
			}
		}
	}
	return false
}

// markDrop queues a non-tide terrain drop. Multiple marks on the same tile in
// one settlement collapse into a single drop; tide overrides normal causes and
// the largest pierce value wins.
func (e *Engine) markDrop(pos Pos, cause Cause, ignoreArmor int) {
	if !pos.Valid() || e.dropped[pos] {
		return
	}
	m := &e.marks[pos.R][pos.C]
	if !m.set {
		*m = mark{set: true, cause: cause, tide: cause == CauseTide, ignoreArmor: ignoreArmor}
		return
	}
	if cause == CauseTide {
		m.tide = true
		m.cause = CauseTide
		if ignoreArmor > m.ignoreArmor {
			m.ignoreArmor = ignoreArmor
		}
		return
	}
	if !m.tide && ignoreArmor > m.ignoreArmor {
		m.ignoreArmor = ignoreArmor
	}
}

// MarkTerrainDrop is the exported form available to relic and boss hooks.
func (e *Engine) MarkTerrainDrop(pos Pos, cause Cause) { e.markDrop(pos, cause, 0) }

// HasPendingDrop reports whether pos is already queued to sink/step down in the
// current settlement.
func (e *Engine) HasPendingDrop(pos Pos) bool {
	if !pos.Valid() {
		return false
	}
	if e.marks[pos.R][pos.C].set {
		return true
	}
	for _, ex := range e.extraDrops {
		if ex.pos == pos {
			return true
		}
	}
	return false
}

func effectiveArmor(p *Piece, ignore int) int {
	if p == nil {
		return 0
	}
	ig := ignore
	if p.Team == TeamPlayer {
		ig = 0
	}
	if ig < 0 {
		ig = 0
	}
	return p.Armor - ig
}

// consumeArmor spends enough real layers to overcome the ignored ones. It
// returns false when the unit has no effective protection.
func (e *Engine) consumeArmor(p *Piece, ignore int, pos Pos, cause Cause) bool {
	eff := effectiveArmor(p, ignore)
	if eff <= 0 {
		return false
	}
	ig := ignore
	if p.Team == TeamPlayer {
		ig = 0
	}
	consume := min(p.Armor, ig+1)
	p.Armor -= consume
	e.emit(Event{Type: EvtArmorBroken, Cause: cause, PieceID: p.ID, Pos: pos, Kind: p.Kind, Team: p.Team, Amount: consume})
	return true
}

// push validates and resolves a complete shove, including all steps and hooks.
func (e *Engine) push(pc *PushContext) PushResult {
	if pc.Steps < 1 {
		pc.Steps = 1
	}
	if pc.IgnoreArmor < 0 {
		pc.IgnoreArmor = 0
	}
	res := PushResult{TargetID: pc.TargetID, Cause: pc.Cause, Dir: pc.Dir, Steps: pc.Steps, IsMelee: pc.IsMelee}
	target := e.State.PieceByID(pc.TargetID)
	if target == nil || !target.Alive {
		res.Outcome = PushFixed
		return res
	}
	res.From = target.Pos
	res.To = target.Pos
	if target.Fixed {
		res.Outcome = PushFixed
		return res
	}
	wasMine := target.Kind == PieceSeaMine

	if e.Rules.BeforePush != nil {
		e.Rules.BeforePush(e, pc)
		if pc.Steps < 1 {
			pc.Steps = 1
		}
		if pc.IgnoreArmor < 0 {
			pc.IgnoreArmor = 0
		}
		res.Steps = pc.Steps
	}

	var last stepResult
	movedAny := false
	for step := 0; step < pc.Steps; step++ {
		t := e.State.PieceByID(pc.TargetID)
		if t == nil || !t.Alive {
			break
		}
		last = e.pushStep(pc, t)
		if last.outcome == PushMoved {
			movedAny = true
			res.To = t.Pos
		}
		if last.outcome != PushMoved {
			break
		}
	}
	if last.outcome == 0 && !movedAny {
		// Zero steps or a vanished target: treat as fixed/no-op.
		res.Outcome = PushFixed
		return res
	}
	res.Outcome = last.outcome
	res.BlockerID = last.blockerID
	res.HighBlocked = last.highBlocked
	if movedAny && res.Outcome == PushMoved {
		if t := e.State.PieceByID(pc.TargetID); t != nil && t.Alive {
			res.To = t.Pos
		}
	} else if !movedAny {
		if t := e.State.PieceByID(pc.TargetID); t != nil && t.Alive {
			res.To = t.Pos
		}
	}

	// 浮雷: being shoved explodes after displacement/landing if it survives.
	if wasMine {
		if t := e.State.PieceByID(pc.TargetID); t != nil && t.Alive && t.Kind == PieceSeaMine {
			e.queueExplosion(t.ID, t.Pos)
		}
	}

	if e.Rules.AfterPush != nil {
		e.Rules.AfterPush(e, pc, res)
	}
	return res
}

// PushUnit is the exported push entry point for hooks (chain inertia, boss
// shockwaves, recoil, extra enemy pushes).
func (e *Engine) PushUnit(pc *PushContext) PushResult { return e.push(pc) }

type stepResult struct {
	outcome     PushOutcome
	blockerID   int
	highBlocked bool
}

func (e *Engine) pushStep(pc *PushContext, target *Piece) stepResult {
	from := target.Pos
	dest := from.Add(pc.Dir)

	// 1. Out of bounds or deep water.
	if !dest.Valid() || e.State.Board[dest.R][dest.C] == Water {
		if e.consumeArmor(target, pc.IgnoreArmor, from, pc.Cause) {
			e.emit(Event{Type: EvtBumped, Cause: pc.Cause, PieceID: target.ID, Pos: from, To: dest, Kind: target.Kind, Team: target.Team})
			return stepResult{outcome: PushSavedByArmor}
		}
		if e.Rules.OnWaterEntry != nil {
			if e.Rules.OnWaterEntry(e, target, dest, pc.Cause, true) {
				return stepResult{outcome: PushHandled}
			}
		}
		e.drownPiece(target.ID, from, dest, pc.Cause, false)
		return stepResult{outcome: PushDrowned}
	}

	// 2. Occupied destination: collision with a blocking piece. A High tile
	// occupied by another unit is NOT an empty rock face, so bosses only take
	// the OnHighCollision effect when the High cell is empty (handled in 3).
	if blocker := e.State.PieceAt(dest); blocker != nil {
		e.emit(Event{
			Type: EvtBumped, Cause: pc.Cause, PieceID: target.ID, OtherID: blocker.ID,
			Pos: from, To: dest, Kind: target.Kind, OtherKind: blocker.Kind, Team: target.Team,
		})
		e.markDrop(from, pc.Cause, pc.IgnoreArmor)
		e.markDrop(dest, pc.Cause, 0)
		return stepResult{outcome: PushBlockedByPiece, blockerID: blocker.ID}
	}

	// 3. Unoccupied Land -> High is blocked by the rock face.
	if e.State.Board[from.R][from.C] == Land && e.State.Board[dest.R][dest.C] == High {
		if e.Rules.OnHighCollision != nil {
			if e.Rules.OnHighCollision(e, pc, target, dest) {
				return stepResult{outcome: PushHandled, highBlocked: true}
			}
		}
		e.emit(Event{Type: EvtBumped, Cause: pc.Cause, PieceID: target.ID, Pos: from, To: dest, Kind: target.Kind, Team: target.Team, Text: "高地"})
		e.markDrop(from, pc.Cause, pc.IgnoreArmor)
		return stepResult{outcome: PushBlockedByHigh, highBlocked: true}
	}

	// 4. Normal slide.
	target.Pos = dest
	e.emit(Event{Type: EvtMoved, Cause: pc.Cause, PieceID: target.ID, Kind: target.Kind, Team: target.Team, From: from, To: dest})
	return stepResult{outcome: PushMoved}
}

// ExtraDrop schedules an additional terrain drop on a cell after all normal
// pending drops of the current wave are applied. Content such as Reef Horn
// uses it to shatter High directly into Water, overriding the normal one-level
// cap while keeping the whole resolution deterministic.
func (e *Engine) ExtraDrop(pos Pos, cause Cause) {
	if !pos.Valid() {
		return
	}
	e.extraDrops = append(e.extraDrops, explosion{pos: pos, cause: cause})
}

func (e *Engine) queueExplosion(id int, pos Pos) {
	if e.exploded[id] {
		return
	}
	for _, q := range e.explodeQueue {
		if q.id == id {
			return
		}
	}
	e.explodeQueue = append(e.explodeQueue, explosion{id: id, pos: pos})
}

// flush resolves every pending terrain drop, drowning, and floating-mine chain
// until the settlement is quiescent. Buildings are processed in reading order
// within each wave to keep replays deterministic. It starts a fresh settlement:
// within this call each tile can drop at most one level, except explicitly
// queued ExtraDrop waves (Reef Horn).
func (e *Engine) flush() {
	e.dropped = map[Pos]bool{}
	for wave := 0; wave < maxSettlementDrops; wave++ {
		if e.hasMarks() {
			e.flushMarksPass()
		}
		if len(e.explodeQueue) > 0 {
			e.processExplosion()
			continue
		}
		if !e.hasMarks() {
			if len(e.extraDrops) > 0 {
				ex := e.extraDrops[0]
				e.extraDrops = e.extraDrops[1:]
				// ExtraDrop (e.g. Reef Horn) is an explicit exception to the
				// once-per-settlement cap, so clear its dropped marker first.
				delete(e.dropped, ex.pos)
				cause := ex.cause
				if cause == "" {
					cause = CauseReefHorn
				}
				e.markDrop(ex.pos, cause, 0)
				continue
			}
			break
		}
	}
}

type pendingDrown struct {
	id   int
	pos  Pos
	dest Pos
}

func (e *Engine) flushMarksPass() {
	var cells []Pos
	for r := 0; r < BoardSize; r++ {
		for c := 0; c < BoardSize; c++ {
			if e.marks[r][c].set {
				cells = append(cells, Pos{r, c})
			}
		}
	}
	marks := make(map[Pos]mark, len(cells))
	for _, p := range cells {
		marks[p] = e.marks[p.R][p.C]
		e.marks[p.R][p.C] = mark{}
	}

	var dropRecords []DropRecord
	var drowns []pendingDrown
	var mines []explosion

	for _, pos := range cells {
		m := marks[pos]
		current := e.State.Board[pos.R][pos.C]
		if current == Water || e.dropped[pos] {
			continue
		}
		occ := e.State.PieceAt(pos)
		protected := false
		newT := current - 1

		if occ != nil && newT == Water {
			// Non-tide collapses can be stopped by Armor.
			if !m.tide && effectiveArmor(occ, m.ignoreArmor) > 0 {
				if e.consumeArmor(occ, m.ignoreArmor, pos, m.cause) {
					protected = true
				}
			}
			// Bosses can swallow shoreline collapses (or ignore their own tide).
			if !protected && e.Rules.OnWaterEntry != nil {
				if e.Rules.OnWaterEntry(e, occ, pos, m.cause, false) {
					protected = true
				}
			}
		}
		if protected {
			dropRecords = append(dropRecords, DropRecord{Pos: pos, Before: current, After: current, Cause: m.cause, Tide: m.tide, Protected: true})
			continue
		}

		e.State.Board[pos.R][pos.C] = newT
		e.dropped[pos] = true
		e.emit(Event{Type: EvtTerrainDrop, Cause: m.cause, Pos: pos, Terrain: current, NewTerrain: newT, Tide: m.tide})
		dropRecords = append(dropRecords, DropRecord{Pos: pos, Before: current, After: newT, Cause: m.cause, Tide: m.tide})

		if occ != nil && newT == Water {
			drowns = append(drowns, pendingDrown{id: occ.ID, pos: pos, dest: pos})
		}
		if occ != nil && occ.Kind == PieceSeaMine {
			// Mine terrain-change trigger: explodes even if the sea takes it.
			mines = append(mines, explosion{id: occ.ID, pos: pos})
		}
	}

	// Fire AfterTerrainDrop hooks after all cells in this pass are updated, in
	// reading order (protected cells included), matching observed drop records.
	for _, rec := range dropRecords {
		if e.Rules.AfterTerrainDrop != nil {
			e.Rules.AfterTerrainDrop(e, rec)
		}
	}
	for _, d := range drowns {
		p := e.State.PieceByID(d.id)
		if p == nil || !p.Alive || p.Pos != d.pos {
			continue
		}
		tide := false
		for _, c := range cells {
			if c == d.pos {
				tide = marks[c].tide
				break
			}
		}
		e.drownPiece(d.id, d.pos, d.dest, causeForCell(marks, d.pos), tide)
	}
	for _, m := range mines {
		e.queueExplosion(m.id, m.pos)
	}
}

func causeForCell(marks map[Pos]mark, p Pos) Cause {
	if m, ok := marks[p]; ok {
		return m.cause
	}
	return CauseMove
}

func (e *Engine) processExplosion() {
	ex := e.explodeQueue[0]
	e.explodeQueue = e.explodeQueue[1:]
	if e.exploded[ex.id] {
		return
	}
	e.exploded[ex.id] = true
	// Remove the mine if it is still on the board. Drowned mines already have
	// Alive=false; either way the blast still happens.
	if p := e.State.PieceByID(ex.id); p != nil && p.Alive {
		p.Alive = false
	}
	// Locate the actual current position if the mine still exists, otherwise
	// trust the recorded detonation cell.
	pos := ex.pos
	if p := e.State.PieceByID(ex.id); p != nil && p.Alive {
		pos = p.Pos
	}
	e.emit(Event{Type: EvtMineExploded, Cause: CauseMine, PieceID: ex.id, Pos: pos})
	// The settlement-wide e.dropped check lives in markDrop/flush, so a later
	// explosion wave cannot re-drop a tile already lowered this action.
	for _, d := range Dir4 {
		n := pos.Add(d)
		if n.Valid() {
			e.markDrop(n, CauseMine, 0)
		}
	}
}

// ---- exported helper methods for hooks ------------------------------------

// ResolveArmorSave consumes Armor for a protected unit (if any) and emits the
// armor-broken event. Exposed for custom hooks.
func (e *Engine) ResolveArmorSave(p *Piece, ignore int, pos Pos, cause Cause) bool {
	return e.consumeArmor(p, ignore, pos, cause)
}

// ForceDrown lets content hooks explicitly drown a unit with full bookkeeping.
func (e *Engine) ForceDrown(id int, dest Pos, cause Cause, tide bool) {
	p := e.State.PieceByID(id)
	if p == nil || !p.Alive {
		return
	}
	e.drownPiece(id, p.Pos, dest, cause, tide)
}

// EmitEvent appends a presentation-neutral event for hook-generated effects.
func (e *Engine) EmitEvent(ev Event) { e.emit(ev) }

// MoveNoCollapse moves a piece without affecting terrain (e.g. Recoil Boots)
// and emits a move event.
func (e *Engine) MoveNoCollapse(id int, to Pos, cause Cause) bool {
	p := e.State.PieceByID(id)
	if p == nil || !p.Alive || e.State.PieceAt(to) != nil || !to.Valid() || e.State.Board[to.R][to.C] == Water {
		return false
	}
	from := p.Pos
	p.Pos = to
	e.emit(Event{Type: EvtMoved, Cause: cause, PieceID: p.ID, Kind: p.Kind, Team: p.Team, From: from, To: to})
	return true
}
