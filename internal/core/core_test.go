package core_test

import (
	"testing"

	"tidefall/internal/core"
	"tidefall/internal/enemy"
	"tidefall/internal/relic"
)

const N = core.BoardSize

func island() [N][N]core.Terrain {
	var b [N][N]core.Terrain
	for r := 0; r < N; r++ {
		for c := 0; c < N; c++ {
			b[r][c] = core.Land
		}
	}
	for _, p := range []core.Pos{{0, 0}, {0, 5}, {5, 0}, {5, 5}} {
		b[p.R][p.C] = core.Water
	}
	for r := 2; r <= 3; r++ {
		for c := 2; c <= 3; c++ {
			b[r][c] = core.High
		}
	}
	return b
}

func newState(board [N][N]core.Terrain) core.BattleState {
	s := core.NewBattleState()
	s.Board = board
	return s
}

func addPlayer(s *core.BattleState, kind core.PieceKind, pos core.Pos, armor int) int {
	if armor == 0 && kind == core.PieceAnchor {
		armor = 1
	}
	return s.AddPiece(core.Piece{
		Kind: kind, Team: core.TeamPlayer, Pos: pos,
		Armor: armor, MaxArmor: armor,
	})
}

// addSafeAnchor places an idle Anchor on the unoccupied central High tile
// (2,3), keeping artificial test boards from ending in defeat for lacking one.
func addSafeAnchor(s *core.BattleState) int {
	if s.PieceAt(core.Pos{R: 2, C: 3}) != nil || s.Board[2][3] == core.Water {
		s.Board[2][3] = core.High
	}
	return addPlayer(s, core.PieceAnchor, core.Pos{R: 2, C: 3}, 0)
}

func addEnemy(s *core.BattleState, kind core.PieceKind, pos core.Pos, armor int) int {
	return s.AddPiece(core.Piece{Kind: kind, Team: core.TeamEnemy, Pos: pos, Armor: armor, MaxArmor: armor})
}

func addMine(s *core.BattleState, pos core.Pos) int {
	return s.AddPiece(core.Piece{Kind: core.PieceSeaMine, Team: core.TeamNeutral, Pos: pos})
}

func act(t *testing.T, s core.BattleState, r core.Rules, a core.Action) (core.BattleState, []core.Event) {
	t.Helper()
	ns, evs, err := core.Apply(s, a, r)
	if err != nil {
		t.Fatalf("Apply(%+v) failed: %v", a, err)
	}
	return ns, evs
}

func countEvents(evs []core.Event, typ core.EventType) int {
	n := 0
	for _, e := range evs {
		if e.Type == typ {
			n++
		}
	}
	return n
}

func hasEventCause(evs []core.Event, typ core.EventType, cause core.Cause) bool {
	for _, e := range evs {
		if e.Type == typ && e.Cause == cause {
			return true
		}
	}
	return false
}

func TestAnchorArmorSavesPushIntoWater(t *testing.T) {
	board := island()
	board[1][0] = core.Water
	s := newState(board)
	anchor := s.AddPiece(core.Piece{Kind: core.PieceAnchor, Team: core.TeamPlayer, Pos: core.Pos{R: 1, C: 1}, Armor: 1, MaxArmor: 1})
	pusher := addEnemy(&s, core.PieceStrider, core.Pos{R: 1, C: 2}, 0)
	addEnemy(&s, core.PieceCannon, core.Pos{R: 4, C: 4}, 0)
	s.ActionsUsed = 1
	r := core.Rules{PlanIntents: func(*core.BattleState) []core.Intent {
		return []core.Intent{{ActorID: pusher, Kind: core.IntentPush, Origin: core.Pos{R: 1, C: 2}, Target: core.Pos{R: 1, C: 1}, Dir: core.DirLeft, Amount: 1, Note: "melee"}}
	}}
	s, _ = core.PrepareBattle(s, r)
	s.ActionsUsed = 1
	ns, evs, err := core.Apply(s, core.Action{Type: core.ActionEndTurn}, r)
	if err != nil {
		t.Fatal(err)
	}
	a := ns.PieceByID(anchor)
	if a == nil || !a.Alive {
		t.Fatal("anchor should survive with armor")
	}
	if a.Pos != (core.Pos{R: 1, C: 1}) {
		t.Fatalf("anchor should stay at origin, got %v", a.Pos)
	}
	if a.Armor != 0 {
		t.Fatalf("anchor armor should be consumed, got %d", a.Armor)
	}
	if ns.Board[1][1] != core.Land {
		t.Fatalf("armor save must preserve anchor's Land tile, got %v", ns.Board[1][1])
	}
	if countEvents(evs, core.EvtArmorBroken) != 1 {
		t.Fatalf("expected one armor break event, got %+v", evs)
	}
}

func TestAnchorArmorSavesNonTideCollapse(t *testing.T) {
	board := island()
	board[2][2] = core.Land
	s := newState(board)
	anchor := s.AddPiece(core.Piece{Kind: core.PieceAnchor, Team: core.TeamPlayer, Pos: core.Pos{R: 2, C: 2}, Armor: 1, MaxArmor: 1})
	boss := addEnemy(&s, core.PiecePincer, core.Pos{R: 0, C: 1}, 1)
	s.Pieces[1].HP, s.Pieces[1].MaxHP = 3, 3
	r := core.Rules{PlanIntents: func(*core.BattleState) []core.Intent {
		return []core.Intent{{ActorID: boss, Kind: core.IntentSlam, Origin: core.Pos{R: 0, C: 1}, Cells: []core.Pos{{R: 2, C: 2}}}}
	}}
	s, _ = core.PrepareBattle(s, r)
	s.ActionsUsed = 1
	ns, _, err := core.Apply(s, core.Action{Type: core.ActionEndTurn}, r)
	if err != nil {
		t.Fatal(err)
	}
	a := ns.PieceByID(anchor)
	if a == nil || !a.Alive || a.Armor != 0 {
		t.Fatalf("anchor should spend armor and live, got %+v", a)
	}
	if ns.Board[2][2] != core.Land {
		t.Fatalf("tile should stay Land, got %v", ns.Board[2][2])
	}
}

func TestAnchorArmorDoesNotStopTide(t *testing.T) {
	board := island()
	board[0][1] = core.Land
	s := newState(board)
	anchor := s.AddPiece(core.Piece{Kind: core.PieceAnchor, Team: core.TeamPlayer, Pos: core.Pos{R: 0, C: 1}, Armor: 1, MaxArmor: 1})
	addEnemy(&s, core.PieceCannon, core.Pos{R: 4, C: 4}, 0)
	s.Round = 3
	s.NextTideRound = 3
	s.ActionsUsed = 1
	s.ActionsLimit = 2
	ns, evs, err := core.Apply(s, core.Action{Type: core.ActionEndTurn}, core.Rules{})
	if err != nil {
		t.Fatal(err)
	}
	if ns.Outcome != core.Defeat {
		t.Fatalf("anchor should drown in tide; outcome=%v", ns.Outcome)
	}
	if ns.PieceByID(anchor).Alive {
		t.Fatal("anchor should not survive tide even with armor")
	}
	if countEvents(evs, core.EvtTideRising) != 1 {
		t.Fatalf("expected tide rising event, got %+v", evs)
	}
}

func TestAnchorRaiseFillsWater(t *testing.T) {
	s := newState(island())
	anchor := addPlayer(&s, core.PieceAnchor, core.Pos{R: 1, C: 0}, 0)
	addEnemy(&s, core.PieceCannon, core.Pos{R: 4, C: 4}, 0)
	ns, evs := act(t, s, core.Rules{}, core.Action{Type: core.ActionRaise, PieceID: anchor, To: core.Pos{R: 0, C: 0}})
	if ns.Board[0][0] != core.Land {
		t.Fatalf("water corner should become Land, got %v", ns.Board[0][0])
	}
	if countEvents(evs, core.EvtTerrainRaise) != 1 {
		t.Fatalf("expected one raise event, got %+v", evs)
	}
}

func TestRamOnlyCollapsesStartTile(t *testing.T) {
	s := newState(island())
	ram := addPlayer(&s, core.PieceRam, core.Pos{R: 1, C: 1}, 0)
	enemyID := addEnemy(&s, core.PieceCannon, core.Pos{R: 1, C: 4}, 0)
	addSafeAnchor(&s)
	ns, _ := act(t, s, core.Rules{}, core.Action{Type: core.ActionMove, PieceID: ram, To: core.Pos{R: 1, C: 3}, TargetID: enemyID})
	if ns.Board[1][1] != core.Water {
		t.Fatalf("start tile should collapse once Land->Water, got %v", ns.Board[1][1])
	}
	if ns.Board[1][3] != core.Land {
		t.Fatalf("Ram destination must not collapse, got %v", ns.Board[1][3])
	}
	if ns.Board[1][4] != core.Land {
		t.Fatalf("pushed target's origin must not collapse from a plain Ram shove, got %v", ns.Board[1][4])
	}
	if ns.PieceByID(enemyID).Pos != (core.Pos{R: 1, C: 5}) {
		t.Fatalf("enemy should be pushed to (1,5), got %v", ns.PieceByID(enemyID).Pos)
	}
}

func TestWaveLineOfSightBlocking(t *testing.T) {
	board := island()
	board[0][0] = core.Land
	s := newState(board)
	wave := addPlayer(&s, core.PieceWave, core.Pos{R: 0, C: 0}, 0)
	blocker := addPlayer(&s, core.PieceRam, core.Pos{R: 0, C: 2}, 0)
	enemyID := addEnemy(&s, core.PieceCannon, core.Pos{R: 0, C: 3}, 0)
	addSafeAnchor(&s)
	hasWaveAt := func(st core.BattleState, id int, mode core.WaveMode) bool {
		for _, a := range core.LegalActions(&st, core.Rules{}) {
			if a.Type == core.ActionWave && a.PieceID == wave && a.TargetID == id && a.WaveMode == mode {
				return true
			}
		}
		return false
	}
	if hasWaveAt(s, enemyID, core.WavePush) {
		t.Fatal("enemy at distance 3 must not be targetable while a piece stands at distance 2")
	}
	ns, _ := act(t, s, core.Rules{}, core.Action{Type: core.ActionMove, PieceID: blocker, To: core.Pos{R: 1, C: 2}})
	if !hasWaveAt(ns, enemyID, core.WavePush) || !hasWaveAt(ns, enemyID, core.WavePull) {
		t.Fatalf("enemy at distance 3 should be targetable after blocker leaves")
	}
	ns2, _ := act(t, ns, core.Rules{}, core.Action{Type: core.ActionWave, PieceID: wave, TargetID: enemyID, WaveMode: core.WavePush})
	if ns2.PieceByID(enemyID).Pos != (core.Pos{R: 0, C: 4}) {
		t.Fatalf("enemy should be pushed to (0,4), got %v", ns2.PieceByID(enemyID).Pos)
	}
	if ns2.Board[0][3] != core.Water {
		t.Fatalf("Wave should drop target origin (0,3) to Water, got %v", ns2.Board[0][3])
	}
}

func TestWaveBlockedAtDistanceOneNoTarget(t *testing.T) {
	board := island()
	board[0][0] = core.Land
	s := newState(board)
	wave := addPlayer(&s, core.PieceWave, core.Pos{R: 0, C: 0}, 0)
	addPlayer(&s, core.PieceRam, core.Pos{R: 0, C: 1}, 0)
	enemyID := addEnemy(&s, core.PieceCannon, core.Pos{R: 0, C: 2}, 0)
	addSafeAnchor(&s)
	for _, a := range core.LegalActions(&s, core.Rules{}) {
		if a.Type == core.ActionWave && a.PieceID == wave && a.TargetID == enemyID {
			t.Fatalf("piece at distance 1 must block the ray: %+v", a)
		}
	}
}

func TestNoStackedDowngradeInWaveCollision(t *testing.T) {
	board := island()
	board[0][0] = core.Land
	s := newState(board)
	wave := addPlayer(&s, core.PieceWave, core.Pos{R: 0, C: 0}, 0)
	target := addEnemy(&s, core.PieceCannon, core.Pos{R: 0, C: 2}, 0)
	blocker := addEnemy(&s, core.PieceCannon, core.Pos{R: 0, C: 3}, 0)
	addSafeAnchor(&s)
	ns, evs := act(t, s, core.Rules{}, core.Action{Type: core.ActionWave, PieceID: wave, TargetID: target, WaveMode: core.WavePush})
	if ns.Board[0][2] != core.Water || ns.Board[0][3] != core.Water {
		t.Fatalf("both collided tiles should drop exactly once to Water, got %v and %v", ns.Board[0][2], ns.Board[0][3])
	}
	dropAt := map[core.Pos]int{}
	for _, e := range evs {
		if e.Type == core.EvtTerrainDrop {
			dropAt[e.Pos]++
		}
	}
	if dropAt[core.Pos{R: 0, C: 2}] != 1 || dropAt[core.Pos{R: 0, C: 3}] != 1 {
		t.Fatalf("each collided tile must drop once, got %v", dropAt)
	}
	if ns.PieceByID(target).Alive || ns.PieceByID(blocker).Alive {
		t.Fatal("both unarmored enemies should drown in the collapse")
	}
}

func TestMovePassRequiresAction(t *testing.T) {
	s := newState(island())
	addPlayer(&s, core.PieceAnchor, core.Pos{R: 1, C: 1}, 0)
	addEnemy(&s, core.PieceCannon, core.Pos{R: 4, C: 4}, 0)
	r := core.Rules{}
	if _, _, err := core.Apply(s, core.Action{Type: core.ActionEndTurn}, r); err != core.ErrMustActFirst {
		t.Fatalf("EndTurn before acting should fail with ErrMustActFirst, got %v", err)
	}
	ns, _ := act(t, s, r, core.Action{Type: core.ActionMove, PieceID: 1, To: core.Pos{R: 1, C: 2}})
	if _, _, err := core.Apply(ns, core.Action{Type: core.ActionEndTurn}, r); err != nil {
		t.Fatalf("EndTurn after ≥1 action should be allowed, got %v", err)
	}
}

func TestAutoSkipWhenNoLegalActions(t *testing.T) {
	s := newState(island())
	anchor := addPlayer(&s, core.PieceAnchor, core.Pos{R: 2, C: 2}, 0)
	for _, d := range core.Dir4 {
		addMine(&s, core.Pos{R: 2 + d.R, C: 2 + d.C})
	}
	addEnemy(&s, core.PieceCannon, core.Pos{R: 4, C: 4}, 0)
	r := core.Rules{PlanIntents: func(*core.BattleState) []core.Intent { return nil }}
	ns, evs := core.PrepareBattle(s, r)
	if ns.Round < 2 {
		t.Fatalf("expected round to advance via auto-skip, got %d (events=%+v)", ns.Round, evs)
	}
	if ns.ActionsUsed != 0 {
		t.Fatalf("new round should have 0 actions used, got %d", ns.ActionsUsed)
	}
	if !ns.PieceByID(anchor).Alive {
		t.Fatal("anchor should remain alive")
	}
}

func TestCrabRecoilOnlyOnMeleeBump(t *testing.T) {
	board := island()
	board[1][1] = core.High
	board[1][2] = core.High
	s := newState(board)
	ram := addPlayer(&s, core.PieceRam, core.Pos{R: 1, C: 1}, 0)
	crab := addEnemy(&s, core.PieceCrab, core.Pos{R: 1, C: 3}, 1)
	addEnemy(&s, core.PieceCannon, core.Pos{R: 1, C: 4}, 0)
	addSafeAnchor(&s)
	r := core.Rules{}
	enemy.Install(&r, enemy.Config{Encounter: "crab-test"})
	ns, evs := act(t, s, r, core.Action{Type: core.ActionMove, PieceID: ram, To: core.Pos{R: 1, C: 2}, TargetID: crab})
	if !hasEventCause(evs, core.EvtCurseBacklash, core.CauseCrabRecoil) {
		t.Fatalf("expected crab recoil event, got %+v", evs)
	}
	if ns.Board[1][2] != core.Land {
		t.Fatalf("Ram's High tile should be cracked to Land by recoil, got %v", ns.Board[1][2])
	}

	board2 := island()
	board2[1][0] = core.Land
	s2 := newState(board2)
	wave := addPlayer(&s2, core.PieceWave, core.Pos{R: 1, C: 0}, 0)
	crab2 := addEnemy(&s2, core.PieceCrab, core.Pos{R: 1, C: 2}, 1)
	addEnemy(&s2, core.PieceCannon, core.Pos{R: 1, C: 3}, 0)
	addSafeAnchor(&s2)
	r2 := core.Rules{}
	enemy.Install(&r2, enemy.Config{Encounter: "crab-test"})
	_, evs2 := act(t, s2, r2, core.Action{Type: core.ActionWave, PieceID: wave, TargetID: crab2, WaveMode: core.WavePush})
	if hasEventCause(evs2, core.EvtCurseBacklash, core.CauseCrabRecoil) {
		t.Fatalf("ranged Wave must not trigger crab recoil: %+v", evs2)
	}
}

func TestFloatingBuoyPriorityOverLightBody(t *testing.T) {
	board := island()
	// (2,2) is a central Land tile; the four outside cells used as shuttles are High.
	board[2][2] = core.Land
	for _, p := range []core.Pos{{1, 2}, {2, 1}, {2, 4}, {4, 2}} {
		board[p.R][p.C] = core.High
	}
	s := newState(board)
	s.Relics = []core.RelicID{core.RelicFloatingBuoy}
	pid := s.AddPiece(core.Piece{
		Kind: core.PieceRam, Team: core.TeamPlayer, Pos: core.Pos{R: 2, C: 2},
		Sigils: []core.SigilID{core.SigilLight},
	})
	addPlayer(&s, core.PieceAnchor, core.Pos{R: 3, C: 3}, 0)
	addEnemy(&s, core.PieceCannon, core.Pos{R: 5, C: 4}, 0)
	r := core.Rules{}
	relic.Install(&r, &s)
	// Three out-and-back shuttles consume buoy 1..3; the next two consume Light 1..2.
	seq := []core.Pos{{1, 2}, {2, 2}, {2, 1}, {2, 2}, {2, 4}, {2, 2}, {4, 2}, {2, 2}, {1, 2}, {2, 2}}
	cur := s
	for i, to := range seq {
		for j := range cur.Pieces {
			if cur.Pieces[j].ID == pid {
				cur.Pieces[j].Acted = 0
			}
		}
		cur.ActionsUsed = 0
		cur.ActionsLimit = 10
		ns, _, err := core.Apply(cur, core.Action{Type: core.ActionMove, PieceID: pid, To: to}, r)
		if err != nil {
			t.Fatalf("step %d move to %v failed: %v", i, to, err)
		}
		cur = ns
		switch i {
		case 0:
			if cur.Counter("buoy_used") != 1 || cur.Counter("light_1") != 0 {
				t.Fatalf("first central departure must use buoy: buoy=%d light=%d", cur.Counter("buoy_used"), cur.Counter("light_1"))
			}
		case 2:
			if cur.Counter("buoy_used") != 2 || cur.Counter("light_1") != 0 {
				t.Fatalf("second central departure must use buoy, got buoy=%d light=%d", cur.Counter("buoy_used"), cur.Counter("light_1"))
			}
		case 4:
			if cur.Counter("buoy_used") != 3 || cur.Counter("light_1") != 0 {
				t.Fatalf("third central departure must use the last buoy, got buoy=%d light=%d", cur.Counter("buoy_used"), cur.Counter("light_1"))
			}
		case 6:
			if cur.Counter("light_1") != 1 {
				t.Fatalf("fourth central departure (after buoy exhausted) must use Light, got %d", cur.Counter("light_1"))
			}
		case 8:
			if cur.Counter("light_1") != 2 {
				t.Fatalf("fifth central departure must use second Light charge, got %d", cur.Counter("light_1"))
			}
		}
	}
	if cur.Counter("buoy_used") != 3 || cur.Counter("light_1") != 2 {
		t.Fatalf("expected buoy=3 light=2, got buoy=%d light=%d", cur.Counter("buoy_used"), cur.Counter("light_1"))
	}
	// (2,2) must still be Land thanks to the protections.
	if cur.Board[2][2] != core.Land {
		t.Fatalf("(2,2) should remain protected Land, got %v", cur.Board[2][2])
	}
}

func TestMineChainExplosion(t *testing.T) {
	board := island()
	board[1][2] = core.High
	s := newState(board)
	ram := addPlayer(&s, core.PieceRam, core.Pos{R: 1, C: 1}, 0)
	m1 := addMine(&s, core.Pos{R: 2, C: 2})
	m2 := addMine(&s, core.Pos{R: 3, C: 3})
	addSafeAnchor(&s)
	addEnemy(&s, core.PieceCannon, core.Pos{R: 5, C: 4}, 0)
	ns, evs := act(t, s, core.Rules{}, core.Action{Type: core.ActionMove, PieceID: ram, To: core.Pos{R: 1, C: 2}, TargetID: m1})
	if countEvents(evs, core.EvtMineExploded) != 2 {
		t.Fatalf("expected both mines to explode, got events=%+v", evs)
	}
	if ns.PieceByID(m1).Alive || ns.PieceByID(m2).Alive {
		t.Fatal("both mines should be removed after chaining")
	}
	if ns.Outcome != core.Ongoing {
		t.Fatalf("battle should continue, outcome=%v", ns.Outcome)
	}
}

func TestCannonIntentIsSkippedWhenDisplaced(t *testing.T) {
	s := newState(island())
	ram := addPlayer(&s, core.PieceRam, core.Pos{R: 1, C: 1}, 0)
	cannon := addEnemy(&s, core.PieceCannon, core.Pos{R: 1, C: 3}, 0)
	addSafeAnchor(&s)
	r := core.Rules{}
	enemy.Install(&r, enemy.Config{Encounter: "test"})
	s, _ = core.PrepareBattle(s, r)
	if len(s.IntentsFor(cannon)) != 1 {
		t.Fatalf("cannon should have one locked intent, got %+v", s.Intents)
	}
	s, _ = act(t, s, r, core.Action{Type: core.ActionMove, PieceID: ram, To: core.Pos{R: 1, C: 2}, TargetID: cannon})
	_, evs, err := core.Apply(s, core.Action{Type: core.ActionEndTurn}, r)
	if err != nil {
		t.Fatal(err)
	}
	if !hasEventCause(evs, core.EvtIntentSkipped, core.CauseEnemyPush) {
		t.Fatalf("displaced cannon intent should be skipped, events=%+v", evs)
	}
}
