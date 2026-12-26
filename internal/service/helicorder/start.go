package helicorder

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime/debug"
	"sync"
	"time"

	"github.com/anyshake/observer/config"
	"github.com/anyshake/observer/internal/dao/action"
	"github.com/anyshake/observer/internal/dao/model"
	"github.com/anyshake/observer/internal/hardware/explorer"
	"github.com/anyshake/observer/pkg/fileutil"
	"github.com/anyshake/observer/pkg/logger"
	"github.com/bclswl0827/heligo"
	"github.com/samber/lo"
)

// Render each channel with a single heligo worker because all channels are
// already rendered in parallel from a shared single-pass database stream.
const plotWorkers = 1

var _ heligo.BlockDataProvider = (*provider)(nil)

type provider struct {
	actionHandler *action.Handler

	stationCode  string
	networkCode  string
	locationCode string

	channelCode string
}

type channelRenderTarget struct {
	channelCode string
	scaleFactor float64
	filePath    string
}

func (d *provider) GetPlotName() string { return "AnyShake Observer" }
func (d *provider) GetStation() string  { return d.stationCode }
func (d *provider) GetNetwork() string  { return d.networkCode }
func (d *provider) GetChannel() string  { return d.channelCode }
func (d *provider) GetLocation() string { return d.locationCode }

func (d *provider) StreamBlocks(ctx context.Context, startTime, endTime time.Time, yield func(heligo.SampleBlock) error) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if yield == nil {
		return errors.New("helicorder block yield callback is nil")
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	startTimestamp := startTime.Add(-time.Second)
	endTimestamp := endTime.Add(time.Second)

	emitter := newBlockEmitter(startTime, endTime, yield)
	err := d.actionHandler.SeisRecordsQueryEach(ctx, startTimestamp, endTimestamp, func(record model.SeisRecord) error {
		_, sampleRate, channelData, err := record.Decode()
		if err != nil {
			return fmt.Errorf("failed to decode seismic waveform record on timestamp %d: %w", record.RecordTime, err)
		}
		return emitter.emitChannelData(sampleRate, record.RecordTime, channelData, d.channelCode)
	})
	if err != nil {
		return fmt.Errorf("failed to query seismic waveform records: %w", err)
	}

	return nil
}

type blockEmitter struct {
	startTime      time.Time
	endTime        time.Time
	yield          func(heligo.SampleBlock) error
	hasLastSample  bool
	lastSampleTime time.Time
}

func newBlockEmitter(startTime, endTime time.Time, yield func(heligo.SampleBlock) error) *blockEmitter {
	return &blockEmitter{
		startTime: startTime,
		endTime:   endTime,
		yield:     yield,
	}
}

func (e *blockEmitter) emitChannelData(
	sampleRate int,
	timestamp int64,
	channelData []explorer.ChannelData,
	channelCode string,
) error {
	if sampleRate <= 0 {
		return nil
	}

	for i := range channelData {
		if channelData[i].ChannelCode == channelCode {
			return e.emit(sampleRate, timestamp, channelData[i].Data)
		}
	}
	return nil
}

func (e *blockEmitter) emit(sampleRate int, timestamp int64, samples []int32) error {
	if sampleRate <= 0 || len(samples) == 0 {
		return nil
	}

	// A partial record is still useful. Limiting the count also avoids a panic
	// when malformed input declares a sample rate larger than its data slice.
	sampleCount := min(sampleRate, len(samples))
	interval := sampleIntervalForRate(sampleRate)
	if interval <= 0 {
		return nil
	}

	blockStart := time.UnixMilli(timestamp)
	values := samples[:sampleCount]

	// Skip leading samples that would move backwards relative to an earlier
	// yielded sample (for example after a small backward clock adjustment).
	if e.hasLastSample && blockStart.Before(e.lastSampleTime) {
		delta := e.lastSampleTime.Sub(blockStart)
		skip := int((delta + interval - 1) / interval)
		if skip >= len(values) {
			return nil
		}
		blockStart = blockStart.Add(time.Duration(skip) * interval)
		values = values[skip:]
	}

	if !blockStart.Before(e.endTime) {
		return nil
	}

	firstIdx := 0
	if blockStart.Before(e.startTime) {
		delta := e.startTime.Sub(blockStart)
		firstIdx = int((delta + interval - 1) / interval)
		if firstIdx >= len(values) {
			return nil
		}
	}

	lastIdx := len(values) - 1
	if maxOffset := e.endTime.Sub(blockStart) - 1; maxOffset < time.Duration(lastIdx)*interval {
		lastIdx = int(maxOffset / interval)
	}
	if lastIdx < firstIdx {
		return nil
	}

	blockStart = blockStart.Add(time.Duration(firstIdx) * interval)
	values = values[firstIdx : lastIdx+1]
	if err := e.yield(heligo.SampleBlock{
		StartTime:      blockStart,
		SampleInterval: interval,
		Values:         values,
	}); err != nil {
		return err
	}

	e.lastSampleTime = blockStart.Add(time.Duration(len(values)-1) * interval)
	e.hasLastSample = true
	return nil
}

func sampleIntervalForRate(sampleRate int) time.Duration {
	if sampleRate <= 0 {
		return 0
	}
	return time.Duration(math.Round(float64(time.Second) / float64(sampleRate)))
}

func (d *provider) setChannelCode(channelCode string) {
	d.channelCode = channelCode
}

func (s *HelicorderServiceImpl) Start(ctx context.Context) error {
	if err := s.lifecycle.Lock(ctx); err != nil {
		return err
	}
	defer s.lifecycle.Unlock()

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.status.GetIsRunning() {
		return errors.New("helicorder service is already running")
	}

	if err := s.parentCtx.Err(); err != nil {
		return err
	}
	if s.ctx.Err() != nil {
		s.ctx, s.cancelFn = context.WithCancel(s.parentCtx)
	}
	runCtx, runCancel := s.ctx, s.cancelFn

	channelCodes, err := (&config.StationChannelCodesConfigConstraintImpl{}).Get(runCtx, s.dataProvider.actionHandler)
	if err != nil {
		logger.GetLogger(ID).Errorf("failed to get station channel codes: %v", err)
		return err
	}

	logger.GetLogger(ID).Infof("generated helicorder images will be saved to %s", s.filePath)

	s.status.SetStartedAt(s.timeSource.Now())
	s.status.SetIsRunning(true)
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		timer := time.NewTimer(time.Minute)
		defer timer.Stop()

		defer func() {
			runCancel()
			s.status.SetStoppedAt(s.timeSource.Now())
			s.status.SetIsRunning(false)
			if r := recover(); r != nil {
				logger.GetLogger(ID).Errorf("service unexpectedly crashed, recovered from panic: %v\n%s", r, debug.Stack())
			}
		}()

		for {
			select {
			case <-runCtx.Done():
				return
			case <-timer.C:
				// Subtract one minute to avoid date rollover
				currentTime := s.timeSource.Now().Add(-time.Minute)

				hardwareConfig := s.hardwareDev.GetConfig()
				availableChannelCode := hardwareConfig.GetChannelCodes()

				dateDir := filepath.Join(s.filePath, currentTime.UTC().Format("2006-01-02"))
				var targets []channelRenderTarget
				for channelIdx, channelCode := range channelCodes.([]string) {
					if !lo.Contains(availableChannelCode, channelCode) {
						logger.GetLogger(ID).Infof("skipping channel %s: not available in current hardware configuration", channelCode)
						continue
					}

					// Discard channels which scale factor is zero or undefined
					if channelIdx >= len(s.scaleFactors) || s.scaleFactors[channelIdx] == 0 {
						logger.GetLogger(ID).Warnf("skipping channel %s: scale factor is zero or undefined", channelCode)
						continue
					}

					targets = append(targets, channelRenderTarget{
						channelCode: channelCode,
						scaleFactor: s.scaleFactors[channelIdx],
						filePath:    filepath.Join(dateDir, s.getHelicorderFileName(currentTime, channelCode)),
					})
				}

				if len(targets) > 0 {
					if err := os.MkdirAll(dateDir, 0755); err != nil {
						logger.GetLogger(ID).Errorf("failed to create directory %s: %v", dateDir, err)
					} else {
						s.renderChannels(runCtx, currentTime, targets)
						if runCtx.Err() != nil {
							return
						}
					}
				}

				// Plotting has a deliberately short-lived working set.
				// Return it to the OS after the hourly batch has completed.
				debug.FreeOSMemory()

				if s.lifeCycle > 0 {
					endTime := currentTime.Add(time.Duration(-s.lifeCycle) * time.Hour * 24)
					if err := s.cleanupHelicorderFiles(runCtx, endTime); err != nil {
						if !errors.Is(err, context.Canceled) {
							logger.GetLogger(ID).Errorf("failed to purge expired helicorder files: %v", err)
						}
					}
				}

				timer.Reset(s.getDurationToNextTime(s.timeSource.Now()))
			}
		}
	}()

	return nil
}

func (s *HelicorderServiceImpl) renderChannels(ctx context.Context, currentTime time.Time, targets []channelRenderTarget) {
	if len(targets) == 0 {
		return
	}

	fanout := newRowFanout(ctx, s.dataProvider.actionHandler, len(targets))
	defer fanout.wait()

	var wg sync.WaitGroup
	for idx, target := range targets {
		wg.Add(1)
		go func(consumerID int, target channelRenderTarget) {
			defer wg.Done()
			defer fanout.leave(consumerID)

			chProvider := &fanoutProvider{
				base:        &s.dataProvider,
				channelCode: target.channelCode,
				consumerID:  consumerID,
				fanout:      fanout,
			}
			helicorderCtx, err := heligo.New(chProvider, 24*time.Hour, time.Duration(s.timeSpan)*time.Minute)
			if err != nil {
				logger.GetLogger(ID).Errorf("failed to create helicorder context for %s: %v", target.channelCode, err)
				return
			}

			logger.GetLogger(ID).Infof("start plotting helicorder for channel %s", target.channelCode)
			if err := helicorderCtx.RenderFile(ctx, currentTime, heligo.RenderOptions{
				Width:       s.imageSize,
				Height:      s.imageSize,
				Format:      s.imageFormat,
				Workers:     plotWorkers,
				MaxSamples:  s.spanSamples,
				ScaleFactor: target.scaleFactor,
				LineWidth:   s.lineWidth,
			}, target.filePath); err != nil {
				if ctx.Err() != nil {
					return
				}
				logger.GetLogger(ID).Errorf("failed to render helicorder for %s: %v", target.channelCode, err)
				return
			}

			logger.GetLogger(ID).Infof("helicorder for %s has been saved to %s", target.channelCode, target.filePath)
		}(idx, target)
	}
	wg.Wait()
}

func (s *HelicorderServiceImpl) getDurationToNextTime(currentTime time.Time) time.Duration {
	timsSpanMinute := int(time.Hour.Minutes())
	currentMinute := currentTime.Minute()
	// Minutes to next time span
	nextQuarter := (currentMinute/timsSpanMinute + 1) * timsSpanMinute % 60
	nextTime := time.Date(
		currentTime.Year(),
		currentTime.Month(),
		currentTime.Day(),
		currentTime.Hour(),
		nextQuarter,
		0, // Reset seconds
		0,
		currentTime.Location(),
	)
	if nextQuarter <= currentMinute {
		nextTime = nextTime.Add(time.Hour)
	}
	return nextTime.Sub(currentTime)
}

func (m *HelicorderServiceImpl) getHelicorderFileName(tm time.Time, channelCode string) string {
	return fmt.Sprintf("%s.%s.%s.%s.%s.%s.%s",
		m.dataProvider.networkCode, m.dataProvider.stationCode, m.dataProvider.locationCode, channelCode,
		tm.UTC().Format("2006"),
		tm.UTC().Format("002"),
		m.imageFormat,
	)
}

func (s *HelicorderServiceImpl) cleanupHelicorderFiles(ctx context.Context, until time.Time) error {
	return s.dataProvider.actionHandler.CleanupExclusive(ctx, func() error {
		return s.removeHelicorderFilesByDateRange(ctx, time.Unix(0, 0), until)
	})
}

func (s *HelicorderServiceImpl) PurgeHelicorderFiles(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.dataProvider.actionHandler.CleanupExclusive(ctx, func() error {
		if err := fileutil.RemoveAll(ctx, s.filePath); err != nil {
			return fmt.Errorf("failed to remove helicorder directory %s: %w", s.filePath, err)
		}
		return nil
	})
}

func (s *HelicorderServiceImpl) PurgeHelicorderFilesByDate(ctx context.Context, startDate, endDate time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	startTime, endTime, err := normalizeDateRange(startDate, endDate)
	if err != nil {
		return err
	}

	return s.dataProvider.actionHandler.CleanupExclusive(ctx, func() error {
		return s.removeHelicorderFilesByDateRange(ctx, startTime, endTime)
	})
}

func (s *HelicorderServiceImpl) removeHelicorderFilesByDateRange(ctx context.Context, startDate, endDate time.Time) error {
	startTime, endTime, err := normalizeDateRange(startDate, endDate)
	if err != nil {
		return err
	}

	for currentDate := startTime; !currentDate.After(endTime); currentDate = currentDate.AddDate(0, 0, 1) {
		if err := ctx.Err(); err != nil {
			return err
		}
		dirPath := filepath.Join(s.filePath, currentDate.UTC().Format("2006-01-02"))
		if err := fileutil.RemoveAll(ctx, dirPath); err != nil {
			return fmt.Errorf("failed to remove helicorder directory %s: %w", dirPath, err)
		}
	}

	return nil
}

func normalizeDateRange(startDate, endDate time.Time) (time.Time, time.Time, error) {
	startTime := time.Date(startDate.UTC().Year(), startDate.UTC().Month(), startDate.UTC().Day(), 0, 0, 0, 0, time.UTC)
	endTime := time.Date(endDate.UTC().Year(), endDate.UTC().Month(), endDate.UTC().Day(), 0, 0, 0, 0, time.UTC)
	if startTime.After(endTime) {
		return time.Time{}, time.Time{}, errors.New("start date is after end date")
	}

	return startTime, endTime, nil
}
