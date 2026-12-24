(() => {
  const userKey = 'assessor-auth-user';
  const roleLabel = role => role === 'owner' ? 'Proprietário' : 'Gestor';
  const setUser = user => {
    try {
      if (user) localStorage.setItem(userKey, JSON.stringify(user));
      else localStorage.removeItem(userKey);
    } catch {}
    const role = document.getElementById('user-role');
    const users = document.getElementById('nav-users');
    if (user && user.role) document.documentElement.dataset.userRole = user.role;
    else delete document.documentElement.dataset.userRole;
    if (role) {
      role.textContent = user ? roleLabel(user.role) : '';
      role.title = user ? `${user.name} (${user.email})` : '';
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
  const mobile = window.matchMedia('(max-width: 900px)');
  const more = document.createElement('button');
  more.type = 'button';
  more.className = 'nav-item more-toggle';
  more.innerHTML = '<i data-lucide="ellipsis-vertical"></i><span>Mais</span>';
  const menu = document.createElement('div');
  menu.id = 'more-menu';
  menu.setAttribute('aria-label', 'Mais opções');
  menu.hidden = true;
  more.setAttribute('aria-controls', menu.id);
  const heading = document.createElement('h1');
  heading.textContent = 'Mais';
  heading.tabIndex = -1;
  const options = document.createElement('div');
  menu.append(heading, options);
  const content = document.querySelector('.main-content');

  function showMore(open) {
    if (open === !menu.hidden) return;
    menu.hidden = !open;
    content.inert = open;
    document.body.classList.toggle('show-more', open);
    more.setAttribute('aria-expanded', String(open));
    if (open) {
      options.insertBefore(privacy, logout);
      window.scrollTo(0, 0);
      heading.focus();
    } else {
      sidebar.append(privacy);
    }
    if (!open && mobile.matches) more.focus({preventScroll:true});
  }
  more.addEventListener('click', () => {
    if (!menu.hidden) return history.back();
    history.pushState({more: true}, '', location.href);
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
  const extraLinks = [...nav.querySelectorAll('a')].slice(3);
  for (const link of nav.querySelectorAll('a')) {
    link.setAttribute('aria-label', link.textContent.trim());
  }
  const footer = sidebar.querySelector('.sidebar-foot');
  const theme = document.getElementById('theme-toggle');
  const privacy = document.getElementById('privacy-toggle');
  const logout = document.getElementById('logout-btn');
  function layoutMenu() {
    if (mobile.matches) {
      more.classList.toggle('active', extraLinks.some(link => link.matches('.active')));
      options.append(...extraLinks, logout, theme);
      sidebar.append(privacy);
      nav.append(more);
      sidebar.after(menu);
      if (history.state?.more) showMore(true);
    } else {
      if (!menu.hidden) showMore(false);
      nav.append(...extraLinks);
      nav.after(footer, theme, privacy);
      sidebar.append(logout);
      menu.remove();
      more.remove();
    }
    window.lucide?.createIcons();
  }
  mobile.addEventListener('change', layoutMenu);
  if (mobile.matches) layoutMenu();

  window.assessorFilters = (form, start, end, asset) => {
    const today = new Intl.DateTimeFormat('sv-SE', {timeZone:'America/Sao_Paulo'}).format(new Date());
    start.value = today.slice(0, 8) + '01';
    end.value = today;
    const clear = form.querySelector('button[type=reset]');
    const fields = [...form.querySelectorAll('input,select')];
    const initial = fields.map(field => field.value);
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
      clear.hidden = fields.every((field, i) => field.value === initial[i]) || fields.every(field => !field.value);
    }
    updateClear();
    form.addEventListener('change', () => {
      updateClear();
      form.requestSubmit();
    });
    form.addEventListener('reset', () => {
      clear.hidden = true;
      setTimeout(() => form.requestSubmit(), 0);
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
  if (privacy) {
    privacy.addEventListener('click', () => {
      queueMicrotask(() => {
        if (privacy.getAttribute('aria-pressed') === 'true') document.documentElement.dataset.privacy = '1';
        else delete document.documentElement.dataset.privacy;
      });
    });
  }
  button.addEventListener('click', () => {
    collapsed = !document.body.classList.contains('sidebar-collapsed');
    try { if (collapsed) localStorage.setItem(key, '1'); else localStorage.removeItem(key); } catch {}
    setCollapsed(collapsed);
  });
})();
