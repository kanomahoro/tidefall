// Package relic contains Tidefall's relic, sigil and scroll registries and
// installs their rule-rewriting hooks onto the pure core engine.
package relic

import (
	"fmt"

	"tidefall/internal/core"
)

// Category groups relics into the three build archetypes plus curses.
type Category string

const (
	CategoryImpact    Category = "impact"
	CategoryControl   Category = "control"
	CategorySacrifice Category = "sacrifice"
	CategoryCurse     Category = "curse"
)

func (c Category) Label() string {
	switch c {
	case CategoryImpact:
		return "撞击推挤"
	case CategoryControl:
		return "控场地形"
	case CategorySacrifice:
		return "孤岛献祭"
	case CategoryCurse:
		return "诅咒遗物"
	default:
		return "遗物"
	}
}

// RelicDef is the static description of a relic.
type RelicDef struct {
	ID       core.RelicID
	Name     string
	Category Category
	Rarity   string // "common", "rare", "curse"
	Desc     string
	Icon     string
	Curse    bool
}

// SigilDef is the static description of a piece sigil.
type SigilDef struct {
	ID   core.SigilID
	Name string
	Desc string
	Icon string
}

// ScrollDef is the static description of a tide scroll.
type ScrollDef struct {
	ID   core.ScrollID
	Name string
	Desc string
	Icon string
}

var relicDefs = []RelicDef{
	{
		ID: core.RelicChainInertia, Name: "连锁惯性", Category: CategoryImpact, Rarity: "rare",
		Desc: "被推棋子撞到其他棋子时，把推力传给挡路者，最多连锁 3 枚。", Icon: "relics/relic_impact.png",
	},
	{
		ID: core.RelicReefHorn, Name: "碎礁之角", Category: CategoryImpact, Rarity: "common",
		Desc: "把目标撞向高地时直接碎成深水（无视单次降级上限）；敌方小兵/浮雷溺死时被漩涡吞噬。", Icon: "relics/relic_impact.png",
	},
	{
		ID: core.RelicBloodcharge, Name: "嗜血冲锋", Category: CategoryImpact, Rarity: "rare",
		Desc: "撞角把敌方单位推入深水后，重置撞角行动状态，本回合可再行动 1 次。", Icon: "relics/relic_impact.png",
	},
	{
		ID: core.RelicRecoilBoots, Name: "反冲靴", Category: CategoryImpact, Rarity: "common",
		Desc: "撞角推挤后，若身后一格为空陆地，则自动后退 1 格且不触发原格坍塌。", Icon: "relics/relic_impact.png",
	},
	{
		ID: core.RelicDoubleBedrock, Name: "双层基岩", Category: CategoryControl, Rarity: "common",
		Desc: "锚卫筑高时，自身脚下同步升 1 级（上限为高地）。", Icon: "relics/relic_control.png",
	},
	{
		ID: core.RelicWaveEcho, Name: "怒涛回响", Category: CategoryControl, Rarity: "common",
		Desc: "汐师水流同时推/拉目标直线后方 1 格的单位。", Icon: "relics/relic_control.png",
	},
	{
		ID: core.RelicTideMirror, Name: "滞潮之镜", Category: CategoryControl, Rarity: "rare",
		Desc: "每场战斗首次涨潮冻结并延后 1 个完整回合。", Icon: "relics/relic_control.png",
	},
	{
		ID: core.RelicFloatingBuoy, Name: "浮动浮标", Category: CategoryControl, Rarity: "common",
		Desc: "从中央 2×2 区域主动离开平地时不坍塌，每战限 3 次；与轻身同时满足时优先消耗浮标。", Icon: "relics/relic_control.png",
	},
	{
		ID: core.RelicWreckEmber, Name: "沉船余烬", Category: CategorySacrifice, Rarity: "rare",
		Desc: "我方非锚卫落水时，本回合立即 +1 行动次数；若存活己方均已行动，则获得 1 个行动重置。", Icon: "relics/relic_sacrifice.png",
	},
	{
		ID: core.RelicDoomChain, Name: "末日锚链", Category: CategorySacrifice, Rarity: "rare",
		Desc: "仅剩锚卫存活时，锚卫每回合可行动 2 次，筑高范围扩大到斜邻格。", Icon: "relics/relic_sacrifice.png",
	},
	{
		ID: core.RelicLeapStrike, Name: "借力水跃", Category: CategorySacrifice, Rarity: "common",
		Desc: "跃迁直线跳过敌子时，使被跨越敌子脚下地形降 1 级。", Icon: "relics/relic_sacrifice.png",
	},
	{
		ID: core.CurseGluttonCoral, Name: "贪食珊瑚", Category: CategoryCurse, Rarity: "curse", Curse: true,
		Desc: "撞角推挤距离 +1；但撞角每次推挤后，自身脚下地形降 1 级（非潮汐，可被护盾抵挡）。", Icon: "relics/relic_curse.png",
	},
	{
		ID: core.CurseGreedyBase, Name: "贪潮基座", Category: CategoryCurse, Rarity: "curse", Curse: true,
		Desc: "锚卫筑高可额外选择相邻 2 格同步抬升；但每次筑高后锚卫脚下地形降 1 级（非潮汐，可被护盾抵挡）。", Icon: "relics/relic_curse.png",
	},
	{
		ID: core.CurseBloodCrown, Name: "血祭王冠", Category: CategoryCurse, Rarity: "curse", Curse: true,
		Desc: "每回合可行动次数 +1（共 3 次）；但每场战斗开始时失去 1 点船壳（最低保留 1 点）。", Icon: "relics/relic_curse.png",
	},
	{
		ID: core.CurseRustTip, Name: "锈蚀枪尖", Category: CategoryCurse, Rarity: "curse", Curse: true,
		Desc: "撞角推挤与海震的推挤距离 +1；但我方所有棋子的移动距离 -1（跃迁直线跳跃至少 2 格）。", Icon: "relics/relic_curse.png",
	},
}

var relicByID = func() map[core.RelicID]RelicDef {
	m := make(map[core.RelicID]RelicDef, len(relicDefs))
	for _, d := range relicDefs {
		m[d.ID] = d
	}
	return m
}()

// RelicDefs returns all relics in display order.
func RelicDefs() []RelicDef { return append([]RelicDef(nil), relicDefs...) }

// LookupRelic returns the definition for id and whether it exists.
func LookupRelic(id core.RelicID) (RelicDef, bool) {
	d, ok := relicByID[id]
	return d, ok
}

// MustRelic returns the definition or a zero value with the ID filled in.
func MustRelic(id core.RelicID) RelicDef {
	if d, ok := relicByID[id]; ok {
		return d
	}
	return RelicDef{ID: id, Name: string(id), Desc: "未知遗物", Icon: "relics/relic_impact.png"}
}

// StandardRelics returns the non-curse relic pool.
func StandardRelics() []core.RelicID {
	return append([]core.RelicID(nil), core.AllRelics...)
}

// CursedRelics returns the shrine curse pool.
func CursedRelics() []core.RelicID {
	return append([]core.RelicID(nil), core.CurseRelics...)
}

func IsCurse(id core.RelicID) bool {
	d, ok := relicByID[id]
	return ok && d.Curse
}

func IsRare(id core.RelicID) bool {
	d, ok := relicByID[id]
	return ok && d.Rarity == "rare"
}

var sigilDefs = []SigilDef{
	{ID: core.SigilArmor, Name: "重甲", Desc: "护盾 +1（锚卫护盾上限为 2，其他棋子为 1）。", Icon: "sigils/sigil_slot.png"},
	{ID: core.SigilSwift, Name: "疾风", Desc: "最大移动距离 +1。", Icon: "sigils/sigil_slot.png"},
	{ID: core.SigilDiagWave, Name: "斜流", Desc: "汐师水流可以沿斜线 2–3 格释放。", Icon: "sigils/sigil_slot.png"},
	{ID: core.SigilPierce, Name: "破盾", Desc: "撞角推挤无视敌方 1 层护盾。", Icon: "sigils/sigil_slot.png"},
	{ID: core.SigilLight, Name: "轻身", Desc: "每战前 2 次主动离开平地不坍塌。", Icon: "sigils/sigil_slot.png"},
	{ID: core.SigilEcho, Name: "回响", Desc: "锚卫筑高时可额外选择相邻 1 格同步升 1 级。", Icon: "sigils/sigil_slot.png"},
}

var sigilByID = func() map[core.SigilID]SigilDef {
	m := map[core.SigilID]SigilDef{}
	for _, d := range sigilDefs {
		m[d.ID] = d
	}
	return m
}()

func SigilDefs() []SigilDef { return append([]SigilDef(nil), sigilDefs...) }

func LookupSigil(id core.SigilID) (SigilDef, bool) {
	d, ok := sigilByID[id]
	return d, ok
}

func MustSigil(id core.SigilID) SigilDef {
	if d, ok := sigilByID[id]; ok {
		return d
	}
	return SigilDef{ID: id, Name: string(id), Desc: "未知刻印", Icon: "sigils/sigil_slot.png"}
}

// SigilCompatible reports whether every piece kind can carry the sigil.
func SigilCompatible(id core.SigilID, kind core.PieceKind) bool {
	switch id {
	case core.SigilDiagWave:
		return kind == core.PieceWave
	case core.SigilPierce:
		return kind == core.PieceRam
	case core.SigilEcho:
		return kind == core.PieceAnchor
	case core.SigilArmor, core.SigilSwift, core.SigilLight:
		return kind.IsPlayer()
	default:
		return false
	}
}

var scrollDefs = []ScrollDef{
	{ID: core.ScrollRaise, Name: "抬升之石", Desc: "指定 1 格空深水变为平地。", Icon: "scrolls/scroll_raise.png"},
	{ID: core.ScrollSwap, Name: "换位漩涡", Desc: "互换场上任意 2 枚存活棋子（敌我均可，不触发浮雷）。", Icon: "scrolls/scroll_swap.png"},
	{ID: core.ScrollEbb, Name: "退潮令", Desc: "当前即将受下一次涨潮影响的地格延后 2 次潮汐。", Icon: "scrolls/scroll_ebb.png"},
	{ID: core.ScrollQuake, Name: "海震", Desc: "选定 1 行或 1 列，将该线上所有非锚卫棋子向指定端推 1 格。", Icon: "scrolls/scroll_quake.png"},
}

var scrollByID = func() map[core.ScrollID]ScrollDef {
	m := map[core.ScrollID]ScrollDef{}
	for _, d := range scrollDefs {
		m[d.ID] = d
	}
	return m
}()

func ScrollDefs() []ScrollDef { return append([]ScrollDef(nil), scrollDefs...) }

func LookupScroll(id core.ScrollID) (ScrollDef, bool) {
	d, ok := scrollByID[id]
	return d, ok
}

func MustScroll(id core.ScrollID) ScrollDef {
	if d, ok := scrollByID[id]; ok {
		return d
	}
	return ScrollDef{ID: id, Name: string(id), Desc: "未知潮汐术", Icon: "scrolls/scroll_raise.png"}
}

// ArmorFor computes the starting and maximum Armor for a piece after sigils.
// Anchor armor is capped at 2; all other player pieces can carry at most one
// effective Armor layer (duplicate sigils are prevented by the harbor flow).
func ArmorFor(kind core.PieceKind, baseArmor int, sigils []core.SigilID) int {
	n := baseArmor
	for _, s := range sigils {
		if s == core.SigilArmor {
			n++
		}
	}
	if kind == core.PieceAnchor {
		return min(2, n)
	}
	return min(1, n)
}

// Install attaches all relic hooks to r for a battle described by state. It
// preserves any hooks already present (so enemy/boss callbacks are never lost).
func Install(r *core.Rules, state *core.BattleState) {
	installAfterPush(r, state)
	installAfterAction(r, state)
	installAfterDrown(r, state)
	installBeforeTide(r, state)
}

func isFriendlyPushCause(c core.Cause) bool {
	switch c {
	case core.CauseRam, core.CauseWave, core.CauseWaveEcho, core.CauseChain, core.CauseQuake, core.CauseLeapStrike:
		return true
	}
	return false
}

func installAfterPush(r *core.Rules, state *core.BattleState) {
	hasChain := state.HasRelic(core.RelicChainInertia)
	hasHorn := state.HasRelic(core.RelicReefHorn)
	hasBlood := state.HasRelic(core.RelicBloodcharge)
	if !hasChain && !hasHorn && !hasBlood {
		return
	}
	prev := r.AfterPush
	r.AfterPush = func(e *core.Engine, pc *core.PushContext, res core.PushResult) {
		if prev != nil {
			prev(e, pc, res)
		}
		// 碎礁之角: shatter the blocking High face into Water.
		if hasHorn && res.Outcome == core.PushBlockedByHigh && isFriendlyPushCause(res.Cause) {
			high := res.To.Add(res.Dir)
			if high.Valid() && e.State.Board[high.R][high.C] == core.High {
				e.EmitEvent(core.Event{Type: core.EvtReefHorn, Cause: core.CauseReefHorn, Pos: high, TileID: string(core.RelicReefHorn), Text: "碎礁之角"})
				e.MarkTerrainDrop(high, core.CauseReefHorn)
				e.ExtraDrop(high, core.CauseReefHorn)
			}
		}
		// 连锁惯性: pass the shove on when the target slams into another piece.
		if hasChain && res.Outcome == core.PushBlockedByPiece && res.BlockerID != 0 && pc.ChainDepth < 3 && isFriendlyPushCause(res.Cause) {
			blocker := e.State.PieceByID(res.BlockerID)
			if blocker != nil && blocker.Alive && !blocker.Fixed && blocker.Team != core.TeamPlayer {
				next := core.PushContext{
					ActorID:     pc.ActorID,
					TargetID:    blocker.ID,
					Dir:         res.Dir,
					Steps:       1,
					Cause:       core.CauseChain,
					ExplodeMine: true,
					ChainDepth:  pc.ChainDepth + 1,
					IsMelee:     false,
					MarkOrigin:  false,
					IgnoreArmor: 0,
				}
				e.PushUnit(&next)
			}
		}
		// 嗜血冲锋 resets the Ram and grants one extra action per round.
		if hasBlood && res.Outcome == core.PushDrowned && res.Cause == core.CauseRam {
			drowned := e.State.PieceByID(res.TargetID)
			if drowned != nil && drowned.Team == core.TeamEnemy && drowned.Kind.IsEnemyCore() {
				ram := e.State.PieceByID(pc.ActorID)
				if ram != nil && ram.Alive && ram.Kind == core.PieceRam {
					key := fmt.Sprintf("bloodcharge_%d", e.State.Round)
					if e.State.Counter(key) == 0 {
						e.State.SetCounter(key, 1)
						if ram.Acted > 0 {
							ram.Acted--
						}
						e.State.ActionsLimit++
						e.EmitEvent(core.Event{Type: core.EvtExtraAction, Cause: core.CauseRam, PieceID: ram.ID, Pos: ram.Pos, Kind: ram.Kind, TileID: string(core.RelicBloodcharge), Text: "嗜血冲锋：重置撞角"})
					}
				}
			}
		}
	}
}

func installAfterAction(r *core.Rules, state *core.BattleState) {
	hasBoots := state.HasRelic(core.RelicRecoilBoots)
	hasCoral := state.HasRelic(core.CurseGluttonCoral)
	if !hasBoots && !hasCoral {
		return
	}
	prev := r.AfterAction
	r.AfterAction = func(e *core.Engine, a core.Action, info *core.ActionInfo) {
		if prev != nil {
			prev(e, a, info)
		}
		if a.Type != core.ActionMove || !info.PushResolved {
			return
		}
		ram := e.State.PieceByID(a.PieceID)
		if ram == nil || !ram.Alive || ram.Kind != core.PieceRam {
			return
		}
		if hasCoral {
			e.EmitEvent(core.Event{Type: core.EvtCurseBacklash, Cause: core.CauseCurse, Pos: ram.Pos, PieceID: ram.ID, TileID: string(core.CurseGluttonCoral), Text: "贪食珊瑚"})
			e.MarkTerrainDrop(ram.Pos, core.CauseCurse)
		}
		if hasBoots {
			back := core.Pos{R: ram.Pos.R - info.PushResult.Dir.R, C: ram.Pos.C - info.PushResult.Dir.C}
			// The cell must be genuinely safe: a tile already queued to collapse
			// (for example the cell Ram just left on a one-step charge) is not.
			if back.Valid() && e.State.PieceAt(back) == nil && e.State.Board[back.R][back.C] != core.Water && !e.HasPendingDrop(back) {
				e.MoveNoCollapse(ram.ID, back, core.CauseRecoil)
			}
		}
	}
}

func installAfterDrown(r *core.Rules, state *core.BattleState) {
	if !state.HasRelic(core.RelicWreckEmber) {
		return
	}
	prev := r.AfterDrown
	r.AfterDrown = func(e *core.Engine, d core.DrownRecord) {
		if prev != nil {
			prev(e, d)
		}
		if d.Team != core.TeamPlayer || d.Kind == core.PieceAnchor {
			return
		}
		e.State.ActionsLimit++
		e.EmitEvent(core.Event{Type: core.EvtExtraAction, Cause: core.CauseTide, PieceID: d.PieceID, Pos: d.Pos, Kind: d.Kind, TileID: string(core.RelicWreckEmber), Text: "沉船余烬：行动次数 +1"})
		allActed := true
		living := 0
		for _, p := range e.State.Pieces {
			if !p.Alive || p.Team != core.TeamPlayer {
				continue
			}
			living++
			if p.Acted <= 0 {
				allActed = false
			}
		}
		if allActed && living > 0 {
			e.State.ResetTokens++
			e.EmitEvent(core.Event{Type: core.EvtExtraAction, PieceID: d.PieceID, Pos: d.Pos, TileID: string(core.RelicWreckEmber), Text: "沉船余烬：重置行动"})
		}
	}
}

func installBeforeTide(r *core.Rules, state *core.BattleState) {
	if !state.HasRelic(core.RelicTideMirror) {
		return
	}
	prev := r.BeforeTide
	r.BeforeTide = func(e *core.Engine, plan *core.TidePlan) {
		if prev != nil {
			prev(e, plan)
		}
		if plan.Freeze {
			return
		}
		if e.State.Counter("tide_mirror_used") == 0 {
			e.State.AddCounter("tide_mirror_used", 1)
			plan.Freeze = true
		}
	}
}
