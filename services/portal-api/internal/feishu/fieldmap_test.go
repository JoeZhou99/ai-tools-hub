package feishu

import (
	"strings"
	"testing"
)

// realTemplateWidgets mirrors what GetApprovalDefinition returned for the
// hand-built "Agent物料发布审批" template (definitionCode
// B3A3CF6A-BCA6-4A42-90E2-68BB3BFAAF04) at 2026-05-12. If the operator
// rebuilds the template the widget IDs will change — this fixture exists
// to lock down the resolver against the *shape* of Feishu's response,
// not the specific IDs.
func realTemplateWidgets() []ApprovalWidget {
	return []ApprovalWidget{
		{
			ID: "widget17785702062270001", Name: "物料类型", Type: "radioV2", Required: true,
			Options: []ApprovalWidgetOption{
				{Value: "mp2as26r-22tnphn7koq-0", Text: "MCP"},
				{Value: "mp2as26r-jd8e2p8p15-0", Text: "Skills"},
				{Value: "mp2as273-eo59h3ynyfb-1", Text: "其它"},
			},
		},
		{ID: "widget17785702612990001", Name: "命名空间", Type: "input", Required: true},
		{ID: "widget17785702970200001", Name: "包名", Type: "input", Required: true},
		{ID: "widget17785703319370001", Name: "版本号", Type: "input", Required: true},
		{ID: "widget17785703885150001", Name: "提交人邮箱", Type: "input", Required: true},
		{ID: "widget17785704375630001", Name: "发布描述", Type: "textarea", Required: false},
	}
}

func TestResolveFieldMap_RealTemplate(t *testing.T) {
	fm, err := ResolveFieldMap(realTemplateWidgets())
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	cases := []struct {
		field string
		got   string
		want  string
	}{
		{"Kind", fm.KindWidgetID, "widget17785702062270001"},
		{"Namespace", fm.NamespaceWidgetID, "widget17785702612990001"},
		{"Name", fm.NameWidgetID, "widget17785702970200001"},
		{"Version", fm.VersionWidgetID, "widget17785703319370001"},
		{"Publisher", fm.PublisherWidgetID, "widget17785703885150001"},
		{"Description", fm.DescriptionWidgetID, "widget17785704375630001"},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("%s widget id: got %q, want %q", c.field, c.got, c.want)
		}
	}
	if fm.KindValueByCanonical["mcp"] != "mp2as26r-22tnphn7koq-0" {
		t.Errorf("mcp option value: got %q", fm.KindValueByCanonical["mcp"])
	}
	if fm.KindValueByCanonical["skill"] != "mp2as26r-jd8e2p8p15-0" {
		t.Errorf("skill option value: got %q", fm.KindValueByCanonical["skill"])
	}
	// "其它" intentionally doesn't map.
	if _, ok := fm.KindValueByCanonical["其它"]; ok {
		t.Error("non-canonical option '其它' should not be in KindValueByCanonical")
	}
	if got := fm.KindOptionByValue["mp2as26r-22tnphn7koq-0"]; got != "mcp" {
		t.Errorf("reverse map: option key → mcp, got %q", got)
	}
}

func TestResolveFieldMap_RenamedTitles(t *testing.T) {
	// Operator added prefixes/suffixes — the resolver must still match
	// on the keyword substring.
	widgets := realTemplateWidgets()
	widgets[1].Name = "包的命名空间 (ns)"
	widgets[3].Name = "发布版本号"
	fm, err := ResolveFieldMap(widgets)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if fm.NamespaceWidgetID == "" || fm.VersionWidgetID == "" {
		t.Fatalf("expected matches despite renamed titles: ns=%q ver=%q",
			fm.NamespaceWidgetID, fm.VersionWidgetID)
	}
}

func TestResolveFieldMap_MissingField(t *testing.T) {
	widgets := realTemplateWidgets()
	// Drop the version widget — should fail loudly at startup, not
	// silently let publish-time validation accept nil widget IDs.
	widgets = append(widgets[:3], widgets[4:]...)
	_, err := ResolveFieldMap(widgets)
	if err == nil {
		t.Fatal("expected error for missing version widget")
	}
	if !strings.Contains(err.Error(), "版本号") {
		t.Errorf("error should name the missing field, got: %v", err)
	}
}

func TestResolveFieldMap_MissingKindOption(t *testing.T) {
	widgets := realTemplateWidgets()
	// Operator deleted the MCP option — we'd publish nothing as MCP
	// without this guard.
	widgets[0].Options = widgets[0].Options[1:] // drop MCP
	_, err := ResolveFieldMap(widgets)
	if err == nil {
		t.Fatal("expected error for missing MCP option")
	}
}

func TestCanonicalKindFromOptionText(t *testing.T) {
	cases := map[string]string{
		"MCP":    "mcp",
		" mcp ":  "mcp",
		"Skill":  "skill",
		"Skills": "skill",
		"skill":  "skill",
		"其它":     "",
		"":       "",
		"random": "",
	}
	for in, want := range cases {
		if got := canonicalKindFromOptionText(in); got != want {
			t.Errorf("canonicalKindFromOptionText(%q) = %q, want %q", in, got, want)
		}
	}
}
