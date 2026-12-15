package systemmessage

import (
	"encoding/json"

	"github.com/Flikest/PingVi_backend/internal/delivery/dto"
)

func SystemMessage(text string) string {
	blocks := []dto.Block{{Type: "text", Message: text}}
	raw, err := json.Marshal(blocks)
	if err != nil {
		return text
	}

	return string(raw)
}
