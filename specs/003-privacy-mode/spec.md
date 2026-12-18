# Feature Specification: Modo privacidade para ocultar valores da carteira

- **Card:** N/A
- **Branch:** feat/privacy-mode
- **Status:** Draft

## Context

O assessor exibe o patrimônio e as posições de um investidor em telas locais — Visão geral e Carteira —, incluindo totais, valores por classe, por instituição, evolução do patrimônio e o valor de cada ativo. Em situações de exposição da tela (reunião, tela compartilhada, uso em ambiente público), o investidor precisa esconder rapidamente os valores sem perder a leitura da estrutura da carteira. Hoje não existe forma de fazer isso sem fechar ou esconder a tela inteira, o que impede mostrar a composição da carteira a quem está ao lado.

## Scope

- Um novo controle "modo privacidade" na barra lateral, ao lado do controle de tema, com ícone e rótulo que indicam o estado atual (ligado/desligado).
- Com o modo ligado, todo valor monetário das telas de leitura (Visão geral e Carteira) passa a ser exibido como o marcador fixo `R$ ••••` no lugar do número.
- Áreas afetadas: total do patrimônio, legenda e gráfico de distribuição por classe, gráfico por instituição, gráfico de evolução do patrimônio e lista de posições (valor consolidado e valores originais por conta).
- Percentuais, quantidades, nomes de ativos, instituições, contas, datas e demais textos continuam visíveis.
- Os gráficos mantêm formato, barras, linha e cores; apenas os rótulos de valor nos eixos e os valores nos tooltips passam a mostrar o marcador.
- A escolha é lembrada no navegador: permanece ao alternar entre Visão geral e Carteira, ao recarregar e ao reabrir o app.

## Trust Boundary & Assumptions

- **Trust boundary:** O modo privacidade é apenas de exibição e roda inteiramente no navegador do próprio investidor; não altera dados salvos, respostas do servidor nem consultas de leitura. A fronteira de confiança existente do produto permanece intacta: nada muda no que o servidor entrega ou recebe.
- **Assumptions:** O uso é individual e local — não há perfis de usuário, permissões nem compartilhamento de sessão nesta entrega. Ocultar valores não é proteção de acesso: quem tem acesso ao app continua podendo desligar o modo. O marcador é o mesmo para qualquer valor oculto, independentemente do tamanho do número ou da moeda de origem.

## Functional Requirements

- **FR-001:** A barra lateral deve oferecer um controle de modo privacidade ao lado do controle de tema. O ícone e o rótulo refletem o estado atual com semântica fixa: com o modo ligado (valores ocultos), ícone `eye-off` e texto visível "Privacidade ativa"; com o modo desligado (valores visíveis), ícone `eye` e texto visível "Modo privacidade".
- **FR-002:** Com o modo ligado, todo valor monetário exibido na Visão geral deve ser substituído pelo marcador uniforme, incluindo total do patrimônio, legenda de distribuição por classe e lista de posições.
- **FR-003:** Com o modo ligado, todo valor monetário exibido na Carteira deve ser substituído pelo marcador uniforme, incluindo valor consolidado por posição e valores originais por conta.
- **FR-004:** Com o modo ligado, os rótulos de valor nos eixos e os valores nos tooltips dos gráficos de distribuição por classe, por instituição e de evolução do patrimônio devem exibir o marcador, preservando formato, barras, linha e cores.
- **FR-005:** Percentuais, quantidades, nomes de ativos, instituições, contas, datas e demais textos não monetários devem permanecer visíveis com o modo ligado.
- **FR-006:** Alternar o modo deve atualizar imediatamente todas as áreas já carregadas da tela atual, sem recarregar a página e sem nova consulta de dados.
- **FR-007:** A escolha do modo deve ser lembrada no navegador, permanecendo ao alternar entre Visão geral e Carteira, ao recarregar e ao reabrir o app.
- **FR-008:** O controle deve informar seu estado de forma acessível: `aria-pressed="true"` quando ligado e `"false"` quando desligado, com nome acessível estável "Modo privacidade" via `aria-label`, inclusive quando o texto visível for oculto por CSS em viewports estreitas (≤640 px). O padrão visual e de uso do controle (mesmo estilo de botão, ícone e rótulo) segue o controle de tema existente; o requisito de `aria-label` é específico deste novo controle, pois o `#theme-toggle` atual não o possui.

## Business Rules & Edge Cases

- O modo inicia desligado.
- O marcador é idêntico para todos os valores ocultos, independentemente do tamanho do número ou da moeda de origem.
- Quando um valor já está ausente ou pendente (sem conversão), a indicação atual de ausência/pendência continua sendo mostrada em vez do marcador, com o modo ligado ou desligado (por exemplo, `Pendente` para total/valor consolidado ausente e `Não informado` para valor original ausente).
- A tela de revisão da importação não é afetada: os valores continuam visíveis ali, pois são necessários para conferir o arquivo antes de salvar.
- Desligar o modo restaura todos os valores originais na tela atual sem recarregar a página.
- Com o modo desligado, todas as telas se comportam exatamente como hoje.

## Out of Scope

- Ocultar valores nas respostas do servidor, na API, no acesso por agentes (MCP) ou em arquivos exportados/baixados.
- Ocultar percentuais, quantidades ou nomes de ativos.
- Bloqueio por senha, PIN, biometria ou qualquer forma de autenticação para desligar o modo.
- Modo privacidade automático por horário, localização ou detecção de compartilhamento de tela.
- Aplicar o modo na prévia de importação ou em telas futuras.

## Acceptance Criteria

- [ ] **AC-001:** Dado o modo desligado, quando qualquer tela de leitura é aberta, então os valores são exibidos como hoje, sem regressão visual ou de conteúdo.
- [ ] **AC-002:** Dada a Visão geral aberta, quando o modo é ligado, então total, legenda por classe, gráficos (eixos e tooltips) e lista de posições passam a exibir o marcador, mantendo percentuais, quantidades e nomes.
- [ ] **AC-003:** Dado o modo ligado na Visão geral, quando o investidor navega para a Carteira, então o modo continua ligado e os valores das posições aparecem como marcador.
- [ ] **AC-004:** Dado o modo ligado, quando o app é recarregado ou o navegador é reaberto, então o modo permanece no estado escolhido.
- [ ] **AC-005:** Dado o modo ligado, quando o investidor desliga o modo, então todos os valores originais são restaurados na tela atual sem recarregar a página.
- [ ] **AC-006:** Dado um valor pendente por falta de conversão ou ausente, quando o modo está ligado, então a indicação atual continua visível em vez do marcador (por exemplo, `Pendente` para total/valor consolidado ausente e `Não informado` para valor original ausente).
- [ ] **AC-007:** Dado o modo ligado, quando a prévia da importação é aberta, então os valores permanecem visíveis.
- [ ] **AC-008:** Dado o uso em desktop e em 320 px, quando o modo é operado por teclado e por leitor de tela, então o controle funciona e informa seu estado, sem erros no console.
