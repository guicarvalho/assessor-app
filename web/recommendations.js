const el = (id) => document.getElementById(id);
const icons = () => { if (window.lucide) lucide.createIcons(); };

const ASSET_CLASSES = [
  { value: 'ações', label: 'Ações' },
  { value: 'FIIs', label: 'FIIs' },
  { value: 'ETFs', label: 'ETFs' },
  { value: 'ETFs internacionais', label: 'ETFs internacionais' },
  { value: 'CDBs', label: 'CDBs' },
  { value: 'títulos públicos', label: 'Títulos públicos' },
  { value: 'fundos', label: 'Fundos' },
  { value: 'stocks', label: 'Stocks' },
  { value: 'REITs', label: 'REITs' },
  { value: 'bonds', label: 'Bonds' },
  { value: 'outros', label: 'Outros' },
];

const STATUS_LABELS = {
  pending: 'Pendente',
  executed: 'Executada',
  discarded: 'Descartada',
};

const OPERATION_LABELS = {
  buy: 'Comprar',
  sell: 'Vender',
};

const ROLE_LABELS = {
  owner: 'Proprietário',
  manager: 'Gestor',
};

const PRIVACY_KEY = 'assessor-privacy';
const THEME_KEY = 'assessor-theme';
const MASK = 'R$ ••••';

let privacyOn = false;
try { privacyOn = localStorage.getItem(PRIVACY_KEY) === '1'; } catch {}

let currentUser = null;
let currentFilter = '';
let lastRecommendations = [];
let loadSeq = 0;
let isSubmitting = false;

function makeEl(tag, className, text) {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text !== undefined && text !== null) node.textContent = String(text);
  return node;
}

function makeIcon(name) {
  const icon = document.createElement('i');
  icon.setAttribute('data-lucide', name);
  return icon;
}

function todayISO() {
  const now = new Date();
  const y = now.getFullYear();
  const m = String(now.getMonth() + 1).padStart(2, '0');
  const d = String(now.getDate()).padStart(2, '0');
  return `${y}-${m}-${d}`;
}

function formatDateBR(isoDate) {
  const parts = String(isoDate || '').split('-');
  if (parts.length !== 3) return String(isoDate || '');
  return `${parts[2]}/${parts[1]}/${parts[0]}`;
}

function formatBRL(value) {
  if (privacyOn) return MASK;
  const num = Number(value);
  if (!Number.isFinite(num)) return String(value ?? '');
  return num.toLocaleString('pt-BR', { style: 'currency', currency: 'BRL' });
}

function categoryLabel(value) {
  const key = String(value || '').trim().toLocaleLowerCase('pt-BR');
  const found = ASSET_CLASSES.find((c) => c.value.toLocaleLowerCase('pt-BR') === key);
  return found ? found.label : String(value || 'Outros');
}

function categoryKey(value) {
  return ({
    'ações': 'equities',
    'fiis': 'fiis',
    'etfs': 'etfs',
    'etfs internacionais': 'intl-etfs',
    'cdbs': 'cdbs',
    'títulos públicos': 'bonds',
    'fundos': 'funds',
    'stocks': 'stocks',
    'reits': 'reits',
    'bonds': 'us-bonds',
    'outros': 'other',
  }[String(value || '').trim().toLocaleLowerCase('pt-BR')] || 'other');
}

function parseBRLToCanonical(raw) {
  let s = String(raw ?? '').trim().replace(/^R\$\s*/i, '').replace(/\s+/g, '');
  if (!s || s.startsWith('-')) return null;

  if (s.includes(',') && s.includes('.')) {
    if (s.lastIndexOf(',') > s.lastIndexOf('.')) {
      if (!/^\d{1,3}(\.\d{3})*,\d{1,2}$/.test(s)) return null;
      s = s.replace(/\./g, '').replace(',', '.');
    } else {
      if (!/^\d{1,3}(,\d{3})*\.\d{1,2}$/.test(s)) return null;
      s = s.replace(/,/g, '');
    }
  } else if (s.includes(',')) {
    if (!/^\d+,\d{1,2}$/.test(s)) return null;
    s = s.replace(',', '.');
  } else if (s.includes('.')) {
    if (/^\d{1,3}(\.\d{3})+$/.test(s)) {
      s = s.replace(/\./g, '');
    } else if (!/^\d+\.\d{1,2}$/.test(s)) {
      return null;
    }
  } else if (!/^\d+$/.test(s)) {
    return null;
  }

  const [intPartRaw, fracPartRaw = ''] = s.split('.');
  const intPart = intPartRaw.replace(/^0+/, '') || '0';
  const fracPart = fracPartRaw.padEnd(2, '0');
  if (intPart === '0' && fracPart === '00') return null;
  if (intPart.length > 16) return null;
  return `${intPart}.${fracPart}`;
}

async function request(url, options) {
  const res = await fetch(url, options);
  if (res.status === 401) {
    window.location.href = '/login';
    throw new Error('Sessão expirada.');
  }
  if (res.status === 204) return {};
  const text = await res.text();
  let data = {};
  try {
    data = text ? JSON.parse(text) : {};
  } catch {
    if (!res.ok) throw new Error(text || 'Não foi possível concluir a operação.');
    throw new Error('Resposta inválida do servidor.');
  }
  if (!res.ok) throw new Error(data.error || data.message || 'Não foi possível concluir a operação.');
  return data;
}

function showMessage(text, isError = false) {
  const node = el('message');
  if (!node) return;
  node.textContent = '';
  if (isError) {
    const p = makeEl('p', 'alert', text);
    p.setAttribute('role', 'alert');
    node.appendChild(p);
  } else {
    const p = makeEl('p', 'toast-success');
    p.setAttribute('role', 'status');
    p.appendChild(makeIcon('circle-check'));
    p.appendChild(document.createTextNode(text));
    node.appendChild(p);
    icons();
    window.setTimeout(() => {
      if (node.textContent.includes(text)) node.textContent = '';
    }, 4500);
  }
}

function clearMessage() {
  const node = el('message');
  if (node) node.textContent = '';
}

async function loadSession() {
  const data = await request('/api/auth/me');
  currentUser = data.user || null;
  if (!currentUser) return;
  const roleNode = el('user-role');
  if (roleNode) {
    roleNode.textContent = ROLE_LABELS[currentUser.role] || 'Gestor';
    roleNode.title = `${currentUser.name} (${currentUser.email})`;
  }
  const navUsers = el('nav-users');
  if (navUsers) navUsers.hidden = currentUser.role !== 'owner';
}

function syncItemRowState(row) {
  const opSelect = row.querySelector('select[data-field="operation"]');
  const targetSelect = row.querySelector('select[data-field="target_type"]');
  const amountWrap = row.querySelector('[data-field-wrap="amount"]');
  const amountInput = row.querySelector('input[data-field="amount_brl"]');
  const totalOption = targetSelect.querySelector('option[value="total"]');

  const isBuy = opSelect.value === 'buy';
  if (totalOption) totalOption.disabled = isBuy;
  if (isBuy && targetSelect.value === 'total') {
    targetSelect.value = 'amount';
  }
  const isTotal = targetSelect.value === 'total';
  amountWrap.hidden = isTotal;
  amountInput.required = !isTotal;
  if (isTotal) amountInput.value = '';
}

function addItemRow(defaults = {}) {
  const container = el('rec-items-container');
  if (!container) return;

  const row = makeEl('div', 'rec-item-row');

  const opLabel = makeEl('label', 'rec-field', 'Operação');
  const opSelect = makeEl('select');
  opSelect.dataset.field = 'operation';
  for (const [val, text] of [['buy', 'Comprar'], ['sell', 'Vender']]) {
    const opt = makeEl('option', '', text);
    opt.value = val;
    if ((defaults.operation || 'buy') === val) opt.selected = true;
    opSelect.appendChild(opt);
  }
  opLabel.appendChild(opSelect);

  const classLabel = makeEl('label', 'rec-field', 'Classe');
  const classSelect = makeEl('select');
  classSelect.dataset.field = 'asset_class';
  for (const cls of ASSET_CLASSES) {
    const opt = makeEl('option', '', cls.label);
    opt.value = cls.value;
    if ((defaults.asset_class || 'FIIs') === cls.value) opt.selected = true;
    classSelect.appendChild(opt);
  }
  classLabel.appendChild(classSelect);

  const assetLabel = makeEl('label', 'rec-field', 'Ativo / Ticker');
  const assetInput = makeEl('input');
  assetInput.type = 'text';
  assetInput.dataset.field = 'asset';
  assetInput.placeholder = 'Ex.: IMBB11';
  assetInput.required = true;
  if (defaults.asset) assetInput.value = defaults.asset;
  assetLabel.appendChild(assetInput);

  const targetLabel = makeEl('label', 'rec-field', 'Alvo');
  const targetSelect = makeEl('select');
  targetSelect.dataset.field = 'target_type';
  for (const [val, text] of [['amount', 'Valor (R$)'], ['total', 'Total']]) {
    const opt = makeEl('option', '', text);
    opt.value = val;
    if ((defaults.target_type || 'amount') === val) opt.selected = true;
    targetSelect.appendChild(opt);
  }
  targetLabel.appendChild(targetSelect);

  const amountLabel = makeEl('label', 'rec-field', 'Valor (R$)');
  amountLabel.dataset.fieldWrap = 'amount';
  const amountInput = makeEl('input');
  amountInput.type = 'text';
  amountInput.inputMode = 'decimal';
  amountInput.dataset.field = 'amount_brl';
  amountInput.placeholder = '18.500,00';
  if (defaults.amount_brl) amountInput.value = defaults.amount_brl;
  amountLabel.appendChild(amountInput);

  const removeWrap = makeEl('div', 'rec-item-remove');
  const removeBtn = makeEl('button', 'secondary icon-button');
  removeBtn.type = 'button';
  removeBtn.setAttribute('aria-label', 'Remover item');
  removeBtn.dataset.action = 'remove-item';
  removeBtn.appendChild(makeIcon('trash-2'));
  removeWrap.appendChild(removeBtn);

  row.append(opLabel, classLabel, assetLabel, targetLabel, amountLabel, removeWrap);

  opSelect.addEventListener('change', () => syncItemRowState(row));
  targetSelect.addEventListener('change', () => syncItemRowState(row));
  removeBtn.addEventListener('click', () => {
    row.remove();
  });

  syncItemRowState(row);
  container.appendChild(row);
  icons();
}

function resetForm() {
  const form = el('create-rec-form');
  if (form) form.reset();
  const dateInput = el('rec-date');
  if (dateInput) dateInput.value = todayISO();
  const container = el('rec-items-container');
  if (container) {
    container.textContent = '';
    addItemRow();
  }
}

function collectAndValidatePayload() {
  const dateVal = (el('rec-date')?.value || '').trim();
  if (!/^\d{4}-\d{2}-\d{2}$/.test(dateVal)) {
    throw new Error('Informe uma data da recomendação válida.');
  }
  const notes = (el('rec-notes')?.value || '').trim();
  const rows = [...document.querySelectorAll('#rec-items-container .rec-item-row')];
  if (rows.length === 0) {
    throw new Error('Adicione ao menos um item à recomendação.');
  }

  const items = rows.map((row, idx) => {
    const n = idx + 1;
    const operation = row.querySelector('select[data-field="operation"]').value;
    const asset_class = row.querySelector('select[data-field="asset_class"]').value;
    const asset = row.querySelector('input[data-field="asset"]').value.trim();
    const target_type = row.querySelector('select[data-field="target_type"]').value;
    const rawAmount = row.querySelector('input[data-field="amount_brl"]').value;

    if (!asset) {
      throw new Error(`Item ${n}: informe o ativo/ticker.`);
    }
    if (operation === 'buy' && target_type === 'total') {
      throw new Error(`Item ${n}: compras exigem um valor em reais.`);
    }
    if (target_type === 'total') {
      return { operation, asset_class, asset, target_type, amount_brl: null };
    }
    const parsed = parseBRLToCanonical(rawAmount);
    if (!parsed) {
      throw new Error(`Item ${n}: informe um valor em reais maior que zero (ex.: 18.500,00).`);
    }
    return { operation, asset_class, asset, target_type: 'amount', amount_brl: parsed };
  });

  return {
    recommended_date: dateVal,
    notes,
    items,
  };
}

function renderRecommendations(list) {
  lastRecommendations = Array.isArray(list) ? list : [];
  const container = el('recs-list');
  if (!container) return;
  container.textContent = '';

  if (!lastRecommendations.length) {
    const emptyMsg = currentFilter
      ? `Nenhuma recomendação com status "${STATUS_LABELS[currentFilter] || currentFilter}".`
      : 'Nenhuma recomendação cadastrada.';
    container.appendChild(makeEl('p', 'rec-empty', emptyMsg));
    return;
  }

  for (const rec of lastRecommendations) {
    const card = makeEl('article', `rec-card status-${rec.status}`);
    card.dataset.recId = rec.id;

    const head = makeEl('div', 'rec-card-head');
    const meta = makeEl('div', 'rec-card-meta');
    meta.appendChild(makeEl('strong', 'rec-card-date', formatDateBR(rec.recommended_date)));
    const author = rec.created_by_name ? `por ${rec.created_by_name}` : '';
    if (author) meta.appendChild(makeEl('span', 'rec-card-author', author));

    const badge = makeEl('span', `rec-status-badge status-${rec.status}`, STATUS_LABELS[rec.status] || rec.status);
    head.append(meta, badge);
    card.appendChild(head);

    if (rec.notes) {
      card.appendChild(makeEl('p', 'rec-card-notes', rec.notes));
    }

    const itemsList = makeEl('ul', 'rec-card-items');
    for (const item of (rec.items || [])) {
      const li = makeEl('li', 'rec-card-item');
      const left = makeEl('div', 'rec-item-main');
      const opBadge = makeEl('span', `rec-op-badge op-${item.operation}`, OPERATION_LABELS[item.operation] || item.operation);
      const ticker = makeEl('strong', 'rec-item-asset', item.asset);
      const clsBadge = makeEl('span', `asset-class category-${categoryKey(item.asset_class)}`, categoryLabel(item.asset_class));
      left.append(opBadge, ticker, clsBadge);

      const targetText = item.target_type === 'total' ? 'Total' : formatBRL(item.amount_brl);
      const target = makeEl('strong', `rec-item-target${item.target_type === 'total' ? ' is-total' : ''}`, targetText);
      li.append(left, target);
      itemsList.appendChild(li);
    }
    card.appendChild(itemsList);

    const actions = makeEl('div', 'rec-card-actions');
    const statusLabel = makeEl('label', 'rec-inline-status');
    statusLabel.appendChild(makeEl('span', 'sr-only', 'Alterar status'));
    const statusSelect = makeEl('select');
    statusSelect.setAttribute('aria-label', `Status da recomendação de ${formatDateBR(rec.recommended_date)}`);
    for (const [val, label] of [['pending', 'Pendente'], ['executed', 'Executada'], ['discarded', 'Descartada']]) {
      const opt = makeEl('option', '', label);
      opt.value = val;
      if (rec.status === val) opt.selected = true;
      statusSelect.appendChild(opt);
    }
    statusSelect.addEventListener('change', async () => {
      const nextStatus = statusSelect.value;
      clearMessage();
      statusSelect.disabled = true;
      try {
        await request(`/api/recommendations/${encodeURIComponent(rec.id)}`, {
          method: 'PATCH',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ status: nextStatus }),
        });
        rec.status = nextStatus;
        showMessage(`Status atualizado para ${STATUS_LABELS[nextStatus] || nextStatus}.`);
        await loadRecommendations();
      } catch (e) {
        statusSelect.value = rec.status;
        showMessage(e.message, true);
      } finally {
        statusSelect.disabled = false;
      }
    });
    statusLabel.appendChild(statusSelect);

    const deleteBtn = makeEl('button', 'danger rec-delete-btn');
    deleteBtn.type = 'button';
    deleteBtn.appendChild(makeIcon('trash-2'));
    deleteBtn.appendChild(document.createTextNode('Excluir'));
    deleteBtn.addEventListener('click', async () => {
      if (!window.confirm(`Excluir a recomendação de ${formatDateBR(rec.recommended_date)}? Esta ação não pode ser desfeita.`)) {
        return;
      }
      clearMessage();
      deleteBtn.disabled = true;
      try {
        await request(`/api/recommendations/${encodeURIComponent(rec.id)}`, { method: 'DELETE' });
        showMessage('Recomendação excluída.');
        await loadRecommendations();
      } catch (e) {
        showMessage(e.message, true);
      } finally {
        deleteBtn.disabled = false;
      }
    });

    actions.append(statusLabel, deleteBtn);
    card.appendChild(actions);
    container.appendChild(card);
  }
  icons();
}

async function loadRecommendations() {
  const seq = ++loadSeq;
  const container = el('recs-list');
  const qs = currentFilter ? `?status=${encodeURIComponent(currentFilter)}` : '';
  try {
    const data = await request(`/api/recommendations${qs}`);
    if (seq !== loadSeq) return;
    renderRecommendations(data.recommendations || []);
  } catch (e) {
    if (seq !== loadSeq) return;
    if (container) {
      container.textContent = '';
      const p = makeEl('p', 'alert', e.message);
      p.setAttribute('role', 'alert');
      container.appendChild(p);
    }
  }
}

el('add-item-btn')?.addEventListener('click', () => addItemRow());

el('create-rec-form')?.addEventListener('submit', async (event) => {
  event.preventDefault();
  if (isSubmitting) return;
  clearMessage();
  let payload;
  try {
    payload = collectAndValidatePayload();
  } catch (e) {
    showMessage(e.message, true);
    return;
  }

  isSubmitting = true;
  const submitBtn = event.currentTarget.querySelector('button[type="submit"]');
  if (submitBtn) submitBtn.disabled = true;
  try {
    await request('/api/recommendations', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });
    resetForm();
    showMessage('Recomendação cadastrada com status Pendente.');
    await loadRecommendations();
  } catch (e) {
    showMessage(e.message, true);
  } finally {
    isSubmitting = false;
    if (submitBtn) submitBtn.disabled = false;
  }
});

el('status-filters')?.addEventListener('click', (event) => {
  const btn = event.target.closest('button[data-status]');
  if (!btn) return;
  currentFilter = btn.dataset.status || '';
  for (const chip of el('status-filters').querySelectorAll('button[data-status]')) {
    const active = chip === btn;
    chip.classList.toggle('active', active);
    chip.setAttribute('aria-pressed', String(active));
  }
  loadRecommendations();
});

el('refresh-recs')?.addEventListener('click', loadRecommendations);

el('logout-btn')?.addEventListener('click', async () => {
  try {
    await fetch('/api/auth/logout', { method: 'POST' });
  } finally {
    window.location.href = '/login';
  }
});

const themeButton = el('theme-toggle');
const systemDarkQuery = window.matchMedia('(prefers-color-scheme: dark)');
function getSavedTheme() {
  try {
    const saved = localStorage.getItem(THEME_KEY);
    return saved === 'dark' || saved === 'light' ? saved : null;
  } catch {
    return null;
  }
}
function saveTheme(theme) {
  try { localStorage.setItem(THEME_KEY, theme); } catch {}
}
function updateThemeControl() {
  const dark = document.documentElement.dataset.theme === 'dark';
  const meta = document.querySelector('meta[name="theme-color"]');
  if (meta) meta.setAttribute('content', dark ? '#151813' : '#f6f7f4');
  if (!themeButton) return;
  themeButton.setAttribute('aria-pressed', String(dark));
  themeButton.textContent = '';
  themeButton.appendChild(makeIcon(dark ? 'sun' : 'moon'));
  themeButton.appendChild(makeEl('span', '', dark ? 'Modo claro' : 'Modo noturno'));
  icons();
}
function applyTheme(dark) {
  document.documentElement.dataset.theme = dark ? 'dark' : 'light';
  updateThemeControl();
}
const savedTheme = getSavedTheme();
applyTheme(savedTheme ? savedTheme === 'dark' : systemDarkQuery.matches);
systemDarkQuery.addEventListener?.('change', (e) => { if (!getSavedTheme()) applyTheme(e.matches); });
themeButton?.addEventListener('click', () => {
  const nextDark = document.documentElement.dataset.theme !== 'dark';
  saveTheme(nextDark ? 'dark' : 'light');
  applyTheme(nextDark);
});

const privacyButton = el('privacy-toggle');
function updatePrivacyControl() {
  if (!privacyButton) return;
  privacyButton.setAttribute('aria-pressed', String(privacyOn));
  privacyButton.setAttribute('aria-label', 'Modo privacidade');
  privacyButton.textContent = '';
  privacyButton.appendChild(makeIcon(privacyOn ? 'eye-off' : 'eye'));
  privacyButton.appendChild(makeEl('span', '', privacyOn ? 'Privacidade ativa' : 'Modo privacidade'));
  icons();
}
privacyButton?.addEventListener('click', () => {
  privacyOn = !privacyOn;
  try {
    if (privacyOn) localStorage.setItem(PRIVACY_KEY, '1');
    else localStorage.removeItem(PRIVACY_KEY);
  } catch {}
  updatePrivacyControl();
  renderRecommendations(lastRecommendations);
});
updatePrivacyControl();

resetForm();
loadSession().then(loadRecommendations).catch((e) => {
  if (e?.message === 'Sessão expirada.') return;
  const msg = e?.message || 'Não foi possível carregar a sessão.';
  showMessage(msg, true);
  const container = el('recs-list');
  if (container) {
    container.textContent = '';
    const p = makeEl('p', 'alert', msg);
    p.setAttribute('role', 'alert');
    container.appendChild(p);
  }
});
