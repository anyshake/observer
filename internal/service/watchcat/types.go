package watchcat

import (
	"context"
	"sync"
	"time"

	"github.com/anyshake/observer/internal/dao/action"
	"github.com/anyshake/observer/internal/hardware"
	"github.com/anyshake/observer/internal/service"
	"github.com/anyshake/observer/pkg/timesource"
)

const ID = "service_watchcat"

const (
	WATCHCAT_CHECK_INTERVAL = 30 * time.Second

	// Reconnect timeout in seconds, retried once per second.
	WATCHCAT_RECONNECT_TIMEOUT_DEFAULT int64 = 30
	WATCHCAT_RECONNECT_TIMEOUT_MIN     int64 = 2
	WATCHCAT_RECONNECT_TIMEOUT_MAX     int64 = 300
)

type WatchCatServiceImpl struct {
	lifecycle service.Lifecycle
	mu        sync.Mutex
	status    service.Status

	wg        sync.WaitGroup
	parentCtx context.Context
	ctx       context.Context
	cancelFn  context.CancelFunc

	hardwareDev   hardware.IHardware
	timeSource    *timesource.Source
	actionHandler *action.Handler

	requests         chan chan context.Context
	reconnectTimeout int
}
