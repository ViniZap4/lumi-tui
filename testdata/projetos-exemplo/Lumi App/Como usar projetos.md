---
id: como-usar-projetos
title: Como usar projetos
created_at: 2026-12-03T16:25:20Z
updated_at: 2026-12-03T16:25:20Z
tags:
  - guia
  - projetos
---

# Como usar projetos

O lumi faz gestão de projetos (scrum, sprints, marcos, épicos e issues) **em cima de markdown comum**. Tudo o que você vê nas visões é frontmatter e cartões de Kanban; o que é calculado (progresso, velocidade, saúde do sprint, atrasos) nunca é gravado.

> [!tip] Comece por aqui
> Abra a [página do projeto](<project.md>) e aperte `Space P p`. Em qualquer lugar do livro, `Space P` mostra o grupo de projetos no which-key.

## As seis visões (web e Mac)

| Tecla | Visão | O que mostra |
|:--|:--|:--|
| `Space P p` · `:projeto` | **Projeto** | cabeçalho, sprint ativo (meta, dias restantes, burndown, saúde), marcos com barra de progresso, épicos, issues recentes e ações rápidas |
| `Space P b` · `:backlog` | **Backlog** | o quadro [backlog](<backlog.md>) |
| `Space P l` | **Planejar sprint** | o backlog em modo de seleção: marque cartões e mande para o sprint, com o medidor de capacidade (Σ estimativas × `capacity`) |
| `Space P s` · `:sprint` | **Sprint** | o quadro do sprint atual com meta, datas, burndown, capacidade e **Fechar sprint** |
| `Space P r` · `:roadmap` | **Roadmap** | linha do tempo: sprints em faixas, marcos em losangos, épicos em barras, linha de hoje; arraste para mudar datas |
| `Space P i` · `:issues` | **Issues** | tabela de issues (chave, título, status, responsável, est, sprint, épico, marco, prazo) com filtros, agrupamento e edição |
| `Space P g` · `:relatorios` | **Relatórios** | velocidade dos sprints fechados, burndown por sprint, burn-up (dos carimbos `➕` e `✅`) |

Criar: `Space n p` projeto · `Space n s` sprint · `Space n m` marco · `Space n e` épico · `Space n i` issue (ou pela paleta, `Space Space`).

## No terminal (TUI / CLI)

```sh
lumi project status "exemplos/Projetos/Lumi App"   # saúde do sprint, marcos, épicos, velocidade
lumi roadmap "exemplos/Projetos/Lumi App"          # linha do tempo em texto
lumi issue create "exemplos/Projetos/Lumi App" "Nova issue" --est 3 --sprint "Sprint 2 · Sync"
lumi issue set "exemplos/Projetos/Lumi App/notas/LUMI-8 Tela de boas-vindas" status Fazendo
lumi op sprint.close --book exemplos --args '{"sprint":"Projetos/Lumi App/sprints/Sprint 2 · Sync.md","carry":"backlog"}'
```

## Como as peças se ligam

- **Issue** = nota `notas/LUMI-n Título.md` com `lumi: issue` e os campos `status`, `assignee`, `est`, `due`, `epic`, `milestone`, `priority`, `labels`.
- O **sprint** e a **coluna** de uma issue são onde está o cartão dela. Mudar o `status` (`issue.set`) move o cartão para a coluna de mesmo nome; arrastar o cartão também vale.
- **Épicos** e **marcos** são ligados por links no frontmatter (`epic: [Editor](../epicos/Editor.md)`). O progresso de um marco soma as issues dele e as dos seus épicos; sem issues, usa o checklist do corpo.
- **Estimativa**: `est` da issue, senão o `[est:: n]` do cartão, senão 1.
- **Carimbos**: concluir um cartão grava `✅ data`; um cartão que entrou depois do início do sprint tem `➕ data` e conta como *escopo adicionado*.

## Cerimônias

1. **Planejamento** — `Space P l`: escolha cartões do backlog até a capacidade. O modelo [Planejamento](<../../Modelos/Projeto/Planejamento.md>) serve para a ata.
2. **Daily** — na página do projeto, *Daily* cria `Daily/AAAA-MM-DD.md` a partir de [Modelos/Projeto/Daily](<../../Modelos/Projeto/Daily.md>): uma seção por pessoa com ontem / hoje / bloqueios (cartões `[!]` ou `[?]` e issues atrasadas).
3. **Fechar o sprint** — *Fechar sprint* (ou `sprint.close`) leva o que não terminou para o próximo sprint ou para o backlog e grava `status: closed`. Foi assim que a [LUMI-4](<notas/LUMI-4 Tema escuro.md>) passou do Sprint 1 para o Sprint 2.
4. **Revisão e retro** — *Revisão/Retro* cria `Revisões/<sprint> Revisão.md` do modelo [Revisão](<../../Modelos/Projeto/Revisão.md>), já com as issues entregues.

## O que este projeto demonstra

- Sprint **fechado** com velocidade 11 pts ([Sprint 1 · Fundação](<sprints/Sprint 1 · Fundação.md>)), com `✅` em datas reais e uma issue adicionada no meio (`➕ 2026-11-18`).
- Sprint **ativo** ([Sprint 2 · Sync](<sprints/Sprint 2 · Sync.md>)) com cartões em todas as colunas, status `[/]` em andamento, `[!]` importante e `[r]` *Em revisão* (um status personalizado do livro), prazos, horário, responsáveis e estimativas.
- Marco [Protótipo](<milestones/Protótipo.md>) concluído e [Beta fechado](<milestones/Beta fechado.md>) em aberto.
- Uma issue que nasceu de um **cartão promovido** ([LUMI-12](<notas/LUMI-12 Widget de tarefas no macOS.md>)) e uma nota que nasceu de uma **tarefa da reunião** ([Investigar lentidão no sync](<notas/Investigar lentidão no sync com 500 notas.md>)).
- A [visão de tabela](<notas/Issues (tabela).md>) sobre a pasta `notas/`.
