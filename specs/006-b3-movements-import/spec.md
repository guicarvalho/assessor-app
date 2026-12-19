# Feature Specification: Importação de Movimentações da B3

- **Card:** N/A
- **Branch:** N/A
- **Status:** Draft

## Context

Atualmente, a aplicação acompanha a carteira consolidada apenas por retratos periódicos de posição, sem manter um registro histórico de compras, vendas e proventos. O proprietário da carteira (`owner`) precisa importar o extrato de Movimentação em formato `.xlsx` fornecido pela B3 para preservar e consultar esse histórico de forma confiável, sem interferir nas posições consolidadas nem nos cálculos atuais da carteira.

## Scope

Esta entrega adiciona exclusivamente o fluxo de importação e consulta do histórico de movimentações da B3:

- **Importação em duas etapas (exclusiva para `owner`):** envio do arquivo `.xlsx` padrão de Movimentação da B3, exibição de uma prévia para conferência e confirmação explícita antes da gravação.
- **Prévia de importação:** resumo contendo a quantidade de registros novos a importar, duplicatas já existentes que serão ignoradas, linhas ignoradas por tipo de movimentação não suportado e totais por tipo de evento (compras, vendas e proventos).
- **Armazenamento isolado do histórico:** compras, vendas e proventos passam a compor um extrato próprio, separado dos retratos de posição consolidada.
- **Nova seção de consulta de Movimentações:** listagem das operações e proventos importados com filtros por período, tipo de evento e ativo, além do resumo total de proventos recebidos no recorte filtrado. Visível para `owner` e `manager`, com acesso somente leitura para `manager` (ação de importação oculta e bloqueada para esse perfil).

## Trust Boundary & Assumptions

- **Trust boundary:** a única origem de dados aceita é o arquivo `.xlsx` padrão de Movimentação baixado diretamente da área do investidor da B3 pelo próprio `owner`. Trata-se de uma fonte confiável e sem edição manual; ainda assim, formato e presença das colunas obrigatórias são verificados antes da confirmação para rejeitar arquivos inválidos ou fora do padrão esperado.
- **Assumptions:**
  - Não há exigência de correspondência nem conciliação automática com os identificadores ou classes de ativos dos retratos de posição atuais.
  - Os valores financeiros da coluna `Valor da Operação` já vêm líquidos no caso de proventos e devem ser preservados exatamente como fornecidos pelo arquivo.
  - Múltiplas linhas 100% idênticas no mesmo dia/arquivo não são distinguidas como registros diferentes.

## Functional Requirements

- **FR-001:** Permitir que usuários com perfil `owner` enviem um arquivo `.xlsx` padrão de Movimentação da B3 para iniciar uma importação.
- **FR-002:** Bloquear e ocultar a funcionalidade de importação para usuários com perfil `manager`.
- **FR-003:** Validar antes da prévia se o arquivo enviado está em formato `.xlsx` válido no padrão esperado da B3 e contém as colunas obrigatórias; rejeitar arquivos inválidos com mensagem de erro clara, sem gravar dados.
- **FR-004:** Exibir uma prévia de conferência antes da gravação contendo: quantidade de linhas novas a serem importadas, quantidade de linhas duplicadas ignoradas, quantidade de linhas ignoradas por tipo de movimentação não suportado e totais por tipo de evento (compras, vendas e proventos).
- **FR-005:** Efetivar a gravação das movimentações novas apenas após confirmação explícita do `owner` a partir da prévia.
- **FR-006:** Aproveitar os campos data, `Entrada/Saída`, `Movimentação`, `Produto`, instituição, `Quantidade`, `Preço unitário` e `Valor da Operação` de cada linha suportada, preservando os valores financeiros fornecidos.
- **FR-007:** Extrair o código (ticker) do ativo a partir da parte anterior a `" - "` na coluna `Produto`, preservando também a descrição completa do produto para exibição.
- **FR-008:** Garantir reimportação idempotente comparando a chave natural composta por data, `Entrada/Saída`, `Movimentação`, `Produto`, instituição, `Quantidade`, `Preço unitário` e `Valor da Operação`, ignorando automaticamente registros já existentes e gravando apenas os novos.
- **FR-009:** Manter o histórico de movimentações completamente separado dos retratos de posição consolidada, sem alterar posições nem recalcular preços médios existentes.
- **FR-010:** Disponibilizar uma nova seção de consulta de Movimentações para `owner` e `manager`, listando as operações e proventos importados com filtros por período, tipo de evento e ativo.
- **FR-011:** Exibir na seção de Movimentações um resumo total de proventos recebidos considerando o recorte filtrado atual.

## Business Rules & Edge Cases

- **Classificação de compras e vendas:** apenas linhas com `Movimentação` igual a `Transferência - Liquidação` representam compras e vendas, diferenciadas pela coluna `Entrada/Saída` (`Credito` = compra; `Debito` = venda).
- **Classificação de proventos:** apenas linhas com `Movimentação` igual a `Dividendo`, `Juros Sobre Capital Próprio` ou `Rendimento` são importadas como proventos.
- **Eventos não suportados:** quaisquer outras linhas de `Movimentação` presentes no arquivo (incluindo bonificações, desdobramentos e demais eventos societários) são ignoradas sem bloquear a importação e contabilizadas separadamente na prévia.
- **Valores líquidos de proventos:** valores de proventos provenientes de `Valor da Operação` são considerados líquidos e não sofrem ajustes ou deduções adicionais.
- **Períodos sobrepostos:** ao reimportar um arquivo já enviado ou contendo período sobreposto, registros idênticos aos já armazenados (mesma chave natural) não são duplicados; apenas movimentações inéditas entram na gravação.
- **Arquivo inválido ou incompleto:** arquivos que não sejam `.xlsx` válidos no padrão da B3 ou que não possuam as colunas obrigatórias são recusados antes da confirmação com mensagem clara indicando o problema.
- **Isolamento de dados:** a importação de movimentações não modifica retratos de posição nem o cálculo atual da carteira.
- **Permissão por perfil:** `manager` possui apenas acesso de leitura à consulta de Movimentações e não consegue visualizar nem executar a importação.

## Out of Scope

- Recálculo automático de posições atuais ou de preço médio a partir das movimentações importadas.
- Importação de bonificações, desdobramentos e demais eventos corporativos além de `Dividendo`, `Juros Sobre Capital Próprio`, `Rendimento` e compras/vendas por `Transferência - Liquidação`.
- Vinculação, conversão ou conciliação automática com os ativos e classes dos retratos de posição existentes.
- Suporte a arquivos `.xls` legados, planilhas editadas manualmente ou layouts fora do padrão da B3.
- Diferenciação de múltiplas linhas 100% idênticas no mesmo dia/arquivo.
- Edição ou exclusão manual de movimentações importadas.
- Exposição das movimentações e proventos por canais externos de consulta automatizada já existentes (servidor de integração atual).

## Acceptance Criteria

- [ ] **AC-001:** Dado um usuário com perfil `owner`, quando envia um arquivo `.xlsx` padrão de Movimentação da B3, então visualiza uma prévia com a contagem de novos registros, duplicatas ignoradas, eventos não suportados ignorados e totais por tipo (compras, vendas e proventos), e consegue confirmar a gravação.
- [ ] **AC-002:** Dado um arquivo contendo compras, vendas, proventos e outros eventos societários, quando o arquivo é processado, então apenas `Transferência - Liquidação` (`Credito` como compra e `Debito` como venda), `Dividendo`, `Juros Sobre Capital Próprio` e `Rendimento` são gravados, enquanto os demais tipos são ignorados sem erro e contabilizados na prévia.
- [ ] **AC-003:** Dado um histórico já importado, quando o `owner` reimporta o mesmo arquivo ou um arquivo com período sobreposto, então nenhum registro existente é duplicado e somente as movimentações novas são gravadas.
- [ ] **AC-004:** Dado um arquivo que não seja `.xlsx` válido no padrão da B3 ou que não possua as colunas esperadas, quando o `owner` tenta enviá-lo, então o arquivo é rejeitado com mensagem de erro clara antes da etapa de confirmação e nada é gravado.
- [ ] **AC-005:** Dada uma importação concluída com sucesso, quando os retratos de posição e o resumo atual da carteira são consultados, então permanecem inalterados.
- [ ] **AC-006:** Dados usuários com perfis `owner` e `manager`, quando acessam a nova seção de Movimentações, então ambos conseguem consultar os registros filtrando por período, tipo de evento e ativo e visualizar o resumo total de proventos recebidos no recorte filtrado.
- [ ] **AC-007:** Dado um usuário com perfil `manager`, quando acessa a aplicação, então a opção de importação de movimentações está oculta e qualquer tentativa direta de importar é bloqueada.
