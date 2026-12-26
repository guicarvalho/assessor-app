# Roadmap de Evoluções — Assessor

Documento com o levantamento do que já está coberto no protótipo do Doop ([`Assessor · Protótipo e sistema de design`](https://doop.design/c/4_fDuDQqDQ), ID `4_fDuDQqDQ`) e no código atual do repositório, seguido das evoluções recomendadas para transformar o **Assessor** em um sistema completo de acompanhamento e gestão financeira de ativos e investimentos.

- **Páginas do protótipo no Doop**: [01 · Protótipo Web](https://doop.design/c/4_fDuDQqDQ?page=4_fDuDQqDQ:page1) (29 telas Desktop) · [02 · Protótipo Mobile](https://doop.design/c/4_fDuDQqDQ?page=Pmc7AWXHqq) (29 telas Celular) — ambos integrados ao fluxo principal com `Menu lateral` (submenus) e `Mais` mobile atualizados.

---

## Estado atual (resumo)

A base operacional atual já cobre:
- **Visão geral**: patrimônio total, evolução patrimonial por competência, alocação por classe, distribuição por instituição, posições agrupadas por classe, troca de competência e atualização manual.
- **Carteira**: consolidação por `data_base`, importação em duas etapas (CSV ou PDF com revisão) e suporte a múltiplas moedas com conversão PTAX (incluindo estado de conversão parcial).
- **Movimentações**: importação da planilha `.xlsx` da B3 (com detecção de duplicatas), filtros (período, ativo, tipo) e paginação.
- **Proventos**: visão dedicada de dividendos, rendimentos e JCP, resumo por tipo, evolução mensal interativa (12m) com filtro por mês no gráfico e histórico.
- **Recomendações**: sugestões de compra/venda (valor em R$ ou venda total), status (`pending`, `executed`, `discarded`), observações e resumo por status.
- **Acesso e UX**: login com perfis `owner` e `manager`, gestão de usuários, modo escuro, modo privacidade, mobile responsivo e estados de erro/vazio/carregamento/conversão parcial.
- **MCP local**: endpoint `/mcp` somente leitura (`portfolio_summary`, `portfolio_positions`, `portfolio_asset`).

---

## Evoluções planejadas

### 1. Carta mensal do gestor *(Prioridade inicial)*

Funcionalidade para que o **gestor** (`manager`) publique e envie uma **carta mensal** contextualizando o que aconteceu no mês no **mercado financeiro global e nacional** e como isso se conecta à carteira.

**Escopo sugerido:**
- **Criação e edição pelo gestor** (rascunho antes de publicar/enviar):
  - Competência de referência (`YYYY-MM`, vinculada ao seletor de competência do app).
  - Título / resumo executivo.
  - Seções estruturadas: **Cenário global**, **Cenário nacional**, **Impacto e estratégia da carteira** (e destaques do mês / próximos passos).
  - Suporte a edição em **texto rico** (negrito, itálico, subtítulos, listas com marcadores/numeradas, citações e links), **extração assistida por IA a partir do PDF** (preenchendo título, resumo e seções com revisão obrigatória antes de publicar) e anexo em PDF da carta completa.
- **Envio e distribuição**:
  - Publicação no portal com notificação/indicação visual de *"Nova carta disponível"* para o proprietário (`owner`).
  - Possibilidade de envio opcional por e-mail (resumo + link para a carta completa ou PDF anexado).
- **Leitura e histórico**:
  - Nova seção/aba **"Cartas"** (ou **"Relatórios"**) no menu lateral com linha do tempo das cartas publicadas e filtro por ano/competência.
  - Destaque discreto na **Visão geral** da competência selecionada (*"Ler carta de Dez 2026"*).
  - Confirmação de leitura (registro de data/hora em que o proprietário visualizou) e espaço opcional para comentários/dúvidas do proprietário na própria carta.
- **Regras de acesso**:
  - `manager`: cria rascunhos, edita rascunhos e publica/envia cartas.
  - `owner`: lê todas as cartas publicadas (sem editar conteúdo do gestor) e pode registrar dúvidas/comentários.
- **Benefício**: aproxima a experiência de uma assessoria real, dando contexto qualitativo aos números da carteira mês a mês.
- **Protótipos no Doop**:
  - Lista de cartas: [Desktop](https://doop.design/c/4_fDuDQqDQ?frame=QJPvmJaJAR) · [Celular](https://doop.design/c/4_fDuDQqDQ?frame=PjbZQlJxDR)
  - Leitura da carta: [Desktop](https://doop.design/c/4_fDuDQqDQ?frame=yCwlJkSrLo) · [Celular](https://doop.design/c/4_fDuDQqDQ?frame=xepjhwdyUR)
  - Editor do gestor: [Desktop](https://doop.design/c/4_fDuDQqDQ?frame=eU2xBuhTpY) · [Celular](https://doop.design/c/4_fDuDQqDQ?frame=39X86-d_CS)
  - Editor do gestor (extraindo do PDF com IA): [Desktop](https://doop.design/c/4_fDuDQqDQ?frame=Qj48-nP2TZ) · [Celular](https://doop.design/c/4_fDuDQqDQ?frame=N0RGgggsGp)

---

### 2. Rentabilidade real e comparação com benchmarks

A **Evolução do patrimônio** atual exibe apenas o *saldo total* ao longo do tempo, sem separar o que veio de **aporte/resgate** do que veio de **valorização**.

- **Rentabilidade ajustada a fluxos (TWR / cota)**: calcular o retorno real da carteira (% no mês, no ano, 12m e desde o início), descontando aportes e retiradas.
- **Benchmarks**: sobrepor no gráfico índices como **CDI, IBOV, IPCA+ e dólar / S&P 500**.
- **Resultado por ativo (P&L realizado e não realizado)**: preço médio vs. valor atual, lucro/prejuízo em R$ e %, retorno total (valorização + proventos).
- **Protótipos no Doop**: Rentabilidade e benchmarks — [Desktop](https://doop.design/c/4_fDuDQqDQ?frame=nNqT8z9-Ty) · [Celular](https://doop.design/c/4_fDuDQqDQ?frame=s5Xs6QAC1-)

---

### 3. Detalhe de ativo (drill-down cross-módulos)

Hoje os ativos aparecem em listas separadas (Carteira, Movimentações, Proventos e Recomendações), mas não existe uma visão consolidada por ativo.

- Ao clicar em um ativo (ex.: `HGLG11`, `VALE3`), abrir página ou painel lateral reunindo:
  - Posição atual por instituição/conta, moeda original e % da carteira.
  - Histórico de compras/vendas e evolução do preço médio.
  - Proventos recebidos desse ativo e *Yield on Cost* / DY.
  - Recomendações pendentes e passadas vinculadas ao ticker.
  - Notas/tese de investimento e informações de risco/emissor.
- **Protótipos no Doop**: Detalhe do ativo (`HGLG11`) — [Desktop](https://doop.design/c/4_fDuDQqDQ?frame=7-oMWJOrxg) · [Celular](https://doop.design/c/4_fDuDQqDQ?frame=Y_zD6tyMam)

---

### 4. Rebalanceamento, metas de alocação e alertas

O sistema já tem `Alocação por classe` e `Recomendações`, mas ainda não fecha o ciclo de gestão ativa.

- **Alocação-alvo (metas)**: definir % ideal por classe (e opcionalmente por ativo, moeda, país ou emissor) com bandas de tolerância.
- **Desvio da carteira**: exibir visualmente *atual vs. alvo* (ex.: Ações 30% vs. meta 25% → +5 p.p.).
- **Simulador de aporte/rebalanceamento**: informar um valor de aporte e sugerir onde alocar para aproximar da meta — com ação para gerar rascunho em **Recomendações**.
- **Alertas de concentração**: sinalizar quando um emissor, ativo, instituição ou país ultrapassa um limite configurado (incluindo acompanhamento de limite FGC para renda fixa).
- **Protótipos no Doop**: Metas e rebalanceamento — [Desktop](https://doop.design/c/4_fDuDQqDQ?frame=0WjwupLHKx) · [Celular](https://doop.design/c/4_fDuDQqDQ?frame=fd_M0DH3p0)

---

### 5. Renda fixa e métricas de carteira mais completas

O modelo atual de `portfolio_positions` (`class`, `currency`, `market_value`, `issuer`, `country`, `quantity`, `average_price`) é limitado para renda fixa e fundos.

- **Metadados de renda fixa**: indexador (CDI, IPCA, Prefixado), taxa contratada, data de vencimento, liquidez (D+0, no vencimento) e isenção de IR (LCI/LCA/CRI/CRA).
- **Calendário de vencimentos**: visão de liquidez e resgates futuros.
- **Exposição por moeda, país e indexador**: aproveitar `currency` e `country` já existentes no banco em gráficos dedicados.
- **Exposição por setor** (ações e FIIs) e **calendário de proventos futuros/provisionados** (data-com / data de pagamento).
- **Protótipos no Doop**: Renda fixa e vencimentos — [Desktop](https://doop.design/c/4_fDuDQqDQ?frame=4mZhmJSPDF) · [Celular](https://doop.design/c/4_fDuDQqDQ?frame=JeZbfYfD86)

---

### 6. Fechamento do ciclo: Recomendações ↔ Movimentações ↔ Fiscal

- **Conciliação de recomendações**: ao importar uma planilha da B3 com compra/venda compatível com uma recomendação `pending`, sugerir marcar como `executed` (registrando preço/data executados vs. recomendados).
- **Projeção e relatório de IR (Brasil)**: calcular preço médio fiscal, ganho de capital mensal (com alerta do limite de isenção de R$ 20k/mês em ações), compensação de prejuízos acumulados e resumo anual para Declaração (Bens e Direitos, Rendimentos Isentos e Tributação Exclusiva).
- **Eventos corporativos da B3**: expandir o importador (hoje limitado a `buy`, `sell` e `income`) para tratar desdobramento, grupamento, bonificação, amortização e subscrição, preservando quantidade e preço médio corretos ao longo do tempo.
- **Protótipos no Doop**: Fiscal e IR — [Desktop](https://doop.design/c/4_fDuDQqDQ?frame=PIDMyK-Qzx) · [Celular](https://doop.design/c/4_fDuDQqDQ?frame=8WFOw7CMal)

---

### 7. Gestão de dados, auditoria, multi-carteira e segurança

- **Edição e inclusão manual**: CRUD rápido para adicionar ou corrigir uma posição ou movimentação pontual (ex.: ativos no exterior, tesouro, cripto ou ajustes) sem precisar reimportar o arquivo inteiro do mês.
- **Comparativo entre competências**: comparar duas datas lado a lado (*"o que mudou de Nov para Dez?"*: novos ativos, encerrados, variação por ativo) e permitir remover/auditar snapshots importados por engano.
- **Múltiplas carteiras / clientes** *(caso o uso evolua para atendimento a terceiros)*: introduzir entidade `portfolio`/`client` separada de `users`.
- **Trilha de auditoria**: registrar quem importou cada arquivo, quem alterou/aprovou recomendações e quando cartas foram publicadas/lidas.
- **Exportação e relatórios**: exportar posições, movimentações e proventos em CSV/PDF (incluindo relatório mensal consolidado que pode acompanhar a Carta Mensal).
- **Segurança do `/mcp`**: adicionar autenticação por token caso o endpoint venha a ser exposto fora de acesso estritamente local.
- **Notificações**: avisos de nova carta mensal publicada, nova recomendação pendente e vencimentos próximos de renda fixa.
- **Protótipos no Doop**:
  - Comparativo de competências e edição manual: [Desktop](https://doop.design/c/4_fDuDQqDQ?frame=ghOcONGxLN) · [Celular](https://doop.design/c/4_fDuDQqDQ?frame=X_aqJqHHVc)
  - Carteiras, auditoria e MCP: [Desktop](https://doop.design/c/4_fDuDQqDQ?frame=WX5-ZG1KZr) · [Celular](https://doop.design/c/4_fDuDQqDQ?frame=wS1kIQbT6C)

---

## Sugestão de priorização

| Prioridade | Funcionalidades | Justificativa |
|---|---|---|
| **1. Imediata** | **Carta mensal do gestor** (global, nacional e vínculo com a competência) | Entrega de alto valor percebido no relacionamento gestor ↔ proprietário e independente de integrações externas complexas. |
| **2. Alta** | 1) **Detalhe do ativo** <br> 2) **Alocação-alvo (metas)** + desvio atual vs. alvo <br> 3) **Comparativo entre competências** (Nov vs. Dez) <br> 4) **Edição/inclusão manual** de movimentação/posição | Alto impacto usando majoritariamente dados que já existem no banco. |
| **3. Média** | 1) **Rentabilidade real (TWR)** + benchmarks (CDI/IBOV/IPCA) <br> 2) **Simulador de aporte** ligado a Recomendações <br> 3) **Metadados de renda fixa** (vencimento, indexador, liquidez) <br> 4) **Conciliação** Recomendação ↔ Movimentação <br> 5) **Eventos corporativos** da B3 | Eleva o produto de consolidador para gestor de investimentos completo. |
| **4. Estratégica** | 1) **Módulo fiscal / IR** <br> 2) **Proventos provisionados** e yield por ativo <br> 3) **Multi-carteira/clientes** + relatório mensal PDF <br> 4) Autenticação por token no **`/mcp`** | Diferenciação forte e prontidão para uso em escala/produção. |
