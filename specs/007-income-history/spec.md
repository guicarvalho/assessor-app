# Feature Specification: Histórico de proventos recebidos

- **Card:** N/A
- **Branch:** `feat/income-history`
- **Status:** Draft

## Context

Pessoas que acompanham a carteira precisam consultar os proventos recebidos e visualizar sua evolução a partir das movimentações já importadas da B3.

## Scope

Disponibilizar página dedicada com histórico, filtros e gráfico mensal dos proventos recebidos.

## Trust Boundary & Assumptions

- **Trust boundary:** Os dados de origem são externos, fornecidos pela B3 por meio da importação existente; a consulta usa os registros já armazenados na base.
- **Assumptions:** A página segue o compartilhamento de dados e as permissões existentes das movimentações.

## Functional Requirements

- **FR-001:** Apresentar os proventos recebidos armazenados, com data, ativo, tipo e valor recebido em cada registro.
- **FR-002:** Apresentar gráfico do total recebido por mês.
- **FR-003:** Permitir filtros por período, ativo e tipo de provento, aplicados ao histórico e ao gráfico.
- **FR-004:** Respeitar as mesmas permissões e o mesmo compartilhamento de dados das movimentações atuais.
- **FR-005:** Informar quando não houver proventos para exibir no recorte selecionado.
- **FR-006:** Permitir selecionar um mês no gráfico para filtrar o histórico, com opção de remover a seleção.
- **FR-007:** Paginar o histórico com 10 registros por página, mantendo o gráfico com todos os registros do recorte.

## Business Rules & Edge Cases

- Considerar dividendos, juros sobre capital próprio e rendimentos já classificados como proventos.
- Cada total mensal soma os valores recebidos naquele mês dentro do recorte selecionado.

## Out of Scope

- Projeções de proventos futuros.
- Cadastro ou edição manual de proventos.
- Alterações na importação e nas permissões existentes.
- Gráficos adicionais, como distribuição por ativo.

## Acceptance Criteria

- [ ] **AC-001:** Dado que existem proventos armazenados, quando a pessoa acessa a página, então vê data, ativo, tipo e valor recebido em cada registro.
- [ ] **AC-002:** Dados proventos armazenados, quando a pessoa aplica filtros de período, ativo ou tipo, então histórico e gráfico exibem apenas os registros do recorte.
- [ ] **AC-003:** Dados os proventos do recorte selecionado, quando a pessoa consulta o gráfico, então cada valor mensal corresponde à soma dos proventos recebidos naquele mês.
- [ ] **AC-004:** Dado um recorte sem registros, quando a pessoa consulta a página, então recebe mensagem informando que não há proventos para exibir.
- [ ] **AC-005:** Dadas as permissões atuais das movimentações, quando uma pessoa acessa a página, então o acesso e o compartilhamento respeitam essas mesmas permissões.
- [ ] **AC-006:** Ao selecionar um mês no gráfico, o histórico mostra apenas esse mês; ao remover a seleção, volta a mostrar todos os meses do recorte.
- [ ] **AC-007:** Dados mais de 10 proventos no histórico filtrado, a pessoa pode navegar entre páginas de até 10 registros.
