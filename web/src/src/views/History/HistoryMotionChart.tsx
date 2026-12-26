import { memo, useCallback, useMemo } from 'react';

import type { IGroundMotionRecord } from '../../components/chart/groundMotion';
import { GroundMotionHover } from '../../components/chart/GroundMotionHover';
import { LineChart } from '../../components/chart/LineChart';
import type { LineChartData } from '../../components/chart/lineSeries';
import type { PlotBoundsHandler } from '../../components/chart/usePlotBounds';
import type { VisibleSamplesHandler } from '../../components/chart/useVisibleSamples';
import { HistoryConstraints } from '../../config/constraints';
import { filterTimeSeries, type WaveformFilterConfig } from '../../helpers/dsp/waveformFilter';

interface IHistoryMotionChart {
    readonly data: LineChartData;
    readonly sampleRate?: number;
    readonly filter?: WaveformFilterConfig;
    readonly groundMotion?: IGroundMotionRecord[];
    readonly onVisibleSamples?: VisibleSamplesHandler;
    readonly onPlotBounds?: PlotBoundsHandler;
}

// LineChart with an overlay showing the PGA/PGV/PGD of the second under the pointer.
export const HistoryMotionChart = memo(function HistoryMotionChart({
    data,
    sampleRate = 0,
    filter,
    groundMotion,
    onVisibleSamples,
    onPlotBounds
}: IHistoryMotionChart) {
    const getRecords = useCallback(() => groundMotion, [groundMotion]);
    const filteredData = useMemo(() => {
        if (!Array.isArray(data) || !Array.isArray(data[0]) || sampleRate <= 0) {
            return data;
        }
        return filterTimeSeries(data as [number, number | null][], filter, sampleRate);
    }, [data, filter, sampleRate]);
    return (
        <GroundMotionHover getRecords={getRecords}>
            {(onHoverTime) => (
                <LineChart
                    minSpanValue={HistoryConstraints.minSpanValue}
                    height="100%"
                    lineWidth={1}
                    yPosition="right"
                    zoom={true}
                    animation={false}
                    data={filteredData}
                    onVisibleSamples={onVisibleSamples}
                    onPlotBounds={onPlotBounds}
                    onHoverTime={groundMotion?.length ? onHoverTime : undefined}
                />
            )}
        </GroundMotionHover>
    );
});
