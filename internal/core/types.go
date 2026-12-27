// Package core implements Tidefall's deterministic, UI-independent rules engine.
//
// The package deliberately imports no third-party code and never touches
// Ebitengine. Every state transition is expressed as Apply(state, action) and
// returns an ordered event stream that the presentation layer turns into
// animations and sounds.
package core

import "fmt"

const BoardSize = 6

// Terrain is the complete terrain model: each cell is represented directly by
// its block height.
type Terrain uint8

const (
	Water Terrain = iota
	Land
	High
)

func (t Terrain) String() string {
	switch t {
	case Water:
		return "深水"
	case Land:
		return "平地"
	case High:
		return "高地"
	default:
		return "未知"
	}
}

// Pos is a board coordinate. Rows grow from north to south, columns west to east.
type Pos struct {
	R int `json:"r"`
	C int `json:"c"`
}

func (p Pos) Valid() bool { return p.R >= 0 && p.R < BoardSize && p.C >= 0 && p.C < BoardSize }
func (p Pos) Add(d Pos) Pos {
	return Pos{p.R + d.R, p.C + d.C}
}
func (p Pos) Sub(d Pos) Pos {
	return Pos{p.R - d.R, p.C - d.C}
}
func (p Pos) Eq(q Pos) bool { return p == q }
func (p Pos) String() string {
	return fmt.Sprintf("(%d,%d)", p.R, p.C)
}

// Ring returns the fixed concentric ring used by the normal tide.
func (p Pos) Ring() int {
	r := min(p.R, p.C, BoardSize-1-p.R, BoardSize-1-p.C)
	if r < 0 {
		return -1
	}
	return r
}

// IsCenter reports whether p lies in the central 2x2 area.
func (p Pos) IsCenter() bool {
	return p.R >= 2 && p.R <= 3 && p.C >= 2 && p.C <= 3
}

// Cardinal directions. The order is the canonical deterministic iteration order.
var (
	DirUp    = Pos{-1, 0}
	DirDown  = Pos{1, 0}
	DirLeft  = Pos{0, -1}
	DirRight = Pos{0, 1}
)

var Dir4 = []Pos{DirUp, DirDown, DirLeft, DirRight}

// Dir8 adds diagonals in deterministic order.
var Dir8 = []Pos{
	{-1, 0}, {1, 0}, {0, -1}, {0, 1},
	{-1, -1}, {-1, 1}, {1, -1}, {1, 1},
}

func Abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func Sign(x int) int {
	switch {
	case x < 0:
		return -1
	case x > 0:
		return 1
	default:
		return 0
	}
}

func UnitDir(from, to Pos) (Pos, bool) {
	dr, dc := to.R-from.R, to.C-from.C
	if dr == 0 && dc == 0 {
		return Pos{}, false
	}
	if dr != 0 && dc != 0 && Abs(dr) != Abs(dc) {
		return Pos{}, false
	}
	return Pos{Sign(dr), Sign(dc)}, true
}

func OrthAdjacent(a, b Pos) bool {
	d := Abs(a.R-b.R) + Abs(a.C-b.C)
	return d == 1
}

func Adjacent8(a, b Pos) bool {
	dr, dc := Abs(a.R-b.R), Abs(a.C-b.C)
	return dr <= 1 && dc <= 1 && !(dr == 0 && dc == 0)
}

func InBounds(p Pos) bool { return p.Valid() }

// Team determines friend/foe/neutral relationships.
type Team uint8

const (
	TeamPlayer Team = iota
	TeamEnemy
	TeamNeutral
)

// PieceKind identifies every unit and boss in the game.
type PieceKind string

const (
	PieceAnchor  PieceKind = "anchor"
	PieceRam     PieceKind = "ram"
	PieceSkip    PieceKind = "skip"
	PieceWave    PieceKind = "wave"
	PieceCannon  PieceKind = "cannon"
	PieceCrab    PieceKind = "crab"
	PieceStrider PieceKind = "strider"
	PieceSeaMine PieceKind = "sea_mine"
	PiecePincer  PieceKind = "boss_pincer"
	PieceVortex  PieceKind = "boss_vortex"
	PieceEye     PieceKind = "boss_eye"
)

func (k PieceKind) IsPlayer() bool {
	switch k {
	case PieceAnchor, PieceRam, PieceSkip, PieceWave:
		return true
	}
	return false
}

func (k PieceKind) IsBoss() bool {
	switch k {
	case PiecePincer, PieceVortex, PieceEye:
		return true
	}
	return false
}

func (k PieceKind) IsEnemyCore() bool { return !k.IsPlayer() && k != PieceSeaMine }

// Piece is a living or defeated unit. Dead pieces remain in BattleState.Pieces
// so references from locked intents and statistics stay valid and stable.
type Piece struct {
	ID          int       `json:"id"`
	Kind        PieceKind `json:"kind"`
	Team        Team      `json:"team"`
	Pos         Pos       `json:"pos"`
	Alive       bool      `json:"alive"`
	Armor       int       `json:"armor"`
	MaxArmor    int       `json:"max_armor"`
	HP          int       `json:"hp"`
	MaxHP       int       `json:"max_hp"`
	Sigils      []SigilID `json:"sigils,omitempty"`
	Acted       int       `json:"acted"` // actions taken in the current player round
	SummonRound int       `json:"summon_round,omitempty"`
	Fixed       bool      `json:"fixed,omitempty"` // ghost boss (Vortex), never blocks or moves
	Elite       bool      `json:"elite,omitempty"`
	Affix       string    `json:"affix,omitempty"` // "shield" / "hydro"
}

func (p Piece) HasSigil(s SigilID) bool {
	for _, x := range p.Sigils {
		if x == s {
			return true
		}
	}
	return false
}

func (p Piece) SigilCount(s SigilID) int {
	n := 0
	for _, x := range p.Sigils {
		if x == s {
			n++
		}
	}
	return n
}

// Cause explains why something happened. It is carried on events and marks.
type Cause string

const (
	CauseMove       Cause = "move"
	CauseRam        Cause = "ram"
	CauseWave       Cause = "wave"
	CauseWaveEcho   Cause = "wave_echo"
	CauseLeapStrike Cause = "leap_strike"
	CauseQuake      Cause = "quake"
	CauseEnemyPush  Cause = "enemy_push"
	CauseChain      Cause = "chain"
	CauseCrabRecoil Cause = "crab_recoil"
	CauseMine       Cause = "mine"
	CauseBossSlam   Cause = "boss_slam"
	CauseBossSweep  Cause = "boss_sweep"
	CauseBossShock  Cause = "boss_shock"
	CauseVortexPull Cause = "vortex_pull"
	CauseVortex     Cause = "vortex"
	CauseTide       Cause = "tide"
	CauseCurse      Cause = "curse"
	CauseRaise      Cause = "raise"
	CauseScroll     Cause = "scroll"
	CauseRecoil     Cause = "recoil"
	CauseReefHorn   Cause = "reef_horn"
)

// Outcome is the battle result.
type Outcome uint8

const (
	Ongoing Outcome = iota
	Victory
	Defeat
)

// Tile is one piece of temporary state produced by an intent or attack.
// A row sweep or a wave can affect several tiles at once.
type Tile struct {
	Pos Pos `json:"pos"`
	Dir Pos `json:"dir,omitempty"`
}

// IntentType enumerates all telegraphable enemy plans.
type IntentType string

const (
	IntentPush       IntentType = "push"        // stationary directional shove at Target
	IntentMovePush   IntentType = "move_push"   // walk along Path, then shove Target
	IntentLeapPush   IntentType = "leap_push"   // single leap to Path[0], then shove Target
	IntentRowSweep   IntentType = "row_sweep"   // boss sweeps Cells in Dir
	IntentSlam       IntentType = "slam"        // boss cracks Cells (non-tide drops)
	IntentVortexPull IntentType = "vortex_pull" // pulls every piece one step toward the vortex
	IntentSummon     IntentType = "summon"      // boss summons a cannon
)

// Intent is a fully locked enemy action. Seq is the visible execution badge (1..n).
type Intent struct {
	Seq      int        `json:"seq"`
	ActorID  int        `json:"actor_id"`
	Kind     IntentType `json:"kind"`
	Origin   Pos        `json:"origin"`
	Path     []Pos      `json:"path,omitempty"`
	Target   Pos        `json:"target,omitempty"`
	TargetID int        `json:"target_id,omitempty"`
	Dir      Pos        `json:"dir,omitempty"`
	Amount   int        `json:"amount,omitempty"`
	Cells    []Pos      `json:"cells,omitempty"`
	CellDirs []Pos      `json:"cell_dirs,omitempty"`
	Note     string     `json:"note,omitempty"`
}

// ActionType enumerates every deliberate player input.
type ActionType uint8

const (
	ActionMove ActionType = iota + 1
	ActionRaise
	ActionWave
	ActionEndTurn
	ActionScrollRaise
	ActionScrollSwap
	ActionScrollEbb
	ActionScrollQuake
)

// WaveMode selects how a Wave skill resolves.
type WaveMode uint8

const (
	WavePush WaveMode = iota
	WavePull
	WaveStrike // direct hit on the Vortex boss
)

// Action is the complete description of one player decision. The UI never
// mutates state itself; it only creates Actions and passes them to Apply.
type Action struct {
	Type      ActionType `json:"type"`
	PieceID   int        `json:"piece_id,omitempty"`
	To        Pos        `json:"to,omitempty"`
	Extras    []Pos      `json:"extras,omitempty"`    // optional extra raise targets
	TargetID  int        `json:"target_id,omitempty"` // Ram shove victim / Wave target / Swap second piece
	WaveMode  WaveMode   `json:"wave_mode,omitempty"`
	LineAxis  uint8      `json:"line_axis,omitempty"` // 0 row, 1 column
	LineIndex int        `json:"line_index,omitempty"`
	Dir       Pos        `json:"dir,omitempty"`
}

// ActionLabel is a small UI-friendly description key used for logs/tooltips.
func (a Action) TypeLabel() string {
	switch a.Type {
	case ActionMove:
		return "移动"
	case ActionRaise:
		return "筑高"
	case ActionWave:
		return "水流"
	case ActionEndTurn:
		return "结束回合"
	case ActionScrollRaise:
		return "抬升之石"
	case ActionScrollSwap:
		return "换位漩涡"
	case ActionScrollEbb:
		return "退潮令"
	case ActionScrollQuake:
		return "海震"
	default:
		return "未知"
	}
}

// EventType is the ordered output consumed by animation, audio and tests.
type EventType string

const (
	EvtRoundStarted  EventType = "round_started"
	EvtTurnEnded     EventType = "turn_ended"
	EvtMoved         EventType = "moved"
	EvtTerrainDrop   EventType = "terrain_drop"
	EvtTerrainRaise  EventType = "terrain_raise"
	EvtBumped        EventType = "bumped"
	EvtArmorBroken   EventType = "armor_broken"
	EvtDrowned       EventType = "drowned"
	EvtPieceDied     EventType = "piece_died"
	EvtHullLost      EventType = "hull_lost"
	EvtTideRising    EventType = "tide_rising"
	EvtTideDelayed   EventType = "tide_delayed"
	EvtTideFrozen    EventType = "tide_frozen"
	EvtMineExploded  EventType = "mine_exploded"
	EvtBossDamaged   EventType = "boss_damaged"
	EvtSummoned      EventType = "summoned"
	EvtIntentSkipped EventType = "intent_skipped"
	EvtIntentEmpty   EventType = "intent_empty"
	EvtScrollUsed    EventType = "scroll_used"
	EvtExtraAction   EventType = "extra_action"
	EvtBossShock     EventType = "boss_shock"
	EvtLeapStrike    EventType = "leap_strike"
	EvtCurseBacklash EventType = "curse_backlash"
	EvtWaveEcho      EventType = "wave_echo"
	EvtTileProtected EventType = "tile_protected"
	EvtReefHorn      EventType = "reef_horn"
)

// Event is a single atomic fact, ordered exactly as it happened. Renderers
// translate events into animation beats and never infer rules themselves.
type Event struct {
	Type       EventType `json:"type"`
	Cause      Cause     `json:"cause,omitempty"`
	Pos        Pos       `json:"pos,omitempty"`
	From       Pos       `json:"from,omitempty"`
	To         Pos       `json:"to,omitempty"`
	PieceID    int       `json:"piece_id,omitempty"`
	OtherID    int       `json:"other_id,omitempty"`
	Kind       PieceKind `json:"kind,omitempty"`
	OtherKind  PieceKind `json:"other_kind,omitempty"`
	Team       Team      `json:"team,omitempty"`
	Terrain    Terrain   `json:"terrain,omitempty"`
	NewTerrain Terrain   `json:"new_terrain,omitempty"`
	Amount     int       `json:"amount,omitempty"`
	HP         int       `json:"hp,omitempty"`
	Dir        Pos       `json:"dir,omitempty"`
	TileID     string    `json:"tile_id,omitempty"`
	Text       string    `json:"text,omitempty"`
	Tide       bool      `json:"tide,omitempty"`
}

// DropRecord is passed to the AfterTerrainDrop hook.
type DropRecord struct {
	Pos       Pos
	Before    Terrain
	After     Terrain
	Cause     Cause
	Tide      bool
	Protected bool // armor/boss saved the tile; no height change happened
}

// DrownRecord is passed to the AfterDrown hook.
type DrownRecord struct {
	PieceID int
	Kind    PieceKind
	Team    Team
	Pos     Pos
	Dest    Pos
	Cause   Cause
	Tide    bool
}

// PushContext describes one initiated shove. Relic hooks may adjust Steps and
// IgnoreArmor before resolution.
type PushContext struct {
	ActorID     int
	TargetID    int
	Dir         Pos
	Steps       int
	Cause       Cause
	IgnoreArmor int
	MarkOrigin  bool // Wave marks the target's original tile after resolution
	ChainDepth  int  // 0 for the initiating shove, 1..3 for Chain Inertia
	ExplodeMine bool
	IsMelee     bool
}

// PushOutcome describes how one unit's shove ended.
type PushOutcome uint8

const (
	PushMoved PushOutcome = iota
	PushBlockedByPiece
	PushBlockedByHigh
	PushSavedByArmor
	PushDrowned
	PushHandled // a boss swallowed the push without drowning
	PushFixed   // fixed ghost target cannot be moved
)

// PushResult is emitted after a whole push (all steps) resolves.
type PushResult struct {
	TargetID    int
	From        Pos
	To          Pos
	Outcome     PushOutcome
	BlockerID   int
	HighBlocked bool
	Cause       Cause
	Dir         Pos
	Steps       int
	IsMelee     bool
}

// MoveSpec is the legality summary for one player piece. It is useful to the
// UI for highlighting without duplicating rules.
type MoveSpec struct {
	MaxRange int
	Swift    int
	Doom     bool
}

// TideMode controls how the tide stage selects sinking cells.
type TideMode uint8

const (
	TideRing TideMode = iota
	TideEyeSides
)

// TidePlan is produced by TideForecast and passed to BeforeTide.
type TidePlan struct {
	Trigger      bool  `json:"trigger"`
	TriggerRound int   `json:"trigger_round"`
	Cells        []Pos `json:"cells"`
	Side         int   `json:"side"` // Eye side 0..3, -1 for ring
	TargetLevel  int   `json:"target_level"`
	Freeze       bool  `json:"freeze"` // hook output: defer this tide by one round
}

// TideSideNames describes Eye side order.
var TideSideNames = []string{"左", "右", "北", "南"}

// SideCells returns all cells on the given Eye side.
func SideCells(side int) []Pos {
	side = ((side % 4) + 4) % 4
	var out []Pos
	for r := 0; r < BoardSize; r++ {
		for c := 0; c < BoardSize; c++ {
			ok := false
			switch side {
			case 0:
				ok = c <= 2
			case 1:
				ok = c >= 3
			case 2:
				ok = r <= 2
			case 3:
				ok = r >= 3
			}
			if ok {
				out = append(out, Pos{r, c})
			}
		}
	}
	return out
}

// SortedCells sorts positions in reading order.
func SortedCells(cells []Pos) []Pos {
	out := append([]Pos(nil), cells...)
	for i := 1; i < len(out); i++ {
		for j := i; j > 0; j-- {
			if posLess(out[j], out[j-1]) {
				out[j], out[j-1] = out[j-1], out[j]
			} else {
				break
			}
		}
	}
	return out
}

func posLess(a, b Pos) bool {
	if a.R != b.R {
		return a.R < b.R
	}
	return a.C < b.C
}
