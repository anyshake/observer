import ReactECharts from 'echarts-for-react';
import {
    forwardRef,
    memo,
    useCallback,
    useEffect,
    useImperativeHandle,
    useMemo,
    useRef
} from 'react';

import { filterTimeSeries, type WaveformFilterConfig } from '../../helpers/dsp/waveformFilter';
import TimeSeriesBuffer from '../../helpers/storage/TimeSeriesBuffer';
import { getChartAxis } from '../../styles/chartTheme';
import { useThemeColors } from '../../styles/useThemeColors';
import { getLineSeries } from './lineSeries';
import { HoverTimeHandler, useHoverTime } from './useHoverTime';
import { PlotBoundsHandler, usePlotBounds } from './usePlotBounds';
import { useVisibleSamples, VisibleSamplesHandler } from './useVisibleSamples';

export interface DequeChartHandle {
    addData: (
        values: number[],
        recordTime: number,
        currentTime: number,
        sampleRate: number
    ) => void;
}

interface IDequeChart {
    readonly animation?: boolean;
    readonly lineColor?: string;
    readonly lineWidth?: number;
    readonly height?: number | string;
    readonly zoom?: boolean;
    readonly yMax?: number;
    readonly yMin?: number;
    readonly yInterval?: number;
    readonly yPosition?: 'left' | 'right';
    readonly minSpanValue?: number;
    readonly maxDuration?: number; // Buffer duration in seconds
    readonly sampleRate?: number;
    readonly filter?: WaveformFilterConfig;
    readonly paused?: boolean;
    readonly onVisibleSamples?: VisibleSamplesHandler;
    readonly onPlotBounds?: PlotBoundsHandler;
    readonly onHoverTime?: HoverTimeHandler;
}

export const DequeChart = memo(
    forwardRef<DequeChartHandle, IDequeChart>(
        (
            {
                animation = true,
                lineColor,
                lineWidth = 2,
                height = 250,
                zoom = false,
                yMax,
                yMin,
                yInterval,
                yPosition = 'left',
                maxDuration = 60,
                minSpanValue,
                sampleRate = 0,
                filter,
                paused = false,
                onVisibleSamples,
                onPlotBounds,
                onHoverTime
            }: IDequeChart,
            ref
        ) => {
            const chartRef = useRef<ReactECharts>(null);
            const colors = useThemeColors();
            const seriesColor = lineColor ?? colors.line;
            const axis = useMemo(() => getChartAxis(colors), [colors]);
            const seriesStyleRef = useRef({ color: seriesColor, width: lineWidth });
            seriesStyleRef.current = { color: seriesColor, width: lineWidth };
            const bufferRef = useRef(new TimeSeriesBuffer(maxDuration));
            const rafRef = useRef<number | null>(null);
            const needsUpdateRef = useRef(false);
            const pausedRef = useRef(paused);
            const maxDurationRef = useRef(maxDuration);
            const sampleRateRef = useRef(sampleRate);
            const filterRef = useRef(filter);
            const resizeOnDrawRef = useRef(false);
            const scheduleRef = useRef<() => void>(() => {});
            pausedRef.current = paused;
            maxDurationRef.current = maxDuration;
            if (sampleRate > 0) {
                sampleRateRef.current = sampleRate;
            }
            filterRef.current = filter;

            const getDisplayData = useCallback(
                () =>
                    filterTimeSeries(
                        bufferRef.current.getData(),
                        filterRef.current,
                        sampleRateRef.current
                    ),
                []
            );

            const { onEvents, notify, reset } = useVisibleSamples(() => {
                const endTime = bufferRef.current.getEndTime();
                return {
                    points: getDisplayData(),
                    extent: [endTime - maxDurationRef.current * 1000, endTime]
                };
            }, onVisibleSamples);
            const plotEvents = usePlotBounds(chartRef, onPlotBounds);
            const events = useMemo(() => ({ ...onEvents, ...plotEvents }), [onEvents, plotEvents]);
            useHoverTime(chartRef, onHoverTime);

            scheduleRef.current = () => {
                if (rafRef.current !== null) {
                    return;
                }
                rafRef.current = requestAnimationFrame(() => {
                    rafRef.current = null;
                    if (pausedRef.current || !needsUpdateRef.current) {
                        return;
                    }
                    if (!chartRef.current) {
                        scheduleRef.current();
                        return;
                    }

                    needsUpdateRef.current = false;
                    const instance = chartRef.current.getEchartsInstance();
                    if (resizeOnDrawRef.current) {
                        resizeOnDrawRef.current = false;
                        instance.resize();
                    }
                    const data = getDisplayData();
                    const endTime = bufferRef.current.getEndTime();
                    const startTime = endTime - maxDurationRef.current * 1000;
                    instance.setOption(
                        {
                            series: getLineSeries(
                                data,
                                seriesStyleRef.current.color,
                                seriesStyleRef.current.width
                            ),
                            xAxis: { min: startTime, max: endTime }
                        },
                        { replaceMerge: ['series'] }
                    );
                    notify();
                    if (needsUpdateRef.current && !pausedRef.current) {
                        scheduleRef.current();
                    }
                });
            };

            const addData = useCallback(
                (values: number[], recordTime: number, currentTime: number, sr: number) => {
                    if (sr > 0) {
                        sampleRateRef.current = sr;
                    }
                    bufferRef.current.addData(values, recordTime, currentTime, sr);
                    needsUpdateRef.current = true;
                    if (!pausedRef.current) {
                        scheduleRef.current();
                    }
                },
                []
            );

            useImperativeHandle(ref, () => ({
                addData
            }));

            const wasPausedRef = useRef(paused);
            useEffect(
                () => () => {
                    if (rafRef.current !== null) {
                        cancelAnimationFrame(rafRef.current);
                        rafRef.current = null;
                    }
                },
                []
            );
            useEffect(() => {
                if (paused) {
                    wasPausedRef.current = true;
                    if (rafRef.current !== null) {
                        cancelAnimationFrame(rafRef.current);
                        rafRef.current = null;
                    }
                    return;
                }

                const resumed = wasPausedRef.current;
                wasPausedRef.current = false;
                if (!resumed) {
                    return;
                }

                resizeOnDrawRef.current = true;
                needsUpdateRef.current = true;
                scheduleRef.current();
                return () => {
                    if (rafRef.current !== null) {
                        cancelAnimationFrame(rafRef.current);
                        rafRef.current = null;
                    }
                };
            }, [paused]);

            useEffect(() => {
                needsUpdateRef.current = true;
                if (!pausedRef.current) {
                    scheduleRef.current();
                }
            }, [filter, sampleRate]);

            const option = useMemo(() => {
                // Theme changes repaint buffered samples without resetting the live stream.
                const data = getDisplayData();
                const endTime = data.length ? bufferRef.current.getEndTime() : Date.now() + 1000;
                return {
                    animation,
                    backgroundColor: 'transparent',
                    textStyle: { color: colors.label },
                    xAxis: {
                        ...axis,
                        type: 'time',
                        min: data.length ? endTime - maxDurationRef.current * 1000 : endTime - 1000,
                        max: endTime,
                        axisLabel: {
                            ...axis.axisLabel,
                            hideOverlap: true,
                            formatter: (value: number) => {
                                const date = new Date(value);
                                const hours = date.getHours();
                                const minutes = date.getMinutes();
                                const seconds = date.getSeconds();
                                return `{normal|${hours}:${minutes < 10 ? '0' + minutes : minutes}:${seconds < 10 ? '0' + seconds : seconds}}`;
                            }
                        }
                    },
                    yAxis: {
                        ...axis,
                        type: 'value',
                        max: yMax,
                        min: yMin,
                        interval: yInterval,
                        position: yPosition,
                        scale: true
                    },
                    series: getLineSeries(data, seriesColor, lineWidth),
                    grid: { top: '5%', bottom: '3%', containLabel: true },
                    dataZoom: zoom
                        ? [
                              {
                                  type: 'inside',
                                  xAxisIndex: [0],
                                  minValueSpan: minSpanValue,
                                  zoomOnMouseWheel: true,
                                  moveOnMouseMove: true
                              }
                          ]
                        : []
                };
            }, [
                animation,
                yMax,
                yMin,
                yInterval,
                yPosition,
                colors,
                axis,
                seriesColor,
                lineWidth,
                zoom,
                minSpanValue,
                getDisplayData
            ]);
            useEffect(() => reset(), [option, reset]);

            return (
                <ReactECharts
                    ref={chartRef}
                    option={option}
                    className={`app-line-chart ${zoom ? 'app-draggable-cancel' : ''}`}
                    style={{ height }}
                    opts={{ renderer: 'canvas' }}
                    onEvents={events}
                    notMerge={true}
                    lazyUpdate={true}
                />
            );
        }
    )
);
