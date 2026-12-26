package seedlink

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/anyshake/observer/internal/dao/model"
	"github.com/anyshake/observer/internal/hardware/explorer"
	"github.com/anyshake/observer/internal/testsupport"
	"github.com/anyshake/observer/pkg/logger"
	"github.com/anyshake/observer/pkg/ringbuf"
	"github.com/bclswl0827/slgo/handlers"
	"gorm.io/gorm"
)

func TestQueryHistoryIncludesUncommittedTail(t *testing.T) {
	logger.Init()
	database, handler := testsupport.OpenDAO(t)
	started := time.Date(2026, time.October, 18, 1, 0, 0, 0, time.UTC)
	testsupport.EnsureSeisTable(t, database, started)
	recentBuffer := ringbuf.New[explorer.Event](seedLinkHistoryBufferSize)
	for second := -1; second <= 10; second++ {
		event := explorer.Event{
			Timestamp: started.Add(time.Duration(second) * time.Second), SampleRate: 1,
			ChannelData: []explorer.ChannelData{
				{ChannelCode: "EHZ", Data: []int32{int32(second)}},
				{ChannelCode: "EHN", Data: []int32{int32(-second)}},
				{ChannelCode: "EHE", Data: []int32{999}},
			},
		}
		if second <= 1 {
			var record model.SeisRecord
			if err := record.Encode(event.Timestamp, event.SampleRate, event.ChannelData); err != nil {
				t.Fatal(err)
			}
			if err := handler.SeisRecordsCreate(t.Context(), record); err != nil {
				t.Fatal(err)
			}
		}
		if second >= 1 {
			event.ChannelData[0].Data = []int32{int32(second + 100)}
			recentBuffer.Push(event)
		}
	}
	source := &provider{ctx: context.Background(), actionHandler: handler, recentBuffer: recentBuffer}
	packets, err := source.QueryHistory(started, started.Add(10*time.Second), []handlers.SeedLinkChannel{{ChannelName: "EHZ"}, {ChannelName: "EHN"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(packets) != 20 {
		t.Fatalf("history contains %d packets, want 20 without gaps or duplicates", len(packets))
	}
	for second := 0; second < 10; second++ {
		for index, channel := range []string{"EHN", "EHZ"} {
			packet := packets[second*2+index]
			want := int32(-second)
			if channel == "EHZ" {
				want = int32(second)
				if second >= 1 {
					want += 100
				}
			}
			if packet.Timestamp != started.Add(time.Duration(second)*time.Second).UnixMilli() || packet.Channel != channel || len(packet.DataArr) != 1 || packet.DataArr[0] != want {
				t.Fatalf("second %d channel %s: %#v, want sample %d", second, channel, packet, want)
			}
		}
	}
}

func TestQueryHistoryIncludesRecordCrossingStart(t *testing.T) {
	logger.Init()
	database, handler := testsupport.OpenDAO(t)
	started := time.Date(2026, time.October, 18, 0, 0, 0, 0, time.UTC)
	recordTime := started.Add(-250 * time.Millisecond)
	testsupport.EnsureSeisTable(t, database, recordTime)
	testsupport.EnsureSeisTable(t, database, started)
	var record model.SeisRecord
	if err := record.Encode(recordTime, 4, []explorer.ChannelData{{ChannelCode: "EHZ", Data: []int32{1, 2, 3, 4}}}); err != nil {
		t.Fatal(err)
	}
	if err := handler.SeisRecordsCreate(t.Context(), record); err != nil {
		t.Fatal(err)
	}
	source := &provider{ctx: context.Background(), actionHandler: handler}
	// The lookback must also work at midnight and across multi-hour windows.
	for _, duration := range []time.Duration{500 * time.Millisecond, time.Hour} {
		packets, err := source.QueryHistory(started, started.Add(duration), []handlers.SeedLinkChannel{{ChannelName: "EHZ"}})
		if err != nil {
			t.Fatal(err)
		}
		if len(packets) != 1 || packets[0].Timestamp != recordTime.UnixMilli() || len(packets[0].DataArr) != 4 {
			t.Fatalf("duration %s: history omitted the record crossing start: %#v", duration, packets)
		}
	}
}

func TestQueryHistoryRetainsSnapshotDuringQuery(t *testing.T) {
	logger.Init()
	database, handler := testsupport.OpenDAO(t)
	started := time.Date(2026, time.October, 18, 1, 0, 0, 0, time.UTC)
	testsupport.EnsureSeisTable(t, database, started)
	recentBuffer := ringbuf.New[explorer.Event](2)
	push := func(second int) {
		recentBuffer.Push(explorer.Event{
			Timestamp: started.Add(time.Duration(second) * time.Second), SampleRate: 1,
			ChannelData: []explorer.ChannelData{{ChannelCode: "EHZ", Data: []int32{int32(second)}}},
		})
	}
	push(0)
	push(1)
	// Advance the live ring after QueryHistory takes its snapshot and before
	// the empty database query finishes, without using sleeps.
	if err := database.Database.Callback().Row().Before("gorm:row").Register("seedlink:advance_ring", func(*gorm.DB) {
		push(10)
		push(11)
	}); err != nil {
		t.Fatal(err)
	}
	source := &provider{ctx: context.Background(), actionHandler: handler, recentBuffer: recentBuffer}
	packets, err := source.QueryHistory(started, started.Add(2*time.Second), []handlers.SeedLinkChannel{{ChannelName: "EHZ"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(packets) != 2 || packets[0].Timestamp != started.UnixMilli() || packets[1].Timestamp != started.Add(time.Second).UnixMilli() {
		t.Fatalf("uncommitted history was evicted during the query: %#v", packets)
	}
}

func TestStreamHistoryBatchesInOrderAndStopsOnError(t *testing.T) {
	logger.Init()
	database, handler := testsupport.OpenDAO(t)
	started := time.Date(2026, time.October, 18, 2, 0, 0, 0, time.UTC)
	testsupport.EnsureSeisTable(t, database, started)

	totalSeconds := seedLinkStreamBatchSize + 15
	records := make([]model.SeisRecord, 0, totalSeconds)
	for second := range totalSeconds {
		var record model.SeisRecord
		if err := record.Encode(started.Add(time.Duration(second)*time.Second), 1, []explorer.ChannelData{
			{ChannelCode: "EHZ", Data: []int32{int32(second)}},
			{ChannelCode: "EHN", Data: []int32{int32(-second)}},
		}); err != nil {
			t.Fatal(err)
		}
		records = append(records, record)
	}
	if err := handler.SeisRecordsCreate(t.Context(), records...); err != nil {
		t.Fatal(err)
	}

	source := &provider{ctx: context.Background(), actionHandler: handler}
	channels := []handlers.SeedLinkChannel{{ChannelName: "EHZ"}, {ChannelName: "EHN"}}

	var batchSizes []int
	var received []handlers.SeedLinkDataPacket
	err := source.StreamHistory(t.Context(), started, started.Add(time.Duration(totalSeconds)*time.Second), channels, func(batch []handlers.SeedLinkDataPacket) error {
		if len(batch) == 0 {
			t.Fatal("StreamHistory yielded an empty batch")
		}
		if len(batch) > seedLinkStreamBatchSize {
			t.Fatalf("batch size %d exceeded limit %d", len(batch), seedLinkStreamBatchSize)
		}
		batchSizes = append(batchSizes, len(batch))
		received = append(received, batch...)
		return nil
	})
	if err != nil {
		t.Fatalf("StreamHistory() error = %v", err)
	}
	if len(batchSizes) < 2 {
		t.Fatalf("expected multiple streamed batches, got %v", batchSizes)
	}
	if len(received) != totalSeconds*2 {
		t.Fatalf("received %d packets, want %d", len(received), totalSeconds*2)
	}
	for i := 1; i < len(received); i++ {
		if received[i].Timestamp < received[i-1].Timestamp {
			t.Fatalf("packet %d timestamp %d < previous %d", i, received[i].Timestamp, received[i-1].Timestamp)
		}
	}

	stopErr := errors.New("stop streaming")
	batchesBeforeStop := 0
	err = source.StreamHistory(t.Context(), started, started.Add(time.Duration(totalSeconds)*time.Second), channels, func(batch []handlers.SeedLinkDataPacket) error {
		batchesBeforeStop++
		return stopErr
	})
	if !errors.Is(err, stopErr) {
		t.Fatalf("StreamHistory() error = %v, want %v", err, stopErr)
	}
	if batchesBeforeStop != 1 {
		t.Fatalf("StreamHistory yielded %d batches after error, want 1", batchesBeforeStop)
	}
}

func TestStreamHistoryDeduplicatesSplitWindowBoundary(t *testing.T) {
	logger.Init()
	database, handler := testsupport.OpenDAO(t)
	window := time.Hour
	started := time.Date(2026, time.October, 18, 3, 0, 0, 0, time.UTC)
	boundary := started.Add(-time.Second).Add(window)
	testsupport.EnsureSeisTable(t, database, started)
	testsupport.EnsureSeisTable(t, database, boundary)

	var record model.SeisRecord
	if err := record.Encode(boundary, 1, []explorer.ChannelData{
		{ChannelCode: "EHZ", Data: []int32{42}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := handler.SeisRecordsCreate(t.Context(), record); err != nil {
		t.Fatal(err)
	}

	source := &provider{ctx: context.Background(), actionHandler: handler}
	var got []handlers.SeedLinkDataPacket
	err := source.StreamHistory(t.Context(), started, started.Add(window), []handlers.SeedLinkChannel{{ChannelName: "EHZ"}}, func(batch []handlers.SeedLinkDataPacket) error {
		got = append(got, batch...)
		return nil
	})
	if err != nil {
		t.Fatalf("StreamHistory() error = %v", err)
	}
	if len(got) != 1 || got[0].Timestamp != boundary.UnixMilli() {
		t.Fatalf("split window boundary packets = %#v, want single packet at %d", got, boundary.UnixMilli())
	}
}

func TestStreamHistoryCancelsMidStream(t *testing.T) {
	logger.Init()
	database, handler := testsupport.OpenDAO(t)
	started := time.Date(2026, time.October, 18, 4, 0, 0, 0, time.UTC)
	testsupport.EnsureSeisTable(t, database, started)

	totalSeconds := seedLinkStreamBatchSize + 10
	records := make([]model.SeisRecord, 0, totalSeconds)
	for second := range totalSeconds {
		var record model.SeisRecord
		if err := record.Encode(started.Add(time.Duration(second)*time.Second), 1, []explorer.ChannelData{
			{ChannelCode: "EHZ", Data: []int32{int32(second)}},
		}); err != nil {
			t.Fatal(err)
		}
		records = append(records, record)
	}
	if err := handler.SeisRecordsCreate(t.Context(), records...); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	source := &provider{ctx: context.Background(), actionHandler: handler}
	yields := 0
	err := source.StreamHistory(ctx, started, started.Add(time.Duration(totalSeconds)*time.Second), []handlers.SeedLinkChannel{{ChannelName: "EHZ"}}, func(batch []handlers.SeedLinkDataPacket) error {
		yields++
		cancel()
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("StreamHistory() error = %v, want context.Canceled", err)
	}
	if yields != 1 {
		t.Fatalf("yields = %d, want 1", yields)
	}
}

func TestStreamHistoryAllowsMultiHourBackfillAndRejectsOverLimit(t *testing.T) {
	logger.Init()
	database, handler := testsupport.OpenDAO(t)
	started := time.Date(2026, time.October, 18, 5, 0, 0, 0, time.UTC)
	testsupport.EnsureSeisTable(t, database, started)

	offsets := []time.Duration{0, 90 * time.Minute, 150 * time.Minute}
	for idx, offset := range offsets {
		var record model.SeisRecord
		if err := record.Encode(started.Add(offset), 1, []explorer.ChannelData{
			{ChannelCode: "EHZ", Data: []int32{int32(idx + 1)}},
		}); err != nil {
			t.Fatal(err)
		}
		if err := handler.SeisRecordsCreate(t.Context(), record); err != nil {
			t.Fatal(err)
		}
	}

	source := &provider{ctx: context.Background(), actionHandler: handler}
	channels := []handlers.SeedLinkChannel{{ChannelName: "EHZ"}}

	var got []handlers.SeedLinkDataPacket
	if err := source.StreamHistory(t.Context(), started, started.Add(3*time.Hour), channels, func(batch []handlers.SeedLinkDataPacket) error {
		got = append(got, batch...)
		return nil
	}); err != nil {
		t.Fatalf("3-hour StreamHistory() error = %v", err)
	}
	if len(got) != len(offsets) {
		t.Fatalf("3-hour backfill got %d packets, want %d", len(got), len(offsets))
	}
	for i, offset := range offsets {
		if want := started.Add(offset).UnixMilli(); got[i].Timestamp != want {
			t.Fatalf("packet %d timestamp = %d, want %d", i, got[i].Timestamp, want)
		}
	}

	if err := source.StreamHistory(t.Context(), started, started.Add(seedLinkMaxHistoryWindow+time.Second), channels, func([]handlers.SeedLinkDataPacket) error {
		return nil
	}); err == nil {
		t.Fatal("query exceeding 24-hour SeedLink history limit was accepted")
	}
}
