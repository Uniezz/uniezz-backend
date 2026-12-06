package profile

import (
	"context"
	"fmt"
	"time"
)

const countCacheAge = 5 * time.Minute

var countCacheControl = fmt.Sprintf("public, max-age=%d", int(countCacheAge.Seconds()))

func (m Module) countProfiles(ctx context.Context) (int64, error) {
	return m.profiles.countOnboarded(ctx)
}
