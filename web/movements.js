const el = (id) => document.getElementById(id);
const icons = () => { if (window.lucide) lucide.createIcons(); };

const ROLE_LABELS = {
  owner: 'Proprietário',
  manager: 'Gestor',
};

const EVENT_LABELS = {
  buy: 'Compra',
  sell: 'Venda',
  income: 'Provento',
};

const EVENT_ORDER = ['buy', 'sell', 'income'];

const PRIVACY_KEY = 'assessor-privacy';
const THEME_KEY = 'assessor-theme';
const MASK = 'R$ ••••';

let privacyOn = false;
try { privacyOn = localStorage.getItem(PRIVACY_KEY) === '1'; } catch {}

let currentUser = null;
let lastMovements = [];
let lastIncomeTotal = '0.00';
let pendingPreview = null;
let loadSeq = 0;
let isBusyImport = false;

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

function formatQuantity(value) {
  const num = Number(value);
  if (!Number.isFinite(num)) return String(value ?? '');
  return num.toLocaleString('pt-BR', { maximumFractionDigits: 8 });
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
  if (!res.ok) {
    const err = new Error(text || 'Não foi possível concluir a operação.');
    err.status = res.status;
    throw err;
  }
    throw new Error('Resposta inválida do servidor.');
  }
  if (!res.ok) {
    const err = new Error(data.error || data.message || 'Não foi possível concluir a operação.');
    err.status = res.status;
    throw err;
  }
  return data;
}

function showMessage(text, isError = false) {
  const importSection = el('mov-import-section');
  const importMsg = el('mov-import-message');
  const statusNode = el('message-status');
  const alertNode = el('message-alert');
  clearMessage();
  if (isError) {
    const target = (importSection && !importSection.hidden && importMsg) ? importMsg : alertNode;
    if (!target) return;
    target.appendChild(makeEl('p', 'alert', text));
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
  const importMsg = el('mov-import-message');
  if (statusNode) statusNode.textContent = '';
  if (alertNode) alertNode.textContent = '';
  if (importMsg) importMsg.textContent = '';
}

function setWizardStep(step) {
  const s1 = document.querySelector('[data-mov-step-indicator="1"]');
  const s2 = document.querySelector('[data-mov-step-indicator="2"]');
  if (step === 2) {
    s1?.classList.remove('current');
    s1?.classList.add('complete');
    s2?.classList.add('current');
  } else {
    s1?.classList.add('current');
    s1?.classList.remove('complete');
    s2?.classList.remove('current');
  }
}

function showImportWizard() {
  const view = el('movements-view');
  const section = el('mov-import-section');
  const stepOne = el('mov-wizard-step-1');
  const loadingNode = el('mov-import-loading');
  if (!section) return;
  if (view) view.hidden = true;
  section.hidden = false;
  section.classList.remove('is-processing');
  if (stepOne) stepOne.hidden = false;
  if (loadingNode) loadingNode.hidden = true;
  setWizardStep(1);
  clearPreview();
  clearMessage();
  section.scrollIntoView({ behavior: 'smooth', block: 'start' });
  el('mov-file')?.focus();
}

function closeImportWizard() {
  const view = el('movements-view');
  const section = el('mov-import-section');
  const loadingNode = el('mov-import-loading');
  if (!section) return;
  if (pendingPreview?.token) {
    const token = pendingPreview.token;
    fetch(`/api/movements/import/${encodeURIComponent(token)}`, { method: 'DELETE' }).catch(() => {});
  }
  section.hidden = true;
  section.classList.remove('is-processing');
  if (view) view.hidden = false;
  if (loadingNode) loadingNode.hidden = true;
  setWizardStep(1);
  clearPreview();
  el('mov-import-form')?.reset();
  clearMessage();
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
  const isOwner = currentUser.role === 'owner';
  const navUsers = el('nav-users');
  if (navUsers) navUsers.hidden = !isOwner;
  const openImport = el('open-mov-import');
  if (openImport) openImport.hidden = !isOwner;
}

function populateTickers(tickers) {
  const datalist = el('mov-tickers');
  if (!datalist) return;
  datalist.textContent = '';
  for (const ticker of (Array.isArray(tickers) ? tickers : [])) {
    const opt = document.createElement('option');
    opt.value = ticker;
    datalist.appendChild(opt);
  }
}

function renderIncomeCard() {
  const totalNode = el('mov-income-total');
  const metaNode = el('mov-income-meta');
  if (totalNode) totalNode.textContent = formatBRL(lastIncomeTotal);
  if (metaNode) {
    const count = lastMovements.length;
    const incomeCount = lastMovements.filter((m) => m.event_type === 'income').length;
    if (count === 0) {
      metaNode.textContent = 'Nenhuma movimentação no recorte selecionado.';
    } else {
      const movLabel = count === 1 ? 'movimentação exibida' : 'movimentações exibidas';
      const incLabel = incomeCount === 1 ? 'provento' : 'proventos';
      metaNode.textContent = `${count} ${movLabel} (${incomeCount} ${incLabel} no recorte).`;
    }
  }
}

function renderMovementsTable() {
  const container = el('mov-content');
  if (!container) return;
  container.textContent = '';

  if (!lastMovements.length) {
    container.appendChild(makeEl('p', 'rec-empty', 'Nenhuma movimentação encontrada para os filtros selecionados.'));
    return;
  }

  const wrap = makeEl('div', 'table-wrap');
  const table = document.createElement('table');
  const thead = document.createElement('thead');
  const headRow = document.createElement('tr');
  for (const col of ['Data', 'Tipo', 'Ativo / Produto', 'Quantidade', 'Preço unitário', 'Valor da operação', 'Instituição']) {
    headRow.appendChild(makeEl('th', '', col));
  }
  thead.appendChild(headRow);
  table.appendChild(thead);

  const tbody = document.createElement('tbody');
  for (const m of lastMovements) {
    const tr = document.createElement('tr');

    tr.appendChild(makeEl('td', '', formatDateBR(m.movement_date)));

    const typeTd = document.createElement('td');
    const eventBadge = makeEl('span', `mov-event-badge event-${m.event_type}`, EVENT_LABELS[m.event_type] || m.event_type);
    typeTd.appendChild(eventBadge);
    if (m.movement_type) {
      typeTd.appendChild(makeEl('span', 'mov-cell-sub', m.movement_type));
    }
    tr.appendChild(typeTd);

    const productTd = document.createElement('td');
    productTd.appendChild(makeEl('strong', '', m.ticker || m.product));
    if (m.product && m.product !== m.ticker) {
      productTd.appendChild(makeEl('span', 'mov-cell-sub', m.product));
    }
    tr.appendChild(productTd);

    tr.appendChild(makeEl('td', '', formatQuantity(m.quantity)));
    tr.appendChild(makeEl('td', '', m.unit_price !== null && m.unit_price !== undefined ? formatBRL(m.unit_price) : '—'));
    tr.appendChild(makeEl('td', '', formatBRL(m.operation_value)));
    tr.appendChild(makeEl('td', '', m.institution || '—'));

    tbody.appendChild(tr);
  }
  table.appendChild(tbody);
  wrap.appendChild(table);
  container.appendChild(wrap);
}

function buildFilterQuery() {
  const from = (el('filter-from')?.value || '').trim();
  const to = (el('filter-to')?.value || '').trim();
  const type = (el('filter-type')?.value || '').trim();
  const asset = (el('filter-asset')?.value || '').trim();

  if (from && to && from > to) {
    throw new Error('A data inicial não pode ser maior que a data final.');
  }

  const params = new URLSearchParams();
  if (from) params.set('from', from);
  if (to) params.set('to', to);
  if (type) params.set('type', type);
  if (asset) params.set('asset', asset);
  const qs = params.toString();
  return qs ? `?${qs}` : '';
}

async function loadMovements() {
  const seq = ++loadSeq;
  const container = el('mov-content');
  let qs = '';
  try {
    qs = buildFilterQuery();
  } catch (e) {
    showMessage(e.message, true);
    return;
  }

  container?.setAttribute('aria-busy', 'true');
  el('mov-income-total')?.setAttribute('aria-busy', 'true');
  try {
    const data = await request(`/api/movements${qs}`);
    if (seq !== loadSeq) return;
    lastMovements = Array.isArray(data.movements) ? data.movements : [];
    lastIncomeTotal = data.income_total_brl || '0.00';
    populateTickers(data.tickers);
    renderIncomeCard();
    renderMovementsTable();
  } catch (e) {
    if (seq !== loadSeq) return;
    if (container) {
      container.textContent = '';
      const p = makeEl('p', 'alert', e.message);
      p.setAttribute('role', 'alert');
      container.appendChild(p);
    }
  } finally { if (seq === loadSeq) { container?.removeAttribute('aria-busy'); el('mov-income-total')?.removeAttribute('aria-busy'); } }
}

function clearPreview() {
  pendingPreview = null;
  const previewNode = el('mov-import-preview');
  if (previewNode) {
    previewNode.textContent = '';
    previewNode.hidden = true;
  }
}

function renderPreview() {
  const previewNode = el('mov-import-preview');
  if (!previewNode) return;
  previewNode.textContent = '';

  if (!pendingPreview) {
    previewNode.hidden = true;
    return;
  }

  const summary = pendingPreview.summary || {};
  const newCount = Number(summary.new_count || 0);
  const dupCount = Number(summary.duplicate_count || 0);
  const unsupCount = Number(summary.unsupported_count || 0);
  const totalsByType = summary.totals_by_type || {};

  const heading = makeEl('div', 'review-heading');
  heading.appendChild(makeEl('h3', '', 'Prévia da importação'));
  heading.appendChild(makeEl('p', '', 'Confira os contadores e totais por tipo dos registros novos antes de gravar.'));
  previewNode.appendChild(heading);

  const statsGrid = makeEl('div', 'mov-summary-grid');
  const stats = [
    ['Novos registros', newCount, 'is-new'],
    ['Duplicados ignorados', dupCount, ''],
    ['Não suportados ignorados', unsupCount, ''],
  ];
  for (const [label, value, cls] of stats) {
    const card = makeEl('div', `mov-summary-stat${cls ? ` ${cls}` : ''}`);
    card.appendChild(makeEl('span', '', label));
    card.appendChild(makeEl('strong', '', String(value)));
    statsGrid.appendChild(card);
  }
  previewNode.appendChild(statsGrid);

  const totalsBox = makeEl('div', 'review-totals');
  const totalsHead = makeEl('div', 'totals-heading');
  totalsHead.appendChild(makeIcon('calculator'));
  const totalsText = makeEl('div');
  totalsText.appendChild(makeEl('strong', '', 'Totais dos registros novos por tipo'));
  totalsText.appendChild(makeEl('span', '', 'Valores líquidos conforme a planilha da B3.'));
  totalsHead.appendChild(totalsText);
  totalsBox.appendChild(totalsHead);

  const totalsList = makeEl('div', 'totals-list');
  for (const key of EVENT_ORDER) {
    const item = totalsByType[key] || { count: 0, total_brl: '0.00' };
    const row = makeEl('div', 'total-row');
    const labelSpan = makeEl('span', '', EVENT_LABELS[key] || key);
    labelSpan.appendChild(makeEl('small', '', ` (${item.count || 0})`));
    row.append(labelSpan, makeEl('b', '', formatBRL(item.total_brl || '0.00')));
    totalsList.appendChild(row);
  }
  totalsBox.appendChild(totalsList);
  previewNode.appendChild(totalsBox);

  if (newCount === 0) {
    previewNode.appendChild(makeEl('p', 'alert', 'Nenhum registro novo encontrado nesta planilha. Você pode cancelar a prévia.'));
  }

  const actions = makeEl('div', 'actions');
  const confirmBtn = makeEl('button', '', '');
  confirmBtn.id = 'mov-confirm-btn';
  confirmBtn.type = 'button';
  confirmBtn.disabled = newCount === 0 || isBusyImport;
  if (isBusyImport) {
    const spinner = makeEl('span', 'spinner small');
    spinner.setAttribute('aria-hidden', 'true');
    confirmBtn.appendChild(spinner);
    confirmBtn.appendChild(document.createTextNode('Salvando…'));
  } else {
    confirmBtn.appendChild(makeIcon('check'));
    confirmBtn.appendChild(document.createTextNode('Confirmar importação'));
  }
  confirmBtn.addEventListener('click', confirmImport);

  const cancelBtn = makeEl('button', 'secondary', 'Voltar');
  cancelBtn.id = 'mov-cancel-btn';
  cancelBtn.type = 'button';
  cancelBtn.disabled = isBusyImport;
  cancelBtn.addEventListener('click', cancelImport);

  actions.append(confirmBtn, cancelBtn);
  previewNode.appendChild(actions);

  previewNode.hidden = false;
  icons();
}

async function confirmImport() {
  if (!pendingPreview || isBusyImport) return;
  clearMessage();
  isBusyImport = true;
  renderPreview();
  try {
    const token = pendingPreview.token;
    const data = await request(`/api/movements/import/${encodeURIComponent(token)}/confirm`, {
      method: 'POST',
    });
    const inserted = Number(data.inserted || 0);
    pendingPreview = null;
    closeImportWizard();
    await loadMovements();
    showMessage(inserted === 1 ? '1 movimentação importada com sucesso.' : `${inserted} movimentações importadas com sucesso.`);
  } catch (e) {
    if (e?.status === 404) {
      clearPreview();
      const stepOne = el('mov-wizard-step-1');
      if (stepOne) stepOne.hidden = false;
      setWizardStep(1);
    }
    showMessage(e.message, true);
  } finally {
    isBusyImport = false;
    if (pendingPreview) renderPreview();
  }
}

async function cancelImport() {
  if (!pendingPreview || isBusyImport) return;
  clearMessage();
  isBusyImport = true;
  renderPreview();
  try {
    const token = pendingPreview.token;
    await request(`/api/movements/import/${encodeURIComponent(token)}`, {
      method: 'DELETE',
    });
    clearPreview();
    el('mov-import-form')?.reset();
    const stepOne = el('mov-wizard-step-1');
    if (stepOne) stepOne.hidden = false;
    setWizardStep(1);
  } catch (e) {
    clearPreview();
    const stepOne = el('mov-wizard-step-1');
    if (stepOne) stepOne.hidden = false;
    setWizardStep(1);
    showMessage(e.message, true);
  } finally {
    isBusyImport = false;
    if (pendingPreview) renderPreview();
  }
}

el('open-mov-import')?.addEventListener('click', (event) => {
  event.preventDefault();
  showImportWizard();
});

el('close-mov-import')?.addEventListener('click', closeImportWizard);

el('mov-import-form')?.addEventListener('submit', async (event) => {
  event.preventDefault();
  if (isBusyImport) return;
  clearMessage();
  const fileInput = el('mov-file');
  const file = fileInput?.files?.[0];
  if (!file) {
    showMessage('Selecione uma planilha .xlsx para continuar.', true);
    return;
  }
  if (!/\.xlsx$/i.test(file.name || '')) {
    showMessage('Formato inválido. Selecione um arquivo .xlsx.', true);
    return;
  }

  const stepOne = el('mov-wizard-step-1');
  const loadingNode = el('mov-import-loading');
  const section = el('mov-import-section');
  const uploadBtn = el('mov-upload-btn');
  isBusyImport = true;
  if (uploadBtn) uploadBtn.disabled = true;
  if (stepOne) stepOne.hidden = true;
  if (loadingNode) loadingNode.hidden = false;
  section?.classList.add('is-processing');
  clearPreview();

  try {
    const formData = new FormData();
    formData.append('arquivo', file);
    const data = await request('/api/movements/import', {
      method: 'POST',
      body: formData,
    });
    pendingPreview = data;
    isBusyImport = false;
    setWizardStep(2);
    renderPreview();
  } catch (e) {
    if (stepOne) stepOne.hidden = false;
    showMessage(e.message, true);
  } finally {
    isBusyImport = false;
    if (uploadBtn) uploadBtn.disabled = false;
    if (loadingNode) loadingNode.hidden = true;
    section?.classList.remove('is-processing');
  }
});

el('mov-filters')?.addEventListener('submit', (event) => {
  event.preventDefault();
  clearMessage();
  loadMovements();
});

el('filter-clear')?.addEventListener('click', () => {
  el('mov-filters')?.reset();
  clearMessage();
  loadMovements();
});

el('refresh-movements')?.addEventListener('click', () => {
  clearMessage();
  loadMovements();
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
  renderIncomeCard();
  renderMovementsTable();
  if (pendingPreview) renderPreview();
});
updatePrivacyControl();
if (privacyOn) {
  const totalNode = el('mov-income-total');
  if (totalNode) totalNode.textContent = MASK;
}

loadSession().then(loadMovements).catch((e) => {
  if (e?.message === 'Sessão expirada.') return;
  const msg = e?.message || 'Não foi possível carregar a sessão.';
  showMessage(msg, true);
  el('mov-income-total')?.removeAttribute('aria-busy');
  const container = el('mov-content');
  if (container) {
    container.removeAttribute('aria-busy');
    container.textContent = '';
    const p = makeEl('p', 'alert', msg);
    p.setAttribute('role', 'alert');
    container.appendChild(p);
  }
});
