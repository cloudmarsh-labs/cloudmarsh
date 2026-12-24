# CloudMarsh — Third-Party Notices

Copyright (c) 2026 CloudMarsh Contributors.

This file summarizes third-party components and upstream material that are
included in, referenced by, or distributed with the CloudMarsh repository. It is
informational and does not replace the upstream notices or license texts. The
project's own material is licensed under the license in `LICENSE` and `NOTICE`;
third-party components are not relicensed by that license and remain under
their own terms.

## 1. License texts and controlling notices

Copies of common license texts are kept in `licenses/`:

- `licenses/Apache-2.0.txt`
- `licenses/BSD-2-Clause.txt`
- `licenses/BSD-3-Clause.txt`
- `licenses/ISC.txt`
- `licenses/MIT.txt`
- `licenses/MPL-2.0.txt`
- `licenses/AGPL-3.0.txt`
- `licenses/Bitnami-LICENSE.md`

Where an upstream package or source directory carries its own `LICENSE`,
`NOTICE`, `COPYING`, or SPDX header, that upstream notice controls. Version
pins and dependency graphs are recorded in the relevant `go.mod`/`go.sum`,
`package.json`/lockfiles, `pom.xml`, and `artifacts/artifacts.lock.json`.

## 2. Bundled third-party source and frontend assets

### Vben Admin frontend workspace

`frontend-vben/` is based on the official Vben Admin Ant
Design application (`vue-vben-admin` v5.7.0), Copyright (c) 2024-present, Vben,
licensed under the MIT License. The upstream license is preserved at
`frontend-vben/LICENSE`. The workspace retains the Vben
application shell and package structure; CloudMarsh-specific pages, routes, API
adapters, and other additions are project material where separable from the
upstream work. Keep the Vben copyright and MIT notice with redistributed
copies of the frontend source or build.

The frontend workspaces also depend on third-party npm packages. Direct
dependencies of the legacy `frontend/` console include
`@ant-design/icons-vue`, `@antv/g6`, the `@codemirror/*` packages,
`ant-design-vue`, `ant-design-x-vue`, `vue`, and `vue-router` (MIT), plus
`yaml` (ISC). `frontend-vben/` and `frontend/` have their own dependency
trees recorded in `pnpm-lock.yaml`, `package-lock.json`, and `package.json`. Most bundled
packages are MIT, ISC, Apache-2.0, BSD-2-Clause, or BSD-3-Clause; some
build-time development dependencies carry MPL-2.0 or GPL-3.0-or-later terms
and are not part of the runtime application bundle. Consult each package's
license file and the lockfile for the full transitive set.

### Flink dependency bundle

`artifacts/artifacts.lock.json` is the source of truth for
the Flink runtime dependency bundle, with pinned versions, SHA256 values, and
provenance labels. The bundle binaries are not committed to Git; they are
fetched from the pinned upstream release URLs and verified before use. The
following components are listed there:

| Component | Version | License |
| --- | --- | --- |
| Apache Flink SQL Runner example | 1.2.0 | Apache-2.0 |
| Apache Iceberg Flink runtime and AWS bundle | 1.10.1 | Apache-2.0 |
| Apache Flink SQL connectors: JDBC, Kafka, PostgreSQL CDC, MySQL CDC, MongoDB CDC | 3.4.0-1.20 / 3.7.0-1.20 | Apache-2.0 |
| Apache Flink CDC distribution, pipeline MySQL, and pipeline Iceberg connectors | 3.7.0-1.20 | Apache-2.0 |
| Apache Flink S3 filesystem and Parquet | 1.20.3 | Apache-2.0 |
| Apache Hadoop client API and runtime | 3.3.6 | Apache-2.0 |
| Apache HttpComponents HttpCore 5, HttpClient 5, and HttpCore 5 H2 | 5.4.2 | Apache-2.0 |
| ClickHouse JDBC driver | 0.6.0 | Apache-2.0 |
| ClickHouse Flink connector | 1.17 / 0.2.0 | Apache-2.0 |
| PostgreSQL JDBC driver | 42.7.4 | BSD-2-Clause |
| MySQL Connector/J | 8.4.0 | GPL-2.0-only WITH MySQL FOSS License Exception |

The MySQL Connector/J entry is distributed under GPL-2.0 with the MySQL FOSS
License Exception; its upstream license text should accompany any
redistribution of that artifact. The repository's `licenses/` directory does
not currently contain a GPL-2.0 text file.

Two optional compatibility entries have restricted or unknown provenance and
must not be described as official releases:

- `unverified/flink-connector-jdbc-clickhouse-4.0-SNAPSHOT.jar` is marked
  `provenance: unknown` and `license: unknown`; it is retained only for
  compatibility comparison and must be verified before redistribution.
- `unverified/lakehouse-acceleration-runner-1.0.18.jar` is a historical
  binary of project-owned source; the project license and the dependency
  licenses of that source apply. It is optional and is not installed or
  fetched by the default open-source profile.

### Flink tasks

`flink-tasks/kafka/kafka-publish-subscribe/artifacts/` contains copies of
Apache Flink artifacts: `flink-sql-connector-kafka` 3.4.0-1.20 and
`flink-sql-runner-example` 1.2.0 (Apache-2.0, The Apache Software Foundation).
The task SQL, manifests, and scripts under `flink-tasks/` are project material
unless a specific file states otherwise.

### DSH Agent and Flink runners

`dsh-agent/` depends on `@agentclientprotocol/sdk` 2.0.2
(Apache-2.0), `ws` 8.22.0 (MIT), and the transitive `zod` 4.6.7 (MIT); see
`package-lock.json`.

`flink-acceleration-runner/pom.xml` declares Apache Flink
1.20.3, Apache Iceberg 1.10.1, Apache Parquet 1.16.0, Apache Hadoop 3.3.6, and
SnakeYAML 2.2 (Apache-2.0). JUnit Jupiter 5.10.3 (EPL-2.0) is test-scoped only.

## 3. Go module dependencies (control-plane backend)

`backend/go.mod` pins the control-plane API module. Direct
requirements and their licenses are:

| Module | Version | License |
| --- | --- | --- |
| `github.com/ClickHouse/clickhouse-go/v2` | v2.30.0 | Apache-2.0 |
| `github.com/aws/aws-sdk-go-v2` and service modules | v1.41.9 and related pins | Apache-2.0 |
| `github.com/gin-gonic/gin` | v1.10.0 | MIT |
| `github.com/go-sql-driver/mysql` | v1.8.1 | MPL-2.0 |
| `github.com/golang-jwt/jwt/v5` | v5.2.1 | MIT |
| `github.com/jackc/pgx/v5` | v5.5.5 | MIT |
| `github.com/linkedin/goavro/v2` | v2.15.0 | Apache-2.0 |
| `github.com/parquet-go/parquet-go` | v0.30.1 | Apache-2.0 |
| `github.com/segmentio/kafka-go` | v0.4.49 | MIT |
| `github.com/spf13/cobra` | v1.8.1 | Apache-2.0 |
| `go.mongodb.org/mongo-driver` | v1.11.4 | Apache-2.0 |
| `golang.org/x/crypto` | v0.36.0 | BSD-3-Clause |
| `gopkg.in/yaml.v3` | v3.0.1 | MIT AND Apache-2.0 |
| `gorm.io/driver/postgres` | v1.5.11 | MIT |
| `gorm.io/gorm` | v1.25.12 | MIT |
| `k8s.io/api`, `k8s.io/apimachinery`, `k8s.io/client-go` | v0.31.5 | Apache-2.0 |

Transitive modules are pinned by `go.sum` and include Apache-2.0, BSD-2-Clause,
BSD-3-Clause, ISC, MIT, and MPL-2.0 components. The applicable license texts
are available in `licenses/` and in each cached module directory.

## 4. Related runtime components

The platform deploys or integrates with Apache Flink, Apache Flink Kubernetes
Operator, CloudNativePG, MinIO, ClickHouse, Apache Kafka, Trino, Apache Amoro,
Grafana, Prometheus, Alertmanager, Grafana Loki, Grafana Alloy, Vector,
cert-manager, and PostgreSQL. Helm charts, deployment manifests, and the CLI
`cloudmarshctl` are maintained in the separate `cloudmarshctl` repository; see
the `THIRD_PARTY_NOTICES.md` file in the separate `cloudmarshctl` repository for chart-level attribution. Container
images and services instantiated at deployment time remain under their
respective upstream licenses.

## 5. Distribution review

- Do not publish credential-bearing files, private keys, tokens, webhook URLs,
  or internal environment notes. Replace examples with placeholders and
  Secret references before distribution.
- Keep `LICENSE`, `NOTICE`, this `THIRD_PARTY_NOTICES.md`, and the `licenses/`
  directory with source and binary distributions; preserve upstream copyright,
  attribution, and license headers in third-party files.
- Verify checksums and provenance before redistributing fetched artifacts.
  Do not treat the unverified compatibility JARs as official components.
- Include the upstream license text for components whose terms are not covered
  by `licenses/`, including GPL-2.0 text for MySQL Connector/J when that
  artifact is redistributed.
- Third-party marks, images, and chart names remain the property of their
  respective owners; no trademark rights are granted by the project license.
