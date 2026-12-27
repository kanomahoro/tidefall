package core_test

import (
	"testing"

	"tidefall/internal/core"
	"tidefall/internal/relic"
)

func TestBloodchargeResetsRamAndGrantsExtraAction(t *testing.T) {
	board := island()
	board[1][4] = core.Water
	s := newState(board)
	s.Relics = []core.RelicID{core.RelicBloodcharge}
	ram := addPlayer(&s, core.PieceRam, core.Pos{R: 1, C: 1}, 0)
	target := addEnemy(&s, core.PieceCannon, core.Pos{R: 1, C: 3}, 0)
	addSafeAnchor(&s)
	addEnemy(&s, core.PieceCannon, core.Pos{R: 4, C: 4}, 0) // keeps the battle alive
	r := core.Rules{}
	relic.Install(&r, &s)
	ns, evs := act(t, s, r, core.Action{Type: core.ActionMove, PieceID: ram, To: core.Pos{R: 1, C: 2}, TargetID: target})
	if ns.PieceByID(target).Alive {
		t.Fatal("target should drown in the water cell")
	}
	if ns.ActionsUsed != 1 || ns.ActionsLimit != 3 {
		t.Fatalf("Bloodcharge should add one action to the limit: used=%d limit=%d", ns.ActionsUsed, ns.ActionsLimit)
	}
	if got := ns.PieceByID(ram).Acted; got != 0 {
		t.Fatalf("Ram's action state should reset, got Acted=%d", got)
	}
	if !hasEventCause(evs, core.EvtExtraAction, core.CauseRam) {
		t.Fatalf("expected extra action event, got %+v", evs)
	}
	// Ram can act again and another piece still has budget afterwards.
	ns2, _ := act(t, ns, r, core.Action{Type: core.ActionMove, PieceID: ram, To: core.Pos{R: 2, C: 2}})
	if ns2.ActionsUsed != 2 || ns2.PieceByID(ram).Acted != 1 {
		t.Fatalf("Ram should be able to use the extra action: used=%d acted=%d", ns2.ActionsUsed, ns2.PieceByID(ram).Acted)
	}
}

func TestBloodchargeExtraActionOncePerTurn(t *testing.T) {
	board := island()
	board[1][4] = core.Water
	board[4][5] = core.Water
	s := newState(board)
	s.Relics = []core.RelicID{core.RelicBloodcharge}
	ram1 := addPlayer(&s, core.PieceRam, core.Pos{R: 1, C: 1}, 0)
	ram2 := addPlayer(&s, core.PieceRam, core.Pos{R: 4, C: 2}, 0)
	e1 := addEnemy(&s, core.PieceCannon, core.Pos{R: 1, C: 3}, 0)
	e2 := addEnemy(&s, core.PieceCannon, core.Pos{R: 4, C: 4}, 0)
	addEnemy(&s, core.PieceCannon, core.Pos{R: 0, C: 1}, 0) // keeps battle alive
	addSafeAnchor(&s)
	r := core.Rules{}
	relic.Install(&r, &s)
	ns, _ := act(t, s, r, core.Action{Type: core.ActionMove, PieceID: ram1, To: core.Pos{R: 1, C: 2}, TargetID: e1})
	if ns.ActionsLimit != 3 || ns.ActionsUsed != 1 {
		t.Fatalf("first Bloodcharge trigger should raise limit to 3: used=%d limit=%d", ns.ActionsUsed, ns.ActionsLimit)
	}
	ns2, evs2 := act(t, ns, r, core.Action{Type: core.ActionMove, PieceID: ram2, To: core.Pos{R: 4, C: 3}, TargetID: e2})
	if ns2.ActionsLimit != 3 || ns2.ActionsUsed != 2 {
		t.Fatalf("second Bloodcharge kill in the same turn must not add another action: used=%d limit=%d", ns2.ActionsUsed, ns2.ActionsLimit)
	}
	for _, ev := range evs2 {
		if ev.Type == core.EvtExtraAction && ev.TileID == string(core.RelicBloodcharge) {
			t.Fatalf("second Bloodcharge trigger should be capped once per turn, events=%+v", evs2)
		}
	}
}

func TestWreckEmberGrantsActionAndResetToken(t *testing.T) {
	board := island()
	board[0][0] = core.Land
	board[0][3] = core.Water
	s := newState(board)
	s.Relics = []core.RelicID{core.RelicWreckEmber}
	wave := addPlayer(&s, core.PieceWave, core.Pos{R: 0, C: 0}, 0)
	skip := addPlayer(&s, core.PieceSkip, core.Pos{R: 0, C: 2}, 0)
	anchor := addPlayer(&s, core.PieceAnchor, core.Pos{R: 2, C: 2}, 1)
	addEnemy(&s, core.PieceCannon, core.Pos{R: 4, C: 4}, 0)
	s.Round = 1
	s.ActionsUsed = 1
	s.ActionsLimit = 2
	s.Pieces[1].Acted = 0
	s.Pieces[2].Acted = 0
	s.Pieces[0].Acted = 1 // Wave already acted? we will let Wave act through reset? Set Anchor acted instead.
	s.Pieces[0].Acted = 0
	s.Pieces[2].Acted = 1 // Anchor already acted; Wave is about to act.
	r := core.Rules{}
	relic.Install(&r, &s)
	ns, evs := act(t, s, r, core.Action{Type: core.ActionWave, PieceID: wave, TargetID: skip, WaveMode: core.WavePush})
	if ns.PieceByID(skip).Alive {
		t.Fatal("allied Skip pushed into deep water should drown")
	}
	if ns.Hull != 4 {
		t.Fatalf("non-anchor death should cost 1 Hull, got %d", ns.Hull)
	}
	if ns.ActionsLimit != 3 || ns.ResetTokens != 1 {
		t.Fatalf("Wreck Ember should add an action and a reset token (all living had acted): limit=%d reset=%d", ns.ActionsLimit, ns.ResetTokens)
	}
	if ns.ActionsUsed != 2 {
		t.Fatalf("Wave action should remain consumed, used=%d", ns.ActionsUsed)
	}
	if ns.PieceByID(anchor).Acted != 1 {
		t.Fatalf("Anchor should still be marked as acted before using the reset token")
	}
	if !hasEventCause(evs, core.EvtExtraAction, core.CauseTide) {
		t.Fatalf("expected Wreck Ember extra action events, got %+v", evs)
	}
	// With the reset token, an already-acted piece can act once more.
	acts := core.LegalActions(&ns, r)
	found := false
	for _, a := range acts {
		if a.Type == core.ActionRaise && a.PieceID == anchor {
			found = true
			ns2, _ := act(t, ns, r, a)
			if ns2.ResetTokens != 0 || ns2.ActionsUsed != 3 {
				t.Fatalf("reset token should be consumed: reset=%d used=%d", ns2.ResetTokens, ns2.ActionsUsed)
			}
			break
		}
	}
	if !found {
		t.Fatal("expected Anchor to be able to use the reset token for a raise")
	}
	_ = wave
}

func TestScrollsRaiseSwapAndQuake(t *testing.T) {
	board := island()
	board[1][4] = core.Land
	s := newState(board)
	anchor := addPlayer(&s, core.PieceAnchor, core.Pos{R: 1, C: 1}, 1)
	addPlayer(&s, core.PieceRam, core.Pos{R: 4, C: 1}, 0)
	enemy1 := addEnemy(&s, core.PieceCannon, core.Pos{R: 1, C: 2}, 0)
	enemy2 := addEnemy(&s, core.PieceStrider, core.Pos{R: 1, C: 4}, 0)
	addEnemy(&s, core.PieceCannon, core.Pos{R: 4, C: 4}, 0)
	mine := addMine(&s, core.Pos{R: 3, C: 4})
	s.Scrolls = []core.ScrollID{core.ScrollRaise, core.ScrollSwap, core.ScrollQuake}
	// Quake row 1 pushing right: Anchor is excluded, enemies move right, no collision.
	ns, _ := act(t, s, core.Rules{}, core.Action{Type: core.ActionScrollQuake, LineAxis: 0, LineIndex: 1, Dir: core.DirRight})
	if ns.PieceByID(anchor).Pos != (core.Pos{R: 1, C: 1}) {
		t.Fatalf("Anchor must not be pushed by Quake, got %v", ns.PieceByID(anchor).Pos)
	}
	if ns.PieceByID(enemy1).Pos != (core.Pos{R: 1, C: 3}) {
		t.Fatalf("Cannon should move from (1,2) to (1,3), got %v", ns.PieceByID(enemy1).Pos)
	}
	if ns.PieceByID(enemy2).Pos != (core.Pos{R: 1, C: 5}) {
		t.Fatalf("Strider at (1,4) should move to (1,5), got %v", ns.PieceByID(enemy2).Pos)
	}
	if len(ns.Scrolls) != 2 {
		t.Fatalf("Quake scroll should be consumed, left=%d", len(ns.Scrolls))
	}
	// Swap scroll: swapping a mine does not detonate it.
	ns2, _ := act(t, ns, core.Rules{}, core.Action{Type: core.ActionScrollSwap, PieceID: anchor, TargetID: mine})
	if !ns2.PieceByID(mine).Alive || ns2.PieceByID(mine).Pos != (core.Pos{R: 1, C: 1}) || ns2.PieceByID(anchor).Pos != (core.Pos{R: 3, C: 4}) {
		t.Fatalf("Swap should exchange positions and not trigger mines: mine=%+v anchor=%+v", ns2.PieceByID(mine), ns2.PieceByID(anchor))
	}
	// Raise scroll: fill a water corner with Land.
	ns3, _ := act(t, ns2, core.Rules{}, core.Action{Type: core.ActionScrollRaise, To: core.Pos{R: 0, C: 0}})
	if ns3.Board[0][0] != core.Land {
		t.Fatalf("Raise scroll should turn empty Water into Land, got %v", ns3.Board[0][0])
	}
	if len(ns3.Scrolls) != 0 {
		t.Fatalf("all three scrolls should now be consumed, left=%d", len(ns3.Scrolls))
	}
}

func TestScrollEbbDelaysTwoTides(t *testing.T) {
	board := island()
	board[0][1] = core.Land
	s := newState(board)
	addPlayer(&s, core.PieceAnchor, core.Pos{R: 2, C: 3}, 1) // center High survives all three tides
	addEnemy(&s, core.PieceStrider, core.Pos{R: 2, C: 2}, 0) // center enemy keeps the battle alive
	s.Round = 3
	s.NextTideRound = 3
	s.ActionsLimit = 2
	s.Scrolls = []core.ScrollID{core.ScrollEbb}
	ns, _ := act(t, s, core.Rules{}, core.Action{Type: core.ActionScrollEbb})
	if ns.TideDelay[0][1] != 2 {
		t.Fatalf("Ebb should add 2 tide-delay pulses to warning cells, got %d", ns.TideDelay[0][1])
	}
	for _, p := range core.WarningCells(&ns) {
		if p == (core.Pos{R: 0, C: 1}) {
			t.Fatal("delayed cell (0,1) must not be shown as an imminent tide warning")
		}
	}
	// Ebb delays every cell of the upcoming tide, so no imminent warnings remain
	// for that tide pass.
	if len(core.WarningCells(&ns)) != 0 {
		t.Fatalf("all delayed cells should suppress this tide's warnings, got %+v", core.WarningCells(&ns))
	}
	// First tide pulse skips delayed cells.
	ns.ActionsUsed = 1
	ns, _ = act(t, ns, core.Rules{}, core.Action{Type: core.ActionEndTurn})
	if ns.Board[0][1] != core.Land || ns.TideLevel != 1 {
		t.Fatalf("first tide should skip delayed cell (0,1) and raise level: terrain=%v level=%d", ns.Board[0][1], ns.TideLevel)
	}
	// Second tide pulse skips again.
	ns.Round = 6
	ns.NextTideRound = 6
	ns.ActionsUsed = 1
	ns, _ = act(t, ns, core.Rules{}, core.Action{Type: core.ActionEndTurn})
	if ns.Board[0][1] != core.Land || ns.TideLevel != 2 || ns.TideDelay[0][1] != 0 {
		t.Fatalf("second tide should still skip (0,1) and consume last delay: terrain=%v level=%d delay=%d", ns.Board[0][1], ns.TideLevel, ns.TideDelay[0][1])
	}
	// Third tide drops it.
	ns.Round = 9
	ns.NextTideRound = 9
	ns.ActionsUsed = 1
	ns, _ = act(t, ns, core.Rules{}, core.Action{Type: core.ActionEndTurn})
	if ns.Board[0][1] != core.Water {
		t.Fatalf("third tide should finally sink (0,1), got %v", ns.Board[0][1])
	}
	if ns.Outcome != core.Ongoing {
		t.Fatalf("center pieces should keep battle ongoing, outcome=%v", ns.Outcome)
	}
}

func TestNowhereToActAutoSkipEndsRound(t *testing.T) {
	// Reuses an immobile Anchor surrounded by mines: PrepareBattle must auto-skip
	// without allowing manual EndTurn before an action.
	s := newState(island())
	addPlayer(&s, core.PieceAnchor, core.Pos{R: 2, C: 2}, 0)
	for _, d := range core.Dir4 {
		addMine(&s, core.Pos{R: 2 + d.R, C: 2 + d.C})
	}
	addEnemy(&s, core.PieceCannon, core.Pos{R: 4, C: 4}, 0)
	r := core.Rules{PlanIntents: func(*core.BattleState) []core.Intent { return nil }}
	if err := core.ValidateAction(&s, core.Action{Type: core.ActionEndTurn}, r); err == nil {
		t.Fatal("manual EndTurn must be illegal when there are no actions and no scrolls")
	}
	ns, evs := core.PrepareBattle(s, r)
	if ns.ActionsUsed != 0 {
		t.Fatalf("auto-skipped rounds must start with 0 actions used, got %d", ns.ActionsUsed)
	}
	found := false
	for _, ev := range evs {
		if ev.Type == core.EvtTurnEnded && ev.Text != "" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected auto-skip marker event, got %+v", evs)
	}
	if len(core.LegalActions(&ns, r)) != 0 {
		t.Fatalf("still no current-round actions expected after reset? legal=%+v", core.LegalActions(&ns, r))
	}
}
