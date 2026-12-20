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
  const key = 'assessor-sidebar-collapsed';
  const setCollapsed = collapsed => {
    document.body.classList.toggle('sidebar-collapsed', collapsed);
    button.setAttribute('aria-expanded', String(!collapsed));
    button.setAttribute('aria-label', collapsed ? 'Expandir menu lateral' : 'Recolher menu lateral');
    button.innerHTML = `<i data-lucide="chevron-${collapsed ? 'right' : 'left'}"></i>`;
    if (window.lucide) lucide.createIcons();
  };
  let collapsed = false;
  try { collapsed = localStorage.getItem(key) === '1'; } catch {}
  setCollapsed(collapsed);
  button.addEventListener('click', () => {
    collapsed = !document.body.classList.contains('sidebar-collapsed');
    try { if (collapsed) localStorage.setItem(key, '1'); else localStorage.removeItem(key); } catch {}
    setCollapsed(collapsed);
  });
})();
