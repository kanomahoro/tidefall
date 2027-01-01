package game

import (
	"image/color"
	"math"
	"testing"

	"tidefall/internal/core"
)

func TestPickCellTightenedBodyTolerance(t *testing.T) {
	var board [core.BoardSize][core.BoardSize]core.Terrain
	for r := range board {
		for c := range board[r] {
			board[r][c] = core.Land
		}
	}
	ax, ay := cellAnchor(0, 5)
	// Inside the old 50x58 body box but outside the tightened tolerance, with
	// no neighbouring top face to claim it.
	if pos, ok := PickCell(ax+24, ay+18, &board); ok {
		t.Fatalf("tightened body hit must reject (%v), got %v", core.Pos{R: 0, C: 5}, pos)
	}
	// A point outside the top face but inside the new body box still selects
	// the cell.
	if pos, ok := PickCell(ax+21, ay+12, &board); !ok || pos != (core.Pos{R: 0, C: 5}) {
		t.Fatalf("new body tolerance should still select (0,5), got %v ok=%v", pos, ok)
	}
	// Top-face picking still wins on the cell centre.
	if pos, ok := PickCell(ax, ay, &board); !ok || pos != (core.Pos{R: 0, C: 5}) {
		t.Fatalf("top face should select (0,5), got %v ok=%v", pos, ok)
	}
}

func TestPlayerPreviewColorsContrastWithDarkBacking(t *testing.T) {
	fill, stroke := highlightStyle(HlMove)
	wantFill := alpha(colMoveBlue, 0.24)
	if fill != wantFill {
		t.Fatalf("HlMove fill = %v, want blue %v", fill, wantFill)
	}
	wantStroke := alpha(colMoveLine, 0.98)
	if stroke != wantStroke {
		t.Fatalf("HlMove stroke = %v, want blue %v (must not fall back to cream)", stroke, wantStroke)
	}
	if stroke == alpha(ColCream, 0.72) {
		t.Fatal("HlMove stroke must not use ColCream")
	}
	relLum := func(c color.NRGBA) float64 {
		lin := func(v uint8) float64 {
			f := float64(v) / 255.0
			if f <= 0.03928 {
				return f / 12.92
			}
			return math.Pow((f+0.055)/1.055, 2.4)
		}
		return 0.2126*lin(c.R) + 0.7152*lin(c.G) + 0.0722*lin(c.B)
	}
	contrast := func(a, b color.NRGBA) float64 {
		la, lb := relLum(a), relLum(b)
		if la < lb {
			la, lb = lb, la
		}
		return (la + 0.05) / (lb + 0.05)
	}
	dark := color.NRGBAModel.Convert(ColDeepDark).(color.NRGBA)
	for name, c := range map[string]color.NRGBA{
		"move line":  color.NRGBAModel.Convert(colMoveLine).(color.NRGBA),
		"hover gold": color.NRGBAModel.Convert(alpha(ColGold, 0.95)).(color.NRGBA),
		"push gold":  color.NRGBAModel.Convert(ColGold).(color.NRGBA),
		"wave aqua":  color.NRGBAModel.Convert(ColAqua).(color.NRGBA),
	} {
		if got := contrast(c, dark); got < 4.5 {
			t.Errorf("%s contrast against ColDeepDark = %.2f, want >= 4.5", name, got)
		}
	}
}

func TestIntentLeapLandingUsesFirstPathStep(t *testing.T) {
	in := core.Intent{Kind: core.IntentLeapPush, Path: []core.Pos{{R: 2, C: 3}, {R: 4, C: 5}}}
	got, ok := intentLeapLanding(in)
	if !ok || got != (core.Pos{R: 2, C: 3}) {
		t.Fatalf("leap landing must use Path[0], got %v ok=%v", got, ok)
	}
	if _, ok := intentLeapLanding(core.Intent{Kind: core.IntentLeapPush}); ok {
		t.Fatal("empty path must not report a landing")
	}
}

func TestBuildBoardUIMarksSpentPiecesWithResetTokens(t *testing.T) {
	st := core.NewBattleState()
	st.ActionsLimit = 2
	st.ResetTokens = 1
	p := st.AddPiece(core.Piece{Kind: core.PieceAnchor, Team: core.TeamPlayer, Pos: core.Pos{R: 2, C: 2}})
	st.Pieces[0].Acted = 1
	st.Pieces[0].ID = p
	host := newSandboxHost(st)
	host.panelMode = "run"
	ctrl := newBattleController(nil, host, false)
	u := ctrl.buildBoardUI(&st)
	if !u.ActedIDs[p] {
		t.Fatal("spent piece must stay marked while a reset token is available")
	}
	if u.ResetTokens != 1 {
		t.Fatalf("BoardUI should carry ResetTokens=1, got %d", u.ResetTokens)
	}
}

func TestRunIdleTipsFollowActionState(t *testing.T) {
	piece := core.Action{Type: core.ActionMove}
	end := core.Action{Type: core.ActionEndTurn}
	scroll := core.Action{Type: core.ActionScrollRaise}
	st := &core.BattleState{ActionsLimit: 2}

	if got := runIdleTips(st, []core.Action{piece, end}); len(got) == 0 || got[0] != "每子限 1 次" {
		t.Fatalf("fresh turn tip = %v", got)
	}
	st.ActionsUsed = 1
	if got := runIdleTips(st, []core.Action{piece, end}); len(got) == 0 || got[0] != "可再动 1 子" {
		t.Fatalf("second action tip = %v", got)
	}
	st.ActionsUsed = 2
	if got := runIdleTips(st, []core.Action{end}); len(got) == 0 || got[0] != "行动已用尽" {
		t.Fatalf("exhausted tip = %v", got)
	}
	st.ActionsUsed = 1
	if got := runIdleTips(st, []core.Action{end}); len(got) == 0 || got[0] != "无棋子可动" {
		t.Fatalf("no-piece-action tip = %v", got)
	}
	if got := runIdleTips(st, []core.Action{scroll, end}); len(got) == 0 || got[0] != "可用卷轴" {
		t.Fatalf("scroll-only tip = %v", got)
	}
}

func TestPieceDescriptionsFitTooltip(t *testing.T) {
	a, err := NewAssets()
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []core.PieceKind{core.PieceAnchor, core.PieceRam, core.PieceSkip, core.PieceWave} {
		p := core.Piece{Kind: kind, Team: core.TeamPlayer, Armor: 1, MaxArmor: 1}
		desc := "护盾 1/1。" + pieceDisplayDesc(p)
		lines := a.WrapText(desc, 12, 372)
		if len(lines) > 2 {
			t.Errorf("%s tooltip needs %d lines (max 2): %q", kind, len(lines), desc)
		}
		for _, ln := range lines {
			if w := a.TextWidth(ln, 12); w > 372.01 {
				t.Errorf("%s tooltip line exceeds 372px (%.1f): %q", kind, w, ln)
			}
		}
	}
}

func TestModeButtonTooltipFits(t *testing.T) {
	a, err := NewAssets()
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"ram_skip", "wave_push", "wave_pull", "wave_strike", "anchor_move", "anchor_raise", "wave_move", "wave_skill"} {
		_, desc, ok := modeButtonTooltip(id)
		if !ok || desc == "" {
			t.Fatalf("missing tooltip for %s", id)
		}
		if lines := a.WrapText(desc, 12, 372); len(lines) > 2 {
			t.Errorf("%s tooltip needs %d lines (max 2): %q", id, len(lines), desc)
		}
	}
}

func TestPreviewMoveCollapsesDetectsOriginDrop(t *testing.T) {
	st := core.NewBattleState()
	id := st.AddPiece(core.Piece{Kind: core.PieceRam, Team: core.TeamPlayer, Pos: core.Pos{R: 2, C: 2}})
	pv := &PreviewOverlay{
		Action: core.Action{Type: core.ActionMove, PieceID: id, To: core.Pos{R: 2, C: 3}},
		Events: []core.Event{{Type: core.EvtTerrainDrop, Pos: core.Pos{R: 2, C: 2}}},
	}
	if !previewMoveCollapses(pv, &st) {
		t.Fatal("move preview should report the collapsing origin")
	}
	pv.Events = []core.Event{{Type: core.EvtMoved, Pos: core.Pos{R: 2, C: 3}}}
	if previewMoveCollapses(pv, &st) {
		t.Fatal("preview without an origin drop must not report collapse")
	}
}
