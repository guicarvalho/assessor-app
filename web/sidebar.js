(() => {
  const userKey = 'assessor-auth-user';
  const roleLabel = role => role === 'owner' ? 'Proprietário' : 'Gestor';
  const setUser = user => {
    try {
      if (user) localStorage.setItem(userKey, JSON.stringify(user));
      else localStorage.removeItem(userKey);
    } catch {}
    const role = document.getElementById('user-role');
    const sessionRole = document.getElementById('more-session-role');
    const users = document.getElementById('nav-users');
    if (user && user.role) document.documentElement.dataset.userRole = user.role;
    else delete document.documentElement.dataset.userRole;
    if (role) {
      role.textContent = user ? roleLabel(user.role) : '';
      role.title = user ? `${user.name} (${user.email})` : '';
    }
    if (sessionRole) {
      sessionRole.textContent = user ? roleLabel(user.role) : '—';
    }
    if (users) users.hidden = user?.role !== 'owner';
  };
  let cachedUser = null;
  try { cachedUser = JSON.parse(localStorage.getItem(userKey) || 'null'); } catch {}
  window.assessorSession = { get: () => cachedUser, set: user => { cachedUser = user || null; setUser(cachedUser); }, clear: () => { cachedUser = null; setUser(null); } };
  setUser(cachedUser);

  const button = document.getElementById('sidebar-toggle');
  if (!button) return;
  const sidebar = button.closest('.sidebar');
  const nav = sidebar.querySelector('.nav-list');
  const footer = sidebar.querySelector('.sidebar-foot');
  const theme = document.getElementById('theme-toggle');
  const privacy = document.getElementById('privacy-toggle');
  const logout = document.getElementById('logout-btn');
  const content = document.querySelector('.main-content');
  const mobile = window.matchMedia('(max-width: 900px)');

  // Subtítulos dos itens secundários exibidos no menu Mais no mobile.
  const moreSubtitles = {
    '/movements': 'Compras, vendas e histórico',
    '/income': 'Dividendos, rendimentos e JCP',
    '/letters': 'Análises mensais do gestor e PDFs',
    '/users': 'Acessos e permissões da carteira',
  };

  // Wrapper de ações rápidas no topo mobile (tema + privacidade).
  const topActions = document.createElement('div');
  topActions.className = 'mobile-top-actions';

  // Botão "Mais" na barra inferior mobile.
  const more = document.createElement('button');
  more.type = 'button';
  more.className = 'nav-item more-toggle';
  more.innerHTML = '<i data-lucide="ellipsis-vertical"></i><span>Mais</span>';

  // Estrutura do menu Mais (apenas navegação secundária, sessão e sair).
  const menu = document.createElement('div');
  menu.id = 'more-menu';
  menu.setAttribute('aria-label', 'Mais opções');
  menu.hidden = true;
  more.setAttribute('aria-controls', menu.id);

  const headingWrap = document.createElement('header');
  headingWrap.className = 'more-header';
  const heading = document.createElement('h1');
  heading.textContent = 'Mais';
  heading.tabIndex = -1;
  const subtitle = document.createElement('p');
  subtitle.className = 'more-subtitle';
  subtitle.textContent = 'Outras áreas da plataforma e sessão';
  headingWrap.append(heading, subtitle);

  const navLabel = document.createElement('div');
  navLabel.className = 'more-section-label';
  navLabel.textContent = 'Navegação';

  const options = document.createElement('div');
  options.className = 'more-nav-card';

  const sessionLabel = document.createElement('div');
  sessionLabel.className = 'more-section-label';
  sessionLabel.textContent = 'Sessão';

  const sessionCard = document.createElement('div');
  sessionCard.className = 'more-session';
  const sessionLeft = document.createElement('span');
  sessionLeft.append(document.createTextNode('Perfil: '));
  const sessionRole = document.createElement('b');
  sessionRole.id = 'more-session-role';
  sessionRole.textContent = cachedUser ? roleLabel(cachedUser.role) : '—';
  sessionLeft.append(sessionRole);
  const versionText = document.createElement('span');
  versionText.textContent = footer?.querySelector('.app-version')?.textContent || 'v0.3.0';
  sessionCard.append(sessionLeft, versionText);

  const logoutWrap = document.createElement('div');
  logoutWrap.className = 'more-logout-wrap';

  menu.append(headingWrap, navLabel, options, sessionLabel, sessionCard, logoutWrap);

  // Modal de confirmação de saída (compartilhado entre todas as páginas).
  let logoutDialog = document.getElementById('confirm-logout-dialog');
  if (!logoutDialog) {
    logoutDialog = document.createElement('dialog');
    logoutDialog.id = 'confirm-logout-dialog';
    logoutDialog.className = 'confirm-dialog confirm-logout-dialog';
    logoutDialog.setAttribute('aria-labelledby', 'confirm-logout-title');
    logoutDialog.innerHTML = [
      '<div class="confirm-logout-icon" aria-hidden="true"><i data-lucide="log-out"></i></div>',
      '<h2 id="confirm-logout-title" class="dialog-title">Sair da conta?</h2>',
      '<p class="dialog-text">Você precisará entrar novamente com seu e-mail e senha para acessar a carteira.</p>',
      '<form method="dialog" class="dialog-actions">',
      '  <button type="submit" value="cancel" class="secondary" autofocus>Cancelar</button>',
      '  <button type="submit" value="logout" class="danger">Sair</button>',
      '</form>',
    ].join('');
    document.body.appendChild(logoutDialog);
  }

  window.assessorConfirm = ({ title, message, confirmLabel = 'Confirmar', cancelLabel = 'Cancelar' }) => {
    let dialog = document.getElementById('assessor-confirm-dialog');
    if (!dialog) {
      dialog = document.createElement('dialog');
      dialog.id = 'assessor-confirm-dialog';
      dialog.className = 'confirm-dialog';
      dialog.setAttribute('aria-labelledby', 'assessor-confirm-title');
      dialog.innerHTML = [
        '<h2 id="assessor-confirm-title" class="dialog-title"></h2>',
        '<p id="assessor-confirm-text" class="dialog-text"></p>',
        '<form method="dialog" class="dialog-actions">',
        '  <button type="submit" value="cancel" class="secondary" autofocus></button>',
        '  <button type="submit" value="confirm" class="danger"></button>',
        '</form>',
      ].join('');
      document.body.appendChild(dialog);
    }
    if (typeof dialog.showModal !== 'function') {
      return Promise.resolve(window.confirm(`${title}\n${message}`));
    }
    dialog.querySelector('#assessor-confirm-title').textContent = title;
    dialog.querySelector('#assessor-confirm-text').textContent = message;
    dialog.querySelector('button[value="cancel"]').textContent = cancelLabel;
    dialog.querySelector('button[value="confirm"]').textContent = confirmLabel;
    dialog.returnValue = '';
    return new Promise(resolve => {
      dialog.addEventListener('close', () => {
        const ok = dialog.returnValue === 'confirm';
        dialog.returnValue = '';
        resolve(ok);
      }, { once: true });
      dialog.showModal();
    });
  };

  function confirmLogout() {
    if (!logoutDialog || typeof logoutDialog.showModal !== 'function') {
      return Promise.resolve(window.confirm('Sair da conta? Você precisará entrar novamente com seu e-mail e senha.'));
    }
    logoutDialog.returnValue = '';
    window.lucide?.createIcons();
    return new Promise(resolve => {
      const onClose = () => {
        const confirmed = logoutDialog.returnValue === 'logout';
        logoutDialog.returnValue = '';
        resolve(confirmed);
      };
      logoutDialog.addEventListener('close', onClose, { once: true });
      logoutDialog.showModal();
    });
  }

  if (logout) {
    logout.addEventListener('click', async event => {
      event.preventDefault();
      event.stopImmediatePropagation();
      const confirmed = await confirmLogout();
      if (!confirmed) return;
      window.assessorSession?.clear();
      try {
        await fetch('/api/auth/logout', { method: 'POST' });
      } finally {
        window.location.href = '/login';
      }
    }, true);
  }

  const extraLinks = [...nav.querySelectorAll('a')].slice(3);
  for (const link of nav.querySelectorAll('a')) {
    link.setAttribute('aria-label', link.textContent.trim());
  }

  function decorateMoreLink(link) {
    if (link.dataset.moreDecorated === '1') return;
    const href = link.getAttribute('href') || '';
    const textSpan = link.querySelector('span');
    const titleText = textSpan ? textSpan.textContent.trim() : link.textContent.trim();
    const icon = link.querySelector('i, svg');
    if (icon) {
      const icoWrap = document.createElement('span');
      icoWrap.className = 'more-ico';
      icoWrap.setAttribute('aria-hidden', 'true');
      icoWrap.append(icon);
      link.prepend(icoWrap);
    }
    if (textSpan) {
      const textWrap = document.createElement('span');
      textWrap.className = 'more-text';
      const titleEl = document.createElement('b');
      titleEl.textContent = titleText;
      textWrap.append(titleEl);
      const subText = moreSubtitles[href];
      if (subText) {
        const subEl = document.createElement('small');
        subEl.textContent = subText;
        textWrap.append(subEl);
      }
      textSpan.replaceWith(textWrap);
    }
    const chev = document.createElement('i');
    chev.setAttribute('data-lucide', 'chevron-right');
    chev.setAttribute('aria-hidden', 'true');
    chev.className = 'more-chev';
    link.append(chev);
    link.dataset.moreDecorated = '1';
  }

  function restoreMoreLink(link) {
    if (link.dataset.moreDecorated !== '1') return;
    const icoWrap = link.querySelector('.more-ico');
    if (icoWrap) {
      const icon = icoWrap.firstElementChild;
      if (icon) icoWrap.replaceWith(icon);
      else icoWrap.remove();
    }
    const textWrap = link.querySelector('.more-text');
    if (textWrap) {
      const titleText = textWrap.querySelector('b')?.textContent || link.getAttribute('aria-label') || '';
      const span = document.createElement('span');
      span.textContent = titleText;
      textWrap.replaceWith(span);
    }
    link.querySelector('.more-chev')?.remove();
    delete link.dataset.moreDecorated;
  }

  function showMore(open) {
    if (open === !menu.hidden) return;
    menu.hidden = !open;
    if (content) content.inert = open;
    document.body.classList.toggle('show-more', open);
    more.setAttribute('aria-expanded', String(open));
    if (open) {
      window.scrollTo(0, 0);
      heading.focus();
      window.lucide?.createIcons();
    }
    if (!open && mobile.matches) more.focus({ preventScroll: true });
  }

  more.addEventListener('click', () => {
    if (!menu.hidden) return history.back();
    history.pushState({ more: true }, '', location.href);
    showMore(true);
  });

  function restoreMenu() {
    showMore(mobile.matches && history.state?.more === true);
  }
  window.addEventListener('popstate', restoreMenu);
  window.addEventListener('pageshow', restoreMenu);
  menu.addEventListener('keydown', event => {
    if (event.key === 'Escape') history.back();
  });

  function layoutMenu() {
    if (mobile.matches) {
      more.classList.toggle('active', extraLinks.some(link => link.matches('.active')));
      for (const link of extraLinks) decorateMoreLink(link);
      options.append(...extraLinks);
      if (logout) {
        const logoutLabel = logout.querySelector('span');
        if (logoutLabel) logoutLabel.textContent = 'Sair da conta';
        logoutWrap.append(logout);
      }
      if (theme) topActions.append(theme);
      if (privacy) topActions.append(privacy);
      sidebar.append(topActions);
      nav.append(more);
      sidebar.after(menu);
      if (history.state?.more) showMore(true);
    } else {
      if (!menu.hidden) showMore(false);
      for (const link of extraLinks) restoreMoreLink(link);
      nav.append(...extraLinks);
      if (footer) nav.after(footer);
      if (theme) sidebar.append(theme);
      if (privacy) sidebar.append(privacy);
      if (logout) {
        const logoutLabel = logout.querySelector('span');
        if (logoutLabel) logoutLabel.textContent = 'Sair';
        sidebar.append(logout);
      }
      topActions.remove();
      menu.remove();
      more.remove();
    }
    window.lucide?.createIcons();
  }
  mobile.addEventListener('change', layoutMenu);
  if (mobile.matches) layoutMenu();

  window.assessorFilters = (form, start, end, asset) => {
    start.value = '';
    end.value = '';
    const clear = form.querySelector('button[type=reset]');
    const fields = [...form.querySelectorAll('input,select')];
    if (asset) {
      const params = new URLSearchParams(location.search);
      if (params.has('from')) start.value = params.get('from');
      if (params.has('to')) end.value = params.get('to');
      asset.value = params.get('asset') || '';
      if (params.has('from') || params.has('to') || params.has('asset')) {
        form.addEventListener('submit', () => {
          params.set('from', start.value);
          params.set('to', end.value);
          params.set('asset', asset.value.trim());
          history.replaceState(history.state, '', '?' + params);
        });
      }
    }
    function updateClear() {
      clear.hidden = fields.every(field => !field.value.trim());
    }
    updateClear();
    form.addEventListener('input', updateClear);
    form.addEventListener('change', () => {
      updateClear();
      form.requestSubmit();
    });
    form.addEventListener('reset', () => {
      clear.hidden = true;
      setTimeout(() => {
        updateClear();
        form.requestSubmit();
      }, 0);
    });
  };

  const key = 'assessor-sidebar-collapsed';
  const setCollapsed = collapsed => {
    document.body.classList.toggle('sidebar-collapsed', collapsed);
    if (collapsed) document.documentElement.dataset.sidebarCollapsed = '1';
    else delete document.documentElement.dataset.sidebarCollapsed;
    button.setAttribute('aria-expanded', String(!collapsed));
    button.setAttribute('aria-label', collapsed ? 'Expandir menu lateral' : 'Recolher menu lateral');
  };
  let collapsed = false;
  try { collapsed = localStorage.getItem(key) === '1'; } catch {}
  setCollapsed(collapsed);
  requestAnimationFrame(() => requestAnimationFrame(() => document.documentElement.classList.remove('sidebar-boot')));
  if (theme) {
    theme.addEventListener('click', () => {
      document.documentElement.classList.add('sidebar-boot');
      requestAnimationFrame(() => requestAnimationFrame(() => document.documentElement.classList.remove('sidebar-boot')));
    }, true);
  }
  function syncPrivacyState() {
    if (!privacy) return;
    const isPrivate = privacy.getAttribute('aria-pressed') === 'true';
    if (isPrivate) document.documentElement.dataset.privacy = '1';
    else delete document.documentElement.dataset.privacy;
    privacy.setAttribute('aria-label', isPrivate ? 'Mostrar valores' : 'Modo privacidade');
    privacy.title = isPrivate ? 'Mostrar valores' : 'Modo privacidade';
  }
  if (privacy) {
    let initialPrivacy = false;
    try { initialPrivacy = localStorage.getItem('assessor-privacy') === '1'; } catch {}
    privacy.setAttribute('aria-pressed', String(initialPrivacy));
    syncPrivacyState();
    new MutationObserver(syncPrivacyState).observe(privacy, {
      attributes: true,
      attributeFilter: ['aria-pressed'],
    });
  }
  button.addEventListener('click', () => {
    collapsed = !document.body.classList.contains('sidebar-collapsed');
    try { if (collapsed) localStorage.setItem(key, '1'); else localStorage.removeItem(key); } catch {}
    setCollapsed(collapsed);
  });
})();
