package ecosystem

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// noren's config is waybar's: JSON with `//` and `/* */` comments, trailing
// commas, and `include`s. This mirrors noren-config's jsonc.rs and load.rs
// closely enough to find the same keys noren does and to report a syntax
// error at the same line and column.

// SyntaxError is a config parse error with a 1-based position.
type SyntaxError struct {
	Line, Column int
	Message      string
}

func (e *SyntaxError) Error() string { return fmt.Sprintf("%d:%d: %s", e.Line, e.Column, e.Message) }

// stripJSONC blanks out comments (keeping newlines, so positions still match
// the file) and trailing commas before a closing bracket.
func stripJSONC(src []byte) []byte {
	out := make([]byte, 0, len(src))
	pending := -1 // index in out of a comma only blanks have followed
	for i := 0; i < len(src); {
		c := src[i]
		switch {
		case c == '"':
			pending = -1
			out = append(out, c)
			i++
			for i < len(src) {
				out = append(out, src[i])
				if src[i] == '\\' && i+1 < len(src) {
					out = append(out, src[i+1])
					i += 2
					continue
				}
				i++
				if src[i-1] == '"' {
					break
				}
			}
		case c == '/' && i+1 < len(src) && src[i+1] == '/':
			for i < len(src) && src[i] != '\n' {
				out = append(out, ' ')
				i++
			}
		case c == '/' && i+1 < len(src) && src[i+1] == '*':
			out = append(out, ' ', ' ')
			i += 2
			for i < len(src) && !(src[i] == '*' && i+1 < len(src) && src[i+1] == '/') {
				if src[i] == '\n' {
					out = append(out, '\n')
				} else {
					out = append(out, ' ')
				}
				i++
			}
			if i < len(src) {
				out = append(out, ' ', ' ')
				i += 2
			}
		case c == ',':
			pending = len(out)
			out = append(out, c)
			i++
		case c == '}' || c == ']':
			if pending >= 0 {
				out[pending] = ' '
				pending = -1
			}
			out = append(out, c)
			i++
		case c == ' ' || c == '\t' || c == '\r' || c == '\n':
			out = append(out, c)
			i++
		default:
			pending = -1
			out = append(out, c)
			i++
		}
	}
	return out
}

// ParseJSONC parses one JSONC value. trailing reports text after it, which
// noren ignores with a warning.
func ParseJSONC(src []byte) (v any, trailing bool, err error) {
	clean := stripJSONC(src)
	dec := json.NewDecoder(bytes.NewReader(clean))
	if err := dec.Decode(&v); err != nil {
		return nil, false, positioned(clean, err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		trailing = true
	}
	return v, trailing, nil
}

// positioned turns a decoder error into a line and column in the text.
func positioned(src []byte, err error) error {
	var off int64 = -1
	var se *json.SyntaxError
	var te *json.UnmarshalTypeError
	switch {
	case errors.As(err, &se):
		off = se.Offset
	case errors.As(err, &te):
		off = te.Offset
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		off = int64(len(src))
		err = errors.New("unexpected end of file")
	}
	if off < 0 {
		return &SyntaxError{Line: 1, Column: 1, Message: err.Error()}
	}
	if off > int64(len(src)) {
		off = int64(len(src))
	}
	// The decoder's offset is just past the bad byte.
	if off > 0 && off <= int64(len(src)) {
		off--
	}
	line := 1 + bytes.Count(src[:off], []byte("\n"))
	col := int(off) - bytes.LastIndexByte(src[:off], '\n')
	msg := strings.TrimPrefix(err.Error(), "json: ")
	return &SyntaxError{Line: line, Column: col, Message: msg}
}

// Config is a loaded noren config with its includes merged in.
type Config struct {
	Path string
	// Value is one bar (an object) or several (an array of objects).
	Value any
	// Files is every file read, the main one first.
	Files []string
	// Warnings are problems that didn't stop loading: a broken or missing
	// include, text after the config, an include cycle.
	Warnings []string
}

// LoadError is the main config file failing to read or parse.
type LoadError struct {
	Path string
	Err  error
}

func (e *LoadError) Error() string {
	var se *SyntaxError
	if errors.As(e.Err, &se) {
		return fmt.Sprintf("%s:%s", e.Path, se.Error())
	}
	return fmt.Sprintf("%s: %v", e.Path, e.Err)
}

func (e *LoadError) Unwrap() error { return e.Err }

// LoadConfig reads a config and resolves its includes as noren does: an
// `include` (a path or a list) on the top-level object or on each bar of an
// array; paths expand `~`, `$VAR` and globs relative to the including file;
// the including object wins, earlier includes win over later ones, and
// objects present on both sides merge.
func LoadConfig(path string, env Env) (*Config, error) {
	l := &loader{env: env}
	v, err := l.file(path, 0)
	if err != nil {
		return nil, err
	}
	return &Config{Path: path, Value: v, Files: l.files, Warnings: l.warnings}, nil
}

type loader struct {
	env      Env
	files    []string
	warnings []string
	stack    []string
}

func (l *loader) file(path string, depth int) (any, error) {
	if depth > 100 {
		return nil, &LoadError{Path: path, Err: errors.New("includes nested too deep (a cycle?)")}
	}
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, &LoadError{Path: path, Err: err}
	}
	if !contains(l.files, path) {
		l.files = append(l.files, path)
	}
	v, trailing, err := ParseJSONC(src)
	if err != nil {
		return nil, &LoadError{Path: path, Err: err}
	}
	if trailing {
		l.warnings = append(l.warnings, path+": ignoring text after the config value")
	}
	canon := canonical(path)
	l.stack = append(l.stack, canon)
	base := filepath.Dir(path)
	switch x := v.(type) {
	case []any:
		for _, bar := range x {
			if m, ok := bar.(map[string]any); ok {
				l.includes(m, base, depth)
			}
		}
	case map[string]any:
		l.includes(x, base, depth)
	}
	l.stack = l.stack[:len(l.stack)-1]
	return v, nil
}

func (l *loader) includes(obj map[string]any, base string, depth int) {
	var list []string
	switch inc := obj["include"].(type) {
	case nil:
		return
	case string:
		list = []string{inc}
	case []any:
		for _, e := range inc {
			if s, ok := e.(string); ok {
				list = append(list, s)
			} else {
				l.warnings = append(l.warnings, fmt.Sprintf("`include` entries must be strings, not %v", e))
			}
		}
	default:
		l.warnings = append(l.warnings, fmt.Sprintf("`include` must be a string or an array, not %v", inc))
		return
	}
	for _, entry := range list {
		paths := l.expandPath(entry, base)
		if len(paths) == 0 {
			l.warnings = append(l.warnings, fmt.Sprintf("include %q matches no file", entry))
		}
		for _, p := range paths {
			if contains(l.stack, canonical(p)) {
				l.warnings = append(l.warnings, fmt.Sprintf("include cycle: %s includes itself; skipping", p))
				continue
			}
			included, err := l.file(p, depth+1)
			if err != nil {
				l.warnings = append(l.warnings, "include skipped: "+err.Error())
				continue
			}
			if m, ok := included.(map[string]any); ok {
				mergeObjects(obj, m)
			} else {
				l.warnings = append(l.warnings, p+": can't merge a non-object into a bar object; skipping")
			}
		}
	}
}

// mergeObjects copies keys missing from into, recursing into objects present
// on both sides (waybar's mergeConfig).
func mergeObjects(into, from map[string]any) {
	for k, v := range from {
		cur, ok := into[k]
		if !ok {
			into[k] = v
			continue
		}
		a, aok := cur.(map[string]any)
		b, bok := v.(map[string]any)
		if aok && bok {
			mergeObjects(a, b)
		}
	}
}

// expandPath expands `~`, `$VAR` / `${VAR}`, a relative path against base,
// and glob patterns (sorted). A path without glob characters is returned
// whether or not it exists.
func (l *loader) expandPath(s, base string) []string {
	p := l.expandVars(s)
	if !filepath.IsAbs(p) {
		p = filepath.Join(base, p)
	}
	if !strings.ContainsAny(p, "*?[") {
		return []string{p}
	}
	m, err := filepath.Glob(p)
	if err != nil {
		return []string{p}
	}
	sort.Strings(m)
	return m
}

func (l *loader) expandVars(s string) string {
	var b strings.Builder
	rest := s
	if s == "~" || strings.HasPrefix(s, "~/") {
		b.WriteString(l.env.Home)
		rest = s[1:]
	}
	isName := func(c byte, first bool) bool {
		return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (!first && c >= '0' && c <= '9')
	}
	for i := 0; i < len(rest); i++ {
		c := rest[i]
		switch {
		case c == '\\' && i+1 < len(rest) && rest[i+1] == '$':
			b.WriteByte('$')
			i++
		case c == '$' && i+1 < len(rest) && rest[i+1] == '{':
			end := strings.IndexByte(rest[i+2:], '}')
			if end < 0 {
				b.WriteString(l.getenv(rest[i+2:]))
				i = len(rest)
			} else {
				b.WriteString(l.getenv(rest[i+2 : i+2+end]))
				i += 2 + end
			}
		case c == '$' && i+1 < len(rest) && isName(rest[i+1], true):
			j := i + 1
			for j < len(rest) && isName(rest[j], false) {
				j++
			}
			b.WriteString(l.getenv(rest[i+1 : j]))
			i = j - 1
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

func (l *loader) getenv(name string) string {
	if name == "HOME" {
		return l.env.Home
	}
	if l.env.Getenv == nil {
		return ""
	}
	return l.env.Getenv(name)
}

// FindConfig is the config file noren would load when it isn't running to
// say: $NOREN_CONFIG, else the first `config` or `config.jsonc` under
// noren/ then waybar/ in each base folder. "" when there is none.
func FindConfig(env Env) string {
	if env.Getenv != nil {
		if p := env.Getenv("NOREN_CONFIG"); p != "" {
			return p
		}
	}
	for _, base := range env.ConfigBases {
		for _, app := range []string{"noren", "waybar"} {
			for _, name := range []string{"config", "config.jsonc"} {
				p := filepath.Join(base, app, name)
				if st, err := os.Stat(p); err == nil && !st.IsDir() {
					return p
				}
			}
		}
	}
	return ""
}

func canonical(p string) string {
	if c, err := filepath.EvalSymlinks(p); err == nil {
		if abs, err := filepath.Abs(c); err == nil {
			return abs
		}
		return c
	}
	return p
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
