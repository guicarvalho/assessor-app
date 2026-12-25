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
const PAGE_SIZE = 10;
let page = 1;
let lastPageCount = 1;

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

const wizard = createImportWizard(el('mov-import-section'), 'Revisar movimentações');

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
  wizard.setStep(1);
  clearPreview();
  clearMessage();
  el('mov-file')?.focus();
}

function closeImportWizard() {
  el('mov-import-section').hidden = true;
  el('movements-view').hidden = false;
  clearPreview();
  el('mov-import-form').reset();
  clearMessage();
  el('open-mov-import').focus();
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
    const from = el('filter-from').value;
    const to = el('filter-to').value;
    if (!lastMovements.length) {
      metaNode.textContent = 'Nenhuma movimentação no recorte selecionado.';
    } else {
      if (from && to && from.slice(0, 7) === to.slice(0, 7)) {
        const date = new Date(to + 'T12:00:00Z');
        const period = date.toLocaleDateString('pt-BR', {day:'numeric', month:'long', year:'numeric', timeZone:'UTC'});
        metaNode.textContent = from === to ? period : Number(from.slice(-2)) + ' a ' + period;
        return;
      }
      const start = from ? 'De ' + formatDateBR(from) : '';
      const end = to ? 'até ' + formatDateBR(to) : '';
      metaNode.textContent = [start, end].filter(Boolean).join(' ') || 'Todo o histórico';
    }
  }
}

function renderMovements() {
  const container = el('mov-content');
  const countNode = el('mov-count');
  const pagination = el('mov-pagination');
  if (!container) return;
  container.textContent = '';

  if (countNode) {
    countNode.textContent = lastMovements.length
      ? `${lastMovements.length} ${lastMovements.length === 1 ? 'registro' : 'registros'}`
      : '';
  }

  if (!lastMovements.length) {
    if (pagination) pagination.hidden = true;
    container.appendChild(makeEl('p', 'rec-empty', 'Nenhuma movimentação encontrada para os filtros selecionados.'));
    return;
  }

  const pageCount = Math.max(1, Math.ceil(lastMovements.length / PAGE_SIZE));
  lastPageCount = pageCount;
  page = Math.min(page, pageCount);
  const startIdx = (page - 1) * PAGE_SIZE;
  const endIdx = Math.min(startIdx + PAGE_SIZE, lastMovements.length);
  const pageItems = lastMovements.slice(startIdx, endIdx);

  if (pagination) {
    pagination.hidden = pageCount <= 1;
    el('mov-first').disabled = page === 1;
    el('mov-prev').disabled = page === 1;
    el('mov-next').disabled = page === pageCount;
    el('mov-last').disabled = page === pageCount;
    el('mov-page').textContent = `${startIdx + 1}–${endIdx} de ${lastMovements.length}`;
    const pagesWrap = el('mov-pages');
    if (pagesWrap) {
      pagesWrap.replaceChildren();
      const firstPage = Math.max(1, Math.min(page - 1, pageCount - 2));
      const lastPage = Math.min(pageCount, firstPage + 2);
      for (let p = firstPage; p <= lastPage; p++) {
        const btn = makeEl('button', p === page ? 'sel' : '', String(p));
        btn.type = 'button';
        btn.setAttribute('aria-label', `Página ${p}`);
        if (p === page) btn.setAttribute('aria-current', 'page');
        btn.addEventListener('click', () => { if (page !== p) { page = p; renderMovements(); } });
        pagesWrap.append(btn);
      }
    }
  }

  for (const m of pageItems) {
    const item = makeEl('details', 'movement');
    const summary = makeEl('summary');
    const kind = m.event_type === 'buy' ? 'buy' : m.event_type === 'sell' ? 'sell' : 'income';
    const badgeIcon = kind === 'buy' ? 'arrow-up-right' : kind === 'sell' ? 'arrow-down-right' : 'coins';
    const badge = makeEl('span', `mov-badge mov-badge-${kind}`);
    badge.setAttribute('aria-hidden', 'true');
    badge.appendChild(makeIcon(badgeIcon));

    const asset = makeEl('div', 'mov-main');
    const titleRow = makeEl('div', 'mov-title-row');
    titleRow.appendChild(makeEl('strong', '', m.ticker || m.product));
    const shortMovementLabel = {
      'Juros Sobre Capital Próprio': 'JCP',
      'Dividendo': 'Dividendo',
      'Rendimento': 'Rendimento',
    };
    const event = shortMovementLabel[m.movement_type] || m.movement_type || EVENT_LABELS[m.event_type] || m.event_type;
    titleRow.appendChild(makeEl('span', `mov-tag mov-tag-${kind}`, event));
    asset.append(titleRow, makeEl('small', '', formatDateBR(m.movement_date)));

    const value = makeEl('div', 'mov-amount');
    value.appendChild(makeEl('strong', '', formatBRL(m.operation_value)));
    const description = m.event_type === 'income' ? m.institution : `${formatQuantity(m.quantity)} un.`;
    value.appendChild(makeEl('small', '', description || '—'));
    summary.append(badge, asset, value, makeIcon('chevron-down'));
    const detail = makeEl('dl');
    for (const [name, text] of [
      ['Produto', m.product],
      ['Tipo', EVENT_LABELS[m.event_type]],
      ['Instituição', m.institution],
      ['Quantidade', formatQuantity(m.quantity)],
      ['Preço unitário', m.unit_price == null ? '—' : formatBRL(m.unit_price)]
    ]) {
      detail.append(makeEl('dt', '', name), makeEl('dd', '', text || '—'));
    }
    item.append(summary, detail);
    container.appendChild(item);
  }
  icons();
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
  const container = el('mov-content');
  let qs = '';
  try {
    qs = buildFilterQuery();
  } catch (e) {
    showMessage(e.message, true);
    return;
  }

  const seq = ++loadSeq;
  const loadingTimer = window.setTimeout(() => {
    if (seq !== loadSeq) return;
    container?.setAttribute('aria-busy', 'true');
    el('mov-income-total')?.setAttribute('aria-busy', 'true');
  }, 150);
  try {
    const data = await request(`/api/movements${qs}`);
    if (seq !== loadSeq) return;
    window.clearTimeout(loadingTimer);
    lastMovements = Array.isArray(data.movements) ? data.movements : [];
    lastIncomeTotal = data.income_total_brl || '0.00';
    const filters = new URLSearchParams(qs);
    const incomeFilters = new URLSearchParams({
      from: filters.get('from') || '',
      to: filters.get('to') || '',
      asset: filters.get('asset') || ''
    });
    document.querySelector('.income-link').href = '/income?' + incomeFilters;
    populateTickers(data.tickers);
    renderIncomeCard();
    renderMovements();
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
    if (seq === loadSeq) {
      container?.removeAttribute('aria-busy');
      el('mov-income-total')?.removeAttribute('aria-busy');
    }
  }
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
  const heading = makeEl('div', 'review-heading');
  heading.appendChild(makeEl('h3', '', el('mov-file').files[0].name));
  previewNode.appendChild(heading);

  for (const [label, hint, count] of [
    ['Novas movimentações', 'Prontas para importar', newCount],
    ['Duplicadas', 'Serão ignoradas', dupCount],
    ...(unsupCount ? [['Não suportadas', 'Serão ignoradas', unsupCount]] : [])
  ]) {
    const row = makeEl('div', 'review-stat');
    const caption = makeEl('div');
    caption.append(makeEl('b', '', label), makeEl('small', '', hint));
    row.append(caption, makeEl('strong', '', String(count)));
    previewNode.appendChild(row);
  }

  if (newCount === 0) {
    previewNode.appendChild(makeEl('p', 'alert', 'Nenhum registro novo. Volte para escolher outra planilha.'));
  }

  const actions = makeEl('div', 'wizard-actions');
  const confirmBtn = makeEl('button', '', '');
  confirmBtn.id = 'mov-confirm-btn';
  confirmBtn.type = 'button';
  confirmBtn.disabled = !pendingPreview.token || newCount === 0 || isBusyImport;
  if (isBusyImport) {
    const spinner = makeEl('span', 'spinner small');
    spinner.setAttribute('aria-hidden', 'true');
    confirmBtn.appendChild(spinner);
    confirmBtn.appendChild(document.createTextNode('Salvando…'));
  } else {
    confirmBtn.appendChild(document.createTextNode('Salvar movimentações'));
  }
  confirmBtn.addEventListener('click', confirmImport);

  const cancelBtn = makeEl('button', 'secondary', 'Cancelar');
  cancelBtn.id = 'mov-cancel-btn';
  cancelBtn.type = 'button';
  cancelBtn.disabled = isBusyImport;
  cancelBtn.addEventListener('click', cancelImport);

  actions.append(cancelBtn, confirmBtn);
  previewNode.appendChild(actions);

  previewNode.hidden = false;
  icons();
}

async function confirmImport() {
  if (!pendingPreview?.token || !pendingPreview.summary?.new_count || isBusyImport) return;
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
      wizard.setStep(1);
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
  el('mov-confirm-btn').disabled = true;
  el('mov-cancel-btn').disabled = true;
  try {
    const token = pendingPreview.token;
    if (token) await request(`/api/movements/import/${encodeURIComponent(token)}`, {
      method: 'DELETE',
    });
  } catch (e) {
    if (e.status !== 404) {
      showMessage(e.message, true);
      return;
    }
  } finally {
    isBusyImport = false;
    if (pendingPreview) renderPreview();
  }
  closeImportWizard();
}

el('open-mov-import')?.addEventListener('click', (event) => {
  event.preventDefault();
  showImportWizard();
});

wizard.cancel.addEventListener('click', closeImportWizard);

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
    wizard.setStep(2);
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

el('mov-first')?.addEventListener('click', () => { if (page > 1) { page = 1; renderMovements(); } });
el('mov-prev')?.addEventListener('click', () => { if (page > 1) { page--; renderMovements(); } });
el('mov-next')?.addEventListener('click', () => { if (page < lastPageCount) { page++; renderMovements(); } });
el('mov-last')?.addEventListener('click', () => { if (page < lastPageCount) { page = lastPageCount; renderMovements(); } });

el('mov-filters')?.addEventListener('submit', (event) => {
  event.preventDefault();
  clearMessage();
  page = 1;
  loadMovements();
});

window.assessorFilters(el('mov-filters'), el('filter-from'), el('filter-to'));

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
  renderIncomeCard();
  renderMovements();
});
updatePrivacyControl();
if (privacyOn) {
  const totalNode = el('mov-income-total');
  if (totalNode) totalNode.textContent = MASK;
}

loadSession().catch((e) => {
  if (e?.message === 'Sessão expirada.') return;
  showMessage(e?.message || 'Não foi possível carregar a sessão.', true);
});
loadMovements().catch((e) => {
  if (e?.message === 'Sessão expirada.') return;
  const msg = e?.message || 'Não foi possível carregar as movimentações.';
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
