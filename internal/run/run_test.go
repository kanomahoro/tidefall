package run

import (
	"testing"

	"tidefall/internal/core"
)

func TestAllEncounterTemplatesValid(t *testing.T) {
	for _, enc := range AllEncounterDefs() {
		t.Run(enc.ID, func(t *testing.T) {
			def, ok := boardDefs[enc.Board]
			if !ok {
				t.Fatalf("unknown board %s", enc.Board)
			}
			board, err := ParseBoard(def)
			if err != nil {
				t.Fatalf("parse board: %v", err)
			}
			occ := map[core.Pos]string{}
			for i, p := range enc.PlayerSpawns {
				if !p.Valid() {
					t.Fatalf("player spawn %d out of bounds: %v", i, p)
				}
				if board[p.R][p.C] == core.Water {
					t.Fatalf("player spawn %d at %v is on water", i, p)
				}
				if prev, dup := occ[p]; dup {
					t.Fatalf("player spawn %d duplicates %s at %v", i, prev, p)
				}
				occ[p] = "player"
			}
			for i, sp := range enc.Enemies {
				if !sp.Pos.Valid() {
					t.Fatalf("enemy %d %s out of bounds at %v", i, sp.Kind, sp.Pos)
				}
				if board[sp.Pos.R][sp.Pos.C] == core.Water && sp.Kind != core.PieceVortex {
					t.Fatalf("enemy %d %s at %v is on water", i, sp.Kind, sp.Pos)
				}
				if prev, dup := occ[sp.Pos]; dup {
					t.Fatalf("enemy %d %s at %v duplicates %s", i, sp.Kind, sp.Pos, prev)
				}
				occ[sp.Pos] = string(sp.Kind)
			}
			if enc.Kind == NodeBoss {
				if enc.Boss == "" {
					t.Fatal("boss encounter missing boss kind")
				}
				if enc.Board == "V" {
					for r := 2; r <= 3; r++ {
						for c := 2; c <= 3; c++ {
							if board[r][c] != core.Water {
								t.Fatalf("vortex center (%d,%d) must be Water", r, c)
							}
						}
					}
				}
			}
		})
	}
}

func TestBuildEveryEncounterAndFleet(t *testing.T) {
	save := DefaultSave()
	for _, fleet := range FleetDefs() {
		save.UnlockedFleets = append(save.UnlockedFleets, string(fleet.ID))
	}
	for _, fleet := range FleetDefs() {
		for _, enc := range AllEncounterDefs() {
			for _, tier := range []int{0, 5, 10} {
				save.AscensionUnlocked = 10
				r, err := StartRun(save, fleet.ID, tier, 12345)
				if err != nil {
					t.Fatal(err)
				}
				r.Act = enc.Act
				r.Cycle = 0
				r.Map = NewActMap(r.Seed, enc.Act, 0)
				node := &MapNode{ID: 99, Layer: 0, Type: enc.Kind, Act: enc.Act}
				bs, cfg, err := buildEncounterBattle(r, node, enc)
				if err != nil {
					t.Fatalf("fleet=%s enc=%s tier=%d: %v", fleet.ID, enc.ID, tier, err)
				}
				st := bs.State
				if st.Anchor() == nil {
					t.Fatalf("fleet=%s enc=%s: no anchor", fleet.ID, enc.ID)
				}
				if len(st.PlayerPieces()) != len(r.Roster) {
					t.Fatalf("fleet=%s enc=%s: expected %d player pieces, got %d", fleet.ID, enc.ID, len(r.Roster), len(st.PlayerPieces()))
				}
				if st.Outcome != core.Ongoing {
					t.Fatalf("fleet=%s enc=%s: battle not ongoing", fleet.ID, enc.ID)
				}
				_ = cfg
				if enc.Kind == NodeBoss && enc.Act == 3 {
					if st.TideMode != core.TideEyeSides {
						t.Fatalf("Eye battle must use side tide mode")
					}
				}
				if enc.Kind == NodeBoss && enc.Act == 2 && st.VortexAlive() == nil {
					t.Fatalf("vortex battle missing vortex")
				}
				if tier == 10 && enc.Kind == NodeBoss && enc.Act == 1 {
					p := st.PieceByID(1)
					_ = p
				}
			}
		}
	}
}

func TestRunFlowThroughAllActsAndEndless(t *testing.T) {
	save := DefaultSave()
	r, err := StartRun(save, FleetBalanced, 0, 777)
	if err != nil {
		t.Fatal(err)
	}
	steps := 0
	for r.Phase != PhaseRunVictory && steps < 200 {
		steps++
		switch r.Phase {
		case PhaseMap:
			choices := r.Choices()
			if len(choices) < 2 && r.Position != -1 {
				// Boss layer has no next choices; only happens after boss advance.
				if len(r.Map.Layers) == 0 {
					t.Fatalf("empty map")
				}
			}
			if len(choices) == 0 {
				t.Fatalf("no choices on phase map at pos=%d act=%d", r.Position, r.Act)
			}
			// Prefer service node when present to exercise harbor/shrine; otherwise first.
			pick := choices[0]
			for _, id := range choices {
				n, _ := r.Map.Node(id)
				if n.Type == NodeHarbor || n.Type == NodeShrine {
					pick = id
					break
				}
			}
			if err := r.ChooseNode(pick); err != nil {
				t.Fatalf("ChooseNode %d: %v", pick, err)
			}
		case PhaseBattle:
			// Force victory for flow testing.
			r.Battle.State.Outcome = core.Victory
			res, err := r.FinishBattle(save)
			if err != nil {
				t.Fatalf("FinishBattle: %v", err)
			}
			if res.Outcome != core.Victory || len(r.Rewards) != 3 {
				t.Fatalf("bad finish result: %+v rewards=%d", res, len(r.Rewards))
			}
		case PhaseReward:
			if err := r.ApplyRewardChoice(save, 0); err != nil {
				t.Fatalf("ApplyRewardChoice: %v", err)
			}
		case PhaseSigilAssign:
			placed := false
			for pi, rp := range r.Roster {
				for _, slot := range SigilSlotsFor(rp) {
					if r.CanAssignSigil(pi, slot, r.PendingSigil) {
						if err := r.AssignSigil(save, pi, slot); err != nil {
							t.Fatalf("AssignSigil: %v", err)
						}
						placed = true
						break
					}
				}
				if placed {
					break
				}
			}
			if !placed {
				t.Fatalf("pending sigil %s has no legal slot", r.PendingSigil)
			}
		case PhaseHarbor, PhaseShrine:
			picked := false
			for i, opt := range r.Services {
				if opt.Enabled {
					if err := r.ApplyServiceChoice(save, i); err != nil {
						t.Fatalf("ApplyServiceChoice %d: %v", i, err)
					}
					picked = true
					break
				}
			}
			if !picked {
				t.Fatalf("no enabled service option at %s", r.Phase)
			}
		default:
			t.Fatalf("unexpected phase %s", r.Phase)
		}
	}
	if r.Phase != PhaseRunVictory {
		t.Fatalf("expected run victory, got %s after %d steps", r.Phase, steps)
	}
	if r.Act != 3 || r.Cycle != 0 || r.Endless {
		t.Fatalf("unexpected victory position act=%d cycle=%d endless=%v", r.Act, r.Cycle, r.Endless)
	}
	if r.BattlesWon != 12 {
		t.Fatalf("expected 12 battles won (4 per act), got %d", r.BattlesWon)
	}
	if save.TotalWins != 1 || save.Shells <= 0 {
		t.Fatalf("expected win banked, save=%+v", save)
	}
	bankedAfterMain := save.Shells
	if err := r.EnterEndless(); err != nil {
		t.Fatalf("EnterEndless: %v", err)
	}
	if !r.Endless || r.Cycle != 1 || r.Act != 1 || r.Phase != PhaseMap {
		t.Fatalf("bad endless start: endless=%v cycle=%d act=%d phase=%s", r.Endless, r.Cycle, r.Act, r.Phase)
	}
	if save.Shells != bankedAfterMain {
		t.Fatalf("entering endless must not bank new shells yet")
	}
}

func TestScrollConsumptionPersistsAndUndoes(t *testing.T) {
	save := DefaultSave()
	r, err := StartRun(save, FleetBalanced, 0, 24680)
	if err != nil {
		t.Fatal(err)
	}
	r.Scrolls = []core.ScrollID{core.ScrollRaise, core.ScrollEbb}
	if err := r.ChooseNode(r.Choices()[0]); err != nil {
		t.Fatal(err)
	}
	var raise *core.Action
	for _, a := range r.LegalActions() {
		if a.Type == core.ActionScrollRaise {
			cp := a
			raise = &cp
			break
		}
	}
	if raise == nil {
		t.Fatal("expected a legal Raise scroll action on an island board")
	}
	if _, err := r.ApplyAction(*raise); err != nil {
		t.Fatal(err)
	}
	if len(r.Scrolls) != 1 || r.Scrolls[0] != core.ScrollEbb || len(r.Battle.State.Scrolls) != 1 {
		t.Fatalf("scroll consumption must sync to RunState: run=%v battle=%v", r.Scrolls, r.Battle.State.Scrolls)
	}
	store := NewStore(t.TempDir())
	if err := store.SaveRun(r); err != nil {
		t.Fatal(err)
	}
	loaded, ok, err := store.LoadRun()
	if err != nil || !ok {
		t.Fatalf("LoadRun failed: ok=%v err=%v", ok, err)
	}
	if len(loaded.Scrolls) != 1 || len(loaded.Battle.State.Scrolls) != 1 {
		t.Fatalf("remaining scrolls should survive reload, run=%v battle=%v", loaded.Scrolls, loaded.Battle.State.Scrolls)
	}
	if !loaded.Undo() {
		t.Fatal("scroll use should be undoable")
	}
	if len(loaded.Scrolls) != 2 || len(loaded.Battle.State.Scrolls) != 2 {
		t.Fatalf("undo must restore the consumed scroll, run=%v battle=%v", loaded.Scrolls, loaded.Battle.State.Scrolls)
	}
	// Re-use, finish the battle and enter the next node: the consumed scroll must
	// not reappear in the next battle.
	if _, err := loaded.ApplyAction(*raise); err != nil {
		t.Fatal(err)
	}
	loaded.Battle.State.Outcome = core.Victory
	if _, err := loaded.FinishBattle(save); err != nil {
		t.Fatal(err)
	}
	if err := loaded.SkipReward(save); err != nil {
		t.Fatal(err)
	}
	if err := loaded.ChooseNode(loaded.Choices()[0]); err != nil {
		t.Fatal(err)
	}
	if loaded.Phase != PhaseHarbor && loaded.Phase != PhaseShrine {
		t.Fatalf("expected service phase at layer 1, got %s", loaded.Phase)
	}
	for i, opt := range loaded.Services {
		if opt.Enabled && opt.Kind != ServiceSigil {
			if err := loaded.ApplyServiceChoice(save, i); err != nil {
				t.Fatal(err)
			}
			break
		}
	}
	if err := loaded.ChooseNode(loaded.Choices()[0]); err != nil {
		t.Fatal(err)
	}
	if loaded.Battle == nil {
		t.Fatalf("expected battle at layer 2, phase=%s", loaded.Phase)
	}
	if len(loaded.Scrolls) != 1 || len(loaded.Battle.State.Scrolls) != 1 {
		t.Fatalf("consumed scroll reappeared in the next battle: run=%v battle=%v", loaded.Scrolls, loaded.Battle.State.Scrolls)
	}
}

func TestA10GivesVortexArmor(t *testing.T) {
	save := DefaultSave()
	save.AscensionUnlocked = 10
	r, err := StartRun(save, FleetBalanced, 10, 99)
	if err != nil {
		t.Fatal(err)
	}
	r.Act = 2
	bs, _, err := BuildEncounterBattle(r, &MapNode{ID: 0, Layer: 4, Type: NodeBoss, Act: 2})
	if err != nil {
		t.Fatal(err)
	}
	v := bs.State.VortexAlive()
	if v == nil || v.Armor != 1 || v.MaxArmor != 1 {
		t.Fatalf("A10 should grant Vortex 1 Armor, got %+v", v)
	}
	if v.HP != 6 || v.MaxHP != 6 {
		t.Fatalf("A5+A10 should give Vortex HP 6, got %d/%d", v.HP, v.MaxHP)
	}
}

func TestDefeatBanksShells(t *testing.T) {
	save := DefaultSave()
	save.Shells = 5
	r, err := StartRun(save, FleetBalanced, 0, 99)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.ChooseNode(r.Choices()[0]); err != nil {
		t.Fatal(err)
	}
	r.Shells = 42
	r.Battle.State.Outcome = core.Defeat
	r.Battle.State.LossReason = "锚卫阵亡"
	res, err := r.FinishBattle(save)
	if err != nil {
		t.Fatal(err)
	}
	if res.Outcome != core.Defeat || !res.BankedToSave || res.ShellsBanked != 42 {
		t.Fatalf("bad defeat result: %+v", res)
	}
	if save.Shells != 47 || r.Shells != 0 {
		t.Fatalf("shells should be banked on defeat, save=%d run=%d", save.Shells, r.Shells)
	}
	if r.Phase != PhaseDefeat {
		t.Fatalf("phase should be defeat, got %s", r.Phase)
	}
}

func TestMapStructureFiveLayers(t *testing.T) {
	m := NewActMap(123, 1, 0)
	if len(m.Layers) != 5 {
		t.Fatalf("expected 5 layers, got %d", len(m.Layers))
	}
	want := []int{3, 2, 3, 3, 1}
	for i, w := range want {
		if len(m.Layers[i]) != w {
			t.Fatalf("layer %d expected %d nodes, got %d", i, w, len(m.Layers[i]))
		}
	}
	counts := map[NodeType]int{}
	for _, n := range m.Nodes {
		counts[n.Type]++
	}
	if counts[NodeBattle] != 6 || counts[NodeElite] != 3 || counts[NodeHarbor] != 1 || counts[NodeShrine] != 1 || counts[NodeBoss] != 1 {
		t.Fatalf("unexpected node counts: %+v", counts)
	}
	for _, n := range m.Nodes {
		if n.Layer < 4 && len(n.Next) == 0 {
			t.Fatalf("node %d on layer %d has no next", n.ID, n.Layer)
		}
	}
}
