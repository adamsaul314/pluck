package plugin

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
)

// MCPFile is the name of a package's MCP server definitions.
const MCPFile = "mcp.json"

// MCPServer is one MCP server a package provides.
type MCPServer struct {
	Name string
	// Type is "stdio" (a local command) or "http" (a remote URL).
	Type    string
	Command string
	Args    []string
	Env     map[string]string
	URL     string
	Headers map[string]string
}

type mcpFile struct {
	MCPServers map[string]mcpServerJSON `json:"mcpServers"`
}

type mcpServerJSON struct {
	Type    string            `json:"type"`
	Command string            `json:"command"`
	Args    []string          `json:"args"`
	Env     map[string]string `json:"env"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers"`
}

var (
	unknownJSONField = regexp.MustCompile(`unknown field "([^"]+)"`)
	placeholder      = regexp.MustCompile(`\$\{[^}]*\}`)
	barePlaceholder  = regexp.MustCompile(`\$([A-Za-z_][A-Za-z0-9_]*)`)
	// EnvPlaceholder is the one placeholder form MCP servers may use, ${VAR};
	// adapters translate it into their harness's syntax.
	EnvPlaceholder = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)
)

func loadMCP(data []byte) ([]MCPServer, error) {
	var f mcpFile
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		if m := unknownJSONField.FindStringSubmatch(err.Error()); m != nil {
			return nil, fmt.Errorf("%s: unknown field %q: servers allow only type, command, args, env, url, headers", MCPFile, m[1])
		}
		return nil, fmt.Errorf("%s: not valid JSON in the mcpServers shape: %w", MCPFile, err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%s: unexpected content after the JSON object", MCPFile)
	}
	var servers []MCPServer
	for _, name := range slices.Sorted(maps.Keys(f.MCPServers)) {
		s := f.MCPServers[name]
		server := MCPServer{
			Name: name, Type: s.Type, Command: s.Command, Args: s.Args,
			Env: s.Env, URL: s.URL, Headers: s.Headers,
		}
		if err := server.validate(); err != nil {
			return nil, fmt.Errorf("%s: %w", MCPFile, err)
		}
		servers = append(servers, server)
	}
	return servers, nil
}

// validate checks a server uses only what every harness can express.
func (s MCPServer) validate() error {
	if !ValidName(s.Name) {
		return fmt.Errorf("server %q: invalid name: use lowercase letters, digits and single hyphens", s.Name)
	}
	hasLocal := s.Command != "" || s.Args != nil || s.Env != nil
	hasRemote := s.URL != "" || s.Headers != nil
	switch s.Type {
	case "":
		return fmt.Errorf("server %s: type is required: use \"stdio\" or \"http\"", s.Name)
	case "stdio":
		if hasRemote {
			return fmt.Errorf("server %s: stdio servers use command, args and env, not url or headers", s.Name)
		}
		if s.Command == "" {
			return fmt.Errorf("server %s: stdio servers need a command", s.Name)
		}
	case "http":
		if hasLocal {
			return fmt.Errorf("server %s: http servers use url and headers, not command, args or env", s.Name)
		}
		if s.URL == "" {
			return fmt.Errorf("server %s: http servers need a url", s.Name)
		}
	default:
		return fmt.Errorf("server %s: type must be \"stdio\" or \"http\", not %q", s.Name, s.Type)
	}
	values := slices.Concat([]string{s.Command, s.URL}, s.Args, slices.Collect(maps.Values(s.Env)), slices.Collect(maps.Values(s.Headers)))
	for _, v := range values {
		if m := barePlaceholder.FindStringSubmatch(v); m != nil {
			return fmt.Errorf("server %s: %q isn't portable: write it as ${%s}", s.Name, m[0], m[1])
		}
		for _, ref := range placeholder.FindAllString(v, -1) {
			if EnvPlaceholder.FindString(ref) != ref {
				return fmt.Errorf("server %s: %q isn't portable: use a plain ${VAR} placeholder, which every harness can fill from the environment", s.Name, ref)
			}
		}
	}
	return nil
}
