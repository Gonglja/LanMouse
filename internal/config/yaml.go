package config

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Load reads a YAML settings file if it exists. Missing files leave values empty.
func (v *Values) Load(path string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.path = path
	v.values = map[string]string{}
	v.order = nil
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return nil
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return fmt.Errorf("parse %s: %w", path, err)
	}
	if doc.Kind == yaml.DocumentNode {
		if len(doc.Content) == 0 {
			return nil
		}
		root := doc.Content[0]
		if root.Kind != yaml.MappingNode {
			return fmt.Errorf("parse %s: top level must be a mapping", path)
		}
		for i := 0; i+1 < len(root.Content); i += 2 {
			key := root.Content[i].Value
			val := root.Content[i+1]
			switch key {
			case "computers":
				for _, item := range sequenceScalars(val) {
					if item != "" {
						v.setLocked("computer_"+item+"/name", item)
					}
				}
			case "layout":
				if ms := mappingValue(val, "monitors"); ms != nil && ms.Kind == yaml.SequenceNode {
					v.setLocked("internalConfig/monitors/size", strconv.Itoa(len(ms.Content)))
					for i, item := range ms.Content {
						if item.Kind != yaml.MappingNode {
							continue
						}
						prefix := fmt.Sprintf("internalConfig/monitors/%d/", i+1)
						for _, field := range []string{"name", "x", "y", "width", "height"} {
							if s := mappingScalar(item, field); s != "" {
								v.setLocked(prefix+field, s)
							}
						}
					}
				} else if m := mappingValue(val, "cells"); m != nil {
					cells := sequenceScalars(m)
					if len(cells) > 0 {
						v.setLocked("internalConfig/screens/size", strconv.Itoa(len(cells)))
						for idx, name := range cells {
							if name != "" {
								v.setLocked(fmt.Sprintf("internalConfig/screens/%d/name", idx+1), name)
							}
						}
					}
				}
			case "hotkeys":
				lines := sequenceScalars(val)
				if len(lines) > 0 {
					v.setLocked("internalConfig/hotkeys/size", strconv.Itoa(len(lines)))
					for idx, line := range lines {
						if line != "" {
							v.setLocked(fmt.Sprintf("internalConfig/hotkeys/%d/hotkey", idx+1), line)
						}
					}
				}
			default:
				v.flattenNode(key, val)
			}
		}
	}
	// Migrate the removed server/clipboardFileLimit setting into the unified
	// server/clipboardSize value, keeping the larger of the two limits.
	if legacy := v.values["server/clipboardFileLimit"]; legacy != "" {
		legacyN, legacyErr := strconv.Atoi(strings.TrimSpace(legacy))
		curN, curErr := strconv.Atoi(strings.TrimSpace(v.values[KeyServerClipboardSize]))
		if legacyErr == nil && legacyN > 0 && (curErr != nil || legacyN > curN) {
			v.setLocked(KeyServerClipboardSize, strconv.Itoa(legacyN))
		}
		delete(v.values, "server/clipboardFileLimit")
		for i, k := range v.order {
			if k == "server/clipboardFileLimit" {
				v.order = append(v.order[:i], v.order[i+1:]...)
				break
			}
		}
	}
	return nil
}

func (v *Values) flattenNode(prefix string, n *yaml.Node) {
	switch n.Kind {
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			v.flattenNode(prefix+"/"+n.Content[i].Value, n.Content[i+1])
		}
	case yaml.ScalarNode:
		if n.Tag == "!!null" {
			return
		}
		v.setLocked(prefix, n.Value)
	case yaml.SequenceNode:
		// Generic sequences are not used for scalar settings.
	}
}

func mappingValue(n *yaml.Node, key string) *yaml.Node {
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return n.Content[i+1]
		}
	}
	return nil
}

func mappingScalar(n *yaml.Node, key string) string {
	v := mappingValue(n, key)
	if v == nil || v.Kind != yaml.ScalarNode || v.Tag == "!!null" {
		return ""
	}
	return v.Value
}

func sequenceScalars(n *yaml.Node) []string {
	if n == nil || n.Kind != yaml.SequenceNode {
		return nil
	}
	out := make([]string, 0, len(n.Content))
	for _, item := range n.Content {
		if item.Kind == yaml.ScalarNode {
			if item.Tag == "!!null" {
				out = append(out, "")
			} else {
				out = append(out, item.Value)
			}
		} else {
			out = append(out, "")
		}
	}
	return out
}

// setLocked stores a value while the write lock is already held.
func (v *Values) setLocked(key, value string) {
	key = normalizeKey(key)
	if value == "" {
		delete(v.values, key)
		return
	}
	if _, ok := v.values[key]; !ok {
		v.order = append(v.order, key)
	}
	v.values[key] = value
}

// Save atomically writes the settings in YAML format.
func (v *Values) Save() error {
	v.mu.RLock()
	path := v.path
	values := make(map[string]string, len(v.values))
	for k, val := range v.values {
		values[k] = val
	}
	order := append([]string(nil), v.order...)
	v.mu.RUnlock()
	if path == "" {
		return nil
	}
	data, err := encodeYAML(values, order)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".settings-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

func encodeYAML(values map[string]string, order []string) ([]byte, error) {
	root := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	known := map[string]bool{}
	for _, k := range order {
		if _, ok := values[k]; ok {
			known[k] = true
		}
	}
	var rest []string
	for k := range values {
		if !known[k] {
			rest = append(rest, k)
		}
	}
	sort.Strings(rest)
	allKeys := append(append([]string(nil), order...), rest...)

	// Structured sections.
	var computers []string
	screens := map[int]string{}
	monitors := map[int]map[string]string{}
	hotkeys := map[int]string{}
	for _, k := range allKeys {
		val, ok := values[k]
		if !ok {
			continue
		}
		switch {
		case strings.HasPrefix(k, "computer_"):
			if strings.HasSuffix(k, "/name") {
				name := val
				if name == "" {
					name = strings.TrimSuffix(strings.TrimPrefix(k, "computer_"), "/name")
				}
				if name != "" {
					computers = append(computers, name)
				}
			}
		case strings.HasPrefix(k, "internalConfig/screens/"):
			rest := strings.TrimPrefix(k, "internalConfig/screens/")
			if rest == "size" {
				continue
			}
			parts := strings.SplitN(rest, "/", 2)
			if len(parts) == 2 && parts[1] == "name" {
				if idx, err := strconv.Atoi(parts[0]); err == nil {
					screens[idx] = val
				}
			}
		case strings.HasPrefix(k, "internalConfig/monitors/"):
			rest := strings.TrimPrefix(k, "internalConfig/monitors/")
			if rest == "size" {
				continue
			}
			parts := strings.SplitN(rest, "/", 2)
			if len(parts) == 2 {
				if idx, err := strconv.Atoi(parts[0]); err == nil {
					if monitors[idx] == nil {
						monitors[idx] = map[string]string{}
					}
					monitors[idx][parts[1]] = val
				}
			}
		case strings.HasPrefix(k, "internalConfig/hotkeys/"):
			rest := strings.TrimPrefix(k, "internalConfig/hotkeys/")
			if rest == "size" {
				continue
			}
			parts := strings.SplitN(rest, "/", 2)
			if len(parts) == 2 && parts[1] == "hotkey" {
				if idx, err := strconv.Atoi(parts[0]); err == nil {
					hotkeys[idx] = val
				}
			}
		default:
			addYAMLPath(root, strings.Split(k, "/"), val)
		}
	}

	if len(computers) > 0 {
		seq := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		for _, name := range computers {
			seq.Content = append(seq.Content, stringNode(name))
		}
		appendMapNode(root, "computers", seq)
	}
	if len(monitors) > 0 {
		size := 0
		for idx := range monitors {
			if idx > size {
				size = idx
			}
		}
		if size > 0 {
			seq := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
			for i := 1; i <= size; i++ {
				m := monitors[i]
				if m == nil || m["name"] == "" {
					continue
				}
				item := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
				appendMapNode(item, "name", stringNode(m["name"]))
				appendMapNode(item, "x", intNode(m["x"]))
				appendMapNode(item, "y", intNode(m["y"]))
				appendMapNode(item, "width", intNode(m["width"]))
				appendMapNode(item, "height", intNode(m["height"]))
				seq.Content = append(seq.Content, item)
			}
			layout := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
			appendMapNode(layout, "monitors", seq)
			appendMapNode(root, "layout", layout)
		}
	} else if len(screens) > 0 {
		size := len(screens)
		for idx := range screens {
			if idx > size {
				size = idx
			}
		}
		if size > 0 {
			cells := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
			for i := 1; i <= size; i++ {
				cells.Content = append(cells.Content, stringNode(screens[i]))
			}
			layout := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
			appendMapNode(layout, "cells", cells)
			appendMapNode(root, "layout", layout)
		}
	}
	if len(hotkeys) > 0 {
		size := len(hotkeys)
		for idx := range hotkeys {
			if idx > size {
				size = idx
			}
		}
		if size > 0 {
			seq := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
			for i := 1; i <= size; i++ {
				seq.Content = append(seq.Content, stringNode(hotkeys[i]))
			}
			appendMapNode(root, "hotkeys", seq)
		}
	}

	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(root); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func stringNode(s string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s}
}

func intNode(s string) *yaml.Node {
	if s == "" {
		s = "0"
	}
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: s}
}

func appendMapNode(parent *yaml.Node, key string, value *yaml.Node) {
	parent.Content = append(parent.Content, stringNode(key), value)
}

// addYAMLPath inserts a nested mapping entry, preserving insertion order.
func addYAMLPath(root *yaml.Node, path []string, value string) {
	cur := root
	for i, part := range path {
		if part == "" {
			continue
		}
		var child *yaml.Node
		for j := 0; j+1 < len(cur.Content); j += 2 {
			if cur.Content[j].Value == part {
				child = cur.Content[j+1]
				break
			}
		}
		if child == nil {
			if i == len(path)-1 {
				child = stringNode(value)
			} else {
				child = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
			}
			appendMapNode(cur, part, child)
		}
		cur = child
	}
}
