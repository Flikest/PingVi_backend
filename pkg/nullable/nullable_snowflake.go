package nullable

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/bwmarrin/snowflake"
)

type NullableSnowflake struct {
	Value snowflake.ID
}

func (n *NullableSnowflake) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if s == "" || s == "null" {
		n.Value = 0
		return nil
	}
	id, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return fmt.Errorf("invalid snowflake ID %q: %w", s, err)
	}
	n.Value = snowflake.ID(id)
	return nil
}

func (n NullableSnowflake) MarshalJSON() ([]byte, error) {
	if n.Value == 0 {
		return []byte("null"), nil
	}
	return json.Marshal(int64(n.Value))
}

func (n NullableSnowflake) IsZero() bool {
	return n.Value == 0
}
