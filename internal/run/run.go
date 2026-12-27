package run

import (
	"errors"
	"fmt"
	"math/rand"
	"sort"

	"tidefall/internal/core"
	"tidefall/internal/enemy"
	"tidefall/internal/relic"
)

// RunVersion is the schema version written into run.json.
const RunVersion = 1

// Phase is the current step of a run state machine.
type Phase string

const (
	PhaseMap         Phase = "map"
	PhaseBattle      Phase = "battle"
	PhaseReward      Phase = "reward"
	PhaseSigilAssign Phase = "sigil_assign"
	PhaseHarbor      Phase = "harbor"
	PhaseShrine      Phase = "shrine"
	PhaseRunVictory  Phase = "run_victory"
	PhaseDefeat      Phase = "defeat"
)

// RunPiece is a persistent fleet member. Sigils survive battles; deaths and
// battle damage do not.
type RunPiece struct {
	Kind   core.PieceKind `json:"kind"`
	Sigils []core.SigilID `json:"sigils,omitempty"`
}

// BattleSave is the serialisable state of the active battle, including the
// per-turn undo stack and the enemy config needed to rebuild hooks on load.
type BattleSave struct {
	State         core.BattleState   `json:"state"`
	Undo          []core.BattleState `json:"undo,omitempty"`
	EnemyCfg      enemy.Config       `json:"enemy_cfg"`
	NodeID        int                `json:"node_id"`
	NodeType      NodeType           `json:"node_type"`
	Encounter     string             `json:"encounter"`
	EncounterName string             `json:"encounter_name"`
	ActionLog     []LoggedAction     `json:"action_log,omitempty"`
}

// LoggedAction records one applied player action for deterministic replay
// export and bug reports.
type LoggedAction struct {
	Round  int         `json:"round"`
	Action core.Action `json:"action"`
}

// RewardKind enumerates reward cards.
type RewardKind string

const (
	RewardRelic  RewardKind = "relic"
	RewardSigil  RewardKind = "sigil"
	RewardHeal   RewardKind = "heal"
	RewardShells RewardKind = "shells"
)

// RewardOption is one card on the reward screen.
type RewardOption struct {
	Kind    RewardKind   `json:"kind"`
	RelicID core.RelicID `json:"relic_id,omitempty"`
	SigilID core.SigilID `json:"sigil_id,omitempty"`
	Amount  int          `json:"amount,omitempty"`
	Title   string       `json:"title"`
	Desc    string       `json:"desc"`
	Icon    string       `json:"icon,omitempty"`
}

// ServiceKind enumerates harbor/shrine options.
type ServiceKind string

const (
	ServiceHeal   ServiceKind = "heal"
	ServiceSigil  ServiceKind = "sigil"
	ServiceScroll ServiceKind = "scroll"
	ServiceCurse  ServiceKind = "curse"
	ServiceLeave  ServiceKind = "leave"
)

// ServiceOption is one choice at a service node.
type ServiceOption struct {
	Kind     ServiceKind   `json:"kind"`
	Enabled  bool          `json:"enabled"`
	Title    string        `json:"title"`
	Desc     string        `json:"desc"`
	Icon     string        `json:"icon,omitempty"`
	Amount   int           `json:"amount,omitempty"`
	SigilID  core.SigilID  `json:"sigil_id,omitempty"`
	ScrollID core.ScrollID `json:"scroll_id,omitempty"`
	RelicID  core.RelicID  `json:"relic_id,omitempty"`
}

// SigilAfter says which flow resumes after a pending sigil is assigned.
type SigilAfter string

const (
	SigilAfterReward  SigilAfter = "reward"
	SigilAfterService SigilAfter = "service"
)

// RunState is the persisted state of one unfinished run.
type RunState struct {
	Version      int             `json:"version"`
	Seed         int64           `json:"seed"`
	Fleet        FleetID         `json:"fleet"`
	Ascension    int             `json:"ascension"`
	Act          int             `json:"act"`
	Cycle        int             `json:"cycle,omitempty"` // 0 = main run, 1+ = Endless Tide
	Endless      bool            `json:"endless,omitempty"`
	Hull         int             `json:"hull"`
	HullMax      int             `json:"hull_max"`
	Shells       int             `json:"shells"` // unbanked shells earned in this run
	Relics       []core.RelicID  `json:"relics,omitempty"`
	Scrolls      []core.ScrollID `json:"scrolls,omitempty"`
	Roster       []RunPiece      `json:"roster"`
	Map          ActMap          `json:"map"`
	Position     int             `json:"position"` // node ID, -1 at start of act
	Phase        Phase           `json:"phase"`
	Battle       *BattleSave     `json:"battle,omitempty"`
	Rewards      []RewardOption  `json:"rewards,omitempty"`
	Services     []ServiceOption `json:"services,omitempty"`
	PendingSigil core.SigilID    `json:"pending_sigil,omitempty"`
	SigilAfter   SigilAfter      `json:"sigil_after,omitempty"`
	BattlesWon   int             `json:"battles_won,omitempty"`
	DefeatReason string          `json:"defeat_reason,omitempty"`
	RewardNode   NodeType        `json:"reward_node,omitempty"`
}

// Clone returns a deep copy of a RunState.
func (r *RunState) Clone() *RunState {
	if r == nil {
		return nil
	}
	b, _ := jsonMarshal(r)
	var out RunState
	_ = jsonUnmarshal(b, &out)
	return &out
}

// BattleResult summarizes a battle that just ended for the result screen.
type BattleResult struct {
	Outcome         core.Outcome
	Reason          string
	NodeType        NodeType
	EncounterName   string
	Act             int
	Cycle           int
	Hull            int
	HullMax         int
	ShellsGained    int
	ShellsBanked    int
	BankedToSave    bool
	BossDefeated    bool
	RewardsPrepared bool
}

// StartRun validates meta unlocks and creates a new run at the beginning of Act 1.
func StartRun(save *SaveData, fleetID FleetID, ascension int, seed int64) (*RunState, error) {
	if save == nil {
		return nil, errors.New("nil save")
	}
	if !save.HasFleet(fleetID) {
		return nil, fmt.Errorf("%w: fleet %s", ErrLocked, fleetID)
	}
	if ascension < 0 || ascension > save.AscensionUnlocked {
		return nil, fmt.Errorf("%w: ascension %d", ErrLocked, ascension)
	}
	fleet, ok := LookupFleet(fleetID)
	if !ok {
		return nil, fmt.Errorf("%w: unknown fleet", ErrInvalidChoice)
	}
	if seed == 0 {
		seed = 1
	}
	dif := Ascension(ascension)
	r := &RunState{
		Version:   RunVersion,
		Seed:      seed,
		Fleet:     fleetID,
		Ascension: ascension,
		Act:       1,
		HullMax:   5,
		Hull:      dif.StartHull,
		Position:  -1,
		Phase:     PhaseMap,
	}
	for _, fp := range fleet.Pieces {
		r.Roster = append(r.Roster, RunPiece{Kind: fp.Kind, Sigils: append([]core.SigilID(nil), fp.Sigils...)})
	}
	if fleet.BuiltInRelic != "" {
		r.Relics = append(r.Relics, fleet.BuiltInRelic)
	}
	r.Map = NewActMap(seed, 1, 0)
	save.TotalRuns++
	return r, nil
}

// BankShells moves unbanked run shells into the persistent save.
func (r *RunState) BankShells(save *SaveData) int {
	if save == nil || r == nil || r.Shells <= 0 {
		return 0
	}
	n := r.Shells
	r.Shells = 0
	save.Shells += n
	if r.Cycle > save.BestEndlessCycle {
		save.BestEndlessCycle = r.Cycle
	}
	return n
}

// ChooseNode enters one reachable map node.
func (r *RunState) ChooseNode(nodeID int) error {
	if r.Phase != PhaseMap {
		return fmt.Errorf("%w: not on the map", ErrInvalidChoice)
	}
	reachable := false
	for _, id := range r.Choices() {
		if id == nodeID {
			reachable = true
			break
		}
	}
	if !reachable {
		return fmt.Errorf("%w: node %d is not reachable", ErrInvalidChoice, nodeID)
	}
	node, ok := r.Map.Node(nodeID)
	if !ok {
		return fmt.Errorf("%w: node %d missing", ErrInvalidChoice, nodeID)
	}
	r.Position = nodeID
	switch node.Type {
	case NodeBattle, NodeElite, NodeBoss:
		bs, _, err := BuildEncounterBattle(r, node)
		if err != nil {
			return err
		}
		r.Battle = bs
		r.Rewards = nil
		r.Services = nil
		r.Phase = PhaseBattle
		r.RewardNode = node.Type
	case NodeHarbor, NodeShrine:
		r.Services = r.generateServiceOptions(node)
		r.Rewards = nil
		r.PendingSigil = ""
		r.SigilAfter = ""
		if node.Type == NodeHarbor {
			r.Phase = PhaseHarbor
		} else {
			r.Phase = PhaseShrine
		}
	default:
		return fmt.Errorf("%w: unknown node type %s", ErrInvalidChoice, node.Type)
	}
	return nil
}

// BattleRules rebuilds the hook chain for the active battle.
func (r *RunState) BattleRules() core.Rules {
	if r == nil || r.Battle == nil {
		return core.Rules{}
	}
	rules := core.Rules{}
	enemy.Install(&rules, r.Battle.EnemyCfg)
	relic.Install(&rules, &r.Battle.State)
	return rules
}

// LegalActions returns all legal actions in the active battle.
func (r *RunState) LegalActions() []core.Action {
	if r == nil || r.Battle == nil || r.Phase != PhaseBattle {
		return nil
	}
	rules := r.BattleRules()
	return core.LegalActions(&r.Battle.State, rules)
}

// ApplyAction applies one player action, maintaining the per-turn undo stack.
// Any non-EndTurn action is undoable until the turn is actually ended.
func (r *RunState) ApplyAction(a core.Action) ([]core.Event, error) {
	if r.Phase != PhaseBattle || r.Battle == nil {
		return nil, ErrNotInBattle
	}
	bs := r.Battle
	if bs.State.Outcome != core.Ongoing {
		return nil, core.ErrBattleOver
	}
	rules := r.BattleRules()
	before := bs.State.Clone()
	ns, evs, err := core.Apply(bs.State, a, rules)
	if err != nil {
		return nil, err
	}
	bs.ActionLog = append(bs.ActionLog, LoggedAction{Round: before.Round, Action: a})
	if a.Type == core.ActionEndTurn {
		bs.Undo = nil
	} else {
		bs.Undo = append(bs.Undo, before)
	}
	bs.State = ns
	r.Scrolls = append([]core.ScrollID(nil), ns.Scrolls...)
	if ns.Outcome != core.Ongoing {
		bs.Undo = nil
	}
	return evs, nil
}

// Undo restores the snapshot before the last player action. Undo is only
// available while the battle is ongoing and before EndTurn clears the stack.
func (r *RunState) Undo() bool {
	if r == nil || r.Phase != PhaseBattle || r.Battle == nil {
		return false
	}
	bs := r.Battle
	if bs.State.Outcome != core.Ongoing || len(bs.Undo) == 0 {
		return false
	}
	bs.State = bs.Undo[len(bs.Undo)-1]
	bs.Undo = bs.Undo[:len(bs.Undo)-1]
	r.Scrolls = append([]core.ScrollID(nil), bs.State.Scrolls...)
	if n := len(bs.ActionLog); n > 0 && bs.ActionLog[n-1].Action.Type != core.ActionEndTurn {
		bs.ActionLog = bs.ActionLog[:n-1]
	}
	return true
}

// ShellReward computes the shell drop for a battle node.
func ShellReward(kind NodeType, act, cycle, scalePercent int) int {
	var base int
	switch kind {
	case NodeElite:
		base = 34 + 6*act + 6*cycle
	case NodeBoss:
		base = 65 + 10*act + 10*cycle
	default:
		base = 18 + 4*act + 4*cycle
	}
	return base * scalePercent / 100
}

func rewardRNG(r *RunState, node *MapNode, salt string) *rand.Rand {
	seed := int64(hash64(r.Seed, r.Act, r.Cycle, node.ID, node.Type, r.BattlesWon, salt))
	return rand.New(rand.NewSource(seed))
}

func shuffled[T any](rng *rand.Rand, in []T) []T {
	out := append([]T(nil), in...)
	rng.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
	return out
}

func (r *RunState) unownedStandardRelics(rareOnly bool) []core.RelicID {
	owned := map[core.RelicID]bool{}
	for _, id := range r.Relics {
		owned[id] = true
	}
	var out []core.RelicID
	for _, id := range relic.StandardRelics() {
		if owned[id] {
			continue
		}
		if rareOnly && !relic.IsRare(id) {
			continue
		}
		out = append(out, id)
	}
	return out
}

func (r *RunState) unownedCursedRelics() []core.RelicID {
	owned := map[core.RelicID]bool{}
	for _, id := range r.Relics {
		owned[id] = true
	}
	var out []core.RelicID
	for _, id := range relic.CursedRelics() {
		if !owned[id] {
			out = append(out, id)
		}
	}
	return out
}

func relicRewardOption(id core.RelicID) RewardOption {
	d := relic.MustRelic(id)
	return RewardOption{Kind: RewardRelic, RelicID: id, Title: d.Name, Desc: d.Desc, Icon: d.Icon}
}

// fallbackReward fills an empty reward card slot with Hull +1 when possible,
// otherwise with 20 tide shells.
func (r *RunState) fallbackReward(salt int) RewardOption {
	if r.Hull < r.HullMax {
		return RewardOption{Kind: RewardHeal, Amount: 1, Title: "船壳修复 +1", Desc: "修复 1 点船壳，不超过上限。", Icon: "ui/hull.png"}
	}
	return RewardOption{Kind: RewardShells, Amount: 20, Title: "潮汐贝 +20", Desc: "遗物池已不足，改发 20 枚潮汐贝。", Icon: "ui/tide_shell.png"}
}

// SignalAssignable reports whether sigil can legally be placed on at least one
// roster piece/slot without duplicating an existing sigil or exceeding 2 slots.
func (r *RunState) SignalAssignable(sig core.SigilID) bool {
	for i, rp := range r.Roster {
		if !relic.SigilCompatible(sig, rp.Kind) {
			continue
		}
		for _, slot := range SigilSlotsFor(rp) {
			if r.CanAssignSigil(i, slot, sig) {
				return true
			}
		}
	}
	return false
}

func (r *RunState) randomAssignableSigil(rng *rand.Rand) (core.SigilID, bool) {
	var choices []core.SigilID
	for _, s := range core.AllSigils {
		if r.SignalAssignable(s) {
			choices = append(choices, s)
		}
	}
	if len(choices) == 0 {
		return "", false
	}
	return choices[rng.Intn(len(choices))], true
}

// GenerateRewards builds the 3-card (or fallback-padded) reward set for a
// cleared node. Regular battles mix 2 relics + 1 sigil; elites and bosses offer
// rare relics and are padded with Hull +1 / shells when the pool runs dry.
func (r *RunState) GenerateRewards(node *MapNode) []RewardOption {
	rng := rewardRNG(r, node, "rewards")
	var opts []RewardOption
	if node.Type == NodeBattle {
		relics := shuffled(rng, r.unownedStandardRelics(false))
		for i := 0; i < 2; i++ {
			if i < len(relics) {
				opts = append(opts, relicRewardOption(relics[i]))
			} else {
				opts = append(opts, r.fallbackReward(i))
			}
		}
		if sig, ok := r.randomAssignableSigil(rng); ok {
			d := relic.MustSigil(sig)
			opts = append(opts, RewardOption{Kind: RewardSigil, SigilID: sig, Title: "刻印 · " + d.Name, Desc: d.Desc + "领取后选择棋子镶嵌。", Icon: d.Icon})
		} else {
			opts = append(opts, r.fallbackReward(2))
		}
		return opts
	}
	// Elite and Boss: rare relic pool first, then any remaining relics, then fallbacks.
	pool := shuffled(rng, r.unownedStandardRelics(true))
	for _, id := range shuffled(rng, r.unownedStandardRelics(false)) {
		found := false
		for _, p := range pool {
			if p == id {
				found = true
				break
			}
		}
		if !found {
			pool = append(pool, id)
		}
	}
	for i := 0; i < 3; i++ {
		if i < len(pool) {
			opts = append(opts, relicRewardOption(pool[i]))
		} else {
			opts = append(opts, r.fallbackReward(i))
		}
	}
	return opts
}

// FinishBattle must be called once when the active battle has an Outcome.
// On defeat it banks the run's shells into save; on victory it grants shells,
// boss repairs, prepares rewards and advances the phase.
func (r *RunState) FinishBattle(save *SaveData) (*BattleResult, error) {
	if r.Phase != PhaseBattle || r.Battle == nil {
		return nil, ErrNotInBattle
	}
	bs := r.Battle
	st := bs.State
	if st.Outcome == core.Ongoing {
		return nil, fmt.Errorf("%w: battle still ongoing", ErrInvalidChoice)
	}
	node, ok := r.Map.Node(bs.NodeID)
	if !ok {
		return nil, fmt.Errorf("%w: battle node missing", ErrInvalidChoice)
	}
	res := &BattleResult{
		Outcome: st.Outcome, NodeType: node.Type, EncounterName: bs.EncounterName,
		Act: r.Act, Cycle: r.Cycle, HullMax: r.HullMax,
	}
	r.Hull = st.Hull
	res.Hull = r.Hull
	// Scrolls are one-use consumables: keep the persistent run inventory in sync
	// with the battle state that actually consumed them.
	r.Scrolls = append([]core.ScrollID(nil), st.Scrolls...)
	r.Battle = nil
	if st.Outcome == core.Defeat {
		r.Phase = PhaseDefeat
		r.DefeatReason = st.LossReason
		res.Reason = st.LossReason
		if save != nil {
			banked := r.Shells
			save.Shells += banked
			r.Shells = 0
			res.ShellsBanked = banked
			res.BankedToSave = true
			if r.Cycle > save.BestEndlessCycle {
				save.BestEndlessCycle = r.Cycle
			}
		}
		return res, nil
	}

	// Victory.
	r.BattlesWon++
	dif := DifficultyFor(r)
	gained := ShellReward(node.Type, r.Act, r.Cycle, dif.RewardScalePercent())
	r.Shells += gained
	res.ShellsGained = gained
	res.BossDefeated = node.Type == NodeBoss
	if node.Type == NodeBoss {
		r.Hull = min(r.HullMax, r.Hull+1)
		res.Hull = r.Hull
	}
	r.RewardNode = node.Type
	r.Rewards = r.GenerateRewards(node)
	res.RewardsPrepared = true
	r.Phase = PhaseReward
	return res, nil
}

// SkipReward forgoes the remaining reward cards and leaves the node.
func (r *RunState) SkipReward(save *SaveData) error {
	if r.Phase != PhaseReward {
		return fmt.Errorf("%w: no reward to skip", ErrInvalidChoice)
	}
	r.advanceAfterNode(save)
	return nil
}

// ApplyRewardChoice claims one reward card by index.
func (r *RunState) ApplyRewardChoice(save *SaveData, idx int) error {
	if r.Phase != PhaseReward {
		return fmt.Errorf("%w: no reward pending", ErrInvalidChoice)
	}
	if idx < 0 || idx >= len(r.Rewards) {
		return fmt.Errorf("%w: reward index", ErrInvalidChoice)
	}
	opt := r.Rewards[idx]
	switch opt.Kind {
	case RewardRelic:
		if opt.RelicID == "" {
			return fmt.Errorf("%w: empty relic", ErrInvalidChoice)
		}
		for _, id := range r.Relics {
			if id == opt.RelicID {
				return fmt.Errorf("%w: relic already owned", ErrInvalidChoice)
			}
		}
		r.Relics = append(r.Relics, opt.RelicID)
		r.advanceAfterNode(save)
	case RewardSigil:
		if opt.SigilID == "" || !r.SignalAssignable(opt.SigilID) {
			return fmt.Errorf("%w: sigil not assignable", ErrInvalidChoice)
		}
		r.PendingSigil = opt.SigilID
		r.SigilAfter = SigilAfterReward
		r.Phase = PhaseSigilAssign
	case RewardHeal:
		r.Hull = min(r.HullMax, r.Hull+max(1, opt.Amount))
		r.advanceAfterNode(save)
	case RewardShells:
		r.Shells += opt.Amount
		r.advanceAfterNode(save)
	default:
		return fmt.Errorf("%w: unknown reward kind", ErrInvalidChoice)
	}
	return nil
}

// SigilSlotsFor returns the valid slot indexes for a roster piece: empty slots
// (append) and, when full, the two replaceable slots.
func SigilSlotsFor(rp RunPiece) []int {
	n := len(rp.Sigils)
	if n < 2 {
		return []int{0, 1}
	}
	return []int{0, 1}
}

// CanAssignSigil reports whether sigil can be put in slot of roster[pieceIdx].
func (r *RunState) CanAssignSigil(pieceIdx, slot int, sig core.SigilID) bool {
	if pieceIdx < 0 || pieceIdx >= len(r.Roster) {
		return false
	}
	rp := r.Roster[pieceIdx]
	if !relic.SigilCompatible(sig, rp.Kind) {
		return false
	}
	n := len(rp.Sigils)
	if slot < 0 || slot > 1 || slot > n {
		return false
	}
	for i, existing := range rp.Sigils {
		if i != slot && existing == sig {
			return false
		}
	}
	return true
}

// AssignSigil places the pending sigil from a reward/harbor flow onto a piece.
func (r *RunState) AssignSigil(save *SaveData, pieceIdx, slot int) error {
	if r.Phase != PhaseSigilAssign || r.PendingSigil == "" {
		return fmt.Errorf("%w: no sigil pending", ErrInvalidChoice)
	}
	if !r.CanAssignSigil(pieceIdx, slot, r.PendingSigil) {
		return fmt.Errorf("%w: cannot place sigil there", ErrInvalidChoice)
	}
	rp := &r.Roster[pieceIdx]
	if slot == len(rp.Sigils) {
		rp.Sigils = append(rp.Sigils, r.PendingSigil)
	} else {
		rp.Sigils[slot] = r.PendingSigil
	}
	r.PendingSigil = ""
	r.SigilAfter = ""
	r.advanceAfterNode(save)
	return nil
}

// CancelSigilAssignment backs out of the sigil-placement step without spending
// the pending sigil and returns to the reward or service page that offered it.
func (r *RunState) CancelSigilAssignment() error {
	if r.Phase != PhaseSigilAssign {
		return fmt.Errorf("%w: no sigil assignment in progress", ErrInvalidChoice)
	}
	switch r.SigilAfter {
	case SigilAfterReward:
		r.PendingSigil = ""
		r.SigilAfter = ""
		r.Phase = PhaseReward
	case SigilAfterService:
		r.PendingSigil = ""
		r.SigilAfter = ""
		if n := r.CurrentNode(); n != nil && n.Type == NodeShrine {
			r.Phase = PhaseShrine
		} else {
			r.Phase = PhaseHarbor
		}
	default:
		r.PendingSigil = ""
		r.SigilAfter = ""
		r.Phase = PhaseReward
	}
	return nil
}

// PendingAssignmentContext returns what happens after the pending sigil is placed.
func (r *RunState) PendingAssignmentContext() SigilAfter { return r.SigilAfter }

func (r *RunState) generateServiceOptions(node *MapNode) []ServiceOption {
	rng := rewardRNG(r, node, "service")
	if node.Type == NodeHarbor {
		dif := DifficultyFor(r)
		heal := max(1, dif.Asc.HarborHeal)
		opts := []ServiceOption{{
			Kind: ServiceHeal, Enabled: true, Amount: heal,
			Title: fmt.Sprintf("修复船壳 +%d", heal),
			Desc:  fmt.Sprintf("当前船壳 %d/%d，修复后不超过上限。", r.Hull, r.HullMax),
			Icon:  "ui/hull.png",
		}}
		if sig, ok := r.randomAssignableSigil(rng); ok {
			d := relic.MustSigil(sig)
			opts = append(opts, ServiceOption{
				Kind: ServiceSigil, Enabled: true, SigilID: sig,
				Title: "镶嵌刻印 · " + d.Name,
				Desc:  d.Desc + "（选择 1 枚棋子与槽位）",
				Icon:  d.Icon,
			})
		}
		return opts
	}
	// Shrine: scroll vs. sacrifice for a curse relic.
	opts := make([]ServiceOption, 0, 2)
	if len(r.Scrolls) < 2 {
		scrolls := append([]core.ScrollID(nil), core.AllScrolls...)
		sc := scrolls[rng.Intn(len(scrolls))]
		d := relic.MustScroll(sc)
		opts = append(opts, ServiceOption{
			Kind: ServiceScroll, Enabled: true, ScrollID: sc,
			Title: "潮汐术 · " + d.Name,
			Desc:  d.Desc + fmt.Sprintf("（当前携带 %d/2，不占行动次数）", len(r.Scrolls)),
			Icon:  d.Icon,
		})
	} else {
		opts = append(opts, ServiceOption{Kind: ServiceScroll, Enabled: false, Title: "潮汐术卷轴", Desc: "卷轴槽已满（2/2）。", Icon: "scrolls/scroll_raise.png"})
	}
	curses := r.unownedCursedRelics()
	if r.Hull > 1 && len(curses) > 0 {
		curse := curses[rng.Intn(len(curses))]
		d := relic.MustRelic(curse)
		opts = append(opts, ServiceOption{
			Kind: ServiceCurse, Enabled: true, RelicID: curse,
			Title: "献祭 1 点船壳 · " + d.Name,
			Desc:  d.Desc + "（Hull -1，换取此诅咒遗物）",
			Icon:  d.Icon,
		})
	} else if len(curses) == 0 {
		opts = append(opts, ServiceOption{Kind: ServiceCurse, Enabled: false, Title: "诅咒遗物", Desc: "已拥有全部诅咒遗物。", Icon: "relics/relic_curse.png"})
	} else {
		opts = append(opts, ServiceOption{Kind: ServiceCurse, Enabled: false, Title: "献祭船壳", Desc: "船壳仅剩 1 点，无法献祭。", Icon: "relics/relic_curse.png"})
	}
	anyEnabled := false
	for _, o := range opts {
		if o.Enabled {
			anyEnabled = true
		}
	}
	if !anyEnabled {
		return []ServiceOption{{Kind: ServiceLeave, Enabled: true, Title: "离开神龛", Desc: "没有可用的卷轴或献祭，转身离开。", Icon: "nodes/node_shrine.png"}}
	}
	return opts
}

// ApplyServiceChoice resolves one harbor/shrine option. The sigil option moves
// to the dedicated assignment phase before the node is left.
func (r *RunState) ApplyServiceChoice(save *SaveData, idx int) error {
	if r.Phase != PhaseHarbor && r.Phase != PhaseShrine {
		return fmt.Errorf("%w: not at a service node", ErrInvalidChoice)
	}
	if idx < 0 || idx >= len(r.Services) {
		return fmt.Errorf("%w: service index", ErrInvalidChoice)
	}
	opt := r.Services[idx]
	if !opt.Enabled {
		return fmt.Errorf("%w: option disabled", ErrInvalidChoice)
	}
	switch opt.Kind {
	case ServiceHeal:
		r.Hull = min(r.HullMax, r.Hull+max(1, opt.Amount))
		r.advanceAfterNode(save)
	case ServiceSigil:
		if opt.SigilID == "" || !r.SignalAssignable(opt.SigilID) {
			return fmt.Errorf("%w: sigil not assignable", ErrInvalidChoice)
		}
		r.PendingSigil = opt.SigilID
		r.SigilAfter = SigilAfterService
		r.Phase = PhaseSigilAssign
	case ServiceScroll:
		if len(r.Scrolls) >= 2 || opt.ScrollID == "" {
			return fmt.Errorf("%w: scroll slots full", ErrInvalidChoice)
		}
		r.Scrolls = append(r.Scrolls, opt.ScrollID)
		r.advanceAfterNode(save)
	case ServiceCurse:
		if r.Hull <= 1 || opt.RelicID == "" {
			return fmt.Errorf("%w: cannot sacrifice", ErrInvalidChoice)
		}
		for _, id := range r.Relics {
			if id == opt.RelicID {
				return fmt.Errorf("%w: curse already owned", ErrInvalidChoice)
			}
		}
		r.Hull--
		r.Relics = append(r.Relics, opt.RelicID)
		r.advanceAfterNode(save)
	case ServiceLeave:
		r.advanceAfterNode(save)
	default:
		return fmt.Errorf("%w: unknown service kind", ErrInvalidChoice)
	}
	return nil
}

// advanceAfterNode completes the current node and transitions to the map,
// the next act, Endless Tide or the run-victory screen.
func (r *RunState) advanceAfterNode(save *SaveData) {
	node := r.CurrentNode()
	r.Battle = nil
	r.Rewards = nil
	r.Services = nil
	r.PendingSigil = ""
	r.SigilAfter = ""
	r.RewardNode = ""
	if node == nil {
		r.Phase = PhaseMap
		return
	}
	node.Cleared = true
	if node.Type != NodeBoss {
		r.Phase = PhaseMap
		return
	}
	if r.Act < 3 {
		r.Act++
		r.Map = NewActMap(r.Seed, r.Act, r.Cycle)
		r.Position = -1
		r.Phase = PhaseMap
		return
	}
	if r.Endless {
		r.Cycle++
		r.Act = 1
		r.Map = NewActMap(r.Seed, r.Act, r.Cycle)
		r.Position = -1
		r.Phase = PhaseMap
		if save != nil && r.Cycle > save.BestEndlessCycle {
			save.BestEndlessCycle = r.Cycle
		}
		return
	}
	// Main run completed: bank the shells now so quitting the victory screen
	// (or starting a new run) cannot lose them. Endless earnings stay unbanked.
	if save != nil {
		save.Shells += r.Shells
		r.Shells = 0
		save.TotalWins++
	}
	r.Phase = PhaseRunVictory
}

// EnterEndless continues a completed main run into Endless Tide cycle 1.
func (r *RunState) EnterEndless() error {
	if r.Phase != PhaseRunVictory {
		return fmt.Errorf("%w: run is not awaiting a victory decision", ErrInvalidChoice)
	}
	r.Endless = true
	r.Cycle = 1
	r.Act = 1
	r.Map = NewActMap(r.Seed, r.Act, r.Cycle)
	r.Position = -1
	r.Phase = PhaseMap
	r.DefeatReason = ""
	return nil
}

// SortedRelicIDs is a small helper for deterministic displays/tests.
func SortedRelicIDs(ids []core.RelicID) []core.RelicID {
	out := append([]core.RelicID(nil), ids...)
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}
