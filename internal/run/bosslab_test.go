//go:build bosslab

package run

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"tidefall/internal/core"
	"tidefall/internal/relic"
)

// TestBossLab is an opt-in verification harness (build tag "bosslab") that drives
// full runs with a deterministic heuristic/search player. It is intentionally
// excluded from normal `go test ./...` so the shipping test suite stays fast.
func TestBossLab(t *testing.T) {
	seeds := labEnvInt("BOSS_LAB_SEEDS", 5)
	seedBase := labEnvInt("BOSS_LAB_SEED_BASE", 1000)
	ascList := labEnvIntList("BOSS_LAB_ASC", []int{0})
	fleetList := labEnvStringList("BOSS_LAB_FLEETS", labAllFleetIDs())
	profileList := labEnvStringList("BOSS_LAB_PROFILES", []string{"steady"})
	workers := labEnvInt("BOSS_LAB_WORKERS", runtime.NumCPU())
	outPath := os.Getenv("BOSS_LAB_OUT")

	params := labParams{
		Beam: labEnvInt("BOSS_LAB_BEAM", 12), Mid: labEnvInt("BOSS_LAB_MID", 10),
		Branch: labEnvInt("BOSS_LAB_BRANCH", 5), MaxTurns: labEnvInt("BOSS_LAB_MAX_TURNS", 24),
	}
	strong := labParams{
		Beam: labEnvInt("BOSS_LAB_STRONG_BEAM", 48), Mid: labEnvInt("BOSS_LAB_STRONG_MID", 24),
		Branch: labEnvInt("BOSS_LAB_STRONG_BRANCH", 10), MaxTurns: labEnvInt("BOSS_LAB_STRONG_MAX_TURNS", 48),
	}
	profiles := map[string]labProfile{
		"steady": {Name: "steady"},
		"bold":   {Name: "bold", PreferElite: true},
		"scroll": {Name: "scroll", PreferScroll: true},
	}

	type job struct {
		profile labProfile
		fleet   FleetID
		asc     int
		seed    int64
	}
	var jobs []job
	for _, pn := range profileList {
		p, ok := profiles[pn]
		if !ok {
			t.Fatalf("unknown profile %q", pn)
		}
		for _, fs := range fleetList {
			fleet, ok := LookupFleet(FleetID(fs))
			if !ok {
				t.Fatalf("unknown fleet %q", fs)
			}
			for _, asc := range ascList {
				if asc < 0 || asc > 10 {
					t.Fatalf("asc out of range: %d", asc)
				}
				for i := 0; i < seeds; i++ {
					jobs = append(jobs, job{profile: p, fleet: fleet.ID, asc: asc, seed: int64(seedBase + i*97 + asc*100003)})
				}
			}
		}
	}

	started := time.Now()
	results := make([]labRunRecord, len(jobs))
	var next int
	var mu sync.Mutex
	var wg sync.WaitGroup
	if workers < 1 {
		workers = 1
	}
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				mu.Lock()
				i := next
				next++
				mu.Unlock()
				if i >= len(jobs) {
					return
				}
				j := jobs[i]
				results[i] = labRunOne(j.profile, j.fleet, j.asc, j.seed, params, strong)
			}
		}()
	}
	wg.Wait()
	elapsed := time.Since(started)

	if outPath != "" {
		b, err := json.MarshalIndent(map[string]any{
			"elapsed_ms": elapsed.Milliseconds(),
			"params":     params,
			"strong":     strong,
			"runs":       results,
		}, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(outPath, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	labPrintSummary(t, results, elapsed)
}

type labParams struct {
	Beam     int
	Mid      int
	Branch   int
	MaxTurns int
}

type labProfile struct {
	Name         string
	PreferElite  bool
	PreferScroll bool
}

type labBossRecord struct {
	Fleet         string            `json:"fleet"`
	Profile       string            `json:"profile"`
	Ascension     int               `json:"ascension"`
	Seed          int64             `json:"seed"`
	Act           int               `json:"act"`
	Boss          string            `json:"boss"`
	Encounter     string            `json:"encounter"`
	Outcome       string            `json:"outcome"`
	Won           bool              `json:"won"`
	Rounds        int               `json:"rounds"`
	EntryHull     int               `json:"entry_hull"`
	ExitHull      int               `json:"exit_hull"`
	HullLost      int               `json:"hull_lost"`
	HullAfterBoss int               `json:"hull_after_boss"`
	EntryPieces   int               `json:"entry_pieces"`
	ExitPieces    int               `json:"exit_pieces"`
	PiecesLost    int               `json:"pieces_lost"`
	EntryScrolls  int               `json:"entry_scrolls"`
	ScrollsUsed   int               `json:"scrolls_used"`
	EntryRelics   int               `json:"entry_relics"`
	EntrySigils   int               `json:"entry_sigils"`
	Relics        []string          `json:"relics,omitempty"`
	Escalated     bool              `json:"escalated"`
	Error         string            `json:"error,omitempty"`
	Actions       []core.Action     `json:"actions,omitempty"`
	FinalState    *core.BattleState `json:"final_state,omitempty"`
}

type labRunRecord struct {
	Fleet     string          `json:"fleet"`
	Profile   string          `json:"profile"`
	Ascension int             `json:"ascension"`
	Seed      int64           `json:"seed"`
	Outcome   string          `json:"outcome"` // run_victory, defeat, stalled
	Phase     string          `json:"phase"`
	Act       int             `json:"act"`
	Bosses    []labBossRecord `json:"bosses"`
	Error     string          `json:"error,omitempty"`
}

func labEnvInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		n, err := strconv.Atoi(v)
		if err == nil {
			return n
		}
	}
	return def
}

func labEnvIntList(key string, def []int) []int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	var out []int
	for _, part := range strings.Split(v, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(part))
		if err == nil {
			out = append(out, n)
		}
	}
	if len(out) == 0 {
		return def
	}
	return out
}

func labEnvStringList(key string, def []string) []string {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	var out []string
	for _, part := range strings.Split(v, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return def
	}
	return out
}

func labAllFleetIDs() []string {
	var out []string
	for _, f := range FleetDefs() {
		out = append(out, string(f.ID))
	}
	return out
}

func labRunOne(profile labProfile, fleet FleetID, asc int, seed int64, params, strong labParams) labRunRecord {
	rec := labRunRecord{Fleet: string(fleet), Profile: profile.Name, Ascension: asc, Seed: seed}
	save := DefaultSave()
	for _, f := range FleetDefs() {
		save.UnlockedFleets = appendUniqueString(save.UnlockedFleets, string(f.ID))
	}
	save.AscensionUnlocked = 10
	r, err := StartRun(save, fleet, asc, seed)
	if err != nil {
		rec.Outcome = "stalled"
		rec.Error = err.Error()
		return rec
	}

	for step := 0; step < 500; step++ {
		rec.Phase = string(r.Phase)
		rec.Act = r.Act
		switch r.Phase {
		case PhaseRunVictory:
			rec.Outcome = "run_victory"
			return rec
		case PhaseDefeat:
			rec.Outcome = "defeat"
			return rec
		case PhaseMap:
			ch := r.Choices()
			if len(ch) == 0 {
				rec.Outcome = "stalled"
				rec.Error = fmt.Sprintf("map phase without choices act=%d position=%d", r.Act, r.Position)
				return rec
			}
			id := labChooseNode(r, profile)
			if err := r.ChooseNode(id); err != nil {
				rec.Outcome = "stalled"
				rec.Error = "ChooseNode: " + err.Error()
				return rec
			}
		case PhaseBattle:
			if r.Battle == nil {
				rec.Outcome = "stalled"
				rec.Error = "battle phase without battle"
				return rec
			}
			node := r.CurrentNode()
			isBoss := node != nil && node.Type == NodeBoss
			st0 := r.Battle.State.Clone()
			var bossRec labBossRecord
			if isBoss {
				bossRec = labBossRecord{
					Fleet: rec.Fleet, Profile: rec.Profile, Ascension: asc, Seed: seed,
					Act: r.Act, Boss: labBossName(r.Act), Encounter: r.Battle.Encounter,
					EntryHull: st0.Hull, EntryPieces: len(st0.PlayerPieces()), EntryScrolls: len(st0.Scrolls),
					EntryRelics: len(st0.Relics), EntrySigils: labTotalSigils(&st0),
				}
				for _, id := range st0.Relics {
					bossRec.Relics = append(bossRec.Relics, string(id))
				}
			}
			plan, _, ok := labFindBattlePlan(st0, r.BattleRules(), params)
			escalated := false
			if !ok {
				plan, _, ok = labFindBattlePlan(st0, r.BattleRules(), strong)
				escalated = ok
			}
			if !ok {
				// Record a failed search as a stall so we can distinguish policy
				// failure from a true rule-level dead end.
				if isBoss {
					bossRec.Outcome = "search_failed"
					bossRec.Error = fmt.Sprintf("no plan within %d turns at round %d", strong.MaxTurns, st0.Round)
					bossRec.Escalated = true
					startCopy := st0.Clone()
					bossRec.FinalState = &startCopy
					rec.Bosses = append(rec.Bosses, bossRec)
				}
				rec.Outcome = "stalled"
				rec.Error = fmt.Sprintf("battle search failed encounter=%s act=%d round=%d", r.Battle.Encounter, r.Act, st0.Round)
				return rec
			}
			for _, a := range plan {
				if _, err := r.ApplyAction(a); err != nil {
					rec.Outcome = "stalled"
					rec.Error = fmt.Sprintf("apply planned action %s: %v", a.TypeLabel(), err)
					if isBoss {
						bossRec.Error = rec.Error
						rec.Bosses = append(rec.Bosses, bossRec)
					}
					return rec
				}
			}
			if r.Battle == nil || r.Battle.State.Outcome == core.Ongoing {
				rec.Outcome = "stalled"
				rec.Error = "planned battle did not finish"
				return rec
			}
			if isBoss {
				bs := r.Battle.State
				bossRec.Rounds = bs.Round
				bossRec.Outcome = labOutcomeName(bs.Outcome)
				bossRec.Won = bs.Outcome == core.Victory
				bossRec.ExitHull = bs.Hull
				bossRec.HullLost = bossRec.EntryHull - bs.Hull
				bossRec.ExitPieces = len(bs.PlayerPieces())
				bossRec.PiecesLost = bossRec.EntryPieces - bossRec.ExitPieces
				bossRec.ScrollsUsed = bossRec.EntryScrolls - len(bs.Scrolls)
				bossRec.Escalated = escalated
				bossRec.Actions = append([]core.Action(nil), plan...)
				finalCopy := bs.Clone()
				bossRec.FinalState = &finalCopy
			}
			// Keep only a light replay for failed/won boss runs when requested by the caller later.
			res, err := r.FinishBattle(save)
			if err != nil {
				rec.Outcome = "stalled"
				rec.Error = "FinishBattle: " + err.Error()
				if isBoss {
					bossRec.Error = rec.Error
					rec.Bosses = append(rec.Bosses, bossRec)
				}
				return rec
			}
			if isBoss {
				bossRec.HullAfterBoss = res.Hull
				rec.Bosses = append(rec.Bosses, bossRec)
			}
			if res.Outcome == core.Defeat {
				rec.Outcome = "defeat"
				return rec
			}
		case PhaseReward:
			idx := labChooseReward(r, profile)
			if err := r.ApplyRewardChoice(save, idx); err != nil {
				if serr := r.SkipReward(save); serr != nil {
					rec.Outcome = "stalled"
					rec.Error = "reward: " + err.Error() + " / skip: " + serr.Error()
					return rec
				}
			}
		case PhaseSigilAssign:
			pi, slot, ok := labChooseSigilAssignment(r)
			if !ok {
				if err := r.CancelSigilAssignment(); err != nil {
					rec.Outcome = "stalled"
					rec.Error = "no sigil placement: " + err.Error()
					return rec
				}
				if r.Phase == PhaseReward {
					if err := r.SkipReward(save); err != nil {
						rec.Outcome = "stalled"
						rec.Error = "skip after sigil cancel: " + err.Error()
						return rec
					}
				}
				continue
			}
			if err := r.AssignSigil(save, pi, slot); err != nil {
				rec.Outcome = "stalled"
				rec.Error = "AssignSigil: " + err.Error()
				return rec
			}
		case PhaseHarbor, PhaseShrine:
			idx := labChooseService(r, profile)
			if err := r.ApplyServiceChoice(save, idx); err != nil {
				rec.Outcome = "stalled"
				rec.Error = "ApplyServiceChoice: " + err.Error()
				return rec
			}
		default:
			rec.Outcome = "stalled"
			rec.Error = "unexpected phase " + string(r.Phase)
			return rec
		}
	}
	rec.Outcome = "stalled"
	rec.Error = "step limit exceeded"
	return rec
}

func appendUniqueString(list []string, s string) []string {
	for _, x := range list {
		if x == s {
			return list
		}
	}
	return append(list, s)
}

func labBossName(act int) string {
	switch act {
	case 1:
		return "裂礁巨钳"
	case 2:
		return "漩涡母体"
	default:
		return "渊潮之眼"
	}
}

func labOutcomeName(o core.Outcome) string {
	switch o {
	case core.Victory:
		return "victory"
	case core.Defeat:
		return "defeat"
	default:
		return "ongoing"
	}
}

func labTotalSigils(s *core.BattleState) int {
	n := 0
	for _, p := range s.Pieces {
		if p.Team == core.TeamPlayer {
			n += len(p.Sigils)
		}
	}
	return n
}

func labChooseNode(r *RunState, profile labProfile) int {
	choices := r.Choices()
	best := choices[0]
	bestScore := -1e9
	for _, id := range choices {
		n, ok := r.Map.Node(id)
		if !ok {
			continue
		}
		score := 0.0
		switch n.Type {
		case NodeElite:
			if profile.PreferElite {
				score = 60
			} else {
				score = -30
			}
		case NodeBattle:
			score = 20
		case NodeHarbor:
			score = 50
		case NodeShrine:
			if profile.PreferScroll {
				score = 70
			} else if profile.PreferElite {
				score = 45
			} else {
				score = 35
			}
		}
		if profile.PreferScroll && n.Type == NodeHarbor {
			score = 30
		}
		// Avoid elite routes at low hull when a regular battle is available.
		if n.Type == NodeElite && r.Hull <= 2 && !profile.PreferElite {
			score -= 100
		}
		if score > bestScore || (score == bestScore && id < best) {
			bestScore = score
			best = id
		}
	}
	return best
}

func labChooseReward(r *RunState, profile labProfile) int {
	best := 0
	bestScore := -1e9
	for i, opt := range r.Rewards {
		score := 0.0
		switch opt.Kind {
		case RewardRelic:
			score = labRelicValue(opt.RelicID, r)
		case RewardSigil:
			if r.SignalAssignable(opt.SigilID) {
				score = labSigilValue(opt.SigilID, r) + 8
			}
		case RewardHeal:
			if r.Hull < r.HullMax {
				score = 70 + float64(r.HullMax-r.Hull)*20
				if r.Hull <= 2 {
					score += 40
				}
			} else {
				score = 1
			}
		case RewardShells:
			score = 12
		}
		if score > bestScore {
			bestScore = score
			best = i
		}
	}
	return best
}

func labRelicValue(id core.RelicID, r *RunState) float64 {
	hasRam, hasWave, hasSkip := false, false, false
	for _, p := range r.Roster {
		switch p.Kind {
		case core.PieceRam:
			hasRam = true
		case core.PieceWave:
			hasWave = true
		case core.PieceSkip:
			hasSkip = true
		}
	}
	v := 40.0
	switch id {
	case core.RelicWaveEcho:
		if hasWave {
			v = 82
		} else {
			v = 8
		}
	case core.RelicTideMirror:
		v = 78
	case core.RelicChainInertia:
		if hasRam {
			v = 72
		} else {
			v = 25
		}
	case core.RelicReefHorn:
		v = 70
	case core.RelicBloodcharge:
		if hasRam {
			v = 68
		} else {
			v = 20
		}
	case core.RelicRecoilBoots:
		if hasRam {
			v = 55
		} else {
			v = 10
		}
	case core.RelicDoubleBedrock:
		v = 62
	case core.RelicFloatingBuoy:
		v = 56
	case core.RelicWreckEmber:
		v = 58
	case core.RelicDoomChain:
		v = 52
	case core.RelicLeapStrike:
		if hasSkip {
			v = 48
		} else {
			v = 8
		}
	}
	return v
}

func labSigilValue(id core.SigilID, r *RunState) float64 {
	for _, p := range r.Roster {
		if !relic.SigilCompatible(id, p.Kind) {
			continue
		}
		if _, ok := labBestSigilSlotForPiece(r, p, id); ok {
			return labSigilUtility(id, p.Kind) + 10
		}
	}
	return 0
}

func labSigilUtility(id core.SigilID, kind core.PieceKind) float64 {
	switch id {
	case core.SigilDiagWave:
		if kind == core.PieceWave {
			return 88
		}
	case core.SigilPierce:
		if kind == core.PieceRam {
			return 72
		}
	case core.SigilEcho:
		if kind == core.PieceAnchor {
			return 64
		}
	case core.SigilArmor:
		if kind == core.PieceAnchor {
			return 74
		}
		return 46
	case core.SigilSwift:
		switch kind {
		case core.PieceRam, core.PieceWave:
			return 64
		default:
			return 52
		}
	case core.SigilLight:
		return 48
	}
	return 0
}

func labBestSigilSlotForPiece(r *RunState, p RunPiece, id core.SigilID) (int, bool) {
	bestSlot := -1
	bestGain := -1e9
	for _, slot := range SigilSlotsFor(p) {
		if slot < 0 || slot > 2 || slot > len(p.Sigils) {
			continue
		}
		// Can't duplicate. Use the run-level API in a shallow check by index.
		dup := false
		for i, s := range p.Sigils {
			if i != slot && s == id {
				dup = true
			}
		}
		if dup {
			continue
		}
		gain := labSigilUtility(id, p.Kind)
		if slot < len(p.Sigils) {
			gain -= labSigilUtility(p.Sigils[slot], p.Kind) * 0.7
		}
		if gain > bestGain {
			bestGain = gain
			bestSlot = slot
		}
	}
	return bestSlot, bestSlot >= 0 && bestGain > 0
}

func labChooseSigilAssignment(r *RunState) (int, int, bool) {
	bestPi, bestSlot := -1, -1
	bestGain := -1e9
	for pi, rp := range r.Roster {
		for _, slot := range SigilSlotsFor(rp) {
			if !r.CanAssignSigil(pi, slot, r.PendingSigil) {
				continue
			}
			gain := labSigilUtility(r.PendingSigil, rp.Kind)
			if rp.Kind == core.PieceAnchor {
				gain += 4
			}
			if slot < len(rp.Sigils) {
				gain -= labSigilUtility(rp.Sigils[slot], rp.Kind) * 0.7
			}
			if gain > bestGain {
				bestGain = gain
				bestPi, bestSlot = pi, slot
			}
		}
	}
	return bestPi, bestSlot, bestPi >= 0 && bestGain > 0
}

func labChooseService(r *RunState, profile labProfile) int {
	best := -1
	bestScore := -1e9
	for i, o := range r.Services {
		if !o.Enabled {
			continue
		}
		score := 0.0
		switch o.Kind {
		case ServiceHeal:
			if r.Hull < r.HullMax {
				score = 80
				if r.Hull <= 2 {
					score += 50
				}
				if profile.PreferElite && r.Hull >= 4 {
					score = 30
				}
			} else {
				score = 5
			}
		case ServiceSigil:
			score = 55
			if o.SigilID != "" {
				score += labSigilValue(o.SigilID, r) * 0.2
			}
		case ServiceScroll:
			if len(r.Scrolls) < 2 {
				score = 52
				if profile.PreferScroll {
					score = 95
				}
			} else {
				score = 1
			}
		case ServiceCurse:
			if profile.PreferElite && r.Hull >= 4 {
				score = 35
			} else {
				score = 0
			}
		case ServiceLeave:
			score = 10
		}
		if score > bestScore {
			bestScore = score
			best = i
		}
	}
	if best < 0 {
		return 0
	}
	return best
}

// ---- battle search ---------------------------------------------------------

type labOutcome struct {
	st    core.BattleState
	path  []core.Action
	score float64
	hash  uint64
}

type labMid struct {
	st    core.BattleState
	path  []core.Action
	score float64
	hash  uint64
}

const (
	labWinScore  = 1_000_000_000.0
	labLoseScore = -1_000_000_000.0
)

func labFindBattlePlan(start core.BattleState, rules core.Rules, p labParams) ([]core.Action, core.BattleState, bool) {
	if start.Outcome == core.Victory {
		return nil, start, true
	}
	if start.Outcome == core.Defeat {
		return nil, start, false
	}
	type beamNode struct {
		st    core.BattleState
		path  []core.Action
		score float64
	}
	root := start.Clone()
	beam := []beamNode{{st: root, score: labScoreState(&root)}}
	for turn := 0; turn < p.MaxTurns && len(beam) > 0; turn++ {
		var candidates []labOutcome
		var bestWin *labOutcome
		for _, b := range beam {
			outs := labExpandTurn(b.st, rules, p)
			for _, o := range outs {
				path := make([]core.Action, 0, len(b.path)+len(o.path))
				path = append(path, b.path...)
				path = append(path, o.path...)
				if o.st.Outcome == core.Victory {
					win := o
					win.path = path
					if bestWin == nil || win.score > bestWin.score {
						bestWin = &win
					}
					continue
				}
				if o.st.Outcome == core.Defeat {
					continue
				}
				o.path = path
				candidates = append(candidates, o)
			}
		}
		if bestWin != nil {
			return bestWin.path, bestWin.st, true
		}
		sort.SliceStable(candidates, func(i, j int) bool {
			return candidates[i].score > candidates[j].score
		})
		dedup := candidates[:0]
		seen := map[uint64]bool{}
		for _, c := range candidates {
			if seen[c.hash] {
				continue
			}
			seen[c.hash] = true
			dedup = append(dedup, c)
			if len(dedup) >= p.Beam {
				break
			}
		}
		beam = beam[:0]
		for _, c := range dedup {
			beam = append(beam, beamNode{st: c.st, path: c.path, score: c.score})
		}
	}
	return nil, start, false
}

func labExpandTurn(st core.BattleState, rules core.Rules, p labParams) []labOutcome {
	frontier := []labMid{{st: st.Clone(), hash: labHashState(&st)}}
	var outcomes []labOutcome
	outIndex := map[uint64]int{}
	addOutcome := func(ns core.BattleState, path []core.Action) {
		h := labHashState(&ns)
		score := labScoreState(&ns)
		if idx, ok := outIndex[h]; ok {
			if score > outcomes[idx].score {
				outcomes[idx].score = score
				outcomes[idx].path = append([]core.Action(nil), path...)
			}
			return
		}
		outIndex[h] = len(outcomes)
		outcomes = append(outcomes, labOutcome{
			st: ns, path: append([]core.Action(nil), path...), score: score, hash: h,
		})
	}
	for depth := 0; depth < 8 && len(frontier) > 0; depth++ {
		var next []labMid
		for _, node := range frontier {
			acts := core.LegalActions(&node.st, rules)
			for _, a := range acts {
				ns, _, err := core.Apply(node.st, a, rules)
				if err != nil {
					continue
				}
				path := make([]core.Action, 0, len(node.path)+1)
				path = append(path, node.path...)
				path = append(path, a)
				if a.Type == core.ActionEndTurn || ns.Outcome != core.Ongoing {
					addOutcome(ns, path)
					continue
				}
				next = append(next, labMid{
					st: ns, path: path, score: labScoreState(&ns), hash: labHashState(&ns),
				})
			}
		}
		sort.SliceStable(next, func(i, j int) bool {
			return next[i].score > next[j].score
		})
		dedup := next[:0]
		seen := map[uint64]bool{}
		for _, n := range next {
			if seen[n.hash] {
				continue
			}
			seen[n.hash] = true
			dedup = append(dedup, n)
			if len(dedup) >= p.Mid {
				break
			}
		}
		frontier = dedup
	}
	sort.SliceStable(outcomes, func(i, j int) bool {
		return outcomes[i].score > outcomes[j].score
	})
	if len(outcomes) > p.Branch {
		outcomes = outcomes[:p.Branch]
	}
	return outcomes
}

func labHashState(s *core.BattleState) uint64 {
	h := fnv.New64a()
	var buf [8]byte
	wi := func(v int) {
		u := uint64(int64(v))
		for i := 0; i < 8; i++ {
			buf[i] = byte(u >> (8 * i))
		}
		_, _ = h.Write(buf[:])
	}
	ws := func(v string) {
		_, _ = h.Write([]byte(v))
		_, _ = h.Write([]byte{0})
	}
	wi(int(s.Outcome))
	wi(s.Round)
	wi(s.TurnSerial)
	wi(s.ActionsUsed)
	wi(s.ActionsLimit)
	wi(s.ResetTokens)
	wi(s.TideLevel)
	wi(s.NextTideRound)
	wi(int(s.TideMode))
	wi(s.TideCycle)
	wi(s.Hull)
	wi(s.HullMax)
	wi(s.NextPieceID)
	for r := 0; r < core.BoardSize; r++ {
		for c := 0; c < core.BoardSize; c++ {
			wi(int(s.Board[r][c]))
			wi(s.TideDelay[r][c])
		}
	}
	for _, p := range s.Pieces {
		wi(p.ID)
		ws(string(p.Kind))
		wi(int(p.Team))
		wi(p.Pos.R)
		wi(p.Pos.C)
		if p.Alive {
			wi(1)
		} else {
			wi(0)
		}
		wi(p.Armor)
		wi(p.HP)
		wi(p.Acted)
		wi(p.SummonRound)
		if p.Fixed {
			wi(1)
		} else {
			wi(0)
		}
		if p.Elite {
			wi(1)
		} else {
			wi(0)
		}
		ws(p.Affix)
		for _, sg := range p.Sigils {
			ws(string(sg))
		}
	}
	for _, r := range s.Relics {
		ws(string(r))
	}
	for _, sc := range s.Scrolls {
		ws(string(sc))
	}
	keys := make([]string, 0, len(s.Counters))
	for k := range s.Counters {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		ws(k)
		wi(s.Counters[k])
	}
	return h.Sum64()
}

func labScoreState(s *core.BattleState) float64 {
	players := s.PlayerPieces()
	if s.Outcome == core.Victory {
		return labWinScore + float64(s.Hull)*12000 + float64(len(players))*5000 +
			float64(len(s.Scrolls))*300 - float64(s.Round)*80
	}
	if s.Outcome == core.Defeat {
		return labLoseScore - float64(s.Round)*10
	}
	score := float64(s.Hull) * 12000
	if len(players) > 0 {
		score += float64(len(players)-1) * 4500
	}
	score += float64(len(s.Scrolls)) * 180

	var boss *core.Piece
	for i := range s.Pieces {
		p := &s.Pieces[i]
		if !p.Alive || p.Team != core.TeamEnemy {
			continue
		}
		if p.Kind.IsBoss() {
			boss = p
			score -= float64(p.HP)*8200 + float64(p.Armor)*900
		} else {
			score -= float64(p.HP)*2600 + float64(p.Armor)*480
		}
	}
	_ = boss

	tideCells := map[core.Pos]bool{}
	for _, c := range core.NextTideCells(s) {
		tideCells[c] = true
	}
	roundsUntilTide := core.RoundsUntilTide(s)
	for _, p := range players {
		switch s.Board[p.Pos.R][p.Pos.C] {
		case core.High:
			score += 220
		case core.Land:
			score += 20
		}
		edge := min(p.Pos.R, p.Pos.C, core.BoardSize-1-p.Pos.R, core.BoardSize-1-p.Pos.C)
		if p.Kind == core.PieceAnchor {
			if edge == 0 {
				score -= 380
			}
		} else if edge == 0 {
			score -= 100
		}
		if tideCells[p.Pos] && s.TideDelay[p.Pos.R][p.Pos.C] == 0 {
			pen := 220.0
			if p.Kind == core.PieceAnchor {
				pen = 820
			}
			if roundsUntilTide <= 0 {
				pen *= 1.8
			} else if roundsUntilTide >= 2 {
				pen *= 0.35
			}
			score -= pen
		}
	}

	// Current intents are the upcoming enemy turn; a moderate penalty keeps the
	// beam from walking into obvious telegraphed hits.
	for _, in := range s.Intents {
		switch in.Kind {
		case core.IntentSummon:
			score -= 120
		case core.IntentRowSweep, core.IntentSlam:
			for _, c := range in.Cells {
				if occ := s.PieceAt(c); occ != nil && occ.Team == core.TeamPlayer {
					if in.Kind == core.IntentRowSweep {
						if occ.Kind == core.PieceAnchor {
							score -= 850
						} else {
							score -= 300
						}
					} else if occ.Kind == core.PieceAnchor {
						score -= 300
					} else {
						score -= 90
					}
				}
			}
		case core.IntentPush, core.IntentMovePush, core.IntentLeapPush:
			if in.Target.Valid() {
				if occ := s.PieceAt(in.Target); occ != nil && occ.Team == core.TeamPlayer {
					if occ.Kind == core.PieceAnchor {
						score -= 900
					} else {
						score -= 350
					}
				}
			}
		case core.IntentVortexPull:
			for _, p := range players {
				if p.Kind != core.PieceAnchor && p.Kind != core.PieceSkip {
					// Being pulled one step is not inherently bad; only avoid
					// being on the rim next to water.
					r, c := p.Pos.R, p.Pos.C
					if (r == 0 || r == 5 || c == 0 || c == 5) && s.Board[r][c] == core.Land {
						score -= 70
					}
				}
			}
		}
	}

	score += labAttackPotential(s, players)
	return score
}

func labAttackPotential(s *core.BattleState, players []core.Piece) float64 {
	score := 0.0
	var enemies []core.Piece
	var boss *core.Piece
	for _, p := range s.Pieces {
		if !p.Alive || (p.Team != core.TeamEnemy && p.Kind != core.PieceSeaMine) {
			continue
		}
		if p.Team == core.TeamEnemy {
			enemies = append(enemies, p)
			if p.Kind.IsBoss() {
				cp := p
				boss = &cp
			}
		}
	}
	if boss == nil {
		return score
	}
	if boss.Kind == core.PieceVortex {
		score += labVortexFeedPotential(s)
	}
	for _, p := range players {
		switch p.Kind {
		case core.PieceWave:
			score += labWavePotential(s, p)
			if boss != nil {
				d := core.Abs(p.Pos.R-boss.Pos.R) + core.Abs(p.Pos.C-boss.Pos.C)
				if d > 3 {
					score += float64(d-3) * 55
				}
			}
		case core.PieceRam:
			score += labRamPotential(s, p)
			if boss != nil {
				d := core.Abs(p.Pos.R-boss.Pos.R) + core.Abs(p.Pos.C-boss.Pos.C)
				if d > 2 {
					score += float64(d-2) * 45
				}
			}
		}
	}
	return score
}

// labVortexFeedPotential values keeping feedable enemies/mines alive and lined
// up for a future Vortex pull. Without this, a search that only looks one turn
// ahead happily lets finite minions drown outside the vortex.
func labVortexFeedPotential(s *core.BattleState) float64 {
	if s.VortexAlive() == nil {
		return 0
	}
	total := 0.0
	for _, p := range s.Pieces {
		if !p.Alive || p.Fixed || p.Team == core.TeamPlayer || p.Kind.IsBoss() {
			continue
		}
		tr := min(max(p.Pos.R, 2), 3)
		tc := min(max(p.Pos.C, 2), 3)
		dr, dc := tr-p.Pos.R, tc-p.Pos.C
		var dir core.Pos
		switch {
		case dr == 0 && dc == 0:
			continue
		case core.Abs(dr) >= core.Abs(dc) && dr != 0:
			dir = core.Pos{R: core.Sign(dr), C: 0}
		case dc != 0:
			dir = core.Pos{R: 0, C: core.Sign(dc)}
		}
		to := p.Pos.Add(dir)
		if !to.Valid() {
			continue
		}
		dist := core.Abs(tr-p.Pos.R) + core.Abs(tc-p.Pos.C)
		score := 0.0
		switch {
		case s.IsVortexCell(to):
			if p.Kind == core.PieceSeaMine || p.Kind == core.PieceCannon {
				// A static feed source in pull range is reliable future damage.
				score = 1300
			} else {
				score = 850
			}
		case s.Board[to.R][to.C] != core.Water && s.PieceAt(to) == nil:
			score = 180 + float64(3-min(3, dist))*90
		}
		if p.Kind == core.PieceStrider || p.Kind == core.PieceCrab {
			score *= 0.65
		}
		total += score
	}
	return total
}

func labWaveDirs(p core.Piece) []core.Pos {
	if p.SigilCount(core.SigilDiagWave) > 0 {
		return core.Dir8
	}
	return core.Dir4
}

func labWaveCanStrike(s *core.BattleState, p core.Piece, v *core.Piece) bool {
	if v == nil || !v.Alive || v.Kind != core.PieceVortex {
		return false
	}
	d, ok := core.UnitDir(p.Pos, v.Pos)
	if !ok {
		return false
	}
	allowed := false
	for _, wd := range labWaveDirs(p) {
		if wd == d {
			allowed = true
			break
		}
	}
	if !allowed {
		return false
	}
	dist := max(core.Abs(v.Pos.R-p.Pos.R), core.Abs(v.Pos.C-p.Pos.C))
	if dist < 2 || dist > 3 {
		return false
	}
	for step := 1; step < dist; step++ {
		pos := core.Pos{R: p.Pos.R + d.R*step, C: p.Pos.C + d.C*step}
		if s.PieceAt(pos) != nil {
			return false
		}
	}
	return true
}

func labWavePotential(s *core.BattleState, p core.Piece) float64 {
	score := 0.0
	if v := s.VortexAlive(); v != nil && labWaveCanStrike(s, p, v) {
		score += 3000
	}
	for _, dir := range labWaveDirs(p) {
		var target *core.Piece
		for step := 1; step <= 3; step++ {
			pos := core.Pos{R: p.Pos.R + dir.R*step, C: p.Pos.C + dir.C*step}
			if !pos.Valid() {
				break
			}
			occ := s.PieceAt(pos)
			if occ == nil {
				continue
			}
			if step >= 2 {
				target = occ
			}
			break
		}
		if target == nil || (target.Team != core.TeamEnemy && target.Kind != core.PieceSeaMine) {
			continue
		}
		score += labPushReward(s, *target, dir)
	}
	return score
}

// labPushReward estimates the value of shoving target one or more cells in dir.
func labPushReward(s *core.BattleState, target core.Piece, dir core.Pos) float64 {
	if target.Fixed {
		return 0
	}
	v := 0.0
	dest := target.Pos.Add(dir)
	for step := 0; step < 3; step++ {
		if !dest.Valid() {
			break
		}
		if s.PieceAt(dest) != nil {
			break
		}
		t := s.Board[dest.R][dest.C]
		if target.Team == core.TeamEnemy && target.Kind.IsBoss() {
			if t == core.Water || s.IsVortexCell(dest) {
				v += 2600
				break
			}
			if t == core.High {
				v += 1800
				break
			}
		} else {
			if s.IsVortexCell(dest) && s.VortexAlive() != nil {
				v += 1800
				break
			}
			if t == core.Water {
				if target.Team == core.TeamEnemy {
					v += 1500 + float64(target.HP+target.Armor)*180
				} else if target.Kind == core.PieceSeaMine {
					v += 350
				}
				break
			}
		}
		dest = dest.Add(dir)
	}
	// Pushing any enemy out of a threatening spot has some value even without a kill.
	if target.Team == core.TeamEnemy {
		v += 220
	} else if target.Kind == core.PieceSeaMine {
		v += 60
	}
	return v
}

func labRamPotential(s *core.BattleState, p core.Piece) float64 {
	score := 0.0
	seen := map[int]bool{}
	for _, dest := range core.MoveTargets(s, p) {
		for _, v := range core.PushVictims(s, dest) {
			if seen[v] {
				continue
			}
			target := s.PieceByID(v)
			if target == nil || !target.Alive || target.Fixed {
				continue
			}
			if target.Team != core.TeamEnemy && target.Kind != core.PieceSeaMine {
				continue
			}
			dir, ok := core.UnitDir(dest, target.Pos)
			if !ok {
				continue
			}
			// Pushing from dest in dir moves target along dir.
			rew := labPushReward(s, *target, dir)
			if rew > 700 {
				seen[v] = true
				score += rew * 0.85
			}
		}
	}
	return score
}

// ---- summary ---------------------------------------------------------------

func labPrintSummary(t *testing.T, runs []labRunRecord, elapsed time.Duration) {
	type key struct {
		profile string
		fleet   string
		asc     int
	}
	type bossAgg struct {
		entries     int
		wins        int
		hullLost    int
		piecesLost  int
		rounds      int
		scrollsUsed int
		escalated   int
	}
	type agg struct {
		runs     int
		fullWins int
		defeats  int
		stalled  int
		entries  int
		wins     int
		bosses   map[int]*bossAgg
	}
	by := map[key]*agg{}
	bossByAct := map[int]*bossAgg{}
	for _, r := range runs {
		k := key{r.Profile, r.Fleet, r.Ascension}
		a := by[k]
		if a == nil {
			a = &agg{bosses: map[int]*bossAgg{}}
			by[k] = a
		}
		a.runs++
		switch r.Outcome {
		case "run_victory":
			a.fullWins++
		case "defeat":
			a.defeats++
		default:
			a.stalled++
		}
		for _, b := range r.Bosses {
			a.entries++
			ba := a.bosses[b.Act]
			if ba == nil {
				ba = &bossAgg{}
				a.bosses[b.Act] = ba
			}
			ba.entries++
			if b.Won {
				a.wins++
				ba.wins++
				ba.hullLost += b.HullLost
				ba.piecesLost += b.PiecesLost
				ba.rounds += b.Rounds
				ba.scrollsUsed += b.ScrollsUsed
			}
			if b.Escalated {
				ba.escalated++
			}
			bb := bossByAct[b.Act]
			if bb == nil {
				bb = &bossAgg{}
				bossByAct[b.Act] = bb
			}
			bb.entries++
			if b.Won {
				bb.wins++
				bb.hullLost += b.HullLost
				bb.piecesLost += b.PiecesLost
				bb.rounds += b.Rounds
				bb.scrollsUsed += b.ScrollsUsed
			}
			if b.Escalated {
				bb.escalated++
			}
		}
	}
	var keys []key
	for k := range by {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].profile != keys[j].profile {
			return keys[i].profile < keys[j].profile
		}
		if keys[i].asc != keys[j].asc {
			return keys[i].asc < keys[j].asc
		}
		return keys[i].fleet < keys[j].fleet
	})
	t.Logf("BOSS LAB done in %s (%d runs)", elapsed.Round(time.Millisecond), len(runs))
	for _, k := range keys {
		a := by[k]
		t.Logf("[%s A%d %s] runs=%d fullWins=%d defeats=%d stalled=%d bossEntries=%d bossWins=%d",
			k.profile, k.asc, k.fleet, a.runs, a.fullWins, a.defeats, a.stalled, a.entries, a.wins)
		for act := 1; act <= 3; act++ {
			ba := a.bosses[act]
			if ba == nil || ba.entries == 0 {
				t.Logf("   act%d: no entries", act)
				continue
			}
			w := ba.wins
			avgRounds, avgHull, avgPieces := 0.0, 0.0, 0.0
			if w > 0 {
				avgRounds = float64(ba.rounds) / float64(w)
				avgHull = float64(ba.hullLost) / float64(w)
				avgPieces = float64(ba.piecesLost) / float64(w)
			}
			t.Logf("   act%d %s: entries=%d wins=%d (%.0f%%) avgRounds=%.1f avgHullLost=%.2f avgPiecesLost=%.2f escalated=%d",
				act, labBossName(act), ba.entries, ba.wins, 100*float64(ba.wins)/float64(ba.entries), avgRounds, avgHull, avgPieces, ba.escalated)
		}
	}
}
