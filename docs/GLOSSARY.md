# Glossary

The product speaks Brazilian Portuguese first; the code speaks English. Use the **code** column for
identifiers, API fields, MCP tool names and docs.

## Money and movements

| pt-BR | code | Meaning |
|---|---|---|
| perfil | `user` | A person with a login |
| workspace | `workspace` | One balance in one currency |
| saldo inicial | `initial_balance` | The balance at the start of the workspace's start date |
| data inicial | `initial_balance_date` (D0) | The first day the workspace tracks |
| movimentação | `movement` | An income, expense, daily, saving or card entry |
| entrada | `income` | Money in |
| saída | `expense` | Fixed costs, bills, rent |
| diário | `daily` | Variable day-to-day spending |
| economia | `saving` | Money set aside (reserve, investment); leaves the balance |
| gasto com cartão | `card` | A card purchase or a whole card bill |
| transferência | `transfer` | Money moved between two workspaces of the same user |
| tag | `tag` | A label on movements; never changes a calculation |
| dia conferido | `checked day` | Manual "I reviewed this day" mark; display only |

## Repetition

| pt-BR | code | Meaning |
|---|---|---|
| repetição | `repetition` | none, daily, weekly, monthly or installments |
| série | `series` | The rule that produces repeated occurrences |
| ocorrência | `occurrence` | One dated instance of a series |
| parcelado | `installments` | A total split into N monthly parts |
| parcela | `part` | One installment, numbered "3/12" |
| dia âncora | `anchor day` | The day of the month a monthly series falls on; the last day in shorter months |
| escopo da edição | `scope` | `this`, `following` or `all` occurrences |
| grupo da série | `series group` | The series a `following` split produced, edited together by `all` |
| ocorrência editada | `occurrence edit` | One occurrence of a series deleted or overridden; a full snapshot, stored as an exception |
| data original | `occurrence` (original date) | The date the series produced for an occurrence; with the movement id, it addresses the occurrence in an edit or delete |
| metade | `half` | One movement of a series group; a `following` split ends one half and starts another |

## Forecast and calculations

| pt-BR | code | Meaning |
|---|---|---|
| previsão de diário | `daily forecast` | Expected daily spending applied to future days |
| divisor | `forecast_divisor` | Days (28–31) the monthly forecast is divided by |
| horizonte de saldos | `horizon` | Day-by-day projected balance over several months |
| escala do saldo | `balance scale` | A workspace's three lines that rate each day's end balance |
| verde forte | `comfortable` | The day's balance is at or above the comfortable line |
| verde claro | `ok` | The balance is between the low line and the comfortable line |
| amarelo | `low` | The balance is between zero and the low line |
| vermelho claro | `negative` | The balance is below zero, down to the critical line |
| vermelho escuro | `critical` | The balance is below the critical line |
| performance | `performance` | Income minus every outflow and the remaining forecast |
| economizado | `savings rate` | Savings ÷ income |
| custo de vida | `cost of living` | Expense + daily + card + remaining forecast |
| diário médio | `average daily` | Daily spending ÷ elapsed days |
| visão consolidada | `consolidated view` | Every workspace's balance in the main currency |
| cotação | `rate` | BCB PTAX closing rate, cached per currency and date |
| — | `ledger` | A workspace's settings, movements and transfers as the domain reads them to compute views |
| — | `movement line` | One movement as it counts on a date: a one-off, or an occurrence with its edit applied |

## Platform

| Term | Meaning |
|---|---|
| connector | Horizon Money as seen from an AI agent: the MCP server at `/mcp` |
| tool | One thing an agent can ask the connector (`horizon_…`); each calls one use case |
| prompt | A ready-made script for an agent, built from the tools: `close_month`, `can_i_afford`, `log_spending` |
| compact text | The short text of a large tool result, one line per row with zero amounts left out; the full DTO is the structured content |
| hint (MCP) | The text after a refusal's code that tells an agent what to do next, e.g. ask the user for the scope |
| today | The caller's current date in their timezone; the forecast counts on the days after it |
| personal access token (PAT) | A bearer token a user creates for scripts and developer tools (`hm_pat_…`); it cannot manage credentials |
| session | A signed-in browser, held in the `__Host-hm_session` cookie; ends after 30 days unused or 90 days old |
| session-only operation | An API operation that takes a session but not a token: changing the password and managing tokens |
| trusted proxy | A proxy listed in `TRUSTED_PROXIES`, whose `X-Forwarded-For` names the client for the rate limits |
| account pages | Server-rendered sign-up, login, consent, onboarding and "connect your agent" pages |
| connect your agent | The page with the MCP URL, the steps per client and the personal access tokens (`/connect`) |
| message catalogue | The pages' strings per language, under English keys (`internal/adapter/web/messages`) |
