// the audio fetches section: the approved wording, the busiest access codes, the three
// limits saved as numbers, a limit that is not one shown beside its field with nothing
// sent, and the figures read again without touching a limit being edited

import './dom-shim.js';

import assert from 'node:assert/strict';
import test from 'node:test';

import { getAdminContext } from '../application/admin-context.js';

import '../../../common/frontend/presentation/ui/primitives.js';

import { formatCount, formatSize, limitIsValid } from '../presentation/admin/rdio-admin-audiofetches.js';

import { findAll } from './dom-shim.js';

const REPLY = {
  ok: true,
  limits: { perMinute: 0, perHour: 0, perDay: 0 },
  stats: {
    lastHour: 214,
    lastDay: 1862,
    refusedLastDay: 0,
    busiest: [
      { ident: 'Sample listener A', fetches: 1204, peakHour: 388, bytes: 61 * 1048576 },
      { ident: 'Sample listener B', fetches: 231, peakHour: 74, bytes: 12 * 1048576 },
    ],
  },
};

const tick = () => new Promise((resolve) => setTimeout(resolve, 0));

function text(node) {
  if (!node) return '';
  if (typeof node.textContent === 'string' && node.textContent !== '') return node.textContent;

  return (node.children ?? []).map(text).join(' ');
}

async function openSection(api) {
  const context = getAdminContext();

  Object.assign(context.api, api);

  const el = new (customElements.get('rdio-admin-audiofetches'))();

  el.connectedCallback();

  await tick();

  clearInterval(el.poll);

  return el;
}

function inputOf(el, key) {
  const row = findAll(el, (node) => node.dataset?.control === key)[0];

  return findAll(row, (node) => node.tag === 'input')[0];
}

function errorOf(el, key) {
  const row = findAll(el, (node) => node.dataset?.control === key)[0];
  const box = findAll(row, (node) => node.classList?.contains('rdio-form-error'))[0];

  return box?.textContent ?? '';
}

function button(el, label) {
  return findAll(el, (node) => node.tag === 'button' && node.textContent === label)[0];
}

function type(input, value) {
  input.value = value;
  input.dispatchEvent(new Event('input'));
}

test('the section reads with the approved wording', async () => {
  const el = await openSection({ getAudioFetches: async () => structuredClone(REPLY) });

  const all = text(el);

  for (const phrase of [
    'Fetched, last hour',
    'Fetched, last 24 hours',
    'Refused, last 24 hours',
    'Busiest access codes, last 24 hours',
    'Ident',
    'Fetches',
    'Most in one hour',
    'Size sent',
    'Limits for each access code',
    'Most in one minute',
    'The most recordings one access code can fetch in a minute. 0 means no limit.',
    'The most recordings one access code can fetch in an hour. 0 means no limit.',
    'Most in one day',
    'The most recordings one access code can fetch in 24 hours. 0 means no limit.',
    'fetches',
    'Only recordings fetched from the history are counted. Calls sent to listeners live are not. A fetch over a limit is refused and written to the log. The numbers above start over when the server restarts.',
  ]) {
    assert.ok(all.includes(phrase), `missing: ${phrase}`);
  }
});

test('the figures and the busiest access codes are shown as the server counted them', async () => {
  const el = await openSection({ getAudioFetches: async () => structuredClone(REPLY) });

  const all = text(el);

  assert.ok(all.includes('214') && all.includes('1,862'), `the totals are not shown: ${all}`);

  const rows = findAll(el, (node) => node.tag === 'tr');

  assert.equal(rows.length, 3, 'the table is not a heading row and one row for each access code');

  assert.deepEqual(rows[1].children.map((cell) => cell.textContent), ['Sample listener A', '1,204', '388', '61 MB']);
  assert.deepEqual(rows[2].children.map((cell) => cell.textContent), ['Sample listener B', '231', '74', '12 MB']);
});

test('a day with no fetches says so instead of showing an empty table', async () => {
  const reply = structuredClone(REPLY);

  reply.stats = { lastHour: 0, lastDay: 0, refusedLastDay: 0, busiest: [] };

  const el = await openSection({ getAudioFetches: async () => reply });

  assert.equal(findAll(el, (node) => node.tag === 'table').length, 0);
  assert.ok(text(el).includes('No fetches in the last 24 hours.'));
});

test('the limits start as the server holds them, and save sends the three numbers', async () => {
  const sent = [];

  const reply = structuredClone(REPLY);

  reply.limits = { perMinute: 20, perHour: 300, perDay: 2000 };

  const el = await openSection({
    getAudioFetches: async () => structuredClone(reply),
    saveAudioFetches: async (limits) => {
      sent.push(limits);

      return { ...structuredClone(reply), limits };
    },
  });

  assert.equal(inputOf(el, 'perMinute').value, '20');
  assert.equal(inputOf(el, 'perHour').value, '300');
  assert.equal(inputOf(el, 'perDay').value, '2000');

  assert.equal(button(el, 'Save').disabled, true, 'Save is offered before anything changed');

  type(inputOf(el, 'perHour'), '250');

  assert.equal(button(el, 'Save').disabled, false, 'Save is not offered after a limit changed');

  button(el, 'Save').click();

  await tick();
  await tick();

  assert.deepEqual(sent, [{ perMinute: 20, perHour: 250, perDay: 2000 }]);
  assert.equal(inputOf(el, 'perHour').value, '250');
  assert.equal(button(el, 'Save').disabled, true, 'Save is still offered after the save was taken');
});

test('a limit that is not a whole number from 0 up is shown beside its field, and nothing is sent', async () => {
  for (const bad of ['', '-1', '1.5', '1000001']) {
    const sent = [];

    const el = await openSection({
      getAudioFetches: async () => structuredClone(REPLY),
      saveAudioFetches: async (limits) => {
        sent.push(limits);

        return structuredClone(REPLY);
      },
    });

    type(inputOf(el, 'perDay'), bad);

    button(el, 'Save').click();

    await tick();
    await tick();

    assert.equal(sent.length, 0, `"${bad}" was sent to the server`);
    assert.equal(errorOf(el, 'perDay'), 'Enter a whole number from 0 to 1,000,000.', `"${bad}" shows no error beside its field`);
    assert.equal(errorOf(el, 'perHour'), '', `"${bad}" in one field put an error beside another`);
  }
});

test('reading the figures again leaves a limit being edited alone', async () => {
  let reply = structuredClone(REPLY);

  const el = await openSection({ getAudioFetches: async () => structuredClone(reply) });

  type(inputOf(el, 'perMinute'), '15');

  reply = structuredClone(REPLY);
  reply.stats.lastHour = 999;

  await el.refreshStats();

  assert.ok(text(el).includes('999'), 'the new figures are not shown');
  assert.equal(inputOf(el, 'perMinute').value, '15', 'the limit being edited was put back');
  assert.equal(button(el, 'Save').disabled, false);
});

test('a server that cannot be read says so', async () => {
  const el = await openSection({
    getAudioFetches: async () => {
      throw new Error('Admin API GET /audio-fetches: 500');
    },
  });

  assert.ok(text(el).includes('Unable to read the audio fetches.'));
});

test('counts and sizes read the way the table shows them', () => {
  assert.equal(formatCount(1862), '1,862');
  assert.equal(formatCount(undefined), '0');

  assert.equal(formatSize(0), '0 KB');
  assert.equal(formatSize(25), '1 KB');
  assert.equal(formatSize(48 * 1024), '48 KB');
  assert.equal(formatSize(61 * 1048576), '61 MB');
  assert.equal(formatSize(1.5 * 1073741824), '1.5 GB');

  assert.equal(limitIsValid(0), true);
  assert.equal(limitIsValid(1000000), true);
  assert.equal(limitIsValid(1000001), false);
  assert.equal(limitIsValid(-1), false);
  assert.equal(limitIsValid(1.5), false);
  assert.equal(limitIsValid(undefined), false);
});
