package notification

import (
	"strings"
	"unicode/utf8"
)

// Merchants configure, in each WeChat integration's extra settings, which
// of their templates carries each notification and how its fields are
// filled:
//
//	tpl.visit_reminder  = <template ID>
//	data.visit_reminder = thing1={petName}
//	                      time2={time}
//	                      thing3={storeName}
//
// Field lines are separated by newlines or ";". The values use the same
// {placeholders} as the notification's payload.

// TemplateKey and DataKey name a notification's settings in extra.
func TemplateKey(code string) string { return "tpl." + code }
func DataKey(code string) string     { return "data." + code }

// WechatTemplate is a configured template for one notification.
type WechatTemplate struct {
	ID     string
	Fields map[string]string // template field -> value with {placeholders}
}

// TemplateFor reads the template configured for code; ok is false when
// there is none or it maps no field.
func TemplateFor(extra map[string]string, code string) (WechatTemplate, bool) {
	id := strings.TrimSpace(extra[TemplateKey(code)])
	if id == "" {
		return WechatTemplate{}, false
	}
	fields := map[string]string{}
	for _, line := range strings.FieldsFunc(extra[DataKey(code)], func(r rune) bool { return r == '\n' || r == ';' }) {
		k, v, found := strings.Cut(line, "=")
		k = strings.TrimSpace(k)
		if !found || k == "" {
			continue
		}
		fields[k] = strings.TrimSpace(v)
	}
	if len(fields) == 0 {
		return WechatTemplate{}, false
	}
	return WechatTemplate{ID: id, Fields: fields}, true
}

// Render fills the fields from vars, within WeChat's length limits for the
// field's type (thing ≤ 20 characters, phrase ≤ 5, name ≤ 10,
// character_string ≤ 32); placeholders nothing fills are dropped.
func (t WechatTemplate) Render(vars map[string]string) map[string]string {
	out := make(map[string]string, len(t.Fields))
	for k, v := range t.Fields {
		value := strings.TrimSpace(leftover.ReplaceAllString(RenderTemplate(v, vars), ""))
		out[k] = truncate(value, fieldLimit(k))
	}
	return out
}

func fieldLimit(key string) int {
	switch {
	case strings.HasPrefix(key, "thing"):
		return 20
	case strings.HasPrefix(key, "phrase"):
		return 5
	case strings.HasPrefix(key, "name"):
		return 10
	case strings.HasPrefix(key, "character_string"):
		return 32
	}
	return 0
}

func truncate(s string, max int) string {
	if max <= 0 || utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return string(r[:max-1]) + "…"
}
