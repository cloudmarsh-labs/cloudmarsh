<script lang="ts" setup>
import { onBeforeUnmount, onMounted, ref, watch } from 'vue';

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

const host = ref<HTMLDivElement>();
let view: EditorView | undefined;
let syncing = false;

function createEditor() {
  if (!host.value) return;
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
        oneDark,
        EditorView.theme(
          {
            '&': { fontSize: '13px', height: props.height },
            '.cm-content': { fontFamily: 'SFMono-Regular, Consolas, monospace' },
            '.cm-scroller': { overflow: 'auto' },
          },
          { dark: true },
        ),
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

onMounted(createEditor);
onBeforeUnmount(() => view?.destroy());
</script>

<template>
  <div
    ref="host"
    class="overflow-hidden rounded-lg border border-border bg-[#282c34]"
  ></div>
</template>
