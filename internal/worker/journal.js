'use strict';

// Keep private labels and storage completely separate from the share preview.
// The only data passed in by a report is an allowlisted, coarse snapshot.
const models = [
    'RTX 3050', 'RTX 3060', 'RTX 3060 Ti', 'RTX 3070', 'RTX 3070 Ti', 'RTX 3080', 'RTX 3080 Ti', 'RTX 3090', 'RTX 3090 Ti',
    'RTX 4060', 'RTX 4060 Ti', 'RTX 4070', 'RTX 4070 SUPER', 'RTX 4070 Ti', 'RTX 4070 Ti SUPER', 'RTX 4080', 'RTX 4080 SUPER', 'RTX 4090', 'RTX 4090 D'
];
const playModes = {baseline: 'Without a hold', learned: 'Learn & hold', original: 'Original 3090 Ti hold'};
const scanModes = {scan: 'Scan only', learned: playModes.learned, original: playModes.original};
const outcomes = {
    thermal: 'Temperature stop', cooling: 'Heat pause or recheck', fresh: 'Errors in fresh memory',
    incomplete: 'Scan incomplete', errors: 'Errors observed', warning: 'Warning or validation failure',
    clear: 'No errors observed in the discovery sample', rejected: 'No suitable hold selected',
    compared: 'Hold comparison recorded', unverified: 'No completed hold comparison'
};
const originalCard = 'RTX 3090 Ti';
const storageKey = 'vram-live.game-journal.v1';
const maxEntries = 1000;
const maxBytes = 512 * 1024;
const validNumber = (n, min, max) => Number.isInteger(n) && n >= min && n <= max;
const own = (object, key) => Object.prototype.hasOwnProperty.call(object, key);
const validCard = (gpu, gb) => models.includes(gpu) && validNumber(gb, 8, 24) && (gpu !== originalCard || gb === 24);

function snapshot(hash) {
    if (hash.length > 140 || !hash.startsWith('#')) return null;
    const parts = hash.slice(1).split('/');
    if (parts.length !== 5) return null;
    const [gpuText, capacity, mode, result, version] = parts;
    let gpu;
    try { gpu = decodeURIComponent(gpuText); } catch { return null; }
    const gb = Number(capacity);
    if (!validCard(gpu, gb) || String(gb) !== capacity ||
        !own(scanModes, mode) || !own(outcomes, result) ||
        (mode === 'original' && gpu !== originalCard) ||
        !/^v\d{1,3}\.\d{1,3}\.\d{1,3}(?:-beta\.\d{1,3})?$/.test(version)) return null;
    return {gpu, gb, mode, result, version};
}

function validEntry(row) {
    return row && Object.getPrototypeOf(row) === Object.prototype && Object.keys(row).length === 7 &&
        validCard(row.gpu, row.gb) && typeof row.label === 'string' && row.label.length > 0 &&
        row.label.length <= 48 && row.label === row.label.trim() &&
        !/[\u0000-\u001f\u007f-\u009f\u202a-\u202e\u2066-\u2069]/.test(row.label) &&
        typeof row.mode === 'string' && own(playModes, row.mode) &&
        (row.mode !== 'original' || row.gpu === originalCard) &&
        validNumber(row.minutes, 1, 1440) && validNumber(row.crashes, 0, 999) && validNumber(row.glitches, 0, 999);
}

function decodeBackup(text) {
    if (text.length > maxBytes) throw new Error('File too large');
    const data = JSON.parse(text);
    if (!data || data.version !== 1 || Object.keys(data).length !== 2 ||
        !Array.isArray(data.entries) || data.entries.length > maxEntries || !data.entries.every(validEntry)) {
        throw new Error('Invalid backup');
    }
    return data.entries;
}

function compare(entries, gpu, gb, label) {
    const totals = new Map();
    for (const row of entries) {
        if (row.gpu !== gpu || row.gb !== gb || row.label !== label) continue;
        const item = totals.get(row.mode) || {mode: row.mode, sessions: 0, minutes: 0, crashes: 0, glitches: 0};
        item.sessions++;
        item.minutes += row.minutes;
        item.crashes += row.crashes;
        item.glitches += row.glitches;
        totals.set(row.mode, item);
    }
    return Object.keys(playModes).filter(m => totals.has(m)).map(m => totals.get(m));
}

const rate = (item, kind) => item[kind] * 600 / item.minutes;
const duration = minutes => Math.floor(minutes / 60) + 'h ' + minutes % 60 + 'm';
const cardName = card => card.gpu + ' · ' + card.gb + ' GB';

function summary(context, totals) {
    const lines = [
        'VRAM Live ' + context.version,
        'Desktop GPU · ' + cardName(context),
        'Mode · ' + scanModes[context.mode],
        'Report snapshot · ' + outcomes[context.result]
    ];
    if (totals.length) {
        lines.push('', 'Self-reported play time for one workload across sessions');
        for (const t of totals) {
            lines.push(playModes[t.mode] + ' · Sessions ' + t.sessions + ' · ' + duration(t.minutes) +
                ' · Crashes ' + t.crashes + ' · Visual glitches ' + t.glitches);
        }
    }
    return lines.join('\n');
}

function openJournal() {
    const $ = id => document.getElementById(id);
    const node = (tag, text = '') => {
        const element = document.createElement(tag);
        element.textContent = text;
        return element;
    };
    const context = snapshot(location.hash);
    const card = () => ({gpu: $('model').value, gb: Number($('capacity').value)});
    for (const gpu of models) $('model').add(new Option(gpu, gpu));
    for (let gb = 8; gb <= 24; gb++) $('capacity').add(new Option(gb + ' GB', String(gb)));
    if (context) {
        $('snapshot').textContent = cardName(context) + ' · ' + scanModes[context.mode] + ' report';
        $('model').value = context.gpu;
        $('capacity').value = String(context.gb);
        $('device').hidden = true;
        $('contextHelp').hidden = true;
        $('compose').hidden = false;
    }
    $('tool').hidden = false;
    let entries = [], previous = null, corrupt = false, persistent = true;
    const warn = message => {
        $('storage').open = true;
        $('persistence').textContent = message;
        $('persistence').className = 'notice';
    };
    const localNote = 'Sessions are stored in this browser profile on this PC. Changing browsers, moving the journal or clearing browser data can hide or remove them. Export a backup to keep a copy.';
    const volatileNote = 'Browser storage is unavailable. Changes only last in this tab. Export a backup before closing and restore it next time.';
    $('persistence').textContent = localNote;
    try { previous = localStorage.getItem(storageKey); } catch { persistent = false; warn(volatileNote); }
    if (previous !== null) {
        try { entries = decodeBackup(previous); }
        catch {
            corrupt = true;
            warn('The saved journal could not be read. It has not been overwritten. Restore a valid backup or clear this browser’s journal to start again.');
        }
    }

    function save(next) {
        if (next.length > maxEntries) {
            $('message').textContent = 'Limit reached. Back up and remove older entries first.';
            return false;
        }
        const text = next.length ? JSON.stringify({version: 1, entries: next}) : null;
        if (persistent) {
            try {
                if (localStorage.getItem(storageKey) !== previous) {
                    warn('Another tab changed this journal. Reload before making further changes.');
                    return false;
                }
                if (text === null) localStorage.removeItem(storageKey);
                else localStorage.setItem(storageKey, text);
                previous = text;
            } catch {
                if (previous !== null) {
                    warn('The saved journal could not be updated. Your previous entries are unchanged.');
                    return false;
                }
                persistent = false;
            }
        }
        $('persistence').textContent = localNote;
        $('persistence').className = '';
        if (!persistent) warn(volatileNote);
        corrupt = false;
        entries = next;
        $('include').checked = false;
        $('message').textContent = '';
        $('storageMessage').textContent = '';
        return true;
    }

    function updateComparison() {
        const {gpu, gb} = card();
        const totals = compare(entries, gpu, gb, $('compare').value);
        $('rates').replaceChildren();
        $('empty').hidden = totals.length > 0;
        $('caution').textContent = totals.length > 0
            ? (totals.length === 1 ? 'One mode logged. ' : '') +
              'Short sessions can exaggerate rates. This record cannot establish the cause of a crash or prove a hold works.' : '';
        const scale = Math.max(1, ...totals.flatMap(t => [rate(t, 'crashes'), rate(t, 'glitches')]));
        for (const t of totals) {
            const group = node('div');
            group.className = 'observation';
            group.append(node('b', playModes[t.mode]), node('small', duration(t.minutes) + ' · Sessions ' +
                t.sessions + ' · Crashes ' + t.crashes + ' · Glitches ' + t.glitches));
            for (const key of ['crashes', 'glitches']) {
                const name = key === 'crashes' ? 'Crashes' : 'Glitches';
                const row = node('div'), meter = node('meter'), n = rate(t, key);
                row.className = 'bar';
                meter.style.setProperty('--bar', key === 'crashes' ? 'var(--amber)' : 'var(--blue)');
                meter.max = scale;
                meter.value = n;
                meter.setAttribute('aria-label', name + ' per 10 hours');
                row.append(node('span', name), meter, node('strong', n > 0 && n < 0.01 ? '<0.01' : n.toFixed(2)));
                group.append(row);
            }
            $('rates').append(group);
        }
        $('include').disabled = !totals.length;
        $('shareMessage').textContent = '';
        if (context) $('preview').value = summary(context, $('include').checked ? totals : []);
    }

    function refreshWorkloads(selected) {
        const {gpu, gb} = card();
        $('mode').querySelector('[value="original"]').disabled = gpu !== originalCard;
        if (gpu !== originalCard && $('mode').value === 'original') $('mode').value = '';
        const labels = [...new Set(entries.filter(r => r.gpu === gpu && r.gb === gb).map(r => r.label))];
        $('compare').replaceChildren();
        $('workloads').replaceChildren();
        for (const label of labels) {
            $('compare').add(new Option(label, label));
            $('workloads').append(new Option(label, label));
        }
        if (labels.includes(selected)) $('compare').value = selected;
        if (!labels.length) $('compare').add(new Option('No entries yet', ''));
        $('compare').disabled = !labels.length;
        $('include').checked = false;
        updateComparison();
    }

    function render(selected = $('compare').value) {
        $('log').disabled = corrupt;
        $('save').disabled = !entries.length;
        $('clear').disabled = !entries.length && !corrupt;
        $('historyTitle').textContent = 'Saved sessions (' + entries.length + ')';
        $('rows').replaceChildren();
        if (entries.length) {
            const table = node('table'), header = table.createTHead().insertRow();
            for (const title of ['GPU','Workload','Mode','Time','Crashes','Glitches','Action']) header.append(node('th', title));
            const body = table.createTBody();
            for (let i = entries.length - 1; i >= 0; i--) {
                const e = entries[i], tr = body.insertRow();
                for (const value of [cardName(e),e.label,playModes[e.mode],duration(e.minutes),e.crashes,e.glitches]) tr.append(node('td', value));
                const remove = node('button', 'Remove');
                remove.onclick = () => {
                    if (confirm('Remove this session from the journal?') && save(entries.filter((_, k) => k !== i))) render();
                };
                tr.insertCell().append(remove);
            }
            $('rows').append(table);
        }
        refreshWorkloads(selected);
    }

    $('session').onsubmit = event => {
        event.preventDefault();
        const row = {...card(), label: $('workload').value.trim(), mode: $('mode').value,
            minutes: Number($('hours').value) * 60 + Number($('minutes').value),
            crashes: Number($('crashes').value), glitches: Number($('glitches').value)};
        if (corrupt || !validEntry(row)) {
            $('message').textContent = 'Check GPU, capacity, label, mode and duration. Use 1 minute to 24 hours per entry.';
            return;
        }
        if (save([...entries, row])) {
            $('session').reset();
            $('workload').value = row.label;
            render(row.label);
            $('message').textContent = persistent ? 'Session saved in this browser.' : 'Added in this tab. Export a backup before closing.';
        }
    };
    $('model').onchange = $('capacity').onchange = () => refreshWorkloads('');
    $('compare').onchange = () => { $('include').checked = false; updateComparison(); };
    $('include').onchange = updateComparison;
    $('copy').onclick = async () => {
        try {
            await navigator.clipboard.writeText($('preview').value);
            $('shareMessage').textContent = 'Copied. Nothing was posted.';
        } catch {
            $('preview').focus();
            $('preview').select();
            $('shareMessage').textContent = 'Press Ctrl+C to copy the selected text.';
        }
    };
    $('clear').onclick = () => {
        if (confirm('Permanently remove all sessions from this browser’s journal?') && save([])) {
            $('session').reset();
            render();
            $('storageMessage').textContent = 'Journal cleared here. Exported backups are unchanged.';
        }
    };
    $('save').onclick = () => {
        const link = node('a');
        link.download = 'VRAM-Live-private-journal.json';
        link.href = URL.createObjectURL(new Blob([JSON.stringify({version: 1, entries})], {type: 'application/json'}));
        link.click();
        setTimeout(() => URL.revokeObjectURL(link.href), 30000);
    };
    $('restore').onclick = () => $('file').click();
    $('file').onchange = async () => {
        const file = $('file').files[0];
        $('file').value = '';
        if (!file) return;
        let restored;
        try {
            if (file.size > maxBytes) throw new Error('File too large');
            restored = decodeBackup(await file.text());
        } catch {
            $('storageMessage').textContent = 'Invalid journal backup. Nothing changed.';
            return;
        }
        if (confirm('Replace all current sessions with ' + restored.length + ' backed-up sessions?') && save(restored)) {
            render();
            $('storageMessage').textContent = persistent ? 'Backup restored.' : 'Restored to this tab only.';
        }
    };
    render();
}

if (typeof document !== 'undefined') openJournal();
