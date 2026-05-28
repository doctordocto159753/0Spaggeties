package replay

import (
	"context"
	"time"
)

type NoopDevBackend struct{}

func (NoopDevBackend) SeenOrStore(context.Context, string, string, time.Time) (bool, error) {
	return false, nil
}
