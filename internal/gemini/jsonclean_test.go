package gemini

import "testing"

func TestCleanJSON(t *testing.T) {
	cases := map[string]struct {
		in   string
		want string
		fail bool
	}{
		"plain":    {in: `{"text":"hola"}`, want: `{"text":"hola"}`},
		"fence":    {in: "```json\n{\"items\":[\"a\",\"b\"]}\n```", want: `{"items":["a","b"]}`},
		"preamble": {in: "Aquí tienes:\n{\"text\":\"ok\"}\nSaludos", want: `{"text":"ok"}`},
		"control":  {in: "{\"text\":\"  a\\u0000b  \"}", want: `{"text":"ab"}`},
		"array":    {in: `[1,2]`, want: `[1,2]`},
		"nested":   {in: `{"text":"{\"a\":[1,2]}"}`, want: `{"a":[1,2]}`},
		"order":    {in: `{"z":1,"a":{"y":2,"b":3}}`, want: `{"z":1,"a":{"y":2,"b":3}}`},
		"garbage":  {in: `no json aquí`, fail: true},
		"cut":      {in: `{"text":"inco`, fail: true},
	}
	for name, tc := range cases {
		got, err := CleanJSON(tc.in)
		if tc.fail {
			if err == nil {
				t.Errorf("%s: expected error, got %s", name, got)
			}
			continue
		}
		if err != nil || string(got) != tc.want {
			t.Errorf("%s: got %s, %v; want %s", name, got, err, tc.want)
		}
	}
}
