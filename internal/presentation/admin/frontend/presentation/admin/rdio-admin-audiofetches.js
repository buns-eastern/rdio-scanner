// rdio-admin-audiofetches: what each access code has fetched from the call history, and
// the limits each one is held to. Not a config section: it reads and saves its own limits.
// The figures come from the server's ledger, which is held in memory and starts over when
// the server restarts.

import { getAdminContext } from '../../application/admin-context.js';
import { announce, showSnackbar } from '../../../../common/frontend/presentation/ui/primitives.js';
import { onFieldEdit } from './row-builders.js';

// The approved wording of the section.
const ROWS = [
  {
    key: 'perMinute',
    title: 'Most in one minute',
    description: 'The most recordings one access code can fetch in a minute. 0 means no limit.',
  },
  {
    key: 'perHour',
    title: 'Most in one hour',
    description: 'The most recordings one access code can fetch in an hour. 0 means no limit.',
  },
  {
    key: 'perDay',
    title: 'Most in one day',
    description: 'The most recordings one access code can fetch in 24 hours. 0 means no limit.',
  },
];

const NOTE =
  'Only recordings fetched from the history are counted. Calls sent to listeners live are not. A fetch over a limit is refused and written to the log. The numbers above start over when the server restarts.';

const BUSIEST_HEADING = 'Busiest access codes, last 24 hours';
const BUSIEST_COLUMNS = ['Ident', 'Fetches', 'Most in one hour', 'Size sent'];
const BUSIEST_EMPTY = 'No fetches in the last 24 hours.';
const LIMITS_HEADING = 'Limits for each access code';

export const MAX_LIMIT = 1000000;

const LIMIT_ERROR = 'Enter a whole number from 0 to 1,000,000.';

// how often an open section reads the figures again.
const STATS_POLL_MS = 30000;

const KB = 1024;
const MB = 1048576;
const GB = 1073741824;

export function formatCount(value) {
  return (Number(value) || 0).toLocaleString('en-US');
}

// formatSize names how much was sent, rounded up below a megabyte so that a recording
// that was sent at all never reads as nothing.
export function formatSize(bytes) {
  const value = Number(bytes) || 0;

  if (value >= GB) return `${(value / GB).toFixed(1)} GB`;
  if (value >= MB) return `${Math.round(value / MB)} MB`;

  return `${Math.ceil(value / KB)} KB`;
}

export function limitIsValid(value) {
  return Number.isInteger(value) && value >= 0 && value <= MAX_LIMIT;
}

class RdioAdminAudioFetches extends HTMLElement {
  connectedCallback() {
    if (this.dataset.bound) return;
    this.dataset.bound = '1';

    this.saved = null;
    this.working = null;
    this.errors = {};

    this.load();

    this.poll = setInterval(() => this.refreshStats(), STATS_POLL_MS);
  }

  disconnectedCallback() {
    clearInterval(this.poll);
  }

  async load() {
    try {
      this.apply(await getAdminContext().api.getAudioFetches());
    } catch {
      this.replaceChildren(this.card([this.caption('Unable to read the audio fetches.')]));
    }
  }

  // the figures are read again without touching the limits an operator may be editing.
  async refreshStats() {
    if (!this.saved) return;

    try {
      const reply = await getAdminContext().api.getAudioFetches();

      this.stats = reply.stats;

      this.renderStats();
    } catch {
      // the next poll tries again.
    }
  }

  apply(reply) {
    const limits = reply.limits ?? {};

    this.saved = {
      perMinute: Number(limits.perMinute) || 0,
      perHour: Number(limits.perHour) || 0,
      perDay: Number(limits.perDay) || 0,
    };
    this.working = { ...this.saved };
    this.stats = reply.stats;
    this.errors = {};

    this.render();
  }

  get dirty() {
    return JSON.stringify(this.working) !== JSON.stringify(this.saved);
  }

  caption(text) {
    const p = document.createElement('p');
    p.className = 'caption';
    p.textContent = text;

    return p;
  }

  heading(text) {
    const p = document.createElement('p');
    p.className = 'audio-fetches-heading';
    p.textContent = text;

    return p;
  }

  card(children) {
    const root = document.createElement('div');
    root.className = 'rdio-admin-card options audio-storage audio-fetches';
    root.append(...children);

    return root;
  }

  render() {
    this.tiles = document.createElement('div');
    this.tiles.className = 'audio-storage-stats';

    this.busiest = document.createElement('div');
    this.busiest.className = 'audio-fetches-busiest';

    const rows = ROWS.map((row) => this.row(row));

    const note = document.createElement('p');
    note.className = 'audio-storage-note';
    note.textContent = NOTE;

    this.bar = document.createElement('div');
    this.bar.className = 'rdio-admin-section-bar';

    this.replaceChildren(
      this.card([this.tiles, this.heading(BUSIEST_HEADING), this.busiest, this.heading(LIMITS_HEADING), ...rows, note, this.bar]),
    );

    this.renderStats();
    this.renderBar();
  }

  renderStats() {
    if (!this.tiles) return;

    const stats = this.stats ?? {};

    const tile = (label, value) => {
      const box = document.createElement('div');
      box.className = 'audio-storage-stat';

      const name = document.createElement('span');
      name.className = 'stat-label';
      name.textContent = label;

      const number = document.createElement('strong');
      number.textContent = value;

      box.append(name, number);

      return box;
    };

    this.tiles.replaceChildren(
      tile('Fetched, last hour', formatCount(stats.lastHour)),
      tile('Fetched, last 24 hours', formatCount(stats.lastDay)),
      tile('Refused, last 24 hours', formatCount(stats.refusedLastDay)),
    );

    const busiest = Array.isArray(stats.busiest) ? stats.busiest : [];

    if (busiest.length === 0) {
      this.busiest.replaceChildren(this.caption(BUSIEST_EMPTY));

      return;
    }

    const cell = (tag, text, number) => {
      const node = document.createElement(tag);

      if (number) node.className = 'number';
      if (tag === 'th') node.setAttribute('scope', 'col');

      node.textContent = text;

      return node;
    };

    const head = document.createElement('tr');
    head.append(...BUSIEST_COLUMNS.map((label, index) => cell('th', label, index > 0)));

    const thead = document.createElement('thead');
    thead.append(head);

    const tbody = document.createElement('tbody');

    for (const usage of busiest) {
      const tr = document.createElement('tr');

      tr.append(
        cell('td', usage.ident ?? '', false),
        cell('td', formatCount(usage.fetches), true),
        cell('td', formatCount(usage.peakHour), true),
        cell('td', formatSize(usage.bytes), true),
      );

      tbody.append(tr);
    }

    const table = document.createElement('table');
    table.append(thead, tbody);

    this.busiest.replaceChildren(table);
  }

  row(spec) {
    const row = document.createElement('div');
    row.className = 'row';
    row.dataset.control = spec.key;

    const description = document.createElement('p');
    description.innerHTML = '<span class="field-title"></span><br><span class="field-caption"></span>';
    description.querySelector('.field-title').textContent = spec.title;
    description.querySelector('.field-caption').textContent = spec.description;
    row.append(description);

    const field = document.createElement('rdio-form-field');

    const input = document.createElement('input');
    input.type = 'number';
    input.setAttribute('aria-label', spec.title);
    input.autocomplete = 'off';
    input.min = '0';
    input.max = String(MAX_LIMIT);
    input.step = '1';
    input.required = true;
    input.value = this.working[spec.key] ?? '';

    onFieldEdit(input, () => {
      this.edit(spec.key, input.value === '' ? undefined : Number(input.value));
      field.setError('');
    });

    field.append(input);

    const wrap = document.createElement('div');
    wrap.className = 'audio-storage-suffixed';

    const suffix = document.createElement('span');
    suffix.className = 'field-caption';
    suffix.textContent = 'fetches';

    wrap.append(field, suffix);
    row.append(wrap);

    if (this.errors[spec.key]) {
      queueMicrotask(() => {
        field.markReached?.();
        field.setError?.(this.errors[spec.key]);
      });
    }

    return row;
  }

  // the buttons are built once for each render and only switched on and off after that: a
  // field tells the section it changed as it loses focus, which is the moment the pointer
  // is already down on Save, and a button replaced under the pointer never hears the click.
  renderBar() {
    if (!this.bar) return;

    this.saveButton = document.createElement('button');
    this.saveButton.type = 'button';
    this.saveButton.className = 'rdio-button save';
    this.saveButton.textContent = 'Save';
    this.saveButton.addEventListener('click', () => this.save());

    this.discardButton = document.createElement('button');
    this.discardButton.type = 'button';
    this.discardButton.className = 'rdio-button-mini discard';
    this.discardButton.textContent = 'Discard';
    this.discardButton.addEventListener('click', () => {
      this.working = { ...this.saved };
      this.errors = {};
      this.render();
    });

    this.bar.replaceChildren(this.saveButton, this.discardButton);

    this.syncBar();
  }

  syncBar() {
    if (!this.saveButton) return;

    this.saveButton.disabled = !this.dirty;
    this.discardButton.disabled = !this.dirty;
  }

  edit(key, value) {
    this.working = { ...this.working, [key]: value };

    if (this.errors[key]) {
      const { [key]: _, ...rest } = this.errors;
      this.errors = rest;
    }

    this.syncBar();
  }

  async save() {
    const errors = {};

    for (const { key } of ROWS) {
      if (!limitIsValid(this.working[key])) errors[key] = LIMIT_ERROR;
    }

    // a limit that is not a number a limit can be is shown beside its field, and nothing is sent.
    if (Object.keys(errors).length > 0) {
      this.errors = errors;
      this.render();
      announce('Save failed: Audio fetches');

      return;
    }

    try {
      const reply = await getAdminContext().api.saveAudioFetches(this.working);

      this.apply(reply);
      announce('Saved');
    } catch {
      showSnackbar('Unable to save Audio fetches');
      announce('Save failed: Audio fetches');
    }
  }
}

customElements.define('rdio-admin-audiofetches', RdioAdminAudioFetches);
