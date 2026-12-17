package server

import (
	"fmt"
	"testing"

	"github.com/jae-jae/genkan/internal/store"
)

func TestWidgetStackREST(t *testing.T) {
	e := setup(t)
	admin := e.admin()
	ws2Body := `{"name":"Second"}`
	var ws2 map[string]any
	admin.mustJSON("POST", "/api/workspaces", ws2Body, &ws2)
	ws2ID := ws2["id"].(string)

	admin.mustJSON("POST", "/api/plugins", jsonBody(map[string]any{"source": demoPlugin}), nil)

	createWidget := func() string {
		var w map[string]any
		admin.mustJSON("POST", "/api/widgets", `{"plugin":"demo","widget":"w","config":{"label":"L"}}`, &w)
		return w["id"].(string)
	}
	w1 := createWidget()
	w2 := createWidget()
	w3 := createWidget()

	// Auth & CSRF checks
	anon := e.anon()
	if code, _ := anon.do("POST", "/api/widgets/stack", fmt.Sprintf(`{"source_id":%q,"target_id":%q}`, w2, w1)); code != 401 {
		t.Fatalf("anon stack = %d, want 401", code)
	}
	e.st.UpdateSettings(store.SettingsPatch{GuestAccess: ptr(true)})
	guest := e.anon()
	if code, _ := guest.do("POST", "/api/widgets/stack", fmt.Sprintf(`{"source_id":%q,"target_id":%q}`, w2, w1)); code != 403 {
		t.Fatalf("guest stack = %d, want 403", code)
	}
	if code, _ := guest.do("PATCH", "/api/widgets/stacks/someid", `{"dissolve":true}`); code != 403 {
		t.Fatalf("guest patch stack = %d, want 403", code)
	}
	noCSRF := e.admin()
	noCSRF.csrf = false
	if code, _ := noCSRF.do("POST", "/api/widgets/stack", fmt.Sprintf(`{"source_id":%q,"target_id":%q}`, w2, w1)); code != 403 {
		t.Fatalf("noCSRF stack = %d, want 403", code)
	}
	if code, _ := noCSRF.do("PATCH", "/api/widgets/stacks/someid", `{"dissolve":true}`); code != 403 {
		t.Fatalf("noCSRF patch stack = %d, want 403", code)
	}

	// Error codes on POST /api/widgets/stack
	if code, _ := admin.do("POST", "/api/widgets/stack", `{"source_id":"","target_id":"x"}`); code != 400 {
		t.Errorf("empty source_id = %d, want 400", code)
	}
	if code, _ := admin.do("POST", "/api/widgets/stack", fmt.Sprintf(`{"source_id":%q,"target_id":%q}`, w1, w1)); code != 400 {
		t.Errorf("self stack = %d, want 400", code)
	}
	if code, _ := admin.do("POST", "/api/widgets/stack", fmt.Sprintf(`{"source_id":"missing","target_id":%q}`, w1)); code != 404 {
		t.Errorf("missing widget = %d, want 404", code)
	}

	// Stack w2 onto w1
	var stackResp struct {
		StackID string           `json:"stack_id"`
		Widgets []map[string]any `json:"widgets"`
	}
	admin.mustJSON("POST", "/api/widgets/stack", fmt.Sprintf(`{"source_id":%q,"target_id":%q}`, w2, w1), &stackResp)
	if stackResp.StackID == "" || len(stackResp.Widgets) != 2 {
		t.Fatalf("stack resp: %+v", stackResp)
	}
	if stackResp.Widgets[0]["id"] != w1 || stackResp.Widgets[1]["id"] != w2 {
		t.Fatalf("stack order: %+v", stackResp.Widgets)
	}
	sid := stackResp.StackID

	// Stacking already-stacked pair -> 400
	if code, _ := admin.do("POST", "/api/widgets/stack", fmt.Sprintf(`{"source_id":%q,"target_id":%q}`, w1, w2)); code != 400 {
		t.Errorf("same stack = %d, want 400", code)
	}

	// Stack w3 onto stack
	var stackResp3 struct {
		StackID string           `json:"stack_id"`
		Widgets []map[string]any `json:"widgets"`
	}
	admin.mustJSON("POST", "/api/widgets/stack", fmt.Sprintf(`{"source_id":%q,"target_id":%q}`, w3, w1), &stackResp3)
	if stackResp3.StackID != sid || len(stackResp3.Widgets) != 3 {
		t.Fatalf("stack w3: %+v", stackResp3)
	}

	// PATCH /api/widgets/stacks/{stackId} errors
	if code, _ := admin.do("PATCH", "/api/widgets/stacks/missing", `{"interval":10}`); code != 404 {
		t.Errorf("missing stack = %d, want 404", code)
	}
	if code, _ := admin.do("PATCH", "/api/widgets/stacks/"+sid, `{"order":["missing"]}`); code != 400 {
		t.Errorf("bad order = %d, want 400", code)
	}

	// PATCH /api/widgets/stacks/{stackId} success
	var patchResp struct {
		Widgets []map[string]any `json:"widgets"`
	}
	admin.mustJSON("PATCH", "/api/widgets/stacks/"+sid, fmt.Sprintf(`{"order":[%q,%q,%q],"interval":12,"w":6,"h":300,"workspace_id":%q}`, w3, w1, w2, ws2ID), &patchResp)
	if len(patchResp.Widgets) != 3 || patchResp.Widgets[0]["id"] != w3 || patchResp.Widgets[0]["stack_interval"] != float64(12) || patchResp.Widgets[0]["w"] != float64(6) || patchResp.Widgets[0]["h"] != float64(300) || patchResp.Widgets[0]["workspace_id"] != ws2ID {
		t.Fatalf("patch stack resp: %+v", patchResp)
	}

	// Bootstrap response (both admin and guest) includes stack fields
	for _, cl := range []*client{admin, guest} {
		var boot struct {
			Widgets []map[string]any `json:"widgets"`
		}
		cl.mustJSON("GET", "/api/bootstrap", "", &boot)
		if len(boot.Widgets) != 3 {
			t.Fatalf("bootstrap widgets: %+v", boot.Widgets)
		}
		for _, w := range boot.Widgets {
			if w["stack_id"] != sid || w["stack_interval"] != float64(12) {
				t.Fatalf("bootstrap widget missing stack fields: %+v", w)
			}
		}
	}

	// Exceed MaxStackSize (10) -> 409
	count := len(patchResp.Widgets)
	for count < store.MaxStackSize {
		nw := createWidget()
		var sr struct {
			Widgets []map[string]any `json:"widgets"`
		}
		admin.mustJSON("POST", "/api/widgets/stack", fmt.Sprintf(`{"source_id":%q,"target_id":%q}`, nw, w1), &sr)
		count = len(sr.Widgets)
	}
	overflow := createWidget()
	if code, _ := admin.do("POST", "/api/widgets/stack", fmt.Sprintf(`{"source_id":%q,"target_id":%q}`, overflow, w1)); code != 409 {
		t.Errorf("overflow stack = %d, want 409", code)
	}

	// Dissolve
	var dissolveResp struct {
		Widgets []map[string]any `json:"widgets"`
	}
	admin.mustJSON("PATCH", "/api/widgets/stacks/"+sid, `{"dissolve":true}`, &dissolveResp)
	if len(dissolveResp.Widgets) != store.MaxStackSize {
		t.Fatalf("dissolve count = %d", len(dissolveResp.Widgets))
	}
	for _, w := range dissolveResp.Widgets {
		if w["stack_id"] != nil {
			t.Fatalf("expected stack_id omitted after dissolve: %+v", w)
		}
	}
}
