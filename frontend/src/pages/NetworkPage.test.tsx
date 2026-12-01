import {act, fireEvent, render, screen, within} from '@testing-library/react';
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest';
import NetworkPage from './NetworkPage';
import {NetworkPerformance} from '../components/NetworkChart';
import {PageActivityContext} from '../hooks/useSequentialAutoRefresh';
import {createTranslator} from '../services/i18n';
import {ownershipOf} from '../services/projects';
import type {NetworkSnapshot, NetworkProcess, NetworkGroup} from '../types/network';

const load = vi.hoisted(() => vi.fn());
vi.mock('../../wailsjs/go/main/App', () => ({GetNetworkView: async (query: string, expanded: string[]) => networkView(await load(query, expanded), query, expanded)}));
const t = createTranslator('en');
const page = {id: 'network' as const, label: 'Network', title: 'Network', description: '', eyebrow: ''};
const row = (id: number, overrides: Partial<NetworkProcess> = {}): NetworkProcess => ({
    id, pid: 42, createdAt: 1000, name: 'node.exe', iconDataURL: '', path: 'C:\\node.exe', commandLine: '', user: '', cpuPercent: 0, memoryBytes: 0, isProtected: false,
    projectPath: 'D:\\repo', projectName: 'repo', downloadBytes: 2048, uploadBytes: 1024, localDownloadBytes: 512, localUploadBytes: 256, downloadRate: 128, uploadRate: 64, exited: false, ...overrides,
});
const snapshot = (overrides: Partial<NetworkSnapshot> = {}): NetworkSnapshot => ({
    state: 'ready', error: '', attributionError: '', startedAt: 1000, updatedAt: 3000, eventsLost: 0, buffersLost: 0, unparsedEvents: 0,
    downloadBytes: 2048, uploadBytes: 1024, localDownloadBytes: 512, localUploadBytes: 256, downloadRate: 128, uploadRate: 64,
    processes: [row(1)], history: [{time: 2000, downloadRate: 128, uploadRate: 32}, {time: 3000, downloadRate: 64, uploadRate: 64}], ...overrides,
});

function networkView(snapshot: NetworkSnapshot, query: string, expanded: string[]) {
    const groups = new Map<string, NetworkGroup>();
    for (const row of snapshot.processes) {
        const owner = ownershipOf(row);
        let group = groups.get(owner.key);
        if (!group) {
            group = {...owner, rows: [], processCount: 0, downloadBytes: 0, uploadBytes: 0,
                localDownloadBytes: 0, localUploadBytes: 0, downloadRate: 0, uploadRate: 0};
            groups.set(owner.key, group);
        }
        group.rows.push(row);
        group.processCount++;
        for (const key of ['downloadBytes', 'uploadBytes', 'localDownloadBytes', 'localUploadBytes', 'downloadRate', 'uploadRate'] as const) group[key] += row[key];
    }
    return {...snapshot, processes: [], groups: [...groups.values()]
        .filter(group => !query || (group.name + ' ' + group.path).toLowerCase().includes(query))
        .map(group => ({...group, rows: expanded.includes(group.key) ? group.rows : []}))};
}

describe('session network monitoring', () => {
    beforeEach(() => { load.mockReset(); load.mockResolvedValue(snapshot()); });
    afterEach(() => { vi.useRealTimers(); });

    it('shows totals, expands exited processes and separates localhost counters', async () => {
        load.mockResolvedValue(snapshot({processes: [row(1, {exited: true})]}));
        render(<NetworkPage page={page} t={t}/>);
        const table = await screen.findByRole('table', {name: 'Network traffic by app and project'});
        expect(screen.queryByText(/Collected since monitoring started/)).not.toBeInTheDocument();
        const period = document.querySelector('.network-time-range')!;
        expect(period).toHaveTextContent('Statistics period:');
        expect(period.querySelectorAll('time')[0]).toHaveAttribute('dateTime', new Date(1000).toISOString());
        expect(period.querySelectorAll('time')[1]).toHaveAttribute('dateTime', new Date(3000).toISOString());
        fireEvent.click(within(table).getByRole('button', {name: /repo/}));
        expect(await within(table).findByText('node.exe')).toBeInTheDocument();
        expect(load).toHaveBeenLastCalledWith('', ['d:/repo']);
        expect(within(table).getByText(/PID 42 · Exited/)).toBeInTheDocument();
        expect(within(table).getAllByText('2.0 KB')).toHaveLength(2);
        fireEvent.change(screen.getByLabelText('Traffic scope'), {target: {value: 'local'}});
        expect(within(table).getAllByText('512 B')).toHaveLength(2);
        expect(within(table).getAllByText('768 B')).toHaveLength(2);
        await act(async () => { fireEvent.change(screen.getByLabelText('Search app, project or process'), {target: {value: 'missing'}}); });
        expect(screen.getByText('No matching traffic has been collected yet.')).toBeInTheDocument();
    });

    it('shows main application icons and process icons for expanded traffic rows', async () => {
        const mainIcon = 'data:image/png;base64,main-icon';
        const helperIcon = 'data:image/png;base64,helper-icon';
        load.mockResolvedValue(snapshot({processes: [row(1, {projectPath: '', applicationPath: 'C:\\App\\app.exe', applicationName: 'App',
            applicationIconDataURL: mainIcon, path: 'C:\\App\\helper.exe', iconDataURL: helperIcon, name: 'helper.exe'})]}));
        render(<NetworkPage page={page} t={t}/>);
        const table = await screen.findByRole('table');
        expect(within(table).getByRole('img', {name: 'App icon'}).querySelector('img')).toHaveAttribute('src', mainIcon);
        fireEvent.click(within(table).getByRole('button', {name: /App/}));
        expect((await within(table).findByRole('img', {name: 'helper.exe icon'})).querySelector('img')).toHaveAttribute('src', helperIcon);
    });

    it('shows a permission explanation instead of valid zero totals', async () => {
        load.mockResolvedValue(snapshot({state: 'unavailable', startedAt: 0, error: 'network.permission: Access denied', history: [], processes: []}));
        render(<NetworkPage page={page} t={t}/>);
        expect(await screen.findByText('Run OpenEnd as administrator to monitor traffic by app and project.')).toBeInTheDocument();
        expect(screen.queryByRole('table')).not.toBeInTheDocument();
        expect(screen.queryByText('0 B')).not.toBeInTheDocument();
        expect(screen.queryByRole('img', {name: /Traffic direction/})).not.toBeInTheDocument();
    });

    it('updates both traffic charts with search and localhost scope, including an empty result', async () => {
        load.mockResolvedValue(snapshot({downloadBytes: 4096, uploadBytes: 4096, localDownloadBytes: 640, localUploadBytes: 896, processes: [
            row(1, {projectPath: 'D:\\Alpha', projectName: 'Alpha', downloadBytes: 3072, uploadBytes: 1024, localDownloadBytes: 128, localUploadBytes: 384}),
            row(2, {projectPath: 'D:\\Beta', projectName: 'Beta', downloadBytes: 1024, uploadBytes: 3072, localDownloadBytes: 512, localUploadBytes: 512}),
        ]}));
        render(<NetworkPage page={page} t={t}/>);
        const direction = await screen.findByRole('img', {name: /Traffic direction:/});
        expect(direction).toHaveAccessibleName('Traffic direction: Downloaded 4.0 KB (50.0%), Uploaded 4.0 KB (50.0%)');
        expect(screen.getByRole('list', {name: 'App and project traffic'}).children).toHaveLength(2);
        await act(async () => { fireEvent.change(screen.getByLabelText('Search app, project or process'), {target: {value: 'Alpha'}}); });
        expect(screen.getByRole('img', {name: /Traffic direction:/})).toHaveAccessibleName('Traffic direction: Downloaded 3.0 KB (75.0%), Uploaded 1.0 KB (25.0%)');
        expect(screen.getByRole('listitem')).toHaveAccessibleName(/Alpha: 4.0 KB, 100.0%/);
        expect(screen.getByText('Search results')).toBeInTheDocument();
        fireEvent.change(screen.getByLabelText('Traffic scope'), {target: {value: 'local'}});
        expect(screen.getByRole('img', {name: /Traffic direction:/})).toHaveAccessibleName('Traffic direction: Downloaded 128 B (25.0%), Uploaded 384 B (75.0%)');
        const leader = screen.getByRole('listitem');
        expect(leader).toHaveAccessibleName(/Alpha: 512 B, 100.0%/);
        expect(leader.querySelector('.network-download-bar')).toHaveStyle({width: '25%'});
        expect(leader.querySelector('.network-upload-bar')).toHaveStyle({width: '75%'});
        await act(async () => { fireEvent.change(screen.getByLabelText('Search app, project or process'), {target: {value: 'missing'}}); });
        expect(screen.getByRole('img', {name: /Traffic direction:/})).toHaveAccessibleName('Traffic direction: Downloaded 0 B (—), Uploaded 0 B (—)');
        expect(screen.getByRole('img', {name: /Traffic direction:/}).querySelectorAll('circle')).toHaveLength(1);
        expect(screen.queryByRole('list')).not.toBeInTheDocument();
        expect(screen.getByText('No matching traffic has been collected yet.')).toBeInTheDocument();
    });

    it('ranks by cumulative traffic, includes unknown ownership and accounts for groups beyond the top five', async () => {
        const processes = Array.from({length: 7}, (_, index) => row(index + 1, {projectPath: index === 6 ? '' : `D:\\group${index + 1}`,
            projectName: `Group ${index + 1}`, downloadBytes: (index + 1) * 1024, uploadBytes: 0}));
        load.mockResolvedValue(snapshot({downloadBytes: 28 * 1024, uploadBytes: 0, processes}));
        render(<NetworkPage page={page} t={t}/>);
        const list = await screen.findByRole('list', {name: 'App and project traffic'});
        expect(list.children).toHaveLength(5);
        expect(list.children[0]).toHaveAccessibleName(new RegExp(`${t('projects.ungrouped')}: 7.0 KB, 25.0%`));
        expect(list.children[0].querySelector('.network-download-bar')).toHaveStyle({width: '25%'});
        expect(screen.getByText('Other apps and projects · 3.0 KB · 10.7%')).toBeInTheDocument();
        fireEvent.change(screen.getByLabelText('Sort by'), {target: {value: 'upload'}});
        expect(list.children[0]).toHaveAccessibleName(new RegExp(`${t('projects.ungrouped')}: 7.0 KB, 25.0%`));
        expect(screen.getByRole('img', {name: /Traffic direction:/})).toHaveAccessibleName(/Downloaded 28.0 KB \(100.0%\), Uploaded 0 B \(0.0%\)/);
    });

    it('retains totals on refresh failure and refreshes from backend history on page reactivation', async () => {
        vi.useFakeTimers();
        const view = render(<PageActivityContext.Provider value={true}><NetworkPage page={page} t={t}/></PageActivityContext.Provider>);
        await act(async () => {});
        load.mockRejectedValueOnce(new Error('bridge unavailable'));
        await act(async () => { await vi.advanceTimersByTimeAsync(1000); });
        expect(screen.getByText('Unable to refresh network data. Previously collected totals are retained.')).toBeInTheDocument();
        expect(screen.getByRole('table')).toHaveTextContent('2.0 KB');
        expect(screen.getByRole('img', {name: /Traffic direction:/})).toHaveAccessibleName(/Downloaded 2.0 KB/);
        expect(document.querySelector('.network-time-range time:last-child')).toHaveAttribute('dateTime', new Date(3000).toISOString());
        view.rerender(<PageActivityContext.Provider value={false}><NetworkPage page={page} t={t}/></PageActivityContext.Provider>);
        await act(async () => { await vi.advanceTimersByTimeAsync(5000); });
        expect(load).toHaveBeenCalledTimes(2);
        load.mockResolvedValue(snapshot({downloadBytes: 8192, processes: [row(1, {downloadBytes: 8192})]}));
        view.rerender(<PageActivityContext.Provider value={true}><NetworkPage page={page} t={t}/></PageActivityContext.Provider>);
        await act(async () => {});
        expect(screen.getByRole('table')).toHaveTextContent('8.0 KB');
    });

    it('plots upload and download on the same adaptive scale with keyboard values and a loss warning', () => {
        render(<NetworkPerformance snapshot={snapshot({eventsLost: 2})} failed={false} t={t}/>);
        const chart = screen.getByRole('img', {name: 'Network upload and download chart'});
        expect(chart.querySelectorAll('polyline')).toHaveLength(2);
        fireEvent.focus(chart);
        expect(screen.getByRole('status')).toHaveTextContent('Download 64 B/s');
        fireEvent.keyDown(chart, {key: 'ArrowLeft'});
        expect(screen.getByRole('status')).toHaveTextContent('Download 128 B/s');
        expect(screen.getByText('Some network events were lost. Session totals are incomplete.')).toBeInTheDocument();
        expect(screen.getByText(/Last updated:/)).toBeInTheDocument();
        expect(screen.queryByText(/Collected since monitoring started/)).not.toBeInTheDocument();
    });
});
