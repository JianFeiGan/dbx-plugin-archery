import { describe, expect, it } from "vitest";
import { prettyJson, slowQueryResult } from "./optimize";

describe("slowQueryResult", () => {
  it("keeps preferred columns first and appends the rest sorted", () => {
    const result = slowQueryResult({
      total: 2,
      rows: [
        { SQLText: "select 1", DBName: "shop", Zeta: 1, Alpha: "x" },
        { SQLText: "select 2", DBName: "shop", Extra: { a: 1 } },
      ],
    });
    expect(result?.columns).toEqual(["SQLText", "DBName", "Alpha", "Extra", "Zeta"]);
    expect(result?.rows[1][3]).toBe('{"a":1}');
    expect(result?.rowCount).toBe(2);
  });

  it("returns null for an empty page", () => {
    expect(slowQueryResult(null)).toBeNull();
    expect(slowQueryResult({ total: 0, rows: [] })?.columns).toEqual([]);
  });
});

describe("prettyJson", () => {
  it("formats objects and passes strings through", () => {
    expect(prettyJson({ a: 1 })).toBe('{\n  "a": 1\n}');
    expect(prettyJson("report")).toBe("report");
    expect(prettyJson(undefined)).toBe("");
  });
});
