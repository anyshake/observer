package fdsnws

import (
	"context"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/anyshake/observer/config"
	"github.com/anyshake/observer/internal/dao/action"
	"github.com/anyshake/observer/internal/hardware"
	fdsnwsgo "github.com/bclswl0827/fdsnws-go"
)

const (
	maxDataSelectWindow     = time.Hour
	maxConcurrentDataSelect = 2
	maxDataSelectSamples    = 8_000_000
)

type dataSelectLimit struct {
	once  sync.Once
	slots chan struct{}
}

func (l *dataSelectLimit) acquire(ctx context.Context) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	l.once.Do(func() { l.slots = make(chan struct{}, maxConcurrentDataSelect) })
	select {
	case l.slots <- struct{}{}:
		return func() { <-l.slots }, nil
	default:
		return nil, &fdsnwsgo.HTTPError{
			Status: http.StatusServiceUnavailable,
			Detail: "too many concurrent dataselect queries; try again later",
		}
	}
}

type provider struct {
	fdsnwsgo.UnimplementedProvider
	handler         *action.Handler
	device          hardware.IHardware
	now             func() time.Time
	dataSelectSlots dataSelectLimit
}

func (p *provider) Now() time.Time { return p.now().UTC() }

func (p *provider) stationCodes(ctx context.Context) (network, station, location string, err error) {
	constraints := []config.IConstraint{
		&config.StationNetworkCodeConfigConstraintImpl{},
		&config.StationStationCodeConfigConstraintImpl{},
		&config.StationLocationCodeConfigConstraintImpl{},
	}
	values := make([]string, len(constraints))
	for i, constraint := range constraints {
		value, getErr := constraint.Get(ctx, p.handler)
		if getErr != nil {
			return "", "", "", getErr
		}
		values[i] = strings.TrimSpace(value.(string))
	}
	return values[0], values[1], values[2], nil
}

func matches(selector, value string) bool {
	if selector == "" {
		return true
	}
	for _, pattern := range strings.Split(selector, ",") {
		if pattern == "--" || pattern == "  " {
			pattern = ""
		}
		if matched, _ := path.Match(pattern, strings.TrimSpace(value)); matched {
			return true
		}
	}
	return false
}
