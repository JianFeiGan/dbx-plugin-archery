import { describe, expect, it } from "vitest";
import { pruneTabTargets } from "./state";

function savedTabs() {
  return [
    { instanceName: "demo-mysql-rw", dbName: "demo-db", sql: "select 1" },
    { instanceName: "demo_mysql", dbName: "demo_mysql", sql: "select 2" },
    { instanceName: "", dbName: "", sql: "select 3" },
  ];
}

describe("pruneTabTargets", () => {
  it("保留当前环境存在的实例目标", () => {
    const tabs = savedTabs();
    const result = pruneTabTargets(tabs, ["demo-mysql-rw", "demo_mysql"]);
    expect(result.dropped).toBe(0);
    expect(result.tabs).toBe(tabs);
    expect(result.tabs.map((tab) => tab.instanceName)).toEqual([
      "demo-mysql-rw",
      "demo_mysql",
      "",
    ]);
  });

  it("清掉不属于当前环境的实例与库，但保留 SQL", () => {
    const result = pruneTabTargets(savedTabs(), ["demo_mysql"]);
    expect(result.dropped).toBe(1);
    expect(result.tabs[0]).toEqual({ instanceName: "", dbName: "", sql: "select 1" });
    expect(result.tabs[1]).toEqual({
      instanceName: "demo_mysql",
      dbName: "demo_mysql",
      sql: "select 2",
    });
  });

  it("实例清单为空时不动任何页签，避免误清", () => {
    const tabs = savedTabs();
    const result = pruneTabTargets(tabs, []);
    expect(result.dropped).toBe(0);
    expect(result.tabs).toBe(tabs);
  });

  it("没有目标的页签不计入清除数", () => {
    const tabs = [{ instanceName: "", dbName: "", sql: "select 3" }];
    const result = pruneTabTargets(tabs, ["demo_mysql"]);
    expect(result.dropped).toBe(0);
    expect(result.tabs).toBe(tabs);
  });
});
