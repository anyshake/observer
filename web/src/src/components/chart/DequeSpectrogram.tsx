import { mdiClose, mdiCog } from '@mdi/js';
import Icon from '@mdi/react';
import {
    forwardRef,
    memo,
    useCallback,
    useEffect,
    useImperativeHandle,
    useMemo,
    useRef,
    useState
} from 'react';
import { useTranslation } from 'react-i18next';
import type { ColorMapName, FFTExecutor } from 'spectrogram-js';
import { Spectrogram as SpectrogramCore } from 'spectrogram-js';

import {
    getDefaultSpectrogramFreqRange,
    resolveSpectrogramFreqRange
} from '../../helpers/dsp/spectrogramConfig';
import TimeSeriesBuffer from '../../helpers/storage/TimeSeriesBuffer';
import { getSpectrogramAxis } from '../../styles/spectrogramTheme';
import { useThemeColors } from '../../styles/useThemeColors';
import { DEFAULT_SPECTROGRAM_COLOR_MAP, SPECTROGRAM_COLOR_MAPS } from './spectrogramColorMaps';
import { SpectrogramFreqRangeSection } from './SpectrogramFreqRangeSection';
import { SpectrogramWindowSection } from './SpectrogramWindowSection';

export interface DequeSpectrogramHandle {
    addData(values: number[], recordTime: number, currentTime: number, sampleRate: number): void;
}

interface ISpectrogramDeque {
    readonly sampleRate: number;
    readonly duration: number;
    readonly freqRange: [number, number];
    readonly defaultFreqRange?: [number, number];
    readonly minDB: number;
    readonly maxDB: number;
    readonly windowSize: number;
    readonly defaultWindowSize?: number;
    readonly overlap: number;
    readonly gapThreshold?: number;
    // When set, only the newest gap-free run of samples is drawn (ms of allowed jitter)
    readonly continuityTolerance?: number;
    readonly colorMap?: ColorMapName;
    readonly fftExecutor?: FFTExecutor;
    readonly renderFPS?: number;
    readonly paused?: boolean;
    readonly onSpectrogramUpdate?: (
        minDB: number,
        maxDB: number,
        colorMap: ColorMapName,
        windowSize: number,
        freqRange: [number, number]
    ) => void;
}

export const DequeSpectrogram = memo(
    forwardRef<DequeSpectrogramHandle, ISpectrogramDeque>(
        (
            {
                sampleRate,
                duration,
                minDB,
                maxDB,
                freqRange,
                defaultFreqRange,
                windowSize,
                defaultWindowSize,
                overlap,
                gapThreshold,
                continuityTolerance,
                colorMap = DEFAULT_SPECTROGRAM_COLOR_MAP,
                fftExecutor,
                renderFPS = 2,
                paused = false,
                onSpectrogramUpdate
            },
            ref
        ) => {
            const { t } = useTranslation();
            const colors = useThemeColors();
            const axis = useMemo(() => getSpectrogramAxis(colors), [colors]);
            const resolvedDefaultFreqRange = useMemo(
                () => getDefaultSpectrogramFreqRange(sampleRate, defaultFreqRange ?? freqRange),
                [sampleRate, defaultFreqRange, freqRange]
            );
            const effectiveFreqRange = useMemo(
                () =>
                    resolveSpectrogramFreqRange(
                        freqRange,
                        sampleRate,
                        defaultFreqRange ?? freqRange
                    ),
                [freqRange, sampleRate, defaultFreqRange]
            );

            const [showSettings, setShowSettings] = useState(false);
            const [minDBState, setMinDBState] = useState(minDB);
            const [maxDBState, setMaxDBState] = useState(maxDB);
            const [colormap, setColormap] = useState<ColorMapName>(colorMap);
            const colormapRef = useRef<ColorMapName>(colorMap);
            const pendingColorMapRef = useRef<ColorMapName | null>(null);

            const bufferRef = useRef<TimeSeriesBuffer>(new TimeSeriesBuffer(duration));
            const needsUpdateRef = useRef(true);
            const pausedRef = useRef(paused);
            pausedRef.current = paused;
            const [initializedSpectrogram, setInitializedSpectrogram] =
                useState<SpectrogramCore | null>(null);
            const spectrogramRef = useRef<SpectrogramCore | null>(null);
            useEffect(() => {
                setInitializedSpectrogram(null);
                const sp = new SpectrogramCore({
                    overlap,
                    sampleRate,
                    windowSize,
                    fftExecutor,
                    minDb: minDB,
                    maxDb: maxDB,
                    windowType: 'hann',
                    gapThreshold
                });
                spectrogramRef.current = sp;
                sp.init().then(() => {
                    if (spectrogramRef.current !== sp) {
                        return;
                    }
                    needsUpdateRef.current = true;
                    setInitializedSpectrogram(sp);
                });
                return () => {
                    sp.destroy();
                    if (spectrogramRef.current === sp) {
                        spectrogramRef.current = null;
                    }
                };
            }, [fftExecutor, gapThreshold, maxDB, minDB, overlap, sampleRate, windowSize]);

            useEffect(() => {
                setMinDBState(minDB);
            }, [minDB]);

            useEffect(() => {
                setMaxDBState(maxDB);
            }, [maxDB]);

            useEffect(() => {
                if (pendingColorMapRef.current !== null) {
                    if (colorMap === pendingColorMapRef.current) {
                        pendingColorMapRef.current = null;
                    }
                    return;
                }
                colormapRef.current = colorMap;
                setColormap(colorMap);
            }, [colorMap]);

            useEffect(() => {
                bufferRef.current = new TimeSeriesBuffer(duration);
                needsUpdateRef.current = true;
            }, [duration]);

            const canvasRef = useRef<HTMLCanvasElement>(null);
            const sizeRef = useRef({ width: 0, height: 0 });
            useEffect(() => {
                const canvas = canvasRef.current;
                if (!canvas || !canvas.parentElement) {
                    return;
                }

                const ro = new ResizeObserver(([entry]) => {
                    if (!entry) {
                        return;
                    }
                    const { width, height } = entry.contentRect;
                    if (width !== sizeRef.current.width || height !== sizeRef.current.height) {
                        sizeRef.current.width = Math.max(0, Math.floor(width));
                        sizeRef.current.height = Math.max(0, Math.floor(height));
                    }
                });

                ro.observe(canvas.parentElement);
                return () => ro.disconnect();
            }, []);

            const addData = useCallback(
                (values: number[], recordTime: number, currentTime: number, sr: number) => {
                    bufferRef.current.addData(values, recordTime, currentTime, sr);
                    needsUpdateRef.current = true;
                },
                []
            );

            useImperativeHandle(ref, () => ({ addData }), [addData]);

            const timeRangeRef = useRef<[number, number]>([0, 0.001]);
            const needsBitmapFollowupRef = useRef(false);
            const bitmapRenderRef = useRef<number | null>(null);
            const drawSpectrogram = useCallback(() => {
                const canvas = canvasRef.current;
                const sp = spectrogramRef.current;
                if (!canvas || !sp || initializedSpectrogram !== sp) {
                    return;
                }

                const { width, height } = sizeRef.current;
                if (!width || !height) {
                    return;
                }

                sp.render({
                    timeRange: timeRangeRef.current,
                    canvas,
                    width,
                    height,
                    freqRange: effectiveFreqRange,
                    xAxis: axis,
                    yAxis: axis
                });
            }, [axis, effectiveFreqRange, initializedSpectrogram]);

            useEffect(() => {
                drawSpectrogram();
            }, [drawSpectrogram]);

            const renderSpectrogram = useCallback(() => {
                if (pausedRef.current) {
                    return;
                }

                const canvas = canvasRef.current;
                const sp = spectrogramRef.current;
                const { width, height } = sizeRef.current;
                if (!canvas || !sp || initializedSpectrogram !== sp || !width || !height) {
                    return;
                }

                let needsBitmapFollowup = needsBitmapFollowupRef.current;
                needsBitmapFollowupRef.current = false;

                if (needsUpdateRef.current) {
                    needsUpdateRef.current = false;
                    const bufData =
                        continuityTolerance === undefined
                            ? bufferRef.current.getSamples()
                            : bufferRef.current.getLatestContinuousSamples(continuityTolerance);
                    sp.setData(bufData);
                    if (bufData.length > 0) {
                        const end = sp.getDuration();
                        timeRangeRef.current = [end - duration, end];
                    }
                    needsBitmapFollowup = true;
                }

                drawSpectrogram();
                if (needsBitmapFollowup) {
                    if (bitmapRenderRef.current !== null) {
                        cancelAnimationFrame(bitmapRenderRef.current);
                    }
                    bitmapRenderRef.current = requestAnimationFrame(() => {
                        drawSpectrogram();
                        bitmapRenderRef.current = requestAnimationFrame(() => {
                            bitmapRenderRef.current = null;
                            drawSpectrogram();
                        });
                    });
                }
            }, [continuityTolerance, drawSpectrogram, duration, initializedSpectrogram]);

            const pendingRenderRef = useRef<number | null>(null);
            const requestSpectrogramRender = useCallback(() => {
                if (pendingRenderRef.current !== null) {
                    return;
                }
                pendingRenderRef.current = requestAnimationFrame(() => {
                    pendingRenderRef.current = null;
                    renderSpectrogram();
                });
            }, [renderSpectrogram]);

            useEffect(
                () => () => {
                    if (pendingRenderRef.current !== null) {
                        cancelAnimationFrame(pendingRenderRef.current);
                        pendingRenderRef.current = null;
                    }
                    if (bitmapRenderRef.current !== null) {
                        cancelAnimationFrame(bitmapRenderRef.current);
                        bitmapRenderRef.current = null;
                    }
                },
                [requestSpectrogramRender]
            );

            useEffect(() => {
                if (!initializedSpectrogram || paused) {
                    if (pendingRenderRef.current !== null) {
                        cancelAnimationFrame(pendingRenderRef.current);
                        pendingRenderRef.current = null;
                    }
                    return;
                }

                const frameInterval = 1000 / renderFPS;
                const intervalId = window.setInterval(requestSpectrogramRender, frameInterval);
                requestSpectrogramRender();
                return () => window.clearInterval(intervalId);
            }, [initializedSpectrogram, paused, renderFPS, requestSpectrogramRender]);

            useEffect(() => {
                if (
                    paused ||
                    !initializedSpectrogram ||
                    spectrogramRef.current !== initializedSpectrogram
                ) {
                    return;
                }

                initializedSpectrogram.setColormap(colormap);
                needsBitmapFollowupRef.current = true;
                requestSpectrogramRender();
            }, [colormap, initializedSpectrogram, paused, requestSpectrogramRender]);

            const handlePreviewMinDB = useCallback((value: number) => {
                setMinDBState(value);
                setMaxDBState((prev) => (value > prev ? value : prev));
            }, []);

            const handleApplyMinDB = useCallback(
                (value: number) => {
                    spectrogramRef.current?.updateConfig({
                        minDb: value,
                        maxDb: Math.max(value, maxDBState)
                    });
                    onSpectrogramUpdate?.(
                        value,
                        Math.max(value, maxDBState),
                        colormapRef.current,
                        windowSize,
                        effectiveFreqRange
                    );
                },
                [effectiveFreqRange, maxDBState, onSpectrogramUpdate, spectrogramRef, windowSize]
            );

            const handlePreviewMaxDB = useCallback((value: number) => {
                setMaxDBState(value);
                setMinDBState((prev) => (value < prev ? value : prev));
            }, []);

            const handleApplyMaxDB = useCallback(
                (value: number) => {
                    spectrogramRef.current?.updateConfig({
                        minDb: Math.min(value, minDBState),
                        maxDb: value
                    });
                    onSpectrogramUpdate?.(
                        Math.min(value, minDBState),
                        value,
                        colormapRef.current,
                        windowSize,
                        effectiveFreqRange
                    );
                },
                [effectiveFreqRange, minDBState, onSpectrogramUpdate, spectrogramRef, windowSize]
            );

            const handleToggleColormap = useCallback(() => {
                const currentIndex = SPECTROGRAM_COLOR_MAPS.indexOf(colormapRef.current);
                const nextIndex = (currentIndex + 1) % SPECTROGRAM_COLOR_MAPS.length;
                const next = SPECTROGRAM_COLOR_MAPS[nextIndex];
                colormapRef.current = next;
                pendingColorMapRef.current = next;
                setColormap(next);
                onSpectrogramUpdate?.(minDBState, maxDBState, next, windowSize, effectiveFreqRange);
            }, [effectiveFreqRange, maxDBState, minDBState, onSpectrogramUpdate, windowSize]);

            const handleApplyWindowSize = useCallback(
                (nextWindowSize: number) => {
                    onSpectrogramUpdate?.(
                        minDBState,
                        maxDBState,
                        colormapRef.current,
                        nextWindowSize,
                        effectiveFreqRange
                    );
                },
                [effectiveFreqRange, maxDBState, minDBState, onSpectrogramUpdate]
            );

            const handleApplyFreqRange = useCallback(
                (nextFreqRange: [number, number]) => {
                    onSpectrogramUpdate?.(
                        minDBState,
                        maxDBState,
                        colormapRef.current,
                        windowSize,
                        nextFreqRange
                    );
                },
                [maxDBState, minDBState, onSpectrogramUpdate, windowSize]
            );

            return (
                <div className="app-chart-frame">
                    <canvas ref={canvasRef} className="app-chart-visible" />

                    <div className="app-spectrogram-toolbar-live app-draggable-cancel">
                        <button
                            type="button"
                            className="app-spectrogram-button"
                            onClick={() => setShowSettings((v) => !v)}
                        >
                            <Icon path={mdiCog} size={0.7} />
                        </button>

                        <button
                            type="button"
                            className="app-spectrogram-mode"
                            onClick={handleToggleColormap}
                        >
                            {colormap}
                        </button>
                    </div>

                    {showSettings && (
                        <div
                            className="app-chart-settings-overlay app-draggable-cancel"
                            onClick={() => setShowSettings(false)}
                            onMouseDown={(e) => e.stopPropagation()}
                        >
                            <div className="app-chart-settings-scroll">
                                <div
                                    className="app-chart-settings"
                                    onClick={(e) => e.stopPropagation()}
                                >
                                    <div className="app-chart-settings-title">
                                        <span>
                                            {t('components.DequeSpectrogram.settings.title')}
                                        </span>
                                        <button
                                            type="button"
                                            className="app-chart-settings-close"
                                            onClick={() => setShowSettings(false)}
                                        >
                                            <Icon path={mdiClose} size={0.6} />
                                        </button>
                                    </div>

                                    <>
                                        <div className="app-chart-setting-label">
                                            <span>
                                                {t('components.DequeSpectrogram.settings.min_db')}
                                            </span>
                                            <span className="tabular-nums">{minDBState}</span>
                                        </div>
                                        <input
                                            type="range"
                                            min={-250}
                                            max={250}
                                            step={2}
                                            value={minDBState}
                                            className="range range-info range-sm app-full-width"
                                            onChange={({ target }) =>
                                                handlePreviewMinDB(Number(target.value))
                                            }
                                            onMouseUp={(e) => {
                                                handleApplyMinDB(minDBState);
                                                e.stopPropagation();
                                            }}
                                            onMouseDown={(e) => {
                                                handleApplyMinDB(minDBState);
                                                e.stopPropagation();
                                            }}
                                            onTouchStart={(e) => {
                                                handleApplyMinDB(minDBState);
                                                e.stopPropagation();
                                            }}
                                            onTouchEnd={(e) => {
                                                handleApplyMinDB(minDBState);
                                                e.stopPropagation();
                                            }}
                                        />
                                    </>

                                    <>
                                        <div className="app-chart-setting-label">
                                            <span>
                                                {t('components.DequeSpectrogram.settings.max_db')}
                                            </span>
                                            <span className="tabular-nums">{maxDBState}</span>
                                        </div>
                                        <input
                                            type="range"
                                            min={-250}
                                            max={250}
                                            step={2}
                                            value={maxDBState}
                                            className="range range-info range-sm app-full-width"
                                            onChange={({ target }) =>
                                                handlePreviewMaxDB(Number(target.value))
                                            }
                                            onMouseUp={(e) => {
                                                handleApplyMaxDB(maxDBState);
                                                e.stopPropagation();
                                            }}
                                            onMouseDown={(e) => {
                                                handleApplyMaxDB(maxDBState);
                                                e.stopPropagation();
                                            }}
                                            onTouchStart={(e) => {
                                                handleApplyMaxDB(maxDBState);
                                                e.stopPropagation();
                                            }}
                                            onTouchEnd={(e) => {
                                                handleApplyMaxDB(maxDBState);
                                                e.stopPropagation();
                                            }}
                                        />
                                    </>

                                    <SpectrogramFreqRangeSection
                                        freqRange={effectiveFreqRange}
                                        defaultFreqRange={resolvedDefaultFreqRange}
                                        sampleRate={sampleRate}
                                        onApply={handleApplyFreqRange}
                                    />

                                    <SpectrogramWindowSection
                                        windowSize={windowSize}
                                        defaultWindowSize={defaultWindowSize ?? windowSize}
                                        sampleRate={sampleRate}
                                        onApply={handleApplyWindowSize}
                                    />
                                </div>
                            </div>
                        </div>
                    )}
                </div>
            );
        }
    )
);
