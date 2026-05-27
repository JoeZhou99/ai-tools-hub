// Package feishu — approval template FieldMap resolution.
//
// Feishu auto-generates widget IDs like `widget17785702062270001` that
// can't be changed in the admin UI. We resolve them at portal-api
// startup by matching widgets' Chinese `Name` (the title the operator
// typed when designing the form) against a small dictionary of
// substrings. Operators can rename a control as long as the title still
// contains the keyword (e.g. "包的命名空间" still matches "命名空间").
package feishu

import (
	"context"
	"fmt"
	"strings"
)

// FieldMap holds the widget IDs that buildApprovalForm targets, plus the
// option-key ↔ kind translation for the radioV2 "物料类型" control.
//
// Field naming intentionally mirrors what the publish handler cares
// about (Kind / Namespace / Name / Version / Publisher / Description),
// not the Chinese titles — those are an operator-facing detail.
type FieldMap struct {
	KindWidgetID        string
	NamespaceWidgetID   string
	NameWidgetID        string
	VersionWidgetID     string
	PublisherWidgetID   string
	DescriptionWidgetID string

	// KindOptionByValue maps a Feishu radioV2 option `value` (e.g.
	// "mp2as26r-22tnphn7koq-0") back to the canonical kind ("mcp" or
	// "skill") that portal-api works in. Used when reading a form
	// submission off an APPROVED instance to compare against the publish
	// request — Feishu echoes back option *values*, never the display text.
	KindOptionByValue map[string]string

	// KindValueByCanonical is the inverse: given a canonical kind, find
	// the option value to send into CreateInstance. We need this because
	// buildApprovalForm has to submit the value that matches the
	// radioV2's pre-defined choices; sending raw "mcp" would render a
	// blank radio button.
	KindValueByCanonical map[string]string
}

// titleMatcher pairs a Chinese keyword with the FieldMap setter it
// satisfies. Order matters only when titles overlap (e.g. "包名" and
// "包的命名" both contain "包") — we run the more-specific matcher first.
type titleMatcher struct {
	keyword string
	apply   func(*FieldMap, *ApprovalWidget)
}

// ResolveFieldMap walks the live template's widget list and builds the
// FieldMap by matching widget titles. Returns an error listing every
// missing field if the template is malformed — better to fail at
// startup than to silently let publish-time validation pass through
// nil widget IDs.
//
// Substring matching is case-insensitive and tolerant of extra text:
//
//   - "命名空间"          → Namespace  ✓
//   - "包的命名空间 (ns)" → Namespace  ✓
//   - "namespace"        → Namespace  ✗ (substring is Chinese)
//
// Operators who customize titles need to keep at least the keyword.
func ResolveFieldMap(widgets []ApprovalWidget) (*FieldMap, error) {
	fm := &FieldMap{
		KindOptionByValue:    make(map[string]string),
		KindValueByCanonical: make(map[string]string),
	}

	// Specific keywords first; the kind radio needs special-cased option
	// extraction so it lives outside this table.
	matchers := []titleMatcher{
		{"命名空间", func(m *FieldMap, w *ApprovalWidget) { m.NamespaceWidgetID = w.ID }},
		{"包名", func(m *FieldMap, w *ApprovalWidget) { m.NameWidgetID = w.ID }},
		{"版本", func(m *FieldMap, w *ApprovalWidget) { m.VersionWidgetID = w.ID }},
		{"邮箱", func(m *FieldMap, w *ApprovalWidget) { m.PublisherWidgetID = w.ID }},
		{"描述", func(m *FieldMap, w *ApprovalWidget) { m.DescriptionWidgetID = w.ID }},
	}

	for i := range widgets {
		w := &widgets[i]
		// radioV2 "物料类型 / 包类型" — distinguished by type, not title,
		// because there's exactly one such control in this template.
		if w.Type == "radioV2" {
			fm.KindWidgetID = w.ID
			for _, opt := range w.Options {
				canonical := canonicalKindFromOptionText(opt.Text)
				if canonical == "" {
					continue // unknown like "其它" — leave unmapped
				}
				fm.KindOptionByValue[opt.Value] = canonical
				fm.KindValueByCanonical[canonical] = opt.Value
			}
			continue
		}
		for _, m := range matchers {
			if strings.Contains(w.Name, m.keyword) {
				m.apply(fm, w)
				break
			}
		}
	}

	if missing := fm.missingFields(); len(missing) > 0 {
		return nil, fmt.Errorf("feishu approval template is missing widgets: %s",
			strings.Join(missing, ", "))
	}
	if _, ok := fm.KindValueByCanonical["mcp"]; !ok {
		return nil, fmt.Errorf("feishu approval template's '物料类型' radio has no MCP option")
	}
	if _, ok := fm.KindValueByCanonical["skill"]; !ok {
		return nil, fmt.Errorf("feishu approval template's '物料类型' radio has no Skill option")
	}

	return fm, nil
}

// canonicalKindFromOptionText maps a radioV2 option's *display text*
// to the kind portal-api uses. "MCP" and "Skill" / "Skills" cover the
// templates we expect; "其它" returns "" so the operator can leave it as
// a free-form catch-all without polluting the canonical map.
func canonicalKindFromOptionText(text string) string {
	t := strings.ToLower(strings.TrimSpace(text))
	switch {
	case t == "mcp":
		return "mcp"
	case t == "skill" || t == "skills":
		return "skill"
	default:
		return ""
	}
}

func (m *FieldMap) missingFields() []string {
	var missing []string
	if m.KindWidgetID == "" {
		missing = append(missing, "物料类型 (radioV2)")
	}
	if m.NamespaceWidgetID == "" {
		missing = append(missing, "命名空间")
	}
	if m.NameWidgetID == "" {
		missing = append(missing, "包名")
	}
	if m.VersionWidgetID == "" {
		missing = append(missing, "版本号")
	}
	if m.PublisherWidgetID == "" {
		missing = append(missing, "提交人邮箱")
	}
	if m.DescriptionWidgetID == "" {
		missing = append(missing, "发布描述")
	}
	return missing
}

// ResolveFieldMapFromAPI is a convenience wrapper: fetch the live
// template and resolve in one call. Used at startup.
func (c *Client) ResolveFieldMapFromAPI(ctx context.Context, approvalCode string) (*FieldMap, error) {
	widgets, err := c.GetApprovalDefinition(ctx, approvalCode)
	if err != nil {
		return nil, fmt.Errorf("fetch approval template: %w", err)
	}
	return ResolveFieldMap(widgets)
}
