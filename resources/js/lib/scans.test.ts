import { expect, test } from 'vite-plus/test';

import { Watcher } from './scans';

const view = (gray: number) => Array.from({ length: 16 }, () => gray);
const look = (watcher: Watcher, ...grays: number[]) => grays.map((gray) => watcher.look(view(gray)));

test('a card is taken once, when it lies still', () => {
    const watcher = new Watcher();

    expect(look(watcher, 20, 20, 20, 20)).not.toContain(true);
    // A hand moves in, and the card stays with a little noise...
    expect(look(watcher, 90, 150, 100, 101, 100)).not.toContain(true);
    expect(look(watcher, 101, 100, 100, 102)).toEqual([true, false, false, false]);
});

test('the next card on the pile is taken too', () => {
    const watcher = new Watcher();
    look(watcher, 20, 20, 20, 100, 100, 100, 100);

    expect(look(watcher, 200, 60, 60, 60, 60, 60)).toEqual([false, false, false, false, true, false]);
});

test('a photo that someone took themselves is not taken again', () => {
    const watcher = new Watcher();
    look(watcher, 20, 20, 20, 100);
    watcher.keep(view(100));

    expect(look(watcher, 100, 100, 100, 100)).not.toContain(true);
});

test('clearing the table takes no photo, and the same card can come again', () => {
    const watcher = new Watcher();
    look(watcher, 20, 20, 20, 100, 100, 100, 100);

    expect(look(watcher, 60, 21, 21, 21, 21, 21)).not.toContain(true);
    expect(look(watcher, 100, 100, 100, 100)).toContain(true);
});
