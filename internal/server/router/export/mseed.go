package export

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"time"

	"github.com/anyshake/observer/config"
	"github.com/anyshake/observer/internal/dao/action"
	"github.com/anyshake/observer/internal/dao/model"
	"github.com/anyshake/observer/internal/waveform"
	"github.com/bclswl0827/mseedio"
)

type seismicDataEncoderMseedImpl struct {
	name       string
	encodeType int

	actionHandler      *action.Handler
	stationCodeConfig  config.StationStationCodeConfigConstraintImpl
	locationCodeConfig config.StationLocationCodeConfigConstraintImpl
	networkCodeConfig  config.StationNetworkCodeConfigConstraintImpl
}

func (e *seismicDataEncoderMseedImpl) GetName() string {
	return e.name
}

func (e *seismicDataEncoderMseedImpl) Encode(ctx context.Context, records seismicRecordIterator, channelCode string) ([]byte, error) {
	var buffer bytes.Buffer
	written, err := e.EncodeTo(ctx, records, channelCode, &buffer)
	if err != nil {
		return nil, err
	}
	if written == 0 {
		return nil, nil
	}
	return buffer.Bytes(), nil
}

func (e *seismicDataEncoderMseedImpl) EncodeTo(ctx context.Context, records seismicRecordIterator, channelCode string, dst io.Writer) (int64, error) {
	stationCode, err := e.stationCodeConfig.Get(ctx, e.actionHandler)
	if err != nil {
		return 0, err
	}
	locationCode, err := e.locationCodeConfig.Get(ctx, e.actionHandler)
	if err != nil {
		return 0, err
	}
	networkCode, err := e.networkCodeConfig.Get(ctx, e.actionHandler)
	if err != nil {
		return 0, err
	}

	stationCodeStr := stationCode.(string)
	locationCodeStr := locationCode.(string)
	networkCodeStr := networkCode.(string)

	var miniseed mseedio.MiniSeedData
	err = miniseed.Init(e.encodeType, mseedio.MSBFIRST)
	if err != nil {
		return 0, err
	}

	recordCount := 0
	var written int64
	timelines := make(map[string]*waveform.Timeline)
	err = records(func(record model.SeisRecord) error {
		sequence := recordCount
		recordCount++
		tm, sampleRate, channelDataArr, err := record.Decode()
		if err != nil {
			return err
		}
		for _, channelData := range channelDataArr {
			if channelCode != "*" && channelData.ChannelCode != channelCode {
				continue
			}
			timeline := timelines[channelData.ChannelCode]
			if timeline == nil {
				timeline = &waveform.Timeline{}
				timelines[channelData.ChannelCode] = timeline
			}
			correctedStartTime := timeline.AppendStartTime(tm, sampleRate, len(channelData.Data))
			err = miniseed.Append(channelData.Data, &mseedio.AppendOptions{
				SequenceNumber: fmt.Sprintf("%06d", sequence),
				SampleRate:     float64(sampleRate),
				StartTime:      correctedStartTime,
				ChannelCode:    channelData.ChannelCode,
				StationCode:    stationCodeStr,
				NetworkCode:    networkCodeStr,
				LocationCode:   locationCodeStr,
				Blockette1001: &mseedio.Blockette1001Options{
					TimingQuality: 0,
				},
			})
			if err != nil {
				return err
			}
			if channelCode != "*" {
				break
			}
		}
		if len(miniseed.Series) > 0 {
			chunk, err := miniseed.Encode(mseedio.OVERWRITE, mseedio.MSBFIRST)
			miniseed.Series = miniseed.Series[:0]
			if err != nil {
				return err
			}
			n, writeErr := dst.Write(chunk)
			written += int64(n)
			if writeErr != nil {
				return writeErr
			}
		}
		return nil
	})
	if err != nil {
		return written, err
	}
	if recordCount == 0 {
		return 0, nil
	}

	return written, nil
}

func (e *seismicDataEncoderMseedImpl) GetFileName(ctx context.Context, startTime time.Time, channelCode string) (string, error) {
	stationCode, err := e.stationCodeConfig.Get(ctx, e.actionHandler)
	if err != nil {
		return "", err
	}
	locationCode, err := e.locationCodeConfig.Get(ctx, e.actionHandler)
	if err != nil {
		return "", err
	}
	networkCode, err := e.networkCodeConfig.Get(ctx, e.actionHandler)
	if err != nil {
		return "", err
	}

	stationCodeStr := stationCode.(string)
	locationCodeStr := locationCode.(string)
	networkCodeStr := networkCode.(string)

	if channelCode == "*" {
		channelCode = "ALL"
	}

	filename := fmt.Sprintf("%s.%s.%s.%s.%s.%04d.%s.%s.%s.%s.D.mseed",
		startTime.UTC().Format("2006"),
		startTime.UTC().Format("002"),
		startTime.UTC().Format("15"),
		startTime.UTC().Format("04"),
		startTime.UTC().Format("05"),
		startTime.UTC().Nanosecond()/1000000,
		stationCodeStr, networkCodeStr,
		locationCodeStr, channelCode,
	)
	return filename, nil
}
