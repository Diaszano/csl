# csl Fase 2: git, cache e timeouts — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** O segmento `git` mostra branch e estado (✓/✗, contagens, ahead/behind) com cache em disco, timeout e atualizador desanexado, sem exigir o binário `git`.

**Architecture:** Um pacote `internal/cache` faz escrita atômica de entradas JSON. Um pacote `internal/gitinfo` acha a raiz do repo, lê `HEAD` direto e calcula o status (binário `git` se existir, senão go-git), com cache por chave (índice + HEAD), TTL de 5 s e timeout do render. Se o cálculo estoura o timeout, o render mostra o valor vencido e dispara `csl __git-refresh <raiz>` desanexado, protegido por lock. `app.Render` só chama o provedor quando algum segmento é `git`.

**Tech Stack:** Go 1.27, `github.com/go-git/go-git/v5` (fallback e testes), stdlib (`os/exec`, `crypto/sha256`, `encoding/json`).

**Spec:** `docs/superpowers/specs/2026-12-15-csl-design.md` (seções 6.4, 6.6, 6.8, 8, 9, 10).

## Global Constraints

- O render sai sempre com código 0 e nunca espera o atualizador.
- O binário `git` é otimização opcional, nunca requisito: sem ele, usa go-git.
- Timeout padrão do render: `timeout_ms = 80`. TTL do cache de git: 5 s.
- Lock do atualizador: `<cache>/git-<hash>.lock`, `O_CREATE|O_EXCL`; lock com menos de 60 s bloqueia novo disparo; mais velho é órfão e substituído. Limite duro do atualizador: 60 s.
- Diretório de cache: `os.UserCacheDir()/csl/`; `CSL_CACHE_DIR` sobrescreve (testes).
- Escrita atômica: `*.tmp` no mesmo diretório + `rename`. Limpeza: entradas com mais de 24 h, no máximo uma vez por hora (arquivo-marcador).
- `git.background_refresh = false` desliga o atualizador.
- Commits: Conventional Commits em inglês, assunto até 72 caracteres, sem linha de atribuição a IA.

## Review Focus

- Diretório que não é repo, ou `current_dir` ausente: o segmento some, sem erro e sem tocar no cache.
- Worktree (`.git` arquivo com `gitdir:`) e HEAD destacado: branch correta e hash curto de 7.
- Renders simultâneos com git lento: só um atualizador por repo; lock órfão é recuperado.
- Arquivo de cache corrompido ou `.tmp` órfão: tratado como ausente, nunca quebra o render.
- Nome de branch com sequência de controle: sanitizado antes de ir para o terminal.

---

### Task 1: cache em disco

**Files:**
- Create: `internal/cache/cache.go`, `internal/cache/cache_test.go`

**Interfaces:**
- Produces:
  - `func Dir(getenv func(string) string) string` — `CSL_CACHE_DIR`, senão `os.UserCacheDir()/csl`, senão `os.TempDir()/csl`.
  - `func Load(dir, name string, v any) bool` — lê `dir/name` como JSON; falso se ausente ou corrompido.
  - `func Store(dir, name string, v any) error` — cria `dir`, grava `name.<rand>.tmp`, `rename` para `name`.
  - `func Prune(dir string, now time.Time)` — se o marcador `.pruned` tem menos de 1 h, não faz nada; senão apaga arquivos com mtime > 24 h e toca o marcador.

- [ ] **Step 1: testes** `TestStoreLoadRoundTrip`, `TestLoadCorruptIsMiss` (arquivo com `{"a":`), `TestLoadMissingIsMiss`, `TestStoreLeavesNoTmp` (após Store, nenhum `*.tmp` no dir), `TestPruneRemovesOldOnlyHourly` (arquivo com mtime de 25 h some; um de 1 h fica; segunda chamada dentro da hora não apaga um arquivo velho criado depois), `TestDirEnvOverride`.
- [ ] **Step 2:** `go test ./internal/cache/` → FAIL (pacote não existe).
- [ ] **Step 3:** implementar.
- [ ] **Step 4:** `go test ./internal/cache/` → PASS.
- [ ] **Step 5:** commit `feat(cache): add atomic file cache with pruning`.

### Task 2: leitura do repo e parse do status

**Files:**
- Create: `internal/gitinfo/repo.go`, `internal/gitinfo/status.go`, `internal/gitinfo/gitinfo_test.go`, `internal/gitinfo/testutil_test.go`

**Interfaces:**
- Produces:
  - `type Repo struct { Root, GitDir string }`
  - `func FindRepo(dir string) (Repo, bool)` — sobe de `dir` até achar `.git` (diretório, ou arquivo `gitdir: <path>` relativo à pasta).
  - `func (r Repo) Head() string` — `ref: refs/heads/x` → `x`; outro `ref:` → o nome após `refs/`; hash → 7 primeiros caracteres; erro → `""`.
  - `func (r Repo) Key() string` — `HEAD` + mtime (ns) e tamanho de `GitDir/index` (`"-"` se ausente).
  - `type Status struct { Branch string; Known, Dirty, Stale bool; Staged, Modified, Untracked, Ahead, Behind int }` (tags JSON).
  - `func ParsePorcelain(b []byte) Status` — porcelain v2 `--branch`: `# branch.ab +A -B`; linhas `1`/`2` contam X≠`.` como staged e Y≠`.` como modified; `u` conta como modified; `?` untracked; qualquer entrada → Dirty. `Known = true`. Branch fica vazia (vem de `Head`).
- Test helper (`testutil_test.go`): `initRepo(t) (dir string)` com go-git: `PlainInit`, arquivo `a.txt`, add, commit.

- [ ] **Step 1: testes** `TestFindRepoFromSubdir`, `TestFindRepoNone` (TempDir sem `.git`), `TestFindRepoWorktreeFile` (`.git` arquivo apontando para outro dir com `HEAD`), `TestHeadBranch`, `TestHeadDetached` (HEAD com hash → 7 chars), `TestKeyChangesWithIndex` (depois de `git add` via go-git a chave muda), `TestParsePorcelain` (tabela: limpo; `1 M. …` → staged 1; `1 .M …` → modified 1; `? x` → untracked 1; `# branch.ab +2 -1` → ahead 2 behind 1; `u UU …` → modified 1).
- [ ] **Step 2:** `go get github.com/go-git/go-git/v5` e `go test ./internal/gitinfo/` → FAIL.
- [ ] **Step 3:** implementar.
- [ ] **Step 4:** PASS.
- [ ] **Step 5:** commit `feat(gitinfo): find repo, read HEAD and parse porcelain status`.

### Task 3: cálculo do status, cache, timeout e atualizador

**Files:**
- Create: `internal/gitinfo/compute.go`, `internal/gitinfo/fetch.go`, `internal/gitinfo/refresh.go`, `internal/gitinfo/spawn_unix.go`, `internal/gitinfo/spawn_windows.go`, testes em `internal/gitinfo/fetch_test.go`

**Interfaces:**
- Produces:
  - `func Compute(ctx context.Context, r Repo) (Status, error)` — se `exec.LookPath("git")` acha o binário: `git --no-optional-locks -C <root> status --porcelain=v2 --branch` com `exec.CommandContext`, depois `ParsePorcelain`. Senão: go-git `PlainOpenWithOptions(root, {DetectDotGit: false, EnableDotGitCommonDir: true})`, `Worktree().Status()`, contagens por código (Staging≠Unmodified e ≠Untracked → staged; Worktree≠Unmodified e ≠Untracked → modified; Untracked → untracked), sem ahead/behind; roda numa goroutine e respeita `ctx.Done()`.
  - `var computeFn = Compute` (trocável nos testes).
  - `type Options struct { CacheDir string; Timeout, TTL time.Duration; Background bool; Spawn func(root string); Now time.Time }`
  - `func Fetch(dir string, o Options) (Status, bool)` — falso se não há repo. Fluxo: `FindRepo`; `Branch = Head()`; cache `git-<sha256(root)[:16]>.json` com `entry{Key string; At time.Time; Took time.Duration; Status Status}`. Entrada com mesma chave e `Now-At < TTL` → usa. Se `entry.Took > Timeout` → não calcula inline. Senão `computeFn` com `context.WithTimeout(Timeout)`; sucesso → grava entrada e devolve. Falha/timeout ou pulado → se `Background`, `maybeSpawn` (não dispara se o lock existe com menos de 60 s); devolve a entrada antiga com `Stale = true`, ou só a branch (`Known = false`).
  - `func Refresh(root, cacheDir string, now func() time.Time) error` — adquire o lock com `O_CREATE|O_EXCL` (lock com mais de 60 s é removido e tenta de novo uma vez; senão sai sem erro); `Compute` com 60 s; grava a entrada; remove o lock.
  - `func Spawn(root string)` — `os.Executable()`, `exec.Command(exe, "__git-refresh", root)`, stdin/stdout/stderr nil, `SysProcAttr` desanexado (`Setsid: true` no Unix; `CreationFlags: DETACHED_PROCESS|CREATE_NEW_PROCESS_GROUP` no Windows), `Start` e `Process.Release`.

- [ ] **Step 1: testes**
  - `TestComputeCleanAndDirty` (repo de `initRepo`; limpo → `Known && !Dirty`; após escrever `b.txt` → `Untracked==1 && Dirty`).
  - `TestComputeGoGitFallback` (`t.Setenv("PATH", "")`; mesmos asserts).
  - `TestFetchUsesFreshCache` (`computeFn` contador; duas chamadas no mesmo `Now` → 1 cálculo).
  - `TestFetchTimeoutServesStaleAndSpawns` (entrada antiga gravada; `computeFn` bloqueia até `ctx.Done()`; `Timeout` 10 ms → `Stale && Known`, `Spawn` chamado 1 vez).
  - `TestFetchNoCacheTimeoutBranchOnly` (`Known == false`, `Branch` preenchida).
  - `TestFetchSlowRepoSkipsInline` (entrada com `Took > Timeout` e chave velha → `computeFn` não é chamado, `Spawn` é).
  - `TestFetchNoSpawnWhenLockFresh` (lock criado agora → `Spawn` não é chamado).
  - `TestFetchNoBackground` (`Background=false` → `Spawn` nunca).
  - `TestRefreshWritesCacheAndLock` (após `Refresh`, entrada existe e o lock não).
  - `TestRefreshSkipsWhenLocked` (lock fresco → `computeFn` não é chamado); `TestRefreshStealsOrphanLock` (lock com mtime de 2 min → calcula).
  - `TestFetchNotARepo` → `ok == false`, nenhum arquivo no cache dir.
- [ ] **Step 2:** FAIL.
- [ ] **Step 3:** implementar.
- [ ] **Step 4:** `go test ./internal/gitinfo/ -race` → PASS.
- [ ] **Step 5:** commit `feat(gitinfo): compute status with cache, timeout and refresher`.

### Task 4: segmento `git`, config e ligação no render

**Files:**
- Modify: `internal/config/config.go` (`Git GitOptions \`toml:"git"\``, `type GitOptions struct { BackgroundRefresh *bool \`toml:"background_refresh"\` }`)
- Modify: `internal/segment/segment.go` (`Context.Git *gitinfo.Status`; `FORCE_HYPERLINK=1` usa o link natural quando `link` está vazio)
- Modify: `internal/segment/util.go` (troca o stub do git)
- Modify: `internal/app/app.go` (`var Spawn = gitinfo.Spawn`; chama `gitinfo.Fetch` só se algum segmento, inclusive filhos de group, é `git`; depois `cache.Prune`)
- Modify: `internal/preset/presets/*.toml` que usam git (`open = "(", close = ")", punct_style = "muted", value_styles = { dirty = "yellow", clean = "yellow" }`)
- Modify: `cmd/csl/main.go` (`csl __git-refresh <raiz>` chama `gitinfo.Refresh` e sai 0; `recover` no topo de `run`)
- Test: `internal/segment/git_test.go`, `internal/app/app_test.go`, `cmd/csl/main_test.go`

**Interfaces:**
- Consumes: `gitinfo.Fetch`, `gitinfo.Options`, `gitinfo.Spawn`, `gitinfo.Refresh`, `cache.Dir`, `cache.Prune`.
- Produces: segmento `git` com `show` (padrão `["dirty","branch"]`; aceita `ahead`, `behind`, `staged`, `modified`, `untracked`), `open`/`close`/`punct_style`, `value_styles` `dirty`/`clean`/`stale`. Saída em spans: `open`, partes unidas por espaço, `close`. `dirty` → `✗`/`✓` (estilo `value_styles[dirty|clean]`, ou `stale` quando vencido, padrão `style`), só se `Known`. `branch` → `Sanitize(Branch)` em `style`. Contadores só quando > 0: `↑N`, `↓N`, `+N`, `~N`, `?N`. Oculto se `Context.Git == nil` ou nenhuma parte tem texto.

- [ ] **Step 1: testes**
  - `TestGitSegmentScriptLook`: `Context.Git = &Status{Branch:"main", Known:true}` com o segmento do preset → spans `(`, `✓`, ` `, `main`, `)` com os estilos `muted`, `yellow`, `green`; e `✗` quando `Dirty`.
  - `TestGitSegmentCountersAndHidden`: `show=["branch","ahead","untracked"]` com `Ahead:2` → `main ↑2`; `Untracked:0` some; `Git == nil` → oculto.
  - `TestGitSegmentSanitizesBranch`: branch `"a\x1b[31mb"` não leva ESC para a saída.
  - `TestRenderWithGitRepo` (app): repo de go-git em TempDir, `CSL_CACHE_DIR` em TempDir, `Spawn` trocado por contador → linha 1 contém `✓` e o nome da branch; após escrever arquivo e avançar `now` 6 s → `✗`.
  - `TestRenderNoGitSegmentNoCache`: preset `minimal` sem git (ou config sem git) → cache dir continua vazio.
  - `TestBinaryGitRefresh` (main): binário real, config com `timeout_ms = 1`… e `computeFn` real; render dispara `__git-refresh`; em até 3 s o arquivo `git-*.json` aparece no `CSL_CACHE_DIR`; o render seguinte mostra `✓`.
  - `TestRunRecoversPanic`: `run` com um `Reader` que entra em pânico → retorna 0.
- [ ] **Step 2:** FAIL.
- [ ] **Step 3:** implementar.
- [ ] **Step 4:** `go vet ./... && go test ./... -count=1` → PASS; goldens sem mudança (o `current_dir` deles não é repo).
- [ ] **Step 5:** commit `feat: render git segment with cached status`.

### Task 5: benchmarks e medições

**Files:**
- Create: `internal/gitinfo/bench_test.go`, `internal/app/bench_test.go` (se já não existir `BenchmarkRender`, estender)

**Interfaces:** nenhuma nova.

- [ ] **Step 1:** `BenchmarkFetchWarm` (cache válido) e `BenchmarkFetchCold` (TTL 0, repo de go-git com 50 arquivos) e `BenchmarkRenderWithGit`.
- [ ] **Step 2:** `go test -bench . -run ^$ ./internal/gitinfo/ ./internal/app/` → números impressos; anotar no ledger.
- [ ] **Step 3:** medir o binário: 50 renders com git quente neste repo (`for` em shell, `time`) e comparar com as metas da seção 9 (< 5 ms quente). Anotar.
- [ ] **Step 4:** commit `test: add git and render benchmarks`.
