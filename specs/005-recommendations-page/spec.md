# Feature Specification: Página de Recomendações

- **Card:** N/A
- **Branch:** N/A
- **Status:** Draft

## Context

O gestor de investimentos emite notas de recomendação de compra e venda para a carteira (por exemplo: vender integralmente `XPLG11` e comprar `R$ 18.500,00` de `IMBB11`, ambos FIIs). Hoje não existe um local no sistema para registrar, consultar e acompanhar o status dessas recomendações junto com a visão da carteira.

## Scope

- Nova página **Recomendações** na navegação principal, acessível para usuários autenticados com perfil `Proprietário` ou `Gestor`.
- Formulário estruturado para cadastrar recomendações contendo:
  - **Data da recomendação** (obrigatória, preenchida por padrão com a data de hoje);
  - **Observação** (opcional, texto livre para notas do gestor);
  - **Lista de itens** (mínimo de 1 item), cada um com:
    - **Operação:** `Comprar` ou `Vender`;
    - **Classe do ativo:** reutilizando a lista de classes já adotada pelo sistema (ex.: FIIs, ações, ETFs, etc.);
    - **Ativo / ticker** (obrigatório, ex.: `XPLG11`, `IMBB11`);
    - **Alvo:** opção `Total` (para venda integral da posição) **ou** valor monetário em reais (`R$`).
- Listagem das recomendações em ordem cronológica (mais recentes primeiro), exibindo data, status, observação e itens agrupados de forma legível.
- Filtro da listagem por status (`Todas`, `Pendente`, `Executada`, `Descartada`).
- Atualização do status de cada recomendação diretamente na listagem (`Pendente`, `Executada`, `Descartada`).
- Exclusão de recomendação cadastrada por engano, mediante confirmação.

## Trust Boundary & Assumptions

- **Trust boundary:** `Proprietário` e `Gestor` são usuários internos autenticados em uma carteira única; ambos possuem permissão para cadastrar, consultar, atualizar status e excluir recomendações. Usuários não autenticados não têm acesso à página nem aos dados de recomendações. As entradas do formulário devem ser validadas antes da gravação.
- **Assumptions:**
  - O perfil `Gestor` permanece estritamente somente leitura nas áreas já existentes (carteira, importação e usuários), recebendo permissão de escrita apenas em recomendações.
  - As recomendações são independentes das posições importadas e não são vinculadas nem validadas contra a carteira nesta entrega.
  - Os valores monetários dos itens são informados exclusivamente em reais (`BRL`).

## Functional Requirements

- **FR-001:** Exibir a página **Recomendações** na navegação principal para usuários autenticados (`Proprietário` e `Gestor`), restringindo o acesso a usuários não autenticados.
- **FR-002:** Permitir o cadastro de uma recomendação com data da recomendação (padrão: data atual), observação opcional e um ou mais itens contendo operação (`Comprar` ou `Vender`), classe do ativo (reutilizando as classes já adotadas pelo sistema), ativo/ticker e alvo (`Total` ou valor monetário em `R$`).
- **FR-003:** Criar toda nova recomendação com status inicial `Pendente`, registrando quem a cadastrou e quando.
- **FR-004:** Exibir as recomendações cadastradas em ordem cronológica (mais recentes primeiro), apresentando data, status, observação e itens agrupados de forma legível.
- **FR-005:** Permitir filtrar a listagem de recomendações por status: `Todas`, `Pendente`, `Executada` e `Descartada`.
- **FR-006:** Permitir alterar o status de cada recomendação diretamente na listagem entre `Pendente`, `Executada` e `Descartada`, com persistência.
- **FR-007:** Permitir excluir uma recomendação mediante confirmação do usuário, com persistência.
- **FR-008:** Mascarar os valores monetários das recomendações quando o modo privacidade da interface estiver ativo, seguindo o comportamento das demais telas.
- **FR-009:** Preservar as restrições atuais do perfil `Gestor`, mantendo-o impedido de importar carteira e de acessar/gerenciar usuários.

## Business Rules & Edge Cases

- Toda recomendação inicia com status `Pendente` e registra autor e data/hora de cadastro.
- Não é permitido salvar uma recomendação sem pelo menos 1 item.
- A data da recomendação e o ativo/ticker de cada item são obrigatórios e não podem ficar vazios.
- Em itens de `Comprar`, a opção `Total` não é permitida; deve ser informado um valor monetário em `R$` maior que zero.
- Em itens de `Vender`, deve ser selecionada exatamente uma opção: `Total` ou valor monetário maior que zero.
- Valores monetários inválidos, nulos quando exigidos, zero ou negativos devem impedir o envio da recomendação.
- A exibição e formatação de valores numéricos seguem o padrão monetário brasileiro (ex.: `R$ 18.500,00`).

## Out of Scope

- Colar o texto bruto da nota para preenchimento automático (parser, OCR ou extração via LLM).
- Edição dos itens de uma recomendação já salva (para corrigir, o usuário exclui e cadastra novamente).
- Cruzamento automático com a carteira (saldo atual do ativo, validação de venda sem posição ou cálculo de impacto na alocação).
- Execução parcial de itens ou registro separado de ordens executadas.
- Suporte a múltiplas moedas além de `BRL`.
- Suporte a múltiplos clientes.
- Exposição via servidor de consulta para assistentes externos.
- Histórico ou auditoria detalhada de transições de status.

## Acceptance Criteria

- [ ] **AC-001:** Dado um usuário autenticado (`Proprietário` ou `Gestor`), quando acessa a página **Recomendações** pela navegação principal, então visualiza o formulário de cadastro e a listagem de recomendações.
- [ ] **AC-002:** Dado um usuário autenticado na página **Recomendações**, quando cadastra uma única recomendação com os itens `Vender XPLG11 — Total` e `Comprar IMBB11 — R$ 18.500,00` (ambos na classe `FIIs`), então a recomendação é exibida agrupada no topo da lista com status `Pendente`.
- [ ] **AC-003:** Dado o preenchimento do formulário de recomendação, quando não há itens, quando falta data ou ativo/ticker, quando um item `Comprar` usa `Total` ou quando o valor monetário é zero, negativo ou inválido, então o sistema impede o envio.
- [ ] **AC-004:** Dada uma recomendação cadastrada, quando o usuário altera seu status entre `Pendente`, `Executada` e `Descartada`, filtra a lista por status ou exclui a recomendação com confirmação, então o comportamento reflete a ação e as alterações persistem após recarregar a página.
- [ ] **AC-005:** Dado um usuário com perfil `Gestor`, quando tenta acessar áreas ou ações de importação de carteira e de gerenciamento de usuários, então permanece impedido.
- [ ] **AC-006:** Dado um usuário não autenticado, quando tenta acessar a página ou os dados de recomendações, então o acesso é negado.
- [ ] **AC-007:** Dado o modo privacidade ativo na interface, quando o usuário visualiza a listagem de recomendações, então os valores monetários são exibidos mascarados como nas demais telas.
