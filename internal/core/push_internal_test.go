package core

import "testing"

func TestProcessExplosionUsesLiveMinePosition(t *testing.T) {
	s := NewBattleState()
	id := s.AddPiece(Piece{Kind: PieceSeaMine, Team: TeamNeutral, Pos: Pos{R: 2, C: 3}})
	e := newEngine(s, Rules{})
	// Simulate a queued blast with a stale recorded cell (the mine moved before
	// the explosion resolved). The engine must trust the live mine position.
	e.queueExplosion(id, Pos{R: 0, C: 0})
	e.processExplosion()
	if len(e.Events) != 1 {
		t.Fatalf("expected one mine event, got %+v", e.Events)
	}
	if got := e.Events[0].Pos; got != (Pos{R: 2, C: 3}) {
		t.Fatalf("explosion should happen at live mine position (2,3), got %v", got)
	}
	if p := e.State.PieceByID(id); p == nil || p.Alive {
		t.Fatalf("mine should be dead after exploding, got %+v", p)
	}
	for _, n := range []Pos{{1, 3}, {3, 3}, {2, 2}, {2, 4}} {
		if !e.HasPendingDrop(n) {
			t.Errorf("expected pending drop at adjacent cell %v", n)
		}
	}
	if e.HasPendingDrop(Pos{R: 0, C: 0}) {
		t.Error("stale recorded position must not receive a drop")
	}
}
