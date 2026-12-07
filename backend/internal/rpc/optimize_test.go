package rpc

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestOptimizeSqlAdvisorReturnsReport(t *testing.T) {
	fake := newRPCFake(t, rpcFakeOptions{
		sqlAdvisor: map[string]any{"status": 0, "msg": "ok", "data": "建议添加索引 idx_a"},
	})
	service := NewService()
	ctx := context.Background()
	if _, err := service.Handle(ctx, "connection/connect", connectParams(t, fake, nil)); err != nil {
		t.Fatalf("connect: %+v", err)
	}

	result, rpcErr := service.Handle(ctx, "archery/optimizeSqlAdvisor", json.RawMessage(
		`{"connectionId":"conn-1","instanceName":"prod","dbName":"shop","sql":"select * from orders","verbose":2}`,
	))
	if rpcErr != nil {
		t.Fatalf("optimizeSqlAdvisor: %+v", rpcErr)
	}
	payload := result.(map[string]any)
	if report, _ := payload["report"].(string); !strings.Contains(report, "idx_a") {
		t.Fatalf("report = %v", payload["report"])
	}
	form := fake.sqlAdvisorReq
	if form.Get("instance_name") != "prod" || form.Get("db_name") != "shop" {
		t.Fatalf("instance/db not forwarded: %v", form)
	}
	if form.Get("sql_content") != "select * from orders" || form.Get("verbose") != "2" {
		t.Fatalf("sql/verbose not forwarded: %v", form)
	}
}

func TestOptimizeSqlAdvisorRequiresInstance(t *testing.T) {
	fake := newRPCFake(t, rpcFakeOptions{sqlAdvisor: map[string]any{"status": 0, "data": ""}})
	service := NewService()
	ctx := context.Background()
	if _, err := service.Handle(ctx, "connection/connect", connectParams(t, fake, nil)); err != nil {
		t.Fatalf("connect: %+v", err)
	}

	_, rpcErr := service.Handle(ctx, "archery/optimizeSqlAdvisor", json.RawMessage(
		`{"connectionId":"conn-1","sql":"select 1"}`,
	))
	if rpcErr == nil || !strings.Contains(rpcErr.Message, "instanceName") {
		t.Fatalf("expected instanceName error, got %+v", rpcErr)
	}
}

func TestOptimizeSqlTuningReturnsData(t *testing.T) {
	fake := newRPCFake(t, rpcFakeOptions{
		sqlTuning: map[string]any{
			"status": 0,
			"msg":    "ok",
			"data":   map[string]any{"sqltext": "select 1", "plan": []any{}},
		},
	})
	service := NewService()
	ctx := context.Background()
	if _, err := service.Handle(ctx, "connection/connect", connectParams(t, fake, nil)); err != nil {
		t.Fatalf("connect: %+v", err)
	}

	result, rpcErr := service.Handle(ctx, "archery/optimizeSqlTuning", json.RawMessage(
		`{"connectionId":"conn-1","instanceName":"prod","dbName":"shop","sqlContent":"select 1","options":["sql_plan"]}`,
	))
	if rpcErr != nil {
		t.Fatalf("optimizeSqlTuning: %+v", rpcErr)
	}
	data, _ := result.(map[string]any)["data"].(json.RawMessage)
	if !strings.Contains(string(data), `"sqltext"`) {
		t.Fatalf("data = %s", data)
	}
	if options := fake.sqlTuningReq["option[]"]; len(options) != 1 || options[0] != "sql_plan" {
		t.Fatalf("options not forwarded: %v", fake.sqlTuningReq)
	}
}
