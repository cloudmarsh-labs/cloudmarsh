export type SqlTable = {
  catalog: string;
  database: string;
  table: string;
};

export type SqlJoin = {
  table: SqlTable;
  type: 'LEFT' | 'INNER';
  left: number;
  leftKey: string;
  rightKey: string;
};

export type SqlColumn = {
  source: number;
  field: string;
  alias: string;
};

export type SqlPlan = {
  main: SqlTable;
  joins: SqlJoin[];
  columns: SqlColumn[];
  target: SqlTable;
  overwrite: boolean;
};

type SelectItem = {
  sourceAlias: string;
  field: string;
  alias: string;
};

type Token = {
  kind: 'word' | 'quoted' | 'symbol';
  value: string;
  upper: string;
};

const INVALID_IDENTIFIER_CHARS = /[\u0000-\u001F\u007F]/;

const RESERVED_WORDS = new Set([
  'AS',
  'BY',
  'CROSS',
  'DISTINCT',
  'FULL',
  'FROM',
  'GROUP',
  'HAVING',
  'INNER',
  'INSERT',
  'INTO',
  'JOIN',
  'LEFT',
  'LIMIT',
  'ON',
  'ORDER',
  'OUTER',
  'OVERWRITE',
  'PARTITION',
  'RIGHT',
  'SELECT',
  'UNION',
  'USING',
  'VALUES',
  'WHERE',
  'WITH',
]);

function isValidIdentifierPart(value: unknown): value is string {
  return (
    typeof value === 'string' &&
    value.length > 0 &&
    value.trim() === value &&
    !INVALID_IDENTIFIER_CHARS.test(value)
  );
}

function quoteIdentifier(value: string): string {
  return `\`${value.replace(/`/g, '``')}\``;
}

function formatTable(table: SqlTable): string {
  return `${quoteIdentifier(table.catalog)}.${quoteIdentifier(table.database)}.${quoteIdentifier(table.table)}`;
}

function tableKey(table: SqlTable): string {
  return JSON.stringify([table.catalog, table.database, table.table]);
}

function assertTable(table: unknown, label: string): asserts table is SqlTable {
  if (table === null || typeof table !== 'object') {
    throw new Error(`${label} must be a table`);
  }
  const candidate = table as Record<string, unknown>;
  if (
    !isValidIdentifierPart(candidate.catalog) ||
    !isValidIdentifierPart(candidate.database) ||
    !isValidIdentifierPart(candidate.table)
  ) {
    throw new Error(`${label} must have a non-empty catalog, database and table`);
  }
}

function assertValidPlan(plan: SqlPlan): void {
  if (plan === null || typeof plan !== 'object') {
    throw new Error('SQL plan must be an object');
  }
  if (typeof plan.overwrite !== 'boolean') {
    throw new Error('overwrite must be a boolean');
  }
  if (!Array.isArray(plan.joins) || plan.joins.length === 0) {
    throw new Error('At least one join is required');
  }
  if (!Array.isArray(plan.columns) || plan.columns.length === 0) {
    throw new Error('At least one output column is required');
  }

  assertTable(plan.main, 'main table');
  assertTable(plan.target, 'target table');

  const catalog = plan.main.catalog;
  const seenTables = new Set<string>();
  const registerTable = (table: SqlTable, label: string) => {
    if (table.catalog !== catalog) {
      throw new Error(`${label} must use the same catalog as the main table`);
    }
    const key = tableKey(table);
    if (seenTables.has(key)) {
      throw new Error(`Duplicate table: ${label}`);
    }
    seenTables.add(key);
  };

  registerTable(plan.main, 'main table');

  for (let index = 0; index < plan.joins.length; index++) {
    const join = plan.joins[index];
    const label = `join ${index + 1}`;
    if (join === null || typeof join !== 'object') {
      throw new Error(`${label} must be an object`);
    }
    assertTable(join.table, `${label} table`);
    registerTable(join.table, `${label} table`);

    if (join.type !== 'LEFT' && join.type !== 'INNER') {
      throw new Error(`${label} type must be LEFT or INNER`);
    }
    if (
      !Number.isInteger(join.left) ||
      join.left < 0 ||
      join.left >= index + 1
    ) {
      throw new Error(`${label} left source is out of range`);
    }
    if (
      !isValidIdentifierPart(join.leftKey) ||
      !isValidIdentifierPart(join.rightKey)
    ) {
      throw new Error(`${label} keys must be non-empty valid identifiers`);
    }
  }

  registerTable(plan.target, 'target table');

  const seenOutputs = new Set<string>();
  for (let index = 0; index < plan.columns.length; index++) {
    const column = plan.columns[index];
    const label = `column ${index + 1}`;
    if (column === null || typeof column !== 'object') {
      throw new Error(`${label} must be an object`);
    }
    if (
      !Number.isInteger(column.source) ||
      column.source < 0 ||
      column.source > plan.joins.length
    ) {
      throw new Error(`${label} source is out of range`);
    }
    if (!isValidIdentifierPart(column.field)) {
      throw new Error(`${label} field must be a non-empty valid identifier`);
    }
    if (column.alias !== '' && !isValidIdentifierPart(column.alias)) {
      throw new Error(`${label} alias must be empty or a valid identifier`);
    }
    const outputName = column.alias === '' ? column.field : column.alias;
    if (seenOutputs.has(outputName)) {
      throw new Error(`Duplicate output name: ${outputName}`);
    }
    seenOutputs.add(outputName);
  }
}

export function generateMultiSql(plan: SqlPlan): string {
  assertValidPlan(plan);

  const lines: string[] = [];
  lines.push(
    `INSERT ${plan.overwrite ? 'OVERWRITE' : 'INTO'} ${formatTable(plan.target)}`,
  );
  lines.push('SELECT');

  for (let index = 0; index < plan.columns.length; index++) {
    const column = plan.columns[index]!;
    const reference = `t${column.source}.${quoteIdentifier(column.field)}`;
    const alias =
      column.alias === '' ? '' : ` AS ${quoteIdentifier(column.alias)}`;
    const comma = index < plan.columns.length - 1 ? ',' : '';
    lines.push(`  ${reference}${alias}${comma}`);
  }

  lines.push(`FROM ${formatTable(plan.main)} AS t0`);

  for (let index = 0; index < plan.joins.length; index++) {
    const join = plan.joins[index]!;
    const rightAlias = `t${index + 1}`;
    const leftAlias = `t${join.left}`;
    lines.push(
      `${join.type} JOIN ${formatTable(join.table)} AS ${rightAlias} ON ${leftAlias}.${quoteIdentifier(join.leftKey)} = ${rightAlias}.${quoteIdentifier(join.rightKey)}`,
    );
  }

  lines[lines.length - 1] += ';';
  return lines.join('\n');
}

function tokenize(sql: string): Token[] | null {
  const tokens: Token[] = [];
  let index = 0;

  while (index < sql.length) {
    const char = sql[index]!;

    if (/\s/.test(char)) {
      index++;
      continue;
    }

    if (char === '`') {
      let cursor = index + 1;
      let value = '';
      let closed = false;

      while (cursor < sql.length) {
        const current = sql[cursor]!;
        if (current === '`') {
          if (sql[cursor + 1] === '`') {
            value += '`';
            cursor += 2;
            continue;
          }
          cursor++;
          closed = true;
          break;
        }
        value += current;
        cursor++;
      }

      if (!closed || !isValidIdentifierPart(value)) {
        return null;
      }

      tokens.push({ kind: 'quoted', value, upper: value.toUpperCase() });
      index = cursor;
      continue;
    }

    if (/[A-Za-z_]/.test(char)) {
      let cursor = index + 1;
      while (cursor < sql.length && /[A-Za-z0-9_$]/.test(sql[cursor]!)) {
        cursor++;
      }
      const value = sql.slice(index, cursor);
      tokens.push({ kind: 'word', value, upper: value.toUpperCase() });
      index = cursor;
      continue;
    }

    if (char === '.' || char === ',' || char === '=' || char === ';') {
      tokens.push({ kind: 'symbol', value: char, upper: char });
      index++;
      continue;
    }

    return null;
  }

  return tokens;
}

export function parseMultiSql(sql: string): SqlPlan | null {
  if (typeof sql !== 'string') {
    return null;
  }

  const tokens = tokenize(sql);
  if (!tokens || tokens.length === 0) {
    return null;
  }

  let position = 0;

  const peek = (): Token | undefined => tokens[position];

  const isKeyword = (keyword: string): boolean => {
    const token = peek();
    return token?.kind === 'word' && token.upper === keyword;
  };

  const isSymbol = (symbol: string): boolean => {
    const token = peek();
    return token?.kind === 'symbol' && token.value === symbol;
  };

  const consumeKeyword = (keyword: string): boolean => {
    if (isKeyword(keyword)) {
      position++;
      return true;
    }
    return false;
  };

  const consumeSymbol = (symbol: string): boolean => {
    if (isSymbol(symbol)) {
      position++;
      return true;
    }
    return false;
  };

  const parseIdentifier = (): string | null => {
    const token = peek();
    if (!token) {
      return null;
    }
    if (token.kind === 'quoted') {
      position++;
      return token.value;
    }
    if (token.kind === 'word' && !RESERVED_WORDS.has(token.upper)) {
      position++;
      return token.value;
    }
    return null;
  };

  const parseTable = (): SqlTable | null => {
    const catalog = parseIdentifier();
    if (catalog === null || !consumeSymbol('.')) {
      return null;
    }
    const database = parseIdentifier();
    if (database === null || !consumeSymbol('.')) {
      return null;
    }
    const table = parseIdentifier();
    if (table === null) {
      return null;
    }
    return { catalog, database, table };
  };

  const parseQualifiedReference = (): {
    alias: string;
    field: string;
  } | null => {
    const alias = parseIdentifier();
    if (alias === null || !consumeSymbol('.')) {
      return null;
    }
    const field = parseIdentifier();
    if (field === null) {
      return null;
    }
    return { alias, field };
  };

  if (!consumeKeyword('INSERT')) {
    return null;
  }

  let overwrite: boolean;
  if (consumeKeyword('OVERWRITE')) {
    overwrite = true;
  } else if (consumeKeyword('INTO')) {
    overwrite = false;
  } else {
    return null;
  }

  const target = parseTable();
  if (target === null || !consumeKeyword('SELECT')) {
    return null;
  }

  const selected: SelectItem[] = [];
  while (true) {
    const reference = parseQualifiedReference();
    if (reference === null) {
      return null;
    }

    let alias = '';
    if (consumeKeyword('AS')) {
      const explicitAlias = parseIdentifier();
      if (explicitAlias === null) {
        return null;
      }
      alias = explicitAlias;
    } else {
      const token = peek();
      if (token?.kind === 'quoted') {
        position++;
        alias = token.value;
      } else if (token?.kind === 'word' && !RESERVED_WORDS.has(token.upper)) {
        position++;
        alias = token.value;
      }
    }

    selected.push({
      sourceAlias: reference.alias,
      field: reference.field,
      alias,
    });

    if (consumeSymbol(',')) {
      continue;
    }
    break;
  }

  if (!consumeKeyword('FROM')) {
    return null;
  }

  const main = parseTable();
  if (main === null) {
    return null;
  }

  consumeKeyword('AS');
  const mainAlias = parseIdentifier();
  if (mainAlias === null) {
    return null;
  }

  const mainCatalog = main.catalog;
  if (target.catalog !== mainCatalog) {
    return null;
  }

  const aliasToIndex = new Map<string, number>();
  const registerAlias = (alias: string, tableIndex: number): boolean => {
    const key = alias.toLowerCase();
    if (aliasToIndex.has(key)) {
      return false;
    }
    aliasToIndex.set(key, tableIndex);
    return true;
  };

  if (!registerAlias(mainAlias, 0)) {
    return null;
  }

  const seenTables = new Set<string>([tableKey(main)]);
  const joins: SqlJoin[] = [];

  while (isKeyword('LEFT') || isKeyword('INNER')) {
    let joinType: 'LEFT' | 'INNER';
    if (consumeKeyword('LEFT')) {
      joinType = 'LEFT';
    } else {
      consumeKeyword('INNER');
      joinType = 'INNER';
    }

    if (!consumeKeyword('JOIN')) {
      return null;
    }

    const joinTable = parseTable();
    if (joinTable === null || joinTable.catalog !== mainCatalog) {
      return null;
    }

    const joinTableKey = tableKey(joinTable);
    if (seenTables.has(joinTableKey)) {
      return null;
    }
    seenTables.add(joinTableKey);

    consumeKeyword('AS');
    const joinAlias = parseIdentifier();
    if (joinAlias === null) {
      return null;
    }

    const joinIndex = joins.length + 1;
    if (!registerAlias(joinAlias, joinIndex)) {
      return null;
    }

    if (!consumeKeyword('ON')) {
      return null;
    }

    const first = parseQualifiedReference();
    if (first === null || !consumeSymbol('=')) {
      return null;
    }
    const second = parseQualifiedReference();
    if (second === null) {
      return null;
    }

    const firstIndex = aliasToIndex.get(first.alias.toLowerCase());
    const secondIndex = aliasToIndex.get(second.alias.toLowerCase());
    if (firstIndex === undefined || secondIndex === undefined) {
      return null;
    }

    let left: number;
    let leftKey: string;
    let rightKey: string;

    if (firstIndex === joinIndex && secondIndex < joinIndex) {
      left = secondIndex;
      leftKey = second.field;
      rightKey = first.field;
    } else if (secondIndex === joinIndex && firstIndex < joinIndex) {
      left = firstIndex;
      leftKey = first.field;
      rightKey = second.field;
    } else {
      return null;
    }

    joins.push({
      table: joinTable,
      type: joinType,
      left,
      leftKey,
      rightKey,
    });
  }

  if (joins.length === 0) {
    return null;
  }

  if (seenTables.has(tableKey(target))) {
    return null;
  }

  if (consumeSymbol(';')) {
    // A single optional terminator is accepted; anything after it is rejected.
  }

  if (position !== tokens.length) {
    return null;
  }

  const columns: SqlColumn[] = [];
  const seenOutputs = new Set<string>();

  for (const item of selected) {
    const source = aliasToIndex.get(item.sourceAlias.toLowerCase());
    if (source === undefined) {
      return null;
    }

    const outputName = item.alias === '' ? item.field : item.alias;
    if (seenOutputs.has(outputName)) {
      return null;
    }
    seenOutputs.add(outputName);

    columns.push({ source, field: item.field, alias: item.alias });
  }

  return {
    main,
    joins,
    columns,
    target,
    overwrite,
  };
}
