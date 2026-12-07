"""Drive the packaged sidecar's MCP bridge over JSON Lines with a fake Archery server.

Checks:
  - mcp/tools lists twelve tools; only sql_workflow_audit is write-scoped;
  - mcp/call binds a lifecycle and dispatches metadata / query / SQL ticket tools;
  - slow_query_logs reads /slowquery/review/ and filters the page by search;
  - write SQL is rejected before any HTTP request reaches Archery;
  - sql_workflow_audit honors the connection read-only flag, and a write-enabled
    connection can pass or reject a ticket;
  - unknown tools are rejected.

Usage:
  python3 scripts/probe-mcp.py --exe backend/bin/dbx-plugin-archery
"""

import argparse
import json
import subprocess
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import parse_qs

QUERY_CALLS = 0
SLOW_QUERY_CALLS = 0
LAST_SLOW_FORM = {}
WORKFLOW_ACTIONS = {"passed": 0, "cancel": 0}


class FakeArchery(BaseHTTPRequestHandler):
    def log_message(self, *args):  # silence
        pass

    def _send(self, payload, code=200, cookies=(), content_type="application/json", headers=()):
        body = json.dumps(payload).encode() if not isinstance(payload, bytes) else payload
        self.send_response(code)
        self.send_header("Content-Type", content_type)
        for cookie in cookies:
            self.send_header("Set-Cookie", cookie)
        for name, value in headers:
            self.send_header(name, value)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        if self.path.startswith("/login/"):
            self._send({}, content_type="text/html", cookies=("csrftoken=fake-csrf; Path=/",))
            return
        if self.path.startswith("/api/info"):
            self._send({"archery": {"version": "1.14.0"}})
            return
        if self.path.startswith("/group/user_all_instances/"):
            self._send(
                {
                    "status": 0,
                    "msg": "ok",
                    "data": [
                        {"id": 1, "instance_name": "fake-mysql", "type": "master", "db_type": "mysql"}
                    ],
                }
            )
            return
        if self.path.startswith("/query/querylog/"):
            self._send({"total": 1, "rows": [{"id": 1, "sql_content": "SELECT 1"}]})
            return
        if self.path.startswith("/query/userprivileges/"):
            self._send({"status": 0, "msg": "ok", "data": []})
            return
        if self.path.startswith("/detail/"):
            self._send(
                b"<html><head><title>fake ticket</title></head><body></body></html>",
                content_type="text/html",
            )
            return
        if self.path.startswith("/sqlworkflow/detail_content/"):
            self._send(
                {
                    "rows": [
                        {
                            "sequence": "1",
                            "stage": "audit",
                            "stagestatus": "ok",
                            "errlevel": 0,
                            "errormessage": "",
                            "sql": "SELECT 1",
                            "affected_rows": 1,
                        }
                    ]
                }
            )
            return
        self._send({"detail": "not found"}, 404)

    def do_POST(self):
        global QUERY_CALLS, SLOW_QUERY_CALLS, LAST_SLOW_FORM
        length = int(self.headers.get("Content-Length", 0))
        body = self.rfile.read(length).decode("utf-8", "replace")
        if self.path.startswith("/authenticate/"):
            self._send({"status": 0, "msg": "ok", "data": None}, cookies=("sessionid=sess; Path=/",))
            return
        if self.path.startswith("/query/"):
            QUERY_CALLS += 1
            self._send(
                {
                    "status": 0,
                    "msg": "ok",
                    "data": {
                        "column_list": ["probe"],
                        "column_type": ["INT"],
                        "rows": [[1]],
                        "query_time": 0.01,
                        "affected_rows": 0,
                    },
                }
            )
            return
        if self.path.startswith("/slowquery/review/"):
            SLOW_QUERY_CALLS += 1
            LAST_SLOW_FORM = {key: values[0] for key, values in parse_qs(body).items()}
            # 模拟阿里云 RDS 分支：忽略 search，由 sidecar 对当前页二次过滤。
            self._send(
                {
                    "status": 0,
                    "msg": "ok",
                    "total": 2,
                    "PageSize": 20,
                    "PageNumber": 1,
                    "rows": [
                        {
                            "SQLId": "hash-1",
                            "SQLText": "select * from common_action where id = 1",
                            "DBName": "demo",
                            "CreateTime": "2026-11-27",
                            "MySQLTotalExecutionCounts": 10,
                        },
                        {
                            "SQLId": "hash-2",
                            "SQLText": "select * from other_table",
                            "DBName": "demo",
                            "CreateTime": "2026-11-27",
                            "MySQLTotalExecutionCounts": 5,
                        },
                    ],
                }
            )
            return
        if self.path.startswith("/sqlworkflow_list/"):
            self._send(
                {
                    "total": 1,
                    "rows": [
                        {
                            "id": 1,
                            "workflow_name": "fake-release",
                            "engineer_display": "tester",
                            "status": "workflow_manreviewing",
                            "is_backup": False,
                            "create_time": "2026-11-27 10:00:00",
                            "instance__instance_name": "fake-mysql",
                            "db_name": "demo",
                            "group_name": "fake-group",
                            "syntax_type": 0,
                            "export_format": "",
                        }
                    ],
                }
            )
            return
        if self.path.startswith("/workflow/list/"):
            self._send(
                {
                    "total": 1,
                    "rows": [
                        {
                            "audit_id": 11,
                            "workflow_type": 2,
                            "workflow_title": "fake-release",
                            "create_user_display": "tester",
                            "create_time": "2026-11-27 10:00:00",
                            "current_status": 0,
                            "group_name": "fake-group",
                            "current_audit": "DBA",
                            "audit_auth_groups": "DBA",
                        }
                    ],
                }
            )
            return
        if self.path.startswith("/passed/"):
            WORKFLOW_ACTIONS["passed"] += 1
            self._send({}, code=302, headers=(("Location", "/sqlworkflow_list/"),))
            return
        if self.path.startswith("/cancel/"):
            WORKFLOW_ACTIONS["cancel"] += 1
            self._send({}, code=302, headers=(("Location", "/sqlworkflow_list/"),))
            return
        self._send({"status": 0, "msg": "ok", "data": {}})


def call(proc, message):
    proc.stdin.write(json.dumps(message) + "\n")
    proc.stdin.flush()
    line = proc.stdout.readline().strip()
    return json.loads(line) if line else {}


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--exe", required=True)
    args = parser.parse_args()

    server = ThreadingHTTPServer(("127.0.0.1", 0), FakeArchery)
    threading.Thread(target=server.serve_forever, daemon=True).start()
    port = server.server_address[1]

    proc = subprocess.Popen(
        [args.exe],
        stdin=subprocess.PIPE,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        text=True,
        encoding="utf-8",
        errors="replace",
    )
    def lifecycle(connection_id, read_only):
        return {
            "connection": {
                "id": connection_id,
                "name": "Archery",
                "host": "127.0.0.1",
                "port": port,
                "username": "tester",
                "password": "secret",
                "external_config": {"scheme": "http", "read_only": read_only},
            },
            "runtime": {"host": "127.0.0.1", "port": port},
        }

    read_lifecycle = lifecycle("conn-1", True)
    write_lifecycle = lifecycle("conn-2", False)
    checks = []

    def mcp_call(tool, arguments, life=None):
        return call(
            proc,
            {
                "jsonrpc": "2.0",
                "id": 99,
                "method": "mcp/call",
                "params": {"tool": tool, "arguments": arguments, "lifecycle": life or read_lifecycle},
            },
        )

    try:
        init = call(
            proc,
            {
                "jsonrpc": "2.0",
                "id": 1,
                "method": "plugin/initialize",
                "params": {"host": {"protocolVersions": [1]}},
            },
        )
        checks.append(("initialize", "result" in init))

        tools = call(proc, {"jsonrpc": "2.0", "id": 2, "method": "mcp/tools", "params": {}})
        tool_list = tools.get("result", {}).get("tools", [])
        names = {tool.get("name") for tool in tool_list}
        annotations = {tool.get("name"): tool.get("annotations", {}) for tool in tool_list}
        write_names = {name for name, ann in annotations.items() if ann.get("readOnlyHint") is not True}
        checks.append(("12 tools listed", len(tool_list) == 12))
        checks.append(("only sql_workflow_audit is write-scoped", write_names == {"sql_workflow_audit"}))
        checks.append(
            (
                "write tool is destructive",
                annotations.get("sql_workflow_audit", {}).get("destructiveHint") is True,
            )
        )
        checks.append(("query tool present", "query" in names))
        checks.append(("slow query tool present", "slow_query_logs" in names))
        checks.append(
            (
                "audit tools present",
                {"sql_workflows", "sql_workflow_detail", "workflow_todos", "sql_workflow_audit"} <= names,
            )
        )
        checks.append(
            (
                "all tools declare connectionId",
                all("connectionId" in tool.get("inputSchema", {}).get("properties", {}) for tool in tool_list),
            )
        )

        instances = mcp_call("list_instances", {"connectionId": "conn-1"})
        instances_text = instances.get("result", {}).get("content", [{}])[0].get("text", "")
        checks.append(("list_instances returns fake instance", "fake-mysql" in instances_text))

        before = QUERY_CALLS
        query = mcp_call(
            "query",
            {
                "connectionId": "conn-1",
                "instanceName": "fake-mysql",
                "dbName": "demo",
                "sql": "SELECT 1 AS probe",
            },
        )
        query_text = query.get("result", {}).get("content", [{}])[0].get("text", "")
        checks.append(("query reaches Archery", QUERY_CALLS == before + 1))
        checks.append(("query returns rows", '"rows"' in query_text))

        before = QUERY_CALLS
        write = mcp_call(
            "query",
            {
                "connectionId": "conn-1",
                "instanceName": "fake-mysql",
                "dbName": "demo",
                "sql": "DROP TABLE users",
            },
        )
        checks.append(("write SQL is an error", write.get("result", {}).get("isError") is True))
        checks.append(("write SQL never reaches Archery", QUERY_CALLS == before))

        slow = mcp_call(
            "slow_query_logs",
            {
                "connectionId": "conn-1",
                "instanceName": "fake-mysql",
                "dbName": "demo",
                "startDate": "2026-11-25",
                "endDate": "2026-11-27",
                "search": "common_action",
            },
        )
        slow_text = slow.get("result", {}).get("content", [{}])[0].get("text", "")
        checks.append(("slow_query_logs reaches Archery", SLOW_QUERY_CALLS == 1))
        checks.append(
            (
                "slow_query_logs sends filters",
                LAST_SLOW_FORM.get("instance_name") == "fake-mysql"
                and LAST_SLOW_FORM.get("StartTime") == "2026-11-25"
                and LAST_SLOW_FORM.get("EndTime") == "2026-11-27"
                and LAST_SLOW_FORM.get("db_name") == "demo",
            )
        )
        checks.append(
            (
                "slow_query_logs filters current page",
                slow.get("result", {}).get("isError") is not True
                and "common_action" in slow_text
                and "other_table" not in slow_text
                and '"filteredCount":1' in slow_text,
            )
        )

        slow_missing = mcp_call("slow_query_logs", {"connectionId": "conn-1"})
        checks.append(
            (
                "slow_query_logs requires instanceName",
                slow_missing.get("result", {}).get("isError") is True,
            )
        )
        checks.append(("invalid slow query never reaches Archery", SLOW_QUERY_CALLS == 1))

        workflows = mcp_call("sql_workflows", {"connectionId": "conn-1"})
        workflows_text = workflows.get("result", {}).get("content", [{}])[0].get("text", "")
        checks.append(("sql_workflows returns ticket", "fake-release" in workflows_text))

        detail = mcp_call("sql_workflow_detail", {"connectionId": "conn-1", "workflowId": 1})
        detail_text = detail.get("result", {}).get("content", [{}])[0].get("text", "")
        checks.append(
            ("sql_workflow_detail returns review rows", "reviewRows" in detail_text and "SELECT 1" in detail_text)
        )

        todos = mcp_call("workflow_todos", {"connectionId": "conn-1"})
        todos_text = todos.get("result", {}).get("content", [{}])[0].get("text", "")
        checks.append(("workflow_todos returns auditId", '"auditId":11' in todos_text))

        before_actions = dict(WORKFLOW_ACTIONS)
        audit_readonly = mcp_call(
            "sql_workflow_audit",
            {"connectionId": "conn-1", "workflowId": 1, "action": "pass"},
        )
        checks.append(
            (
                "audit blocked on read-only connection",
                audit_readonly.get("result", {}).get("isError") is True,
            )
        )
        checks.append(("read-only audit never reaches Archery", WORKFLOW_ACTIONS == before_actions))

        reject_missing = mcp_call(
            "sql_workflow_audit",
            {"connectionId": "conn-2", "workflowId": 1, "action": "reject"},
            write_lifecycle,
        )
        checks.append(
            (
                "reject without remark is an error",
                reject_missing.get("result", {}).get("isError") is True,
            )
        )
        checks.append(("reject without remark never reaches Archery", WORKFLOW_ACTIONS == before_actions))

        audit_pass = mcp_call(
            "sql_workflow_audit",
            {"connectionId": "conn-2", "workflowId": 1, "action": "pass", "remark": "ok"},
            write_lifecycle,
        )
        checks.append(("audit pass succeeds", audit_pass.get("result", {}).get("isError") is not True))
        checks.append(("audit pass hits /passed/", WORKFLOW_ACTIONS["passed"] == before_actions["passed"] + 1))

        audit_reject = mcp_call(
            "sql_workflow_audit",
            {"connectionId": "conn-2", "workflowId": 1, "action": "reject", "remark": "bad"},
            write_lifecycle,
        )
        checks.append(("audit reject succeeds", audit_reject.get("result", {}).get("isError") is not True))
        checks.append(("audit reject hits /cancel/", WORKFLOW_ACTIONS["cancel"] == before_actions["cancel"] + 1))

        unknown = mcp_call("drop_everything", {"connectionId": "conn-1"})
        checks.append(("unknown tool is an error", unknown.get("result", {}).get("isError") is True))

        for name, ok in checks:
            print(("PASS " if ok else "FAIL ") + name)
        print("PROBE", "PASS" if all(ok for _, ok in checks) else "FAIL")
        raise SystemExit(0 if all(ok for _, ok in checks) else 1)
    finally:
        proc.kill()
        server.shutdown()


if __name__ == "__main__":
    main()
