//go:build js && wasm

// Command csl-wasm exposes the renderer to the builder of the site, as window.csl.
package main

import (
	"encoding/json"
	"syscall/js"
	"time"

	"github.com/Diaszano/gocore/errorsx"

	"github.com/Diaszano/csl/internal/config"
	"github.com/Diaszano/csl/internal/web"
)

// reply is the JSON string every function returns: {"ok": ...} or {"error": "..."}.
func reply(value any, err error) string {
	out := map[string]any{"ok": value}
	if err != nil {
		out = map[string]any{"error": err.Error()}
	}
	b, err := json.Marshal(out)
	if err != nil {
		return `{"error":"cannot encode the reply"}`
	}
	return string(b)
}

// guard turns a panic into an error reply: an unrecovered one would end the Go program, and
// with it the builder, on a design that came from someone's link.
func guard(f func(args []js.Value) string) js.Func {
	return js.FuncOf(func(_ js.Value, args []js.Value) (out any) {
		defer func() {
			if r := recover(); r != nil {
				out = reply(nil, errorsx.Errorf("panic: %v", r))
			}
		}()
		return f(args)
	})
}

func main() {
	js.Global().Set("csl", map[string]any{
		"catalog": guard(func([]js.Value) string {
			return reply(web.NewCatalog())
		}),
		// render(configJSON, sample, width)
		"render": guard(func(args []js.Value) string {
			var cfg config.Config
			if err := json.Unmarshal([]byte(args[0].String()), &cfg); err != nil {
				return reply(nil, err)
			}
			return reply(web.Render(&cfg, args[1].String(), args[2].Int(), time.Now()))
		}),
		// import(shareStringOrTOML)
		"import": guard(func(args []js.Value) string {
			return reply(web.Import(args[0].String()))
		}),
	})
	select {}
}
