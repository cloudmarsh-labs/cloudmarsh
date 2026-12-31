# CloudMarsh

English | [简体中文](README.zh-CN.md) | **[Documentation](https://cloudmarsh-labs.github.io/)**

CloudMarsh (云泽管理平台) is a cloud-native lakehouse data platform built on Kubernetes. It uses Apache Flink for unified stream and batch processing, stores data in Iceberg, and relies on Amoro to merge small files automatically.

![CloudMarsh platform overview](.github/assets/overview.jpg)

## Sync, backfill, and query

Streaming sync captures database changes through CDC or Kafka and writes them continuously to Iceberg, while batch sync and backfill jobs load history and fill missing ranges into the same tables. Trino queries lakehouse data directly for flexible analysis, and ClickHouse delivers low-latency, high-concurrency queries after lakehouse data is synced to it.

## Platform in action

Real captures from a running CloudMarsh platform.

|  |  |
| --- | --- |
| [![MySQL full-database CDC job detail](.github/assets/job.jpg)](.github/assets/job.jpg) | [![Embedded Grafana data flow](.github/assets/cdc.jpg)](.github/assets/cdc.jpg) |
| **MySQL CDC job detail** — Detail view of a MySQL full-database CDC job. | **Embedded Grafana data flow** — The data pipeline is idle at 0 rows/sec in this capture; this is a snapshot state, not a performance metric. |
| [![Tenant-wide data lineage](.github/assets/lineage.jpg)](.github/assets/lineage.jpg) | [![Amoro table optimization](.github/assets/amoro.jpg)](.github/assets/amoro.jpg) |
| **Tenant-wide lineage** — 15 tables and 11 dependencies across all tenants, including `dwd_order_wide`. | **Amoro table optimization** — `catalog.lakehouse_sample.orders` completed a Minor run, merging 5 files into 1 (16.8 KB to 5.39 KB) in about 1.1 seconds. Self-optimization follows a per-table policy and requires a running optimizer; this order table is a real capture example. |

## Quick start

Install [cloudmarshctl](https://github.com/cloudmarsh-labs/cloudmarshctl/releases) and follow the [deployment guide](https://cloudmarsh-labs.github.io/#/deployment). Local resource reference: Kubernetes 1.29+, 8 vCPU, 16 GiB memory, and 60 GiB disk; prepare the container images yourself. For production, size resources for your workload according to the [requirements](https://cloudmarsh-labs.github.io/#/requirements).

## License

CloudMarsh is licensed under the standalone source-available **Apache No Anthropic License** (SPDX: `LicenseRef-Apache-No-Anthropic`). It is **not** the standard Apache License 2.0 and is not OSI-approved. See [LICENSE](LICENSE), [NOTICE](NOTICE), and [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) for the license terms and third-party notices.
