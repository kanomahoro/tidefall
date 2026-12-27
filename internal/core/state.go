package core

// BattleState is the complete, serialisable truth of one battle. It is a value
// type: Clone produces an independent copy for previews, undo snapshots and
// trial simulations.
type BattleState struct {
	Board         [BoardSize][BoardSize]Terrain `json:"board"`
	Pieces        []Piece                       `json:"pieces"`
	NextPieceID   int                           `json:"next_piece_id"`
	Round         int                           `json:"round"` // 1-based player round
	ActionsUsed   int                           `json:"actions_used"`
	ActionsLimit  int                           `json:"actions_limit"`
	ResetTokens   int                           `json:"reset_tokens"`
	TideLevel     int                           `json:"tide_level"` // 0..3
	NextTideRound int                           `json:"next_tide_round"`
	TideMode      TideMode                      `json:"tide_mode"`
	TideCycle     int                           `json:"tide_cycle"` // Eye side index
	TideDelay     [BoardSize][BoardSize]int     `json:"tide_delay"` // remaining delayed tide pulses per cell
	Intents       []Intent                      `json:"intents"`
	Relics        []RelicID                     `json:"relics,omitempty"`
	Scrolls       []ScrollID                    `json:"scrolls,omitempty"`
	Counters      map[string]int                `json:"counters,omitempty"`
	Hull          int                           `json:"hull"`
	HullMax       int                           `json:"hull_max"`
	Outcome       Outcome                       `json:"outcome"`
	LossReason    string                        `json:"loss_reason,omitempty"`
	WinReason     string                        `json:"win_reason,omitempty"`
	Encounter     string                        `json:"encounter,omitempty"`
	TurnSerial    int                           `json:"turn_serial"` // increments after each completed turn
}

// Clone returns a deep copy safe to mutate independently.
func (s BattleState) Clone() BattleState {
	c := s
	c.Pieces = make([]Piece, len(s.Pieces))
	for i, p := range s.Pieces {
		c.Pieces[i] = p
		if p.Sigils != nil {
			c.Pieces[i].Sigils = append([]SigilID(nil), p.Sigils...)
		}
	}
	c.Intents = make([]Intent, len(s.Intents))
	for i, in := range s.Intents {
		c.Intents[i] = in
		if in.Path != nil {
			c.Intents[i].Path = append([]Pos(nil), in.Path...)
		}
		if in.Cells != nil {
			c.Intents[i].Cells = append([]Pos(nil), in.Cells...)
		}
		if in.CellDirs != nil {
			c.Intents[i].CellDirs = append([]Pos(nil), in.CellDirs...)
		}
	}
	c.Relics = append([]RelicID(nil), s.Relics...)
	c.Scrolls = append([]ScrollID(nil), s.Scrolls...)
	if s.Counters != nil {
		c.Counters = make(map[string]int, len(s.Counters))
		for k, v := range s.Counters {
			c.Counters[k] = v
		}
	}
	return c
}

// NewBattleState builds an empty 6x6 water board with sensible defaults.
func NewBattleState() BattleState {
	s := BattleState{
		ActionsLimit:  2,
		NextTideRound: 3,
		Counters:      map[string]int{},
		HullMax:       5,
		Hull:          5,
	}
	for r := 0; r < BoardSize; r++ {
		for c := 0; c < BoardSize; c++ {
			s.Board[r][c] = Water
		}
	}
	return s
}

// AddPiece appends a piece, assigning a stable ID and respecting its fixed
// team/HP defaults. It returns the new ID.
func (s *BattleState) AddPiece(p Piece) int {
	if s.NextPieceID == 0 {
		s.NextPieceID = 1
	}
	p.ID = s.NextPieceID
	s.NextPieceID++
	p.Alive = true
	if p.MaxHP == 0 {
		p.MaxHP = 1
		if p.HP == 0 {
			p.HP = 1
		}
	}
	if p.HP == 0 {
		p.HP = p.MaxHP
	}
	if p.Team == 0 && p.Kind.IsEnemyCore() {
		p.Team = TeamEnemy
	}
	if p.Kind == PieceSeaMine {
		p.Team = TeamNeutral
	}
	if p.Kind == PieceVortex {
		p.Team = TeamEnemy
		p.Fixed = true
	}
	s.Pieces = append(s.Pieces, p)
	return p.ID
}

// PieceByID returns a pointer to the piece with the given ID, or nil.
func (s *BattleState) PieceByID(id int) *Piece {
	if id <= 0 {
		return nil
	}
	for i := range s.Pieces {
		if s.Pieces[i].ID == id {
			return &s.Pieces[i]
		}
	}
	return nil
}

// PieceAt returns the living, non-fixed piece occupying p, or nil.
func (s *BattleState) PieceAt(p Pos) *Piece {
	if !p.Valid() {
		return nil
	}
	for i := range s.Pieces {
		pc := &s.Pieces[i]
		if pc.Alive && !pc.Fixed && pc.Pos == p {
			return pc
		}
	}
	return nil
}

// AnyAt returns any living piece at p, including fixed bosses.
func (s *BattleState) AnyAt(p Pos) *Piece {
	if !p.Valid() {
		return nil
	}
	for i := range s.Pieces {
		if s.Pieces[i].Alive && s.Pieces[i].Pos == p {
			return &s.Pieces[i]
		}
	}
	return nil
}

// MovePieceRaw teleports a living piece without side effects. Callers are
// responsible for emitting events and applying any resulting effects.
func (s *BattleState) MovePieceRaw(id int, to Pos) bool {
	p := s.PieceByID(id)
	if p == nil || !p.Alive {
		return false
	}
	p.Pos = to
	return true
}

// TideForecast returns the next tide in the schedule. Trigger is true on the
// round in which the tide stage will actually run.
func TideForecast(s *BattleState) TidePlan {
	next := s.NextTideRound
	if next <= 0 {
		next = 3
	}
	plan := TidePlan{TriggerRound: next, Side: -1}
	if s.TideMode == TideEyeSides {
		plan.Side = ((s.TideCycle % 4) + 4) % 4
		plan.TargetLevel = s.TideLevel
		for _, p := range SideCells(plan.Side) {
			if s.Board[p.R][p.C] != Water {
				plan.Cells = append(plan.Cells, p)
			}
		}
	} else {
		plan.TargetLevel = min(3, s.TideLevel+1)
		for r := 0; r < BoardSize; r++ {
			for c := 0; c < BoardSize; c++ {
				p := Pos{r, c}
				if s.Board[r][c] != Water && p.Ring() < plan.TargetLevel {
					plan.Cells = append(plan.Cells, p)
				}
			}
		}
	}
	plan.Cells = SortedCells(plan.Cells)
	plan.Trigger = s.Round >= next && s.Outcome == Ongoing
	return plan
}

// SideCenterCells returns the four central cells in reading order. They are
// the Vortex's footprint and the cells that Wave treats as its target.
func SideCenterCells() []Pos {
	return []Pos{{2, 2}, {2, 3}, {3, 2}, {3, 3}}
}

// NextTideCells returns all cells the next tide intends to sink, even if the
// tide is several rounds away. It is used by warnings and the Ebb scroll.
func NextTideCells(s *BattleState) []Pos {
	return TideForecast(s).Cells
}

// RoundsUntilTide returns how many completed turns remain before the next tide.
func RoundsUntilTide(s *BattleState) int {
	next := s.NextTideRound
	if next <= 0 {
		next = 3
	}
	d := next - s.Round
	if d < 0 {
		d = 0
	}
	return d
}

// WarningCells returns the cells that should blink this round as an imminent
// tide warning (empty unless the tide triggers at the end of this round).
func WarningCells(s *BattleState) []Pos {
	f := TideForecast(s)
	if !f.Trigger {
		return nil
	}
	var out []Pos
	for _, c := range f.Cells {
		// 退潮令 delayed cells do not sink on this tide; only warn on cells that
		// will actually be affected this round.
		if s.TideDelay[c.R][c.C] == 0 {
			out = append(out, c)
		}
	}
	return out
}

// Counter helpers.
func (s *BattleState) Counter(key string) int {
	if s.Counters == nil {
		return 0
	}
	return s.Counters[key]
}

func (s *BattleState) SetCounter(key string, v int) {
	if s.Counters == nil {
		s.Counters = map[string]int{}
	}
	s.Counters[key] = v
}

func (s *BattleState) AddCounter(key string, delta int) int {
	if s.Counters == nil {
		s.Counters = map[string]int{}
	}
	s.Counters[key] += delta
	return s.Counters[key]
}

// LivingEnemyCores counts living enemy core units (neutral mines excluded).
func (s *BattleState) LivingEnemyCores() int {
	n := 0
	for _, p := range s.Pieces {
		if p.Alive && p.Team == TeamEnemy {
			n++
		}
	}
	return n
}

// IntentsFor returns the intents locked for the given actor.
func (s *BattleState) IntentsFor(actorID int) []Intent {
	var out []Intent
	for _, in := range s.Intents {
		if in.ActorID == actorID {
			out = append(out, in)
		}
	}
	return out
}
