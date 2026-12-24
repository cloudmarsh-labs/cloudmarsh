# Flink dependency bundle

`artifacts.lock.json` is the source of truth for the Flink dependency bundle.
Every checked-in lock entry has a SHA256 and an explicit provenance label.

The local files are intentionally ignored by Git because the bundle is large.
Populate or verify a checkout with:

```bash
./bin/cloudmarshctl artifacts pull
./bin/cloudmarshctl artifacts verify
```

The CLI and installer live in the separate
[cloudmarsh-labs/cloudmarshctl](https://github.com/cloudmarsh-labs/cloudmarshctl)
repository; use its release package or build `bin/cloudmarshctl` from that
source checkout. `cloudmarshctl` already includes this repository's
`lakehouse-platform/artifacts/artifacts.lock.json`.

The `official/` entries come from Apache, Iceberg, MySQL, ClickHouse, Hadoop,
or Apache HttpComponents release repositories. The ClickHouse official Flink
connector is included as an optional DataStream artifact. The current platform
SQL templates still use the JDBC connector contract, so
`unverified/flink-connector-jdbc-clickhouse-4.0-SNAPSHOT.jar` is retained as a
local compatibility artifact and is explicitly marked `provenance: unknown`.
It is based on an unreleased Apache Flink JDBC ClickHouse PR and must not be
described as a ClickHouse official release.

The platform's acceleration runner is source-owned and is marked optional because
production discovery found no running job using it. The historical binary remains
local for migration comparison, but the default open-source profile does not
install or fetch it.
