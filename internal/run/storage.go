package run

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"tidefall/internal/core"
)

const (
	saveFileName = "save.json"
	runFileName  = "run.json"
)

// jsonMarshal/jsonUnmarshal keep encoding/json usage in one place for Clone and storage.
func jsonMarshal(v any) ([]byte, error)   { return json.MarshalIndent(v, "", "  ") }
func jsonUnmarshal(b []byte, v any) error { return json.Unmarshal(b, v) }

// Store manages save.json and run.json inside the per-user config directory.
type Store struct {
	Dir string
}

// DefaultStore returns a store rooted at os.UserConfigDir()/tidefall.
func DefaultStore() (*Store, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	return &Store{Dir: filepath.Join(base, "tidefall")}, nil
}

// NewStore creates a store at an explicit directory (used by tests/CLI flags).
func NewStore(dir string) *Store { return &Store{Dir: dir} }

func (s *Store) SavePath() string { return filepath.Join(s.Dir, saveFileName) }
func (s *Store) RunPath() string  { return filepath.Join(s.Dir, runFileName) }

func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	// Best-effort directory fsync for durability on POSIX filesystems.
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}

func backupCorrupt(path string) (string, error) {
	if _, err := os.Stat(path); err != nil {
		return "", err
	}
	dst := fmt.Sprintf("%s.corrupt-%d", path, time.Now().UnixNano())
	if err := os.Rename(path, dst); err != nil {
		// Fall back to copying then removing.
		data, rerr := os.ReadFile(path)
		if rerr != nil {
			return "", rerr
		}
		if werr := os.WriteFile(dst, data, 0o600); werr != nil {
			return "", werr
		}
		_ = os.Remove(path)
	}
	return dst, nil
}

// LoadSave loads save.json. Missing files yield DefaultSave. Corrupt or future
// files are backed up (renamed with .corrupt-<timestamp>) and then reset to a
// pristine default, never crashing the game.
func (s *Store) LoadSave() (*SaveData, error) {
	path := s.SavePath()
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return DefaultSave(), nil
	}
	if err != nil {
		return nil, err
	}
	// Start from defaults so fields missing from older saves keep sane values,
	// while explicit zeros (e.g. a 0% volume setting) are preserved.
	save := *DefaultSave()
	if err := json.Unmarshal(data, &save); err != nil {
		_, _ = backupCorrupt(path)
		return DefaultSave(), nil
	}
	if save.Version > 1 || save.Version < 0 {
		_, _ = backupCorrupt(path)
		return DefaultSave(), nil
	}
	save.Normalize()
	return &save, nil
}

// SaveSave atomically writes save.json.
func (s *Store) SaveSave(save *SaveData) error {
	if save == nil {
		return errors.New("nil save")
	}
	save.Version = 1
	data, err := jsonMarshal(save)
	if err != nil {
		return err
	}
	return writeFileAtomic(s.SavePath(), data)
}

// LoadRun loads run.json. The boolean is false when no run exists or when the
// file was invalid and had to be backed up. A valid run is validated for basic
// structural consistency before being returned.
func (s *Store) LoadRun() (*RunState, bool, error) {
	path := s.RunPath()
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	var run RunState
	if err := json.Unmarshal(data, &run); err != nil {
		_, _ = backupCorrupt(path)
		return nil, false, nil
	}
	if err := validateRun(&run); err != nil {
		_, _ = backupCorrupt(path)
		return nil, false, nil
	}
	// Repair/confirm the persistent scroll inventory from an in-progress battle
	// (also migrates saves written before scroll consumption synced back).
	if run.Phase == PhaseBattle && run.Battle != nil {
		run.Scrolls = append([]core.ScrollID(nil), run.Battle.State.Scrolls...)
	}
	return &run, true, nil
}

// SaveRun atomically writes run.json.
func (s *Store) SaveRun(run *RunState) error {
	if run == nil {
		return errors.New("nil run")
	}
	run.Version = RunVersion
	data, err := jsonMarshal(run)
	if err != nil {
		return err
	}
	return writeFileAtomic(s.RunPath(), data)
}

// DeleteRun removes run.json (missing file is not an error).
func (s *Store) DeleteRun() error {
	err := os.Remove(s.RunPath())
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// HasRunFile reports whether run.json currently exists on disk.
func (s *Store) HasRunFile() bool {
	_, err := os.Stat(s.RunPath())
	return err == nil
}

func validateRun(r *RunState) error {
	if r.Version != RunVersion {
		return fmt.Errorf("unsupported run version %d", r.Version)
	}
	if r.Seed == 0 {
		return errors.New("missing seed")
	}
	if _, ok := LookupFleet(r.Fleet); !ok {
		return errors.New("unknown fleet")
	}
	if len(r.Roster) == 0 || len(r.Roster) > 4 {
		return errors.New("invalid roster")
	}
	if r.Act < 1 || r.Act > 3 || r.Cycle < 0 {
		return errors.New("invalid act/cycle")
	}
	if r.Hull < 0 || r.Hull > r.HullMax || r.HullMax <= 0 {
		return errors.New("invalid hull")
	}
	if len(r.Map.Nodes) == 0 || r.Map.Act != r.Act {
		return errors.New("invalid act map")
	}
	switch r.Phase {
	case PhaseMap:
		if len(r.Map.Layers) == 0 {
			return errors.New("map missing layers")
		}
	case PhaseBattle:
		if r.Battle == nil {
			return errors.New("battle phase without battle")
		}
		// A finished battle may be persisted if the app closed during the final
		// animation; startup resolves it through FinishBattle instead of losing it.
		if r.Battle.State.Round <= 0 {
			return errors.New("invalid battle round")
		}
	case PhaseReward, PhaseSigilAssign, PhaseHarbor, PhaseShrine:
		if r.Battle != nil {
			return errors.New("non-battle phase with active battle")
		}
		if r.Phase == PhaseReward && len(r.Rewards) == 0 {
			return errors.New("reward phase without rewards")
		}
		if r.Phase == PhaseSigilAssign && r.PendingSigil == "" {
			return errors.New("sigil phase without pending sigil")
		}
	case PhaseRunVictory, PhaseDefeat:
		// Always valid with the checks above.
	default:
		return fmt.Errorf("unknown phase %q", r.Phase)
	}
	return nil
}

// ValidateRun is the exported structural validator (also used by tests/tools).
func ValidateRun(r *RunState) error { return validateRun(r) }
