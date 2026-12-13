# Event contracts

One example message per Kafka event, field for field. Producers and consumers
test against these files, so a renamed or dropped field fails a build on both
sides instead of silently breaking at runtime:

| File | Topic | Producer (test) | Consumer (test) |
|---|---|---|---|
| `jobs.changed.v1.json` | `jobs.changed` | ingestion `internal/events` | core-api `NotificationFlowTest`, ingestion `internal/extractor` |
| `judge.requested.v1.json` | `judge.requests` | core-api `JudgeQueueContractTest` | judge `internal/worker` |
| `judge.completed.v1.json` | `judge.results` | judge `internal/worker` | core-api `SubmissionFlowTest` |

Every event shares the envelope `event_id` (UUID, the idempotency key),
`type`, `version` (payload schema version), `occurred_at` (UTC) and `payload`.
Adding a field is backwards compatible (consumers ignore unknown fields);
renaming or removing one needs a new `version`.
