package nullable

import (
	"encoding/json"
	"strings"

	"github.com/gocql/gocql"
)

type NullableUUID struct {
	Value gocql.UUID
}

func (u *NullableUUID) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if s == "" || s == "null" {
		u.Value = gocql.UUID{}
		return nil
	}
	parsed, err := gocql.ParseUUID(s)
	if err != nil {
		return err
	}
	u.Value = parsed
	return nil
}

func (u NullableUUID) MarshalJSON() ([]byte, error) {
	if u.Value == (gocql.UUID{}) {
		return []byte("null"), nil
	}
	return json.Marshal(u.Value.String())
}

func (u NullableUUID) IsZero() bool {
	return u.Value == (gocql.UUID{})
}
