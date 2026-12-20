(() => {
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
