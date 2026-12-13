package audit

import (
	"context"
	"time"
)

// Sweep deletes entries older than retention (the app runs it daily with <APP>_AUDIT_RETENTION_DAYS).
func (l *Log) Sweep(ctx context.Context, retention time.Duration) error {
	n, err := l.store.DeleteBefore(ctx, l.now().Add(-retention))
	if err != nil {
		return err
	}
	if n > 0 {
		l.log.InfoContext(ctx, "audit entries past retention deleted", "count", n)
	}
	return nil
}
