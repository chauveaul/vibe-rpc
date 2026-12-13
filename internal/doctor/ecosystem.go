package doctor

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/chauveaul/vibe-rpc/internal/config"
	"github.com/chauveaul/vibe-rpc/internal/ecosystem"
)

// The Ecosystem section: makiwm and noren, as VibeNotch uses them on macOS.
// Both are optional, so a missing one is never a failure; the section only
// appears when at least one of them is installed.

const ecoSection = "Ecosystem"

// present reports whether a program is set up: its socket exists or it is
// installed.
func present(env ecosystem.Env, name, sock string) bool {
	if _, err := os.Stat(sock); err == nil {
		return true
	}
	return env.Installed != nil && env.Installed(name)
}

func ecosystemChecks(env ecosystem.Env, cfg config.Config) []Check {
	maki := present(env, "makiwm", env.MakiSocket)
	noren := present(env, "noren", env.NorenSocket)
	if !maki && !noren {
		return nil
	}
	var checks []Check
	if maki {
		checks = append(checks, makiChecks(env)...)
	}
	if noren {
		checks = append(checks, norenChecks(env, cfg)...)
	}
	for i := range checks {
		checks[i].Section = ecoSection
	}
	return checks
}

func makiChecks(env ecosystem.Env) []Check {
	version, err := ecosystem.MakiVersion(env.MakiSocket, env.Timeout)
	switch {
	case errors.Is(err, ecosystem.ErrNoSocket):
		return []Check{{
			Name:   "makiwm",
			Status: Info,
			Detail: fmt.Sprintf("installed but not running (no socket at %s)", env.MakiSocket),
		}}
	case err != nil:
		return []Check{{
			Name:   "makiwm",
			Status: Warn,
			Detail: fmt.Sprintf("socket at %s doesn't answer: %v", env.MakiSocket, err),
			Fix:    "Restart makiwm; a socket left behind by a crash answers nothing",
		}}
	}
	checks := []Check{{
		Name:   "makiwm",
		Status: OK,
		Detail: fmt.Sprintf("v%s on %s", version, env.MakiSocket),
	}, makiStreamCheck(env)}
	return checks
}

// makiStreamCheck tells whether VibeNotch follows makiwm's event stream,
// which it needs to focus an agent's window from an alert and mark it urgent.
func makiStreamCheck(env ecosystem.Env) Check {
	c := Check{Name: "VibeNotch ↔ makiwm"}
	if env.VibeNotchRunning == nil || !env.VibeNotchRunning() {
		c.Status, c.Detail = Info, "VibeNotch isn't running"
		return c
	}
	if env.UnixSockets == nil {
		c.Status, c.Detail = Info, "can't tell whether VibeNotch follows makiwm's event stream"
		return c
	}
	out, err := env.UnixSockets()
	if err != nil && len(out) == 0 {
		c.Status, c.Detail = Info, fmt.Sprintf("can't tell whether VibeNotch follows makiwm's event stream (lsof: %v)", err)
		return c
	}
	if ecosystem.StreamConnected(out, env.MakiSocket) {
		c.Status, c.Detail = OK, "event stream connected (alerts can focus the agent's window)"
		return c
	}
	c.Status = Warn
	c.Detail = "VibeNotch runs but isn't connected to makiwm's event stream"
	c.Fix = "VibeNotch retries every 3 s; if this stays, check MAKIWM_SOCKET is the same for both, or restart it (`vibe-rpc notch off && vibe-rpc notch`)"
	return c
}

func norenChecks(env ecosystem.Env, cfg config.Config) []Check {
	var checks []Check
	state, err := ecosystem.GetNorenState(env.NorenSocket, env.Timeout)
	switch {
	case errors.Is(err, ecosystem.ErrNoSocket):
		state = nil
		checks = append(checks, Check{
			Name:   "noren",
			Status: Info,
			Detail: fmt.Sprintf("not running (no socket at %s); checking its files instead", env.NorenSocket),
		})
	case err != nil:
		state = nil
		checks = append(checks, Check{
			Name:   "noren",
			Status: Warn,
			Detail: fmt.Sprintf("socket at %s doesn't answer: %v", env.NorenSocket, err),
			Fix:    "Restart noren; a socket left behind by a crash answers nothing",
		})
	case state.Error != "":
		checks = append(checks, Check{
			Name:   "noren",
			Status: Warn,
			Detail: fmt.Sprintf("v%s reports: %s", state.Version, state.Error),
			Fix:    "Fix the config or style, then `noren msg reload`",
		})
	default:
		checks = append(checks, Check{
			Name:   "noren",
			Status: OK,
			Detail: fmt.Sprintf("v%s on %s", state.Version, env.NorenSocket),
		})
	}

	path := ecosystem.FindConfig(env)
	if state != nil {
		path = state.Config
	}
	if path == "" {
		checks = append(checks, Check{
			Name:   "noren config",
			Status: Info,
			Detail: "no config file found",
		})
	} else if conf, err := ecosystem.LoadConfig(path, env); err != nil {
		checks = append(checks, Check{
			Name:   "noren config",
			Status: Fail,
			Detail: err.Error(),
			Fix:    "noren can't load this file; `noren validate` explains more",
		})
	} else {
		if len(conf.Warnings) > 0 {
			checks = append(checks, Check{
				Name:   "noren config",
				Status: Warn,
				Detail: fmt.Sprintf("%s: %s", path, summarize(conf.Warnings)),
			})
		} else {
			checks = append(checks, Check{
				Name:   "noren config",
				Status: OK,
				Detail: fmt.Sprintf("%s (%d file(s))", path, len(conf.Files)),
			})
		}
		checks = append(checks, notchMarginCheck(conf, state, env), moduleCheck(conf, state))
	}

	return append(checks, themeCheck(env, state, cfg))
}

// notchMarginCheck tells whether the bar on the notched screen leaves room
// for VibeNotch's ears: VibeNotch narrows them to end one gap before noren's
// islands (at least 48 pt), and draws them no wider than 60 pt.
func notchMarginCheck(conf *ecosystem.Config, state *ecosystem.NorenState, env ecosystem.Env) Check {
	c := Check{Name: "noren notch-margin"}
	bar := conf.BuiltinBar(state, env)
	if bar == nil {
		c.Status, c.Detail = Info, "no bar on the built-in display"
		return c
	}
	if mode, _ := bar.Raw["notch"].(string); mode == "ignore" {
		c.Status = Warn
		c.Detail = fmt.Sprintf("bar %q has \"notch\": \"ignore\", so its modules can run under VibeNotch's ears", bar.Label)
		c.Fix = `Remove "notch": "ignore" (the default, "split", keeps modules clear of the notch)`
		return c
	}
	margin, spacing := bar.NotchMargin(), bar.Spacing()
	gap := max(spacing, 6)
	need := ecosystem.FullEarMargin(spacing)
	ear := ecosystem.EarWidth(margin, spacing)
	marginText := fmt.Sprintf("%g", margin)
	if _, set := bar.Number("notch-margin"); !set {
		marginText += " (noren's default)"
	}
	switch {
	case margin >= need:
		c.Status = OK
		c.Detail = fmt.Sprintf("bar %q: notch-margin %s fits %g pt ears with %s %g pt gap", bar.Label, marginText, ecosystem.DefaultEarWidth, article(gap), gap)
	case margin-gap >= 48:
		c.Status = Warn
		c.Detail = fmt.Sprintf("bar %q: notch-margin %s is under %g pt ears + %g pt gap, so VibeNotch narrows its ears to %g pt", bar.Label, marginText, ecosystem.DefaultEarWidth, gap, ear)
		c.Fix = fmt.Sprintf("Set \"notch-margin\": %g or more on bar %q", need, bar.Label)
	default:
		c.Status = Warn
		c.Detail = fmt.Sprintf("bar %q: notch-margin %s is too small: VibeNotch's ears (at least 48 pt) overlap noren's islands", bar.Label, marginText)
		c.Fix = fmt.Sprintf("Set \"notch-margin\": %g or more on bar %q", need, bar.Label)
	}
	if state != nil {
		for _, sb := range state.Bars {
			if sb.ID == bar.Label && !sb.IsVisible() {
				c.Detail += " (the bar is hidden right now, so VibeNotch uses its default ears)"
			}
		}
	}
	return c
}

// moduleCheck looks for the custom/vibe-rpc module from vibe-rpc's README
// and whether it streams with --watch.
func moduleCheck(conf *ecosystem.Config, state *ecosystem.NorenState) Check {
	c := Check{Name: "noren module"}
	uses := conf.VibeModules()
	if len(uses) == 0 {
		c.Status = Info
		c.Detail = ecosystem.ModuleName + " isn't configured (optional: shows agent status in the bar)"
		c.Fix = "Run `vibe-rpc doctor --fix` to print the module config to paste"
		return c
	}
	var problems, bars []string
	for _, u := range uses {
		switch {
		case !u.Defined:
			problems = append(problems, fmt.Sprintf("bar %q lists it but has no %q settings", u.Bar, ecosystem.ModuleName))
			continue
		case !u.Placed:
			problems = append(problems, fmt.Sprintf("bar %q defines it but no modules-left/center/right lists it", u.Bar))
		}
		switch {
		case u.Exec == "":
			problems = append(problems, fmt.Sprintf("bar %q: no \"exec\"", u.Bar))
		case !strings.Contains(u.Exec, "statusline"):
			problems = append(problems, fmt.Sprintf("bar %q: exec %q doesn't run `vibe-rpc statusline`", u.Bar, u.Exec))
		case !u.Watch:
			problems = append(problems, fmt.Sprintf("bar %q: exec has no --watch, so it only updates on its interval", u.Bar))
		}
		if !u.JSON {
			problems = append(problems, fmt.Sprintf("bar %q: \"return-type\" isn't \"json\", so the bar shows raw JSON", u.Bar))
		}
		if u.Placed {
			bars = append(bars, u.Bar)
		}
	}
	if len(problems) > 0 {
		c.Status = Warn
		c.Detail = summarize(problems)
		c.Fix = "Run `vibe-rpc doctor --fix` to print the module config from the README"
		return c
	}
	c.Status = OK
	c.Detail = fmt.Sprintf("%s on bar %s, streaming with --watch", ecosystem.ModuleName, strings.Join(quoteAll(bars), ", "))
	if state != nil && !runningModule(state) {
		c.Status = Warn
		c.Detail += ", but noren hasn't loaded it"
		c.Fix = "Run `noren msg reload`"
	}
	return c
}

func runningModule(state *ecosystem.NorenState) bool {
	for _, m := range state.Modules {
		if m.Name == ecosystem.ModuleName || strings.HasPrefix(m.Name, ecosystem.ModuleName+"#") {
			return true
		}
	}
	return false
}

// themeCheck names the style sheet VibeNotch takes its palette from and what
// in it VibeNotch can't read.
func themeCheck(env ecosystem.Env, state *ecosystem.NorenState, cfg config.Config) Check {
	c := Check{Name: "Notch theme"}
	if cfg.Notch.ThemeName() == "mono" {
		c.Status, c.Detail = Info, "mono (notch.theme), so VibeNotch ignores noren's style sheet"
		return c
	}
	src := ecosystem.FindStyle(state, env.Home)
	if src.Path == "" {
		c.Status = Info
		if src.From == "noren" {
			c.Detail = "noren reports no style sheet, so VibeNotch uses mono"
		} else {
			c.Detail = "no noren or waybar style.css, so VibeNotch uses mono"
		}
		return c
	}
	pal, err := ecosystem.ParsePalette(src.Path)
	if err != nil {
		c.Status = Warn
		c.Detail = fmt.Sprintf("can't read %s (%v), so VibeNotch uses mono", src.Path, err)
		return c
	}
	if len(pal.Problems) > 0 {
		c.Status = Warn
		c.Detail = fmt.Sprintf("%s: %s", src.Path, summarize(pal.Problems))
		if !pal.Usable() {
			c.Fix = "Add `@define-color fg #…;` to the style sheet"
		}
		return c
	}
	c.Status = OK
	imports := ""
	if n := len(pal.Files) - 1; n > 0 {
		imports = fmt.Sprintf(", %d @import(s)", n)
	}
	c.Detail = fmt.Sprintf("palette from %s (%d colors%s, foreground %s)", src.Path, pal.Colors, imports, pal.Foreground)
	return c
}

// ecosystemFixes are what `doctor --fix` does for makiwm and noren: it only
// prints the noren module config, because editing someone's bar config (with
// comments, includes and their own layout) is theirs to do.
func ecosystemFixes(env ecosystem.Env) []string {
	if !present(env, "noren", env.NorenSocket) {
		return nil
	}
	path := ecosystem.FindConfig(env)
	var state *ecosystem.NorenState
	if s, err := ecosystem.GetNorenState(env.NorenSocket, env.Timeout); err == nil {
		state = s
		path = s.Config
	}
	if path != "" {
		conf, err := ecosystem.LoadConfig(path, env)
		if err != nil {
			return nil // a config that doesn't load needs fixing first; Run says why
		}
		if c := moduleCheck(conf, state); c.Status == OK {
			return nil
		}
	}
	where := path
	if where == "" {
		where = "~/.config/noren/config.jsonc"
	}
	lines := strings.Split(ecosystem.ModuleSnippet, "\n")
	return []string{fmt.Sprintf("noren: add the vibe-rpc module to %s (doctor doesn't edit it for you):\n      %s",
		where, strings.Join(lines, "\n      "))}
}

// summarize joins the first few messages and counts the rest.
func summarize(msgs []string) string {
	const show = 3
	if len(msgs) <= show {
		return strings.Join(msgs, "; ")
	}
	return fmt.Sprintf("%s; and %d more", strings.Join(msgs[:show], "; "), len(msgs)-show)
}

func quoteAll(ss []string) []string {
	out := make([]string, len(ss))
	for i, s := range ss {
		out[i] = fmt.Sprintf("%q", s)
	}
	return out
}

// article picks "a" or "an" for a number read aloud ("an 8 pt gap", "an 11 pt gap").
func article(n float64) string {
	s := fmt.Sprintf("%g", n)
	if strings.HasPrefix(s, "8") || s == "11" || s == "18" || strings.HasPrefix(s, "11.") || strings.HasPrefix(s, "18.") {
		return "an"
	}
	return "a"
}
