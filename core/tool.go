package core

import (
	"context"
	"encoding/json"
)

type Tool interface {
	Name() string
	Description() string
	InputSchema() json.RawMessage
	Execute(
		ctx context.Context,
		input json.RawMessage,
	) (any, error)
}
