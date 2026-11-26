<script lang="ts" setup>
import { computed, onMounted, reactive, ref, watch } from 'vue';

import { Page } from '@vben/common-ui';
import { Button, Card, Modal, Space, Tag, Upload, message } from 'ant-design-vue';
import { CloudUploadOutlined } from '@ant-design/icons-vue';

import {
  api,
  type CreateSourcePayload,
  type KafkaSecurityProtocol,
  type LakehouseSource,
  type LakehouseSourceType,
  type SourceTable,
  type UpdateSourcePayload,
} from '#/lakehouse-api';

const loading = ref(false);
const saving = ref(false);
const error = ref('');
const sources = ref<LakehouseSource[]>([]);
const editorOpen = ref(false);
const editingSourceId = ref<string | null>(null);
const excelOpen = ref(false);
const excelUploading = ref(false);
const excelFile = ref<File | null>(null);
const excelForm = reactive({
  mode: 'overwrite' as 'append' | 'overwrite',
  targetCatalog: 'lakehouse',
  targetDatabase: 'ods',
  targetTable: '',
});
const excelRows = ref<Array<{ error?: string; jobName: string; key: string; sheetName: string; status: 'failed' | 'released'; targetTable: string }>>([]);
const excelMessage = ref<{ text: string; type: 'error' | 'info' | 'success' } | null>(null);

const tablesOpen = ref(false);
const tablesLoading = ref(false);
const discoveryLoading = ref(false);
const activeSource = ref<LakehouseSource | null>(null);
const tables = ref<SourceTable[]>([]);
const tableTotal = ref(0);
const tablePage = ref(1);
const tablePageSize = ref(20);
const tableQuery = ref('');
const tableDatabase = ref<string | undefined>();
const databaseNames = ref<string[]>([]);

const sourceForm = reactive<CreateSourcePayload>({
  name: '',
  type: 'mysql',
  protocol: undefined,
  host: '',
  port: 3306,
  streamLoadHttpPort: undefined,
  databaseName: '',
  username: '',
  password: '',
  connectionUri: '',
  connectionOptions: '',
  brokers: '',
  topic: '',
  consumerGroup: '',
  securityProtocol: 'PLAINTEXT' as KafkaSecurityProtocol,
});

const editorTitle = computed(() => (editingSourceId.value ? '编辑数据源' : '新增数据源'));
const sourceTypeLabel: Record<string, string> = { mysql: 'MySQL', postgresql: 'PostgreSQL', clickhouse: 'ClickHouse', kafka: 'Kafka', mongodb: 'MongoDB', excel: 'Excel', doris: 'Doris' };
const sourceColumns = [
  { title: '名称', key: 'name', width: 240 },
  { title: '类型', key: 'type', width: 120 },
  { title: '连接 / 库', key: 'connection', width: 320 },
  { title: '状态 / 最近测试', key: 'status', width: 200 },
  { title: '操作', key: 'actions', width: 260, fixed: 'right' as const },
];
const tableColumns = [
  { title: '数据库', dataIndex: 'databaseName', key: 'databaseName', width: 160 },
  { title: '表名', dataIndex: 'tableName', key: 'tableName', width: 220 },
  { title: '主键', dataIndex: 'primaryKey', key: 'primaryKey', width: 140 },
  { title: '更新时间字段', dataIndex: 'updateColumn', key: 'updateColumn', width: 160 },
  { title: '最近探测', dataIndex: 'lastDiscoveredAt', key: 'lastDiscoveredAt' },
];

function resetForm() {
  Object.assign(sourceForm, { name: '', type: 'mysql', protocol: undefined, host: '', port: 3306, streamLoadHttpPort: undefined, databaseName: '', username: '', password: '', connectionUri: '', connectionOptions: '', brokers: '', topic: '', consumerGroup: '', securityProtocol: 'PLAINTEXT' as KafkaSecurityProtocol });
}

function sourceColor(source: LakehouseSource) {
  if (source.status === 'connected' || source.status === 'ready') return 'green';
  if (source.status === 'observing') return 'gold';
  return 'default';
}

function sourceStatusLabel(status?: string) {
  return ({ connected: '已连接', ready: '就绪', observing: '观察中', error: '异常' }[status ?? ''] ?? status) || '-';
}

function formatDate(value?: string) {
  return value ? new Date(value).toLocaleString('zh-CN') : '-';
}

async function loadSources() {
  loading.value = true;
  error.value = '';
  try {
    sources.value = await api.getSources();
    if (activeSource.value) activeSource.value = sources.value.find((source) => source.id === activeSource.value?.id) ?? activeSource.value;
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : '数据源加载失败';
    message.error(error.value);
  } finally {
    loading.value = false;
  }
}

function openCreate() {
  editingSourceId.value = null;
  resetForm();
  editorOpen.value = true;
}

function openExcelImport() {
  excelFile.value = null;
  excelRows.value = [];
  excelMessage.value = null;
  excelOpen.value = true;
}

function closeExcelImport() {
  if (!excelUploading.value) {
    excelOpen.value = false;
    excelFile.value = null;
  }
}

function selectExcelFile(file: File) {
  if (!file.name.toLowerCase().endsWith('.xlsx')) {
    message.error('仅支持 .xlsx 文件');
    return false;
  }
  excelFile.value = file;
  return false;
}

function normalizeExcelIdentifier(value: string, fallback: string) {
  const normalized = value
    .trim()
    .toLowerCase()
    .replace(/[^a-z0-9_]+/g, '_')
    .replace(/^_+|_+$/g, '')
    .slice(0, 63)
    .replace(/_+$/g, '');
  return normalized || fallback;
}

function buildExcelTargetTable(prefix: string, sheetName: string, sheetCount: number) {
  const target = normalizeExcelIdentifier(prefix, '');
  if (!target) return normalizeExcelIdentifier(sheetName, 'excel_table');
  if (sheetCount <= 1) return target;
  const normalizedSheet = normalizeExcelIdentifier(sheetName, 'sheet');
  if (target === normalizedSheet || target.endsWith(`_${normalizedSheet}`)) {
    return target;
  }
  return `${target}_${normalizedSheet}`.slice(0, 63).replace(/_+$/g, '');
}

async function submitExcelImport() {
  if (!excelFile.value) {
    message.warning('请先选择 .xlsx 文件');
    return;
  }
  if (!excelForm.targetDatabase.trim() || !excelForm.targetTable.trim()) {
    message.warning('请填写目标 Database 与表名');
    return;
  }
  excelUploading.value = true;
  excelRows.value = [];
  excelMessage.value = null;
  try {
    const upload = await api.uploadExcelSource(excelFile.value);
    const rows: typeof excelRows.value = [];
    for (const table of upload.tables) {
      const targetTable = buildExcelTargetTable(
        excelForm.targetTable,
        table.tableName,
        upload.tables.length,
      );
      const sourceBase = upload.source.name.replace(/\s*Excel$/i, '');
      const jobName = `excel_${normalizeExcelIdentifier(sourceBase, 'excel')}_${normalizeExcelIdentifier(table.tableName || targetTable, 'sheet')}_sync`.slice(0, 120);
      try {
        const job = await api.createJob({
          incremental: { conditions: [], enabled: false },
          jobType: 'sql_sync',
          name: jobName,
          resources: {
            jobManagerCpu: '',
            jobManagerMemory: '1024m',
            parallelism: 1,
            taskManagerCpu: '',
            taskManagerMemory: '1024m',
            taskManagerReplicas: 1,
          },
          schedule: { cron: '', enabled: false },
          sourceCatalog: '',
          sourceDatabase: table.databaseName,
          sourceId: upload.source.id,
          sourceTable: table.tableName,
          sourceTableId: table.id,
          sqlMode: 'template',
          syncMode: excelForm.mode === 'append' ? 'incremental' : 'overwrite',
          targetCatalog: excelForm.targetCatalog.trim() || 'lakehouse',
          targetDatabase: excelForm.targetDatabase.trim(),
          targetSourceId: '__lakehouse__',
          targetTable,
        });
        await api.releaseJob(job.id);
        rows.push({
          jobName,
          key: `${table.id}-${targetTable}`,
          sheetName: table.tableName,
          status: 'released',
          targetTable,
        });
      } catch (cause) {
        rows.push({
          error: cause instanceof Error ? cause.message : '任务创建或发布失败',
          jobName,
          key: `${table.id}-${targetTable}`,
          sheetName: table.tableName,
          status: 'failed',
          targetTable,
        });
      }
    }
    excelRows.value = rows;
    const released = rows.filter((row) => row.status === 'released').length;
    const failed = rows.length - released;
    excelMessage.value = {
      text: failed > 0
        ? `完成 ${released} 个 Sheet，失败 ${failed} 个，请查看下方结果。`
        : `Excel 入湖完成，${released} 个 Sheet 已生成并发布任务。`,
      type: failed > 0 ? 'error' : 'success',
    };
    await loadSources();
  } catch (cause) {
    excelMessage.value = {
      text: cause instanceof Error ? cause.message : 'Excel 入湖失败',
      type: 'error',
    };
  } finally {
    excelUploading.value = false;
  }
}

async function openEdit(source: LakehouseSource) {
  try {
    const detail = await api.getSource(source.id);
    editingSourceId.value = source.id;
    const detailType = detail.type as LakehouseSourceType;
    const defaultPort = detailType === 'postgresql' ? 5432 : detailType === 'clickhouse' ? 8123 : detailType === 'kafka' ? 9092 : detailType === 'mongodb' ? 0 : detailType === 'doris' ? 9030 : 3306;
    Object.assign(sourceForm, { name: detail.name, type: detailType, streamLoadHttpPort: detail.streamLoadHttpPort, protocol: detailType === 'clickhouse' ? (detail.protocol || 'http') : detail.protocol, host: detail.host ?? '', port: detail.port ?? defaultPort, databaseName: detail.databaseName ?? (detailType === 'kafka' ? 'kafka' : ''), username: detail.username ?? '', password: '', connectionUri: '', connectionOptions: detail.connectionOptions ?? '', brokers: detail.brokers ?? detail.host ?? '', topic: detail.topic ?? '', consumerGroup: detail.consumerGroup ?? '', securityProtocol: (detail.securityProtocol ?? 'PLAINTEXT') as KafkaSecurityProtocol });
    editorOpen.value = true;
  } catch (cause) {
    message.error(cause instanceof Error ? cause.message : '数据源详情加载失败');
  }
}

function closeEditor() {
  editorOpen.value = false;
  editingSourceId.value = null;
  resetForm();
}

function validateForm() {
  if (!sourceForm.name.trim()) return '请填写数据源名称';
  if (sourceForm.type === 'kafka') {
    if (!sourceForm.brokers?.trim() || !sourceForm.topic?.trim() || !sourceForm.consumerGroup?.trim()) return '请填写 Kafka Brokers、Topic 和 Consumer Group';
    if (!sourceForm.securityProtocol) return '请选择 Kafka 安全协议';
    return '';
  }
  if (!sourceForm.databaseName.trim()) return '请填写数据源名称和默认数据库';
  if (sourceForm.type === 'mongodb') {
    if (!editingSourceId.value && !sourceForm.connectionUri?.trim()) return '请输入 MongoDB URI';
    return '';
  }
  if (!sourceForm.host.trim() || !sourceForm.port || !sourceForm.username.trim()) return '请填写主机、端口和用户名';
  if (sourceForm.type === 'doris') {
    if (!sourceForm.streamLoadHttpPort) sourceForm.streamLoadHttpPort = 8030;
    if (sourceForm.streamLoadHttpPort < 1 || sourceForm.streamLoadHttpPort > 65535) return '请填写正确的 Doris FE HTTP 端口';
  }
  if (!editingSourceId.value && !sourceForm.password.trim()) return '请输入数据库密码';
  if (sourceForm.type === 'clickhouse' && !sourceForm.protocol) return '请选择 ClickHouse 协议';
  return '';
}

async function submitSource() {
  const validationError = validateForm();
  if (validationError) return message.error(validationError);
  saving.value = true;
  const editing = Boolean(editingSourceId.value);
  try {
    const kafkaBroker = sourceForm.brokers?.split(',')[0]?.trim() ?? '';
    const kafkaPortSeparator = kafkaBroker.lastIndexOf(':');
    const kafkaPortCandidate = kafkaPortSeparator > 0 ? Number(kafkaBroker.slice(kafkaPortSeparator + 1)) : Number.NaN;
    const kafkaHost = kafkaPortSeparator > 0 && Number.isFinite(kafkaPortCandidate) ? kafkaBroker.slice(0, kafkaPortSeparator).replace(/^\[|\]$/g, '') : kafkaBroker;
    const payload: CreateSourcePayload | UpdateSourcePayload = { ...sourceForm, name: sourceForm.name.trim(), host: sourceForm.type === 'kafka' ? kafkaHost : sourceForm.host.trim(), port: sourceForm.type === 'kafka' ? (Number.isFinite(kafkaPortCandidate) && kafkaPortCandidate > 0 ? kafkaPortCandidate : 9092) : sourceForm.port, databaseName: sourceForm.type === 'kafka' ? (sourceForm.databaseName.trim() || 'kafka') : sourceForm.databaseName.trim(), username: sourceForm.username.trim(), password: sourceForm.password.trim(), streamLoadHttpPort: sourceForm.type === 'doris' ? sourceForm.streamLoadHttpPort : undefined, connectionUri: sourceForm.connectionUri?.trim(), connectionOptions: sourceForm.connectionOptions?.trim(), brokers: sourceForm.brokers?.trim(), topic: sourceForm.topic?.trim(), consumerGroup: sourceForm.consumerGroup?.trim(), securityProtocol: sourceForm.securityProtocol };
    const source = editing ? await api.updateSource(editingSourceId.value!, payload) : await api.createSource(payload as CreateSourcePayload);
    message.success(editing ? `数据源已更新：${source.name}` : '数据源已创建');
    closeEditor();
    await loadSources();
    if (!editing) openTables(source);
  } catch (cause) {
    message.error(cause instanceof Error ? cause.message : '保存数据源失败');
  } finally {
    saving.value = false;
  }
}

async function testSource(source: LakehouseSource) {
  try {
    const result = await api.testSource(source.id);
    message.success(`连接测试成功：${result.name}`);
    await loadSources();
  } catch (cause) {
    message.error(cause instanceof Error ? cause.message : '连接测试失败');
  }
}

function closeTables() {
  tablesOpen.value = false;
  activeSource.value = null;
}

function openTables(source: LakehouseSource) {
  activeSource.value = source;
  tablesOpen.value = true;
  tablePage.value = 1;
  tablePageSize.value = 20;
  tableQuery.value = '';
  tableDatabase.value = undefined;
  void loadTables();
}

async function loadTables() {
  if (!activeSource.value) return;
  tablesLoading.value = true;
  try {
    const result = await api.getSourceTables(activeSource.value.id, tablePage.value, tablePageSize.value, { query: tableQuery.value, database: tableDatabase.value });
    tables.value = result.items ?? [];
    tableTotal.value = Number(result.total ?? 0);
    tablePage.value = Number(result.page ?? tablePage.value);
    tablePageSize.value = Number(result.pageSize ?? tablePageSize.value);
    databaseNames.value = result.databaseNames ?? [];
  } catch (cause) {
    message.error(cause instanceof Error ? cause.message : '源表加载失败');
  } finally {
    tablesLoading.value = false;
  }
}

async function discoverTables() {
  if (!activeSource.value) return;
  discoveryLoading.value = true;
  try {
    const result = await api.discoverSource(activeSource.value.id, tableDatabase.value ? [tableDatabase.value] : undefined);
    message.success(`探测完成，发现 ${result.discoveredCount} 张表`);
    tablePage.value = 1;
    await loadTables();
  } catch (cause) {
    message.error(cause instanceof Error ? cause.message : '探表失败');
  } finally {
    discoveryLoading.value = false;
  }
}

function confirmDelete(source: LakehouseSource) {
  Modal.confirm({ title: '删除数据源', content: `确认删除数据源“${source.name}”吗？如果仍被同步任务引用，后端会拒绝删除。`, okText: '确认删除', okButtonProps: { danger: true }, cancelText: '取消', async onOk() {
    try {
      await api.deleteSource(source.id);
      message.success(`数据源已删除：${source.name}`);
      if (activeSource.value?.id === source.id) closeTables();
      await loadSources();
    } catch (cause) {
      message.error(cause instanceof Error ? cause.message : '删除数据源失败');
    }
  } });
}

watch(() => sourceForm.type, (type) => {
  if (type === 'mongodb') {
    sourceForm.protocol = 'mongodb'; sourceForm.host = ''; sourceForm.port = 0; sourceForm.username = '';
  } else if (type === 'clickhouse') {
    sourceForm.protocol = ['http', 'https', 'native'].includes(sourceForm.protocol ?? '') ? sourceForm.protocol : 'http';
    if ([0, 3306, 5432, 8123, 8443, 9000, 9440].includes(sourceForm.port)) sourceForm.port = clickHouseDefaultPort(sourceForm.protocol);
  } else if (type === 'doris') {
    sourceForm.protocol = undefined; sourceForm.streamLoadHttpPort = sourceForm.streamLoadHttpPort || 8030; if ([0, 3306, 5432, 8123, 8443, 9000, 9440, 9092].includes(sourceForm.port)) sourceForm.port = 9030;
  } else if (type === 'postgresql') {
    sourceForm.protocol = undefined; if ([0, 3306, 8123, 9030].includes(sourceForm.port)) sourceForm.port = 5432;
  } else if (type === 'kafka') {
    sourceForm.protocol = undefined; sourceForm.host = ''; sourceForm.port = 9092; sourceForm.databaseName = sourceForm.databaseName || 'kafka'; sourceForm.securityProtocol = sourceForm.securityProtocol || 'PLAINTEXT';
  } else {
    sourceForm.protocol = undefined; if (sourceForm.port === 0 || sourceForm.port === 8123) sourceForm.port = 3306;
  }
});

function clickHouseDefaultPort(protocol?: string) {
  if (protocol === 'https') return 8443;
  if (protocol === 'native') return 9000;
  return 8123;
}

watch(() => sourceForm.protocol, (protocol, previousProtocol) => {
  if (sourceForm.type !== 'clickhouse' || protocol === previousProtocol) return;
  if ([0, 3306, 5432, 8123, 8443, 9000, 9440].includes(sourceForm.port)) sourceForm.port = clickHouseDefaultPort(protocol);
});

onMounted(loadSources);
</script>

<template>
  <Page title="数据源">
    <Card :bordered="false">
      <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
        <div class="flex items-center gap-2">
          <span class="font-medium">数据源列表</span>
          <Tag color="blue">{{ sources.length }} 个数据源</Tag>
        </div>
        <Space>
          <Button :loading="loading" @click="loadSources">刷新</Button>
          <Button @click="openExcelImport"><template #icon><CloudUploadOutlined /></template>Excel 入湖</Button>
          <Button type="primary" @click="openCreate">新增数据源</Button>
        </Space>
      </div>
      <a-alert v-if="error" :message="error" class="mb-4" show-icon type="error" />
      <a-table :columns="sourceColumns" :data-source="sources" :loading="loading" :pagination="false" :scroll="{ x: 1140 }" row-key="id">
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'name'"><div class="font-medium">{{ record.name }}</div><div class="text-xs text-muted-foreground">{{ record.id }}</div></template>
          <template v-else-if="column.key === 'type'"><Tag color="blue">{{ sourceTypeLabel[record.type] ?? record.type }}</Tag></template>
          <template v-else-if="column.key === 'connection'">
            <div class="font-mono text-xs">{{ record.type === 'kafka' ? (record.brokers || record.host || '-') : (record.host ? `${record.host}:${record.port ?? '-'}` : record.protocol ?? '-') }}</div>
            <div class="mt-1 text-xs text-muted-foreground">
              {{ record.type === 'kafka' ? `Topic ${record.topic || '-'} · Group ${record.consumerGroup || '-'}` : `默认库 ${record.databaseName || '-'}` }}
              <span v-if="record.type !== 'kafka' && record.databases?.length"> · 已探测 {{ record.databases.length }} 个库</span>
            </div>
          </template>
          <template v-else-if="column.key === 'status'">
            <Tag :color="sourceColor(record)">{{ sourceStatusLabel(record.status) }}</Tag>
            <div class="mt-1 text-xs text-muted-foreground">{{ record.lastTestedAt ? formatDate(record.lastTestedAt) : '未测试' }}</div>
          </template>
          <template v-else-if="column.key === 'actions'"><Space :size="0"><a-button type="link" @click="openEdit(record)">编辑</a-button><a-button type="link" @click="testSource(record)">测试</a-button><a-button type="link" @click="openTables(record)">探表</a-button><a-button danger type="link" @click="confirmDelete(record)">删除</a-button></Space></template>
        </template>
      </a-table>
    </Card>

    <a-modal :confirm-loading="saving" :open="editorOpen" :title="editorTitle" width="720px" @cancel="closeEditor" @ok="submitSource">
      <a-form layout="vertical"><div class="grid grid-cols-1 gap-3 md:grid-cols-2">
        <a-form-item label="数据源名称" required><a-input v-model:value="sourceForm.name" placeholder="orders-mysql" /></a-form-item>
        <a-form-item label="类型" required><a-select v-model:value="sourceForm.type"><a-select-option value="mysql">MySQL</a-select-option><a-select-option value="postgresql">PostgreSQL</a-select-option><a-select-option value="clickhouse">ClickHouse</a-select-option><a-select-option value="kafka">Kafka</a-select-option><a-select-option value="mongodb">MongoDB</a-select-option><a-select-option value="doris">Doris</a-select-option></a-select></a-form-item>
        <a-form-item v-if="sourceForm.type === 'kafka'" class="md:col-span-2" label="Kafka Brokers" required><a-input v-model:value="sourceForm.brokers" placeholder="broker-1:9092,broker-2:9092" /></a-form-item>
        <a-form-item v-if="sourceForm.type === 'kafka'" label="Topic" required><a-input v-model:value="sourceForm.topic" placeholder="orders.events" /></a-form-item>
        <a-form-item v-if="sourceForm.type === 'kafka'" label="Consumer Group" required><a-input v-model:value="sourceForm.consumerGroup" placeholder="lakehouse-sync" /></a-form-item>
        <a-form-item v-if="sourceForm.type === 'kafka'" label="安全协议" required><a-select v-model:value="sourceForm.securityProtocol"><a-select-option value="PLAINTEXT">PLAINTEXT</a-select-option><a-select-option value="SSL">SSL</a-select-option><a-select-option value="SASL_PLAINTEXT">SASL_PLAINTEXT</a-select-option><a-select-option value="SASL_SSL">SASL_SSL</a-select-option></a-select></a-form-item>
        <a-form-item v-if="sourceForm.type === 'mongodb'" class="md:col-span-2" label="MongoDB URI" required><a-textarea v-model:value="sourceForm.connectionUri" :auto-size="{ minRows: 3, maxRows: 5 }" placeholder="mongodb://user:password@host:27017/admin" /></a-form-item>
        <a-form-item v-if="sourceForm.type === 'clickhouse'" label="协议" required><a-select v-model:value="sourceForm.protocol"><a-select-option value="http">HTTP（8123）</a-select-option><a-select-option value="https">HTTPS（8443）</a-select-option><a-select-option value="native">Native（9000/9440）</a-select-option></a-select></a-form-item>
        <a-form-item v-if="sourceForm.type !== 'mongodb' && sourceForm.type !== 'kafka'" label="主机" required><a-input v-model:value="sourceForm.host" placeholder="db.example.local" /></a-form-item>
        <a-form-item v-if="sourceForm.type !== 'mongodb' && sourceForm.type !== 'kafka'" label="端口" required><a-input-number v-model:value="sourceForm.port" :max="65535" :min="1" class="w-full" /></a-form-item>
        <a-form-item v-if="sourceForm.type === 'doris'" label="Stream Load HTTP 端口" required>
          <a-input-number v-model:value="sourceForm.streamLoadHttpPort" :max="65535" :min="1" class="w-full" placeholder="默认 8030" />
          <div class="mt-1 text-xs text-muted-foreground">FE HTTP 端口，用于 Doris Stream Load；与 MySQL 协议端口分开配置。</div>
        </a-form-item>
        <a-form-item v-if="sourceForm.type === 'doris'" class="md:col-span-2">
          <div class="text-xs text-muted-foreground">
            MySQL 协议端口默认 9030。Stream Load HTTP 端口按 FE 部署映射为 8030；也可填写 80 等固定映射端口。
          </div>
        </a-form-item>
        <a-form-item v-if="sourceForm.type !== 'kafka'" label="默认数据库" required><a-input v-model:value="sourceForm.databaseName" placeholder="orders" /></a-form-item>
        <a-form-item v-if="sourceForm.type !== 'mongodb' && sourceForm.type !== 'kafka'" label="用户名" required><a-input v-model:value="sourceForm.username" placeholder="readonly" /></a-form-item>
        <a-form-item v-if="sourceForm.type !== 'mongodb' && sourceForm.type !== 'kafka'" label="密码" :required="!editingSourceId"><a-input-password v-model:value="sourceForm.password" :placeholder="editingSourceId ? '留空则保持不变' : '请输入密码'" /></a-form-item>
        <a-form-item v-if="sourceForm.type === 'kafka'" label="SASL 用户名"><a-input v-model:value="sourceForm.username" placeholder="仅 SASL 协议需要" /></a-form-item>
        <a-form-item v-if="sourceForm.type === 'kafka'" label="SASL 密码"><a-input-password v-model:value="sourceForm.password" placeholder="仅 SASL 协议需要" /></a-form-item>
        <a-form-item v-if="sourceForm.type === 'mysql' || sourceForm.type === 'postgresql' || sourceForm.type === 'clickhouse' || sourceForm.type === 'kafka' || sourceForm.type === 'doris'" class="md:col-span-2" label="连接参数"><a-textarea v-model:value="sourceForm.connectionOptions" :auto-size="{ minRows: 2, maxRows: 4 }" :placeholder="sourceForm.type === 'postgresql' ? 'sslmode=require\nconnect_timeout=10' : sourceForm.type === 'mysql' ? 'charset=utf8mb4\nparseTime=true' : sourceForm.type === 'kafka' ? 'sasl.mechanism=SCRAM-SHA-512\nauto.offset.reset=earliest' : 'connection_timeout=60000'" /></a-form-item>
      </div></a-form>
    </a-modal>

    <a-drawer :open="tablesOpen" :title="`${activeSource?.name ?? '数据源'} · 源表`" width="760px" @close="closeTables">
      <div class="mb-4 flex flex-wrap items-center justify-between gap-3"><Space wrap><a-input-search v-model:value="tableQuery" allow-clear placeholder="搜索库名 / 表名" style="width: 220px" @search="() => { tablePage = 1; loadTables(); }" /><a-select v-model:value="tableDatabase" allow-clear placeholder="数据库" style="width: 150px" @change="() => { tablePage = 1; loadTables(); }"><a-select-option v-for="database in databaseNames" :key="database" :value="database">{{ database }}</a-select-option></a-select></Space><Button :loading="discoveryLoading" type="primary" @click="discoverTables">重新探表</Button></div>
      <a-table :columns="tableColumns" :data-source="tables" :loading="tablesLoading" :pagination="{ current: tablePage, pageSize: tablePageSize, total: tableTotal, showSizeChanger: true }" :scroll="{ x: 760 }" row-key="id" @change="(pagination: { current?: number; pageSize?: number }) => { tablePage = pagination.current ?? 1; tablePageSize = pagination.pageSize ?? 20; loadTables(); }" />
    </a-drawer>

    <a-modal
      :confirm-loading="excelUploading"
      :footer="null"
      :open="excelOpen"
      :width="760"
      destroy-on-close
      title="Excel 入湖"
      @cancel="closeExcelImport"
    >
      <a-form layout="vertical">
        <div class="grid grid-cols-1 gap-3 md:grid-cols-2">
          <a-form-item class="md:col-span-2" label="Excel 文件" required>
            <Upload
              :before-upload="selectExcelFile"
              :max-count="1"
              accept=".xlsx"
              :show-upload-list="false"
            >
              <Button :disabled="excelUploading">
                <template #icon><CloudUploadOutlined /></template>
                选择 .xlsx 文件
              </Button>
            </Upload>
            <div v-if="excelFile" class="mt-2 text-sm">
              已选择：<span class="font-medium">{{ excelFile.name }}</span>
              <a-button
                class="ml-2"
                danger
                size="small"
                type="link"
                :disabled="excelUploading"
                @click="excelFile = null"
              >
                移除
              </a-button>
            </div>
            <div v-else class="mt-2 text-xs text-muted-foreground">仅支持 .xlsx 文件</div>
          </a-form-item>
          <a-form-item label="Catalog" required>
            <a-input v-model:value="excelForm.targetCatalog" :disabled="excelUploading" placeholder="lakehouse" />
          </a-form-item>
          <a-form-item label="Database" required>
            <a-input v-model:value="excelForm.targetDatabase" :disabled="excelUploading" placeholder="ods" />
          </a-form-item>
          <a-form-item label="表 / 表前缀" required>
            <a-input v-model:value="excelForm.targetTable" :disabled="excelUploading" placeholder="ods_excel_table；多 Sheet 时作为前缀" />
          </a-form-item>
          <a-form-item label="模式" required>
            <a-select v-model:value="excelForm.mode" :disabled="excelUploading">
              <a-select-option value="overwrite">覆盖</a-select-option>
              <a-select-option value="append">追加</a-select-option>
            </a-select>
          </a-form-item>
        </div>

        <a-alert
          v-if="excelMessage"
          class="mb-3"
          :message="excelMessage.text"
          show-icon
          :type="excelMessage.type"
        />

        <a-table
          v-if="excelRows.length"
          :columns="[
            { title: 'Sheet', dataIndex: 'sheetName', key: 'sheetName', width: 150 },
            { title: '目标表', dataIndex: 'targetTable', key: 'targetTable', width: 180 },
            { title: '任务', dataIndex: 'jobName', key: 'jobName' },
            { title: '状态', key: 'status', width: 90 },
            { title: '错误', key: 'error', width: 180 },
          ]"
          :data-source="excelRows"
          :pagination="false"
          :scroll="{ x: 720 }"
          row-key="key"
          size="small"
        >
          <template #bodyCell="{ column, record }">
            <template v-if="column.key === 'status'">
              <Tag :color="record.status === 'released' ? 'green' : 'red'">
                {{ record.status === 'released' ? '已发布' : '失败' }}
              </Tag>
            </template>
            <template v-else-if="column.key === 'error'">
              <span class="text-xs text-red-500">{{ record.error || '-' }}</span>
            </template>
          </template>
        </a-table>

        <div class="mt-4 flex justify-end gap-2">
          <Button :disabled="excelUploading" @click="closeExcelImport">
            {{ excelRows.length ? '关闭' : '取消' }}
          </Button>
          <Button
            v-if="!excelRows.length"
            type="primary"
            :loading="excelUploading"
            @click="submitExcelImport"
          >
            开始入湖
          </Button>
          <Button v-else type="primary" @click="closeExcelImport">完成</Button>
        </div>
      </a-form>
    </a-modal>
  </Page>
</template>
