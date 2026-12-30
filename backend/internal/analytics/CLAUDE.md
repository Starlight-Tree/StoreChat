# analytics: aggregates

Sales, rankings, inventory, stockouts, average spend per customer, repeat rate. Reports (monthly aggregates and Excel). The stock-out outlook (items that run out before the next delivery) and reorder points (stock at or below the demand until the next delivery plus safety stock). Order deadlines for seasonal event products. Why sales changed (the difference split by customers, spend, store, category, and calendar). The items at high risk of running out, by product, reason, store, and order deadline.

| Folder | Contents |
|---|---|
| Here (root) | Query and result types, rules for periods and filters, report metric calculations |
| `postgres/` | Aggregate SQL; reads of the aggregate tables (`agg_*`) |
| `http/` | Handlers for `/sales`, `/inventory`, `/inventory/outlook`, `/inventory/reorder-points`, `/inventory/stock-trend`, `/inventory/store-trends`, `/inventory/event-deadlines`, `/customers`, `/reports/monthly`, `/reports/monthly/excel` |

## Imports

- Of the other features, only the `access` root may be imported.
- The root does not import subfolders. Subfolders do not import each other.
- Only `http/` imports `http/api` and `httpkit`. Only `http/` uses excelize (the Excel writer).
- Check: `cd backend && go test ./internal/architecture` (full rules: ADR-0032, ADR-0033)

## Rules

- Use only SQL prepared in advance. Never build SQL from AI output or user text.
- Put the store-manager limit (`access`) into the SQL conditions.
- If a sales aggregate would return more than 5,000 rows, do not answer.
- Handlers (`http/`) return the response types generated from `openapi.yaml`, and first get the request `context` with `httpkit.RequestContext`. Return unexpected failures as a plain `error` (it becomes a 500; the cause goes only to the log).

## Read before changing

- [ADR-0003](../../../docs/adr/0003-database.md) Aggregate SQL is prepared in advance; the AI never writes SQL
- [ADR-0014](../../../docs/adr/0014-roles.md) Store managers get aggregates for their assigned store only; the API applies the filter
- [ADR-0024](../../../docs/adr/0024-result-row-limit.md) When a sales aggregate exceeds 5,000 rows, do not answer; tell the user to narrow the period or the breakdown
- [ADR-0052](../../../docs/adr/0052-stock-outlook.md) The stock-out outlook compares the last day's stock with the forecast up to the day before the next delivery (the delivery schedule is a master table); it refuses when the latest forecast was not made for the last inventory day
- [ADR-0053](../../../docs/adr/0053-reorder-point.md) Reorder points list the pairs whose stock is at or below the reorder point, by lost sales. Computed at read time, no new table; same 404 rule as the outlook
- [ADR-0064](../../../docs/adr/0064-reorder-quantile.md) Daily 95% points (`forecasts.upper_units`, made by the forecaster); 404 when the run has no 95% points (their sum was the reorder point until ADR-0066)
- [ADR-0065](../../../docs/adr/0065-stock-trend.md) The stock trend of one store × product pair: last 28 days of stock, the forecast, and the daily reorder points (0 on the last day). Today's numbers match the reorder-point list
- [ADR-0066](../../../docs/adr/0066-order-lead-time.md) The window ends the day before the next delivery that can still be ordered (each product's lead time, `lead_times`). Reorder point = forecast sum + root sum square of the daily margins (95% point − forecast); compared with stock plus the open orders arriving in the window (`purchase_orders`). Stock-outs and lost sales add those arrivals on their days
- [ADR-0091](../../../docs/adr/0091-past-order-points.md) Past order days in the stock trend (`orderDays`): each value comes from the run trained up to that day, never from a later run. Days without a run are left out
- [ADR-0079](../../../docs/adr/0079-event-order-deadline.md) Event order deadlines: for events within the 28 forecast days, count back from the last delivery in time by the lead time; list only the pairs that are short. Never decides an order quantity
- [ADR-0080](../../../docs/adr/0080-why-sales-changed.md) Why sales changed (`change.go`): the difference from the same month last year (or the previous month) is split by fixed formulas. The customer part and the spend part add up to the difference. It never claims a cause
- [ADR-0081](../../../docs/adr/0081-ask-about-stockout-risk.md) Items at high risk of running out (`stockout.go`): built from the same rows as the reorder-point list, so the count always matches the screen. Each item gets exactly one reason, counted from the records; it never claims a cause
- [ADR-0042](../../../docs/adr/0042-warehouse-batch.md) Reports and Excel read the aggregate tables filled by the daily batch. Ratios are computed at read time from additive numbers
- [ADR-0088](../../../docs/adr/0088-month-to-date.md) While the data ends in the middle of a month, that month is compared to the same days last year, summed from the daily tables at read time (`MonthPeriod`, `sameDaysLastYear`). Whole months still compare the aggregate tables
