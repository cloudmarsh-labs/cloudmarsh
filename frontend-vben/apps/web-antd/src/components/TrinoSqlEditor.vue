<script lang="ts" setup>
import { nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';

import editorWorker from 'monaco-editor/esm/vs/editor/editor.worker?worker';
import trinoWorker from 'monaco-sql-languages/esm/languages/trino/trino.worker?worker';
import * as monaco from 'monaco-editor/esm/vs/editor/editor.api';
import {
  LanguageIdEnum,
  setupLanguageFeatures,
} from 'monaco-sql-languages';
import 'monaco-sql-languages/esm/languages/trino/trino.contribution';
import { usePreferences } from '@vben/preferences';

export interface TrinoSqlColumn {
  name: string;
  type?: string;
}

export interface TrinoSqlSchemaItem {
  catalog: string;
  database: string;
  table: string;
  columns?: TrinoSqlColumn[];
}

const props = withDefaults(
  defineProps<{
    height?: string;
    modelValue: string;
    readonly?: boolean;
    schema?: TrinoSqlSchemaItem[];
  }>(),
  {
    height: '280px',
    readonly: false,
    schema: () => [],
  },
);

const emit = defineEmits<{
  'update:modelValue': [value: string];
  execute: [];
  'selection-change': [hasSelection: boolean];
}>();

const { isDark } = usePreferences();
const host = ref<HTMLDivElement>();
let editor: monaco.editor.IStandaloneCodeEditor | undefined;
let model: monaco.editor.ITextModel | undefined;
let schemaProvider: monaco.IDisposable | undefined;
let themeObserver: MutationObserver | undefined;
let syncing = false;
let trinoFeaturesConfigured = false;

const globalWithMonaco = globalThis as typeof globalThis & {
  MonacoEnvironment?: {
    getWorker: (_moduleId: string, label: string) => Worker;
  };
};

function configureWorker() {
  if (globalWithMonaco.MonacoEnvironment) return;
  globalWithMonaco.MonacoEnvironment = {
    getWorker: (_moduleId, label) => {
      if (label === LanguageIdEnum.TRINO) return new trinoWorker();
      return new editorWorker();
    },
  };
}

function completionKind(kind: monaco.languages.CompletionItemKind) {
  return kind;
}

function completionItem(
  label: string,
  kind: monaco.languages.CompletionItemKind,
  range: monaco.IRange,
  detail: string,
  insertText = label,
): monaco.languages.CompletionItem {
  return {
    label,
    kind: completionKind(kind),
    insertText,
    range,
    detail,
    sortText: `0_${label}`,
  };
}

function unique(values: string[]) {
  return [...new Set(values.filter(Boolean))];
}

function setupTrinoFeatures() {
  if (trinoFeaturesConfigured) return;
  setupLanguageFeatures(LanguageIdEnum.TRINO, {
    completionItems: {
      enable: true,
      triggerCharacters: ['.', ' ', '\n'],
      continuousCompletion: true,
    },
    diagnostics: true,
  });
  trinoFeaturesConfigured = true;
}

function schemaCompletionItems(
  currentModel: monaco.editor.IReadOnlyModel,
  position: monaco.Position,
): monaco.languages.CompletionItem[] {
  if (currentModel.isDisposed()) return [];
  const word = currentModel.getWordUntilPosition(position);
  const range: monaco.IRange = {
    startLineNumber: position.lineNumber,
    endLineNumber: position.lineNumber,
    startColumn: word.startColumn,
    endColumn: word.endColumn,
  };
  const before = currentModel.getValueInRange({
    startLineNumber: 1,
    startColumn: 1,
    endLineNumber: position.lineNumber,
    endColumn: position.column,
  });
  const qualified = before.match(/([A-Za-z_][\w$]*(?:\.[A-Za-z_][\w$]*)*\.?)$/)?.[1] ?? '';
  const qualifierParts = qualified.split('.').filter(Boolean);
  const currentWord = word.word.toLowerCase();
  const schema = props.schema;

  const items: monaco.languages.CompletionItem[] = [];
  const add = (values: string[], kind: monaco.languages.CompletionItemKind, detail: string) => {
    for (const value of unique(values)) {
      if (!currentWord || value.toLowerCase().startsWith(currentWord)) {
        items.push(completionItem(value, kind, range, detail));
      }
    }
  };

  const tableContext = /\b(from|join|into|update|table)\s+[\w.`"]*$/i.test(before);
  const columnContext = /\b(select|where|and|or|on|group\s+by|order\s+by)\s+[\w.`"]*$/i.test(before);

  if (tableContext && qualifierParts.length >= 2) {
    const [catalog, database] = qualifierParts.slice(-2);
    const tables = schema
      .filter((item) => item.catalog === catalog && item.database === database)
      .map((item) => item.table);
    add(tables, monaco.languages.CompletionItemKind.Struct, 'Trino 表');
  } else if (tableContext && qualifierParts.length === 1) {
    const qualifier = qualifierParts[0];
    const databases = schema.filter((item) => item.catalog === qualifier).map((item) => item.database);
    add(databases, monaco.languages.CompletionItemKind.Module, 'Trino 数据库');
  } else if (qualifierParts.length === 1) {
    const qualifier = qualifierParts[0];
    const columns = schema
      .filter((item) => item.table === qualifier)
      .flatMap((item) => item.columns ?? [])
      .map((column) => column.name);
    add(columns, monaco.languages.CompletionItemKind.Field, 'Trino 字段');
  } else if (tableContext) {
    add(schema.map((item) => `${item.catalog}.${item.database}.${item.table}`), monaco.languages.CompletionItemKind.Struct, 'Trino 表');
  } else if (columnContext) {
    add(schema.flatMap((item) => item.columns ?? []).map((column) => column.name), monaco.languages.CompletionItemKind.Field, 'Trino 字段');
  } else {
    add(unique(schema.map((item) => item.catalog)), monaco.languages.CompletionItemKind.Module, 'Trino Catalog');
    add(unique(schema.map((item) => item.database)), monaco.languages.CompletionItemKind.Module, 'Trino 数据库');
    add(schema.map((item) => `${item.catalog}.${item.database}.${item.table}`), monaco.languages.CompletionItemKind.Struct, 'Trino 表');
  }

  return items;
}

function registerSchemaProvider() {
  schemaProvider?.dispose();
  schemaProvider = monaco.languages.registerCompletionItemProvider(LanguageIdEnum.TRINO, {
    triggerCharacters: ['.', ' ', '\n'],
    provideCompletionItems(currentModel: monaco.editor.ITextModel, position: monaco.Position) {
      const suggestions = schemaCompletionItems(currentModel, position);
      return { suggestions };
    },
  });
}

function hslToHex(hue: number, saturation: number, lightness: number) {
  const s = saturation / 100;
  const l = lightness / 100;
  const chroma = (1 - Math.abs(2 * l - 1)) * s;
  const segment = ((hue % 360) + 360) % 360 / 60;
  const secondary = chroma * (1 - Math.abs((segment % 2) - 1));
  const match = segment < 1
    ? [chroma, secondary, 0]
    : segment < 2
      ? [secondary, chroma, 0]
      : segment < 3
        ? [0, chroma, secondary]
        : segment < 4
          ? [0, secondary, chroma]
          : segment < 5
            ? [secondary, 0, chroma]
            : [chroma, 0, secondary];
  const offset = l - (chroma / 2);
  return `#${match.map((channel) => Math.round((channel + offset) * 255).toString(16).padStart(2, '0')).join('')}`;
}

function cssColor(variable: string, fallback: string) {
  const value = getComputedStyle(document.documentElement)
    .getPropertyValue(variable)
    .trim();
  if (!value) return fallback;
  if (value.startsWith('#')) return value;
  const match = value.match(/(-?[\d.]+)\s+([\d.]+)%\s+([\d.]+)%/);
  return match ? hslToHex(Number(match[1]), Number(match[2]), Number(match[3])) : fallback;
}

function cssColorWithAlpha(variable: string, alpha: number, fallback: string) {
  const color = cssColor(variable, fallback);
  if (!color.startsWith('#') || color.length !== 7) return color;
  return `${color}${Math.round(alpha * 255).toString(16).padStart(2, '0')}`;
}

function applyTheme() {
  const themeName = isDark.value ? 'lakehouse-trino-dark' : 'lakehouse-trino-light';
  monaco.editor.defineTheme(themeName, {
    base: isDark.value ? 'vs-dark' : 'vs',
    inherit: true,
    rules: [],
    colors: {
      'editor.background': cssColor('--background', isDark.value ? '#0f172a' : '#ffffff'),
      'editor.foreground': cssColor('--foreground', isDark.value ? '#e5e7eb' : '#111827'),
      'editorCursor.foreground': cssColor('--primary', '#1677ff'),
      'editor.selectionBackground': cssColorWithAlpha('--primary', 0.22, '#1677ff38'),
      'editor.lineHighlightBackground': cssColorWithAlpha('--muted', 0.55, '#0000000a'),
      'editorLineNumber.foreground': cssColor('--muted-foreground', '#94a3b8'),
      'editorLineNumber.activeForeground': cssColor('--primary', '#1677ff'),
      'editorWidget.background': cssColor('--popover', isDark.value ? '#1f2937' : '#ffffff'),
      'editorWidget.foreground': cssColor('--popover-foreground', isDark.value ? '#f8fafc' : '#111827'),
      'editorSuggestWidget.background': cssColor('--popover', isDark.value ? '#1f2937' : '#ffffff'),
      'editorSuggestWidget.foreground': cssColor('--popover-foreground', isDark.value ? '#f8fafc' : '#111827'),
      'editorSuggestWidget.selectedBackground': cssColorWithAlpha('--primary', 0.16, '#1677ff29'),
      'editorSuggestWidget.border': cssColor('--border', isDark.value ? '#334155' : '#e2e8f0'),
    },
  });
  monaco.editor.setTheme(themeName);
}

function observeTheme() {
  themeObserver?.disconnect();
  themeObserver = new MutationObserver(applyTheme);
  themeObserver.observe(document.documentElement, {
    attributes: true,
    attributeFilter: ['class', 'data-theme', 'style'],
  });
}

function createEditor() {
  if (!host.value) return;
  configureWorker();
  setupTrinoFeatures();
  registerSchemaProvider();
  model = monaco.editor.createModel(props.modelValue, LanguageIdEnum.TRINO);
  editor = monaco.editor.create(host.value, {
    model,
    automaticLayout: true,
    minimap: { enabled: false },
    lineNumbers: 'on',
    wordWrap: 'on',
    readOnly: props.readonly,
    suggest: {
      snippetsPreventQuickSuggestions: false,
      showMethods: true,
      showFunctions: true,
      showFields: true,
      showVariables: true,
    },
    padding: { top: 12, bottom: 12 },
    scrollBeyondLastLine: false,
    roundedSelection: true,
  });
  editor.onDidChangeModelContent(() => {
    if (!syncing) emit('update:modelValue', model?.getValue() ?? '');
  });
  editor.onDidChangeCursorSelection((event) => {
    emit('selection-change', !event.selection.isEmpty());
  });
  editor.addAction({
    id: 'trino-run-query',
    label: '运行 SQL',
    keybindings: [monaco.KeyMod.CtrlCmd | monaco.KeyCode.Enter],
    run: () => emit('execute'),
  });
  applyTheme();
  observeTheme();
}

function getExecutionText() {
  if (!editor || !model) return props.modelValue;
  const selection = editor.getSelection();
  if (selection && !selection.isEmpty()) {
    return model.getValueInRange(selection);
  }
  return model.getValue();
}

function hasSelection() {
  const selection = editor?.getSelection();
  return Boolean(selection && !selection.isEmpty());
}

defineExpose({ getExecutionText, hasSelection });

function destroyEditor() {
  themeObserver?.disconnect();
  themeObserver = undefined;
  schemaProvider?.dispose();
  schemaProvider = undefined;
  editor?.dispose();
  editor = undefined;
  model?.dispose();
  model = undefined;
}

watch(
  () => props.modelValue,
  (value) => {
    if (!model || value === model.getValue()) return;
    syncing = true;
    model.setValue(value);
    syncing = false;
  },
);

watch(isDark, () => applyTheme());

onMounted(async () => {
  await nextTick();
  createEditor();
});

onBeforeUnmount(destroyEditor);
</script>

<template>
  <div
    ref="host"
    class="trino-sql-editor overflow-hidden rounded-lg border border-border bg-background"
    :style="{ height: props.height }"
  />
</template>
