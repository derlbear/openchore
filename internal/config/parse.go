package config

import (
	"bytes"
	"errors"
	"io"
	"reflect"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

const MaxYAMLBytes = 256 << 10

var settingName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
var originPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

type FieldError struct {
	Path string `json:"path"`
	Code string `json:"code"`
}

func (e *FieldError) Error() string { return e.Path + ": " + strings.ReplaceAll(e.Code, "_", " ") }

func fieldError(path, code string) *FieldError { return &FieldError{Path: path, Code: code} }

func Parse(data []byte) (*Config, error) {
	if len(data) > MaxYAMLBytes {
		return nil, fieldError("yaml", "too_large")
	}
	d := yaml.NewDecoder(bytes.NewReader(data))
	var doc, extra yaml.Node
	if err := d.Decode(&doc); err != nil || len(doc.Content) != 1 {
		return nil, fieldError("yaml", "syntax")
	}
	if err := d.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, fieldError("yaml", "single_document")
	}
	root := doc.Content[0]
	remaining := 16000
	if err := checkNode(root, reflect.TypeFor[Config](), "", 0, &remaining); err != nil {
		return nil, err
	}
	var cfg Config
	if root.Decode(&cfg) != nil {
		return nil, fieldError("yaml", "type")
	}
	cfg.document = root
	return &cfg, nil
}

func checkNode(n *yaml.Node, typ reflect.Type, path string, depth int, remaining *int) error {
	*remaining = *remaining - 1
	if depth > 16 || *remaining < 0 {
		return fieldError(path, "too_complex")
	}
	if n.Anchor != "" || n.Kind == yaml.AliasNode || n.Style&yaml.TaggedStyle != 0 {
		return fieldError(path, "unsafe_yaml")
	}
	isPointer := typ.Kind() == reflect.Pointer
	if isPointer {
		typ = typ.Elem()
	}
	if n.Tag == "!!null" {
		if isPointer || typ.Kind() == reflect.Slice || typ.Kind() == reflect.Map || pathIsNullable(path) {
			return nil
		}
		return fieldError(displayPath(path), "type")
	}
	switch typ.Kind() {
	case reflect.Struct, reflect.Map:
		if n.Kind != yaml.MappingNode || n.Tag != "!!map" {
			return fieldError(displayPath(path), "type")
		}
		fields := make(map[string]reflect.Type)
		if typ.Kind() == reflect.Struct {
			for i := range typ.NumField() {
				f := typ.Field(i)
				if key, _, _ := strings.Cut(f.Tag.Get("yaml"), ","); key != "" {
					fields[key] = f.Type
				}
			}
		}
		seen := map[string]bool{}
		for i := 0; i < len(n.Content); i += 2 {
			key, value := n.Content[i], n.Content[i+1]
			if key.Kind != yaml.ScalarNode || key.Tag != "!!str" || key.Anchor != "" ||
				key.Style&yaml.TaggedStyle != 0 || !settingName.MatchString(key.Value) {
				return fieldError(displayPath(path), "invalid_key")
			}
			child := key.Value
			if path != "" {
				child = path + "." + child
			}
			if seen[key.Value] {
				return fieldError(child, "duplicate_key")
			}
			seen[key.Value] = true
			var subtype reflect.Type
			if typ.Kind() == reflect.Map {
				subtype = typ.Elem()
			} else {
				subtype = fields[key.Value]
			}
			if subtype == nil {
				return fieldError(child, "unknown_field")
			}
			if err := checkNode(value, subtype, child, depth+1, remaining); err != nil {
				return err
			}
		}
	case reflect.Slice:
		if n.Kind != yaml.SequenceNode || n.Tag != "!!seq" {
			return fieldError(path, "type")
		}
		for i, child := range n.Content {
			if err := checkNode(child, typ.Elem(), itemPath(path, i), depth+1, remaining); err != nil {
				return err
			}
		}
	default:
		if n.Kind != yaml.ScalarNode || n.Decode(reflect.New(typ).Interface()) != nil {
			return fieldError(path, "type")
		}
	}
	return nil
}

func pathIsNullable(path string) bool {
	for _, field := range []string{".stock", ".age", ".specific_date", ".start_date", ".end_date", ".recurrence_start", ".available_at", ".due_by"} {
		if strings.HasSuffix(path, field) {
			return true
		}
	}
	return false
}

func displayPath(path string) string {
	if path == "" {
		return "yaml"
	}
	return path
}

func (c *Config) node(name string) *yaml.Node { return nodeField(c.document, name) }

func nodeField(n *yaml.Node, name string) *yaml.Node {
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i < len(n.Content); i += 2 {
		if n.Content[i].Value == name {
			return n.Content[i+1]
		}
	}
	return nil
}

func nodeItem(n *yaml.Node, i int) *yaml.Node {
	if n != nil && i < len(n.Content) {
		return n.Content[i]
	}
	return nil
}
