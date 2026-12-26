export type WaveformFilterType = 'none' | 'bandpass' | 'highpass' | 'lowpass';

export interface WaveformFilterConfig {
    readonly type: WaveformFilterType;
    readonly lowFreq?: number;
    readonly highFreq?: number;
    readonly order?: number;
}

export interface WaveformFilterPreset {
    readonly id: string;
    readonly config: WaveformFilterConfig;
}

export const DEFAULT_WAVEFORM_FILTER_ORDER = 4;
export const WAVEFORM_FILTER_ORDERS = [2, 4, 6, 8] as const;

export const DEFAULT_WAVEFORM_FILTER: WaveformFilterConfig = {
    type: 'none',
    order: DEFAULT_WAVEFORM_FILTER_ORDER
};

export const WAVEFORM_FILTER_PRESETS: readonly WaveformFilterPreset[] = [
    {
        id: 'local',
        config: { type: 'bandpass', lowFreq: 1, highFreq: 10, order: 4 }
    },
    {
        id: 'regional',
        config: { type: 'bandpass', lowFreq: 0.5, highFreq: 5, order: 4 }
    },
    {
        id: 'teleseismic',
        config: { type: 'bandpass', lowFreq: 0.05, highFreq: 0.5, order: 4 }
    },
    {
        id: 'wideband',
        config: { type: 'bandpass', lowFreq: 0.1, highFreq: 20, order: 4 }
    },
    {
        id: 'remove_dc',
        config: { type: 'highpass', lowFreq: 0.1, order: 4 }
    },
    {
        id: 'lowpass_5hz',
        config: { type: 'lowpass', highFreq: 5, order: 4 }
    }
];

interface BiquadSection {
    b0: number;
    b1: number;
    b2: number;
    a1: number;
    a2: number;
}

export const isWaveformFilterActive = (filter?: WaveformFilterConfig | null): boolean =>
    Boolean(filter && filter.type !== 'none');

export const isWaveformFilterValid = (
    filter: WaveformFilterConfig | undefined | null,
    sampleRate: number
): boolean => {
    if (!filter || filter.type === 'none') {
        return true;
    }
    if (!Number.isFinite(sampleRate) || sampleRate <= 0) {
        return false;
    }

    const nyquist = sampleRate / 2;
    const order = filter.order ?? DEFAULT_WAVEFORM_FILTER_ORDER;
    if (!Number.isFinite(order) || order < 2 || order > 8) {
        return false;
    }

    if (filter.type === 'highpass') {
        const low = filter.lowFreq;
        return typeof low === 'number' && Number.isFinite(low) && low > 0 && low < nyquist;
    }
    if (filter.type === 'lowpass') {
        const high = filter.highFreq;
        return typeof high === 'number' && Number.isFinite(high) && high > 0 && high < nyquist;
    }
    if (filter.type === 'bandpass') {
        const low = filter.lowFreq;
        const high = filter.highFreq;
        return (
            typeof low === 'number' &&
            typeof high === 'number' &&
            Number.isFinite(low) &&
            Number.isFinite(high) &&
            low > 0 &&
            high > low &&
            high < nyquist
        );
    }

    return false;
};

const formatHz = (value: number) => {
    const rounded = Math.round(value * 1000) / 1000;
    return Number.isInteger(rounded) ? rounded.toString() : rounded.toString();
};

export const formatWaveformFilterBadge = (filter?: WaveformFilterConfig | null): string | null => {
    if (!filter || filter.type === 'none') {
        return null;
    }
    if (
        filter.type === 'bandpass' &&
        typeof filter.lowFreq === 'number' &&
        typeof filter.highFreq === 'number'
    ) {
        return `BP ${formatHz(filter.lowFreq)}–${formatHz(filter.highFreq)} Hz`;
    }
    if (filter.type === 'highpass' && typeof filter.lowFreq === 'number') {
        return `HP ${formatHz(filter.lowFreq)} Hz`;
    }
    if (filter.type === 'lowpass' && typeof filter.highFreq === 'number') {
        return `LP ${formatHz(filter.highFreq)} Hz`;
    }
    return null;
};

export const isSameWaveformFilter = (
    a?: WaveformFilterConfig | null,
    b?: WaveformFilterConfig | null
): boolean => {
    const typeA = a?.type ?? 'none';
    const typeB = b?.type ?? 'none';
    if (typeA !== typeB) {
        return false;
    }
    if (typeA === 'none') {
        return true;
    }
    const orderA = a?.order ?? DEFAULT_WAVEFORM_FILTER_ORDER;
    const orderB = b?.order ?? DEFAULT_WAVEFORM_FILTER_ORDER;
    if (orderA !== orderB) {
        return false;
    }
    if (typeA === 'highpass') {
        return a?.lowFreq === b?.lowFreq;
    }
    if (typeA === 'lowpass') {
        return a?.highFreq === b?.highFreq;
    }
    return a?.lowFreq === b?.lowFreq && a?.highFreq === b?.highFreq;
};

const designLowpassOrHighpass = (
    type: 'lowpass' | 'highpass',
    cutoffFreq: number,
    sampleRate: number,
    singlePassOrder: number
): BiquadSection[] => {
    const sections: BiquadSection[] = [];
    const wc = Math.tan((Math.PI * cutoffFreq) / sampleRate);
    const wc2 = wc * wc;
    const pairs = Math.floor(singlePassOrder / 2);

    for (let m = 0; m < pairs; m++) {
        const alpha = 2 * Math.sin(((2 * m + 1) * Math.PI) / (2 * singlePassOrder));
        const a0 = 1 + alpha * wc + wc2;
        const a1 = (2 * (wc2 - 1)) / a0;
        const a2 = (1 - alpha * wc + wc2) / a0;
        if (type === 'lowpass') {
            const b = wc2 / a0;
            sections.push({ b0: b, b1: 2 * b, b2: b, a1, a2 });
        } else {
            const b = 1 / a0;
            sections.push({ b0: b, b1: -2 * b, b2: b, a1, a2 });
        }
    }

    if (singlePassOrder % 2 === 1) {
        const a0 = 1 + wc;
        const a1 = (wc - 1) / a0;
        if (type === 'lowpass') {
            const b = wc / a0;
            sections.push({ b0: b, b1: b, b2: 0, a1, a2: 0 });
        } else {
            const b = 1 / a0;
            sections.push({ b0: b, b1: -b, b2: 0, a1, a2: 0 });
        }
    }

    return sections;
};

const bilinearPole = (sr: number, si: number): [number, number] => {
    const nr = 1 + sr;
    const ni = si;
    const dr = 1 - sr;
    const di = -si;
    const denom = dr * dr + di * di;
    return [(nr * dr + ni * di) / denom, (ni * dr - nr * di) / denom];
};

const designBandpass = (
    lowFreq: number,
    highFreq: number,
    sampleRate: number,
    singlePassOrder: number
): BiquadSection[] => {
    const sections: BiquadSection[] = [];
    const w1 = Math.tan((Math.PI * lowFreq) / sampleRate);
    const w2 = Math.tan((Math.PI * highFreq) / sampleRate);
    const bw = w2 - w1;
    const w0Sq = w1 * w2;
    const pairs = Math.floor(singlePassOrder / 2);

    for (let m = 0; m < pairs; m++) {
        const theta = ((2 * m + 1) * Math.PI) / (2 * singlePassOrder);
        const pr = -Math.sin(theta);
        const pi = Math.cos(theta);

        // Solve s^2 - bw * p * s + w0Sq = 0
        const bpr = bw * pr;
        const bpi = bw * pi;
        const dr = bpr * bpr - bpi * bpi - 4 * w0Sq;
        const di = 2 * bpr * bpi;
        const mag = Math.hypot(dr, di);
        const sqrtR = Math.sqrt(Math.max(0, (mag + dr) / 2));
        const sqrtI = (di >= 0 ? 1 : -1) * Math.sqrt(Math.max(0, (mag - dr) / 2));

        const s1r = (bpr + sqrtR) / 2;
        const s1i = (bpi + sqrtI) / 2;
        const s2r = (bpr - sqrtR) / 2;
        const s2i = (bpi - sqrtI) / 2;

        const [z1r, z1i] = bilinearPole(s1r, s1i);
        const [z2r, z2i] = bilinearPole(s2r, s2i);

        sections.push({
            b0: 1,
            b1: 0,
            b2: -1,
            a1: -2 * z1r,
            a2: z1r * z1r + z1i * z1i
        });
        sections.push({
            b0: 1,
            b1: 0,
            b2: -1,
            a1: -2 * z2r,
            a2: z2r * z2r + z2i * z2i
        });
    }

    if (singlePassOrder % 2 === 1) {
        const a0 = 1 + bw + w0Sq;
        sections.push({
            b0: bw / a0,
            b1: 0,
            b2: -bw / a0,
            a1: (2 * (w0Sq - 1)) / a0,
            a2: (1 - bw + w0Sq) / a0
        });
    }

    // Normalize overall gain to unity at the geometric center frequency w0.
    const centerOmega = 2 * Math.atan(Math.sqrt(w0Sq));
    const c1 = Math.cos(centerOmega);
    const s1 = -Math.sin(centerOmega);
    const c2 = Math.cos(2 * centerOmega);
    const s2 = -Math.sin(2 * centerOmega);

    let totalGain = 1;
    for (const sec of sections) {
        const numR = sec.b0 + sec.b1 * c1 + sec.b2 * c2;
        const numI = sec.b1 * s1 + sec.b2 * s2;
        const denR = 1 + sec.a1 * c1 + sec.a2 * c2;
        const denI = sec.a1 * s1 + sec.a2 * s2;
        totalGain *= Math.hypot(numR, numI) / Math.hypot(denR, denI);
    }

    if (totalGain > 0 && Number.isFinite(totalGain) && sections.length > 0) {
        const perSectionScale = Math.pow(1 / totalGain, 1 / sections.length);
        for (const sec of sections) {
            sec.b0 *= perSectionScale;
            sec.b1 *= perSectionScale;
            sec.b2 *= perSectionScale;
        }
    }

    return sections;
};

export const designButterworthSOS = (
    filter: WaveformFilterConfig,
    sampleRate: number
): BiquadSection[] | null => {
    if (!isWaveformFilterActive(filter) || !isWaveformFilterValid(filter, sampleRate)) {
        return null;
    }

    // Effective order after zero-phase forward-backward filtering equals 2 * singlePassOrder.
    const effectiveOrder = filter.order ?? DEFAULT_WAVEFORM_FILTER_ORDER;
    const singlePassOrder = Math.max(1, Math.round(effectiveOrder / 2));

    if (filter.type === 'lowpass') {
        return designLowpassOrHighpass('lowpass', filter.highFreq!, sampleRate, singlePassOrder);
    }
    if (filter.type === 'highpass') {
        return designLowpassOrHighpass('highpass', filter.lowFreq!, sampleRate, singlePassOrder);
    }
    if (filter.type === 'bandpass') {
        return designBandpass(filter.lowFreq!, filter.highFreq!, sampleRate, singlePassOrder);
    }
    return null;
};

const runSosInPlace = (buffer: Float64Array, sections: readonly BiquadSection[]) => {
    const length = buffer.length;
    for (let s = 0; s < sections.length; s++) {
        const { b0, b1, b2, a1, a2 } = sections[s];
        let z1 = 0;
        let z2 = 0;
        for (let i = 0; i < length; i++) {
            const x = buffer[i];
            const y = b0 * x + z1;
            z1 = b1 * x - a1 * y + z2;
            z2 = b2 * x - a2 * y;
            buffer[i] = y;
        }
    }
};

const reverseInPlace = (buffer: Float64Array) => {
    let left = 0;
    let right = buffer.length - 1;
    while (left < right) {
        const tmp = buffer[left];
        buffer[left] = buffer[right];
        buffer[right] = tmp;
        left++;
        right--;
    }
};

export const filterSegmentZeroPhase = (
    values: readonly number[] | Float64Array,
    sections: readonly BiquadSection[],
    preserveDc: boolean
): Float64Array => {
    const n = values.length;
    const out = new Float64Array(n);
    if (n === 0) {
        return out;
    }
    if (n === 1) {
        out[0] = preserveDc ? values[0] : 0;
        return out;
    }

    // Subtract mean before filtering to prevent DC-induced transients and preserve Float64 precision.
    let sum = 0;
    for (let i = 0; i < n; i++) {
        sum += values[i];
    }
    const mean = sum / n;

    const padLen = Math.min(n - 1, Math.max(12, 3 * (2 * sections.length + 1)));
    const padded = new Float64Array(n + padLen * 2);

    const first = values[0] - mean;
    const last = values[n - 1] - mean;

    for (let i = 0; i < padLen; i++) {
        padded[i] = 2 * first - (values[padLen - i] - mean);
    }
    for (let i = 0; i < n; i++) {
        padded[padLen + i] = values[i] - mean;
    }
    for (let i = 0; i < padLen; i++) {
        padded[padLen + n + i] = 2 * last - (values[n - 2 - i] - mean);
    }

    runSosInPlace(padded, sections);
    reverseInPlace(padded);
    runSosInPlace(padded, sections);
    reverseInPlace(padded);

    const offset = preserveDc ? mean : 0;
    for (let i = 0; i < n; i++) {
        out[i] = padded[padLen + i] + offset;
    }
    return out;
};

export const filterTimeSeries = (
    points: Array<[number, number | null]>,
    filter: WaveformFilterConfig | undefined | null,
    sampleRate: number
): Array<[number, number | null]> => {
    if (!points.length || !isWaveformFilterActive(filter)) {
        return points;
    }

    const sections = designButterworthSOS(filter!, sampleRate);
    if (!sections || sections.length === 0) {
        return points;
    }

    const preserveDc = filter!.type === 'lowpass';
    const result = new Array<[number, number | null]>(points.length);
    let segStart = -1;

    const flushSegment = (start: number, end: number) => {
        const length = end - start;
        if (length <= 0) {
            return;
        }
        const raw = new Float64Array(length);
        for (let i = 0; i < length; i++) {
            raw[i] = points[start + i][1] as number;
        }
        const filtered = filterSegmentZeroPhase(raw, sections, preserveDc);
        for (let i = 0; i < length; i++) {
            result[start + i] = [points[start + i][0], filtered[i]];
        }
    };

    for (let i = 0; i < points.length; i++) {
        const value = points[i][1];
        if (value === null || !Number.isFinite(value)) {
            if (segStart !== -1) {
                flushSegment(segStart, i);
                segStart = -1;
            }
            result[i] = points[i];
        } else if (segStart === -1) {
            segStart = i;
        }
    }

    if (segStart !== -1) {
        flushSegment(segStart, points.length);
    }

    return result;
};
