package game

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"tidefall/internal/core"
	"tidefall/internal/puzzle"
	"tidefall/internal/run"
)

// qaTour is a development-only screenshot walkthrough. Set TIDEFALL_QA_TOUR to
// an output directory and run the game: it drives real scenes/clicks, writes
// PNGs, then exits. It is never activated in normal play.
type qaTour struct {
	g      *Game
	dir    string
	steps  []qaStep
	idx    int
	frame  int
	shot   string
	done   bool
	vx, vy float64
	click  bool
	active bool
}

type qaStep struct {
	name  string
	hold  int
	setup func(t *qaTour, g *Game)
}

func newQATour(g *Game, dir string) *qaTour {
	t := &qaTour{g: g, dir: dir}
	t.steps = buildQASteps()
	return t
}

func (t *qaTour) moveTo(x, y float64) {
	t.vx, t.vy, t.active, t.click = x, y, true, false
}

func (t *qaTour) clickAt(x, y float64) {
	t.vx, t.vy, t.active, t.click = x, y, true, true
}

func (t *qaTour) beforeFrame(g *Game) {
	if t.active {
		// Simulate a virtual cursor before the scene reads input. Real cursor
		// position is overwritten; the click bit is injected for this frame.
		g.mx, g.my = t.vx, t.vy
		if t.click {
			g.mouseLeftJust = true
			t.click = false
		}
	}
}

func (t *qaTour) afterUpdate(g *Game) {
	if t.done && t.shot == "" {
		os.Exit(0)
	}
	if t.shot != "" || t.idx >= len(t.steps) {
		if t.idx >= len(t.steps) {
			t.done = true
		}
		return
	}
	st := t.steps[t.idx]
	if t.frame == 0 && st.setup != nil {
		st.setup(t, g)
	}
	t.frame++
	hold := st.hold
	if hold <= 0 {
		hold = 4
	}
	if t.frame >= hold {
		if st.name == "" {
			t.idx++
			t.frame = 0
		} else {
			t.shot = st.name
		}
	}
}

func (t *qaTour) onDraw(g *Game) {
	if t.shot == "" || g.offscreen == nil {
		return
	}
	_ = os.MkdirAll(t.dir, 0o755)
	buf := make([]byte, LogicalW*LogicalH*4)
	g.offscreen.ReadPixels(buf)
	img := &image.RGBA{Pix: buf, Stride: LogicalW * 4, Rect: image.Rect(0, 0, LogicalW, LogicalH)}
	f, err := os.Create(filepath.Join(t.dir, t.shot+".png"))
	if err == nil {
		_ = png.Encode(f, img)
		_ = f.Close()
	}
	t.shot = ""
	t.idx++
	t.frame = 0
	if t.idx >= len(t.steps) {
		t.done = true
	}
}

func qaCellCenter(g *Game) (float64, float64) {
	// Screen-space center of a board cell, computed from the current battle.
	if g.run != nil && g.run.Battle != nil {
		ref := g.run.Battle.State
		_ = ref
	}
	return 0, 0
}

func qaCell(r, c int, t core.Terrain) (float64, float64) {
	x, y := cellTopCenter(r, c, t)
	return x, y
}

// qaClickButton clicks the center of a right-panel contextual button line.
func qaRightButtonY(index int) float64 { return 134 + float64(index)*29 + 13 }

func buildQASteps() []qaStep {
	var steps []qaStep
	add := func(name string, hold int, setup func(*qaTour, *Game)) {
		steps = append(steps, qaStep{name: name, hold: hold, setup: setup})
	}
	// 1. Main menu.
	add("01_main", 8, nil)
	// 2. Fleet select.
	add("02_fleet", 5, func(t *qaTour, g *Game) { g.toFleetSelect() })
	// 3. Map via a fresh run.
	add("03_map", 5, func(t *qaTour, g *Game) {
		r, err := run.StartRun(g.save, run.FleetBalanced, 0, 24680)
		if err == nil {
			g.run, g.hasRun = r, true
			g.persistRun()
			g.SetScene(newMapScene(g))
		}
	})
	// 4. First battle.
	add("04_battle", 6, func(t *qaTour, g *Game) {
		if g.run != nil && g.run.Phase == run.PhaseMap {
			_ = g.run.ChooseNode(g.run.Choices()[0])
			g.persistRun()
			g.routeRun()
		}
	})
	// 5. Select Anchor by a real synthetic click.
	add("05_battle_anchor_selected", 4, func(t *qaTour, g *Game) {
		if g.run == nil || g.run.Battle == nil {
			return
		}
		st := &g.run.Battle.State
		a := st.Anchor()
		if a == nil {
			return
		}
		x, y := qaCell(a.Pos.R, a.Pos.C, st.Board[a.Pos.R][a.Pos.C])
		t.clickAt(x, y-8)
	})
	// 6. Switch Anchor to raise mode via real button click.
	add("", 3, func(t *qaTour, g *Game) {
		// anchor_move y=134, anchor_raise y=163
		t.clickAt(594, qaRightButtonY(1))
	})
	// 7. Hover the first raise target for a WYSIWYG preview.
	add("06_battle_raise_preview", 4, func(t *qaTour, g *Game) {
		if g.run == nil || g.run.Battle == nil {
			return
		}
		st := &g.run.Battle.State
		a := st.Anchor()
		if a == nil {
			return
		}
		tg := core.RaiseTargets(st, *a)
		if len(tg) > 0 {
			x, y := qaCell(tg[0].R, tg[0].C, st.Board[tg[0].R][tg[0].C])
			t.moveTo(x, y)
		}
	})
	// 8. Perform the raise via real click, wait for animation.
	add("07_battle_after_raise", 26, func(t *qaTour, g *Game) {
		if g.run == nil || g.run.Battle == nil {
			return
		}
		st := &g.run.Battle.State
		a := st.Anchor()
		if a == nil {
			return
		}
		tg := core.RaiseTargets(st, *a)
		if len(tg) > 0 {
			x, y := qaCell(tg[0].R, tg[0].C, st.Board[tg[0].R][tg[0].C])
			t.clickAt(x, y)
		}
	})
	// 9. Force victory and show result screen.
	add("08_result_victory", 5, func(t *qaTour, g *Game) {
		if g.run != nil && g.run.Battle != nil {
			g.run.Battle.State.Outcome = core.Victory
			g.finishBattleFlow(core.Victory)
		}
	})
	// 10. Click continue on result -> reward screen.
	add("09_reward", 5, func(t *qaTour, g *Game) {
		t.clickAt(264, 279)
	})
	// 11. Pick third card (sigil) to open sigil assignment.
	add("10_sigil_assign", 5, func(t *qaTour, g *Game) {
		if g.run != nil && g.run.Phase == run.PhaseReward && len(g.run.Rewards) >= 3 {
			r := rewardCardRect(2, len(g.run.Rewards))
			t.clickAt(r.X+r.W/2, r.Y+90)
		}
	})
	// 12. Assign sigil to first legal slot via real click.
	add("11_map_after_sigil", 6, func(t *qaTour, g *Game) {
		if g.run == nil || g.run.Phase != run.PhaseSigilAssign {
			return
		}
		for pi, rp := range g.run.Roster {
			for slot := 0; slot <= len(rp.Sigils) && slot < 2; slot++ {
				if g.run.CanAssignSigil(pi, slot, g.run.PendingSigil) {
					r := sigilSlotRect(pi, slot)
					t.clickAt(r.X+r.W/2, r.Y+r.H/2)
					return
				}
			}
		}
	})
	// 13. Service layer: choose Harbor.
	add("12_harbor", 5, func(t *qaTour, g *Game) {
		if g.run == nil || g.run.Phase != run.PhaseMap {
			return
		}
		for _, id := range g.run.Choices() {
			n, _ := g.run.Map.Node(id)
			if n != nil && n.Type == run.NodeHarbor {
				_ = g.run.ChooseNode(id)
				g.persistRun()
				g.routeRun()
				return
			}
		}
	})
	// 14. Daily puzzle screen.
	add("13_daily", 5, func(t *qaTour, g *Game) {
		date := "20261227"
		g.SetScene(newDailyScene(g, date))
	})
	// 15. Solve the daily puzzle with its real two-step solution, then show the overlay.
	add("14_daily_solved", 5, func(t *qaTour, g *Game) {
		if ds, ok := g.scene.(*dailyScene); ok {
			if res := puzzle.Solve(ds.pz); len(res.Solutions) > 0 {
				for _, a := range res.Solutions[0] {
					if _, err := ds.host.Apply(a); err != nil {
						break
					}
				}
			}
			ds.solve()
		}
	})
	// 16. Codex.
	add("15_codex", 5, func(t *qaTour, g *Game) {
		g.SetScene(newCodexScene(g))
	})
	// 17. Codex unlock tab.
	add("16_codex_unlock", 4, func(t *qaTour, g *Game) {
		if cs, ok := g.scene.(*codexScene); ok {
			cs.tab = 3
		}
	})
	// 18. Settings.
	add("17_settings", 5, func(t *qaTour, g *Game) {
		g.openSettings(nil)
	})
	// 19. Tutorial.
	add("18_tutorial", 5, func(t *qaTour, g *Game) {
		g.SetScene(newTutorialScene(g, func() { g.toMainMenu() }))
	})
	// 20. Pincer boss battle via direct setup.
	add("19_boss_pincer", 6, func(t *qaTour, g *Game) {
		qaStartBoss(g, 1)
	})
	// 21. Vortex boss battle.
	add("20_boss_vortex", 6, func(t *qaTour, g *Game) {
		qaStartBoss(g, 2)
	})
	// 22. Eye boss battle.
	add("21_boss_eye", 6, func(t *qaTour, g *Game) {
		qaStartBoss(g, 3)
	})
	// 23. Tutorial live playthrough of level 1 (select Ram -> move -> push target).
	add("", 5, func(t *qaTour, g *Game) {
		g.SetScene(newTutorialScene(g, func() {}))
	})
	add("", 4, func(t *qaTour, g *Game) {
		qaClickCell(t, g, core.Pos{R: 1, C: 1})
	})
	add("", 4, func(t *qaTour, g *Game) {
		qaClickCell(t, g, core.Pos{R: 1, C: 2})
	})
	add("22_tutorial_solved", 45, func(t *qaTour, g *Game) {
		qaClickCell(t, g, core.Pos{R: 1, C: 3})
	})
	// 24. Fresh battle: pause menu via real click, then resume.
	add("", 6, func(t *qaTour, g *Game) {
		qaStartFreshBattle(g)
	})
	add("", 4, func(t *qaTour, g *Game) {
		t.clickAt(570, 21) // top pause button
	})
	add("23_pause_menu", 4, func(t *qaTour, g *Game) {
		// shot is taken after pause is open; virtual mouse stays over pause icon
	})
	add("", 4, func(t *qaTour, g *Game) {
		t.clickAt(320, 151) // pause menu "继续"
	})
	// 25. Select Anchor, move to first legal destination, wait for animation.
	add("", 4, func(t *qaTour, g *Game) {
		st := qaCurrentState(g)
		if st == nil {
			return
		}
		if a := st.Anchor(); a != nil {
			qaClickCell(t, g, a.Pos)
		}
	})
	add("", 4, func(t *qaTour, g *Game) {
		st := qaCurrentState(g)
		if st == nil {
			return
		}
		if a := st.Anchor(); a != nil {
			if tg := core.MoveTargets(st, *a); len(tg) > 0 {
				qaClickCell(t, g, tg[0])
			}
		}
	})
	// 26. End turn via real mouse click on the persistent End Turn button.
	add("", 28, func(t *qaTour, g *Game) {
		if st := qaCurrentState(g); st != nil && st.ActionsUsed == 0 {
			return
		}
	})
	add("", 3, func(t *qaTour, g *Game) {
		t.clickAt(594, 337) // persistent "结束回合" button
	})
	add("24_after_enemy_turn", 150, func(t *qaTour, g *Game) {
		// Wait for the enemy phase and new-round animations to finish.
	})
	// 25. Run victory screen (checks widened panel vs. three buttons and long copy).
	add("25_run_victory", 5, func(t *qaTour, g *Game) {
		if g.run == nil {
			return
		}
		r := g.run
		r.Act, r.Cycle, r.Endless = 3, 0, false
		r.BattlesWon, r.Hull, r.HullMax = 12, 4, 5
		g.SetScene(newRunVictoryScene(g))
	})
	// 26. Shrine screen with long service descriptions.
	add("26_shrine", 5, func(t *qaTour, g *Game) {
		if g.run == nil {
			return
		}
		r := g.run
		r.Act, r.Phase = 2, run.PhaseShrine
		r.Services = []run.ServiceOption{
			{
				Kind: run.ServiceScroll, Enabled: true, Title: "潮汐术卷轴 · 换位漩涡",
				Desc: "互换场上任意 2 枚存活棋子（敌我均可，不触发浮雷）。（当前携带 0/2，不占行动次数）",
				Icon: "scrolls/scroll_swap.png",
			},
			{
				Kind: run.ServiceCurse, Enabled: true, Title: "献祭 1 点船壳 · 贪潮基座",
				Desc: "锚卫筑高可额外选择相邻 2 格同步抬升；但每次筑高后锚卫脚下地形降 1 级（非潮汐，可被护盾抵挡）。（Hull -1，换取此诅咒遗物）",
				Icon: "relics/relic_curse.png",
			},
		}
		g.SetScene(newServiceScene(g))
	})
	// 27. Defeat result screen with long failure copy.
	add("27_result_defeat", 5, func(t *qaTour, g *Game) {
		res := &run.BattleResult{
			Outcome: core.Defeat, Reason: "船壳耗尽", NodeType: run.NodeElite,
			EncounterName: "回声浅湾", Act: 2, Hull: 0, HullMax: 5, ShellsBanked: 12,
		}
		g.SetScene(newResultScene(g, res))
	})
	// 28. Tutorial level 5: blue tide warning + visible scroll slot.
	add("28_tutorial_scroll", 6, func(t *qaTour, g *Game) {
		sc := newTutorialScene(g, func() {})
		sc.loadLevel(5)
		g.SetScene(sc)
	})
	// 29. Player move preview: blue candidate frames, gold hover frame and
	// outlined move arrow over mixed land/high tiles.
	add("", 4, func(t *qaTour, g *Game) { qaStartPreview(g, qaPreviewMoveState()) })
	add("", 3, func(t *qaTour, g *Game) { qaClickCell(t, g, core.Pos{R: 4, C: 4}) })
	add("29_battle_move_preview", 4, func(t *qaTour, g *Game) {
		st := qaCurrentState(g)
		if st == nil {
			return
		}
		x, y := qaCell(4, 2, st.Board[4][2])
		t.moveTo(x, y)
	})
	// 30. Ram push preview: gold outlined push arrow and victim target frame.
	add("", 4, func(t *qaTour, g *Game) { qaStartPreview(g, qaPreviewPushState()) })
	add("", 3, func(t *qaTour, g *Game) { qaClickCell(t, g, core.Pos{R: 1, C: 1}) })
	add("", 3, func(t *qaTour, g *Game) { qaClickCell(t, g, core.Pos{R: 1, C: 2}) })
	add("30_battle_push_preview", 4, func(t *qaTour, g *Game) {
		st := qaCurrentState(g)
		if st == nil {
			return
		}
		x, y := qaCell(1, 3, st.Board[1][3])
		t.moveTo(x, y)
	})
	// 31. Wave push preview: gold outlined push/pull arrow on the target.
	add("", 4, func(t *qaTour, g *Game) { qaStartPreview(g, qaPreviewWaveState()) })
	add("", 3, func(t *qaTour, g *Game) { qaClickCell(t, g, core.Pos{R: 4, C: 4}) })
	add("", 3, func(t *qaTour, g *Game) { t.clickAt(594, qaRightButtonY(1)) }) // wave_skill
	add("", 3, func(t *qaTour, g *Game) { qaClickCell(t, g, core.Pos{R: 4, C: 2}) })
	add("31_battle_wave_push_preview", 4, func(t *qaTour, g *Game) {
		t.moveTo(594, qaRightButtonY(0)) // wave_push
	})
	// 32. Wave strike preview: cyan dashed strike line with dark backing.
	add("", 4, func(t *qaTour, g *Game) { qaStartPreview(g, qaPreviewWaveStrikeState()) })
	add("", 3, func(t *qaTour, g *Game) { qaClickCell(t, g, core.Pos{R: 5, C: 3}) })
	add("", 3, func(t *qaTour, g *Game) { t.clickAt(594, qaRightButtonY(1)) }) // wave_skill
	add("", 3, func(t *qaTour, g *Game) { qaClickCell(t, g, core.Pos{R: 2, C: 3}) })
	add("32_battle_wave_strike_preview", 4, func(t *qaTour, g *Game) {
		t.moveTo(594, qaRightButtonY(0)) // wave_strike
	})
	// 33. Scroll swap preview: double gold outlined arrows and cell frames.
	add("", 4, func(t *qaTour, g *Game) { qaStartPreview(g, qaPreviewScrollSwapState()) })
	add("", 3, func(t *qaTour, g *Game) { t.clickAt(30, 288) }) // scroll slot 0
	add("", 3, func(t *qaTour, g *Game) { qaClickCell(t, g, core.Pos{R: 4, C: 4}) })
	add("33_battle_scroll_swap_preview", 4, func(t *qaTour, g *Game) {
		st := qaCurrentState(g)
		if st == nil {
			return
		}
		x, y := qaCell(4, 2, st.Board[4][2])
		t.moveTo(x, y)
	})
	// 34. Scroll quake preview: outlined row frames and directional arrow.
	add("", 4, func(t *qaTour, g *Game) { qaStartPreview(g, qaPreviewScrollQuakeState()) })
	add("", 3, func(t *qaTour, g *Game) { t.clickAt(30, 288) }) // scroll slot 0
	add("34_battle_scroll_quake_preview", 4, func(t *qaTour, g *Game) {
		t.moveTo(594, qaRightButtonY(0)) // quake_left
	})
	// 35. Scroll raise preview: cyan outlined target frame + candidate frames.
	add("", 4, func(t *qaTour, g *Game) { qaStartPreview(g, qaPreviewScrollRaiseState()) })
	add("", 3, func(t *qaTour, g *Game) { t.clickAt(30, 288) }) // scroll slot 0
	add("35_battle_scroll_raise_preview", 4, func(t *qaTour, g *Game) {
		st := qaCurrentState(g)
		if st == nil {
			return
		}
		x, y := qaCell(0, 0, st.Board[0][0])
		t.moveTo(x, y)
	})
	return steps
}

func qaNewPreviewState(board [core.BoardSize][core.BoardSize]core.Terrain) core.BattleState {
	s := core.NewBattleState()
	s.Board = board
	s.Round = 1
	s.Hull, s.HullMax = 5, 5
	s.ActionsLimit = 2
	s.NextTideRound = 3
	return s
}

func qaPreviewMoveState() core.BattleState {
	s := qaNewPreviewState(baseIslandBoard())
	s.AddPiece(core.Piece{Kind: core.PieceAnchor, Team: core.TeamPlayer, Pos: core.Pos{R: 5, C: 3}, Armor: 1, MaxArmor: 1})
	s.AddPiece(core.Piece{Kind: core.PieceRam, Team: core.TeamPlayer, Pos: core.Pos{R: 4, C: 4}})
	return s
}

func qaPreviewPushState() core.BattleState {
	board := baseIslandBoard()
	board[1][4] = core.Water
	s := qaNewPreviewState(board)
	s.AddPiece(core.Piece{Kind: core.PieceAnchor, Team: core.TeamPlayer, Pos: core.Pos{R: 4, C: 4}, Armor: 1, MaxArmor: 1})
	s.AddPiece(core.Piece{Kind: core.PieceRam, Team: core.TeamPlayer, Pos: core.Pos{R: 1, C: 1}})
	s.AddPiece(core.Piece{Kind: core.PieceCannon, Team: core.TeamEnemy, Pos: core.Pos{R: 1, C: 3}, HP: 1, MaxHP: 1})
	return s
}

func qaPreviewWaveState() core.BattleState {
	s := qaNewPreviewState(baseIslandBoard())
	s.AddPiece(core.Piece{Kind: core.PieceAnchor, Team: core.TeamPlayer, Pos: core.Pos{R: 4, C: 5}, Armor: 1, MaxArmor: 1})
	s.AddPiece(core.Piece{Kind: core.PieceWave, Team: core.TeamPlayer, Pos: core.Pos{R: 4, C: 4}})
	s.AddPiece(core.Piece{Kind: core.PieceCannon, Team: core.TeamEnemy, Pos: core.Pos{R: 4, C: 2}, HP: 1, MaxHP: 1})
	return s
}

func qaPreviewWaveStrikeState() core.BattleState {
	s := qaNewPreviewState(baseIslandBoard())
	s.AddPiece(core.Piece{Kind: core.PieceAnchor, Team: core.TeamPlayer, Pos: core.Pos{R: 4, C: 4}, Armor: 1, MaxArmor: 1})
	s.AddPiece(core.Piece{Kind: core.PieceWave, Team: core.TeamPlayer, Pos: core.Pos{R: 5, C: 3}})
	s.AddPiece(core.Piece{Kind: core.PieceVortex, Team: core.TeamEnemy, Pos: core.Pos{R: 2, C: 3}, HP: 4, MaxHP: 4, Fixed: true})
	return s
}

func qaPreviewScrollSwapState() core.BattleState {
	s := qaNewPreviewState(baseIslandBoard())
	s.AddPiece(core.Piece{Kind: core.PieceAnchor, Team: core.TeamPlayer, Pos: core.Pos{R: 4, C: 4}, Armor: 1, MaxArmor: 1})
	s.AddPiece(core.Piece{Kind: core.PieceRam, Team: core.TeamPlayer, Pos: core.Pos{R: 4, C: 2}})
	s.Scrolls = []core.ScrollID{core.ScrollSwap}
	return s
}

func qaPreviewScrollQuakeState() core.BattleState {
	s := qaNewPreviewState(baseIslandBoard())
	s.AddPiece(core.Piece{Kind: core.PieceAnchor, Team: core.TeamPlayer, Pos: core.Pos{R: 4, C: 4}, Armor: 1, MaxArmor: 1})
	s.AddPiece(core.Piece{Kind: core.PieceRam, Team: core.TeamPlayer, Pos: core.Pos{R: 2, C: 1}})
	s.AddPiece(core.Piece{Kind: core.PieceCannon, Team: core.TeamEnemy, Pos: core.Pos{R: 2, C: 4}, HP: 1, MaxHP: 1})
	s.Scrolls = []core.ScrollID{core.ScrollQuake}
	return s
}

func qaPreviewScrollRaiseState() core.BattleState {
	s := qaNewPreviewState(baseIslandBoard())
	s.AddPiece(core.Piece{Kind: core.PieceAnchor, Team: core.TeamPlayer, Pos: core.Pos{R: 4, C: 4}, Armor: 1, MaxArmor: 1})
	s.Scrolls = []core.ScrollID{core.ScrollRaise}
	return s
}

func qaStartPreview(g *Game, st core.BattleState) {
	host := newSandboxHost(st)
	host.panelMode = "tutorial"
	host.allowEnd = true
	host.allowScroll = len(st.Scrolls) > 0
	host.headerFn = func(h *sandboxHost) string { return "操作预览\n玩家操作框与预览箭头对比度" }
	host.leftHeader = "操作预览\n对比度"
	sc := &tutorialScene{
		g: g, level: 1, title: "操作预览", state: "playing", hover: -1, sel: 0,
		onDone: func() {}, host: host,
	}
	sc.ctrl = newBattleController(g, host, false)
	g.SetScene(sc)
}

func qaCurrentState(g *Game) *core.BattleState {
	switch sc := g.scene.(type) {
	case *battleScene:
		if g.run != nil && g.run.Battle != nil {
			return &g.run.Battle.State
		}
	case *tutorialScene:
		if sc.host != nil {
			return sc.host.State()
		}
	case *dailyScene:
		if sc.host != nil {
			return sc.host.State()
		}
	}
	return nil
}

func qaClickCell(t *qaTour, g *Game, pos core.Pos) {
	st := qaCurrentState(g)
	if st == nil || !pos.Valid() {
		return
	}
	x, y := qaCell(pos.R, pos.C, st.Board[pos.R][pos.C])
	t.clickAt(x, y-4)
}

func qaStartFreshBattle(g *Game) {
	r, err := run.StartRun(g.save, run.FleetBalanced, 0, 24680)
	if err != nil {
		return
	}
	g.run, g.hasRun = r, true
	if err := r.ChooseNode(r.Choices()[0]); err != nil {
		return
	}
	g.persistRun()
	g.routeRun()
}

func qaStartBoss(g *Game, act int) {
	if g.run == nil {
		r, err := run.StartRun(g.save, run.FleetBalanced, 0, 24680)
		if err != nil {
			return
		}
		g.run, g.hasRun = r, true
	}
	r := g.run
	r.Act = act
	r.Cycle, r.Endless = 0, false
	r.Map = run.NewActMap(r.Seed, act, 0)
	bossID := r.Map.Layers[4][0]
	r.Position = bossID
	node, _ := r.Map.Node(bossID)
	bs, _, err := run.BuildEncounterBattle(r, node)
	if err != nil {
		return
	}
	r.Battle = bs
	r.Phase = run.PhaseBattle
	r.Hull = max(3, r.Hull)
	r.Battle.State.Hull = r.Hull
	r.Battle.State.Scrolls = []core.ScrollID{core.ScrollRaise, core.ScrollQuake}
	g.SetScene(newBattleScene(g))
}
