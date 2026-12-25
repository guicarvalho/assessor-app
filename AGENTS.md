# Regras do Projeto — Assessor

Este repositório contém o **Assessor** (backend Go + PostgreSQL + frontend estático em `web/` + protótipos oficiais no Doop `4_fDuDQqDQ`).

## Fontes de Verdade

- **Produto**: [PRODUCT.md](PRODUCT.md)
- **Sistema de Design**: [DESIGN.md](DESIGN.md) e sidecar [.impeccable/design.json](.impeccable/design.json)
- **Uso de Tokens**: [docs/token-usage-guide.md](docs/token-usage-guide.md) e [web/tokens.css](web/tokens.css)
- **Roadmap & Links do Doop**: [docs/roadmap-evolucoes.md](docs/roadmap-evolucoes.md)

## 3 Regras Obrigatórias de UI/UX e Engenharia

1. **Reutilizar padrões e componentes existentes antes de criar novos**
   - No frontend (`web/`), reutilize a casca de navegação (`web/sidebar.js`), o padrão de painéis flat, os diálogos `<dialog>` (nunca `window.confirm()`/`window.alert()`) e o subset local de ícones Lucide (`web/lucide-0.468.0-subset.min.js`). Ao adicionar qualquer ícone Lucide novo em `web/`, rode `node scripts/sync-icons.mjs`.
   - No Doop (`4_fDuDQqDQ`), reutilize sempre os componentes existentes via `<doop-use>` (`Menu lateral`, `Barra superior móvel`, `Navegação móvel`, etc.).
2. **Usar apenas tokens semânticos (`web/tokens.css`) e regras do `DESIGN.md`**
   - Proibido cores hexadecimais hardcoded em novas regras CSS ou SVGs (use `var(--...)`).
   - Proibido kickers/eyebrows acima de `<h1>`, `border-left`/`border-right` colorido > `1px`, sombras em cards estáticos, ícones Unicode (`←`, `→`, `↔`) e abreviações financeiras em inglês (`k`, `YTD`, `P&L`, `match`).
   - Todo dado financeiro usa `font-variant-numeric: tabular-nums` e formatação PT-BR (`R$ 480.000,00`, `−R$ 230,00`, `R$ 68 mil` em gráficos).
   - Alvos de toque de botões, inputs e selects devem ter `min-height: 44px` e `:focus-visible` aplicado na própria borda (`inset`, proibido `outline-offset` externo, com fallback `forced-colors`).
3. **Validar antes de encerrar qualquer entrega**
   - Backend: `go test ./...`, `go vet ./...` e `docker compose config`.
   - Ícones: `node scripts/sync-icons.mjs --check` (ou regenerar o subset ao adicionar novos ícones).
   - UI/UX: ao alterar `web/`, validar contra `DESIGN.md` e rodar o detector do Impeccable (`detect.mjs`).
