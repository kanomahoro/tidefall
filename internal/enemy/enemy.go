// Package enemy implements Tidefall's public-intent planners, regular enemy
// behaviours and the three sea-area bosses. It installs its behaviour onto the
// core engine through core.Rules hooks.
package enemy

import (
	"hash/fnv"
	"math/rand"
	"sort"

	"tidefall/internal/core"
)

// Affix names carried by elite enemies.
const (
	AffixShield = "shield" // 带盾
	AffixHydro  = "hydro"  // 嗜水
)

func AffixLabel(a string) string {
	switch a {
	case AffixShield:
		return "带盾"
	case AffixHydro:
		return "嗜水"
	default:
		return ""
	}
}

// UnitDef is static codex/display data for regular enemies and neutral mines.
type UnitDef struct {
	Kind core.PieceKind
	Name string
	Desc string
	Icon string
}

// BossDef is static codex data for a sea-area boss.
type BossDef struct {
	Kind core.PieceKind
	Name string
	Desc string
	Icon string
	Act  int
}

var unitDefs = []UnitDef{
	{core.PieceCannon, "藤壶炮手", "直线 2–3 格远程推挤。被推离原位或击倒后，本回合锁定意图失效。", "enemies/cannon.png"},
	{core.PieceCrab, "礁壳蟹", "带 1 层护盾。仅被正交相邻的近战推挤撞击时，反震使推手脚下地形降 1 级；水流不触发。", "enemies/crab.png"},
	{core.PieceStrider, "潮行者", "跃迁越水，优先突击玩家锚卫，落点被占则意图失效。", "enemies/strider.png"},
	{core.PieceSeaMine, "浮雷", "中立机关，阻挡普通移动。被推撞、脚下地形变化或被水流位移落地后引爆，十字相邻 4 格各降 1 级。", "enemies/sea_mine.png"},
}

var bossDefs = []BossDef{
	{
		Kind: core.PiecePincer, Name: "裂礁巨钳", Act: 1, Icon: "bosses/boss_pincer.png",
		Desc: "HP 3，护盾 1。被撞向高地或坠海时直接扣 1 HP（无视护盾）。奇数回合横扫锚卫所在整行，偶数回合随机砸裂 2 格平地。",
	},
	{
		Kind: core.PieceVortex, Name: "漩涡母体", Act: 2, Icon: "bosses/boss_vortex.png",
		Desc: "HP 4，固定占据中央 2×2 深水，免疫普通推挤。把浮雷或敌方小兵推入漩涡，或让汐师水流直击，每次扣 1 HP；持有「碎礁之角」时，敌方小兵或浮雷溺死也会被漩涡吞噬。每 2 回合向心拉拽全场 1 格。",
	},
	{
		Kind: core.PieceEye, Name: "渊潮之眼", Act: 3, Icon: "bosses/boss_eye.png",
		Desc: "HP 5。完全替代同心环潮汐，按左→右→北→南循环沉没半边棋盘。半血后每 3 回合召唤 1 名藤壶炮手。被撞向高地或坠海时扣 1 HP。",
	},
}

func UnitDefs() []UnitDef { return append([]UnitDef(nil), unitDefs...) }
func BossDefs() []BossDef { return append([]BossDef(nil), bossDefs...) }

func LookupUnit(kind core.PieceKind) (UnitDef, bool) {
	for _, d := range unitDefs {
		if d.Kind == kind {
			return d, true
		}
	}
	return UnitDef{}, false
}

func LookupBoss(kind core.PieceKind) (BossDef, bool) {
	for _, d := range bossDefs {
		if d.Kind == kind {
			return d, true
		}
	}
	return BossDef{}, false
}

// Config tunes planning for one encounter. Values come from encounters and
// Ascension; the closure installed into core.Rules captures a copy.
type Config struct {
	Encounter   string
	PushBonus   int // extra shove distance for enemy intents (Ascension)
	SummonArmor int // Armor granted to boss-summoned cannons
}

// Install attaches planning and boss/crab reactions to r. It preserves any
// existing AfterPush hook so relic hooks are never overwritten.
func Install(r *core.Rules, cfg Config) {
	r.PlanIntents = func(s *core.BattleState) []core.Intent {
		return Plan(s, cfg)
	}
	prevAfterPush := r.AfterPush
	r.AfterPush = func(e *core.Engine, pc *core.PushContext, res core.PushResult) {
		if prevAfterPush != nil {
			prevAfterPush(e, pc, res)
		}
		installCrabRecoil(e, pc, res)
	}
	r.OnHighCollision = onHighCollision
	r.OnWaterEntry = onWaterEntry
}

// ---- planner ---------------------------------------------------------------

func pushSteps(p *core.Piece, cfg Config) int {
	n := 1 + cfg.PushBonus
	if p != nil && p.Elite && p.Affix == AffixHydro {
		n++
	}
	if n < 1 {
		n = 1
	}
	return n
}

func planRNG(s *core.BattleState, cfg Config) *rand.Rand {
	h := fnv.New64a()
	_, _ = h.Write([]byte(cfg.Encounter))
	_, _ = h.Write([]byte{byte(s.Round), byte(s.TurnSerial), byte(s.Round >> 8), byte(s.TurnSerial >> 8)})
	seed := int64(h.Sum64()) ^ int64(s.Round)*7919 ^ int64(s.TurnSerial)*104729
	return rand.New(rand.NewSource(seed))
}

func canPlan(s *core.BattleState, p core.Piece) bool {
	if !p.Alive || p.Team != core.TeamEnemy {
		return false
	}
	if p.SummonRound > 0 && s.Round <= p.SummonRound {
		return false
	}
	return true
}

func playerPriority(s *core.BattleState, from core.Pos) []core.Piece {
	ps := s.PlayerPieces()
	sort.SliceStable(ps, func(i, j int) bool {
		ai := ps[i].Kind == core.PieceAnchor
		aj := ps[j].Kind == core.PieceAnchor
		if ai != aj {
			return ai
		}
		di := core.Abs(ps[i].Pos.R-from.R) + core.Abs(ps[i].Pos.C-from.C)
		dj := core.Abs(ps[j].Pos.R-from.R) + core.Abs(ps[j].Pos.C-from.C)
		if di != dj {
			return di < dj
		}
		return ps[i].ID < ps[j].ID
	})
	return ps
}

func firstPlayerInRay(s *core.BattleState, from, dir core.Pos, minDist, maxDist int) (core.Pos, core.Piece, bool) {
	for step := 1; step <= maxDist; step++ {
		pos := from.Add(core.Pos{R: dir.R * step, C: dir.C * step})
		if !pos.Valid() {
			return core.Pos{}, core.Piece{}, false
		}
		if occ := s.PieceAt(pos); occ != nil {
			if step >= minDist && step <= maxDist && occ.Team == core.TeamPlayer {
				return pos, *occ, true
			}
			return core.Pos{}, core.Piece{}, false
		}
	}
	return core.Pos{}, core.Piece{}, false
}

func planCannon(s *core.BattleState, p core.Piece, cfg Config) []core.Intent {
	type cand struct {
		pos    core.Pos
		dir    core.Pos
		target core.Piece
		rank   int
	}
	var cands []cand
	for di, d := range core.Dir4 {
		pos, target, ok := firstPlayerInRay(s, p.Pos, d, 2, 3)
		if !ok {
			continue
		}
		dist := core.Abs(pos.R-p.Pos.R) + core.Abs(pos.C-p.Pos.C)
		// Anchor priority first, then nearest target, then canonical direction order.
		rank := 1000 + dist*10 + di
		if target.Kind == core.PieceAnchor {
			rank = dist*10 + di
		}
		cands = append(cands, cand{pos, d, target, rank})
	}
	if len(cands) == 0 {
		return nil
	}
	sort.SliceStable(cands, func(i, j int) bool { return cands[i].rank < cands[j].rank })
	c := cands[0]
	return []core.Intent{{
		ActorID: p.ID, Kind: core.IntentPush, Origin: p.Pos,
		Target: c.pos, TargetID: c.target.ID, Dir: c.dir, Amount: pushSteps(&p, cfg),
		Note: "ranged",
	}}
}

func walkableEmpty(s *core.BattleState, pos core.Pos) bool {
	return pos.Valid() && s.Board[pos.R][pos.C] != core.Water && s.PieceAt(pos) == nil
}

func planCrab(s *core.BattleState, p core.Piece, cfg Config) []core.Intent {
	// Adjacent target: stationary melee shove.
	for _, d := range core.Dir4 {
		pos := p.Pos.Add(d)
		if occ := s.PieceAt(pos); occ != nil && occ.Team == core.TeamPlayer {
			return []core.Intent{{
				ActorID: p.ID, Kind: core.IntentPush, Origin: p.Pos,
				Target: pos, TargetID: occ.ID, Dir: d, Amount: pushSteps(&p, cfg), Note: "melee",
			}}
		}
	}
	targets := playerPriority(s, p.Pos)
	if len(targets) == 0 {
		return nil
	}
	target := targets[0]
	// One step toward target if the destination is also adjacent to the target
	// (move then shove in the same locked intent).
	var stepPos core.Pos
	found := false
	for _, d := range core.Dir4 {
		np := p.Pos.Add(d)
		if !walkableEmpty(s, np) {
			continue
		}
		if core.OrthAdjacent(np, target.Pos) {
			stepPos = np
			found = true
			break
		}
	}
	if found {
		dir, _ := core.UnitDir(stepPos, target.Pos)
		return []core.Intent{{
			ActorID: p.ID, Kind: core.IntentMovePush, Origin: p.Pos,
			Path: []core.Pos{stepPos}, Target: target.Pos, TargetID: target.ID, Dir: dir, Amount: pushSteps(&p, cfg), Note: "melee",
		}}
	}
	// Otherwise take one step along a shortest path toward the target.
	curDist := core.Abs(target.Pos.R-p.Pos.R) + core.Abs(target.Pos.C-p.Pos.C)
	best := core.Pos{}
	bestD := curDist
	for _, d := range core.Dir4 {
		np := p.Pos.Add(d)
		if !walkableEmpty(s, np) || np == target.Pos {
			continue
		}
		dst := core.Abs(target.Pos.R-np.R) + core.Abs(target.Pos.C-np.C)
		if dst < bestD {
			bestD = dst
			best = np
		}
	}
	if bestD < curDist {
		return []core.Intent{{
			ActorID: p.ID, Kind: core.IntentMovePush, Origin: p.Pos,
			Path: []core.Pos{best}, Note: "move",
		}}
	}
	return nil
}

func leapReach(from, to core.Pos) bool {
	dr, dc := core.Abs(to.R-from.R), core.Abs(to.C-from.C)
	if dr == 1 && dc == 1 {
		return true
	}
	return (dr == 0 && dc == 2) || (dc == 0 && dr == 2)
}

func planStrider(s *core.BattleState, p core.Piece, cfg Config) []core.Intent {
	targets := playerPriority(s, p.Pos)
	if len(targets) == 0 {
		return nil
	}
	// Prefer the Anchor when it is alive.
	var target core.Piece
	for _, t := range targets {
		if t.Kind == core.PieceAnchor {
			target = t
			break
		}
	}
	if target.ID == 0 {
		target = targets[0]
	}
	type land struct {
		pos  core.Pos
		dist int
	}
	var adjacent []land
	var anyLand []land
	for r := 0; r < core.BoardSize; r++ {
		for c := 0; c < core.BoardSize; c++ {
			n := core.Pos{R: r, C: c}
			if !leapReach(p.Pos, n) || !walkableEmpty(s, n) {
				continue
			}
			dist := core.Abs(target.Pos.R-r) + core.Abs(target.Pos.C-c)
			anyLand = append(anyLand, land{n, dist})
			if core.OrthAdjacent(n, target.Pos) {
				adjacent = append(adjacent, land{n, dist})
			}
		}
	}
	if len(adjacent) > 0 {
		sort.SliceStable(adjacent, func(i, j int) bool {
			di := core.Abs(adjacent[i].pos.R-target.Pos.R) + core.Abs(adjacent[i].pos.C-target.Pos.C)
			dj := core.Abs(adjacent[j].pos.R-target.Pos.R) + core.Abs(adjacent[j].pos.C-target.Pos.C)
			if di != dj {
				return di < dj
			}
			if adjacent[i].pos.R != adjacent[j].pos.R {
				return adjacent[i].pos.R < adjacent[j].pos.R
			}
			return adjacent[i].pos.C < adjacent[j].pos.C
		})
		landing := adjacent[0].pos
		dir, _ := core.UnitDir(landing, target.Pos)
		return []core.Intent{{
			ActorID: p.ID, Kind: core.IntentLeapPush, Origin: p.Pos,
			Path: []core.Pos{landing}, Target: target.Pos, TargetID: target.ID, Dir: dir, Amount: pushSteps(&p, cfg), Note: "leap",
		}}
	}
	if len(anyLand) == 0 {
		return nil
	}
	sort.SliceStable(anyLand, func(i, j int) bool {
		if anyLand[i].dist != anyLand[j].dist {
			return anyLand[i].dist < anyLand[j].dist
		}
		if anyLand[i].pos.R != anyLand[j].pos.R {
			return anyLand[i].pos.R < anyLand[j].pos.R
		}
		return anyLand[i].pos.C < anyLand[j].pos.C
	})
	landing := anyLand[0].pos
	return []core.Intent{{
		ActorID: p.ID, Kind: core.IntentLeapPush, Origin: p.Pos,
		Path: []core.Pos{landing}, Target: target.Pos, TargetID: target.ID, Note: "move",
	}}
}

func planPincer(s *core.BattleState, p core.Piece, rng *rand.Rand) []core.Intent {
	anchor := s.Anchor()
	if anchor == nil {
		return nil
	}
	if s.Round%2 == 1 {
		row := anchor.Pos.R
		dir := core.DirLeft
		if anchor.Pos.C > 2 {
			dir = core.DirRight
		}
		cells := make([]core.Pos, 0, core.BoardSize)
		for c := 0; c < core.BoardSize; c++ {
			cells = append(cells, core.Pos{R: row, C: c})
		}
		return []core.Intent{{
			ActorID: p.ID, Kind: core.IntentRowSweep, Origin: p.Pos, Cells: cells, Dir: dir, Amount: 1, Note: "sweep",
		}}
	}
	var lands []core.Pos
	for r := 0; r < core.BoardSize; r++ {
		for c := 0; c < core.BoardSize; c++ {
			if s.Board[r][c] == core.Land {
				lands = append(lands, core.Pos{R: r, C: c})
			}
		}
	}
	if len(lands) == 0 {
		return nil
	}
	rng.Shuffle(len(lands), func(i, j int) { lands[i], lands[j] = lands[j], lands[i] })
	n := min(2, len(lands))
	chosen := core.SortedCells(lands[:n])
	return []core.Intent{{
		ActorID: p.ID, Kind: core.IntentSlam, Origin: p.Pos, Cells: chosen, Amount: 1, Note: "slam",
	}}
}

func planVortex(s *core.BattleState, p core.Piece) []core.Intent {
	if s.Round%2 != 0 {
		return nil
	}
	return []core.Intent{{
		ActorID: p.ID, Kind: core.IntentVortexPull, Origin: p.Pos, Amount: 1, Note: "pull",
	}}
}

// planEye: the Eye's pressure comes from replacing the tide (left→right→
// north→south half-board collapse) and from summoning cannons once it is at or
// below half HP every third round. It has no separate attack intent; its damage
// windows and summons are the whole fight.
func planEye(s *core.BattleState, p core.Piece, cfg Config) []core.Intent {
	var out []core.Intent
	if p.HP*2 <= p.MaxHP && s.Round%3 == 0 {
		out = append(out, core.Intent{
			ActorID: p.ID, Kind: core.IntentSummon, Origin: p.Pos, Amount: cfg.SummonArmor, Note: "summon",
		})
	}
	return out
}

// Plan returns the locked intents for this round in deterministic execution
// order: enemy pieces in ID order, with one primary intent each (the Eye can
// additionally summon on qualifying rounds).
func Plan(s *core.BattleState, cfg Config) []core.Intent {
	rng := planRNG(s, cfg)
	var out []core.Intent
	for _, p := range s.Pieces {
		if !canPlan(s, p) {
			continue
		}
		switch p.Kind {
		case core.PieceCannon:
			out = append(out, planCannon(s, p, cfg)...)
		case core.PieceCrab:
			out = append(out, planCrab(s, p, cfg)...)
		case core.PieceStrider:
			out = append(out, planStrider(s, p, cfg)...)
		case core.PiecePincer:
			out = append(out, planPincer(s, p, rng)...)
		case core.PieceVortex:
			out = append(out, planVortex(s, p)...)
		case core.PieceEye:
			out = append(out, planEye(s, p, cfg)...)
		case core.PieceSeaMine:
			// Neutral, no intent.
		}
	}
	return out
}

// ---- installed reactions ---------------------------------------------------

func installCrabRecoil(e *core.Engine, pc *core.PushContext, res core.PushResult) {
	if pc == nil || res.Cause != core.CauseRam {
		return
	}
	target := e.State.PieceByID(res.TargetID)
	if target == nil || target.Kind != core.PieceCrab {
		return
	}
	switch res.Outcome {
	case core.PushBlockedByPiece, core.PushBlockedByHigh, core.PushSavedByArmor:
	default:
		return
	}
	ram := e.State.PieceByID(pc.ActorID)
	if ram == nil || !ram.Alive || !core.OrthAdjacent(ram.Pos, target.Pos) {
		return
	}
	e.EmitEvent(core.Event{Type: core.EvtCurseBacklash, Cause: core.CauseCrabRecoil, Pos: ram.Pos, PieceID: ram.ID, OtherID: target.ID, Kind: ram.Kind, Text: "礁壳蟹反震"})
	e.MarkTerrainDrop(ram.Pos, core.CauseCrabRecoil)
}

func isOwnedBoss(kind core.PieceKind) bool {
	return kind == core.PiecePincer || kind == core.PieceEye
}

// onHighCollision lets the Pincer and Eye take one HP damage (ignoring Armor)
// when slammed against a High rock face. The High cell itself cracks once.
func onHighCollision(e *core.Engine, pc *core.PushContext, target *core.Piece, dest core.Pos) bool {
	if target == nil || !isOwnedBoss(target.Kind) || e.State.PieceAt(dest) != nil {
		return false
	}
	e.DamageBoss(target.ID, 1, "地形撞击")
	e.MarkTerrainDrop(dest, core.CauseBossSlam)
	return true
}

// onWaterEntry implements:
//   - Pincer/Eye shoreline swallows (lose 1 HP, stay; Tide cannot hurt them),
//   - Pincer's death shockwave when it loses HP from a shove into water,
//   - Vortex damage when a mine or minion enters one of its four cells.
func onWaterEntry(e *core.Engine, victim *core.Piece, dest core.Pos, cause core.Cause, isPush bool) bool {
	if victim == nil || !victim.Alive {
		return false
	}
	// Vortex boss feeding. Normally only units entering the central 2x2
	// footprint are consumed. Reef Horn broadens this to any drowning of a
	// non-boss enemy/mine, giving the Wave-less Breaker fleet a reliable way
	// to damage the Act 2 boss through the shoves and collapses it already
	// relies on.
	if vortex := e.State.VortexAlive(); vortex != nil && victim.ID != vortex.ID {
		if victim.Team != core.TeamPlayer && !isOwnedBoss(victim.Kind) {
			centerFeed := dest.Valid() && e.State.IsVortexCell(dest)
			hornFeed := e.State.HasRelic(core.RelicReefHorn)
			if centerFeed || hornFeed {
				e.DamageBoss(vortex.ID, 1, "漩涡吞噬")
				return false // the minion/mine still drowns
			}
		}
	}
	if !isOwnedBoss(victim.Kind) {
		return false
	}
	// The Eye/Pincer rides its own tide safely.
	if cause == core.CauseTide {
		return true
	}
	e.DamageBoss(victim.ID, 1, "坠海冲击")
	if victim.Kind == core.PiecePincer {
		center := victim.Pos
		e.EmitEvent(core.Event{Type: core.EvtBossShock, Cause: core.CauseBossShock, PieceID: victim.ID, Pos: center, Kind: victim.Kind, Text: "裂礁巨钳震击"})
		var neighbors []*core.Piece
		for i := range e.State.Pieces {
			p := &e.State.Pieces[i]
			if !p.Alive || p.Fixed || p.ID == victim.ID {
				continue
			}
			// "周围 1 格" includes all 8 neighbouring cells (rules spell out
			// "正交相邻" when only the four cardinal cells are intended).
			if core.Adjacent8(center, p.Pos) {
				neighbors = append(neighbors, p)
			}
		}
		sort.SliceStable(neighbors, func(i, j int) bool { return neighbors[i].ID < neighbors[j].ID })
		for _, t := range neighbors {
			if !t.Alive {
				continue
			}
			dir, ok := core.UnitDir(center, t.Pos)
			if !ok {
				continue
			}
			pc := core.PushContext{
				ActorID:     victim.ID,
				TargetID:    t.ID,
				Dir:         dir,
				Steps:       1,
				Cause:       core.CauseBossShock,
				ExplodeMine: true,
			}
			e.PushUnit(&pc)
		}
	}
	return true
}
