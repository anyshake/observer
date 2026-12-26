package helicorder

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anyshake/observer/internal/dao/model"
	"github.com/anyshake/observer/internal/hardware/explorer"
	"github.com/anyshake/observer/internal/testsupport"
	"github.com/anyshake/observer/pkg/logger"
	"github.com/anyshake/observer/pkg/timesource"
	"gorm.io/gorm"
)

func TestRenderChannelsSingleDatabasePass(t *testing.T) {
	logger.Init()
	database, handler := testsupport.OpenDAO(t)
	testsupport.InitStation(t, handler)

	fixed := time.Date(2026, time.October, 8, 1, 2, 3, 0, time.UTC)
	testsupport.EnsureSeisTable(t, database, fixed.Add(-24*time.Hour))
	testsupport.EnsureSeisTable(t, database, fixed)
	testsupport.EnsureSeisTable(t, database, fixed.Add(24*time.Hour))

	var records []model.SeisRecord
	for second := range 5 {
		var record model.SeisRecord
		if err := record.Encode(fixed.Add(time.Duration(second)*time.Second), 10, []explorer.ChannelData{
			{ChannelCode: "EHZ", Data: []int32{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}},
			{ChannelCode: "EHN", Data: []int32{-1, -2, -3, -4, -5, -6, -7, -8, -9, -10}},
			{ChannelCode: "EHE", Data: []int32{5, -5, 5, -5, 5, -5, 5, -5, 5, -5}},
		}); err != nil {
			t.Fatal(err)
		}
		records = append(records, record)
	}
	if err := handler.SeisRecordsCreate(t.Context(), records...); err != nil {
		t.Fatal(err)
	}

	outDir := t.TempDir()
	svc := New(t.Context(), testsupport.NewHardware(), handler, timesource.New(func() time.Time { return fixed }))
	if err := setConstraint(t, handler, svc, "file_path", outDir); err != nil {
		t.Fatal(err)
	}
	if err := setConstraint(t, handler, svc, "time_span", TIMESPAN_30_MINUTES); err != nil {
		t.Fatal(err)
	}
	if err := setConstraint(t, handler, svc, "image_size", int64(400)); err != nil {
		t.Fatal(err)
	}
	if err := setConstraint(t, handler, svc, "span_samples", int64(200)); err != nil {
		t.Fatal(err)
	}
	if err := svc.Init(t.Context()); err != nil {
		t.Fatal(err)
	}

	var rowQueries atomic.Int64
	if err := database.Database.Callback().Row().Before("gorm:row").Register("helicorder:count_rows", func(*gorm.DB) {
		rowQueries.Add(1)
	}); err != nil {
		t.Fatal(err)
	}

	targets := []channelRenderTarget{
		{channelCode: "EHZ", scaleFactor: 1, filePath: filepath.Join(outDir, "ehz.svg")},
		{channelCode: "EHN", scaleFactor: 1, filePath: filepath.Join(outDir, "ehn.svg")},
		{channelCode: "EHE", scaleFactor: 1, filePath: filepath.Join(outDir, "ehe.svg")},
	}
	svc.renderChannels(t.Context(), fixed, targets)

	for _, target := range targets {
		info, err := os.Stat(target.filePath)
		if err != nil || info.Size() == 0 {
			t.Fatalf("channel %s output missing or empty: info=%v err=%v", target.channelCode, info, err)
		}
	}

	// 24h / 30m = 48 rows; row 0 crosses previous day (-1s) and row 47 crosses
	// next day (+1s), totaling 50 table queries for ONE shared pass (vs 150 for 3 passes).
	if got := rowQueries.Load(); got != 50 {
		t.Fatalf("database row queries = %d, want 50 (single pass for all 3 channels)", got)
	}
}

func TestRenderChannelsPartialFailureDoesNotDeadlock(t *testing.T) {
	logger.Init()
	database, handler := testsupport.OpenDAO(t)
	testsupport.InitStation(t, handler)

	fixed := time.Date(2026, time.October, 8, 1, 2, 3, 0, time.UTC)
	testsupport.EnsureSeisTable(t, database, fixed.Add(-24*time.Hour))
	testsupport.EnsureSeisTable(t, database, fixed)
	testsupport.EnsureSeisTable(t, database, fixed.Add(24*time.Hour))

	var record model.SeisRecord
	if err := record.Encode(fixed, 2, []explorer.ChannelData{
		{ChannelCode: "EHZ", Data: []int32{1, 2}},
		{ChannelCode: "EHE", Data: []int32{3, 4}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := handler.SeisRecordsCreate(t.Context(), record); err != nil {
		t.Fatal(err)
	}

	outDir := t.TempDir()
	svc := New(t.Context(), testsupport.NewHardware(), handler, timesource.New(func() time.Time { return fixed }))
	if err := setConstraint(t, handler, svc, "file_path", outDir); err != nil {
		t.Fatal(err)
	}
	if err := setConstraint(t, handler, svc, "time_span", TIMESPAN_30_MINUTES); err != nil {
		t.Fatal(err)
	}
	if err := setConstraint(t, handler, svc, "image_size", int64(400)); err != nil {
		t.Fatal(err)
	}
	if err := setConstraint(t, handler, svc, "span_samples", int64(200)); err != nil {
		t.Fatal(err)
	}
	if err := svc.Init(t.Context()); err != nil {
		t.Fatal(err)
	}

	// Second target points to a nonexistent parent directory so RenderFile fails immediately.
	targets := []channelRenderTarget{
		{channelCode: "EHZ", scaleFactor: 1, filePath: filepath.Join(outDir, "ehz.svg")},
		{channelCode: "EHN", scaleFactor: 1, filePath: filepath.Join(outDir, "missing-dir", "ehn.svg")},
		{channelCode: "EHE", scaleFactor: 1, filePath: filepath.Join(outDir, "ehe.svg")},
	}
	svc.renderChannels(t.Context(), fixed, targets)

	for _, path := range []string{targets[0].filePath, targets[2].filePath} {
		info, err := os.Stat(path)
		if err != nil || info.Size() == 0 {
			t.Fatalf("healthy channel output %s missing or empty: info=%v err=%v", path, info, err)
		}
	}
}

func TestRenderChannelsCancelsCleanly(t *testing.T) {
	logger.Init()
	database, handler := testsupport.OpenDAO(t)
	testsupport.InitStation(t, handler)

	fixed := time.Date(2026, time.October, 8, 1, 2, 3, 0, time.UTC)
	testsupport.EnsureSeisTable(t, database, fixed.Add(-24*time.Hour))
	testsupport.EnsureSeisTable(t, database, fixed)
	testsupport.EnsureSeisTable(t, database, fixed.Add(24*time.Hour))

	outDir := t.TempDir()
	svc := New(t.Context(), testsupport.NewHardware(), handler, timesource.New(func() time.Time { return fixed }))
	if err := setConstraint(t, handler, svc, "file_path", outDir); err != nil {
		t.Fatal(err)
	}
	if err := setConstraint(t, handler, svc, "time_span", TIMESPAN_30_MINUTES); err != nil {
		t.Fatal(err)
	}
	if err := setConstraint(t, handler, svc, "image_size", int64(400)); err != nil {
		t.Fatal(err)
	}
	if err := setConstraint(t, handler, svc, "span_samples", int64(200)); err != nil {
		t.Fatal(err)
	}
	if err := svc.Init(t.Context()); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	if err := database.Database.Callback().Row().Before("gorm:row").Register("helicorder:cancel_mid_render", func(*gorm.DB) {
		cancel()
	}); err != nil {
		t.Fatal(err)
	}

	targets := []channelRenderTarget{
		{channelCode: "EHZ", scaleFactor: 1, filePath: filepath.Join(outDir, "ehz.svg")},
		{channelCode: "EHN", scaleFactor: 1, filePath: filepath.Join(outDir, "ehn.svg")},
	}
	svc.renderChannels(ctx, fixed, targets)
	if ctx.Err() == nil {
		t.Fatal("expected context to be canceled during render")
	}
}
