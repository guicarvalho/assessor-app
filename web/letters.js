(() => {
  'use strict';

  const el = (id) => document.getElementById(id);
  const icons = () => { if (window.lucide) window.lucide.createIcons(); };

  const THEME_KEY = 'assessor-theme';
  const PRIVACY_KEY = 'assessor-privacy';
  const MAX_PDF_BYTES = 15 * 1024 * 1024; // 15 MiB
  const RICH_FIELDS = ['executive_summary', 'global_scenario', 'national_scenario', 'portfolio_strategy'];
  const ALLOWED_TAGS = new Set(['p', 'br', 'strong', 'em', 'ul', 'ol', 'li', 'blockquote']);

  const MONTH_NAMES = [
    'Janeiro', 'Fevereiro', 'Março', 'Abril', 'Maio', 'Junho',
    'Julho', 'Agosto', 'Setembro', 'Outubro', 'Novembro', 'Dezembro',
  ];

  const MONTH_SHORT = [
    'jan', 'fev', 'mar', 'abr', 'mai', 'jun',
    'jul', 'ago', 'set', 'out', 'nov', 'dez',
  ];

  const SECTION_META = [
    { key: 'global_scenario', title: 'Cenário global', dotClass: 'dot-global' },
    { key: 'national_scenario', title: 'Cenário nacional', dotClass: 'dot-national' },
    { key: 'portfolio_strategy', title: 'Impacto e estratégia da carteira', dotClass: 'dot-strategy' },
  ];

  let currentUser = null;
  let privacyOn = false;
  try { privacyOn = localStorage.getItem(PRIVACY_KEY) === '1'; } catch {}

  let listSeq = 0;
  let readSeq = 0;
  let currentView = 'list';
  let currentReadLetter = null;
  let isBusy = false;

  let editorState = createEmptyEditorState();

  function createEmptyEditorState() {
    return {
      id: null,
      status: 'draft',
      savedPdf: null,
      pendingFile: null,
      removeSavedPdf: false,
      aiState: 'sem-pdf',
      aiError: '',
      publishedAt: null,
      authorName: '',
    };
  }

  const isManager = () => currentUser?.role === 'manager';

  function currentCompetenceISO() {
    const now = new Date();
    const y = now.getFullYear();
    const m = String(now.getMonth() + 1).padStart(2, '0');
    return `${y}-${m}`;
  }

  function isValidCompetence(comp) {
    return /^\d{4}-(0[1-9]|1[0-2])$/.test(String(comp || '').trim());
  }

  function formatCompetenceLong(comp) {
    const m = /^(\d{4})-(\d{2})$/.exec(String(comp || '').trim());
    if (!m) return String(comp || '');
    const monthIdx = Number(m[2]) - 1;
    return `${MONTH_NAMES[monthIdx] || m[2]} ${m[1]}`;
  }

  function formatDateShort(iso) {
    if (!iso) return '';
    const d = new Date(iso);
    if (!Number.isFinite(d.getTime())) return '';
    const day = String(d.getDate()).padStart(2, '0');
    const mon = MONTH_SHORT[d.getMonth()] || '';
    return `${day} ${mon} ${d.getFullYear()}`;
  }

  function formatDateDayMonth(iso) {
    if (!iso) return '';
    const d = new Date(iso);
    if (!Number.isFinite(d.getTime())) return '';
    const day = String(d.getDate()).padStart(2, '0');
    const mon = MONTH_SHORT[d.getMonth()] || '';
    return `${day} ${mon}`;
  }

  function formatBytes(bytes) {
    const n = Number(bytes || 0);
    if (!Number.isFinite(n) || n <= 0) return '0 B';
    if (n < 1024) return `${n} B`;
    if (n < 1024 * 1024) return `${(n / 1024).toFixed(0)} KB`;
    return `${(n / (1024 * 1024)).toFixed(1).replace('.', ',')} MB`;
  }

  function plural(n, singular, pluralForm) {
    return `${n} ${n === 1 ? singular : pluralForm}`;
  }

  function makeEl(tag, className, text) {
    const node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }

  function makeIcon(name) {
    const icon = document.createElement('i');
    icon.setAttribute('data-lucide', name);
    icon.setAttribute('aria-hidden', 'true');
    return icon;
  }

  // Sanitizador client-side estrito alinhado à allowlist do servidor
  // (p, br, strong, em, ul, ol, li, blockquote — sem atributos).
  function sanitizeRichFragment(html) {
    const doc = new DOMParser().parseFromString(String(html || ''), 'text/html');
    const frag = document.createDocumentFragment();

    function walk(node, target) {
      for (const child of Array.from(node.childNodes)) {
        if (child.nodeType === Node.TEXT_NODE) {
          target.appendChild(document.createTextNode(child.textContent || ''));
          continue;
        }
        if (child.nodeType !== Node.ELEMENT_NODE) continue;
        let tag = child.tagName.toLowerCase();
        if (
          tag === 'script' || tag === 'style' || tag === 'iframe' ||
          tag === 'object' || tag === 'embed' || tag === 'svg' ||
          tag === 'math' || tag === 'template' || tag === 'noscript' ||
          tag === 'head' || tag === 'title'
        ) {
          continue;
        }
        if (tag === 'b') tag = 'strong';
        else if (tag === 'i') tag = 'em';
        else if (tag === 'div') tag = 'p';

        if (ALLOWED_TAGS.has(tag)) {
          const clean = document.createElement(tag);
          walk(child, clean);
          target.appendChild(clean);
        } else {
          walk(child, target);
        }
      }
    }

    walk(doc.body, frag);
    return frag;
  }

  function sanitizeRichHTML(html) {
    const host = document.createElement('div');
    host.appendChild(sanitizeRichFragment(html));
    return host.innerHTML.trim();
  }

  function safeSetRichHTML(container, html) {
    if (!container) return;
    const cleaned = sanitizeRichHTML(html);
    container.replaceChildren(sanitizeRichFragment(cleaned));
  }

  function isRichEmpty(html) {
    const host = document.createElement('div');
    host.appendChild(sanitizeRichFragment(html));
    return host.textContent.replace(/\u00a0/g, ' ').trim() === '';
  }

  function getEditorHTML(field) {
    const body = el(`editor-${field}`);
    if (!body) return '';
    const cleaned = sanitizeRichHTML(body.innerHTML);
    return isRichEmpty(cleaned) ? '' : cleaned;
  }

  function setEditorHTML(field, html) {
    const body = el(`editor-${field}`);
    if (!body) return;
    const cleaned = sanitizeRichHTML(html);
    if (isRichEmpty(cleaned)) {
      body.replaceChildren();
    } else {
      safeSetRichHTML(body, cleaned);
    }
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
      err.data = data;
      throw err;
    }
    return data;
  }

  function clearMessage() {
    const statusNode = el('message-status');
    const alertNode = el('message-alert');
    if (statusNode) statusNode.replaceChildren();
    if (alertNode) alertNode.replaceChildren();
  }

  function showStatus(text) {
    clearMessage();
    const statusNode = el('message-status');
    if (!statusNode) return;
    const p = makeEl('p', 'toast-success');
    p.append(makeIcon('circle-check'), document.createTextNode(text));
    statusNode.append(p);
    icons();
    window.setTimeout(() => {
      if (statusNode.textContent.includes(text)) statusNode.replaceChildren();
    }, 4500);
  }

  function showError(text, action) {
    clearMessage();
    const alertNode = el('message-alert');
    if (!alertNode) return;
    const box = makeEl('div', 'alert');
    box.append(document.createTextNode(text));
    if (action && action.label && typeof action.onClick === 'function') {
      const btn = makeEl('button', 'conflict-action-btn', action.label);
      btn.type = 'button';
      btn.addEventListener('click', action.onClick);
      box.append(btn);
    }
    alertNode.append(box);
  }

  function setFieldError(id, msg) {
    const node = el(id);
    if (!node) return;
    node.textContent = msg || '';
    node.hidden = !msg;
  }

  function clearEditorFieldErrors() {
    setFieldError('letter-pdf-error', '');
    setFieldError('letter-competence-error', '');
    setFieldError('letter-title-error', '');
    setFieldError('error-executive_summary', '');
    el('letter-competence')?.removeAttribute('aria-invalid');
    el('letter-title')?.removeAttribute('aria-invalid');
    document.querySelector('.rich-editor-field[data-field="executive_summary"]')?.setAttribute('data-estado', 'padrao');
  }

  // Tema e Privacidade (mesmo contrato das demais telas)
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

  function applyTheme(dark) {
    document.documentElement.dataset.theme = dark ? 'dark' : 'light';
    const meta = document.querySelector('meta[name="theme-color"]');
    if (meta) meta.setAttribute('content', dark ? '#151813' : '#f6f7f4');
    if (themeButton) themeButton.setAttribute('aria-pressed', String(dark));
  }

  const savedTheme = getSavedTheme();
  applyTheme(savedTheme ? savedTheme === 'dark' : systemDarkQuery.matches);
  systemDarkQuery.addEventListener?.('change', (e) => {
    if (!getSavedTheme()) applyTheme(e.matches);
  });
  themeButton?.addEventListener('click', () => {
    const nextDark = document.documentElement.dataset.theme !== 'dark';
    try { localStorage.setItem(THEME_KEY, nextDark ? 'dark' : 'light'); } catch {}
    applyTheme(nextDark);
  });

  const privacyButton = el('privacy-toggle');
  if (privacyButton) {
    privacyButton.setAttribute('aria-pressed', String(privacyOn));
    privacyButton.addEventListener('click', () => {
      privacyOn = !privacyOn;
      try {
        if (privacyOn) localStorage.setItem(PRIVACY_KEY, '1');
        else localStorage.removeItem(PRIVACY_KEY);
      } catch {}
      privacyButton.setAttribute('aria-pressed', String(privacyOn));
    });
  }

  // Sessão e segregação de perfil
  async function loadSession() {
    const data = await request('/api/auth/me');
    currentUser = data.user || null;
    window.assessorSession?.set(currentUser);
    applyRoleVisibility();
  }

  function applyRoleVisibility() {
    const manager = isManager();
    const newBtn = el('new-letter-btn');
    if (newBtn) newBtn.hidden = !manager;

    const draftOpt = el('filter-status-draft');
    if (draftOpt) draftOpt.hidden = !manager;

    const statusSelect = el('letters-status-filter');
    if (!manager && statusSelect && statusSelect.value === 'draft') {
      statusSelect.value = 'all';
    }

    const editBtn = el('read-edit-btn');
    if (editBtn) editBtn.hidden = !manager;
  }

  // Alternância de vistas
  function showView(view) {
    currentView = view;
    el('letters-list-view').hidden = view !== 'list';
    el('letters-read-view').hidden = view !== 'read';
    el('letters-editor-view').hidden = view !== 'editor';
    window.scrollTo(0, 0);
  }

  function updateURL(params, replace = false) {
    const url = new URL(window.location.href);
    url.search = '';
    if (params && params.id) {
      url.searchParams.set('id', params.id);
    }
    const next = url.pathname + (url.search || '');
    if (replace) history.replaceState({ view: currentView, id: params?.id || null }, '', next);
    else history.pushState({ view: currentView, id: params?.id || null }, '', next);
  }

  // ==================== VISTA 1: LISTA ====================

  function buildLetterCard(letter) {
    const isDraft = letter.status === 'draft';
    const isUnread = !isDraft && !letter.owner_read_at;
    const estado = isDraft ? 'rascunho' : (isUnread ? 'nova' : 'lida');

    const card = makeEl('article', 'letter-card');
    card.dataset.estado = estado;

    const top = makeEl('div', 'letter-card-top');
    const comp = makeEl('span', 'letter-card-comp', `Competência ${formatCompetenceLong(letter.competence)}`);
    const pill = makeEl('span', 'letter-pill');
    if (isDraft) {
      pill.dataset.tone = 'warning';
      pill.textContent = 'Rascunho';
    } else if (isUnread) {
      pill.dataset.tone = 'highlight';
      pill.textContent = 'Nova · Não lida';
    } else {
      pill.textContent = `Lida · ${formatDateDayMonth(letter.owner_read_at)}`;
    }
    top.append(comp, pill);

    const title = makeEl('h3', 'letter-card-title', letter.title || 'Sem título');

    const summaryText = (letter.executive_summary_text || '').trim();
    const summary = makeEl('p', 'letter-card-summary', summaryText || (isDraft ? 'Rascunho em elaboração.' : 'Carta disponível para leitura.'));

    const foot = makeEl('div', 'letter-card-foot');
    const metaParts = [];
    if (isDraft) {
      metaParts.push(`Atualizado por ${letter.author_name || 'Gestor'}`);
      if (letter.updated_at) metaParts.push(formatDateShort(letter.updated_at));
      metaParts.push('Visível apenas para o gestor');
    } else {
      metaParts.push(`Por ${letter.author_name || 'Gestor'}`);
      if (letter.published_at) metaParts.push(`Publicada em ${formatDateShort(letter.published_at)}`);
    }
    if (letter.has_pdf) {
      metaParts.push('PDF anexo');
    }
    const metaSpan = makeEl('span', '', metaParts.join(' · '));

    const actions = makeEl('div', 'letter-card-actions');
    if (isDraft && isManager()) {
      const editLink = makeEl('button', 'letter-card-link');
      editLink.type = 'button';
      editLink.append(document.createTextNode('Editar rascunho'), makeIcon('arrow-right'));
      editLink.addEventListener('click', () => openEditor(letter.id));
      actions.append(editLink);
    } else {
      const readLink = makeEl('a', 'letter-card-link');
      readLink.href = `/letters?id=${encodeURIComponent(letter.id)}`;
      readLink.append(document.createTextNode('Ler carta'), makeIcon('arrow-right'));
      readLink.addEventListener('click', (e) => {
        if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
        e.preventDefault();
        openRead(letter.id, { push: true });
      });
      actions.append(readLink);
    }

    foot.append(metaSpan, actions);
    card.append(top, title, summary, foot);
    return card;
  }

  function renderKPIs(summary) {
    const container = el('letters-kpis');
    if (!container) return;
    container.replaceChildren();
    const manager = isManager();
    container.dataset.cols = manager ? '3' : '2';

    const year = summary?.year || new Date().getFullYear();
    const publishedCount = Number(summary?.published_in_year || 0);
    const unreadCount = Number(summary?.unread_count || 0);
    const draftCount = Number(summary?.draft_count || 0);

    const kpi1 = makeEl('article', 'letter-kpi');
    kpi1.dataset.tendencia = 'neutro';
    kpi1.append(
      makeEl('span', 'letter-kpi-label', `Publicadas em ${year}`),
      makeEl('strong', 'letter-kpi-val', plural(publishedCount, 'carta', 'cartas')),
      makeEl(
        'span',
        'letter-kpi-meta',
        summary?.latest_published_at
          ? `Último envio em ${formatDateShort(summary.latest_published_at)}`
          : 'Nenhuma carta publicada neste ano',
      ),
    );

    const kpi2 = makeEl('article', 'letter-kpi');
    kpi2.dataset.tendencia = unreadCount > 0 ? 'positivo' : 'neutro';
    kpi2.append(
      makeEl('span', 'letter-kpi-label', 'Aguardando leitura'),
      makeEl('strong', 'letter-kpi-val', plural(unreadCount, 'carta', 'cartas')),
      makeEl(
        'span',
        'letter-kpi-meta',
        unreadCount > 0 && summary?.latest_unread_competence
          ? `${formatCompetenceLong(summary.latest_unread_competence)} ainda não aberta`
          : 'Todas as cartas foram lidas',
      ),
    );

    container.append(kpi1, kpi2);

    if (manager) {
      const kpi3 = makeEl('article', 'letter-kpi');
      kpi3.dataset.tendencia = 'neutro';
      kpi3.append(
        makeEl('span', 'letter-kpi-label', 'Rascunhos do gestor'),
        makeEl('strong', 'letter-kpi-val', plural(draftCount, 'rascunho', 'rascunhos')),
        makeEl(
          'span',
          'letter-kpi-meta',
          draftCount > 0 ? 'Visíveis apenas para o gestor' : 'Nenhum rascunho em andamento',
        ),
      );
      container.append(kpi3);
    }
  }

  function syncYearOptions(availableYears) {
    const select = el('letters-year-filter');
    if (!select) return;
    const prev = select.value;
    const years = Array.isArray(availableYears) ? availableYears : [];
    select.replaceChildren();
    const allOpt = document.createElement('option');
    allOpt.value = '';
    allOpt.textContent = 'Todos os anos';
    select.append(allOpt);
    for (const y of years) {
      const opt = document.createElement('option');
      opt.value = String(y);
      opt.textContent = String(y);
      select.append(opt);
    }
    if (prev && years.map(String).includes(prev)) {
      select.value = prev;
    } else {
      select.value = '';
    }
  }

  async function loadList() {
    const seq = ++listSeq;
    const listContainer = el('letters-list');
    const highlightContainer = el('letters-highlight');
    if (listContainer) {
      listContainer.setAttribute('aria-busy', 'true');
      listContainer.replaceChildren(makeEl('p', 'letters-empty', 'Carregando cartas mensais…'));
    }

    const year = el('letters-year-filter')?.value || '';
    let status = el('letters-status-filter')?.value || 'all';
    if (!isManager() && status === 'draft') status = 'all';

    const params = new URLSearchParams();
    if (year) params.set('year', year);
    if (status && status !== 'all') params.set('status', status);
    const qs = params.toString();

    try {
      const data = await request(`/api/letters${qs ? `?${qs}` : ''}`);
      if (seq !== listSeq) return;

      syncYearOptions(data.available_years);
      renderKPIs(data.summary);

      if (highlightContainer) {
        highlightContainer.replaceChildren();
        if (data.highlighted_unread) {
          highlightContainer.hidden = false;
          highlightContainer.append(buildLetterCard(data.highlighted_unread));
        } else {
          highlightContainer.hidden = true;
        }
      }

      const letters = Array.isArray(data.letters) ? data.letters : [];
      if (listContainer) {
        listContainer.replaceChildren();
        if (!letters.length) {
          const emptyMsg = status === 'unread'
            ? 'Nenhuma carta aguardando leitura para o filtro selecionado.'
            : status === 'draft'
              ? 'Nenhum rascunho salvo para o filtro selecionado.'
              : 'Nenhuma carta mensal encontrada para o filtro selecionado.';
          listContainer.append(makeEl('p', 'letters-empty', emptyMsg));
        } else {
          for (const item of letters) {
            listContainer.append(buildLetterCard(item));
          }
        }
      }
      icons();
    } catch (err) {
      if (seq !== listSeq) return;
      showError(err.message || 'Não foi possível carregar as cartas mensais.');
      if (listContainer) {
        listContainer.replaceChildren(makeEl('p', 'letters-empty', 'Não foi possível carregar as cartas mensais.'));
      }
    } finally {
      if (seq === listSeq && listContainer) {
        listContainer.removeAttribute('aria-busy');
      }
    }
  }

  // ==================== VISTA 2: LEITURA ====================

  function buildReadArticleContent(letter, { targetMeta, targetTitle, targetSummaryBox, targetSummary, targetSections }) {
    targetMeta.replaceChildren();
    const compPill = makeEl('span', 'letter-pill', formatCompetenceLong(letter.competence));
    targetMeta.append(compPill);

    const statusPill = makeEl('span', 'letter-pill');
    if (letter.status === 'draft') {
      statusPill.dataset.tone = 'warning';
      statusPill.textContent = 'Rascunho';
    } else if (letter.owner_read_at) {
      statusPill.dataset.tone = 'positive';
      statusPill.textContent = `Leitura confirmada · ${formatDateShort(letter.owner_read_at)}`;
    } else {
      statusPill.dataset.tone = 'highlight';
      statusPill.textContent = 'Nova · Não lida';
    }
    targetMeta.append(statusPill);

    const authorParts = [];
    if (letter.author_name) authorParts.push(`Por ${letter.author_name}`);
    if (letter.published_at) authorParts.push(`Publicada em ${formatDateShort(letter.published_at)}`);
    else if (letter.status === 'draft') authorParts.push('Ainda não publicada');
    if (authorParts.length) {
      targetMeta.append(makeEl('span', 'letter-meta-author', authorParts.join(' · ')));
    }

    targetTitle.textContent = letter.title || 'Sem título';

    if (!isRichEmpty(letter.executive_summary)) {
      targetSummaryBox.hidden = false;
      safeSetRichHTML(targetSummary, letter.executive_summary);
    } else {
      targetSummaryBox.hidden = true;
      targetSummary.replaceChildren();
    }

    targetSections.replaceChildren();
    for (const sec of SECTION_META) {
      const html = letter[sec.key];
      if (isRichEmpty(html)) continue;
      const sectionEl = makeEl('section', 'letter-section');
      const header = makeEl('div', 'letter-sec-header');
      const titleWrap = makeEl('div', 'letter-sec-title');
      const dot = makeEl('span', `letter-sec-dot ${sec.dotClass}`);
      dot.setAttribute('aria-hidden', 'true');
      const h2 = makeEl('h2', '', sec.title);
      titleWrap.append(dot, h2);
      header.append(titleWrap);
      const body = makeEl('div', 'rich-content');
      safeSetRichHTML(body, html);
      sectionEl.append(header, body);
      targetSections.append(sectionEl);
    }
  }

  async function openRead(id, { push = false } = {}) {
    if (!id) return;
    clearMessage();
    const seq = ++readSeq;
    showView('read');
    if (push) updateURL({ id }, false);

    el('read-letter-title').textContent = 'Carregando carta…';
    el('read-meta-row').replaceChildren();
    el('read-summary-box').hidden = true;
    el('read-sections').replaceChildren();
    el('read-download-pdf').hidden = true;
    el('read-pdf-aside').hidden = true;
    el('letter-read-layout').dataset.hasPdf = 'false';

    try {
      const data = await request(`/api/letters/${encodeURIComponent(id)}`);
      if (seq !== readSeq) return;
      const letter = data.letter;
      currentReadLetter = letter;

      buildReadArticleContent(letter, {
        targetMeta: el('read-meta-row'),
        targetTitle: el('read-letter-title'),
        targetSummaryBox: el('read-summary-box'),
        targetSummary: el('read-executive-summary'),
        targetSections: el('read-sections'),
      });

      const hasPdf = Boolean(letter.has_pdf && letter.pdf);
      el('letter-read-layout').dataset.hasPdf = hasPdf ? 'true' : 'false';
      const pdfUrl = `/api/letters/${encodeURIComponent(letter.id)}/pdf`;

      const topDownload = el('read-download-pdf');
      const aside = el('read-pdf-aside');
      const asideDownload = el('read-aside-download-pdf');
      if (hasPdf) {
        topDownload.href = pdfUrl;
        topDownload.hidden = false;
        asideDownload.href = pdfUrl;
        el('read-pdf-meta').textContent = `${letter.pdf.filename} · ${formatBytes(letter.pdf.size_bytes)}`;
        aside.hidden = false;
      } else {
        topDownload.hidden = true;
        aside.hidden = true;
      }

      const editBtn = el('read-edit-btn');
      if (editBtn) editBtn.hidden = !isManager();

      el('read-letter-title').focus();
      icons();
    } catch (err) {
      if (seq !== readSeq) return;
      currentReadLetter = null;
      showError(err.message || 'Carta não encontrada ou indisponível.');
      showView('list');
      updateURL(null, true);
      loadList();
    }
  }

  // ==================== VISTA 3: EDITOR DO GESTOR ====================

  function hasActivePdf() {
    return Boolean(editorState.pendingFile || (editorState.savedPdf && !editorState.removeSavedPdf));
  }

  function currentPdfInfo() {
    if (editorState.pendingFile) {
      return {
        filename: editorState.pendingFile.name,
        sizeBytes: editorState.pendingFile.size,
        detail: `${formatBytes(editorState.pendingFile.size)} · Pronto para envio`,
      };
    }
    if (editorState.savedPdf && !editorState.removeSavedPdf) {
      return {
        filename: editorState.savedPdf.filename,
        sizeBytes: editorState.savedPdf.size_bytes,
        detail: `${formatBytes(editorState.savedPdf.size_bytes)} · Anexado à carta`,
      };
    }
    return null;
  }

  function syncPdfAndAIUI() {
    const pdf = currentPdfInfo();
    const uploadZone = el('letter-upload-zone');
    const emptyZone = el('letter-upload-empty');
    const attachedZone = el('letter-upload-attached');
    const pdfSubtitle = el('letter-pdf-subtitle');

    const state = !pdf ? 'sem-pdf' : editorState.aiState;
    const isExtracting = state === 'processando';

    if (uploadZone) {
      uploadZone.dataset.extracting = isExtracting ? 'true' : 'false';
    }

    if (pdf) {
      emptyZone.hidden = true;
      attachedZone.hidden = false;
      el('letter-pdf-name').textContent = pdf.filename;
      el('letter-pdf-details').textContent = pdf.detail;
      if (pdfSubtitle) {
        pdfSubtitle.textContent = isExtracting
          ? 'Aguarde o término da leitura para substituir o arquivo'
          : 'Arraste outro arquivo para substituir ou remova o anexo';
      }
    } else {
      emptyZone.hidden = false;
      attachedZone.hidden = true;
      el('letter-pdf-name').textContent = '';
      el('letter-pdf-details').textContent = '';
    }

    // Sincronizar os 5 estados do bloco .ai-extract (Doop c3y8zqt02f + Qj48-nP2TZ)
    const box = el('ai-extract-box');
    const title = el('ai-extract-title');
    const desc = el('ai-extract-desc');
    const badge = el('ai-extract-badge');
    const fileLabel = el('ai-extract-file-label');
    const btn = el('ai-extract-btn');
    const btnLabel = el('ai-extract-btn-label');
    const note = el('ai-extract-note');

    box.dataset.estado = state;
    box.setAttribute('aria-busy', isExtracting ? 'true' : 'false');

    if (title) {
      title.textContent = isExtracting
        ? 'Extraindo informações do PDF com IA'
        : 'Extrair informações do PDF com IA';
    }
    if (desc) {
      desc.textContent = isExtracting
        ? 'Lendo o PDF para preencher título, resumo executivo e seções automaticamente. Você revisa todos os campos ao concluir.'
        : 'Após anexar o PDF acima, extraia título, resumo executivo e seções automaticamente. Você revisa todos os campos antes de publicar.';
    }

    if (state === 'sem-pdf') {
      badge.textContent = 'Aguardando PDF';
      fileLabel.textContent = 'Nenhum PDF anexado ainda';
      btn.disabled = true;
      btnLabel.textContent = 'Extrair com IA';
      note.textContent = 'Anexe o PDF acima para habilitar a extração automática com IA.';
    } else if (state === 'padrao') {
      badge.textContent = 'Pronto';
      fileLabel.textContent = `${pdf.filename} · ${formatBytes(pdf.sizeBytes)}`;
      btn.disabled = isBusy;
      btnLabel.textContent = 'Extrair com IA';
      note.textContent = 'O PDF anexado também fica salvo junto com a carta para o proprietário.';
    } else if (state === 'processando') {
      badge.textContent = 'Analisando PDF…';
      fileLabel.textContent = `${pdf.filename} · ${formatBytes(pdf.sizeBytes)}`;
      btn.disabled = true;
      btnLabel.textContent = 'Extraindo…';
      note.textContent = 'Extraindo seções editoriais do documento…';
    } else if (state === 'preenchido') {
      const count = editorState.extractedCount || 0;
      badge.textContent = count > 0 ? `${count} ${count === 1 ? 'campo preenchido' : 'campos preenchidos'}` : 'Campos preenchidos';
      fileLabel.textContent = `${pdf.filename} · ${formatBytes(pdf.sizeBytes)}`;
      btn.disabled = isBusy;
      btnLabel.textContent = 'Reextrair com IA';
      note.textContent = 'Campos preenchidos automaticamente pela IA. Revise e ajuste antes de salvar ou publicar.';
    } else if (state === 'erro') {
      badge.textContent = 'Erro na extração';
      fileLabel.textContent = `${pdf.filename} · ${formatBytes(pdf.sizeBytes)}`;
      btn.disabled = isBusy;
      btnLabel.textContent = 'Tentar novamente';
      note.textContent = `${editorState.aiError || 'Não foi possível extrair o conteúdo do PDF.'} O PDF anexado e os textos atuais foram preservados para edição manual.`;
    }

    // Inputs básicos e dicas de seção durante extração (Doop Qj48-nP2TZ)
    const compInput = el('letter-competence');
    const titleInput = el('letter-title');
    const titleHint = el('letter-title-extract-hint');
    if (compInput) compInput.disabled = isExtracting;
    if (titleInput) {
      titleInput.disabled = isExtracting;
      titleInput.placeholder = isExtracting
        ? 'Extraindo título do documento…'
        : (titleInput.dataset.defaultPlaceholder || '');
    }
    if (titleHint) titleHint.hidden = !isExtracting;

    for (const hint of document.querySelectorAll('[data-extract-hint]')) {
      hint.textContent = isExtracting ? 'Extraindo…' : (hint.dataset.defaultHint || '');
    }

    // Skeleton nos editores ricos durante extração IA
    for (const field of RICH_FIELDS) {
      const wrap = document.querySelector(`.rich-editor-field[data-field="${field}"]`);
      if (!wrap) continue;
      if (isExtracting) {
        wrap.dataset.estado = 'carregando';
      } else if (wrap.dataset.estado === 'carregando') {
        wrap.dataset.estado = 'padrao';
      }
    }
  }

  function syncEditorControls() {
    const isPublished = editorState.status === 'published';
    const isExisting = Boolean(editorState.id);
    const isExtracting = editorState.aiState === 'processando';

    el('editor-heading').textContent = isExisting
      ? (isPublished ? 'Editar carta publicada' : 'Editar rascunho')
      : 'Nova carta mensal';

    const pill = el('editor-status-pill');
    if (isExtracting) {
      pill.dataset.tone = 'info';
      pill.textContent = 'Analisando PDF…';
    } else if (isPublished) {
      pill.dataset.tone = 'positive';
      pill.textContent = 'Publicada';
    } else {
      pill.dataset.tone = 'warning';
      pill.textContent = 'Rascunho';
    }

    const extractingStatus = el('editor-extracting-status');
    if (extractingStatus) extractingStatus.hidden = !isExtracting;

    const deleteBtn = el('editor-delete-btn');
    deleteBtn.hidden = isExtracting || !(isExisting && !isPublished);
    deleteBtn.disabled = isBusy;

    const draftBtn = el('editor-save-draft-btn');
    draftBtn.hidden = isPublished;
    draftBtn.disabled = isBusy;

    const publishBtn = el('editor-publish-btn');
    publishBtn.textContent = isPublished ? 'Salvar alterações' : 'Publicar carta';
    publishBtn.disabled = isBusy;

    el('editor-preview-btn').disabled = isBusy;
    el('editor-preview-top-btn').disabled = isBusy;
    el('letter-pdf-remove-btn').disabled = isBusy;
    el('letter-pdf-input').disabled = isBusy;
    el('letter-pdf-replace-input').disabled = isBusy;

    syncPdfAndAIUI();
  }

  function setBusy(busy) {
    isBusy = busy;
    syncEditorControls();
  }

  async function openEditor(id = null) {
    if (!isManager()) {
      showView('list');
      return;
    }
    clearMessage();
    clearEditorFieldErrors();
    editorState = createEmptyEditorState();

    el('letter-pdf-input').value = '';
    el('letter-pdf-replace-input').value = '';

    if (!id) {
      el('letter-competence').value = currentCompetenceISO();
      el('letter-title').value = '';
      for (const field of RICH_FIELDS) setEditorHTML(field, '');
      showView('editor');
      updateURL(null, false);
      syncEditorControls();
      el('editor-heading').focus();
      icons();
      return;
    }

    showView('editor');
    setBusy(true);
    try {
      const data = await request(`/api/letters/${encodeURIComponent(id)}`);
      const letter = data.letter;
      editorState.id = letter.id;
      editorState.status = letter.status;
      editorState.savedPdf = letter.pdf || null;
      editorState.pendingFile = null;
      editorState.removeSavedPdf = false;
      editorState.aiState = letter.pdf ? 'padrao' : 'sem-pdf';
      editorState.publishedAt = letter.published_at || null;
      editorState.authorName = letter.author_name || '';

      el('letter-competence').value = letter.competence || '';
      el('letter-title').value = letter.title || '';
      setEditorHTML('executive_summary', letter.executive_summary || '');
      setEditorHTML('global_scenario', letter.global_scenario || '');
      setEditorHTML('national_scenario', letter.national_scenario || '');
      setEditorHTML('portfolio_strategy', letter.portfolio_strategy || '');
      el('editor-heading').focus();
      icons();
    } catch (err) {
      showError(err.message || 'Não foi possível abrir a carta para edição.');
      showView('list');
      loadList();
    } finally {
      setBusy(false);
    }
  }

  // Validação e seleção de arquivo PDF
  function handlePdfSelection(file) {
    setFieldError('letter-pdf-error', '');
    if (!file) return;
    const isPdfName = /\.pdf$/i.test(file.name || '');
    const isPdfType = !file.type || file.type === 'application/pdf';
    if (!isPdfName || !isPdfType) {
      setFieldError('letter-pdf-error', 'Selecione um arquivo válido em formato PDF (.pdf).');
      return;
    }
    if (file.size <= 0) {
      setFieldError('letter-pdf-error', 'O arquivo PDF selecionado está vazio.');
      return;
    }
    if (file.size > MAX_PDF_BYTES) {
      setFieldError('letter-pdf-error', 'O PDF excede o limite máximo de 15 MB.');
      return;
    }

    editorState.pendingFile = file;
    editorState.removeSavedPdf = false;
    editorState.aiState = 'padrao';
    editorState.aiError = '';
    syncPdfAndAIUI();
    icons();
  }

  function hasAnyEditorContent() {
    if (el('letter-title').value.trim() !== '') return true;
    return RICH_FIELDS.some((f) => !isRichEmpty(getEditorHTML(f)));
  }

  async function runAIExtraction() {
    if (isBusy || !hasActivePdf()) return;
    clearMessage();

    if (hasAnyEditorContent()) {
      const ok = await window.assessorConfirm({
        title: 'Substituir textos atuais?',
        message: 'Já existem campos preenchidos no editor. A extração com IA vai substituir título, resumo executivo e seções pelos dados extraídos do PDF.',
        confirmLabel: 'Substituir campos',
        cancelLabel: 'Cancelar',
      });
      if (!ok) return;
    }

    editorState.aiState = 'processando';
    editorState.aiError = '';
    setBusy(true);

    try {
      let data;
      if (editorState.pendingFile) {
        const fd = new FormData();
        fd.append('file', editorState.pendingFile);
        data = await request('/api/letters/extract-pdf', { method: 'POST', body: fd });
      } else if (editorState.id && editorState.savedPdf && !editorState.removeSavedPdf) {
        data = await request(`/api/letters/${encodeURIComponent(editorState.id)}/extract-pdf`, { method: 'POST' });
      } else {
        throw new Error('Anexe um PDF antes de extrair com IA.');
      }

      const extracted = data.extracted || {};
      let filledCount = 0;
      if (extracted.title) {
        el('letter-title').value = extracted.title;
        filledCount += 1;
      }
      for (const field of RICH_FIELDS) {
        const val = extracted[field] || '';
        setEditorHTML(field, val);
        if (!isRichEmpty(val)) filledCount += 1;
      }

      editorState.extractedCount = filledCount;
      editorState.aiState = 'preenchido';
      editorState.aiError = '';
      clearEditorFieldErrors();
      showStatus('Campos preenchidos com IA. Revise o conteúdo antes de salvar ou publicar.');
    } catch (err) {
      // Preserva o PDF anexado e os textos atuais para edição manual
      editorState.aiState = 'erro';
      editorState.aiError = err.message || 'Falha ao extrair informações do PDF.';
    } finally {
      setBusy(false);
    }
  }

  function collectPayload(targetStatus) {
    return {
      competence: el('letter-competence').value.trim(),
      title: el('letter-title').value.trim(),
      executive_summary: getEditorHTML('executive_summary'),
      global_scenario: getEditorHTML('global_scenario'),
      national_scenario: getEditorHTML('national_scenario'),
      portfolio_strategy: getEditorHTML('portfolio_strategy'),
      status: targetStatus,
    };
  }

  function validateEditor(targetStatus) {
    clearEditorFieldErrors();
    const payload = collectPayload(targetStatus);
    let valid = true;

    if (!isValidCompetence(payload.competence)) {
      setFieldError('letter-competence-error', 'Informe uma competência válida no formato AAAA-MM.');
      el('letter-competence').setAttribute('aria-invalid', 'true');
      valid = false;
    }

    if (!payload.title) {
      setFieldError('letter-title-error', 'Informe o título da carta.');
      el('letter-title').setAttribute('aria-invalid', 'true');
      valid = false;
    }

    if (targetStatus === 'published') {
      if (isRichEmpty(payload.executive_summary)) {
        setFieldError('error-executive_summary', 'O resumo executivo é obrigatório para publicar a carta.');
        document.querySelector('.rich-editor-field[data-field="executive_summary"]')?.setAttribute('data-estado', 'erro');
        valid = false;
      }

      const hasAnySection =
        !isRichEmpty(payload.global_scenario) ||
        !isRichEmpty(payload.national_scenario) ||
        !isRichEmpty(payload.portfolio_strategy);

      if (!hasAnySection && !hasActivePdf()) {
        showError('Para publicar a carta, preencha pelo menos uma seção de texto (Cenário global, Cenário nacional ou Impacto e estratégia) ou anexe um PDF.');
        valid = false;
      }
    }

    return valid ? payload : null;
  }

  function handleSaveError(err) {
    if (err.status === 409 && err.data?.existing_id) {
      const compLabel = err.data.competence ? formatCompetenceLong(err.data.competence) : 'esta competência';
      showError(
        `Já existe uma carta cadastrada para ${compLabel}. Edite a carta existente em vez de criar outra.`,
        {
          label: 'Abrir carta existente',
          onClick: () => openEditor(err.data.existing_id),
        },
      );
      return;
    }
    showError(err.message || 'Não foi possível salvar a carta.');
  }

  async function uploadPendingPdf(letterId) {
    const fd = new FormData();
    fd.append('file', editorState.pendingFile);
    const res = await request(`/api/letters/${encodeURIComponent(letterId)}/pdf`, {
      method: 'PUT',
      body: fd,
    });
    editorState.savedPdf = res.pdf || null;
    editorState.pendingFile = null;
    editorState.removeSavedPdf = false;
  }

  async function saveLetter(targetStatus) {
    if (isBusy) return;
    clearMessage();
    const payload = validateEditor(targetStatus);
    if (!payload) return;

    setBusy(true);
    try {
      const isNew = !editorState.id;

      // Caso 1: Carta nova com PDF local anexado
      // Coreografia: criar como draft -> subir PDF -> (se targetStatus === 'published') publicar.
      // Se algum passo falhar após criar o rascunho, editorState.id permanece salvo para
      // que nova tentativa atualize a mesma carta sem gerar 409 Conflict.
      if (isNew && editorState.pendingFile) {
        const draftPayload = { ...payload, status: 'draft' };
        const created = await request('/api/letters', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(draftPayload),
        });
        editorState.id = created.letter.id;
        editorState.status = created.letter.status;

        await uploadPendingPdf(editorState.id);

        if (targetStatus === 'published') {
          const pubRes = await request(`/api/letters/${encodeURIComponent(editorState.id)}`, {
            method: 'PUT',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ ...payload, status: 'published' }),
          });
          editorState.status = pubRes.letter.status;
          await openRead(editorState.id, { push: true });
          showStatus('Carta publicada com sucesso.');
          return;
        }

        showStatus('Rascunho salvo com PDF anexado.');
        syncEditorControls();
        return;
      }

      // Caso 2: Carta nova sem PDF local
      if (isNew) {
        const created = await request('/api/letters', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(payload),
        });
        editorState.id = created.letter.id;
        editorState.status = created.letter.status;
        if (targetStatus === 'published') {
          await openRead(editorState.id, { push: true });
          showStatus('Carta publicada com sucesso.');
        } else {
          showStatus('Rascunho salvo.');
          syncEditorControls();
        }
        return;
      }

      // Caso 3: Carta existente (rascunho ou publicada)
      // Se há PDF pendente para subir, sobe antes do PUT (assim uma publicação com PDF + resumo funciona).
      if (editorState.pendingFile) {
        await uploadPendingPdf(editorState.id);
      }

      const updated = await request(`/api/letters/${encodeURIComponent(editorState.id)}`, {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      });
      editorState.status = updated.letter.status;
      editorState.savedPdf = updated.letter.pdf || null;

      // Se o usuário marcou remoção do PDF salvo, remove após o PUT (assim se adicionou texto na mesma edição, já está válido)
      if (editorState.removeSavedPdf && editorState.savedPdf) {
        await request(`/api/letters/${encodeURIComponent(editorState.id)}/pdf`, { method: 'DELETE' });
        editorState.savedPdf = null;
        editorState.removeSavedPdf = false;
      }

      if (targetStatus === 'published') {
        const msg = payload.status === 'published' && updated.letter.published_at ? 'Carta salva e publicada.' : 'Carta publicada.';
        await openRead(editorState.id, { push: true });
        showStatus(msg);
      } else {
        showStatus('Rascunho atualizado.');
        syncEditorControls();
      }
    } catch (err) {
      handleSaveError(err);
    } finally {
      setBusy(false);
    }
  }

  async function deleteDraft() {
    if (isBusy || !editorState.id || editorState.status !== 'draft') return;
    const confirmed = await window.assessorConfirm({
      title: 'Excluir rascunho?',
      message: 'Este rascunho e o eventual PDF anexado serão excluídos permanentemente. Esta ação não pode ser desfeita.',
      confirmLabel: 'Excluir rascunho',
      cancelLabel: 'Cancelar',
    });
    if (!confirmed) return;

    setBusy(true);
    clearMessage();
    try {
      await request(`/api/letters/${encodeURIComponent(editorState.id)}`, { method: 'DELETE' });
      editorState = createEmptyEditorState();
      showView('list');
      updateURL(null, true);
      showStatus('Rascunho excluído.');
      await loadList();
    } catch (err) {
      showError(err.message || 'Não foi possível excluir o rascunho.');
    } finally {
      setBusy(false);
    }
  }

  // ==================== PRÉ-VISUALIZAÇÃO (<dialog>) ====================

  function openPreviewDialog() {
    const dialog = el('letter-preview-dialog');
    const body = el('letter-preview-body');
    if (!dialog || !body) return;

    const payload = collectPayload(editorState.status);
    const pdf = currentPdfInfo();

    const article = makeEl('article', 'letter-article');
    const metaRow = makeEl('div', 'letter-meta-row');
    const titleEl = makeEl('h1');
    const summaryBox = makeEl('div', 'letter-summary-box');
    const summaryHeading = makeEl('h2', 'letter-summary-heading', 'Resumo executivo');
    const summaryContent = makeEl('div', 'rich-content');
    summaryBox.append(summaryHeading, summaryContent);
    const sectionsEl = makeEl('div', 'letter-sections');

    article.append(metaRow, titleEl, summaryBox, sectionsEl);

    buildReadArticleContent(
      {
        ...payload,
        author_name: editorState.authorName || currentUser?.name || currentUser?.email || 'Gestor',
        published_at: editorState.publishedAt,
        owner_read_at: null,
      },
      {
        targetMeta: metaRow,
        targetTitle: titleEl,
        targetSummaryBox: summaryBox,
        targetSummary: summaryContent,
        targetSections: sectionsEl,
      },
    );

    body.replaceChildren(article);

    if (pdf) {
      const pdfBox = makeEl('div', 'letter-summary-box');
      pdfBox.append(
        makeEl('h2', 'letter-summary-heading', 'PDF anexado'),
        makeEl('p', 'letter-pdf-meta', `${pdf.filename} · ${formatBytes(pdf.sizeBytes)}`),
      );
      body.append(pdfBox);
    }

    if (typeof dialog.showModal === 'function') {
      dialog.showModal();
    }
  }

  // Fallback de light-dismiss para navegadores sem closedby="any"
  if (!('closedBy' in HTMLDialogElement.prototype)) {
    const dialog = el('letter-preview-dialog');
    if (dialog) {
      const outside = (e) => {
        const r = dialog.getBoundingClientRect();
        return e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom;
      };
      let pressedOutside = false;
      dialog.addEventListener('pointerdown', (e) => { pressedOutside = outside(e); });
      dialog.addEventListener('pointerup', (e) => { if (pressedOutside && outside(e)) dialog.close(); });
    }
  }

  // ==================== EDITOR RICO (CONTENTEDITABLE) ====================

  function isInsideTag(container, tagName) {
    const sel = window.getSelection();
    if (!sel || !sel.rangeCount) return false;
    let node = sel.anchorNode;
    const upper = tagName.toUpperCase();
    while (node && node !== container) {
      if (node.nodeType === Node.ELEMENT_NODE && node.tagName === upper) return true;
      node = node.parentNode;
    }
    return false;
  }

  function updateToolbarStates(fieldWrap) {
    const body = fieldWrap.querySelector('.rich-body');
    const sel = window.getSelection();
    const active = sel && sel.rangeCount > 0 && body.contains(sel.anchorNode);

    for (const btn of fieldWrap.querySelectorAll('.rich-tool')) {
      const cmd = btn.dataset.cmd;
      let pressed = false;
      if (active) {
        if (cmd === 'blockquote') {
          pressed = isInsideTag(body, 'blockquote');
        } else {
          try { pressed = document.queryCommandState(cmd); } catch { pressed = false; }
        }
      }
      btn.setAttribute('aria-pressed', String(Boolean(pressed)));
    }
  }

  function setupRichEditors() {
    for (const fieldWrap of document.querySelectorAll('.rich-editor-field')) {
      const body = fieldWrap.querySelector('.rich-body');
      const toolbar = fieldWrap.querySelector('.rich-toolbar');
      if (!body || !toolbar) continue;

      for (const btn of toolbar.querySelectorAll('.rich-tool')) {
        // Previne perda de seleção no contenteditable ao clicar no botão da toolbar
        btn.addEventListener('mousedown', (e) => e.preventDefault());
        btn.addEventListener('click', () => {
          body.focus();
          const cmd = btn.dataset.cmd;
          if (cmd === 'blockquote') {
            if (isInsideTag(body, 'blockquote')) {
              document.execCommand('formatBlock', false, 'p');
            } else {
              document.execCommand('formatBlock', false, 'blockquote');
            }
          } else {
            document.execCommand(cmd, false, null);
          }
          updateToolbarStates(fieldWrap);
        });
      }

      // Colar apenas formatação suportada
      body.addEventListener('paste', (e) => {
        e.preventDefault();
        const html = e.clipboardData?.getData('text/html');
        const text = e.clipboardData?.getData('text/plain') || '';
        if (html) {
          const clean = sanitizeRichHTML(html);
          document.execCommand('insertHTML', false, clean);
        } else if (text) {
          document.execCommand('insertText', false, text);
        }
        updateToolbarStates(fieldWrap);
      });

      body.addEventListener('keyup', () => updateToolbarStates(fieldWrap));
      body.addEventListener('mouseup', () => updateToolbarStates(fieldWrap));
      body.addEventListener('focus', () => updateToolbarStates(fieldWrap));
    }

    document.addEventListener('selectionchange', () => {
      if (currentView !== 'editor') return;
      for (const fieldWrap of document.querySelectorAll('.rich-editor-field')) {
        updateToolbarStates(fieldWrap);
      }
    });
  }

  // ==================== EVENTOS ====================

  function bindEvents() {
    el('letters-year-filter')?.addEventListener('change', () => loadList());
    el('letters-status-filter')?.addEventListener('change', () => loadList());

    el('new-letter-btn')?.addEventListener('click', () => openEditor(null));

    el('read-back-btn')?.addEventListener('click', () => {
      clearMessage();
      showView('list');
      updateURL(null, false);
      loadList();
    });

    el('read-edit-btn')?.addEventListener('click', () => {
      if (currentReadLetter?.id) openEditor(currentReadLetter.id);
    });

    el('editor-back-btn')?.addEventListener('click', () => {
      clearMessage();
      showView('list');
      updateURL(null, false);
      loadList();
    });

    el('editor-preview-top-btn')?.addEventListener('click', openPreviewDialog);
    el('editor-preview-btn')?.addEventListener('click', openPreviewDialog);
    el('editor-save-draft-btn')?.addEventListener('click', () => saveLetter('draft'));
    el('editor-delete-btn')?.addEventListener('click', deleteDraft);

    el('letter-editor-form')?.addEventListener('submit', (e) => {
      e.preventDefault();
      saveLetter('published');
    });

    // Upload / Substituição / Remoção de PDF
    el('letter-pdf-input')?.addEventListener('change', (e) => {
      handlePdfSelection(e.target.files?.[0]);
      e.target.value = '';
    });
    el('letter-pdf-replace-input')?.addEventListener('change', (e) => {
      handlePdfSelection(e.target.files?.[0]);
      e.target.value = '';
    });

    const uploadZone = el('letter-upload-zone');
    if (uploadZone) {
      uploadZone.addEventListener('dragover', (e) => {
        e.preventDefault();
        uploadZone.classList.add('is-dragover');
      });
      uploadZone.addEventListener('dragleave', () => {
        uploadZone.classList.remove('is-dragover');
      });
      uploadZone.addEventListener('drop', (e) => {
        e.preventDefault();
        uploadZone.classList.remove('is-dragover');
        const file = e.dataTransfer?.files?.[0];
        if (file) handlePdfSelection(file);
      });
    }

    el('letter-pdf-remove-btn')?.addEventListener('click', () => {
      setFieldError('letter-pdf-error', '');
      editorState.pendingFile = null;
      if (editorState.savedPdf) {
        editorState.removeSavedPdf = true;
      }
      editorState.aiState = 'sem-pdf';
      editorState.aiError = '';
      syncPdfAndAIUI();
    });

    el('ai-extract-btn')?.addEventListener('click', runAIExtraction);

    window.addEventListener('popstate', () => {
      const id = new URLSearchParams(window.location.search).get('id');
      if (id) {
        openRead(id, { push: false });
      } else {
        showView('list');
        loadList();
      }
    });
  }

  // ==================== BOOT ====================

  async function init() {
    setupRichEditors();
    bindEvents();
    icons();

    try {
      await loadSession();
    } catch {
      return;
    }

    const deepLinkId = new URLSearchParams(window.location.search).get('id');
    if (deepLinkId) {
      await openRead(deepLinkId, { push: false });
    } else {
      showView('list');
      await loadList();
    }
  }

  init();
})();
