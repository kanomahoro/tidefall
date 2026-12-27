package core_test

import (
	"testing"

	"tidefall/internal/core"
	"tidefall/internal/enemy"
	"tidefall/internal/relic"
)

func TestReefHornShattersHighIntoWater(t *testing.T) {
	board := island()
	board[0][0] = core.Land
	board[0][3] = core.High
	s := newState(board)
	wave := addPlayer(&s, core.PieceWave, core.Pos{R: 0, C: 0}, 0)
	addEnemy(&s, core.PieceCannon, core.Pos{R: 0, C: 2}, 0)
	addSafeAnchor(&s)
	s.Relics = []core.RelicID{core.RelicReefHorn}
	r := core.Rules{}
	relic.Install(&r, &s)
	ns, evs := act(t, s, r, core.Action{Type: core.ActionWave, PieceID: wave, TargetID: 2, WaveMode: core.WavePush})
	if ns.Board[0][3] != core.Water {
		t.Fatalf("Reef Horn must shatter the High tile to Water, got %v (events=%+v)", ns.Board[0][3], evs)
	}
	if !hasEventCause(evs, core.EvtReefHorn, core.CauseReefHorn) {
		t.Fatalf("missing EvtReefHorn, events=%+v", evs)
	}
}

func TestWaveEchoMovesUnitBehindTarget(t *testing.T) {
	board := island()
	for _, c := range []int{0, 1, 2, 3, 4} {
		board[0][c] = core.Land
	}
	s := newState(board)
	wave := addPlayer(&s, core.PieceWave, core.Pos{R: 0, C: 0}, 0)
	addEnemy(&s, core.PieceCannon, core.Pos{R: 0, C: 2}, 0)
	behind := addEnemy(&s, core.PieceStrider, core.Pos{R: 0, C: 3}, 0)
	addSafeAnchor(&s)
	s.Relics = []core.RelicID{core.RelicWaveEcho}
	r := core.Rules{}
	relic.Install(&r, &s)
	ns, evs := act(t, s, r, core.Action{Type: core.ActionWave, PieceID: wave, TargetID: 2, WaveMode: core.WavePush})
	if p := ns.PieceByID(behind); p == nil || !p.Alive || p.Pos != (core.Pos{R: 0, C: 4}) {
		t.Fatalf("unit behind target should be echoed to (0,4), got %+v events=%+v", p, evs)
	}
	if !hasEventCause(evs, core.EvtWaveEcho, core.CauseWaveEcho) {
		t.Fatalf("missing Wave Echo event, events=%+v", evs)
	}
}

func TestRecoilBootsRetreatsOnlyToSafeCell(t *testing.T) {
	s := newState(island())
	ram := addPlayer(&s, core.PieceRam, core.Pos{R: 1, C: 1}, 0)
	target := addEnemy(&s, core.PieceCannon, core.Pos{R: 1, C: 4}, 0)
	addSafeAnchor(&s)
	s.Relics = []core.RelicID{core.RelicRecoilBoots}
	r := core.Rules{}
	relic.Install(&r, &s)
	// Two-step charge; the cell behind Ram is the intermediate (1,2), not the collapsing start.
	ns, _ := act(t, s, r, core.Action{Type: core.ActionMove, PieceID: ram, To: core.Pos{R: 1, C: 3}, TargetID: target})
	ramP := ns.PieceByID(ram)
	if ramP == nil || !ramP.Alive || ramP.Pos != (core.Pos{R: 1, C: 2}) {
		t.Fatalf("Ram should recoil to safe intermediate cell (1,2), got %+v", ramP)
	}
	if ns.Board[1][1] != core.Water {
		t.Fatalf("start tile (1,1) should still collapse, got %v", ns.Board[1][1])
	}
	if ns.Board[1][2] != core.Land {
		t.Fatalf("recoil must not collapse destination (1,2), got %v", ns.Board[1][2])
	}

	// One-step charge on Land: the cell behind is already doomed, so no recoil should happen.
	s2 := newState(island())
	ram2 := addPlayer(&s2, core.PieceRam, core.Pos{R: 2, C: 1}, 0)
	t2 := addEnemy(&s2, core.PieceCannon, core.Pos{R: 2, C: 3}, 0)
	addPlayer(&s2, core.PieceAnchor, core.Pos{R: 4, C: 5}, 1)
	s2.Relics = []core.RelicID{core.RelicRecoilBoots}
	r2 := core.Rules{}
	relic.Install(&r2, &s2)
	ns2, _ := act(t, s2, r2, core.Action{Type: core.ActionMove, PieceID: ram2, To: core.Pos{R: 2, C: 2}, TargetID: t2})
	ramP2 := ns2.PieceByID(ram2)
	if ramP2 == nil || !ramP2.Alive || ramP2.Pos != (core.Pos{R: 2, C: 2}) {
		t.Fatalf("one-step Land charge must not recoil onto its collapsing start tile, got %+v", ramP2)
	}
}

func TestLeapStrikeCracksCrossedEnemyTile(t *testing.T) {
	board := island()
	s := newState(board)
	skip := addPlayer(&s, core.PieceSkip, core.Pos{R: 1, C: 1}, 0)
	crossed := addEnemy(&s, core.PieceCannon, core.Pos{R: 1, C: 2}, 0)
	addEnemy(&s, core.PieceCannon, core.Pos{R: 4, C: 4}, 0)
	addSafeAnchor(&s)
	s.Relics = []core.RelicID{core.RelicLeapStrike}
	r := core.Rules{}
	relic.Install(&r, &s)
	ns, evs := act(t, s, r, core.Action{Type: core.ActionMove, PieceID: skip, To: core.Pos{R: 1, C: 3}})
	if ns.PieceByID(crossed).Alive {
		t.Fatal("crossed enemy standing on Land should drown when its tile drops")
	}
	if ns.Board[1][2] != core.Water {
		t.Fatalf("crossed enemy tile should drop to Water, got %v", ns.Board[1][2])
	}
	if !hasEventCause(evs, core.EvtLeapStrike, core.CauseLeapStrike) {
		t.Fatalf("missing leap strike event, events=%+v", evs)
	}
}

func TestDoomChainAllowsDiagonalRaiseAndSecondAnchorAction(t *testing.T) {
	board := island()
	board[0][0] = core.Water
	board[0][1] = core.Water
	s := newState(board)
	anchor := addPlayer(&s, core.PieceAnchor, core.Pos{R: 1, C: 1}, 0)
	addEnemy(&s, core.PieceCannon, core.Pos{R: 4, C: 4}, 0)
	s.Relics = []core.RelicID{core.RelicDoomChain}
	r := core.Rules{}
	ns, _ := act(t, s, r, core.Action{Type: core.ActionRaise, PieceID: anchor, To: core.Pos{R: 0, C: 0}})
	if ns.Board[0][0] != core.Land {
		t.Fatalf("diagonal Water should be raisable with Doom Chain, got %v", ns.Board[0][0])
	}
	// Same Anchor may act a second time this turn.
	ns2, _ := act(t, ns, r, core.Action{Type: core.ActionRaise, PieceID: anchor, To: core.Pos{R: 0, C: 2}})
	if ns2.Board[0][2] != core.High {
		t.Fatalf("second diagonal raise should be allowed (Land->High), got %v", ns2.Board[0][2])
	}
	if ns2.ActionsUsed != 2 {
		t.Fatalf("expected 2 actions used, got %d", ns2.ActionsUsed)
	}
	// A third action must fail.
	if _, _, err := core.Apply(ns2, core.Action{Type: core.ActionRaise, PieceID: anchor, To: core.Pos{R: 1, C: 0}}, r); err == nil {
		t.Fatal("third Anchor action should be rejected")
	}
}

func TestChainInertiaPassesShove(t *testing.T) {
	s := newState(island())
	ram := addPlayer(&s, core.PieceRam, core.Pos{R: 1, C: 1}, 0)
	a := addEnemy(&s, core.PieceCannon, core.Pos{R: 1, C: 3}, 0)
	b := addEnemy(&s, core.PieceCannon, core.Pos{R: 1, C: 4}, 0)
	c := addEnemy(&s, core.PieceCannon, core.Pos{R: 1, C: 5}, 0)
	addSafeAnchor(&s)
	s.Relics = []core.RelicID{core.RelicChainInertia}
	r := core.Rules{}
	relic.Install(&r, &s)
	ns, evs := act(t, s, r, core.Action{Type: core.ActionMove, PieceID: ram, To: core.Pos{R: 1, C: 2}, TargetID: a})
	if ns.PieceByID(a).Alive || ns.PieceByID(b).Alive {
		t.Fatal("the first two collided enemies should drown in the collapse")
	}
	if ns.PieceByID(c).Alive {
		t.Fatalf("the third enemy should be chain-shoved out of bounds and drown; events=%+v", evs)
	}
	if !hasEventCause(evs, core.EvtBumped, core.CauseChain) {
		t.Fatalf("expected a chain bump event, events=%+v", evs)
	}
}

func TestTideMirrorFreezesFirstTideOnce(t *testing.T) {
	s := newState(island())
	addSafeAnchor(&s) // center High, survives first tide
	addEnemy(&s, core.PieceCannon, core.Pos{R: 4, C: 4}, 0)
	s.Relics = []core.RelicID{core.RelicTideMirror}
	s.Round = 3
	s.NextTideRound = 3
	s.ActionsUsed = 1
	s.ActionsLimit = 2
	r := core.Rules{}
	relic.Install(&r, &s)
	ns, evs, err := core.Apply(s, core.Action{Type: core.ActionEndTurn}, r)
	if err != nil {
		t.Fatal(err)
	}
	if countEvents(evs, core.EvtTideFrozen) != 1 || countEvents(evs, core.EvtTideRising) != 0 {
		t.Fatalf("first tide should freeze, events=%+v", evs)
	}
	if ns.Round != 4 || ns.NextTideRound != 4 || ns.TideLevel != 0 {
		t.Fatalf("frozen tide should move to round 4 without raising tide level: round=%d next=%d level=%d", ns.Round, ns.NextTideRound, ns.TideLevel)
	}
	ns.ActionsUsed = 1
	ns2, evs2, err := core.Apply(ns, core.Action{Type: core.ActionEndTurn}, r)
	if err != nil {
		t.Fatal(err)
	}
	if countEvents(evs2, core.EvtTideRising) != 1 {
		t.Fatalf("deferred tide should trigger on round 4, events=%+v", evs2)
	}
	if ns2.TideLevel != 1 || ns2.NextTideRound != 7 {
		t.Fatalf("tide should advance once and reschedule to 7: level=%d next=%d", ns2.TideLevel, ns2.NextTideRound)
	}
}

func TestPincerArmorThenWaterImpactAndShock(t *testing.T) {
	board := island()
	board[2][0] = core.Water
	s := newState(board)
	wave := addPlayer(&s, core.PieceWave, core.Pos{R: 2, C: 4}, 0)
	// Ram needs to move to (2,2) below; keep (1,2) empty by placing it at (1,2).
	ram := addPlayer(&s, core.PieceRam, core.Pos{R: 1, C: 2}, 0)
	addPlayer(&s, core.PieceAnchor, core.Pos{R: 4, C: 5}, 1)
	mine := addMine(&s, core.Pos{R: 3, C: 1})
	pincer := s.AddPiece(core.Piece{Kind: core.PiecePincer, Team: core.TeamEnemy, Pos: core.Pos{R: 2, C: 1}, Armor: 1, MaxArmor: 1, HP: 3, MaxHP: 3})
	r := core.Rules{}
	enemy.Install(&r, enemy.Config{Encounter: "pincer-test"})
	// First shove spends Pincer's armor, no HP loss.
	ns, evs := act(t, s, r, core.Action{Type: core.ActionWave, PieceID: wave, TargetID: pincer, WaveMode: core.WavePush})
	p := ns.PieceByID(pincer)
	if p.Armor != 0 || p.HP != 3 || p.Pos != (core.Pos{R: 2, C: 1}) {
		t.Fatalf("first water shove should only break Pincer armor: %+v events=%+v", p, evs)
	}
	// Second shove (Ram moves down then pushes left): loses 1 HP, stays, and shocks neighbors.
	ns2, evs2 := act(t, ns, r, core.Action{Type: core.ActionMove, PieceID: ram, To: core.Pos{R: 2, C: 2}, TargetID: pincer})
	p2 := ns2.PieceByID(pincer)
	if p2.HP != 2 || !p2.Alive || p2.Pos != (core.Pos{R: 2, C: 1}) {
		t.Fatalf("second water shove should cost 1 HP and leave Pincer in place: %+v events=%+v", p2, evs2)
	}
	if ns2.Board[2][1] != core.Land {
		t.Fatalf("Pincer's tile should be preserved by the shoreline swallow, got %v", ns2.Board[2][1])
	}
	if !hasEventCause(evs2, core.EvtBossShock, core.CauseBossShock) {
		t.Fatalf("expected death shockwave event, events=%+v", evs2)
	}
	if m := ns2.PieceByID(mine); m == nil || !m.Alive {
		// The mine at (3,1) is adjacent and gets shoved away then explodes; it should be gone.
	} else if m.Pos == (core.Pos{R: 3, C: 1}) {
		t.Fatalf("adjacent mine should have been shocked away from (3,1), got %+v", m)
	}
}

func TestAnchorCannotRaiseVortexCenter(t *testing.T) {
	board := island()
	for r := 2; r <= 3; r++ {
		for c := 2; c <= 3; c++ {
			board[r][c] = core.Water
		}
	}
	s := newState(board)
	anchor := addPlayer(&s, core.PieceAnchor, core.Pos{R: 2, C: 1}, 1)
	s.AddPiece(core.Piece{Kind: core.PieceVortex, Team: core.TeamEnemy, Pos: core.Pos{R: 2, C: 3}, HP: 4, MaxHP: 4, Fixed: true})
	for _, pos := range core.RaiseTargets(&s, *s.PieceByID(anchor)) {
		if pos.IsCenter() {
			t.Fatalf("Anchor raise must not target the Vortex's fixed center cell %v", pos)
		}
	}
	if err := core.ValidateAction(&s, core.Action{Type: core.ActionRaise, PieceID: anchor, To: core.Pos{R: 2, C: 2}}, core.Rules{}); err == nil {
		t.Fatal("raising a center Vortex cell should be illegal")
	}
	if err := core.ValidateAction(&s, core.Action{Type: core.ActionRaise, PieceID: anchor, To: core.Pos{R: 1, C: 1}}, core.Rules{}); err != nil {
		t.Fatalf("raising an ordinary adjacent Land cell should stay legal: %v", err)
	}
}

func TestSingleSettlementDropsTileOnceAcrossExplosionWaves(t *testing.T) {
	board := island() // center 2x2 (rows/cols 2..3) are High
	s := newState(board)
	wave := addPlayer(&s, core.PieceWave, core.Pos{R: 2, C: 0}, 0)
	addPlayer(&s, core.PieceAnchor, core.Pos{R: 4, C: 5}, 1)
	addEnemy(&s, core.PieceCannon, core.Pos{R: 0, C: 1}, 0)
	mine := addMine(&s, core.Pos{R: 2, C: 2}) // High tile
	ns, evs := act(t, s, core.Rules{}, core.Action{Type: core.ActionWave, PieceID: wave, TargetID: mine, WaveMode: core.WavePush})
	if ns.Board[2][2] != core.Land {
		t.Fatalf("High tile (2,2) should drop exactly one level to Land in this settlement, got %v events=%+v", ns.Board[2][2], evs)
	}
	drops := 0
	for _, ev := range evs {
		if ev.Type == core.EvtTerrainDrop && ev.Pos == (core.Pos{R: 2, C: 2}) {
			drops++
		}
	}
	if drops != 1 {
		t.Fatalf("tile (2,2) should emit exactly one terrain drop, got %d events=%+v", drops, evs)
	}
}

func TestMovePushMultiStepPathRollsBackWhenBlocked(t *testing.T) {
	s := newState(island())
	addSafeAnchor(&s)
	addPlayer(&s, core.PieceSkip, core.Pos{R: 1, C: 3}, 0) // blocks second path step
	actor := s.AddPiece(core.Piece{Kind: core.PieceCannon, Team: core.TeamEnemy, Pos: core.Pos{R: 1, C: 1}, HP: 1, MaxHP: 1})
	s.ActionsUsed = 1
	s.Intents = []core.Intent{{
		Seq: 1, ActorID: actor, Kind: core.IntentMovePush, Origin: core.Pos{R: 1, C: 1},
		Path: []core.Pos{{R: 1, C: 2}, {R: 1, C: 3}}, Target: core.Pos{R: 4, C: 4}, Dir: core.DirRight, Amount: 1,
	}}
	ns, evs := act(t, s, core.Rules{}, core.Action{Type: core.ActionEndTurn})
	p := ns.PieceByID(actor)
	if p == nil || !p.Alive || p.Pos != (core.Pos{R: 1, C: 1}) {
		t.Fatalf("blocked multi-step intent must roll back completely, got %+v events=%+v", p, evs)
	}
	if ns.Board[1][1] != core.Land {
		t.Fatalf("rolled-back path must not drop its origin tile, got %v", ns.Board[1][1])
	}
	for _, ev := range evs {
		if ev.Type == core.EvtMoved && ev.PieceID == actor {
			t.Fatalf("blocked intent must not emit partial moves, events=%+v", evs)
		}
	}
	if countEvents(evs, core.EvtIntentSkipped) == 0 {
		t.Fatalf("expected intent-skipped event, events=%+v", evs)
	}
}

func TestLeapIntentUsesFirstPathCell(t *testing.T) {
	s := newState(island())
	addSafeAnchor(&s)
	target := addPlayer(&s, core.PieceSkip, core.Pos{R: 1, C: 4}, 0)
	actor := s.AddPiece(core.Piece{Kind: core.PieceCannon, Team: core.TeamEnemy, Pos: core.Pos{R: 1, C: 1}, HP: 1, MaxHP: 1})
	s.ActionsUsed = 1
	s.Intents = []core.Intent{{
		Seq: 1, ActorID: actor, Kind: core.IntentLeapPush, Origin: core.Pos{R: 1, C: 1},
		Path: []core.Pos{{R: 1, C: 3}, {R: 5, C: 5}}, Target: core.Pos{R: 1, C: 4}, Dir: core.DirRight, Amount: 1,
	}}
	ns, _ := act(t, s, core.Rules{}, core.Action{Type: core.ActionEndTurn})
	if p := ns.PieceByID(actor); p == nil || p.Pos != (core.Pos{R: 1, C: 3}) {
		t.Fatalf("LeapPush must land on Path[0], got %+v", p)
	}
	if p := ns.PieceByID(target); p == nil || p.Pos != (core.Pos{R: 1, C: 5}) {
		t.Fatalf("LeapPush should shove the target at the locked cell, got %+v", p)
	}
}

func TestBeforePushNegativeIgnoreArmorClamped(t *testing.T) {
	board := island()
	board[1][4] = core.Water
	s := newState(board)
	ram := addPlayer(&s, core.PieceRam, core.Pos{R: 1, C: 1}, 0)
	target := addEnemy(&s, core.PieceCrab, core.Pos{R: 1, C: 3}, 1)
	addSafeAnchor(&s)
	r := core.Rules{BeforePush: func(e *core.Engine, pc *core.PushContext) { pc.IgnoreArmor = -5 }}
	ns, evs := act(t, s, r, core.Action{Type: core.ActionMove, PieceID: ram, To: core.Pos{R: 1, C: 2}, TargetID: target})
	p := ns.PieceByID(target)
	if p == nil || !p.Alive || p.Pos != (core.Pos{R: 1, C: 3}) || p.Armor != 0 {
		t.Fatalf("negative IgnoreArmor from BeforePush must clamp to 0 so Armor saves normally: %+v", p)
	}
	sawArmor := false
	for _, ev := range evs {
		if ev.Type == core.EvtArmorBroken && ev.PieceID == target && ev.Amount == 1 {
			sawArmor = true
		}
	}
	if !sawArmor {
		t.Fatalf("expected a 1-layer armor break event, events=%+v", evs)
	}
}

func TestPincerHighCollisionRequiresEmptyHigh(t *testing.T) {
	board := island()
	board[2][2] = core.Land
	board[2][1] = core.High
	s := newState(board)
	ram := addPlayer(&s, core.PieceRam, core.Pos{R: 2, C: 4}, 0)
	addPlayer(&s, core.PieceAnchor, core.Pos{R: 4, C: 5}, 1)
	pincer := s.AddPiece(core.Piece{Kind: core.PiecePincer, Team: core.TeamEnemy, Pos: core.Pos{R: 2, C: 2}, Armor: 1, MaxArmor: 1, HP: 3, MaxHP: 3})
	blocker := addEnemy(&s, core.PieceStrider, core.Pos{R: 2, C: 1}, 0)
	r := core.Rules{}
	enemy.Install(&r, enemy.Config{Encounter: "pincer-occupied-high"})
	ns, evs := act(t, s, r, core.Action{Type: core.ActionMove, PieceID: ram, To: core.Pos{R: 2, C: 3}, TargetID: pincer})
	p := ns.PieceByID(pincer)
	if p == nil || p.HP != 3 || p.Pos != (core.Pos{R: 2, C: 2}) {
		t.Fatalf("occupied High must behave as a normal piece collision, not a High rock hit: %+v", p)
	}
	if p.Armor != 0 {
		t.Fatalf("Pincer's Armor should save its own collapsing tile on a normal bump, got Armor=%d", p.Armor)
	}
	if countEvents(evs, core.EvtBossDamaged) != 0 {
		t.Fatalf("occupied High must not deal direct High-collision HP damage: %+v", evs)
	}
	if !hasEventCause(evs, core.EvtBumped, core.CauseRam) {
		t.Fatalf("expected a normal bump event, events=%+v", evs)
	}
	if b := ns.PieceByID(blocker); b == nil || !b.Alive || b.Pos != (core.Pos{R: 2, C: 1}) {
		t.Fatalf("blocking piece should remain on its cell, got %+v", b)
	}
	if ns.Board[2][1] != core.Land {
		t.Fatalf("blocker's High tile should drop one level from the bump, got %v", ns.Board[2][1])
	}
}

func TestPincerShockwaveHitsDiagonalNeighbor(t *testing.T) {
	board := island()
	board[2][0] = core.Water
	s := newState(board)
	wave := addPlayer(&s, core.PieceWave, core.Pos{R: 2, C: 3}, 0)
	diag := addEnemy(&s, core.PieceCannon, core.Pos{R: 1, C: 2}, 0)
	addPlayer(&s, core.PieceAnchor, core.Pos{R: 4, C: 5}, 1)
	pincer := s.AddPiece(core.Piece{Kind: core.PiecePincer, Team: core.TeamEnemy, Pos: core.Pos{R: 2, C: 1}, HP: 3, MaxHP: 3})
	r := core.Rules{}
	enemy.Install(&r, enemy.Config{Encounter: "pincer-shock-diagonal"})
	ns, evs := act(t, s, r, core.Action{Type: core.ActionWave, PieceID: wave, TargetID: pincer, WaveMode: core.WavePush})
	if p := ns.PieceByID(pincer); p == nil || p.HP != 2 {
		t.Fatalf("Pincer without Armor should lose 1 HP from the water impact, got %+v", p)
	}
	d := ns.PieceByID(diag)
	if d == nil || !d.Alive || d.Pos != (core.Pos{R: 0, C: 3}) {
		t.Fatalf("diagonal neighbour should be shocked outward to (0,3), got %+v events=%+v", d, evs)
	}
	if !hasEventCause(evs, core.EvtBossShock, core.CauseBossShock) {
		t.Fatalf("missing boss shock event, events=%+v", evs)
	}
}

func TestPincerHighCollisionDealsDirectHP(t *testing.T) {
	board := island()
	board[2][2] = core.Land
	board[2][1] = core.High
	s := newState(board)
	ram := addPlayer(&s, core.PieceRam, core.Pos{R: 2, C: 4}, 0)
	addPlayer(&s, core.PieceAnchor, core.Pos{R: 4, C: 4}, 1)
	pincer := s.AddPiece(core.Piece{Kind: core.PiecePincer, Team: core.TeamEnemy, Pos: core.Pos{R: 2, C: 2}, Armor: 1, MaxArmor: 1, HP: 3, MaxHP: 3})
	r := core.Rules{}
	enemy.Install(&r, enemy.Config{Encounter: "pincer-high"})
	ns, _ := act(t, s, r, core.Action{Type: core.ActionMove, PieceID: ram, To: core.Pos{R: 2, C: 3}, TargetID: pincer})
	p := ns.PieceByID(pincer)
	if p.HP != 2 || p.Armor != 1 || p.Pos != (core.Pos{R: 2, C: 2}) {
		t.Fatalf("High collision should deal 1 HP ignoring Armor and leave Pincer in place: %+v", p)
	}
	if ns.Board[2][1] != core.Land {
		t.Fatalf("High collision should crack High to Land once, got %v", ns.Board[2][1])
	}
	if ns.Board[2][2] != core.Land {
		t.Fatalf("Pincer's own tile should not drop from a High-collision override, got %v", ns.Board[2][2])
	}
}

func vortexBoard() [N][N]core.Terrain {
	board := island()
	for r := 2; r <= 3; r++ {
		for c := 2; c <= 3; c++ {
			board[r][c] = core.Water
		}
	}
	return board
}

func TestVortexWaveDirect(t *testing.T) {
	s := newState(vortexBoard())
	wave := addPlayer(&s, core.PieceWave, core.Pos{R: 4, C: 3}, 0)
	addPlayer(&s, core.PieceAnchor, core.Pos{R: 4, C: 5}, 1)
	vortex := s.AddPiece(core.Piece{Kind: core.PieceVortex, Team: core.TeamEnemy, Pos: core.Pos{R: 2, C: 3}, Fixed: true, HP: 4, MaxHP: 4})
	r := core.Rules{}
	found := false
	for _, a := range core.LegalActions(&s, r) {
		if a.Type == core.ActionWave && a.PieceID == wave && a.TargetID == vortex && a.WaveMode == core.WaveStrike {
			found = true
		}
	}
	if !found {
		t.Fatalf("Wave at (4,3) should be offered a direct strike on Vortex ghost (2,3): %+v", core.LegalActions(&s, r))
	}
	ns, _ := act(t, s, r, core.Action{Type: core.ActionWave, PieceID: wave, TargetID: vortex, WaveMode: core.WaveStrike})
	if ns.PieceByID(vortex).HP != 3 {
		t.Fatalf("direct Wave strike should deal 1 HP, got %d", ns.PieceByID(vortex).HP)
	}
}

func TestVortexMinionFeedViaQuake(t *testing.T) {
	s := newState(vortexBoard())
	addPlayer(&s, core.PieceAnchor, core.Pos{R: 4, C: 5}, 1)
	mine := addMine(&s, core.Pos{R: 2, C: 1})
	vortex := s.AddPiece(core.Piece{Kind: core.PieceVortex, Team: core.TeamEnemy, Pos: core.Pos{R: 2, C: 3}, Fixed: true, HP: 4, MaxHP: 4})
	s.Scrolls = []core.ScrollID{core.ScrollQuake}
	r := core.Rules{}
	enemy.Install(&r, enemy.Config{Encounter: "vortex-test"})
	ns, evs := act(t, s, r, core.Action{Type: core.ActionScrollQuake, LineAxis: 0, LineIndex: 2, Dir: core.DirRight})
	if ns.PieceByID(mine).Alive {
		t.Fatal("mine pushed into the vortex should drown")
	}
	if ns.PieceByID(vortex).HP != 3 {
		t.Fatalf("feeding a mine to the vortex should deal 1 HP, got %d (events=%+v)", ns.PieceByID(vortex).HP, evs)
	}
	if countEvents(evs, core.EvtMineExploded) != 0 {
		t.Fatalf("a mine swallowed by the vortex must not also explode: %+v", evs)
	}
	if ns.Board[2][1] != core.Land {
		t.Fatalf("pushed mine origin should not collapse from a Quake shove, got %v", ns.Board[2][1])
	}
}

func TestEyeSideTideSequenceFirstSide(t *testing.T) {
	s := newState(island())
	addPlayer(&s, core.PieceAnchor, core.Pos{R: 4, C: 5}, 1)
	eye := s.AddPiece(core.Piece{Kind: core.PieceEye, Team: core.TeamEnemy, Pos: core.Pos{R: 2, C: 2}, HP: 5, MaxHP: 5})
	s.TideMode = core.TideEyeSides
	s.Round = 3
	s.NextTideRound = 3
	s.ActionsUsed = 1
	s.ActionsLimit = 2
	r := core.Rules{}
	enemy.Install(&r, enemy.Config{Encounter: "eye-tide"})
	ns, evs, err := core.Apply(s, core.Action{Type: core.ActionEndTurn}, r)
	if err != nil {
		t.Fatal(err)
	}
	if countEvents(evs, core.EvtTideRising) != 1 {
		t.Fatalf("expected one tide event, events=%+v", evs)
	}
	if ns.TideCycle != 1 || ns.NextTideRound != 6 {
		t.Fatalf("eye tide should advance side cycle and schedule round 6: cycle=%d next=%d", ns.TideCycle, ns.NextTideRound)
	}
	if ns.Board[0][1] != core.Water {
		t.Fatalf("left side outer Land (0,1) should sink, got %v", ns.Board[0][1])
	}
	if ns.Board[0][3] != core.Land {
		t.Fatalf("right side (0,3) must remain Land after left tide, got %v", ns.Board[0][3])
	}
	if ns.Board[2][2] != core.Land {
		t.Fatalf("Eye's center High should drop one level to Land, got %v", ns.Board[2][2])
	}
	if e := ns.PieceByID(eye); e == nil || !e.Alive || e.HP != 5 {
		t.Fatalf("Eye should be unharmed by its own side tide, got %+v", e)
	}
}
