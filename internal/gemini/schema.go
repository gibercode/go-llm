package gemini

import "fmt"

const (
	FormatAuto    = "auto"
	FormatText    = "text"
	FormatList    = "list"
	FormatOptions = "options"
	FormatCustom  = "custom"
)

func obj(props map[string]any, required ...string) map[string]any {
	return map[string]any{"type": "object", "properties": props, "required": required}
}

func str() map[string]any { return map[string]any{"type": "string"} }

func array(items any) map[string]any { return map[string]any{"type": "array", "items": items} }

var formats = map[string]map[string]any{
	FormatText: obj(map[string]any{"text": str()}, "text"),
	FormatList: obj(map[string]any{"items": array(str())}, "items"),
	FormatOptions: obj(map[string]any{
		"options": array(obj(map[string]any{"label": str(), "value": str()}, "label", "value")),
	}, "options"),
}

// SchemaFor devuelve el JSON Schema que obliga al modelo a responder en ese formato.
// Si custom no es nil, tiene prioridad (formato "custom").
func SchemaFor(format string, custom map[string]any) (string, map[string]any, error) {
	if custom != nil {
		return FormatCustom, custom, nil
	}
	if format == "" || format == FormatAuto {
		return FormatAuto, nil, nil // el modelo decide la estructura según el prompt
	}
	s, ok := formats[format]
	if !ok {
		return "", nil, fmt.Errorf("unknown format %q", format)
	}
	return format, s, nil
}
