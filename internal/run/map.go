package run

import (
	"fmt"
	"hash/fnv"

	"tidefall/internal/core"
)

// NodeType is the kind of encounter on an act map.
type NodeType string

const (
	NodeBattle NodeType = "battle"
	NodeElite  NodeType = "elite"
	NodeHarbor NodeType = "harbor"
	NodeShrine NodeType = "shrine"
	NodeBoss   NodeType = "boss"
)

func (t NodeType) Label() string {
	switch t {
	case NodeBattle:
		return "常规海战"
	case NodeElite:
		return "精英暗礁"
	case NodeHarbor:
		return "避风港"
	case NodeShrine:
		return "潮汐神龛"
	case NodeBoss:
		return "海域 Boss"
	default:
		return string(t)
	}
}

func (t NodeType) IsBattle() bool { return t == NodeBattle || t == NodeElite || t == NodeBoss }

// MapNode is one node on the branching act map.
type MapNode struct {
	ID      int      `json:"id"`
	Layer   int      `json:"layer"`
	Slot    int      `json:"slot"`
	Type    NodeType `json:"type"`
	Name    string   `json:"name"`
	Desc    string   `json:"desc"`
	Next    []int    `json:"next,omitempty"`
	Act     int      `json:"act"`
	Cycle   int      `json:"cycle,omitempty"`
	Cleared bool     `json:"cleared,omitempty"`
}

// ActMap is the five-layer branching map for one act.
type ActMap struct {
	Act    int       `json:"act"`
	Cycle  int       `json:"cycle,omitempty"`
	Layers [][]int   `json:"layers"` // node IDs per layer
	Nodes  []MapNode `json:"nodes"`
}

// ActTitle returns the display name of an act.
func ActTitle(act int) string {
	switch act {
	case 1:
		return "浅滩礁群"
	case 2:
		return "漩涡裂谷"
	case 3:
		return "渊潮祭坛"
	default:
		return "无尽潮汐"
	}
}

// BossKindForAct returns the sea-area boss for an act.
func BossKindForAct(act int) core.PieceKind {
	switch act {
	case 1:
		return core.PiecePincer
	case 2:
		return core.PieceVortex
	default:
		return core.PieceEye
	}
}

// ActNameWithCycle formats the act header, including Endless cycle when active.
func ActNameWithCycle(act, cycle int) string {
	if cycle > 0 {
		return fmt.Sprintf("无尽潮汐 · 第 %d 轮 · %s", cycle, ActTitle(act))
	}
	return fmt.Sprintf("第 %d 幕 · %s", act, ActTitle(act))
}

func hash64(parts ...any) uint64 {
	h := fnv.New64a()
	for _, p := range parts {
		_, _ = fmt.Fprintf(h, "%v|", p)
	}
	return h.Sum64()
}

// NewActMap deterministically builds the five-layer act skeleton:
//
//	L0: 3 choices (battle / battle / elite)
//	L1: 2 choices (harbor / shrine)
//	L2: 3 choices (battle / elite / battle)
//	L3: 3 choices (battle / battle / elite)
//	L4: 1 boss
//
// Every node connects to every node on the next layer, so each layer keeps its
// 2–3 choices while every route still contains 3 battles + 1 service + boss.
func NewActMap(seed int64, act, cycle int) ActMap {
	m := ActMap{Act: act, Cycle: cycle}
	baseTypes := [][]NodeType{
		{NodeBattle, NodeBattle, NodeElite},
		{NodeHarbor, NodeShrine},
		{NodeBattle, NodeElite, NodeBattle},
		{NodeBattle, NodeBattle, NodeElite},
		{NodeBoss},
	}
	// Rotate which of the combat slots carries the elite node for variety.
	h := hash64("map", seed, act, cycle)
	if h%2 == 1 {
		baseTypes[2] = []NodeType{NodeElite, NodeBattle, NodeBattle}
		baseTypes[3] = []NodeType{NodeBattle, NodeElite, NodeBattle}
	}
	m.Layers = make([][]int, len(baseTypes))
	nextID := 0
	for layer, types := range baseTypes {
		for slot, t := range types {
			id := nextID
			nextID++
			m.Layers[layer] = append(m.Layers[layer], id)
			n := MapNode{ID: id, Layer: layer, Slot: slot, Type: t, Act: act, Cycle: cycle}
			switch t {
			case NodeBattle:
				n.Name = "常规海战"
				n.Desc = "击沉敌方全部核心单位，获得潮汐贝与 3 选 1 奖励。"
			case NodeElite:
				n.Name = "精英暗礁"
				n.Desc = "敌人携带词缀，击破后必掉稀有遗物与大量潮汐贝。"
			case NodeHarbor:
				n.Name = "避风港"
				n.Desc = "修复船壳，或为 1 枚棋子镶嵌随机刻印。"
			case NodeShrine:
				n.Name = "潮汐神龛"
				n.Desc = "获取 1 个潮汐术卷轴，或献祭 1 点船壳换取诅咒遗物。"
			case NodeBoss:
				n.Name = bossName(act)
				n.Desc = bossDescShort(act)
			}
			m.Nodes = append(m.Nodes, n)
		}
	}
	for layer := 0; layer < len(m.Layers)-1; layer++ {
		for _, id := range m.Layers[layer] {
			n := &m.Nodes[id]
			n.Next = append([]int(nil), m.Layers[layer+1]...)
		}
	}
	return m
}

func bossName(act int) string {
	switch act {
	case 1:
		return "裂礁巨钳"
	case 2:
		return "漩涡母体"
	default:
		return "渊潮之眼"
	}
}

func bossDescShort(act int) string {
	switch act {
	case 1:
		return "HP 3 · 护盾 1：横扫整行、砸裂平地，把巨钳撞向高地或深海。"
	case 2:
		return "HP 4 · 固定中央漩涡：推入浮雷/小兵或以汐师水流直击。"
	default:
		return "HP 5：半边循环沉没，半血后召唤藤壶炮手。"
	}
}

// Node returns the map node by ID.
func (m *ActMap) Node(id int) (*MapNode, bool) {
	if id < 0 || id >= len(m.Nodes) {
		return nil, false
	}
	if m.Nodes[id].ID != id {
		for i := range m.Nodes {
			if m.Nodes[i].ID == id {
				return &m.Nodes[i], true
			}
		}
		return nil, false
	}
	return &m.Nodes[id], true
}

// Choices returns the node IDs reachable next. At the start of an act
// (Position == -1) this is layer 0; otherwise it is the current node's Next.
func (r *RunState) Choices() []int {
	if r == nil || r.Phase != PhaseMap {
		return nil
	}
	if r.Position < 0 {
		if len(r.Map.Layers) == 0 {
			return nil
		}
		return append([]int(nil), r.Map.Layers[0]...)
	}
	n, ok := r.Map.Node(r.Position)
	if !ok {
		return nil
	}
	return append([]int(nil), n.Next...)
}

// CurrentNode returns the node the player is standing on, or nil at act start.
func (r *RunState) CurrentNode() *MapNode {
	if r == nil || r.Position < 0 {
		return nil
	}
	n, _ := r.Map.Node(r.Position)
	return n
}
