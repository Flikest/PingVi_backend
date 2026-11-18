package nullable

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

type NullableTime struct {
	Value time.Time
}

func (t *NullableTime) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if s == "" || s == "null" {
		t.Value = time.Time{}
		return nil
	}

	if parsed, err := time.Parse(time.RFC3339, s); err == nil {
		t.Value = parsed
		return nil
	}

	if ms, err := strconv.ParseInt(s, 10, 64); err == nil {
		if len(s) >= 13 {
			t.Value = time.UnixMilli(ms)
		} else {
			t.Value = time.Unix(ms, 0)
		}
		return nil
	}

	return fmt.Errorf("invalid time %q", s)
}

func (t NullableTime) MarshalJSON() ([]byte, error) {
	if t.Value.IsZero() {
		return []byte("null"), nil
	}
	return json.Marshal(t.Value.UTC().Format(time.RFC3339Nano))
}
