package service

func defaultFlinkDeploymentTemplate() string {
	return `apiVersion: flink.apache.org/v1beta1
kind: FlinkDeployment
metadata:
  name: %s
  namespace: %s
  labels:
%s
spec:
  image: %s
  imagePullPolicy: IfNotPresent
  flinkVersion: v1_20
  serviceAccount: %s
  jobManager:
    resource:
      cpu: %s
      memory: "%s"
  taskManager:
    replicas: %d
    resource:
      cpu: %s
      memory: "%s"
  flinkConfiguration:
    table.local-time-zone: Asia/Shanghai
    execution.runtime-mode: BATCH
    parallelism.default: "1"
    table.exec.resource.default-parallelism: "1"
    kubernetes.jobmanager.cpu.amount: "0.5"
    kubernetes.taskmanager.cpu.amount: "0.5"
    taskmanager.numberOfTaskSlots: "1"
    taskmanager.slot.timeout: "5 min"
    slot.request.timeout: "5 min"
    classloader.resolve-order: parent-first
    classloader.parent-first-patterns.additional: org.apache.pekko.;scala.
    jobmanager.scheduler: Default
    execution.batch.adaptive.auto-parallelism.enabled: "false"
    env.java.opts.all: "-Duser.timezone=Asia/Shanghai"
    high-availability.type: kubernetes
    high-availability.storageDir: %s
    state.checkpoints.dir: %s
    state.savepoints.dir: %s
    execution.checkpointing.interval: "%s"
    # The renderer derives Flink and JVM memory sizes from resource.memory.
    s3.endpoint: %s
    s3.path.style.access: "%s"
    s3.access-key: %s
    s3.secret-key: %s
    restart-strategy.type: fixed-delay
    restart-strategy.fixed-delay.attempts: "1"
    restart-strategy.fixed-delay.delay: "10s"
  podTemplate:
    metadata:
      labels:
%s
    spec:
      volumes:
        - name: sql-template
          configMap:
            name: %s
        - name: rendered-sql
          emptyDir: {}
        - name: shared-jars
          persistentVolumeClaim:
            claimName: %s
      initContainers:
        - name: render-sql
          image: %s
          imagePullPolicy: Always
          env:
            - name: TZ
              value: "CST-8"
          command: ["/bin/sh", "-lc"]
          args:
            - |
              set -eu

              NOW="$(date '+%%Y-%%m-%%d %%H:%%M:%%S')"

              BACKFILL_TIME="${BACKFILL_TIME_OVERRIDE:-${NOW}}"
              LATEST_TIME="${LATEST_TIME_OVERRIDE:-${NOW}}"
              LAST_FILL_TIME="${LAST_FILL_TIME_OVERRIDE:-${NOW}}"

              WINDOW_END_TS="$(date +%%s)"
              WINDOW_START_TS="$((WINDOW_END_TS - 3600))"
              WINDOW_END="$(date -D '%%s' -d "${WINDOW_END_TS}" '+%%Y-%%m-%%d %%H:%%M:%%S')"
              WINDOW_START="$(date -D '%%s' -d "${WINDOW_START_TS}" '+%%Y-%%m-%%d %%H:%%M:%%S')"

              sed \
                -e "s|\${WINDOW_START}|${WINDOW_START}|g" \
                -e "s|\${WINDOW_END}|${WINDOW_END}|g" \
                -e "s|\${window_start}|${WINDOW_START}|g" \
                -e "s|\${window_end}|${WINDOW_END}|g" \
                -e "s|\${backfill_time}|${BACKFILL_TIME}|g" \
                -e "s|\${latest_time}|${LATEST_TIME}|g" \
                -e "s|\${last_fill_time}|${LAST_FILL_TIME}|g" \
                -e "s|{{window_start}}|${WINDOW_START}|g" \
                -e "s|{{window_end}}|${WINDOW_END}|g" \
                -e "s|{{backfill_time}}|${BACKFILL_TIME}|g" \
                -e "s|{{latest_time}}|${LATEST_TIME}|g" \
                -e "s|{{last_fill_time}}|${LAST_FILL_TIME}|g" \
                /sql-template/statements.sql \
                > /rendered-sql/statements.sql

              echo "WINDOW_START=${WINDOW_START}"
              echo "WINDOW_END=${WINDOW_END}"
              echo "BACKFILL_TIME=${BACKFILL_TIME}"
              echo "LATEST_TIME=${LATEST_TIME}"
              echo "LAST_FILL_TIME=${LAST_FILL_TIME}"
              echo "Rendered SQL into /rendered-sql/statements.sql"
          volumeMounts:
            - name: sql-template
              mountPath: /sql-template
              readOnly: true
            - name: rendered-sql
              mountPath: /rendered-sql
        - name: fetch-deps
          image: %s
          imagePullPolicy: Always
          env:
            - name: TZ
              value: "CST-8"
          command: ["/bin/sh","-lc"]
          args:
            - |
              set -eu
              SHARED_ROOT=/shared
              USRLIB_DIR=${SHARED_ROOT}/usrlib
              COREJARS_DIR=${SHARED_ROOT}/corejars
              PLUGINS_DIR=${SHARED_ROOT}/plugins
              S3_PRESTO_DIR=${PLUGINS_DIR}/s3-fs-presto
              mkdir -p "${USRLIB_DIR}" "${COREJARS_DIR}" "${S3_PRESTO_DIR}"
              download_if_missing() {
                target="$1"
                url="$2"
                marker="${target}.url"
                if [ -f "$target" ] && [ -f "$marker" ] && [ "$(cat "$marker")" = "$url" ]; then
                  echo "Reuse cached $(basename "$target")"
                  return 0
                fi
                tmp="${target}.$$.downloading"
                rm -f "$tmp"
                case "$url" in
                  local://*|file://*)
                    source_path="${url#*://}"
                    [ -f "$source_path" ] || { echo "Missing local artifact: $source_path" >&2; exit 1; }
                    if [ "$source_path" = "$target" ]; then
                      echo "Using local artifact $(basename "$target")"
                      printf '%%s' "$url" > "$marker"
                      return 0
                    fi
                    echo "Copying local $(basename "$target")"
                    cp "$source_path" "$tmp"
                    ;;
                  http://*|https://*)
                    echo "Downloading $(basename "$target")"
                    wget -O "$tmp" "$url"
                    ;;
                  *)
                    echo "Unsupported artifact URL (expected local://, file://, http://, or https://): $url" >&2
                    exit 1
                    ;;
                esac
                mv "$tmp" "$target"
                printf '%%s' "$url" > "$marker"
              }
              download_if_missing "${USRLIB_DIR}/flink-sql-runner-example.jar" "%s"
              download_if_missing "${COREJARS_DIR}/iceberg-flink-runtime.jar" "%s"
              download_if_missing "${COREJARS_DIR}/iceberg-aws-bundle.jar" "%s"
              download_if_missing "${COREJARS_DIR}/mysql-connector-j.jar" "%s"
              download_if_missing "${COREJARS_DIR}/clickhouse-jdbc.jar" "%s"
              download_if_missing "${COREJARS_DIR}/flink-connector-jdbc-clickhouse.jar" "%s"
              download_if_missing "${COREJARS_DIR}/hadoop-client-api.jar" "%s"
              download_if_missing "${COREJARS_DIR}/hadoop-client-runtime.jar" "%s"
              download_if_missing "${S3_PRESTO_DIR}/flink-s3-fs-presto.jar" "%s"
              download_if_missing "${COREJARS_DIR}/flink-parquet.jar" "%s"
              download_if_missing "${COREJARS_DIR}/flink-connector-jdbc.jar" "%s"
              download_if_missing "${COREJARS_DIR}/httpcore5.jar" "%s"
              download_if_missing "${COREJARS_DIR}/httpclient5.jar" "%s"
              download_if_missing "${COREJARS_DIR}/httpcore5-h2.jar" "%s"
          volumeMounts:
            - name: shared-jars
              mountPath: /shared
      containers:
        - name: flink-main-container
          env:
            - name: TZ
              value: "Asia/Shanghai"
          volumeMounts:
            - name: rendered-sql
              mountPath: /rendered-sql
              readOnly: true
            - name: shared-jars
              mountPath: /opt/flink/usrlib
              subPath: usrlib
            - name: shared-jars
              mountPath: /opt/flink/lib/flink-connector-jdbc.jar
              subPath: corejars/flink-connector-jdbc.jar
            - name: shared-jars
              mountPath: /opt/flink/lib/flink-connector-jdbc-clickhouse.jar
              subPath: corejars/flink-connector-jdbc-clickhouse.jar
            - name: shared-jars
              mountPath: /opt/flink/lib/clickhouse-jdbc.jar
              subPath: corejars/clickhouse-jdbc.jar
            - name: shared-jars
              mountPath: /opt/flink/lib/iceberg-flink-runtime.jar
              subPath: corejars/iceberg-flink-runtime.jar
            - name: shared-jars
              mountPath: /opt/flink/lib/iceberg-aws-bundle.jar
              subPath: corejars/iceberg-aws-bundle.jar
            - name: shared-jars
              mountPath: /opt/flink/lib/mysql-connector-j.jar
              subPath: corejars/mysql-connector-j.jar
            - name: shared-jars
              mountPath: /opt/flink/lib/hadoop-client-api.jar
              subPath: corejars/hadoop-client-api.jar
            - name: shared-jars
              mountPath: /opt/flink/lib/hadoop-client-runtime.jar
              subPath: corejars/hadoop-client-runtime.jar
            - name: shared-jars
              mountPath: /opt/flink/lib/flink-parquet.jar
              subPath: corejars/flink-parquet.jar
            - name: shared-jars
              mountPath: /opt/flink/lib/httpcore5.jar
              subPath: corejars/httpcore5.jar
            - name: shared-jars
              mountPath: /opt/flink/lib/httpclient5.jar
              subPath: corejars/httpclient5.jar
            - name: shared-jars
              mountPath: /opt/flink/lib/httpcore5-h2.jar
              subPath: corejars/httpcore5-h2.jar
            - name: shared-jars
              mountPath: /opt/flink/plugins/s3-fs-presto
              subPath: plugins/s3-fs-presto
  job:
    jarURI: local:///opt/flink/usrlib/flink-sql-runner-example.jar
    entryClass: org.apache.flink.examples.SqlRunner
    args:
      - /rendered-sql/statements.sql
    parallelism: %d
    upgradeMode: savepoint
    state: running
`
}
