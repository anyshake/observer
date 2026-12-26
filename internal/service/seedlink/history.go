package seedlink

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/anyshake/observer/internal/dao/model"
	"github.com/anyshake/observer/internal/hardware/explorer"
	"github.com/bclswl0827/slgo/handlers"
)

const (
	seedLinkStreamBatchSize  = 64
	seedLinkMaxHistoryWindow = 24 * time.Hour
)

var (
	_ handlers.SeedLinkProvider        = (*provider)(nil)
	_ handlers.SeedLinkHistoryStreamer = (*provider)(nil)
)

type timestampGroup struct {
	timestamp int64
	packets   []handlers.SeedLinkDataPacket
}

func (p *provider) QueryHistory(startTime, endTime time.Time, channels []handlers.SeedLinkChannel) ([]handlers.SeedLinkDataPacket, error) {
	var packets []handlers.SeedLinkDataPacket
	err := p.StreamHistory(p.ctx, startTime, endTime, channels, func(batch []handlers.SeedLinkDataPacket) error {
		packets = append(packets, batch...)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return packets, nil
}

// StreamHistory streams historical packets in global timestamp order using bounded
// batches instead of loading the entire query window into memory at once.
func (p *provider) StreamHistory(
	ctx context.Context,
	startTime, endTime time.Time,
	channels []handlers.SeedLinkChannel,
	yield func([]handlers.SeedLinkDataPacket) error,
) error {
	if yield == nil {
		return errors.New("history yield callback is nil")
	}

	queryCtx, cleanup := p.streamContext(ctx)
	defer cleanup()
	if err := queryCtx.Err(); err != nil {
		return err
	}

	if endTime.IsZero() {
		endTime = p.timeSource.Now()
	}

	channelSet := make(map[string]struct{}, len(channels))
	for _, ch := range channels {
		channelSet[ch.ChannelName] = struct{}{}
	}
	if len(channelSet) == 0 {
		return nil
	}
	if startTime.After(endTime) {
		return errors.New("start time is after end time")
	}
	if endTime.Sub(startTime) > seedLinkMaxHistoryWindow {
		return fmt.Errorf("duration between start time and end time exceeds %s limit", seedLinkMaxHistoryWindow)
	}

	// Retain this snapshot across the database query: a slow query must not
	// lose uncommitted records when the shared ring advances in the meantime.
	var initialSnapshot []explorer.Event
	if p.recentBuffer != nil {
		initialSnapshot = p.recentBuffer.Values()
	}
	buffered := collectBufferedGroups(initialSnapshot, channelSet, startTime, endTime)
	bufIdx := 0

	batch := make([]handlers.SeedLinkDataPacket, 0, seedLinkStreamBatchSize)
	var hasEmitted bool
	var lastEmittedTimestamp int64

	flushBatch := func() error {
		if len(batch) == 0 {
			return nil
		}
		if err := queryCtx.Err(); err != nil {
			return err
		}
		if err := yield(batch); err != nil {
			return err
		}
		batch = batch[:0]
		return nil
	}

	emitPacket := func(packet handlers.SeedLinkDataPacket) error {
		if hasEmitted && packet.Timestamp < lastEmittedTimestamp {
			return nil
		}
		batch = append(batch, packet)
		lastEmittedTimestamp = packet.Timestamp
		hasEmitted = true
		if len(batch) >= cap(batch) {
			return flushBatch()
		}
		return nil
	}

	emitRecord := func(record model.SeisRecord) error {
		// Emit buffered records strictly preceding this database timestamp.
		for bufIdx < len(buffered) && buffered[bufIdx].timestamp < record.RecordTime {
			for _, pkt := range buffered[bufIdx].packets {
				if err := emitPacket(pkt); err != nil {
					return err
				}
			}
			bufIdx++
		}

		_, sampleRate, channelData, err := record.Decode()
		if err != nil {
			return err
		}

		dbPackets := make([]handlers.SeedLinkDataPacket, 0, len(channelData))
		for _, data := range channelData {
			if _, exists := channelSet[data.ChannelCode]; !exists {
				continue
			}
			pkt := handlers.SeedLinkDataPacket{
				Timestamp:  record.RecordTime,
				SampleRate: sampleRate,
				Channel:    data.ChannelCode,
				DataArr:    data.Data,
			}
			if packetOverlapsWindow(pkt, startTime, endTime) {
				dbPackets = append(dbPackets, pkt)
			}
		}

		// Buffered data wins over database duplicates at the same timestamp.
		if bufIdx < len(buffered) && buffered[bufIdx].timestamp == record.RecordTime {
			merged := mergeTimestampPackets(dbPackets, buffered[bufIdx].packets)
			bufIdx++
			for _, pkt := range merged {
				if err := emitPacket(pkt); err != nil {
					return err
				}
			}
			return nil
		}

		if len(dbPackets) > 1 {
			sort.Slice(dbPackets, func(i, j int) bool {
				return dbPackets[i].Channel < dbPackets[j].Channel
			})
		}
		for _, pkt := range dbPackets {
			if err := emitPacket(pkt); err != nil {
				return err
			}
		}
		return nil
	}

	// Hardware archive events contain one second of samples. Include the event
	// crossing the requested start; slgo trims it on the sample grid.
	if err := p.actionHandler.SeisRecordsQueryEach(queryCtx, startTime.Add(-time.Second), endTime, emitRecord); err != nil {
		return err
	}

	var tailSnapshot []explorer.Event
	if p.recentBuffer != nil {
		tailSnapshot = p.recentBuffer.Values()
	}
	remaining := mergeRemainingBuffered(buffered[bufIdx:], collectBufferedGroups(tailSnapshot, channelSet, startTime, endTime))
	for _, group := range remaining {
		if hasEmitted && group.timestamp <= lastEmittedTimestamp {
			continue
		}
		for _, pkt := range group.packets {
			if err := emitPacket(pkt); err != nil {
				return err
			}
		}
	}

	return flushBatch()
}

func (p *provider) streamContext(ctx context.Context) (context.Context, func()) {
	if ctx == nil {
		if p.ctx != nil {
			return p.ctx, func() {}
		}
		return context.Background(), func() {}
	}
	if p.ctx == nil || p.ctx == ctx {
		return ctx, func() {}
	}
	merged, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(p.ctx, cancel)
	return merged, func() {
		stop()
		cancel()
	}
}

func packetOverlapsWindow(packet handlers.SeedLinkDataPacket, startTime, endTime time.Time) bool {
	if packet.SampleRate <= 0 || len(packet.DataArr) == 0 {
		return false
	}
	recordStart := time.UnixMilli(packet.Timestamp)
	recordDuration := time.Duration(len(packet.DataArr)/packet.SampleRate)*time.Second +
		time.Duration(len(packet.DataArr)%packet.SampleRate)*time.Second/time.Duration(packet.SampleRate)
	return recordStart.Before(endTime) && recordStart.Add(recordDuration).After(startTime)
}

func collectBufferedGroups(
	events []explorer.Event,
	channelSet map[string]struct{},
	startTime, endTime time.Time,
) []timestampGroup {
	if len(events) == 0 {
		return nil
	}

	type packetKey struct {
		timestamp int64
		channel   string
	}
	byKey := make(map[packetKey]handlers.SeedLinkDataPacket)
	for _, event := range events {
		timestamp := event.Timestamp.UnixMilli()
		for _, data := range event.ChannelData {
			if _, exists := channelSet[data.ChannelCode]; !exists {
				continue
			}
			pkt := handlers.SeedLinkDataPacket{
				Timestamp:  timestamp,
				SampleRate: event.SampleRate,
				Channel:    data.ChannelCode,
				DataArr:    data.Data,
			}
			if packetOverlapsWindow(pkt, startTime, endTime) {
				byKey[packetKey{timestamp: timestamp, channel: pkt.Channel}] = pkt
			}
		}
	}
	if len(byKey) == 0 {
		return nil
	}

	packets := make([]handlers.SeedLinkDataPacket, 0, len(byKey))
	for _, pkt := range byKey {
		packets = append(packets, pkt)
	}
	sort.Slice(packets, func(i, j int) bool {
		if packets[i].Timestamp == packets[j].Timestamp {
			return packets[i].Channel < packets[j].Channel
		}
		return packets[i].Timestamp < packets[j].Timestamp
	})

	groups := make([]timestampGroup, 0, len(packets))
	for _, pkt := range packets {
		if n := len(groups); n > 0 && groups[n-1].timestamp == pkt.Timestamp {
			groups[n-1].packets = append(groups[n-1].packets, pkt)
		} else {
			groups = append(groups, timestampGroup{
				timestamp: pkt.Timestamp,
				packets:   []handlers.SeedLinkDataPacket{pkt},
			})
		}
	}
	return groups
}

func mergeTimestampPackets(dbPackets, bufPackets []handlers.SeedLinkDataPacket) []handlers.SeedLinkDataPacket {
	if len(dbPackets) == 0 {
		return bufPackets
	}
	if len(bufPackets) == 0 {
		sort.Slice(dbPackets, func(i, j int) bool {
			return dbPackets[i].Channel < dbPackets[j].Channel
		})
		return dbPackets
	}

	byChannel := make(map[string]handlers.SeedLinkDataPacket, len(dbPackets)+len(bufPackets))
	for _, pkt := range dbPackets {
		byChannel[pkt.Channel] = pkt
	}
	for _, pkt := range bufPackets {
		byChannel[pkt.Channel] = pkt
	}

	merged := make([]handlers.SeedLinkDataPacket, 0, len(byChannel))
	for _, pkt := range byChannel {
		merged = append(merged, pkt)
	}
	sort.Slice(merged, func(i, j int) bool {
		return merged[i].Channel < merged[j].Channel
	})
	return merged
}

func mergeRemainingBuffered(initial, fresh []timestampGroup) []timestampGroup {
	if len(initial) == 0 {
		return fresh
	}
	if len(fresh) == 0 {
		return initial
	}

	merged := make([]timestampGroup, 0, len(initial)+len(fresh))
	i, j := 0, 0
	for i < len(initial) && j < len(fresh) {
		switch {
		case initial[i].timestamp < fresh[j].timestamp:
			merged = append(merged, initial[i])
			i++
		case fresh[j].timestamp < initial[i].timestamp:
			merged = append(merged, fresh[j])
			j++
		default:
			merged = append(merged, timestampGroup{
				timestamp: initial[i].timestamp,
				packets:   mergeTimestampPackets(initial[i].packets, fresh[j].packets),
			})
			i++
			j++
		}
	}
	merged = append(merged, initial[i:]...)
	merged = append(merged, fresh[j:]...)
	return merged
}
