package seedlink

import (
	"context"
	"fmt"

	"github.com/anyshake/observer/config"
)

func (s *SeedLinkServiceImpl) Init(ctx context.Context) error {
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

	stationCode, err := (&config.StationStationCodeConfigConstraintImpl{}).Get(ctx, s.actionHandler)
	if err != nil {
		return err
	}
	s.stationCode = stationCode.(string)

	networkCode, err := (&config.StationNetworkCodeConfigConstraintImpl{}).Get(ctx, s.actionHandler)
	if err != nil {
		return err
	}
	s.networkCode = networkCode.(string)

	locationCode, err := (&config.StationLocationCodeConfigConstraintImpl{}).Get(ctx, s.actionHandler)
	if err != nil {
		return err
	}
	s.locationCode = locationCode.(string)

	useCompress, err := (&seedlinkConfigCompressImpl{}).Get(ctx, s.actionHandler)
	if err != nil {
		return err
	}
	s.useCompress = useCompress.(bool)

	compressScheme, err := (&seedlinkConfigCompressSchemeImpl{}).Get(ctx, s.actionHandler)
	if err != nil {
		return err
	}
	s.compressScheme = compressScheme.(string)

	listenHost, err := (&seedlinkConfigListenHostImpl{}).Get(ctx, s.actionHandler)
	if err != nil {
		return err
	}
	s.listenHost = listenHost.(string)

	listenPort, err := (&seedlinkConfigListenPortImpl{}).Get(ctx, s.actionHandler)
	if err != nil {
		return err
	}
	s.listenPort = listenPort.(int)

	return nil
}
