# Feature Specification: Perfis de Acesso de Usuários

- **Card:** N/A
- **Branch:** N/A
- **Status:** Draft

## Context

Hoje a plataforma de consolidação de carteira é totalmente aberta, sem controle de usuários ou perfis. O dono da carteira (**proprietário**) precisa conceder acesso de leitura a terceiros (**gestores**) para que acompanhem a carteira atualizada sem risco de cadastrar ou alterar qualquer dado.

## Scope

- **Autenticação obrigatória na plataforma web:** qualquer acesso às telas e aos dados da carteira passa a exigir login com e-mail e senha, além da opção de sair (logout).
- **Dois perfis de acesso:**
  - **Proprietário:** mantém acesso integral a tudo que a plataforma permite (consulta da carteira e importação de arquivos) e passa a gerenciar usuários.
  - **Gestor:** visualiza todas as informações da carteira (visão geral, evolução histórica, posições detalhadas, valores e datas), mas não pode importar dados nem acessar a gestão de usuários; ações de cadastro e importação ficam ocultas na interface e bloqueadas no acesso direto.
- **Gestão de usuários (exclusiva do proprietário):** listar usuários cadastrados, cadastrar novo usuário (nome, e-mail, senha inicial e perfil), alterar perfil, redefinir senha, desativar/reativar (de forma reversível) e excluir usuários definitivamente.
- **Bootstrap do primeiro proprietário:** o primeiro usuário proprietário é criado na configuração inicial do sistema para habilitar o primeiro acesso em ambiente fechado.

## Trust Boundary & Assumptions

- **Trust boundary:** requisições à plataforma web exigem usuário autenticado e autorização validada conforme o perfil (`proprietário` ou `gestor`), inclusive em chamadas diretas fora da interface. A integração somente leitura para assistentes de IA (MCP) permanece fora da fronteira de autenticação nesta entrega.
- **Assumptions:**
  - A plataforma continua operando sobre uma **única carteira compartilhada** entre todos os usuários cadastrados.
  - **Ambiente fechado e confiável:** não há auto-cadastro público; novos usuários são criados apenas por proprietários, que repassam as credenciais iniciais diretamente ao destinatário.
  - A integração somente leitura para assistentes de IA (MCP) continua funcionando como hoje, sem exigência de autenticação nesta entrega.

## Functional Requirements

- **FR-001:** Exigir autenticação por e-mail e senha para qualquer acesso às telas e aos dados da carteira na plataforma web, sem expor dados antes do login.
- **FR-002:** Permitir que qualquer usuário autenticado visualize com qual perfil está logado e encerre sua sessão (logout).
- **FR-003:** Suportar os perfis **proprietário** (consulta da carteira, importação de arquivos e gestão de usuários) e **gestor** (somente consulta de todas as informações da carteira: visão geral, evolução histórica, posições detalhadas, valores e datas).
- **FR-004:** Ocultar na interface e bloquear no acesso direto (fora da interface) todas as ações de importação de arquivos e de gestão de usuários para usuários com perfil **gestor**.
- **FR-005:** Permitir que usuários com perfil **proprietário** gerenciem usuários: listar cadastrados, cadastrar novo usuário (nome, e-mail, senha inicial e perfil), alterar perfil, redefinir senha, desativar/reativar (ação reversível) e excluir definitivamente (ações separadas).
- **FR-006:** Permitir o provisionamento (bootstrap) do primeiro usuário **proprietário** na configuração inicial do sistema para habilitar o primeiro acesso.

## Business Rules & Edge Cases

- O e-mail identifica o usuário de forma única; não é permitido cadastrar dois usuários com o mesmo e-mail. Na **desativação reversível** (com possibilidade de reativação), o e-mail permanece reservado e não pode ser reutilizado em novo cadastro. Na **exclusão definitiva**, o registro é removido e o e-mail volta a ficar disponível para novo cadastro.
- O sistema deve impedir que o último proprietário ativo seja excluído, desativado ou rebaixado para gestor, evitando perda total de administração.
- Usuário desativado ou excluído não consegue entrar e perde o acesso imediatamente caso já esteja autenticado.
- Tentativas de um gestor executar ações de escrita (importação ou gestão de usuários) devem ser recusadas mesmo fora da interface.
- Qualquer usuário autenticado pode visualizar com qual perfil está logado e encerrar sua sessão.

## Out of Scope

- Múltiplas carteiras ou isolamento de dados por proprietário/usuário.
- Auto-cadastro público de contas.
- Envio automático de e-mails (convite, confirmação de conta ou "esqueci minha senha").
- Alteração de perfil ou permissões granulares por tela/instituição/ativo além dos dois perfis definidos.
- Autenticação ou controle de acesso na integração para assistentes de IA (MCP).

## Acceptance Criteria

- [ ] **AC-001:** Dado um visitante não autenticado, quando acessa a plataforma web, então o sistema exige login e não expõe nenhum dado da carteira.
- [ ] **AC-002:** Dado o primeiro proprietário configurado no bootstrap inicial, quando realiza login com suas credenciais, então consegue entrar na plataforma e cadastrar novos proprietários e gestores.
- [ ] **AC-003:** Dado um usuário autenticado com perfil **proprietário**, quando utiliza a plataforma, então consegue consultar a carteira, importar arquivos (prévia, confirmação e cancelamento) e gerenciar usuários (criar, listar, trocar perfil, redefinir senha, desativar/reativar e excluir definitivamente).
- [ ] **AC-004:** Dado um usuário autenticado com perfil **gestor**, quando acessa a plataforma, então consegue consultar todas as telas e dados atualizados da carteira, não visualiza controles de importação nem de gestão de usuários, e tem qualquer tentativa de escrita recusada mesmo fora da interface.
- [ ] **AC-005:** Dado um usuário autenticado com qualquer perfil, quando consulta sua sessão, então consegue visualizar com qual perfil está logado e encerrar sua sessão (logout).
- [ ] **AC-006:** Dado o cadastro de usuário, quando é informado um e-mail já existente (de usuário ativo ou desativado), então o sistema recusa a operação.
- [ ] **AC-007:** Dado que existe apenas um proprietário ativo no sistema, quando há tentativa de excluí-lo, desativá-lo ou rebaixá-lo para gestor, então o sistema recusa a operação.
- [ ] **AC-008:** Dado um usuário ativo (inclusive com sessão aberta), quando é desativado ou excluído definitivamente por um proprietário, então perde o acesso à plataforma imediatamente e não consegue mais entrar.
- [ ] **AC-009:** Dado um usuário desativado, quando um proprietário o reativa, então ele volta a conseguir entrar com seu e-mail e senha; dado um usuário excluído definitivamente, quando um proprietário cadastra um novo usuário com o mesmo e-mail, então o sistema permite o cadastro.
