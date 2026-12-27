package run

import (
	"math/rand"
	"testing"

	"tidefall/internal/core"
)

// TestRandomBotWalksManyRuns drives the full run state machine (all fleets,
// Ascension tiers, encounters and bosses) with deterministic random legal
// actions and choices. It is primarily a panic/soft-lock detector for rule and
// UI-independent state transitions.
func TestRandomBotWalksManyRuns(t *testing.T) {
	save := DefaultSave()
	for _, f := range FleetDefs() {
		save.UnlockedFleets = append(save.UnlockedFleets, string(f.ID))
	}
	save.AscensionUnlocked = 10
	save.Shells = 100000
	for runIdx := 0; runIdx < 14; runIdx++ {
		rng := rand.New(rand.NewSource(int64(9000 + runIdx*37)))
		fleets := FleetDefs()
		fleet := fleets[runIdx%len(fleets)].ID
		asc := runIdx % 11
		r, err := StartRun(save, fleet, asc, int64(1234+runIdx*77))
		if err != nil {
			t.Fatalf("run %d StartRun(%s,A%d): %v", runIdx, fleet, asc, err)
		}
		battleTurns := 0
		for step := 0; step < 700; step++ {
			switch r.Phase {
			case PhaseDefeat, PhaseRunVictory:
				// Done with this run.
				step = 1000
			case PhaseMap:
				ch := r.Choices()
				if len(ch) == 0 {
					t.Fatalf("run %d (%s A%d): map phase with no choices (act=%d cycle=%d pos=%d)", runIdx, fleet, asc, r.Act, r.Cycle, r.Position)
				}
				id := ch[rng.Intn(len(ch))]
				if err := r.ChooseNode(id); err != nil {
					t.Fatalf("run %d ChooseNode(%d): %v", runIdx, id, err)
				}
			case PhaseBattle:
				if r.Battle == nil {
					t.Fatalf("run %d: battle phase without battle", runIdx)
				}
				if r.Battle.State.Outcome != core.Ongoing {
					res, err := r.FinishBattle(save)
					if err != nil {
						t.Fatalf("run %d FinishBattle: %v", runIdx, err)
					}
					_ = res
					continue
				}
				battleTurns++
				if battleTurns > 900 {
					t.Fatalf("run %d battle %s did not resolve in 900 actions", runIdx, r.Battle.Encounter)
				}
				acts := r.LegalActions()
				if len(acts) == 0 {
					t.Fatalf("run %d battle %s round %d: no legal actions while ongoing (phase=%s)", runIdx, r.Battle.Encounter, r.Battle.State.Round, r.Phase)
				}
				// Pick a non-EndTurn action when available, with occasional EndTurn
				// once at least one action was used.
				var pick core.Action
				var nonEnd []core.Action
				hasEnd := false
				for _, a := range acts {
					if a.Type == core.ActionEndTurn {
						hasEnd = true
						pick = a
					} else {
						nonEnd = append(nonEnd, a)
					}
				}
				used := r.Battle.State.ActionsUsed
				if len(nonEnd) > 0 && (!hasEnd || used == 0 || rng.Intn(3) != 0 && used < r.Battle.State.ActionsLimit) {
					pick = nonEnd[rng.Intn(len(nonEnd))]
				}
				if _, err := r.ApplyAction(pick); err != nil {
					t.Fatalf("run %d battle %s apply %+v: %v", runIdx, r.Battle.Encounter, pick, err)
				}
				if rng.Intn(14) == 0 && r.Battle != nil && len(r.Battle.Undo) > 0 && r.Battle.State.Outcome == core.Ongoing {
					r.Undo()
				}
				if err := ValidateRun(r); err != nil {
					t.Fatalf("run %d invalid state after action: %v", runIdx, err)
				}
			case PhaseReward:
				if rng.Intn(6) == 0 {
					if err := r.SkipReward(save); err != nil {
						t.Fatalf("run %d SkipReward: %v", runIdx, err)
					}
					continue
				}
				idx := rng.Intn(len(r.Rewards))
				if err := r.ApplyRewardChoice(save, idx); err != nil {
					// Fall back to skip if a randomly favored card is invalid.
					if serr := r.SkipReward(save); serr != nil {
						t.Fatalf("run %d reward idx=%d err=%v skip=%v rewards=%+v", runIdx, idx, err, serr, r.Rewards)
					}
				}
			case PhaseSigilAssign:
				placed := false
				for pi, rp := range r.Roster {
					for _, slot := range SigilSlotsFor(rp) {
						if r.CanAssignSigil(pi, slot, r.PendingSigil) {
							if err := r.AssignSigil(save, pi, slot); err != nil {
								t.Fatalf("run %d AssignSigil(%d,%d): %v", runIdx, pi, slot, err)
							}
							placed = true
							break
						}
					}
					if placed {
						break
					}
				}
				if !placed {
					t.Fatalf("run %d: pending sigil %s has no valid placement", runIdx, r.PendingSigil)
				}
			case PhaseHarbor, PhaseShrine:
				var opts []int
				for i, o := range r.Services {
					if o.Enabled {
						opts = append(opts, i)
					}
				}
				if len(opts) == 0 {
					t.Fatalf("run %d: service phase %s has no enabled options", runIdx, r.Phase)
				}
				idx := opts[rng.Intn(len(opts))]
				if err := r.ApplyServiceChoice(save, idx); err != nil {
					t.Fatalf("run %d ApplyServiceChoice(%d) phase=%s: %v (services=%+v)", runIdx, idx, r.Phase, err, r.Services)
				}
			default:
				t.Fatalf("run %d: unexpected phase %s", runIdx, r.Phase)
			}
		}
		if r.Phase == PhaseRunVictory {
			if err := r.EnterEndless(); err != nil {
				t.Fatalf("run %d EnterEndless: %v", runIdx, err)
			}
			// Play a few Endless nodes to ensure scaling maps/encounters build.
			for i := 0; i < 6 && r.Phase == PhaseMap; i++ {
				ch := r.Choices()
				if len(ch) == 0 {
					break
				}
				if err := r.ChooseNode(ch[rng.Intn(len(ch))]); err != nil {
					t.Fatalf("run %d endless ChooseNode: %v", runIdx, err)
				}
				if r.Phase == PhaseBattle {
					if _, err := r.ApplyAction(core.Action{Type: core.ActionEndTurn}); err != nil {
						// Use any legal action to end the turn when needed.
						acts := r.LegalActions()
						if len(acts) > 0 {
							_, _ = r.ApplyAction(acts[len(acts)-1])
						}
					}
				}
			}
			if err := ValidateRun(r); err != nil {
				t.Fatalf("run %d endless state invalid: %v", runIdx, err)
			}
		}
	}
}
