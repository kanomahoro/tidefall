package core

// Rules wires content into the core engine without creating import cycles.
// The five canonical hooks mandated by the design are OnTurnStart,
// BeforePush, AfterTerrainDrop, AfterDrown and BeforeTide. Additional optional
// callbacks implement boss reactions and presentation-neutral triggers.
type Rules struct {
	Name string

	// PlanIntents is installed by internal/enemy. It returns intents in
	// execution order; the engine assigns Seq badges 1..n.
	PlanIntents func(s *BattleState) []Intent

	// OnTurnStart runs after per-turn counters reset and intents are locked.
	OnTurnStart func(e *Engine)

	// BeforePush can change Steps, IgnoreArmor or record intent.
	BeforePush func(e *Engine, pc *PushContext)

	// AfterPush observes each complete unit shove (after all steps).
	AfterPush func(e *Engine, pc *PushContext, res PushResult)

	// OnHighCollision may override the default Land->High block. Returning
	// true means the callback handled the bump completely (including marks).
	OnHighCollision func(e *Engine, pc *PushContext, target *Piece, dest Pos) bool

	// OnWaterEntry is called when a unit would drown from a push or collapse.
	// Armor has already been checked. Returning true means the callback
	// handled the event and the unit must stay where it is (a collapsing tile
	// is preserved as Land). Returning false lets normal drowning proceed.
	// It is also the Vortex's hook for damaging the boss when a minion enters.
	OnWaterEntry func(e *Engine, victim *Piece, dest Pos, cause Cause, isPush bool) bool

	// AfterTerrainDrop is one of the five canonical hooks.
	AfterTerrainDrop func(e *Engine, d DropRecord)

	// AfterDrown is one of the five canonical hooks.
	AfterDrown func(e *Engine, d DrownRecord)

	// BeforeTide is one of the five canonical hooks. Setting plan.Freeze asks
	// the engine to defer this tide by one full round.
	BeforeTide func(e *Engine, plan *TidePlan)

	// AfterTide observes an applied tide.
	AfterTide func(e *Engine, plan TidePlan)

	// AfterAction runs after a player action's immediate resolution but
	// before pending terrain drops are flushed, so it can add marks.
	AfterAction func(e *Engine, a Action, info *ActionInfo)

	// OnBossDefeated is optional for presentation/stats.
	OnBossDefeated func(e *Engine, p Piece)
}

// ActionInfo summarises what a player action did for AfterAction hooks.
type ActionInfo struct {
	PushResolved bool
	PushResult   PushResult
	// DrownedBefore / DrownedAfter are counts of drowned pieces at action start
	// and at hook time.
	DrownedBefore int
	DrownedAfter  int
}

// Engine is one in-progress resolution. Hooks receive it and may call exported
// helpers to mark terrain, push units or damage bosses while invariants are
// maintained by the engine's settlement context.
type Engine struct {
	State  *BattleState
	Rules  *Rules
	Events []Event

	marks            [BoardSize][BoardSize]mark
	dropped          map[Pos]bool // tiles already lowered in the current settlement
	markCount        int
	explodeQueue     []explosion // mines queued to explode with their detonation cell
	extraDrops       []explosion // deferred extra terrain drops (Reef Horn breaking High to Water)
	exploded         map[int]bool
	settlementID     int
	ignoreEnemyArmor int // settlement-wide pierce from Ram sigil
	allowMineChain   bool
	// intentMode selects slightly different handling (e.g. enemy movement
	// collapse) while executing locked intents.
	intentMode bool
	// dripGuard prevents runaway chain reactions in malformed custom content.
	dripGuard int
}

type mark struct {
	set         bool
	cause       Cause
	tide        bool
	ignoreArmor int
}

const maxSettlementDrops = 64

// HasHook reports whether a ruleset is non-empty.
func (r *Rules) HasHook() bool { return r != nil }
