package helicorder

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/anyshake/observer/internal/dao/action"
	"github.com/anyshake/observer/internal/dao/model"
	"github.com/bclswl0827/heligo"
)

const fanoutChannelBufferSize = 16

var errAllSubscribersClosed = errors.New("all helicorder channel subscribers closed")

type rawChannelBlock struct {
	sampleRate int
	timestamp  int64
	samples    []int32
}

type rowKey struct {
	startUnixMilli int64
	endUnixMilli   int64
}

type rowSubscriber struct {
	channelCode string
	blocks      chan rawChannelBlock
	done        chan struct{}
	closeOnce   sync.Once
}

func (s *rowSubscriber) closeDone() {
	s.closeOnce.Do(func() { close(s.done) })
}

type rowBatch struct {
	key         rowKey
	startTime   time.Time
	endTime     time.Time
	subscribers map[int]*rowSubscriber
	started     bool
	err         error
}

// rowFanout coordinates concurrent heligo.RenderFile workers across channels so
// each row window is queried and decoded from the database only once without
// retaining a memory or disk cache.
type rowFanout struct {
	ctx           context.Context
	actionHandler *action.Handler

	mu        sync.Mutex
	alive     map[int]struct{}
	rows      map[rowKey]*rowBatch
	dbRunning sync.WaitGroup
}

func newRowFanout(ctx context.Context, actionHandler *action.Handler, consumerCount int) *rowFanout {
	if ctx == nil {
		ctx = context.Background()
	}
	alive := make(map[int]struct{}, consumerCount)
	for id := range consumerCount {
		alive[id] = struct{}{}
	}
	return &rowFanout{
		ctx:           ctx,
		actionHandler: actionHandler,
		alive:         alive,
		rows:          make(map[rowKey]*rowBatch),
	}
}

func (f *rowFanout) join(id int, channelCode string, startTime, endTime time.Time) (*rowBatch, *rowSubscriber, error) {
	key := rowKey{
		startUnixMilli: startTime.UnixMilli(),
		endUnixMilli:   endTime.UnixMilli(),
	}
	sub := &rowSubscriber{
		channelCode: channelCode,
		blocks:      make(chan rawChannelBlock, fanoutChannelBufferSize),
		done:        make(chan struct{}),
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	if _, ok := f.alive[id]; !ok {
		return nil, nil, errors.New("helicorder fan-out consumer is no longer active")
	}

	batch := f.rows[key]
	if batch == nil {
		batch = &rowBatch{
			key:         key,
			startTime:   startTime,
			endTime:     endTime,
			subscribers: make(map[int]*rowSubscriber, len(f.alive)),
		}
		f.rows[key] = batch
	}
	batch.subscribers[id] = sub
	f.maybeStartLocked(batch)
	return batch, sub, nil
}

func (f *rowFanout) detach(batch *rowBatch, id int, sub *rowSubscriber) {
	sub.closeDone()

	f.mu.Lock()
	defer f.mu.Unlock()

	if batch.started {
		return
	}
	delete(batch.subscribers, id)
	if len(batch.subscribers) == 0 {
		delete(f.rows, batch.key)
	}
}

func (f *rowFanout) leave(id int) {
	f.mu.Lock()
	defer f.mu.Unlock()

	delete(f.alive, id)
	for key, batch := range f.rows {
		delete(batch.subscribers, id)
		if len(batch.subscribers) == 0 {
			delete(f.rows, key)
			continue
		}
		f.maybeStartLocked(batch)
	}
}

func (f *rowFanout) maybeStartLocked(batch *rowBatch) {
	if batch.started || len(f.alive) == 0 || len(batch.subscribers) < len(f.alive) {
		return
	}
	for id := range f.alive {
		if _, ok := batch.subscribers[id]; !ok {
			return
		}
	}

	batch.started = true
	delete(f.rows, batch.key)

	subs := make([]*rowSubscriber, 0, len(batch.subscribers))
	for _, sub := range batch.subscribers {
		subs = append(subs, sub)
	}

	f.dbRunning.Add(1)
	go f.pumpRow(batch, subs)
}

func (f *rowFanout) pumpRow(batch *rowBatch, subs []*rowSubscriber) {
	defer f.dbRunning.Done()
	defer func() {
		// batch.err is written before closing sub.blocks, establishing a
		// happens-before edge for all subscribers reading after close.
		for _, sub := range subs {
			close(sub.blocks)
		}
	}()

	startTimestamp := batch.startTime.Add(-time.Second)
	endTimestamp := batch.endTime.Add(time.Second)

	err := f.actionHandler.SeisRecordsQueryEach(f.ctx, startTimestamp, endTimestamp, func(record model.SeisRecord) error {
		_, sampleRate, channelData, err := record.Decode()
		if err != nil {
			return fmt.Errorf("failed to decode seismic waveform record on timestamp %d: %w", record.RecordTime, err)
		}

		active := 0
		for _, sub := range subs {
			select {
			case <-sub.done:
				continue
			default:
			}
			active++

			var samples []int32
			for i := range channelData {
				if channelData[i].ChannelCode == sub.channelCode {
					samples = channelData[i].Data
					break
				}
			}
			if len(samples) == 0 {
				continue
			}

			blk := rawChannelBlock{
				sampleRate: sampleRate,
				timestamp:  record.RecordTime,
				samples:    samples,
			}
			select {
			case sub.blocks <- blk:
			case <-sub.done:
			case <-f.ctx.Done():
				return f.ctx.Err()
			}
		}

		if active == 0 {
			return errAllSubscribersClosed
		}
		return nil
	})
	if err != nil && !errors.Is(err, errAllSubscribersClosed) {
		batch.err = fmt.Errorf("failed to query seismic waveform records: %w", err)
	}
}

func (f *rowFanout) wait() {
	f.dbRunning.Wait()
}

var _ heligo.BlockDataProvider = (*fanoutProvider)(nil)

type fanoutProvider struct {
	base        *provider
	channelCode string
	consumerID  int
	fanout      *rowFanout
}

func (p *fanoutProvider) GetPlotName() string { return p.base.GetPlotName() }
func (p *fanoutProvider) GetStation() string  { return p.base.GetStation() }
func (p *fanoutProvider) GetNetwork() string  { return p.base.GetNetwork() }
func (p *fanoutProvider) GetChannel() string  { return p.channelCode }
func (p *fanoutProvider) GetLocation() string { return p.base.GetLocation() }

func (p *fanoutProvider) StreamBlocks(ctx context.Context, startTime, endTime time.Time, yield func(heligo.SampleBlock) error) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if yield == nil {
		return errors.New("helicorder block yield callback is nil")
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	batch, sub, err := p.fanout.join(p.consumerID, p.channelCode, startTime, endTime)
	if err != nil {
		return err
	}

	emitter := newBlockEmitter(startTime, endTime, yield)
	for {
		select {
		case <-ctx.Done():
			p.fanout.detach(batch, p.consumerID, sub)
			return ctx.Err()
		case blk, ok := <-sub.blocks:
			if !ok {
				return batch.err
			}
			if err := emitter.emit(blk.sampleRate, blk.timestamp, blk.samples); err != nil {
				p.fanout.detach(batch, p.consumerID, sub)
				return err
			}
		}
	}
}
