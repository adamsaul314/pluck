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

// ClaudeFile is the project MCP config Claude Code and Copilot CLI read.
const ClaudeFile = ".mcp.json"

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

// ErrInvalid means a config file can't be read as JSON with an mcpServers
// object; the user has to fix it.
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

// emptyConfig is the file pluck creates when a repo has none.
const emptyConfig = "{\n  \"mcpServers\": {}\n}\n"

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
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(std, &doc); err != nil {
		return nil, invalid(file, "the top level must be a JSON object")
	}
	var mcpServers map[string]json.RawMessage
	if raw, ok := doc["mcpServers"]; ok {
		if err := json.Unmarshal(raw, &mcpServers); err != nil || mcpServers == nil && string(raw) != "null" {
			return nil, invalid(file, "mcpServers must be a JSON object")
		}
	}
	for name, raw := range mcpServers {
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
// whether the result holds nothing but an empty mcpServers object.
func Edit(file string, data []byte, changes []Change) (out []byte, empty bool, err error) {
	if data == nil {
		data = []byte(emptyConfig)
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
	existing := map[string]bool{}
	trailingComma := false
	if servers := v.Find("/mcpServers"); servers != nil {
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
	addedKey := v.Find("/mcpServers") == nil
	var ops []map[string]any
	if addedKey {
		ops = append(ops, map[string]any{"op": "add", "path": "/mcpServers", "value": map[string]any{}})
	}
	for _, c := range changes {
		ptr := "/mcpServers/" + escapePointer(c.Name)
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
		if err := tidy(&v, changes, existing, addedKey); err != nil {
			return nil, false, fmt.Errorf("editing %s: %w", file, err)
		}
		keepTrailingComma(&v, trailingComma)
	}
	out = v.Pack()
	if crlf {
		out = bytes.ReplaceAll(out, []byte("\n"), []byte("\r\n"))
	}
	std, err := hujson.Standardize(bytes.ReplaceAll(out, []byte("\r\n"), []byte("\n")))
	if err != nil {
		return nil, false, err
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(std, &doc); err != nil {
		return nil, false, fmt.Errorf("%s: %w", file, err)
	}
	var servers map[string]json.RawMessage
	_ = json.Unmarshal(doc["mcpServers"], &servers)
	return out, len(doc) == 1 && len(servers) == 0, nil
}

// tidy lays out the servers Edit set so they read like hand-written JSON:
// each value indented to match its neighbours, each new member on its own
// line, and the closing brace of a previously empty mcpServers object back
// on its own line. Nothing else in the file is touched.
func tidy(v *hujson.Value, changes []Change, existing map[string]bool, addedKey bool) error {
	root, ok := v.Value.(*hujson.Object)
	if !ok {
		return fmt.Errorf("the top level must be a JSON object")
	}
	var parent *hujson.ObjectMember
	for i := range root.Members {
		if name, ok := root.Members[i].Name.Value.(hujson.Literal); ok && name.String() == "mcpServers" {
			parent = &root.Members[i]
		}
	}
	if parent == nil {
		return nil
	}
	servers, ok := parent.Value.Value.(*hujson.Object)
	if !ok {
		return fmt.Errorf("mcpServers must be a JSON object")
	}
	parentIndent, ok := lineIndent(parent.Name.BeforeExtra)
	if !ok {
		parentIndent = "  "
	}
	if addedKey {
		// pluck added mcpServers to a file without it (e.g. "{}"): put it on
		// its own line and the closing brace back on one too.
		parent.Name.BeforeExtra = onNewLine(parent.Name.BeforeExtra, parentIndent)
		parent.Value.BeforeExtra = hujson.Extra(" ")
		if !bytes.Contains(root.AfterExtra, []byte("\n")) {
			root.AfterExtra = hujson.Extra("\n")
		}
	}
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

// keepTrailingComma puts back a trailing comma after the last server if the
// user's file had one (hujson drops it when the member after it goes away).
func keepTrailingComma(v *hujson.Value, had bool) {
	servers := v.Find("/mcpServers")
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

// escapePointer escapes a key for use in a JSON Pointer (RFC 6901).
func escapePointer(key string) string {
	return strings.NewReplacer("~", "~0", "/", "~1").Replace(key)
}
