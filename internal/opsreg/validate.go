package opsreg

// A small JSON Schema (2020-12 subset) validator: the subset the registry
// uses, ported from lumi-spec go/ops/schema_test.go. Keywords outside the
// subset fail loudly so the contract cannot silently use something the
// CLI does not check.

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"sync"
)

var knownKeywords = map[string]bool{
	"$schema": true, "$id": true, "$defs": true, "$ref": true, "title": true, "description": true,
	"type": true, "enum": true, "const": true, "properties": true, "required": true, "additionalProperties": true,
	"items": true, "minItems": true, "maxItems": true, "minLength": true, "maxLength": true, "pattern": true,
	"minimum": true, "maximum": true, "oneOf": true, "anyOf": true, "propertyNames": true,
	"minProperties": true, "maxProperties": true,
}

var (
	reMu    sync.Mutex
	reCache = map[string]*regexp.Regexp{}
)

func compiled(p string) (*regexp.Regexp, error) {
	reMu.Lock()
	defer reMu.Unlock()
	if re, ok := reCache[p]; ok {
		return re, nil
	}
	re, err := regexp.Compile(p)
	if err != nil {
		return nil, err
	}
	reCache[p] = re
	return re, nil
}

type validator struct{ r *Registry }

func jsonType(x any) string {
	switch t := x.(type) {
	case nil:
		return "null"
	case bool:
		return "boolean"
	case float64:
		if t == math.Trunc(t) {
			return "integer"
		}
		return "number"
	case string:
		return "string"
	case []any:
		return "array"
	case map[string]any:
		return "object"
	}
	return "?"
}

func (v *validator) validate(s any, x any, at string) error {
	if b, ok := s.(bool); ok {
		if !b {
			return fmt.Errorf("%s: not allowed", at)
		}
		return nil
	}
	sm, ok := s.(map[string]any)
	if !ok {
		return fmt.Errorf("%s: schema is not an object", at)
	}
	for k := range sm {
		if !knownKeywords[k] {
			return fmt.Errorf("%s: unsupported schema keyword %q", at, k)
		}
	}
	if ref, ok := sm["$ref"].(string); ok {
		t, err := v.r.resolveRef(ref)
		if err != nil {
			return err
		}
		if err := v.validate(t, x, at); err != nil {
			return err
		}
	}
	if ty, ok := sm["type"].(string); ok {
		jt := jsonType(x)
		if !(jt == ty || (ty == "number" && jt == "integer")) {
			return fmt.Errorf("%s: want %s, got %s", at, ty, jt)
		}
	}
	if en, ok := sm["enum"].([]any); ok {
		found := false
		for _, e := range en {
			if fmt.Sprint(e) == fmt.Sprint(x) && jsonType(e) == jsonType(x) {
				found = true
			}
		}
		if !found {
			return fmt.Errorf("%s: %v is not one of %v", at, x, en)
		}
	}
	if c, ok := sm["const"]; ok && fmt.Sprint(c) != fmt.Sprint(x) {
		return fmt.Errorf("%s: want %v", at, c)
	}
	switch t := x.(type) {
	case string:
		n := len([]rune(t))
		if m, ok := sm["minLength"].(float64); ok && n < int(m) {
			return fmt.Errorf("%s: shorter than %v", at, m)
		}
		if m, ok := sm["maxLength"].(float64); ok && n > int(m) {
			return fmt.Errorf("%s: longer than %v", at, m)
		}
		if p, ok := sm["pattern"].(string); ok {
			re, err := compiled(p)
			if err != nil {
				return fmt.Errorf("%s: pattern %q: %v", at, p, err)
			}
			if !re.MatchString(t) {
				return fmt.Errorf("%s: %q does not match %s", at, t, p)
			}
		}
	case float64:
		if m, ok := sm["minimum"].(float64); ok && t < m {
			return fmt.Errorf("%s: %v < %v", at, t, m)
		}
		if m, ok := sm["maximum"].(float64); ok && t > m {
			return fmt.Errorf("%s: %v > %v", at, t, m)
		}
	case []any:
		if m, ok := sm["minItems"].(float64); ok && len(t) < int(m) {
			return fmt.Errorf("%s: fewer than %v items", at, m)
		}
		if m, ok := sm["maxItems"].(float64); ok && len(t) > int(m) {
			return fmt.Errorf("%s: more than %v items", at, m)
		}
		if it, ok := sm["items"]; ok {
			for i, e := range t {
				if err := v.validate(it, e, fmt.Sprintf("%s[%d]", at, i)); err != nil {
					return err
				}
			}
		}
	case map[string]any:
		if m, ok := sm["minProperties"].(float64); ok && len(t) < int(m) {
			return fmt.Errorf("%s: fewer than %v properties", at, m)
		}
		if m, ok := sm["maxProperties"].(float64); ok && len(t) > int(m) {
			return fmt.Errorf("%s: more than %v properties", at, m)
		}
		if req, ok := sm["required"].([]any); ok {
			for _, r := range req {
				if _, ok := t[r.(string)]; !ok {
					return fmt.Errorf("%s: missing %q", at, r)
				}
			}
		}
		props, _ := sm["properties"].(map[string]any)
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if pn, ok := sm["propertyNames"]; ok {
				if err := v.validate(pn, k, at+"{"+k+"}"); err != nil {
					return err
				}
			}
			if ps, ok := props[k]; ok {
				if err := v.validate(ps, t[k], at+"."+k); err != nil {
					return err
				}
				continue
			}
			if ap, ok := sm["additionalProperties"]; ok {
				if err := v.validate(ap, t[k], at+"."+k); err != nil {
					return fmt.Errorf("%s: unexpected property %q", at, k)
				}
			}
		}
	}
	if one, ok := sm["oneOf"].([]any); ok {
		n := 0
		var last error
		for _, o := range one {
			if err := v.validate(o, x, at); err == nil {
				n++
			} else {
				last = err
			}
		}
		if n != 1 {
			if n == 0 {
				return fmt.Errorf("%s: matches no allowed shape (%v)", at, last)
			}
			return fmt.Errorf("%s: matches %d shapes of oneOf", at, n)
		}
	}
	if anyOf, ok := sm["anyOf"].([]any); ok {
		okAny := false
		var last error
		for _, o := range anyOf {
			if err := v.validate(o, x, at); err == nil {
				okAny = true
			} else {
				last = err
			}
		}
		if !okAny {
			return fmt.Errorf("%s: matches no allowed shape (%v)", at, last)
		}
	}
	return nil
}
