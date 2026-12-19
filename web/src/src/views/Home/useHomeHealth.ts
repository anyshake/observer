import { useTranslation } from 'react-i18next';

import { HomeConstraints } from '../../config/constraints';
import type { GetHomeDataQuery } from '../../graphql';
import type { IHealth } from './healthStatus';

interface IHomeHealth {
    readonly data: GetHomeDataQuery;
    readonly stale: boolean;
    readonly currentRate: number | null;
}

// Summarizes reception, timing, link quality and service health for the overview tiles.
export const useHomeHealth = ({ data, stale, currentRate }: IHomeHealth) => {
    const { t } = useTranslation();
    const unknown = t('views.Home.health_level.unknown');
    const { packetInterval, gnssEnabled } = data.getDeviceConfig;
    const status = data.getDeviceStatus;
    const gnss = status.gnssStatus;
    const services = data.getServiceStatus ?? [];
    const running = services.filter(({ isRunning }) => isRunning).length;
    const fresh =
        status.frames > 0 &&
        Math.abs(data.getCurrentTime - status.updatedAt) <=
            Math.max(HomeConstraints.staleAfter, packetInterval * 5);
    const reception: IHealth = stale
        ? { level: 'unknown', value: unknown }
        : status.frames === 0
          ? { level: 'warning', value: t('views.Home.data_reception.waiting') }
          : fresh
            ? {
                  level: 'ok',
                  value:
                      currentRate !== null
                          ? t('views.Home.data_reception.packet_rate', {
                                value: currentRate.toFixed(1)
                            })
                          : t('views.Home.data_reception.receiving')
              }
            : { level: 'error', value: t('views.Home.data_reception.stale') };

    const timing: IHealth =
        stale || !fresh
            ? { level: 'unknown', value: unknown }
            : !gnssEnabled
              ? { level: 'ok', value: 'NTP' }
              : !gnss
                ? { level: 'unknown', value: unknown }
                : gnss.locked
                  ? { level: 'ok', value: t('views.Home.time_source.gnss_locked') }
                  : { level: 'warning', value: t('views.Home.time_source.holdover') };

    // Share of packets decoded successfully since the hardware link started.
    const received = status.frames + status.errors;
    const quality = received > 0 ? status.frames / received : null;
    const linkQuality: IHealth =
        stale || quality === null
            ? { level: 'unknown', value: unknown }
            : {
                  level: quality >= 0.999 ? 'ok' : quality >= 0.99 ? 'warning' : 'error',
                  // Round down so that any error keeps the value below 100%.
                  value: `${(Math.floor(quality * 10000) / 100).toFixed(2)}%`
              };

    const service: IHealth = {
        // Stopped services may be disabled on purpose, so they never raise a warning here.
        level: stale || services.length === 0 ? 'unknown' : 'ok',
        value: stale
            ? unknown
            : t('views.Home.service_summary.running_count', { running, total: services.length })
    };

    return { reception, timing, linkQuality, service };
};
