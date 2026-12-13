package oauthas

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"unicode/utf8"
)

// Field is one app field of the device grant: a hint the script sends, or a value the approving person
// enters. Type is string (Min/Max bound the length in characters), enum (one of Enum), int (Min/Max
// bound the value; 0 = no bound) or bool.
type Field struct {
	Name     string   `json:"name"`
	Label    string   `json:"label"`
	Type     string   `json:"type"`
	Required bool     `json:"required"`
	Enum     []string `json:"enum,omitempty"`
	Min      int      `json:"min,omitempty"`
	Max      int      `json:"max,omitempty"`
}

// Schema is an ordered list of fields.
type Schema []Field

// FieldError names the field and the rule a value broke.
type FieldError struct{ Field, Rule, Detail string }

func (e *FieldError) Error() string { return e.Detail }

var reservedHints = []string{"client_id", "scope"}

func (s Schema) check() error {
	var errs []error
	seen := map[string]bool{}
	for _, f := range s {
		switch {
		case f.Name == "" || seen[f.Name] || slices.Contains(reservedHints, f.Name):
			errs = append(errs, fmt.Errorf("oauthas: field name %q is empty, repeated or reserved", f.Name))
		case !slices.Contains([]string{"string", "enum", "int", "bool"}, f.Type):
			errs = append(errs, fmt.Errorf("oauthas: field %q: type must be string, enum, int or bool", f.Name))
		case f.Type == "enum" && len(f.Enum) == 0:
			errs = append(errs, fmt.Errorf("oauthas: enum field %q needs values", f.Name))
		}
		seen[f.Name] = true
	}
	return errors.Join(errs...)
}

func (s Schema) field(name string) (Field, bool) {
	i := slices.IndexFunc(s, func(f Field) bool { return f.Name == name })
	if i < 0 {
		return Field{}, false
	}
	return s[i], true
}

func (f Field) bounds(n int, what string) *FieldError {
	if f.Min != 0 && n < f.Min || f.Max != 0 && n > f.Max {
		return &FieldError{f.Name, "range", fmt.Sprintf("%s: %s must be between %d and %d.", f.Label, what, f.Min, f.Max)}
	}
	return nil
}

// validate checks one decoded JSON value and returns it normalised.
func (f Field) validate(v any) (any, *FieldError) {
	switch f.Type {
	case "string", "enum":
		str, ok := v.(string)
		if !ok {
			return nil, &FieldError{f.Name, "type", f.Label + " must be text."}
		}
		if f.Type == "enum" {
			if !slices.Contains(f.Enum, str) {
				return nil, &FieldError{f.Name, "enum", fmt.Sprintf("%s must be one of %v.", f.Label, f.Enum)}
			}
			return str, nil
		}
		if e := f.bounds(utf8.RuneCountInString(str), "its length"); e != nil {
			return nil, e
		}
		return str, nil
	case "int":
		n, ok := v.(float64)
		if !ok || n != math.Trunc(n) || math.Abs(n) > 1<<53 {
			return nil, &FieldError{f.Name, "type", f.Label + " must be a whole number."}
		}
		if e := f.bounds(int(n), "the value"); e != nil {
			return nil, e
		}
		return int64(n), nil
	default:
		b, ok := v.(bool)
		if !ok {
			return nil, &FieldError{f.Name, "type", f.Label + " must be true or false."}
		}
		return b, nil
	}
}

// Validate checks values against the schema: unknown fields, missing required ones, types and bounds.
func (s Schema) Validate(values map[string]any) (map[string]any, *FieldError) {
	out := map[string]any{}
	for k := range values {
		if _, ok := s.field(k); !ok {
			return nil, &FieldError{k, "unknown-field", "The field " + k + " is not part of this form; remove it."}
		}
	}
	for _, f := range s {
		v, ok := values[f.Name]
		if !ok || v == nil {
			if f.Required {
				return nil, &FieldError{f.Name, "required", f.Label + " is required."}
			}
			continue
		}
		nv, err := f.validate(v)
		if err != nil {
			return nil, err
		}
		out[f.Name] = nv
	}
	return out, nil
}

// parseForm converts form strings to typed values (hints arrive as a form).
func (s Schema) parseForm(values map[string]string) (map[string]any, *FieldError) {
	in := map[string]any{}
	for k, v := range values {
		f, ok := s.field(k)
		if !ok {
			return nil, &FieldError{k, "unknown-field", "The hint " + k + " is not accepted."}
		}
		switch f.Type {
		case "int":
			n, err := strconv.Atoi(v)
			if err != nil {
				return nil, &FieldError{k, "type", f.Label + " must be a whole number."}
			}
			in[k] = float64(n)
		case "bool":
			b, err := strconv.ParseBool(v)
			if err != nil {
				return nil, &FieldError{k, "type", f.Label + " must be true or false."}
			}
			in[k] = b
		default:
			in[k] = v
		}
	}
	return s.Validate(in)
}
