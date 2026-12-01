import {useCallback, useEffect, useRef, useState} from 'react';
import {useSequentialAutoRefresh} from './useSequentialAutoRefresh';
import {loadNetworkSummary, loadNetworkView} from '../services/network';
import type {NetworkSnapshot, NetworkView} from '../types/network';

export function useNetworkSnapshot() {
    const [snapshot, setSnapshot] = useState<NetworkSnapshot | null>(null);
    const [failed, setFailed] = useState(false);
    const load = useCallback(async () => {
        try { setSnapshot(await loadNetworkSummary()); setFailed(false); }
        catch { setFailed(true); }
    }, []);
    useSequentialAutoRefresh(load, 1000);
    return {snapshot, failed};
}

const networkViewChanged = 'openend:network-view-changed';

export function useNetworkView(query: string, expanded: Set<string>) {
    const [view, setView] = useState<NetworkView | null>(null);
    const [loadedQuery, setLoadedQuery] = useState('');
    const [failed, setFailed] = useState(false);
    const previous = useRef({query, expanded});
    const load = useCallback(async () => {
        try {
            setView(await loadNetworkView(query, [...expanded]));
            setLoadedQuery(query);
            setFailed(false);
        } catch {
            setFailed(true);
        }
    }, [query, expanded]);
    useSequentialAutoRefresh(load, 1000, {refreshEvent: networkViewChanged});
    useEffect(() => {
        if (query === previous.current.query && expanded === previous.current.expanded) return;
        previous.current = {query, expanded};
        window.dispatchEvent(new Event(networkViewChanged));
    }, [query, expanded]);
    return {view, loadedQuery, failed};
}
