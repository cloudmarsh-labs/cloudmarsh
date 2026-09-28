import { autocompletion, closeBrackets, closeBracketsKeymap, completionKeymap, completionStatus } from '@codemirror/autocomplete'
import { defaultKeymap, history, historyKeymap, indentWithTab } from '@codemirror/commands'
import { sql } from '@codemirror/lang-sql'
import { bracketMatching, foldGutter, foldKeymap, indentOnInput } from '@codemirror/language'
import { highlightSelectionMatches, search, searchKeymap } from '@codemirror/search'
import { EditorState } from '@codemirror/state'
import { oneDark } from '@codemirror/theme-one-dark'
import { EditorView, highlightActiveLine, highlightActiveLineGutter, keymap, lineNumbers } from '@codemirror/view'
import {
  FLINK_SQL_DIALECT,
  mergeFlinkSqlSchema,
  toFlinkSqlNamespace,
  type FlinkSqlSchemaTable
} from '../utils/flinkSqlLanguage'

export function useFlinkSqlEditor() {
  let view: EditorView | undefined
  let lastDoc = ''

  function mount(
    parent: HTMLElement,
    options: {
      doc: string
      schema?: FlinkSqlSchemaTable[]
      onSave?: () => void
    }
  ) {
    destroy()
    lastDoc = options.doc
    const tables = mergeFlinkSqlSchema(options.schema)
    view = new EditorView({
      parent,
      state: EditorState.create({
        doc: options.doc,
        extensions: [
          EditorView.updateListener.of((update) => {
            if (update.docChanged) {
              lastDoc = update.state.doc.toString()
            }
          }),
          lineNumbers(),
          highlightActiveLine(),
          highlightActiveLineGutter(),
          foldGutter(),
          history(),
          indentOnInput(),
          bracketMatching(),
          closeBrackets(),
          search(),
          highlightSelectionMatches(),
          sql({
            dialect: FLINK_SQL_DIALECT,
            schema: toFlinkSqlNamespace(tables),
            tables: tables.map((table) => ({
              label: table.name,
              type: 'class',
              detail: table.detail || 'table'
            })),
            upperCaseKeywords: true
          }),
          autocompletion(),
          keymap.of([
            indentWithTab,
            ...closeBracketsKeymap,
            ...completionKeymap,
            ...searchKeymap,
            ...historyKeymap,
            ...foldKeymap,
            ...defaultKeymap,
            {
              key: 'Mod-s',
              preventDefault: true,
              run: () => {
                options.onSave?.()
                return true
              }
            }
          ]),
          oneDark,
          EditorView.theme({
            '&': {
              height: '100%',
              fontSize: '13px',
              backgroundColor: '#0f172a'
            },
            '.cm-scroller': {
              overflow: 'auto',
              fontFamily: '"SFMono-Regular", Consolas, "Liberation Mono", monospace'
            },
            '.cm-content': {
              caretColor: '#dbeafe'
            },
            '.cm-gutters': {
              backgroundColor: '#0b1220',
              borderRight: '1px solid #1e293b'
            }
          }, { dark: true })
        ]
      })
    })
  }

  function destroy() {
    if (!view) return
    lastDoc = view.state.doc.toString()
    view.destroy()
    view = undefined
  }

  function getDoc() {
    if (view) {
      lastDoc = view.state.doc.toString()
    }
    return lastDoc
  }

  function isCompletionActive() {
    return Boolean(view && completionStatus(view.state) === 'active')
  }

  return {
    mount,
    destroy,
    getDoc,
    isCompletionActive
  }
}
