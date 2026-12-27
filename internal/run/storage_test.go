package run

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tidefall/internal/core"
)

func TestSaveRunRoundTripAndUndo(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir)
	save := DefaultSave()
	r, err := StartRun(save, FleetBalanced, 0, 4242)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.ChooseNode(r.Choices()[0]); err != nil {
		t.Fatal(err)
	}
	// Apply one legal real action to create an undo snapshot and action log.
	acts := r.LegalActions()
	var move *core.Action
	for i := range acts {
		if acts[i].Type == core.ActionMove && acts[i].PieceID != 0 && acts[i].TargetID == 0 {
			move = &acts[i]
			break
		}
	}
	if move == nil {
		t.Fatal("no move action found")
	}
	if _, err := r.ApplyAction(*move); err != nil {
		t.Fatalf("apply move: %v", err)
	}
	if len(r.Battle.Undo) != 1 || len(r.Battle.ActionLog) != 1 {
		t.Fatalf("expected undo+log after move, got undo=%d log=%d", len(r.Battle.Undo), len(r.Battle.ActionLog))
	}
	if err := store.SaveRun(r); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(store.RunPath() + ".tmp"); !os.IsNotExist(err) {
		t.Fatalf(".tmp file should be cleaned up after atomic rename")
	}
	loaded, ok, err := store.LoadRun()
	if err != nil || !ok || loaded == nil {
		t.Fatalf("LoadRun failed: ok=%v err=%v", ok, err)
	}
	if loaded.Phase != PhaseBattle || loaded.Battle == nil || loaded.Position != r.Position {
		t.Fatalf("loaded run mismatch: %+v", loaded)
	}
	if len(loaded.Battle.Undo) != 1 || len(loaded.Battle.ActionLog) != 1 {
		t.Fatalf("undo/log not persisted: %+v", loaded.Battle)
	}
	// Rules must be rebuilt after load and Undo must work.
	if len(loaded.LegalActions()) == 0 {
		t.Fatal("loaded battle has no legal actions")
	}
	if !loaded.Undo() {
		t.Fatal("loaded battle should be undoable")
	}
	if len(loaded.Battle.ActionLog) != 0 {
		t.Fatalf("undo should pop action log, got %d", len(loaded.Battle.ActionLog))
	}
	if loaded.Battle.State.ActionsUsed != 0 {
		t.Fatalf("undo should restore actions used, got %d", loaded.Battle.State.ActionsUsed)
	}
}

func TestSaveLoadAndCorruptionBackups(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir)
	// Missing files -> default save, no run.
	s, err := store.LoadSave()
	if err != nil || s.Shells != 0 || len(s.UnlockedFleets) != 1 || s.UnlockedFleets[0] != string(FleetBalanced) {
		t.Fatalf("unexpected default save: %+v err=%v", s, err)
	}
	if r, ok, err := store.LoadRun(); err != nil || ok || r != nil {
		t.Fatalf("missing run should load as none: %v %v %v", r, ok, err)
	}
	// Round-trip save with custom values.
	s.Shells = 123
	s.AscensionUnlocked = 2
	s.MarkDailyCleared("20261227")
	if err := store.SaveSave(s); err != nil {
		t.Fatal(err)
	}
	s2, err := store.LoadSave()
	if err != nil || s2.Shells != 123 || s2.AscensionUnlocked != 2 || !s2.HasDailyCleared("20261227") {
		t.Fatalf("save roundtrip failed: %+v err=%v", s2, err)
	}
	// Corrupt save -> backup + pristine default.
	if err := os.WriteFile(store.SavePath(), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	s3, err := store.LoadSave()
	if err != nil {
		t.Fatal(err)
	}
	if s3.Shells != 0 || s3.AscensionUnlocked != 0 || len(s3.ClearedDaily) != 0 {
		t.Fatalf("corrupt save should reset to default, got %+v", s3)
	}
	matches, _ := filepath.Glob(store.SavePath() + ".corrupt-*")
	if len(matches) != 1 {
		t.Fatalf("expected one corrupt save backup, got %v", matches)
	}
	// Corrupt run -> backup + no run.
	if err := os.WriteFile(store.RunPath(), []byte(`{"version":1,"seed":0}`), 0o600); err != nil {
		t.Fatal(err)
	}
	r, ok, err := store.LoadRun()
	if err != nil || ok || r != nil {
		t.Fatalf("corrupt run should be dropped: %v %v %v", r, ok, err)
	}
	matches, _ = filepath.Glob(store.RunPath() + ".corrupt-*")
	if len(matches) != 1 {
		t.Fatalf("expected one corrupt run backup, got %v", matches)
	}
	// Unknown future save version -> backed up and defaulted.
	if err := os.WriteFile(store.SavePath(), []byte(`{"version":99,"shells":500}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s4, err := store.LoadSave()
	if err != nil || s4.Shells != 0 {
		t.Fatalf("future save should be reset, got %+v err=%v", s4, err)
	}
}

func TestSaveVolumeZeroRoundTripAndMissingDefaults(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir)
	s := DefaultSave()
	s.Shells = 9
	s.Settings = Settings{BGMVolume: 0, SFXVolume: 0, Muted: true}
	if err := store.SaveSave(s); err != nil {
		t.Fatal(err)
	}
	got, err := store.LoadSave()
	if err != nil {
		t.Fatal(err)
	}
	if got.Settings.BGMVolume != 0 || got.Settings.SFXVolume != 0 || !got.Settings.Muted {
		t.Fatalf("explicit 0%% volumes must survive reload, got %+v", got.Settings)
	}
	// Older partial save without settings keeps the default volumes.
	if err := os.WriteFile(store.SavePath(), []byte(`{"version":1,"shells":7}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err = store.LoadSave()
	if err != nil {
		t.Fatal(err)
	}
	if got.Shells != 7 || got.Settings.BGMVolume != 0.55 || got.Settings.SFXVolume != 0.80 {
		t.Fatalf("missing settings should use defaults, got shells=%d settings=%+v", got.Shells, got.Settings)
	}
	// Partial settings object: present zero overrides default, absent fields stay default.
	if err := os.WriteFile(store.SavePath(), []byte(`{"version":1,"shells":3,"settings":{"bgm_volume":0}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err = store.LoadSave()
	if err != nil {
		t.Fatal(err)
	}
	if got.Settings.BGMVolume != 0 || got.Settings.SFXVolume != 0.80 {
		t.Fatalf("partial settings merge failed: %+v", got.Settings)
	}
}

func TestFinishedBattleRunCanBeReloaded(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir)
	save := DefaultSave()
	r, err := StartRun(save, FleetBalanced, 0, 7)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.ChooseNode(r.Choices()[0]); err != nil {
		t.Fatal(err)
	}
	// Simulate the app closing during the final victory animation: the battle
	// outcome is already persisted while the run is still in PhaseBattle.
	r.Battle.State.Outcome = core.Victory
	if err := store.SaveRun(r); err != nil {
		t.Fatal(err)
	}
	loaded, ok, err := store.LoadRun()
	if err != nil || !ok || loaded == nil {
		t.Fatalf("finished battle run should load for startup resolution: ok=%v err=%v", ok, err)
	}
	if loaded.Phase != PhaseBattle || loaded.Battle.State.Outcome != core.Victory {
		t.Fatalf("loaded state lost outcome/phase: %+v", loaded)
	}
	res, err := loaded.FinishBattle(save)
	if err != nil || res.Outcome != core.Victory || loaded.Phase != PhaseReward {
		t.Fatalf("FinishBattle after reload failed: res=%+v err=%v phase=%s", res, err, loaded.Phase)
	}
}

func TestUnlocksAndCosts(t *testing.T) {
	s := DefaultSave()
	if err := s.UnlockFleet(FleetBreaker); err == nil {
		t.Fatal("unlock without shells should fail")
	}
	s.Shells = 100
	if err := s.UnlockFleet(FleetBreaker); err != nil {
		t.Fatalf("unlock breaker: %v", err)
	}
	if s.Shells != 20 || !s.HasFleet(FleetBreaker) {
		t.Fatalf("unexpected shells/fleet state: %d %+v", s.Shells, s.UnlockedFleets)
	}
	if err := s.UnlockFleet(FleetBreaker); err == nil {
		t.Fatal("double unlock should fail")
	}
	s.Shells = 5000
	total := 0
	for next := 1; next <= 10; next++ {
		if err := s.UnlockNextAscension(); err != nil {
			t.Fatalf("unlock ascension %d: %v", next, err)
		}
		total += AscensionCost(next)
	}
	if s.AscensionUnlocked != 10 || s.Shells != 5000-total {
		t.Fatalf("unexpected ascension state: unlocked=%d shells=%d total=%d", s.AscensionUnlocked, s.Shells, total)
	}
	if err := s.UnlockNextAscension(); err == nil {
		t.Fatal("unlocking beyond A10 should fail")
	}
	// Daily cleared only first time.
	if !s.MarkDailyCleared("20260101") {
		t.Fatal("first daily clear should return true")
	}
	if s.MarkDailyCleared("20260101") {
		t.Fatal("second daily clear should return false")
	}
}

func TestRewardFallbacksWhenRelicPoolDepleted(t *testing.T) {
	save := DefaultSave()
	r, err := StartRun(save, FleetBalanced, 0, 11)
	if err != nil {
		t.Fatal(err)
	}
	r.Relics = append(r.Relics, StandardRelicsPool()...)
	// Also take every assignable sigil across roster pieces so regular sigil fallback triggers.
	bossNode := &MapNode{ID: 5, Layer: 4, Type: NodeBoss, Act: 1}
	r.Map = NewActMap(r.Seed, 1, 0)
	r.Position = 5
	elite := r.GenerateRewards(&MapNode{ID: 3, Layer: 3, Type: NodeElite})
	if len(elite) != 3 {
		t.Fatalf("expected 3 fallback cards, got %d", len(elite))
	}
	for _, o := range elite {
		if o.Kind != RewardShells && o.Kind != RewardHeal {
			t.Fatalf("elite fallback option should be hull/shells, got %+v", o)
		}
	}
	// At full hull the fallback must be shells, never a wasted heal card.
	r.Hull = r.HullMax
	elite = r.GenerateRewards(&MapNode{ID: 3, Layer: 3, Type: NodeElite})
	for _, o := range elite {
		if o.Kind != RewardShells {
			t.Fatalf("full-hull fallback should be shells, got %+v", o)
		}
	}
	regular := r.GenerateRewards(&MapNode{ID: 0, Layer: 0, Type: NodeBattle})
	if len(regular) != 3 {
		t.Fatalf("regular rewards should always have 3 cards, got %d", len(regular))
	}
	if regular[0].Kind != RewardShells || regular[1].Kind != RewardShells {
		t.Fatalf("regular relic slots should fall back to shells, got %+v", regular)
	}
	if regular[2].Kind != RewardSigil {
		t.Fatalf("regular third slot should remain an assignable sigil, got %+v", regular[2])
	}
	// With no roster at all, even the sigil slot must fall back.
	r.Roster = nil
	regular = r.GenerateRewards(&MapNode{ID: 0, Layer: 0, Type: NodeBattle})
	for _, o := range regular {
		if o.Kind != RewardShells {
			t.Fatalf("empty roster should yield all shells fallback, got %+v", o)
		}
	}
	_ = bossNode
}

// StandardRelicsPool is a test helper exposing the standard relic pool.
func StandardRelicsPool() []core.RelicID { return append([]core.RelicID(nil), core.AllRelics...) }

func TestCancelSigilAssignmentRestoresPhase(t *testing.T) {
	save := DefaultSave()
	r, _ := StartRun(save, FleetBalanced, 0, 2)
	r.Phase = PhaseReward
	r.Rewards = []RewardOption{{Kind: RewardSigil, SigilID: core.SigilSwift, Title: "x"}}
	if err := r.ApplyRewardChoice(save, 0); err != nil {
		t.Fatal(err)
	}
	if r.Phase != PhaseSigilAssign || r.PendingSigil != core.SigilSwift {
		t.Fatalf("expected sigil assignment phase, got %s pending=%s", r.Phase, r.PendingSigil)
	}
	if err := r.CancelSigilAssignment(); err != nil {
		t.Fatal(err)
	}
	if r.Phase != PhaseReward || r.PendingSigil != "" || len(r.Rewards) != 1 {
		t.Fatalf("cancel should return to reward without losing it: phase=%s pending=%q rewards=%d", r.Phase, r.PendingSigil, len(r.Rewards))
	}
}

func TestAscensionAndEndlessScaling(t *testing.T) {
	if m := Ascension(0); m.StartHull != 5 || m.HarborHeal != 2 || m.FirstTideRound != 3 || m.BossHP != 0 || m.EnemyPush != 0 {
		t.Fatalf("bad A0 mods: %+v", m)
	}
	if m := Ascension(4); m.FirstTideRound != 2 || m.ExtraCannon != 1 || m.HarborHeal != 1 {
		t.Fatalf("bad A4 mods: %+v", m)
	}
	if m := Ascension(10); m.StartHull != 4 || m.BossHP != 2 || m.AllEnemyArmor != 1 || m.NonBossArmor != 1 || m.ShellPercent != 75 || m.EnemyPush != 1 || m.EliteArmor != 1 {
		t.Fatalf("bad A10 mods: %+v", m)
	}
	if e := Endless(2); e.NonBossArmor != 2 || e.BossHP != 2 || e.PushBonus != 1 || e.ShellPercent != 150 {
		t.Fatalf("bad endless 2: %+v", e)
	}
	// A7 start hull: run starts at 4/5.
	save := DefaultSave()
	save.AscensionUnlocked = 7
	r, err := StartRun(save, FleetBalanced, 7, 1)
	if err != nil {
		t.Fatal(err)
	}
	if r.Hull != 4 || r.HullMax != 5 {
		t.Fatalf("A7 should start at 4/5 hull, got %d/%d", r.Hull, r.HullMax)
	}
	if err := r.ChooseNode(r.Choices()[0]); err != nil {
		t.Fatal(err)
	}
	if r.Battle.State.NextTideRound != 2 {
		t.Fatalf("A4+ first tide should be at round 2, got %d", r.Battle.State.NextTideRound)
	}
	// A3 extra cannon: count enemy cannons vs encounter template.
	tmpl := EncounterFor(r, r.CurrentNode())
	wantCannons := 1
	for _, sp := range tmpl.Enemies {
		if sp.Kind == core.PieceCannon {
			wantCannons++
		}
	}
	if tmpl.Kind == NodeBoss {
		wantCannons = 0
		for _, sp := range tmpl.Enemies {
			if sp.Kind == core.PieceCannon {
				wantCannons++
			}
		}
	} else {
		wantCannons = 1
		for _, sp := range tmpl.Enemies {
			if sp.Kind == core.PieceCannon {
				wantCannons++
			}
		}
	}
	got := 0
	for _, p := range r.Battle.State.Pieces {
		if p.Kind == core.PieceCannon && p.Team == core.TeamEnemy {
			got++
		}
	}
	if got != wantCannons {
		t.Fatalf("A3+ cannon count mismatch: got %d want %d (enc=%s)", got, wantCannons, tmpl.ID)
	}
	// Ship ordering check for titles.
	if !strings.Contains(ActNameWithCycle(1, 2), "无尽") {
		t.Fatalf("endless act title missing marker: %s", ActNameWithCycle(1, 2))
	}
}
