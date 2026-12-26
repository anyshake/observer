import {
    mdiBlurLinear,
    mdiChartBellCurve,
    mdiChartLine,
    mdiGradientVertical,
    mdiLink,
    mdiLock,
    mdiLockOpen,
    mdiLockReset,
    mdiWaveform
} from '@mdi/js';
import Icon from '@mdi/react';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useSearchParams } from 'react-router-dom';

import { ChartPanel } from '../../components/chart/ChartPanel';
import { Spectrogram } from '../../components/chart/Spectrogram';
import { SpectrumSplit } from '../../components/chart/SpectrumSplit';
import {
    WaveformFilterOverlay,
    WaveformFilterToolbar
} from '../../components/chart/WaveformFilterControl';
import { DraggableBox } from '../../components/ui/DraggableBox';
import { ResizableWorkspace } from '../../components/ui/ResizableWorkspace';
import { WorkspaceExportButton } from '../../components/ui/WorkspaceExportButton';
import { HistoryConstraints } from '../../config/constraints';
import { IRouterComponent } from '../../config/router';
import { useGetSeismicEventSourceListQuery } from '../../graphql';
import { sendUserAlert } from '../../helpers/alert/sendUserAlert';
import {
    FFTExecutorPool,
    getSpectrogramFftSize,
    getSpectrogramOverlap,
    normalizeSpectrogramWindowSize,
    resolveSpectrogramFreqRange
} from '../../helpers/dsp/spectrogramConfig';
import { SpectrumExecutor } from '../../helpers/dsp/SpectrumExecutor';
import { useUrlParams } from '../../helpers/request/useUrlParams';
import { setClipboardText } from '../../helpers/utils/setClipboardText';
import { useRetentionStore } from '../../stores/retention';
import { DataExport } from './DataExport';
import { EventListModal } from './EventListModal';
import { EventSearch } from './EventSearch';
import { HistoryMotionChart } from './HistoryMotionChart';
import { RecordSearch } from './RecordSearch';
import { useDataExport } from './useDataExport';
import { useHistoryLayout } from './useHistoryLayout';
import { useSeismicEvents } from './useSeismicEvents';
import { useSeismicRecords } from './useSeismicRecords';

const History = ({ currentLocale }: IRouterComponent) => {
    const { t } = useTranslation();
    const sharedFFTPool = useMemo(() => new FFTExecutorPool(), []);
    useEffect(() => () => sharedFFTPool.dispose(), [sharedFFTPool]);
    const sharedSpectrumExecutor = useMemo(() => new SpectrumExecutor(), []);
    useEffect(() => () => sharedSpectrumExecutor.dispose(), [sharedSpectrumExecutor]);

    const [displayMode, setDisplayMode] = useState<'waveform' | 'spectrogram'>('waveform');
    const handleToggleDisplayMode = useCallback(() => {
        setDisplayMode((prevMode) => (prevMode === 'waveform' ? 'spectrogram' : 'waveform'));
    }, []);

    const [isBusy, setIsBusy] = useState(true);
    const [searchParams, setSearchParams] = useSearchParams();
    const { start_time: startTimeInSearchParam, end_time: endTimeInSearchParam } = useUrlParams<{
        start_time?: string;
        end_time?: string;
    }>(searchParams);
    const [startTime, setStartTime] = useState(parseInt(startTimeInSearchParam ?? '0'));
    const [endTime, setEndTime] = useState(parseInt(endTimeInSearchParam ?? '0'));
    const { data: getSeismicEventSourceListData, loading: getSeismicEventSourceListLoading } =
        useGetSeismicEventSourceListQuery();
    useEffect(() => {
        if (getSeismicEventSourceListData?.getCurrentTime && !startTime && !endTime) {
            const { getCurrentTime: currentTime } = getSeismicEventSourceListData;
            setStartTime(currentTime - 1000 * 60 * 5);
            setEndTime(currentTime);
            setIsBusy(false);
        } else if (startTime && endTime) {
            setIsBusy(false);
        }
    }, [startTime, endTime, getSeismicEventSourceListData]);

    const events = useSeismicEvents({ setIsBusy, setStartTime, setEndTime });

    const dataExport = useDataExport({ startTime, endTime, setIsBusy });

    const {
        sampleRate,
        chartData,
        groundMotion,
        spectrogramSeries,
        activeChannels,
        handleSearchRecords
    } = useSeismicRecords({ startTime, endTime, setIsBusy });
    useEffect(() => {
        if (sampleRate <= 0) {
            setDisplayMode('waveform');
        }
    }, [sampleRate]);
    const {
        locks,
        toggleLock,
        fftModes,
        toggleFftMode,
        getInitialLayout,
        handleResetLayout,
        handleDragStop,
        handleResizeStop,
        handleSpectrogramUpdate,
        handleFilterUpdate
    } = useHistoryLayout(activeChannels);
    const fftMode = Boolean(fftModes[HistoryConstraints.id]);
    const { retention } = useRetentionStore();
    const [activeChart, setActiveChart] = useState<string | null>(null); // Track the active chart
    const [openFilterChannels, setOpenFilterChannels] = useState<Record<string, boolean>>({});
    const workspaceRef = useRef<HTMLDivElement>(null);

    const toggleFilterPanel = useCallback((channel: string) => {
        setOpenFilterChannels((prev) => ({ ...prev, [channel]: !prev[channel] }));
    }, []);
    const closeFilterPanel = useCallback((channel: string) => {
        setOpenFilterChannels((prev) => ({ ...prev, [channel]: false }));
    }, []);

    const handleShareLink = useCallback(() => {
        const params = new URLSearchParams(searchParams);
        params.set('start_time', startTime.toString());
        params.set('end_time', endTime.toString());
        setSearchParams(params);
        setClipboardText(window.location.href);
        sendUserAlert(t('views.History.share_link.link_copied'));
    }, [t, searchParams, startTime, endTime, setSearchParams]);

    return (
        <div className="app-page">
            <div className="app-history-search-grid">
                <RecordSearch
                    currentLocale={currentLocale}
                    startTime={startTime}
                    endTime={endTime}
                    setStartTime={setStartTime}
                    setEndTime={setEndTime}
                    isBusy={isBusy}
                    handleSearchRecords={handleSearchRecords}
                />

                <DataExport isBusy={isBusy} dataExport={dataExport} />

                <EventSearch
                    currentLocale={currentLocale}
                    isBusy={isBusy}
                    getSeismicEventSourceListData={getSeismicEventSourceListData}
                    getSeismicEventSourceListLoading={getSeismicEventSourceListLoading}
                    events={events}
                />
            </div>

            <div className="app-toolbar">
                <button
                    className="btn btn-sm app-button-toolbar"
                    onClick={() => toggleLock(HistoryConstraints.id)}
                >
                    {locks[HistoryConstraints.id] ? (
                        <>
                            <Icon className="app-icon" path={mdiLock} size={0.7} />
                            <span>{t('views.History.layout_locker.unlock_button')}</span>
                        </>
                    ) : (
                        <>
                            <Icon className="app-icon" path={mdiLockOpen} size={0.7} />
                            <span>{t('views.History.layout_locker.lock_button')}</span>
                        </>
                    )}
                </button>
                <button className="btn btn-sm app-button-toolbar" onClick={handleResetLayout}>
                    <Icon className="app-icon" path={mdiLockReset} size={0.7} />
                    <span>{t('views.History.reset_layout.reset_button')}</span>
                </button>
                <button
                    className="btn btn-sm app-button-toolbar"
                    disabled={displayMode !== 'waveform'}
                    onClick={() => toggleFftMode(HistoryConstraints.id)}
                >
                    <Icon className="app-icon" path={mdiChartBellCurve} size={0.7} />
                    <span>
                        {fftMode
                            ? t('views.History.fft_analysis.hide_button')
                            : t('views.History.fft_analysis.show_button')}
                    </span>
                </button>
                {sampleRate > 0 && (
                    <button
                        className="btn btn-sm app-button-toolbar"
                        onClick={handleToggleDisplayMode}
                    >
                        <Icon
                            className="app-icon"
                            path={displayMode === 'waveform' ? mdiBlurLinear : mdiWaveform}
                            size={0.7}
                        />
                        <span>
                            {displayMode === 'waveform'
                                ? t('views.History.display_mode.spectrogram_mode')
                                : t('views.History.display_mode.waveform_mode')}
                        </span>
                    </button>
                )}
                <WorkspaceExportButton
                    workspaceRef={workspaceRef}
                    fileName="history_workspace"
                    disabled={!Object.keys(activeChannels).length}
                />
                <button className="btn btn-sm" onClick={handleShareLink}>
                    <Icon className="app-icon" path={mdiLink} size={0.7} />
                    <span>{t('views.History.share_link.share_button')}</span>
                </button>
            </div>

            <ResizableWorkspace
                id={HistoryConstraints.id}
                className="app-chart-workspace"
                containerRef={workspaceRef}
            >
                {Object.keys(activeChannels)
                    .sort((a, b) => {
                        // Move active chart to the end
                        if (a === activeChart) {
                            return 1;
                        }
                        // Move active chart to the end
                        if (b === activeChart) {
                            return -1;
                        }
                        return 0;
                    })
                    .map((channel) => {
                        const initialLayout = getInitialLayout(
                            activeChannels[channel].id,
                            activeChannels[channel].index
                        );
                        const spectrogramWindowSize = normalizeSpectrogramWindowSize(
                            initialLayout.spectrogram.windowSize,
                            HistoryConstraints.windowSize
                        );
                        const spectrogramOverlap = getSpectrogramOverlap(spectrogramWindowSize);
                        const spectrogramFreqRange = resolveSpectrogramFreqRange(
                            initialLayout.spectrogram.freqRange,
                            sampleRate,
                            HistoryConstraints.freqRange
                        );
                        const spectrogramFFTExecutor = sharedFFTPool.get(
                            getSpectrogramFftSize(spectrogramWindowSize)
                        );
                        const isFilterOpen = Boolean(openFilterChannels[channel]);
                        return (
                            <DraggableBox
                                key={channel}
                                layout={initialLayout}
                                locked={locks[HistoryConstraints.id]}
                                constraints={HistoryConstraints}
                                onDragStart={() => setActiveChart(channel)}
                                onDragStop={(x, y) =>
                                    handleDragStop(
                                        activeChannels[channel].id,
                                        activeChannels[channel].index,
                                        x,
                                        y
                                    )
                                }
                                onResizeStop={(width, height) =>
                                    handleResizeStop(
                                        activeChannels[channel].id,
                                        activeChannels[channel].index,
                                        width,
                                        height
                                    )
                                }
                            >
                                <ChartPanel
                                    title={channel}
                                    icon={
                                        displayMode === 'waveform'
                                            ? mdiChartLine
                                            : mdiGradientVertical
                                    }
                                >
                                    <div
                                        className={
                                            displayMode === 'waveform'
                                                ? 'app-chart-frame'
                                                : 'app-hidden'
                                        }
                                    >
                                        <WaveformFilterToolbar
                                            filter={initialLayout.filter}
                                            onToggle={() => toggleFilterPanel(channel)}
                                        />
                                        {isFilterOpen && (
                                            <WaveformFilterOverlay
                                                filter={initialLayout.filter}
                                                sampleRate={sampleRate}
                                                onChange={(filter) =>
                                                    handleFilterUpdate(
                                                        activeChannels[channel].id,
                                                        activeChannels[channel].index,
                                                        filter
                                                    )
                                                }
                                                onClose={() => closeFilterPanel(channel)}
                                            />
                                        )}
                                        <SpectrumSplit
                                            enabled={fftMode && displayMode === 'waveform'}
                                            sampleRate={sampleRate}
                                            executor={sharedSpectrumExecutor}
                                        >
                                            {(onVisibleSamples, onPlotBounds) => (
                                                <HistoryMotionChart
                                                    data={chartData[channel]}
                                                    sampleRate={sampleRate}
                                                    filter={initialLayout.filter}
                                                    groundMotion={groundMotion[channel]}
                                                    onVisibleSamples={onVisibleSamples}
                                                    onPlotBounds={onPlotBounds}
                                                />
                                            )}
                                        </SpectrumSplit>
                                    </div>
                                    <div
                                        className={
                                            displayMode === 'spectrogram'
                                                ? 'app-chart-visible'
                                                : 'app-hidden'
                                        }
                                    >
                                        <Spectrogram
                                            duration={retention}
                                            overlap={spectrogramOverlap}
                                            gapThreshold={HistoryConstraints.gapThreshold}
                                            freqRange={spectrogramFreqRange}
                                            defaultFreqRange={HistoryConstraints.freqRange}
                                            windowSize={spectrogramWindowSize}
                                            defaultWindowSize={HistoryConstraints.windowSize}
                                            maxDB={initialLayout.spectrogram.maxDB}
                                            minDB={initialLayout.spectrogram.minDB}
                                            colorMap={initialLayout.spectrogram.colorMap}
                                            fftExecutor={spectrogramFFTExecutor}
                                            data={spectrogramSeries[channel] ?? []}
                                            sampleRate={sampleRate}
                                            paused={displayMode !== 'spectrogram'}
                                            onSpectrogramUpdate={(
                                                minDB,
                                                maxDB,
                                                colorMap,
                                                windowSize,
                                                freqRange
                                            ) =>
                                                handleSpectrogramUpdate(
                                                    activeChannels[channel].id,
                                                    activeChannels[channel].index,
                                                    minDB,
                                                    maxDB,
                                                    colorMap,
                                                    windowSize,
                                                    freqRange
                                                )
                                            }
                                        />
                                    </div>
                                </ChartPanel>
                            </DraggableBox>
                        );
                    })}
            </ResizableWorkspace>

            <EventListModal currentLocale={currentLocale} events={events} />
        </div>
    );
};

export default History;
