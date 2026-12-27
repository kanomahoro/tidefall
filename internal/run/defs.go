// Package run implements Tidefall's roguelike run state machine, branching
// act maps, encounter composition, reward pools, services and local saves.
package run

import (
	"errors"
	"fmt"

	"tidefall/internal/core"
)

// FleetID identifies one of the four playable fleets.
type FleetID string

const (
	FleetBalanced FleetID = "balanced"
	FleetBreaker  FleetID = "breaker"
	FleetScholars FleetID = "scholars"
	FleetWatch    FleetID = "watch"
)

// FleetPiece is one starting piece plus its intrinsic sigils.
type FleetPiece struct {
	Kind   core.PieceKind
	Sigils []core.SigilID
}

// FleetDef describes a fleet and its unlock cost.
type FleetDef struct {
	ID           FleetID
	Name         string
	Tagline      string
	Desc         string
	Pieces       []FleetPiece
	AnchorArmor  int
	BuiltInRelic core.RelicID
	UnlockCost   int
	Icon         string
}

var fleetDefs = []FleetDef{
	{
		ID: FleetBalanced, Name: "均衡舰队", Tagline: "默认 · 全能", UnlockCost: 0,
		Desc: "锚卫 + 撞角 + 跃迁 +\n汐师。无自带特性，\n适应所有流派。",
		Pieces: []FleetPiece{
			{Kind: core.PieceAnchor}, {Kind: core.PieceRam}, {Kind: core.PieceSkip}, {Kind: core.PieceWave},
		},
		AnchorArmor: 1,
		Icon:        "pieces/anchor.png",
	},
	{
		ID: FleetBreaker, Name: "破浪强攻队", Tagline: "贝壳解锁 · 强攻", UnlockCost: 80,
		Desc: "锚卫、双撞角、跃迁。\n自带「碎礁之角」，\n把高地撞成深水。",
		Pieces: []FleetPiece{
			{Kind: core.PieceAnchor}, {Kind: core.PieceRam}, {Kind: core.PieceRam}, {Kind: core.PieceSkip},
		},
		AnchorArmor:  1,
		BuiltInRelic: core.RelicReefHorn,
		Icon:         "pieces/ram.png",
	},
	{
		ID: FleetScholars, Name: "控潮学者队", Tagline: "贝壳解锁 · 控场", UnlockCost: 140,
		Desc: "锚卫、双汐师、跃迁。\n两名汐师自带「斜流」\n刻印，水流可沿\n斜线释放。",
		Pieces: []FleetPiece{
			{Kind: core.PieceAnchor},
			{Kind: core.PieceWave, Sigils: []core.SigilID{core.SigilDiagWave}},
			{Kind: core.PieceWave, Sigils: []core.SigilID{core.SigilDiagWave}},
			{Kind: core.PieceSkip},
		},
		AnchorArmor: 1,
		Icon:        "pieces/wave.png",
	},
	{
		ID: FleetWatch, Name: "孤岛守望队", Tagline: "贝壳解锁 · 献祭", UnlockCost: 200,
		Desc: "锚卫（护盾 2）+ 撞角\n+ 汐师。自带遗物\n「沉船余烬」，以落水\n换取额外行动。",
		Pieces: []FleetPiece{
			{Kind: core.PieceAnchor}, {Kind: core.PieceRam}, {Kind: core.PieceWave},
		},
		AnchorArmor:  2,
		BuiltInRelic: core.RelicWreckEmber,
		Icon:         "pieces/skip.png",
	},
}

func FleetDefs() []FleetDef {
	out := make([]FleetDef, len(fleetDefs))
	for i, f := range fleetDefs {
		out[i] = f
		out[i].Pieces = append([]FleetPiece(nil), f.Pieces...)
	}
	return out
}

func LookupFleet(id FleetID) (FleetDef, bool) {
	for _, f := range fleetDefs {
		if f.ID == id {
			return f, true
		}
	}
	return FleetDef{}, false
}

func DefaultUnlockedFleets() []string { return []string{string(FleetBalanced)} }

// AscensionCost returns the shell price to unlock tier next (1..10).
func AscensionCost(next int) int {
	if next < 1 || next > 10 {
		return 0
	}
	return 30 + 20*next
}

// AscensionMods is the cumulative modifier table for Ascension 1..10.
type AscensionMods struct {
	Tier           int
	EliteArmor     int // +Armor for elite enemies
	HarborHeal     int // repaired Hull at a harbor
	ExtraCannon    int // extra cannons in non-boss battles
	FirstTideRound int // first tide round (3, or 2 at A4)
	BossHP         int // +Max HP for bosses
	EnemyPush      int // +push distance for enemy intents
	StartHull      int // starting Hull
	NonBossArmor   int // +Armor for all non-boss enemies
	AllEnemyArmor  int // +Armor for every enemy including bosses
	ShellPercent   int // reward scaling in percent (100 = full)
}

// Ascension returns the cumulative modifiers for a tier (0..10).
func Ascension(tier int) AscensionMods {
	tier = min(10, max(0, tier))
	m := AscensionMods{Tier: tier, HarborHeal: 2, FirstTideRound: 3, StartHull: 5, ShellPercent: 100}
	if tier >= 1 {
		m.EliteArmor++
	}
	if tier >= 2 {
		m.HarborHeal = 1
	}
	if tier >= 3 {
		m.ExtraCannon++
	}
	if tier >= 4 {
		m.FirstTideRound = 2
	}
	if tier >= 5 {
		m.BossHP++
	}
	if tier >= 6 {
		m.EnemyPush++
	}
	if tier >= 7 {
		m.StartHull = 4
	}
	if tier >= 8 {
		m.NonBossArmor++
	}
	if tier >= 9 {
		m.ShellPercent = 75
	}
	if tier >= 10 {
		m.BossHP++
		m.AllEnemyArmor++
	}
	return m
}

// AscensionLabel returns a short Chinese description of one tier's new rule.
func AscensionLabel(tier int) string {
	switch tier {
	case 1:
		return "精英敌人额外获得 1 层护盾"
	case 2:
		return "避风港修复量从 2 降为 1"
	case 3:
		return "每场非 Boss 战斗额外出现 1 名藤壶炮手"
	case 4:
		return "首次涨潮提前到第 2 回合（之后每 3 回合）"
	case 5:
		return "所有 Boss 最大生命 +1"
	case 6:
		return "敌方意图推挤距离 +1"
	case 7:
		return "起始船壳从 5 降为 4"
	case 8:
		return "所有非 Boss 敌人额外获得 1 层护盾"
	case 9:
		return "战斗潮汐贝奖励降低 25%"
	case 10:
		return "Boss 最大生命再 +1，且所有敌人额外获得 1 层护盾"
	default:
		return "无进阶修正"
	}
}

// EndlessBonus describes scaling for an Endless Tide cycle (1+).
type EndlessBonus struct {
	Cycle        int
	NonBossArmor int
	BossHP       int
	PushBonus    int
	ShellPercent int
}

// Endless returns cumulative Endless modifiers for a cycle count.
func Endless(cycle int) EndlessBonus {
	if cycle < 1 {
		return EndlessBonus{ShellPercent: 100}
	}
	return EndlessBonus{
		Cycle:        cycle,
		NonBossArmor: min(2, cycle),
		BossHP:       min(3, cycle),
		PushBonus:    min(1, cycle/2),
		ShellPercent: 100 + 25*min(4, cycle),
	}
}

// DifficultyConfig is the combined difficulty snapshot used to build battles.
type DifficultyConfig struct {
	Asc  AscensionMods
	End  EndlessBonus
	Tier int
}

// DifficultyFor computes active difficulty for a run state.
func DifficultyFor(r *RunState) DifficultyConfig {
	return DifficultyConfig{Asc: Ascension(r.Ascension), End: Endless(r.Cycle), Tier: r.Ascension}
}

// EnemyPushBonus is extra push distance for enemy intents.
func (d DifficultyConfig) EnemyPushBonus() int { return d.Asc.EnemyPush + d.End.PushBonus }

// SummonArmor is the Armor granted to a boss-summoned cannon.
func (d DifficultyConfig) SummonArmor(elite bool) int {
	n := d.Asc.NonBossArmor + d.Asc.AllEnemyArmor + d.End.NonBossArmor
	if elite {
		n += d.Asc.EliteArmor
	}
	return n
}

// RewardScalePercent is the shell reward multiplier after Ascension and Endless.
func (d DifficultyConfig) RewardScalePercent() int {
	return d.Asc.ShellPercent * d.End.ShellPercent / 100
}

// Errors returned by run operations.
var (
	ErrNotEnoughShells = errors.New("not enough tide shells")
	ErrLocked          = errors.New("content is locked")
	ErrInvalidChoice   = errors.New("invalid choice")
	ErrNotInBattle     = errors.New("not in a battle")
	ErrNoUndo          = errors.New("nothing to undo")
)

// SaveData is the persistent meta progression stored in save.json.
type SaveData struct {
	Version           int      `json:"version"`
	Shells            int      `json:"shells"`
	UnlockedFleets    []string `json:"unlocked_fleets"`
	AscensionUnlocked int      `json:"ascension_unlocked"`
	ClearedDaily      []string `json:"cleared_daily,omitempty"`
	TutorialDone      bool     `json:"tutorial_done,omitempty"`
	FirstFleet        string   `json:"first_fleet,omitempty"` // fleet selected on first visit to fleet select
	BestEndlessCycle  int      `json:"best_endless_cycle,omitempty"`
	TotalRuns         int      `json:"total_runs,omitempty"`
	TotalWins         int      `json:"total_wins,omitempty"`
	Settings          Settings `json:"settings"`
}

// Settings holds persistent audio/display preferences.
type Settings struct {
	BGMVolume  float64 `json:"bgm_volume"`
	SFXVolume  float64 `json:"sfx_volume"`
	Muted      bool    `json:"muted"`
	Fullscreen bool    `json:"fullscreen"`
}

// DefaultSave returns a pristine save file. Unlockable fleets are deliberately
// absent from UnlockedFleets until purchased.
func DefaultSave() *SaveData {
	return &SaveData{
		Version:        1,
		Shells:         0,
		UnlockedFleets: DefaultUnlockedFleets(),
		Settings: Settings{
			BGMVolume: 0.55,
			SFXVolume: 0.80,
		},
	}
}

// Normalize repairs nil slices/zero values after loading or corruption fallback.
func (s *SaveData) Normalize() {
	if s.Version == 0 {
		s.Version = 1
	}
	if len(s.UnlockedFleets) == 0 {
		s.UnlockedFleets = DefaultUnlockedFleets()
	}
	if !s.HasFleet(FleetBalanced) {
		s.UnlockedFleets = append([]string{string(FleetBalanced)}, s.UnlockedFleets...)
	}
	seen := map[string]bool{}
	var clean []string
	for _, id := range s.UnlockedFleets {
		if seen[id] {
			continue
		}
		if _, ok := LookupFleet(FleetID(id)); ok {
			clean = append(clean, id)
			seen[id] = true
		}
	}
	if !seen[string(FleetBalanced)] {
		clean = append([]string{string(FleetBalanced)}, clean...)
	}
	s.UnlockedFleets = clean
	if s.Shells < 0 {
		s.Shells = 0
	}
	s.AscensionUnlocked = min(10, max(0, s.AscensionUnlocked))
	// Zero is a valid volume (silent); only clamp out-of-range values.
	s.Settings.BGMVolume = min(1, max(0, s.Settings.BGMVolume))
	s.Settings.SFXVolume = min(1, max(0, s.Settings.SFXVolume))
}

func (s *SaveData) HasFleet(id FleetID) bool {
	if s == nil {
		return false
	}
	for _, x := range s.UnlockedFleets {
		if x == string(id) {
			return true
		}
	}
	return false
}

// UnlockFleet spends shells to unlock a fleet. It returns the remaining shells.
func (s *SaveData) UnlockFleet(id FleetID) error {
	def, ok := LookupFleet(id)
	if !ok {
		return fmt.Errorf("%w: unknown fleet", ErrInvalidChoice)
	}
	if s.HasFleet(id) {
		return fmt.Errorf("%w: fleet already unlocked", ErrInvalidChoice)
	}
	if s.Shells < def.UnlockCost {
		return fmt.Errorf("%w: need %d, have %d", ErrNotEnoughShells, def.UnlockCost, s.Shells)
	}
	s.Shells -= def.UnlockCost
	s.UnlockedFleets = append(s.UnlockedFleets, string(id))
	return nil
}

// UnlockNextAscension spends shells to unlock the next Ascension tier.
func (s *SaveData) UnlockNextAscension() error {
	if s.AscensionUnlocked >= 10 {
		return fmt.Errorf("%w: all ascensions unlocked", ErrInvalidChoice)
	}
	next := s.AscensionUnlocked + 1
	cost := AscensionCost(next)
	if s.Shells < cost {
		return fmt.Errorf("%w: need %d, have %d", ErrNotEnoughShells, cost, s.Shells)
	}
	s.Shells -= cost
	s.AscensionUnlocked = next
	return nil
}

// HasDailyCleared reports whether the daily date (YYYYMMDD) is already cleared.
func (s *SaveData) HasDailyCleared(date string) bool {
	for _, d := range s.ClearedDaily {
		if d == date {
			return true
		}
	}
	return false
}

// MarkDailyCleared records a daily completion; it returns true only the first time.
func (s *SaveData) MarkDailyCleared(date string) bool {
	if s.HasDailyCleared(date) {
		return false
	}
	s.ClearedDaily = append(s.ClearedDaily, date)
	return true
}

// FirstFleetSelected reports whether the player has already made a first fleet
// choice (used to default the tutorial checkbox on first visit).
func (s *SaveData) FirstFleetSelected() bool { return s.FirstFleet != "" }
