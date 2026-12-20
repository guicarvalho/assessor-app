const el = (id) => document.getElementById(id);
const safe = (value) => String(value ?? '').replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
const roleLabel = (role) => (role === 'owner' ? 'Proprietário' : 'Gestor');
const icons = () => { if (window.lucide) lucide.createIcons(); };

async function request(url, options) {
  const res = await fetch(url, options);
  if (res.status === 401) {
    window.location.href = '/login';
    throw new Error('Sessão expirada.');
  }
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
  if (isError) {
    node.innerHTML = `<p class="alert" role="alert">${safe(text)}</p>`;
  } else {
    node.innerHTML = `<p class="toast-success" role="status"><i data-lucide="circle-check"></i>${safe(text)}</p>`;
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

let currentUser = window.assessorSession?.get() || null;

async function loadSession() {
  const data = await request('/api/auth/me');
  currentUser = data.user || null;
  window.assessorSession?.set(currentUser);
  const roleNode = el('user-role');
  if (roleNode && currentUser) {
    roleNode.textContent = roleLabel(currentUser.role);
    roleNode.title = `${currentUser.name} (${currentUser.email})`;
  }
  if (currentUser && currentUser.role !== 'owner') {
    window.location.href = '/';
    throw new Error('Acesso restrito a proprietários.');
  }
}

function renderUsers(users) {
  const container = el('users-list');
  if (!container) return;
  if (!users.length) {
    container.innerHTML = '<p>Nenhum usuário cadastrado.</p>';
    return;
  }

  container.innerHTML = users.map((u) => {
    const isActive = Boolean(u.active);
    const isSelf = currentUser && currentUser.id === u.id;
    const nextRole = u.role === 'owner' ? 'manager' : 'owner';
    const nextRoleText = nextRole === 'owner' ? 'Tornar proprietário' : 'Tornar gestor';
    const statusBadge = isActive
      ? '<span class="user-badge status-active">Ativo</span>'
      : '<span class="user-badge status-inactive">Desativado</span>';
    const roleBadge = `<span class="user-badge role-${safe(u.role)}">${safe(roleLabel(u.role))}</span>`;
    const toggleActiveLabel = isActive ? 'Desativar' : 'Reativar';

    return `<article class="user-card${isActive ? '' : ' is-inactive'}" data-user-id="${safe(u.id)}">
      <div class="user-card-head">
        <div class="user-card-identity">
          <strong>${safe(u.name)}${isSelf ? ' <small class="user-self">(você)</small>' : ''}</strong>
          <span>${safe(u.email)}</span>
        </div>
        <div class="user-badges">${roleBadge}${statusBadge}</div>
      </div>
      <div class="user-card-actions">
        <button type="button" class="secondary" data-action="role" data-id="${safe(u.id)}" data-role="${safe(nextRole)}">${safe(nextRoleText)}</button>
        <button type="button" class="secondary" data-action="toggle-password" data-id="${safe(u.id)}">Redefinir senha</button>
        <button type="button" class="secondary" data-action="toggle-active" data-id="${safe(u.id)}" data-active="${isActive ? 'false' : 'true'}">${safe(toggleActiveLabel)}</button>
        <button type="button" class="danger" data-action="delete" data-id="${safe(u.id)}" data-email="${safe(u.email)}">Excluir definitivamente</button>
      </div>
      <form class="reset-password-form" data-password-form="${safe(u.id)}" hidden>
        <label>Nova senha para ${safe(u.name)}
          <input type="password" name="password" autocomplete="new-password" placeholder="Nova senha" required>
        </label>
        <div class="reset-password-actions">
          <button type="submit">Salvar senha</button>
          <button type="button" class="secondary" data-action="cancel-password" data-id="${safe(u.id)}">Cancelar</button>
        </div>
      </form>
    </article>`;
  }).join('');
  icons();
}

async function loadUsers() {
  const container = el('users-list');
  container?.setAttribute('aria-busy', 'true');
  try {
    const data = await request('/api/users');
    renderUsers(data.users || []);
  } catch (e) {
    if (container) container.innerHTML = `<p class="alert" role="alert">${safe(e.message)}</p>`;
  } finally { container?.removeAttribute('aria-busy'); }
}

el('create-user-form')?.addEventListener('submit', async (event) => {
  event.preventDefault();
  clearMessage();
  const form = event.currentTarget;
  const name = el('new-name').value.trim();
  const email = el('new-email').value.trim();
  const password = el('new-password').value;
  const role = el('new-role').value;
  if (!name || !email || !password) {
    showMessage('Preencha nome, e-mail e senha inicial.', true);
    return;
  }

  const submitBtn = form.querySelector('button[type="submit"]');
  if (submitBtn) submitBtn.disabled = true;
  try {
    await request('/api/users', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ name, email, password, role }),
    });
    form.reset();
    showMessage('Usuário cadastrado.');
    await loadUsers();
  } catch (e) {
    showMessage(e.message, true);
  } finally {
    if (submitBtn) submitBtn.disabled = false;
  }
});

el('users-list')?.addEventListener('click', async (event) => {
  const btn = event.target.closest('button[data-action]');
  if (!btn) return;
  const action = btn.dataset.action;
  const id = btn.dataset.id;

  if (action === 'toggle-password') {
    const form = el('users-list').querySelector(`form[data-password-form="${id}"]`);
    if (form) {
      form.hidden = !form.hidden;
      if (!form.hidden) form.querySelector('input[name="password"]')?.focus();
    }
    return;
  }
  if (action === 'cancel-password') {
    const form = el('users-list').querySelector(`form[data-password-form="${id}"]`);
    if (form) {
      form.reset();
      form.hidden = true;
    }
    return;
  }

  clearMessage();
  btn.disabled = true;
  try {
    if (action === 'role') {
      const role = btn.dataset.role;
      await request(`/api/users/${encodeURIComponent(id)}`, {
        method: 'PATCH',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ role }),
      });
      showMessage(`Perfil atualizado para ${roleLabel(role)}.`);
      await loadUsers();
    } else if (action === 'toggle-active') {
      const active = btn.dataset.active === 'true';
      if (!active && !window.confirm('Desativar este usuário? Ele perderá o acesso imediatamente e o e-mail continuará reservado.')) {
        return;
      }
      await request(`/api/users/${encodeURIComponent(id)}`, {
        method: 'PATCH',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ active }),
      });
      showMessage(active ? 'Usuário reativado.' : 'Usuário desativado.');
      await loadUsers();
    } else if (action === 'delete') {
      const email = btn.dataset.email || 'este usuário';
      if (!window.confirm(`Excluir definitivamente ${email}? Esta ação não pode ser desfeita e liberará o e-mail para novo cadastro.`)) {
        return;
      }
      await request(`/api/users/${encodeURIComponent(id)}`, { method: 'DELETE' });
      showMessage('Usuário excluído definitivamente.');
      await loadUsers();
    }
  } catch (e) {
    showMessage(e.message, true);
  } finally {
    btn.disabled = false;
  }
});

el('users-list')?.addEventListener('submit', async (event) => {
  const form = event.target.closest('form[data-password-form]');
  if (!form) return;
  event.preventDefault();
  clearMessage();
  const id = form.dataset.passwordForm;
  const input = form.querySelector('input[name="password"]');
  const password = input?.value || '';
  if (!password) {
    showMessage('Informe a nova senha.', true);
    return;
  }
  const submitBtn = form.querySelector('button[type="submit"]');
  if (submitBtn) submitBtn.disabled = true;
  try {
    await request(`/api/users/${encodeURIComponent(id)}/password`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ password }),
    });
    form.reset();
    form.hidden = true;
    showMessage('Senha redefinida. As sessões anteriores do usuário foram encerradas.');
  } catch (e) {
    showMessage(e.message, true);
  } finally {
    if (submitBtn) submitBtn.disabled = false;
  }
});

el('refresh-users')?.addEventListener('click', loadUsers);

el('logout-btn')?.addEventListener('click', async () => {
  window.assessorSession?.clear();
  try {
    await fetch('/api/auth/logout', { method: 'POST' });
  } finally {
    window.location.href = '/login';
  }
});

const THEME_KEY = 'assessor-theme';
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
  themeButton.innerHTML = `<i data-lucide="${dark ? 'sun' : 'moon'}"></i><span>${dark ? 'Modo claro' : 'Modo noturno'}</span>`;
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
let privacyOn = false;
try { privacyOn = localStorage.getItem('assessor-privacy') === '1'; } catch {}
function updatePrivacyControl() {
  if (!privacyButton) return;
  privacyButton.setAttribute('aria-pressed', String(privacyOn));
  privacyButton.innerHTML = `<i data-lucide="${privacyOn ? 'eye-off' : 'eye'}"></i><span>${privacyOn ? 'Privacidade ativa' : 'Modo privacidade'}</span>`;
  icons();
}
privacyButton?.addEventListener('click', () => {
  privacyOn = !privacyOn;
  try { if (privacyOn) localStorage.setItem('assessor-privacy', '1'); else localStorage.removeItem('assessor-privacy'); } catch {}
  updatePrivacyControl();
});
updatePrivacyControl();

Promise.all([currentUser ? Promise.resolve() : loadSession(), request('/api/users')]).then(([, data]) => renderUsers(data.users || [])).catch(e => { const container=el('users-list'); if(container) { container.removeAttribute('aria-busy'); container.textContent=e.message || 'Não foi possível carregar usuários.'; } });
