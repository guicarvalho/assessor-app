---
name: Assessor
description: Sistema de acompanhamento e gestão financeira de ativos e investimentos — clareza patrimonial sobre superfícies neutras quentes e acento lima preciso (Design System v1.0).
colors:
  lime-accent: "#b8fa37"
  forest-action: "#4b9200"
  forest-ink: "#477426"
  meadow-bar: "#63b900"
  meadow-soft: "#9de541"
  canvas-ground: "#f6f7f4"
  paper-surface: "#ffffff"
  hairline-border: "#e8ebe5"
  obsidian-ink: "#171a16"
  sage-muted: "#60675c"
  night-ground: "#151813"
  panel-dark: "#1d211b"
  edge-dark: "#343a31"
  light-ink: "#edf0e9"
  soft-muted-dark: "#b4bbae"
  class-equities: "#52a800"
  class-fiis: "#2563eb"
  class-etfs: "#7c3aed"
  class-cdbs: "#d97706"
  class-bonds: "#0891b2"
  class-funds: "#db2777"
  class-other: "#64748b"
  danger-red: "#b42318"
  danger-soft-dark: "#ffa69e"
typography:
  display:
    fontFamily: "Manrope, DM Sans, sans-serif"
    fontSize: "38px"
    fontWeight: 800
    lineHeight: 1.15
    letterSpacing: "-0.02em"
  headline:
    fontFamily: "Manrope, DM Sans, sans-serif"
    fontSize: "30px"
    fontWeight: 800
    lineHeight: 1.2
    letterSpacing: "-0.02em"
  title:
    fontFamily: "Manrope, DM Sans, sans-serif"
    fontSize: "18px"
    fontWeight: 800
    lineHeight: 1.3
    letterSpacing: "-0.01em"
  body:
    fontFamily: "DM Sans, ui-sans-serif, system-ui, sans-serif"
    fontSize: "15px"
    fontWeight: 400
    lineHeight: 1.55
    letterSpacing: "0"
  label:
    fontFamily: "DM Sans, ui-sans-serif, system-ui, sans-serif"
    fontSize: "13px"
    fontWeight: 700
    lineHeight: 1.35
    letterSpacing: "0"
rounded:
  tag: "8px"
  field: "12px"
  panel: "16px"
  pill: "999px"
spacing:
  xs: "4px"
  sm: "8px"
  md: "12px"
  lg: "16px"
  xl: "24px"
  xxl: "32px"
components:
  button-primary:
    backgroundColor: "{colors.lime-accent}"
    textColor: "{colors.night-ground}"
    rounded: "{rounded.field}"
    padding: "10px 18px"
    height: "44px"
  button-secondary:
    backgroundColor: "{colors.paper-surface}"
    textColor: "{colors.obsidian-ink}"
    rounded: "{rounded.field}"
    padding: "10px 16px"
    height: "44px"
  panel-card:
    backgroundColor: "{colors.paper-surface}"
    textColor: "{colors.obsidian-ink}"
    rounded: "{rounded.panel}"
    padding: "24px"
  input-field:
    backgroundColor: "{colors.paper-surface}"
    textColor: "{colors.obsidian-ink}"
    rounded: "{rounded.field}"
    padding: "10px 14px"
    height: "44px"
  nav-item-active:
    backgroundColor: "{colors.lime-accent}"
    textColor: "{colors.night-ground}"
    rounded: "{rounded.field}"
    padding: "10px 12px"
    height: "44px"
---

# Design System: Assessor (v1.0)

## Overview

**Creative North Star: "O Livro-Razão Contemporâneo"**

A interface do Assessor combina a precisão serena de um relatório patrimonial bem composto com a agilidade de um aplicativo operacional diário. Em vez de ruído visual, gradientes decorativos ou sombras pesadas, toda a hierarquia nasce do contraste limpo entre superfícies neutras levemente quentes (papel branco sobre fundo pedra-sálvia no claro; grafite-floresta profundo no escuro), tipografia geométrica nítida e números tabulares sempre alinhados.

O acento verde-lima (`#b8fa37`) entra de forma cirúrgica: ele aponta a ação primária e o item ativo de navegação, nunca disputando atenção com os dados financeiros. O resultado é uma experiência de modo **Operate** / **Read** calma, confiável e legível em segundos no desktop e no celular — totalmente sincronizada com o canvas oficial do Doop (`4_fDuDQqDQ`: 79 tokens tipados com tema `dark`, `01 · Protótipo Web`, `02 · Protótipo Mobile`, 12 pranchas em `03 · Sistema de design` e 49 componentes em `04 · Componentes`).

**Key Characteristics:**
- Superfícies flat delimitadas por bordas finas de `1px`, reservando sombras exclusivamente para sobreposições (modais `<dialog>`, toasts, popovers e barra móvel flutuante).
- Números financeiros sempre em `font-variant-numeric: tabular-nums` e padrão PT-BR estrito (`R$ 480.000,00`, `−R$ 230,00`, `R$ 68 mil`).
- Paleta semântica auto-adaptável (Claro / Escuro) para superfícies, feedback (`--color-positive/warning/danger/info`) e 7 classes de ativos (`--class-acoes..outros`).
- Iconografia uniforme Lucide (`stroke-width: 2`, `16 / 18 / 20 / 24 px`) sem símbolos Unicode como ícones.
- Conformidade WCAG 2.1 AA+, alvos de toque mínimos de `44px` (`--touch-min`) e suporte nativo a Modo noturno e Modo privacidade.

## Colors

Uma paleta neutra orgânica de fundo quente com camada semântica completa e contraste verificado em Claro e Escuro.

### Primary
- **Lime Accent** (`#b8fa37` / `--lime`): fundo de botões primários e item ativo da navegação (sidebar e barra móvel), sempre pareado com texto escuro (`#151813` / `--night`, contraste `15,9:1` AAA).
- **Forest Action** (`#4b9200` claro / `#b8fa37` escuro / `--focus-ring`): anel de foco (`:focus-visible`), linha principal de evolução patrimonial e borda de destaque `1px` em cartas não lidas.
- **Forest Ink** (`#477426` claro / `#96cc68` escuro / `--color-positive`): texto semântico positivo (`5,4:1` claro / `8,9:1` escuro).

### Secondary
- **Semantic Asset Classes (`--class-*`, Claro / Escuro)**: usadas exclusivamente para codificar classes de ativos, gráficos de alocação, metas e categorias de proventos:
  - `--class-acoes` — Ações / Dividendos (`#52a800` / `#85d630`)
  - `--class-fiis` — FIIs / Rendimentos (`#2563eb` / `#60a5fa`)
  - `--class-etfs` — ETFs / JCP (`#7c3aed` / `#a78bfa`)
  - `--class-cdbs` — CDBs / Prefixado (`#d97706` / `#f59e0b`)
  - `--class-titulos` — Títulos públicos / Internacional (`#0891b2` / `#22d3ee`)
  - `--class-fundos` — Fundos (`#db2777` / `#ec4899`)
  - `--class-outros` — Outros / Caixa (`#64748b` / `#94a3b8`)
- **Semantic Feedback**: `--color-warning` (`#d97706` / `#f59e0b`), `--color-danger` (`#b42318` `6,1:1` / `#ffa69e` `8,6:1`), `--color-info` (`#2563eb` / `#60a5fa`).

### Neutral
- **Canvas Ground** (`--bg`: `#f6f7f4` claro / `#151813` escuro): fundo geral da aplicação e superfícies rebaixadas internas.
- **Paper Surface** (`--paper`: `#ffffff` claro / `#1d211b` escuro): painéis, cards, sidebar, inputs e modais.
- **Hairline Border** (`--line`: `#e8ebe5` claro / `#343a31` escuro): única divisória estrutural `1px`.
- **Obsidian Ink** (`--ink`: `#171a16` `16,8:1` claro / `#edf0e9` `14,9:1` escuro): títulos, valores financeiros e texto principal.
- **Sage Muted** (`--muted`: `#60675c` `5,6:1` claro / `#b4bbae` `8,4:1` escuro): subtítulos, metadados, rótulos secundários e cabeçalhos de tabela.

### Named Rules
**The Surgical Lime Rule.** O verde-lima (`#b8fa37`) ocupa no máximo uma ação primária por tela e o item ativo de navegação. Nunca use lima como texto sobre fundo claro; use `--color-positive` (`#477426`).

**The Token-Only Rule.** Nenhuma cor hexadecimal hardcoded deve ser escrita em novos componentes ou SVGs; todas as cores devem resolver via variáveis CSS (`var(--...)`) para que o tema escuro funcione automaticamente.

## Typography

**Display Font:** `Manrope` (fallback: `DM Sans, sans-serif`)
**Body Font:** `DM Sans` (fallback: `ui-sans-serif, system-ui, sans-serif`)
**Mono Font:** `monospace` (apenas para chaves/tokens técnicos como `/mcp`)

**Character:** `Manrope` em peso 800 traz presença geométrica e solidez para números patrimoniais e títulos, enquanto `DM Sans` (400/500/700) entrega leitura ágil em tabelas, formulários e cartas mensais longas.

### Hierarchy
- **Display** (`--large`: `38px`, `800`, `line-height: 1.15`, `letter-spacing: -0.02em`): valor do patrimônio total no resumo principal.
- **Headline** (`--text-2xl`: `30px` desktop / `--text-xl`: `24px` celular, `800`, `line-height: 1.2`, `letter-spacing: -0.02em`): `<h1>` único por tela.
- **Title** (`--text-md`: `18px` desktop / `16px–17px` celular, `800`, `line-height: 1.3`, `letter-spacing: -0.01em`): títulos de painéis (`<h2>`).
- **Body** (`--base`: `15px` desktop / `14px` celular, `400`, `line-height: 1.55`): textos corridos, listas, tabelas e cartas mensais (medida editorial `--container-reading: 68ch`).
- **Label & Meta** (`--text-sm`: `13px` `700` / `--text-xs`: `12px`, `line-height: 1.35`): rótulos de formulário, cabeçalhos de tabela, pílulas de status e legendas.

### Named Rules
**The Tabular Numerals Rule.** Todo container que exiba valores monetários, percentuais, datas ou quantidades herda `font-variant-numeric: tabular-nums`.

**The No-Eyebrow Rule.** Títulos `<h1>` nunca recebem kickers, tags ou etiquetas decorativas acima deles; a hierarquia vem diretamente do `<h1>` seguido pelo subtítulo descritivo.

## Layout

- **Desktop (12 colunas, > 900px)**: barra lateral fixa à esquerda (`--container-sidebar: 240px`) com 7 seções principais + submenus indentados + área principal com margem interna `32px 40px` (`padding-bottom: 48px`).
- **Celular (4 colunas, ≤ 900px)**: barra superior móvel (logo + alternador de tema + modo privacidade em botões `40×40px`), conteúdo principal com padding `16px` e barra de navegação inferior flutuante com 4 itens (`Visão geral`, `Carteira`, `Recomendações`, `Mais`).
- **Ritmo de espaçamento (v1.0)**:
  - Escala: `4 · 8 · 12 · 16 · 24 · 32 px` (`--space-1` a `--space-6`).
  - Padding interno de painéis: `24px` (desktop) / `16px` (celular).
  - Espaço entre seções e cards: `16px` (desktop) / `12px` (celular).
  - Formulários: `8px` entre rótulo e campo, `16px` entre campos e `24px` antes da barra de ações.

## Elevation & Depth

O Assessor adota uma arquitetura **estritamente flat em repouso**: profundidade e hierarquia vêm do contraste tonal entre `Canvas Ground` (`--bg`) e `Paper Surface` (`--paper`) delimitados por bordas `1px solid var(--line)`. Sombras suaves aparecem exclusivamente quando um elemento se sobrepõe fisicamente ao conteúdo (modais `<dialog>`, toasts, popovers e barra de navegação móvel flutuante).

### Shadow Vocabulary
- **Overlay Floating** (`--shadow-overlay`: `0 10px 30px rgba(18, 24, 14, 0.12)` no claro / `0 12px 34px rgba(0, 0, 0, 0.48)` no escuro): barra de navegação móvel flutuante, toasts, menu `Mais`, popovers e modais `<dialog>`.

### Named Rules
**The Flat-By-Default Rule.** Painéis, cards e KPIs nunca usam sombra em repouso — apenas `border: 1px solid var(--line)`.

## Shapes

- **Painéis e cards principais**: `--round` (`16px`).
- **Campos, botões, selects, alertas, interruptores e itens de menu**: `--radius-field` (`12px`).
- **Tags de classe e mini-emblemas**: `--radius-tag` (`8px`).
- **Pílulas de status e chips de filtro**: `--radius-pill` (`999px`).
- **Bordas**: sempre `1px solid` (ou `1px dashed` exclusivamente em `Zona de upload`). Nunca usar `border-left` colorido grosso (`> 1px`).

## Components

Biblioteca unificada de **49 componentes** em `04 · Componentes` (Doop `4_fDuDQqDQ`):

### Buttons (`Botão`, `Atualizar`)
- **Shape:** `--radius-field` (`12px`), `min-height: 44px`, ícone Lucide `18px` à esquerda com `gap: 8px`.
- **Variants:** `primario` (`--lime` + `--night`, máx. 1 por tela), `secundario` (`--paper` + `1px solid --line`), `fantasma` (transparente), `destrutivo` (texto `--color-danger` + `<dialog>` obrigatório), `foco` (na própria borda), `pressionado` (`brightness(0.88)`), `desabilitado` (`opacity: 0.45`).
- **Focus (Regra de Foco na Borda):** `outline: none; box-shadow: inset 0 0 0 2px var(--focus-ring)` em botões, links, abas e navegação (fallback `outline: 2px solid Highlight` em `@media (forced-colors: active)`). **Proibido** `outline-offset` externo.

### Forms & Selection (`Campo de texto`, `Campo de senha`, `Área de texto`, `Editor de texto rico`, `Extração com IA`, `Seletor`, `Caixa de seleção`, `Botão de opção`, `Interruptor`, `Abas segmentadas`, `Zona de upload`)
- **Inputs/Selects:** `--paper`, `1px solid var(--line)`, `--radius-field` (`12px`), `min-height: 44px`, rótulos explícitos 8px acima com `for`/`id`, foco na própria borda (`outline: none; border-color: var(--focus-ring); box-shadow: inset 0 0 0 1px var(--focus-ring)`), estado de erro com borda `--color-danger` + mensagem acionável e desabilitado com `opacity: 0.45`.
- **Área de texto vs. Editor de texto rico:** use `Área de texto` para comentários e observações curtas; use `Editor de texto rico` nas seções editoriais da Carta mensal (`Resumo executivo`, `Cenário global`, `Cenário nacional`, `Impacto e estratégia`). O editor combina barra de ferramentas flat (`--bg`, borda inferior `1px solid var(--line)`, ícones Lucide `bold`, `italic`, `heading-2`, `list`, `list-ordered`, `quote`, `link-2` com alvos `min-height: 44px`), área editável em `--paper`, foco `:focus-within` na própria borda (`inset 1px`), citações flat (`1px solid var(--line)`, sem `border-left` grosso) e estado `carregando` em skeleton flat (barra em `opacity: 0.45`) durante a extração por IA.
- **Checkboxes & Radios:** alvo vertical `44px`, controle `20×20px` com foco na própria borda e estados `desmarcado`/`marcado`/`indeterminado`/`foco`/`desabilitado`.
- **Switches:** `<button role="switch" aria-checked>` com trilha `--lime` quando ativo.
- **Segmented Tabs:** `role="tablist"` em superfície `--bg` com aba ativa em `--paper`.
- **Upload Zone:** único elemento com borda `1px dashed`, indicando revisão obrigatória em 2 etapas.
- **Extração com IA (`Extração com IA`):** painel flat (`--paper` / `--bg` + `1px solid var(--line)`, sem gradientes ou cores neon) sempre pareado à `Zona de upload` do PDF no topo do formulário (antes dos campos preenchidos). Usa ícone Lucide `sparkles`, botão secundário `44px` (preservando a Regra do Lima Cirúrgico), 5 estados (`sem-pdf`, `padrao`, `processando`, `preenchido`, `erro`) — com botão desabilitado em `opacity: 0.45` enquanto nenhum PDF foi anexado, barra de progresso flat `4px` (`--color-info`) + `aria-busy="true"` + `aria-live="polite"` + campos em `carregando` e botões de envio travados durante `processando` — e indicação explícita de revisão humana obrigatória antes de publicar.

### Badges, Chips & Feedback (`Pílula de status`, `Tag de classe`, `Chip de filtro`, `Alerta inline`, `Notificação toast`, `Paginação`, `Modal de confirmação`)
- **Pills & Tags:** pílulas (`999px`) em 5 tons (`neutro`, `positivo`, `atencao`, `negativo`, `destaque`); tags de classe (`8px`) com ponto `--class-*`.
- **Inline Alerts:** superfície `--bg`, `border: 1px solid var(--line)`, raio `12px` e ícone Lucide colorido por severidade (`atencao`, `erro`, `info`, `sucesso`).
- **Toast & Confirmation Dialog:** usam `--shadow-overlay`; `<dialog>` substitui integralmente `window.confirm()`.

### Navigation (`Menu lateral`, `Item do menu`, `Barra superior móvel`, `Navegação móvel`, `Item do menu Mais`)
- **Desktop:** sidebar fixa `240px` com 7 seções principais (`Visão geral`, `Carteira`, `Recomendações`, `Movimentações`, `Proventos`, `Cartas mensais`, `Usuários`) e submenus indentados (`Rentabilidade`, `Renda fixa`, `Comparar datas`, `Metas e aportes`, `Fiscal e IR`, `Carteiras e MCP`).
- **Mobile:** barra superior com logo + tema + privacidade (`40×40px`), barra inferior flutuante com 4 destinos e menu `Mais` agrupado em *Análises*, *Operações* e *Sessão*.

### Financial Domain & Evolutions (`Resumo patrimonial`, `Card de KPI`, `Card de carta mensal`, `Barra de meta e desvio`, `Linha de vencimento`, `Card de resumo fiscal`, `Tabela financeira`, `Item de recomendação`, `Posições da carteira`, `Linha de posição`, `Evolução patrimonial`, `Alocação por classe`, `Distribuição por instituição`)
- Todos os valores numéricos usam `tabular-nums`, formatação PT-BR e colunas numéricas alinhadas à direita em tabelas.
- `Card de carta mensal` não lida usa borda `1px solid var(--focus-ring)` e pílula `Nova carta`.

## Do's and Don'ts

### Do:
- **Do** use `font-variant-numeric: tabular-nums` e formatação PT-BR (`R$ 480.000,00`, `−R$ 230,00`, `R$ 68 mil` em gráficos) em todo dado financeiro.
- **Do** mantenha `min-height: 44px` em botões, inputs e selects (preservando links inline sem altura forçada dentro de tabelas).
- **Do** use exclusivamente ícones Lucide SVG (`stroke-width: 2`) e tokens `var(--...)` em CSS e gráficos SVG.
- **Do** mantenha apenas uma aba ativa na navegação desktop e na barra inferior mobile (`Mais` ativo em telas de submenu).
- **Do** escreva mensagens de erro com problema + impacto + ação de recuperação, e respeite `prefers-reduced-motion: reduce`.

### Don't:
- **Don't** use `outline-offset` externo em `:focus-visible` — o foco é sempre aplicado na própria borda (`box-shadow: inset 0 0 0 2px` em botões/links/menu; `border-color` + `inset 0 0 0 1px` em campos).
- **Don't** adicione kickers, tags ou eyebrows acima de `<h1>`.
- **Don't** use `border-left` ou `border-right` colorido acima de `1px` em cards, alertas ou itens de lista.
- **Don't** use setas Unicode (`←`, `→`, `↔`, `↻`, `✓`), emojis ou abreviações em inglês (`k`, `YTD`, `P&L`, `match`) na interface.
- **Don't** adicione sombras em cards estáticos ou aninhe cards com borda dentro de cards.
- **Don't** use `window.confirm()` ou `window.alert()` nativos — use sempre `<dialog>` (`Modal de confirmação`).
