import {expect, it, vi} from 'vitest';
import {loadProcessList} from './processes';

const load = vi.hoisted(() => vi.fn());
vi.mock('../../wailsjs/go/main/App', () => ({GetProcessListWithIcons: (ids: string[]) => load(ids)}));

it('uses a cached image for subsequent process snapshots', async () => {
    const image = 'data:image/png;base64,A';
    const first = {pid: 100, iconId: 'a', applicationIconId: 'a'};
    load.mockResolvedValueOnce({rows: [first], icons: {a: image}})
        .mockResolvedValueOnce({rows: [{...first, pid: 200}], icons: {}});
    expect(await loadProcessList()).toEqual([{pid: 100, iconDataURL: image, applicationIconDataURL: image}]);
    expect(await loadProcessList()).toEqual([{pid: 200, iconDataURL: image, applicationIconDataURL: image}]);
    expect(load.mock.calls).toEqual([[[]], [['a']]]);
});
