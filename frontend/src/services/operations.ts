import type {OperationResult} from '../types/processes';
import type {Translator} from './i18n';

export type OperationVariant = 'success' | 'error' | 'warning';
export function operationVariant(result: OperationResult): OperationVariant {
    return result.partial || terminationPending(result) ? 'warning' : result.success ? 'success' : 'error';
}
export function operationText(result: OperationResult, t: Translator): string {
    if (terminationPending(result)) return result.partial ? result.message : t('operation.exiting').replace('{pid}', String(result.pid));
    if (result.code === 'self_protected') return t('operation.selfProtected');
    if (result.code === 'identity_changed') return t('operation.identityChanged');
    if (result.code === 'permission_denied' || /permission denied|access is denied/i.test(result.message)) {
        return result.message + ' ' + t('operation.permissionHint');
    }
    return result.partial ? t('operation.partial') + ': ' + result.message : result.message;
}

export function terminationPending(result: OperationResult): boolean {
    return result.code === 'termination_pending';
}

export function operationLogLabel(result: string, t: Translator): string {
    if (result === 'success') return t('operation.succeeded');
    if (result === 'pending') return t('operation.pending');
    return t('operation.failed');
}
