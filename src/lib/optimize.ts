import type { Cell, QueryResult, SlowQueryPage } from "../types";

/**
 * 慢查日志的列优先级：阿里云 RDS 与本地 MySQL 的字段名不同，
 * 先放最常看的 SQL/库/耗时字段，其余字段按字典序追加，避免漏列。
 */
const PREFERRED_COLUMNS = [
  "SQLText",
  "DBName",
  "MySQLTotalExecutionCounts",
  "MySQLTotalExecutionTimes",
  "MySQLMaxExecutionTime",
  "MySQLAvgExecutionTime",
  "MySQLTotalRowExamined",
  "SQLId",
  "CreateTime",
];

function toCell(value: unknown): Cell {
  if (value === null || value === undefined) return null;
  if (typeof value === "string" || typeof value === "number" || typeof value === "boolean") {
    return value;
  }
  return JSON.stringify(value);
}

/** 把慢查日志的对象行转成结果网格；行/列都保留原始字段，不改写服务端数据。 */
export function slowQueryResult(page: SlowQueryPage | null): QueryResult | null {
  if (!page) return null;
  const seen = new Set<string>();
  const columns: string[] = [];
  for (const key of PREFERRED_COLUMNS) {
    if (page.rows.some((row) => key in row) && !seen.has(key)) {
      columns.push(key);
      seen.add(key);
    }
  }
  const extra = new Set<string>();
  for (const row of page.rows) {
    for (const key of Object.keys(row)) {
      if (!seen.has(key)) extra.add(key);
    }
  }
  columns.push(...Array.from(extra).sort((a, b) => a.localeCompare(b)));
  return {
    columns,
    rows: page.rows.map((row) => columns.map((key) => toCell(row[key]))),
    rowCount: page.total,
    affectedRows: 0,
    elapsedMs: 0,
    masked: false,
  };
}

/** SQLTuning 返回嵌套对象，统一按缩进 JSON 展示。 */
export function prettyJson(value: unknown): string {
  if (value === null || value === undefined) return "";
  if (typeof value === "string") return value;
  try {
    return JSON.stringify(value, null, 2);
  } catch {
    return String(value);
  }
}
