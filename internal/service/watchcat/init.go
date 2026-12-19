package watchcat

import (
	"context"
	"fmt"
)

func (s *WatchCatServiceImpl) Init(ctx context.Context) error {
	if err := s.lifecycle.Lock(ctx); err != nil {
		return err
	}
	defer s.lifecycle.Unlock()

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.status.GetIsRunning() {
		return fmt.Errorf("service %s cannot be initialized while running", ID)
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	for _, con := range s.GetConfigConstraint() {
		if err := con.Init(ctx, s.actionHandler); err != nil {
			return fmt.Errorf("failed to initialize config constraint for service %s, namespace %s, key %s: %w", ID, con.GetNamespace(), con.GetKey(), err)
		}
	}

	reconnectTimeout, err := (&watchCatConfigReconnectTimeoutImpl{}).Get(ctx, s.actionHandler)
	if err != nil {
		return err
	}
	s.reconnectTimeout = reconnectTimeout.(int)

	return nil
}
