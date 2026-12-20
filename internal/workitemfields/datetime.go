package workitemfields

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// DateTimeTextLayout is the platform text format for dateTime custom fields (#431).
const DateTimeTextLayout = "2006-01-02 15:04:05"

// shanghaiLocation returns Asia/Shanghai, falling back to a fixed UTC+8 zone when
// the zone database is unavailable (e.g. Windows binaries without embedded tzdata).
func shanghaiLocation() *time.Location {
	if loc, err := time.LoadLocation("Asia/Shanghai"); err == nil {
		return loc
	}
	return time.FixedZone("CST", 8*3600)
}

var dateTimeTextLayouts = []string{
	"2006-01-02 15:04:05",
	"2006-01-02 15:04",
	"2006-01-02T15:04:05",
	"2006-01-02T15:04",
}

// NormalizeDateTimeValue (#431) converts a dateTime custom field value into the
// platform text "YYYY-MM-DD HH:MM:SS" (Asia/Shanghai wall time):
//   - epoch seconds (10 digits) or milliseconds (13 digits), number or numeric string
//   - "YYYY-MM-DD HH:MM[:SS]", "YYYY-MM-DDTHH:MM[:SS]", "YYYY-MM-DD" (midnight)
//   - RFC3339 with offset (converted to Asia/Shanghai)
//
// changed reports whether the value was rewritten. Unrecognized values return an error.
func NormalizeDateTimeValue(v any) (out string, changed bool, err error) {
	loc := shanghaiLocation()
	switch t := v.(type) {
	case nil:
		return "", false, nil
	case float64:
		return epochToText(t, loc)
	case int:
		return epochToText(float64(t), loc)
	case int64:
		return epochToText(float64(t), loc)
	case string:
		s := strings.TrimSpace(t)
		if s == "" {
			return t, false, nil
		}
		if isDigits(s) {
			n, perr := strconv.ParseFloat(s, 64)
			if perr != nil {
				return "", false, fmt.Errorf("unrecognized dateTime value %q", t)
			}
			return epochToText(n, loc)
		}
		for _, layout := range dateTimeTextLayouts {
			if tm, perr := time.ParseInLocation(layout, s, loc); perr == nil {
				text := tm.Format(DateTimeTextLayout)
				return text, text != t, nil
			}
		}
		if tm, perr := time.ParseInLocation("2006-01-02", s, loc); perr == nil {
			return tm.Format(DateTimeTextLayout), true, nil
		}
		if tm, perr := time.Parse(time.RFC3339, s); perr == nil {
			return tm.In(loc).Format(DateTimeTextLayout), true, nil
		}
		return "", false, fmt.Errorf("unrecognized dateTime value %q", t)
	default:
		return "", false, fmt.Errorf("unrecognized dateTime value of type %T", v)
	}
}

func isDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

func epochToText(n float64, loc *time.Location) (string, bool, error) {
	if n != math.Trunc(n) || n <= 0 {
		return "", false, fmt.Errorf("unrecognized epoch value %v", n)
	}
	i := int64(n)
	switch l := len(strconv.FormatInt(i, 10)); {
	case l == 10:
		return time.Unix(i, 0).In(loc).Format(DateTimeTextLayout), true, nil
	case l == 13:
		return time.UnixMilli(i).In(loc).Format(DateTimeTextLayout), true, nil
	default:
		return "", false, fmt.Errorf("unrecognized epoch value %d (expected 10-digit seconds or 13-digit milliseconds)", i)
	}
}

// DateTimeError describes one rejected dateTime custom field value.
type DateTimeError struct {
	FieldID string
	Name    string
	Value   any
	Reason  string
}

func (e *DateTimeError) Error() string {
	name := e.Name
	if name == "" {
		name = e.FieldID
	}
	return fmt.Sprintf("custom field %s (%s) is a dateTime field; %s", name, e.FieldID, e.Reason)
}

// NormalizeDateTimeFields (#431) rewrites dateTime custom field values in cf to the
// platform text format. Epoch values were previously sent as numbers and silently
// dropped by the platform ("不能为空"). Returns the rewritten field ids.
func NormalizeDateTimeFields(fields []Field, cf map[string]any) ([]string, error) {
	if len(cf) == 0 || len(fields) == 0 {
		return nil, nil
	}
	var changed []string
	for _, f := range fields {
		if !strings.EqualFold(f.Format, "dateTime") {
			continue
		}
		v, ok := cf[f.ID]
		if !ok || v == nil {
			continue
		}
		text, ch, err := NormalizeDateTimeValue(v)
		if err != nil {
			name := f.Name
			if name == "" {
				name = f.DisplayName
			}
			return nil, &DateTimeError{FieldID: f.ID, Name: name, Value: v, Reason: err.Error()}
		}
		if ch {
			cf[f.ID] = text
			changed = append(changed, f.ID)
		}
	}
	return changed, nil
}
