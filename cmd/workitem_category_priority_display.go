package cmd

import (
	"fmt"
	"strings"
	"unicode"
)

// looksLikePriorityDisplayValue reports labels such as 高/中/低 that are not
// raw option ids. ASCII aliases (high/medium) and option ids pass through
// ResolveTypedCreatePriority or the field-config resolver instead.
func looksLikePriorityDisplayValue(v string) bool {
	v = strings.TrimSpace(v)
	if v == "" {
		return false
	}
	for _, r := range v {
		if r > unicode.MaxASCII {
			return true
		}
	}
	return false
}

// priorityNeedsFieldResolve is true when customFieldValues.priority still looks
// like a display label and needs the type field config (#419). Already-mapped
// aliases and raw option ids do not force a fields GET under --no-precheck.
func priorityNeedsFieldResolve(body map[string]any) bool {
	cf, _ := body["customFieldValues"].(map[string]any)
	if cf == nil {
		return false
	}
	v, _ := cf["priority"].(string)
	return looksLikePriorityDisplayValue(v)
}

// rejectUnresolvedPriorityDisplay fails client-side when customFieldValues.priority
// is still a display label after resolution (#419). This covers the case where
// the fields GET was skipped or failed, so 高 would otherwise be POSTed and the
// server would answer 400「字段【优先级】所填值无效」.
func rejectUnresolvedPriorityDisplay(body map[string]any, spaceID, typeID string) error {
	cf, _ := body["customFieldValues"].(map[string]any)
	if cf == nil {
		return nil
	}
	v, _ := cf["priority"].(string)
	v = strings.TrimSpace(v)
	if !looksLikePriorityDisplayValue(v) {
		return nil
	}
	inspect := fmt.Sprintf("yunxiao workitem fields --space-id %s --type-id %s", spaceID, typeID)
	return &detailedError{
		Subtype: "invalid_option_value",
		Message: fmt.Sprintf("priority display value %q could not be resolved to an option id", v),
		Hint:    fmt.Sprintf("pass the option id, or a unique display value listed by: %s", inspect),
		Details: map[string]any{"space_id": spaceID, "type_id": typeID, "value": v},
	}
}
