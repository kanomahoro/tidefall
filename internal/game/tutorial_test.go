package game

import (
	"testing"

	"tidefall/internal/core"
)

func findPieceByKind(s *core.BattleState, kind core.PieceKind, team core.Team) *core.Piece {
	for i := range s.Pieces {
		if s.Pieces[i].Alive && s.Pieces[i].Kind == kind && s.Pieces[i].Team == team {
			return &s.Pieces[i]
		}
	}
	return nil
}

func TestTutorialLevel1PushIntoWater(t *testing.T) {
	s, rules, target := buildTutorial1()
	if target == 0 {
		t.Fatal("tutorial 1 must mark its target enemy")
	}
	ram := findPieceByKind(&s, core.PieceRam, core.TeamPlayer)
	if ram == nil {
		t.Fatal("missing Ram")
	}
	a := core.Action{Type: core.ActionMove, PieceID: ram.ID, To: core.Pos{R: 1, C: 2}, TargetID: target}
	if err := core.ValidateAction(&s, a, rules); err != nil {
		t.Fatalf("tutorial 1 solution move should be legal: %v", err)
	}
	ns, _, err := core.Apply(s, a, rules)
	if err != nil {
		t.Fatal(err)
	}
	if ns.Outcome != core.Victory {
		t.Fatalf("pushing the target into water should win tutorial 1, outcome=%v", ns.Outcome)
	}
	if ns.Board[1][1] != core.Water {
		t.Fatalf("tutorial 1 should also demonstrate start-tile collapse at (1,1), got %v", ns.Board[1][1])
	}
}

func TestTutorialLevel2RaiseBlocksLockedIntent(t *testing.T) {
	s, rules, _ := buildTutorial2()
	if len(s.Intents) == 0 {
		t.Fatal("tutorial 2 should lock a cannon intent at battle start")
	}
	anchor := findPieceByKind(&s, core.PieceAnchor, core.TeamPlayer)
	if anchor == nil {
		t.Fatal("missing Anchor")
	}
	// Raise (1,1) to High so the cannon's leftward shove collides with the rock.
	raise := core.Action{Type: core.ActionRaise, PieceID: anchor.ID, To: core.Pos{R: 1, C: 1}}
	if err := core.ValidateAction(&s, raise, rules); err != nil {
		t.Fatalf("raise should be legal: %v", err)
	}
	ns, _, err := core.Apply(s, raise, rules)
	if err != nil {
		t.Fatal(err)
	}
	if ns.Board[1][1] != core.High {
		t.Fatalf("(1,1) should be raised to High, got %v", ns.Board[1][1])
	}
	ns2, evs, err := core.Apply(ns, core.Action{Type: core.ActionEndTurn}, rules)
	if err != nil {
		t.Fatalf("EndTurn failed: %v", err)
	}
	if ns2.Outcome != core.Ongoing {
		t.Fatalf("Anchor should survive the blocked shove, outcome=%v", ns2.Outcome)
	}
	if ns2.Round < 2 {
		t.Fatalf("round should advance after EndTurn, got %d", ns2.Round)
	}
	a2 := ns2.PieceByID(anchor.ID)
	if a2 == nil || !a2.Alive {
		t.Fatal("Anchor must survive tutorial 2")
	}
	sawBump := false
	for _, ev := range evs {
		if ev.Type == core.EvtBumped {
			sawBump = true
		}
	}
	if !sawBump {
		t.Fatalf("expected the shove to visibly bump into High, events=%+v", evs)
	}
	for _, ev := range evs {
		if ev.Type == core.EvtMoved && ev.PieceID == anchor.ID {
			t.Fatalf("a blocked shove must not move the Anchor, events=%+v", evs)
		}
	}

	// Doing nothing lets the cannon shove the Anchor sideways: events must show
	// that hit so the tutorial does not award a pass without blocking/dodging.
	s3, rules3, _ := buildTutorial2()
	anchor3 := findPieceByKind(&s3, core.PieceAnchor, core.TeamPlayer)
	if anchor3 == nil {
		t.Fatal("missing Anchor")
	}
	// Model a wasted action followed by EndTurn (EndTurn requires one action).
	s3.ActionsUsed = 1
	noop, noopEvs, err := core.Apply(s3, core.Action{Type: core.ActionEndTurn}, rules3)
	if err != nil {
		t.Fatalf("EndTurn without setup failed: %v", err)
	}
	if noop.Outcome != core.Ongoing {
		t.Fatalf("uninterrupted tutorial 2 push should not end the battle, outcome=%v", noop.Outcome)
	}
	moved := false
	for _, ev := range noopEvs {
		if ev.Type == core.EvtMoved && ev.PieceID == anchor3.ID {
			moved = true
		}
	}
	if !moved {
		t.Fatalf("unblocked cannon shove should move the Anchor (so the tutorial can reject it), events=%+v", noopEvs)
	}
}

func TestTutorialLevel3TideIgnoresArmor(t *testing.T) {
	// Leaving the outer ring before ending the turn succeeds.
	s, rules, _ := buildTutorial3()
	if len(core.WarningCells(&s)) == 0 {
		t.Fatal("tutorial 3 should start with an imminent outer-ring tide warning")
	}
	anchor := findPieceByKind(&s, core.PieceAnchor, core.TeamPlayer)
	move := core.Action{Type: core.ActionMove, PieceID: anchor.ID, To: core.Pos{R: 1, C: 2}}
	ns, _, err := core.Apply(s, move, rules)
	if err != nil {
		t.Fatalf("move failed: %v", err)
	}
	ns2, _, err := core.Apply(ns, core.Action{Type: core.ActionEndTurn}, rules)
	if err != nil {
		t.Fatal(err)
	}
	if ns2.Outcome != core.Ongoing {
		t.Fatalf("Anchor that left the warning ring should survive, outcome=%v reason=%s", ns2.Outcome, ns2.LossReason)
	}
	if ns2.TideLevel < 1 || ns2.Round < 4 {
		t.Fatalf("tide should have advanced: level=%d round=%d", ns2.TideLevel, ns2.Round)
	}
	if ns2.Board[0][2] != core.Water {
		t.Fatalf("outer ring cell (0,2) should sink, got %v", ns2.Board[0][2])
	}

	// Staying in the red ring (even after raising and with Armor 1) must drown.
	s2, rules2, _ := buildTutorial3()
	anchor2 := findPieceByKind(&s2, core.PieceAnchor, core.TeamPlayer)
	raise := core.Action{Type: core.ActionRaise, PieceID: anchor2.ID, To: core.Pos{R: 1, C: 2}}
	rs, _, err := core.Apply(s2, raise, rules2)
	if err != nil {
		t.Fatalf("raise failed: %v", err)
	}
	dead, _, err := core.Apply(rs, core.Action{Type: core.ActionEndTurn}, rules2)
	if err != nil {
		t.Fatal(err)
	}
	if dead.Outcome != core.Defeat {
		t.Fatalf("tide must drown the Anchor regardless of Armor, outcome=%v", dead.Outcome)
	}
}
