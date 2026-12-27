package game

import "tidefall/internal/core"

// sandboxHost is a self-contained BattleHost for daily puzzles and tutorial
// levels. It owns its own copy of the battle state and an undo stack.
type sandboxHost struct {
	state       core.BattleState
	rules       core.Rules
	undo        []core.BattleState
	panelMode   string
	targetID    int
	allowEnd    bool
	allowScroll bool
	headerFn    func(h *sandboxHost) string
	leftHeader  string
	onOutcome   func(core.Outcome)
	onLimit     func()
	onAnimDone  func()
	onChange    func()
	lastAction  core.Action
	lastEvents  []core.Event
}

func newSandboxHost(state core.BattleState) *sandboxHost {
	return &sandboxHost{state: state.Clone()}
}

func (h *sandboxHost) State() *core.BattleState { return &h.state }
func (h *sandboxHost) Rules() core.Rules        { return h.rules }
func (h *sandboxHost) Apply(a core.Action) ([]core.Event, error) {
	old := h.state.Clone()
	ns, evs, err := core.Apply(h.state, a, h.rules)
	if err != nil {
		return nil, err
	}
	if a.Type == core.ActionEndTurn {
		h.undo = nil
	} else {
		h.undo = append(h.undo, old)
	}
	h.state = ns
	h.lastAction = a
	h.lastEvents = append([]core.Event(nil), evs...)
	return evs, nil
}
func (h *sandboxHost) Undo() bool {
	if len(h.undo) == 0 {
		return false
	}
	h.state = h.undo[len(h.undo)-1]
	h.undo = h.undo[:len(h.undo)-1]
	return true
}
func (h *sandboxHost) CanUndo() bool {
	return len(h.undo) > 0
}
func (h *sandboxHost) AfterMutation() {
	if h.onChange != nil {
		h.onChange()
	}
}
func (h *sandboxHost) AllowScrolls() bool { return h.allowScroll }
func (h *sandboxHost) AllowEndTurn() bool { return h.allowEnd }
func (h *sandboxHost) PanelMode() string  { return h.panelMode }
func (h *sandboxHost) Header() string {
	if h.headerFn != nil {
		return h.headerFn(h)
	}
	return ""
}

// LeftHeader optionally overrides the narrow left-panel title line.
func (h *sandboxHost) LeftHeader() string { return h.leftHeader }
func (h *sandboxHost) OnOutcome(o core.Outcome) {
	if h.onOutcome != nil {
		h.onOutcome(o)
	}
}
func (h *sandboxHost) OnLimitReached() {
	if h.onLimit != nil {
		h.onLimit()
	}
}
func (h *sandboxHost) OnAnimDone() {
	if h.onAnimDone != nil {
		h.onAnimDone()
	}
}

// TargetID lets the shared board UI draw the starred objective marker.
func (h *sandboxHost) TargetID() int { return h.targetID }

// DailyNav wires daily-puzzle-only navigation buttons drawn in the left panel.
type DailyNav struct {
	Date    string
	Today   string
	Cleared bool
	OnPrev  func()
	OnNext  func()
	OnRetry func()
	OnBack  func()
}
