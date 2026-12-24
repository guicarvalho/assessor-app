(() => {
  function enhancePasswordInputs(root = document) {
    const inputs = root.querySelectorAll('input[type="password"]');
    for (const input of inputs) {
      if (input.dataset.passwordToggleBound === '1') continue;
      input.dataset.passwordToggleBound = '1';

      const wrap = document.createElement('span');
      wrap.className = 'password-field';
      input.parentNode.insertBefore(wrap, input);
      wrap.appendChild(input);

      const btn = document.createElement('button');
      btn.type = 'button';
      btn.className = 'password-toggle';
      btn.setAttribute('aria-label', 'Mostrar senha');
      btn.setAttribute('aria-pressed', 'false');
      btn.title = 'Mostrar senha';
      btn.innerHTML =
        '<i class="pw-icon-show" data-lucide="eye" aria-hidden="true"></i>' +
        '<i class="pw-icon-hide" data-lucide="eye-off" aria-hidden="true"></i>' +
        '<span class="pw-label">Mostrar</span>';

      btn.addEventListener('click', () => {
        const show = input.type === 'password';
        input.type = show ? 'text' : 'password';
        btn.setAttribute('aria-pressed', String(show));
        const label = show ? 'Ocultar senha' : 'Mostrar senha';
        btn.setAttribute('aria-label', label);
        btn.title = label;
        const text = btn.querySelector('.pw-label');
        if (text) text.textContent = show ? 'Ocultar' : 'Mostrar';
        input.focus({ preventScroll: true });
      });

      wrap.appendChild(btn);
    }
    window.lucide?.createIcons();
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', () => enhancePasswordInputs());
  } else {
    enhancePasswordInputs();
  }
})();
