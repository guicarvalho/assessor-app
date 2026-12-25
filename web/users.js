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
  if (!currentUser) throw new Error('Não foi possível validar a sessão.');
  window.assessorSession?.set(currentUser);
  const roleNode = el('user-role');
  if (roleNode && currentUser) {
    roleNode.textContent = roleLabel(currentUser.role);
    roleNode.title = `${currentUser.name} (${currentUser.email})`;
  }
  if (currentUser.role !== 'owner') {
    window.location.href = '/';
    throw new Error('Acesso restrito a proprietários.');
  }
}

let users = [];
let editing = null;
const editForm = el('manage-user-form');

function userInitials(name) {
  const parts = String(name || '').trim().split(/\s+/).filter(Boolean);
  if (!parts.length) return '?';
  if (parts.length === 1) return parts[0].slice(0, 2).toUpperCase();
  return (parts[0][0] + parts[parts.length - 1][0]).toUpperCase();
}

function renderUsers() {
  const container = el('users-list');
  const countNode = el('users-count');
  if (countNode) {
    countNode.textContent = users.length
      ? `${users.length} ${users.length === 1 ? 'usuário' : 'usuários'}`
      : '';
  }
  if (!users.length) {
    container.textContent = 'Nenhum usuário cadastrado.';
    return;
  }
  container.innerHTML = users.map(user => {
    const self = currentUser.id === user.id;
    const isOwner = user.role === 'owner';
    const manage = '#gerenciar/' + encodeURIComponent(user.id);
    const avatarClass = isOwner ? 'access-avatar owner' : user.active ? 'access-avatar' : 'access-avatar muted';
    const actionHtml = self
      ? `<a class="access-action muted" href="${safe(manage)}" aria-label="Gerenciar seu acesso, ${safe(user.name)}">Você</a>`
      : user.active
        ? `<a class="access-action manage" href="${safe(manage)}" aria-label="Gerenciar acesso de ${safe(user.name)}">Gerenciar <i data-lucide="chevron-right" aria-hidden="true"></i></a>`
        : `<a class="access-action muted" href="${safe(manage)}" aria-label="Gerenciar acesso de ${safe(user.name)}, desativado">Desativado</a>`;
    return `<article class="access-row${user.active ? '' : ' is-disabled'}">
      <div class="access-user">
        <span class="${avatarClass}" aria-hidden="true">${safe(userInitials(user.name))}</span>
        <div class="access-name"><strong>${safe(user.name)}</strong><small>${safe(user.email)}</small></div>
      </div>
      <div class="access-meta">
        <span class="access-role${isOwner ? ' owner' : ''}">${roleLabel(user.role)}</span>
        ${actionHtml}
      </div>
    </article>`;
  }).join('');
  icons();
}

function showUserView() {
  const creating = location.hash === '#novo';
  editing = users.find(user => '#gerenciar/' + encodeURIComponent(user.id) === location.hash);
  const listing = !creating && !editing;
  clearMessage();
  el('list-actions').hidden = !listing;
  el('list-view').hidden = !listing;
  el('create-view').hidden = !creating;
  el('manage-user').hidden = !editing;
  const title = document.querySelector('main h1');
  title.textContent = creating ? 'Novo usuário' : editing ? 'Gerenciar usuário' : 'Usuários';
  if (!creating) el('create-user-form').reset();
  editForm.reset();
  el('change-password').open = false;
  if (editing) {
    el('self-note').hidden = editing.id !== currentUser.id;
    el('manage-name').textContent = editing.name;
    el('manage-email').textContent = editing.email;
    el('edit-role').value = editing.role;
    el('edit-role').disabled = editing.id === currentUser.id;
    el('edit-active').value = String(editing.active);
    el('edit-active').disabled = editing.id === currentUser.id;
  }
  title.tabIndex = -1;
  if (location.hash) title.focus({preventScroll:true});
  window.scrollTo(0, 0);
}

async function returnToUsers(message) {
  history.replaceState(null, '', location.pathname);
  showUserView();
  showMessage(message);
  await loadUsers();
}
window.addEventListener('hashchange', showUserView);

async function loadUsers(sessionPromise = null) {
  const container = el('users-list');
  const loadingTimer = window.setTimeout(() => container.setAttribute('aria-busy', 'true'), 150);
  try {
    const [data] = await Promise.all([request('/api/users'), sessionPromise]);
    window.clearTimeout(loadingTimer);
    users = data.users || [];
    renderUsers();
    if (location.hash.startsWith('#gerenciar/')) showUserView();
  } catch (e) {
    window.clearTimeout(loadingTimer);
    container.innerHTML = `<p class="alert" role="alert">${safe(e.message)}</p>`;
  } finally {
    window.clearTimeout(loadingTimer);
    container.removeAttribute('aria-busy');
  }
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
    await returnToUsers('Usuário cadastrado.');
  } catch (e) {
    showMessage(e.message, true);
  } finally {
    if (submitBtn) submitBtn.disabled = false;
  }
});

editForm.addEventListener('submit', async event => {
  event.preventDefault();
  const user = editing;
  if (!user) return;
  const role = el('edit-role').value;
  const active = el('edit-active').value === 'true';
  const password = el('change-password').open ? editForm.elements.password.value : '';
  if (el('change-password').open && !password) {
    showMessage('Informe a nova senha ou feche a opção de redefinição.', true);
    editForm.elements.password.focus();
    return;
  }
  const changes = {};
  if (role !== user.role) changes.role = role;
  if (active !== user.active) changes.active = active;
  if (!password && !Object.keys(changes).length) {
    location.hash = 'lista';
    return;
  }
  if (changes.active === false) {
    const ok = await window.assessorConfirm({
      title: 'Desativar acesso?',
      message: `O usuário ${user.name} perderá o acesso à carteira imediatamente.`,
      confirmLabel: 'Desativar',
    });
    if (!ok) return;
  }
  if (password && user.id === currentUser.id) {
    const ok = await window.assessorConfirm({
      title: 'Redefinir sua senha?',
      message: 'Suas sessões ativas serão encerradas e você precisará entrar novamente.',
      confirmLabel: 'Redefinir',
    });
    if (!ok) return;
  }
  clearMessage();
  const url = '/api/users/' + encodeURIComponent(user.id);
  const headers = {'Content-Type':'application/json'};
  const submit = editForm.querySelector('button[type="submit"]');
  submit.disabled = true;
  let updated = false;
  try {
    if (Object.keys(changes).length) {
      await request(url, {method:'PATCH', headers, body:JSON.stringify(changes)});
      Object.assign(user, changes);
      updated = true;
      renderUsers();
    }
    if (password) {
      await request(url + '/password', {method:'POST', headers, body:JSON.stringify({password})});
      if (user.id === currentUser.id) {
        window.assessorSession?.clear();
        location.href = '/login';
        return;
      }
    }
    await returnToUsers(password ? 'Alterações salvas. As sessões anteriores foram encerradas.' : 'Alterações salvas.');
  } catch (e) {
    showMessage(updated ? 'Acesso salvo. Falha ao redefinir a senha. ' + e.message : e.message, true);
  } finally {
    submit.disabled = false;
  }
});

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
}
privacyButton?.addEventListener('click', () => {
  privacyOn = !privacyOn;
  try { if (privacyOn) localStorage.setItem('assessor-privacy', '1'); else localStorage.removeItem('assessor-privacy'); } catch {}
  updatePrivacyControl();
});
updatePrivacyControl();

showUserView();
const bootSession = loadSession();
bootSession.catch(e => {
  showMessage(e.message, true);
});
loadUsers(bootSession).catch(e => {
  el('users-list').removeAttribute('aria-busy');
  showMessage(e.message, true);
});
