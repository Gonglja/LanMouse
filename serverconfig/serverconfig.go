// Package serverconfig parses and writes server link/options configs.
package serverconfig

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
)

// Direction is a screen edge.
type Direction int

const (
	Left Direction = iota
	Right
	Top
	Bottom
)

// Name returns the protocol side spelling.
func (d Direction) Name() string { return [...]string{"left", "right", "up", "down"}[d] }

// ParseDirection parses a protocol side.
func ParseDirection(s string) (Direction, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "left": return Left, true
	case "right": return Right, true
	case "up", "top": return Top, true
	case "down", "bottom": return Bottom, true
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
}

// Config is a complete server configuration.
type Config struct {
	Computers map[string]bool
	Aliases   map[string]string
	Links     []Link
	Options   []string
	Hotkeys   []Hotkey
	GlobalOpts map[string]string
}

// New returns an empty config.
func New() *Config { return &Config{Computers: map[string]bool{}, Aliases: map[string]string{}, GlobalOpts: map[string]string{}} }

// AddComputer adds a canonical computer name.
func (c *Config) AddComputer(name string) error {
	name = strings.TrimSpace(name)
	if name == "" { return nil }
	if !ValidName(name) { return fmt.Errorf("invalid computer name %q", name) }
	if _, ok := c.Computers[name]; ok { return fmt.Errorf("duplicate computer name %q", name) }
	c.Computers[name] = true
	return nil
}

// AddAlias maps an alias to a canonical name.
func (c *Config) AddAlias(alias, canonical string) error {
	alias = strings.TrimSpace(alias)
	if !c.Computers[canonical] { return fmt.Errorf("unknown computer %q", canonical) }
	if _, ok := c.Aliases[alias]; ok { return fmt.Errorf("duplicate alias %q", alias) }
	c.Aliases[alias] = canonical
	return nil
}

// Resolve returns a canonical computer name for a name or alias.
func (c *Config) Resolve(name string) string { if c.Computers[name] { return name }; return c.Aliases[name] }

// IsComputer reports whether a name or alias is known.
func (c *Config) IsComputer(name string) bool { return c.Resolve(name) != "" }

// ValidName validates a host name.
func ValidName(name string) bool {
	if name == "" { return false }
	for _, part := range strings.Split(name, ".") {
		if part == "" { return false }
		for i, r := range part {
			ok := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || (r == '-' && i > 0 && i < len(part)-1)
			if !ok { return false }
		}
	}
	return true
}

// AddLink adds a link, rejecting overlapping source intervals on the same edge.
func (c *Config) AddLink(l Link) error {
	src := c.Resolve(l.Computer); dst := c.Resolve(l.Target)
	if src == "" { return fmt.Errorf("unknown computer %q", l.Computer) }
	if dst == "" { return fmt.Errorf("unknown computer %q", l.Target) }
	l.Computer, l.Target = src, dst
	if l.Src.Start < 0 { l.Src.Start = 0 }; if l.Src.End > 1 { l.Src.End = 1 }
	if l.Dst.Start < 0 { l.Dst.Start = 0 }; if l.Dst.End > 1 { l.Dst.End = 1 }
	for _, e := range c.Links {
		if e.Computer == src && e.Side == l.Side && overlaps(e.Src, l.Src) { return fmt.Errorf("overlapping range on %s %s", src, l.Side.Name()) }
	}
	c.Links = append(c.Links, l)
	return nil
}

func overlaps(a, b Interval) bool { return a.Start < b.End && b.Start < a.End }

// Neighbor returns the linked computer and transformed position.
func (c *Config) Neighbor(src string, side Direction, position float64) (string, float64, bool) {
	src = c.Resolve(src)
	for _, l := range c.Links {
		if l.Computer != src || l.Side != side { continue }
		if position < l.Src.Start || position > l.Src.End { continue }
		t := 0.0
		if l.Src.End > l.Src.Start { t = (position-l.Src.Start)/(l.Src.End-l.Src.Start) }
		return l.Target, l.Dst.Start + t*(l.Dst.End-l.Dst.Start), true
	}
	return "", 0, false
}

// Parse reads a section-oriented server configuration.
func Parse(r io.Reader) (*Config, error) {
	c := New()
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 4096), 4*1024*1024)
	section := ""
	computer := ""
	for sc.Scan() {
		raw := strings.TrimSpace(sc.Text())
		if raw == "" || strings.HasPrefix(raw, "#") { continue }
		if strings.HasPrefix(raw, "section:") {
			section = strings.TrimSpace(strings.TrimPrefix(raw, "section:")); computer = ""
			continue
		}
		if raw == "end" { section = ""; computer = ""; continue }
		switch section {
		case "links":
			if strings.HasSuffix(raw, ":") && !strings.Contains(raw, "=") {
				computer = strings.TrimSpace(strings.TrimSuffix(raw, ":"))
				if _, exists := c.Computers[computer]; !exists { if err := c.AddComputer(computer); err != nil { return nil, err } }
				continue
			}
			if computer == "" { return nil, fmt.Errorf("link before computer") }
			l, err := parseLink(computer, raw)
			if err != nil { return nil, err }
			if _, exists := c.Computers[l.Target]; !exists { if err := c.AddComputer(l.Target); err != nil { return nil, err } }
			if err := c.AddLink(l); err != nil { return nil, err }
		case "options":
			if strings.Contains(raw, "=") && isHotkeyCondition(raw[:strings.Index(raw, "=")]) {
				c.Hotkeys = append(c.Hotkeys, parseHotkey(raw))
			} else if strings.Contains(raw, "=") {
				parts := strings.SplitN(raw, "=", 2)
				c.GlobalOpts[strings.TrimSpace(parts[0])] = strings.TrimSpace(parts[1])
			} else { c.Options = append(c.Options, raw) }
		case "screens", "aliases":
			// Legacy sections are ignored.
		default:
			if raw != "" { return nil, fmt.Errorf("data outside section: %q", raw) }
		}
	}
	return c, sc.Err()
}

// isHotkeyCondition reports whether the left-hand side of an options entry is
// an input-filter condition rather than a plain option name.
func isHotkeyCondition(lhs string) bool {
	s := strings.ToLower(strings.TrimSpace(lhs))
	if s == "" { return false }
	// Strip a leading boolean combinator chain like and(...), or(...), not(...).
	for {
		i := strings.IndexByte(s, '(')
		if i < 0 { break }
		name := strings.TrimSpace(s[:i])
		if name != "and" && name != "or" && name != "not" { return isConditionName(name) }
		// Look inside the combinator for a nested condition name.
		inner := strings.TrimSpace(s[i+1:])
		if strings.HasPrefix(inner, "keystroke") || strings.HasPrefix(inner, "mousepress") || strings.HasPrefix(inner, "mousebutton") {
			return true
		}
		// Find another nested function call after a comma.
		if j := strings.IndexByte(inner, ','); j >= 0 {
			s = strings.TrimSpace(inner[j+1:])
			continue
		}
		return true
	}
	// Parenthesis-free conditions such as "active" or "connected".
	switch strings.Fields(s)[0] {
	case "keystroke", "mousepress", "mousebutton", "active", "connected", "screen", "modifier", "modifiers", "cursorenter", "screensaver", "idle":
		return true
	}
	return false
}

func isConditionName(name string) bool {
	switch name {
	case "keystroke", "mousepress", "mousebutton", "active", "connected", "screen", "modifier", "modifiers", "cursorenter", "screensaver", "idle":
		return true
	}
	return false
}

func parseLink(src, raw string) (Link, error) {
	i := strings.Index(raw, "=")
	if i < 0 { return Link{}, fmt.Errorf("invalid link %q", raw) }
	left := strings.TrimSpace(raw[:i]); right := strings.TrimSpace(raw[i+1:])
	side, srcArgs, err := parseNameArgs(left)
	if err != nil { return Link{}, err }
	target, dstArgs, err := parseNameArgs(right)
	if err != nil { return Link{}, err }
	dir, ok := ParseDirection(side); if !ok { return Link{}, fmt.Errorf("unknown side %q", side) }
	return Link{Computer: src, Side: dir, Src: parseInterval(srcArgs), Target: target, Dst: parseInterval(dstArgs)}, nil
}

func parseNameArgs(s string) (string, []string, error) {
	name := strings.TrimSpace(s); var args []string
	if i := strings.IndexByte(name, '('); i >= 0 {
		if !strings.HasSuffix(name, ")") { return "", nil, fmt.Errorf("malformed argument %q", s) }
		args = strings.Split(name[i+1:len(name)-1], ",")
		name = strings.TrimSpace(name[:i])
	}
	return name, args, nil
}

func parseInterval(args []string) Interval {
	iv := Interval{0, 1}
	if len(args) >= 2 {
		a, e1 := strconv.ParseFloat(strings.TrimSpace(args[0]), 64)
		b, e2 := strconv.ParseFloat(strings.TrimSpace(args[1]), 64)
		if e1 == nil && e2 == nil { iv.Start, iv.End = a/100, b/100 }
	}
	return iv
}

func parseHotkey(raw string) Hotkey {
	i := strings.Index(raw, "=")
	if i < 0 { return Hotkey{Condition: strings.TrimSpace(raw)} }
	cond := strings.TrimSpace(raw[:i]); rest := raw[i+1:]
	h := Hotkey{Condition: cond}
	parts := splitTopLevel(rest, ';')
	for _, a := range splitTopLevel(parts[0], ',') { if x := strings.TrimSpace(a); x != "" { h.Actions = append(h.Actions, x) } }
	if len(parts) > 1 { for _, a := range splitTopLevel(parts[1], ',') { if x := strings.TrimSpace(a); x != "" { h.Release = append(h.Release, x) } } }
	return h
}

func splitTopLevel(s string, sep rune) []string {
	var out []string; depth := 0; start := 0
	for i, r := range s {
		switch r { case '(': depth++; case ')': if depth > 0 { depth-- }; case sep: if depth == 0 { out = append(out, s[start:i]); start = i+1 } }
	}
	out = append(out, s[start:])
	return out
}

// Format writes the server configuration in the compatible format.
func (c *Config) Format() string {
	var b strings.Builder
	b.WriteString("section: links\n")
	names := make([]string, 0, len(c.Computers)); for n := range c.Computers { names = append(names, n) }; sort.Strings(names)
	for _, n := range names {
		b.WriteString("\t" + n + ":\n")
		for _, side := range []Direction{Right, Left, Top, Bottom} {
			for _, l := range c.Links {
				if l.Computer == n && l.Side == side {
					b.WriteString("\t\t" + side.Name() + formatInterval(l.Src) + " = " + l.Target + formatInterval(l.Dst) + "\n")
				}
			}
		}
	}
	b.WriteString("end\n\nsection: options\n")
	for _, o := range c.Options { b.WriteString(o + "\n") }
	optKeys := make([]string, 0, len(c.GlobalOpts))
	for k := range c.GlobalOpts { optKeys = append(optKeys, k) }
	sort.Strings(optKeys)
	for _, k := range optKeys { b.WriteString(k + " = " + c.GlobalOpts[k] + "\n") }
	for _, h := range c.Hotkeys {
		b.WriteString(h.Condition + "=")
		b.WriteString(strings.Join(h.Actions, ","))
		if len(h.Release) > 0 { b.WriteString(";" + strings.Join(h.Release, ",")) }
		b.WriteString("\n")
	}
	b.WriteString("end\n")
	return b.String()
}

func formatInterval(i Interval) string {
	if i.Start == 0 && i.End == 1 { return "" }
	return fmt.Sprintf("(%d,%d)", int(i.Start*100+0.5), int(i.End*100+0.5))
}

// Save writes the configuration atomically.
func (c *Config) Save(path string) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(c.Format()), 0o600); err != nil { return err }
	return os.Rename(tmp, path)
}

// Load reads a configuration from disk.
func Load(path string) (*Config, error) {
	f, err := os.Open(path); if err != nil { return nil, err }; defer f.Close(); return Parse(f)
}
