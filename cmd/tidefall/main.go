// Command tidefall is the single-file desktop build of 《潮汐弈》 Tidefall.
package main

import (
	"flag"
	"fmt"
	"image"
	"log"
	"os"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"

	"tidefall/internal/game"
	"tidefall/internal/run"
)

func windowTitle() string { return windowTitleFor(isWSL()) }

func windowTitleFor(wsl bool) string {
	if wsl {
		return "Tidefall"
	}
	return "潮汐弈 Tidefall"
}

func isWSL() bool {
	return isWSLWith(os.Getenv, os.ReadFile)
}

func isWSLWith(getenv func(string) string, readFile func(string) ([]byte, error)) bool {
	if getenv("WSL_DISTRO_NAME") != "" {
		return true
	}
	b, err := readFile("/proc/version")
	if err != nil {
		return false
	}
	s := strings.ToLower(string(b))
	return strings.Contains(s, "microsoft") || strings.Contains(s, "wsl")
}

func main() {
	seedFlag := flag.Int64("seed", 0, "deterministic run seed (0 = derive from time)")
	configDir := flag.String("config-dir", "", "override the tidefall config directory (save.json/run.json)")
	dailyDate := flag.String("daily-date", "", "override today's local date for daily puzzles (YYYYMMDD, debugging/QA)")
	flag.Parse()

	store, err := run.DefaultStore()
	if err != nil {
		log.Fatalf("tidefall: cannot locate user config dir: %v", err)
	}
	if *configDir != "" {
		store = run.NewStore(*configDir)
		if err := os.MkdirAll(store.Dir, 0o755); err != nil {
			log.Fatalf("tidefall: cannot create config dir: %v", err)
		}
	}

	g, err := game.NewGame(store, *seedFlag, *dailyDate)
	if err != nil {
		log.Fatalf("tidefall: %v", err)
	}

	if icon, err := game.WindowIcon(); err == nil {
		ebiten.SetWindowIcon([]image.Image{icon})
	}
	ebiten.SetWindowTitle(windowTitle())
	ebiten.SetWindowSize(1280, 720)
	ebiten.SetWindowSizeLimits(640, 360, -1, -1)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	ebiten.SetTPS(60)

	if err := ebiten.RunGameWithOptions(g, &ebiten.RunGameOptions{}); err != nil {
		fmt.Fprintln(os.Stderr, "tidefall:", err)
		os.Exit(1)
	}
}
