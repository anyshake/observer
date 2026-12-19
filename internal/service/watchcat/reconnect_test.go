package watchcat

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/anyshake/observer/internal/testsupport"
	"github.com/anyshake/observer/pkg/timesource"
)

type retryHardware struct {
	*testsupport.Hardware
	attempts atomic.Int32
	ready    bool
	block    bool
	stream   context.Context
	drop     context.CancelFunc
}

func (h *retryHardware) Disconnect() error { return nil }
func (h *retryHardware) Open(ctx context.Context) (context.Context, context.CancelFunc, error) {
	attempt := h.attempts.Add(1)
	if h.block {
		<-ctx.Done()
		return nil, nil, ctx.Err()
	}
	if !h.ready || attempt == 1 {
		return nil, nil, errors.New("port missing")
	}
	h.stream, h.drop = context.WithCancel(ctx)
	return h.stream, h.drop, nil
}

func TestMonitor(t *testing.T) {
	for _, scenario := range []string{"stopped", "timeout", "blocked", "recovered", "stop during retry"} {
		t.Run(scenario, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				hw := &retryHardware{Hardware: testsupport.NewHardware(), block: scenario == "blocked", ready: scenario == "recovered"}
				s := New(ctx, hw, nil, timesource.New(nil))
				if scenario != "stopped" {
					if err := s.Start(ctx); err != nil {
						t.Fatal(err)
					}
				}
				driver, drop := context.WithCancel(ctx)
				failed := s.Monitor(driver)
				drop()
				synctest.Wait()
				if hw.attempts.Load() != 0 {
					t.Fatal("retried immediately")
				}
				switch scenario {
				case "timeout", "blocked":
					time.Sleep(29 * time.Second)
					synctest.Wait()
					select {
					case <-failed:
						t.Fatal("early failure")
					default:
					}
					if !hw.block && hw.attempts.Load() != 29 {
						t.Fatalf("attempts = %d", hw.attempts.Load())
					}
					time.Sleep(time.Second)
				case "recovered":
					time.Sleep(32 * time.Second)
					synctest.Wait()
					if hw.attempts.Load() != 2 || hw.stream.Err() != nil {
						t.Fatal("recovered stream did not survive timeout")
					}
					hw.drop()
					time.Sleep(time.Second)
					synctest.Wait()
					if hw.attempts.Load() != 3 || hw.stream.Err() != nil {
						t.Fatal("second recovery failed")
					}
					if err := s.Stop(ctx); err != nil {
						t.Fatal(err)
					}
					if hw.stream.Err() != nil {
						t.Fatal("stopping WatchCat stopped healthy driver")
					}
					hw.drop()
				case "stop during retry":
					time.Sleep(2 * time.Second)
					if err := s.Stop(ctx); err != nil {
						t.Fatal(err)
					}
				}
				synctest.Wait()
				select {
				case <-failed:
				default:
					t.Fatal("no shutdown signal")
				}
			})
		})
	}
}

func TestReconnectTimeout(t *testing.T) {
	_, handler := testsupport.OpenDAO(t)
	c := &watchCatConfigReconnectTimeoutImpl{}
	testsupport.ExerciseConstraint(t, handler, c)
	for _, val := range []any{1.0, 301.0, 2.5, "invalid"} {
		if err := c.Set(t.Context(), handler, val); err == nil {
			t.Fatalf("accepted %v", val)
		}
	}
	for _, val := range []int64{300, 2} {
		if err := c.Set(t.Context(), handler, val); err != nil {
			t.Fatal(err)
		}
		if got, err := c.Get(t.Context(), handler); err != nil || got != int(val) {
			t.Fatalf("got %v, %v", got, err)
		}
	}
}
