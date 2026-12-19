package watchcat

import (
	"context"
	"time"

	"github.com/anyshake/observer/pkg/logger"
)

// Monitor follows successive driver contexts, even across WatchCat restarts.
// Only a running worker may take ownership of a disconnected driver.
func (s *WatchCatServiceImpl) Monitor(driver context.Context) <-chan struct{} {
	failed := make(chan struct{})
	go func() {
		defer close(failed)
		for driver != nil {
			select {
			case <-s.parentCtx.Done():
				return
			case <-driver.Done():
			}
			s.mu.Lock()
			running, run, requests := s.status.GetIsRunning(), s.ctx, s.requests
			s.mu.Unlock()
			if !running {
				return
			}
			result := make(chan context.Context, 1)
			select {
			case <-run.Done():
				return
			case requests <- result:
			}
			select {
			case <-run.Done():
				return
			case driver = <-result:
			}
		}
	}()
	return failed
}

func (s *WatchCatServiceImpl) reconnect(run context.Context, timeout time.Duration) context.Context {
	lostAt := time.Now()
	dev, ok := s.hardwareDev.(interface{ Disconnect() error })
	if !ok {
		return nil
	}
	log := logger.GetLogger(ID)
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	log.Warnf("hardware connection lost, retrying for up to %s", timeout)
	deadline := lostAt.Add(timeout)
	window, cancel := context.WithDeadline(run, deadline)
	defer cancel()
	if err := dev.Disconnect(); err != nil {
		log.Warnf("closing disconnected driver: %v", err)
	}
	for {
		select {
		case <-window.Done():
			if run.Err() == nil {
				log.Errorf("hardware reconnect timed out after %s", timeout)
			}
			return nil
		case <-ticker.C:
			if window.Err() != nil || !time.Now().Before(deadline) {
				continue
			}
			// Open also uses its input as the lifetime of the live stream.
			// Bound startup only; a healthy driver must outlive WatchCat.
			ctx, abort := context.WithCancel(s.parentCtx)
			stop := context.AfterFunc(window, abort)
			driver, _, err := s.hardwareDev.Open(ctx)
			active := stop()
			if err != nil {
				abort()
				log.Warnf("hardware reconnect failed: %v", err)
				continue
			}
			if !active || window.Err() != nil || !time.Now().Before(deadline) || driver.Err() != nil {
				abort()
				_ = dev.Disconnect()
				continue
			}
			context.AfterFunc(driver, abort)
			log.Infoln("hardware driver reconnected")
			return driver
		}
	}
}
