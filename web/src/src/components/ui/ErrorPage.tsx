import { mdiBugPause } from '@mdi/js';
import Icon from '@mdi/react';
import { lazy, Suspense, useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { hideLoaderAnimation } from '../../helpers/app/hideLoaderAnimation';

const CodeBlock = lazy(() =>
    import('../widget/CodeBlock').then(({ CodeBlock }) => ({ default: CodeBlock }))
);

const resetServiceWorkerAndReload = async () => {
    try {
        const registration = await navigator.serviceWorker?.getRegistration();
        if (registration) {
            await registration.unregister();
            // Workbox names its default precache by service worker scope.
            await window.caches?.delete(`workbox-precache-v2-${registration.scope}`);
        }
    } catch {
        // Reload even if browser privacy settings block storage access.
    }
    window.location.reload();
};

interface IErrorPage {
    readonly showClearCache?: boolean;
    readonly code?: number;
    readonly heading?: string;
    readonly content?: string;
    readonly action?: {
        readonly label: string;
        readonly onClick: () => void;
    };
    readonly debug?: string;
}

export const ErrorPage = ({ code, heading, content, action, debug, showClearCache }: IErrorPage) => {
    const { t } = useTranslation();

    const currentTime = useMemo(() => Date.now(), []);
    const [isDebug, setIsDebug] = useState(false);

    useEffect(() => {
        hideLoaderAnimation();
    }, []);

    return (
        <div className="app-error-page">
            <h1 className="app-error-code">{code ?? ':-('}</h1>
            <p className="app-error-title">
                {heading ?? t('components.ErrorPage.something_went_wrong')}
            </p>
            <p className="app-text-muted">{content ?? t('components.ErrorPage.try_again_later')}</p>

            {action && (
                <button onClick={action.onClick} className="btn btn-md app-error-back">
                    {action.label}
                </button>
            )}

            {showClearCache && (
                <button onClick={resetServiceWorkerAndReload} className="btn btn-md app-error-back">
                    {t('components.ErrorPage.clear_cache')}
                </button>
            )}

            {debug && (
                <button
                    className="app-error-details-button"
                    onClick={() => {
                        setIsDebug(!isDebug);
                    }}
                >
                    <Icon className="app-error-icon" path={mdiBugPause} size={1} />
                </button>
            )}

            {debug && isDebug && (
                <div className="app-error-details">
                    <Suspense fallback={<pre>{debug}</pre>}>
                        <CodeBlock language="javascript" fileName={`error_stack_${currentTime}.log`}>
                            {debug}
                        </CodeBlock>
                    </Suspense>
                </div>
            )}
        </div>
    );
};
