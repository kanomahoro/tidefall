package game

import (
	"fmt"

	"github.com/hajimehoshi/ebiten/v2"

	"tidefall/internal/core"
	"tidefall/internal/run"
)

// runBattleHost adapts a RunState's active battle to the shared BattleHost.
type runBattleHost struct {
	g *Game
}

func (h *runBattleHost) State() *core.BattleState { return &h.g.run.Battle.State }
func (h *runBattleHost) Rules() core.Rules        { return h.g.run.BattleRules() }
func (h *runBattleHost) Apply(a core.Action) ([]core.Event, error) {
	return h.g.run.ApplyAction(a)
}
func (h *runBattleHost) Undo() bool { return h.g.run.Undo() }
func (h *runBattleHost) CanUndo() bool {
	return h.g.run != nil && h.g.run.Battle != nil && len(h.g.run.Battle.Undo) > 0 && h.g.run.Battle.State.Outcome == core.Ongoing
}
func (h *runBattleHost) AfterMutation()     { h.g.persistRun() }
func (h *runBattleHost) AllowScrolls() bool { return true }
func (h *runBattleHost) AllowEndTurn() bool { return true }
func (h *runBattleHost) PanelMode() string  { return "run" }
func (h *runBattleHost) Header() string {
	r := h.g.run
	if r == nil || r.Battle == nil {
		return ""
	}
	bs := r.Battle
	kind := ""
	switch bs.NodeType {
	case run.NodeBoss:
		kind = "海域 Boss"
	case run.NodeElite:
		kind = "精英暗礁"
	default:
		kind = "常规海战"
	}
	line1 := fmt.Sprintf("%s · %s · %s · 第 %d 回合", run.ActNameWithCycle(r.Act, r.Cycle), kind, bs.EncounterName, bs.State.Round)
	line2 := "击败全部敌方核心单位。锚卫阵亡或船壳归 0 即失败；Z 可撤销本回合动作。"
	if bs.NodeType == run.NodeBoss {
		switch r.Act {
		case 1:
			line2 = "裂礁巨钳：把它撞向高地或推入深水；留意奇数回合横扫与偶数回合砸裂。"
		case 2:
			line2 = "漩涡母体：免疫普通推挤。把浮雷/小兵送入中央漩涡，或用汐师水流直击。"
		case 3:
			line2 = "渊潮之眼：潮汐按左→右→北→南沉没半边棋盘；半血后每 3 回合召唤炮手。"
		}
	} else if bs.NodeType == run.NodeElite {
		line2 = "精英敌人携带词缀（带盾/嗜水）。查看敌人悬浮说明与红色意图后再落子。"
	}
	return line1 + "\n" + line2
}
func (h *runBattleHost) OnOutcome(outcome core.Outcome) { h.g.finishBattleFlow(outcome) }
func (h *runBattleHost) OnLimitReached()                {}
func (h *runBattleHost) OnAnimDone()                    {}

type battleScene struct {
	g    *Game
	host *runBattleHost
	ctrl *battleController
}

func newBattleScene(g *Game) *battleScene {
	s := &battleScene{g: g}
	s.host = &runBattleHost{g: g}
	s.ctrl = newBattleController(g, s.host, true)
	s.ctrl.onOpenSettings = func() {
		g.persistRun()
		g.openSettings(func() { g.routeRun() })
	}
	s.ctrl.onSaveReturn = func() {
		g.persistRun()
		g.toMainMenu()
	}
	s.ctrl.onAbandon = func() {
		g.abandonRun()
	}
	return s
}

func (s *battleScene) Enter(g *Game) {
	if g.run != nil && g.run.Battle != nil && g.run.Battle.NodeType == run.NodeBoss {
		g.audio.PlayBGM(bgmTheme)
	} else {
		g.audio.PlayBGM(bgmLoop)
	}
}

func (s *battleScene) Update(g *Game, dt float64) {
	if g.run == nil || g.run.Battle == nil {
		g.toMainMenu()
		return
	}
	s.ctrl.Update(dt)
}

func (s *battleScene) Draw(g *Game, dst *ebiten.Image) {
	s.ctrl.Draw(dst)
}
