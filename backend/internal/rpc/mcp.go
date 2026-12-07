package rpc

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

const (
	mcpToolListInstances     = "list_instances"
	mcpToolListResources     = "list_resources"
	mcpToolDescribeTable     = "describe_table"
	mcpToolTableDictionary   = "table_dictionary"
	mcpToolQuery             = "query"
	mcpToolQueryLogs         = "query_logs"
	mcpToolSlowQueryLogs     = "slow_query_logs"
	mcpToolMyPrivileges      = "my_privileges"
	mcpToolSQLWorkflows      = "sql_workflows"
	mcpToolSQLWorkflowDetail = "sql_workflow_detail"
	mcpToolWorkflowTodos     = "workflow_todos"
	mcpToolSQLWorkflowAudit  = "sql_workflow_audit"
	mcpAccessRead            = "read"
	mcpAccessWrite           = "write"
)

type mcpToolSpec struct {
	Name        string
	Description string
	Schema      map[string]any
	Access      string
}

func mcpToolSpecs() []mcpToolSpec {
	return []mcpToolSpec{
		{
			Name:        mcpToolListInstances,
			Description: "列出当前 Archery 账号可用的数据库实例（只读）。返回实例 ID、名称、主从类型和数据库类型。",
			Schema:      mcpSchema(nil),
		},
		{
			Name:        mcpToolListResources,
			Description: "列出 Archery 实例下的资源（只读）。resourceType=database 返回库列表；schema/table/column 依次需要 dbName、tbName。",
			Schema: mcpSchema(map[string]any{
				"instanceName": mcpStringProp("Archery 实例名称，通常先用 list_instances 获取。"),
				"instanceId":   mcpIntProp("Archery 实例 ID，可与 instanceName 二选一。", 0, 0),
				"resourceType": mcpEnumProp("资源类型：database（库）、schema、table（表）、column（列）。", "database", "schema", "table", "column"),
				"dbName":       mcpStringProp("数据库名；查表或列时必填。"),
				"schemaName":   mcpStringProp("schema 名；PostgreSQL 等库使用，MySQL 可留空。"),
				"tbName":       mcpStringProp("表名；查列时必填。"),
			}, "instanceName", "resourceType"),
		},
		{
			Name:        mcpToolDescribeTable,
			Description: "查看单表结构（只读）。优先返回 SHOW CREATE TABLE 的 DDL，取不到时回退到列/索引信息。",
			Schema: mcpSchema(map[string]any{
				"instanceName": mcpStringProp("Archery 实例名称。"),
				"instanceId":   mcpIntProp("Archery 实例 ID，可与 instanceName 二选一。", 0, 0),
				"dbName":       mcpStringProp("数据库名。"),
				"tbName":       mcpStringProp("表名。"),
				"schemaName":   mcpStringProp("schema 名；MySQL 可留空。"),
			}, "instanceName", "dbName", "tbName"),
		},
		{
			Name:        mcpToolTableDictionary,
			Description: "读取指定库的数据字典（只读）：表名与表注释；账号没有数据字典菜单权限时返回 commentAvailable=false。",
			Schema: mcpSchema(map[string]any{
				"instanceName": mcpStringProp("Archery 实例名称。"),
				"instanceId":   mcpIntProp("Archery 实例 ID，可与 instanceName 二选一。", 0, 0),
				"dbName":       mcpStringProp("数据库名。"),
				"dbType":       mcpStringProp("数据库类型（mysql/mongo/redis 等），用于选择字典接口。"),
			}, "instanceName", "dbName"),
		},
		{
			Name: mcpToolQuery,
			Description: "执行单条只读 SQL。仅允许 SELECT/SHOW/DESC/EXPLAIN/WITH；" +
				"禁止写操作、多语句、SELECT ... FOR UPDATE、LOCK IN SHARE MODE、INTO OUTFILE/DUMPFILE。",
			Schema: mcpSchema(map[string]any{
				"instanceName": mcpStringProp("Archery 实例名称。"),
				"instanceId":   mcpIntProp("Archery 实例 ID，可与 instanceName 二选一。", 0, 0),
				"dbName":       mcpStringProp("要查询的数据库名。"),
				"sql":          mcpStringProp("单条只读 SQL，例如 SELECT * FROM orders LIMIT 10。"),
				"schemaName":   mcpStringProp("schema 名；MySQL 可留空。"),
				"tbName":       mcpStringProp("表名；部分 Archery 版本用于审计上下文，可留空。"),
				"limitNum":     mcpIntProp("返回行数上限；缺省使用连接配置的默认值，最大 10000。", 1, 10000),
			}, "instanceName", "dbName", "sql"),
		},
		{
			Name:        mcpToolQueryLogs,
			Description: "分页查看 Archery 查询历史（只读），可按关键字、收藏、日期范围筛选。",
			Schema: mcpSchema(map[string]any{
				"limit":     mcpIntProp("返回条数，默认 20，最大 200。", 1, 200),
				"offset":    mcpIntProp("偏移量，用于分页。", 0, 0),
				"search":    mcpStringProp("按 SQL 内容或实例名搜索。"),
				"star":      mcpBoolProp("只看收藏的查询历史。"),
				"startDate": mcpStringProp("开始日期，格式 YYYY-MM-DD。"),
				"endDate":   mcpStringProp("结束日期，格式 YYYY-MM-DD。"),
			}),
		},
		{
			Name:        mcpToolSlowQueryLogs,
			Description: "分页查看 Archery 慢查日志（只读）。按实例、日期范围、库名筛选；search 对 SQL 文本做过滤，阿里云 RDS 不支持服务端搜索时由 sidecar 扫描当前页及后续页（最多 10 页）二次过滤。",
			Schema: mcpSchema(map[string]any{
				"instanceName": mcpStringProp("Archery 实例名称，来自 list_instances。"),
				"startDate":    mcpStringProp("开始日期，格式 YYYY-MM-DD；缺省为 7 天前。"),
				"endDate":      mcpStringProp("结束日期，格式 YYYY-MM-DD；缺省为今天。"),
				"dbName":       mcpStringProp("数据库名，可留空表示全部库。"),
				"search":       mcpStringProp("SQL 文本/DB/指纹关键字。"),
				"limit":        mcpIntProp("返回条数，默认 20，最大 200。", 1, 200),
				"offset":       mcpIntProp("偏移量，用于分页。", 0, 0),
				"sortName":     mcpStringProp("排序字段，默认 MySQLTotalExecutionCounts。"),
				"sortOrder":    mcpEnumProp("排序方向：desc 或 asc。", "desc", "asc"),
			}, "instanceName"),
		},
		{
			Name:        mcpToolMyPrivileges,
			Description: "查看当前 Archery 账号的查询权限（只读），包括实例、库表范围和有效时间。",
			Schema:      mcpSchema(nil),
		},
		{
			Name: mcpToolSQLWorkflows,
			Description: "分页查看 SQL 上线工单（只读）。audit=true 时只返回当前需要我审核的工单；" +
				"返回行的 id 即审核用的 workflowId。",
			Schema: mcpSchema(map[string]any{
				"limit":       mcpIntProp("返回条数，默认 20，最大 200。", 1, 200),
				"offset":      mcpIntProp("偏移量，用于分页。", 0, 0),
				"search":      mcpStringProp("按工单名或发起人搜索。"),
				"status":      mcpStringProp("工单状态，例如 workflow_manreviewing、workflow_finish。"),
				"instanceId":  mcpIntProp("按实例 ID 筛选。", 1, 0),
				"groupId":     mcpIntProp("按资源组 ID 筛选。", 1, 0),
				"startDate":   mcpStringProp("开始日期，格式 YYYY-MM-DD；需与 endDate 同时提供。"),
				"endDate":     mcpStringProp("结束日期，格式 YYYY-MM-DD；需与 startDate 同时提供。"),
				"syntaxTypes": mcpStringArrayProp("SQL 类型筛选，例如 [\"sql\", \"dml\"]。"),
				"audit":       mcpBoolProp("为 true 时只返回当前需要我审核的工单。"),
			}),
		},
		{
			Name:        mcpToolSQLWorkflowDetail,
			Description: "查看 SQL 上线工单详情（只读）：审批流、工单信息、审核结果行与最后操作信息。",
			Schema: mcpSchema(map[string]any{
				"workflowId": mcpIntProp("工单 ID，来自 sql_workflows 返回行的 id。", 1, 0),
			}, "workflowId"),
		},
		{
			Name: mcpToolWorkflowTodos,
			Description: "分页查看待办列表（只读）。返回 auditId、工单类型、标题、申请人等；" +
				"审核 SQL 上线工单建议用 sql_workflows(audit=true) 获取 workflowId。",
			Schema: mcpSchema(map[string]any{
				"limit":        mcpIntProp("返回条数，默认 20，最大 200。", 1, 200),
				"offset":       mcpIntProp("偏移量，用于分页。", 0, 0),
				"search":       mcpStringProp("按工单标题搜索。"),
				"workflowType": mcpIntProp("工单类型：0=全部，1=查询权限，2=SQL 上线，3=数据归档。", 0, 3),
			}),
		},
		{
			Name: mcpToolSQLWorkflowAudit,
			Description: "审核 SQL 上线工单（写操作）：action=pass 通过，action=reject 驳回；驳回时 remark 必填。" +
				"需要连接未开启只读模式，且 Archery 账号具有 sql.sql_review 权限。",
			Access: mcpAccessWrite,
			Schema: mcpSchema(map[string]any{
				"workflowId": mcpIntProp("工单 ID，来自 sql_workflows 返回行的 id。", 1, 0),
				"action":     mcpEnumProp("审核动作：pass=通过，reject=驳回。", "pass", "reject"),
				"remark":     mcpStringProp("审核备注；驳回时必填。"),
			}, "workflowId", "action"),
		},
	}
}

func mcpToolDefinitions() []map[string]any {
	specs := mcpToolSpecs()
	definitions := make([]map[string]any, 0, len(specs))
	for _, spec := range specs {
		readOnly := spec.Access != mcpAccessWrite
		annotations := map[string]any{"readOnlyHint": readOnly}
		if !readOnly {
			annotations["destructiveHint"] = true
			annotations["idempotentHint"] = false
		}
		definitions = append(definitions, map[string]any{
			"name":        spec.Name,
			"description": spec.Description,
			"inputSchema": spec.Schema,
			"annotations": annotations,
		})
	}
	return definitions
}

var mcpToolNames = func() map[string]struct{} {
	names := make(map[string]struct{})
	for _, spec := range mcpToolSpecs() {
		names[spec.Name] = struct{}{}
	}
	return names
}()

func mcpSchema(properties map[string]any, required ...string) map[string]any {
	props := map[string]any{
		"connectionId": mcpStringProp("DBX 连接 ID，由宿主自动注入；调用方无需填写。"),
	}
	for key, value := range properties {
		props[key] = value
	}
	schema := map[string]any{
		"type":       "object",
		"properties": props,
	}
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema
}

func mcpStringProp(description string) map[string]any {
	return map[string]any{"type": "string", "description": description}
}

func mcpIntProp(description string, minimum, maximum int) map[string]any {
	prop := map[string]any{"type": "integer", "description": description}
	if maximum > 0 {
		prop["minimum"] = minimum
		prop["maximum"] = maximum
	} else if minimum > 0 {
		prop["minimum"] = minimum
	}
	return prop
}

func mcpBoolProp(description string) map[string]any {
	return map[string]any{"type": "boolean", "description": description}
}

func mcpEnumProp(description string, values ...string) map[string]any {
	return map[string]any{"type": "string", "description": description, "enum": values}
}

func mcpStringArrayProp(description string) map[string]any {
	return map[string]any{
		"type":        "array",
		"description": description,
		"items":       map[string]any{"type": "string"},
	}
}

// mcpToolsResult 是 DBX 宿主发现插件 MCP 工具时调用的 mcp/tools 返回值。
func mcpToolsResult() map[string]any {
	return map[string]any{"tools": mcpToolDefinitions()}
}

// mcpCall 是外部 dbx MCP 服务器的调用入口。宿主会下发：
//   - tool：mcp/tools 中声明的工具名；
//   - arguments：调用参数（含宿主注入的 connectionId）；
//   - lifecycle：由宿主根据已保存连接生成的连接生命周期（含凭据，仅进程内使用）。
//
// 这里只做白名单分发，绝不把 tool 当作任意 RPC 方法名透传。
func (s *Service) mcpCall(ctx context.Context, request Request) (any, *Error) {
	tool := strings.TrimSpace(request.Tool)
	if _, known := mcpToolNames[tool]; !known {
		return mcpErrorResult(fmt.Sprintf("未知的 MCP 工具: %s", tool)), nil
	}

	var args Request
	if len(bytes.TrimSpace(request.Arguments)) > 0 {
		if err := json.Unmarshal(request.Arguments, &args); err != nil {
			return mcpErrorResult("参数格式错误: " + err.Error()), nil
		}
	}

	// 写语句和锁读在建立连接前就拒绝，避免无意义的登录与审计噪音。
	if tool == mcpToolQuery {
		sql := strings.TrimSpace(args.SQLContent)
		if sql == "" {
			sql = strings.TrimSpace(args.SQLText)
		}
		if err := validateReadOnlySQL(sql); err != nil {
			return mcpErrorResult(err.Error()), nil
		}
		args.SQLContent = sql
		args.SQLText = ""
	}

	if lifecycle := bytes.TrimSpace(request.Lifecycle); len(lifecycle) > 0 && string(lifecycle) != "null" {
		var connection Request
		if err := json.Unmarshal(lifecycle, &connection); err != nil {
			return mcpErrorResult("连接生命周期参数格式错误: " + err.Error()), nil
		}
		connection.ConnectionID = firstNonEmpty(connection.ConnectionID, connection.Connection.ID, args.ConnectionID)
		connected, connectErr := s.connect(ctx, connection)
		if connectErr != nil {
			return mcpErrorResult(connectErr.Message), nil
		}
		if result, ok := connected.(map[string]any); ok {
			if pending, _ := result["pendingTwofa"].(bool); pending {
				return mcpErrorResult("Archery 账号需要 2FA 验证：请在 DBX 中打开该 Archery 连接并完成验证码后重试"), nil
			}
		}
		if args.ConnectionID == "" {
			args.ConnectionID = connection.ConnectionID
		}
	}

	if args.ConnectionID == "" {
		if onlyID, _ := s.onlySession(); onlyID != "" {
			args.ConnectionID = onlyID
		}
	}
	if args.ConnectionID == "" {
		return mcpErrorResult("缺少 Archery 连接：请先在 DBX 中打开该 Archery 连接，再调用本工具"), nil
	}

	// 审核是写操作：沿用连接自身的只读模式开关，不因 MCP 调用而绕过。
	if tool == mcpToolSQLWorkflowAudit {
		client, sessionErr := s.session(args.ConnectionID)
		if sessionErr != nil {
			return mcpErrorResult(sessionErr.Message), nil
		}
		if client.ReadOnly() {
			return mcpErrorResult("read_only: 当前连接处于只读模式，已阻止审核操作；如需审核请在连接配置中关闭只读模式"), nil
		}
	}

	switch tool {
	case mcpToolListInstances:
		return mcpDispatchResult(s.instances(ctx, args))
	case mcpToolListResources:
		return mcpDispatchResult(s.resources(ctx, args))
	case mcpToolDescribeTable:
		return mcpDispatchResult(s.describe(ctx, args))
	case mcpToolTableDictionary:
		return mcpDispatchResult(s.dictTables(ctx, args))
	case mcpToolQuery:
		return mcpDispatchResult(s.query(ctx, args))
	case mcpToolQueryLogs:
		return mcpDispatchResult(s.queryLogs(ctx, args))
	case mcpToolSlowQueryLogs:
		return mcpDispatchResult(s.slowQueryLogs(ctx, args))
	case mcpToolMyPrivileges:
		return mcpDispatchResult(s.myPrivileges(ctx, args))
	case mcpToolSQLWorkflows:
		return mcpDispatchResult(s.sqlWorkflows(ctx, args))
	case mcpToolSQLWorkflowDetail:
		return mcpDispatchResult(s.sqlWorkflowDetail(ctx, args))
	case mcpToolWorkflowTodos:
		return mcpDispatchResult(s.workflowTodos(ctx, args))
	case mcpToolSQLWorkflowAudit:
		return mcpDispatchResult(s.sqlWorkflowAudit(ctx, args))
	default:
		return mcpErrorResult(fmt.Sprintf("未实现的 MCP 工具: %s", tool)), nil
	}
}

func mcpDispatchResult(result any, rpcErr *Error) (any, *Error) {
	if rpcErr != nil {
		return mcpErrorResult(rpcErr.Message), nil
	}
	return mcpTextResult(result), nil
}

// mcpTextResult 返回 MCP CallToolResult 形状，宿主会原样转成 MCP 响应。
func mcpTextResult(value any) map[string]any {
	text := "{}"
	if value != nil {
		if data, err := json.Marshal(value); err == nil {
			text = string(data)
		}
	}
	return map[string]any{
		"content": []map[string]any{{"type": "text", "text": text}},
	}
}

func mcpErrorResult(message string) map[string]any {
	return map[string]any{
		"content": []map[string]any{{"type": "text", "text": message}},
		"isError": true,
	}
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
