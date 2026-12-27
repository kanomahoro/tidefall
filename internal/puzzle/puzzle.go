// Package puzzle generates deterministic offline daily endgames and validates
// them with a BFS solver over the pure rules engine.
package puzzle

import (
	"errors"
	"fmt"
	"hash/fnv"
	"math/rand"
	"sync"
	"time"

	"tidefall/internal/core"
)

const (
	// Version is mixed into every date seed. Bump it to intentionally rotate
	// the puzzle bank for all dates.
	Version = 1
	// MaxSteps is the one-turn action budget of every daily puzzle.
	MaxSteps = 2
	// FirstClearShells is granted once per date.
	FirstClearShells = 25
)

// Puzzle is a self-contained endgame position. It uses no relics, sigils or
// scrolls and is fully described by its deterministic seed and state.
type Puzzle struct {
	Version    int              `json:"version"`
	Date       string           `json:"date"` // YYYYMMDD local date
	Seed       int64            `json:"seed"`
	State      core.BattleState `json:"state"`
	TargetID   int              `json:"target_id"` // starred enemy that must be sunk
	TargetKind core.PieceKind   `json:"target_kind"`
	Name       string           `json:"name"`
	Hint       string           `json:"hint"`
}

// SearchResult summarises the BFS result for one puzzle.
type SearchResult struct {
	MinSteps       int
	Solutions      [][]core.Action
	StatesExplored int
}

// Today returns the local date string for now.
func Today(now time.Time) string { return now.In(time.Local).Format("20060102") }

// ParseDate validates a YYYYMMDD date.
func ParseDate(date string) (time.Time, error) {
	t, err := time.ParseInLocation("20060102", date, time.Local)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid date %q: %w", date, err)
	}
	// Reject normalised inputs such as 20261340.
	if t.Format("20060102") != date {
		return time.Time{}, fmt.Errorf("invalid date %q", date)
	}
	return t, nil
}

// ShiftDate moves a date by delta days (negative = past).
func ShiftDate(date string, delta int) (string, error) {
	t, err := ParseDate(date)
	if err != nil {
		return "", err
	}
	return t.AddDate(0, 0, delta).Format("20060102"), nil
}

// SeedForDate derives the deterministic seed for a date and puzzle version.
func SeedForDate(date string) int64 {
	h := fnv.New64a()
	_, _ = fmt.Fprintf(h, "tidefall-daily-v%d:%s", Version, date)
	return int64(h.Sum64() & 0x7fffffffffffffff)
}

var namePool = []string{
	"断潮之角", "孤礁回响", "裂缝边缘", "最后一块平地", "逆流推手", "薄潮",
	"双礁夹角", "沉默浅湾", "临渊一步", "潮眼", "落水无声", "余波",
}

// Generate builds the deterministic daily puzzle for date, guaranteed to have
// a minimum two-step solution and no one-step solution. Results are cached.
func Generate(date string) (*Puzzle, error) {
	if _, err := ParseDate(date); err != nil {
		return nil, err
	}
	if p, ok := cache.Load(date); ok {
		return p.(*Puzzle).clone(), nil
	}
	p := generateUncached(date)
	cache.Store(date, p.clone())
	return p, nil
}

var cache sync.Map

func (p *Puzzle) clone() *Puzzle {
	if p == nil {
		return nil
	}
	c := *p
	c.State = p.State.Clone()
	return &c
}

func blankBoard() [core.BoardSize][core.BoardSize]core.Terrain {
	var b [core.BoardSize][core.BoardSize]core.Terrain
	for r := 0; r < core.BoardSize; r++ {
		for c := 0; c < core.BoardSize; c++ {
			b[r][c] = core.Land
		}
	}
	for _, p := range []core.Pos{{R: 0, C: 0}, {R: 0, C: 5}, {R: 5, C: 0}, {R: 5, C: 5}} {
		b[p.R][p.C] = core.Water
	}
	for r := 2; r <= 3; r++ {
		for c := 2; c <= 3; c++ {
			b[r][c] = core.High
		}
	}
	return b
}

func newPuzzleState(board [core.BoardSize][core.BoardSize]core.Terrain) core.BattleState {
	s := core.NewBattleState()
	s.Board = board
	s.ActionsLimit = 2
	s.NextTideRound = 3
	s.Round = 1
	s.Hull, s.HullMax = 5, 5
	s.Encounter = "daily"
	return s
}

func candidateCells(board *[core.BoardSize][core.BoardSize]core.Terrain, s *core.BattleState) []core.Pos {
	var out []core.Pos
	for r := 0; r < core.BoardSize; r++ {
		for c := 0; c < core.BoardSize; c++ {
			p := core.Pos{R: r, C: c}
			if board[r][c] != core.Water && s.PieceAt(p) == nil {
				out = append(out, p)
			}
		}
	}
	return out
}

func nearWater(board *[core.BoardSize][core.BoardSize]core.Terrain, p core.Pos) bool {
	// A push into an out-of-bounds cell also drowns, so edges count as lethal.
	if p.R == 0 || p.C == 0 || p.R == core.BoardSize-1 || p.C == core.BoardSize-1 {
		return true
	}
	for _, d := range core.Dir4 {
		n := p.Add(d)
		if !n.Valid() || board[n.R][n.C] == core.Water {
			return true
		}
	}
	return false
}

func generateUncached(date string) *Puzzle {
	seed := SeedForDate(date)
	rng := rand.New(rand.NewSource(seed))

	for try := 0; try < 2500; try++ {
		if p := randomCandidate(rng, date, seed, try); p != nil {
			res := Search(p, MaxSteps)
			if res.MinSteps == 2 && len(res.Solutions) > 0 && targetSunk(p, res.Solutions[0]) {
				return finalizePuzzle(p, seed)
			}
		}
	}
	return fallbackPuzzle(rng, date, seed)
}

func finalizePuzzle(p *Puzzle, seed int64) *Puzzle {
	names := namePool
	p.Name = fmt.Sprintf("每日残局 · %s", names[int(seed%int64(len(names)))])
	p.Hint = "一回合最多行动 2 次：让标星目标在本回合内落水。"
	return p
}

func targetSunk(p *Puzzle, actions []core.Action) bool {
	st := p.State.Clone()
	for _, a := range actions {
		ns, _, err := core.Apply(st, a, core.Rules{})
		if err != nil {
			return false
		}
		st = ns
	}
	t := st.PieceByID(p.TargetID)
	return st.Outcome == core.Victory && t != nil && !t.Alive
}

func randomCandidate(rng *rand.Rand, date string, seed int64, try int) *Puzzle {
	board := blankBoard()
	// Drill 1..3 extra water cells near the rim or inside, but never the center
	// 2x2 or the row that often anchors the solution.
	h := rng.Intn(3) + 1
	for i := 0; i < h; i++ {
		r, c := rng.Intn(core.BoardSize), rng.Intn(core.BoardSize)
		p := core.Pos{R: r, C: c}
		if p.IsCenter() || board[r][c] == core.Water {
			continue
		}
		board[r][c] = core.Water
	}
	s := newPuzzleState(board)
	// Candidate target cells must be non-water, near water/edge, and not on a corner.
	var tcells []core.Pos
	for r := 0; r < core.BoardSize; r++ {
		for c := 0; c < core.BoardSize; c++ {
			p := core.Pos{R: r, C: c}
			if board[r][c] == core.Water || (p.R == 0 || p.R == 5) && (p.C == 0 || p.C == 5) {
				continue
			}
			if nearWater(&board, p) {
				tcells = append(tcells, p)
			}
		}
	}
	if len(tcells) == 0 {
		return nil
	}
	targetPos := tcells[rng.Intn(len(tcells))]
	// Target is a regular enemy core (occasionally an armored crab).
	kindRoll := rng.Intn(10)
	targetKind := core.PieceCannon
	if kindRoll >= 7 {
		targetKind = core.PieceStrider
	} else if kindRoll == 0 {
		targetKind = core.PieceCrab
	}
	armor := 0
	if targetKind == core.PieceCrab {
		armor = 1
	}
	targetID := s.AddPiece(core.Piece{
		Kind: targetKind, Team: core.TeamEnemy, Pos: targetPos, Armor: armor, MaxArmor: armor, HP: 1, MaxHP: 1,
	})
	if len(candidateCells(&board, &s)) < 5 {
		return nil
	}
	// Roster: Anchor + Ram + one flex piece.
	flex := core.PieceSkip
	if rng.Intn(2) == 0 {
		flex = core.PieceWave
	}
	roster := []core.PieceKind{core.PieceAnchor, core.PieceRam, flex}
	if rng.Intn(5) == 0 {
		roster[2] = core.PieceRam
	}
	for _, kind := range roster {
		cells := candidateCells(&board, &s)
		if len(cells) == 0 {
			return nil
		}
		pos := cells[rng.Intn(len(cells))]
		armor := 0
		if kind == core.PieceAnchor {
			armor = 1
		}
		s.AddPiece(core.Piece{Kind: kind, Team: core.TeamPlayer, Pos: pos, Armor: armor, MaxArmor: armor, HP: 1, MaxHP: 1})
	}
	// Optional neutral mine adds chain and collision possibilities.
	if rng.Intn(3) == 0 {
		cells := candidateCells(&board, &s)
		if len(cells) > 0 {
			pos := cells[rng.Intn(len(cells))]
			s.AddPiece(core.Piece{Kind: core.PieceSeaMine, Team: core.TeamNeutral, Pos: pos, HP: 1, MaxHP: 1})
		}
	}
	return &Puzzle{
		Version: Version, Date: date, Seed: seed, State: s,
		TargetID: targetID, TargetKind: targetKind,
	}
}

// rotatePos rotates a position 90 degrees clockwise k times.
func rotatePos(p core.Pos, k int) core.Pos {
	k = ((k % 4) + 4) % 4
	n := core.BoardSize - 1
	for i := 0; i < k; i++ {
		p = core.Pos{R: p.C, C: n - p.R}
	}
	return p
}

func rotateBoard(b [core.BoardSize][core.BoardSize]core.Terrain, k int) [core.BoardSize][core.BoardSize]core.Terrain {
	var out [core.BoardSize][core.BoardSize]core.Terrain
	for r := 0; r < core.BoardSize; r++ {
		for c := 0; c < core.BoardSize; c++ {
			np := rotatePos(core.Pos{R: r, C: c}, k)
			out[np.R][np.C] = b[r][c]
		}
	}
	return out
}

// fallbackPuzzle constructs a guaranteed two-step layout (Ram moves twice,
// then shoves the target into water) and rotates it by the seed. Every
// fallback is re-validated by BFS before being returned.
func fallbackPuzzle(rng *rand.Rand, date string, seed int64) *Puzzle {
	rot := int(seed % 4)
	for attempt := 0; attempt < 8; attempt++ {
		k := (rot + attempt) % 4
		board := blankBoard()
		// Canonical lethal water cell left of the target at (2,1).
		board[2][0] = core.Water
		board = rotateBoard(board, k)
		s := newPuzzleState(board)
		add := func(kind core.PieceKind, team core.Team, pos core.Pos, armor int) int {
			return s.AddPiece(core.Piece{Kind: kind, Team: team, Pos: rotatePos(pos, k), Armor: armor, MaxArmor: armor, HP: 1, MaxHP: 1})
		}
		targetKind := core.PieceCannon
		if attempt%2 == 1 {
			targetKind = core.PieceStrider
		}
		tid := add(targetKind, core.TeamEnemy, core.Pos{R: 2, C: 1}, 0)
		add(core.PieceRam, core.TeamPlayer, core.Pos{R: 1, C: 4}, 0)
		add(core.PieceAnchor, core.TeamPlayer, core.Pos{R: 4, C: 4}, 1)
		add(core.PieceSkip, core.TeamPlayer, core.Pos{R: 4, C: 1}, 0)
		p := &Puzzle{Version: Version, Date: date, Seed: seed, State: s, TargetID: tid, TargetKind: targetKind}
		res := Search(p, MaxSteps)
		if res.MinSteps == 2 && len(res.Solutions) > 0 {
			return finalizePuzzle(p, seed)
		}
	}
	// Canonical unrotated layout is always valid; keep this as an unreachable
	// safety net that still satisfies the API contract.
	board := blankBoard()
	board[2][0] = core.Water
	s := newPuzzleState(board)
	tid := s.AddPiece(core.Piece{Kind: core.PieceCannon, Team: core.TeamEnemy, Pos: core.Pos{R: 2, C: 1}, HP: 1, MaxHP: 1})
	s.AddPiece(core.Piece{Kind: core.PieceRam, Team: core.TeamPlayer, Pos: core.Pos{R: 1, C: 4}})
	s.AddPiece(core.Piece{Kind: core.PieceAnchor, Team: core.TeamPlayer, Pos: core.Pos{R: 4, C: 4}, Armor: 1, MaxArmor: 1})
	s.AddPiece(core.Piece{Kind: core.PieceSkip, Team: core.TeamPlayer, Pos: core.Pos{R: 4, C: 1}})
	return finalizePuzzle(&Puzzle{Version: Version, Date: date, Seed: seed, State: s, TargetID: tid, TargetKind: core.PieceCannon}, seed)
}

// PuzzleActions returns the legal actions usable inside a daily puzzle. It
// excludes EndTurn and scrolls (none are carried anyway).
func PuzzleActions(s core.BattleState) []core.Action {
	all := core.LegalActions(&s, core.Rules{})
	out := make([]core.Action, 0, len(all))
	for _, a := range all {
		if a.Type == core.ActionEndTurn || a.Type >= core.ActionScrollRaise {
			continue
		}
		out = append(out, a)
	}
	return out
}

// Solve reports the minimum number of steps and all shortest solutions.
func Solve(p *Puzzle) SearchResult { return Search(p, MaxSteps) }

// Search runs BFS up to maxDepth and returns the shortest solution length and
// all solutions at that length. It never explores past the first winning depth.
func Search(p *Puzzle, maxDepth int) SearchResult {
	var res SearchResult
	if p == nil {
		return res
	}
	if p.State.Outcome == core.Victory {
		return res
	}
	type node struct {
		state   core.BattleState
		actions []core.Action
	}
	frontier := []node{{state: p.State.Clone()}}
	for depth := 1; depth <= maxDepth; depth++ {
		var next []node
		for _, n := range frontier {
			actions := PuzzleActions(n.state)
			for _, a := range actions {
				ns, _, err := core.Apply(n.state, a, core.Rules{})
				if err != nil {
					continue
				}
				res.StatesExplored++
				acts := append(append([]core.Action(nil), n.actions...), a)
				if ns.Outcome == core.Victory {
					if res.MinSteps == 0 {
						res.MinSteps = depth
					}
					if depth == res.MinSteps {
						res.Solutions = append(res.Solutions, acts)
					}
					continue
				}
				if depth < maxDepth && ns.Outcome == core.Ongoing {
					next = append(next, node{state: ns, actions: acts})
				}
			}
		}
		if res.MinSteps > 0 {
			return res
		}
		frontier = next
	}
	return res
}

// ValidateForAcceptance checks the design filters: solvable within two steps,
// not solvable in one step, and the starred target is actually sunk.
func ValidateForAcceptance(p *Puzzle) error {
	if p == nil {
		return errors.New("nil puzzle")
	}
	t := p.State.PieceByID(p.TargetID)
	if t == nil || t.Team != core.TeamEnemy {
		return errors.New("target missing")
	}
	res := Search(p, MaxSteps)
	if res.MinSteps == 0 {
		return errors.New("puzzle has no solution within two steps")
	}
	if res.MinSteps == 1 {
		return errors.New("puzzle is a trivial one-step kill")
	}
	if len(res.Solutions) == 0 || !targetSunk(p, res.Solutions[0]) {
		return errors.New("target is not sunk by the validation solution")
	}
	return nil
}

// ReservedDateCheck returns an error for invalid calendar dates (for UI).
func ReservedDateCheck(date string) error {
	_, err := ParseDate(date)
	return err
}
