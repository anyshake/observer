package export

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"time"

	"github.com/anyshake/observer/config"
	"github.com/anyshake/observer/internal/dao/action"
	"github.com/anyshake/observer/internal/dao/model"
)

const FILTER_NUM_TAPS = 101

type seismicDataEncoderWavImpl struct {
	outputSampleRate   int
	actionHandler      *action.Handler
	stationCodeConfig  config.StationStationCodeConfigConstraintImpl
	locationCodeConfig config.StationLocationCodeConfigConstraintImpl
	networkCodeConfig  config.StationNetworkCodeConfigConstraintImpl
}

func (e *seismicDataEncoderWavImpl) GetName() string {
	return "WAV (Audio)"
}

func (e *seismicDataEncoderWavImpl) Encode(ctx context.Context, records seismicRecordIterator, channelCode string) ([]byte, error) {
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

func (e *seismicDataEncoderWavImpl) EncodeTo(ctx context.Context, records seismicRecordIterator, channelCode string, dst io.Writer) (int64, error) {
	var channelBuffer []int32
	recordRange, err := forEachContinuousChannelRecord(records, channelCode, func(_ model.SeisRecord, samples []int32) error {
		channelBuffer = append(channelBuffer, samples...)
		return nil
	})
	if err != nil {
		return 0, err
	}
	if recordRange.Count == 0 {
		return 0, nil
	}
	if recordRange.SampleRate <= 0 {
		return 0, errors.New("invalid sample rate")
	}

	var absMaxVal float64
	for _, value := range channelBuffer {
		if absValue := math.Abs(float64(value)); absValue > absMaxVal {
			absMaxVal = absValue
		}
	}
	var scaleFactor float64
	if absMaxVal > 0 {
		scaleFactor = float64(math.MaxInt16) / absMaxVal
	}

	playbackSampleRate := recordRange.SampleRate * 30
	filterKernel := e.getLowPassFilter(playbackSampleRate, 40, FILTER_NUM_TAPS)

	return writeStreamedWav(dst, channelBuffer, scaleFactor, filterKernel, playbackSampleRate, e.outputSampleRate)
}

func writeStreamedWav(
	dst io.Writer,
	rawSamples []int32,
	scaleFactor float64,
	kernel []float64,
	oldRate, newRate int,
) (int64, error) {
	outLen := len(rawSamples)
	interpolate := oldRate != newRate && oldRate > 0 && len(rawSamples) > 0
	if interpolate {
		outLen = int(float64(len(rawSamples)) * float64(newRate) / float64(oldRate))
	}

	dataSize := uint64(outLen) * 2
	if dataSize > math.MaxUint32-36 {
		return 0, errors.New("wav output exceeds RIFF size limit")
	}

	var header [44]byte
	copy(header[0:4], "RIFF")
	binary.LittleEndian.PutUint32(header[4:8], uint32(36+dataSize))
	copy(header[8:12], "WAVE")
	copy(header[12:16], "fmt ")
	binary.LittleEndian.PutUint32(header[16:20], 16)
	binary.LittleEndian.PutUint16(header[20:22], 1) // PCM
	binary.LittleEndian.PutUint16(header[22:24], 1) // mono
	binary.LittleEndian.PutUint32(header[24:28], uint32(newRate))
	binary.LittleEndian.PutUint32(header[28:32], uint32(newRate*2))
	binary.LittleEndian.PutUint16(header[32:34], 2)  // block align
	binary.LittleEndian.PutUint16(header[34:36], 16) // bits per sample
	copy(header[36:40], "data")
	binary.LittleEndian.PutUint32(header[40:44], uint32(dataSize))

	n, err := dst.Write(header[:])
	written := int64(n)
	if err != nil {
		return written, err
	}
	if outLen == 0 {
		return written, nil
	}

	// Cache two adjacent filtered input samples so monotonic linear interpolation
	// computes the FIR convolution at most once per input sample with O(1) memory.
	numTaps := len(kernel)
	cachedIdx0, cachedIdx1 := -1, -1
	var cachedVal0, cachedVal1 int16
	filteredAt := func(idx int) int16 {
		if idx == cachedIdx0 {
			return cachedVal0
		}
		if idx == cachedIdx1 {
			return cachedVal1
		}
		var val int16
		if scaleFactor > 0 {
			sum := 0.0
			limit := min(numTaps, idx+1)
			for j := range limit {
				norm := int16(float64(rawSamples[idx-j]) * scaleFactor)
				sum += float64(norm) * kernel[j]
			}
			val = int16(sum)
		}
		cachedIdx0, cachedVal0 = cachedIdx1, cachedVal1
		cachedIdx1, cachedVal1 = idx, val
		return val
	}

	const pcmChunkBytes = 8192
	pcmBuf := make([]byte, 0, pcmChunkBytes)
	flush := func() error {
		if len(pcmBuf) == 0 {
			return nil
		}
		wn, writeErr := dst.Write(pcmBuf)
		written += int64(wn)
		pcmBuf = pcmBuf[:0]
		return writeErr
	}

	scale := float64(oldRate) / float64(newRate)
	for i := range outLen {
		var sample int16
		if !interpolate {
			sample = filteredAt(i)
		} else {
			origIndex := float64(i) * scale
			index := int(origIndex)
			fraction := origIndex - float64(index)
			if index+1 < len(rawSamples) {
				a := filteredAt(index)
				b := filteredAt(index + 1)
				sample = int16(float64(a)*(1-fraction) + float64(b)*fraction)
			} else {
				sample = filteredAt(index)
			}
		}
		pcmBuf = binary.LittleEndian.AppendUint16(pcmBuf, uint16(sample))
		if len(pcmBuf) >= pcmChunkBytes {
			if err := flush(); err != nil {
				return written, err
			}
		}
	}
	if err := flush(); err != nil {
		return written, err
	}
	return written, nil
}

func (e *seismicDataEncoderWavImpl) GetFileName(ctx context.Context, startTime time.Time, channelCode string) (string, error) {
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

	filename := fmt.Sprintf("%s.%s.%s.%s.%s.%04d.%s.%s.%s.%s.D.wav",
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

func (e *seismicDataEncoderWavImpl) normalizeToInt16(data []int32) []int16 {
	var absMaxVal float64
	for _, value := range data {
		absValue := math.Abs(float64(value))
		if absValue > absMaxVal {
			absMaxVal = absValue
		}
	}
	if absMaxVal == 0 {
		return make([]int16, len(data))
	}
	scaleFactor := float64(math.MaxInt16) / absMaxVal
	normalized := make([]int16, len(data))
	for i, value := range data {
		normalized[i] = int16(float64(value) * scaleFactor)
	}
	return normalized
}

func (e *seismicDataEncoderWavImpl) linearInterpolate(data []int16, oldRate, newRate int) []int16 {
	if oldRate == newRate || oldRate == 0 {
		return data
	}

	scale := float64(oldRate) / float64(newRate)
	newLength := int(float64(len(data)) * float64(newRate) / float64(oldRate))
	interpolated := make([]int16, newLength)

	for i := 0; i < newLength; i++ {
		origIndex := float64(i) * scale
		index := int(origIndex)
		fraction := origIndex - float64(index)

		if index+1 < len(data) {
			interpolated[i] = int16(float64(data[index])*(1-fraction) + float64(data[index+1])*fraction)
		} else {
			interpolated[i] = data[index]
		}
	}

	return interpolated
}

func (e *seismicDataEncoderWavImpl) getLowPassFilter(sampleRate int, cutoffFreq float64, numTaps int) []float64 {
	normalizedCutoff := cutoffFreq / float64(sampleRate)
	coeffs := make([]float64, numTaps)

	center := numTaps / 2
	for i := 0; i < numTaps; i++ {
		n := float64(i - center)
		if i == center {
			coeffs[i] = 2 * normalizedCutoff
		} else {
			coeffs[i] = math.Sin(2*math.Pi*normalizedCutoff*n) / (math.Pi * n)
		}

		// Hamming window
		coeffs[i] *= 0.54 - 0.46*math.Cos(2*math.Pi*float64(i)/float64(numTaps-1))
	}

	// Normalize gain
	var sum float64
	for _, c := range coeffs {
		sum += c
	}
	for i := range coeffs {
		coeffs[i] /= sum
	}

	return coeffs
}

func (e *seismicDataEncoderWavImpl) applyFilter(data []int16, kernel []float64) []int16 {
	numTaps := len(kernel)
	filtered := make([]int16, len(data))

	for i := range data {
		sum := 0.0
		for j := 0; j < numTaps; j++ {
			if i-j >= 0 {
				sum += float64(data[i-j]) * kernel[j]
			}
		}
		filtered[i] = int16(sum)
	}

	return filtered
}
