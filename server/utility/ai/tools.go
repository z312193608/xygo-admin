// Package ai exposes the site's configured model and read-only business tools.
package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
)

// Parameter describes a scalar argument. Handlers receive string, int64 or bool.
// Enum is available for string parameters.
type Parameter struct {
	Type        string
	Description string
	Enum        []string
	Required    bool
}

// Tool is a read-only capability. Authorize checks module and tool access.
// Handler must honor ctx and enforce row/field visibility just like the business page.
type Tool struct {
	Module, Name, Description string
	Parameters                map[string]Parameter
	Authorize                 func(context.Context) bool
	Handler                   func(context.Context, map[string]any) (any, error)
}

type ToolResult struct {
	Name  string `json:"name"`
	Data  any    `json:"data"`
	Error string `json:"error"`
}

type Answer struct {
	Text    string       `json:"text"`
	Results []ToolResult `json:"results"`
}

var identifier = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
var registry = struct {
	sync.RWMutex
	tools map[string]Tool
}{tools: make(map[string]Tool)}

// RegisterTool registers a module tool during startup and panics on invalid declarations.
// Tool names are unique across the process, including addons.
func RegisterTool(t Tool) {
	if !identifier.MatchString(t.Module) || !identifier.MatchString(t.Name) || strings.TrimSpace(t.Description) == "" || t.Authorize == nil || t.Handler == nil {
		panic("ai: invalid tool declaration")
	}
	params := make(map[string]Parameter, len(t.Parameters))
	for name, p := range t.Parameters {
		if !identifier.MatchString(name) {
			panic("ai: invalid parameter name in " + t.Name)
		}
		switch p.Type {
		case "int", "integer":
			p.Type = "integer"
		case "bool", "boolean":
			p.Type = "boolean"
		case "string":
		default:
			panic("ai: invalid parameter type in " + t.Name)
		}
		if len(p.Enum) > 0 && p.Type != "string" {
			panic("ai: enum requires a string parameter in " + t.Name)
		}
		p.Enum = slices.Clone(p.Enum)
		params[name] = p
	}
	t.Parameters = params
	registry.Lock()
	defer registry.Unlock()
	if _, exists := registry.tools[t.Name]; exists {
		panic("ai: duplicate tool name " + t.Name)
	}
	registry.tools[t.Name] = t
}

func registered(module string) []Tool {
	registry.RLock()
	defer registry.RUnlock()
	var candidates []Tool
	for _, t := range registry.tools {
		if module == "" || t.Module == module {
			candidates = append(candidates, t)
		}
	}
	return candidates
}

// Modules lists module keys for which the current user can use a registered tool.
func Modules(ctx context.Context) []string {
	seen := make(map[string]bool)
	keys := []string{}
	for _, t := range registered("") {
		if !seen[t.Module] && t.Authorize(ctx) {
			seen[t.Module] = true
			keys = append(keys, t.Module)
		}
	}
	sort.Strings(keys)
	return keys
}

func available(ctx context.Context, module string) []Tool {
	if !identifier.MatchString(module) {
		return nil
	}
	candidates := registered(module)
	allowed := candidates[:0]
	for _, t := range candidates {
		if t.Authorize(ctx) {
			allowed = append(allowed, t)
		}
	}
	sort.Slice(allowed, func(i, j int) bool { return allowed[i].Name < allowed[j].Name })
	return allowed
}

type toolDefinition struct {
	Type     string `json:"type"`
	Function struct {
		Name        string         `json:"name"`
		Description string         `json:"description"`
		Parameters  map[string]any `json:"parameters"`
	} `json:"function"`
}

func (t Tool) definition() toolDefinition {
	props := make(map[string]any, len(t.Parameters))
	var required []string
	for name, p := range t.Parameters {
		prop := map[string]any{"type": p.Type, "description": p.Description}
		if len(p.Enum) > 0 {
			prop["enum"] = p.Enum
		}
		props[name] = prop
		if p.Required {
			required = append(required, name)
		}
	}
	schema := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		sort.Strings(required)
		schema["required"] = required
	}
	def := toolDefinition{Type: "function"}
	def.Function.Name = t.Name
	def.Function.Description = t.Description
	def.Function.Parameters = schema
	return def
}

func (t Tool) arguments(input string) (map[string]any, error) {
	var values map[string]json.RawMessage
	if len(input) > 8*1024 || json.Unmarshal([]byte(input), &values) != nil || values == nil {
		return nil, errors.New("工具参数必须是有效的 JSON 对象")
	}
	args := make(map[string]any, len(values))
	for name, raw := range values {
		p, ok := t.Parameters[name]
		if !ok {
			return nil, errors.New("工具包含未声明的参数")
		}
		var dest any
		switch p.Type {
		case "string":
			dest = new(string)
		case "integer":
			dest = new(int64)
		case "boolean":
			dest = new(bool)
		}
		if string(raw) == "null" || json.Unmarshal(raw, dest) != nil {
			return nil, fmt.Errorf("参数 %s 类型不正确", name)
		}
		switch v := dest.(type) {
		case *string:
			if len(p.Enum) > 0 && !slices.Contains(p.Enum, *v) {
				return nil, fmt.Errorf("参数 %s 不在允许范围内", name)
			}
			args[name] = *v
		case *int64:
			args[name] = *v
		case *bool:
			args[name] = *v
		}
	}
	for name, p := range t.Parameters {
		if _, ok := args[name]; p.Required && !ok {
			return nil, fmt.Errorf("缺少参数 %s", name)
		}
	}
	return args, nil
}
