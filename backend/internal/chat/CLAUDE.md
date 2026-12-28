# chat: questions and guide

Answers questions by having the AI choose an aggregate. The guide answers without calling the AI.

| Folder | Contents |
|---|---|
| Here (root) | Question and guide flows; refusals and clarifying questions; verified questions answered without the AI (`verified.go`); exploring refused questions (`explore.go`); remembering answers to clarifying questions (`remember.go`); turning adopted SQL into examples (`adopt.go`) |
| `claude/` | Claude API calls |
| `dataagent/` | BigQuery Conversational Analytics API calls (ADR-0072). Used only when `DATA_AGENT` is set |
| `gemini/` | Gemini API calls (local only) |
| `http/` | Handlers for `/chat`, `/chat/explore`, `/explorations`, `/guide`, `/catalog`, `/conversations`, `/reports/a3` |
| `pdf/` | Draws the A3 report (`Paper`) as a one-page PDF with gopdf and the embedded BIZ UDPGothic font (ADR-0059) |

## Imports

- Of the other features, the roots of `access`, `analytics`, `forecast`, `usage`, and `preference` may be imported.
- The root does not import subfolders. Subfolders do not import each other.
- Only `http/` imports `http/api` and `httpkit`.
- Check: `cd backend && go test ./internal/architecture` (full rules: ADR-0032, ADR-0033)

## Rules

- The AI only chooses which aggregate to use. It never produces numbers. Text written by the AI is never returned.
- The only exception is `/chat/explore`: the data agent writes SQL, and its table and SQL are returned as an unverified answer. Its text is still never returned.
- Remembered settings are applied by the app after the AI has chosen. Never send them to the AI, and never let them override a store, product, or period named in the question.
- Tests never call the real AI. `scripts/evals.sh` costs money: ask a human before running it.
- Handlers (`http/`) return the response types generated from `openapi.yaml`, and first get the request `context` with `httpkit.RequestContext`. Return unexpected failures as a plain `error` (it becomes a 500; the cause goes only to the log).

## Read before changing

- [ADR-0008](../../../docs/adr/0008-chat-model.md) The AI only chooses which aggregate to use
- [ADR-0038](../../../docs/adr/0038-chat-model-haiku.md) The chat model is Claude Haiku 5.5
- [ADR-0013](../../../docs/adr/0013-conversation.md) For "How was this calculated?" (「どう計算した？」), the conditions of the previous answer are stored in the DB and the API explains them
- [ADR-0019](../../../docs/adr/0019-guide-mode.md) The guide returns results from the chosen conditions without calling the AI, and does not count toward the usage limit
- [ADR-0021](../../../docs/adr/0021-named-filter.md) If an aggregate cannot be filtered by the store, region, or category named in the question, refuse instead of answering (one store can be filtered: ADR-0084)
- [ADR-0071](../../../docs/adr/0071-product-sales.md) Sales can be filtered by product. The AI only extracts the product words; the app matches them against the DB, and refuses if the AI dropped a product named in the question. Choices carry a guide request
- [ADR-0027](../../../docs/adr/0027-follow-up-context.md) For follow-up questions, pass the previous question and the chosen aggregate to the AI and have it replace only what changed
- [ADR-0077](../../../docs/adr/0077-remembered-answers.md) Answers to clarifying questions are remembered per user and used instead of asking again; every answer that uses one says so
- [ADR-0072](../../../docs/adr/0072-bigquery-fallback.md) Questions without a prepared aggregate are refused first, then explored by the BigQuery data agent
- [ADR-0074](../../../docs/adr/0074-explore-twice.md) The data agent is asked twice at the same time (`explore_agree.go`). Answer only when the numbers agree; otherwise keep the refusal
- [ADR-0075](../../../docs/adr/0075-adopted-queries.md) SQL adopted by a reviewer is sent with each question as an example with replaceable period dates. An answer is verified only when both runs used the same example
- [ADR-0080](../../../docs/adr/0080-why-sales-changed.md) "Why did sales change?" (`change.go`): the AI only reads the store, month, and comparison; the app writes the one-sentence conclusion from the numbers
- [ADR-0081](../../../docs/adr/0081-ask-about-stockout-risk.md) Items at high risk of running out (`stockout.go`): the AI only reads which view (products, reasons, stores, deadlines) and the store
- [ADR-0084](../../../docs/adr/0084-verified-questions.md) Button questions are registered in `verified.go` and answered without the AI; `testdata/button-questions.json` is shared with the UI tests. Sales, rankings, inventory, and spend can be filtered to one store (`narrow`), and compared sales lead with the conclusion (`headline.go`)
- [ADR-0036](../../../docs/adr/0036-gemini-local.md) Locally, the Gemini free tier can also be used. The prompt and tool definitions (`prompt.go`, `tools.go`) are the same as for Claude
