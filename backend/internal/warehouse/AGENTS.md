# warehouse: daily aggregation

Collects the detail rows of the POS, inventory, membership, and weather systems into BigQuery, aggregates them there, and distributes the results to the app DB. Each handoff is verified by row counts and totals. Entry point: `cmd/batch`.

The detail rows are collected by replicating the source DBs' changes (ADR-0047): resume the Datastream stream (`SOURCE_STREAM`), and pause it once counts and totals match the source DB, the replication slot has read up to the WAL end noted at resume, and the slot's restart point has caught up to that end (`sync`; if it has not within 5 minutes, log a warning and pause anyway). Aggregating, distributing, and verifying follow.

For local use, `batch local` skips BigQuery: it copies the source DB tables (`SOURCE_DATABASE_URL`), or the files in a local folder (`LANDING_DIR`; ADR-0046), straight into the app DB and aggregates there.

| Folder | Contents |
|---|---|
| Here (root) | Month and task types; how tasks are built; the sync, aggregate, distribute, verify, and reconcile flows (run concurrently); file names and manifests for the local folder; the interfaces the subfolders implement |
| `files/` | Reads the landing folder used by `batch local` (also the source for distribution there) |
| `datastream/` | Resumes and pauses the stream that replicates source DB changes |
| `postgres/` | Replaces the distributed tables month by month (master tables are overwritten by ID; the delivery schedule and the lead times have no ID and are replaced as a whole, after the stores, categories and products); replaces one month of an aggregate table; returns counts and totals; aggregates directly in the DB; reconciles |
| `bigquery/` | Runs the aggregate SQL; reads the detail and aggregate tables (replicated detail rows are read by query); verifies counts and totals |

## Imports

- Imports no other feature.
- The root imports neither subfolders nor external technology (pgx, the BigQuery client). Subfolders do not import each other.
- `cmd/batch` builds the subfolder implementations and passes them in.
- Check: `cd backend && go test ./internal/architecture` (full rules: ADR-0032, ADR-0033)

## Rules

- Every task replaces data by month. Re-running the same month gives the same result.
- Distribute referenced tables first (master tables → daily tables → aggregate tables). Only one writer writes to the DB.
- Set a billing cap (`MaxBytesBilled`) on every BigQuery query.
- Unit tests never use the real BigQuery or Datastream (swap in fake servers). The real ones are verified by the production job.

## Read before changing

- [ADR-0047](../../../docs/adr/0047-source-databases-cdc.md) Replicate the systems' DB changes into BigQuery
- [ADR-0046](../../../docs/adr/0046-source-systems.md) (Superseded by 0047) The data source was files received from the systems; only the local folder remains
- [ADR-0042](../../../docs/adr/0042-warehouse-batch.md) Aggregate in BigQuery and write back to the app DB (data direction and verification replaced by 0046)
- [ADR-0032](../../../docs/adr/0032-feature-modules.md) Split the backend by feature: types and rules in the feature root, implementations in per-dependency subfolders
