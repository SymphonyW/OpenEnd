import {GetNetworkSummary, GetNetworkView} from '../../wailsjs/go/main/App';
import type {NetworkSnapshot, NetworkView, TrafficCounters} from '../types/network';
import type {Translator, TranslationKey} from './i18n';

export const loadNetworkView = async (query: string, expanded: string[]): Promise<NetworkView> => await GetNetworkView(query, expanded) as NetworkView;
export const loadNetworkSummary = async (): Promise<NetworkSnapshot> => await GetNetworkSummary() as NetworkSnapshot;

export function formatTraffic(bytes: number): string {
    if (!Number.isFinite(bytes) || bytes <= 0) return '0 B';
    const units = ['B', 'KB', 'MB', 'GB', 'TB'];
    const index = Math.max(0, Math.min(units.length - 1, Math.floor(Math.log(bytes) / Math.log(1024))));
    return `${(bytes / 1024 ** index).toFixed(index === 0 ? 0 : 1)} ${units[index]}`;
}
export const formatRate = (rate: number) => `${formatTraffic(rate)}/s`;

export function networkMessage(snapshot: NetworkSnapshot | null, t: Translator): string {
    if (!snapshot) return t('network.loading');
    if (snapshot.error) {
        const code = snapshot.error.split(':')[0];
        const known: TranslationKey[] = ['network.permission', 'network.unsupported', 'network.startError', 'network.traceStopped'];
        return known.includes(code as TranslationKey) ? t(code as TranslationKey) : t('network.loadError');
    }
    return snapshot.state === 'collecting' ? t('network.loading') : '';
}

export type NetworkSort = 'total' | 'download' | 'upload' | 'rate';
export function trafficValue(row: TrafficCounters, sort: NetworkSort, local = false): number {
    const download = local ? row.localDownloadBytes : row.downloadBytes;
    const upload = local ? row.localUploadBytes : row.uploadBytes;
    return sort === 'download' ? download : sort === 'upload' ? upload : sort === 'rate' ? row.downloadRate + row.uploadRate : download + upload;
}
