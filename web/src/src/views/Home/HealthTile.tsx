import Icon from '@mdi/react';

import { healthStatusClass, type IHealth } from './healthStatus';

interface IHealthTile extends IHealth {
    readonly title: string;
    readonly iconPath: string;
}

export const HealthTile = ({ title, iconPath, value, level }: IHealthTile) => (
    <div className="card app-panel app-health-tile">
        <div className="app-health-head">
            <span className="app-health-title">
                <Icon className="app-icon" path={iconPath} size={0.75} />
                <span>{title}</span>
            </span>
            <span className={`status ${healthStatusClass[level]}`} aria-hidden />
        </div>
        <div className="app-health-value">{value}</div>
    </div>
);
