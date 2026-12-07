package rpc

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

type mcpToolMeta struct {
	Toolset string `json:"toolset"`
	Access  string `json:"access"`
}

func TestMCPToolsDeclaredInManifest(t *testing.T) {
	raw, err := os.ReadFile("../../../manifest.json")
	if err != nil {
		t.Skipf("manifest.json not available: %v", err)
	}
	type mcpContribution struct {
		Type          string                 `json:"type"`
		ExternalTools bool                   `json:"external_tools"`
		AITools       *bool                  `json:"ai_tools"`
		Tools         map[string]mcpToolMeta `json:"tools"`
	}
	var manifest struct {
		Contributions []mcpContribution `json:"contributions"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatalf("parse manifest: %v", err)
	}

	var mcp *mcpContribution
	for i := range manifest.Contributions {
		if manifest.Contributions[i].Type == "mcp" {
			mcp = &manifest.Contributions[i]
			break
		}
	}
	if mcp == nil {
		t.Fatal("manifest has no mcp contribution")
	}
	if !mcp.ExternalTools {
		t.Fatal("mcp.external_tools must be true")
	}
	if mcp.AITools != nil && !*mcp.AITools {
		t.Fatal("mcp.ai_tools must not be false: built-in AI tools should stay available")
	}

	specs := mcpToolSpecs()
	if len(mcp.Tools) != len(specs) {
		t.Fatalf("manifest declares %d tools, sidecar lists %d", len(mcp.Tools), len(specs))
	}
	for _, spec := range specs {
		tool, ok := mcp.Tools[spec.Name]
		if !ok {
			t.Errorf("tool %q is listed by mcp/tools but missing from manifest.tools", spec.Name)
			continue
		}
		wantAccess := spec.Access
		if wantAccess == "" {
			wantAccess = mcpAccessRead
		}
		if tool.Access != wantAccess {
			t.Errorf("tool %q access=%q in manifest, want %q", spec.Name, tool.Access, wantAccess)
		}
	}
}

func TestMCPToolAnnotationsAndConnectionBinding(t *testing.T) {
	specs := make(map[string]mcpToolSpec)
	for _, spec := range mcpToolSpecs() {
		specs[spec.Name] = spec
	}
	for _, definition := range mcpToolDefinitions() {
		name, _ := definition["name"].(string)
		spec := specs[name]
		wantReadOnly := spec.Access != mcpAccessWrite
		annotations, _ := definition["annotations"].(map[string]any)
		if readOnly, _ := annotations["readOnlyHint"].(bool); readOnly != wantReadOnly {
			t.Errorf("tool %q readOnlyHint=%v, want %v", name, readOnly, wantReadOnly)
		}
		if !wantReadOnly {
			if destructive, _ := annotations["destructiveHint"].(bool); !destructive {
				t.Errorf("write tool %q must declare destructiveHint=true", name)
			}
		}
		schema, _ := definition["inputSchema"].(map[string]any)
		properties, _ := schema["properties"].(map[string]any)
		if _, ok := properties["connectionId"]; !ok {
			t.Errorf("tool %q must declare connectionId so the host binds a saved connection", name)
		}
	}
}

func TestMCPCallRejectsUnknownTool(t *testing.T) {
	service := NewService()
	result, rpcErr := service.mcpCall(context.Background(), Request{Tool: "drop_everything"})
	if rpcErr != nil {
		t.Fatalf("mcpCall returned rpc error: %v", rpcErr)
	}
	if isError, _ := result.(map[string]any)["isError"].(bool); !isError {
		t.Fatalf("unknown tool must be a tool error, got %#v", result)
	}
}

func TestMCPCallRejectsWriteSQLBeforeConnecting(t *testing.T) {
	service := NewService()
	args, _ := json.Marshal(map[string]any{
		"connectionId": "conn-1",
		"instanceName": "prod",
		"dbName":       "app",
		"sql":          "DROP TABLE users",
	})
	result, rpcErr := service.mcpCall(context.Background(), Request{Tool: mcpToolQuery, Arguments: args})
	if rpcErr != nil {
		t.Fatalf("mcpCall returned rpc error: %v", rpcErr)
	}
	payload, _ := result.(map[string]any)
	if isError, _ := payload["isError"].(bool); !isError {
		t.Fatalf("write SQL must be a tool error, got %#v", result)
	}
	text := mcpResultText(payload)
	if !strings.Contains(text, "只读模式禁止") && !strings.Contains(text, "只允许") {
		t.Fatalf("unexpected error text: %q", text)
	}
}

func TestMCPCallRequiresConnectionAfterSQLCheck(t *testing.T) {
	service := NewService()
	args, _ := json.Marshal(map[string]any{
		"instanceName": "prod",
		"dbName":       "app",
		"sql":          "SELECT 1",
	})
	result, rpcErr := service.mcpCall(context.Background(), Request{Tool: mcpToolQuery, Arguments: args})
	if rpcErr != nil {
		t.Fatalf("mcpCall returned rpc error: %v", rpcErr)
	}
	payload, _ := result.(map[string]any)
	if isError, _ := payload["isError"].(bool); !isError {
		t.Fatalf("missing connection must be a tool error, got %#v", result)
	}
	if text := mcpResultText(payload); !strings.Contains(text, "缺少 Archery 连接") {
		t.Fatalf("unexpected error text: %q", text)
	}
}

func TestMCPCallAuditRequiresConnection(t *testing.T) {
	service := NewService()
	args, _ := json.Marshal(map[string]any{
		"workflowId": 1,
		"action":     "pass",
	})
	result, rpcErr := service.mcpCall(context.Background(), Request{Tool: mcpToolSQLWorkflowAudit, Arguments: args})
	if rpcErr != nil {
		t.Fatalf("mcpCall returned rpc error: %v", rpcErr)
	}
	payload, _ := result.(map[string]any)
	if isError, _ := payload["isError"].(bool); !isError {
		t.Fatalf("missing connection must be a tool error, got %#v", result)
	}
	if text := mcpResultText(payload); !strings.Contains(text, "缺少 Archery 连接") {
		t.Fatalf("unexpected error text: %q", text)
	}
}

func mcpResultText(payload map[string]any) string {
	content, _ := payload["content"].([]map[string]any)
	if len(content) == 0 {
		return ""
	}
	text, _ := content[0]["text"].(string)
	return text
}
