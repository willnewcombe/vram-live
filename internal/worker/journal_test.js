'use strict';

// Run with Node's built-ins only. The browser script is embedded unmodified.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const path = require('node:path');
const read = file => fs.readFileSync(path.join(__dirname, file), 'utf8');
const script = read('journal.js');
const hash = '#RTX%204060%20Ti/16/learned/compared/v3.12.0';

function testLogic() {
    const card = snapshot(hash);
    assert.deepEqual(card, {gpu: 'RTX 4060 Ti', gb: 16, mode: 'learned', result: 'compared', version: 'v3.12.0'});
    for (const model of models) {
        const gb = model === originalCard ? 24 : 8;
        assert.equal(snapshot('#' + encodeURIComponent(model) + '/' + gb + '/learned/rejected/v3.12.0').gpu, model);
    }
    for (const invalid of ['', hash + '/extra', '#%', hash.replace('RTX', 'secret'),
        hash.replace('RTX', '%'), hash.replace('/16/', '/0/'), hash.replace('/16/', '/016/'),
        hash.replace('learned', 'original'), hash.replace('learned', 'constructor'),
        hash.replace('compared', '__proto__'), hash.replace('v3', 'v3%0A'), hash + ' label',
        hash.replace('4060', '3090')]) {
        assert.equal(snapshot(invalid), null);
    }

    const row = {gpu: card.gpu, gb: card.gb, label: '<private>', mode: 'baseline', minutes: 60, crashes: 2, glitches: 3};
    const backup = entries => JSON.stringify({version: 1, entries});
    assert.deepEqual(decodeBackup(backup([row])), [row]);
    for (const invalid of [{gpu: 'Desktop'}, {gb: 99}, {mode: 'original'}, {mode: 'constructor'},
        {mode: 'scan'}, {mode: ['baseline']}, {label: ''}, {label: 'a\nB'}, {label: 'a'.repeat(49)},
        {minutes: 0}, {minutes: 1441}, {glitches: 1.5}, {crashes: -1}, {crashes: '0'}, {id: 1}]) {
        assert.throws(() => decodeBackup(backup([row, {...row, ...invalid}])));
    }
    for (const text of ['{}', 'null', 'x'.repeat(maxBytes+1), '{"version":1,"entries":[],"__proto__":{}}',
        '{"version":2,"entries":[]}', backup([null]), backup(new Array(maxEntries+1).fill(row))]) {
        assert.throws(() => decodeBackup(text));
    }

    const rows = [{...row, mode: 'learned', minutes: 120, crashes: 0}, row,
        {...row, minutes: 540, crashes: 0, glitches: 0},
        {...row, label: 'other'}, {...row, gb: 8}, {...row, gpu: 'RTX 4080'}];
    const data = compare(rows, row.gpu, row.gb, row.label);
    assert.equal(data.length, 2);
    assert.equal(data[0].mode, 'baseline');
    assert.equal(data[0].sessions, 2);
    assert.equal(rate(data[0], 'crashes'), 2);
    assert.equal(rate(data[0], 'glitches'), 3);
    assert.equal(rate(data[1], 'crashes'), 0);
    assert.equal(rate(data[1], 'glitches'), 15);
    assert.equal(summary(card, []), 'VRAM Live v3.12.0\nDesktop GPU · RTX 4060 Ti · 16 GB\nMode · Learn & hold\nReport snapshot · Hold comparison recorded');
    assert.match(summary(card, data), /10h 0m · Crashes 2 · Visual glitches 3/);
    assert.doesNotMatch(summary(card, data), /private|other|RTX 4080|active|safe/i);
}

vm.runInNewContext(script + '\n(' + testLogic.toString() + ')()', {assert, hash});

// Exercise the handlers without real browser storage, clipboard or networking.
function open(storage, fragment = hash) {
    class Element {
        constructor() { this.value = ''; this.style = {setProperty() {}}; }
        add(option) { if (!this.value) this.value = option.value; }
        append() {}
        reset() {}
        setAttribute() {}
        querySelector() { return new Element(); }
        replaceChildren() { this.value = ''; }
        createTHead() { return this; }
        createTBody() { return this; }
        insertRow() { return this; }
        insertCell() { return this; }
    }
    const ui = {};
    for (const [, id] of read('journal.html').matchAll(/ id="(\w+)"/g)) ui[id] = new Element();
    const document = {createElement: () => new Element(), getElementById: id => ui[id]};
    vm.runInNewContext(script, {document, Option: class { constructor(_, val) { this.value = val; } },
        location: {hash: fragment}, localStorage: storage, confirm: () => true});
    ui.submit = () => {
        ui.workload.value = 'Private test';
        ui.mode.value = 'learned';
        ui.hours.value = '1';
        ui.session.onsubmit({preventDefault() {}});
    };
    return ui;
}

async function testHandlers() {
    let saved = null;
    const store = {getItem: () => saved, setItem: (_, value) => { saved = value; }, removeItem: () => { saved = null; }};
    const a = open(store), stale = open(store);
    assert.equal(a.device.hidden, true);
    assert.equal(saved, null);
    a.submit();
    const backup = saved;
    assert.match(backup, /Private test/);
    assert.doesNotMatch(a.preview.value, /Sessions|Private test/);
    a.include.checked = true;
    a.include.onchange();
    assert.match(a.preview.value, /Sessions 1/);
    assert.doesNotMatch(a.preview.value, /Private test/);
    stale.submit();
    assert.match(stale.persistence.textContent, /Another tab/);
    assert.equal(saved, backup);
    a.clear.onclick();
    assert.equal(saved, null);
    assert.doesNotMatch(a.preview.value, /Sessions/);
    saved = 'malformed';
    const b = open(store);
    b.submit();
    assert.equal(saved, 'malformed');
    assert.equal(b.log.disabled, true);
    b.file.files = [{size: backup.length, text: async () => backup}];
    await b.file.onchange();
    assert.equal(saved, backup);
    const c = open({getItem() { throw Error('blocked'); }});
    c.submit();
    assert.match(c.message.textContent, /Export a backup/);
    assert.equal(c.save.disabled, false);
    assert.equal(c.storage.open, true);
    const standalone = open(store, '');
    assert.equal(standalone.preview.value, '');
    standalone.model.value = 'RTX 4060 Ti';
    standalone.capacity.value = '16';
    standalone.capacity.onchange();
    assert.equal(standalone.compare.value, 'Private test');
}

testHandlers().catch(error => { console.error(error); process.exitCode = 1; });
