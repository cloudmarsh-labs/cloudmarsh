# 云泽管理平台（CloudMarsh）

[English](README.md) | 简体中文 | **[在线文档](https://cloudmarsh-labs.github.io/)**

云泽管理平台（CloudMarsh）是运行在 Kubernetes 上的云原生湖仓数据平台。平台使用 Apache Flink 实现流批一体，数据存储在 Iceberg 中，并由 Amoro 自动合并小文件。

![云泽管理平台概览](.github/assets/overview.jpg)

## 同步、补数与查询

流式同步通过 CDC 或 Kafka 持续捕获数据库变更并写入 Iceberg，批同步与补数任务则负责加载历史数据、回补缺失区间，结果汇入同一批表。Trino 直接查询湖仓数据，适合灵活分析；ClickHouse 在湖仓数据同步后提供低延迟、高并发的查询加速。

## 平台实拍

以下为运行中的 CloudMarsh 平台实拍截图。

|  |  |
| --- | --- |
| [![MySQL 全库 CDC 任务详情](.github/assets/job.jpg)](.github/assets/job.jpg) | [![内嵌 Grafana 数据通路](.github/assets/cdc.jpg)](.github/assets/cdc.jpg) |
| **MySQL 全库 CDC 任务详情** — 展示 MySQL 全库 CDC 任务的详情。 | **内嵌 Grafana 数据通路** — 实拍时链路处于空闲状态，速率为 0 行/秒；这是当时的运行状态，不是性能指标。 |
| [![全租户数据血缘](.github/assets/lineage.jpg)](.github/assets/lineage.jpg) | [![Amoro 表优化](.github/assets/amoro.jpg)](.github/assets/amoro.jpg) |
| **全租户血缘** — 覆盖全租户的 15 张表和 11 条依赖，包含 `dwd_order_wide`。 | **Amoro 表优化** — `catalog.lakehouse_sample.orders` 完成一次 Minor 优化，5 个文件合并为 1 个，大小从 16.8 KB 降至 5.39 KB，耗时约 1.1 秒。自优化策略按表配置，并需要运行中的优化器；这里以订单表为实拍例子。 |

## 快速开始

从 [cloudmarshctl 发行版](https://github.com/cloudmarsh-labs/cloudmarshctl/releases) 获取 CLI，并按[部署文档](https://cloudmarsh-labs.github.io/#/deployment)完成部署。本地资源参考：Kubernetes 1.29+、8 vCPU、16 GiB 内存、60 GiB 磁盘；镜像需自行准备。生产环境请按负载评估资源，见[资源要求](https://cloudmarsh-labs.github.io/#/requirements)。

## 许可证

云泽大数据管理平台（CloudMarsh）采用独立的 source-available **Apache No Anthropic License**（SPDX：`LicenseRef-Apache-No-Anthropic`），**不是**标准的 Apache License 2.0，也不是 OSI 认可的开源许可证。许可证条款与第三方声明见 [LICENSE](LICENSE)、[NOTICE](NOTICE) 与 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。
