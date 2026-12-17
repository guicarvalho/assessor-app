# Feature Specification: Carteira consolidada com dashboard e MCP de leitura

- **Card:** N/A
- **Branch:** feat/portfolio-dashboard
- **Status:** Draft

## Context

Um investidor brasileiro precisa consultar em reais posições no BTG, XP e conta internacional, com os mesmos dados confirmados disponíveis no dashboard e a agentes locais.

## Scope

Importação integral por data-base, revisão e confirmação da carteira, visualização consolidada e histórica, câmbio diário e consulta local de leitura via MCP.

## Trust Boundary & Assumptions

- **Trust boundary:** arquivos e cotações externas são entradas não confiáveis e devem ser validados. Dashboard e MCP são acessíveis apenas localmente nesta entrega.
- **Assumptions:** contas usam apelidos, sem solicitar credenciais bancárias. O CSV usa UTF-8, ponto e vírgula, data AAAA-MM-DD e decimal com vírgula. O identificador é estável por instrumento ou contrato e o valor representa a posição total na moeda original.

## Functional Requirements

- **FR-001:** Disponibilizar template e importar carteira completa de uma data-base. Campos obrigatórios: data_base, instituicao, conta, ativo_id, ativo, classe, moeda e valor_mercado; opcionais: emissor, pais, quantidade e preco_medio. Campos vazios opcionais são desconhecidos.
- **FR-002:** Antes de confirmar, mostrar linhas, erros, avisos, contas ausentes em relação à base anterior, câmbio e totais por conta. Permitir cancelar, corrigir e reenviar sem alterar dados publicados.
- **FR-003:** Abrir na data confirmada mais recente e permitir consultar datas anteriores; mostrar patrimônio em BRL, posições por ativo e contas, valores originais e convertidos.
- **FR-004:** Mostrar valores e percentuais por classe, instituição, emissor, país e moeda. Distinguir ações, FIIs, ETFs, CDBs, títulos públicos, fundos e outros; país e moeda são os declarados.
- **FR-005:** Obter automaticamente cotação diária e indicar fonte, taxa, data efetiva e data-base.
- **FR-006:** Disponibilizar por MCP local resumo, posições paginadas e detalhe por ativo, na última data ou em data selecionada, com datas, fontes e avisos; distinguir ausência de dados.

## Business Rules & Edge Cases

- Bloquear arquivo vazio, datas mistas ou futuras, campos obrigatórios inválidos e ativo_id repetido na mesma conta e instituição, identificando a linha.
- Somar o mesmo ativo em contas distintas mantendo a origem; sinalizar classificações conflitantes para correção.
- Confirmar o conjunto inteiro; reenvio idêntico não duplica dados e correção na mesma data exige aviso de substituição. Nunca somar datas distintas; posições omitidas permanecem apenas no histórico.
- Converter usando reais por unidade de moeda; BRL vale 1. Arredondar cada posição ao centavo antes de somar, com meio centavo afastado de zero. Valores originais em moedas diferentes permanecem separados por moeda; somar somente valores convertidos em BRL.
- Na visão atual usar a última cotação publicada até hoje e avisar se anterior ao dia. No histórico preservar a taxa da data-base ou última anterior disponível registrada na confirmação.
- Sem taxa elegível, indicar moeda pendente e subtotal conhecido, sem tratar valores ausentes como zero. Distinguir data dos saldos e do câmbio, indicar saldos anteriores a hoje e não sugerir preços em tempo real.
- Calcular pesos sobre o total completo positivo e agrupar atributos ausentes em “Não informado”.

- A seleção explícita de qualquer data usa a taxa histórica; a ausência de data seleciona a visão atual. Não apresentar percentuais se o total for incompleto ou não positivo.
- Campos textuais obrigatórios não podem estar vazios; moeda usa código ISO 4217 em maiúsculas; classe aceita ações, FIIs, ETFs, CDBs, títulos públicos, fundos ou outros. Valor de mercado é decimal não negativo; quantidade e preço médio, quando informados, também. Classificações conflitantes para o mesmo ativo impedem confirmação.

## Out of Scope

- Perfil, rentabilidade, riscos, cartas, análise adversarial e preparação de reuniões.
- Integrações bancárias, OCR, preços automáticos dos ativos e pesquisa de mercado além do câmbio.
- Escrita pelo MCP e qualquer operação financeira.
- Exposição pela internet e autenticação e autorização revogável para acesso remoto.

## Acceptance Criteria

- [ ] **AC-001:** Importar R$ 300 em ações no BTG, R$ 200 no mesmo ativo na XP e R$ 500 em FIIs; exibir R$ 1.000 e 50% por classe.
- [ ] **AC-002:** Uma linha duplicada na mesma conta bloqueia confirmação e identifica a linha; cancelar ou reenviar não duplica saldo.
- [ ] **AC-003:** Com USD 100 e taxa de teste de R$ 5,00, exibir R$ 500; com taxa atual de R$ 5,10, exibir R$ 510 e preservar R$ 500 no histórico.
- [ ] **AC-004:** Simular ausência de publicação no dia e indisponibilidade total; verificar aviso de defasagem e subtotal parcial, respectivamente.
- [ ] **AC-005:** Confirmar nova base sem uma conta após aviso; consultar a anterior e verificar que o saldo antigo permanece disponível.
- [ ] **AC-006:** Conferir resumo e detalhes iguais no dashboard e MCP local para mesmas datas e taxas; impedir escrita pelo MCP.
- [ ] **AC-007:** Validar importação, revisão e consulta em desktop e a 320 px, com teclado, mensagens acessíveis e console sem erros.
