# Feature Specification: Armazenamento de PDFs das cartas mensais em object storage

- **Card:** N/A
- **Branch:** 010-letters-pdf-object-storage
- **Status:** Draft

## Context

Hoje os arquivos PDF das cartas mensais ficam armazenados diretamente no banco de dados da aplicação. Para reduzir acoplamento e peso do banco, esses arquivos passarão a ser armazenados em um serviço de object storage, usando Cloudflare R2 em produção e um serviço equivalente no Docker Compose para desenvolvimento local. A mudança beneficia quem opera e mantém a aplicação, preservando a experiência atual do gestor e do proprietário.

## Scope

- **Armazenamento externo dos PDFs:** ao enviar ou substituir o PDF de uma carta mensal, a aplicação mantém a validação atual do arquivo, grava o binário no object storage e armazena no banco de dados apenas os metadados necessários para localizar e apresentar o anexo. O armazenamento binário no banco deixa de existir.
- **Download via link temporário direto:** ao solicitar o download do PDF de uma carta, a aplicação valida a autenticação e as permissões vigentes e direciona o navegador para um link temporário do object storage (bucket privado), com validade de 5 minutos, forçando o download com o nome original do arquivo.
- **Extração via IA a partir do object storage:** ao acionar a extração de uma carta que já possui PDF anexado, a aplicação lê o arquivo diretamente do object storage.
- **Limpeza sincronizada de arquivos:** ao substituir o PDF de uma carta, remover o anexo ou excluir uma carta em rascunho com anexo, o arquivo anterior ou removido também é excluído do object storage.
- **Ambiente local pronto para uso e integração com Cloudflare R2:** o Docker Compose passa a incluir um serviço local equivalente ao object storage remoto já inicializado com o bucket pronto sem passos manuais; em produção, a conexão com o Cloudflare R2 ocorre exclusivamente via configuração de ambiente.

## Trust Boundary & Assumptions

- **Trust boundary:** Uso interno e autenticado de uma única carteira compartilhada entre proprietário e gestor (não há acesso público anônimo nem múltiplos tenants). O upload do PDF continua passando pela aplicação para manter a validação centralizada antes da gravação no object storage. O bucket permanece privado; o acesso do navegador ao PDF ocorre exclusivamente por link temporário emitido pela aplicação após validação de autenticação e permissão.
- **Assumptions:**
  - Apenas o gestor pode enviar, substituir, remover anexos e acionar a extração por IA de PDFs; o proprietário só pode acessar PDFs de cartas publicadas.
  - Substituição direta sem migração de histórico: não há PDFs críticos armazenados no banco atual que precisem ser migrados, e o armazenamento binário no banco deixa de existir.
  - Em produção, o serviço de object storage adotado é o Cloudflare R2, configurado apenas por variáveis de ambiente; localmente, o Docker Compose provê serviço equivalente com bucket pré-inicializado.

## Functional Requirements

- **FR-001:** Ao enviar ou substituir o PDF de uma carta mensal, a aplicação deve aplicar a validação atual do arquivo, gravar o conteúdo no object storage e persistir no banco de dados apenas os metadados necessários para localizar e apresentar o anexo, sem gravar o conteúdo binário no banco.
- **FR-002:** Ao receber uma solicitação de download do PDF de uma carta mensal, a aplicação deve validar a autenticação e as permissões do usuário e direcionar o navegador para um link temporário do object storage com validade de 5 minutos, forçando o download com o nome original do arquivo.
- **FR-003:** O download de PDFs deve ser permitido ao gestor para cartas em rascunho e publicadas, e ao proprietário exclusivamente para cartas publicadas; solicitações do proprietário para cartas em rascunho devem ser negadas sem emissão de link.
- **FR-004:** O bucket do object storage deve ser mantido privado, impedindo acesso direto aos arquivos sem um link temporário válido e bloqueando o download após a expiração do prazo de 5 minutos.
- **FR-005:** Ao acionar a extração via IA de uma carta mensal que já possui PDF anexado, a aplicação deve obter o conteúdo do arquivo diretamente do object storage.
- **FR-006:** Ao substituir o PDF de uma carta, remover o anexo ou excluir uma carta em rascunho que contenha anexo, a aplicação deve excluir o arquivo correspondente no object storage.
- **FR-007:** A aplicação deve exigir a configuração obrigatória do object storage na inicialização, falhando explicitamente com mensagem clara caso esteja ausente ou inválida, e operar com Cloudflare R2 exclusivamente por meio de configuração de ambiente.
- **FR-008:** O ambiente de desenvolvimento local via Docker Compose deve disponibilizar o serviço equivalente de object storage com o bucket já criado e pronto para uso, sem etapas manuais adicionais.

## Business Rules & Edge Cases

- **Configuração obrigatória sem fallback:** a aplicação não possui fallback para armazenar PDFs no banco de dados; se a configuração do object storage estiver ausente ou inválida na inicialização, a subida deve ser interrompida com erro explícito.
- **Indisponibilidade do object storage:** se o object storage falhar durante envio de novo arquivo, geração de link temporário ou leitura para extração via IA, a operação deve retornar erro claro ao usuário sem gravar conteúdo binário nem metadados inconsistentes no banco de dados.
- **Consistência de metadados:** os metadados salvos no banco de dados não podem apontar para um arquivo inexistente no object storage.
- **Falha na limpeza de arquivos antigos ou removidos:** após confirmar a operação no banco de dados ao substituir um PDF, remover um anexo ou excluir um rascunho, a exclusão do arquivo anterior ou removido no object storage ocorre em melhor esforço (best-effort), com registro do erro em log para acompanhamento operacional e sem bloquear a conclusão do fluxo do usuário.
- **Expiração de link temporário:** após 5 minutos de emissão, o link temporário deixa de autorizar o download, exigindo nova solicitação autenticada na aplicação.

## Out of Scope

- Migração de PDFs previamente salvos no banco de dados ou modo híbrido de leitura entre banco e object storage.
- Upload direto do navegador para o object storage.
- Visualização embutida do PDF no navegador em vez de download do arquivo.
- Versionamento ou retenção histórica de PDFs antigos após substituição ou exclusão.
- Persistência em object storage de outros uploads do sistema (importações de carteira e planilhas de movimentações, que continuam transientes).

## Acceptance Criteria

- [ ] **AC-001:** Dado o ambiente local iniciado via Docker Compose sem configuração manual adicional, quando o serviço de object storage simulado fica disponível com o bucket pronto, então é possível anexar, substituir, baixar, extrair via IA e excluir PDFs de cartas mensais.
- [ ] **AC-002:** Dado um gestor autenticado enviando um PDF válido para uma carta mensal, quando o envio é concluído, então o arquivo é salvo no object storage e o banco de dados armazena apenas os metadados do anexo, sem conteúdo binário.
- [ ] **AC-003:** Dado um gestor (em carta em rascunho ou publicada) ou um proprietário (em carta publicada) solicitando o download do PDF, quando a permissão é validada, então o navegador recebe redirecionamento para um link temporário do object storage com validade de 5 minutos que inicia o download com o nome original do arquivo.
- [ ] **AC-004:** Dado um proprietário autenticado e uma carta mensal em rascunho com PDF anexado, quando o proprietário solicita o download do PDF, então a solicitação é negada e nenhum link temporário é emitido.
- [ ] **AC-005:** Dado um link temporário de download emitido pela aplicação, quando passam mais de 5 minutos ou quando há tentativa de acesso direto ao objeto no bucket sem link temporário válido, então o acesso ao PDF é bloqueado.
- [ ] **AC-006:** Dado uma carta mensal com PDF anexado, quando o gestor substitui o PDF, remove o anexo ou exclui a carta em rascunho, então o objeto anterior ou removido também é excluído do object storage, e eventuais falhas nessa limpeza são registradas sem impedir a conclusão do fluxo do usuário.
- [ ] **AC-007:** Dado uma carta mensal com PDF já anexado no object storage, quando o gestor aciona a extração por IA, então a aplicação lê o arquivo a partir do object storage e conclui a extração.
- [ ] **AC-008:** Dado a ausência ou invalidade da configuração obrigatória do object storage na inicialização, quando a aplicação tenta subir, então a subida falha explicitamente com mensagem clara e sem fallback para o banco; dado a configuração de ambiente apontando para Cloudflare R2, a integração funciona sem alteração de código.
- [ ] **AC-009:** Dado indisponibilidade do object storage durante envio de novo arquivo, geração de link temporário ou leitura para extração via IA, quando o usuário executa a operação, então a aplicação retorna erro claro, não grava binário no banco e não persiste metadados apontando para objeto inexistente (enquanto falhas na exclusão do objeto anterior ou removido após confirmação no banco seguem o tratamento best-effort do AC-006).
