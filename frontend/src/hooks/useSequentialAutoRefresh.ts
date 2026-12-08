import {createContext, useCallback, useContext, useEffect, useRef} from 'react';

export const PageActivityContext = createContext(true);

export type AutoRefreshLoader = (showLoading: boolean, isCurrent: () => boolean) => Promise<void> | void;

interface AutoRefreshOptions {
    refreshEvent?: string;
    runInBackground?: boolean;
}

export function useSequentialAutoRefresh(loader: AutoRefreshLoader, intervalMs: number, {refreshEvent, runInBackground = false}: AutoRefreshOptions = {}) {
    const pageActive = useContext(PageActivityContext);
    const active = runInBackground || pageActive;
    const loaderRef = useRef(loader);
    const activeRefreshRef = useRef<Promise<void> | null>(null);
    const refreshGeneration = useRef(0);
    const requestRefreshRef = useRef<(() => Promise<void>) | null>(null);

    useEffect(() => {
        loaderRef.current = loader;
    }, [loader]);

    useEffect(() => {
        if (!active) return;
        let isDisposed = false;
        let timerId: number | undefined;

        const clearScheduledRefresh = () => {
            if (timerId !== undefined) {
                window.clearTimeout(timerId);
                timerId = undefined;
            }
        };

        const scheduleNextRefresh = () => {
            if (isDisposed || (!runInBackground && document.visibilityState === 'hidden')) {
                return;
            }

            clearScheduledRefresh();
            timerId = window.setTimeout(() => {
                timerId = undefined;
                void runRefresh(false);
            }, intervalMs);
        };

        const runRefresh = async (showLoading: boolean) => {
            if (isDisposed || (!runInBackground && document.visibilityState === 'hidden')) {
                return;
            }

            // Keep one request in flight even when the effect restarts after an
            // interval change or React StrictMode setup/cleanup cycle.
            if (activeRefreshRef.current) {
                await activeRefreshRef.current;
                scheduleNextRefresh();
                return;
            }

            const generation = refreshGeneration.current;
            let finishRefresh!: () => void;
            activeRefreshRef.current = new Promise<void>((resolve) => {
                finishRefresh = resolve;
            });
            try {
                await loaderRef.current(showLoading, () => generation === refreshGeneration.current);
            } catch (error: unknown) {
                console.error('Automatic refresh failed:', error);
            } finally {
                activeRefreshRef.current = null;
                finishRefresh();
                scheduleNextRefresh();
            }
        };

        const handleVisibilityChange = () => {
            if (runInBackground) return;
            clearScheduledRefresh();
            if (document.visibilityState !== 'visible') {
                return;
            }

            void runRefresh(false);
        };

        document.addEventListener('visibilitychange', handleVisibilityChange);
        const handleRequestedRefresh = async () => {
            const generation = ++refreshGeneration.current;
            clearScheduledRefresh();
            if (activeRefreshRef.current) await activeRefreshRef.current;
            if (isDisposed || generation !== refreshGeneration.current) return;
            clearScheduledRefresh();
            await runRefresh(false);
        };
        requestRefreshRef.current = handleRequestedRefresh;
        if (refreshEvent) window.addEventListener(refreshEvent, handleRequestedRefresh);
        void runRefresh(true);

        return () => {
            isDisposed = true;
            requestRefreshRef.current = null;
            clearScheduledRefresh();
            document.removeEventListener('visibilitychange', handleVisibilityChange);
            if (refreshEvent) window.removeEventListener(refreshEvent, handleRequestedRefresh);
        };
    }, [intervalMs, active, refreshEvent, runInBackground]);

    return useCallback(() => requestRefreshRef.current?.() ?? Promise.resolve(), []);
}
