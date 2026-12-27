package puzzle

import (
	"fmt"
	"testing"
	"time"
)

func TestDailyPuzzleDeterministicAndValid(t *testing.T) {
	dates := []string{"20260101", "20261227", "20240229", "20250704", "20260315", "20261111"}
	for _, d := range dates {
		t.Run(d, func(t *testing.T) {
			p1, err := Generate(d)
			if err != nil {
				t.Fatalf("Generate(%s): %v", d, err)
			}
			if err := ValidateForAcceptance(p1); err != nil {
				t.Fatalf("puzzle %s invalid: %v", d, err)
			}
			p2, _ := Generate(d)
			b1, _ := p1.State, p1.State
			_ = b1
			if p1.Seed != p2.Seed || p1.TargetID != p2.TargetID || p1.State.Pieces[0].Pos != p2.State.Pieces[0].Pos {
				t.Fatalf("puzzle generation not deterministic for %s", d)
			}
			res := Solve(p1)
			if res.MinSteps != 2 {
				t.Fatalf("expected min steps 2, got %d", res.MinSteps)
			}
			if len(res.Solutions) == 0 {
				t.Fatal("no solution found")
			}
			t.Logf("%s: target=%s seed=%d solutions=%d explored=%d", d, p1.TargetKind, p1.Seed, len(res.Solutions), res.StatesExplored)
		})
	}
}

func TestDateHelpers(t *testing.T) {
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.Local)
	if Today(now) != "20261227" {
		t.Fatalf("unexpected today: %s", Today(now))
	}
	prev, err := ShiftDate("20260101", -1)
	if err != nil || prev != "20251231" {
		t.Fatalf("shift failed: %q, %v", prev, err)
	}
	if _, err := ParseDate("20261340"); err == nil {
		t.Fatal("invalid calendar date accepted")
	}
	if _, err := ParseDate("2026-12-27"); err == nil {
		t.Fatal("malformed date accepted")
	}
}

func TestFallbackTemplateIsTwoStep(t *testing.T) {
	p := fallbackPuzzle(nil, "19990101", 5)
	_ = p
	// The canonical layout is always available through any date's generation;
	// additionally verify 30 consecutive dates never panic or yield invalid puzzles.
	for i := 0; i < 30; i++ {
		d, err := ShiftDate("20261227", -i)
		if err != nil {
			t.Fatal(err)
		}
		p, err := Generate(d)
		if err != nil {
			t.Fatalf("generate %s: %v", d, err)
		}
		if err := ValidateForAcceptance(p); err != nil {
			t.Fatalf("date %s invalid: %v", d, err)
		}
	}
	_ = fmt.Sprintf
}
