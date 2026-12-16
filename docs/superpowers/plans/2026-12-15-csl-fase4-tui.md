# csl Fase 4: construtor TUI (`csl edit`) — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `csl edit` abre um construtor no terminal para montar linhas e segmentos, editar opções e estilos com seletor de cor, trocar tema/preset, ver o preview ao vivo em cenários e larguras diferentes, e salvar o TOML com backup.

**Architecture:** Pacote `internal/tui` com um único `Model` do Bubble Tea. O estado editável é um `*config.Config`; toda mudança re-renderiza o preview chamando `app.Render` (o mesmo código do binário) com um sample de `preset.Sample` e `COLUMNS` = largura escolhida. Três painéis: lista de segmentos (todas as linhas), editor de campos do segmento selecionado, preview. A gravação usa um novo `config.Encode`. O pacote do render (`internal/app`) não importa Bubble Tea nem Lip Gloss, e um teste garante isso.

**Tech Stack:** Go 1.27, `github.com/charmbracelet/bubbletea`, `github.com/charmbracelet/bubbles` (textinput), `github.com/charmbracelet/lipgloss`, `BurntSushi/toml` (encoder).

**Spec:** `docs/superpowers/specs/2026-12-15-csl-design.md` (seções 6.9, 9, 10).

## Global Constraints

- Funciona só com teclado; mouse é opcional (não implementado).
- Preview usa o pacote de render do binário, nunca uma cópia.
- Cenários: os samples embutidos (`full`, `new-session`, `context-high`, `no-git`, `no-rate-limits`, `pr`, `worktree`).
- Salvar: avisa antes da primeira gravação que comentários do TOML se perdem; faz `config.toml.bak` do arquivo existente; grava atômico.
- Sair com alterações não salvas pergunta.
- `go list -deps ./internal/app` não contém `charmbracelet`.
- Testes do modelo trocam mensagens e conferem o estado, sem terminal real.
- Commits: Conventional Commits em inglês, assunto até 72 caracteres, sem atribuição a IA.

## Review Focus

- Config sem nenhuma linha, ou linha sem segmentos: navegação e exclusão não entram em pânico (índices fora da faixa).
- Estilo digitado inválido: o campo mostra o erro e não é aplicado; a config nunca fica inválida no disco.
- Terminal muito estreito ou redimensionado: a View não quebra nem entra em pânico.
- Salvar uma config carregada que tinha opções que a TUI não edita (`when`, `value_styles`, `children`): sobrevivem ao round-trip.
- Erro de escrita (diretório sem permissão): mensagem na barra de status, nada perdido.

---

### Task 1: `config.Encode` e guarda de dependências

**Files:**
- Modify: `internal/config/config.go` (tags `omitempty` em `Segment`, `When`, `Bar`, `GitOptions`; `func Encode(c *Config) ([]byte, error)`)
- Test: `internal/config/config_test.go`, `internal/app/deps_test.go`

**Interfaces:**
- Produces: `func Encode(c *Config) ([]byte, error)` — TOML via `toml.NewEncoder` com indentação de 2 espaços; `Parse(Encode(c))` devolve uma config igual.

- [ ] **Step 1: testes** `TestEncodeRoundTripPresets` (cada preset embutido: `Parse` → `Encode` → `Parse` dá `reflect.DeepEqual`), `TestEncodeOmitsEmpty` (segmento `{type="model"}` não gera `style = ""`), `TestEncodeKeepsWhenAndChildren`; `TestRenderPathHasNoTUIDeps` (`go list -deps ./internal/app` sem `charmbracelet`; pula com `-short`).
- [ ] **Step 2–4:** FAIL → implementar → PASS.
- [ ] **Step 5:** commit `feat(config): encode config back to TOML`.

### Task 2: modelo, navegação, estrutura e preview

**Files:**
- Create: `internal/tui/model.go`, `internal/tui/view.go`, `internal/tui/model_test.go`

**Interfaces:**
- Consumes: `app.Render`, `app.LoadPreset`, `preset.Sample/SampleNames/Names/ThemeNames`.
- Produces:
  - `func New(cfg *config.Config, path string, getenv func(string) string) Model`
  - `type Model struct` (campos não exportados; `Dirty() bool`, `Config() *config.Config` para testes e para o comando).
  - Seleção: `line, seg int`. Teclas no painel de lista: `↑/↓` (ou `k/j`) percorre todos os segmentos de todas as linhas, em ordem; `shift+↑/↓` (ou `K/J`) move o segmento dentro da linha (e para a linha vizinha nas pontas); `a` abre a lista de tipos (`segment` registry ordenado, filtro por digitação) e insere depois do selecionado; `n` nova linha vazia abaixo; `d` apaga o segmento; `x` apaga a linha selecionada; `tab` alterna entre lista e editor.
  - Globais: `t` próximo tema; `p` próximo preset (substitui a config inteira, marca dirty); `s` próximo cenário; `+`/`-` largura ±10 (mín. 20, máx. 300, padrão 120); `ctrl+s` salvar; `q`/`ctrl+c` sair.
  - `segment` precisa expor `func Types() []string` (nomes registrados, ordenados, sem os `t_*` de teste não existem em produção).
  - Preview: `app.Render(cfg, input.Decode(sample), env com COLUMNS=largura e COLORTERM=truecolor, time.Now())`.

- [ ] **Step 1: testes** `TestNavigateAcrossLines`, `TestNavigateEmptyConfig` (sem linhas: nenhuma tecla entra em pânico; `a` cria a primeira linha), `TestAddSegment` (`a`, digitar `cost`, `enter` → segmento `cost` depois do selecionado, dirty), `TestDeleteSegmentAndLine`, `TestMoveSegment` (dentro da linha e para a próxima), `TestNewLine`, `TestCycleThemePresetScenarioWidth` (tema muda `cfg.Theme`; preset troca a config; largura respeita limites), `TestPreviewReflectsEdits` (apagar o segmento `model` tira "Opus 5.5" do preview), `TestViewSmallTerminal` (`tea.WindowSizeMsg{Width:20, Height:5}` → `View()` não entra em pânico).
- [ ] **Step 2–4:** FAIL → implementar → PASS.
- [ ] **Step 5:** commit `feat(tui): add builder model with navigation and live preview`.

### Task 3: editor de campos e seletor de cor

**Files:**
- Create: `internal/tui/fields.go`, `internal/tui/fields_test.go`

**Interfaces:**
- Produces:
  - Campos editáveis (na ordem): `type`, `style`, `format`, `label`, `text`, `display`, `mode`, `icon`, `link`, `priority`, `show_empty`, `glue`, `levels`. Cada um com `get(*config.Segment) string` e `set(*config.Segment, string) error`.
  - `levels` em texto: `70:yellow, 90:bold red` ↔ `[]Level`.
  - `show_empty`/`glue`: `enter` alterna.
  - `type`: abre a mesma lista de tipos da Task 2.
  - Demais: `enter` abre um `textinput` com o valor atual; `enter` aplica (`set`), `esc` cancela. `style` e `levels` validam com `theme.ParseStyle` contra o tema atual: erro → mensagem no editor, valor não aplicado.
  - Seletor de cor: no campo `style`, `c` abre uma lista com as 11 chaves do tema, os 16 nomes ANSI e `0`–`255`, cada item com amostra colorida; digitar filtra; `enter` troca a palavra de cor do estilo (mantém atributos e `bg:`); `b` no seletor aplica como `bg:`.

- [ ] **Step 1: testes** `TestEditFormat` (enter, apagar, digitar, enter → `Format` novo, preview muda), `TestEditStyleInvalid` (estilo `bold nocolor` → erro visível, valor antigo mantido), `TestEditLevelsRoundTrip`, `TestToggleShowEmpty`, `TestEditPriorityNumber` (texto não numérico → erro), `TestColorPickerKeepsAttributes` (`bold italic blue` + escolher `red` → `bold italic red`; com `b` → `bold italic blue bg:red`), `TestEscCancels`.
- [ ] **Step 2–4:** FAIL → implementar → PASS.
- [ ] **Step 5:** commit `feat(tui): edit segment fields with a color picker`.

### Task 4: salvar, sair e `csl edit`

**Files:**
- Create: `internal/tui/save.go`, `internal/tui/save_test.go`
- Modify: `internal/cli/cli.go` (comando `edit`), `internal/cli/cli_test.go`

**Interfaces:**
- Consumes: `config.Encode`, `app.LoadConfig`.
- Produces:
  - `ctrl+s`: se o arquivo existe e é a primeira gravação da sessão, pergunta `Comments in config.toml will be lost; a backup goes to config.toml.bak. Save? (y/n)`; `y` → copia para `.bak` (só na primeira gravação), grava atômico (`*.tmp` + rename), dirty = false, mensagem "saved". Erro → mensagem com o erro, dirty continua.
  - `q` com dirty → `Unsaved changes. Save before quitting? (y/n/esc)`; `y` salva e sai; `n` sai; `esc` volta.
  - `csl edit [--config path]`: carrega a config do usuário (inválida → abre o preset padrão e avisa na barra de status; ausente → preset padrão, arquivo criado só ao salvar). Roda `tea.NewProgram(m, tea.WithAltScreen())`. stdin que não é terminal → erro 1 "csl edit needs a terminal".

- [ ] **Step 1: testes** `TestSaveFirstTimeAsksAndBacksUp`, `TestSaveNewFileNoPrompt` (arquivo ausente: grava direto, sem `.bak`), `TestSaveErrorKeepsDirty` (diretório somente leitura), `TestQuitDirtyAsks` (`n` → `tea.Quit`), `TestQuitDirtySaves`, `TestSavedFileParses` (o arquivo gravado passa em `app.ParseConfig` e renderiza igual ao estado da TUI), `TestEditNeedsTerminal` (cli).
- [ ] **Step 2–4:** FAIL → implementar → PASS.
- [ ] **Step 5:** commit `feat(cli): add csl edit`.
