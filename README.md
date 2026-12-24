# CloudMarsh

English | [简体中文](README.zh-CN.md) | **[Documentation](https://cloudmarsh-labs.github.io/)**

CloudMarsh is a platform for Flink data synchronization and lakehouse analytics. Connect business databases, messaging systems, and files; ingest data in batches, transform it with SQL, or stream changes with CDC into Iceberg tables managed by Amoro; then query and export from a unified Trino SQL workspace.

The platform is deployed and managed with the [cloudmarshctl](https://github.com/cloudmarsh-labs/cloudmarshctl) CLI.

## Capabilities

- **Data sources** — register MySQL, PostgreSQL, ClickHouse, MongoDB, Kafka, or Excel sources and inspect their metadata.
- **Sync and transform** — run batch sync, SQL transform, CDC streaming, Kafka streaming, and Excel ingestion jobs with scheduling, backfills, run history, and failure alerts.
- **Lakehouse** — store data in Iceberg tables managed by Amoro, with catalogs, table assets, and lineage.
- **Query and export** — browse catalogs and tables, run read-only SQL in a unified Trino workspace, and export CSV results.

Lakehouse-to-ClickHouse acceleration, tenants and permission groups, auditing, and optional monitoring and AI features are also available.

## Demo

The screenshots below use the platform demo data.

**Data sources** — register a MySQL connection and browse tables in the sample database.

![Data source workflow in demo mode](.github/assets/source.svg)

**SQL workspace** — select `SELECT 1 AS example` and watch the Run button update.

![SQL workspace in demo mode](.github/assets/query.svg)

## License

CloudMarsh is licensed under the standalone source-available **Apache No Anthropic License** (SPDX: `LicenseRef-Apache-No-Anthropic`). It is **not** the standard Apache License 2.0 and is not OSI-approved. See [LICENSE](LICENSE), [NOTICE](NOTICE), and [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) for the license terms and third-party notices.
