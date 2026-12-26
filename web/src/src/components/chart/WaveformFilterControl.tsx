import { mdiClose, mdiFilter, mdiFilterOutline } from '@mdi/js';
import Icon from '@mdi/react';
import { type FormEvent, memo, useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';

import {
    DEFAULT_WAVEFORM_FILTER,
    DEFAULT_WAVEFORM_FILTER_ORDER,
    formatWaveformFilterBadge,
    isSameWaveformFilter,
    isWaveformFilterActive,
    isWaveformFilterValid,
    WAVEFORM_FILTER_ORDERS,
    WAVEFORM_FILTER_PRESETS,
    type WaveformFilterConfig,
    type WaveformFilterType
} from '../../helpers/dsp/waveformFilter';

interface IWaveformFilterToolbar {
    readonly filter?: WaveformFilterConfig;
    readonly onToggle: () => void;
}

export const WaveformFilterToolbar = memo(function WaveformFilterToolbar({
    filter,
    onToggle
}: IWaveformFilterToolbar) {
    const active = isWaveformFilterActive(filter);
    const badge = formatWaveformFilterBadge(filter);

    return (
        <div
            className="app-waveform-toolbar app-draggable-cancel"
            onMouseDown={(e) => e.stopPropagation()}
        >
            <button
                type="button"
                className={`app-spectrogram-button ${active ? 'app-spectrogram-button-active' : ''}`}
                onClick={onToggle}
            >
                <Icon path={active ? mdiFilter : mdiFilterOutline} size={0.7} />
            </button>
            {badge && (
                <button
                    type="button"
                    className="app-spectrogram-mode app-spectrogram-mode-active"
                    onClick={onToggle}
                >
                    {badge}
                </button>
            )}
        </div>
    );
});

interface IWaveformFilterOverlay {
    readonly filter?: WaveformFilterConfig;
    readonly sampleRate: number;
    readonly onChange: (filter: WaveformFilterConfig) => void;
    readonly onClose: () => void;
}

const FILTER_TYPES: readonly WaveformFilterType[] = ['none', 'bandpass', 'highpass', 'lowpass'];

const toInputString = (value?: number) =>
    typeof value === 'number' && Number.isFinite(value) ? String(value) : '';

const formatFrequencyLimit = (nyquist: number) =>
    Number.isInteger(nyquist) ? String(nyquist) : nyquist.toFixed(2).replace(/\.?0+$/, '');

export const WaveformFilterOverlay = memo(function WaveformFilterOverlay({
    filter,
    sampleRate,
    onChange,
    onClose
}: IWaveformFilterOverlay) {
    const { t } = useTranslation();
    const activeFilter = filter ?? DEFAULT_WAVEFORM_FILTER;
    const nyquist = sampleRate > 0 ? sampleRate / 2 : 0;

    const [draftType, setDraftType] = useState<WaveformFilterType>(activeFilter.type);
    const [lowInput, setLowInput] = useState<string>(
        toInputString(activeFilter.lowFreq ?? (activeFilter.type === 'highpass' ? 0.1 : 1))
    );
    const [highInput, setHighInput] = useState<string>(
        toInputString(activeFilter.highFreq ?? (activeFilter.type === 'lowpass' ? 5 : 10))
    );
    const [order, setOrder] = useState<number>(activeFilter.order ?? DEFAULT_WAVEFORM_FILTER_ORDER);

    useEffect(() => {
        setDraftType(activeFilter.type);
        if (activeFilter.lowFreq !== undefined) {
            setLowInput(toInputString(activeFilter.lowFreq));
        }
        if (activeFilter.highFreq !== undefined) {
            setHighInput(toInputString(activeFilter.highFreq));
        }
        setOrder(activeFilter.order ?? DEFAULT_WAVEFORM_FILTER_ORDER);
    }, [activeFilter.type, activeFilter.lowFreq, activeFilter.highFreq, activeFilter.order]);

    const draftConfig = useMemo<WaveformFilterConfig>(() => {
        if (draftType === 'none') {
            return { type: 'none', order };
        }
        const parsedLow = lowInput.trim() === '' ? NaN : Number(lowInput);
        const parsedHigh = highInput.trim() === '' ? NaN : Number(highInput);
        if (draftType === 'highpass') {
            return { type: 'highpass', lowFreq: parsedLow, order };
        }
        if (draftType === 'lowpass') {
            return { type: 'lowpass', highFreq: parsedHigh, order };
        }
        return { type: 'bandpass', lowFreq: parsedLow, highFreq: parsedHigh, order };
    }, [draftType, lowInput, highInput, order]);

    const isDraftValid = useMemo(
        () => isWaveformFilterValid(draftConfig, sampleRate),
        [draftConfig, sampleRate]
    );

    const validationError = useMemo(() => {
        if (draftType === 'none') {
            return null;
        }
        if (sampleRate <= 0) {
            return t('components.WaveformFilter.errors.no_sample_rate');
        }
        if (!isDraftValid) {
            if (draftType === 'bandpass') {
                return t('components.WaveformFilter.errors.invalid_bandpass', {
                    nyquist: formatFrequencyLimit(nyquist)
                });
            }
            return t('components.WaveformFilter.errors.invalid_cutoff', {
                nyquist: formatFrequencyLimit(nyquist)
            });
        }
        return null;
    }, [draftType, isDraftValid, nyquist, sampleRate, t]);

    const handleSelectType = (nextType: WaveformFilterType) => {
        setDraftType(nextType);
        if (nextType === 'none') {
            onChange({ type: 'none', order });
            return;
        }
        if (nextType === 'highpass' && !lowInput.trim()) {
            setLowInput('0.1');
        } else if (nextType === 'lowpass' && !highInput.trim()) {
            setHighInput(
                nyquist > 0 ? String(Math.min(5, Number((nyquist * 0.5).toFixed(2)))) : '5'
            );
        } else if (nextType === 'bandpass') {
            if (!lowInput.trim()) {
                setLowInput('1');
            }
            if (!highInput.trim()) {
                setHighInput(
                    nyquist > 0 ? String(Math.min(10, Number((nyquist * 0.8).toFixed(2)))) : '10'
                );
            }
        }
    };

    const handleApply = (event: FormEvent) => {
        event.preventDefault();
        if (!isDraftValid) {
            return;
        }
        onChange(draftConfig);
    };

    const handleReset = () => {
        onChange(DEFAULT_WAVEFORM_FILTER);
    };

    const handleSelectPreset = (config: WaveformFilterConfig) => {
        if (config.type !== 'none' && !isWaveformFilterValid(config, sampleRate)) {
            return;
        }
        onChange(config);
    };

    return (
        <div
            className="app-chart-settings-overlay app-draggable-cancel"
            onClick={onClose}
            onMouseDown={(e) => e.stopPropagation()}
        >
            <div className="app-chart-settings-scroll">
                <form
                    className="app-chart-settings"
                    onClick={(e) => e.stopPropagation()}
                    onSubmit={handleApply}
                >
                    <div className="app-chart-settings-title">
                        <span>{t('components.WaveformFilter.title')}</span>
                        <button
                            type="button"
                            className="app-chart-settings-close"
                            onClick={onClose}
                        >
                            <Icon path={mdiClose} size={0.6} />
                        </button>
                    </div>

                    <div className="app-chart-settings-section">
                        <div className="app-chart-setting-label">
                            <span>{t('components.WaveformFilter.presets.title')}</span>
                        </div>
                        <div className="app-chart-settings-chips">
                            <button
                                type="button"
                                className={`app-chart-settings-chip ${!isWaveformFilterActive(activeFilter) ? 'app-chart-settings-chip-active' : ''}`}
                                onClick={() => handleSelectPreset(DEFAULT_WAVEFORM_FILTER)}
                            >
                                {t('components.WaveformFilter.types.none')}
                            </button>
                            {WAVEFORM_FILTER_PRESETS.map((preset) => {
                                const supported = isWaveformFilterValid(preset.config, sampleRate);
                                const selected = isSameWaveformFilter(activeFilter, preset.config);
                                return (
                                    <button
                                        key={preset.id}
                                        type="button"
                                        disabled={!supported}
                                        className={`app-chart-settings-chip ${selected ? 'app-chart-settings-chip-active' : ''}`}
                                        onClick={() => handleSelectPreset(preset.config)}
                                    >
                                        {t(`components.WaveformFilter.presets.${preset.id}`)}
                                    </button>
                                );
                            })}
                        </div>
                    </div>

                    <div className="app-chart-settings-section app-chart-settings-section-divider">
                        <div className="app-chart-setting-label">
                            <span>{t('components.WaveformFilter.custom.title')}</span>
                            {nyquist > 0 && (
                                <span className="app-chart-settings-hint tabular-nums">
                                    {t('components.WaveformFilter.custom.nyquist', {
                                        value: formatFrequencyLimit(nyquist)
                                    })}
                                </span>
                            )}
                        </div>

                        <div className="app-chart-settings-grid-4">
                            {FILTER_TYPES.map((type) => (
                                <button
                                    key={type}
                                    type="button"
                                    className={`app-chart-settings-chip ${draftType === type ? 'app-chart-settings-chip-active' : ''}`}
                                    onClick={() => handleSelectType(type)}
                                >
                                    {t(`components.WaveformFilter.types.${type}`)}
                                </button>
                            ))}
                        </div>

                        {draftType !== 'none' && (
                            <div className="app-chart-settings-fields">
                                {(draftType === 'bandpass' || draftType === 'highpass') && (
                                    <label className="app-chart-settings-field">
                                        <span>
                                            {draftType === 'bandpass'
                                                ? t('components.WaveformFilter.custom.low_cutoff')
                                                : t('components.WaveformFilter.custom.cutoff')}
                                        </span>
                                        <input
                                            type="number"
                                            inputMode="decimal"
                                            step="any"
                                            min="0.001"
                                            max={nyquist > 0 ? nyquist : undefined}
                                            value={lowInput}
                                            onChange={(e) => setLowInput(e.target.value)}
                                            className="input input-xs app-chart-settings-input"
                                        />
                                    </label>
                                )}

                                {(draftType === 'bandpass' || draftType === 'lowpass') && (
                                    <label className="app-chart-settings-field">
                                        <span>
                                            {draftType === 'bandpass'
                                                ? t('components.WaveformFilter.custom.high_cutoff')
                                                : t('components.WaveformFilter.custom.cutoff')}
                                        </span>
                                        <input
                                            type="number"
                                            inputMode="decimal"
                                            step="any"
                                            min="0.001"
                                            max={nyquist > 0 ? nyquist : undefined}
                                            value={highInput}
                                            onChange={(e) => setHighInput(e.target.value)}
                                            className="input input-xs app-chart-settings-input"
                                        />
                                    </label>
                                )}

                                <label className="app-chart-settings-field">
                                    <span>{t('components.WaveformFilter.custom.order')}</span>
                                    <select
                                        value={order}
                                        onChange={(e) => setOrder(Number(e.target.value))}
                                        className="select select-xs app-chart-settings-select"
                                    >
                                        {WAVEFORM_FILTER_ORDERS.map((value) => (
                                            <option key={value} value={value}>
                                                {value}
                                            </option>
                                        ))}
                                    </select>
                                </label>
                            </div>
                        )}

                        {validationError && (
                            <p className="app-chart-settings-error">{validationError}</p>
                        )}
                    </div>

                    <div className="app-chart-settings-footer">
                        <button
                            type="button"
                            className="btn btn-xs app-chart-settings-reset"
                            disabled={!isWaveformFilterActive(activeFilter)}
                            onClick={handleReset}
                        >
                            {t('components.WaveformFilter.reset')}
                        </button>
                        <button
                            type="submit"
                            className="btn btn-xs app-chart-settings-apply"
                            disabled={!isDraftValid}
                        >
                            {t('components.WaveformFilter.apply')}
                        </button>
                    </div>
                </form>
            </div>
        </div>
    );
});
