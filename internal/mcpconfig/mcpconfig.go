// Package mcpconfig reads and edits the MCP server config files harnesses
// share with the user (such as .mcp.json), touching only the entries pluck
// owns and keeping everything else, comments included, byte-for-byte.
package mcpconfig

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/tailscale/hujson"
)

// The shared config files pluck adds MCP servers to.
const (
	// ClaudeFile is the project MCP config Claude Code and Copilot CLI read.
	ClaudeFile = ".mcp.json"
	// OpenCodeFile is OpenCode's project config.
	OpenCodeFile = "opencode.json"
)

// Entry is one named server definition to place in a config file.
type Entry struct {
	// File is the config file's path relative to the repo root.
	File string
	// Name is the server's key in the file.
	Name string
	// Value is the server definition as canonical JSON (see Canonical).
	Value []byte
}

// Canonical encodes v as indented JSON with object keys sorted, so the same
// definition always has the same bytes (and the same hash).
func Canonical(v any) ([]byte, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var generic any
	if err := json.Unmarshal(data, &generic); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false) // keep URLs like ?a=1&b=2 readable
	enc.SetIndent("", "  ")
	if err := enc.Encode(generic); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

// containers says where each config file keeps its servers: the path of
// object keys from the top level.
var containers = map[string][]string{
	ClaudeFile:        {"mcpServers"},
	OpenCodeFile:      {"mcp", "servers"},
	OpenCodeJSONCFile: {"mcp", "servers"},
}

// OpenCodeJSONCFile is the commented variant of OpenCode's config, used
// instead of opencode.json when a repo already has it.
const OpenCodeJSONCFile = "opencode.jsonc"

// alternates are the other names a config file may already exist under.
var alternates = map[string]string{OpenCodeFile: OpenCodeJSONCFile}

// Locate returns the config file pluck should edit for file in repoDir: file
// itself, unless it doesn't exist and an alternate name for it does (such as
// opencode.jsonc for opencode.json).
func Locate(repoDir, file string) (string, error) {
	alt, ok := alternates[file]
	if !ok {
		return file, nil
	}
	for _, name := range []string{file, alt} {
		_, err := os.Stat(filepath.Join(repoDir, filepath.FromSlash(name)))
		if err == nil {
			return name, nil
		} else if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
	}
	return file, nil
}

// containerOf returns the path to file's servers object.
func containerOf(file string) ([]string, error) {
	if path, ok := containers[file]; ok {
		return path, nil
	}
	return nil, fmt.Errorf("pluck doesn't know where %s keeps MCP servers", file)
}

// pointer is the JSON Pointer (RFC 6901) for a key path.
func pointer(keys []string) string {
	var b strings.Builder
	for _, k := range keys {
		b.WriteString("/" + strings.NewReplacer("~", "~0", "/", "~1").Replace(k))
	}
	return b.String()
}

// ErrInvalid means a config file can't be read as JSON with a servers
// object where pluck expects one; the user has to fix it.
var ErrInvalid = errors.New("invalid config file")

// ReadFile reads the servers in a config file under repoDir; a missing file
// has none.
func ReadFile(repoDir, file string) (map[string][]byte, error) {
	data, err := os.ReadFile(filepath.Join(repoDir, filepath.FromSlash(file)))
	if errors.Is(err, fs.ErrNotExist) {
		return Read(file, nil)
	} else if err != nil {
		return nil, err
	}
	return Read(file, data)
}

// invalid reports a config file the user has to fix.
func invalid(file, problem string) error {
	return fmt.Errorf("%s: %s; fix the file and re-run: %w", file, problem, ErrInvalid)
}

// emptyConfig is the file pluck creates when a repo has none: just the
// (empty) servers object at the file's container path.
func emptyConfig(keys []string) []byte {
	var b strings.Builder
	b.WriteString("{\n")
	for i, k := range keys {
		fmt.Fprintf(&b, "%s%q: {", strings.Repeat("  ", i+1), k)
		if i < len(keys)-1 {
			b.WriteString("\n")
		}
	}
	for i := len(keys) - 1; i >= 0; i-- {
		if i < len(keys)-1 {
			b.WriteString(strings.Repeat("  ", i+1))
		}
		b.WriteString("}\n")
	}
	b.WriteString("}\n")
	return []byte(b.String())
}

// serversObject walks a standardized document to its servers object. It
// returns nil (no servers) if any level is missing.
func serversObject(file string, std []byte) (map[string]json.RawMessage, error) {
	keys, err := containerOf(file)
	if err != nil {
		return nil, err
	}
	var level map[string]json.RawMessage
	if err := json.Unmarshal(std, &level); err != nil || level == nil {
		return nil, invalid(file, "the top level must be a JSON object")
	}
	for i, k := range keys {
		raw, ok := level[k]
		if !ok {
			return nil, nil
		}
		var next map[string]json.RawMessage
		if err := json.Unmarshal(raw, &next); err != nil || next == nil {
			return nil, invalid(file, strings.Join(keys[:i+1], ".")+" must be a JSON object")
		}
		level = next
	}
	return level, nil
}

// Read parses a config file's contents (JSON with comments allowed) and
// returns each server's definition as canonical JSON. A nil data means the
// file doesn't exist: no servers.
func Read(file string, data []byte) (map[string][]byte, error) {
	servers := map[string][]byte{}
	if data == nil {
		return servers, nil
	}
	std, err := hujson.Standardize(append([]byte(nil), data...))
	if err != nil {
		return nil, invalid(file, "not valid JSON ("+err.Error()+")")
	}
	rawServers, err := serversObject(file, std)
	if err != nil {
		return nil, err
	}
	for name, raw := range rawServers {
		var v any
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, fmt.Errorf("%s: server %s: %w", file, name, err)
		}
		canonical, err := Canonical(v)
		if err != nil {
			return nil, err
		}
		servers[name] = canonical
	}
	return servers, nil
}

// Change sets (Value non-nil) or removes (Value nil) one server.
type Change struct {
	Name  string
	Value []byte
}

// Edit applies changes to a config file's contents, keeping every other byte
// (comments, formatting, other servers and keys) as it was. A nil data means
// the file doesn't exist yet: Edit starts from an empty config. It reports
// whether the result holds nothing but an empty servers object.
func Edit(file string, data []byte, changes []Change) (out []byte, empty bool, err error) {
	keys, err := containerOf(file)
	if err != nil {
		return nil, false, err
	}
	if data == nil {
		data = emptyConfig(keys)
	}
	if _, err := Read(file, data); err != nil {
		return nil, false, err
	}
	// Edit Windows line endings as \n and restore them afterwards.
	crlf := bytes.Contains(data, []byte("\r\n"))
	if crlf {
		data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	}
	v, err := hujson.Parse(data)
	if err != nil {
		return nil, false, invalid(file, "not valid JSON ("+err.Error()+")")
	}
	prefix := pointer(keys)
	existing := map[string]bool{}
	trailingComma := false
	if servers := v.Find(prefix); servers != nil {
		if obj, ok := servers.Value.(*hujson.Object); ok {
			if n := len(obj.Members); n > 0 {
				trailingComma = obj.Members[n-1].Value.AfterExtra != nil
			}
			for _, m := range obj.Members {
				if name, ok := m.Name.Value.(hujson.Literal); ok {
					existing[name.String()] = true
				}
			}
		}
	}
	// Add any missing levels of the container path, outermost first.
	firstMissing := len(keys) // index of the first level pluck adds
	var ops []map[string]any
	for i := range keys {
		if v.Find(pointer(keys[:i+1])) == nil {
			if firstMissing == len(keys) {
				firstMissing = i
			}
			ops = append(ops, map[string]any{"op": "add", "path": pointer(keys[:i+1]), "value": map[string]any{}})
		}
	}
	for _, c := range changes {
		ptr := prefix + pointer([]string{c.Name})
		exists := v.Find(ptr) != nil
		switch {
		case c.Value == nil && exists:
			ops = append(ops, map[string]any{"op": "remove", "path": ptr})
		case c.Value != nil:
			op := "add"
			if exists {
				op = "replace"
			}
			ops = append(ops, map[string]any{"op": op, "path": ptr, "value": json.RawMessage(c.Value)})
		}
	}
	if len(ops) > 0 {
		patch, err := json.Marshal(ops)
		if err != nil {
			return nil, false, err
		}
		if err := v.Patch(patch); err != nil {
			return nil, false, fmt.Errorf("editing %s: %w", file, err)
		}
		if err := tidy(&v, keys, changes, existing, firstMissing); err != nil {
			return nil, false, fmt.Errorf("editing %s: %w", file, err)
		}
		keepTrailingComma(&v, prefix, trailingComma)
	}
	out = v.Pack()
	if crlf {
		out = bytes.ReplaceAll(out, []byte("\n"), []byte("\r\n"))
	}
	empty, err = onlyEmptyContainer(file, keys, bytes.ReplaceAll(out, []byte("\r\n"), []byte("\n")))
	return out, empty, err
}

// onlyEmptyContainer reports whether a config holds nothing but the
// container path ending in an empty servers object.
func onlyEmptyContainer(file string, keys []string, data []byte) (bool, error) {
	std, err := hujson.Standardize(append([]byte(nil), data...))
	if err != nil {
		return false, err
	}
	var level map[string]json.RawMessage
	if err := json.Unmarshal(std, &level); err != nil {
		return false, invalid(file, "the top level must be a JSON object")
	}
	for _, k := range keys {
		raw, ok := level[k]
		if len(level) != 1 || !ok {
			return false, nil
		}
		level = nil
		if err := json.Unmarshal(raw, &level); err != nil {
			return false, nil
		}
	}
	return len(level) == 0, nil
}

// tidy lays out what Edit changed so it reads like hand-written JSON:
// container levels pluck added on their own lines, each server value it set
// indented to match its neighbours, each new server on its own line, and the
// closing brace of a previously empty servers object back on its own line.
// Nothing else in the file is touched.
func tidy(v *hujson.Value, keys []string, changes []Change, existing map[string]bool, firstMissing int) error {
	obj, ok := v.Value.(*hujson.Object)
	if !ok {
		return fmt.Errorf("the top level must be a JSON object")
	}
	indent := ""
	for i, key := range keys {
		m := findMember(obj, key)
		if m == nil {
			return nil
		}
		memberIndent, ok := lineIndent(m.Name.BeforeExtra)
		if !ok {
			memberIndent = indent + "  "
		}
		if i >= firstMissing {
			m.Name.BeforeExtra = onNewLine(m.Name.BeforeExtra, memberIndent)
			m.Value.BeforeExtra = hujson.Extra(" ")
			if !bytes.Contains(obj.AfterExtra, []byte("\n")) {
				obj.AfterExtra = hujson.Extra("\n" + indent)
			}
		}
		next, ok := m.Value.Value.(*hujson.Object)
		if !ok {
			return fmt.Errorf("%s must be a JSON object", strings.Join(keys[:i+1], "."))
		}
		obj, indent = next, memberIndent
	}
	servers, parentIndent := obj, indent
	memberIndent := parentIndent + "  "
	for _, m := range servers.Members {
		if name, ok := m.Name.Value.(hujson.Literal); ok && existing[name.String()] {
			if ind, ok := lineIndent(m.Name.BeforeExtra); ok {
				memberIndent = ind
				break
			}
		}
	}
	set := map[string][]byte{}
	for _, c := range changes {
		if c.Value != nil {
			set[c.Name] = c.Value
		}
	}
	for i := range servers.Members {
		m := &servers.Members[i]
		name, ok := m.Name.Value.(hujson.Literal)
		if !ok {
			continue
		}
		value, isSet := set[name.String()]
		if !isSet {
			continue
		}
		indent := memberIndent
		if existing[name.String()] {
			if ind, ok := lineIndent(m.Name.BeforeExtra); ok {
				indent = ind
			}
		} else {
			m.Name.BeforeExtra = onNewLine(m.Name.BeforeExtra, indent)
		}
		var buf bytes.Buffer
		if err := json.Indent(&buf, value, indent, "  "); err != nil {
			return err
		}
		formatted, err := hujson.Parse(buf.Bytes())
		if err != nil {
			return err
		}
		formatted.BeforeExtra = hujson.Extra(" ")
		formatted.AfterExtra = m.Value.AfterExtra
		m.Value = formatted
	}
	switch {
	case len(servers.Members) == 0:
		// Every server is gone: collapse to {} rather than leave a blank line.
		if strings.TrimSpace(string(servers.AfterExtra)) == "" {
			servers.AfterExtra = nil
		}
	case len(existing) == 0 && !bytes.Contains(servers.AfterExtra, []byte("\n")):
		servers.AfterExtra = hujson.Extra("\n" + parentIndent)
	}
	v.UpdateOffsets()
	return nil
}

// findMember returns obj's member named key, or nil.
func findMember(obj *hujson.Object, key string) *hujson.ObjectMember {
	for i := range obj.Members {
		if name, ok := obj.Members[i].Name.Value.(hujson.Literal); ok && name.String() == key {
			return &obj.Members[i]
		}
	}
	return nil
}

// keepTrailingComma puts back a trailing comma after the last server if the
// user's file had one (hujson drops it when the member after it goes away).
func keepTrailingComma(v *hujson.Value, prefix string, had bool) {
	servers := v.Find(prefix)
	if !had || servers == nil {
		return
	}
	obj, ok := servers.Value.(*hujson.Object)
	if !ok || len(obj.Members) == 0 {
		return
	}
	last := &obj.Members[len(obj.Members)-1]
	if last.Value.AfterExtra == nil {
		last.Value.AfterExtra = hujson.Extra{}
	}
	v.UpdateOffsets()
}

// lineIndent returns the whitespace after the last newline in extra, if
// extra contains a newline followed only by spaces or tabs.
func lineIndent(extra hujson.Extra) (string, bool) {
	s := string(extra)
	i := strings.LastIndex(s, "\n")
	if i < 0 || strings.Trim(s[i+1:], " \t") != "" {
		return "", false
	}
	return s[i+1:], true
}

// onNewLine makes extra end with a newline and indent, keeping any comments
// it already holds.
func onNewLine(extra hujson.Extra, indent string) hujson.Extra {
	s := strings.TrimRight(string(extra), " \t")
	if !strings.HasSuffix(s, "\n") {
		s += "\n"
	}
	return hujson.Extra(s + indent)
}
