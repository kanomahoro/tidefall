package game

import (
	"fmt"
	"strings"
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

func TestTutorialDefsCoverFiveLevels(t *testing.T) {
	if len(tutorialDefs) != 5 {
		t.Fatalf("expected 5 tutorial levels, got %d", len(tutorialDefs))
	}
	for i, d := range tutorialDefs {
		if d.title == "" || d.hint == "" || d.build == nil {
			t.Fatalf("level %d is incomplete: %+v", i+1, d)
		}
		if strings.Contains(d.hint, "红框") {
			t.Fatalf("level %d still uses the old red-frame wording: %q", i+1, d.hint)
		}
	}
	s1, _, _ := buildTutorial1()
	s2, _, _ := buildTutorial2()
	s3, _, _ := buildTutorial3()
	s4, _, _ := buildTutorial4()
	s5, _, _ := buildTutorial5()
	if len(s1.Scrolls)+len(s2.Scrolls)+len(s3.Scrolls)+len(s4.Scrolls) != 0 {
		t.Fatal("only tutorial 5 should carry a scroll")
	}
	if len(s5.Scrolls) != 1 || s5.Scrolls[0] != core.ScrollRaise {
		t.Fatalf("tutorial 5 should carry the raise scroll, got %v", s5.Scrolls)
	}
}

func TestTutorialSceneEnablesScrollOnlyForLevel5(t *testing.T) {
	for level := 1; level <= len(tutorialDefs); level++ {
		sc := &tutorialScene{g: &Game{}, level: 1, hover: -1}
		sc.loadLevel(level)
		want := level == 5
		if got := sc.host.AllowScrolls(); got != want {
			t.Errorf("level %d AllowScrolls=%v, want %v", level, got, want)
		}
		if !strings.Contains(sc.host.Header(), fmt.Sprintf("第 %d/%d 关", level, len(tutorialDefs))) {
			t.Errorf("level %d header missing progress: %q", level, sc.host.Header())
		}
	}
	sc := &tutorialScene{g: &Game{}, level: 1, hover: -1}
	sc.loadLevel(99)
	if sc.level != len(tutorialDefs) {
		t.Fatalf("loadLevel should clamp to the last level, got %d", sc.level)
	}
}

func TestTutorialHeadersFitTopStrip(t *testing.T) {
	a, err := NewAssets()
	if err != nil {
		t.Fatal(err)
	}
	for i, d := range tutorialDefs {
		header := fmt.Sprintf("1 分钟上手 · 第 %d/%d 关 · %s\n%s", i+1, len(tutorialDefs), d.title, d.hint)
		lines := a.WrapText(header, 12, 372)
		if len(lines) > 3 {
			t.Errorf("level %d header wraps to %d lines (max 3): %q", i+1, len(lines), lines)
		}
		left := fmt.Sprintf("第 %d/%d 关\n%s", i+1, len(tutorialDefs), d.title)
		for _, ln := range a.WrapText(left, 12, 120) {
			if w := a.TextWidth(ln, 12); w > 120.01 {
				t.Errorf("level %d left header %q is %.1fpx wide", i+1, ln, w)
			}
		}
	}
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

func TestTutorialLevel2HighCollisionDrownsCannon(t *testing.T) {
	s, rules, target := buildTutorial2()
	ram := findPieceByKind(&s, core.PieceRam, core.TeamPlayer)
	if ram == nil {
		t.Fatal("missing Ram")
	}
	// Move to (2,0), then shove the Cannon at (2,1) toward the empty High at
	// (2,2). The rock face blocks the move and drops the Cannon's own tile.
	direct := core.Action{Type: core.ActionMove, PieceID: ram.ID, To: core.Pos{R: 2, C: 0}, TargetID: target}
	ns, evs, err := core.Apply(s, direct, rules)
	if err != nil {
		t.Fatalf("tutorial 2 push move should be legal: %v", err)
	}
	if ns.Outcome != core.Victory {
		t.Fatalf("colliding the Cannon into High should drown it and win, outcome=%v events=%+v", ns.Outcome, evs)
	}
	if ns.Board[2][1] != core.Water {
		t.Fatalf("Cannon's origin (2,1) should collapse to Water, got %v", ns.Board[2][1])
	}
	if ns.Board[2][2] != core.High {
		t.Fatalf("the empty High at (2,2) must stay intact, got %v", ns.Board[2][2])
	}
	if c := ns.PieceByID(target); c == nil || c.Alive {
		t.Fatalf("target Cannon should be removed, got %+v", c)
	}
}

func TestTutorialLevel3RaiseOrWaveDisarmsIntent(t *testing.T) {
	// Solution A: raise (1,1) so the cannon's leftward shove hits rock.
	s, rules, _ := buildTutorial3()
	if len(s.Intents) == 0 {
		t.Fatal("tutorial 3 should lock a cannon intent at battle start")
	}
	anchor := findPieceByKind(&s, core.PieceAnchor, core.TeamPlayer)
	if anchor == nil {
		t.Fatal("missing Anchor")
	}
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
		t.Fatal("Anchor must survive tutorial 3")
	}
	sawBump := false
	for _, ev := range evs {
		if ev.Type == core.EvtBumped {
			sawBump = true
		}
		if ev.Type == core.EvtMoved && ev.PieceID == anchor.ID {
			t.Fatalf("a blocked shove must not move the Anchor, events=%+v", evs)
		}
	}
	if !sawBump {
		t.Fatalf("expected the shove to visibly bump into High, events=%+v", evs)
	}

	// Solution B: pull the Cannon off its origin with Wave; its locked intent
	// becomes invalid and must not move the Anchor.
	sB, rulesB, _ := buildTutorial3()
	wave := findPieceByKind(&sB, core.PieceWave, core.TeamPlayer)
	cannon := findPieceByKind(&sB, core.PieceCannon, core.TeamEnemy)
	anchorB := findPieceByKind(&sB, core.PieceAnchor, core.TeamPlayer)
	if wave == nil || cannon == nil || anchorB == nil {
		t.Fatal("tutorial 3 missing Wave/Cannon/Anchor")
	}
	pull := core.Action{Type: core.ActionWave, PieceID: wave.ID, TargetID: cannon.ID, WaveMode: core.WavePull}
	if err := core.ValidateAction(&sB, pull, rulesB); err != nil {
		t.Fatalf("Wave pull should be legal: %v", err)
	}
	pulled, _, err := core.Apply(sB, pull, rulesB)
	if err != nil {
		t.Fatalf("Wave pull failed: %v", err)
	}
	if c := pulled.PieceByID(cannon.ID); c == nil || c.Pos != (core.Pos{R: 2, C: 4}) {
		t.Fatalf("Cannon should be pulled to (2,4), got %+v", c)
	}
	after, evsB, err := core.Apply(pulled, core.Action{Type: core.ActionEndTurn}, rulesB)
	if err != nil {
		t.Fatalf("EndTurn after pull failed: %v", err)
	}
	anchorAfter := after.PieceByID(anchorB.ID)
	if anchorAfter == nil || !anchorAfter.Alive || anchorAfter.Pos != anchorB.Pos {
		t.Fatalf("disarmed intent must not move Anchor, got %+v", anchorAfter)
	}
	for _, ev := range evsB {
		if ev.Type == core.EvtMoved && ev.PieceID == anchorB.ID {
			t.Fatalf("disarmed intent must not emit Anchor move: %+v", evsB)
		}
	}

	// Failure case: doing nothing lets the cannon shove the Anchor sideways.
	s3, rules3, _ := buildTutorial3()
	anchor3 := findPieceByKind(&s3, core.PieceAnchor, core.TeamPlayer)
	s3.ActionsUsed = 1
	noop, noopEvs, err := core.Apply(s3, core.Action{Type: core.ActionEndTurn}, rules3)
	if err != nil {
		t.Fatalf("EndTurn without setup failed: %v", err)
	}
	if noop.Outcome != core.Ongoing {
		t.Fatalf("uninterrupted tutorial intent should not end the battle, outcome=%v", noop.Outcome)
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

func TestTutorialLevel4LeapAndMineChain(t *testing.T) {
	s, rules, target := buildTutorial4()
	skip := findPieceByKind(&s, core.PieceSkip, core.TeamPlayer)
	wave := findPieceByKind(&s, core.PieceWave, core.TeamPlayer)
	mine := findPieceByKind(&s, core.PieceSeaMine, core.TeamNeutral)
	anchor := findPieceByKind(&s, core.PieceAnchor, core.TeamPlayer)
	if skip == nil || wave == nil || mine == nil || anchor == nil {
		t.Fatal("tutorial 4 is missing a required piece")
	}
	leap := core.Action{Type: core.ActionMove, PieceID: skip.ID, To: core.Pos{R: 1, C: 2}}
	if err := core.ValidateAction(&s, leap, rules); err != nil {
		t.Fatalf("straight leap across (1,1) Water should be legal: %v", err)
	}
	ns, _, err := core.Apply(s, leap, rules)
	if err != nil {
		t.Fatalf("leap failed: %v", err)
	}
	if sp := ns.PieceByID(skip.ID); sp == nil || !sp.Alive || sp.Pos != (core.Pos{R: 1, C: 2}) {
		t.Fatalf("Skip should land at (1,2), got %+v", sp)
	}
	if ns.Board[1][1] != core.Water {
		t.Fatalf("crossed Water at (1,1) must remain Water, got %v", ns.Board[1][1])
	}
	pull := core.Action{Type: core.ActionWave, PieceID: wave.ID, TargetID: mine.ID, WaveMode: core.WavePull}
	if err := core.ValidateAction(&ns, pull, rules); err != nil {
		t.Fatalf("Wave pull on mine should be legal: %v", err)
	}
	ns2, evs, err := core.Apply(ns, pull, rules)
	if err != nil {
		t.Fatalf("mine-chain pull failed: %v", err)
	}
	if ns2.Outcome != core.Victory {
		t.Fatalf("mine blast should drown the Cannon and win, outcome=%v events=%+v", ns2.Outcome, evs)
	}
	if p := ns2.PieceByID(target); p == nil || p.Alive {
		t.Fatalf("target Cannon should be drowned, got %+v", p)
	}
	if p := ns2.PieceByID(anchor.ID); p == nil || !p.Alive {
		t.Fatal("Anchor must survive tutorial 4")
	}
	if p := ns2.PieceByID(wave.ID); p == nil || !p.Alive || p.Pos != (core.Pos{R: 4, C: 4}) {
		t.Fatalf("Wave at (4,4) must survive the blast, got %+v", p)
	}
}

func TestTutorialLevel5TideScrollAndArmor(t *testing.T) {
	// Using the scroll does not consume an action; leaving the blue frame and
	// ending the turn drowns the Armor 1 Cannon while the Anchor survives.
	s, rules, _ := buildTutorial5()
	anchor := findPieceByKind(&s, core.PieceAnchor, core.TeamPlayer)
	cannon := findPieceByKind(&s, core.PieceCannon, core.TeamEnemy)
	if anchor == nil || cannon == nil {
		t.Fatal("tutorial 5 missing Anchor/Cannon")
	}
	if cannon.Armor != 1 {
		t.Fatalf("tutorial 5 Cannon must have Armor 1, got %d", cannon.Armor)
	}
	if len(core.WarningCells(&s)) == 0 {
		t.Fatal("tutorial 5 should start with an imminent outer-ring tide warning")
	}
	raise := core.Action{Type: core.ActionScrollRaise, To: core.Pos{R: 0, C: 0}}
	if err := core.ValidateAction(&s, raise, rules); err != nil {
		t.Fatalf("raise scroll should be legal: %v", err)
	}
	ns, _, err := core.Apply(s, raise, rules)
	if err != nil {
		t.Fatalf("raise scroll failed: %v", err)
	}
	if ns.ActionsUsed != 0 {
		t.Fatalf("scroll must not consume an action, got ActionsUsed=%d", ns.ActionsUsed)
	}
	if len(ns.Scrolls) != 0 {
		t.Fatalf("raise scroll should be consumed, got %v", ns.Scrolls)
	}
	if ns.Board[0][0] != core.Land {
		t.Fatalf("scroll should raise (0,0) to Land, got %v", ns.Board[0][0])
	}
	move := core.Action{Type: core.ActionMove, PieceID: anchor.ID, To: core.Pos{R: 1, C: 2}}
	ns2, _, err := core.Apply(ns, move, rules)
	if err != nil {
		t.Fatalf("Anchor move failed: %v", err)
	}
	ns3, _, err := core.Apply(ns2, core.Action{Type: core.ActionEndTurn}, rules)
	if err != nil {
		t.Fatalf("EndTurn failed: %v", err)
	}
	if ns3.Outcome != core.Victory {
		t.Fatalf("tide should drown the armored Cannon and win, outcome=%v reason=%s", ns3.Outcome, ns3.LossReason)
	}
	if a := ns3.PieceByID(anchor.ID); a == nil || !a.Alive {
		t.Fatal("Anchor that left the blue frame should survive")
	}
	if ns3.TideLevel < 1 || ns3.Round < 3 {
		t.Fatalf("tide should have advanced: level=%d round=%d", ns3.TideLevel, ns3.Round)
	}
	if ns3.Board[0][2] != core.Water || ns3.Board[0][3] != core.Water {
		t.Fatalf("outer ring should sink, got %v/%v", ns3.Board[0][2], ns3.Board[0][3])
	}

	// Staying in the blue frame (even after acting and with Armor) must drown
	// the Anchor and fail.
	s2, rules2, _ := buildTutorial5()
	anchor2 := findPieceByKind(&s2, core.PieceAnchor, core.TeamPlayer)
	stayRaise := core.Action{Type: core.ActionRaise, PieceID: anchor2.ID, To: core.Pos{R: 1, C: 2}}
	rs, _, err := core.Apply(s2, stayRaise, rules2)
	if err != nil {
		t.Fatalf("raise failed: %v", err)
	}
	dead, _, err := core.Apply(rs, core.Action{Type: core.ActionEndTurn}, rules2)
	if err != nil {
		t.Fatal(err)
	}
	if dead.Outcome != core.Defeat {
		t.Fatalf("staying in the blue frame must drown the Anchor, outcome=%v", dead.Outcome)
	}
	if p := dead.PieceByID(anchor2.ID); p == nil || p.Alive {
		t.Fatalf("Anchor should be removed by the tide, got %+v", p)
	}
}
