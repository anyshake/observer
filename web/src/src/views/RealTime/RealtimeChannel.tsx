import { mdiChartLine, mdiGradientVertical } from '@mdi/js';
import { memo, RefObject, useCallback, useMemo, useState } from 'react';
import type { ColorMapName } from 'spectrogram-js';

import { ChartPanel } from '../../components/chart/ChartPanel';
import { DequeChart, DequeChartHandle } from '../../components/chart/DequeChart';
import { DequeSpectrogram, DequeSpectrogramHandle } from '../../components/chart/DequeSpectrogram';
import type { IGroundMotion, IGroundMotionRecord } from '../../components/chart/groundMotion';
import { GroundMotionHover } from '../../components/chart/GroundMotionHover';
import { GroundMotionValues } from '../../components/chart/GroundMotionValues';
import { SpectrumSplit } from '../../components/chart/SpectrumSplit';
import {
    WaveformFilterOverlay,
    WaveformFilterToolbar
} from '../../components/chart/WaveformFilterControl';
import { DraggableBox } from '../../components/ui/DraggableBox';
import { RealTimeConstraints } from '../../config/constraints';
import {
    FFTExecutorPool,
    getSpectrogramFftSize,
    getSpectrogramOverlap,
    normalizeSpectrogramWindowSize,
    resolveSpectrogramFreqRange
} from '../../helpers/dsp/spectrogramConfig';
import { SpectrumExecutor } from '../../helpers/dsp/SpectrumExecutor';
import type { WaveformFilterConfig } from '../../helpers/dsp/waveformFilter';
import { LayoutConfig } from '../../stores/layout';

interface IRealTimeChannel {
    readonly channel: string;
    readonly channelId: string;
    readonly index: number;
    readonly layout: LayoutConfig;
    readonly locked: boolean;
    readonly waveformMode: boolean;
    readonly fftMode: boolean;
    readonly retention: number;
    readonly sampleRate: number;
    readonly fftPool: FFTExecutorPool;
    readonly spectrumExecutor: SpectrumExecutor;
    readonly waveformRef?: RefObject<DequeChartHandle>;
    readonly spectrogramRef?: RefObject<DequeSpectrogramHandle>;
    readonly groundMotion?: IGroundMotion;
    readonly getGroundMotionRecords: (channel: string) => IGroundMotionRecord[] | undefined;
    readonly onActive: (channel: string) => void;
    readonly onDragStop: (channel: string, index: number, x: number, y: number) => void;
    readonly onResizeStop: (channel: string, index: number, width: number, height: number) => void;
    readonly onSpectrogram: (
        channel: string,
        index: number,
        minDB: number,
        maxDB: number,
        colorMap: ColorMapName,
        windowSize: number,
        freqRange: [number, number]
    ) => void;
    readonly onFilter: (channel: string, index: number, filter: WaveformFilterConfig) => void;
}

export const RealtimeChannel = memo(function RealtimeChannel({
    channel,
    channelId,
    index,
    layout,
    locked,
    waveformMode,
    fftMode,
    retention,
    sampleRate,
    fftPool,
    spectrumExecutor,
    waveformRef,
    spectrogramRef,
    groundMotion,
    getGroundMotionRecords,
    onActive,
    onDragStop,
    onResizeStop,
    onSpectrogram,
    onFilter
}: IRealTimeChannel) {
    const [showFilter, setShowFilter] = useState(false);

    const handleDragStart = useCallback(() => onActive(channel), [channel, onActive]);
    const handleDragStop = useCallback(
        (x: number, y: number) => onDragStop(channelId, index, x, y),
        [channelId, index, onDragStop]
    );
    const handleResizeStop = useCallback(
        (width: number, height: number) => onResizeStop(channelId, index, width, height),
        [channelId, index, onResizeStop]
    );
    const handleSpectrogram = useCallback(
        (
            minDB: number,
            maxDB: number,
            colorMap: ColorMapName,
            windowSize: number,
            freqRange: [number, number]
        ) => onSpectrogram(channelId, index, minDB, maxDB, colorMap, windowSize, freqRange),
        [channelId, index, onSpectrogram]
    );
    const handleFilter = useCallback(
        (filter: WaveformFilterConfig) => onFilter(channelId, index, filter),
        [channelId, index, onFilter]
    );

    const getRecords = useCallback(
        () => getGroundMotionRecords(channel),
        [channel, getGroundMotionRecords]
    );

    const spectrogramWindowSize = normalizeSpectrogramWindowSize(
        layout.spectrogram.windowSize,
        RealTimeConstraints.windowSize
    );
    const spectrogramOverlap = getSpectrogramOverlap(spectrogramWindowSize);
    const spectrogramFreqRange = useMemo(
        () =>
            resolveSpectrogramFreqRange(
                layout.spectrogram.freqRange,
                sampleRate,
                RealTimeConstraints.freqRange
            ),
        [layout.spectrogram.freqRange, sampleRate]
    );
    const spectrogramFFTExecutor = useMemo(
        () => fftPool.get(getSpectrogramFftSize(spectrogramWindowSize)),
        [fftPool, spectrogramWindowSize]
    );

    return (
        <DraggableBox
            layout={layout}
            locked={locked}
            constraints={RealTimeConstraints}
            onDragStart={handleDragStart}
            onDragStop={handleDragStop}
            onResizeStop={handleResizeStop}
        >
            <ChartPanel
                title={channel}
                icon={waveformMode ? mdiChartLine : mdiGradientVertical}
                extra={<GroundMotionValues motion={groundMotion} />}
            >
                <div className={waveformMode ? 'app-chart-frame' : 'app-hidden'}>
                    <WaveformFilterToolbar
                        filter={layout.filter}
                        onToggle={() => setShowFilter((prev) => !prev)}
                    />
                    {showFilter && (
                        <WaveformFilterOverlay
                            filter={layout.filter}
                            sampleRate={sampleRate}
                            onChange={handleFilter}
                            onClose={() => setShowFilter(false)}
                        />
                    )}
                    <SpectrumSplit
                        enabled={fftMode && waveformMode}
                        sampleRate={sampleRate}
                        executor={spectrumExecutor}
                    >
                        {(onVisibleSamples, onPlotBounds) => (
                            <GroundMotionHover getRecords={getRecords}>
                                {(onHoverTime) => (
                                    <DequeChart
                                        minSpanValue={RealTimeConstraints.minSpanValue}
                                        ref={waveformRef}
                                        maxDuration={retention}
                                        sampleRate={sampleRate}
                                        filter={layout.filter}
                                        height="100%"
                                        lineWidth={1}
                                        yPosition="right"
                                        zoom={true}
                                        animation={false}
                                        paused={!waveformMode}
                                        onVisibleSamples={onVisibleSamples}
                                        onPlotBounds={onPlotBounds}
                                        onHoverTime={onHoverTime}
                                    />
                                )}
                            </GroundMotionHover>
                        )}
                    </SpectrumSplit>
                </div>
                <div className={waveformMode ? 'app-hidden' : 'app-chart-visible'}>
                    <DequeSpectrogram
                        duration={retention}
                        overlap={spectrogramOverlap}
                        gapThreshold={RealTimeConstraints.gapThreshold}
                        continuityTolerance={RealTimeConstraints.continuityTolerance}
                        freqRange={spectrogramFreqRange}
                        defaultFreqRange={RealTimeConstraints.freqRange}
                        windowSize={spectrogramWindowSize}
                        defaultWindowSize={RealTimeConstraints.windowSize}
                        maxDB={layout.spectrogram.maxDB}
                        minDB={layout.spectrogram.minDB}
                        colorMap={layout.spectrogram.colorMap}
                        ref={spectrogramRef}
                        fftExecutor={spectrogramFFTExecutor}
                        sampleRate={sampleRate}
                        paused={waveformMode}
                        onSpectrogramUpdate={handleSpectrogram}
                    />
                </div>
            </ChartPanel>
        </DraggableBox>
    );
});
