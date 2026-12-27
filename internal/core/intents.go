package core

import "sort"

func baseActionLimit(s *BattleState) int {
	n := 2
	if s.HasRelic(CurseBloodCrown) {
		n++
	}
	return n
}

// applyEndTurn runs phases 3 and 4, then starts the next round (phase 1) and
// auto-skips only if the player has no legal action whatsoever.
func (e *Engine) applyEndTurn() {
	e.emit(Event{Type: EvtTurnEnded, Amount: e.State.Round})
	e.State.TurnSerial++
	if e.State.Outcome != Ongoing {
		return
	}

	e.executeIntents()
	if e.State.Outcome != Ongoing {
		e.State.Intents = nil
		return
	}
	e.tidePhase()
	e.State.Intents = nil
	if e.State.Outcome != Ongoing {
		return
	}
	e.startNextRoundBase()
	e.autoSkipLoop()
}

func (e *Engine) startNextRoundBase() {
	e.State.Round++
	e.State.ActionsUsed = 0
	e.State.ResetTokens = 0
	e.State.ActionsLimit = baseActionLimit(e.State)
	for i := range e.State.Pieces {
		e.State.Pieces[i].Acted = 0
	}
	e.planAndStartRound(false)
}

func (e *Engine) autoSkipLoop() {
	for guard := 0; guard < 16; guard++ {
		if e.State.Outcome != Ongoing {
			return
		}
		if e.State.ActionsUsed != 0 || e.hasAnyLegalAction() {
			return
		}
		e.emit(Event{Type: EvtTurnEnded, Amount: e.State.Round, Text: "无合法动作，自动跳过"})
		e.State.TurnSerial++
		e.executeIntents()
		if e.State.Outcome != Ongoing {
			e.State.Intents = nil
			return
		}
		e.tidePhase()
		e.State.Intents = nil
		if e.State.Outcome != Ongoing {
			return
		}
		e.startNextRoundBase()
	}
}

func (e *Engine) executeIntents() {
	intents := append([]Intent(nil), e.State.Intents...)
	for _, in := range intents {
		if e.State.Outcome != Ongoing {
			return
		}
		e.executeIntent(in)
		e.flush()
		e.checkOutcome()
	}
}

func (e *Engine) intentActorValid(in Intent) (*Piece, bool) {
	if in.ActorID == 0 {
		return nil, true
	}
	a := e.State.PieceByID(in.ActorID)
	if a == nil || !a.Alive {
		e.emit(Event{Type: EvtIntentSkipped, Cause: CauseEnemyPush, PieceID: in.ActorID, Pos: in.Origin, Text: "敌人已阵亡"})
		return nil, false
	}
	if a.Pos != in.Origin {
		e.emit(Event{Type: EvtIntentSkipped, Cause: CauseEnemyPush, PieceID: a.ID, Pos: a.Pos, To: in.Origin, Text: "敌人被推离原位"})
		return nil, false
	}
	return a, true
}

func (e *Engine) executeIntent(in Intent) {
	actor, ok := e.intentActorValid(in)
	if !ok {
		return
	}
	switch in.Kind {
	case IntentPush:
		e.executeStationaryPush(actor, in)
	case IntentMovePush:
		e.executePathPush(actor, in, false)
	case IntentLeapPush:
		e.executePathPush(actor, in, true)
	case IntentRowSweep:
		e.executeRowSweep(actor, in)
	case IntentSlam:
		e.executeSlam(actor, in)
	case IntentVortexPull:
		e.executeVortexPull(actor, in)
	case IntentSummon:
		e.executeSummon(actor, in)
	}
}

func (e *Engine) executeStationaryPush(actor *Piece, in Intent) {
	if actor == nil {
		return
	}
	e.pushAtCell(actor, in.Target, in.Dir, max(1, in.Amount), in.Kind == IntentPush && in.Note == "melee")
}

func (e *Engine) pushAtCell(actor *Piece, cell Pos, dir Pos, steps int, melee bool) {
	target := e.State.PieceAt(cell)
	if target == nil || target.Fixed {
		e.emit(Event{Type: EvtIntentEmpty, Cause: CauseEnemyPush, PieceID: actor.ID, Pos: cell, Dir: dir})
		return
	}
	pc := PushContext{
		ActorID:     actor.ID,
		TargetID:    target.ID,
		Dir:         dir,
		Steps:       steps,
		Cause:       CauseEnemyPush,
		ExplodeMine: true,
		IsMelee:     melee,
	}
	e.push(&pc)
}

// executePathPush walks (or leaps to) the locked destination, then shoves the
// piece currently standing on the locked target cell in the locked direction.
// If the actor is displaced, blocked, or the landing is no longer valid, the
// whole intent fails.
func (e *Engine) executePathPush(actor *Piece, in Intent, leap bool) {
	if actor == nil {
		return
	}
	if len(in.Path) == 0 {
		e.emit(Event{Type: EvtIntentSkipped, Cause: CauseEnemyPush, PieceID: actor.ID, Pos: actor.Pos, Text: "路径失效"})
		return
	}
	orig := actor.Pos
	if leap {
		dest := in.Path[0]
		if !dest.Valid() || e.State.PieceAt(dest) != nil || e.State.Board[dest.R][dest.C] == Water {
			e.emit(Event{Type: EvtIntentSkipped, Cause: CauseEnemyPush, PieceID: actor.ID, Pos: orig, To: dest, Text: "落点被占"})
			return
		}
		actor.Pos = dest
		e.emit(Event{Type: EvtMoved, Cause: CauseEnemyPush, PieceID: actor.ID, Kind: actor.Kind, Team: actor.Team, From: orig, To: dest})
		e.markDrop(orig, CauseEnemyPush, 0)
	} else {
		// Validate the whole locked path before mutating anything so a blocked
		// later step voids the entire intent.
		for _, step := range in.Path {
			if !step.Valid() || e.State.PieceAt(step) != nil || e.State.Board[step.R][step.C] == Water {
				e.emit(Event{Type: EvtIntentSkipped, Cause: CauseEnemyPush, PieceID: actor.ID, Pos: actor.Pos, To: step, Text: "路径被阻挡"})
				return
			}
		}
		for _, step := range in.Path {
			old := actor.Pos
			actor.Pos = step
			e.emit(Event{Type: EvtMoved, Cause: CauseEnemyPush, PieceID: actor.ID, Kind: actor.Kind, Team: actor.Team, From: old, To: step})
			e.markDrop(old, CauseEnemyPush, 0)
		}
	}
	if in.Note == "move" {
		return
	}
	// After moving, resolve the shove at the locked target cell.
	e.pushAtCell(actor, in.Target, in.Dir, max(1, in.Amount), true)
}

func (e *Engine) executeRowSweep(actor *Piece, in Intent) {
	row := in.Origin.R
	if len(in.Cells) > 0 {
		row = in.Cells[0].R
	}
	if actor != nil {
		row = sweepRow(in, actor.Pos)
	}
	if row < 0 || row >= BoardSize {
		return
	}
	// Front-first ordering in the sweep direction.
	var targets []*Piece
	for i := range e.State.Pieces {
		p := &e.State.Pieces[i]
		if !p.Alive || p.Fixed || p.Pos.R != row {
			continue
		}
		if actor != nil && p.ID == actor.ID {
			continue
		}
		targets = append(targets, p)
	}
	sort.SliceStable(targets, func(i, j int) bool {
		if in.Dir.C < 0 {
			return targets[i].Pos.C < targets[j].Pos.C
		}
		if in.Dir.C > 0 {
			return targets[i].Pos.C > targets[j].Pos.C
		}
		return targets[i].ID < targets[j].ID
	})
	for _, t := range targets {
		if !t.Alive {
			continue
		}
		pc := PushContext{
			ActorID:     0,
			TargetID:    t.ID,
			Dir:         in.Dir,
			Steps:       1,
			Cause:       CauseBossSweep,
			ExplodeMine: true,
		}
		if actor != nil {
			pc.ActorID = actor.ID
		}
		e.push(&pc)
	}
}

func sweepRow(in Intent, _ Pos) int {
	// The planned Cells are all cells of the swept row, so the first cell's row
	// is the authoritative row even if the boss moved within it.
	if len(in.Cells) > 0 {
		return in.Cells[0].R
	}
	return in.Origin.R
}

func (e *Engine) executeSlam(actor *Piece, in Intent) {
	if actor == nil {
		return
	}
	any := false
	for _, c := range in.Cells {
		if c.Valid() && e.State.Board[c.R][c.C] != Water {
			e.markDrop(c, CauseBossSlam, 0)
			any = true
		}
	}
	if !any {
		e.emit(Event{Type: EvtIntentEmpty, Cause: CauseBossSlam, PieceID: actor.ID, Pos: actor.Pos})
	}
}

// pullDirForVortex returns the unit step a piece takes toward the central 2x2
// vortex. It prefers the row axis when both row and column are outside.
func pullDirForVortex(p Pos) (Pos, bool) {
	tr := min(max(p.R, 2), 3)
	tc := min(max(p.C, 2), 3)
	dr, dc := tr-p.R, tc-p.C
	if dr == 0 && dc == 0 {
		return Pos{}, false
	}
	if Abs(dr) >= Abs(dc) && dr != 0 {
		return Pos{Sign(dr), 0}, true
	}
	if dc != 0 {
		return Pos{0, Sign(dc)}, true
	}
	return Pos{Sign(dr), 0}, true
}

func (e *Engine) executeVortexPull(actor *Piece, in Intent) {
	type target struct {
		id   int
		dist int
		dir  Pos
	}
	var targets []target
	for i := range e.State.Pieces {
		p := &e.State.Pieces[i]
		if !p.Alive || p.Fixed || (actor != nil && p.ID == actor.ID) {
			continue
		}
		dir, ok := pullDirForVortex(p.Pos)
		if !ok {
			continue
		}
		tr := min(max(p.Pos.R, 2), 3)
		tc := min(max(p.Pos.C, 2), 3)
		dist := Abs(tr-p.Pos.R) + Abs(tc-p.Pos.C)
		targets = append(targets, target{id: p.ID, dist: dist, dir: dir})
	}
	sort.SliceStable(targets, func(i, j int) bool {
		if targets[i].dist != targets[j].dist {
			return targets[i].dist > targets[j].dist
		}
		return targets[i].id < targets[j].id
	})
	actorID := 0
	if actor != nil {
		actorID = actor.ID
	}
	for _, t := range targets {
		p := e.State.PieceByID(t.id)
		if p == nil || !p.Alive || p.Fixed {
			continue
		}
		pc := PushContext{
			ActorID:     actorID,
			TargetID:    p.ID,
			Dir:         t.dir,
			Steps:       1,
			Cause:       CauseVortexPull,
			ExplodeMine: true,
		}
		e.push(&pc)
	}
}

func (e *Engine) executeSummon(actor *Piece, in Intent) {
	if actor == nil {
		return
	}
	// Choose a free non-water cell farthest from the nearest player piece;
	// ties break in reading order for determinism.
	best := Pos{-1, -1}
	bestScore := -1
	players := e.State.PlayerPieces()
	for r := 0; r < BoardSize; r++ {
		for c := 0; c < BoardSize; c++ {
			pos := Pos{r, c}
			if e.State.Board[r][c] == Water || e.State.PieceAt(pos) != nil {
				continue
			}
			score := 99
			for _, pl := range players {
				d := Abs(pl.Pos.R-r) + Abs(pl.Pos.C-c)
				if d < score {
					score = d
				}
			}
			if score > bestScore {
				bestScore = score
				best = pos
			}
		}
	}
	if best.R < 0 {
		e.emit(Event{Type: EvtIntentEmpty, Cause: CauseEnemyPush, PieceID: actor.ID, Pos: actor.Pos, Text: "没有召唤空位"})
		return
	}
	armor := in.Amount
	if armor < 0 {
		armor = 0
	}
	p := Piece{
		Kind: PieceCannon, Team: TeamEnemy, Pos: best, Armor: armor, MaxArmor: armor,
		HP: 1, MaxHP: 1, SummonRound: e.State.Round,
	}
	id := e.State.AddPiece(p)
	e.emit(Event{Type: EvtSummoned, Cause: CauseEnemyPush, PieceID: id, OtherID: actor.ID, Pos: best, Kind: PieceCannon})
}
