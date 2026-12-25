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
let itemSeq = 0;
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
  const statusNode = el('message-status');
  const alertNode = el('message-alert');
  clearMessage();
  if (isError) {
    if (!alertNode) return;
    alertNode.appendChild(makeEl('p', 'alert', text));
  } else {
    if (!statusNode) return;
    const p = makeEl('p', 'toast-success');
    p.appendChild(makeIcon('circle-check'));
    p.appendChild(document.createTextNode(text));
    statusNode.appendChild(p);
    icons();
    window.setTimeout(() => {
      if (statusNode.textContent.includes(text)) statusNode.textContent = '';
    }, 4500);
  }
}

function clearMessage() {
  const statusNode = el('message-status');
  const alertNode = el('message-alert');
  if (statusNode) statusNode.textContent = '';
  if (alertNode) alertNode.textContent = '';
}

function setFieldError(input, errorText) {
  if (!input) return;
  input.setAttribute('aria-invalid', 'true');
  const errId = input.dataset.errorId;
  const errNode = errId ? el(errId) : null;
  if (errNode) {
    errNode.textContent = errorText;
    errNode.hidden = false;
    input.setAttribute('aria-describedby', errId);
  }
}

function clearFieldError(input) {
  if (!input) return;
  input.removeAttribute('aria-invalid');
  const errId = input.dataset.errorId;
  const errNode = errId ? el(errId) : null;
  if (errNode) {
    errNode.textContent = '';
    errNode.hidden = true;
  }
  if (errId && input.getAttribute('aria-describedby') === errId) {
    input.removeAttribute('aria-describedby');
  }
}

function clearAllFormErrors() {
  const form = el('create-rec-form');
  if (!form) return;
  for (const ctrl of form.querySelectorAll('[aria-invalid="true"]')) {
    clearFieldError(ctrl);
  }
}

function renumberItemLegends() {
  const rows = document.querySelectorAll('#rec-items-container fieldset.rec-item-row');
  rows.forEach((row, idx) => {
    const legend = row.querySelector('legend');
    if (legend) legend.textContent = `Ativo ${idx + 1}`;
    const remove = row.querySelector('[data-action="remove-item"]');
    remove.hidden = rows.length === 1;
    remove.setAttribute('aria-label', `Remover ativo ${idx + 1}`);
  });
}

function confirmDelete(dateText) {
  const dialog = el('confirm-delete-dialog');
  if (!dialog || typeof dialog.showModal !== 'function') {
    return Promise.resolve(window.confirm(`Excluir a recomendação de ${dateText}? Esta ação não pode ser desfeita.`));
  }
  const textNode = el('confirm-delete-text');
  if (textNode) {
    textNode.textContent = `Excluir a recomendação de ${dateText}? Esta ação não pode ser desfeita.`;
  }
  dialog.returnValue = '';
  return new Promise((resolve) => {
    const onClose = () => {
      const confirmed = dialog.returnValue === 'delete';
      dialog.returnValue = '';
      resolve(confirmed);
    };
    dialog.addEventListener('close', onClose, { once: true });
    dialog.showModal();
  });
}

async function loadSession() {
  const data = await request('/api/auth/me');
  currentUser = data.user || null;
  window.assessorSession?.set(currentUser);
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
  targetSelect.parentElement.hidden = isBuy;
  const isTotal = targetSelect.value === 'total';
  amountWrap.hidden = isTotal;
  amountInput.required = !isTotal;
  if (isTotal) {
    amountInput.value = '';
    clearFieldError(amountInput);
  }
}

function addItemRow(defaults = {}) {
  const container = el('rec-items-container');
  if (!container) return;

  const uid = ++itemSeq;
  const row = makeEl('fieldset', 'rec-item-row');
  row.appendChild(makeEl('legend', 'sr-only', `Item ${uid}`));

  const opWrap = makeEl('div', 'rec-field-wrap');
  const opId = `item-${uid}-operation`;
  const opLabel = makeEl('label', 'rec-field', 'Operação');
  opLabel.setAttribute('for', opId);
  const opSelect = makeEl('select');
  opSelect.id = opId;
  opSelect.name = `items[${uid}][operation]`;
  opSelect.dataset.field = 'operation';
  for (const [val, text] of [['buy', 'Comprar'], ['sell', 'Vender']]) {
    const opt = makeEl('option', '', text);
    opt.value = val;
    if ((defaults.operation || 'buy') === val) opt.selected = true;
    opSelect.appendChild(opt);
  }
  opWrap.append(opLabel, opSelect);

  const classWrap = makeEl('div', 'rec-field-wrap');
  const classId = `item-${uid}-asset-class`;
  const classLabel = makeEl('label', 'rec-field', 'Classe');
  classLabel.setAttribute('for', classId);
  const classSelect = makeEl('select');
  classSelect.id = classId;
  classSelect.name = `items[${uid}][asset_class]`;
  classSelect.dataset.field = 'asset_class';
  for (const cls of ASSET_CLASSES) {
    const opt = makeEl('option', '', cls.label);
    opt.value = cls.value;
    if ((defaults.asset_class || 'ações') === cls.value) opt.selected = true;
    classSelect.appendChild(opt);
  }
  classWrap.append(classLabel, classSelect);

  const assetWrap = makeEl('div', 'rec-field-wrap');
  const assetId = `item-${uid}-asset`;
  const assetErrId = `item-${uid}-asset-error`;
  const assetLabel = makeEl('label', 'rec-field', 'Ativo ');
  assetLabel.setAttribute('for', assetId);
  const assetReq = makeEl('span', 'req-mark', '*');
  assetReq.setAttribute('aria-hidden', 'true');
  assetLabel.appendChild(assetReq);
  const assetInput = makeEl('input');
  assetInput.id = assetId;
  assetInput.name = `items[${uid}][asset]`;
  assetInput.type = 'text';
  assetInput.dataset.field = 'asset';
  assetInput.dataset.errorId = assetErrId;
  assetInput.required = true;
  assetInput.setAttribute('autocorrect', 'off');
  assetInput.setAttribute('autocapitalize', 'characters');
  assetInput.setAttribute('spellcheck', 'false');
  if (defaults.asset) assetInput.value = defaults.asset;
  const assetErr = makeEl('span', 'field-error');
  assetErr.id = assetErrId;
  assetErr.hidden = true;
  assetWrap.append(assetLabel, assetInput, assetErr);

  const targetWrap = makeEl('div', 'rec-field-wrap');
  const targetId = `item-${uid}-target-type`;
  const targetLabel = makeEl('label', 'rec-field', 'Alvo');
  targetLabel.setAttribute('for', targetId);
  const targetSelect = makeEl('select');
  targetSelect.id = targetId;
  targetSelect.name = `items[${uid}][target_type]`;
  targetSelect.dataset.field = 'target_type';
  for (const [val, text] of [['amount', 'Valor (R$)'], ['total', 'Total']]) {
    const opt = makeEl('option', '', text);
    opt.value = val;
    if ((defaults.target_type || 'amount') === val) opt.selected = true;
    targetSelect.appendChild(opt);
  }
  targetWrap.append(targetLabel, targetSelect);

  const amountWrap = makeEl('div', 'rec-field-wrap');
  amountWrap.dataset.fieldWrap = 'amount';
  const amountId = `item-${uid}-amount`;
  const amountErrId = `item-${uid}-amount-error`;
  const amountLabel = makeEl('label', 'rec-field', 'Valor (R$) ');
  amountLabel.setAttribute('for', amountId);
  const amountReq = makeEl('span', 'req-mark', '*');
  amountReq.setAttribute('aria-hidden', 'true');
  amountLabel.appendChild(amountReq);
  const amountInput = makeEl('input');
  amountInput.id = amountId;
  amountInput.name = `items[${uid}][amount_brl]`;
  amountInput.type = 'text';
  amountInput.inputMode = 'decimal';
  amountInput.dataset.field = 'amount_brl';
  amountInput.dataset.errorId = amountErrId;
  if (defaults.amount_brl) amountInput.value = defaults.amount_brl;
  const amountErr = makeEl('span', 'field-error');
  amountErr.id = amountErrId;
  amountErr.hidden = true;
  amountWrap.append(amountLabel, amountInput, amountErr);

  const removeWrap = makeEl('div', 'rec-item-remove');
  const removeBtn = makeEl('button', 'secondary icon-button');
  removeBtn.type = 'button';
  removeBtn.setAttribute('aria-label', 'Remover item');
  removeBtn.dataset.action = 'remove-item';
  removeBtn.appendChild(makeIcon('trash-2'));
  removeWrap.appendChild(removeBtn);

  row.append(assetWrap, opWrap, classWrap, targetWrap, amountWrap, removeWrap);

  opSelect.addEventListener('change', () => {
    clearFieldError(targetSelect);
    syncItemRowState(row);
  });
  targetSelect.addEventListener('change', () => {
    clearFieldError(targetSelect);
    syncItemRowState(row);
  });
  assetInput.addEventListener('input', () => clearFieldError(assetInput));
  amountInput.addEventListener('input', () => clearFieldError(amountInput));
  removeBtn.addEventListener('click', () => {
    row.remove();
    renumberItemLegends();
  });

  syncItemRowState(row);
  container.appendChild(row);
  renumberItemLegends();
  icons();
}

function resetForm() {
  clearAllFormErrors();
  const form = el('create-rec-form');
  if (form) form.reset();
  const dateInput = el('rec-date');
  if (dateInput) {
    dateInput.value = todayISO();
    dateInput.nextElementSibling.textContent = formatDateBR(dateInput.value);
    dateInput.dataset.errorId = 'rec-date-error';
  }
  const container = el('rec-items-container');
  if (container) {
    container.textContent = '';
    addItemRow();
  }
}

function collectAndValidatePayload() {
  clearAllFormErrors();
  let firstInvalid = null;
  let firstErrorMessage = null;

  const markInvalid = (input, fieldMsg, summaryMsg) => {
    setFieldError(input, fieldMsg);
    if (!firstInvalid) {
      firstInvalid = input;
      firstErrorMessage = summaryMsg || fieldMsg;
    }
  };

  const dateInput = el('rec-date');
  if (dateInput) dateInput.dataset.errorId = 'rec-date-error';
  const dateVal = (dateInput?.value || '').trim();
  if (!/^\d{4}-\d{2}-\d{2}$/.test(dateVal)) {
    markInvalid(dateInput, 'Informe uma data válida.', 'Informe uma data da recomendação válida.');
  }
  const notes = (el('rec-notes')?.value || '').trim();
  const rows = [...document.querySelectorAll('#rec-items-container .rec-item-row')];
  if (rows.length === 0) {
    el('add-item-btn')?.focus();
    throw new Error('Adicione ao menos um item à recomendação.');
  }

  const items = rows.map((row, idx) => {
    const n = idx + 1;
    const operation = row.querySelector('select[data-field="operation"]').value;
    const asset_class = row.querySelector('select[data-field="asset_class"]').value;
    const assetInput = row.querySelector('input[data-field="asset"]');
    const asset = assetInput.value.trim();
    const targetSelect = row.querySelector('select[data-field="target_type"]');
    const target_type = targetSelect.value;
    const amountInput = row.querySelector('input[data-field="amount_brl"]');
    const rawAmount = amountInput.value;

    if (!asset) {
      markInvalid(assetInput, 'Informe o ativo/ticker.', `Item ${n}: informe o ativo/ticker.`);
    }
    if (operation === 'buy' && target_type === 'total') {
      markInvalid(targetSelect, 'Compras exigem um valor em reais.', `Item ${n}: compras exigem um valor em reais.`);
    }
    if (target_type === 'total') {
      return { operation, asset_class, asset, target_type, amount_brl: null };
    }
    const parsed = parseBRLToCanonical(rawAmount);
    if (!parsed) {
      markInvalid(
        amountInput,
        'Informe um valor > 0 (ex.: 18.500,00).',
        `Item ${n}: informe um valor em reais maior que zero (ex.: 18.500,00).`
      );
    }
    return { operation, asset_class, asset, target_type: 'amount', amount_brl: parsed };
  });

  if (firstInvalid) {
    firstInvalid.focus();
    throw new Error(firstErrorMessage);
  }

  return {
    recommended_date: dateVal,
    notes,
    items,
  };
}

function renderKPIs(list) {
  const kpiWrap = el('rec-kpis');
  if (!kpiWrap) return;
  kpiWrap.textContent = '';

  const counts = { pending: 0, executed: 0, discarded: 0 };
  const totals = { pending: 0, executed: 0, discarded: 0 };
  for (const rec of list) {
    const st = rec.status;
    if (!(st in counts)) continue;
    counts[st] += 1;
    for (const item of (rec.items || [])) {
      const amt = Number(item.amount_brl);
      if (Number.isFinite(amt)) totals[st] += amt;
    }
  }

  const specs = [
    { key: 'pending', label: 'Pendentes', short: 'Pendentes' },
    { key: 'executed', label: 'Executadas', short: 'Executadas' },
    { key: 'discarded', label: 'Descartadas', short: 'Descart.' },
  ];

  for (const spec of specs) {
    const card = makeEl('div', `rec-kpi status-${spec.key}`);
    const top = makeEl('div', 'rec-kpi-top');
    const lbl = makeEl('span', 'rec-kpi-label');
    if (spec.short && spec.short !== spec.label) {
      lbl.append(makeEl('span', 'label-desktop', spec.label), makeEl('span', 'label-mobile', spec.short));
    } else {
      lbl.textContent = spec.label;
    }
    const count = makeEl('span', `rec-kpi-count status-${spec.key}`, counts[spec.key]);
    top.append(lbl, count);
    const val = makeEl('strong', 'rec-kpi-val', formatBRL(totals[spec.key]));
    card.append(top, val);
    kpiWrap.appendChild(card);
  }
}

function renderRecommendations(list) {
  lastRecommendations = Array.isArray(list) ? list : [];
  renderKPIs(lastRecommendations);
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

    const items = rec.items || [];
    const primaryItem = items[0] || null;
    const isMulti = items.length > 1;
    const date = new Date(rec.recommended_date + 'T12:00:00Z');
    const shortDate = date.toLocaleDateString('pt-BR', {
      day: '2-digit', month: 'short', year: 'numeric', timeZone: 'UTC'
    }).replace(/\./g, '');

    const totalAmount = items.reduce((acc, item) => {
      const n = Number(item.amount_brl);
      return Number.isFinite(n) ? acc + n : acc;
    }, 0);
    const hasOnlyTotal = primaryItem && primaryItem.target_type === 'total' && !isMulti;
    const opType = primaryItem?.operation === 'sell' ? 'sell' : 'buy';
    const opLabel = isMulti
      ? `${items.length} ativos`
      : (OPERATION_LABELS[primaryItem?.operation] || primaryItem?.operation || 'Comprar');

    const mainRow = makeEl('div', 'rec-main');
    const left = makeEl('div', 'rec-left');
    const opBadge = makeEl('span', `rec-op-icon ${isMulti ? 'multi' : opType}`);
    opBadge.setAttribute('aria-hidden', 'true');
    opBadge.appendChild(makeIcon(isMulti ? 'layers' : (opType === 'sell' ? 'arrow-down-right' : 'arrow-up-right')));

    const info = makeEl('div', 'rec-info');
    const titleRow = makeEl('div', 'rec-title-row');
    const headline = isMulti
      ? items.map(it => it.asset).slice(0, 2).join(' · ') + (items.length > 2 ? ` +${items.length - 2}` : '')
      : (primaryItem?.asset || formatDateBR(rec.recommended_date));
    titleRow.appendChild(makeEl('h3', 'rec-item-asset', headline));
    titleRow.appendChild(makeEl('span', `rec-op-tag ${isMulti ? 'multi' : opType}`, opLabel));

    const metaParts = [];
    if (!isMulti && primaryItem?.asset_class) metaParts.push(categoryLabel(primaryItem.asset_class));
    metaParts.push(shortDate);
    const metaText = makeEl('div', 'rec-card-meta');
    const timeEl = makeEl('time', 'rec-card-date', metaParts.join(' · '));
    timeEl.dateTime = rec.recommended_date;
    metaText.appendChild(timeEl);
    info.append(titleRow, metaText);
    left.append(opBadge, info);

    const right = makeEl('div', 'rec-right');
    const amountEl = makeEl('strong', 'rec-amount', hasOnlyTotal ? 'Total' : formatBRL(totalAmount));
    const badge = makeEl('span', `rec-status-badge status-${rec.status}`, STATUS_LABELS[rec.status] || rec.status);
    right.append(amountEl, badge);
    mainRow.append(left, right);
    card.appendChild(mainRow);

    const details = makeEl('details', 'rec-details');
    const summary = makeEl('summary', '');
    summary.append(document.createTextNode('Observação e situação '));
    const chev = makeIcon('chevron-down');
    chev.className = 'accordion-chevron';
    chev.setAttribute('aria-hidden', 'true');
    summary.appendChild(chev);
    details.appendChild(summary);

    const detailBox = makeEl('div', 'rec-detail-box');
    const notesWrap = makeEl('div', 'rec-detail-notes');
    const noteLabel = makeEl('small', 'rec-detail-label', 'Observação');
    const noteText = makeEl('p', 'rec-card-notes', rec.notes || 'Nenhuma observação informada.');
    notesWrap.append(noteLabel, noteText);
    if (rec.created_by_name) {
      notesWrap.appendChild(makeEl('p', 'rec-card-author', `Criada por ${rec.created_by_name}`));
    }
    if (isMulti) {
      const itemsList = makeEl('ul', 'rec-card-items');
      for (const item of items) {
        const li = makeEl('li', 'rec-card-item');
        const itemOp = OPERATION_LABELS[item.operation] || item.operation;
        const targetText = item.target_type === 'total' ? 'Total' : formatBRL(item.amount_brl);
        const clsBadge = makeEl('span', `asset-class category-${categoryKey(item.asset_class)}`, categoryLabel(item.asset_class));
        const itemLeft = makeEl('span', 'rec-subitem-left');
        itemLeft.append(makeEl('strong', '', item.asset), clsBadge);
        li.append(itemLeft, makeEl('strong', 'rec-operation', `${itemOp} · ${targetText}`));
        itemsList.appendChild(li);
      }
      notesWrap.appendChild(itemsList);
    }

    const actions = makeEl('div', 'rec-card-actions');
    const statusLabel = makeEl('label', 'rec-inline-status', 'Situação');
    const statusSelect = makeEl('select');
    statusSelect.setAttribute('aria-label', `Situação da recomendação de ${formatDateBR(rec.recommended_date)}`);
    for (const [val, label] of Object.entries(STATUS_LABELS)) {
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
    deleteBtn.appendChild(makeEl('span', 'sr-only', ` recomendação de ${formatDateBR(rec.recommended_date)}`));
    deleteBtn.addEventListener('click', async () => {
      const confirmed = await confirmDelete(formatDateBR(rec.recommended_date));
      if (!confirmed) return;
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
    detailBox.append(notesWrap, actions);
    details.appendChild(detailBox);
    card.appendChild(details);
    container.appendChild(card);
  }
  icons();
}

async function loadRecommendations() {
  const seq = ++loadSeq;
  const container = el('recs-list');
  const qs = currentFilter ? `?status=${encodeURIComponent(currentFilter)}` : '';
  const loadingTimer = window.setTimeout(() => {
    if (seq === loadSeq) container?.setAttribute('aria-busy', 'true');
  }, 150);
  try {
    const data = await request(`/api/recommendations${qs}`);
    if (seq !== loadSeq) return;
    window.clearTimeout(loadingTimer);
    renderRecommendations(data.recommendations || []);
  } catch (e) {
    if (seq !== loadSeq) return;
    window.clearTimeout(loadingTimer);
    if (container) {
      container.textContent = '';
      const p = makeEl('p', 'alert', e.message);
      p.setAttribute('role', 'alert');
      container.appendChild(p);
    }
  } finally {
    window.clearTimeout(loadingTimer);
    if (seq === loadSeq) container?.removeAttribute('aria-busy');
  }
}

el('add-item-btn')?.addEventListener('click', () => {
  addItemRow();
  el('rec-items-container').lastElementChild.querySelector('input[data-field="asset"]').focus();
});
el('rec-date').addEventListener('input', event => {
  const input = event.currentTarget;
  input.nextElementSibling.textContent = formatDateBR(input.value);
  clearFieldError(input);
});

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
    currentFilter = '';
    el('status-filters').value = '';
    resetForm();
    history.replaceState(null, '', location.pathname);
    showRecommendationView();
    showMessage('Recomendação cadastrada com status Pendente.');
    await loadRecommendations();
  } catch (e) {
    showMessage(e.message, true);
  } finally {
    isSubmitting = false;
    if (submitBtn) submitBtn.disabled = false;
  }
});

function showRecommendationView() {
  const creating = location.hash === '#novo';
  clearMessage();
  el('list-actions').hidden = creating;
  el('list-view').hidden = creating;
  el('create-view').hidden = !creating;
  const title = document.querySelector('main h1');
  title.textContent = creating ? 'Nova recomendação' : 'Recomendações';
  title.tabIndex = -1;
  if (location.hash) title.focus({ preventScroll: true });
  window.scrollTo(0, 0);
}

window.addEventListener('hashchange', showRecommendationView);
el('status-filters').addEventListener('change', event => {
  currentFilter = event.target.value;
  loadRecommendations();
});


el('logout-btn')?.addEventListener('click', async () => {
  window.assessorSession?.clear();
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
showRecommendationView();
loadSession().catch((e) => {
  if (e?.message === 'Sessão expirada.') return;
  showMessage(e?.message || 'Não foi possível carregar a sessão.', true);
});
loadRecommendations().catch((e) => {
  if (e?.message === 'Sessão expirada.') return;
  const msg = e?.message || 'Não foi possível carregar as recomendações.';
  showMessage(msg, true);
  const container = el('recs-list');
  if (container) {
    container.removeAttribute('aria-busy');
    container.textContent = '';
    const p = makeEl('p', 'alert', msg);
    p.setAttribute('role', 'alert');
    container.appendChild(p);
  }
});
