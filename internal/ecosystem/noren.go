package ecosystem

import (
	"fmt"
	"math"
	"strings"
)

// DefaultEarWidth is VibeNotch's live-activity ear width in points
// (NotchMode.defaultEarWidth in Geometry.swift).
const DefaultEarWidth = 60.0

// VibeNotch's defaults when the config doesn't say (NorenProbe.run):
// noren's own notch-margin default, and a guess at the gap between islands.
const (
	defaultNotchMargin = 80.0
	defaultSpacing     = 4.0
)

// EarWidth is the ear width VibeNotch draws beside a noren bar: one gap
// (at least 6 pt) short of noren's notch-margin, kept within 48–96 pt by
// NorenProbe, then never wider than the default (NotchController).
func EarWidth(margin, spacing float64) float64 {
	ear := math.Max(48, math.Min(96, margin-math.Max(spacing, 6)))
	return math.Min(ear, DefaultEarWidth)
}

// FullEarMargin is the smallest notch-margin that leaves room for full-width
// ears plus one gap.
func FullEarMargin(spacing float64) float64 {
	return DefaultEarWidth + math.Max(spacing, 6)
}

// Bar is one bar object of a loaded config.
type Bar struct {
	// Index is the bar's position in the config (0 for a single object).
	Index int
	// Label is how to name it to a person: its id or name, else "bar N".
	Label string
	Raw   map[string]any
}

// Bars lists a config's bar objects.
func (c *Config) Bars() []Bar {
	var raw []map[string]any
	switch v := c.Value.(type) {
	case map[string]any:
		raw = []map[string]any{v}
	case []any:
		for _, x := range v {
			if m, ok := x.(map[string]any); ok {
				raw = append(raw, m)
			}
		}
	}
	out := make([]Bar, len(raw))
	for i, m := range raw {
		out[i] = Bar{Index: i, Label: barID(m), Raw: m}
		if out[i].Label == "" {
			out[i].Label = fmt.Sprintf("bar %d", i+1)
		}
	}
	return out
}

// barID is the id noren gives a bar: `id`, else `name`.
func barID(m map[string]any) string {
	for _, k := range []string{"id", "name"} {
		if s, ok := m[k].(string); ok && s != "" {
			return s
		}
	}
	return ""
}

// Number reads a numeric option, and whether it was set.
func (b Bar) Number(key string) (float64, bool) {
	n, ok := b.Raw[key].(float64)
	return n, ok
}

// NotchMargin and Spacing are the bar's values, or VibeNotch's defaults.
func (b Bar) NotchMargin() float64 {
	if n, ok := b.Number("notch-margin"); ok {
		return math.Max(n, 0)
	}
	return defaultNotchMargin
}

func (b Bar) Spacing() float64 {
	if n, ok := b.Number("spacing"); ok {
		return n
	}
	return defaultSpacing
}

// OnDisplay reports whether the bar's `output` accepts a display, with
// waybar's rules: in a list, `!name` excludes and stops, `name` includes,
// and an entry starting with `*` includes everything not excluded before it;
// no `output` means every display.
func (b Bar) OnDisplay(display string, getenv func(string) string) bool {
	match := func(p string) bool {
		if strings.HasPrefix(p, "$") && getenv != nil {
			if v := getenv(p[1:]); v != "" {
				return v == display
			}
		}
		return p == display
	}
	switch out := b.Raw["output"].(type) {
	case []any:
		for _, e := range out {
			s, ok := e.(string)
			if !ok {
				continue
			}
			if ex, neg := strings.CutPrefix(s, "!"); neg {
				if match(ex) {
					return false
				}
				continue
			}
			if match(s) || strings.HasPrefix(s, "*") {
				return true
			}
		}
		return false
	case string:
		if out == "" {
			return true
		}
		if ex, neg := strings.CutPrefix(out, "!"); neg {
			return !match(ex)
		}
		return match(out)
	}
	return true
}

// outputNames lists the display names a bar's `output` mentions.
func (b Bar) outputNames() []string {
	var names []string
	add := func(s string) {
		s = strings.TrimPrefix(s, "!")
		if s != "" && !strings.HasPrefix(s, "*") && !strings.HasPrefix(s, "$") {
			names = append(names, s)
		}
	}
	switch out := b.Raw["output"].(type) {
	case string:
		add(out)
	case []any:
		for _, e := range out {
			if s, ok := e.(string); ok {
				add(s)
			}
		}
	}
	return names
}

// BuiltinBar picks the bar noren puts on the Mac's own screen. With noren
// running, state names that screen and the bar's id; without it, the screen
// name is guessed from the config's `output`s. nil when no bar goes there.
func (c *Config) BuiltinBar(state *NorenState, env Env) *Bar {
	bars := c.Bars()
	isBuiltin := env.IsBuiltinDisplay
	if isBuiltin == nil {
		isBuiltin = LooksBuiltin
	}
	display := ""
	if state != nil {
		for _, sb := range state.Bars {
			if !isBuiltin(sb.Display) {
				continue
			}
			display = sb.Display
			for i := range bars {
				if bars[i].Label == sb.ID {
					return &bars[i]
				}
			}
		}
	}
	if display == "" {
		for _, b := range bars {
			for _, n := range b.outputNames() {
				if display == "" && isBuiltin(n) {
					display = n
				}
			}
		}
	}
	if display == "" {
		display = "Built-in Retina Display"
	}
	for i := range bars {
		if bars[i].OnDisplay(display, env.Getenv) {
			return &bars[i]
		}
	}
	return nil
}

// ModuleName is the noren module vibe-rpc's README suggests.
const ModuleName = "custom/vibe-rpc"

// ModuleSnippet is the README's "noren module" config, for `doctor --fix` to
// print: doctor never edits the user's config.
const ModuleSnippet = `// ~/.config/noren/config.jsonc
"modules-right": ["custom/vibe-rpc", "clock"],
"custom/vibe-rpc": {
  "exec": "vibe-rpc statusline --format waybar --watch",
  "return-type": "json",
  "on-click": "vibe-rpc serve"
}`

// ModuleUse is how one bar uses the vibe-rpc module.
type ModuleUse struct {
	Bar string
	// Placed: the module is in the bar's modules-left/center/right, directly
	// or inside a group.
	Placed bool
	// Defined: the bar has a "custom/vibe-rpc" object.
	Defined bool
	Exec    string
	// Watch: exec streams with --watch instead of being re-run on an interval.
	Watch bool
	// JSON: "return-type" is "json", without which the bar shows raw JSON.
	JSON bool
}

// VibeModules reports, for each bar that mentions it, how the vibe-rpc
// module is set up. Names like "custom/vibe-rpc#2" count too.
func (c *Config) VibeModules() []ModuleUse {
	var out []ModuleUse
	for _, b := range c.Bars() {
		u := ModuleUse{Bar: b.Label}
		for _, name := range placedModules(b.Raw) {
			if isVibeModule(name) {
				u.Placed = true
			}
		}
		for k, v := range b.Raw {
			def, ok := v.(map[string]any)
			if !ok || !isVibeModule(k) {
				continue
			}
			u.Defined = true
			if s, ok := def["exec"].(string); ok {
				u.Exec = s
				u.Watch = strings.Contains(s, "--watch")
			}
			u.JSON = def["return-type"] == "json"
		}
		if u.Placed || u.Defined {
			out = append(out, u)
		}
	}
	return out
}

func isVibeModule(name string) bool {
	return name == ModuleName || strings.HasPrefix(name, ModuleName+"#")
}

// placedModules lists every module a bar shows, following group/* modules'
// own "modules" lists.
func placedModules(bar map[string]any) []string {
	var out []string
	seen := map[string]bool{}
	var walk func(list any, depth int)
	walk = func(list any, depth int) {
		items, _ := list.([]any)
		for _, it := range items {
			name, ok := it.(string)
			if !ok || seen[name] {
				continue
			}
			seen[name] = true
			out = append(out, name)
			if strings.HasPrefix(name, "group/") && depth < 8 {
				if g, ok := bar[name].(map[string]any); ok {
					walk(g["modules"], depth+1)
				}
			}
		}
	}
	for _, k := range []string{"modules-left", "modules-center", "modules-right"} {
		walk(bar[k], 0)
	}
	return out
}
