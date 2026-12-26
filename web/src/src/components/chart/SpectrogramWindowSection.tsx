import { type FormEvent, memo, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';

import {
    normalizeSpectrogramWindowSize,
    SPECTROGRAM_WINDOW_MAX,
    SPECTROGRAM_WINDOW_MIN,
    SPECTROGRAM_WINDOW_PRESETS
} from '../../helpers/dsp/spectrogramConfig';

interface ISpectrogramWindowSection {
    readonly windowSize: number;
    readonly defaultWindowSize: number;
    readonly sampleRate: number;
    readonly onApply: (windowSize: number) => void;
}

const formatWindowSeconds = (windowSize: number, sampleRate: number) => {
    if (sampleRate <= 0) {
        return null;
    }
    const seconds = windowSize / sampleRate;
    return seconds >= 10 ? seconds.toFixed(1) : seconds.toFixed(2);
};

export const SpectrogramWindowSection = memo(function SpectrogramWindowSection({
    windowSize,
    defaultWindowSize,
    sampleRate,
    onApply
}: ISpectrogramWindowSection) {
    const { t } = useTranslation();
    const [inputValue, setInputValue] = useState(String(windowSize));

    useEffect(() => {
        setInputValue(String(windowSize));
    }, [windowSize]);

    const parsedInput = Number(inputValue);
    const isInputValid =
        inputValue.trim() !== '' &&
        Number.isInteger(parsedInput) &&
        parsedInput >= SPECTROGRAM_WINDOW_MIN &&
        parsedInput <= SPECTROGRAM_WINDOW_MAX;

    const durationLabel = formatWindowSeconds(windowSize, sampleRate);

    const handleSubmit = (event: FormEvent) => {
        event.preventDefault();
        if (!inputValue.trim()) {
            return;
        }
        const normalized = normalizeSpectrogramWindowSize(inputValue, windowSize);
        setInputValue(String(normalized));
        if (normalized !== windowSize) {
            onApply(normalized);
        }
    };

    return (
        <div className="app-chart-settings-section app-chart-settings-section-divider">
            <div className="app-chart-setting-label">
                <span>{t('components.Spectrogram.settings.window_size')}</span>
                <span className="tabular-nums">
                    {windowSize}
                    {durationLabel ? ` (${durationLabel}s)` : ''}
                </span>
            </div>

            <div className="app-chart-settings-grid-3">
                {SPECTROGRAM_WINDOW_PRESETS.map((preset) => (
                    <button
                        key={preset}
                        type="button"
                        className={`app-chart-settings-chip app-chart-settings-chip-mono ${windowSize === preset ? 'app-chart-settings-chip-active' : ''}`}
                        onClick={() => onApply(preset)}
                    >
                        {preset}
                    </button>
                ))}
            </div>

            <form className="app-chart-settings-row" onSubmit={handleSubmit}>
                <input
                    type="number"
                    min={SPECTROGRAM_WINDOW_MIN}
                    max={SPECTROGRAM_WINDOW_MAX}
                    step={1}
                    value={inputValue}
                    onChange={(e) => setInputValue(e.target.value)}
                    onMouseDown={(e) => e.stopPropagation()}
                    onTouchStart={(e) => e.stopPropagation()}
                    placeholder={t('components.Spectrogram.settings.window_size_placeholder')}
                    className="input input-xs app-chart-settings-input"
                />
                <button
                    type="submit"
                    disabled={!isInputValid || parsedInput === windowSize}
                    className="btn btn-xs app-chart-settings-apply"
                >
                    {t('components.Spectrogram.settings.apply')}
                </button>
                {windowSize !== defaultWindowSize && (
                    <button
                        type="button"
                        className="btn btn-xs app-chart-settings-reset"
                        onClick={() => onApply(defaultWindowSize)}
                    >
                        {t('components.Spectrogram.settings.reset')}
                    </button>
                )}
            </form>

            <div className="app-chart-settings-hint">
                {t('components.Spectrogram.settings.window_size_hint', {
                    min: SPECTROGRAM_WINDOW_MIN,
                    max: SPECTROGRAM_WINDOW_MAX
                })}
            </div>
        </div>
    );
});
