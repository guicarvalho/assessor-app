'use strict';

const TYPES = ['Dividendo', 'Juros Sobre Capital Próprio', 'Rendimento'];
function filterIncome(rows, type) {
  return rows.filter(row => TYPES.includes(row.movement_type) && (!type || row.movement_type === type));
}
function formatCents(cents) {
  const sign = cents < 0n ? '-' : '';
  const absolute = cents < 0n ? -cents : cents;
  return `${sign}R$ ${(absolute / 100n).toLocaleString('pt-BR')},${String(absolute % 100n).padStart(2, '0')}`;
}
function monthlyTotals(rows) {
  const totals = new Map();
  for (const row of rows) {
    const month = row.movement_date.slice(0, 7);
    const match = /^(-?)(\d+)(?:\.(\d{1,2}))?$/.exec(String(row.operation_value));
    if (!match) throw new Error('Valor de provento inválido.');
    const cents = (BigInt(match[2]) * 100n + BigInt((match[3] || '').padEnd(2, '0'))) * (match[1] ? -1n : 1n);
    totals.set(month, (totals.get(month) || 0n) + cents);
  }
  return [...totals].sort(([a], [b]) => a.localeCompare(b));
}
if (typeof module !== 'undefined') module.exports = { filterIncome, monthlyTotals, formatCents };
if (typeof document !== 'undefined') {
  const el = id => document.getElementById(id);
  const fmt = new Intl.NumberFormat('pt-BR', { style: 'currency', currency: 'BRL' });
  let rows = [], chart, sequence = 0, privacy = false, state = 'loading', selectedMonth = '', page = 1;
  try { privacy = localStorage.getItem('assessor-privacy') === '1'; } catch {}
  const money = value => privacy ? 'R$ ••••' : fmt.format(Number(value));
  function render() {
    if (state !== 'ready') return;
    const selected = filterIncome(rows, el('type').value);
    const totals = monthlyTotals(selected);
    el('income-rows').replaceChildren();
    if (chart) { chart.destroy(); chart = null; }
    el('income-results').hidden = !selected.length;
    el('income-status').textContent = selected.length ? '' : 'Nenhum provento encontrado para os filtros selecionados.';
    const filtered = selected.filter(row => !selectedMonth || row.movement_date.slice(0, 7) === selectedMonth);
    const pageCount = Math.max(1, Math.ceil(filtered.length / 10));
    page = Math.min(page, pageCount);
    el('income-pagination').hidden = pageCount <= 1;
    el('income-prev').disabled = page === 1;
    el('income-next').disabled = page === pageCount;
    el('income-page').textContent = `Página ${page} de ${pageCount}`;
    for (const row of filtered.slice((page - 1) * 10, page * 10)) {
      const tr = document.createElement('tr');
      for (const value of [row.movement_date.split('-').reverse().join('/'), row.ticker || row.product, row.movement_type, (privacy ? 'R$ ••••' : formatCents(monthlyTotals([{ ...row, movement_date: '2000-01-01' }])[0][1]))]) {
        const td = document.createElement('td'); td.textContent = value || '—'; tr.append(td);
      }
      el('income-rows').append(tr);
    }
    if (selected.length && typeof Chart !== 'undefined') {
      chart = new Chart(el('income-chart'), { type: 'bar', data: { labels: totals.map(([month]) => month.slice(5) + '/' + month.slice(0, 4)), datasets: [{ label: 'Proventos', data: totals.map(([, cents]) => Number(cents) / 100), backgroundColor: totals.map(([month]) => selectedMonth && month !== selectedMonth ? '#c5d4bf' : '#779d6a') }] }, options: { responsive: true, maintainAspectRatio: false, onClick: (_event, elements) => { if (!elements.length) return; const month = totals[elements[0].index][0]; selectedMonth = selectedMonth === month ? '' : month; page = 1; queueMicrotask(render); }, plugins: { tooltip: { callbacks: { label: context => privacy ? 'R$ ••••' : formatCents(totals[context.dataIndex][1]) } } }, scales: { y: { ticks: { callback: value => money(value) } } } } });
    } else if (selected.length) { el('income-status').textContent = 'Não foi possível carregar o gráfico; o histórico está disponível abaixo.'; }
  }
  async function load() {
    const seq = ++sequence;
    el('income-loading').hidden = true;
    const from = el('from').value, to = el('to').value;
    if (from && to && from > to) { state = 'error'; el('income-results').hidden = true; el('income-status').textContent = 'A data inicial não pode ser maior que a data final.'; return; }
    const params = new URLSearchParams({ type: 'income' });
    if (from) params.set('from', from); if (to) params.set('to', to); if (el('asset').value.trim()) params.set('asset', el('asset').value.trim());
    state = 'loading';
    el('income-loading').hidden = false;
    el('income-status').textContent = 'Carregando proventos…'; el('income-results').hidden = true;
    try {
      const res = await fetch('/api/movements?' + params);
      if (res.status === 401) { location.href = '/login'; return; }
      if (!res.ok) throw new Error('Não foi possível carregar os proventos. Tente novamente.');
      const data = await res.json(); if (seq !== sequence) return;
      rows = Array.isArray(data.movements) ? data.movements : []; state = 'ready'; render();
    } catch (error) { if (seq === sequence) { state = 'error'; el('income-status').textContent = error.message; } }
    finally { if (seq === sequence) el('income-loading').hidden = true; }
  }
  el('income-prev').addEventListener('click', () => { if (page > 1) { page--; render(); } });
  el('income-next').addEventListener('click', () => { page++; render(); });
  el('income-filters').addEventListener('submit', e => { e.preventDefault(); selectedMonth = ''; page = 1; load(); });
  el('clear').addEventListener('click', () => { el('income-filters').reset(); selectedMonth = ''; page = 1; load(); });
  const privacyButton = el('privacy-toggle');
  function privacyControl() { privacyButton.setAttribute('aria-pressed', String(privacy)); privacyButton.setAttribute('aria-label', 'Modo privacidade'); privacyButton.innerHTML = `<i data-lucide="${privacy ? 'eye-off' : 'eye'}"></i><span>${privacy ? 'Privacidade ativa' : 'Modo privacidade'}</span>`; if (window.lucide) lucide.createIcons(); }
  privacyButton.addEventListener('click', () => { privacy = !privacy; try { if (privacy) localStorage.setItem('assessor-privacy', '1'); else localStorage.removeItem('assessor-privacy'); } catch {} privacyControl(); render(); });
  privacyControl();
  const themeButton = el('theme-toggle');
  function themeControl() { const dark = document.documentElement.dataset.theme === 'dark'; themeButton.setAttribute('aria-pressed', String(dark)); themeButton.innerHTML = `<i data-lucide="${dark ? 'sun' : 'moon'}"></i><span>${dark ? 'Modo claro' : 'Modo noturno'}</span>`; if (window.lucide) lucide.createIcons(); }
  themeButton.addEventListener('click', () => { const dark = document.documentElement.dataset.theme !== 'dark'; document.documentElement.dataset.theme = dark ? 'dark' : 'light'; try { localStorage.setItem('assessor-theme', dark ? 'dark' : 'light'); } catch {} themeControl(); });
  themeControl();
  el('logout-btn').addEventListener('click', async () => { try { await fetch('/api/auth/logout', { method: 'POST' }); } finally { location.href = '/login'; } });
  fetch('/api/auth/me').then(r => r.json()).then(data => { if (data.user) { el('user-role').textContent = data.user.role === 'owner' ? 'Proprietário' : 'Gestor'; el('nav-users').hidden = data.user.role !== 'owner'; } }).catch(() => {});
  if (window.lucide) lucide.createIcons();
  load();
}
