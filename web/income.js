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
    el('income-period').textContent = selectedMonth ? `${toMonth(selectedMonth)} · filtrado no gráfico`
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
      const right = document.createElement('div');
      right.className = 'distribution-values';
      const value = document.createElement('strong');
      value.textContent = showCents(amount);
      const pct = document.createElement('small');
      pct.className = 'distribution-pct';
      pct.textContent = privacy || total <= 0n ? '' : `${Math.round((Number(amount) / Number(total)) * 100)}%`;
      right.append(value, pct);
      line.append(label, right);
      split.append(line);
      if (!bar.hidden) {
        const segment = document.createElement('span');
        segment.className = 'type-' + index;
        segment.style.flexGrow = String(Number(amount) / Number(total));
        bar.append(segment);
      }
    }
    const meta = el('income-monthly-meta');
    const avgTag = el('income-monthly-avg');
    const chip = el('income-month-chip');
    const chipLabel = el('income-month-chip-label');
    const monthCount = totals.length || 1;
    const periodSum = totals.reduce((acc, [, v]) => acc + v, 0n);
    const avgCents = periodSum / BigInt(monthCount);
    if (meta) {
      meta.textContent = privacy
        ? ''
        : `Média: ${showCents(avgCents)}/mês · ${totals.length} ${totals.length === 1 ? 'mês' : 'meses'}`;
    }
    if (avgTag) {
      avgTag.hidden = privacy || totals.length <= 1;
      const span = avgTag.querySelector?.('span');
      if (span) span.textContent = `Média (${showCents(avgCents)})`;
    }
    if (chip && chipLabel) {
      chip.hidden = !selectedMonth;
      if (selectedMonth) chipLabel.textContent = toMonth(selectedMonth);
    }
    el('monthly').hidden = privacy || (totals.length <= 1 && !selectedMonth);
    el('income-chart').hidden = privacy || typeof Chart === 'undefined';
  }

  function hexToRgba(hex, alpha) {
    const clean = hex.replace('#', '');
    const n = parseInt(clean, 16);
    return `rgba(${(n >> 16) & 255}, ${(n >> 8) & 255}, ${n & 255}, ${alpha})`;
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
      const typeIndex = TYPES.indexOf(row.movement_type);
      tr.setAttribute('data-type', String(typeIndex));
      const date = row.movement_date.split('-').reverse().join('/');
      const shortIncomeLabel = {
        'Dividendo': 'Dividendo',
        'Juros Sobre Capital Próprio': 'JCP',
        'Rendimento': 'Rendimento',
      };
      const event = shortIncomeLabel[row.movement_type] || row.movement_type;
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
      const css = typeof getComputedStyle === 'function' ? getComputedStyle(document.documentElement) : null;
      const tok = (name, fallback) => css?.getPropertyValue(name)?.trim() || fallback;
      const text = tok('--muted', dark ? '#b4bbae' : '#60675c');
      const grid = dark ? 'rgba(255,255,255,0.08)' : 'rgba(21,24,19,0.08)';
      const avgLineColor = dark ? 'rgba(184,250,55,0.45)' : 'rgba(75,146,0,0.45)';
      const stackGap = tok('--bg', dark ? '#151813' : '#f6f7f4');
      const typeColors = {
        0: tok('--class-acoes', dark ? '#85d630' : '#52a800'),
        2: tok('--class-fiis', dark ? '#60a5fa' : '#2563eb'),
        1: tok('--class-etfs', dark ? '#a78bfa' : '#7c3aed'),
      };
      const byMonthAndType = new Map();
      for (const row of selected) {
        const month = row.movement_date.slice(0, 7);
        if (!byMonthAndType.has(month)) byMonthAndType.set(month, { 0: 0n, 1: 0n, 2: 0n });
        const bucket = byMonthAndType.get(month);
        bucket[TYPES.indexOf(row.movement_type)] += centsOf(row);
      }
      const order = [0, 2, 1];
      const names = { 0: 'Dividendos', 2: 'Rendimentos', 1: 'JCP' };
      const datasets = order.map(idx => ({
        label: names[idx],
        data: totals.map(([month]) => Number(byMonthAndType.get(month)?.[idx] || 0n) / 100),
        cents: totals.map(([month]) => byMonthAndType.get(month)?.[idx] || 0n),
        maxBarThickness: 42,
        borderColor: stackGap,
        borderWidth: 1.5,
        borderRadius: 5,
        backgroundColor: totals.map(([month]) => {
          const base = typeColors[idx];
          return selectedMonth && month !== selectedMonth ? hexToRgba(base, 0.28) : base;
        }),
      }));
      const avgValue = totals.length
        ? Number(totals.reduce((acc, [, cents]) => acc + cents, 0n)) / 100 / totals.length
        : 0;
      const avgLinePlugin = {
        id: 'assessorAvgLine',
        afterDatasetsDraw(c) {
          if (totals.length <= 1 || avgValue <= 0) return;
          const { ctx, chartArea, scales } = c;
          if (!chartArea || !scales?.y) return;
          const y = scales.y.getPixelForValue(avgValue);
          if (y < chartArea.top || y > chartArea.bottom) return;
          ctx.save();
          ctx.setLineDash([5, 4]);
          ctx.strokeStyle = avgLineColor;
          ctx.lineWidth = 1.5;
          ctx.beginPath();
          ctx.moveTo(chartArea.left, y);
          ctx.lineTo(chartArea.right, y);
          ctx.stroke();
          ctx.restore();
        },
      };
      const shortMonth = new Intl.DateTimeFormat('pt-BR', { month: 'short', timeZone: 'UTC' });
      const sameYear = totals.length > 0 && totals.every(([month]) => month.slice(0, 4) === totals[0][0].slice(0, 4));
      chart = new Chart(el('income-chart'), {
        type: 'bar',
        plugins: [avgLinePlugin],
        data: {
          labels: totals.map(([month]) => {
            if (sameYear || totals.length <= 6) {
              const name = shortMonth.format(new Date(month + '-01T12:00:00Z')).replace('.', '');
              return name.charAt(0).toUpperCase() + name.slice(1);
            }
            return month.slice(5) + '/' + month.slice(0, 4);
          }),
          datasets,
        },
        options: {
          responsive: true,
          maintainAspectRatio: false,
          animation: false,
          interaction: { mode: 'index', intersect: false },
          onClick: (_event, elements) => {
            if (!elements.length) return;
            const month = totals[elements[0].index][0];
            selectedMonth = selectedMonth === month ? '' : month;
            page = 1;
            queueMicrotask(render);
          },
          plugins: {
            legend: { display: false },
            tooltip: {
              filter: item => item.parsed.y > 0,
              callbacks: {
                label: ctx => `${ctx.dataset.label}: ${showCents(ctx.dataset.cents[ctx.dataIndex])}`,
                footer: items => {
                  if (!items.length) return '';
                  return `Total: ${showCents(totals[items[0].dataIndex][1])}`;
                },
              },
            },
          },
          scales: {
            x: { stacked: true, ticks: { color: text, maxRotation: 0, maxTicksLimit: 6 }, grid: { display: false } },
            y: { stacked: true, ticks: { color: text, maxTicksLimit: 5, callback: value => money(value) }, grid: { color: grid } },
          },
        },
      });
    } else if (selected.length && !privacy) {
      el('income-status').textContent = 'Gráfico indisponível. Consulte os valores no histórico.';
    }
  }
  async function load() {
    const seq = ++sequence;
    const type = el('type').value;
    const from = el('from').value, to = el('to').value;
    if (from && to && from > to) {
      state = 'error';
      el('income-loading').hidden = true;
      el('income-results').hidden = true;
      el('income-status').textContent = 'A data inicial não pode ser maior que a data final.';
      return;
    }
    const params = new URLSearchParams({ type: 'income' });
    if (from) params.set('from', from); if (to) params.set('to', to); if (el('asset').value.trim()) params.set('asset', el('asset').value.trim());
    state = 'loading';
    // Só exibe loading/skeleton se a resposta demorar mais que 150ms.
    const loadingTimer = setTimeout(() => {
      if (seq !== sequence || state !== 'loading') return;
      el('income-loading').hidden = false;
      el('income-status').textContent = 'Carregando proventos…';
      el('income-results').hidden = true;
    }, 150);
    try {
      const res = await fetch('/api/movements?' + params);
      if (res.status === 401) { location.href = '/login'; return; }
      if (!res.ok) throw new Error('Não foi possível carregar os proventos. Tente novamente.');
      const data = await res.json(); if (seq !== sequence) return;
      clearTimeout(loadingTimer);
      appliedType = type;
      rows = Array.isArray(data.movements) ? data.movements : []; state = 'ready'; render();
    } catch (error) {
      clearTimeout(loadingTimer);
      if (seq === sequence) { state = 'error'; el('income-status').textContent = error.message; el('income-results').hidden = true; }
    } finally {
      clearTimeout(loadingTimer);
      if (seq === sequence) el('income-loading').hidden = true;
    }
  }
  el('monthly').addEventListener('toggle', () => {
    const label = el('monthly-toggle-label');
    if (label) label.textContent = el('monthly').open ? 'Ocultar evolução mensal' : 'Ver por mês';
    if (el('monthly').open) chart?.resize();
  });
  el('income-month-chip')?.addEventListener('click', () => {
    selectedMonth = '';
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
