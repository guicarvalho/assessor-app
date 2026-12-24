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
function centsOf(row) {
  const match = /^(-?)(\d+)(?:\.(\d{1,2}))?$/.exec(String(row.operation_value));
  if (!match) throw new Error('Valor de provento inválido.');
  return (BigInt(match[2]) * 100n + BigInt((match[3] || '').padEnd(2, '0'))) * (match[1] ? -1n : 1n);
}

function totalsBy(rows, key) {
  const totals = new Map();
  for (const row of rows) {
    const label = key(row);
    totals.set(label, (totals.get(label) || 0n) + centsOf(row));
  }
  return totals;
}
function monthlyTotals(rows) {
  const totals = totalsBy(rows, row => row.movement_date.slice(0, 7));
  return [...totals].sort(([a], [b]) => a.localeCompare(b));
}
function incomeSummary(rows) {
  const amounts = totalsBy(rows, row => row.movement_type);
  const byType = TYPES.filter(type => amounts.has(type)).map(type => [type, amounts.get(type)])
    .sort((a, b) => a[1] === b[1] ? 0 : a[1] > b[1] ? -1 : 1);
  const total = byType.reduce((acc, [, value]) => acc + value, 0n);
  return { total, byType };
}
if (typeof module !== 'undefined') module.exports = { filterIncome, monthlyTotals, formatCents, incomeSummary };
if (typeof document !== 'undefined') {
  const el = id => document.getElementById(id);
  const fmt = new Intl.NumberFormat('pt-BR', { style: 'currency', currency: 'BRL' });
  let rows = [], chart, sequence = 0, privacy = false, state = 'loading', selectedMonth = '', page = 1, lastPageCount = 1;
  let appliedType = '';
  try { privacy = localStorage.getItem('assessor-privacy') === '1'; } catch {}
  const money = value => privacy ? 'R$ ••••' : fmt.format(Number(value));
  const showCents = value => privacy ? 'R$ ••••' : formatCents(value);
  const monthName = new Intl.DateTimeFormat('pt-BR', {month:'long', year:'numeric', timeZone:'UTC'});
  const toMonth = month => {
    const label = monthName.format(new Date(month + '-01T12:00:00Z'));
    return label.charAt(0).toUpperCase() + label.slice(1);
  };

  function renderSummary(filtered, totals) {
    const { total, byType } = incomeSummary(filtered);
    el('income-total').textContent = showCents(total);
    el('income-count').textContent = filtered.length + (filtered.length === 1 ? ' pagamento' : ' pagamentos');
    const first = totals[0][0];
    const last = totals[totals.length - 1][0];
    el('income-period').textContent = selectedMonth ? toMonth(selectedMonth)
      : first === last ? toMonth(first) : toMonth(first) + ' – ' + toMonth(last);
    const split = el('income-split');
    const bar = el('income-bar');
    split.replaceChildren();
    bar.replaceChildren();
    bar.hidden = privacy || total <= 0n || byType.some(([, amount]) => amount < 0n);
    for (const [type, amount] of byType) {
      const index = TYPES.indexOf(type);
      const line = document.createElement('div');
      line.className = 'distribution-row type-' + index;
      const label = document.createElement('span');
      label.textContent = ['Dividendos', 'JCP', 'Rendimentos'][index];
      label.title = type;
      const value = document.createElement('strong');
      value.textContent = showCents(amount);
      line.append(label, value);
      split.append(line);
      if (!bar.hidden) {
        const segment = document.createElement('span');
        segment.className = 'type-' + index;
        segment.style.flexGrow = String(Number(amount) / Number(total));
        bar.append(segment);
      }
    }
    const picker = el('income-month');
    picker.replaceChildren();
    for (const [month] of [[''], ...totals]) {
      const option = document.createElement('option');
      option.value = month;
      option.textContent = month ? toMonth(month) : 'Todos os meses';
      picker.append(option);
    }
    picker.value = selectedMonth;
    el('monthly').hidden = privacy || (totals.length <= 1 && !selectedMonth);
    el('income-chart').hidden = privacy || typeof Chart === 'undefined';
  }

  function render() {
    if (state !== 'ready') return;
    const selected = filterIncome(rows, appliedType);
    const totals = monthlyTotals(selected);
    el('income-rows').replaceChildren();
    if (chart) { chart.destroy(); chart = null; }
    el('income-results').hidden = !selected.length;
    el('income-status').textContent = selected.length ? '' : 'Nenhum provento encontrado para os filtros selecionados.';
    const filtered = selected.filter(row => !selectedMonth || row.movement_date.slice(0, 7) === selectedMonth);
    if (selected.length) renderSummary(filtered, totals);
    const pageCount = Math.max(1, Math.ceil(filtered.length / 10));
    lastPageCount = pageCount;
    page = Math.min(page, pageCount);
    const startIdx = filtered.length ? (page - 1) * 10 + 1 : 0;
    const endIdx = Math.min(page * 10, filtered.length);
    el('income-pagination').hidden = pageCount <= 1;
    el('income-first').disabled = page === 1;
    el('income-prev').disabled = page === 1;
    el('income-next').disabled = page === pageCount;
    el('income-last').disabled = page === pageCount;
    el('income-page').textContent = `${startIdx}–${endIdx} de ${filtered.length}`;
    const pagesWrap = el('income-pages');
    if (pagesWrap) {
      pagesWrap.replaceChildren();
      const firstPage = Math.max(1, Math.min(page - 1, pageCount - 2));
      const lastPage = Math.min(pageCount, firstPage + 2);
      for (let p = firstPage; p <= lastPage; p++) {
        const btn = document.createElement('button');
        btn.type = 'button';
        btn.textContent = String(p);
        btn.setAttribute('aria-label', `Página ${p}`);
        if (p === page) {
          btn.className = 'sel';
          btn.setAttribute('aria-current', 'page');
        }
        btn.addEventListener('click', () => { if (page !== p) { page = p; render(); } });
        pagesWrap.append(btn);
      }
    }
    for (const row of filtered.slice((page - 1) * 10, page * 10)) {
      const tr = document.createElement('tr');
      const date = row.movement_date.split('-').reverse().join('/');
      const event = row.movement_type === TYPES[1] ? 'JCP' : row.movement_type;
      for (const value of [date, row.ticker || row.product, event, showCents(centsOf(row))]) {
        const td = document.createElement('td');
        td.textContent = value || '—';
        tr.append(td);
      }

      if (row.institution) {
        const bank = document.createElement('small');
        bank.textContent = row.institution;
        tr.children[3].append(bank);
      }
      el('income-rows').append(tr);
    }
    if (selected.length && typeof Chart !== 'undefined') {
      const dark = document.documentElement.dataset.theme === 'dark';
      const text = dark ? '#b4bbae' : '#60675c';
      const accent = dark ? '#b8fa37' : '#4b9200';
      chart = new Chart(el('income-chart'), {
        type: 'bar',
        data: {
          labels: totals.map(([month]) => month.slice(5) + '/' + month.slice(0, 4)),
          datasets: [{
            label: 'Proventos',
            data: totals.map(([, cents]) => Number(cents) / 100),
            maxBarThickness: 48,
            backgroundColor: totals.map(([month]) => selectedMonth && month !== selectedMonth ? text : accent)
          }]
        },
        options: {
          responsive: true,
          maintainAspectRatio: false,
          animation: false,
          onClick: (_event, elements) => {
            if (!elements.length) return;
            const month = totals[elements[0].index][0];
            selectedMonth = selectedMonth === month ? '' : month;
            page = 1;
            queueMicrotask(render);
          },
          plugins: {
            legend: {display:false},
            tooltip: {callbacks:{ label: ctx => showCents(totals[ctx.dataIndex][1]) }}
          },
          scales: {
            x: {ticks:{color:text,maxRotation:0,maxTicksLimit:6}, grid:{display:false}},
            y: {ticks:{color:text,maxTicksLimit:5,callback:value=>money(value)}}
          }
        }
      });
    } else if (selected.length && !privacy) {
      el('income-status').textContent = 'Gráfico indisponível. Consulte os valores no histórico.';
    }
  }
  async function load() {
    const seq = ++sequence;
    const type = el('type').value;
    el('income-results').hidden = true;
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
      appliedType = type;
      rows = Array.isArray(data.movements) ? data.movements : []; state = 'ready'; render();
    } catch (error) { if (seq === sequence) { state = 'error'; el('income-status').textContent = error.message; } }
    finally { if (seq === sequence) el('income-loading').hidden = true; }
  }
  el('monthly').addEventListener('toggle', () => {
    if (el('monthly').open) chart?.resize();
  });
  el('income-month').addEventListener('change', e => {
    selectedMonth = e.target.value;
    page = 1;
    render();
  });
  el('income-first').addEventListener('click', () => { if (page > 1) { page = 1; render(); } });
  el('income-prev').addEventListener('click', () => { if (page > 1) { page--; render(); } });
  el('income-next').addEventListener('click', () => { if (page < lastPageCount) { page++; render(); } });
  el('income-last').addEventListener('click', () => { if (page < lastPageCount) { page = lastPageCount; render(); } });
  el('income-filters').addEventListener('submit', e => { e.preventDefault(); selectedMonth = ''; page = 1; load(); });
  window.assessorFilters?.(el('income-filters'), el('from'), el('to'), el('asset'));
  const privacyButton = el('privacy-toggle');
  function privacyControl() { privacyButton.setAttribute('aria-pressed', String(privacy)); }
  privacyButton.addEventListener('click', () => { privacy = !privacy; try { if (privacy) localStorage.setItem('assessor-privacy', '1'); else localStorage.removeItem('assessor-privacy'); } catch {} privacyControl(); render(); });
  privacyControl();
  const themeButton = el('theme-toggle');
  function themeControl() { const dark = document.documentElement.dataset.theme === 'dark'; const meta = document.querySelector?.('meta[name="theme-color"]'); if (meta) meta.setAttribute('content', dark ? '#151813' : '#f6f7f4'); themeButton.setAttribute('aria-pressed', String(dark)); }
  themeButton.addEventListener('click', () => { const dark = document.documentElement.dataset.theme !== 'dark'; document.documentElement.dataset.theme = dark ? 'dark' : 'light'; try { localStorage.setItem('assessor-theme', dark ? 'dark' : 'light'); } catch {} themeControl(); render(); });
  themeControl();
  el('logout-btn').addEventListener('click', async () => { window.assessorSession?.clear(); try { await fetch('/api/auth/logout', { method: 'POST' }); } finally { location.href = '/login'; } });
  fetch('/api/auth/me').then(r => r.json()).then(data => window.assessorSession?.set(data.user || null)).catch(() => {});
  if (window.lucide) lucide.createIcons();
  load();
}
