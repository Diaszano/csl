# csl Fase 5: distribuição e CI — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Releases reproduzíveis com GoReleaser (darwin/linux/windows × amd64/arm64, checksums, Homebrew), CI no GitHub Actions em macOS, Linux e Windows, e um teste de desempenho que falha se os benchmarks regredirem mais de 20 %.

**Architecture:** `.goreleaser.yaml` injeta `cli.Version`/`cli.Commit` por `-ldflags`. `.github/workflows/ci.yml` roda vet e testes nos três sistemas, `-race` no Linux, checa tamanho do binário e compara benchmarks do PR com a base usando `tools/benchcheck` (programa Go sem dependências, testado). `.github/workflows/release.yml` publica em tag `v*`. Um README em inglês explica instalação e uso.

**Tech Stack:** GoReleaser v2, GitHub Actions, Go 1.27.

**Spec:** `docs/superpowers/specs/2026-12-15-csl-design.md` (seções 9, 10, 11).

## Global Constraints

- Alvos: darwin, linux, windows × amd64, arm64; `CGO_ENABLED=0`; checksums; release no GitHub.
- `go install github.com/Diaszano/csl/cmd/csl@latest` continua funcionando.
- Homebrew tap; Scoop fica para a v1.x; sem script `curl | sh`.
- Benchmarks rodam na CI e falham se regredirem mais de 20 %.
- Tamanho do binário < 15 MB.
- Nada é publicado daqui: sem remoto, sem push, sem tag. Só arquivos e validação local (`goreleaser check`, `goreleaser build --snapshot`, `actionlint`).
- Commits: Conventional Commits em inglês, assunto até 72 caracteres, sem atribuição a IA.

## Review Focus

- Testes que dependem de Unix (symlink, chmod de diretório, script shell no lugar do git) pulam no Windows em vez de falhar.
- `go build` sem `.exe` no Windows em `TestBinary*`.
- Benchmark ruidoso na CI: comparação por mediana de várias execuções, base e PR na mesma máquina.
- Versão `dev` em builds sem ldflags; `csl version` mostra a tag em releases.
- Workflows com permissões mínimas.

---

### Task 1: testes portáveis para Windows

**Files:**
- Modify: testes que usam symlink, `chmod` de diretório, script shell ou binário sem `.exe` (`internal/tui/save_test.go`, `internal/settings/settings_test.go`, `internal/cli/install_test.go`, `internal/gitinfo/fetch_test.go`, `cmd/csl/main_test.go`).

- [ ] **Step 1:** `GOOS=windows go vet ./...` e `GOOS=windows go test -c` de cada pacote compilam.
- [ ] **Step 2:** cada teste Unix-only pula com `runtime.GOOS == "windows"`; binários de teste usam `"csl" + exeSuffix`.
- [ ] **Step 3:** `go test ./... -count=1` PASS (macOS).
- [ ] **Step 4:** commit `test: skip unix-only cases on windows`.

### Task 2: `tools/benchcheck`

**Files:**
- Create: `tools/benchcheck/main.go`, `tools/benchcheck/main_test.go`

**Interfaces:**
- Produces: `benchcheck -base base.txt -head head.txt [-max 1.20]` lê saídas de `go test -bench` (linhas `BenchmarkX-N  iters  V ns/op ...`), agrupa por nome sem o sufixo `-N`, usa a mediana de ns/op, imprime uma tabela (nome, base, head, razão) e sai 1 se algum benchmark presente nos dois tiver `head/base > max`. Benchmark só de um lado: aviso, não falha.
- Funções testáveis: `parse(r io.Reader) map[string][]float64`, `median([]float64) float64`, `compare(base, head map[string][]float64, max float64) (rows []row, failed bool)`.

- [ ] **Step 1: testes** `TestParse` (sufixo `-11` removido, várias execuções agrupadas, linhas que não são benchmark ignoradas), `TestMedian`, `TestCompareFailsAbove20Percent`, `TestCompareIgnoresOneSided`.
- [ ] **Step 2–4:** FAIL → implementar → PASS.
- [ ] **Step 5:** commit `build: add benchmark regression checker`.

### Task 3: GoReleaser e workflows

**Files:**
- Create: `.goreleaser.yaml`, `.github/workflows/ci.yml`, `.github/workflows/release.yml`

**Interfaces:**
- `.goreleaser.yaml` (v2): build `./cmd/csl`, `CGO_ENABLED=0`, `-s -w -X github.com/Diaszano/csl/internal/cli.Version={{.Version}} -X github.com/Diaszano/csl/internal/cli.Commit={{.ShortCommit}}`, goos/goarch da spec, archives tar.gz (zip no Windows), checksum, changelog por Conventional Commits, Homebrew no repo `Diaszano/homebrew-tap` com token `HOMEBREW_TAP_TOKEN` (pula o upload se o token faltar).
- `ci.yml`: em push e pull_request; `permissions: contents: read`; jobs:
  - `test` (matriz ubuntu/macos/windows): `go vet ./...`, `go test ./... -count=1`; Linux também `-race`.
  - `size`: build estático linux/amd64 e falha se > 15 MB.
  - `bench` (só em pull_request): checkout da base e do PR, `go test -run '^$' -bench . -count 6 ./internal/app/ ./internal/gitinfo/` em cada, `go run ./tools/benchcheck`.
- `release.yml`: em tag `v*`; `permissions: contents: write`; testes e `goreleaser release --clean`.

- [ ] **Step 1:** `goreleaser check` OK; `goreleaser build --snapshot --clean --single-target` gera binário que imprime a versão snapshot em `csl version`.
- [ ] **Step 2:** `actionlint` sem erros.
- [ ] **Step 3:** commit `ci: add goreleaser config and github workflows`.

### Task 4: README

**Files:**
- Create: `README.md`

- [ ] **Step 1:** README em inglês: o que é, captura em texto do preset padrão, instalação (`brew`, `go install`, releases), `csl install`, `csl edit`, comandos, config (esquema resumido com exemplo), presets e temas, desempenho, como contribuir (testes, goldens com `-update`). Sem prometer o que não existe.
- [ ] **Step 2:** commit `docs: add readme`.
