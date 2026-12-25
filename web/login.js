const form = document.getElementById('login-form');
const emailInput = document.getElementById('email');
const passwordInput = document.getElementById('password');
const errorBox = document.getElementById('login-error');
const submitBtn = document.getElementById('login-submit');

function showError(message) {
  errorBox.textContent = message;
  errorBox.hidden = false;
}

function clearError() {
  errorBox.textContent = '';
  errorBox.hidden = true;
}

function setSubmitState(loading) {
  submitBtn.disabled = loading;
  if (loading) {
    submitBtn.textContent = 'Entrando…';
  } else {
    submitBtn.innerHTML = '<i data-lucide="log-in" aria-hidden="true"></i><span>Entrar</span>';
    window.lucide?.createIcons();
  }
}

form?.addEventListener('submit', async (event) => {
  event.preventDefault();
  clearError();

  const email = emailInput.value.trim();
  const password = passwordInput.value;
  if (!email || !password) {
    showError('Informe e-mail e senha para entrar.');
    return;
  }

  setSubmitState(true);
  try {
    const res = await fetch('/api/auth/login', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ email, password }),
    });
    const text = await res.text();
    let data = {};
    try {
      data = text ? JSON.parse(text) : {};
    } catch {
      data = {};
    }
    if (!res.ok) {
      showError(data.error || 'E-mail ou senha inválidos.');
      return;
    }
    try { localStorage.setItem('assessor-auth-user', JSON.stringify(data.user)); } catch {}
    window.location.href = '/';
  } catch {
    showError('Não foi possível conectar ao servidor.');
  } finally {
    setSubmitState(false);
  }
});
