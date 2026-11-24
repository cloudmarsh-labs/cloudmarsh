<script lang="ts" setup>
import { nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';

import { closeBrackets, closeBracketsKeymap } from '@codemirror/autocomplete';
import {
  defaultKeymap,
  history,
  historyKeymap,
  indentWithTab,
} from '@codemirror/commands';
import { sql } from '@codemirror/lang-sql';
import { bracketMatching, indentOnInput } from '@codemirror/language';
import { EditorState } from '@codemirror/state';
import { oneDark } from '@codemirror/theme-one-dark';
import {
  drawSelection,
  EditorView,
  highlightActiveLine,
  keymap,
  lineNumbers,
} from '@codemirror/view';
import { usePreferences } from '@vben/preferences';

const props = withDefaults(
  defineProps<{
    height?: string;
    mode?: 'sql' | 'text';
    modelValue: string;
    readonly?: boolean;
  }>(),
  {
    height: '420px',
    mode: 'sql',
    readonly: false,
  },
);

const emit = defineEmits<{
  'update:modelValue': [value: string];
}>();

const { isDark } = usePreferences();

const host = ref<HTMLDivElement>();
let view: EditorView | undefined;
let syncing = false;

function createEditor() {
  if (!host.value) return;
  const theme = EditorView.theme(
    {
      '&': {
        backgroundColor: isDark.value ? '#282c34' : 'hsl(var(--background))',
        color: isDark.value ? '#abb2bf' : 'hsl(var(--foreground))',
        fontSize: '13px',
        height: props.height,
      },
      '.cm-content': {
        caretColor: isDark.value ? '#528bff' : 'hsl(var(--primary))',
        fontFamily: 'SFMono-Regular, Consolas, monospace',
      },
      '.cm-cursor, .cm-dropCursor': {
        borderLeftColor: isDark.value ? '#528bff' : 'hsl(var(--primary))',
      },
      '.cm-gutters': {
        backgroundColor: isDark.value ? '#282c34' : 'hsl(var(--background))',
        borderRightColor: 'hsl(var(--border))',
        color: isDark.value ? '#636d83' : 'hsl(var(--muted-foreground))',
      },
      '.cm-activeLine, .cm-activeLineGutter': {
        backgroundColor: isDark.value
          ? 'rgba(255,255,255,0.04)'
          : 'hsl(var(--muted) / 0.55)',
      },
      '.cm-scroller': { overflow: 'auto' },
    },
    { dark: isDark.value },
  );
  view = new EditorView({
    parent: host.value,
    state: EditorState.create({
      doc: props.modelValue,
      extensions: [
        lineNumbers(),
        highlightActiveLine(),
        history(),
        indentOnInput(),
        bracketMatching(),
        closeBrackets(),
        drawSelection(),
        EditorView.lineWrapping,
        props.mode === 'sql' ? sql() : [],
        EditorView.updateListener.of((update) => {
          if (update.docChanged && !syncing) {
            emit('update:modelValue', update.state.doc.toString());
          }
        }),
        keymap.of([
          indentWithTab,
          ...closeBracketsKeymap,
          ...historyKeymap,
          ...defaultKeymap,
        ]),
        EditorView.editable.of(!props.readonly),
        ...(isDark.value ? [oneDark] : []),
        theme,
      ],
    }),
  });
}

watch(
  () => props.modelValue,
  (value) => {
    if (!view) return;
    if (value === view.state.doc.toString()) return;
    syncing = true;
    view.dispatch({
      changes: { from: 0, insert: value, to: view.state.doc.length },
    });
    syncing = false;
  },
);

watch(isDark, async () => {
  view?.destroy();
  view = undefined;
  await nextTick();
  createEditor();
});

onMounted(createEditor);
onBeforeUnmount(() => view?.destroy());
</script>

<template>
  <div
    ref="host"
    class="overflow-hidden rounded-lg border border-border bg-background"
  ></div>
</template>
