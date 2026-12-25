const { test } = require('node:test');
const assert = require('node:assert/strict');
const { filterIncome, monthlyTotals, formatCents } = require('./income.js');
const rows = [
  { movement_date: '2026-02-01', movement_type: 'Dividendo', operation_value: '0.10' },
  { movement_date: '2026-01-01', movement_type: 'Rendimento', operation_value: '0.20' },
  { movement_date: '2026-02-02', movement_type: 'Juros Sobre Capital Próprio', operation_value: '0.20' },
];
test('soma centavos sem erro binário e ordena meses', () => {
  assert.deepEqual(monthlyTotals(rows), [['2026-01', 20n], ['2026-02', 30n]]);
});
test('filtra subtipos e trata resultado vazio', () => {
  for (const row of rows) assert.deepEqual(filterIncome(rows, row.movement_type), [row]);
  assert.deepEqual(filterIncome(rows, 'inexistente'), []);
});

test('formata exatamente o limite numeric(18,2) e totais superiores', () => {
  assert.equal(formatCents(999999999999999999n), 'R$ 9.999.999.999.999.999,99');
  assert.equal(formatCents(1999999999999999998n), 'R$ 19.999.999.999.999.999,98');
});

test('estados, texto externo e privacidade preservam tabela e gráfico', async () => {
  const vm = require('node:vm');
  const fs = require('node:fs');
  class Element {
    constructor() { this.style = {}; this.value = ''; this.hidden = false; this.textContent = ''; this.children = []; this.events = {}; }
    addEventListener(name, fn) { this.events[name] = fn; }
    setAttribute(name, value) { this[name] = value; }
    append(...children) { this.children.push(...children); }
    replaceChildren() { this.children = []; }
    querySelector() { return this.span ||= new Element(); }
    reset() { for (const id of ['from', 'to', 'asset', 'type']) nodes[id].value = ''; }
  }
  const ids = ['from','to','asset','type','income-month','income-month-chip','income-month-chip-label','income-monthly-meta','income-monthly-avg','monthly-toggle-label','income-count','income-period','income-total','income-bar','income-split','monthly','income-rows','income-results','income-status','income-chart','income-loading','income-pagination','income-first','income-prev','income-pages','income-next','income-last','income-page','income-filters','clear','privacy-toggle','theme-toggle','logout-btn','user-role','nav-users'];
  const nodes = Object.fromEntries(ids.map(id => [id, new Element()]));
  let resolveFetch;
  const requests = [];
  const pending = new Promise(resolve => { resolveFetch = resolve; });
  let chart;
  class Chart { constructor(canvas, options) { chart = options; } destroy() {} }
  const document = { getElementById: id => nodes[id], createElement: () => new Element(), documentElement: { dataset: {} } };
  const fetch = url => { requests.push(url); return url.startsWith('/api/auth/me') ? Promise.resolve({ json: async () => ({}) }) : pending; };
  const timers = [];
  const context = { document, window: {}, localStorage: { getItem: () => null, setItem() {}, removeItem() {} }, fetch, Chart, URLSearchParams, Intl, BigInt, queueMicrotask, setTimeout: fn => { timers.push(fn); return timers.length; }, clearTimeout: id => { timers[id - 1] = null; }, location: {} };
  vm.runInNewContext(fs.readFileSync(require.resolve('./income.js'), 'utf8'), context);
  nodes['privacy-toggle'].events.click();
  // Loading só é exibido após o atraso de 150ms.
  for (const fn of timers) fn?.();
  assert.equal(nodes['income-status'].textContent, 'Carregando proventos…');
  assert.equal(nodes['income-loading'].hidden, false);
  resolveFetch({ ok: true, json: async () => ({ movements: [{ movement_date: '2026-02-01', movement_type: 'Dividendo', ticker: '<img>', operation_value: '9999999999999999.99' }, { movement_date: '2026-03-05', movement_type: 'Dividendo', ticker: 'VALE3', operation_value: '12.00' }] }) });
  await new Promise(resolve => setImmediate(resolve));
  assert.equal(nodes['income-loading'].hidden, true);
  assert.equal(nodes['income-rows'].children[0].children[1].textContent, '<img>');
  assert.equal(nodes['income-total'].textContent, 'R$ ••••');
  assert.equal(nodes['income-bar'].hidden, true);
  assert.equal(nodes['income-rows'].children[0].children[3].textContent, 'R$ ••••');
  assert.equal(chart.options.plugins.tooltip.callbacks.label({ dataIndex: 0, dataset: chart.data.datasets[0] }), 'Dividendos: R$ ••••');
  assert.equal(chart.options.plugins.tooltip.callbacks.footer([{ dataIndex: 0 }]), 'Total: R$ ••••');
  nodes['privacy-toggle'].events.click();
  assert.equal(chart.options.plugins.tooltip.callbacks.label({ dataIndex: 0, dataset: chart.data.datasets[0] }), 'Dividendos: R$ 9.999.999.999.999.999,99');
  assert.equal(chart.options.plugins.tooltip.callbacks.footer([{ dataIndex: 0 }]), 'Total: R$ 9.999.999.999.999.999,99');
  nodes.from.value = '2026-02-01'; nodes.to.value = '2026-02-28'; nodes.asset.value = 'PETR4'; nodes.type.value = 'Dividendo';
  nodes['income-filters'].events.submit({ preventDefault() {} });
  await new Promise(resolve => setImmediate(resolve));
  const query = new URLSearchParams(requests.at(-1).split('?')[1]);
  assert.deepEqual(Object.fromEntries(query), { type: 'income', from: '2026-02-01', to: '2026-02-28', asset: 'PETR4' });
  assert.equal(nodes['income-rows'].children.length, 2);
  assert.equal(chart.data.datasets[0].data[0], 10000000000000000);
  chart.options.onClick(null, [{ index: 0 }]);
  await new Promise(resolve => setImmediate(resolve));
  assert.equal(nodes['income-rows'].children[0].children[1].textContent, '<img>');
  assert.equal(nodes['income-total'].textContent, formatCents(999999999999999999n));
  assert.equal(nodes['income-rows'].children.length, 1);
  chart.options.onClick(null, [{ index: 0 }]);
  await new Promise(resolve => setImmediate(resolve));
  assert.equal(nodes['income-rows'].children.length, 2);
  chart.options.onClick(null, [{ index: 1 }]);
  await new Promise(resolve => setImmediate(resolve));
  assert.equal(nodes['income-rows'].children[0].children[1].textContent, 'VALE3');
  nodes['privacy-toggle'].events.click();
  assert.equal(nodes['income-rows'].children.length, 1);
  assert.equal(nodes['income-rows'].children[0].children[3].textContent, 'R$ ••••');
  nodes.type.value = 'Rendimento';
  nodes['income-filters'].events.submit({ preventDefault() {} });
  await new Promise(resolve => setImmediate(resolve));
  assert.match(nodes['income-status'].textContent, /Nenhum provento/);
  assert.equal(nodes['income-results'].hidden, true);
  nodes.from.value = '2026-02-02'; nodes.to.value = '2026-01-01';
  nodes['income-filters'].events.submit({ preventDefault() {} });
  const message = nodes['income-status'].textContent;
  nodes['privacy-toggle'].events.click();
  assert.equal(nodes['income-status'].textContent, message);
  assert.equal(nodes['income-results'].hidden, true);
});

test('pagina dez registros e volta à primeira página ao selecionar um mês', async () => {
  const vm = require('node:vm');
  const fs = require('node:fs');
  class Element {
    constructor() { this.style = {}; this.value = ''; this.children = []; this.events = {}; }
    addEventListener(name, fn) { this.events[name] = fn; }
    setAttribute() {}
    append(...children) { this.children.push(...children); }
    replaceChildren() { this.children = []; }
    querySelector() { return new Element(); }
  }
  const ids = ['from','to','asset','type','income-month','income-month-chip','income-month-chip-label','income-monthly-meta','income-monthly-avg','monthly-toggle-label','income-count','income-period','income-total','income-bar','income-split','monthly','income-rows','income-results','income-status','income-chart','income-loading','income-pagination','income-first','income-prev','income-pages','income-next','income-last','income-page','income-filters','clear','privacy-toggle','theme-toggle','logout-btn','user-role','nav-users'];
  const nodes = Object.fromEntries(ids.map(id => [id, new Element()]));
  const movements = Array.from({length: 21}, (_, i) => ({ movement_date: i < 15 ? '2026-01-01' : '2026-02-01', movement_type: 'Dividendo', ticker: `A${i}`, operation_value: '1.00' }));
  let chart;
  class Chart { constructor(canvas, options) { chart = options; } destroy() {} }
  const document = { getElementById: id => nodes[id], createElement: () => new Element(), documentElement: {dataset:{}} };
  const fetch = url => Promise.resolve({ok: true, json: async () => url.startsWith('/api/auth/me') ? {} : {movements}});
  vm.runInNewContext(fs.readFileSync(require.resolve('./income.js'), 'utf8'), {document, window:{}, localStorage:{getItem:()=>null}, fetch, Chart, URLSearchParams, Intl, BigInt, queueMicrotask, setTimeout:()=>1, clearTimeout(){}, location:{}});
  await new Promise(resolve => setImmediate(resolve));
  assert.equal(nodes['income-rows'].children.length, 10);
  assert.equal(nodes['income-page'].textContent, '1–10 de 21');
  assert.equal(nodes['income-first'].disabled, true);
  assert.equal(nodes['income-prev'].disabled, true);
  assert.equal(nodes['income-pages'].children.length, 3);
  assert.equal(nodes['income-pages'].children[0].className, 'sel');
  assert.equal(chart.data.datasets[0].data[0], 15);
  nodes['income-next'].events.click();
  assert.equal(nodes['income-page'].textContent, '11–20 de 21');
  assert.equal(nodes['income-rows'].children[0].children[1].textContent, 'A10');
  assert.equal(nodes['income-pages'].children[1].className, 'sel');
  nodes['income-last'].events.click();
  assert.equal(nodes['income-page'].textContent, '21–21 de 21');
  assert.equal(nodes['income-rows'].children.length, 1);
  assert.equal(nodes['income-next'].disabled, true);
  assert.equal(nodes['income-last'].disabled, true);
  chart.options.onClick(null, [{index: 0}]);
  await new Promise(resolve => setImmediate(resolve));
  assert.equal(nodes['income-page'].textContent, '1–10 de 15');
  assert.equal(nodes['income-rows'].children.length, 10);
  assert.equal(nodes['income-pages'].children.length, 2);
  nodes['income-next'].events.click();
  assert.equal(nodes['income-page'].textContent, '11–15 de 15');
  assert.equal(nodes['income-rows'].children.length, 5);
  assert.equal(nodes['income-total'].textContent, formatCents(1500n));
  nodes['income-first'].events.click();
  assert.equal(nodes['income-page'].textContent, '1–10 de 15');
});
