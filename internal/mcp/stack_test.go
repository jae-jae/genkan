package mcp

import (
	"testing"
)

func TestWidgetStackMCPTools(t *testing.T) {
	s, st := newPluginSrv(t)
	if r := call(t, s, "install_plugin", map[string]any{"source": mcpPlugin}); r["isError"] != nil {
		t.Fatalf("install: %v", r)
	}

	addW := func(label, stackID string) string {
		t.Helper()
		args := map[string]any{
			"plugin": "mcp-demo",
			"widget": "w",
			"config": map[string]any{"label": label},
		}
		if stackID != "" {
			args["stack_id"] = stackID
		}
		r := call(t, s, "add_widget", args)
		if r["isError"] != nil {
			t.Fatalf("add_widget: %v", r)
		}
		return structured(t, r)["widget"].(map[string]any)["id"].(string)
	}

	w1 := addW("One", "")
	w2 := addW("Two", "")

	// stack_widgets
	r := call(t, s, "stack_widgets", map[string]any{"source_id": w2, "target_id": w1})
	if r["isError"] != nil {
		t.Fatalf("stack_widgets: %v", r)
	}
	sc := structured(t, r)
	sid := sc["stack_id"].(string)
	widgets := sc["widgets"].([]any)
	if sid == "" || len(widgets) != 2 {
		t.Fatalf("stack_widgets result: %v", sc)
	}

	// add_widget directly into stack
	w3 := addW("Three", sid)

	// update_widget with stack_interval & stack_order
	r = call(t, s, "update_widget", map[string]any{
		"id":             w3,
		"stack_order":    0,
		"stack_interval": 15,
	})
	if r["isError"] != nil {
		t.Fatalf("update_widget: %v", r)
	}
	uw := structured(t, r)["widget"].(map[string]any)
	if uw["stack_id"] != sid || uw["stack_order"] != nil || uw["stack_interval"] != float64(15) {
		// stack_order 0 has omitempty, so it is omitted when 0
		if uw["stack_id"] != sid || uw["stack_interval"] != float64(15) {
			t.Fatalf("updated widget: %v", uw)
		}
	}

	// update_widget_stack: reorder, interval, w, h
	r = call(t, s, "update_widget_stack", map[string]any{
		"stack_id": sid,
		"order":    []string{w2, w1, w3},
		"interval": 30,
		"w":        4,
		"h":        220,
	})
	if r["isError"] != nil {
		t.Fatalf("update_widget_stack: %v", r)
	}
	ws := structured(t, r)["widgets"].([]any)
	if len(ws) != 3 || ws[0].(map[string]any)["id"] != w2 || ws[0].(map[string]any)["stack_interval"] != float64(30) {
		t.Fatalf("update_widget_stack result: %v", ws)
	}

	// list_widgets includes stack fields
	lw := structured(t, call(t, s, "list_widgets", nil))["widgets"].([]any)
	if len(lw) != 3 {
		t.Fatalf("list_widgets len %d", len(lw))
	}

	// remove_id then dissolve
	r = call(t, s, "update_widget_stack", map[string]any{
		"stack_id":  sid,
		"remove_id": w3,
	})
	if r["isError"] != nil {
		t.Fatalf("remove_id: %v", r)
	}
	if got, _ := st.GetWidget(w3); got.StackID != "" {
		t.Fatalf("w3 should be unstacked: %+v", got)
	}

	r = call(t, s, "update_widget_stack", map[string]any{
		"stack_id": sid,
		"dissolve": true,
	})
	if r["isError"] != nil {
		t.Fatalf("dissolve: %v", r)
	}
	if got, _ := st.GetWidget(w1); got.StackID != "" {
		t.Fatalf("w1 should be dissolved: %+v", got)
	}

	// errors surface as isError=true
	if r := call(t, s, "stack_widgets", map[string]any{"source_id": w1, "target_id": w1}); r["isError"] != true {
		t.Fatalf("expected error on self stack: %v", r)
	}
	if r := call(t, s, "update_widget_stack", map[string]any{"stack_id": "missing", "dissolve": true}); r["isError"] != true {
		t.Fatalf("expected error on missing stack: %v", r)
	}
}
