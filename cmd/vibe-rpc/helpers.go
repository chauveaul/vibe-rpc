package main

import (
	"io"
	"os"
	"os/exec"
	"runtime"
	"time"

	"github.com/chauveaul/vibe-rpc/internal/config"
	"github.com/chauveaul/vibe-rpc/internal/format"
	"github.com/chauveaul/vibe-rpc/internal/presence"
	"github.com/chauveaul/vibe-rpc/internal/proc"
	"github.com/chauveaul/vibe-rpc/internal/scanner"
	"github.com/chauveaul/vibe-rpc/internal/state"
)

// Helpers shared by several commands.

// openBrowser opens u shortly after the server starts listening.
func openBrowser(u string) {
	go func() {
		time.Sleep(250 * time.Millisecond)
		openBrowserNow(u)
	}()
}

// openBrowserNow opens u and waits for the opener, for callers that exit
// right after (a background openBrowser would die with the process).
func openBrowserNow(u string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", u) //nolint:gosec // G204: u is the 127.0.0.1 dashboard URL built in cmd_serve.go
	case "windows":
		cmd = exec.Command("cmd", "/c", "start", u) //nolint:gosec // G204: u is the 127.0.0.1 dashboard URL built in cmd_serve.go
	default:
		cmd = exec.Command("xdg-open", u) //nolint:gosec // G204: u is the 127.0.0.1 dashboard URL built in cmd_serve.go
	}
	_ = cmd.Run()
}

func loadAggOrScan() *scanner.Aggregate {
	if agg := scanner.ReadAggregate(); agg != nil {
		return agg
	}
	return scanner.Scan(scanner.ScanOptions{}).Aggregate
}

func resolveLiveState() (config.Config, *scanner.Aggregate, state.SessionState) {
	cfg := config.Load()
	agg := loadAggOrScan()
	if agg == nil {
		agg = &scanner.Aggregate{}
	}
	sessions := state.ListSessions(presence.DiscordListOptions(cfg))
	idleMs := int64(cfg.IdleThresholdSec) * 1000
	if idleMs <= 0 {
		idleMs = 60_000
	}
	now := time.Now().UnixMilli()
	picked := presence.PickActiveSession(sessions, "", now, idleMs)
	var st state.SessionState
	if picked.State != nil {
		st = *picked.State
	} else {
		st = state.Read("")
	}
	var agyProc, claudeProc *bool
	if cfg.IsProcessDetection() {
		ag := proc.Detect(cfg.Sources.WantAntigravity(), cfg.Sources.WantClaude())
		agyProc, claudeProc = ag.Antigravity, ag.Claude
		st.AgentProcessAlive = ag.Any
	}
	presence.ApplyActiveOverlay(&st, sessions, nil, agyProc, claudeProc, cfg, now)
	st = format.ApplyIdle(st, cfg)
	st = format.ApplyShipped(st, cfg)
	st = format.ApplyTrigger(st, cfg)
	if presence.IsDualWorking(st) {
		st.Status = "dual"
	}
	return cfg, agg, st
}

// readPipedStdin reads stdin only when it's a pipe/file (never a terminal),
// giving up after timeout so a caller that leaves stdin open can't hang us.
func readPipedStdin(timeout time.Duration, limit int64) []byte {
	fi, err := os.Stdin.Stat()
	if err != nil || fi.Mode()&os.ModeCharDevice != 0 {
		return nil
	}
	ch := make(chan []byte, 1)
	go func() {
		b, _ := io.ReadAll(io.LimitReader(os.Stdin, limit))
		ch <- b
	}()
	select {
	case b := <-ch:
		return b
	case <-time.After(timeout):
		return nil
	}
}
