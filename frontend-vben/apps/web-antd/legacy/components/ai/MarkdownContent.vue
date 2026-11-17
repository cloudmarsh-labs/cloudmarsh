<template>
  <div class="markdown-content" v-html="rendered"></div>
</template>

<script setup lang="ts">
// @ts-nocheck -- 迁移期保留的生产版本源码，严格类型检查在逐页迁回 src/ 时补齐。
import { computed } from 'vue'

const props = defineProps<{
  content: string
}>()

const rendered = computed(() => renderMarkdown(props.content))

function renderMarkdown(source: string) {
  const lines = source.replace(/\r\n/g, '\n').split('\n')
  const html: string[] = []
  let index = 0

  while (index < lines.length) {
    const line = lines[index]
    const trimmed = line.trim()

    if (!trimmed) {
      index += 1
      continue
    }

    if (trimmed.startsWith('```')) {
      const language = trimmed.slice(3).trim()
      const code: string[] = []
      index += 1
      while (index < lines.length && !lines[index].trim().startsWith('```')) {
        code.push(lines[index])
        index += 1
      }
      index += index < lines.length ? 1 : 0
      html.push(
        `<pre class="md-code-block"><code data-lang="${escapeHtml(language)}">${escapeHtml(code.join('\n'))}</code></pre>`
      )
      continue
    }

    if (looksLikeTable(lines, index)) {
      const tableLines: string[] = [lines[index]]
      index += 2
      while (index < lines.length && lines[index].includes('|') && lines[index].trim()) {
        tableLines.push(lines[index])
        index += 1
      }
      html.push(renderTable(tableLines))
      continue
    }

    if (trimmed.startsWith('### ')) {
      html.push(`<h4>${renderInline(trimmed.slice(4))}</h4>`)
      index += 1
      continue
    }

    if (trimmed.startsWith('## ')) {
      html.push(`<h3>${renderInline(trimmed.slice(3))}</h3>`)
      index += 1
      continue
    }

    if (trimmed.startsWith('# ')) {
      html.push(`<h2>${renderInline(trimmed.slice(2))}</h2>`)
      index += 1
      continue
    }

    if (isUnorderedItem(trimmed)) {
      const items: string[] = []
      while (index < lines.length && isUnorderedItem(lines[index].trim())) {
        items.push(lines[index].trim().slice(2).trim())
        index += 1
      }
      html.push(`<ul>${items.map((item) => `<li>${renderInline(item)}</li>`).join('')}</ul>`)
      continue
    }

    if (orderedItemText(trimmed) !== null) {
      const items: string[] = []
      while (index < lines.length) {
        const item = orderedItemText(lines[index].trim())
        if (item === null) break
        items.push(item)
        index += 1
      }
      html.push(`<ol>${items.map((item) => `<li>${renderInline(item)}</li>`).join('')}</ol>`)
      continue
    }

    if (trimmed.startsWith('> ')) {
      const quotes: string[] = []
      while (index < lines.length && lines[index].trim().startsWith('> ')) {
        quotes.push(lines[index].trim().slice(2))
        index += 1
      }
      html.push(`<blockquote>${quotes.map(renderInline).join('<br>')}</blockquote>`)
      continue
    }

    const paragraph: string[] = [trimmed]
    index += 1
    while (index < lines.length && shouldContinueParagraph(lines[index])) {
      paragraph.push(lines[index].trim())
      index += 1
    }
    html.push(`<p>${renderInline(paragraph.join('\n'))}</p>`)
  }

  return html.join('')
}

function renderInline(value: string) {
  const placeholders: string[] = []
  let escaped = escapeHtml(value)

  escaped = escaped.replace(/`([^`]+)`/g, (_, code: string) => {
    const token = `@@CODE_${placeholders.length}@@`
    placeholders.push(`<code>${code}</code>`)
    return token
  })

  escaped = escaped
    .replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>')
    .replace(/\[([^\]]+)\]\(([^)]+)\)/g, (_match, label: string, href: string) => {
      const safeHref = sanitizeHref(unescapeHtml(href))
      return safeHref ? `<a href="${safeHref}" target="_blank" rel="noreferrer">${label}</a>` : label
    })
    .replace(/\n/g, '<br>')

  placeholders.forEach((html, index) => {
    escaped = escaped.replace(`@@CODE_${index}@@`, html)
  })
  return escaped
}

function renderTable(lines: string[]) {
  const rows = lines.map(splitTableRow).filter((row) => row.length > 0)
  if (rows.length === 0) return ''
  const [head, ...body] = rows
  return [
    '<div class="md-table-wrap"><table><thead><tr>',
    head.map((cell) => `<th>${renderInline(cell)}</th>`).join(''),
    '</tr></thead><tbody>',
    body.map((row) => `<tr>${row.map((cell) => `<td>${renderInline(cell)}</td>`).join('')}</tr>`).join(''),
    '</tbody></table></div>'
  ].join('')
}

function splitTableRow(line: string) {
  return line
    .trim()
    .replace(/^\|/, '')
    .replace(/\|$/, '')
    .split('|')
    .map((cell) => cell.trim())
}

function looksLikeTable(lines: string[], index: number) {
  if (index + 1 >= lines.length) return false
  const current = lines[index].trim()
  const next = lines[index + 1].trim()
  return current.includes('|') && next.includes('|') && splitTableRow(next).every((cell) => /^:?-{3,}:?$/.test(cell))
}

function shouldContinueParagraph(line: string) {
  const trimmed = line.trim()
  return (
    trimmed !== '' &&
    !trimmed.startsWith('```') &&
    !trimmed.startsWith('# ') &&
    !trimmed.startsWith('## ') &&
    !trimmed.startsWith('### ') &&
    !trimmed.startsWith('> ') &&
    !isUnorderedItem(trimmed) &&
    orderedItemText(trimmed) === null
  )
}

function isUnorderedItem(value: string) {
  return value.startsWith('- ') || value.startsWith('* ')
}

function orderedItemText(value: string) {
  const dot = value.indexOf('. ')
  if (dot <= 0) return null
  const prefix = value.slice(0, dot)
  return /^\d+$/.test(prefix) ? value.slice(dot + 2).trim() : null
}

function escapeHtml(value: string) {
  return value
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;')
}

function unescapeHtml(value: string) {
  return value
    .replace(/&amp;/g, '&')
    .replace(/&lt;/g, '<')
    .replace(/&gt;/g, '>')
    .replace(/&quot;/g, '"')
    .replace(/&#39;/g, "'")
}

function sanitizeHref(value: string) {
  const trimmed = value.trim()
  if (trimmed.startsWith('http://') || trimmed.startsWith('https://') || trimmed.startsWith('/')) {
    return escapeHtml(trimmed)
  }
  return ''
}
</script>

<style scoped>
.markdown-content {
  color: hsl(var(--foreground));
  font-size: 0.94rem;
  line-height: 1.72;
  overflow-wrap: anywhere;
  word-break: break-word;
}

.markdown-content :deep(*) {
  max-width: 100%;
}

.markdown-content :deep(p),
.markdown-content :deep(ul),
.markdown-content :deep(ol),
.markdown-content :deep(blockquote),
.markdown-content :deep(pre),
.markdown-content :deep(.md-table-wrap) {
  margin: 0 0 12px;
}

.markdown-content :deep(p:last-child),
.markdown-content :deep(ul:last-child),
.markdown-content :deep(ol:last-child),
.markdown-content :deep(blockquote:last-child),
.markdown-content :deep(pre:last-child),
.markdown-content :deep(.md-table-wrap:last-child) {
  margin-bottom: 0;
}

.markdown-content :deep(h2),
.markdown-content :deep(h3),
.markdown-content :deep(h4) {
  margin: 14px 0 8px;
  color: hsl(var(--foreground));
  font-size: 1rem;
  line-height: 1.35;
}

.markdown-content :deep(h2:first-child),
.markdown-content :deep(h3:first-child),
.markdown-content :deep(h4:first-child) {
  margin-top: 0;
}

.markdown-content :deep(ul),
.markdown-content :deep(ol) {
  padding-left: 20px;
}

.markdown-content :deep(li + li) {
  margin-top: 4px;
}

.markdown-content :deep(blockquote) {
  padding: 8px 12px;
  border-left: 3px solid hsl(var(--primary) / 0.45);
  border-radius: 8px;
  background: hsl(var(--muted) / 0.86);
  color: hsl(var(--muted-foreground));
}

.markdown-content :deep(code) {
  border-radius: 6px;
  padding: 2px 5px;
  background: hsl(var(--muted));
  color: hsl(var(--foreground));
  font-family: "SFMono-Regular", Consolas, "Liberation Mono", monospace;
  font-size: 0.88em;
}

.markdown-content :deep(.md-code-block) {
  overflow: auto;
  border: 1px solid hsl(var(--border));
  border-radius: 8px;
  padding: 12px;
  background: hsl(var(--sidebar-deep));
}

.markdown-content :deep(.md-code-block code) {
  display: block;
  min-width: max-content;
  padding: 0;
  background: transparent;
  color: hsl(var(--sidebar-foreground, var(--foreground)));
  white-space: pre;
}

.markdown-content :deep(.md-table-wrap) {
  overflow: auto;
  border: 1px solid hsl(var(--border));
  border-radius: 8px;
}

.markdown-content :deep(table) {
  width: 100%;
  border-collapse: collapse;
  min-width: 520px;
}

.markdown-content :deep(th),
.markdown-content :deep(td) {
  padding: 9px 10px;
  border-bottom: 1px solid hsl(var(--border));
  text-align: left;
  vertical-align: top;
}

.markdown-content :deep(th) {
  background: hsl(var(--muted));
  color: hsl(var(--foreground));
  font-weight: 700;
}

.markdown-content :deep(a) {
  color: hsl(var(--primary));
  font-weight: 600;
}
</style>
