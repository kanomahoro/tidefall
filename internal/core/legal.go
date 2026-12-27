package core

import "fmt"

// MoveSpecFor reports the movement allowances of a piece after sigils, curses
// and relic effects. Swift adds one to every movement mode; Rust Tip subtracts
// one from range but never below the base minimum for that mode.
func MoveSpecFor(s *BattleState, p Piece) MoveSpec {
	if p.Team != TeamPlayer {
		return MoveSpec{}
	}
	swift := p.SigilCount(SigilSwift)
	rust := 0
	if s.HasRelic(CurseRustTip) {
		rust = 1
	}
	ms := MoveSpec{Swift: swift, Doom: s.HasRelic(RelicDoomChain) && p.Kind == PieceAnchor && s.OnlyAnchorAlive()}
	switch p.Kind {
	case PieceAnchor, PieceWave:
		ms.MaxRange = max(1, 1+swift-rust)
	case PieceRam:
		ms.MaxRange = max(1, 2+swift-rust)
	case PieceSkip:
		// MaxRange stores the straight-leap maximum; diagonal range is 1+swift-rust.
		ms.MaxRange = max(2, 2+swift-rust)
	}
	return ms
}

func (s *BattleState) pieceActionAllowance(p Piece) int {
	if s.HasRelic(RelicDoomChain) && p.Kind == PieceAnchor && s.OnlyAnchorAlive() {
		return 2
	}
	return 1
}

func canPieceActNow(s *BattleState, p Piece) error {
	if p.Team != TeamPlayer || !p.Alive {
		return fmt.Errorf("%w: 不是存活的己方棋子", ErrIllegalAction)
	}
	if s.ActionsUsed >= s.ActionsLimit {
		return ErrNotEnoughActions
	}
	if p.Acted >= s.pieceActionAllowance(p) && s.ResetTokens <= 0 {
		return ErrPieceCannotAct
	}
	return nil
}

// MoveTargets returns all legal empty destinations for a normal move of p
// (excluding Ram's optional shove choice; that is handled separately).
func MoveTargets(s *BattleState, p Piece) []Pos {
	if p.Team != TeamPlayer || !p.Alive {
		return nil
	}
	ms := MoveSpecFor(s, p)
	var out []Pos
	add := func(pos Pos) {
		if !pos.Valid() || s.PieceAt(pos) != nil || s.Board[pos.R][pos.C] == Water {
			return
		}
		out = append(out, pos)
	}
	clearPath := func(to Pos) bool {
		d, ok := UnitDir(p.Pos, to)
		if !ok {
			return false
		}
		steps := max(Abs(to.R-p.Pos.R), Abs(to.C-p.Pos.C))
		for i := 1; i < steps; i++ {
			mid := p.Pos.Add(Pos{d.R * i, d.C * i})
			if !mid.Valid() || s.Board[mid.R][mid.C] == Water || s.PieceAt(mid) != nil {
				return false
			}
		}
		return true
	}
	switch p.Kind {
	case PieceAnchor, PieceRam, PieceWave:
		for _, d := range Dir4 {
			for dist := 1; dist <= ms.MaxRange; dist++ {
				to := p.Pos.Add(Pos{d.R * dist, d.C * dist})
				if !to.Valid() {
					break
				}
				if s.Board[to.R][to.C] == Water || s.PieceAt(to) != nil {
					break
				}
				if p.Kind != PieceRam && !clearPath(to) {
					continue
				}
				add(to)
			}
		}
	case PieceSkip:
		// Diagonal steps: 1 by default; Swift extends the leap diagonally.
		diagMax := max(1, 1+ms.Swift)
		if s.HasRelic(CurseRustTip) {
			diagMax = max(1, diagMax-1)
		}
		for _, d := range Dir8[4:] {
			for dist := 1; dist <= diagMax; dist++ {
				to := p.Pos.Add(Pos{d.R * dist, d.C * dist})
				if !to.Valid() {
					break
				}
				if dist == 1 {
					if s.PieceAt(to) == nil && s.Board[to.R][to.C] != Water {
						add(to)
					}
				} else if s.PieceAt(to) == nil && s.Board[to.R][to.C] != Water {
					// Multi-step diagonal leaps ignore intermediate cells.
					add(to)
				}
			}
		}
		// Straight line leaps ignore terrain and pieces in between.
		for _, d := range Dir4 {
			for dist := 2; dist <= ms.MaxRange; dist++ {
				to := p.Pos.Add(Pos{d.R * dist, d.C * dist})
				if !to.Valid() {
					break
				}
				add(to)
			}
		}
	}
	return out
}

// PushVictims returns the IDs of pieces Ram may shove after landing on dest.
func PushVictims(s *BattleState, dest Pos) []int {
	var out []int
	for _, p := range s.Pieces {
		if !p.Alive || p.Fixed || p.Team == TeamPlayer {
			continue
		}
		if OrthAdjacent(dest, p.Pos) {
			out = append(out, p.ID)
		}
	}
	return out
}

// RaiseTargets returns the cells Anchor can raise with its current rules.
func RaiseTargets(s *BattleState, p Piece) []Pos {
	if p.Kind != PieceAnchor || p.Team != TeamPlayer || !p.Alive {
		return nil
	}
	dirs := Dir4
	if s.HasRelic(RelicDoomChain) && s.OnlyAnchorAlive() {
		dirs = Dir8
	}
	var out []Pos
	seen := map[Pos]bool{}
	for _, d := range dirs {
		pos := p.Pos.Add(d)
		if seen[pos] {
			continue
		}
		seen[pos] = true
		if !pos.Valid() || s.PieceAt(pos) != nil || s.IsVortexCell(pos) {
			continue
		}
		if t := s.Board[pos.R][pos.C]; t == Water || t == Land {
			out = append(out, pos)
		}
	}
	// Canonical reading order.
	return SortedCells(out)
}

// RaiseExtraCapacity is how many extra adjacent cells may be raised alongside
// the primary target (回响, plus 贪潮基座's two extra targets).
func RaiseExtraCapacity(s *BattleState, p Piece) int {
	if p.Kind != PieceAnchor {
		return 0
	}
	cap := p.SigilCount(SigilEcho)
	if s.HasRelic(CurseGreedyBase) {
		cap += 2
	}
	return cap
}

// WaveDirections returns the ray directions available to a Wave piece.
func WaveDirections(p Piece) []Pos {
	if p.SigilCount(SigilDiagWave) > 0 {
		return Dir8
	}
	return Dir4
}

func rayStep(p, dir Pos, step int) Pos {
	return Pos{p.R + dir.R*step, p.C + dir.C*step}
}

// waveRayTarget finds the first blocking piece along a Wave ray at distance
// 2..3. A piece at distance 1 blocks the ray entirely.
func waveRayTarget(s *BattleState, p Piece, dir Pos) (id int, ok bool) {
	for step := 1; step <= 3; step++ {
		pos := rayStep(p.Pos, dir, step)
		if !pos.Valid() {
			return 0, false
		}
		occ := s.PieceAt(pos) // fixed vortex does not block a ray
		if occ != nil {
			if step >= 2 && step <= 3 {
				return occ.ID, true
			}
			return 0, false
		}
	}
	return 0, false
}

// waveCanStrikeVortex reports whether a Wave can directly hit the Vortex ghost
// along an allowed ray at distance 2..3 with no intervening piece.
func waveCanStrikeVortex(s *BattleState, p, vortex Piece) bool {
	if !vortex.Alive || vortex.Kind != PieceVortex {
		return false
	}
	d, ok := UnitDir(p.Pos, vortex.Pos)
	if !ok {
		return false
	}
	allowed := false
	for _, wd := range WaveDirections(p) {
		if wd == d {
			allowed = true
			break
		}
	}
	if !allowed {
		return false
	}
	dist := max(Abs(vortex.Pos.R-p.Pos.R), Abs(vortex.Pos.C-p.Pos.C))
	if dist < 2 || dist > 3 {
		return false
	}
	for step := 1; step < dist; step++ {
		if s.PieceAt(rayStep(p.Pos, d, step)) != nil {
			return false
		}
	}
	return true
}

// VortexAlive returns the living Vortex boss, if any.
func (s *BattleState) VortexAlive() *Piece {
	for i := range s.Pieces {
		p := &s.Pieces[i]
		if p.Alive && p.Kind == PieceVortex {
			return p
		}
	}
	return nil
}

// IsVortexCell reports whether pos is one of the four center cells and belongs
// to the living Vortex.
func (s *BattleState) IsVortexCell(pos Pos) bool {
	return pos.IsCenter() && s.VortexAlive() != nil
}

func legalScrollActions(s *BattleState) []Action {
	var out []Action
	if s.HasScroll(ScrollRaise) {
		for r := 0; r < BoardSize; r++ {
			for c := 0; c < BoardSize; c++ {
				pos := Pos{r, c}
				if s.Board[r][c] != Water || s.AnyAt(pos) != nil || s.IsVortexCell(pos) {
					continue
				}
				out = append(out, Action{Type: ActionScrollRaise, To: pos})
			}
		}
	}
	if s.HasScroll(ScrollSwap) {
		var ids []int
		for _, p := range s.Pieces {
			if p.Alive && !p.Fixed {
				ids = append(ids, p.ID)
			}
		}
		for i := 0; i < len(ids); i++ {
			for j := i + 1; j < len(ids); j++ {
				out = append(out, Action{Type: ActionScrollSwap, PieceID: ids[i], TargetID: ids[j]})
			}
		}
	}
	if s.HasScroll(ScrollEbb) {
		if len(NextTideCells(s)) > 0 {
			out = append(out, Action{Type: ActionScrollEbb})
		}
	}
	if s.HasScroll(ScrollQuake) {
		for axis := uint8(0); axis < 2; axis++ {
			for idx := 0; idx < BoardSize; idx++ {
				var dirs []Pos
				if axis == 0 {
					dirs = []Pos{DirLeft, DirRight}
				} else {
					dirs = []Pos{DirUp, DirDown}
				}
				for _, d := range dirs {
					has := false
					for _, p := range s.Pieces {
						if !p.Alive || p.Fixed || p.Kind == PieceAnchor {
							continue
						}
						if axis == 0 && p.Pos.R == idx {
							has = true
						} else if axis == 1 && p.Pos.C == idx {
							has = true
						}
					}
					if has {
						out = append(out, Action{Type: ActionScrollQuake, LineAxis: axis, LineIndex: idx, Dir: d})
					}
				}
			}
		}
	}
	return out
}

func legalRaiseExtras(targets []Pos, primary Pos, cap int) [][]Pos {
	if cap <= 0 {
		return nil
	}
	var others []Pos
	for _, t := range targets {
		if t != primary {
			others = append(others, t)
		}
	}
	limit := min(cap, len(others))
	var out [][]Pos
	var rec func(start int, cur []Pos)
	rec = func(start int, cur []Pos) {
		if len(cur) > 0 {
			out = append(out, append([]Pos(nil), cur...))
		}
		if len(cur) == limit {
			return
		}
		for i := start; i < len(others); i++ {
			rec(i+1, append(cur, others[i]))
		}
	}
	rec(0, nil)
	return out
}

func waveActionsFor(s *BattleState, p Piece) []Action {
	var out []Action
	for _, dir := range WaveDirections(p) {
		if id, ok := waveRayTarget(s, p, dir); ok {
			out = append(out, Action{Type: ActionWave, PieceID: p.ID, TargetID: id, WaveMode: WavePush})
			out = append(out, Action{Type: ActionWave, PieceID: p.ID, TargetID: id, WaveMode: WavePull})
		}
	}
	if v := s.VortexAlive(); v != nil && waveCanStrikeVortex(s, p, *v) {
		out = append(out, Action{Type: ActionWave, PieceID: p.ID, TargetID: v.ID, WaveMode: WaveStrike})
	}
	return out
}

// legalCoreActions returns every piece action and scroll action, excluding
// EndTurn. Order is deterministic: player piece ID order, then move/raise/wave,
// then scrolls in canonical order.
func legalCoreActions(s *BattleState, r Rules) []Action {
	var out []Action
	if s.Outcome != Ongoing {
		return nil
	}
	for _, p := range s.Pieces {
		if !p.Alive || p.Team != TeamPlayer {
			continue
		}
		if canPieceActNow(s, p) != nil {
			continue
		}
		for _, to := range MoveTargets(s, p) {
			out = append(out, Action{Type: ActionMove, PieceID: p.ID, To: to})
			if p.Kind == PieceRam {
				for _, vid := range PushVictims(s, to) {
					out = append(out, Action{Type: ActionMove, PieceID: p.ID, To: to, TargetID: vid})
				}
			}
		}
		if p.Kind == PieceAnchor {
			targets := RaiseTargets(s, p)
			cap := RaiseExtraCapacity(s, p)
			for _, t := range targets {
				out = append(out, Action{Type: ActionRaise, PieceID: p.ID, To: t})
				for _, extras := range legalRaiseExtras(targets, t, cap) {
					out = append(out, Action{Type: ActionRaise, PieceID: p.ID, To: t, Extras: extras})
				}
			}
		}
		if p.Kind == PieceWave {
			out = append(out, waveActionsFor(s, p)...)
		}
	}
	out = append(out, legalScrollActions(s)...)
	return out
}

// LegalActions returns all actions the player may currently take, including
// EndTurn when it is allowed. Hover previews and UI highlighting iterate this
// slice and validate candidates with Apply on a clone.
func LegalActions(s *BattleState, r Rules) []Action {
	core := legalCoreActions(s, r)
	if s.Outcome == Ongoing && endTurnAllowed(s, core) {
		core = append(core, Action{Type: ActionEndTurn})
	}
	return core
}

func hasPieceActionIn(core []Action) bool {
	for _, a := range core {
		if a.Type < ActionScrollRaise {
			return true
		}
	}
	return false
}

func endTurnAllowed(s *BattleState, core []Action) bool {
	return s.ActionsUsed > 0 || (len(core) > 0 && !hasPieceActionIn(core))
}

func (e *Engine) hasAnyLegalAction() bool {
	core := legalCoreActions(e.State, *e.Rules)
	// Any core action (piece or scroll) means the player is not stuck.
	return len(core) > 0
}

// ValidateAction checks an action against the full rules. It is used by Apply
// and can be called by UI when building custom action sequences.
func ValidateAction(s *BattleState, a Action, r Rules) error {
	if s.Outcome != Ongoing {
		return ErrBattleOver
	}
	switch a.Type {
	case ActionEndTurn:
		core := legalCoreActions(s, r)
		if !endTurnAllowed(s, core) {
			return ErrMustActFirst
		}
		return nil
	case ActionMove:
		return validateMove(s, a)
	case ActionRaise:
		return validateRaise(s, a)
	case ActionWave:
		return validateWave(s, a)
	case ActionScrollRaise:
		if !s.HasScroll(ScrollRaise) || !a.To.Valid() || s.Board[a.To.R][a.To.C] != Water || s.AnyAt(a.To) != nil || s.IsVortexCell(a.To) {
			return fmt.Errorf("%w: 抬升目标无效", ErrIllegalAction)
		}
		return nil
	case ActionScrollSwap:
		if !s.HasScroll(ScrollSwap) || a.PieceID == a.TargetID {
			return fmt.Errorf("%w: 换位目标无效", ErrIllegalAction)
		}
		p1, p2 := s.PieceByID(a.PieceID), s.PieceByID(a.TargetID)
		if p1 == nil || p2 == nil || !p1.Alive || !p2.Alive || p1.Fixed || p2.Fixed {
			return fmt.Errorf("%w: 换位目标无效", ErrIllegalAction)
		}
		return nil
	case ActionScrollEbb:
		if !s.HasScroll(ScrollEbb) || len(NextTideCells(s)) == 0 {
			return fmt.Errorf("%w: 退潮令无效", ErrIllegalAction)
		}
		return nil
	case ActionScrollQuake:
		if !s.HasScroll(ScrollQuake) || a.LineIndex < 0 || a.LineIndex >= BoardSize || (a.LineAxis != 0 && a.LineAxis != 1) {
			return fmt.Errorf("%w: 海震目标无效", ErrIllegalAction)
		}
		if a.LineAxis == 0 && a.Dir != DirLeft && a.Dir != DirRight {
			return fmt.Errorf("%w: 海震方向无效", ErrIllegalAction)
		}
		if a.LineAxis == 1 && a.Dir != DirUp && a.Dir != DirDown {
			return fmt.Errorf("%w: 海震方向无效", ErrIllegalAction)
		}
		for _, act := range legalScrollActions(s) {
			if act.Type == ActionScrollQuake && act.LineAxis == a.LineAxis && act.LineIndex == a.LineIndex && act.Dir == a.Dir {
				return nil
			}
		}
		return fmt.Errorf("%w: 海震线上没有目标", ErrIllegalAction)
	default:
		return ErrIllegalAction
	}
}

func validateMove(s *BattleState, a Action) error {
	p := s.PieceByID(a.PieceID)
	if p == nil {
		return fmt.Errorf("%w: 棋子不存在", ErrIllegalAction)
	}
	if err := canPieceActNow(s, *p); err != nil {
		return err
	}
	ok := false
	for _, t := range MoveTargets(s, *p) {
		if t == a.To {
			ok = true
			break
		}
	}
	if !ok {
		return fmt.Errorf("%w: 落点无效", ErrIllegalAction)
	}
	if p.Kind == PieceRam {
		if a.TargetID == 0 {
			return nil
		}
		for _, id := range PushVictims(s, a.To) {
			if id == a.TargetID {
				return nil
			}
		}
		return fmt.Errorf("%w: 推挤目标不在相邻格", ErrIllegalAction)
	}
	if a.TargetID != 0 {
		return fmt.Errorf("%w: 只有撞角可以推挤", ErrIllegalAction)
	}
	return nil
}

func validateRaise(s *BattleState, a Action) error {
	p := s.PieceByID(a.PieceID)
	if p == nil || p.Kind != PieceAnchor || p.Team != TeamPlayer {
		return fmt.Errorf("%w: 只有锚卫可以筑高", ErrIllegalAction)
	}
	if err := canPieceActNow(s, *p); err != nil {
		return err
	}
	targets := RaiseTargets(s, *p)
	valid := func(pos Pos) bool {
		for _, t := range targets {
			if t == pos {
				return true
			}
		}
		return false
	}
	if !valid(a.To) {
		return fmt.Errorf("%w: 筑高主目标无效", ErrIllegalAction)
	}
	if len(a.Extras) > RaiseExtraCapacity(s, *p) {
		return fmt.Errorf("%w: 额外筑高目标过多", ErrIllegalAction)
	}
	seen := map[Pos]bool{a.To: true}
	for _, ex := range a.Extras {
		if seen[ex] || !valid(ex) {
			return fmt.Errorf("%w: 额外筑高目标无效", ErrIllegalAction)
		}
		seen[ex] = true
	}
	return nil
}

func validateWave(s *BattleState, a Action) error {
	p := s.PieceByID(a.PieceID)
	if p == nil || p.Kind != PieceWave || p.Team != TeamPlayer {
		return fmt.Errorf("%w: 只有汐师可以施放水流", ErrIllegalAction)
	}
	if err := canPieceActNow(s, *p); err != nil {
		return err
	}
	for _, act := range waveActionsFor(s, *p) {
		if act.TargetID == a.TargetID && act.WaveMode == a.WaveMode {
			return nil
		}
	}
	return fmt.Errorf("%w: 水流目标无效", ErrIllegalAction)
}
