package helicorder

import (
	"reflect"
	"testing"
	"time"

	"github.com/anyshake/observer/internal/hardware/explorer"
	"github.com/bclswl0827/heligo"
)

func TestBlockEmitterChannelExtraction(t *testing.T) {
	t.Parallel()

	const timestamp = int64(1_700_000_000_000)
	start := time.UnixMilli(timestamp)
	end := start.Add(10 * time.Second)

	var blocks []heligo.SampleBlock
	emitter := newBlockEmitter(start, end, func(b heligo.SampleBlock) error {
		blocks = append(blocks, heligo.SampleBlock{
			StartTime:      b.StartTime,
			SampleInterval: b.SampleInterval,
			Values:         append([]int32(nil), b.Values...),
		})
		return nil
	})

	channels := []explorer.ChannelData{
		{ChannelCode: "HNE", Data: []int32{40, 50, 60}},
		{ChannelCode: "HNZ", Data: []int32{10, 20, 30}},
	}
	if err := emitter.emitChannelData(3, timestamp, channels, "HNZ"); err != nil {
		t.Fatalf("emitChannelData() error = %v", err)
	}
	if len(blocks) != 1 {
		t.Fatalf("expected 1 block, got %d", len(blocks))
	}
	if !blocks[0].StartTime.Equal(start) {
		t.Errorf("StartTime = %v, want %v", blocks[0].StartTime, start)
	}
	if wantInterval := sampleIntervalForRate(3); blocks[0].SampleInterval != wantInterval {
		t.Errorf("SampleInterval = %v, want %v", blocks[0].SampleInterval, wantInterval)
	}
	if wantValues := []int32{10, 20, 30}; !reflect.DeepEqual(blocks[0].Values, wantValues) {
		t.Errorf("Values = %v, want %v", blocks[0].Values, wantValues)
	}
}

func TestBlockEmitterSkipsMissingChannelAndInvalidRate(t *testing.T) {
	t.Parallel()

	start := time.UnixMilli(0)
	end := start.Add(time.Minute)
	var count int
	emitter := newBlockEmitter(start, end, func(heligo.SampleBlock) error {
		count++
		return nil
	})

	if err := emitter.emitChannelData(2, 0, []explorer.ChannelData{
		{ChannelCode: "HNZ", Data: []int32{10, 20}},
	}, "HNN"); err != nil {
		t.Fatal(err)
	}
	if err := emitter.emitChannelData(0, 0, []explorer.ChannelData{
		{ChannelCode: "HNZ", Data: []int32{10}},
	}, "HNZ"); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("yielded %d blocks, want 0", count)
	}
}

func TestBlockEmitterHandlesPartialRecordAndWindowBounds(t *testing.T) {
	t.Parallel()

	start := time.UnixMilli(1_000)
	end := time.UnixMilli(2_000)
	var blocks []heligo.SampleBlock
	emitter := newBlockEmitter(start, end, func(b heligo.SampleBlock) error {
		blocks = append(blocks, heligo.SampleBlock{
			StartTime:      b.StartTime,
			SampleInterval: b.SampleInterval,
			Values:         append([]int32(nil), b.Values...),
		})
		return nil
	})

	// Straddles start: samples at 500..1400ms (10 Hz); only 1000..1400ms fall in [1000, 2000).
	if err := emitter.emit(10, 500, []int32{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}); err != nil {
		t.Fatal(err)
	}
	// Partial record inside window: 2 samples at 1500, 1600ms.
	if err := emitter.emit(10, 1_500, []int32{10, 11}); err != nil {
		t.Fatal(err)
	}
	// Straddles end: samples at 1700..2600ms; only 1700, 1800, 1900ms fall in [1000, 2000).
	if err := emitter.emit(10, 1_700, []int32{20, 21, 22, 23, 24, 25, 26, 27, 28, 29}); err != nil {
		t.Fatal(err)
	}

	if len(blocks) != 3 {
		t.Fatalf("got %d blocks, want 3", len(blocks))
	}
	if !blocks[0].StartTime.Equal(time.UnixMilli(1_000)) || !reflect.DeepEqual(blocks[0].Values, []int32{5, 6, 7, 8, 9}) {
		t.Errorf("block[0] = %+v", blocks[0])
	}
	if !blocks[1].StartTime.Equal(time.UnixMilli(1_500)) || !reflect.DeepEqual(blocks[1].Values, []int32{10, 11}) {
		t.Errorf("block[1] = %+v", blocks[1])
	}
	if !blocks[2].StartTime.Equal(time.UnixMilli(1_700)) || !reflect.DeepEqual(blocks[2].Values, []int32{20, 21, 22}) {
		t.Errorf("block[2] = %+v", blocks[2])
	}
}

func TestBlockEmitterSkipsBackwardOverlap(t *testing.T) {
	t.Parallel()

	start := time.UnixMilli(1_000)
	end := time.UnixMilli(5_000)
	var blocks []heligo.SampleBlock
	emitter := newBlockEmitter(start, end, func(b heligo.SampleBlock) error {
		blocks = append(blocks, heligo.SampleBlock{
			StartTime:      b.StartTime,
			SampleInterval: b.SampleInterval,
			Values:         append([]int32(nil), b.Values...),
		})
		return nil
	})

	// First record: 1000, 1100, 1200, 1300ms.
	if err := emitter.emit(10, 1_000, []int32{1, 2, 3, 4}); err != nil {
		t.Fatal(err)
	}
	// Second record starts 150ms earlier than last sample (1150, 1250, 1350, 1450ms).
	// Samples before 1300ms must be skipped so heligo's monotonic check never fails.
	if err := emitter.emit(10, 1_150, []int32{10, 20, 30, 40}); err != nil {
		t.Fatal(err)
	}

	if len(blocks) != 2 {
		t.Fatalf("got %d blocks, want 2", len(blocks))
	}
	if !blocks[1].StartTime.Equal(time.UnixMilli(1_350)) || !reflect.DeepEqual(blocks[1].Values, []int32{30, 40}) {
		t.Fatalf("overlapping block = %+v, want start 1350ms values [30 40]", blocks[1])
	}
}

func BenchmarkBlockEmitterEmitChannelData(b *testing.B) {
	channels := []explorer.ChannelData{
		{ChannelCode: "HNE", Data: make([]int32, 100)},
		{ChannelCode: "HNN", Data: make([]int32, 100)},
		{ChannelCode: "HNZ", Data: make([]int32, 100)},
	}
	start := time.UnixMilli(1_700_000_000_000)
	end := start.Add(15 * time.Minute)

	b.ReportAllocs()
	for b.Loop() {
		emitter := newBlockEmitter(start, end, func(heligo.SampleBlock) error { return nil })
		_ = emitter.emitChannelData(100, 1_700_000_000_000, channels, "HNZ")
	}
}
