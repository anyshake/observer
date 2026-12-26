import { FFTExecutor } from 'spectrogram-js';

export const SPECTROGRAM_WINDOW_MIN = 32;
export const SPECTROGRAM_WINDOW_MAX = 8192;
export const SPECTROGRAM_WINDOW_PRESETS = [128, 256, 512, 1024, 2048, 4096] as const;
export const SPECTROGRAM_OVERLAP_RATIO = 0.86;

export const normalizeSpectrogramWindowSize = (value: unknown, fallback: number): number => {
    const parsed = typeof value === 'number' ? value : Number(value);
    if (!Number.isFinite(parsed)) {
        return fallback;
    }
    return Math.max(SPECTROGRAM_WINDOW_MIN, Math.min(SPECTROGRAM_WINDOW_MAX, Math.round(parsed)));
};

export const getSpectrogramOverlap = (
    windowSize: number,
    ratio = SPECTROGRAM_OVERLAP_RATIO
): number => {
    const clamped = Math.max(SPECTROGRAM_WINDOW_MIN, Math.round(windowSize));
    return Math.max(0, Math.min(clamped - 1, Math.floor(clamped * ratio)));
};

export const getSpectrogramFftSize = (windowSize: number, minFftSize = 256): number => {
    const clamped = Math.max(SPECTROGRAM_WINDOW_MIN, Math.round(windowSize));
    // Preserve 2x zero-padding up to 512 (512 -> 1024) and use next power of two above that.
    const target = clamped <= 512 ? clamped * 2 : clamped;
    return Math.max(minFftSize, 2 ** Math.ceil(Math.log2(target)));
};

export const getDefaultSpectrogramFreqRange = (
    sampleRate: number,
    defaultRange: readonly [number, number]
): [number, number] => {
    if (!Number.isFinite(sampleRate) || sampleRate <= 0) {
        return [defaultRange[0], defaultRange[1]];
    }
    const nyquist = sampleRate / 2;
    const maxFreq = Math.min(defaultRange[1], nyquist);
    const minFreq = defaultRange[0] >= 0 && defaultRange[0] < maxFreq ? defaultRange[0] : 0;
    return [minFreq, maxFreq];
};

export const resolveSpectrogramFreqRange = (
    freqRange: readonly [number, number] | undefined,
    sampleRate: number,
    defaultRange: readonly [number, number]
): [number, number] => {
    const fallback = getDefaultSpectrogramFreqRange(sampleRate, defaultRange);
    if (!freqRange || !Number.isFinite(sampleRate) || sampleRate <= 0) {
        return fallback;
    }

    const nyquist = sampleRate / 2;
    const [rawMin, rawMax] = freqRange;
    if (!Number.isFinite(rawMin) || !Number.isFinite(rawMax)) {
        return fallback;
    }

    // Clamp to the current sample rate's Nyquist (sampleRate / 2); if a lower sample rate
    // drops Nyquist at or below the previous minimum frequency, fall back to [0, nyquist].
    const clampedMax = Math.min(nyquist, Math.max(0, rawMax));
    if (clampedMax <= 0) {
        return [0, nyquist];
    }

    const clampedMin = Math.max(0, rawMin);
    if (clampedMin >= clampedMax) {
        return [0, clampedMax];
    }

    return [clampedMin, clampedMax];
};

export const isSpectrogramFreqRangeValid = (
    minFreq: number,
    maxFreq: number,
    sampleRate: number
): boolean => {
    if (!Number.isFinite(sampleRate) || sampleRate <= 0) {
        return false;
    }
    const nyquist = sampleRate / 2;
    return (
        Number.isFinite(minFreq) &&
        Number.isFinite(maxFreq) &&
        minFreq >= 0 &&
        maxFreq > minFreq &&
        maxFreq <= nyquist
    );
};

export class FFTExecutorPool {
    private executors = new Map<number, FFTExecutor>();

    get(fftSize: number): FFTExecutor {
        let executor = this.executors.get(fftSize);
        if (!executor) {
            executor = new FFTExecutor(fftSize);
            this.executors.set(fftSize, executor);
        }
        return executor;
    }

    dispose() {
        this.executors.forEach((executor) => executor.dispose());
        this.executors.clear();
    }
}
