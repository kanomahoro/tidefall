package enemy

import (
	"testing"

	"tidefall/internal/core"
)

func enemyBoard() [core.BoardSize][core.BoardSize]core.Terrain {
	var b [core.BoardSize][core.BoardSize]core.Terrain
	for r := 0; r < core.BoardSize; r++ {
		for c := 0; c < core.BoardSize; c++ {
			b[r][c] = core.Land
		}
	}
	for _, p := range []core.Pos{{R: 0, C: 0}, {R: 0, C: 5}, {R: 5, C: 0}, {R: 5, C: 5}} {
		b[p.R][p.C] = core.Water
	}
	for r := 2; r <= 3; r++ {
		for c := 2; c <= 3; c++ {
			b[r][c] = core.High
		}
	}
	return b
}

func newEnemyTestState() core.BattleState {
	s := core.NewBattleState()
	s.Board = enemyBoard()
	s.Round = 1
	return s
}

func TestSummonedCannonSkipsItsSummonRound(t *testing.T) {
	s := newEnemyTestState()
	s.AddPiece(core.Piece{Kind: core.PieceAnchor, Team: core.TeamPlayer, Pos: core.Pos{R: 1, C: 1}, Armor: 1, MaxArmor: 1})
	cannon := s.AddPiece(core.Piece{Kind: core.PieceCannon, Team: core.TeamEnemy, Pos: core.Pos{R: 1, C: 4}, HP: 1, MaxHP: 1, SummonRound: 4})
	s.Round = 4
	cfg := Config{Encounter: "summon-test"}
	for _, in := range Plan(&s, cfg) {
		if in.ActorID == cannon {
			t.Fatalf("cannon summoned in round 4 must not be planned during round 4: %+v", in)
		}
	}
	s.Round = 5
	found := false
	for _, in := range Plan(&s, cfg) {
		if in.ActorID == cannon {
			found = true
		}
	}
	if !found {
		t.Fatalf("cannon should lock an intent from the following round; intents=%+v", Plan(&s, cfg))
	}
}

func TestEyeSummonPattern(t *testing.T) {
	build := func(round, eyeHP int) (core.BattleState, int) {
		s := newEnemyTestState()
		s.Round = round
		s.AddPiece(core.Piece{Kind: core.PieceAnchor, Team: core.TeamPlayer, Pos: core.Pos{R: 4, C: 4}, Armor: 1, MaxArmor: 1})
		eye := s.AddPiece(core.Piece{Kind: core.PieceEye, Team: core.TeamEnemy, Pos: core.Pos{R: 2, C: 2}, HP: eyeHP, MaxHP: 5})
		return s, eye
	}
	hasSummon := func(s *core.BattleState, eye int) bool {
		for _, in := range Plan(s, Config{Encounter: "eye-test", SummonArmor: 2}) {
			if in.Kind == core.IntentSummon && in.ActorID == eye {
				if in.Amount != 2 {
					t.Fatalf("summon armor should propagate through intent, got %d", in.Amount)
				}
				return true
			}
		}
		return false
	}
	s, eye := build(3, 2) // half HP (2*2 <= 5) and round 3 multiple of 3
	if !hasSummon(&s, eye) {
		t.Fatal("Eye at half HP should schedule a summon on round 3")
	}
	s, eye = build(4, 2)
	if hasSummon(&s, eye) {
		t.Fatal("Eye must not summon on round 4")
	}
	s, eye = build(6, 3) // above half (3*2 > 5)
	if hasSummon(&s, eye) {
		t.Fatal("Eye above half HP must not summon")
	}
	s, eye = build(6, 2)
	if !hasSummon(&s, eye) {
		t.Fatal("Eye at half HP should schedule a summon on round 6")
	}
}

func TestCannonPrefersNearestTarget(t *testing.T) {
	s := newEnemyTestState()
	cannon := s.AddPiece(core.Piece{Kind: core.PieceCannon, Team: core.TeamEnemy, Pos: core.Pos{R: 1, C: 1}, HP: 1, MaxHP: 1})
	near := s.AddPiece(core.Piece{Kind: core.PieceRam, Team: core.TeamPlayer, Pos: core.Pos{R: 1, C: 3}})
	_ = s.AddPiece(core.Piece{Kind: core.PieceSkip, Team: core.TeamPlayer, Pos: core.Pos{R: 4, C: 1}})
	got := -1
	for _, in := range Plan(&s, Config{Encounter: "cannon-nearest"}) {
		if in.ActorID == cannon && in.Kind == core.IntentPush {
			got = in.TargetID
		}
	}
	if got != near {
		t.Fatalf("cannon should prefer the nearer non-anchor target %d, got %d", near, got)
	}
}

func TestHydroAffixAndPushBonusAddDistance(t *testing.T) {
	s := newEnemyTestState()
	s.AddPiece(core.Piece{Kind: core.PieceAnchor, Team: core.TeamPlayer, Pos: core.Pos{R: 1, C: 1}, Armor: 1, MaxArmor: 1})
	hydro := s.AddPiece(core.Piece{Kind: core.PieceCannon, Team: core.TeamEnemy, Pos: core.Pos{R: 1, C: 4}, HP: 1, MaxHP: 1, Elite: true, Affix: AffixHydro})
	cfg := Config{Encounter: "hydro-test", PushBonus: 1}
	var got *core.Intent
	for _, in := range Plan(&s, cfg) {
		if in.ActorID == hydro {
			cp := in
			got = &cp
		}
	}
	if got == nil {
		t.Fatal("hydro cannon should plan a shove")
	}
	// Base 1 + ascension push bonus 1 + hydro affix 1 = 3.
	if got.Amount != 3 {
		t.Fatalf("expected hydro push amount 3, got %d", got.Amount)
	}
}

func TestVortexPullsOnEvenRoundsOnly(t *testing.T) {
	s := newEnemyTestState()
	for r := 2; r <= 3; r++ {
		for c := 2; c <= 3; c++ {
			s.Board[r][c] = core.Water
		}
	}
	s.AddPiece(core.Piece{Kind: core.PieceAnchor, Team: core.TeamPlayer, Pos: core.Pos{R: 4, C: 1}, Armor: 1, MaxArmor: 1})
	v := s.AddPiece(core.Piece{Kind: core.PieceVortex, Team: core.TeamEnemy, Pos: core.Pos{R: 2, C: 3}, Fixed: true, HP: 4, MaxHP: 4})
	cfg := Config{Encounter: "vortex-test"}
	s.Round = 1
	for _, in := range Plan(&s, cfg) {
		if in.Kind == core.IntentVortexPull {
			t.Fatal("Vortex should not pull on odd rounds")
		}
	}
	s.Round = 2
	found := false
	for _, in := range Plan(&s, cfg) {
		if in.Kind == core.IntentVortexPull && in.ActorID == v {
			found = true
		}
	}
	if !found {
		t.Fatal("Vortex should plan a global pull on even rounds")
	}
}

func TestCrabMovesOneStepThenShoves(t *testing.T) {
	s := newEnemyTestState()
	s.AddPiece(core.Piece{Kind: core.PieceAnchor, Team: core.TeamPlayer, Pos: core.Pos{R: 2, C: 1}, Armor: 1, MaxArmor: 1})
	crab := s.AddPiece(core.Piece{Kind: core.PieceCrab, Team: core.TeamEnemy, Pos: core.Pos{R: 2, C: 4}, HP: 1, MaxHP: 1, Armor: 1, MaxArmor: 1})
	// Move from (2,4) to where? Board center blocks; use open row 1: place Anchor at (1,1), Crab at (1,4).
	s = newEnemyTestState()
	s.AddPiece(core.Piece{Kind: core.PieceAnchor, Team: core.TeamPlayer, Pos: core.Pos{R: 1, C: 1}, Armor: 1, MaxArmor: 1})
	crab = s.AddPiece(core.Piece{Kind: core.PieceCrab, Team: core.TeamEnemy, Pos: core.Pos{R: 1, C: 4}, HP: 1, MaxHP: 1, Armor: 1, MaxArmor: 1})
	intents := Plan(&s, Config{Encounter: "crab-test"})
	if len(intents) == 0 || intents[0].ActorID != crab {
		t.Fatalf("crab should plan an intent, got %+v", intents)
	}
	if intents[0].Kind != core.IntentMovePush || len(intents[0].Path) != 1 {
		t.Fatalf("distant crab should step one cell toward target, got %+v", intents[0])
	}
	if intents[0].Note != "move" {
		// Distance is 3; one step still leaves distance 2, so no shove yet.
		t.Fatalf("expected move-only crab plan at distance 3, got %+v", intents[0])
	}
}
