package fdsnws

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/anyshake/observer/internal/dao/model"
	fdsnwsgo "github.com/bclswl0827/fdsnws-go"
)

type dataSelectProvider struct {
	*provider
	ctx context.Context
}

func (p *dataSelectProvider) DataSelect(query fdsnwsgo.DataSelectQuery) (fdsnwsgo.DataSelectResult, fdsnwsgo.ProviderErrorKind, error) {
	result := fdsnwsgo.DataSelectResult{}
	if len(query.Selections) > 100 {
		return result, fdsnwsgo.ProviderErrorClient, errors.New("at most 100 selections are allowed")
	}
	var total time.Duration
	for _, selection := range query.Selections {
		if selection.Start == nil || selection.End == nil {
			return result, fdsnwsgo.ProviderErrorClient, errors.New("starttime and endtime are required")
		}
		duration := selection.End.Sub(*selection.Start)
		if duration < 0 || duration > maxDataSelectWindow-total {
			return result, fdsnwsgo.ProviderErrorClient, fmt.Errorf("total query duration exceeds %s limit", maxDataSelectWindow)
		}
		total += duration
	}
	network, station, location, err := p.stationCodes(p.ctx)
	if err != nil {
		return result, fdsnwsgo.ProviderErrorServer, err
	}
	// All stored observations are raw data (quality D).
	if query.Quality != "B" && query.Quality != "D" {
		return result, fdsnwsgo.ProviderErrorNone, fdsnwsgo.ErrNoData
	}

	release, err := p.dataSelectSlots.acquire(p.ctx)
	if err != nil {
		return result, fdsnwsgo.ProviderErrorServer, err
	}
	defer release()

	deviceConfig := p.device.GetConfig()
	byChannel := make(map[string][]fdsnwsgo.DataRecord)
	totalSamples := 0
	var errSampleLimit = errors.New("dataselect query exceeds sample limit; select a shorter time range")
	for _, selection := range query.Selections {
		if !matches(selection.Network, network) || !matches(selection.Station, station) || !matches(selection.Location, location) {
			continue
		}
		// Include the packet preceding starttime, then trim to exact sample boundaries.
		padding := max(deviceConfig.GetPacketInterval(), time.Second)
		start, end := selection.Start.Add(-padding), *selection.End
		err := p.handler.SeisRecordsQueryEach(p.ctx, start, end, func(record model.SeisRecord) error {
			timestamp, rate, channels, err := record.Decode()
			if err != nil {
				return err
			}
			if rate <= 0 || timestamp.After(end) {
				return nil
			}
			for _, channel := range channels {
				if !matches(selection.Channel, channel.ChannelCode) {
					continue
				}
				first := 0
				if timestamp.Before(*selection.Start) {
					first = int((selection.Start.Sub(timestamp)*time.Duration(rate) + time.Second - 1) / time.Second)
				}
				last := min(len(channel.Data), int(end.Sub(timestamp)*time.Duration(rate)/time.Second)+1)
				if first >= last {
					continue
				}
				sampleCount := last - first
				if sampleCount > maxDataSelectSamples-totalSamples {
					return errSampleLimit
				}
				totalSamples += sampleCount
				rec := fdsnwsgo.DataRecord{
					Network: network, Station: station, Location: location, Channel: channel.ChannelCode,
					Quality: "D", StartTime: timestamp.Add(time.Duration(first) * time.Second / time.Duration(rate)).UTC(),
					SampleRate: float64(rate), Samples: channel.Data[first:last],
				}
				byChannel[channel.ChannelCode] = appendOrMergeRecord(byChannel[channel.ChannelCode], rec)
			}
			return nil
		})
		if err != nil {
			if errors.Is(err, errSampleLimit) {
				return fdsnwsgo.DataSelectResult{}, fdsnwsgo.ProviderErrorClient, err
			}
			return fdsnwsgo.DataSelectResult{}, fdsnwsgo.ProviderErrorServer, err
		}
	}

	channelNames := make([]string, 0, len(byChannel))
	for name := range byChannel {
		channelNames = append(channelNames, name)
	}
	sort.Strings(channelNames)

	for _, name := range channelNames {
		channelRecords := byChannel[name]
		if len(query.Selections) > 1 {
			channelRecords = mergeRecords(channelRecords)
		}
		result.Records = append(result.Records, channelRecords...)
	}
	if len(result.Records) == 0 {
		return result, fdsnwsgo.ProviderErrorNone, fdsnwsgo.ErrNoData
	}
	return result, fdsnwsgo.ProviderErrorNone, nil
}

// appendOrMergeRecord merges contiguous/overlapping in-order records in place
// so single-selection queries avoid holding a duplicate copy of all samples.
func appendOrMergeRecord(existing []fdsnwsgo.DataRecord, record fdsnwsgo.DataRecord) []fdsnwsgo.DataRecord {
	if len(existing) > 0 {
		last := &existing[len(existing)-1]
		if last.Channel == record.Channel && last.SampleRate == record.SampleRate && !record.StartTime.Before(last.StartTime) {
			rate := int64(last.SampleRate)
			next := last.StartTime.Add(time.Duration(len(last.Samples)) * time.Second / time.Duration(rate))
			if !record.StartTime.After(next) {
				skip := int((next.Sub(record.StartTime)*time.Duration(rate) + time.Second - 1) / time.Second)
				if skip < len(record.Samples) {
					last.Samples = append(last.Samples, record.Samples[skip:]...)
				}
				return existing
			}
		}
	}
	return append(existing, record)
}

// Merge contiguous packets and overlapping POST selections before applying
// fdsnws-go's minimumlength/longestonly filters.
func mergeRecords(records []fdsnwsgo.DataRecord) []fdsnwsgo.DataRecord {
	sort.SliceStable(records, func(i, j int) bool {
		if records[i].Channel != records[j].Channel {
			return records[i].Channel < records[j].Channel
		}
		return records[i].StartTime.Before(records[j].StartTime)
	})
	merged := make([]fdsnwsgo.DataRecord, 0, len(records))
	for _, record := range records {
		if len(merged) > 0 {
			last := &merged[len(merged)-1]
			if last.Channel == record.Channel && last.SampleRate == record.SampleRate {
				rate := int64(last.SampleRate)
				next := last.StartTime.Add(time.Duration(len(last.Samples)) * time.Second / time.Duration(rate))
				if !record.StartTime.After(next) {
					skip := int((next.Sub(record.StartTime)*time.Duration(rate) + time.Second - 1) / time.Second)
					if skip < len(record.Samples) {
						last.Samples = append(last.Samples, record.Samples[skip:]...)
					}
					continue
				}
			}
		}
		record.Samples = append([]int32(nil), record.Samples...)
		merged = append(merged, record)
	}
	return merged
}
