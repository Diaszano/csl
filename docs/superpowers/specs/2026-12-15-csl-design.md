# csl — status line para o Claude Code, em Go

Data: 2026-12-15
Status: rascunho para aprovação

## 1. Intenção

`csl` é uma ferramenta de status line para o Claude Code, no espírito do
[statusline.sh](https://statusline.sh/), mas entregue como **um único binário Go**.

Por quê:

- O statusline.sh gera scripts bash/PowerShell que dependem do que existe na
  máquina (`jq`, `python`, `git`, versão do bash). O `csl` não depende de nada
  fora do binário.
- Precisa ser **rápido e leve**: o Claude Code executa o comando a cada
  atualização (debounce de 300 ms) e **cancela** a execução em andamento se
  outra atualização chegar. Um render lento significa barra vazia ou atrasada.
- É **para outras pessoas**, não só para o autor: configurável, com temas,
  construtor visual e instalador.

Referência de funcionalidades e visual: o script atual do autor
(`~/.claude/statusline.sh`, Catppuccin Mocha, 3 linhas). Ele vira o preset
padrão `catppuccin-3l`. O preset é **igual ao script no caso normal** (todos
os campos presentes, git respondendo a tempo). Fora disso valem as regras
desta spec: segmento sem dado some, cor se adapta ao terminal, linha longa é
truncada. Quem quiser o comportamento antigo liga `show_empty = true`.

## 2. Objetivos, não-objetivos e anti-objetivos

**Objetivos**

- Binário único, estático (`CGO_ENABLED=0`), para macOS, Linux e Windows
  (amd64 e arm64).
- Nenhuma dependência de runtime fora do binário. Bibliotecas Go são
  permitidas.
- Render rápido: metas na seção 9.
- Configuração por arquivo TOML, com temas e presets embutidos.
- Construtor visual em TUI dentro do binário (`csl edit`) com preview ao vivo.
- Instalador que faz merge seguro no `settings.json` do Claude Code.
- Cobrir todos os campos do JSON de entrada do Claude Code como segmentos.

**Não-objetivos (v1)**

- Construtor web, galeria online ou qualquer serviço hospedado.
- Daemon ou processo residente.
- Linguagem de template livre (estilo Starship).
- Plugins externos (segmentos definidos por scripts do usuário). Ver seção 13.

**Anti-objetivos (falha mesmo que "funcione")**

- Deixar um processo residente em segundo plano. A única exceção é o
  atualizador de git da seção 6.6: um processo filho de vida curta que
  termina sozinho e nunca roda em mais de uma instância por repositório.
- Travar ou atrasar a barra por causa de um segmento lento (ex.: git em repo
  gigante).
- Quebrar ou apagar chaves do `settings.json` do usuário.
- Imprimir lixo ou erro na barra. Em erro, o `csl` imprime o que conseguiu
  (ou nada) e sai com código 0. Diagnóstico vai para stderr e para
  `csl doctor`.
- Exigir que o usuário instale `git`, `jq` ou qualquer outra coisa.

## 3. Restrições do ambiente (Claude Code)

Do contrato documentado em `code.claude.com/docs/en/statusline`:

- Entrada: JSON da sessão no **stdin**, uma vez por execução.
- Saída: **stdout**. Cada linha é uma linha da barra. ANSI e links OSC 8
  são suportados. Só aparece se o código de saída for 0.
- Execução: no início da sessão, após cada mensagem do assistente, após
  `/compact`, troca de modo de permissão ou vim, ao atingir `resets_at` dos
  rate limits ou `expires_at` do cache de prompt, e a cada `refreshInterval`
  se definido. Debounce de 300 ms. **Execução em andamento é cancelada** se
  outra for disparada.
- Ambiente: `COLUMNS` e `LINES` são definidos a cada execução. Largura útil =
  `COLUMNS - 4 - 2 * padding`. Emoji conta como 2 colunas.
- `settings.json`: `statusLine = { type: "command", command, padding?,
  refreshInterval?, hideVimModeIndicator? }`.
- Campos podem estar ausentes ou `null` (ex.: `context_window.used_percentage`
  no início, `rate_limits` para quem não é assinante, `pr`, `worktree`,
  `effort`, `vim`, `prompt_cache`).

Consequência do cancelamento: **toda escrita em disco é atômica** (arquivo
temporário + `rename`). Um processo morto no meio nunca deixa cache corrompido.

## 4. Abordagens consideradas

| | Abordagem | Prós | Contras |
|---|---|---|---|
| **A (escolhida)** | Render sem estado, provedores de dados sob demanda, em paralelo, com timeout, mais cache em arquivo | Nenhum processo residente; simples de raciocinar; rápido no caso comum | Repositório git gigante sem cache quente paga o custo uma vez |
| B | Daemon que observa o repo e responde por socket | Render mais rápido possível | Processo sempre vivo (memória), ciclo de vida, processos órfãos; contradiz "poucos recursos" |
| C | Motor de templates livre (`format = "{{model}} …"`) | Muito flexível | TUI vira editor de texto com marcação; mais lento de interpretar |

Escolha do usuário: **A**. O `format` curto opcional por segmento traz a
flexibilidade da C onde ela importa, sem perder a TUI baseada em blocos.

## 5. Decisões do usuário

- Linguagem: **Go**.
- "Sem dependências" significa nada **fora do binário**. Bibliotecas Go podem
  ser usadas.
- Usar **goroutines** onde elas otimizarem ou paralelizarem trabalho real.
- Público: **outras pessoas também**, como o statusline.sh.
- Construtor: **TUI dentro do binário** (`csl edit`).
- Arquitetura: **A**.
- Preset padrão: igual ao script atual **no caso normal**; regras da spec
  no resto (ver seção 1).
- Git lento: **processo filho de vida curta** preenche o cache (ver 6.6).

## 6. Arquitetura

### 6.1 Layout do repositório

```text
csl/
├── cmd/csl/main.go            # ponto de entrada, roteia subcomandos
├── internal/
│   ├── input/                 # struct do JSON do stdin, decode tolerante
│   ├── config/                # TOML: load, defaults, validação, migração
│   ├── preset/                # presets e temas embutidos (embed.FS)
│   ├── theme/                 # paletas, cores nomeadas, downgrade de cor
│   ├── segment/               # interface Segment, registro, segmentos built-in
│   ├── provider/              # fontes de dados caras: git, sistema, tempo
│   ├── cache/                 # cache em arquivo, escrita atômica, TTL
│   ├── render/                # montagem ANSI, largura, truncamento, OSC 8
│   ├── tui/                   # construtor (Bubble Tea + Lip Gloss)
│   ├── install/               # merge no settings.json com backup
│   └── doctor/                # diagnóstico
├── testdata/                  # JSONs de exemplo e saídas golden
└── docs/
```

### 6.2 Dependências

| Uso | Biblioteca |
|---|---|
| TUI | `charmbracelet/bubbletea`, `bubbles`, `lipgloss` |
| Config | `BurntSushi/toml` |
| Git sem binário | `go-git/go-git/v5` (só no fallback, ver 6.6) |
| Largura de texto | `mattn/go-runewidth` (ou `rivo/uniseg`) |
| Resto | biblioteca padrão (`flag`, `encoding/json`, `context`, `os`) |

Regra: o caminho de render **não importa** pacotes da TUI. Assim o
inicializador do Bubble Tea não pesa no startup do render (ver 9).

### 6.3 Subcomandos

| Comando | O que faz |
|---|---|
| `csl` (sem argumentos) | Render: lê stdin, imprime a barra. É o que o Claude Code chama. Se stdin for um TTY, mostra ajuda curta em vez de esperar entrada. |
| `csl edit` | Abre o construtor TUI. |
| `csl init [--preset nome]` | Cria `config.toml` a partir de um preset. Não sobrescreve sem `--force`. |
| `csl install [--preset nome]` | Grava `statusLine` no `settings.json` do Claude Code (merge + backup). Cria a config se não existir. |
| `csl uninstall` | Remove a chave `statusLine` (com backup). Não apaga a config do csl. |
| `csl preview [--input arquivo] [--width N]` | Renderiza com um JSON de exemplo embutido ou com o arquivo informado. |
| `csl themes` / `csl presets` | Lista temas e presets, com preview. |
| `csl doctor` | Verifica config, instalação, `settings.json`, terminal, git, tempo de render. |
| `csl export` / `csl import <string>` | Compartilha um design como string (TOML comprimido em base64). É a "galeria" sem servidor. |
| `csl version` | Versão e commit. |

### 6.4 Pipeline do render (abordagem A)

```text
stdin ──► decode JSON ──┐
                        ├─► plano: quais segmentos, quais provedores ──► provedores em paralelo (ctx com timeout)
config (TOML/cache) ────┘                                                     │
                                                                              ▼
                                       stdout ◄── 1 write ◄── layout/largura ◄── segmentos renderizam
```

1. **Em paralelo desde o início**: uma goroutine lê e decodifica o stdin;
   outra carrega a config (ver 6.5).
2. **Plano**: a partir da config, monta a lista de segmentos ativos e o
   conjunto de provedores que eles exigem. Provedor que nenhum segmento usa
   não roda.
3. **Provedores** (`provider.Provider`) rodam em goroutines com um
   `context.WithTimeout` global (padrão 80 ms, configurável). Cada um consulta
   o cache antes de fazer trabalho caro.
4. **Segmentos** recebem `(input, dados dos provedores)` e devolvem
   `[]Span` (texto + estilo + link opcional) ou nada (segmento oculto).
   Segmento cujo provedor estourou o timeout é ocultado, ou mostra o valor
   em cache vencido se existir (`stale-while-revalidate`, ver 6.6).
5. **Layout**: junta segmentos por linha com separadores, mede largura
   visível, aplica truncamento por prioridade (ver 6.8).
6. **Saída**: monta tudo num `bytes.Buffer` e faz uma única escrita no
   stdout. Sai com código 0 sempre.

Goroutines só onde há I/O que pode se sobrepor: stdin, config, git, cache.
Segmentos puros (formatar número, barra) rodam em sequência: lançar goroutine
custaria mais do que o trabalho.

### 6.5 Configuração

- Local: `$XDG_CONFIG_HOME/csl/config.toml`, padrão `~/.config/csl/config.toml`
  em macOS e Linux, `%APPDATA%\csl\config.toml` no Windows. A variável
  `CSL_CONFIG` sobrescreve.
- Sem config, usa o preset padrão embutido (o render nunca falha por falta de
  config).
- **Cache da config compilada**: parse de TOML a cada render custa pouco, mas
  não zero. O render guarda a config já validada num arquivo binário
  (`encoding/gob`) no diretório de cache, junto com `mtime` e tamanho do TOML.
  Se o TOML não mudou, carrega o gob. Se mudou, refaz o parse e regrava.
  (Ver seção 12: o builder pode remover isso se o benchmark mostrar que não
  vale.)
- Config inválida: usa o preset padrão, escreve o erro no stderr e no log do
  `csl doctor`. Nunca deixa a barra vazia por erro de config.

Esquema (exemplo):

```toml
version = 1
theme = "catppuccin-mocha"
color_mode = "auto"        # auto | truecolor | 256 | 16 | none
timeout_ms = 80
separator = " "

[[line]]
segments = [
  { type = "prefix", text = "▸", style = "mauve" },
  { type = "dir", style = "bold blue", mode = "basename" },
  { type = "git", style = "green", show = ["dirty", "branch"] },
  { type = "model", style = "bold mauve" },
  { type = "model_info", style = "italic text" },   # effort + ⚡fast
]

[[line]]
segments = [
  { type = "prefix", text = "▸", style = "mauve" },
  { type = "context", display = "bar", label = "Context", style = "italic sapphire",
    levels = [ { at = 70, style = "yellow" }, { at = 90, style = "red" } ] },
  { type = "rate_5h", display = "bar", label = "5h", style = "italic pink" },
  { type = "rate_7d", display = "bar", label = "7d", style = "italic pink" },
]

[[line]]
segments = [
  { type = "prefix", text = "▸", style = "mauve" },
  { type = "duration", format = "Duration ({value})", style = "italic overlay1" },
  { type = "cost", format = "Cost ({value})", decimals = 6, style = "peach" },
  { type = "lines_added", format = "Added ({value})", style = "green" },
  { type = "lines_removed", format = "Removed ({value})", style = "red" },
]

[bar]
width = 10
filled = "▰"
empty = "▱"
```

Opções comuns a todo segmento:

| Chave | Significado |
|---|---|
| `type` | Qual segmento (catálogo na seção 7) |
| `style` | Estilo: atributos (`bold`, `italic`, `dim`, `underline`) + cor de frente + `bg:<cor>`. Cor pode ser nome do tema, `#rrggbb`, `0-255` ou nome ANSI |
| `format` | Texto com `{value}` (e chaves extras do segmento, ex. `{label}`, `{bar}`, `{pct}`). Sem `format`, usa o padrão do segmento |
| `when` | Condição de exibição (ver 6.7). Padrão: oculto se o dado não existe |
| `show_empty` | `true` mostra o segmento mesmo sem dado, com valor zero ou barra vazia (comportamento do script antigo). Padrão `false` |
| `levels` | Troca de estilo por limiar numérico |
| `priority` | Ordem de remoção quando falta largura (menor sai primeiro) |
| `link` | `auto` (usa URL natural do dado, ex. PR) ou URL fixa; vira OSC 8 |
| `icon` | Texto/glifo antes do valor |

### 6.6 Provedores e cache

Interface:

```go
type Provider interface {
    Name() string
    Fetch(ctx context.Context, in *input.Session) (any, error)
}
```

**Git** (o único provedor caro na v1):

- Raiz do repo: sobe a partir de `workspace.current_dir` até achar `.git`
  (diretório ou arquivo `gitdir:` de worktree/submódulo).
- **Branch**: lê `.git/HEAD` direto (sem processo, microssegundos). HEAD
  destacado mostra o hash curto, como o script atual.
- **Ahead/behind, stash**: leitura direta de refs/packed-refs quando possível.
- **Dirty / contagens (staged, modificados, não rastreados)**: é a parte cara.
  Estratégia:
  1. Consulta o cache. Chave = caminho da raiz + `mtime` e tamanho de
     `.git/index` + conteúdo de `HEAD`. TTL padrão 5 s.
  2. Cache válido: usa.
  3. Cache vencido ou ausente: calcula. Se `git` existe no `PATH`, usa
     `git --no-optional-locks status --porcelain=v2 --branch` (mais rápido em
     repos grandes, aproveita fsmonitor). Senão, usa go-git. O binário
     externo é **otimização opcional**, nunca requisito.
  4. Se o cálculo não terminar dentro do timeout: mostra o valor vencido do
     cache (marcado com estilo `dim`, configurável) ou oculta a parte "dirty"
     se não houver cache. Em seguida dispara o **atualizador**:
     - Comando interno `csl __git-refresh <raiz>`, iniciado desanexado
       (`exec.Cmd` com `Setsid` no Unix e `DETACHED_PROCESS` no Windows,
       sem stdin/stdout/stderr herdados), para não ser morto quando o
       Claude Code cancelar o render.
     - Lock por repositório (`<cache>/git-<hash>.lock`, criado com
       `O_CREATE|O_EXCL`). Se o lock existe e tem menos de 60 s, não dispara
       outro. Lock mais velho que isso é considerado órfão e substituído.
     - O atualizador calcula o status sem timeout curto (limite duro de 60 s),
       grava o cache atomicamente, remove o lock e sai.
     - O render que disparou **não espera**: sai imediatamente. O próximo
       render encontra o cache preenchido.
     - Repos que sempre estouram o timeout passam a usar o atualizador
       direto: o cache guarda a duração do último cálculo, e se ela passou do
       timeout o render nem tenta calcular inline.
     - Desligável na config (`git.background_refresh = false`), caso em que
       o comportamento é o do passo 4 sem atualizador.
- Respeita `workspace.git_worktree`/`worktree.*` quando presentes.

**Cache em disco**:

- Diretório: `os.UserCacheDir()/csl/`.
- Um arquivo por chave (hash da chave no nome), conteúdo pequeno (gob ou
  JSON).
- Escrita atômica: grava em `*.tmp` no mesmo diretório, depois `rename`.
- Limpeza: o próprio render apaga entradas com mais de 24 h, no máximo uma
  vez por hora (controlado por um arquivo-marcador), para não crescer sem
  limite.

**Outros provedores (baratos, sem cache)**: hora local, hostname, usuário,
SO. Todos via stdlib.

### 6.7 Condições (`when`)

Estruturadas, não uma linguagem de expressão, para a TUI conseguir editar:

```toml
when = { field = "context.used_pct", gte = 50 }
when = { field = "fast_mode", eq = true }
when = { any = [ { field = "rate_5h.pct", gte = 80 }, { field = "rate_7d.pct", gte = 80 } ] }
```

Operadores: `eq`, `ne`, `gt`, `gte`, `lt`, `lte`, `exists`, `any`, `all`.
Campos: os mesmos nomes expostos pelo catálogo de segmentos.

**Rotator** (cicla conteúdos, como no statusline.sh) sem estado:
o índice é `(unix_seconds / intervalo) % n`. Funciona melhor com
`refreshInterval` definido no `settings.json`. O instalador sugere isso quando
a config usa rotator.

### 6.8 Render, largura e cores

- Largura visível calculada ignorando sequências ANSI e OSC 8, com
  `go-runewidth` (emoji = 2 colunas).
- Largura disponível: `COLUMNS - 4 - 2 * padding` (`padding` lido do
  `settings.json` na instalação e gravado na config, ou `--padding`). Sem
  `COLUMNS`, não trunca.
- Linha maior que a largura: remove segmentos por `priority` (menor primeiro)
  até caber. Se ainda não couber, corta o texto do último segmento com `…`.
- `color_mode = auto`: `COLORTERM=truecolor|24bit` → truecolor; senão `TERM`
  com `256color` → 256; senão 16. `NO_COLOR` definido → sem cor. Cores do
  tema são convertidas para a paleta disponível (aproximação pela distância
  no espaço de cor).
- OSC 8: só se `link` estiver ligado. `FORCE_HYPERLINK=1` força.

### 6.9 Construtor TUI (`csl edit`)

Bubble Tea + Lip Gloss. Telas:

```text
┌ Linhas ──────────────┐┌ Segmento ─────────────────────────┐
│ 1 ▸ dir git model    ││ tipo:    context                  │
│ 2 ▸ context 5h 7d    ││ display: [bar] pct  both          │
│ 3 ▸ dur cost +/-     ││ label:   Context                  │
│                      ││ estilo:  italic sapphire  [cor…]  │
│ [a]dd [d]el [↑↓] move││ níveis:  70→yellow 90→red         │
└──────────────────────┘└───────────────────────────────────┘
┌ Preview (largura 120, dados: exemplo-pro-max) ─────────────┐
│ ▸ csl (✓ main) Opus 5.5(high)                             │
│ ▸ Context ▰▰▰▱▱▱▱▱▱▱ 5h ▰▱▱▱▱▱▱▱▱▱ 7d ▰▰▱▱▱▱▱▱▱▱          │
│ ▸ Duration (3m 5s) Cost ($0.123456) Added (42) Removed (7)│
└────────────────────────────────────────────────────────────┘
 [t]ema [p]reset [w]largura [s]cenário  [ctrl+s] salvar  [q] sair
```

Requisitos:

- Adicionar, remover e reordenar linhas e segmentos.
- Editar as opções de cada segmento (as da seção 6.5).
- Seletor de cor: nomes do tema, paleta 256 e hex.
- Trocar tema e carregar preset.
- **Preview ao vivo** usando o **mesmo pacote `render`** do binário, com
  cenários de exemplo embutidos (sessão nova, meio da sessão, contexto quase
  cheio, sem git, sem rate limits, com PR, worktree) e largura ajustável.
- Salvar grava o TOML preservando o que for possível. Comentários do usuário
  **não** são preservados (limitação do `BurntSushi/toml`). A TUI avisa antes
  da primeira gravação e faz backup `config.toml.bak`.
- Ao sair com alterações não salvas, pergunta.
- Funciona sem mouse. Mouse é opcional.

### 6.10 Instalador (`csl install`)

1. Localiza `~/.claude/settings.json` (respeita `CLAUDE_CONFIG_DIR`).
   `--project` grava em `.claude/settings.json` do diretório atual.
2. Backup com timestamp: `settings.json.csl-backup-YYYYMMDD-HHMMSS`.
3. Lê o JSON preservando todas as chaves e a ordem delas (decode para
   estrutura ordenada; não usar `map[string]any` puro, que perde a ordem).
4. Se já existe `statusLine` com outro comando, mostra o atual e pede
   confirmação (`--yes` pula).
5. Grava `statusLine = { type: "command", command: "<caminho absoluto do
   binário>" }`, mais `padding`/`refreshInterval` se pedidos por flag. No
   Windows, caminho com barras `/`.
6. Escrita atômica.
7. Cria a config do csl se não existir.
8. Roda um render de teste e mostra o resultado.

JSON inválido no `settings.json`: aborta sem alterar nada e explica.

## 7. Catálogo de segmentos

Legenda: **v1** = primeira versão; **v1.x** = logo depois.

### Do JSON de entrada

| Segmento | Campo(s) | Versão | Observações |
|---|---|---|---|
| `model` | `model.display_name`, `model.id` | v1 | |
| `model_info` | `thinking.enabled`, `effort.level`, `fast_mode` | v1 | Igual ao script atual: `(high \| ⚡fast)` |
| `dir` | `workspace.current_dir`, `cwd` | v1 | `mode`: basename, full, `~` abreviado, últimos N |
| `project_dir` | `workspace.project_dir` | v1 | |
| `added_dirs` | `workspace.added_dirs` | v1.x | Contagem |
| `repo` | `workspace.repo.*` | v1 | `owner/name`, link para o host |
| `context` | `context_window.used_percentage`, `remaining_percentage` | v1 | `display`: bar, pct, both, remaining |
| `tokens` | `context_window.total_input_tokens`, `total_output_tokens`, `context_window_size`, `current_usage.*` | v1 | Formato compacto (12.3k) |
| `exceeds_200k` | `exceeds_200k_tokens` | v1 | Alerta |
| `rate_5h` / `rate_7d` | `rate_limits.five_hour.*`, `seven_day.*` | v1 | bar/pct + `{reset}` ("em 2h 10m") |
| `spend_limit` | `rate_limits.spend_limit.*` | v1 | pct, `used_usd/limit_usd`, período |
| `cost` | `cost.total_cost_usd` | v1 | `decimals`, moeda fixa USD |
| `duration` | `cost.total_duration_ms` | v1 | Humano: 42s, 3m 5s, 1h 20m |
| `api_duration` | `cost.total_api_duration_ms` | v1 | |
| `lines_added` / `lines_removed` / `lines` | `cost.total_lines_*` | v1 | |
| `session` | `session_name`, `session_id` | v1 | id curto |
| `version` | `version` | v1 | Versão do Claude Code |
| `output_style` | `output_style.name` | v1 | Oculto se "default" (configurável) |
| `vim` | `vim.mode` | v1 | Cor por modo |
| `agent` | `agent.name` | v1 | |
| `pr` | `pr.number`, `pr.url`, `pr.review_state`, `pr.kind` | v1 | `#123`/`!123` (MR), cor por estado, link OSC 8 |
| `worktree` | `worktree.*`, `workspace.git_worktree` | v1 | |
| `prompt_cache` | `prompt_cache.*` | v1.x | warm/cold, hit ratio, expira em |

### Calculados pelo csl

| Segmento | Fonte | Versão |
|---|---|---|
| `git` | provedor git: branch, dirty, staged/modificados/não rastreados, ahead/behind, stash | v1 (branch + dirty), v1.x (resto) |
| `time` | relógio local, formato configurável | v1 |
| `host` / `user` | stdlib | v1.x |
| `os` | `runtime.GOOS` | v1.x |

### Utilitários

| Segmento | O que faz | Versão |
|---|---|---|
| `text` | Texto fixo | v1 |
| `prefix` | Texto fixo no começo da linha | v1 (alias de `text`) |
| `separator` | Separador explícito (ex.: powerline ``) | v1 |
| `rotator` | Cicla entre segmentos filhos (6.7) | v1.x |
| `group` | Agrupa segmentos com parênteses/estilo compartilhado; oculto se todos os filhos estão ocultos | v1 |

O `group` resolve o caso do script atual de não gerar `()` vazio.

### Temas e presets embutidos (v1)

- Temas: `catppuccin-mocha`, `catppuccin-latte`, `nord`, `dracula`,
  `gruvbox`, `tokyo-night`, `ansi` (16 cores, para terminais limitados).
- Presets: `catppuccin-3l` (o script atual, padrão), `minimal` (1 linha),
  `powerline` (fundos coloridos com separadores ``), `compact` (1 linha
  com tudo em percentuais).

## 8. Erros e robustez

- JSON de entrada inválido ou vazio: render com os dados que tiver (todos os
  segmentos do JSON ocultos), código 0.
- Campo com tipo inesperado (ex.: string onde se espera número): trata como
  ausente. Decode tolerante campo a campo.
- Pânico em um segmento: `recover` por segmento; o segmento some, o resto
  aparece. Erro vai para stderr.
- `SIGTERM`/cancelamento: nada a limpar além de `.tmp` órfãos, removidos na
  limpeza periódica.
- Log opcional: `CSL_DEBUG=1` escreve tempos por fase e erros no stderr (o
  Claude Code mostra stderr com `claude --debug`).

## 9. Metas de desempenho

Medidas com `go test -bench` e com um harness que executa o binário
real (inclui startup do processo):

| Cenário | Meta (p50, M-series/x86 moderno) |
|---|---|
| Render sem git, config em cache | < 3 ms |
| Render com git, cache quente | < 5 ms |
| Render com git, cache frio, repo médio (~5k arquivos) | < 30 ms |
| Memória máxima (RSS) no render | < 20 MB |
| Tamanho do binário | < 15 MB |

Regras para chegar lá:

- O render não importa Bubble Tea/Lip Gloss (checado por teste que inspeciona
  `go list -deps` do pacote de render).
- Sem `init()` caros; temas e presets embutidos são parseados só quando
  usados.
- `GOGC` padrão; não ligar o profiler.
- Benchmarks rodam na CI e falham se regredirem mais de 20 %.

## 10. Testes

- **Golden tests** do render: cada arquivo em `testdata/inputs/*.json` ×
  cada preset → saída esperada em `testdata/golden/`. Flag `-update` regrava.
- **Decode tolerante**: fuzz test (`go test -fuzz`) no pacote `input`.
- **Largura/truncamento**: tabela de casos com emoji, CJK, ANSI e OSC 8.
- **Instalador**: casos com `settings.json` vazio, inexistente, inválido,
  com `statusLine` existente, com chaves desconhecidas (devem sobreviver,
  na mesma ordem).
- **Git**: repositórios criados em `t.TempDir()` (com go-git, sem depender do
  binário `git`): limpo, sujo, HEAD destacado, worktree, submódulo.
- **Cache**: escrita atômica sob cancelamento (mata o processo no meio).
- **Atualizador de git**: só uma instância por repo com renders
  simultâneos; lock órfão é recuperado; o render não espera o atualizador.
- **Preset padrão**: com o JSON completo de exemplo, a saída do
  `catppuccin-3l` é idêntica à do script atual (golden gerado rodando o
  script uma vez); com campos ausentes, segue as regras da spec.
- **TUI**: testes de modelo do Bubble Tea (mensagens → estado), sem terminal
  real.
- CI: GitHub Actions em macOS, Linux e Windows.

## 11. Distribuição

- GoReleaser: binários para darwin/linux/windows × amd64/arm64, checksums,
  release no GitHub.
- Módulo: `github.com/Diaszano/csl`.
- `go install github.com/Diaszano/csl/cmd/csl@latest`.
- Homebrew tap. Scoop (Windows) na v1.x.
- Script de instalação de uma linha (`curl … | sh`) **não** na v1: exige
  hospedar e manter; o GitHub Releases + brew cobrem o caso.

## 12. Decisões que ficam para o builder

- Nomes exatos de pacotes e tipos internos.
- Se o cache gob da config compensa: manter só se o benchmark mostrar ganho
  mensurável (> 0,5 ms) sobre o parse direto do TOML.
- Formato do arquivo de cache (gob ou JSON).
- Biblioteca de largura (`go-runewidth` ou `uniseg`).
- Algoritmo de aproximação de cor para 256/16.
- Layout fino das telas da TUI, atalhos além dos listados.
- Como decodificar o `settings.json` preservando ordem (biblioteca ou decoder
  próprio com `json.Decoder.Token`).

## 13. Depois da v1 (fora de escopo agora)

- Segmentos por plugin (comando externo com cache e timeout), para quem
  quiser estender. Contraria o "nada fora do binário" do núcleo, então seria
  opt-in.
- Construtor web/galeria com o render compilado para WASM.
- Importar designs do statusline.sh.
- Internacionalização dos rótulos padrão.

## 14. Fases sugeridas

1. **Núcleo do render**: `input`, `config` (sem cache), `theme`, `render`,
   segmentos do JSON, preset `catppuccin-3l` igual ao script atual no caso
   normal. Golden tests.
2. **Git + cache**: provedor git, cache atômico, timeouts, paralelismo.
   Benchmarks.
3. **CLI**: `init`, `install`, `uninstall`, `preview`, `doctor`, `themes`,
   `export`/`import`.
4. **TUI**: `csl edit`.
5. **Distribuição**: GoReleaser, brew, CI de desempenho.
6. **v1.x**: rotator, prompt_cache, git estendido, host/user/os, Scoop.
