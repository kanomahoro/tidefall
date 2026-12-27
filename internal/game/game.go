package game

import (
	"encoding/json"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"tidefall/internal/core"
	"tidefall/internal/run"
)

// Scene is one screen. Scene transitions always go through Game.SetScene.
type Scene interface {
	Update(g *Game, dt float64)
	Draw(g *Game, dst *ebiten.Image)
}

// Game is the root Ebitengine game. It owns the logical 640x360 buffer,
// letterboxing, shared assets/audio, persistent save data and the active scene.
type Game struct {
	assets *Assets
	audio  *Audio
	store  *run.Store
	save   *run.SaveData
	run    *run.RunState
	hasRun bool
	scene  Scene

	offscreen *ebiten.Image
	scratch   *ebiten.Image
	ready     bool

	width, height  int
	scale          float64
	offX, offY     float64
	mx, my         float64
	mouseLeftJust  bool
	mouseRightJust bool
	time           float64

	seedFlag int64
	dateFlag string

	toast         string
	toastT        float64
	qa            *qaTour
	quitRequested bool
}

// NewGame loads persistent data and prepares the initial menu scene. Assets
// are decoded immediately; Ebiten images/audio are initialised on first Update.
func NewGame(store *run.Store, seedFlag int64, dateFlag string) (*Game, error) {
	assets, err := NewAssets()
	if err != nil {
		return nil, err
	}
	save, err := store.LoadSave()
	if err != nil {
		return nil, err
	}
	r, ok, err := store.LoadRun()
	if err != nil {
		return nil, err
	}
	g := &Game{
		assets: assets, store: store, save: save, seedFlag: seedFlag, dateFlag: dateFlag,
		width: 1280, height: 720, scale: 2,
	}
	if ok && r != nil && r.Phase != run.PhaseDefeat {
		g.run = r
		g.hasRun = true
	} else if ok && r != nil {
		_ = store.DeleteRun()
	}
	g.scene = newMainMenuScene(g)
	if dir := os.Getenv("TIDEFALL_QA_TOUR"); dir != "" {
		g.qa = newQATour(g, dir)
	}
	return g, nil
}

// Layout reports the window logical size so the 640x360 buffer can be centered
// with letterboxing on any aspect ratio or DPI scaling.
func (g *Game) Layout(outsideWidth, outsideHeight int) (int, int) {
	if outsideWidth < 1 {
		outsideWidth = 1
	}
	if outsideHeight < 1 {
		outsideHeight = 1
	}
	g.width, g.height = outsideWidth, outsideHeight
	return outsideWidth, outsideHeight
}

func (g *Game) computeTransform() {
	w, h := float64(g.width), float64(g.height)
	if w <= 0 || h <= 0 {
		w, h = 1280, 720
	}
	g.scale = minf(w/LogicalW, h/LogicalH)
	g.offX = (w - LogicalW*g.scale) / 2
	g.offY = (h - LogicalH*g.scale) / 2
}

// Update implements ebiten.Game.
func (g *Game) Update() error {
	if !g.ready {
		g.assets.InitGraphics()
		g.audio = NewAudio(g.save.Settings)
		g.offscreen = ebiten.NewImage(LogicalW, LogicalH)
		g.scratch = ebiten.NewImage(LogicalW, LogicalH)
		if g.save.Settings.Fullscreen && !ebiten.IsFullscreen() {
			ebiten.SetFullscreen(true)
		}
		g.ready = true
		if g.scene != nil {
			if re, ok := g.scene.(interface{ Enter(g *Game) }); ok {
				re.Enter(g)
			}
		}
		// If the previous session ended during the final battle animation, the
		// saved battle already has an Outcome: resolve it now without data loss.
		if g.run != nil && g.run.Phase == run.PhaseBattle && g.run.Battle != nil && g.run.Battle.State.Outcome != core.Ongoing {
			g.finishBattleFlow(g.run.Battle.State.Outcome)
		}
	}
	const dt = 1.0 / 60.0
	g.time += dt
	g.computeTransform()
	cx, cy := ebiten.CursorPosition()
	g.mx = (float64(cx) - g.offX) / maxf(g.scale, 0.0001)
	g.my = (float64(cy) - g.offY) / maxf(g.scale, 0.0001)
	g.mouseLeftJust = inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft)
	g.mouseRightJust = inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight)
	if g.toastT > 0 {
		g.toastT -= dt
		if g.toastT <= 0 {
			g.toast = ""
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyF11) {
		g.toggleFullscreen()
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyF10) {
		g.exportReplay()
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyM) && !g.anyTextInput() {
		g.ToggleMute()
	}
	if g.qa != nil {
		g.qa.beforeFrame(g)
	}
	if g.scene != nil {
		g.scene.Update(g, dt)
	}
	if g.quitRequested {
		return ebiten.Termination
	}
	if g.qa != nil {
		g.qa.afterUpdate(g)
	}
	return nil
}

func (g *Game) anyTextInput() bool { return false }

// Draw implements ebiten.Game.
func (g *Game) Draw(screen *ebiten.Image) {
	if !g.ready || g.offscreen == nil {
		screen.Fill(color.RGBA{0x08, 0x13, 0x1c, 0xff})
		return
	}
	g.computeTransform()
	g.offscreen.Fill(ColDeep)
	if g.scene != nil {
		g.scene.Draw(g, g.offscreen)
	}
	g.drawGlobalToast(g.offscreen)
	if g.qa != nil {
		g.qa.onDraw(g)
	}
	// Letterboxed nearest-neighbour blit.
	screen.Fill(color.RGBA{0x05, 0x0b, 0x11, 0xff})
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Scale(g.scale, g.scale)
	op.GeoM.Translate(g.offX, g.offY)
	op.Filter = ebiten.FilterNearest
	screen.DrawImage(g.offscreen, op)
}

func (g *Game) SetScene(s Scene) {
	g.scene = s
	if s != nil {
		if re, ok := s.(interface{ Enter(g *Game) }); ok {
			re.Enter(g)
		}
	}
}

func (g *Game) showToast(msg string) {
	g.toast = msg
	g.toastT = 2.6
}

func (g *Game) drawGlobalToast(dst *ebiten.Image) {
	if g.toast == "" || g.toastT <= 0 {
		return
	}
	al := float32(clampF(g.toastT*2.5, 0, 1))
	w := g.assets.TextWidth(g.toast, 12) + 28
	r := Rect{X: 320 - w/2, Y: 334, W: w, H: 22}
	drawPanelSoft(dst, r, alpha(ColBlack, 0.9*al), alpha(ColGold, 0.8*al))
	g.assets.DrawText(dst, g.toast, 320, 338, 12, alpha(ColCream, al), 1)
}

// ---- global settings/persistence -------------------------------------------

func (g *Game) ToggleMute() {
	g.save.Settings.Muted = !g.save.Settings.Muted
	if g.audio != nil {
		g.audio.SetSettings(g.save.Settings)
		if !g.save.Settings.Muted {
			g.audio.PlaySfx("ui_click")
		}
	}
	_ = g.store.SaveSave(g.save)
}

func (g *Game) toggleFullscreen() {
	on := !ebiten.IsFullscreen()
	ebiten.SetFullscreen(on)
	g.save.Settings.Fullscreen = on
	_ = g.store.SaveSave(g.save)
}

func (g *Game) persistRun() {
	if g.run != nil && g.run.Phase != run.PhaseDefeat {
		_ = g.store.SaveRun(g.run)
	}
	_ = g.store.SaveSave(g.save)
}

func (g *Game) persistSave() { _ = g.store.SaveSave(g.save) }

func (g *Game) clearRun() {
	g.run = nil
	g.hasRun = false
	_ = g.store.DeleteRun()
}

// abandonRun banks unbanked shells (matches the "shells earned are kept" rule)
// and clears the active run.json.
func (g *Game) abandonRun() {
	if g.run != nil {
		g.run.BankShells(g.save)
	}
	_ = g.store.SaveSave(g.save)
	g.clearRun()
	g.showToast("已放弃本局，已获得的潮汐贝已保留")
	g.toMainMenu()
}

// finishEndlessOrVictory deletes the already-banked run file and returns to menu.
func (g *Game) finishRun() {
	g.clearRun()
	_ = g.store.SaveSave(g.save)
	g.toMainMenu()
}

func (g *Game) toMainMenu() {
	g.SetScene(newMainMenuScene(g))
}

func (g *Game) toFleetSelect() {
	g.SetScene(newFleetSelectScene(g))
}

// continueRun routes a loaded run to the scene matching its phase.
func (g *Game) continueRun() {
	if g.run == nil {
		g.toMainMenu()
		return
	}
	g.routeRun()
}

func (g *Game) routeRun() {
	if g.run == nil {
		g.toMainMenu()
		return
	}
	switch g.run.Phase {
	case run.PhaseMap:
		g.SetScene(newMapScene(g))
	case run.PhaseBattle:
		g.SetScene(newBattleScene(g))
	case run.PhaseReward:
		g.SetScene(newRewardScene(g))
	case run.PhaseSigilAssign:
		g.SetScene(newSigilScene(g, nil))
	case run.PhaseHarbor, run.PhaseShrine:
		g.SetScene(newServiceScene(g))
	case run.PhaseRunVictory:
		g.SetScene(newRunVictoryScene(g))
	default:
		g.clearRun()
		g.toMainMenu()
	}
}

func (g *Game) openSettings(returnTo func()) {
	g.SetScene(newSettingsScene(g, returnTo))
}

// finishBattleFlow is invoked by a run battle host once outcome animations end.
func (g *Game) finishBattleFlow(outcome core.Outcome) {
	if g.run == nil || g.run.Phase != run.PhaseBattle || g.run.Battle == nil {
		g.toMainMenu()
		return
	}
	res, err := g.run.FinishBattle(g.save)
	if err != nil {
		g.showToast("结算失败：" + err.Error())
		g.toMainMenu()
		return
	}
	if res.Outcome == core.Defeat {
		_ = g.store.SaveSave(g.save)
		g.clearRun()
		g.SetScene(newResultScene(g, res))
		return
	}
	_ = g.store.SaveRun(g.run)
	_ = g.store.SaveSave(g.save)
	g.SetScene(newResultScene(g, res))
}

// debugReplay is the JSON payload exported by F10 for deterministic debugging.
type debugReplay struct {
	Version     int                `json:"version"`
	ExportedAt  string             `json:"exported_at"`
	RunSeed     int64              `json:"run_seed"`
	Fleet       run.FleetID        `json:"fleet"`
	Ascension   int                `json:"ascension"`
	Act         int                `json:"act"`
	Cycle       int                `json:"cycle"`
	Endless     bool               `json:"endless"`
	Encounter   string             `json:"encounter"`
	NodeID      int                `json:"node_id"`
	BattleState *core.BattleState  `json:"state,omitempty"`
	Actions     []run.LoggedAction `json:"actions"`
	PuzzleDate  string             `json:"puzzle_date,omitempty"`
	PuzzleSeed  int64              `json:"puzzle_seed,omitempty"`
	Note        string             `json:"note,omitempty"`
}

func (g *Game) exportReplay() {
	payload := debugReplay{Version: 1, ExportedAt: time.Now().Format(time.RFC3339), Note: "Reproduce with: tidefall -seed <run_seed> and the action list."}
	if g.run != nil && g.run.Battle != nil {
		payload.RunSeed = g.run.Seed
		payload.Fleet = g.run.Fleet
		payload.Ascension = g.run.Ascension
		payload.Act = g.run.Act
		payload.Cycle = g.run.Cycle
		payload.Endless = g.run.Endless
		payload.Encounter = g.run.Battle.Encounter
		payload.NodeID = g.run.Battle.NodeID
		st := g.run.Battle.State.Clone()
		payload.BattleState = &st
		payload.Actions = append([]run.LoggedAction(nil), g.run.Battle.ActionLog...)
	} else if g.scene != nil {
		if rh, ok := g.scene.(interface{ DebugPayload() (string, int64) }); ok {
			payload.PuzzleDate, payload.PuzzleSeed = rh.DebugPayload()
		}
	}
	dir := filepath.Join(g.store.Dir, "replays")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		g.showToast("导出复现失败：" + err.Error())
		return
	}
	data, _ := json.MarshalIndent(payload, "", "  ")
	name := fmt.Sprintf("replay-%d.json", time.Now().UnixNano())
	if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
		g.showToast("导出复现失败：" + err.Error())
		return
	}
	g.showToast("已导出复现文件 replays/" + name)
}

// helper shared by menu scenes.
func (g *Game) totalShells() int {
	if g.run != nil {
		return g.save.Shells + g.run.Shells
	}
	return g.save.Shells
}
