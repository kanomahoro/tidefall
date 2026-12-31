package game

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"unicode/utf8"

	"tidefall/internal/core"
	"tidefall/internal/relic"
	"tidefall/internal/run"
)

func TestEllipsizeLastRuneKeepsValidUTF8(t *testing.T) {
	in := "每日残局测试文本"
	got := ellipsizeLastRune(in)
	if !utf8.ValidString(got) {
		t.Fatalf("ellipsized text is not valid UTF-8: %q", got)
	}
	if !strings.HasSuffix(got, "…") {
		t.Fatalf("expected ellipsis suffix, got %q", got)
	}
	if want := string([]rune(in)[:len([]rune(in))-1]) + "…"; got != want {
		t.Fatalf("unexpected truncation: got %q want %q", got, want)
	}
	if ellipsizeLastRune("单") != "…" {
		t.Fatalf("single-rune line should become ellipsis")
	}
}

func TestMainMenuContinueShowsHullAndDailyCheck(t *testing.T) {
	save := run.DefaultSave()
	save.ClearedDaily = []string{"20261227"}
	r, err := run.StartRun(save, run.FleetBalanced, 0, 12345)
	if err != nil {
		t.Fatal(err)
	}
	r.Hull = 3
	g := &Game{save: save, run: r, hasRun: true, dateFlag: "20261227"}
	s := newMainMenuScene(g)
	var cont, daily *menuItem
	for i := range s.items {
		switch s.items[i].label {
		case "继续航程":
			cont = &s.items[i]
		case "每日残局":
			daily = &s.items[i]
		}
	}
	if cont == nil {
		t.Fatal("continue item missing when a run is loaded")
	}
	if !cont.accent || !strings.Contains(cont.sub, "船壳 3/5") {
		t.Fatalf("continue item must highlight and show Hull, got %+v", cont)
	}
	if daily == nil || !daily.done || !strings.Contains(daily.sub, "20261227") {
		t.Fatalf("cleared daily item should show date and done mark, got %+v", daily)
	}
}

func TestSnapTextOrigin(t *testing.T) {
	cases := []struct {
		name         string
		x, y, w      float64
		align        int
		wantX, wantY float64
	}{
		{"left rounds", 10.4, 20.6, 42, 0, 10, 21},
		{"center rounds half up", 320, 334, 41, 1, 300, 334},
		{"right rounds", 100.2, 10.5, 33, 2, 67, 11},
	}
	for _, tc := range cases {
		x, y := snapTextOrigin(tc.x, tc.y, tc.w, tc.align)
		if x != tc.wantX || y != tc.wantY {
			t.Errorf("%s: got (%.1f, %.1f), want (%.1f, %.1f)", tc.name, x, y, tc.wantX, tc.wantY)
		}
		if x != math.Trunc(x) || y != math.Trunc(y) {
			t.Errorf("%s: origin is not integer: (%.2f, %.2f)", tc.name, x, y)
		}
	}
}

func TestRightPanelCopyFits(t *testing.T) {
	a, err := NewAssets()
	if err != nil {
		t.Fatal(err)
	}
	const maxW = 82.0
	check := func(label string, lines []string, maxLines int) {
		if len(lines) == 0 || len(lines) > maxLines {
			t.Errorf("%s: got %d lines, want 1..%d", label, len(lines), maxLines)
		}
		for _, ln := range lines {
			if ln == "" {
				t.Errorf("%s: empty line", label)
				continue
			}
			if w := a.TextWidth(ln, 12); w > maxW+0.01 {
				t.Errorf("%s: %q is %.1fpx wide, max %.1f", label, ln, w, maxW)
			}
		}
	}
	for _, lines := range [][]string{
		{"每子限 1 次", "点棋子行动", "行动后可结束"},
		{"可再动 1 子", "或按 Space", "结束回合"},
		{"无棋子可动", "或按 Space", "结束回合"},
		{"行动已用尽", "按 Space", "结束回合"},
		{"可用卷轴", "或按 Space", "结束回合"},
		{"最多 2 步", "让 ★ 落水"},
	} {
		check("tip", lines, 5)
	}
	for mode := ModePiece; mode <= ModeScrollQuake; mode++ {
		for _, kind := range []core.PieceKind{core.PieceAnchor, core.PieceWave, core.PieceRam, core.PieceSkip} {
			for _, flags := range [][2]bool{{false, false}, {true, false}, {false, true}} {
				lines := modeLinesFor(mode, kind, flags[0], flags[1])
				if mode != ModePiece && lines == nil {
					t.Fatalf("mode %d has no copy", mode)
				}
				check(fmt.Sprintf("mode/%d/kind/%v/%v", mode, kind, flags), lines, 2)
				if mode != ModePiece {
					break
				}
			}
		}
	}
}

func TestFleetDescriptionsFitCards(t *testing.T) {
	a, err := NewAssets()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range run.FleetDefs() {
		lines := a.WrapText(f.Desc, 12, 128)
		if len(lines) > 4 {
			t.Errorf("%s: %d wrapped lines, want <=4", f.Name, len(lines))
		}
		for _, ln := range lines {
			if w := a.TextWidth(ln, 12); w > 128.01 {
				t.Errorf("%s: %q is %.1fpx wide, max 128", f.Name, ln, w)
			}
		}
	}
}

func TestRewardCardCopyFits(t *testing.T) {
	a, err := NewAssets()
	if err != nil {
		t.Fatal(err)
	}
	check := func(label, desc string) {
		lines := a.WrapText(desc, 12, 156)
		if len(lines) > 4 {
			t.Errorf("%s: %d desc lines, want <=4 (%q)", label, len(lines), desc)
		}
	}
	for _, d := range relic.RelicDefs() {
		if w := a.TextWidth(d.Name, 12); w > 156.01 {
			t.Errorf("relic name %q is %.1fpx wide", d.Name, w)
		}
		check("relic/"+d.Name, d.Desc)
	}
	for _, d := range relic.SigilDefs() {
		check("sigil/"+d.Name, d.Desc+"领取后选择棋子镶嵌。")
	}
}

func TestBattlePanelCopyFits(t *testing.T) {
	a, err := NewAssets()
	if err != nil {
		t.Fatal(err)
	}
	// Full-width left-rail hint lines start at x=10 in a 148px panel and keep
	// at least a 10px right margin (max 128px).
	for _, s := range []string{
		"点卷轴施放，不占行动",
		"潮汐术卷轴",
		"残局不携带卷轴/遗物",
		"1-4 选子 · 悬停预览",
		"※ 本回合结束涨潮！",
		"含 12 个行动重置",
		"涨潮将吞没蓝框地块",
	} {
		if w := a.TextWidth(s, 12); w > 128.01 {
			t.Errorf("left rail %q is %.1fpx wide, max 128", s, w)
		}
	}
	// Right-rail fixed hint list must stay inside the 92px column.
	for _, s := range []string{
		"1-4 选子", "Z/右键 撤销", "Tab 切换模式", "Esc 取消/暂停",
		"点高亮格行动", "Space 结束", "Esc 取消/退出",
		"每子限 1 次", "点棋子行动", "行动后可结束", "可再动 1 子",
		"行动已用尽", "按 Space", "结束回合", "最多 2 步", "让 ★ 落水",
	} {
		if w := a.TextWidth(s, 12); w > 82.01 {
			t.Errorf("right rail hint %q is %.1fpx wide, max 82", s, w)
		}
	}
	// Daily/tutorial left-rail panel copy (x=14, panel right edge 140).
	for _, s := range []string{
		"★ 藤壶炮手", "★ 藤壶炮手 · 盾2", "步数用尽前让它落水，", "历史日期 ←/→",
		"标星目标落水即通关", "按上方提示", "完成本关。",
	} {
		if w := a.TextWidth(s, 12); w > 126.01 {
			t.Errorf("simple left rail %q is %.1fpx wide, max 126", s, w)
		}
	}
	if w := 66 + a.TextWidth("已用 0/2 步", 12); w > 140.01 {
		t.Errorf("actions used label ends at %.1f, panel right edge 140", w)
	}
}

func TestServiceCopyFitsCards(t *testing.T) {
	a, err := NewAssets()
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range relic.SigilDefs() {
		desc := d.Desc + "（需选棋子与槽位）"
		if titleW := a.TextWidth("镶嵌刻印 · "+d.Name, 12); titleW > 220.01 {
			t.Errorf("sigil title %q is %.1fpx wide", d.Name, titleW)
		}
		lines := a.WrapText(desc, 12, 216)
		if len(lines) > 3 {
			t.Errorf("sigil service %s: %d desc lines, want <=3", d.Name, len(lines))
		}
	}
	for _, d := range relic.ScrollDefs() {
		desc := d.Desc + "（当前携带 0/2，不占行动次数）"
		lines := a.WrapText(desc, 12, 216)
		if len(lines) > 4 {
			t.Errorf("scroll service %s: %d desc lines, want <=4", d.Name, len(lines))
		}
	}
	for _, d := range relic.RelicDefs() {
		if !relic.IsCurse(d.ID) {
			continue
		}
		if titleW := a.TextWidth("献祭 1 点船壳 · "+d.Name, 12); titleW > 220.01 {
			t.Errorf("curse title %q is %.1fpx wide", d.Name, titleW)
		}
		desc := d.Desc + "（Hull -1，换取此诅咒遗物）"
		lines := a.WrapText(desc, 12, 216)
		if len(lines) > 4 {
			t.Errorf("curse service %s: %d desc lines, want <=4", d.Name, len(lines))
		}
	}
}

func TestMainMenuExitRequestsQuit(t *testing.T) {
	store := run.NewStore(t.TempDir())
	g := &Game{store: store, save: run.DefaultSave(), dateFlag: "20261227"}
	s := newMainMenuScene(g)
	for i := range s.items {
		if s.items[i].label == "退出" {
			s.items[i].action()
			if !g.quitRequested {
				t.Fatal("exit action must request a graceful quit")
			}
			return
		}
	}
	t.Fatal("exit menu item missing")
}
