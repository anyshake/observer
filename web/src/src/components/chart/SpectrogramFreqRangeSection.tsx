import { type FormEvent, memo, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { isSpectrogramFreqRangeValid } from '../../helpers/dsp/spectrogramConfig';

interface ISpectrogramFreqRangeSection {
    readonly freqRange: readonly [number, number];
    readonly defaultFreqRange: readonly [number, number];
    readonly sampleRate: number;
    readonly onApply: (freqRange: [number, number]) => void;
}

const formatHz = (value: number) => {
    const rounded = Math.round(value * 1000) / 1000;
    return Number.isInteger(rounded) ? String(rounded) : String(rounded);
};

export const SpectrogramFreqRangeSection = memo(function SpectrogramFreqRangeSection({
    freqRange,
    defaultFreqRange,
    sampleRate,
    onApply
}: ISpectrogramFreqRangeSection) {
    const { t } = useTranslation();
    const [minFreq, maxFreq] = freqRange;
    const [defaultMin, defaultMax] = defaultFreqRange;
    const nyquist = sampleRate > 0 ? sampleRate / 2 : 0;

    const [minInput, setMinInput] = useState(formatHz(minFreq));
    const [maxInput, setMaxInput] = useState(formatHz(maxFreq));

    useEffect(() => {
        setMinInput(formatHz(minFreq));
        setMaxInput(formatHz(maxFreq));
    }, [minFreq, maxFreq]);

    const parsedMin = minInput.trim() === '' ? NaN : Number(minInput);
    const parsedMax = maxInput.trim() === '' ? NaN : Number(maxInput);
    const isValid = isSpectrogramFreqRangeValid(parsedMin, parsedMax, sampleRate);
    const isDirty = parsedMin !== minFreq || parsedMax !== maxFreq;
    const isCustom = minFreq !== defaultMin || maxFreq !== defaultMax;

    const handleSubmit = (event: FormEvent) => {
        event.preventDefault();
        if (!isValid || !isDirty) {
            return;
        }
        onApply([parsedMin, parsedMax]);
    };

    return (
        <div className="app-chart-settings-section app-chart-settings-section-divider">
            <div className="app-chart-setting-label">
                <span>{t('components.Spectrogram.settings.freq_range')}</span>
                <span className="tabular-nums">
                    {formatHz(minFreq)}–{formatHz(maxFreq)} Hz
                </span>
            </div>

            <form className="app-chart-settings-section" onSubmit={handleSubmit}>
                <div className="app-chart-settings-fields-2">
                    <label className="app-chart-settings-field">
                        <span>{t('components.Spectrogram.settings.min_freq')}</span>
                        <input
                            type="number"
                            inputMode="decimal"
                            min={0}
                            max={nyquist > 0 ? nyquist : undefined}
                            step="any"
                            value={minInput}
                            placeholder="0"
                            onChange={(e) => setMinInput(e.target.value)}
                            onMouseDown={(e) => e.stopPropagation()}
                            onTouchStart={(e) => e.stopPropagation()}
                            className="input input-xs app-chart-settings-input"
                        />
                    </label>
                    <label className="app-chart-settings-field">
                        <span>{t('components.Spectrogram.settings.max_freq')}</span>
                        <input
                            type="number"
                            inputMode="decimal"
                            min={0}
                            max={nyquist > 0 ? nyquist : undefined}
                            step="any"
                            value={maxInput}
                            placeholder={nyquist > 0 ? formatHz(nyquist) : undefined}
                            onChange={(e) => setMaxInput(e.target.value)}
                            onMouseDown={(e) => e.stopPropagation()}
                            onTouchStart={(e) => e.stopPropagation()}
                            className="input input-xs app-chart-settings-input"
                        />
                    </label>
                </div>

                {!isValid && sampleRate > 0 ? (
                    <div className="app-chart-settings-error">
                        {t('components.Spectrogram.settings.freq_range_invalid', {
                            max: formatHz(nyquist)
                        })}
                    </div>
                ) : (
                    nyquist > 0 && (
                        <div className="app-chart-settings-hint tabular-nums">
                            {t('components.Spectrogram.settings.freq_range_hint', {
                                max: formatHz(nyquist)
                            })}
                        </div>
                    )
                )}

                <div className="app-chart-settings-row justify-end">
                    {isCustom && (
                        <button
                            type="button"
                            className="btn btn-xs app-chart-settings-reset"
                            onClick={() => onApply([defaultMin, defaultMax])}
                        >
                            {t('components.Spectrogram.settings.reset')}
                        </button>
                    )}
                    <button
                        type="submit"
                        disabled={!isValid || !isDirty}
                        className="btn btn-xs app-chart-settings-apply"
                    >
                        {t('components.Spectrogram.settings.apply')}
                    </button>
                </div>
            </form>
        </div>
    );
});
