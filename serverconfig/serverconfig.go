// Package serverconfig parses and writes YAML server link/options configs.
package serverconfig

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// Direction is a screen edge.
type Direction int

const (
	Left Direction = iota
	Right
	Top
	Bottom
)

// Name returns the side spelling.
func (d Direction) Name() string { return [...]string{"left", "right", "up", "down"}[d] }

// ParseDirection parses a side spelling.
func ParseDirection(s string) (Direction, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "left":
		return Left, true
	case "right":
		return Right, true
	case "up", "top":
		return Top, true
	case "down", "bottom":
		return Bottom, true
	}
	return Left, false
}

// Interval is a normalized edge interval.
type Interval struct{ Start, End float64 }

// Link connects one interval of a source edge to an interval of a target edge.
type Link struct {
	Computer string
	Side     Direction
	Src      Interval
	Dst      Interval
	Target   string
}

// Hotkey describes one input-filter rule.
type Hotkey struct {
	Condition string
	Actions   []string
	Release   []string
	// Enabled is optional; nil means enabled.
	Enabled *bool
}

// IsEnabled reports whether the rule participates in matching.
func (h Hotkey) IsEnabled() bool { return h.Enabled == nil || *h.Enabled }

// Config is a complete server configuration.
type Config struct {
	Computers  map[string]bool
	Aliases    map[string]string
	Links      []Link
	Options    []string
	Hotkeys    []Hotkey
	GlobalOpts map[string]string
}

// New returns an empty config.
func New() *Config {
	return &Config{Computers: map[string]bool{}, Aliases: map[string]string{}, GlobalOpts: map[string]string{}}
}

// AddComputer adds a canonical computer name.
func (c *Config) AddComputer(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	if !ValidName(name) {
		return fmt.Errorf("invalid computer name %q", name)
	}
	if c.Computers[name] {
		return fmt.Errorf("duplicate computer name %q", name)
	}
	c.Computers[name] = true
	return nil
}

// AddAlias maps an alias to a canonical name.
func (c *Config) AddAlias(alias, canonical string) error {
	alias = strings.TrimSpace(alias)
	if !c.Computers[canonical] {
		return fmt.Errorf("unknown computer %q", canonical)
	}
	if _, ok := c.Aliases[alias]; ok {
		return fmt.Errorf("duplicate alias %q", alias)
	}
	c.Aliases[alias] = canonical
	return nil
}

// Resolve returns a canonical computer name for a name or alias.
func (c *Config) Resolve(name string) string {
	if c.Computers[name] {
		return name
	}
	return c.Aliases[name]
}

// IsComputer reports whether a name or alias is known.
func (c *Config) IsComputer(name string) bool { return c.Resolve(name) != "" }

// ValidName validates a host name.
func ValidName(name string) bool {
	if name == "" {
		return false
	}
	for _, part := range strings.Split(name, ".") {
		if part == "" {
			return false
		}
		for i, r := range part {
			ok := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || (r == '-' && i > 0 && i < len(part)-1)
			if !ok {
				return false
			}
		}
	}
	return true
}

// AddLink adds a link, rejecting overlapping source intervals on the same edge.
func (c *Config) AddLink(l Link) error {
	src := c.Resolve(l.Computer)
	dst := c.Resolve(l.Target)
	if src == "" {
		return fmt.Errorf("unknown computer %q", l.Computer)
	}
	if dst == "" {
		return fmt.Errorf("unknown computer %q", l.Target)
	}
	l.Computer, l.Target = src, dst
	if l.Src.Start < 0 {
		l.Src.Start = 0
	}
	if l.Src.End > 1 {
		l.Src.End = 1
	}
	if l.Dst.Start < 0 {
		l.Dst.Start = 0
	}
	if l.Dst.End > 1 {
		l.Dst.End = 1
	}
	for _, e := range c.Links {
		if e.Computer == src && e.Side == l.Side && overlaps(e.Src, l.Src) {
			return fmt.Errorf("overlapping range on %s %s", src, l.Side.Name())
		}
	}
	c.Links = append(c.Links, l)
	return nil
}

func overlaps(a, b Interval) bool { return a.Start < b.End && b.Start < a.End }

// Neighbor returns the linked computer and transformed position.
func (c *Config) Neighbor(src string, side Direction, position float64) (string, float64, bool) {
	src = c.Resolve(src)
	for _, l := range c.Links {
		if l.Computer != src || l.Side != side {
			continue
		}
		if position < l.Src.Start || position > l.Src.End {
			continue
		}
		t := 0.0
		if l.Src.End > l.Src.Start {
			t = (position - l.Src.Start) / (l.Src.End - l.Src.Start)
		}
		return l.Target, l.Dst.Start + t*(l.Dst.End-l.Dst.Start), true
	}
	return "", 0, false
}

type yamlConfig struct {
	Computers     []string          `yaml:"computers,omitempty"`
	Aliases       map[string]string `yaml:"aliases,omitempty"`
	Links         []yamlLink        `yaml:"links,omitempty"`
	Options       []string          `yaml:"options,omitempty"`
	GlobalOptions map[string]string `yaml:"globalOptions,omitempty"`
	Hotkeys       []yamlHotkey      `yaml:"hotkeys,omitempty"`
}

type yamlLink struct {
	Computer string        `yaml:"computer"`
	Side     string        `yaml:"side"`
	Target   string        `yaml:"target"`
	Src      *yamlInterval `yaml:"src,omitempty"`
	Dst      *yamlInterval `yaml:"dst,omitempty"`
}

type yamlInterval struct {
	Start float64 `yaml:"start"`
	End   float64 `yaml:"end"`
}

type yamlHotkey struct {
	Condition string   `yaml:"condition"`
	Actions   []string `yaml:"actions"`
	Release   []string `yaml:"release,omitempty"`
	Enabled   *bool    `yaml:"enabled,omitempty"`
}

// Parse reads a YAML server configuration.
func Parse(r io.Reader) (*Config, error) {
	c := New()
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return c, nil
	}
	var w yamlConfig
	if err := yaml.Unmarshal(data, &w); err != nil {
		return nil, err
	}
	for _, name := range w.Computers {
		if c.IsComputer(name) {
			continue
		}
		if err := c.AddComputer(name); err != nil {
			return nil, err
		}
	}
	aliasKeys := make([]string, 0, len(w.Aliases))
	for alias := range w.Aliases {
		aliasKeys = append(aliasKeys, alias)
	}
	sort.Strings(aliasKeys)
	for _, alias := range aliasKeys {
		if err := c.AddAlias(alias, w.Aliases[alias]); err != nil {
			return nil, err
		}
	}
	for _, wl := range w.Links {
		if !c.IsComputer(wl.Computer) {
			if err := c.AddComputer(wl.Computer); err != nil {
				return nil, err
			}
		}
		if !c.IsComputer(wl.Target) {
			if err := c.AddComputer(wl.Target); err != nil {
				return nil, err
			}
		}
		side, ok := ParseDirection(wl.Side)
		if !ok {
			return nil, fmt.Errorf("unknown side %q", wl.Side)
		}
		l := Link{Computer: wl.Computer, Side: side, Target: wl.Target,
			Src: Interval{0, 1}, Dst: Interval{0, 1}}
		if wl.Src != nil {
			l.Src = Interval{wl.Src.Start, wl.Src.End}
		}
		if wl.Dst != nil {
			l.Dst = Interval{wl.Dst.Start, wl.Dst.End}
		}
		if err := c.AddLink(l); err != nil {
			return nil, err
		}
	}
	c.Options = append(c.Options, w.Options...)
	for k, v := range w.GlobalOptions {
		c.GlobalOpts[k] = v
	}
	for _, wh := range w.Hotkeys {
		if strings.TrimSpace(wh.Condition) == "" {
			return nil, fmt.Errorf("hotkey with empty condition")
		}
		c.Hotkeys = append(c.Hotkeys, Hotkey{Condition: strings.TrimSpace(wh.Condition), Actions: wh.Actions, Release: wh.Release, Enabled: wh.Enabled})
	}
	return c, nil
}

// Format writes a YAML server configuration.
func (c *Config) Format() string {
	w := yamlConfig{
		Aliases:       c.Aliases,
		Options:       c.Options,
		GlobalOptions: c.GlobalOpts,
	}
	for name := range c.Computers {
		w.Computers = append(w.Computers, name)
	}
	sort.Strings(w.Computers)
	for _, l := range c.Links {
		wl := yamlLink{Computer: l.Computer, Side: l.Side.Name(), Target: l.Target}
		if !isFull(l.Src) {
			wl.Src = &yamlInterval{Start: l.Src.Start, End: l.Src.End}
		}
		if !isFull(l.Dst) {
			wl.Dst = &yamlInterval{Start: l.Dst.Start, End: l.Dst.End}
		}
		w.Links = append(w.Links, wl)
	}
	sort.SliceStable(w.Links, func(i, j int) bool {
		if w.Links[i].Computer != w.Links[j].Computer {
			return w.Links[i].Computer < w.Links[j].Computer
		}
		return w.Links[i].Side < w.Links[j].Side
	})
	for _, h := range c.Hotkeys {
		enabled := h.Enabled
		if enabled != nil && *enabled {
			enabled = nil
		}
		w.Hotkeys = append(w.Hotkeys, yamlHotkey{Condition: h.Condition, Actions: h.Actions, Release: h.Release, Enabled: enabled})
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	_ = enc.Encode(w)
	_ = enc.Close()
	return buf.String()
}

func isFull(iv Interval) bool { return iv.Start == 0 && iv.End == 1 }

// Save writes the configuration atomically.
func (c *Config) Save(path string) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(c.Format()), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Load reads a configuration from disk.
func Load(path string) (*Config, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return Parse(f)
}

// ParseHotkeyRule parses a single "condition=action[,action];release" rule.
func ParseHotkeyRule(line string) (Hotkey, error) {
	line = strings.TrimSpace(line)
	if line == "" {
		return Hotkey{}, fmt.Errorf("hotkey rule is empty")
	}
	h := parseHotkey(line)
	if strings.TrimSpace(h.Condition) == "" || len(h.Actions) == 0 {
		return Hotkey{}, fmt.Errorf("hotkey needs a condition and an action")
	}
	return h, nil
}

// FormatHotkey formats one hotkey rule line.
func FormatHotkey(h Hotkey) string {
	out := h.Condition + "=" + strings.Join(h.Actions, ",")
	if len(h.Release) > 0 {
		out += ";" + strings.Join(h.Release, ",")
	}
	return out
}

func parseHotkey(raw string) Hotkey {
	i := strings.Index(raw, "=")
	if i < 0 {
		return Hotkey{Condition: strings.TrimSpace(raw)}
	}
	cond := strings.TrimSpace(raw[:i])
	rest := raw[i+1:]
	h := Hotkey{Condition: cond}
	parts := splitTopLevel(rest, ';')
	for _, a := range splitTopLevel(parts[0], ',') {
		if x := strings.TrimSpace(a); x != "" {
			h.Actions = append(h.Actions, x)
		}
	}
	if len(parts) > 1 {
		for _, a := range splitTopLevel(parts[1], ',') {
			if x := strings.TrimSpace(a); x != "" {
				h.Release = append(h.Release, x)
			}
		}
	}
	return h
}

func splitTopLevel(s string, sep rune) []string {
	var out []string
	depth := 0
	start := 0
	for i, r := range s {
		switch r {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case sep:
			if depth == 0 {
				out = append(out, s[start:i])
				start = i + 1
			}
		}
	}
	out = append(out, s[start:])
	return out
}
