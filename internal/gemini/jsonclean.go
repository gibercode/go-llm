package gemini

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"unicode"
)

var ErrInvalidJSON = errors.New("gemini: model output is not valid JSON")

// CleanJSON convierte la salida del modelo en un JSON válido y sanitizado:
// quita fences de markdown y texto alrededor, valida, y limpia cada string
// (UTF-8 válido, sin caracteres de control). Conserva el orden de las claves.
func CleanJSON(raw string) (json.RawMessage, error) {
	s := strings.TrimSpace(strings.TrimPrefix(raw, "\uFEFF"))
	s = stripFences(s)
	s = extractJSON(s)

	v, err := parse(s)
	if err != nil {
		return nil, ErrInvalidJSON
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(unwrapText(sanitize(v))); err != nil {
		return nil, ErrInvalidJSON
	}
	return json.RawMessage(bytes.TrimSpace(buf.Bytes())), nil
}

func stripFences(s string) string {
	if !strings.HasPrefix(s, "```") {
		return s
	}
	s = strings.TrimPrefix(s, "```")
	if i := strings.IndexByte(s, '\n'); i >= 0 { // descarta "json" del fence
		s = s[i+1:]
	}
	return strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "```"))
}

// extractJSON recorta texto basura antes/después del primer { o [ y el último } o ].
func extractJSON(s string) string {
	start := strings.IndexAny(s, "{[")
	end := strings.LastIndexAny(s, "}]")
	if start < 0 || end < start {
		return s
	}
	return s[start : end+1]
}

// object es un objeto JSON que conserva el orden de inserción de las claves.
type object struct {
	keys []string
	vals map[string]any
}

func (o *object) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	b.WriteByte('{')
	for i, k := range o.keys {
		if i > 0 {
			b.WriteByte(',')
		}
		if err := enc.Encode(k); err != nil {
			return nil, err
		}
		b.Truncate(b.Len() - 1) // quita el \n de Encode
		b.WriteByte(':')
		if err := enc.Encode(o.vals[k]); err != nil {
			return nil, err
		}
		b.Truncate(b.Len() - 1)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

func parse(s string) (any, error) {
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	return parseValue(dec)
}

func parseValue(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	d, ok := tok.(json.Delim)
	if !ok {
		return tok, nil
	}
	switch d {
	case '[':
		arr := []any{}
		for dec.More() {
			v, err := parseValue(dec)
			if err != nil {
				return nil, err
			}
			arr = append(arr, v)
		}
		if _, err := dec.Token(); err != nil {
			return nil, err
		}
		return arr, nil
	case '{':
		obj := &object{vals: map[string]any{}}
		for dec.More() {
			kt, err := dec.Token()
			if err != nil {
				return nil, err
			}
			key, ok := kt.(string)
			if !ok {
				return nil, io.ErrUnexpectedEOF
			}
			v, err := parseValue(dec)
			if err != nil {
				return nil, err
			}
			if _, dup := obj.vals[key]; !dup {
				obj.keys = append(obj.keys, key)
			}
			obj.vals[key] = v
		}
		if _, err := dec.Token(); err != nil {
			return nil, err
		}
		return obj, nil
	}
	return nil, io.ErrUnexpectedEOF
}

func sanitize(v any) any {
	switch t := v.(type) {
	case string:
		return cleanString(t)
	case []any:
		for i := range t {
			t[i] = sanitize(t[i])
		}
	case *object:
		out := &object{vals: make(map[string]any, len(t.keys))}
		for _, k := range t.keys {
			ck := cleanString(k)
			if _, dup := out.vals[ck]; !dup {
				out.keys = append(out.keys, ck)
			}
			out.vals[ck] = sanitize(t.vals[k])
		}
		return out
	}
	return v
}

func cleanString(s string) string {
	s = strings.ToValidUTF8(s, "")
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		if r == '\r' || r == '\uFEFF' || unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	return strings.TrimSpace(s)
}

// unwrapText desanida el caso {"text":"{...json...}"}: si el único campo es un
// string que contiene un objeto/array JSON válido, devuelve ese JSON ya parseado.
func unwrapText(v any) any {
	o, ok := v.(*object)
	if !ok || len(o.keys) != 1 || o.keys[0] != "text" {
		return v
	}
	s, ok := o.vals["text"].(string)
	if !ok || !strings.HasPrefix(s, "{") && !strings.HasPrefix(s, "[") {
		return v
	}
	inner, err := parse(s)
	if err != nil {
		return v
	}
	return sanitize(inner)
}
