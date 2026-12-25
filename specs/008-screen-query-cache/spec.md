# Feature Specification: Cache em memória das consultas de tela e cotação PTAX

- **Card:** N/A
- **Branch:** 008-screen-query-cache
- **Status:** Draft

## Context

Todas as telas de dados compartilhados do sistema (Visão geral, Carteira, Movimentações, Proventos e Recomendações) refazem suas consultas completas a cada acesso ou navegação. Na visão atual da carteira (sem data histórica selecionada), isso inclui também uma nova consulta externa à cotação de moedas (PTAX) do Banco Central a cada abertura de tela. Como a base é única e compartilhada entre administradores e gestores e as alterações ocorrem apenas por ações manuais esporádicas, o carregamento repetido desperdiça processamento e degrada a experiência de uso.

## Scope

- Adicionar uma camada de cache em memória no servidor para reaproveitar os resultados das consultas das telas compartilhadas entre acessos e entre usuários:
  - **Visão geral e Carteira:** lista de datas disponíveis, posição da carteira (atual e por data histórica) e evolução histórica.
  - **Movimentações e Proventos:** listagens, filtros, totalizadores e lista de ativos disponíveis.
  - **Recomendações:** listagem e filtro por status.
  - **Cotação PTAX (visão atual):** reaproveitar a cotação mais recente por uma janela curta de tempo (30 minutos por padrão) em vez de consultar o Banco Central a cada acesso.
- Garantir que o botão **Atualizar** já existente na Visão geral force a atualização dos dados atuais da carteira e da cotação PTAX, renovando o cache correspondente.
- Invalidar automaticamente apenas a área afetada após cada alteração manual concluída com sucesso (importação de carteira, importação de movimentações ou criação/edição/exclusão de recomendações).

## Trust Boundary & Assumptions

- **Trust boundary:** Os dados de negócio vêm da base interna compartilhada e todas as alterações partem de ações manuais de usuários internos autenticados (importações pelo proprietário; gestão de recomendações pelo proprietário ou gestor). A única fonte externa variável em tempo de consulta é a cotação PTAX do Banco Central na visão atual, cujas respostas devem ser validadas antes de entrar no cache.
- **Assumptions:**
  - Os dados de carteira, movimentações, proventos e recomendações pertencem a um portfólio único compartilhado; não há isolamento por usuário nessas consultas.
  - A cotação PTAX do Banco Central muda oficialmente apenas em dias úteis; o valor padrão de expiração em cache é **30 minutos** (dentro da faixa de 15 a 60 minutos definida no refinamento).
  - A aplicação é interna e executa em instância única; o cache em memória pode começar vazio e ser reconstruído sob demanda após qualquer reinício do servidor.

## Functional Requirements

- **FR-001:** O servidor deve armazenar em cache em memória, compartilhado entre todos os usuários autenticados, os resultados das consultas de Visão geral e Carteira (datas disponíveis, posição atual, posição por data histórica e evolução histórica).
- **FR-002:** O servidor deve armazenar em cache em memória os resultados das consultas de Movimentações e Proventos (listagens, combinações de filtros, totalizadores e lista de ativos disponíveis).
- **FR-003:** O servidor deve armazenar em cache em memória os resultados das consultas de Recomendações (listagem completa e filtro por status).
- **FR-004:** Na visão atual da carteira (sem data histórica selecionada), o servidor deve reaproveitar a cotação PTAX mais recente do Banco Central por 30 minutos antes de realizar nova chamada externa.
- **FR-005:** Ao acionar o botão **Atualizar** na Visão geral, o sistema deve ignorar o cache da visão atual da carteira e da cotação PTAX, buscar os dados novamente e atualizar o cache com o novo resultado.
- **FR-006:** O sistema deve invalidar imediatamente apenas o conjunto de dados em cache correspondente à área afetada após cada operação manual bem-sucedida:
  - Importação de carteira invalida datas disponíveis, posições e evolução histórica.
  - Importação de movimentações invalida movimentações e proventos.
  - Criação, edição ou exclusão de recomendação invalida recomendações.
- **FR-007:** O sistema nunca deve armazenar em cache dados de sessão, autenticação ou da tela **Usuários**, mantendo essas consultas sempre ao vivo.

## Business Rules & Edge Cases

- A invalidação ocorre somente após a conclusão bem-sucedida da operação de alteração; falhas de importação ou edição não devem descartar indevidamente o cache válido.
- A visualização por data histórica continua usando as taxas registradas daquela data e não depende da cotação PTAX ao vivo nem sofre expiração pela janela da PTAX.
- Se a atualização forçada via botão **Atualizar** falhar ao buscar a cotação externa, o comportamento de erro existente é preservado e nenhuma resposta inválida é gravada no cache.
- Os dados exibidos, filtros e permissões de acesso devem permanecer idênticos ao comportamento anterior à introdução do cache.
- Após reinício do servidor, o cache começa vazio e é preenchido sob demanda no primeiro acesso de cada tela, sem erros.

## Out of Scope

- Cache de dados financeiros no navegador do usuário.
- Persistência do cache entre reinícios do servidor ou uso de serviço externo dedicado de cache.
- Sincronização de cache entre múltiplas instâncias da aplicação.
- Botões manuais de atualização em outras telas além do **Atualizar** já existente na Visão geral.
- Cache da tela **Usuários** e dos dados de autenticação/sessão.

## Acceptance Criteria

- [ ] **AC-001:** Dado que um usuário já acessou Visão geral, Carteira, Movimentações, Proventos ou Recomendações, quando o mesmo ou outro usuário acessar novamente a mesma tela com os mesmos filtros, então o resultado é servido do cache em memória sem repetir as consultas completas nem a chamada externa de PTAX dentro da janela de 30 minutos.
- [ ] **AC-002:** Dado que o cache de carteira, movimentações ou recomendações está preenchido, quando uma importação de carteira, importação de movimentações ou criação/edição/exclusão de recomendação for concluída com sucesso, então o acesso seguinte às telas da área afetada exibe imediatamente os dados atualizados (e áreas não afetadas não são invalidadas).
- [ ] **AC-003:** Dado que a visão atual da carteira e a cotação PTAX estão em cache, quando o usuário acionar **Atualizar** na Visão geral, então a posição atual da carteira e a cotação PTAX são consultadas novamente e o cache é atualizado com o novo resultado.
- [ ] **AC-004:** Dado que uma consulta forçada via **Atualizar** falha ao obter a cotação externa PTAX, quando o erro ocorrer, então o comportamento de erro existente é preservado e o cache não armazena uma resposta inválida.
- [ ] **AC-005:** Dado que o usuário acessa uma data histórica na Carteira, quando a tela for carregada, então são usadas as taxas registradas daquela data sem chamada à cotação PTAX ao vivo.
- [ ] **AC-006:** Dado que a aplicação está em execução com cache ativo, quando qualquer tela for acessada, então dados exibidos, filtros e permissões de acesso permanecem idênticos ao comportamento atual.
- [ ] **AC-007:** Dado que a aplicação está em execução com cache ativo, quando a tela **Usuários** ou a verificação de sessão for acessada, então os dados são sempre consultados ao vivo.
- [ ] **AC-008:** Dado que o servidor foi reiniciado com o cache vazio, quando cada tela for acessada pela primeira vez, então o cache é preenchido sob demanda sem erros.
