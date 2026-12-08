import {GetProcessDetail, GetProcessListWithIcons, KillProcessByPID} from '../../wailsjs/go/main/App';
import type {OperationResult, ProcessDetail, ProcessInfo} from '../types/processes';

let processIcons = new Map<string, string>();

export async function loadProcessList(): Promise<ProcessInfo[]> {
    // Each request holds the icons it advertised, even if another page's
    // refresh replaces the cache before this response arrives.
    const known = processIcons;
    const {rows, icons} = await GetProcessListWithIcons([...known.keys()]);
    const usedIcons = new Map<string, string>();
    const readIcon = (id: string | undefined, fallback?: string) => {
        if (!id) return fallback ?? '';
        const image = icons[id] ?? known.get(id) ?? '';
        if (image) usedIcons.set(id, image);
        return image;
    };
    const resolved = rows.map(({iconId, applicationIconId, ...row}) => ({
        ...row,
        iconDataURL: readIcon(iconId, row.iconDataURL),
        applicationIconDataURL: readIcon(applicationIconId, row.applicationIconDataURL),
    }));
    processIcons = usedIcons;
    return resolved;
}

export function loadProcessDetail(pid: number, createdAt: number): Promise<ProcessDetail> {
    return GetProcessDetail(pid, createdAt);
}

export function killProcessByPID(pid: number, createdAt: number): Promise<OperationResult> {
    return KillProcessByPID(pid, createdAt);
}

export function processIdentity(process: Pick<ProcessInfo, 'pid' | 'createdAt'>): string {
    return process.pid + ':' + process.createdAt;
}

export function sameProcess(left: Pick<ProcessInfo, 'pid' | 'createdAt'>, right: Pick<ProcessInfo, 'pid' | 'createdAt'>): boolean {
    return left.createdAt > 0 && left.pid === right.pid && left.createdAt === right.createdAt;
}
