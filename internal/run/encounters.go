package run

import (
	"fmt"

	"tidefall/internal/core"
	"tidefall/internal/enemy"
	"tidefall/internal/relic"
)

// Board layouts use '.' for Water, 'L' for Land and 'H' for High. Every board
// is 6x6. Row 4 is kept as Land on all non-vortex boards for player spawns.
const (
	boardA = ".LLLL./LLLLLL/LLHHLL/LLHHLL/LLLLLL/.LLLL."
	boardB = "..LL../.LLLL./LLHHLL/LLHHLL/.LLLL./..LL.."
	boardC = ".LLLL./L.LL.L/LLHHLL/LLHHLL/LLLLLL/.LLLL."
	boardD = ".LLLL./LLHLLL/LLHHLL/LLHHLL/LLLLLL/.LLLL."
	boardE = ".LLLL./LLLLLL/LLHHLL/LLHHLL/LLLLLL/..LL.."
	// Vortex arena: High tiles at (4,3) and (5,3) form a two-step perch. Wave can
	// stand on (5,3), strike the vortex ghost across (4,3), and be pulled onto
	// the High at (4,3) by the even-round pull instead of blocking on Land→High.
	boardV = ".LLLL./LLLLLL/LL..LL/LL..LL/LLLHLL/.LLHL."
	// Eye arena: a deep-water gap directly above the Eye at (1,2), turning the
	// fight into a timing puzzle around repeated water impacts and the side tides.
	boardX = ".L.LL./LLLLLL/LLHHLL/LLHHLL/LLLLLL/.LLLL."
	// Pincer arena: same deep-water gap above the boss at (1,2), so a Wave can
	// step to (3,2) and hammer the Pincer upward into the sea once per round.
	boardP = ".L.LL./LLLLLL/LLHHLL/LLHHLL/LLLLLL/.LLLL."
)

var boardDefs = map[string]string{
	"A": boardA, "B": boardB, "C": boardC, "D": boardD, "E": boardE, "V": boardV, "X": boardX, "P": boardP,
}

// Spawn describes a non-player unit placed by an encounter.
type Spawn struct {
	Kind core.PieceKind
	Pos  core.Pos
}

// EncounterDef is a static encounter template.
type EncounterDef struct {
	ID           string
	Name         string
	Act          int
	Kind         NodeType
	Board        string
	PlayerSpawns []core.Pos
	Enemies      []Spawn
	EliteAffix   string
	Boss         core.PieceKind
}

var standardSpawns = []core.Pos{{R: 4, C: 1}, {R: 4, C: 2}, {R: 4, C: 3}, {R: 4, C: 4}}
var vortexSpawns = []core.Pos{{R: 4, C: 0}, {R: 4, C: 1}, {R: 4, C: 2}, {R: 4, C: 3}}

// eyeSpawns puts the Anchor on the right half (col 3) from the start, so the
// first left-side tide does not force it to spend actions evacuating. The
// remaining slots cluster around the central column where the Eye can be
// repeatedly shoved upward into the water gap at (0,2).
var eyeSpawns = []core.Pos{{R: 4, C: 3}, {R: 4, C: 1}, {R: 4, C: 4}, {R: 4, C: 2}}

func sp(kind core.PieceKind, r, c int) Spawn { return Spawn{Kind: kind, Pos: core.Pos{R: r, C: c}} }

var regularEncounters = map[int][]EncounterDef{
	1: {
		{
			ID: "a1_shoal_picket", Name: "浅滩哨线", Act: 1, Kind: NodeBattle, Board: "A", PlayerSpawns: standardSpawns,
			Enemies: []Spawn{sp(core.PieceCannon, 1, 2), sp(core.PieceStrider, 1, 4), sp(core.PieceSeaMine, 2, 1)},
		},
		{
			ID: "a1_reef_ambush", Name: "礁群伏击", Act: 1, Kind: NodeBattle, Board: "B", PlayerSpawns: standardSpawns,
			Enemies: []Spawn{sp(core.PieceCannon, 1, 1), sp(core.PieceStrider, 1, 3), sp(core.PieceCrab, 2, 1), sp(core.PieceSeaMine, 2, 4)},
		},
		{
			ID: "a1_ebb_sandbar", Name: "退潮沙洲", Act: 1, Kind: NodeBattle, Board: "C", PlayerSpawns: standardSpawns,
			Enemies: []Spawn{sp(core.PieceCannon, 0, 2), sp(core.PieceStrider, 1, 2), sp(core.PieceCrab, 1, 3), sp(core.PieceSeaMine, 2, 1)},
		},
		{
			ID: "a1_relic_hunt", Name: "残礁猎场", Act: 1, Kind: NodeBattle, Board: "E", PlayerSpawns: standardSpawns,
			Enemies: []Spawn{sp(core.PieceCannon, 1, 2), sp(core.PieceCannon, 1, 3), sp(core.PieceStrider, 1, 4), sp(core.PieceSeaMine, 2, 1)},
		},
	},
	2: {
		{
			ID: "a2_vortex_rim", Name: "漩涡外缘", Act: 2, Kind: NodeBattle, Board: "A", PlayerSpawns: standardSpawns,
			Enemies: []Spawn{sp(core.PieceCannon, 1, 2), sp(core.PieceCannon, 1, 3), sp(core.PieceStrider, 1, 4), sp(core.PieceCrab, 2, 1), sp(core.PieceSeaMine, 2, 4)},
		},
		{
			ID: "a2_rift_current", Name: "裂谷暗流", Act: 2, Kind: NodeBattle, Board: "D", PlayerSpawns: standardSpawns,
			Enemies: []Spawn{sp(core.PieceCannon, 0, 2), sp(core.PieceStrider, 1, 1), sp(core.PieceStrider, 1, 4), sp(core.PieceCrab, 1, 3), sp(core.PieceSeaMine, 2, 1)},
		},
		{
			ID: "a2_leaky_shoal", Name: "漏潮礁盘", Act: 2, Kind: NodeBattle, Board: "C", PlayerSpawns: standardSpawns,
			Enemies: []Spawn{sp(core.PieceCannon, 1, 2), sp(core.PieceCannon, 1, 3), sp(core.PieceCrab, 1, 5), sp(core.PieceStrider, 0, 3), sp(core.PieceSeaMine, 2, 1), sp(core.PieceSeaMine, 2, 4)},
		},
		{
			ID: "a2_echo_bay", Name: "回声浅湾", Act: 2, Kind: NodeBattle, Board: "E", PlayerSpawns: standardSpawns,
			Enemies: []Spawn{sp(core.PieceCannon, 1, 1), sp(core.PieceCannon, 1, 4), sp(core.PieceCrab, 1, 2), sp(core.PieceCrab, 1, 3), sp(core.PieceSeaMine, 2, 4)},
		},
	},
	3: {
		{
			ID: "a3_altar_court", Name: "祭坛前庭", Act: 3, Kind: NodeBattle, Board: "A", PlayerSpawns: standardSpawns,
			Enemies: []Spawn{sp(core.PieceCannon, 1, 1), sp(core.PieceCannon, 1, 4), sp(core.PieceStrider, 1, 2), sp(core.PieceCrab, 1, 3), sp(core.PieceSeaMine, 2, 4)},
		},
		{
			ID: "a3_sunken_steps", Name: "沉没阶梯", Act: 3, Kind: NodeBattle, Board: "D", PlayerSpawns: standardSpawns,
			Enemies: []Spawn{sp(core.PieceCannon, 0, 2), sp(core.PieceCannon, 1, 4), sp(core.PieceStrider, 1, 1), sp(core.PieceStrider, 1, 3), sp(core.PieceCrab, 2, 1), sp(core.PieceSeaMine, 2, 4)},
		},
		{
			ID: "a3_abyss_corridor", Name: "渊潮回廊", Act: 3, Kind: NodeBattle, Board: "E", PlayerSpawns: standardSpawns,
			Enemies: []Spawn{sp(core.PieceCannon, 1, 1), sp(core.PieceCannon, 1, 4), sp(core.PieceCrab, 1, 2), sp(core.PieceCrab, 1, 3), sp(core.PieceStrider, 0, 2), sp(core.PieceSeaMine, 2, 4)},
		},
		{
			ID: "a3_lonely_echo", Name: "孤岛残响", Act: 3, Kind: NodeBattle, Board: "C", PlayerSpawns: standardSpawns,
			Enemies: []Spawn{sp(core.PieceCannon, 1, 2), sp(core.PieceCannon, 1, 3), sp(core.PieceStrider, 0, 2), sp(core.PieceStrider, 0, 3), sp(core.PieceCrab, 2, 1), sp(core.PieceSeaMine, 2, 4)},
		},
	},
}

var eliteEncounters = map[int][]EncounterDef{
	1: {
		{
			ID: "a1_elite_shield", Name: "带盾暗礁", Act: 1, Kind: NodeElite, Board: "D", PlayerSpawns: standardSpawns, EliteAffix: enemy.AffixShield,
			Enemies: []Spawn{sp(core.PieceCannon, 1, 2), sp(core.PieceCrab, 1, 3), sp(core.PieceStrider, 1, 4), sp(core.PieceSeaMine, 2, 1)},
		},
		{
			ID: "a1_elite_hydro", Name: "嗜水暗礁", Act: 1, Kind: NodeElite, Board: "B", PlayerSpawns: standardSpawns, EliteAffix: enemy.AffixHydro,
			Enemies: []Spawn{sp(core.PieceCannon, 1, 1), sp(core.PieceCannon, 1, 4), sp(core.PieceStrider, 1, 3), sp(core.PieceSeaMine, 2, 1)},
		},
	},
	2: {
		{
			ID: "a2_elite_shield", Name: "铁壳暗礁", Act: 2, Kind: NodeElite, Board: "B", PlayerSpawns: standardSpawns, EliteAffix: enemy.AffixShield,
			Enemies: []Spawn{sp(core.PieceCannon, 1, 1), sp(core.PieceCannon, 1, 4), sp(core.PieceStrider, 1, 2), sp(core.PieceCrab, 1, 3), sp(core.PieceSeaMine, 2, 4)},
		},
		{
			ID: "a2_elite_hydro", Name: "怒潮暗礁", Act: 2, Kind: NodeElite, Board: "D", PlayerSpawns: standardSpawns, EliteAffix: enemy.AffixHydro,
			Enemies: []Spawn{sp(core.PieceCannon, 0, 2), sp(core.PieceCannon, 1, 1), sp(core.PieceStrider, 1, 3), sp(core.PieceStrider, 1, 4), sp(core.PieceCrab, 2, 1), sp(core.PieceSeaMine, 2, 4)},
		},
	},
	3: {
		{
			ID: "a3_elite_shield", Name: "不朽祭卫", Act: 3, Kind: NodeElite, Board: "D", PlayerSpawns: standardSpawns, EliteAffix: enemy.AffixShield,
			Enemies: []Spawn{sp(core.PieceCannon, 0, 2), sp(core.PieceCannon, 1, 1), sp(core.PieceCrab, 1, 3), sp(core.PieceCrab, 2, 1), sp(core.PieceStrider, 1, 4), sp(core.PieceSeaMine, 2, 4)},
		},
		{
			ID: "a3_elite_hydro", Name: "渊潮祭司", Act: 3, Kind: NodeElite, Board: "E", PlayerSpawns: standardSpawns, EliteAffix: enemy.AffixHydro,
			Enemies: []Spawn{sp(core.PieceCannon, 1, 1), sp(core.PieceCannon, 1, 4), sp(core.PieceStrider, 1, 2), sp(core.PieceStrider, 1, 3), sp(core.PieceCrab, 2, 1), sp(core.PieceSeaMine, 2, 4)},
		},
	},
}

var bossEncounterDefs = map[int]EncounterDef{
	1: {
		ID: "boss_pincer", Name: "裂礁巨钳", Act: 1, Kind: NodeBoss, Board: "P", PlayerSpawns: standardSpawns, Boss: core.PiecePincer,
		Enemies: []Spawn{sp(core.PiecePincer, 1, 2), sp(core.PieceSeaMine, 2, 4), sp(core.PieceSeaMine, 1, 4)},
	},
	2: {
		ID: "boss_vortex", Name: "漩涡母体", Act: 2, Kind: NodeBoss, Board: "V", PlayerSpawns: vortexSpawns, Boss: core.PieceVortex,
		Enemies: []Spawn{sp(core.PieceVortex, 2, 3), sp(core.PieceCannon, 1, 2), sp(core.PieceCannon, 1, 4), sp(core.PieceCrab, 2, 1), sp(core.PieceStrider, 2, 4), sp(core.PieceSeaMine, 1, 1), sp(core.PieceSeaMine, 1, 5)},
	},
	3: {
		ID: "boss_eye", Name: "渊潮之眼", Act: 3, Kind: NodeBoss, Board: "X", PlayerSpawns: eyeSpawns, Boss: core.PieceEye,
		Enemies: []Spawn{sp(core.PieceEye, 1, 2)},
	},
}

// ParseBoard converts a compact board definition into the core 6x6 grid.
func ParseBoard(def string) ([core.BoardSize][core.BoardSize]core.Terrain, error) {
	var b [core.BoardSize][core.BoardSize]core.Terrain
	if len(def) != core.BoardSize*(core.BoardSize+1)-1 {
		return b, fmt.Errorf("invalid board definition length %d", len(def))
	}
	for r := 0; r < core.BoardSize; r++ {
		for c := 0; c < core.BoardSize; c++ {
			ch := def[r*(core.BoardSize+1)+c]
			switch ch {
			case '.':
				b[r][c] = core.Water
			case 'L':
				b[r][c] = core.Land
			case 'H':
				b[r][c] = core.High
			default:
				return b, fmt.Errorf("invalid board cell %q at %d,%d", ch, r, c)
			}
		}
	}
	return b, nil
}

// EncounterFor selects a deterministic encounter for a map node.
func EncounterFor(run *RunState, node *MapNode) EncounterDef {
	seed := hash64(run.Seed, run.Act, run.Cycle, node.ID, node.Type)
	switch node.Type {
	case NodeBoss:
		return bossEncounterDefs[run.Act]
	case NodeElite:
		list := eliteEncounters[run.Act]
		return list[int(seed%uint64(len(list)))]
	default:
		list := regularEncounters[run.Act]
		return list[int(seed%uint64(len(list)))]
	}
}

// FindEncounterDef looks up an encounter definition by ID (codex/tests helper).
func FindEncounterDef(id string) (EncounterDef, bool) {
	for _, list := range regularEncounters {
		for _, e := range list {
			if e.ID == id {
				return e, true
			}
		}
	}
	for _, list := range eliteEncounters {
		for _, e := range list {
			if e.ID == id {
				return e, true
			}
		}
	}
	for _, e := range bossEncounterDefs {
		if e.ID == id {
			return e, true
		}
	}
	return EncounterDef{}, false
}

// AllEncounterDefs returns every encounter template (used by validation tests).
func AllEncounterDefs() []EncounterDef {
	var out []EncounterDef
	for act := 1; act <= 3; act++ {
		out = append(out, regularEncounters[act]...)
		out = append(out, eliteEncounters[act]...)
		out = append(out, bossEncounterDefs[act])
	}
	return out
}

// playerSpawnsFor assigns roster members to spawn cells. Boss arenas use
// kind-aware slots so every fleet gets a sensible opening: the Anchor starts on
// the safe right half, and a fleet's Wave starts on a cell from which it can
// pressure the boss (Wave is the Scholar/Watch/Balanced key piece on Vortex and
// the timing piece on Eye). Remaining pieces fill the leftover cells in order.
func playerSpawnsFor(run *RunState, enc EncounterDef) []core.Pos {
	n := len(run.Roster)
	if enc.Kind != NodeBoss || n == 0 {
		return enc.PlayerSpawns
	}
	var anchorSlot, waveSlot core.Pos
	var others []core.Pos
	switch enc.ID {
	case "boss_vortex":
		// Wave starts on the High at (5,3) and can direct-strike the vortex ghost
		// at (2,3) across the High tile (4,3); the even-round pull lifts it onto
		// (4,3) (High→High is allowed) where it survives. Anchor starts at (4,4).
		anchorSlot = core.Pos{R: 4, C: 4}
		waveSlot = core.Pos{R: 5, C: 3}
		others = []core.Pos{{R: 4, C: 1}, {R: 4, C: 0}, {R: 4, C: 2}}
	case "boss_eye", "boss_pincer":
		// Anchor starts on the right half; Wave starts at (4,2) and can step to
		// (3,2) to shove the boss upward into the water gap at (0,2) every round.
		// On Pincer this also lets the Anchor sit at column 3 so a rightward row
		// sweep pushes it toward the safer right-center instead of the rim.
		anchorSlot = core.Pos{R: 4, C: 3}
		waveSlot = core.Pos{R: 4, C: 2}
		others = []core.Pos{{R: 4, C: 1}, {R: 4, C: 4}, {R: 4, C: 0}}
	default:
		return enc.PlayerSpawns
	}
	out := make([]core.Pos, n)
	used := make([]bool, n)
	anchor := -1
	for i, rp := range run.Roster {
		if rp.Kind == core.PieceAnchor {
			anchor = i
			break
		}
	}
	if anchor >= 0 {
		out[anchor] = anchorSlot
		used[anchor] = true
	}
	wave := -1
	for i, rp := range run.Roster {
		if used[i] {
			continue
		}
		if rp.Kind == core.PieceWave {
			wave = i
			break
		}
	}
	if wave >= 0 {
		out[wave] = waveSlot
		used[wave] = true
	}
	oi := 0
	for i := 0; i < n; i++ {
		if used[i] {
			continue
		}
		for oi < len(others) {
			cand := others[oi]
			oi++
			dup := false
			for j := 0; j < i; j++ {
				if used[j] && out[j] == cand {
					dup = true
				}
			}
			if !dup {
				out[i] = cand
				used[i] = true
				break
			}
		}
		if !used[i] {
			// Fallback for oversized rosters (not reachable with current fleets).
			out[i] = enc.PlayerSpawns[i%len(enc.PlayerSpawns)]
			used[i] = true
		}
	}
	return out
}

// freeCellFarthest picks a deterministic empty non-Water cell farthest from
// all living player pieces (used for A3 extra cannons).
func freeCellFarthest(s *core.BattleState) (core.Pos, bool) {
	players := s.PlayerPieces()
	best := core.Pos{R: -1, C: -1}
	bestScore := -1
	for r := 0; r < core.BoardSize; r++ {
		for c := 0; c < core.BoardSize; c++ {
			p := core.Pos{R: r, C: c}
			if s.Board[r][c] == core.Water || s.PieceAt(p) != nil {
				continue
			}
			score := 99
			for _, pl := range players {
				d := core.Abs(pl.Pos.R-r) + core.Abs(pl.Pos.C-c)
				if d < score {
					score = d
				}
			}
			if score > bestScore {
				bestScore = score
				best = p
			}
		}
	}
	return best, best.R >= 0
}

// BuildEncounterBattle composes the BattleState for a node, including fleet
// roster, sigils, relic effects, elite affixes and all difficulty modifiers.
func BuildEncounterBattle(run *RunState, node *MapNode) (*BattleSave, enemy.Config, error) {
	return buildEncounterBattle(run, node, EncounterFor(run, node))
}

func buildEncounterBattle(run *RunState, node *MapNode, enc EncounterDef) (*BattleSave, enemy.Config, error) {
	boardDef, ok := boardDefs[enc.Board]
	if !ok {
		return nil, enemy.Config{}, fmt.Errorf("unknown board %q", enc.Board)
	}
	board, err := ParseBoard(boardDef)
	if err != nil {
		return nil, enemy.Config{}, err
	}
	s := core.NewBattleState()
	s.Board = board
	s.Encounter = enc.ID
	s.Hull = run.Hull
	s.HullMax = run.HullMax
	s.Relics = append([]core.RelicID(nil), run.Relics...)
	s.Scrolls = append([]core.ScrollID(nil), run.Scrolls...)
	dif := DifficultyFor(run)
	s.NextTideRound = dif.Asc.FirstTideRound
	// 血祭王冠: lose 1 Hull at each battle start, never below 1.
	if s.HasRelic(core.CurseBloodCrown) && s.Hull > 1 {
		s.Hull--
	}
	if run.Act == 3 && enc.Kind == NodeBoss {
		s.TideMode = core.TideEyeSides
		s.TideCycle = 0
	}

	fleet, _ := LookupFleet(run.Fleet)
	spawns := playerSpawnsFor(run, enc)
	// Player roster, in fleet order.
	for i, rp := range run.Roster {
		if i >= len(spawns) {
			break
		}
		sigils := append([]core.SigilID(nil), rp.Sigils...)
		baseArmor := 0
		if rp.Kind == core.PieceAnchor {
			baseArmor = fleet.AnchorArmor
			if baseArmor == 0 {
				baseArmor = 1
			}
		}
		armor := relic.ArmorFor(rp.Kind, baseArmor, sigils)
		s.AddPiece(core.Piece{
			Kind: rp.Kind, Team: core.TeamPlayer, Pos: spawns[i],
			Armor: armor, MaxArmor: armor, Sigils: sigils, HP: 1, MaxHP: 1,
		})
	}
	if s.Anchor() == nil {
		return nil, enemy.Config{}, fmt.Errorf("encounter %s has no anchor spawn", enc.ID)
	}

	eliteAffix := enc.EliteAffix
	addSpawn := func(spawn Spawn) error {
		if !spawn.Pos.Valid() {
			return fmt.Errorf("encounter %s: spawn %s outside board", enc.ID, spawn.Pos)
		}
		if s.Board[spawn.Pos.R][spawn.Pos.C] == core.Water && spawn.Kind != core.PieceVortex {
			return fmt.Errorf("encounter %s: spawn %s on water at %s", enc.ID, spawn.Kind, spawn.Pos)
		}
		if s.AnyAt(spawn.Pos) != nil {
			return fmt.Errorf("encounter %s: duplicate spawn at %s", enc.ID, spawn.Pos)
		}
		p := core.Piece{Kind: spawn.Kind, Pos: spawn.Pos, HP: 1, MaxHP: 1}
		switch spawn.Kind {
		case core.PieceSeaMine:
			p.Team = core.TeamNeutral
		case core.PieceVortex:
			p.Team = core.TeamEnemy
			p.Fixed = true
			p.HP, p.MaxHP = 4+dif.Asc.BossHP+dif.End.BossHP, 4+dif.Asc.BossHP+dif.End.BossHP
			p.Armor, p.MaxArmor = dif.Asc.AllEnemyArmor, dif.Asc.AllEnemyArmor
		case core.PiecePincer:
			p.Team = core.TeamEnemy
			hp := 3 + dif.Asc.BossHP + dif.End.BossHP
			armor := 1 + dif.Asc.AllEnemyArmor
			p.HP, p.MaxHP = hp, hp
			p.Armor, p.MaxArmor = armor, armor
		case core.PieceEye:
			p.Team = core.TeamEnemy
			hp := 5 + dif.Asc.BossHP + dif.End.BossHP
			armor := dif.Asc.AllEnemyArmor
			p.HP, p.MaxHP = hp, hp
			p.Armor, p.MaxArmor = armor, armor
		default:
			p.Team = core.TeamEnemy
			base := 0
			if spawn.Kind == core.PieceCrab {
				base = 1
			}
			armor := base + dif.Asc.NonBossArmor + dif.Asc.AllEnemyArmor + dif.End.NonBossArmor
			if enc.Kind == NodeElite && eliteAffix == enemy.AffixShield {
				armor++
				p.Affix = enemy.AffixShield
			}
			if enc.Kind == NodeElite && eliteAffix == enemy.AffixHydro {
				p.Affix = enemy.AffixHydro
			}
			if enc.Kind == NodeElite {
				p.Elite = true
				armor += dif.Asc.EliteArmor
			}
			p.Armor, p.MaxArmor = armor, armor
		}
		s.AddPiece(p)
		return nil
	}
	for _, spawn := range enc.Enemies {
		if err := addSpawn(spawn); err != nil {
			return nil, enemy.Config{}, err
		}
	}
	// Ascension 3: one extra cannon in every non-boss battle.
	if dif.Asc.ExtraCannon > 0 && enc.Kind != NodeBoss {
		for i := 0; i < dif.Asc.ExtraCannon; i++ {
			pos, ok := freeCellFarthest(&s)
			if !ok {
				break
			}
			armor := dif.Asc.NonBossArmor + dif.Asc.AllEnemyArmor + dif.End.NonBossArmor
			s.AddPiece(core.Piece{Kind: core.PieceCannon, Team: core.TeamEnemy, Pos: pos, HP: 1, MaxHP: 1, Armor: armor, MaxArmor: armor})
		}
	}

	cfg := enemy.Config{
		Encounter:   enc.ID,
		PushBonus:   dif.EnemyPushBonus(),
		SummonArmor: dif.SummonArmor(false),
	}
	rules := core.Rules{}
	enemy.Install(&rules, cfg)
	relic.Install(&rules, &s)
	prepared, _ := core.PrepareBattle(s, rules)
	return &BattleSave{
		State:         prepared,
		EnemyCfg:      cfg,
		NodeID:        node.ID,
		NodeType:      node.Type,
		Encounter:     enc.ID,
		EncounterName: enc.Name,
	}, cfg, nil
}
