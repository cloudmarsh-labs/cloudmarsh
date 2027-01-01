type TokenKind = 'word' | 'quoted' | 'string' | 'number' | 'symbol';

interface Token {
  kind: TokenKind;
  raw: string;
  value: string;
  start: number;
  end: number;
}

interface SqlPath {
  segments: Token[];
  values: string[];
  tooComplex: boolean;
  startIndex: number;
  endIndex: number;
}

interface ParseContext {
  catalog?: string;
  database?: string;
}

interface TableOption {
  key: string;
  token: Token;
}

interface CreateTableInfo {
  path: SqlPath;
  options: TableOption[];
  context: ParseContext;
}

interface InsertInfo {
  targetPath: SqlPath | null;
  sourceRefs: SqlPath[];
  sourceUnsupported: boolean;
  cteNames: Set<string>;
  context: ParseContext;
}

interface ContextStatement {
  kind: 'use-catalog' | 'use-database' | 'create-database';
  path: SqlPath;
}

interface SqlAnalysis {
  inserts: InsertInfo[];
  createTables: CreateTableInfo[];
  contextStatements: ContextStatement[];
}

interface ResolvedEndpoint {
  catalog?: string;
  database?: string;
  table?: string;
}

interface JobSqlMapping {
  analysis: SqlAnalysis;
  insert: InsertInfo | null;
  target: ResolvedEndpoint | null;
  source: ResolvedEndpoint | null;
  targetPaths: SqlPath[];
  sourcePath: SqlPath | null;
}

interface Replacement {
  start: number;
  end: number;
  text: string;
}

interface FieldPath {
  tokens: Token[];
  value: string;
  startIndex: number;
  endIndex: number;
}

interface WindowPredicate {
  field: string;
  fieldPaths: [FieldPath, FieldPath];
  endIndex: number;
}

interface ManagedIncrementalCondition {
  field: string;
  logic?: 'AND' | 'OR';
  fieldPaths: [FieldPath, FieldPath];
  connectorToken: Token | null;
}

const PATH_STOP_WORDS = new Set([
  'and',
  'as',
  'by',
  'case',
  'catalog',
  'comment',
  'constraint',
  'create',
  'cross',
  'database',
  'else',
  'end',
  'except',
  'exists',
  'fetch',
  'for',
  'from',
  'full',
  'group',
  'having',
  'if',
  'in',
  'inner',
  'insert',
  'intersect',
  'into',
  'is',
  'join',
  'key',
  'left',
  'limit',
  'match_recognize',
  'natural',
  'not',
  'null',
  'offset',
  'on',
  'or',
  'order',
  'outer',
  'overwrite',
  'partition',
  'primary',
  'qualify',
  'right',
  'select',
  'set',
  'table',
  'then',
  'union',
  'use',
  'using',
  'value',
  'values',
  'watermark',
  'when',
  'where',
  'window',
  'with',
]);

const QUERY_PAREN_PREVIOUS_WORDS = new Set([
  'and',
  'as',
  'else',
  'except',
  'exists',
  'from',
  'having',
  'in',
  'intersect',
  'join',
  'lateral',
  'materialized',
  'on',
  'or',
  'then',
  'union',
  'when',
  'where',
]);

function isIdentStart(char: string) {
  return /[A-Za-z_\u0080-\uFFFF]/.test(char);
}

function isIdentPart(char: string) {
  return /[A-Za-z0-9_$\u0080-\uFFFF]/.test(char);
}

function isDigit(char: string) {
  return char >= '0' && char <= '9';
}

function tokenize(sql: string): Token[] {
  const tokens: Token[] = [];
  const length = sql.length;
  let index = 0;
  while (index < length) {
    const char = sql[index]!;
    if (/\s/.test(char)) {
      index += 1;
      continue;
    }
    if (char === '-' && sql[index + 1] === '-') {
      index += 2;
      while (index < length && sql[index] !== '\n' && sql[index] !== '\r') index += 1;
      continue;
    }
    if (char === '/' && sql[index + 1] === '*') {
      index += 2;
      while (index < length && !(sql[index] === '*' && sql[index + 1] === '/')) index += 1;
      if (index < length) index += 2;
      continue;
    }
    if (char === "'" || char === '`' || char === '"') {
      const start = index;
      const quote = char;
      const kind: TokenKind = quote === "'" ? 'string' : 'quoted';
      index += 1;
      let value = '';
      while (index < length) {
        const current = sql[index]!;
        if (current === quote) {
          if (sql[index + 1] === quote) {
            value += quote;
            index += 2;
            continue;
          }
          index += 1;
          break;
        }
        if (quote === "'" && current === '\\' && index + 1 < length) {
          value += sql[index + 1]!;
          index += 2;
          continue;
        }
        value += current;
        index += 1;
      }
      tokens.push({
        kind,
        raw: sql.slice(start, index),
        value,
        start,
        end: index,
      });
      continue;
    }
    if (isIdentStart(char)) {
      const start = index;
      index += 1;
      while (index < length && isIdentPart(sql[index]!)) index += 1;
      const raw = sql.slice(start, index);
      tokens.push({ kind: 'word', raw, value: raw, start, end: index });
      continue;
    }
    if (isDigit(char)) {
      const start = index;
      index += 1;
      while (index < length && isDigit(sql[index]!)) index += 1;
      const raw = sql.slice(start, index);
      tokens.push({ kind: 'number', raw, value: raw, start, end: index });
      continue;
    }
    tokens.push({
      kind: 'symbol',
      raw: char,
      value: char,
      start: index,
      end: index + 1,
    });
    index += 1;
  }
  return tokens;
}

function splitStatements(tokens: Token[]) {
  const statements: Token[][] = [];
  let current: Token[] = [];
  let depth = 0;
  for (const token of tokens) {
    if (token.kind === 'symbol' && token.raw === '(') depth += 1;
    if (token.kind === 'symbol' && token.raw === ')') depth = Math.max(0, depth - 1);
    if (token.kind === 'symbol' && token.raw === ';' && depth === 0) {
      if (current.length) statements.push(current);
      current = [];
      continue;
    }
    current.push(token);
  }
  if (current.length) statements.push(current);
  return statements;
}

function isWord(token: Token | undefined, value?: string) {
  if (!token || token.kind !== 'word') return false;
  return value === undefined ? true : token.value.toLowerCase() === value;
}

function isSymbol(token: Token | undefined, value: string) {
  return Boolean(token && token.kind === 'symbol' && token.raw === value);
}

function isPathIdent(token: Token | undefined) {
  if (!token) return false;
  if (token.kind === 'quoted') return true;
  if (token.kind !== 'word') return false;
  return !PATH_STOP_WORDS.has(token.value.toLowerCase());
}

function parsePathAt(tokens: Token[], index: number): SqlPath | null {
  if (!isPathIdent(tokens[index])) return null;
  const segments: Token[] = [];
  let cursor = index;
  while (true) {
    const token = tokens[cursor];
    if (!isPathIdent(token)) break;
    segments.push(token!);
    cursor += 1;
    if (isSymbol(tokens[cursor], '.') && isPathIdent(tokens[cursor + 1])) {
      cursor += 1;
      continue;
    }
    break;
  }
  let tooComplex = segments.length > 3;
  if (isSymbol(tokens[cursor], '.')) tooComplex = true;
  return {
    segments,
    values: segments.map((segment) => segment.value),
    tooComplex,
    startIndex: index,
    endIndex: cursor,
  };
}

function skipBalanced(tokens: Token[], openIndex: number) {
  if (!isSymbol(tokens[openIndex], '(')) return -1;
  let depth = 0;
  for (let index = openIndex; index < tokens.length; index += 1) {
    const token = tokens[index]!;
    if (isSymbol(token, '(')) depth += 1;
    if (isSymbol(token, ')')) {
      depth -= 1;
      if (depth === 0) return index + 1;
    }
  }
  return -1;
}

function collectCteNames(tokens: Token[]) {
  const names = new Set<string>();
  for (let index = 0; index < tokens.length; index += 1) {
    if (!isWord(tokens[index], 'with')) continue;
    let cursor = index + 1;
    if (isWord(tokens[cursor], 'recursive')) cursor += 1;
    while (cursor < tokens.length) {
      const nameToken = tokens[cursor];
      if (!isPathIdent(nameToken)) break;
      const name = nameToken!.value.toLowerCase();
      let next = cursor + 1;
      if (isSymbol(tokens[next], '(')) {
        const afterColumns = skipBalanced(tokens, next);
        if (afterColumns < 0) break;
        next = afterColumns;
      }
      if (!isWord(tokens[next], 'as')) break;
      next += 1;
      while (isWord(tokens[next], 'not') || isWord(tokens[next], 'materialized')) next += 1;
      if (!isSymbol(tokens[next], '(')) break;
      const afterBody = skipBalanced(tokens, next);
      if (afterBody < 0) break;
      names.add(name);
      if (isSymbol(tokens[afterBody], ',')) {
        cursor = afterBody + 1;
        continue;
      }
      break;
    }
  }
  return names;
}

function isQueryParen(tokens: Token[], openIndex: number) {
  const previous = tokens[openIndex - 1];
  const next = tokens[openIndex + 1];
  if (next && next.kind === 'word') {
    const nextWord = next.value.toLowerCase();
    if (nextWord === 'select' || nextWord === 'with' || nextWord === 'values') return true;
  }
  if (previous && previous.kind === 'word') {
    return QUERY_PAREN_PREVIOUS_WORDS.has(previous.value.toLowerCase());
  }
  return false;
}

function collectSourceRefs(tokens: Token[]) {
  const paths: SqlPath[] = [];
  let unsupported = false;
  const parens: Array<{ isQuery: boolean }> = [];
  for (let index = 0; index < tokens.length; index += 1) {
    const token = tokens[index]!;
    if (isSymbol(token, '(')) {
      parens.push({ isQuery: isQueryParen(tokens, index) });
      continue;
    }
    if (isSymbol(token, ')')) {
      parens.pop();
      continue;
    }
    if (!isWord(token, 'from') && !isWord(token, 'join')) continue;
    const top = parens[parens.length - 1];
    if (top && !top.isQuery) continue;
    let cursor = index + 1;
    if (isWord(tokens[cursor], 'lateral')) cursor += 1;
    if (isSymbol(tokens[cursor], '(')) continue;
    const path = parsePathAt(tokens, cursor);
    if (!path) continue;
    if (path.tooComplex || path.values.length < 1 || path.values.length > 3) {
      unsupported = true;
      continue;
    }
    const after = tokens[path.endIndex];
    if (isSymbol(after, '(')) {
      // Table functions such as UNNEST(...) do not identify a base table.
      continue;
    }
    paths.push(path);
  }
  return { paths, unsupported };
}

function normalizeOptionKey(tokens: Token[]) {
  return tokens
    .map((token) => {
      if (
        token.kind === 'word' ||
        token.kind === 'string' ||
        token.kind === 'quoted' ||
        token.kind === 'number'
      ) {
        return token.value;
      }
      return token.raw;
    })
    .join('')
    .trim()
    .toLowerCase();
}

function parseTableOptions(tokens: Token[], openIndex: number) {
  const entries: Token[][] = [];
  let current: Token[] = [];
  let depth = 1;
  let index = openIndex + 1;
  for (; index < tokens.length; index += 1) {
    const token = tokens[index]!;
    if (isSymbol(token, '(')) {
      depth += 1;
      current.push(token);
      continue;
    }
    if (isSymbol(token, ')')) {
      depth -= 1;
      if (depth === 0) {
        if (current.length) entries.push(current);
        break;
      }
      current.push(token);
      continue;
    }
    if (isSymbol(token, ',') && depth === 1) {
      if (current.length) entries.push(current);
      current = [];
      continue;
    }
    current.push(token);
  }
  const options: TableOption[] = [];
  for (const entry of entries) {
    const equalIndex = entry.findIndex((token) => isSymbol(token, '='));
    if (equalIndex <= 0) continue;
    const key = normalizeOptionKey(entry.slice(0, equalIndex));
    const valueToken = entry[equalIndex + 1];
    if (!key || !valueToken || valueToken.kind === 'symbol') continue;
    options.push({ key, token: valueToken });
  }
  return options;
}

function findTableOptions(tokens: Token[], fromIndex: number) {
  let depth = 0;
  for (let index = fromIndex; index < tokens.length; index += 1) {
    const token = tokens[index]!;
    if (isSymbol(token, '(')) depth += 1;
    if (isSymbol(token, ')')) depth = Math.max(0, depth - 1);
    if (depth === 0 && isWord(token, 'with') && isSymbol(tokens[index + 1], '(')) {
      return parseTableOptions(tokens, index + 1);
    }
  }
  return [];
}

function findTopLevelInsert(tokens: Token[]) {
  let depth = 0;
  for (let index = 0; index < tokens.length; index += 1) {
    const token = tokens[index]!;
    if (isSymbol(token, '(')) depth += 1;
    if (isSymbol(token, ')')) depth = Math.max(0, depth - 1);
    if (depth === 0 && isWord(token, 'insert')) return index;
  }
  return -1;
}

function parseInsertStatement(tokens: Token[], insertIndex: number, context: ParseContext): InsertInfo {
  let cursor = insertIndex + 1;
  const mode = isWord(tokens[cursor]) ? tokens[cursor]!.value.toLowerCase() : '';
  if (mode === 'into') {
    cursor += 1;
  } else if (mode === 'overwrite') {
    cursor += 1;
    if (isWord(tokens[cursor], 'table')) cursor += 1;
  }
  if (mode === 'into' && isWord(tokens[cursor], 'table')) cursor += 1;
  const path = parsePathAt(tokens, cursor);
  const targetPath =
    path && !path.tooComplex && path.values.length >= 1 && path.values.length <= 3
      ? path
      : null;
  const cteNames = collectCteNames(tokens);
  const refs = collectSourceRefs(tokens);
  return {
    targetPath,
    sourceRefs: refs.paths,
    sourceUnsupported: refs.unsupported || !targetPath,
    cteNames,
    context: { ...context },
  };
}

function skipIfNotExists(tokens: Token[], index: number) {
  let cursor = index;
  if (isWord(tokens[cursor], 'if')) cursor += 1;
  if (isWord(tokens[cursor], 'not')) cursor += 1;
  if (isWord(tokens[cursor], 'exists')) cursor += 1;
  return cursor;
}

function analyzeSql(sql: string): SqlAnalysis {
  const tokens = tokenize(sql);
  const statements = splitStatements(tokens);
  const analysis: SqlAnalysis = {
    inserts: [],
    createTables: [],
    contextStatements: [],
  };
  let context: ParseContext = {};

  for (const statementTokens of statements) {
    if (!statementTokens.length) continue;
    const first = statementTokens[0]!;
    if (isWord(first, 'use')) {
      if (isWord(statementTokens[1], 'catalog')) {
        const path = parsePathAt(statementTokens, 2);
        if (path && !path.tooComplex && path.values.length === 1) {
          analysis.contextStatements.push({ kind: 'use-catalog', path });
          context = { catalog: path.values[0], database: undefined };
        }
      } else if (
        statementTokens[1] &&
        !isWord(statementTokens[1], 'catalog') &&
        !isWord(statementTokens[1], 'modules')
      ) {
        const path = parsePathAt(statementTokens, 1);
        if (path && !path.tooComplex && path.values.length === 1) {
          analysis.contextStatements.push({ kind: 'use-database', path });
          context = { ...context, database: path.values[0] };
        }
      }
      continue;
    }

    if (isWord(first, 'create')) {
      let cursor = 1;
      if (isWord(statementTokens[cursor], 'temporary')) cursor += 1;
      if (isWord(statementTokens[cursor], 'database') || isWord(statementTokens[cursor], 'schema')) {
        cursor = skipIfNotExists(statementTokens, cursor + 1);
        const path = parsePathAt(statementTokens, cursor);
        if (path && !path.tooComplex && path.values.length >= 1 && path.values.length <= 2) {
          analysis.contextStatements.push({ kind: 'create-database', path });
        }
        continue;
      }
      if (isWord(statementTokens[cursor], 'table')) {
        cursor = skipIfNotExists(statementTokens, cursor + 1);
        const path = parsePathAt(statementTokens, cursor);
        if (path && !path.tooComplex && path.values.length >= 1 && path.values.length <= 3) {
          analysis.createTables.push({
            path,
            options: findTableOptions(statementTokens, path.endIndex),
            context: { ...context },
          });
        }
        continue;
      }
    }

    const insertIndex = findTopLevelInsert(statementTokens);
    if (insertIndex >= 0) {
      analysis.inserts.push(parseInsertStatement(statementTokens, insertIndex, context));
    }
  }

  return analysis;
}

function optionalText(value: unknown) {
  const next = String(value ?? '').trim();
  return next || undefined;
}

function text(value: unknown) {
  return String(value ?? '').trim();
}

function isPlatformPlaceholder(path: SqlPath) {
  if (path.values.length !== 3) return false;
  const [catalog, database, table] = path.values.map((value) => value.toLowerCase());
  return (
    catalog === 'default_catalog' &&
    database === 'default_database' &&
    Boolean(table?.startsWith('job_'))
  );
}

function resolvePath(
  path: SqlPath,
  context: ParseContext,
  fallbackCatalog: unknown,
  fallbackDatabase: unknown,
): ResolvedEndpoint {
  const values = path.values;
  if (values.length === 3) {
    return { catalog: values[0], database: values[1], table: values[2] };
  }
  const catalog = context.catalog ?? optionalText(fallbackCatalog);
  if (values.length === 2) {
    return { catalog, database: values[0], table: values[1] };
  }
  return {
    catalog,
    database: context.database ?? optionalText(fallbackDatabase),
    table: values[0],
  };
}

function resolvedKey(endpoint: ResolvedEndpoint) {
  return [endpoint.catalog, endpoint.database, endpoint.table]
    .map((value) => String(value ?? '').toLowerCase())
    .join('.');
}

function isCteReference(path: SqlPath, cteNames: Set<string>) {
  return path.values.length === 1 && cteNames.has(path.values[0]!.toLowerCase());
}

function selectMapping(analysis: SqlAnalysis, form: any): JobSqlMapping {
  const safeForm = form ?? {};
  const empty: JobSqlMapping = {
    analysis,
    insert: null,
    target: null,
    source: null,
    targetPaths: [],
    sourcePath: null,
  };
  const realInserts = analysis.inserts.filter(
    (insert) => !(insert.targetPath && isPlatformPlaceholder(insert.targetPath)),
  );
  if (realInserts.length !== 1) return empty;
  const insert = realInserts[0]!;
  if (!insert.targetPath) return empty;

  const target = resolvePath(
    insert.targetPath,
    insert.context,
    safeForm.targetCatalog,
    safeForm.targetDatabase,
  );
  const targetKey = resolvedKey(target);
  const targetPaths: SqlPath[] = [insert.targetPath];
  for (const table of analysis.createTables) {
    if (isPlatformPlaceholder(table.path)) continue;
    const resolved = resolvePath(
      table.path,
      table.context,
      safeForm.targetCatalog,
      safeForm.targetDatabase,
    );
    if (resolvedKey(resolved) === targetKey) targetPaths.push(table.path);
  }

  const uniqueSources = new Map<string, { path: SqlPath; resolved: ResolvedEndpoint }>();
  for (const path of insert.sourceRefs) {
    if (isCteReference(path, insert.cteNames) || isPlatformPlaceholder(path)) continue;
    const resolved = resolvePath(
      path,
      insert.context,
      safeForm.sourceCatalog,
      safeForm.sourceDatabase,
    );
    const key = resolvedKey(resolved);
    if (!uniqueSources.has(key)) uniqueSources.set(key, { path, resolved });
  }
  let source: ResolvedEndpoint | null = null;
  let sourcePath: SqlPath | null = null;
  if (!insert.sourceUnsupported && uniqueSources.size === 1) {
    const entry = [...uniqueSources.values()][0]!;
    source = entry.resolved;
    sourcePath = entry.path;
  }

  return { analysis, insert, target, source, targetPaths, sourcePath };
}

function optionValue(token: Token) {
  if (token.kind === 'string' || token.kind === 'quoted') return token.value.trim();
  return token.raw.trim();
}

function isCdcConnector(table: CreateTableInfo) {
  const connector = table.options.find((option) => option.key === 'connector');
  return Boolean(connector && optionValue(connector.token).toLowerCase().includes('cdc'));
}

function normalizeFieldName(value: unknown) {
  return String(value ?? '')
    .trim()
    .replace(/^([`"])(.*)\1$/, '$2')
    .split('.')
    .pop()
    ?.trim() ?? '';
}

function parseFieldPath(tokens: Token[], index: number): FieldPath | null {
  const segments: Token[] = [];
  let cursor = index;
  while (tokens[cursor]) {
    const token = tokens[cursor]!;
    if (token.kind !== 'word' && token.kind !== 'quoted') break;
    segments.push(token);
    cursor += 1;
    if (
      isSymbol(tokens[cursor], '.') &&
      tokens[cursor + 1] &&
      (tokens[cursor + 1]!.kind === 'word' || tokens[cursor + 1]!.kind === 'quoted')
    ) {
      cursor += 1;
      continue;
    }
    break;
  }
  if (!segments.length) return null;
  return {
    tokens: segments,
    value: segments.map((segment) => segment.value).join('.'),
    startIndex: index,
    endIndex: cursor,
  };
}

function isWindowPlaceholder(token: Token | undefined, name: 'WINDOW_END' | 'WINDOW_START') {
  return Boolean(
    token &&
      token.kind === 'string' &&
      token.value === `\${${name}}`,
  );
}

function matchWindowPredicate(tokens: Token[], index: number): WindowPredicate | null {
  const firstField = parseFieldPath(tokens, index);
  if (!firstField) return null;
  let cursor = firstField.endIndex;
  if (!isSymbol(tokens[cursor], '>') || !isSymbol(tokens[cursor + 1], '=')) return null;
  cursor += 2;
  if (!isWord(tokens[cursor], 'timestamp')) return null;
  cursor += 1;
  if (!isWindowPlaceholder(tokens[cursor], 'WINDOW_START')) return null;
  cursor += 1;
  if (!isWord(tokens[cursor], 'and')) return null;
  cursor += 1;
  const secondField = parseFieldPath(tokens, cursor);
  if (!secondField) return null;
  if (
    normalizeFieldName(firstField.value).toLowerCase() !==
    normalizeFieldName(secondField.value).toLowerCase()
  ) {
    return null;
  }
  cursor = secondField.endIndex;
  if (!isSymbol(tokens[cursor], '<')) return null;
  cursor += 1;
  if (!isWord(tokens[cursor], 'timestamp')) return null;
  cursor += 1;
  if (!isWindowPlaceholder(tokens[cursor], 'WINDOW_END')) return null;
  cursor += 1;
  return {
    field: normalizeFieldName(firstField.value),
    fieldPaths: [firstField, secondField],
    endIndex: cursor,
  };
}

function findMatchingParen(tokens: Token[], openIndex: number) {
  if (!isSymbol(tokens[openIndex], '(')) return -1;
  let depth = 0;
  for (let index = openIndex; index < tokens.length; index += 1) {
    const token = tokens[index]!;
    if (isSymbol(token, '(')) depth += 1;
    if (isSymbol(token, ')')) {
      depth -= 1;
      if (depth === 0) return index;
    }
  }
  return -1;
}

const WHERE_BOUNDARY_WORDS = new Set([
  'fetch',
  'for',
  'group',
  'having',
  'limit',
  'offset',
  'order',
  'qualify',
  'union',
  'window',
]);

function isWhereBoundary(tokens: Token[], index: number) {
  const token = tokens[index];
  if (!token) return true;
  if (isSymbol(token, ';')) return true;
  return token.kind === 'word' && WHERE_BOUNDARY_WORDS.has(token.value.toLowerCase());
}

function parseManagedItems(tokens: Token[], start: number, stopIndex: number) {
  const items: ManagedIncrementalCondition[] = [];
  let cursor = start;
  let connector: Token | null = null;
  while (true) {
    if (stopIndex >= 0 && cursor >= stopIndex) return null;
    let wrapped = false;
    if (isSymbol(tokens[cursor], '(')) {
      wrapped = true;
      cursor += 1;
    }
    const predicate = matchWindowPredicate(tokens, cursor);
    if (!predicate) return null;
    cursor = predicate.endIndex;
    if (wrapped) {
      if (!isSymbol(tokens[cursor], ')')) return null;
      cursor += 1;
    }
    items.push({
      field: predicate.field,
      logic:
        items.length === 0
          ? undefined
          : connector?.value.toLowerCase() === 'or'
            ? 'OR'
            : 'AND',
      fieldPaths: predicate.fieldPaths,
      connectorToken: items.length === 0 ? null : connector,
    });
    if (stopIndex >= 0) {
      if (cursor === stopIndex) return { items, end: cursor };
      if (cursor > stopIndex) return null;
    }
    const next = tokens[cursor];
    if (isWord(next, 'and') || isWord(next, 'or')) {
      connector = next!;
      cursor += 1;
      continue;
    }
    return { items, end: cursor };
  }
}

function parseManagedIncrementalBlock(tokens: Token[]) {
  let whereCount = 0;
  let whereIndex = -1;
  let whereDepth = -1;
  let depth = 0;
  for (let index = 0; index < tokens.length; index += 1) {
    const token = tokens[index]!;
    if (isSymbol(token, '(')) depth += 1;
    if (isSymbol(token, ')')) depth = Math.max(0, depth - 1);
    if (isWord(token, 'where')) {
      whereCount += 1;
      whereIndex = index;
      whereDepth = depth;
    }
  }
  if (whereCount !== 1 || whereDepth !== 0) return null;
  const start = whereIndex + 1;
  if (isSymbol(tokens[start], '(')) {
    const closeIndex = findMatchingParen(tokens, start);
    if (closeIndex > 0 && isWhereBoundary(tokens, closeIndex + 1)) {
      const parsed = parseManagedItems(tokens, start + 1, closeIndex);
      if (parsed && parsed.end === closeIndex && parsed.items.length) {
        return parsed.items;
      }
    }
  }
  const parsed = parseManagedItems(tokens, start, -1);
  if (parsed && parsed.items.length && isWhereBoundary(tokens, parsed.end)) {
    return parsed.items;
  }
  return null;
}

function findManagedIncrementalItems(sql: string) {
  const tokenized = tokenize(sql);
  const whereCount = tokenized.filter((token) => isWord(token, 'where')).length;
  if (whereCount !== 1) return null;
  const statements = splitStatements(tokenized);
  const matches: ManagedIncrementalCondition[][] = [];
  for (const statement of statements) {
    const items = parseManagedIncrementalBlock(statement);
    if (items) matches.push(items);
  }
  return matches.length === 1 ? matches[0]! : null;
}

function conditionLogic(
  condition: { logic?: 'AND' | 'OR' } | undefined,
  index: number,
): 'AND' | 'OR' | undefined {
  if (index === 0) return undefined;
  return condition?.logic === 'OR' ? 'OR' : 'AND';
}

export function readJobSqlFields(sql: string, form: any): Record<string, any> {
  const sqlText = String(sql ?? '');
  const analysis = analyzeSql(sqlText);
  const safeForm = form ?? {};
  const result: Record<string, any> = {};
  const mapping = selectMapping(analysis, safeForm);

  if (mapping.target) {
    if (mapping.target.catalog) result.targetCatalog = mapping.target.catalog;
    if (mapping.target.database) result.targetDatabase = mapping.target.database;
    if (mapping.target.table) result.targetTable = mapping.target.table;
  }

  if (mapping.source) {
    if (mapping.source.catalog) result.sourceCatalog = mapping.source.catalog;
    if (mapping.source.database) result.sourceDatabase = mapping.source.database;
    if (mapping.source.table) result.sourceTable = mapping.source.table;
  }

  const groupIds = new Set<string>();
  const kafkaStartupModes = new Set<string>();
  const cdcStartupModes = new Set<string>();
  for (const table of analysis.createTables) {
    const cdc = isCdcConnector(table);
    for (const option of table.options) {
      const value = optionValue(option.token);
      if (!value) continue;
      if (option.key === 'properties.group.id') groupIds.add(value);
      if (option.key === 'scan.startup.mode') {
        if (cdc) cdcStartupModes.add(value);
        else kafkaStartupModes.add(value);
      }
    }
  }
  const kafka: Record<string, any> = {};
  if (groupIds.size === 1) kafka.consumerGroup = [...groupIds][0];
  if (kafkaStartupModes.size === 1) kafka.startupMode = [...kafkaStartupModes][0];
  if (Object.keys(kafka).length) result.kafka = kafka;
  if (cdcStartupModes.size === 1) {
    result.cdc = { startupMode: [...cdcStartupModes][0] };
  }

  const incrementalItems = findManagedIncrementalItems(sqlText);
  if (incrementalItems?.length) {
    result.incremental = {
      enabled: true,
      conditions: incrementalItems.map((item) => ({
        field: item.field,
        ...(item.logic ? { logic: item.logic } : {}),
      })),
    };
  }
  return result;
}

function renderIdentifier(token: Token, value: string) {
  if (token.raw.startsWith('`')) {
    return `\`${value.replace(/`/g, '``')}\``;
  }
  if (token.raw.startsWith('"')) {
    return `"${value.replace(/"/g, '""')}"`;
  }
  if (/^[A-Za-z_][A-Za-z0-9_$]*$/.test(value)) return value;
  return `\`${value.replace(/`/g, '``')}\``;
}

function renderOptionValue(token: Token, value: string) {
  if (token.raw.startsWith("'")) {
    return `'${value.replace(/'/g, "''")}'`;
  }
  if (token.raw.startsWith('"')) {
    return `"${value.replace(/"/g, '""')}"`;
  }
  if (/^[A-Za-z0-9_.-]+$/.test(value)) return value;
  return `'${value.replace(/'/g, "''")}'`;
}

function tokenMatchesPrevious(token: Token, previousValue: string) {
  if (!previousValue) return true;
  if (token.kind === 'word') {
    return token.value.toLowerCase() === previousValue.toLowerCase();
  }
  return token.value === previousValue;
}

function pushReplacement(replacements: Replacement[], token: Token, newRaw: string) {
  if (token.raw === newRaw) return;
  replacements.push({ start: token.start, end: token.end, text: newRaw });
}

function segmentRoleIndex(length: number): Partial<Record<'catalog' | 'database' | 'table', number>> {
  if (length === 3) return { catalog: 0, database: 1, table: 2 };
  if (length === 2) return { database: 0, table: 1 };
  if (length === 1) return { table: 0 };
  return {};
}

function previousRaw(previous: any, key: string) {
  return text(previous?.[key]);
}

function changedField(previous: any, form: any, key: string) {
  const oldValue = previousRaw(previous, key);
  const newValue = text(form?.[key]);
  if (!newValue || oldValue === newValue) return null;
  return { oldValue, newValue };
}

function patchEndpointPaths(
  replacements: Replacement[],
  paths: SqlPath[],
  side: 'source' | 'target',
  previous: any,
  form: any,
) {
  const changes: Array<{
    role: 'catalog' | 'database' | 'table';
    oldValue: string;
    newValue: string;
  }> = [];
  for (const role of ['catalog', 'database', 'table'] as const) {
    const suffix = role === 'catalog' ? 'Catalog' : role === 'database' ? 'Database' : 'Table';
    const change = changedField(previous, form, `${side}${suffix}`);
    if (change) changes.push({ role, ...change });
  }
  if (!changes.length) return;
  for (const path of paths) {
    const roleIndex = segmentRoleIndex(path.values.length);
    for (const change of changes) {
      const index = roleIndex[change.role];
      if (index === undefined) continue;
      const token = path.segments[index];
      if (!token || !tokenMatchesPrevious(token, change.oldValue)) continue;
      pushReplacement(replacements, token, renderIdentifier(token, change.newValue));
    }
  }
}

function sourceSharedContextSafe(
  mapping: JobSqlMapping,
  role: 'catalog' | 'database',
  previous: any,
  form: any,
) {
  if (!mapping.insert) return false;
  if (!mapping.sourcePath) {
    if (mapping.insert.sourceRefs.length > 0) return false;
    return true;
  }
  const length = mapping.sourcePath.values.length;
  const explicit = role === 'catalog' ? length === 3 : length >= 2;
  if (explicit) return true;
  const suffix = role === 'catalog' ? 'Catalog' : 'Database';
  const previousTarget = previousRaw(previous, `target${suffix}`);
  const previousSource = previousRaw(previous, `source${suffix}`);
  const nextTarget = text(form?.[`target${suffix}`]);
  const nextSource = text(form?.[`source${suffix}`]);
  return previousTarget === previousSource && nextTarget === nextSource;
}

function patchContextStatements(
  replacements: Replacement[],
  mapping: JobSqlMapping,
  previous: any,
  form: any,
) {
  const catalogChange = changedField(previous, form, 'targetCatalog');
  const databaseChange = changedField(previous, form, 'targetDatabase');
  if (!catalogChange && !databaseChange) return;
  const safeCatalog =
    catalogChange && sourceSharedContextSafe(mapping, 'catalog', previous, form);
  const safeDatabase =
    databaseChange && sourceSharedContextSafe(mapping, 'database', previous, form);

  for (const statement of mapping.analysis.contextStatements) {
    const path = statement.path;
    if (statement.kind === 'use-catalog') {
      if (!catalogChange || !safeCatalog) continue;
      const token = path.segments[0];
      if (!token || !tokenMatchesPrevious(token, catalogChange.oldValue)) continue;
      pushReplacement(replacements, token, renderIdentifier(token, catalogChange.newValue));
      continue;
    }
    if (statement.kind === 'use-database') {
      if (!databaseChange || !safeDatabase) continue;
      const token = path.segments[0];
      if (!token || !tokenMatchesPrevious(token, databaseChange.oldValue)) continue;
      pushReplacement(replacements, token, renderIdentifier(token, databaseChange.newValue));
      continue;
    }
    if (path.values.length === 2) {
      if (catalogChange && safeCatalog) {
        const token = path.segments[0];
        if (token && tokenMatchesPrevious(token, catalogChange.oldValue)) {
          pushReplacement(replacements, token, renderIdentifier(token, catalogChange.newValue));
        }
      }
      if (databaseChange && safeDatabase) {
        const token = path.segments[1];
        if (token && tokenMatchesPrevious(token, databaseChange.oldValue)) {
          pushReplacement(replacements, token, renderIdentifier(token, databaseChange.newValue));
        }
      }
    } else if (path.values.length === 1 && databaseChange && safeDatabase) {
      const token = path.segments[0];
      if (token && tokenMatchesPrevious(token, databaseChange.oldValue)) {
        pushReplacement(replacements, token, renderIdentifier(token, databaseChange.newValue));
      }
    }
  }
}

function patchUniqueOption(
  replacements: Replacement[],
  analysis: SqlAnalysis,
  key: string,
  predicate: (table: CreateTableInfo) => boolean,
  oldValue: string,
  newValue: string,
) {
  if (!newValue || oldValue === newValue) return;
  const candidates: Token[] = [];
  for (const table of analysis.createTables) {
    if (!predicate(table)) continue;
    for (const option of table.options) {
      if (option.key === key) candidates.push(option.token);
    }
  }
  if (candidates.length !== 1) return;
  const token = candidates[0]!;
  if (oldValue && optionValue(token) !== oldValue) return;
  pushReplacement(replacements, token, renderOptionValue(token, newValue));
}

function patchKafkaOptions(
  replacements: Replacement[],
  analysis: SqlAnalysis,
  previous: any,
  form: any,
) {
  const previousKafka = previous?.kafka ?? {};
  const nextKafka = form?.kafka ?? {};
  const oldGroup = text(previousKafka.consumerGroup);
  const newGroup = text(nextKafka.consumerGroup);
  patchUniqueOption(
    replacements,
    analysis,
    'properties.group.id',
    (table) => !isCdcConnector(table),
    oldGroup,
    newGroup,
  );

  const oldKafkaStartup = text(previousKafka.startupMode);
  const newKafkaStartup = text(nextKafka.startupMode);
  patchUniqueOption(
    replacements,
    analysis,
    'scan.startup.mode',
    (table) => !isCdcConnector(table),
    oldKafkaStartup,
    newKafkaStartup,
  );

  const oldCdcStartup = text(previous?.cdc?.startupMode);
  const newCdcStartup = text(form?.cdc?.startupMode);
  patchUniqueOption(
    replacements,
    analysis,
    'scan.startup.mode',
    (table) => isCdcConnector(table),
    oldCdcStartup,
    newCdcStartup,
  );
}

function patchIncrementalConditions(
  replacements: Replacement[],
  sql: string,
  form: any,
  previous: any,
) {
  const nextIncremental = form?.incremental;
  if (!nextIncremental?.enabled) return;
  const nextConditions = Array.isArray(nextIncremental.conditions)
    ? nextIncremental.conditions
    : [];
  if (!nextConditions.length) return;
  const items = findManagedIncrementalItems(sql);
  if (!items || items.length !== nextConditions.length) return;

  const previousConditions = previous?.incremental?.conditions;
  if (Array.isArray(previousConditions) && previousConditions.length) {
    if (previousConditions.length !== items.length) return;
    for (let index = 0; index < items.length; index += 1) {
      const previousCondition = previousConditions[index] ?? {};
      if (
        normalizeFieldName(previousCondition.field).toLowerCase() !==
        items[index]!.field.toLowerCase()
      ) {
        return;
      }
      if (conditionLogic(previousCondition, index) !== items[index]!.logic) return;
    }
  }

  const changes: Replacement[] = [];
  for (let index = 0; index < items.length; index += 1) {
    const condition = nextConditions[index] ?? {};
    const nextField = String(condition.field ?? '').trim();
    if (!nextField) return;
    const item = items[index]!;
    if (normalizeFieldName(nextField).toLowerCase() !== item.field.toLowerCase()) {
      for (const path of item.fieldPaths) {
        const first = path.tokens[0]!;
        const last = path.tokens[path.tokens.length - 1]!;
        const nextText = renderIdentifier(first, nextField);
        if (first === last && nextText === first.raw) continue;
        changes.push({ start: first.start, end: last.end, text: nextText });
      }
    }
    if (index > 0) {
      const nextLogic = conditionLogic(condition, index)!;
      if (nextLogic !== item.logic) {
        const connector = item.connectorToken;
        if (!connector) return;
        changes.push({ start: connector.start, end: connector.end, text: nextLogic });
      }
    }
  }
  replacements.push(...changes);
}

function applyReplacements(sql: string, replacements: Replacement[]) {
  const bySpan = new Map<string, Replacement | null>();
  for (const replacement of replacements) {
    if (replacement.start < 0 || replacement.end > sql.length) continue;
    if (replacement.start >= replacement.end) continue;
    const key = `${replacement.start}:${replacement.end}`;
    if (!bySpan.has(key)) {
      bySpan.set(key, replacement);
      continue;
    }
    const existing = bySpan.get(key);
    if (existing && existing.text !== replacement.text) bySpan.set(key, null);
  }
  const valid = [...bySpan.values()]
    .filter((replacement): replacement is Replacement => Boolean(replacement))
    .sort((left, right) => right.start - left.start);
  let result = sql;
  for (const replacement of valid) {
    result =
      result.slice(0, replacement.start) +
      replacement.text +
      result.slice(replacement.end);
  }
  return result;
}

export function patchJobSqlFields(sql: string, form: any, previous: any): string {
  const sqlText = String(sql ?? '');
  const mapping = selectMapping(analyzeSql(sqlText), previous ?? {});
  const replacements: Replacement[] = [];

  patchEndpointPaths(replacements, mapping.targetPaths, 'target', previous, form);
  if (mapping.sourcePath) {
    patchEndpointPaths(replacements, [mapping.sourcePath], 'source', previous, form);
  }
  patchContextStatements(replacements, mapping, previous, form);
  patchKafkaOptions(replacements, mapping.analysis, previous, form);
  patchIncrementalConditions(replacements, sqlText, form, previous);

  return applyReplacements(sqlText, replacements);
}
