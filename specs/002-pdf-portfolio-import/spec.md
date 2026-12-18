# Feature Specification: Importação de Carteira via PDF

- **Card:** N/A
- **Branch:** 002-pdf-portfolio-import
- **Status:** Draft

## Context

Hoje a importação de posições da carteira exige que o usuário local prepare e envie um arquivo CSV padronizado antes de revisar e confirmar os dados. Para reduzir o trabalho manual de transcrição e formatação de extratos e relatórios de corretoras, o usuário precisa poder enviar também um arquivo PDF no mesmo fluxo de importação, mantendo a experiência transparente até a etapa de revisão.

## Scope

- **Upload unificado (CSV ou PDF):** O fluxo de importação passa a aceitar **1 arquivo por vez**, podendo ser `.csv` ou `.pdf`.
- **Extração estruturada para PDF:** Quando o arquivo enviado for `.pdf`, o sistema realiza internamente uma etapa de extração estruturada usando um modelo econômico com suporte a PDF na conta `experientiallabs.ai`, convertendo o documento para o mesmo conjunto de dados de posições usado pelo CSV (`data_base`, `instituicao`, `conta`, `ativo_id`, `ativo`, `classe`, `moeda`, `valor_mercado` e opcionais `emissor`, `pais`, `quantidade`, `preco_medio`).
- **Mesma prévia e confirmação:** Após a extração, o fluxo segue exatamente pela mesma etapa de validação, cálculo de subtotais em BRL, alertas de substituição/contas ausentes e confirmação explícita do usuário antes de salvar no banco.
- **Compatibilidade total com CSV:** Quando o arquivo enviado for `.csv`, o comportamento atual permanece idêntico, sem acionar o LLM.

## Trust Boundary & Assumptions

- **Trust boundary:** Os arquivos PDF são extratos ou relatórios fornecidos pelo próprio usuário local, sem cenário multiusuário ou upload por terceiros não confiáveis; ainda assim, toda importação originada de PDF passa obrigatoriamente pela tela de prévia somente leitura e pela confirmação explícita do usuário antes de qualquer gravação no banco.
- **Assumptions:**
  - O arquivo PDF é utilizado apenas para a extração imediata e descartado após gerar a prévia, sem armazenamento posterior.
  - A credencial de acesso e o identificador do modelo na `experientiallabs.ai` são fornecidos por configuração de ambiente.

## Functional Requirements

- **FR-001:** O formulário e o fluxo de importação devem permitir selecionar e enviar 1 arquivo por vez no formato `.csv` ou `.pdf`.
- **FR-002:** Ao receber um arquivo `.csv`, o sistema deve processá-lo exatamente pelo fluxo atual, sem realizar chamadas externas ao LLM.
- **FR-003:** Ao receber um arquivo `.pdf`, o sistema deve enviá-lo de forma síncrona ao modelo configurado na `experientiallabs.ai` para extrair as posições da carteira no mesmo esquema de campos do CSV (`data_base`, `instituicao`, `conta`, `ativo_id`, `ativo`, `classe`, `moeda`, `valor_mercado` e opcionais `emissor`, `pais`, `quantidade`, `preco_medio`).
- **FR-004:** Os dados extraídos do PDF devem alimentar a mesma etapa de prévia existente, preservando validação de negócio, cálculo de subtotais em BRL, alertas de substituição de `data_base`/contas ausentes e fluxo de confirmação explícita para persistência.
- **FR-005:** Em caso de falha na leitura do PDF, ausência de posições identificáveis ou erro/indisponibilidade na integração ou configuração da `experientiallabs.ai`, o sistema deve interromper o upload com mensagem de erro clara, sem alterar dados salvos.
- **FR-006:** O arquivo PDF enviado deve ser descartado após a geração da prévia, sem persistência ou histórico do documento original.

## Business Rules & Edge Cases

- **Validação unificada:** Os dados extraídos do PDF obedecem às mesmas regras de obrigatoriedade, formato, duplicidade e consistência de classificação aplicadas ao CSV; qualquer violação é sinalizada na prévia e bloqueia a confirmação.
- **Falha na extração ou provedor:** Se o PDF não puder ser lido, não contiver posições identificáveis ou a chamada à `experientiallabs.ai` falhar (indisponibilidade, erro de autenticação ou configuração ausente), o upload é interrompido com mensagem clara para o usuário tentar novamente ou recorrer ao CSV.
- **Formato não suportado:** Arquivos com extensão diferente de `.csv` e `.pdf` continuam sendo recusados com erro claro na etapa de upload.
- **Limite de upload:** O recebimento de arquivos deve comportar extratos PDF típicos dentro de um limite de tamanho compatível com o envio local.

## Out of Scope

- Edição manual de campos diretamente na tela de prévia.
- Envio de múltiplos arquivos simultâneos (ex.: vários PDFs de uma vez).
- Campos adicionais no formulário de upload para informar manualmente `data_base`, `instituicao` ou outros metadados ausentes no PDF.
- Armazenamento ou histórico dos arquivos PDF originais.
- Processamento assíncrono em fila ou segundo plano.

## Acceptance Criteria

- [ ] **AC-001:** Dado o fluxo de importação da carteira, quando o usuário seleciona e envia um arquivo `.csv` ou `.pdf` (um arquivo por vez), então o sistema aceita ambos os formatos pelo mesmo ponto de entrada e recusa outros formatos com erro claro.
- [ ] **AC-002:** Dado o envio de um arquivo `.csv` válido, quando o usuário realiza o upload, então a prévia e a confirmação funcionam exatamente como no comportamento atual, sem chamadas externas ao LLM.
- [ ] **AC-003:** Dado o envio de um arquivo `.pdf` válido contendo posições de carteira e configuração válida da `experientiallabs.ai`, quando o usuário realiza o upload, então o sistema extrai as posições via modelo configurado, exibe os dados na tela de prévia existente (com subtotais em BRL e alertas aplicáveis) e permite salvar/substituir a carteira da `data_base` após confirmação explícita.
- [ ] **AC-004:** Dado um arquivo `.pdf` ilegível, sem posições identificáveis, ou falha/ausência de configuração da `experientiallabs.ai`, quando o usuário realiza o upload, então o sistema retorna uma mensagem de erro clara na etapa de upload e não altera os dados salvos no banco.
- [ ] **AC-005:** Dado que os dados extraídos do `.pdf` violem regras de negócio (campos obrigatórios ausentes, valores inválidos, duplicidade ou classificação conflitante), quando a prévia é exibida, então os erros são sinalizados normalmente e o botão/ação de confirmação permanece bloqueado.
