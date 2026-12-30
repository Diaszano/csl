package input

import (
	"strings"
	"testing"
)

func TestDecodeFull(t *testing.T) {
	s := Decode(
		strings.NewReader(
			`{"model":{"display_name":"Opus"},"context_window":{"used_percentage":25.5},"fast_mode":true}`,
		),
	)
	if v, ok := s.Str("model.display_name"); !ok || v != "Opus" {
		t.Fatal(v, ok)
	}
	if v, ok := s.Num("context_window.used_percentage"); !ok || v != 25.5 {
		t.Fatal(v, ok)
	}
	if v, ok := s.Bool("fast_mode"); !ok || !v {
		t.Fatal(v, ok)
	}
}

func TestMissingAndNull(t *testing.T) {
	s := Decode(strings.NewReader(`{"context_window":{"used_percentage":null}}`))
	if _, ok := s.Num("context_window.used_percentage"); ok {
		t.Fatal("null must be absent")
	}
	if _, ok := s.Str("nope.deep.path"); ok {
		t.Fatal("missing must be absent")
	}
}

func TestWrongType(t *testing.T) {
	s := Decode(strings.NewReader(`{"cost":{"total_cost_usd":"0.12"}}`))
	if _, ok := s.Num("cost.total_cost_usd"); ok {
		t.Fatal("string is not a number")
	}
}

func TestInvalidJSON(t *testing.T) {
	for _, in := range []string{"", "garbage", "[1,2]", `{"a":`} {
		if s := Decode(strings.NewReader(in)); s == nil {
			t.Fatal("nil for", in)
		}
	}
}

func FuzzDecode(f *testing.F) {
	f.Add(`{"model":{"display_name":"x"}}`)
	f.Fuzz(func(t *testing.T, in string) {
		s := Decode(strings.NewReader(in))
		s.Get("model.display_name")
	})
}
