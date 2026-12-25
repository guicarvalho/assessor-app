# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

- **Proprietário (`owner`)**: investidor pessoa física que acompanha o patrimônio consolidado em múltiplas instituições e moedas, importa snapshots mensais de carteira (CSV/PDF) e planilhas de movimentações da B3 (XLSX), revisa recomendações, lê cartas mensais do gestor e gerencia quem tem acesso à carteira.
- **Gestor (`manager`)**: assessor/gestor financeiro autorizado que consulta a carteira, registra recomendações de compra/venda com observações e publica cartas mensais contextualizando o mercado financeiro global e nacional.

## Product Purpose

O **Assessor** é um sistema web (com suporte PWA e modo mobile) para acompanhamento e gestão financeira de ativos e investimentos. Ele consolida posições patrimoniais por data-base (`competência`) em múltiplas instituições e moedas (com conversão PTAX), registra movimentações e proventos da B3 e organiza o fluxo de recomendações e comunicação entre proprietário e gestor.

Sucesso significa que proprietário e gestor conseguem, em segundos e com precisão contábil, enxergar o patrimônio consolidado, a alocação, a evolução histórica, os proventos recebidos e as próximas decisões da carteira — sem depender de planilhas fragmentadas.

## Positioning

Diferente de consolidadores genéricos ou apps de corretora única, o Assessor é **auto-hospedado (local ou VPS privada)**, prioriza **precisão monetária exata** (sem ponto flutuante impreciso, com rastreabilidade de conversão PTAX e alertas de conversão parcial), oferece **colaboração direta entre proprietário e gestor** (perfis `owner`/`manager`, recomendações e cartas mensais) e expõe um endpoint **MCP (`/mcp`)** para consultas estruturadas por agentes de IA.

## Operating Context

- **Rituais mensais**: importação de posições consolidadas (CSV padrão UTF-8 `;` ou extração via PDF com revisão obrigatória em 2 etapas), importação da planilha `.xlsx` da B3 (com detecção de duplicatas), análise de proventos e leitura da carta mensal do gestor.
- **Ambientes de uso**: desktop (análise detalhada, importações, revisão) e celular/PWA (consulta rápida do patrimônio, modo privacidade em locais públicos, leitura de cartas e aprovação/consulta de recomendações).
- **Infraestrutura**: backend em Go (`net/http`), PostgreSQL com migrações explícitas (`migrations/`), frontend em HTML/CSS/JS puro servido estaticamente (`web/`) com ícones Lucide subset inline e deploy via Docker Compose na VPS.

## Capabilities and Constraints

- **Implementado hoje**: Visão geral (patrimônio, evolução, alocação por classe, por instituição, posições), Carteira (snapshots por data-base, importação CSV/PDF em 2 etapas, conversão PTAX), Recomendações (CRUD + status `pending`/`executed`/`discarded`), Movimentações (importação B3 XLSX + filtros + paginação), Proventos (resumo por tipo + gráfico mensal 12m), Usuários (`owner`/`manager`), Modo noturno, Modo privacidade, cache de consultas em memória e `/mcp` somente leitura.
- **Roadmap prototipado no Doop** (`docs/roadmap-evolucoes.md`): Carta mensal do gestor (Prioridade 1), Rentabilidade real (TWR) e benchmarks, Detalhe do ativo, Metas e rebalanceamento, Renda fixa e vencimentos, Fiscal/IR e eventos corporativos B3, Comparativo de competências/edição manual e Multi-carteira/auditoria/segurança do `/mcp`.
- **Restrições técnicas e de domínio**:
  - Valores monetários tratados com precisão exata (`math/big` no Go, `BigInt`/formatadores dedicados no JS) e exibição em PT-BR (`R$ 480.000,00`, `−R$ 230,00`, `R$ 68 mil` em eixos de gráfico; nunca abreviação `k`).
  - Vocabulário financeiro estritamente em **português brasileiro (PT-BR)**: `Competência`, `Proventos`, `Dividendos`, `Rendimentos`, `JCP`, `Alocação por classe`, `Preço médio`, `Cartas mensais`.
  - Sem frameworks pesados no frontend; manter carregamento rápido, zero flicker na sidebar e ícones Lucide em subset local (`scripts/sync-icons.mjs`).
  - Endpoint `/mcp` é somente leitura nesta versão; proteção por token Bearer planejada para exposição externa.

## Brand Commitments

- **Nome**: `Assessor` (logotipo próprio em `web/logo-light.svg` e `web/logo-dark.svg`, ícones PWA em `web/icon-*.png`).
- **Tom de voz**: claro, objetivo, sereno e confiável — linguagem de assessoria financeira patrimonial, sem jargões em inglês desnecessários e sem sensacionalismo.
- **Fonte de prototipação oficial**: canvas Doop `Assessor · Protótipo e sistema de design` (`4_fDuDQqDQ`), contendo o protótipo navegável separado por plataforma (`01 · Protótipo Web` e `02 · Protótipo Mobile`), o **Design System v1.0** (`03 · Sistema de design`) e a biblioteca unificada de 47 componentes (`04 · Componentes`).

## Evidence on Hand

- Protótipo navegável e Design System v1.0 no Doop: `https://doop.design/c/4_fDuDQqDQ`
- Especificações implementadas: `specs/001-portfolio-dashboard/` até `specs/008-screen-query-cache/`
- Roadmap de evoluções com links de protótipos Desktop e Celular: `docs/roadmap-evolucoes.md`
- Auditoria Impeccable anterior: `.impeccable/critique/2026-12-24T23-40-02Z__web.md`
- Aplicação web real: `web/` (`index.html`, `positions.html`, `recommendations.html`, `movements.html`, `income.html`, `users.html`, `login.html`, `style.css`)

## Product Principles

1. **Clareza patrimonial antes de complexidade**: o número principal e a hierarquia financeira devem ser legíveis em menos de 3 segundos, tanto no desktop quanto no celular.
2. **Transparência sobre integridade dos dados**: sempre explicitar data-base, moeda original, cotação PTAX aplicada e alertas de conversão parcial ou duplicatas antes de confirmar importações.
3. **Privacidade como controle de primeira classe**: ocultar valores sensíveis em um clique (`Modo privacidade`) sem quebrar o layout ou esconder a estrutura da navegação.
4. **Colaboração sem atrito entre proprietário e gestor**: recomendações rastreáveis, cartas mensais contextualizadas e separação clara de permissões (`owner` vs. `manager`).
5. **Simplicidade operacional**: zero dependência de build pesado no frontend, estados vazios/erro/carregamento explícitos e confirmação segura para ações destrutivas.

## Accessibility & Inclusion

- Conformidade alvo **WCAG 2.1 AA**: contraste mínimo 4,5:1 para texto normal e 3:1 para texto grande/elementos gráficos nos temas claro e escuro.
- Alvos de toque mínimos de **44×44 px** em botões, inputs e selects (e 40×40 px para ícones da barra superior móvel); links inline em tabelas preservam alinhamento.
- Navegação completa por teclado com anel de foco visível (`:focus-visible`), suporte a `prefers-reduced-motion` (desativando animações sem quebrar transições funcionais) e uso de `<dialog>` nativo em vez de `window.confirm()`.
