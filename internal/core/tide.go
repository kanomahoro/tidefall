package core

// tidePhase resolves the fourth phase of a round: the tide advances only when
// the current round reaches NextTideRound. Tide drops ignore Armor; only the
// BeforeTide hook (Tide Mirror) can defer a tide by one full round.
func (e *Engine) tidePhase() {
	if e.State.Outcome != Ongoing {
		return
	}
	next := e.State.NextTideRound
	if next <= 0 {
		next = 3
		e.State.NextTideRound = next
	}
	if e.State.Round < next {
		return
	}
	plan := TideForecast(e.State)
	plan.Trigger = true
	plan.TriggerRound = next
	if e.Rules.BeforeTide != nil {
		e.Rules.BeforeTide(e, &plan)
	}
	if plan.Freeze {
		e.State.NextTideRound = e.State.Round + 1
		e.emit(Event{Type: EvtTideFrozen, Cause: CauseTide, Amount: e.State.NextTideRound, Pos: Pos{}, Text: "潮汐冻结"})
		return
	}

	e.State.NextTideRound = e.State.Round + 3
	var sinking []Pos
	var delayed []Pos
	for _, cell := range plan.Cells {
		if e.State.TideDelay[cell.R][cell.C] > 0 {
			e.State.TideDelay[cell.R][cell.C]--
			delayed = append(delayed, cell)
			continue
		}
		sinking = append(sinking, cell)
		e.markDrop(cell, CauseTide, 0)
	}
	if e.State.TideMode == TideEyeSides {
		e.State.TideCycle++
	} else {
		e.State.TideLevel = min(3, e.State.TideLevel+1)
	}
	ev := Event{Type: EvtTideRising, Cause: CauseTide, Tide: true, Amount: e.State.TideLevel, Dir: Pos{0, plan.Side}, Text: "潮汐推进"}
	if len(sinking) > 0 {
		ev.Pos = sinking[0]
	}
	e.emit(ev)
	for _, c := range delayed {
		e.emit(Event{Type: EvtTideDelayed, Cause: CauseTide, Pos: c, Text: "退潮令"})
	}
	e.flush()
	e.checkOutcome()
	if e.Rules.AfterTide != nil {
		e.Rules.AfterTide(e, plan)
	}
}
