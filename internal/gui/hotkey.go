package gui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/lan-mouse/lan-mouse/internal/hotkey"
	dc "github.com/lan-mouse/lan-mouse/serverconfig"
)

// hotkeyRow is one rule as shown in the GUI hotkey list.
type hotkeyRow struct {
	Line     string
	Enabled  bool
	Summary  string
	Error    string
	Conflict bool
}

// hotkeyLinesOf extracts the raw rule lines from GUI rows.
func hotkeyLinesOf(rows []hotkeyRow) []string {
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.Line)
	}
	return out
}

// hotkeyConflicts returns trigger keys shared by more than one enabled rule.
func hotkeyConflicts(hotkeys []dc.Hotkey) []string {
	counts := map[string]int{}
	for _, h := range hotkeys {
		if !h.IsEnabled() {
			continue
		}
		r, err := hotkey.Compile(h)
		if err != nil {
			continue
		}
		if key := hotkey.TriggerKey(r); key != "" {
			counts[key]++
		}
	}
	var out []string
	for k, n := range counts {
		if n > 1 {
			out = append(out, k)
		}
	}
	return out
}

func ruleReferencedComputers(r hotkey.Rule) []string {
	var names []string
	var walkCond func(c hotkey.Condition)
	walkCond = func(c hotkey.Condition) {
		switch c.Kind {
		case hotkey.CondScreen, hotkey.CondConnected, hotkey.CondConnect:
			if c.Computer != "" {
				names = append(names, c.Computer)
			}
		}
		for _, a := range c.Args {
			walkCond(a)
		}
	}
	walkCond(r.Condition)
	for _, group := range [][]hotkey.Action{r.Press, r.Release} {
		for _, a := range group {
			if a.Kind == hotkey.ActionSwitchToComputer && a.Computer != "" {
				names = append(names, a.Computer)
			}
		}
	}
	return names
}

// analyzeHotkeys compiles each rule and annotates errors, missing computers and
// trigger conflicts for the GUI list.
func analyzeHotkeys(cfg *dc.Config) []hotkeyRow {
	triggers := map[string]int{}
	rules := make([]hotkey.Rule, len(cfg.Hotkeys))
	valid := make([]bool, len(cfg.Hotkeys))
	for i, h := range cfg.Hotkeys {
		if !h.IsEnabled() {
			continue
		}
		r, err := hotkey.Compile(h)
		if err != nil {
			continue
		}
		rules[i] = r
		valid[i] = true
		if key := hotkey.TriggerKey(r); key != "" {
			triggers[key]++
		}
	}
	rows := make([]hotkeyRow, 0, len(cfg.Hotkeys))
	for i, h := range cfg.Hotkeys {
		row := hotkeyRow{Line: dc.FormatHotkey(h), Enabled: h.IsEnabled()}
		r, err := hotkey.Compile(h)
		if err != nil {
			row.Summary = h.Condition
			row.Error = err.Error()
			rows = append(rows, row)
			continue
		}
		row.Summary = localizedRuleSummary(r)
		var missing []string
		for _, name := range ruleReferencedComputers(r) {
			if cfg.Resolve(name) == "" {
				missing = append(missing, name)
			}
		}
		if len(missing) > 0 {
			row.Error = tr("Unknown computer: ") + strings.Join(missing, ", ")
		}
		if valid[i] {
			if key := hotkey.TriggerKey(r); key != "" && triggers[key] > 1 {
				row.Conflict = true
			}
		}
		rows = append(rows, row)
	}
	return rows
}

// hotkeyActionShortLabel returns a localized short action name for rule lists.
func hotkeyActionShortLabel(a hotkey.Action) string {
	switch a.Kind {
	case hotkey.ActionSwitchToComputer:
		return tr("hotkey.switchToScreen") + " " + a.Computer
	case hotkey.ActionSwitchInDirection:
		return tr("hotkey.switchInDirection") + " " + a.Direction.Name()
	case hotkey.ActionSwitchToNext:
		return tr("hotkey.switchToNext")
	case hotkey.ActionSwitchToPrevious:
		return tr("hotkey.switchToPrevious")
	case hotkey.ActionLockCursor:
		mode := a.LockMode
		if mode == "" {
			mode = "toggle"
		}
		return tr("hotkey.lockCursor") + " (" + mode + ")"
	case hotkey.ActionToggleCursor:
		return tr("hotkey.toggleCursor")
	case hotkey.ActionToggleEnabled:
		return tr("hotkey.toggleEnabled")
	case hotkey.ActionKeystroke, hotkey.ActionKeyDown, hotkey.ActionKeyUp:
		return tr("hotkey.sendKeys") + " " + hotkey.FormatAction(a)
	case hotkey.ActionMouseButton, hotkey.ActionMouseDown, hotkey.ActionMouseUp:
		return tr("hotkey.sendMouse") + " " + hotkey.FormatAction(a)
	case hotkey.ActionLaunch:
		return tr("hotkey.launch") + " " + a.Text
	case hotkey.ActionNotify:
		return tr("hotkey.notify") + " " + a.Text
	case hotkey.ActionClipboardClear:
		return tr("hotkey.clipboardClear")
	case hotkey.ActionRestartServer:
		return tr("hotkey.restartServer")
	}
	return hotkey.FormatAction(a)
}

func localizedRuleSummary(r hotkey.Rule) string {
	parts := make([]string, 0, len(r.Press))
	for _, a := range r.Press {
		parts = append(parts, hotkeyActionShortLabel(a))
	}
	return hotkey.FormatCondition(r.Condition) + " → " + strings.Join(parts, ", ")
}

// comboFromShortcut converts a recorded MyGO shortcut into lan-mouse combo syntax.
func comboFromShortcut(ks ui.KeyShortcut) string {
	acc := strings.TrimSpace(ks.Accelerator())
	if acc == "" {
		return ""
	}
	parts := strings.Split(acc, "+")
	out := make([]string, 0, len(parts))
	for i, p := range parts {
		p = strings.TrimSpace(p)
		if i < len(parts)-1 {
			switch strings.ToLower(p) {
			case "ctrl", "control":
				p = "Control"
			case "alt", "option":
				p = "Alt"
			case "shift":
				p = "Shift"
			case "super", "cmd", "command", "meta":
				p = "Super"
			default:
				p = strings.ToUpper(p)
			}
		} else {
			low := strings.ToLower(p)
			if len(low) >= 2 && low[0] == 'f' {
				allDigits := true
				for _, r := range low[1:] {
					if r < '0' || r > '9' {
						allDigits = false
					}
				}
				if allDigits {
					p = "F" + low[1:]
				} else {
					p = low
				}
			} else {
				p = low
			}
		}
		out = append(out, p)
	}
	return strings.Join(out, "+")
}

// actionFromForm builds an action expression from the structured controls.
func actionFromForm(kind, param string) (string, error) {
	kind = strings.TrimSpace(kind)
	param = strings.TrimSpace(param)
	need := func() error {
		if param == "" {
			return fmt.Errorf("%s needs a parameter", kind)
		}
		return nil
	}
	switch strings.ToLower(kind) {
	case "switchtoscreen":
		if err := need(); err != nil {
			return "", err
		}
		return "switchToScreen(" + param + ")", nil
	case "switchindirection":
		switch strings.ToLower(param) {
		case "left", "right", "up", "down", "top", "bottom":
			return "switchInDirection(" + param + ")", nil
		}
		return "", fmt.Errorf("unknown direction %q", param)
	case "switchtonextscreen", "switchtopreviousscreen", "togglecursor", "toggleenabled", "clipboardclear", "restartserver":
		return strings.TrimSpace(kind) + "()", nil
	case "lockcursortoscreen":
		if param == "" {
			param = "toggle"
		}
		switch strings.ToLower(param) {
		case "toggle", "on", "off":
			return "lockCursorToScreen(" + param + ")", nil
		}
		return "", fmt.Errorf("unknown lock mode %q", param)
	case "keystroke", "keydown", "keyup", "mousebutton", "mousedown", "mouseup":
		if err := need(); err != nil {
			return "", err
		}
		return strings.TrimSpace(kind) + "(" + param + ")", nil
	case "launch", "notify":
		if err := need(); err != nil {
			return "", err
		}
		return strings.TrimSpace(kind) + "(" + param + ")", nil
	}
	return "", fmt.Errorf("unknown action %q", kind)
}

// ---- App hotkey state ----

func (a *App) syncHotkeySignalFromText(text string) {
	cfg, err := dc.Parse(strings.NewReader(text))
	if err != nil {
		a.hotkeyRows.Set(nil)
		return
	}
	a.hotkeyRows.Set(analyzeHotkeys(cfg))
}

func (a *App) persistHotkeyValues(rows []hotkeyRow) {
	v := a.manager.Values
	if len(rows) == 0 {
		v.Set("internalConfig/hotkeys/size", "")
	} else {
		v.Set("internalConfig/hotkeys/size", fmt.Sprint(len(rows)))
		for i, row := range rows {
			v.Set(fmt.Sprintf("internalConfig/hotkeys/%d/hotkey", i+1), row.Line)
		}
	}
	_ = a.manager.Save()
}

func (a *App) applyHotkeyRows(rows []hotkeyRow) error {
	cfg, err := dc.Parse(strings.NewReader(a.serverConfig.Peek()))
	if err != nil {
		cfg = dc.New()
	}
	cfg.Hotkeys = nil
	for _, row := range rows {
		h, err := dc.ParseHotkeyRule(row.Line)
		if err != nil {
			return err
		}
		if row.Enabled {
			h.Enabled = nil
		} else {
			disabled := false
			h.Enabled = &disabled
		}
		cfg.Hotkeys = append(cfg.Hotkeys, h)
	}
	text := cfg.Format()
	a.serverConfig.Set(text)
	if err := a.writeServerConfig(text); err != nil {
		return err
	}
	a.persistHotkeyValues(rows)
	a.syncHotkeySignalFromText(text)
	a.mu.Lock()
	core := a.core
	a.mu.Unlock()
	switch {
	case core != nil && core.Server != nil:
		if err := core.ReloadServerConfig(); err != nil {
			a.hotkeyApplied.Set(tr("Restart the server to apply changes"))
		} else {
			a.hotkeyApplied.Set(tr("Applied"))
		}
	case a.coreRunning():
		a.hotkeyApplied.Set(tr("Restart the server to apply changes"))
	default:
		a.hotkeyApplied.Set(tr("Takes effect when the server starts"))
	}
	return nil
}

func (a *App) resetHotkeyForm() {
	a.hotkeyEditing.Set(-1)
	a.hotkeyCondition.Set("keystroke(Control+Alt+F9)")
	a.hotkeyTriggerKind.Set("keyboard")
	a.hotkeyMouseButton.Set("middle")
	a.hotkeyRecorder.Set(ui.KeyShortcut{})
	a.hotkeyActions.Set("toggleCursor()")
	a.hotkeyActionKind.Set("switchToScreen")
	a.hotkeyActionParam.Set("")
	a.hotkeyRelease.Set("")
	a.hotkeyRuleEnabled.Set(true)
}

func (a *App) submitHotkey() {
	cond := strings.TrimSpace(a.hotkeyCondition.Peek())
	if a.hotkeyTriggerKind.Peek() == "mouse" {
		cond = "mousebutton(" + a.hotkeyMouseButton.Peek() + ")"
	}
	actions := strings.TrimSpace(a.hotkeyActions.Peek())
	release := strings.TrimSpace(a.hotkeyRelease.Peek())
	if cond == "" || actions == "" {
		a.notice.Set(tr("Enter both a hotkey condition and an action."))
		return
	}
	line := cond + "=" + actions
	if release != "" {
		line += ";" + release
	}
	if _, _, err := hotkey.CompileLine(line); err != nil {
		a.notice.Set(err.Error())
		return
	}
	rows := append([]hotkeyRow(nil), a.hotkeyRows.Peek()...)
	idx := a.hotkeyEditing.Peek()
	for i, r := range rows {
		if i != idx && strings.EqualFold(strings.TrimSpace(r.Line), strings.TrimSpace(line)) {
			a.notice.Set(tr("That hotkey already exists."))
			return
		}
	}
	enabled := a.hotkeyRuleEnabled.Peek()
	if idx >= 0 && idx < len(rows) {
		rows[idx] = hotkeyRow{Line: line, Enabled: enabled}
	} else {
		rows = append(rows, hotkeyRow{Line: line, Enabled: enabled})
	}
	if err := a.applyHotkeyRows(rows); err != nil {
		a.notice.Set(err.Error())
		return
	}
	a.resetHotkeyForm()
	a.notice.Set(tr("Hotkey saved."))
}

func (a *App) addHotkeyAction() {
	act, err := actionFromForm(a.hotkeyActionKind.Peek(), a.hotkeyActionParam.Peek())
	if err != nil {
		a.notice.Set(err.Error())
		return
	}
	if _, _, err := hotkey.CompileLine("keystroke(F1)=" + act); err != nil {
		a.notice.Set(err.Error())
		return
	}
	cur := strings.TrimSpace(a.hotkeyActions.Peek())
	if cur == "" {
		a.hotkeyActions.Set(act)
	} else {
		a.hotkeyActions.Set(cur + ", " + act)
	}
	a.hotkeyActionParam.Set("")
	a.notice.Set(tr("Action added."))
}

func (a *App) editHotkey(index int) {
	rows := a.hotkeyRows.Peek()
	if index < 0 || index >= len(rows) {
		return
	}
	row := rows[index]
	h, err := dc.ParseHotkeyRule(row.Line)
	if err != nil {
		a.notice.Set(err.Error())
		return
	}
	a.hotkeyEditing.Set(index)
	a.hotkeyCondition.Set(h.Condition)
	a.hotkeyTriggerKind.Set("keyboard")
	if r, err := hotkey.Compile(h); err == nil && r.Condition.Kind == hotkey.CondMouseButton {
		a.hotkeyTriggerKind.Set("mouse")
		a.hotkeyMouseButton.Set(mouseButtonName(r.Condition.Button))
	}
	a.hotkeyRecorder.Set(ui.KeyShortcut{})
	acts := strings.Join(h.Actions, ", ")
	a.hotkeyActions.Set(acts)
	a.hotkeyRelease.Set(strings.Join(h.Release, ", "))
	a.hotkeyRuleEnabled.Set(row.Enabled)
	a.notice.Set(tr("Editing hotkey rule."))
}

// mouseButtonName maps a protocol mouse button number to its rule spelling.
func mouseButtonName(button uint8) string {
	switch button {
	case 1:
		return "left"
	case 2:
		return "middle"
	case 3:
		return "right"
	}
	return fmt.Sprint(button)
}

func (a *App) hotkeyIndexByLine(line string) int {
	for i, r := range a.hotkeyRows.Peek() {
		if r.Line == line {
			return i
		}
	}
	return -1
}

func (a *App) toggleHotkeyByLine(line string) {
	idx := a.hotkeyIndexByLine(line)
	if idx < 0 {
		return
	}
	rows := append([]hotkeyRow(nil), a.hotkeyRows.Peek()...)
	rows[idx].Enabled = !rows[idx].Enabled
	if err := a.applyHotkeyRows(rows); err != nil {
		a.notice.Set(err.Error())
	}
}

func (a *App) moveHotkey(index, delta int) {
	rows := append([]hotkeyRow(nil), a.hotkeyRows.Peek()...)
	target := index + delta
	if index < 0 || index >= len(rows) || target < 0 || target >= len(rows) {
		return
	}
	rows[index], rows[target] = rows[target], rows[index]
	if err := a.applyHotkeyRows(rows); err != nil {
		a.notice.Set(err.Error())
	}
}

func (a *App) removeHotkey(line string) {
	rows := a.hotkeyRows.Peek()
	out := make([]hotkeyRow, 0, len(rows))
	for _, r := range rows {
		if r.Line != line {
			out = append(out, r)
		}
	}
	if err := a.applyHotkeyRows(out); err != nil {
		a.notice.Set(err.Error())
		return
	}
	a.hotkeyRows.Set(analyzeFromTextOrEmpty(a.serverConfig.Peek()))
	a.notice.Set(tr("Hotkey removed."))
}

func analyzeFromTextOrEmpty(text string) []hotkeyRow {
	cfg, err := dc.Parse(strings.NewReader(text))
	if err != nil {
		return nil
	}
	return analyzeHotkeys(cfg)
}

func (a *App) reloadHotkeysFromConfig() {
	text := a.serverConfig.Peek()
	cfg, err := dc.Parse(strings.NewReader(text))
	if err != nil {
		a.notice.Set(tr("Server config error: ") + err.Error())
		return
	}
	a.syncHotkeySignalFromText(text)
	a.notice.Set(fmt.Sprintf(tr("Loaded %d hotkey rule(s)."), len(cfg.Hotkeys)))
}
