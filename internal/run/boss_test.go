package run

import (
	"testing"

	"tidefall/internal/core"
)

// TestEyeBossSolvableWithBalancedWave verifies the default Eye arena and tide
// schedule allow a clean 6-round solution: Wave steps to (3,2), then shoves the
// Eye upward into the water gap at (0,2) every round, racing the side tides.
func TestEyeBossSolvableWithBalancedWave(t *testing.T) {
	save := DefaultSave()
	r, err := StartRun(save, FleetBalanced, 0, 555)
	if err != nil {
		t.Fatal(err)
	}
	bossNode := &MapNode{ID: 11, Layer: 4, Type: NodeBoss, Act: 3}
	r.Act = 3
	r.Map = NewActMap(r.Seed, 3, 0)
	bossID := r.Map.Layers[4][0]
	realNode, _ := r.Map.Node(bossID)
	bs, _, err := BuildEncounterBattle(r, realNode)
	if err != nil {
		t.Fatal(err)
	}
	_ = bossNode
	r.Position = bossID
	r.Battle = bs
	r.Phase = PhaseBattle
	if r.Battle.State.TideMode != core.TideEyeSides || r.Battle.State.TideCycle != 0 {
		t.Fatalf("Eye battle should use side tide mode, got mode=%v cycle=%d", r.Battle.State.TideMode, r.Battle.State.TideCycle)
	}
	var eyeID, waveID int
	for _, p := range r.Battle.State.Pieces {
		if p.Kind == core.PieceEye {
			eyeID = p.ID
		}
		if p.Kind == core.PieceWave {
			waveID = p.ID
		}
	}
	if eyeID == 0 || waveID == 0 {
		t.Fatal("missing Eye or Wave")
	}
	if r.Battle.State.Board[0][2] != core.Water {
		t.Fatal("Eye arena must have water above the Eye at (0,2)")
	}
	// Round 1: Wave moves from (4,2) to (3,2) (High), then EndTurn.
	if err := applyAndCheck(r, core.Action{Type: core.ActionMove, PieceID: waveID, To: core.Pos{R: 3, C: 2}}); err != nil {
		t.Fatalf("R1 Wave move: %v", err)
	}
	if err := applyAndCheck(r, core.Action{Type: core.ActionEndTurn}); err != nil {
		t.Fatalf("R1 EndTurn: %v", err)
	}
	// Rounds 2..6: Wave pushes the Eye upward into water every round.
	wantHP := 5
	for round := 2; round <= 6; round++ {
		st := &r.Battle.State
		if st.Round != round {
			t.Fatalf("expected round %d, got %d", round, st.Round)
		}
		a := core.Action{Type: core.ActionWave, PieceID: waveID, TargetID: eyeID, WaveMode: core.WavePush}
		if err := applyAndCheck(r, a); err != nil {
			t.Fatalf("round %d Wave push failed: %v", round, err)
		}
		wantHP--
		eye := r.Battle.State.PieceByID(eyeID)
		if eye.HP != wantHP {
			t.Fatalf("round %d: expected Eye HP %d, got %d", round, wantHP, eye.HP)
		}
		if eye.Pos != (core.Pos{R: 1, C: 2}) {
			t.Fatalf("round %d: Eye should stay at (1,2) after shoreline swallow, got %v", round, eye.Pos)
		}
		if r.Battle.State.Outcome == core.Victory {
			if round != 6 {
				t.Fatalf("Eye died too early at round %d?", round)
			}
			break
		}
		if err := applyAndCheck(r, core.Action{Type: core.ActionEndTurn}); err != nil {
			t.Fatalf("round %d EndTurn: %v", round, err)
		}
		if r.Battle.State.Outcome == core.Defeat {
			t.Fatalf("round %d: unexpected defeat: %s", round, r.Battle.State.LossReason)
		}
	}
	if r.Battle.State.Outcome != core.Victory {
		t.Fatalf("Eye should be defeated by round 6, outcome=%v eyeHP=%d", r.Battle.State.Outcome, r.Battle.State.PieceByID(eyeID).HP)
	}
	if a := r.Battle.State.Anchor(); a == nil || !a.Alive {
		t.Fatal("Anchor should survive the 6-round Eye solution")
	}
	// FinishBattle grants boss rewards and +1 hull if not capped, advancing to reward phase.
	res, err := r.FinishBattle(save)
	if err != nil || res.Outcome != core.Victory || res.NodeType != NodeBoss || r.Phase != PhaseReward {
		t.Fatalf("boss finish failed: res=%+v err=%v phase=%s", res, err, r.Phase)
	}
	if len(r.Rewards) != 3 {
		t.Fatalf("boss reward should have 3 cards, got %d", len(r.Rewards))
	}
	// Taking the boss reward on Act 3 should finish the main run with banked shells.
	if err := r.ApplyRewardChoice(save, 0); err != nil {
		t.Fatalf("boss reward choice: %v", err)
	}
	if r.Phase != PhaseRunVictory || save.TotalWins != 1 {
		t.Fatalf("Act3 boss reward should reach run victory: phase=%s wins=%d", r.Phase, save.TotalWins)
	}
	if save.Shells <= 0 {
		t.Fatalf("main-run victory should bank shells, got %d", save.Shells)
	}
}

func applyAndCheck(r *RunState, a core.Action) error {
	_, err := r.ApplyAction(a)
	return err
}

// TestPincerBossSolvableBalancedScript verifies the default Pincer arena and
// a 5-round plan: Wave steps to (3,2) and hammers the Pincer upward into the
// water gap at (0,2) once per round (armor first, then 3 HP), while the Anchor
// sidesteps the odd-round row sweeps and climbs onto the central High before
// the round-4 slam.
func TestPincerBossSolvableBalancedScript(t *testing.T) {
	save := DefaultSave()
	r, err := StartRun(save, FleetBalanced, 0, 333)
	if err != nil {
		t.Fatal(err)
	}
	r.Map = NewActMap(r.Seed, 1, 0)
	bossID := r.Map.Layers[4][0]
	node, _ := r.Map.Node(bossID)
	bs, _, err := BuildEncounterBattle(r, node)
	if err != nil {
		t.Fatal(err)
	}
	r.Position = bossID
	r.Battle = bs
	r.Phase = PhaseBattle
	st := &r.Battle.State
	var waveID, ramID, anchorID, pincerID int
	for _, p := range st.Pieces {
		switch p.Kind {
		case core.PieceWave:
			waveID = p.ID
		case core.PieceRam:
			ramID = p.ID
		case core.PieceAnchor:
			anchorID = p.ID
		case core.PiecePincer:
			pincerID = p.ID
		}
	}
	if waveID == 0 || ramID == 0 || anchorID == 0 || pincerID == 0 {
		t.Fatalf("missing pieces wave=%d ram=%d anchor=%d pincer=%d", waveID, ramID, anchorID, pincerID)
	}
	if st.PieceByID(pincerID).Pos != (core.Pos{R: 1, C: 2}) || st.Board[0][2] != core.Water {
		t.Fatalf("Pincer should start at (1,2) below the water gap (0,2): pos=%v board00=%v", st.PieceByID(pincerID).Pos, st.Board[0][2])
	}
	if st.PieceByID(anchorID).Pos != (core.Pos{R: 4, C: 3}) || st.PieceByID(waveID).Pos != (core.Pos{R: 4, C: 2}) {
		t.Fatalf("boss spawns should place Anchor at (4,3) and Wave at (4,2): anchor=%v wave=%v", st.PieceByID(anchorID).Pos, st.PieceByID(waveID).Pos)
	}
	must := func(round int, a core.Action) {
		t.Helper()
		if err := applyAndCheck(r, a); err != nil {
			t.Fatalf("round %d action %s failed: %v", round, a.TypeLabel(), err)
		}
	}
	// R1: Wave steps up, Ram clears the future water cell, then EndTurn.
	must(1, core.Action{Type: core.ActionMove, PieceID: waveID, To: core.Pos{R: 3, C: 2}})
	must(1, core.Action{Type: core.ActionMove, PieceID: ramID, To: core.Pos{R: 3, C: 1}})
	must(1, core.Action{Type: core.ActionEndTurn})
	if st.Outcome == core.Defeat {
		t.Fatalf("defeat after R1: %s", st.LossReason)
	}
	// R2: first water shove only strips Armor; Anchor moves to (4,3) before the
	// future rightward sweep.
	must(2, core.Action{Type: core.ActionWave, PieceID: waveID, TargetID: pincerID, WaveMode: core.WavePush})
	if p := st.PieceByID(pincerID); p.Armor != 0 || p.HP != 3 {
		t.Fatalf("R2 should strip Armor only: armor=%d hp=%d", p.Armor, p.HP)
	}
	must(2, core.Action{Type: core.ActionMove, PieceID: anchorID, To: core.Pos{R: 4, C: 3}})
	must(2, core.Action{Type: core.ActionEndTurn})
	if st.Outcome == core.Defeat {
		t.Fatalf("defeat after R2: %s", st.LossReason)
	}
	// R3: water shove costs HP 3→2; EndTurn sweep is absorbed by Anchor Armor.
	must(3, core.Action{Type: core.ActionWave, PieceID: waveID, TargetID: pincerID, WaveMode: core.WavePush})
	if st.PieceByID(pincerID).HP != 2 {
		t.Fatalf("R3 expected Pincer HP 2, got %d", st.PieceByID(pincerID).HP)
	}
	must(3, core.Action{Type: core.ActionEndTurn})
	if st.Outcome == core.Defeat {
		t.Fatalf("defeat after R3: %s", st.LossReason)
	}
	a := st.PieceByID(anchorID)
	if a == nil || !a.Alive || a.Pos != (core.Pos{R: 4, C: 3}) {
		t.Fatalf("Anchor should survive the R3 sweep at (4,3): %+v", a)
	}
	// R4: HP 2→1, then Anchor climbs onto the central High (3,3) before the slam.
	must(4, core.Action{Type: core.ActionWave, PieceID: waveID, TargetID: pincerID, WaveMode: core.WavePush})
	if st.PieceByID(pincerID).HP != 1 {
		t.Fatalf("R4 expected Pincer HP 1, got %d", st.PieceByID(pincerID).HP)
	}
	must(4, core.Action{Type: core.ActionMove, PieceID: anchorID, To: core.Pos{R: 3, C: 3}})
	must(4, core.Action{Type: core.ActionEndTurn})
	if st.Outcome == core.Defeat {
		t.Fatalf("defeat after R4: %s", st.LossReason)
	}
	// R5: final water shove kills the Pincer; neutral mines do not block victory.
	must(5, core.Action{Type: core.ActionWave, PieceID: waveID, TargetID: pincerID, WaveMode: core.WavePush})
	if st.PieceByID(pincerID).Alive {
		t.Fatal("Pincer should be destroyed by the fourth water shove")
	}
	if st.Outcome != core.Victory {
		t.Fatalf("Pincer script should win on R5, outcome=%v", st.Outcome)
	}
	res, err := r.FinishBattle(save)
	if err != nil || res.Outcome != core.Victory || res.NodeType != NodeBoss || r.Phase != PhaseReward || len(r.Rewards) != 3 {
		t.Fatalf("Pincer finish failed: res=%+v err=%v phase=%s rewards=%d", res, err, r.Phase, len(r.Rewards))
	}
}

// TestVortexBossSolvableByReefHornBreaker verifies the Wave-less Breaker fleet
// has a concrete solution: Reef Horn turns the crab/mine chain drownings into
// Vortex damage, and a second-round pull finishes the boss.
func TestVortexBossSolvableByReefHornBreaker(t *testing.T) {
	save := DefaultSave()
	save.UnlockedFleets = append(save.UnlockedFleets, string(FleetBreaker))
	r, err := StartRun(save, FleetBreaker, 0, 1097)
	if err != nil {
		t.Fatal(err)
	}
	r.Act = 2
	r.Map = NewActMap(r.Seed, 2, 0)
	bossID := r.Map.Layers[4][0]
	node, _ := r.Map.Node(bossID)
	bs, _, err := BuildEncounterBattle(r, node)
	if err != nil {
		t.Fatal(err)
	}
	r.Position = bossID
	r.Battle = bs
	r.Phase = PhaseBattle
	st := &r.Battle.State
	var ramID, skipID, crabID int
	for _, p := range st.Pieces {
		switch p.Kind {
		case core.PieceRam:
			if ramID == 0 {
				ramID = p.ID
			}
		case core.PieceSkip:
			skipID = p.ID
		case core.PieceCrab:
			crabID = p.ID
		}
	}
	if ramID == 0 || skipID == 0 || crabID == 0 {
		t.Fatalf("missing pieces ram=%d skip=%d crab=%d", ramID, skipID, crabID)
	}
	must := func(round int, a core.Action) {
		t.Helper()
		if err := applyAndCheck(r, a); err != nil {
			t.Fatalf("round %d action %s failed: %v", round, a.TypeLabel(), err)
		}
	}
	// R1: Ram shoves the crab into the mine line; the resulting drownings feed
	// the Vortex through Reef Horn.
	must(1, core.Action{Type: core.ActionMove, PieceID: ramID, To: core.Pos{R: 3, C: 1}, TargetID: crabID})
	must(1, core.Action{Type: core.ActionEndTurn})
	if st.Outcome == core.Defeat {
		t.Fatalf("defeat after R1: %s", st.LossReason)
	}
	// R2: Skip steps onto the High perch; the pull clears the remaining boss HP.
	must(2, core.Action{Type: core.ActionMove, PieceID: skipID, To: core.Pos{R: 5, C: 3}})
	must(2, core.Action{Type: core.ActionEndTurn})
	if st.Outcome != core.Victory {
		t.Fatalf("Breaker Reef Horn script should win on R2, outcome=%v", st.Outcome)
	}
	res, err := r.FinishBattle(save)
	if err != nil || res.Outcome != core.Victory || res.NodeType != NodeBoss || r.Phase != PhaseReward {
		t.Fatalf("Vortex finish failed: res=%+v err=%v phase=%s", res, err, r.Phase)
	}
}

// TestVortexBossSolvableBalancedScript walks a concrete 3-round solution:
// Wave starts on the High at (5,3), direct-strikes the Vortex ghost across
// (4,3) each round, and is safely pulled onto (4,3) on round 2 while the pull,
// mines and vortex swallow clear every other enemy.
func TestVortexBossSolvableBalancedScript(t *testing.T) {
	save := DefaultSave()
	r, err := StartRun(save, FleetBalanced, 0, 777)
	if err != nil {
		t.Fatal(err)
	}
	r.Act = 2
	r.Map = NewActMap(r.Seed, 2, 0)
	bossID := r.Map.Layers[4][0]
	node, _ := r.Map.Node(bossID)
	bs, _, err := BuildEncounterBattle(r, node)
	if err != nil {
		t.Fatal(err)
	}
	r.Position = bossID
	r.Battle = bs
	r.Phase = PhaseBattle
	st := &r.Battle.State
	var waveID, vortexID int
	for _, p := range st.Pieces {
		if p.Kind == core.PieceWave {
			waveID = p.ID
		}
		if p.Kind == core.PieceVortex {
			vortexID = p.ID
		}
	}
	if waveID == 0 || vortexID == 0 {
		t.Fatalf("missing Wave or Vortex")
	}
	wave := st.PieceByID(waveID)
	if wave.Pos != (core.Pos{R: 5, C: 3}) {
		t.Fatalf("Wave should start on the High perch (5,3), got %v", wave.Pos)
	}
	if st.Board[4][3] != core.High || st.Board[5][3] != core.High {
		t.Fatalf("Vortex arena should have High tiles at (4,3) and (5,3)")
	}
	must := func(round int, a core.Action) {
		t.Helper()
		if err := applyAndCheck(r, a); err != nil {
			t.Fatalf("round %d action %s failed: %v", round, a.TypeLabel(), err)
		}
	}
	wantHP := []int{3, 2, 0}
	for round := 1; round <= 3; round++ {
		if st.Round != round {
			t.Fatalf("expected round %d at loop start, got %d", round, st.Round)
		}
		must(round, core.Action{Type: core.ActionWave, PieceID: waveID, TargetID: vortexID, WaveMode: core.WaveStrike})
		if st.PieceByID(vortexID).HP != wantHP[round-1] {
			t.Fatalf("round %d: Vortex HP = %d, want %d", round, st.PieceByID(vortexID).HP, wantHP[round-1])
		}
		if st.Outcome == core.Victory {
			if round != 3 {
				t.Fatalf("Vortex script won unexpectedly early on round %d", round)
			}
			break
		}
		must(round, core.Action{Type: core.ActionEndTurn})
		if st.Outcome == core.Defeat {
			t.Fatalf("unexpected defeat after round %d: %s", round, st.LossReason)
		}
	}
	if st.Outcome != core.Victory {
		t.Fatalf("Vortex script should win on round 3, outcome=%v hull=%d", st.Outcome, st.Hull)
	}
	w := st.PieceByID(waveID)
	if w == nil || !w.Alive || w.Pos != (core.Pos{R: 4, C: 3}) {
		t.Fatalf("Wave should survive on the pulled High at (4,3), got %+v", w)
	}
	if a := st.Anchor(); a == nil || !a.Alive {
		t.Fatal("Anchor should survive the Vortex pull")
	}
	res, err := r.FinishBattle(save)
	if err != nil || res.Outcome != core.Victory || r.Phase != PhaseReward || len(r.Rewards) != 3 {
		t.Fatalf("Vortex finish failed: res=%+v err=%v phase=%s rewards=%d", res, err, r.Phase, len(r.Rewards))
	}
}
