# 云泽大数据管理平台（CloudMarsh）

[English](README.md) | 简体中文 | **[在线文档](https://cloudmarsh-labs.github.io/)**

云泽把数据接入、Flink 任务监控和 SQL 查询放在同一个工作台里。

**数据流转（演示数据）**：Flink 将 MySQL 变更和 Kafka 事件写入 Iceberg，可用 Trino 查询结果，或同步到 ClickHouse。

![演示模式下的数据流转](.github/assets/overview-flow.png)

平台的部署与集群管理使用 [cloudmarshctl](https://github.com/cloudmarsh-labs/cloudmarshctl)。

## 主要能力

- **数据源**：登记 MySQL、PostgreSQL、ClickHouse、MongoDB、Kafka 或 Excel 数据源，测试连通性并探查元数据。
- **同步与加工**：创建批同步、SQL 加工、CDC 实时同步、Kafka 流式同步和 Excel 入湖任务，支持调度、补数、运行记录与失败告警。
- **湖仓管理**：数据写入 Iceberg 表，由 Amoro 统一管理 Catalog、表资产与血缘。
- **查询与导出**：在 Trino SQL 工作台浏览库表、执行只读查询并导出 CSV。

平台同时提供湖仓到 ClickHouse 的数据加速、租户与权限组、审计，以及可选的监控告警和 AI 能力。

## 操作演示

以下截图使用平台演示数据。

**资源与任务清单**：渠道事件还在实时同步，库存快照已完成，订单支付对账失败。点「详情」可查看运行记录。

![演示模式下的资源与任务清单](.github/assets/overview-resources.png)

**数据源**：填写 MySQL 连接信息，查看示例库里的表。

![演示模式下的数据源操作](.github/assets/source.svg)

**SQL 工作台**：输入并选中 `SELECT 1 AS example`，运行按钮会切换为「运行选中 SQL」。

![演示模式下的 SQL 工作台](.github/assets/query.svg)

## 许可证

云泽大数据管理平台（CloudMarsh）采用独立的 source-available **Apache No Anthropic License**（SPDX：`LicenseRef-Apache-No-Anthropic`），**不是**标准的 Apache License 2.0，也不是 OSI 认可的开源许可证。许可证条款与第三方声明见 [LICENSE](LICENSE)、[NOTICE](NOTICE) 与 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。
