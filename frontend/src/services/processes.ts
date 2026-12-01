import {GetProcessDetail, GetProcessList, KillProcessByPID} from '../../wailsjs/go/main/App';
import type {OperationResult, ProcessDetail, ProcessInfo} from '../types/processes';

export function loadProcessList(): Promise<ProcessInfo[]> {
    return GetProcessList();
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
