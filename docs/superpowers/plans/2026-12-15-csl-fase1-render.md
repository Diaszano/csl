# csl — Fase 1: núcleo do render — Plano de implementação

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** um binário `csl` que lê o JSON do Claude Code no stdin e imprime a
status line a partir de uma config TOML, com o preset `catppuccin-3l` igual ao
script atual (`~/.claude/statusline.sh`) no caso normal.

**Architecture:** render sem estado (abordagem A da spec). `input` dá acesso
tolerante ao JSON; `segment` transforma config + input em `render.Span`;
`render` mede, trunca e escreve ANSI; `app` costura o pipeline; `cmd/csl` é
só I/O. Git, cache, CLI extra, TUI e distribuição ficam para as fases 2–5
(planos próprios).

**Tech Stack:** Go 1.27.4 (via mise), `github.com/BurntSushi/toml`,
`github.com/mattn/go-runewidth`, stdlib.

**Spec:** `docs/superpowers/specs/2026-12-15-csl-design.md`

## Global Constraints

- Módulo `github.com/Diaszano/csl`; `go 1.27` no `go.mod`; `mise.toml` local
  com `go = "1.27.4"`. Rodar Go com `mise exec -- go …`.
- Build estático: tudo precisa compilar com `CGO_ENABLED=0`.
- O render **sempre** sai com código 0 e escreve só no stdout; erros vão para
  stderr apenas com `CSL_DEBUG=1`.
- Saída: linhas separadas por `\n`, **sem** `\n` final (igual ao script).
- Estilo vira SGR na ordem: atributos (`bold`=1, `dim`=2, `italic`=3,
  `underline`=4), depois frente, depois fundo, unidos por `;`, no formato
  `ESC[<sgr>m<texto>ESC[0m`. Texto sem estilo sai cru.
- OSC 8: `ESC]8;;<url>BEL<texto>ESC]8;;BEL`.
- Defaults da config: `theme="catppuccin-mocha"`, `color_mode="auto"`,
  `timeout_ms=80`, `separator=" "`, `padding=0`, `bar.width=10`,
  `bar.filled="▰"`, `bar.empty="▱"`.
- Largura útil: `COLUMNS - 4 - 2*padding`; `COLUMNS` ausente ou inválido →
  sem truncamento.
- Chaves de cor obrigatórias em todo tema: `text muted subtle red green
  yellow blue purple pink orange cyan`. Presets só usam essas chaves.
- Commits: Conventional Commits em inglês, sem trailer de IA, sem `Ref:`
  (projeto pessoal sem card).
- Trabalho numa worktree: `.worktrees/` no `.gitignore` (Task 1) e
  `WORKTRUNK_WORKTREE_PATH='{{ repo_path }}/.worktrees/{{ branch | sanitize }}' wt switch --create feat/render-core`.

## Review Focus

1. **Escape vindo do JSON** (`session_name`, nomes de dir, branch com `\x1b`
   ou `\n`): tem que virar texto inofensivo, nunca quebrar a barra nem injetar
   cor. Teste em Task 5 (`TestSanitize`).
2. **Claude Code sem `COLORTERM`**: `auto` com `TERM=xterm-256color` deve dar
   256 cores, não 16; `NO_COLOR` vence tudo. Teste em Task 2
   (`TestDetectMode`).
3. **Largura com emoji/CJK e truncamento**: cortar nunca parte uma runa nem
   deixa ANSI aberto; emoji conta 2. Teste em Task 3 (`TestFitTruncatesLast`).
4. **Linha que só tem enfeite** (`▸` sozinho quando todos os dados faltam):
   a linha some. Teste em Task 8 (`TestDropsDecorOnlyLines`).
5. **Números fora da faixa** (pct 150, −5, string no lugar de número): barra
   presa em 0–100; tipo errado = ausente. Testes em Task 1 (`TestWrongType`)
   e Task 7 (`TestBar`).

---

### Task 1: Scaffold e pacote `input`

**Files:**
- Create: `go.mod`, `mise.toml`, `.gitignore`, `internal/input/input.go`
- Test: `internal/input/input_test.go`

**Interfaces:**
- Produces:
  - `type Session struct` (guarda o JSON como `map[string]any`)
  - `func Decode(r io.Reader) *Session` — nunca retorna nil; JSON inválido ou
    vazio → sessão vazia
  - `func (s *Session) Get(path string) (any, bool)` — caminho com `.`
    (`"rate_limits.five_hour.used_percentage"`); `null` = ausente
  - `func (s *Session) Str(path string) (string, bool)` — só se for string
  - `func (s *Session) Num(path string) (float64, bool)` — só se for número
  - `func (s *Session) Bool(path string) (bool, bool)` — só se for bool

- [ ] **Step 1: Scaffold**

`mise use go@1.27.4` (gera `mise.toml` local), `mise exec -- go mod init
github.com/Diaszano/csl`, `.gitignore` com `.worktrees/`, `/csl`, `/dist/`.
Commit no `main`: `chore: scaffold go module`. Depois criar a worktree
(Global Constraints) e seguir nela.

- [ ] **Step 2: Write the failing tests**

```go
func TestDecodeFull(t *testing.T) {
	s := Decode(strings.NewReader(`{"model":{"display_name":"Opus"},"context_window":{"used_percentage":25.5},"fast_mode":true}`))
	if v, ok := s.Str("model.display_name"); !ok || v != "Opus" { t.Fatal(v, ok) }
	if v, ok := s.Num("context_window.used_percentage"); !ok || v != 25.5 { t.Fatal(v, ok) }
	if v, ok := s.Bool("fast_mode"); !ok || !v { t.Fatal(v, ok) }
}
func TestMissingAndNull(t *testing.T) {
	s := Decode(strings.NewReader(`{"context_window":{"used_percentage":null}}`))
	if _, ok := s.Num("context_window.used_percentage"); ok { t.Fatal("null must be absent") }
	if _, ok := s.Str("nope.deep.path"); ok { t.Fatal("missing must be absent") }
}
func TestWrongType(t *testing.T) {
	s := Decode(strings.NewReader(`{"cost":{"total_cost_usd":"0.12"}}`))
	if _, ok := s.Num("cost.total_cost_usd"); ok { t.Fatal("string is not a number") }
}
func TestInvalidJSON(t *testing.T) {
	for _, in := range []string{"", "garbage", "[1,2]", `{"a":`} {
		if s := Decode(strings.NewReader(in)); s == nil { t.Fatal("nil for", in) }
	}
}
func FuzzDecode(f *testing.F) {
	f.Add(`{"model":{"display_name":"x"}}`)
	f.Fuzz(func(t *testing.T, in string) { s := Decode(strings.NewReader(in)); s.Get("model.display_name") })
}
```

- [ ] **Step 3: Run** `mise exec -- go test ./internal/input/` → FAIL (não compila).
- [ ] **Step 4: Implement** em `internal/input/input.go` (`encoding/json` para `map[string]any`; raiz que não é objeto = sessão vazia).
- [ ] **Step 5: Run** `mise exec -- go test ./internal/input/ && mise exec -- go test -fuzz=FuzzDecode -fuzztime=10s ./internal/input/` → PASS.
- [ ] **Step 6: Commit** `feat(input): add tolerant session decoder`

---

### Task 2: Pacote `theme` (cores, estilos, modos)

**Files:**
- Create: `internal/theme/color.go`, `internal/theme/style.go`, `internal/theme/theme.go`
- Test: `internal/theme/theme_test.go`

**Interfaces:**
- Produces:
  - `type Mode int` com `ModeNone, Mode16, Mode256, ModeTrue`
  - `func DetectMode(setting string, getenv func(string) string) Mode` —
    `setting` ∈ `auto|truecolor|256|16|none`
  - `type Color struct` (vazia, RGB ou índice 0–255)
  - `type Theme struct { Name string; Colors map[string]string }` (valores
    `#rrggbb` ou `0`–`255`)
  - `func ParseTheme(name string, data []byte) (*Theme, error)` (TOML plano
    `chave = "#hex"`); erro se faltar chave obrigatória
  - `type Style struct { Bold, Dim, Italic, Underline bool; FG, BG Color }`
  - `func ParseStyle(s string, th *Theme) (Style, error)` — palavras separadas
    por espaço: atributos, `bg:<cor>`, e uma cor de frente (nome do tema,
    `#rrggbb`, `0`–`255`, ou nome ANSI `black red green yellow blue magenta
    cyan white` e `bright-*`)
  - `func (st Style) SGR(m Mode) string` — `""` se nada a emitir

Regras de downgrade: RGB→256 = mais próximo (distância euclidiana ao
quadrado) entre o cubo 16–231 (níveis `0,95,135,175,215,255`) e os cinzas
232–255 (`8+10k`); RGB→16 = mais próximo da paleta xterm padrão; índice <16
emite `30–37/90–97` (fundo `40–47/100–107`); índice ≥16 emite `38;5;N`/`48;5;N`.

- [ ] **Step 1: Write the failing tests**

```go
func TestSGRTruecolor(t *testing.T) {
	th := &Theme{Colors: map[string]string{"blue": "#89b4fa"}}
	st, _ := ParseStyle("bold italic blue bg:#112233", th)
	if got := st.SGR(ModeTrue); got != "1;3;38;2;137;180;250;48;2;17;34;51" { t.Fatal(got) }
}
func TestDowngrade(t *testing.T) {
	st, _ := ParseStyle("#ff0000", &Theme{})
	if g := st.SGR(Mode256); g != "38;5;196" { t.Fatal(g) }
	if g := st.SGR(Mode16); g != "91" { t.Fatal(g) }
	st, _ = ParseStyle("#cba6f7", &Theme{})
	if g := st.SGR(Mode256); g != "38;5;183" { t.Fatal(g) }
	if g := st.SGR(ModeNone); g != "" { t.Fatal(g) }
}
func TestDetectMode(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	cases := []struct{ set string; env map[string]string; want Mode }{
		{"auto", map[string]string{"COLORTERM": "truecolor"}, ModeTrue},
		{"auto", map[string]string{"COLORTERM": "24bit"}, ModeTrue},
		{"auto", map[string]string{"TERM": "xterm-256color"}, Mode256},
		{"auto", map[string]string{"TERM": "xterm"}, Mode16},
		{"auto", map[string]string{"NO_COLOR": "1", "COLORTERM": "truecolor"}, ModeNone},
		{"truecolor", map[string]string{"NO_COLOR": "1"}, ModeNone},
		{"256", nil, Mode256},
	}
	for _, c := range cases { if g := DetectMode(c.set, env(c.env)); g != c.want { t.Errorf("%+v: %v", c, g) } }
}
func TestParseStyleErrors(t *testing.T) {
	if _, err := ParseStyle("nosuchcolor", &Theme{}); err == nil { t.Fatal("want error") }
}
func TestParseThemeMissingKey(t *testing.T) {
	if _, err := ParseTheme("x", []byte(`text = "#ffffff"`)); err == nil { t.Fatal("want error") }
}
```

- [ ] **Step 2: Run** `mise exec -- go test ./internal/theme/` → FAIL.
- [ ] **Step 3: Implement** os três arquivos (`BurntSushi/toml` em `ParseTheme`).
- [ ] **Step 4: Run** `mise exec -- go test ./internal/theme/` → PASS.
- [ ] **Step 5: Commit** `feat(theme): add colors, styles and color mode detection`

---

### Task 3: Pacote `render` (spans, largura, truncamento, escrita)

**Files:**
- Create: `internal/render/render.go`
- Test: `internal/render/render_test.go`

**Interfaces:**
- Consumes: `theme.Style`, `theme.Mode`
- Produces:
  - `type Span struct { Text string; Style theme.Style; Link string }`
  - `type Item struct { Spans []Span; Priority int; Glue bool; Decor bool }`
    (`Glue`: sem separador antes; `Decor`: só enfeite, ver Task 8)
  - `func Width(items []Item, sep string) int` — largura visível
    (`go-runewidth`), separador conta entre itens não-`Glue`
  - `func Fit(items []Item, sep string, width int) []Item` — `width <= 0`
    devolve igual; senão remove o item de menor `Priority` (empate: o mais à
    direita) até caber; se sobrar um só e não couber, corta o texto do fim
    por runas e termina com `…`
  - `func Write(b *bytes.Buffer, items []Item, sep string, m theme.Mode)`

- [ ] **Step 1: Write the failing tests**

```go
var plain = theme.Style{}
func it(s string, p int) Item { return Item{Spans: []Span{{Text: s}}, Priority: p} }

func TestWidth(t *testing.T) {
	if w := Width([]Item{it("ab", 0), it("🙂", 0), {Spans: []Span{{Text: "c"}}, Glue: true}}, " "); w != 6 { t.Fatal(w) }
}
func TestFitRemovesLowestPriorityRightmostFirst(t *testing.T) {
	got := Fit([]Item{it("aaaa", 1), it("bbbb", 0), it("cccc", 0)}, " ", 9)
	if Width(got, " ") != 9 || got[1].Spans[0].Text != "bbbb" { t.Fatalf("%+v", got) }
}
func TestFitTruncatesLast(t *testing.T) {
	got := Fit([]Item{it("日本語テキスト", 0)}, " ", 7)
	if txt := got[0].Spans[0].Text; txt != "日本語…" { t.Fatal(txt) }
}
func TestWriteSGRAndLink(t *testing.T) {
	var b bytes.Buffer
	bold := theme.Style{Bold: true}
	Write(&b, []Item{{Spans: []Span{{Text: "x", Style: bold, Link: "https://e.x"}}}, it("y", 0)}, " ", theme.ModeTrue)
	want := "\x1b]8;;https://e.x\a\x1b[1mx\x1b[0m\x1b]8;;\a y"
	if b.String() != want { t.Fatalf("%q", b.String()) }
}
func TestWriteNoColorDropsSGR(t *testing.T) {
	var b bytes.Buffer
	Write(&b, []Item{{Spans: []Span{{Text: "x", Style: theme.Style{Bold: true}}}}}, " ", theme.ModeNone)
	if b.String() != "x" { t.Fatalf("%q", b.String()) }
}
```

- [ ] **Step 2: Run** `mise exec -- go test ./internal/render/` → FAIL.
- [ ] **Step 3: Implement** `internal/render/render.go`.
- [ ] **Step 4: Run** → PASS.
- [ ] **Step 5: Commit** `feat(render): add span layout, width fitting and ANSI writer`

---

### Task 4: Pacote `config`

**Files:**
- Create: `internal/config/config.go`
- Test: `internal/config/config_test.go`

**Interfaces:**
- Produces:

```go
type Config struct {
	Version   int    `toml:"version"`
	Theme     string `toml:"theme"`
	ColorMode string `toml:"color_mode"`
	TimeoutMS int    `toml:"timeout_ms"`
	Separator string `toml:"separator"`
	Padding   int    `toml:"padding"`
	Bar       Bar    `toml:"bar"`
	Lines     []Line `toml:"line"`
}
type Bar struct { Width int `toml:"width"`; Filled string `toml:"filled"`; Empty string `toml:"empty"` }
type Line struct { Segments []Segment `toml:"segments"` }
type Segment struct {
	Type, Style, Format, Text, Icon, Link string // toml: snake_case
	Mode, Display, Label, Layout         string // dir/context/time
	Open, Close, Sep, PunctStyle         string // group (punct_style)
	Decimals    *int
	N           int
	Priority    int
	Glue        bool
	ShowEmpty   bool              `toml:"show_empty"`
	When        *When             `toml:"when"`
	Levels      []Level           `toml:"levels"`
	ValueStyles map[string]string `toml:"value_styles"`
	Children    []Segment         `toml:"children"`
	Show        []string          `toml:"show"` // git, Fase 2
}
type When struct {
	Field  string   `toml:"field"` // caminho do JSON de entrada, ex. "context_window.used_percentage"
	Eq, Ne any
	Gt, Gte, Lt, Lte *float64
	Exists *bool
	Any, All []When
}
type Level struct { At float64 `toml:"at"`; Style string `toml:"style"` }

func Parse(data []byte) (*Config, error)              // aplica defaults; version != 1 → erro; chave desconhecida → erro
func Path(getenv func(string) string, goos string) string
```

`Path`: `CSL_CONFIG` → ele; senão `XDG_CONFIG_HOME/csl/config.toml`; senão
no Windows `APPDATA\csl\config.toml`; senão `HOME/.config/csl/config.toml`.
Chaves desconhecidas: usar `toml.MetaData.Undecoded()`.

- [ ] **Step 1: Write the failing tests**

```go
func TestDefaults(t *testing.T) {
	c, err := Parse([]byte("version = 1\n"))
	if err != nil { t.Fatal(err) }
	if c.Theme != "catppuccin-mocha" || c.ColorMode != "auto" || c.TimeoutMS != 80 || c.Separator != " " ||
		c.Bar.Width != 10 || c.Bar.Filled != "▰" || c.Bar.Empty != "▱" { t.Fatalf("%+v", c) }
}
func TestSegmentsAndWhen(t *testing.T) {
	c, err := Parse([]byte(`version = 1
[[line]]
segments = [ { type = "context", show_empty = true, when = { field = "context_window.used_percentage", gte = 50.0 }, levels = [ { at = 70.0, style = "yellow" } ] } ]`))
	if err != nil { t.Fatal(err) }
	s := c.Lines[0].Segments[0]
	if s.Type != "context" || !s.ShowEmpty || *s.When.Gte != 50 || s.Levels[0].Style != "yellow" { t.Fatalf("%+v", s) }
}
func TestRejects(t *testing.T) {
	for _, in := range []string{"version = 2", "version = 1\nbogus = 1", "not toml ["} {
		if _, err := Parse([]byte(in)); err == nil { t.Error("want error for", in) }
	}
}
func TestPath(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	if p := Path(env(map[string]string{"CSL_CONFIG": "/x.toml", "HOME": "/h"}), "linux"); p != "/x.toml" { t.Fatal(p) }
	if p := Path(env(map[string]string{"XDG_CONFIG_HOME": "/xdg", "HOME": "/h"}), "linux"); p != filepath.Join("/xdg", "csl", "config.toml") { t.Fatal(p) }
	if p := Path(env(map[string]string{"HOME": "/h"}), "darwin"); p != filepath.Join("/h", ".config", "csl", "config.toml") { t.Fatal(p) }
}
```

- [ ] **Step 2: Run** → FAIL. **Step 3: Implement.** **Step 4: Run** → PASS.
- [ ] **Step 5: Commit** `feat(config): add TOML schema, defaults and path resolution`

---

### Task 5: Núcleo de `segment` + utilitários

**Files:**
- Create: `internal/segment/segment.go`, `internal/segment/when.go`, `internal/segment/util.go`
- Test: `internal/segment/segment_test.go`

**Interfaces:**
- Consumes: `input.Session`, `theme.Theme/Style/ParseStyle`, `config.Segment/When/Bar`, `render.Span/Item`
- Produces:

```go
type Context struct {
	In    *input.Session
	Theme *theme.Theme
	Bar   config.Bar
	Now   time.Time
	Env   func(string) string
}
type Result struct {
	Vals  map[string]string // "value" + extras; usados em Format
	Num   float64           // para levels
	HasNum bool
	Key   string            // chave de value_styles (ex.: modo vim, estado do PR)
	Link  string            // usado quando seg.Link == "auto"
	Spans []render.Span     // se não-nil, ignora Format (group)
}
type Builder func(c *Context, s *config.Segment) (Result, bool)

func Register(name, defaultFormat string, b Builder)
func Render(c *Context, s *config.Segment) (render.Item, bool) // aplica tudo abaixo; recover de pânico → oculto
func Validate(cfg *config.Config) error                          // tipo desconhecido, estilo inválido
// Acesso respeitando show_empty (ausente + ShowEmpty → zero, true):
func (c *Context) Str(s *config.Segment, path string) (string, bool)
func (c *Context) Num(s *config.Segment, path string) (float64, bool)
func Sanitize(s string) string
```

Ordem dentro de `Render`: `when` (falso → oculto) → builder (false →
oculto) → texto = `Format` do segmento ou o default registrado, trocando
`{chave}` por `Vals[chave]` (chave sem valor → `""`), depois `TrimSpace` →
`Icon + " "` na frente se houver → estilo: `ValueStyles[Key]` se existir,
senão o maior `Levels[i].At <= Num`, senão `Style` → link (`auto` usa
`Result.Link`; outro valor é URL literal; vazio = sem link). Todo valor vindo
do `input` passa por `Sanitize` (caracteres de controle, incluindo `ESC`,
`\n`, `\r`, viram espaço).

`when`: `Field` é um caminho do JSON; `Eq`/`Ne` comparam por
`fmt.Sprint`; `Gt…Lte` exigem número (ausente → falso); `Exists`; `Any`/`All`
recursivos; vários operadores no mesmo nó = todos precisam valer.

Segmentos utilitários registrados em `util.go`:
- `text` e `prefix`: `value = s.Text`; `Item.Decor = true`.
- `separator`: igual a `text`, `Decor = true`.
- `group`: renderiza `Children` via `Render`; oculto se todos ocultos; spans =
  `Open` + filhos unidos por `Sep` + `Close`, pontuação com `PunctStyle`.
- `git`: **stub** que sempre oculta (implementado na Fase 2; existe para o
  preset validar).

- [ ] **Step 1: Write the failing tests**

```go
func ctx(js string) *Context {
	return &Context{In: input.Decode(strings.NewReader(js)), Theme: &theme.Theme{Colors: map[string]string{"red": "#ff0000", "yellow": "#ffff00", "green": "#00ff00"}},
		Bar: config.Bar{Width: 10, Filled: "▰", Empty: "▱"}, Now: time.Unix(0, 0), Env: func(string) string { return "" }}
}
func init() {
	Register("t_num", "N {value}", func(c *Context, s *config.Segment) (Result, bool) {
		v, ok := c.Num(s, "n"); return Result{Vals: map[string]string{"value": fmt.Sprint(v)}, Num: v, HasNum: true}, ok })
	Register("t_str", "{value}", func(c *Context, s *config.Segment) (Result, bool) {
		v, ok := c.Str(s, "s"); return Result{Vals: map[string]string{"value": v}, Key: v}, ok })
	Register("t_panic", "", func(*Context, *config.Segment) (Result, bool) { panic("boom") })
}
func text(it render.Item) (s string) { for _, sp := range it.Spans { s += sp.Text }; return }

func TestHiddenWhenMissing(t *testing.T) {
	if _, ok := Render(ctx(`{}`), &config.Segment{Type: "t_num"}); ok { t.Fatal("must hide") }
}
func TestShowEmpty(t *testing.T) {
	it, ok := Render(ctx(`{}`), &config.Segment{Type: "t_num", ShowEmpty: true})
	if !ok || text(it) != "N 0" { t.Fatal(text(it)) }
}
func TestFormatIconLevels(t *testing.T) {
	s := &config.Segment{Type: "t_num", Format: "[{value}]{nope}", Icon: "●", Style: "green",
		Levels: []config.Level{{At: 70, Style: "yellow"}, {At: 90, Style: "red"}}}
	it, _ := Render(ctx(`{"n":75}`), s)
	if text(it) != "● [75]" || it.Spans[0].Style.FG != mustStyle("yellow").FG { t.Fatal(text(it)) }
}
func TestValueStyles(t *testing.T) {
	it, _ := Render(ctx(`{"s":"INSERT"}`), &config.Segment{Type: "t_str", Style: "green", ValueStyles: map[string]string{"INSERT": "red"}})
	if it.Spans[0].Style.FG != mustStyle("red").FG { t.Fatal("value style not applied") }
}
func TestWhen(t *testing.T) {
	gte := 50.0
	s := &config.Segment{Type: "t_num", When: &config.When{Field: "n", Gte: &gte}}
	if _, ok := Render(ctx(`{"n":40}`), s); ok { t.Fatal("40 < 50") }
	if _, ok := Render(ctx(`{"n":60}`), s); !ok { t.Fatal("60 >= 50") }
	anyW := &config.Segment{Type: "t_num", When: &config.When{Any: []config.When{{Field: "x", Eq: true}, {Field: "n", Gte: &gte}}}}
	if _, ok := Render(ctx(`{"n":60}`), anyW); !ok { t.Fatal("any") }
}
func TestPanicHides(t *testing.T) {
	if _, ok := Render(ctx(`{}`), &config.Segment{Type: "t_panic"}); ok { t.Fatal("panic must hide") }
}
func TestSanitize(t *testing.T) {
	it, _ := Render(ctx(`{"s":"a\nb\u001b[31mc"}`), &config.Segment{Type: "t_str"})
	if got := text(it); got != "a b [31mc" { t.Fatalf("%q", got) }
}
func TestGroup(t *testing.T) {
	s := &config.Segment{Type: "group", Open: "(", Close: ")", Sep: " | ", Children: []config.Segment{
		{Type: "t_str"}, {Type: "text", Text: "⚡fast"}}}
	it, ok := Render(ctx(`{"s":"high"}`), s)
	if !ok || text(it) != "(high | ⚡fast)" { t.Fatal(text(it)) }
	empty := &config.Segment{Type: "group", Open: "(", Close: ")", Children: []config.Segment{{Type: "t_str"}}}
	if _, ok := Render(ctx(`{}`), empty); ok { t.Fatal("empty group must hide") }
}
func TestValidate(t *testing.T) {
	bad := &config.Config{Lines: []config.Line{{Segments: []config.Segment{{Type: "nope"}}}}}
	if Validate(bad) == nil { t.Fatal("unknown type") }
}
```

(`mustStyle` é um helper do teste que chama `theme.ParseStyle` com o tema de `ctx`.)

- [ ] **Step 2: Run** → FAIL. **Step 3: Implement.** **Step 4: Run** → PASS.
- [ ] **Step 5: Commit** `feat(segment): add segment engine, conditions and utility segments`

---

### Task 6: Segmentos de identidade (texto)

**Files:**
- Create: `internal/segment/identity.go`
- Test: `internal/segment/identity_test.go`

**Interfaces:**
- Consumes: `Register`, `Context`, `Result` (Task 5)
- Produces: tipos registrados abaixo (default format entre parênteses = `"{value}"` se omitido)

| Tipo | Campos | `value` e extras | Regras |
|---|---|---|---|
| `model` | `model.display_name` (fallback `model.id`) | | |
| `effort` | `effort.level`, `thinking.enabled` | | oculto se `thinking.enabled != true` |
| `fast` | `fast_mode` | `value = s.Text` ou `⚡fast` | oculto se não for `true` |
| `dir` / `project_dir` | `workspace.current_dir` (fallback `cwd`) / `workspace.project_dir` | | `Mode`: `basename` (padrão, parte após o último `/`), `full`, `home` (troca prefixo `HOME` por `~`), `last` (últimas `N` partes, padrão 2) |
| `repo` | `workspace.repo.{host,owner,name}` | `{owner}/{name}`; `Link = https://host/owner/name` | |
| `session` | `session_name`, `session_id` | nome; senão 8 primeiros chars do id | |
| `version` | `version` | (`v{value}`) | |
| `output_style` | `output_style.name` | | oculto se `default`, salvo `Mode = "always"` |
| `vim` | `vim.mode` | `Key = value` | |
| `agent` | `agent.name` | | |
| `worktree` | `worktree.name`, `workspace.git_worktree` | nome; senão basename do git_worktree | |
| `pr` | `pr.{number,url,review_state,kind}` | `#N` (ou `!N` se `kind == "mr"`); `{state}`; `Key = state`; `Link = url` | |
| `time` | `Context.Now` | `Now.Format(Layout)`, padrão `15:04` | sem dado do JSON; sempre visível |

`effort`/`fast` substituem o `model_info` da spec: no preset, ficam num
`group` com `Glue = true` (mesma saída do script, sem segmento especial).

- [ ] **Step 1: Write the failing tests** (tabela; um caso por linha acima, mais os ocultos)

```go
func TestIdentity(t *testing.T) {
	js := `{"model":{"display_name":"Opus 5.5"},"thinking":{"enabled":true},"effort":{"level":"high"},"fast_mode":true,
	"workspace":{"current_dir":"/home/u/code/csl","project_dir":"/home/u/code","repo":{"host":"github.com","owner":"Diaszano","name":"csl"}},
	"session_id":"0123456789abcdef","version":"2.1.90","output_style":{"name":"default"},"vim":{"mode":"INSERT"},
	"pr":{"number":42,"url":"https://github.com/Diaszano/csl/pull/42","review_state":"approved","kind":"mr"}}`
	c := ctx(js)
	c.Env = func(k string) string { if k == "HOME" { return "/home/u" }; return "" }
	cases := []struct{ seg config.Segment; want string }{
		{config.Segment{Type: "model"}, "Opus 5.5"},
		{config.Segment{Type: "effort"}, "high"},
		{config.Segment{Type: "fast"}, "⚡fast"},
		{config.Segment{Type: "dir"}, "csl"},
		{config.Segment{Type: "dir", Mode: "home"}, "~/code/csl"},
		{config.Segment{Type: "dir", Mode: "last", N: 2}, "code/csl"},
		{config.Segment{Type: "repo"}, "Diaszano/csl"},
		{config.Segment{Type: "session"}, "01234567"},
		{config.Segment{Type: "version"}, "v2.1.90"},
		{config.Segment{Type: "vim"}, "INSERT"},
		{config.Segment{Type: "pr"}, "!42"},
		{config.Segment{Type: "time", Layout: "2006"}, "1970"},
	}
	for _, k := range cases {
		it, ok := Render(c, &k.seg)
		if !ok || text(it) != k.want { t.Errorf("%s: %q %v", k.seg.Type, text(it), ok) }
	}
	if _, ok := Render(c, &config.Segment{Type: "output_style"}); ok { t.Error("default style must hide") }
	it, _ := Render(c, &config.Segment{Type: "pr", Link: "auto"})
	if it.Spans[0].Link != "https://github.com/Diaszano/csl/pull/42" { t.Error("pr link") }
	off := ctx(`{"thinking":{"enabled":false},"effort":{"level":"high"},"fast_mode":false}`)
	for _, ty := range []string{"effort", "fast", "pr", "repo", "vim", "worktree", "agent"} {
		if _, ok := Render(off, &config.Segment{Type: ty}); ok { t.Errorf("%s must hide", ty) }
	}
}
```

(`time` usa `time.Unix(0,0)` em UTC: o helper `ctx` deve fixar `Now: time.Unix(0, 0).UTC()`.)

- [ ] **Step 2: Run** → FAIL. **Step 3: Implement.** **Step 4: Run** → PASS.
- [ ] **Step 5: Commit** `feat(segment): add identity segments`

---

### Task 7: Segmentos numéricos

**Files:**
- Create: `internal/segment/numeric.go`, `internal/segment/format.go`
- Test: `internal/segment/numeric_test.go`

**Interfaces:**
- Consumes: Task 5
- Produces (em `format.go`, testados diretamente):
  - `func Bar(pct float64, b config.Bar) string` — `p = int(pct)` preso a
    0–100; `n = (p*width + 50) / 100` cheios (aritmética inteira, igual ao
    script)
  - `func HumanDuration(ms float64) string` — `42s`, `3m 5s`, `3m`, `1h 20m`, `1h`
  - `func Compact(n float64) string` — `<1000` inteiro; `k`/`M` com 1 casa,
    sem `.0` (`1000→"1k"`, `12345→"12.3k"`, `1500000→"1.5M"`)
  - Tipos registrados:

| Tipo | Campo | Vals | Default format |
|---|---|---|---|
| `context` | `context_window.used_percentage` (`Display=remaining` usa `remaining_percentage`) | `bar`, `pct` (inteiro), `label` | `bar`: `{label} {bar}`; `pct`: `{label} {pct}%`; `both`: `{label} {bar} {pct}%` (padrão `bar`) |
| `rate_5h` / `rate_7d` | `rate_limits.{five_hour,seven_day}.used_percentage`, `.resets_at` | idem + `reset` = `HumanDuration((resets_at-Now)*1000)` | idem |
| `spend_limit` | `rate_limits.spend_limit.*` | idem + `used`, `limit` (`$%.2f`), `period` | idem |
| `tokens` | `context_window.total_input_tokens`+`total_output_tokens`, `context_window_size` | `value`=Compact(soma), `in`, `out`, `size` | `{value}` |
| `exceeds_200k` | `exceeds_200k_tokens` | `value = s.Text` ou `⚠ 200k+` | oculto se não `true` |
| `cost` | `cost.total_cost_usd` | `value = $%.<Decimals>f` (padrão 2) | `{value}` |
| `duration` / `api_duration` | `cost.total_duration_ms` / `total_api_duration_ms` | HumanDuration | `{value}` |
| `lines_added` / `lines_removed` | `cost.total_lines_*` | inteiro | `+{value}` / `-{value}` |
| `lines` | os dois | `added`, `removed` | `+{added} -{removed}` |

Todos põem `Num`/`HasNum` (percentual ou valor) para `levels`. `Label`
vazio: o `TrimSpace` do Task 5 remove o espaço sobrando.

- [ ] **Step 1: Write the failing tests**

```go
func TestBar(t *testing.T) {
	b := config.Bar{Width: 10, Filled: "▰", Empty: "▱"}
	cases := map[float64]string{25: "▰▰▰▱▱▱▱▱▱▱", 0: "▱▱▱▱▱▱▱▱▱▱", 100: "▰▰▰▰▰▰▰▰▰▰", 150: "▰▰▰▰▰▰▰▰▰▰", -5: "▱▱▱▱▱▱▱▱▱▱", 4.9: "▱▱▱▱▱▱▱▱▱▱"}
	for in, want := range cases { if g := Bar(in, b); g != want { t.Errorf("%v: %s", in, g) } }
}
func TestHumanDuration(t *testing.T) {
	cases := map[float64]string{42000: "42s", 185000: "3m 5s", 180000: "3m", 4800000: "1h 20m", 3600000: "1h", 0: "0s"}
	for in, want := range cases { if g := HumanDuration(in); g != want { t.Errorf("%v: %s", in, g) } }
}
func TestCompact(t *testing.T) {
	cases := map[float64]string{999: "999", 1000: "1k", 12345: "12.3k", 1500000: "1.5M"}
	for in, want := range cases { if g := Compact(in); g != want { t.Errorf("%v: %s", in, g) } }
}
func TestNumericSegments(t *testing.T) {
	c := ctx(`{"context_window":{"used_percentage":25,"total_input_tokens":12000,"total_output_tokens":345},
	"rate_limits":{"five_hour":{"used_percentage":10,"resets_at":7800}},
	"cost":{"total_cost_usd":0.123456,"total_duration_ms":185000,"total_lines_added":42,"total_lines_removed":7},"exceeds_200k_tokens":true}`)
	six := 6
	cases := []struct{ seg config.Segment; want string }{
		{config.Segment{Type: "context", Label: "Context"}, "Context ▰▰▰▱▱▱▱▱▱▱"},
		{config.Segment{Type: "context", Display: "pct"}, "25%"},
		{config.Segment{Type: "rate_5h", Format: "{pct}% {reset}"}, "10% 2h 10m"},
		{config.Segment{Type: "tokens"}, "12.3k"},
		{config.Segment{Type: "cost", Decimals: &six, Format: "Cost ({value})"}, "Cost ($0.123456)"},
		{config.Segment{Type: "cost"}, "$0.12"},
		{config.Segment{Type: "duration"}, "3m 5s"},
		{config.Segment{Type: "lines"}, "+42 -7"},
		{config.Segment{Type: "exceeds_200k"}, "⚠ 200k+"},
	}
	for _, k := range cases {
		it, ok := Render(c, &k.seg)
		if !ok || text(it) != k.want { t.Errorf("%s: %q", k.seg.Type, text(it)) }
	}
	if _, ok := Render(c, &config.Segment{Type: "rate_7d"}); ok { t.Error("absent window must hide") }
}
```

- [ ] **Step 2: Run** → FAIL. **Step 3: Implement.** **Step 4: Run** → PASS.
- [ ] **Step 5: Commit** `feat(segment): add numeric segments`

---

### Task 8: Presets, temas e pipeline `app` com golden tests

**Files:**
- Create: `internal/preset/preset.go`, `internal/preset/presets/{catppuccin-3l,minimal,powerline,compact}.toml`,
  `internal/preset/themes/{catppuccin-mocha,catppuccin-latte,nord,dracula,gruvbox,tokyo-night,ansi}.toml`,
  `internal/app/app.go`
- Create: `testdata/inputs/{full,minimal,empty}.json`, `testdata/inputs/invalid.txt`, `testdata/golden/<preset>/<input>.txt`
- Test: `internal/preset/preset_test.go`, `internal/app/app_test.go`

**Interfaces:**
- Consumes: tudo acima
- Produces:
  - `func preset.Config(name string) ([]byte, error)`; `func preset.Theme(name string) (*theme.Theme, error)`;
    `func preset.Names() []string`; `func preset.ThemeNames() []string`;
    `const preset.Default = "catppuccin-3l"` (arquivos via `embed.FS`, parse só quando pedido)
  - `func app.Render(cfg *config.Config, in *input.Session, env func(string) string, now time.Time) []byte`

`app.Render`: tema do `cfg.Theme` (desconhecido → `catppuccin-mocha`),
`theme.DetectMode(cfg.ColorMode, env)`, largura de `COLUMNS` (Global
Constraints), para cada linha: renderiza segmentos, **descarta a linha se
todos os itens visíveis forem `Decor`**, `render.Fit`, `render.Write`; junta
linhas com `\n`, sem `\n` final.

Tema `catppuccin-mocha` (valores fixos, batem com o script):
`text=#cdd6f4 muted=#585b70 subtle=#7f849c red=#f38ba8 green=#a6e3a1
yellow=#f9e2af blue=#89b4fa purple=#cba6f7 pink=#f5c2e7 orange=#fab387
cyan=#74c7ec`. Os outros temas usam as paletas oficiais de cada projeto, com
o mesmo conjunto de chaves; `ansi` usa índices `0`–`15`.

Preset `catppuccin-3l` (tem que reproduzir o script byte a byte no caso
`full`):

```toml
version = 1
theme = "catppuccin-mocha"

[[line]]
segments = [
  { type = "prefix", text = "▸", style = "purple" },
  { type = "dir", style = "bold blue" },
  { type = "git", style = "green", show = ["dirty", "branch"] },
  { type = "model", style = "bold purple" },
  { type = "group", glue = true, open = "(", close = ")", sep = " | ", punct_style = "muted", children = [
      { type = "effort", style = "italic text" },
      { type = "fast", style = "text" },
  ] },
]

[[line]]
segments = [
  { type = "prefix", text = "▸", style = "purple" },
  { type = "context", label = "Context", style = "italic cyan" },
  { type = "rate_5h", label = "5h", style = "italic pink" },
  { type = "rate_7d", label = "7d", style = "italic pink" },
]

[[line]]
segments = [
  { type = "prefix", text = "▸", style = "purple" },
  { type = "duration", format = "Duration ({value})", style = "italic subtle" },
  { type = "cost", format = "Cost ({value})", decimals = 6, style = "orange" },
  { type = "lines_added", format = "Added ({value})", style = "green" },
  { type = "lines_removed", format = "Removed ({value})", style = "red" },
]
```

`minimal`: 1 linha `dir model context(pct) cost`. `powerline`: fundos
coloridos (`bg:`) com `separator` `` entre blocos. `compact`: 1 linha, tudo
em `pct`. Conteúdo fino desses três é do implementador.

`testdata/inputs/full.json` (o `current_dir` não existe, então o script não
mostra git — igual ao stub):

```json
{"cwd":"/tmp/csl-golden/project","session_id":"0123456789abcdef","version":"2.1.90",
 "model":{"id":"claude-opus-5-5","display_name":"Opus 5.5"},
 "workspace":{"current_dir":"/tmp/csl-golden/project","project_dir":"/tmp/csl-golden/project"},
 "thinking":{"enabled":true},"effort":{"level":"high"},"fast_mode":true,
 "context_window":{"used_percentage":34,"remaining_percentage":66,"total_input_tokens":68000,"total_output_tokens":4200,"context_window_size":200000},
 "rate_limits":{"five_hour":{"used_percentage":12.5,"resets_at":1797000000},"seven_day":{"used_percentage":41,"resets_at":1797400000}},
 "cost":{"total_cost_usd":0.123456,"total_duration_ms":185000,"total_api_duration_ms":90000,"total_lines_added":42,"total_lines_removed":7}}
```

`minimal.json`: só `model.display_name` e `workspace.current_dir`.
`empty.json`: `{}`.

- [ ] **Step 1: Gerar o golden de referência a partir do script**

```bash
mkdir -p testdata/golden/catppuccin-3l
~/.claude/statusline.sh < testdata/inputs/full.json > testdata/golden/catppuccin-3l/full.txt
```
Conferir com `cat -v` que tem 3 linhas e começa com `^[[38;2;203;166;247m▸`.

- [ ] **Step 2: Write the failing tests**

```go
// internal/preset/preset_test.go
func TestAllPresetsAndThemesLoad(t *testing.T) {
	for _, n := range Names() {
		b, err := Config(n); if err != nil { t.Fatal(n, err) }
		c, err := config.Parse(b); if err != nil { t.Fatal(n, err) }
		if err := segment.Validate(c); err != nil { t.Fatal(n, err) }
	}
	for _, n := range ThemeNames() { if _, err := Theme(n); err != nil { t.Fatal(n, err) } }
}

// internal/app/app_test.go
var update = flag.Bool("update", false, "rewrite golden files")
var truecolor = func(k string) string { if k == "COLORTERM" { return "truecolor" }; return "" }

func TestGolden(t *testing.T) {
	inputs, _ := filepath.Glob("../../testdata/inputs/*")
	for _, p := range preset.Names() {
		b, _ := preset.Config(p); cfg, _ := config.Parse(b)
		for _, in := range inputs {
			f, _ := os.Open(in)
			got := Render(cfg, input.Decode(f), truecolor, time.Unix(1796990000, 0).UTC())
			f.Close()
			name := strings.TrimSuffix(filepath.Base(in), filepath.Ext(in))
			gold := filepath.Join("../../testdata/golden", p, name+".txt")
			// O golden do script (catppuccin-3l/full) nunca é regravado por -update.
			if *update && !(p == "catppuccin-3l" && name == "full") { os.MkdirAll(filepath.Dir(gold), 0o755); os.WriteFile(gold, got, 0o644) }
			want, err := os.ReadFile(gold)
			if err != nil || !bytes.Equal(got, want) { t.Errorf("%s/%s:\n got %q\nwant %q", p, name, got, want) }
		}
	}
}
func TestDropsDecorOnlyLines(t *testing.T) {
	b, _ := preset.Config("catppuccin-3l"); cfg, _ := config.Parse(b)
	got := Render(cfg, input.Decode(strings.NewReader(`{}`)), truecolor, time.Unix(0, 0))
	if len(got) != 0 { t.Fatalf("%q", got) }
}
func TestTruncatesToColumns(t *testing.T) {
	b, _ := preset.Config("catppuccin-3l"); cfg, _ := config.Parse(b)
	f, _ := os.Open("../../testdata/inputs/full.json"); defer f.Close()
	env := func(k string) string { if k == "COLUMNS" { return "30" }; return "" }
	for _, line := range strings.Split(string(Render(cfg, input.Decode(f), env, time.Unix(0, 0))), "\n") {
		if w := runewidth.StringWidth(stripANSI(line)); w > 26 { t.Errorf("width %d: %q", w, line) }
	}
}
func BenchmarkRender(b *testing.B) {
	raw, _ := os.ReadFile("../../testdata/inputs/full.json")
	c, _ := preset.Config("catppuccin-3l"); cfg, _ := config.Parse(c)
	for b.Loop() { Render(cfg, input.Decode(bytes.NewReader(raw)), truecolor, time.Unix(0, 0)) }
}
```

(`stripANSI` é um helper do teste: regex `\x1b\[[0-9;]*m|\x1b\]8;;[^\a]*\a`.)

- [ ] **Step 3: Run** `mise exec -- go test ./internal/preset/ ./internal/app/` → FAIL.
- [ ] **Step 4: Implement** `preset.go`, os `.toml` e `app.go`.
- [ ] **Step 5: Gerar os demais goldens** com `mise exec -- go test ./internal/app/ -run TestGolden -update`, depois **ler cada arquivo gerado** (`cat -v`) e conferir à mão que faz sentido (barra some sem dado, sem `()` vazio, sem linha só com `▸`).
- [ ] **Step 6: Run** `mise exec -- go test ./... && mise exec -- go test -bench=Render -benchmem ./internal/app/` → PASS; anotar ns/op no commit.
- [ ] **Step 7: Commit** `feat(app): add presets, themes and render pipeline with golden tests`

---

### Task 9: `cmd/csl` (binário de render)

**Files:**
- Create: `cmd/csl/main.go`
- Test: `cmd/csl/main_test.go`

**Interfaces:**
- Consumes: `config.Path`, `config.Parse`, `segment.Validate`, `preset.Config`, `preset.Default`, `input.Decode`, `app.Render`
- Produces: `func run(stdin io.Reader, stdinIsTTY bool, stdout, stderr io.Writer, getenv func(string) string, now time.Time) int` (sempre 0); `main` só chama `os.Exit(run(...))`.

Comportamento:
- stdin é TTY → imprime 3 linhas de ajuda (`csl: status line for Claude Code` +
  como configurar `statusLine` + caminho da config) e sai 0.
- Senão, **em paralelo**: uma goroutine decodifica o stdin; outra lê e
  valida a config (`config.Path`). Arquivo ausente → `preset.Default`.
  Erro de leitura/parse/validação → `preset.Default` e, se
  `CSL_DEBUG=1`, a mensagem no stderr.
- `CSL_DEBUG=1` também escreve no stderr o tempo de cada fase.

- [ ] **Step 1: Write the failing tests**

```go
func TestRunUsesDefaultWhenConfigMissing(t *testing.T) {
	var out, errb bytes.Buffer
	env := func(k string) string { switch k { case "CSL_CONFIG": return "/nonexistent/csl.toml"; case "COLORTERM": return "truecolor" }; return "" }
	code := run(strings.NewReader(`{"model":{"display_name":"Opus"}}`), false, &out, &errb, env, time.Unix(0, 0))
	if code != 0 || !strings.Contains(out.String(), "Opus") || errb.Len() != 0 { t.Fatalf("%d %q %q", code, out.String(), errb.String()) }
}
func TestRunBadConfigFallsBackAndReportsWithDebug(t *testing.T) {
	p := filepath.Join(t.TempDir(), "c.toml"); os.WriteFile(p, []byte("version = 9"), 0o644)
	var out, errb bytes.Buffer
	env := func(k string) string { switch k { case "CSL_CONFIG": return p; case "CSL_DEBUG": return "1" }; return "" }
	if run(strings.NewReader(`{"model":{"display_name":"Opus"}}`), false, &out, &errb, env, time.Unix(0, 0)) != 0 { t.Fatal("exit") }
	if !strings.Contains(out.String(), "Opus") || !strings.Contains(errb.String(), "version") { t.Fatalf("%q %q", out.String(), errb.String()) }
}
func TestRunTTYPrintsHelp(t *testing.T) {
	var out bytes.Buffer
	run(strings.NewReader(""), true, &out, io.Discard, func(string) string { return "" }, time.Unix(0, 0))
	if !strings.Contains(out.String(), "statusLine") { t.Fatal(out.String()) }
}
func TestBinaryMatchesScript(t *testing.T) {
	if testing.Short() { t.Skip() }
	bin := filepath.Join(t.TempDir(), "csl")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil { t.Fatal(string(out)) }
	cmd := exec.Command(bin)
	cmd.Env = []string{"CSL_CONFIG=/nonexistent", "COLORTERM=truecolor"}
	cmd.Stdin, _ = os.Open("../../testdata/inputs/full.json")
	got, err := cmd.Output()
	want, _ := os.ReadFile("../../testdata/golden/catppuccin-3l/full.txt")
	if err != nil || !bytes.Equal(got, want) { t.Fatalf("%v\n got %q\nwant %q", err, got, want) }
}
```

- [ ] **Step 2: Run** `mise exec -- go test ./cmd/csl/` → FAIL.
- [ ] **Step 3: Implement** `cmd/csl/main.go` (TTY: `os.Stdin.Stat()` com `os.ModeCharDevice`).
- [ ] **Step 4: Run** `mise exec -- go test ./... && CGO_ENABLED=0 mise exec -- go build -o /dev/null ./cmd/csl && mise exec -- go vet ./...` → tudo verde.
- [ ] **Step 5: Teste manual** com `mise exec -- go build -o csl ./cmd/csl && ./csl < testdata/inputs/full.json`: a saída deve ser idêntica, visualmente, à do script.
- [ ] **Step 6: Commit** `feat: add csl render binary`

---

## Próximos planos (fora desta fase)

- Fase 2: provedor git (HEAD, go-git/`git`, cache atômico, atualizador
  `csl __git-refresh` com lock), timeouts, paralelismo de provedores.
- Fase 3: `init`, `install`/`uninstall`, `preview`, `doctor`, `themes`,
  `export`/`import`.
- Fase 4: TUI `csl edit`.
- Fase 5: GoReleaser, brew, CI (macOS/Linux/Windows) com gate de desempenho.
