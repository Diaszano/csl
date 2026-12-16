# csl Fase 3: CLI — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Os subcomandos `init`, `install`, `uninstall`, `preview`, `themes`, `presets`, `doctor`, `export`, `import` e `version` funcionam, para uma pessoa instalar e trocar o `statusline.sh` pelo `csl` sem editar JSON à mão.

**Architecture:** `cmd/csl/main.go` continua fazendo o render quando não há argumentos e passa os subcomandos para `internal/cli`, que recebe um `cli.Env` (stdin, stdout, stderr, getenv, now, caminho do executável, GOOS) para ser testável sem processo real. O merge no `settings.json` fica em `internal/settings`, que preserva a ordem das chaves lendo o objeto de topo com `json.Decoder.Token` e `json.RawMessage`. Cenários de exemplo ficam embutidos em `internal/preset/samples/*.json` (a TUI da Fase 4 reaproveita).

**Tech Stack:** Go 1.27, stdlib (`flag`, `encoding/json`, `compress/flate`, `encoding/base64`, `runtime/debug`).

**Spec:** `docs/superpowers/specs/2026-12-15-csl-design.md` (seções 6.3, 6.5, 6.10, 8).

## Global Constraints

- O render (sem argumentos) não muda e sai sempre 0. Subcomandos podem sair 1 em erro e 2 em uso errado.
- `settings.json`: respeita `CLAUDE_CONFIG_DIR`; `--project` usa `./.claude/settings.json`. Backup `settings.json.csl-backup-YYYYMMDD-HHMMSS` antes de alterar. Ordem e conteúdo das chaves que não são `statusLine` sobrevivem. JSON inválido: aborta sem alterar nada e explica. Escrita atômica.
- `statusLine` gravado: `{"type": "command", "command": "<caminho absoluto>"}` mais `padding`/`refreshInterval` se pedidos. No Windows, barras `/`.
- `statusLine` existente com outro comando: mostra o atual e pede confirmação (`--yes` pula).
- `init` não sobrescreve sem `--force`. `import` também não.
- Formato de compartilhamento: `csl1:` + base64 URL sem padding de TOML comprimido com flate. `import` valida (parse + `segment.Validate`) antes de gravar.
- Commits: Conventional Commits em inglês, assunto até 72 caracteres, sem atribuição a IA.

## Review Focus

- `settings.json` com BOM, vazio, só espaços, array no topo ou chaves duplicadas: nunca grava algo pior que o original.
- Caminho com espaços no comando instalado: o Claude Code roda o comando por shell; aspas necessárias.
- `install` rodado de dentro de um link simbólico (Homebrew): o caminho gravado continua válido após upgrade.
- `import` com string truncada ou maliciosa (bomba de descompressão): erro claro, nada gravado, memória limitada.
- `doctor` num ambiente sem `settings.json` e sem config: relata, não quebra.

---

### Task 1: merge do `settings.json`

**Files:**
- Create: `internal/settings/settings.go`, `internal/settings/settings_test.go`

**Interfaces:**
- Produces:
  - `func Path(getenv func(string) string, project bool, cwd string) string` — projeto: `cwd/.claude/settings.json`; senão `CLAUDE_CONFIG_DIR/settings.json` ou `HOME/.claude/settings.json`.
  - `type StatusLine struct { Type string \`json:"type"\`; Command string \`json:"command"\`; Padding *int \`json:"padding,omitempty"\`; RefreshInterval *int \`json:"refreshInterval,omitempty"\` }`
  - `func Current(path string) (json.RawMessage, error)` — valor atual de `statusLine`; `nil, nil` se ausente ou arquivo inexistente; erro se o JSON é inválido.
  - `func Install(path string, sl StatusLine, now time.Time) (backup string, err error)` — arquivo inexistente/vazio vira `{}`; troca `statusLine` no lugar ou acrescenta no fim; backup só se o arquivo existia; grava com indentação de 2 espaços e newline final, mantendo o modo do arquivo; cria o diretório se preciso.
  - `func Uninstall(path string, now time.Time) (removed bool, backup string, err error)`.
  - `func Command(exe, goos string) string` — barras `/` no Windows; aspas duplas se houver espaço.
- Decoder: lê o objeto de topo com `Token()` (chave) + `Decode(&json.RawMessage)` (valor); BOM UTF-8 inicial é ignorado; topo que não é objeto, chave duplicada `statusLine` ou lixo depois do objeto → erro.

- [ ] **Step 1: testes** `TestPathVariants`, `TestInstallMissingFile` (cria dir e arquivo, sem backup), `TestInstallEmptyFile`, `TestInstallKeepsOrderAndUnknownKeys` (`{"z":1,"a":{"b":[1,2]},"statusLine":{"type":"command","command":"old"},"m":"x"}` → chaves na ordem z, a, statusLine, m; `a` intacto; command novo), `TestInstallAppendsWhenAbsent`, `TestInstallInvalidJSONChangesNothing` (bytes e ausência de backup conferidos), `TestInstallRejectsNonObject` (`[1]`), `TestInstallBOM`, `TestInstallBackupName` (`settings.json.csl-backup-20261215-103000` para `now` fixo), `TestUninstallRemovesOnlyStatusLine`, `TestUninstallAbsentIsNoop` (sem backup), `TestCurrent`, `TestCommandQuotingAndWindows`.
- [ ] **Step 2:** FAIL.
- [ ] **Step 3:** implementar.
- [ ] **Step 4:** PASS.
- [ ] **Step 5:** commit `feat(settings): merge statusLine into settings.json preserving order`.

### Task 2: base da CLI, `version`, `init`, `preview`, `themes`, `presets`

**Files:**
- Create: `internal/cli/cli.go`, `internal/cli/cli_test.go`, `internal/preset/samples/{full,new-session,context-high,no-git,no-rate-limits,pr,worktree}.json`
- Modify: `internal/preset/preset.go` (`Sample(name) ([]byte, error)`, `SampleNames() []string`), `cmd/csl/main.go` (com argumentos, chama `cli.Main`)

**Interfaces:**
- Produces:
  - `type Env struct { Stdin io.Reader; Stdout, Stderr io.Writer; Getenv func(string) string; Now time.Time; Exe, GOOS, Cwd string }`
  - `func Main(args []string, e Env) int` — `args` sem o nome do programa. Desconhecido → uso no stderr, 2. `help`/`-h` → uso, 0.
  - `var Version, Commit = "dev", ""` (ldflags); `version` imprime `csl <Version> (<Commit>)`, com `Commit` do `debug.ReadBuildInfo` (`vcs.revision`, 12 chars) quando vazio.
  - `init [--preset nome] [--force]` — grava o TOML do preset em `config.Path`; existe e sem `--force` → erro 1 com o caminho.
  - `preview [--input arquivo] [--sample nome] [--width N] [--preset nome]` — render com `app.Render`; `--width` vira `COLUMNS`; sem `--preset`, usa a config do usuário (ou a padrão); imprime com `\n` final.
  - `themes` — uma linha por tema: nome + amostras das 11 cores (`█` coloridos no modo detectado). `presets` — nome e o preview do preset com o sample `full`.
- Samples: `full` = `testdata/inputs/full.json` com `current_dir` `/home/user/project`; os outros variam o caso que o nome diz.

- [ ] **Step 1: testes** `TestUnknownCommandExit2`, `TestVersion`, `TestInitWritesPreset` (arquivo igual a `preset.Config`), `TestInitRefusesOverwrite`, `TestInitForce`, `TestInitUnknownPreset` (exit 1), `TestPreviewSampleWidth` (`--width 30` → nenhuma linha visível > 26 colunas), `TestPreviewInputFile`, `TestThemesListsAll`, `TestPresetsListsAll`, `TestSamplesParse` (cada sample decodifica e renderiza algo com o preset padrão).
- [ ] **Step 2:** FAIL. **Step 3:** implementar. **Step 4:** `go test ./... -count=1` PASS.
- [ ] **Step 5:** commit `feat(cli): add init, preview, themes, presets and version`.

### Task 3: `install` e `uninstall`

**Files:**
- Create: `internal/cli/install.go`, `internal/cli/install_test.go`

**Interfaces:**
- Consumes: `settings.Path/Current/Install/Uninstall/Command`, `init` (função interna de Task 2).
- Produces:
  - `install [--preset nome] [--project] [--yes] [--padding N] [--refresh-interval N]`: caminho do binário = `e.Exe`, ou o resultado de `exec.LookPath("csl")` quando é o mesmo arquivo (`os.SameFile`), para sobreviver a upgrades do Homebrew. `statusLine` atual com outro comando → mostra e pergunta `Replace it? [y/N]` lendo `e.Stdin` (sem `--yes`; resposta diferente de `y`/`yes` → exit 1, nada gravado). Mesmo comando → regrava sem perguntar. Cria a config se não existir (com `padding` quando `--padding`). Imprime o caminho alterado, o backup e um preview com o sample `full`.
  - `uninstall [--project]`: remove `statusLine`, imprime backup; ausente → "nothing to remove", exit 0.

- [ ] **Step 1: testes** `TestInstallFresh` (HOME temporário: settings criado com o comando, config criada, saída contém o preview), `TestInstallAsksBeforeReplacing` (stdin `n\n` → exit 1, arquivo igual), `TestInstallYesReplaces`, `TestInstallSameCommandNoPrompt`, `TestInstallProject` (`Cwd` temporário), `TestInstallPaddingAndRefresh`, `TestInstallInvalidSettings` (exit 1, mensagem cita o arquivo, nada muda), `TestUninstall`.
- [ ] **Step 2–4:** FAIL → implementar → PASS.
- [ ] **Step 5:** commit `feat(cli): add install and uninstall`.

### Task 4: `export` e `import`

**Files:**
- Create: `internal/cli/share.go`, `internal/cli/share_test.go`

**Interfaces:**
- Produces:
  - `func Encode(toml []byte) string` — `csl1:` + base64 RawURL de flate (nível máximo).
  - `func Decode(s string) ([]byte, error)` — espaços ignorados; prefixo obrigatório; descompressão limitada a 256 KiB (acima → erro).
  - `export` — config do usuário (ou o preset padrão, se não houver) → `Encode` no stdout.
  - `import <string> [--force]` — `Decode`, `config.Parse`, `segment.Validate`; grava em `config.Path`; existe e sem `--force` → erro 1; com `--force`, copia o atual para `config.toml.bak` antes.

- [ ] **Step 1: testes** `TestEncodeDecodeRoundTrip`, `TestDecodeRejects` (sem prefixo, base64 inválido, flate truncado), `TestDecodeBomb` (1 MiB de zeros comprimido → erro), `TestImportValidates` (TOML com tipo de segmento desconhecido → exit 1, nada gravado), `TestImportForceBackup`, `TestExportImportCLI` (export da config atual, import em outro HOME, arquivos iguais).
- [ ] **Step 2–4:** FAIL → implementar → PASS.
- [ ] **Step 5:** commit `feat(cli): add export and import of shareable designs`.

### Task 5: `doctor`

**Files:**
- Create: `internal/cli/doctor.go`, `internal/cli/doctor_test.go`

**Interfaces:**
- Produces: `doctor` imprime uma linha por verificação, `✓`/`!`/`✗` + texto:
  - config: caminho; ausente → `!` (usa o preset padrão); erro de parse/validação → `✗` com a mensagem.
  - instalação: `statusLine` do settings do usuário (e do projeto, se existir); aponta para este binário (`os.SameFile` com o caminho do comando, sem aspas) → `✓`; outro comando → `!` mostrando qual; ausente → `✗` com a dica `csl install`.
  - terminal: modo de cor detectado e `COLUMNS` (ou "unknown").
  - git: binário encontrado (`✓` caminho) ou `!` "go-git fallback".
  - cache: diretório gravável (cria e apaga um arquivo).
  - tempo: 20 renders do sample `full` com a config atual; média e máximo; `!` se a média > 5 ms.
  - Exit 1 se algum `✗`, senão 0.

- [ ] **Step 1: testes** `TestDoctorHealthy` (config válida, settings apontando para `e.Exe` → nenhum `✗`, exit 0), `TestDoctorBadConfig` (`✗` com a mensagem do parse, exit 1), `TestDoctorNotInstalled` (`✗` e a dica), `TestDoctorOtherCommand` (`!` com o comando atual).
- [ ] **Step 2–4:** FAIL → implementar → PASS.
- [ ] **Step 5:** commit `feat(cli): add doctor`.
