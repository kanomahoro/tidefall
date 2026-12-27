package game

import (
	"strings"
	"testing"
	"unicode/utf8"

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
