package core

// RelicID identifies a passive rule-rewriting relic.
type RelicID string

const (
	RelicChainInertia  RelicID = "chain_inertia"
	RelicReefHorn      RelicID = "reef_horn"
	RelicBloodcharge   RelicID = "bloodcharge"
	RelicRecoilBoots   RelicID = "recoil_boots"
	RelicDoubleBedrock RelicID = "double_bedrock"
	RelicWaveEcho      RelicID = "wave_echo"
	RelicTideMirror    RelicID = "tide_mirror"
	RelicFloatingBuoy  RelicID = "floating_buoy"
	RelicWreckEmber    RelicID = "wreck_ember"
	RelicDoomChain     RelicID = "doom_chain"
	RelicLeapStrike    RelicID = "leap_strike"

	// Cursed relics granted by the tide shrine.
	CurseGluttonCoral RelicID = "curse_glutton_coral"
	CurseGreedyBase   RelicID = "curse_greedy_base"
	CurseBloodCrown   RelicID = "curse_blood_crown"
	CurseRustTip      RelicID = "curse_rust_tip"
)

// SigilID identifies a piece-carried modifier.
type SigilID string

const (
	SigilArmor    SigilID = "armor"
	SigilSwift    SigilID = "swift"
	SigilDiagWave SigilID = "diag_wave"
	SigilPierce   SigilID = "pierce"
	SigilLight    SigilID = "light"
	SigilEcho     SigilID = "echo"
)

// ScrollID identifies a one-use tide spell.
type ScrollID string

const (
	ScrollRaise ScrollID = "scroll_raise"
	ScrollSwap  ScrollID = "scroll_swap"
	ScrollEbb   ScrollID = "scroll_ebb"
	ScrollQuake ScrollID = "scroll_quake"
)

// AllRelics lists the standard relic pool used by rewards and the codex.
var AllRelics = []RelicID{
	RelicChainInertia, RelicReefHorn, RelicBloodcharge, RelicRecoilBoots,
	RelicDoubleBedrock, RelicWaveEcho, RelicTideMirror, RelicFloatingBuoy,
	RelicWreckEmber, RelicDoomChain, RelicLeapStrike,
}

// CurseRelics lists cursed relics only offered by the shrine sacrifice option.
var CurseRelics = []RelicID{
	CurseGluttonCoral, CurseGreedyBase, CurseBloodCrown, CurseRustTip,
}

// AllSigils lists every piece sigil.
var AllSigils = []SigilID{
	SigilArmor, SigilSwift, SigilDiagWave, SigilPierce, SigilLight, SigilEcho,
}

// AllScrolls lists every one-use scroll.
var AllScrolls = []ScrollID{
	ScrollRaise, ScrollSwap, ScrollEbb, ScrollQuake,
}

func (s *BattleState) HasRelic(id RelicID) bool {
	for _, r := range s.Relics {
		if r == id {
			return true
		}
	}
	return false
}

func (s *BattleState) HasScroll(id ScrollID) bool {
	for _, r := range s.Scrolls {
		if r == id {
			return true
		}
	}
	return false
}

// HasAnyPlayerPiece reports whether at least one player piece is still alive.
func (s *BattleState) HasAnyPlayerPiece() bool {
	for i := range s.Pieces {
		if s.Pieces[i].Alive && s.Pieces[i].Team == TeamPlayer {
			return true
		}
	}
	return false
}

// PlayerPieces returns copies of all living player pieces in ID order.
func (s *BattleState) PlayerPieces() []Piece {
	var out []Piece
	for _, p := range s.Pieces {
		if p.Alive && p.Team == TeamPlayer {
			out = append(out, p)
		}
	}
	return out
}

// AlivePieces returns copies of every living piece in ID order.
func (s *BattleState) AlivePieces() []Piece {
	var out []Piece
	for _, p := range s.Pieces {
		if p.Alive {
			out = append(out, p)
		}
	}
	return out
}

// AnchorAlive returns the living player Anchor (if any).
func (s *BattleState) Anchor() *Piece {
	for i := range s.Pieces {
		if s.Pieces[i].Alive && s.Pieces[i].Kind == PieceAnchor && s.Pieces[i].Team == TeamPlayer {
			return &s.Pieces[i]
		}
	}
	return nil
}

// LivingAllies counts living player pieces.
func (s *BattleState) LivingAllies() int {
	n := 0
	for _, p := range s.Pieces {
		if p.Alive && p.Team == TeamPlayer {
			n++
		}
	}
	return n
}

// OnlyAnchorAlive reports whether the Anchor is the only surviving player piece.
func (s *BattleState) OnlyAnchorAlive() bool {
	a := s.Anchor()
	if a == nil {
		return false
	}
	return s.LivingAllies() == 1
}
