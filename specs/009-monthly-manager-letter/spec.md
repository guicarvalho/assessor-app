# Feature Specification: Carta mensal do gestor

- **Card:** N/A
- **Branch:** 009-monthly-manager-letter
- **Status:** Draft

## Context

Hoje o Assessor consolida números da carteira, movimentações, proventos e recomendações, mas não oferece um espaço estruturado para o gestor contextualizar mensalmente os eventos do mercado financeiro global e nacional e conectá-los à estratégia da carteira. Esta entrega cria o fluxo de **Cartas mensais** entre gestor e proprietário, centralizando a comunicação mensal dentro da própria plataforma, com suporte a documento PDF complementar e confirmação automática de leitura.

## Scope

- **Nova área "Cartas mensais" na navegação (desktop e celular):**
  - Exibe resumo de cartas publicadas no ano, cartas aguardando leitura e, exclusivamente para o gestor, rascunhos em andamento.
  - Exibe lista cronológica de cartas com filtros por ano e situação (todas, não lidas, lidas e, exclusivamente para o gestor, rascunhos), destacando a carta publicada mais recente não lida.
- **Editor do gestor (criação, edição e pré-visualização):**
  - Permite anexar opcionalmente 1 arquivo PDF (até 15 MB) acompanhado da opção **Extrair informações do PDF com IA** (habilitada quando há PDF anexado), preenchendo automaticamente título, resumo executivo e seções para revisão e ajuste pelo gestor antes de salvar ou publicar.
  - Disponibiliza campos de competência (`AAAA-MM`, padrão mês atual), título e **editor de texto rico** (com suporte a negrito, itálico, listas e citações) para **Resumo executivo** e para as seções **Cenário global**, **Cenário nacional** e **Impacto e estratégia da carteira**.
  - Permite salvar como rascunho, excluir rascunho, pré-visualizar, publicar carta e editar conteúdo ou anexo PDF mesmo após a publicação.
- **Tela de leitura da carta:**
  - Exibe competência, autor, data de publicação, resumo executivo, seções em texto rico formatado, status de leitura e botão para baixar o PDF anexado (quando houver).
  - Oferece ao gestor acesso rápido para editar a carta.
- **Destaque na Visão geral:**
  - Quando existir carta publicada para a competência selecionada, exibe um destaque discreto (*"Ler carta de <Mês Ano>"*, indicando *"Nova"* enquanto o proprietário não tiver aberto) com acesso direto à leitura.
- **Confirmação automática de leitura:**
  - Na primeira vez que o proprietário abre uma carta publicada, o sistema registra automaticamente a data e hora de leitura e atualiza o status de *"Nova · Não lida"* para *"Lida"*.

## Trust Boundary & Assumptions

- **Trust boundary:** Ambiente privado auto-hospedado com usuários autenticados. Apenas o **gestor** (autor confiável) cria, edita, anexa/substitui/remove PDF, aciona extração com IA, exclui rascunhos e publica cartas. O **proprietário** possui acesso estritamente somente leitura às cartas publicadas e aos respectivos PDFs anexados; rascunhos nunca são acessíveis ou visíveis ao proprietário.
- **Assumptions:**
  - A entrega segue integralmente a identidade visual, os padrões de acessibilidade e o vocabulário em PT-BR já estabelecidos no Assessor (incluindo modo escuro, modo privacidade e layout responsivo para celular).
  - **Referência obrigatória de UI/UX (protótipo oficial no Doop):** o planejamento e a implementação das telas devem seguir fielmente o layout, hierarquia, componentes (incluindo o editor de texto rico e o bloco de extração com IA) e fluxo dos protótipos no Doop, desconsiderando apenas os blocos listados em *Out of Scope*:
    - Lista de cartas: [Desktop](https://doop.design/c/4_fDuDQqDQ?frame=QJPvmJaJAR) · [Celular](https://doop.design/c/4_fDuDQqDQ?frame=PjbZQlJxDR)
    - Leitura da carta: [Desktop](https://doop.design/c/4_fDuDQqDQ?frame=yCwlJkSrLo) · [Celular](https://doop.design/c/4_fDuDQqDQ?frame=xepjhwdyUR)
    - Editor do gestor: [Desktop](https://doop.design/c/4_fDuDQqDQ?frame=eU2xBuhTpY) · [Celular](https://doop.design/c/4_fDuDQqDQ?frame=39X86-d_CS)

## Functional Requirements

- **FR-001:** Disponibilizar a área **Cartas mensais** na navegação (desktop e celular) apresentando resumo de cartas publicadas no ano, cartas aguardando leitura e, exclusivamente para o gestor, rascunhos em andamento.
- **FR-002:** Exibir listagem cronológica de cartas com filtros por ano e por situação (todas, não lidas, lidas e, exclusivamente para o gestor, rascunhos), destacando a carta publicada mais recente ainda não lida.
- **FR-003:** Permitir ao gestor criar e editar cartas com os campos competência (`AAAA-MM`, padrão mês atual), título e **editor de texto rico** (suportando negrito, itálico, listas e citações) para **Resumo executivo**, **Cenário global**, **Cenário nacional** e **Impacto e estratégia da carteira**, com salvamento explícito como rascunho.
- **FR-004:** Permitir ao gestor pré-visualizar a carta diretamente a partir do editor, exibindo a formatação de texto rico aplicada antes de salvar ou publicar.
- **FR-005:** Permitir ao gestor anexar, substituir e remover até 1 arquivo em formato PDF (tamanho máximo de 15 MB) por carta, tanto em rascunhos quanto em cartas já publicadas.
- **FR-006:** Disponibilizar no editor, quando houver PDF anexado, a ação opcional **Extrair informações do PDF com IA** para preencher automaticamente título, resumo executivo e seções da carta a partir do documento, para revisão e ajuste manual pelo gestor antes de salvar ou publicar.
- **FR-007:** Permitir ao gestor publicar uma carta, editar conteúdo e anexo PDF de cartas já publicadas e excluir rascunhos mediante confirmação explícita, mantendo cartas publicadas protegidas contra exclusão e contra reversão para rascunho.
- **FR-008:** Exibir na tela de leitura da carta a competência, o autor, a data de publicação, o resumo executivo, as seções em texto rico formatado, o status de leitura e o botão para download do PDF anexado (quando houver), além de acesso rápido para edição exclusivo para o gestor.
- **FR-009:** Registrar automaticamente a data e hora de leitura na primeira abertura de uma carta publicada pelo proprietário, atualizando o status de *"Nova · Não lida"* para *"Lida"* e removendo o indicador de não lida na listagem e na Visão geral.
- **FR-010:** Exibir na **Visão geral**, quando existir carta publicada para a competência selecionada, um destaque discreto (*"Ler carta de <Mês Ano>"*, indicando *"Nova"* enquanto o proprietário não a tiver aberto) com acesso direto à leitura; não exibir o destaque quando não houver carta publicada para a competência.
- **FR-011:** Aplicar segregação de permissões por perfil, garantindo que apenas o gestor execute criação, edição, gestão de PDF, extração com IA, publicação, exclusão de rascunhos e visualização de rascunhos, enquanto o proprietário tenha acesso somente leitura às cartas publicadas e aos respectivos PDFs anexados.

## Business Rules & Edge Cases

- **Unicidade por competência (`AAAA-MM`):** Pode existir no máximo uma carta por competência, independentemente de estar em rascunho ou publicada. Ao tentar criar outra carta para a mesma competência, o sistema deve impedir a criação, informar o conflito e orientar o gestor a editar a carta existente.
- **Competências livres:** O gestor pode criar e publicar cartas para qualquer mês/ano, mesmo que não exista fechamento de carteira importado naquela competência.
- **Campos obrigatórios por estado:** Salvar como rascunho exige apenas competência e título. Publicar uma carta (assim como salvar alterações em uma carta já publicada) exige competência, título, resumo executivo e pelo menos uma seção de texto preenchida ou um PDF anexado.
- **Ciclo de vida irreversível após publicação:** Rascunhos podem ser editados e excluídos (mediante confirmação explícita) pelo gestor. Cartas publicadas podem ser editadas (incluindo substituição ou remoção do PDF, desde que permaneçam válidas), mas nunca podem ser excluídas nem revertidas para rascunho.
- **Validação de anexo PDF:** Aceita apenas 1 arquivo PDF de até 15 MB por carta. Arquivos em formato inválido ou acima do limite devem ser rejeitados com mensagem clara.
- **Extração com IA sob revisão humana e tolerante a falhas:** A opção é opcional, fica habilitada apenas quando há PDF anexado e nunca publica a carta automaticamente. Se já houver texto preenchido nos campos do editor, o sistema deve solicitar confirmação antes de sobrescrevê-los. Em caso de falha ou indisponibilidade da IA, o sistema deve informar o erro com clareza e preservar o PDF anexado e os textos atuais para edição manual.
- **Semântica de leitura:** Abrir a própria carta como gestor não marca a carta como lida pelo proprietário. Reaberturas posteriores pelo proprietário preservam a data e hora registradas na primeira leitura.
- **Isolamento de rascunhos:** Rascunhos nunca são exibidos para o proprietário na listagem, nos contadores, na Visão geral ou por acesso direto.
- **Fidelidade da formatação:** A formatação aplicada no editor de texto rico (negrito, itálico, listas e citações) deve ser preservada consistentemente na pré-visualização e na tela de leitura.

## Out of Scope

- Envio de resumo ou anexo por e-mail.
- Seção de dúvidas e comentários dentro da carta.
- Painel lateral de "Indicadores do mês" (Ibovespa, CDI, IPCA, etc.).
- Compartilhamento público ou externo fora de sessão autenticada.
- Salvamento automático contínuo no editor (o salvamento ocorre exclusivamente por ação explícita do gestor).

## Acceptance Criteria

- [ ] **AC-001:** Dado um gestor autenticado, quando cria um rascunho com competência e título, edita o conteúdo em texto rico (negrito, itálico, listas e citações), pré-visualiza, anexa/substitui/remove um PDF de até 15 MB, exclui um rascunho mediante confirmação ou publica uma carta válida, então todas as operações concluem com sucesso e refletem o estado esperado.
- [ ] **AC-002:** Dado um gestor no editor com um PDF válido anexado, quando aciona **Extrair informações do PDF com IA**, então título, resumo executivo e seções são preenchidos automaticamente para revisão do gestor (solicitando confirmação antes de sobrescrever textos existentes) sem publicar automaticamente; quando a extração falha ou não é acionada, então o PDF anexado e os textos atuais são preservados para preenchimento e publicação manual.
- [ ] **AC-003:** Dado uma carta contendo formatação em texto rico (negrito, itálico, listas e citações), quando exibida na pré-visualização do editor ou na tela de leitura da carta, então toda a formatação aplicada é preservada.
- [ ] **AC-004:** Dado uma competência (`AAAA-MM`) que já possui carta (rascunho ou publicada), quando o gestor tenta criar uma segunda carta para a mesma competência, então o sistema bloqueia a criação, informa o conflito e orienta a edição da carta existente.
- [ ] **AC-005:** Dado um gestor tentando publicar uma carta sem título, sem resumo executivo ou sem ao menos uma seção de texto preenchida nem PDF anexado (ou enviando anexo inválido ou maior que 15 MB), então o sistema rejeita a ação com mensagem clara indicando o impedimento.
- [ ] **AC-006:** Dado um proprietário autenticado, quando acessa **Cartas mensais** ou abre uma carta publicada, então visualiza apenas cartas publicadas, consegue baixar o PDF anexado (quando houver) e não possui acesso a rascunhos nem a ações de criação, edição ou exclusão.
- [ ] **AC-007:** Dado uma carta publicada ainda não lida pelo proprietário, quando o gestor a abre, então o status permanece não lido; quando o proprietário a abre pela primeira vez, então o status muda automaticamente para *"Lida"* com data e hora registradas, o indicador de não lida desaparece da lista e da Visão geral, e reaberturas posteriores preservam a data e hora da primeira leitura.
- [ ] **AC-008:** Dado a **Visão geral**, quando o usuário seleciona uma competência com carta publicada, então é exibido o destaque discreto (*"Ler carta de <Mês Ano>"*, indicando *"Nova"* enquanto não lida pelo proprietário) com acesso direto à leitura; quando seleciona uma competência sem carta publicada, então o destaque não é exibido.
- [ ] **AC-009:** Dado uma carta já publicada, quando o gestor a edita, então consegue alterar conteúdo e substituir ou remover o PDF anexado (desde que a carta permaneça válida), mas não consegue excluí-la nem revertê-la para rascunho.
