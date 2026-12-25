package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func stackPtr[T any](v T) *T { return &v }

func TestClampStackInterval(t *testing.T) {
	cases := []struct {
		in, want int
	}{
		{-10, 0},
		{0, 0},
		{1, 3},
		{2, 3},
		{3, 3},
		{15, 15},
		{3600, 3600},
		{3601, 3600},
		{99999, 3600},
	}
	for _, tc := range cases {
		if got := ClampStackInterval(tc.in); got != tc.want {
			t.Errorf("ClampStackInterval(%d) = %d, want %d", tc.in, got, tc.want)
		}
	}
}

func TestStackWidgetsSingleAndMerge(t *testing.T) {
	s, _ := open(t)
	ws1 := firstWS(t, s)
	ws2, err := s.CreateWorkspace(WorkspaceInput{Name: "Second"})
	if err != nil {
		t.Fatal(err)
	}
	savePlugin(t, s, "plug")

	a, _ := s.CreateWidget(WidgetInput{Plugin: "plug", Widget: "w", WorkspaceID: ws1.ID, W: 4, H: 220})
	b, _ := s.CreateWidget(WidgetInput{Plugin: "plug", Widget: "w", WorkspaceID: ws2.ID, W: 2, H: 120})
	c, _ := s.CreateWidget(WidgetInput{Plugin: "plug", Widget: "w", WorkspaceID: ws2.ID, W: 6, H: 300})
	d, _ := s.CreateWidget(WidgetInput{Plugin: "plug", Widget: "w", WorkspaceID: ws2.ID, W: 2, H: 160})
	e, _ := s.CreateWidget(WidgetInput{Plugin: "plug", Widget: "w", WorkspaceID: ws1.ID, W: 2, H: 100})

	// single + single
	sid1, members, err := s.StackWidgets(b.ID, a.ID, StackSize{})
	if err != nil {
		t.Fatal(err)
	}
	if sid1 == "" || len(members) != 2 {
		t.Fatalf("stack 1: sid=%q members=%+v", sid1, members)
	}
	if members[0].ID != a.ID || members[1].ID != b.ID {
		t.Fatalf("order: %+v", members)
	}
	for idx, m := range members {
		if m.StackID != sid1 || m.StackOrder != idx || m.WorkspaceID != ws1.ID || m.W != 4 || m.H != 220 {
			t.Fatalf("member %d mismatch: %+v", idx, m)
		}
	}

	// stack + single (target is existing stack, source is single)
	sid2, members2, err := s.StackWidgets(c.ID, a.ID, StackSize{})
	if err != nil || sid2 != sid1 || len(members2) != 3 {
		t.Fatalf("single onto stack: sid=%q err=%v members=%+v", sid2, err, members2)
	}
	if members2[0].ID != a.ID || members2[1].ID != b.ID || members2[2].ID != c.ID {
		t.Fatalf("order after single onto stack: %+v", members2)
	}

	// second stack (d + e)
	sidOther, _, err := s.StackWidgets(e.ID, d.ID, StackSize{})
	if err != nil {
		t.Fatal(err)
	}

	// stack + stack: merge sid1 onto sidOther (target=d's stack, source=a's stack)
	mergedID, merged, err := s.StackWidgets(b.ID, d.ID, StackSize{})
	if err != nil {
		t.Fatal(err)
	}
	if mergedID != sidOther || len(merged) != 5 {
		t.Fatalf("stack+stack: id=%q (want %q), len=%d", mergedID, sidOther, len(merged))
	}
	wantOrder := []string{d.ID, e.ID, a.ID, b.ID, c.ID}
	for idx, m := range merged {
		if m.ID != wantOrder[idx] || m.StackOrder != idx || m.WorkspaceID != ws2.ID || m.W != 2 || m.H != 160 {
			t.Fatalf("merged[%d]: got %+v, want id=%s", idx, m, wantOrder[idx])
		}
	}

	// error cases: missing, self, same stack
	if _, _, err := s.StackWidgets("nope", a.ID, StackSize{}); ErrKind(err) != KindNotFound {
		t.Errorf("missing source: %v", err)
	}
	if _, _, err := s.StackWidgets(a.ID, "nope", StackSize{}); ErrKind(err) != KindNotFound {
		t.Errorf("missing target: %v", err)
	}
	if _, _, err := s.StackWidgets(a.ID, a.ID, StackSize{}); ErrKind(err) != KindInvalid {
		t.Errorf("self stack: %v", err)
	}
	if _, _, err := s.StackWidgets(a.ID, d.ID, StackSize{}); ErrKind(err) != KindInvalid {
		t.Errorf("same stack: %v", err)
	}
}

func TestStackMaxSizeAndCreateInStack(t *testing.T) {
	s, _ := open(t)
	ws := firstWS(t, s)
	savePlugin(t, s, "plug")

	w1, _ := s.CreateWidget(WidgetInput{Plugin: "plug", Widget: "w", WorkspaceID: ws.ID, W: 4, H: 200})
	w2, _ := s.CreateWidget(WidgetInput{Plugin: "plug", Widget: "w", WorkspaceID: ws.ID})
	sid, _, err := s.StackWidgets(w2.ID, w1.ID, StackSize{})
	if err != nil {
		t.Fatal(err)
	}

	// unknown stack_id in CreateWidget
	if _, err := s.CreateWidget(WidgetInput{Plugin: "plug", Widget: "w", StackID: "missing"}); ErrKind(err) != KindNotFound {
		t.Errorf("CreateWidget missing stack: %v", err)
	}

	// fill up to MaxStackSize (10)
	for i := 2; i < MaxStackSize; i++ {
		wi, err := s.CreateWidget(WidgetInput{Plugin: "plug", Widget: "w", StackID: sid})
		if err != nil {
			t.Fatalf("CreateWidget %d: %v", i, err)
		}
		if wi.StackID != sid || wi.StackOrder != i || wi.WorkspaceID != ws.ID || wi.W != 4 || wi.H != 200 {
			t.Fatalf("created in stack %d: %+v", i, wi)
		}
	}

	// 11th via CreateWidget must conflict
	if _, err := s.CreateWidget(WidgetInput{Plugin: "plug", Widget: "w", StackID: sid}); ErrKind(err) != KindConflict {
		t.Errorf("11th CreateWidget: %v", err)
	}

	// 11th via StackWidgets must conflict
	extra, _ := s.CreateWidget(WidgetInput{Plugin: "plug", Widget: "w", WorkspaceID: ws.ID})
	if _, _, err := s.StackWidgets(extra.ID, w1.ID, StackSize{}); ErrKind(err) != KindConflict {
		t.Errorf("11th StackWidgets: %v", err)
	}
}

func TestUpdateStackAndDissolve(t *testing.T) {
	s, _ := open(t)
	ws1 := firstWS(t, s)
	ws2, _ := s.CreateWorkspace(WorkspaceInput{Name: "Two"})
	savePlugin(t, s, "plug")

	w1, _ := s.CreateWidget(WidgetInput{Plugin: "plug", Widget: "w", WorkspaceID: ws1.ID})
	w2, _ := s.CreateWidget(WidgetInput{Plugin: "plug", Widget: "w", WorkspaceID: ws1.ID})
	w3, _ := s.CreateWidget(WidgetInput{Plugin: "plug", Widget: "w", WorkspaceID: ws1.ID})
	// w1=0, w2=1, w3=2 sort
	sid, _, err := s.StackWidgets(w2.ID, w1.ID, StackSize{})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.StackWidgets(w3.ID, w1.ID, StackSize{}); err != nil {
		t.Fatal(err)
	}

	if _, err := s.UpdateStack("nope", WidgetStackPatch{}); ErrKind(err) != KindNotFound {
		t.Errorf("missing stack: %v", err)
	}
	if _, err := s.UpdateStack(sid, WidgetStackPatch{Order: []string{"bogus"}}); ErrKind(err) != KindInvalid {
		t.Errorf("bad order id: %v", err)
	}
	if _, err := s.UpdateStack(sid, WidgetStackPatch{WorkspaceID: stackPtr("nope")}); ErrKind(err) != KindNotFound {
		t.Errorf("bad workspace: %v", err)
	}
	if _, err := s.UpdateStack(sid, WidgetStackPatch{RemoveID: "bogus"}); ErrKind(err) != KindNotFound {
		t.Errorf("missing remove_id: %v", err)
	}

	// Update order, interval (clamped 1 -> 3), w (clamped 9 -> 6), h (clamped 40 -> 80), workspace_id
	updated, err := s.UpdateStack(sid, WidgetStackPatch{
		Order:       []string{w3.ID, w1.ID}, // w2 unlisted -> goes last
		Interval:    stackPtr(1),
		W:           stackPtr(9),
		H:           stackPtr(40),
		WorkspaceID: stackPtr(ws2.ID),
	})
	if err != nil {
		t.Fatal(err)
	}
	wantIDs := []string{w3.ID, w1.ID, w2.ID}
	for i, w := range updated {
		if w.ID != wantIDs[i] || w.StackOrder != i || w.StackInterval != MinStackInterval || w.W != MaxWidgetW || w.H != MinWidgetH || w.WorkspaceID != ws2.ID {
			t.Fatalf("updated[%d]: %+v", i, w)
		}
	}

	// Dissolve: preserves relative grid Sort ordered by former StackOrder (w3 < w1 < w2)
	dissolved, err := s.UpdateStack(sid, WidgetStackPatch{Dissolve: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(dissolved) != 3 {
		t.Fatalf("dissolved len %d", len(dissolved))
	}
	for _, w := range dissolved {
		if w.StackID != "" || w.StackOrder != 0 || w.StackInterval != 0 {
			t.Fatalf("not cleared on dissolve: %+v", w)
		}
	}
	gotW3, _ := s.GetWidget(w3.ID)
	gotW1, _ := s.GetWidget(w1.ID)
	gotW2, _ := s.GetWidget(w2.ID)
	if !(gotW3.Sort < gotW1.Sort && gotW1.Sort < gotW2.Sort) {
		t.Fatalf("dissolve sort order not preserved: w3=%d w1=%d w2=%d", gotW3.Sort, gotW1.Sort, gotW2.Sort)
	}

	// RemoveID auto-dissolve when <= 1 left
	sid2, _, _ := s.StackWidgets(w2.ID, w1.ID, StackSize{})
	afterRemove, err := s.UpdateStack(sid2, WidgetStackPatch{RemoveID: w1.ID})
	if err != nil || len(afterRemove) != 2 {
		t.Fatalf("remove_id: len=%d err=%v", len(afterRemove), err)
	}
	for _, w := range afterRemove {
		if w.StackID != "" || w.StackOrder != 0 || w.StackInterval != 0 {
			t.Fatalf("expected auto-dissolve on both widgets, got %+v", w)
		}
	}
}

func TestUpdateWidgetSyncsStack(t *testing.T) {
	s, _ := open(t)
	ws1 := firstWS(t, s)
	ws2, _ := s.CreateWorkspace(WorkspaceInput{Name: "Two"})
	savePlugin(t, s, "plug")

	w1, _ := s.CreateWidget(WidgetInput{Plugin: "plug", Widget: "w", WorkspaceID: ws1.ID})
	w2, _ := s.CreateWidget(WidgetInput{Plugin: "plug", Widget: "w", WorkspaceID: ws1.ID})
	w3, _ := s.CreateWidget(WidgetInput{Plugin: "plug", Widget: "w", WorkspaceID: ws1.ID})
	sid, _, _ := s.StackWidgets(w2.ID, w1.ID, StackSize{})
	_, _, _ = s.StackWidgets(w3.ID, w1.ID, StackSize{})

	// Patching w, h, workspace_id, stack_interval on one member syncs to all
	if _, err := s.UpdateWidget(w2.ID, WidgetPatch{
		W:             stackPtr(6),
		H:             stackPtr(240),
		WorkspaceID:   stackPtr(ws2.ID),
		StackInterval: stackPtr(15),
		StackOrder:    stackPtr(0), // move w2 from 1 -> 0
	}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{w1.ID, w2.ID, w3.ID} {
		g, _ := s.GetWidget(id)
		if g.W != 6 || g.H != 240 || g.WorkspaceID != ws2.ID || g.StackInterval != 15 {
			t.Fatalf("widget %s not synced: %+v", id, g)
		}
	}
	g2, _ := s.GetWidget(w2.ID)
	g1, _ := s.GetWidget(w1.ID)
	g3, _ := s.GetWidget(w3.ID)
	if g2.StackOrder != 0 || g1.StackOrder != 1 || g3.StackOrder != 2 {
		t.Fatalf("stack orders after move to 0: w2=%d w1=%d w3=%d", g2.StackOrder, g1.StackOrder, g3.StackOrder)
	}

	// Move w2 from 0 -> 2 (end)
	if _, err := s.UpdateWidget(w2.ID, WidgetPatch{StackOrder: stackPtr(2)}); err != nil {
		t.Fatal(err)
	}
	g1, _ = s.GetWidget(w1.ID)
	g3, _ = s.GetWidget(w3.ID)
	g2, _ = s.GetWidget(w2.ID)
	if g1.StackOrder != 0 || g3.StackOrder != 1 || g2.StackOrder != 2 {
		t.Fatalf("stack orders after move to 2: w1=%d w3=%d w2=%d", g1.StackOrder, g3.StackOrder, g2.StackOrder)
	}

	// Leaving stack via StackID = ""
	empty := ""
	if g, err := s.UpdateWidget(w3.ID, WidgetPatch{StackID: &empty}); err != nil || g.StackID != "" || g.StackOrder != 0 || g.StackInterval != 0 {
		t.Fatalf("leave stack: %+v %v", g, err)
	}
	// Remaining 2 stay stacked
	if g, _ := s.GetWidget(w1.ID); g.StackID != sid {
		t.Fatalf("expected remaining 2 to stay stacked: %+v", g)
	}
	// Moving w1 out dissolves w2 automatically
	if _, err := s.UpdateWidget(w1.ID, WidgetPatch{StackID: &empty}); err != nil {
		t.Fatal(err)
	}
	if g, _ := s.GetWidget(w2.ID); g.StackID != "" || g.StackOrder != 0 || g.StackInterval != 0 {
		t.Fatalf("expected auto-dissolve of w2: %+v", g)
	}
}

func TestStackAutoDissolveOnDeletes(t *testing.T) {
	s, _ := open(t)
	ws1 := firstWS(t, s)
	ws2, _ := s.CreateWorkspace(WorkspaceInput{Name: "Temp"})
	savePlugin(t, s, "plug-a")
	savePlugin(t, s, "plug-b")

	// DeleteWidget auto-dissolve
	a1, _ := s.CreateWidget(WidgetInput{Plugin: "plug-a", Widget: "w", WorkspaceID: ws1.ID})
	a2, _ := s.CreateWidget(WidgetInput{Plugin: "plug-a", Widget: "w", WorkspaceID: ws1.ID})
	_, _, _ = s.StackWidgets(a2.ID, a1.ID, StackSize{})
	if err := s.DeleteWidget(a2.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetWidget(a1.ID); got.StackID != "" || got.StackOrder != 0 || got.StackInterval != 0 {
		t.Fatalf("DeleteWidget did not auto-dissolve: %+v", got)
	}

	// DeletePlugin auto-dissolve (stack across two plugins)
	b1, _ := s.CreateWidget(WidgetInput{Plugin: "plug-b", Widget: "w", WorkspaceID: ws1.ID})
	_, _, _ = s.StackWidgets(b1.ID, a1.ID, StackSize{})
	if err := s.DeletePlugin("plug-b"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetWidget(a1.ID); got.StackID != "" || got.StackOrder != 0 || got.StackInterval != 0 {
		t.Fatalf("DeletePlugin did not auto-dissolve: %+v", got)
	}

	// DeleteWorkspace removes stack widgets cleanly
	c1, _ := s.CreateWidget(WidgetInput{Plugin: "plug-a", Widget: "w", WorkspaceID: ws2.ID})
	c2, _ := s.CreateWidget(WidgetInput{Plugin: "plug-a", Widget: "w", WorkspaceID: ws2.ID})
	_, _, _ = s.StackWidgets(c2.ID, c1.ID, StackSize{})
	if err := s.DeleteWorkspace(ws2.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.GetWidget(c1.ID); ok {
		t.Fatal("c1 should be deleted with workspace")
	}
	if _, ok := s.GetWidget(c2.ID); ok {
		t.Fatal("c2 should be deleted with workspace")
	}
}

func TestLegacyGenkanJSONWithoutStackFieldsAndNormalization(t *testing.T) {
	dir := t.TempDir()
	// Old schema 2 genkan.json written before stack fields existed
	legacy := `{
  "schema": 2,
  "auth": {"password_hash": "", "session_secret": "` + strings.Repeat("a", 64) + `", "api_token": "gk_test"},
  "settings": {"title": "Genkan", "sort_mode": "frequency", "guest_access": false, "search_engine": "https://www.google.com/search?q=%s", "open_in_new_tab": true, "health_interval": 60, "show_clock": true, "update_check": true, "plugins_seeded": []},
  "workspaces": [{"id": "w1", "name": "Home", "icon": "lucide:house", "wallpaper": "preset:dusk", "sort": 0}, {"id": "w2", "name": "Work", "icon": "lucide:briefcase", "wallpaper": "preset:dusk", "sort": 1}],
  "categories": [],
  "links": [],
  "plugins": [{"id": "plug", "enabled": true, "lang": "js", "config": {}, "installed_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z", "source_url": ""}],
  "widgets": [
    {"id": "wg1", "plugin": "plug", "widget": "w", "workspace_id": "w1", "config": {}, "sort": 0, "w": 4, "h": 200},
    {"id": "wg2", "plugin": "plug", "widget": "w", "workspace_id": "w1", "config": {}, "sort": 1, "w": 2, "h": 0, "stack_id": "solo", "stack_order": 5, "stack_interval": 10},
    {"id": "wg3", "plugin": "plug", "widget": "w", "workspace_id": "w1", "config": {}, "sort": 2, "w": 4, "h": 250, "stack_id": "stk1", "stack_order": 10, "stack_interval": 1},
    {"id": "wg4", "plugin": "plug", "widget": "w", "workspace_id": "w2", "config": {}, "sort": 3, "w": 2, "h": 100, "stack_id": "stk1", "stack_order": 20, "stack_interval": 9999}
  ]
}`
	if err := os.WriteFile(filepath.Join(dir, "genkan.json"), []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	wg1, _ := s.GetWidget("wg1")
	if wg1.StackID != "" || wg1.StackOrder != 0 || wg1.StackInterval != 0 {
		t.Fatalf("legacy unstacked widget: %+v", wg1)
	}
	wg2, _ := s.GetWidget("wg2")
	if wg2.StackID != "" || wg2.StackOrder != 0 || wg2.StackInterval != 0 {
		t.Fatalf("1-member stack should dissolve on load: %+v", wg2)
	}
	wg3, _ := s.GetWidget("wg3")
	wg4, _ := s.GetWidget("wg4")
	if wg3.StackID != "stk1" || wg3.StackOrder != 0 || wg3.StackInterval != MinStackInterval {
		t.Fatalf("wg3 normalized: %+v", wg3)
	}
	if wg4.StackID != "stk1" || wg4.StackOrder != 1 || wg4.WorkspaceID != "w1" || wg4.W != 4 || wg4.H != 250 || wg4.StackInterval != MinStackInterval {
		t.Fatalf("wg4 should sync lead properties: %+v", wg4)
	}
	// omitempty check on unstacked widget JSON
	raw, _ := json.Marshal(wg1)
	if strings.Contains(string(raw), "stack_id") || strings.Contains(string(raw), "stack_order") || strings.Contains(string(raw), "stack_interval") {
		t.Fatalf("unstacked widget JSON should omit stack fields: %s", raw)
	}
}

func TestStackExportImportReplaceAndMerge(t *testing.T) {
	s1, _ := open(t)
	ws1 := firstWS(t, s1)
	savePlugin(t, s1, "plug")
	w1, _ := s1.CreateWidget(WidgetInput{Plugin: "plug", Widget: "w", WorkspaceID: ws1.ID, W: 4, H: 200})
	w2, _ := s1.CreateWidget(WidgetInput{Plugin: "plug", Widget: "w", WorkspaceID: ws1.ID})
	sid, _, err := s1.StackWidgets(w2.ID, w1.ID, StackSize{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s1.UpdateStack(sid, WidgetStackPatch{Interval: stackPtr(20)}); err != nil {
		t.Fatal(err)
	}
	exp := s1.Export()

	// Replace into fresh store preserves stack_id, stack_order, stack_interval
	s2, _ := open(t)
	if _, err := s2.ImportData("replace", exp); err != nil {
		t.Fatal(err)
	}
	ws := s2.Widgets()
	if len(ws) != 2 || ws[0].StackID != sid || ws[1].StackID != sid || ws[0].StackOrder != 0 || ws[1].StackOrder != 1 || ws[0].StackInterval != 20 {
		t.Fatalf("replace import: %+v", ws)
	}

	// Merge into s1 (which already has stack_id == sid) must remap StackID so stacks don't collide
	if _, err := s1.ImportData("merge", exp); err != nil {
		t.Fatal(err)
	}
	all := s1.Widgets()
	if len(all) != 4 {
		t.Fatalf("merge len = %d", len(all))
	}
	byStack := map[string][]WidgetInstance{}
	for _, w := range all {
		byStack[w.StackID] = append(byStack[w.StackID], w)
	}
	if len(byStack) != 2 || len(byStack[sid]) != 2 {
		t.Fatalf("merge must create distinct stack_id, got %+v", byStack)
	}

	// Import with dropped plugin dissolves 1-widget stack + sanitizes invalid StackID
	badExp := Export{
		Schema:     SchemaVersion,
		Workspaces: []Workspace{{ID: "wsx", Name: "X"}},
		Plugins:    []ExportPlugin{{Plugin: Plugin{ID: "plug", Enabled: true}, Source: src}},
		Widgets: []WidgetInstance{
			{ID: "a1", Plugin: "plug", Widget: "w", WorkspaceID: "wsx", StackID: "bad-stack-id", StackOrder: 0, StackInterval: 10},
			{ID: "a2", Plugin: "plug", Widget: "w", WorkspaceID: "wsx", StackID: "bad-stack-id", StackOrder: 1, StackInterval: 10},
			{ID: "b1", Plugin: "plug", Widget: "w", WorkspaceID: "wsx", StackID: "orphanstk", StackOrder: 0, StackInterval: 10},
			{ID: "b2", Plugin: "missing-plug", Widget: "w", WorkspaceID: "wsx", StackID: "orphanstk", StackOrder: 1, StackInterval: 10},
			{ID: "c1", Plugin: "plug", Widget: "w", WorkspaceID: "wsx", StackID: strings.Repeat("x", 80), StackOrder: 0},
		},
	}
	s3, _ := open(t)
	if _, err := s3.ImportData("replace", badExp); err != nil {
		t.Fatal(err)
	}
	a1, _ := s3.GetWidget("a1")
	a2, _ := s3.GetWidget("a2")
	if a1.StackID == "" || a1.StackID != a2.StackID || !validID(a1.StackID) {
		t.Fatalf("invalid-char stack_id should be sanitized cleanly: a1=%+v a2=%+v", a1, a2)
	}
	b1, _ := s3.GetWidget("b1")
	if b1.StackID != "" || b1.StackOrder != 0 || b1.StackInterval != 0 {
		t.Fatalf("1-widget remainder stack should dissolve: %+v", b1)
	}
	c1, _ := s3.GetWidget("c1")
	if c1.StackID != "" {
		t.Fatalf("overlong stack_id should drop: %+v", c1)
	}
}

func TestStackWidgetsUnifiesSize(t *testing.T) {
	cases := []struct {
		name   string
		tw, th int
		size   StackSize
		ww, wh int
	}{
		{"target size", 4, 240, StackSize{}, 4, 240},
		{"target size beats the default width", 4, 240, StackSize{DefaultW: 2}, 4, 240},
		{"default width, auto height stays", 0, 0, StackSize{DefaultW: 6}, 6, 0},
		{"measured height", 0, 0, StackSize{H: 176, DefaultW: 2}, 2, 176},
		{"explicit size wins", 4, 240, StackSize{W: 3, H: 320, DefaultW: 2}, 3, 320},
		{"clamped down", 0, 0, StackSize{W: 99, H: 9999}, 6, 1200},
		{"clamped up", 0, 0, StackSize{W: 1, H: 5}, 1, 80},
		{"negative = not given", 5, 200, StackSize{W: -1, H: -1}, 5, 200},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, _ := open(t)
			savePlugin(t, s, "plug")
			mk := func(w, h int) WidgetInstance {
				wi, err := s.CreateWidget(WidgetInput{Plugin: "plug", Widget: "w", W: w, H: h})
				if err != nil {
					t.Fatal(err)
				}
				return wi
			}
			check := func(step string, ws []WidgetInstance) {
				t.Helper()
				for _, w := range ws {
					if w.W != tc.ww || w.H != tc.wh {
						t.Fatalf("%s: %s is %dx%d, want %dx%d", step, w.ID, w.W, w.H, tc.ww, tc.wh)
					}
				}
			}
			target, b, c, d := mk(tc.tw, tc.th), mk(1, 100), mk(6, 900), mk(0, 0)
			// the source is a stack of its own size
			if _, _, err := s.StackWidgets(c.ID, b.ID, StackSize{}); err != nil {
				t.Fatal(err)
			}
			sid, ws, err := s.StackWidgets(c.ID, target.ID, tc.size)
			if err != nil || len(ws) != 3 {
				t.Fatalf("stack: %v %+v", err, ws)
			}
			check("stacked", ws)
			// onto a stack: its own size is the base now
			if _, ws, err = s.StackWidgets(d.ID, target.ID, StackSize{}); err != nil || len(ws) != 4 {
				t.Fatalf("join: %v %+v", err, ws)
			}
			check("joined", ws)
			// a new lead, a removed member and a dissolved stack keep the size
			for _, p := range []WidgetStackPatch{
				{Order: []string{c.ID, d.ID, b.ID, target.ID}},
				{RemoveID: c.ID},
				{Dissolve: true},
			} {
				if _, err := s.UpdateStack(sid, p); err != nil {
					t.Fatal(err)
				}
				check("patched", s.Widgets())
			}
			for _, w := range s.Widgets() {
				if w.StackID != "" {
					t.Fatalf("still stacked: %+v", w)
				}
			}
		})
	}
}
