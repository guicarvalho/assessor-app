# Guia de Uso de Tokens — Assessor (Design System v1.0)

Camada semântica completa do **Design System v1.0** do **Assessor**, sincronizada 1:1 com:
- Canvas Doop: [01 · Protótipo Web](https://doop.design/c/4_fDuDQqDQ?page=4_fDuDQqDQ:page1), [02 · Protótipo Mobile](https://doop.design/c/4_fDuDQqDQ?page=Pmc7AWXHqq), [03 · Sistema de design](https://doop.design/c/4_fDuDQqDQ?page=quGO7ODLn-) e [04 · Componentes](https://doop.design/c/4_fDuDQqDQ?page=page-my1i6sgu) (79 tokens tipados + tema `dark` + 49 componentes)
- Contrato normativo: [DESIGN.md](../DESIGN.md) e [web/tokens.css](../web/tokens.css)

---

## 1. Superfícies e texto (adaptação automática Claro / Escuro)

| Token semântico | Intenção de uso | Claro (default) | Escuro (`dark`) | Contraste vs. `--paper` |
|---|---|---|---|---|
| `--bg` | Fundo geral da aplicação e superfícies rebaixadas (alertas, trilhas) | `#f6f7f4` | `#151813` | — |
| `--paper` | Painéis, cards, sidebar, inputs, selects e modais | `#ffffff` | `#1d211b` | — |
| `--surface-subtle` | Superfícies internas sutis (cabeçalhos de tabela, áreas de revisão) | `#f6f7f4` | `#1b1f19` | — |
| `--ink` | Títulos (`h1`, `h2`, `h3`), valores financeiros e texto principal | `#171a16` | `#edf0e9` | `16,8:1` / `14,9:1` (AAA) |
| `--muted` | Subtítulos, metadados, rótulos secundários e cabeçalhos de tabela | `#60675c` | `#b4bbae` | `5,6:1` / `8,4:1` (AA+) |
| `--line` | Única divisória estrutural `1px` entre painéis, campos e linhas | `#e8ebe5` | `#343a31` | — |

---

## 2. Ação, foco e feedback semântico

| Token semântico | Intenção de uso | Claro | Escuro | Regra de contraste |
|---|---|---|---|---|
| `--lime` | Fundo de CTA primário (máx. 1 por tela) e item ativo da navegação | `#b8fa37` | `#b8fa37` | Sempre com texto `--night` (`#151813`, `15,9:1`). Nunca usar como texto em fundo claro. |
| `--focus-ring` | Foco na própria borda (`box-shadow: inset 0 0 0 2px` em botões/menu; `border-color` + `inset 0 0 0 1px` em campos) | `#4b9200` (`--plot0`) | `#b8fa37` (`--lime`) | **Proibido** `outline-offset` externo; usar fallback `@media (forced-colors: active)`. |
| `--color-positive` | Ganhos, variações positivas, status `Executada` / `Na meta` / `Isento` | `#477426` (`--green`) | `#96cc68` (`--trend`) | `5,4:1` / `8,9:1` (AA+) |
| `--color-warning` | Atenção, `Pendente`, `Rascunho`, conversão PTAX parcial e vencimento próximo | `#d97706` (`--ds3`) | `#f59e0b` (`--ds10`) | Usar em ícone e pílula com tinta suave. |
| `--color-danger` | Quedas, erros de validação, `DARF vencida` e ações destrutivas | `#b42318` (`--ds14`) | `#ffa69e` (`--ds15`) | `6,1:1` / `8,6:1` (AA+) |
| `--color-info` | Avisos informativos neutros e referências contextuais | `#2563eb` (`--ds1`) | `#60a5fa` (`--ds8`) | — |

---

## 3. Classes de ativos (semânticos auto-adaptáveis)

Prefira sempre os tokens `--class-*` (em vez dos primitivos `--ds0..ds13`) em novos componentes e gráficos para alternar automaticamente entre Claro e Escuro:

| Classe / Categoria | Token semântico | Claro | Escuro |
|---|---|---|---|
| Ações / Dividendos | `--class-acoes` | `#52a800` | `#85d630` |
| FIIs / Rendimentos | `--class-fiis` | `#2563eb` | `#60a5fa` |
| ETFs / JCP | `--class-etfs` | `#7c3aed` | `#a78bfa` |
| CDBs / Prefixado | `--class-cdbs` | `#d97706` | `#f59e0b` |
| Títulos públicos / Internacional | `--class-titulos` | `#0891b2` | `#22d3ee` |
| Fundos de investimento | `--class-fundos` | `#db2777` | `#ec4899` |
| Outros / Caixa | `--class-outros` | `#64748b` | `#94a3b8` |

---

## 4. Tipografia, raios, espaçamento e contêineres

- **Fontes**: `--title` (`Manrope` 800) e `--body` (`DM Sans` 400 / 500 / 700).
- **Escala tipográfica**: `--text-xs` (`12px`), `--text-sm` (`13px`), `--base` (`15px`), `--text-md` (`18px`), `--text-xl` (`24px`), `--text-2xl` (`30px`), `--large` (`38px`).
- **Entrelinha & Tracking**: `--leading-tight` (`1.15`), `--leading-snug` (`1.3`), `--leading-normal` (`1.55`), `--tracking-tight` (`-0.02em`), `--tracking-snug` (`-0.01em`).
- **Números**: sempre `font-variant-numeric: tabular-nums`.
- **Raios**: `--radius-tag` (`8px`), `--radius-field` (`12px`), `--round` (`16px` painéis), `--radius-pill` (`999px`).
- **Espaçamento**: `--space-1` (`4px`), `--space-2` (`8px`), `--space-3` (`12px`), `--space-4` (`16px`), `--space-5` (`24px`), `--space-6` (`32px`), `--touch-min` (`44px`).
- **Contêineres e Breakpoints**: `--container-sidebar` (`240px`), `--container-reading` (`68ch` para Cartas mensais), `--breakpoint-mobile` (`640px`), `--breakpoint-tablet` (`900px`), `--breakpoint-desktop` (`1280px`).
- **Elevação & Movimento**: `--shadow-overlay` (apenas em modais, toasts, popovers e barra móvel flutuante), `--duration-fast` (`150ms`), `--ease-standard` (`ease`, respeitando `prefers-reduced-motion`).

---

## 5. Catálogo de Componentes (49 componentes no Doop `04 · Componentes`)

- **Primitivos Base (16)**: `Botão`, `Campo de texto`, `Campo de senha`, `Área de texto`, `Editor de texto rico`, `Seletor`, `Caixa de seleção`, `Botão de opção`, `Pílula de status`, `Tag de classe`, `Chip de filtro`, `Chip de série`, `Interruptor`, `Abas segmentadas`, `Alerta inline`, `Notificação toast`.
- **Navegação e Casca (6)**: `Marca Assessor`, `Menu lateral` (com submenus indentados), `Item do menu`, `Barra superior móvel`, `Navegação móvel`, `Item do menu Mais`.
- **Controles e Fluxos (7)**: `Cabeçalho da Visão geral`, `Competência`, `Atualizar`, `Paginação`, `Modal de confirmação`, `Zona de upload`, `Extração com IA`.
- **Domínio Financeiro e Evoluções #1–#7 (13)**: `Resumo patrimonial`, `Card de KPI`, `Evolução patrimonial`, `Alocação por classe`, `Distribuição por instituição`, `Posições da carteira`, `Linha de posição`, `Item de recomendação`, `Card de carta mensal`, `Barra de meta e desvio`, `Linha de vencimento`, `Card de resumo fiscal`, `Tabela financeira`.
- **Estados do Sistema e Privacidade (7)**: `Aviso de conversão`, `Carregamento`, `Carteira vazia`, `Falha na consulta`, `Histórico insuficiente`, `Privacidade ativa`, `Posições ocultas`.

---

## 6. Práticas proibidas (Zero exceções)

1. **Proibido `outline-offset` externo** em `:focus-visible` — aplicar sempre na própria borda do componente (`inset` + fallback `forced-colors`).
2. **Proibido hexadecimal hardcoded** em novas regras CSS ou SVGs — usar sempre `var(--...)`.
2. **Proibido kickers/eyebrows** acima de `<h1>`.
3. **Proibido `border-left` / `border-right` colorido > `1px`** em alertas, cards ou listas.
4. **Proibido sombras em cards estáticos** — sombra apenas em sobreposições (`--shadow-overlay`).
5. **Proibido ícones Unicode ou emojis** (`←`, `→`, `↔`, `↻`, `✓`) — usar Lucide SVG (`scripts/sync-icons.mjs`).
6. **Proibido abreviações financeiras em inglês** (`k`, `YTD`, `P&L`, `match`) — usar PT-BR (`R$ 68 mil`, `No ano`, `Resultado por ativo`, `Correspondência`).
7. **Proibido `window.confirm()` / `window.alert()`** — usar `<dialog>` (`Modal de confirmação`).
