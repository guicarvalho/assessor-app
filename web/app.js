const el = id => document.getElementById(id);
const safe = value => String(value ?? 'Não informado').replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
const categoryLabel = value => ({'ações':'Ações','fiis':'FIIs','etfs':'ETFs','etfs internacionais':'ETFs internacionais','cdbs':'CDBs','títulos públicos':'Títulos públicos','fundos':'Fundos','stocks':'Stocks','reits':'REITs','bonds':'Bonds','outros':'Outros'}[String(value||'').trim().toLocaleLowerCase('pt-BR')] || String(value||'Não informado').trim());
const categoryKey = value => ({'ações':'equities','fiis':'fiis','etfs':'etfs','etfs internacionais':'intl-etfs','cdbs':'cdbs','títulos públicos':'bonds','fundos':'funds','stocks':'stocks','reits':'reits','bonds':'us-bonds','outros':'other'}[String(value||'').trim().toLocaleLowerCase('pt-BR')] || 'other');
const categoryIcon = value => ({equities:'chart-no-axes-combined',fiis:'building-2',etfs:'chart-no-axes-column-increasing','intl-etfs':'globe',cdbs:'badge-dollar-sign',bonds:'landmark',funds:'briefcase-business',stocks:'trending-up',reits:'building','us-bonds':'scroll-text',other:'shapes'}[categoryKey(value)]);
const money = value => value == null ? 'Pendente' : Number(value).toLocaleString('pt-BR', {style:'currency',currency:'BRL'});
const PRIVACY_KEY = 'assessor-privacy';
const MASK = 'R$ ••••';
let privacyOn = false;
try { privacyOn = localStorage.getItem(PRIVACY_KEY) === '1'; } catch(e) {}
const displayMoney = value => { if (value == null) return money(value); return privacyOn ? MASK : money(value); };
const secondaryMoney = value => displayMoney(value).replace(/,00$/, '');
const displayOriginal = (currency, value) => { if (value == null || String(value).trim() === '') return `${safe(currency)} ${safe(value)}`; return privacyOn ? MASK : `${safe(currency)} ${safe(value)}`; };
const csvCell = value => { const s = String(value ?? ''); return /[;"\r\n]/.test(s) ? `"${s.replace(/"/g, '""')}"` : s; };
function downloadExtractedCSV(rows) {
  const cols = ['data_base','instituicao','conta','ativo_id','ativo','classe','moeda','valor_mercado','emissor','pais','quantidade','preco_medio'];
  const content = [cols.join(';'), ...rows.map(r => cols.map(c => csvCell(r[c])).join(';'))].join('\n');
  const url = URL.createObjectURL(new Blob([content], {type:'text/csv;charset=utf-8'}));
  const a = document.createElement('a');
  a.href = url;
  a.download = 'carteira-extraida.csv';
  document.body.appendChild(a);
  a.click();
  a.remove();
  URL.revokeObjectURL(url);
}
function categoryColor(value) {
  const style = getComputedStyle(document.documentElement);
  const label = String(value).trim().toLocaleLowerCase('pt-BR');
  const key = {'renda fixa':'fixed', 'fundos imobiliários':'fiis'}[label] || categoryKey(value);
  return style.getPropertyValue(`--category-chart-${key}`).trim() || '#68756d';
}
async function request(url, options) { const r = await fetch(url, options); if (r.status === 401) { window.location.href = '/login'; throw new Error('Sessão expirada.'); } const text = await r.text(); let d = {}; try { d = text ? JSON.parse(text) : {}; } catch { if (!r.ok) throw new Error(text || 'Não foi possível concluir a operação.'); throw new Error('Resposta inválida do servidor.'); } if (!r.ok) throw new Error(d.error || d.message || 'Não foi possível concluir a operação.'); return d; }
let currentUser = null;
const roleLabel = role => role === 'owner' ? 'Proprietário' : 'Gestor';
async function loadSession() {
  try {
    const d = await request('/api/auth/me');
    currentUser = d.user || null;
    window.assessorSession?.set(currentUser);
    if (!currentUser) return;
    const roleNode = el('user-role');
    if (roleNode) {
      roleNode.textContent = roleLabel(currentUser.role);
      roleNode.title = `${currentUser.name} (${currentUser.email})`;
    }
    const isOwner = currentUser.role === 'owner';
    const navUsers = el('nav-users');
    if (navUsers) navUsers.hidden = !isOwner;
    const openImport = el('open-import');
    if (openImport) openImport.hidden = !isOwner;
  } catch (e) {
    // 401 already triggers redirect inside request()
  }
}
el('logout-btn')?.addEventListener('click', async () => {
  window.assessorSession?.clear();
  try { await fetch('/api/auth/logout', { method: 'POST' }); } finally { window.location.href = '/login'; }
});
function icons() { if (window.lucide) lucide.createIcons(); }
async function dates(requestId) {
  const select=el('date');
  if(!select || select.tagName!=='SELECT') return;
  const d=await request('/api/dates');
  if (requestId != null && requestId !== portfolioRequest) return;
  const list=Array.isArray(d)?d:d.dates||[];
  const seenMonths=new Set();
  const options=[];
  for(const x of list){
    const ym=String(x).slice(0,7);
    if(seenMonths.has(ym)) continue;
    seenMonths.add(ym);
    const [year,month]=ym.split('-');
    const monthLabel = year && month ? new Date(x+'T12:00:00Z').toLocaleDateString('pt-BR', {month:'short',year:'numeric',timeZone:'UTC'}).replace('. de ', ' ') : x;
    const label = monthLabel.charAt(0).toUpperCase() + monthLabel.slice(1);
    options.push(`<option value="${safe(x)}">${safe(label)}</option>`);
  }
  const current = select.value;
  select.innerHTML = '<option value="">Mais recente</option>' + options.join('');
  if (options.length) {
    select.options[0].textContent = select.options[1].textContent;
    select.options[0].dataset.latest = select.options[1].value;
    select.options[0].title = 'Mais recente';
    select.remove(1);
  }
  if(current && [...select.options].some(o=>o.value===current)) select.value=current;
}
function error(e) { const target=(importPanel&&!importPanel.hidden&&el('import-message'))||el('message'); if(target) target.innerHTML = `<p class="alert" role="alert">${safe(e.message)}</p>`; }
let historyInstance = null;
let lastHistoryPoints = null;
let lastPortfolioView = null;
function chartTheme(){
  const style=getComputedStyle(document.documentElement);
  const v=(name,fallback)=>style.getPropertyValue(name).trim()||fallback;
  const dark=document.documentElement.dataset.theme==='dark';
  return {
    dark,
    text:v('--muted',dark?'#b4bbae':'#60675c'),
    grid:v('--line',dark?'#343a31':'#e8ebe5'),
    accent:v('--focus-ring',dark?'#b8fa37':'#4b9200'),
    accentFillTop:dark?'color-mix(in srgb, #b8fa37 22%, transparent)':'color-mix(in srgb, #4b9200 22%, transparent)',
    accentFillBottom:'transparent',
    pointBorder:v('--paper',dark?'#1d211b':'#ffffff'),
    tooltipBg:dark?v('--panel','#1d211b'):v('--ink','#171a16'),
    tooltipBorder:dark?v('--edge','#343a31'):v('--ink','#171a16'),
    tooltipText:v('--light','#edf0e9')
  };
}
function baseTooltip(theme){
  return {
    backgroundColor:theme.tooltipBg,
    titleColor:theme.tooltipText,
    bodyColor:theme.tooltipText,
    borderColor:theme.tooltipBorder,
    borderWidth:1,
    padding:10,
    cornerRadius:8,
    displayColors:true,
    titleFont:{family:"'DM Sans', sans-serif",size:12,weight:'600'},
    bodyFont:{family:"'DM Sans', sans-serif",size:13,weight:'600'}
  };
}
function renderAllocationChart(classes){
  const bar=el('allocation-bar');
  if(!bar)return;
  const valid=(classes||[]).filter(x=>Number(x.value_brl)>0);
  bar.hidden = !valid.length;
  if (!valid.length) { bar.replaceChildren(); return; }
  const total = valid.reduce((sum, x) => sum + Number(x.value_brl), 0);
  bar.innerHTML = valid.map(x => `<span style="width:${Number(x.value_brl) / total * 100}%;background:${categoryColor(x.label)}" title="${safe(categoryLabel(x.label))}: ${secondaryMoney(x.value_brl)}"></span>`).join('');
}
function renderInstitutionChart(data) {
  const target=el('institution-chart');
  if(!target)return;
  const groups = (data?.groups || [])
    .filter(x => x.dimension === 'instituicao')
    .sort((a, b) => Number(b.value_brl) - Number(a.value_brl));
  if(!groups.length){target.innerHTML='<p class="chart-empty">Não há valores convertidos por instituição nesta data.</p>';return;}
  const max = Number(groups[0].value_brl);
  const note = data.complete ? '' : '<p class="chart-note">Subtotal convertido; a carteira está parcial.</p>';
  target.innerHTML = note + '<ul class="institution-list">' + groups.map(x => {
    const width = max ? Math.max(0, Number(x.value_brl)) / max * 100 : 0;
    return `<li>
      <span class="institution-name">${safe(x.label)}</span>
      <span class="institution-track" aria-hidden="true"><i style="width:${width}%"></i></span>
      <span class="institution-amount"><strong>${secondaryMoney(x.value_brl)}</strong></span>
    </li>`;
  }).join('') + '</ul>';
}
async function historyChart(date, requestId) {
  const target=el('history-chart');
  if(!target)return;
  target.setAttribute('aria-busy','true');
  try {
    const result=await request('/api/portfolio/history'+(date?`?to=${encodeURIComponent(date)}`:''));
    if(requestId!==portfolioRequest)return;
    renderHistoryChart(result);
  } catch(e) {
    if(requestId!==portfolioRequest)return;
    lastHistoryPoints = null;
    historyInstance?.destroy();
    historyInstance = null;
    el('history-period').textContent = '';
    target.innerHTML='<p class="chart-empty">Não foi possível carregar o histórico. Tente atualizar a carteira.</p>';
  } finally { if(requestId===portfolioRequest)target.removeAttribute('aria-busy'); }
}
function renderHistoryChart(points) {
  lastHistoryPoints=points;
  const target=el('history-chart');
  if(!target)return;
  historyInstance?.destroy();
  historyInstance = null;
  const period = el('history-period');
  period.textContent = '';
  if (privacyOn) {
    target.innerHTML = '<p class="chart-empty">Valores ocultos pelo modo privacidade.</p>';
    return;
  }
  const values = (points || []).map(p => p.complete && p.value_brl != null && Number.isFinite(Number(p.value_brl)) ? Number(p.value_brl) : null);
  if (values.filter(v => v !== null).length < 2) {
    target.innerHTML='<p class="chart-empty">Histórico insuficiente. São necessárias duas datas com conversão completa.</p>';
    return;
  }
  const dates = points.map(p => new Date(p.data_base + 'T12:00:00Z'));
  const month = new Intl.DateTimeFormat('pt-BR', {month:'short', timeZone:'UTC'});
  const labels = dates.map(d => month.format(d).replace('.', '').replace(/^./, c => c.toUpperCase()));
  const repeatedMonth = new Set(points.map(p => p.data_base.slice(0, 7))).size < points.length;
  const periodFormat = new Intl.DateTimeFormat('pt-BR', {month:'short', year:'numeric', timeZone:'UTC'});
  const last = dates.length - 1;
  period.textContent = dates[0].getUTCFullYear() === dates[last].getUTCFullYear() && !repeatedMonth
    ? `${labels[0]} – ${labels[last]} ${dates[last].getUTCFullYear()}`
    : periodFormat.formatRange(dates[0], dates[last]);
  const rows = points.map((p, i) => `<div class="line"><time datetime="${safe(p.data_base)}">${dates[i].toLocaleDateString('pt-BR',{timeZone:'UTC'})}</time><b>${values[i] === null ? 'Conversão incompleta' : secondaryMoney(p.value_brl)}</b></div>`);
  const note = values.includes(null) ? '<p class="chart-note">Datas sem conversão completa não entram no traçado.</p>' : '';
  target.innerHTML = (window.Chart ? '<div class="chart-canvas-wrap history-canvas-wrap"><canvas aria-hidden="true"></canvas></div>' : '') +
    note + `<details ${window.Chart ? '' : 'open'}><summary>Ver valores por mês <i class="accordion-chevron" data-lucide="chevron-down" aria-hidden="true"></i></summary>${rows.join('')}</details>`;
  if (!window.Chart) return;

  const compact = new Intl.NumberFormat('pt-BR', {notation:'compact', maximumFractionDigits:1});
  const precise = new Intl.NumberFormat('pt-BR', {maximumFractionDigits:2});
  const canvas=target.querySelector('canvas');
  const ctx2d=canvas.getContext('2d');
  const theme=chartTheme();
  const grad=ctx2d.createLinearGradient(0,32,0,canvas.parentElement.clientHeight - 40);
  grad.addColorStop(0,theme.dark?'rgba(184,250,55,0.22)':'rgba(75,146,0,0.22)');
  grad.addColorStop(1,'rgba(75,146,0,0.0)');
  historyInstance = new Chart(canvas,{
    type:'line',
    data:{
      labels:repeatedMonth ? dates.map(d => d.toLocaleDateString('pt-BR', {timeZone:'UTC'})) : labels,
      datasets:[{
        label:'Patrimônio',
        data:values,
        borderColor:theme.accent,
        backgroundColor:grad,
        borderWidth:3,
        tension:0,
        fill:true,
        spanGaps:false,
        pointRadius:points.length > 24 ? 0 : 4,
        pointHoverRadius:6,
        pointBackgroundColor:theme.accent,
        pointHoverBackgroundColor:theme.accent,
        pointBorderColor:theme.pointBorder,
        pointBorderWidth:2
      }]
    },
    options:{
      animation:false,
      responsive:true,
      maintainAspectRatio:false,
      layout:{padding:{top:32,right:14,bottom:8}},
      interaction:{mode:'index',intersect:false},
      plugins:{
        legend:{display:false},
        tooltip:{
          ...baseTooltip(theme),
          displayColors:false,
          callbacks:{
            title:items=>dates[items[0].dataIndex].toLocaleDateString('pt-BR',{timeZone:'UTC'}),
            label:ctx=>ctx.raw==null?'Conversão incompleta':displayMoney(ctx.raw)
          }
        }
      },
      scales:{
        x:{
          grid:{display:false,tickLength:12},
          border:{display:false},
          ticks:{color:theme.text,font:{size:12,family:"DM Sans"},padding:3,maxRotation:0,autoSkip:true,maxTicksLimit:repeatedMonth ? 3 : 6}
        },
        y:{
          grid:{color:theme.grid,drawTicks:false},
          afterFit(scale) { scale.width = Math.max(60, scale.width + 12); },
          border:{display:false},
          ticks: {
            color: theme.text,
            font: { size: 12, family: "DM Sans" },
            align: "center",
            crossAlign: "far",
            padding: 0,
            maxTicksLimit: 4,
            precision: 2,
            callback(value, index, ticks) {
              const labels = ticks.map(t => compact.format(t.value));
              return new Set(labels).size < ticks.length ? precise.format(value) : labels[index];
            }
          }
        }
      }
    }
  });
}
function renderPortfolioView({data:d,data_base,warnings}) {
  const warningsList = warnings || [];
  const positions = d.positions || [];
  const pending = positions.filter(p => p.value_brl == null).length;
  const converted = positions.length - pending;
  const isOverview = Boolean(document.querySelector('[data-page="overview"]'));
  const partialLink = isOverview ? '<a class="text-link conversion-link" href="/positions">Ver carteira <i data-lucide="arrow-up-right" aria-hidden="true"></i></a>' : '';
  const partial = d.complete || !pending ? '' : `<div class="conversion-alert" role="status"><i data-lucide="triangle-alert" aria-hidden="true"></i><div><strong>${pending} ${pending === 1 ? 'ativo aguarda' : 'ativos aguardam'} conversão.</strong><p class="conversion-note">O subtotal inclui apenas ${converted} de ${positions.length} ativos já convertidos.</p>${partialLink}</div></div>`;
  const date = new Date(data_base+'T00:00:00');
  const label = Number.isFinite(date.getTime()) ? date.toLocaleDateString('pt-BR') : 'Data indisponível';
  const meta = `${label} · ${positions.length} ${positions.length===1?'ativo':'ativos'}`;
  const alertHtml = warningsList.length ? `<details class="summary-alerts"><summary><i data-lucide="circle-alert" aria-hidden="true"></i>${warningsList.length} ${warningsList.length===1?'aviso':'avisos'}</summary></details><div class="summary-alerts-pop">${warningsList.map(w=>`<p>${safe(w.message || w)}</p>`).join('')}</div>` : '';
  if (d.complete && d.total_brl != null && Number.isFinite(date.getTime())) {
    lastBalance = {total:d.total_brl, date:label};
  }
  if (el('total-title')) el('total-title').textContent = d.complete ? 'Patrimônio total' : 'Subtotal convertido';
  if(el('summary')) el('summary').innerHTML = `<strong>${displayMoney(d.complete ? d.total_brl : d.known_subtotal_brl)}</strong><div class="summary-meta"><span>${meta}</span>${alertHtml}</div>${partial}`;
  if (privacyOn && el('show-amounts')) {
    el('summary').innerHTML = '<p>Valores ocultos pelo modo privacidade.</p>';
  }
  const groups = d.groups || [];
  const classes = groups.filter(x => x.dimension === 'classe')
    .sort((a,b) => Number(b.value_brl) - Number(a.value_brl));
  if(el('groups')) {
    const bar=el('allocation-bar');
    if(bar) bar.setAttribute('aria-label',classes.map(x=>`${categoryLabel(x.label)}: ${x.percent??'—'}%`).join(', '));
    el('groups').innerHTML = classes.length ? classes.map(x => `
      <div class="legend-item" style="--swatch:${categoryColor(x.label)}">
        <span>${safe(categoryLabel(x.label))}</span>
        <b>${x.percent == null ? '—' : safe(x.percent) + '%'}</b>
        <strong>${secondaryMoney(x.value_brl)}</strong>
      </div>`).join('') : '<p class="chart-empty">Sem valores convertidos por classe nesta data.</p>';
    renderAllocationChart(classes);
  }
  if(el('positions-content')) {
    if(!positions.length){el('positions-content').innerHTML='<p>Nenhuma posição encontrada nesta data.</p>';}
    else {
      const posClasses = [...new Set(positions.map(p => p.class))];
      const rank = new Map(classes.map((group, index) => [group.label, index]));
      posClasses.sort((a, b) => (rank.get(a) ?? Infinity) - (rank.get(b) ?? Infinity));
      el('positions-content').innerHTML=posClasses.map(cls=>{
        const items=positions.filter(p=>p.class===cls);
        const sum = items.some(p => p.value_brl == null) ? null : items.reduce((n, p) => n + Number(p.value_brl), 0);
        const institutions = [...new Set(items.flatMap(item => (item.accounts || []).map(a => a.institution)).filter(Boolean))];
        const countText = `${items.length} ${items.length===1?'ativo':'ativos'}`;
        const metaText = institutions.length === 1 ? `${safe(institutions[0])} · ${countText}` : countText;
        const classInfo = classes.find(group => group.label === cls);
        const pctText = privacyOn ? '' : (classInfo && classInfo.percent != null ? `${safe(classInfo.percent)}%` : '');
        const key = categoryKey(cls);
        return `<details class="asset-class-section"><summary class="asset-class-heading"><span class="pos-dot" style="background:var(--category-chart-${key},var(--category-chart-other))" aria-hidden="true"></span><div class="class-heading-main"><span class="class-title category-${key}">${safe(categoryLabel(cls))}</span><span class="asset-count-label">${metaText}</span></div><div class="class-heading-right"><div class="class-heading-nums"><strong>${secondaryMoney(sum)}</strong>${pctText ? `<small class="class-pct">${pctText}</small>` : ''}</div><i class="accordion-chevron" data-lucide="chevron-down" aria-hidden="true"></i></div></summary><div class="asset-list">${items.map(p=>`<article class="asset-row"><div class="asset-mark category-${categoryKey(p.class)}"><i data-lucide="${categoryIcon(p.class)}"></i></div><div class="asset-main"><strong>${safe(p.asset)}</strong><span>${safe(p.asset_id)} · ${(p.accounts||[]).map(a=>`${safe(a.institution)} / ${safe(a.account)}`).join(', ')}</span></div><div class="asset-value"><strong>${displayMoney(p.value_brl)}</strong><span>${(p.accounts||[]).map(a=>displayOriginal(a.currency,a.value_original)).join(' · ')}</span></div></article>`).join('')}</div></details>`;
      }).join('');
    }
  }
  icons();
  renderInstitutionChart(d);
}
const LOADING_DELAY_MS = 150;
let portfolioRequest = 0;
let lastBalance = null;
let datesFailed = false;

const OVERVIEW_MONTHS = [
  'Janeiro', 'Fevereiro', 'Março', 'Abril', 'Maio', 'Junho',
  'Julho', 'Agosto', 'Setembro', 'Outubro', 'Novembro', 'Dezembro',
];

function formatOverviewCompetence(comp) {
  const m = /^(\d{4})-(\d{2})$/.exec(String(comp || '').trim());
  if (!m) return String(comp || '');
  return `${OVERVIEW_MONTHS[Number(m[2]) - 1] || m[2]} ${m[1]}`;
}

async function loadOverviewLetterBanner(dateBase, requestId) {
  const banner = el('overview-letter-banner');
  if (!banner) return;
  const comp = String(dateBase || '').slice(0, 7);
  if (!/^\d{4}-(0[1-9]|1[0-2])$/.test(comp)) {
    banner.hidden = true;
    return;
  }
  try {
    const res = await request('/api/letters/by-competence/' + encodeURIComponent(comp));
    if (requestId !== portfolioRequest) return;
    const letter = res?.letter;
    if (!letter || !letter.id) {
      banner.hidden = true;
      return;
    }
    const isUnread = !letter.owner_read_at;
    banner.href = `/letters?id=${encodeURIComponent(letter.id)}`;
    banner.dataset.unread = String(isUnread);
    const labelEl = el('overview-letter-label');
    if (labelEl) labelEl.textContent = `Ler carta de ${formatOverviewCompetence(letter.competence || comp)}`;
    const badgeEl = el('overview-letter-badge');
    if (badgeEl) badgeEl.hidden = !isUnread;
    banner.hidden = false;
    icons();
  } catch {
    if (requestId === portfolioRequest) banner.hidden = true;
  }
}

function showPortfolioFailure() {
  const date = el('date');
  const month = date.selectedOptions[0]?.textContent || 'competência selecionada';
  el('message').innerHTML = `<div class="alert" role="alert">Não foi possível carregar a carteira (${safe(month)}). <button type="button">Tentar novamente</button></div>`;
  el('message').querySelector('button').onclick = refreshPortfolio;
  el('total-title').textContent = 'Último saldo confirmado';
  el('summary').innerHTML = lastBalance
    ? `<strong>${displayMoney(lastBalance.total)}</strong><span>${safe(lastBalance.date)}</span>`
    : '<p>Saldo indisponível.</p>';
}

async function portfolio(refreshDates = false, forceRefresh = false) {
  const requestId = ++portfolioRequest;
  const date = el('date').value;
  const areas = ['summary','allocation-bar','groups','institution-chart','positions-content','history-chart'].map(el).filter(Boolean);
  el('message').textContent = '';
  el('summary').closest('main').classList.remove('portfolio-unavailable');

  // Só exibe estado de carregamento se a resposta demorar mais que LOADING_DELAY_MS.
  const loadingTimer = window.setTimeout(() => {
    if (requestId !== portfolioRequest) return;
    el('total-title').textContent = 'Carregando carteira…';
    lastPortfolioView = null;
    areas.forEach(node => {
      node.setAttribute('aria-busy','true');
      node.replaceChildren();
    });
    el('allocation-bar').removeAttribute('aria-label');
    lastHistoryPoints = null;
    historyInstance?.destroy();
    historyInstance = null;
    if (el('history-period')) el('history-period').textContent = '';
  }, LOADING_DELAY_MS);

  const datesPromise = refreshDates
    ? dates(requestId)
      .then(() => { if (requestId === portfolioRequest) datesFailed = false; })
      .catch(() => { if (requestId === portfolioRequest) datesFailed = true; })
    : Promise.resolve();
  const query = date ? `?date=${encodeURIComponent(date)}` : (forceRefresh ? '?refresh=1' : '');
  historyChart(date, requestId);

  try {
    const r = await request('/api/portfolio' + query);
    if (requestId !== portfolioRequest) return;
    window.clearTimeout(loadingTimer);
    if (r.status === 'not_found' || !r.data) {
      lastPortfolioView = null;
      if (!date) lastBalance = null;
      el('total-title').textContent = date ? 'Nenhuma carteira nesta competência.' : 'Nenhuma carteira confirmada.';
      el('summary').innerHTML = !date && el('show-amounts') && currentUser?.role === 'owner'
        ? '<p>Importe suas posições na Carteira.</p><a class="secondary empty-cta" href="/positions"><span>Ver carteira</span><i data-lucide="arrow-up-right" aria-hidden="true"></i></a>'
        : '<p>Não há posições registradas nesta data.</p>';
      loadOverviewLetterBanner(date, requestId);
      icons();
      return;
    }
    lastPortfolioView = r;
    renderPortfolioView(r);
    loadOverviewLetterBanner(r.data_base || date || el('date')?.options[0]?.dataset?.latest, requestId);
  } catch {
    if (requestId !== portfolioRequest) return;
    window.clearTimeout(loadingTimer);
    lastPortfolioView = null;
    showPortfolioFailure();
  } finally {
    window.clearTimeout(loadingTimer);
    if (requestId === portfolioRequest) {
      el('summary').closest('main').classList.toggle('portfolio-unavailable', !lastPortfolioView);
      areas.forEach(node => {
        if (node.id !== 'history-chart') node.removeAttribute('aria-busy');
      });
      await datesPromise;
      if (requestId === portfolioRequest && datesFailed) {
        el('message').insertAdjacentHTML('beforeend','<p class="alert" role="alert">Não foi possível carregar as competências.</p>');
      }
    }
  }
}
function refreshPortfolio() {
  return portfolio(datesFailed, true);
}
const importPanel=el('import-section');
const wizard = importPanel && createImportWizard(importPanel, 'Revisar posições');
let refreshImportAmounts = null;
const importForm=el('import-form');
const preview=el('preview');
const stepOne=el('wizard-step-1');
const loading=el('wizard-loading');
function showImport() {
  el('portfolio-view').hidden = true;
  importPanel.hidden = false;
  stepOne.hidden = false;
  loading.hidden = true;
  preview.hidden = true;
  el('import-message').replaceChildren();
  wizard.setStep(1);
  el('file').focus();
}
function closeImport() {
  importPanel.hidden = true;
  el('portfolio-view').hidden = false;
  refreshImportAmounts = null;
  preview.replaceChildren();
  importForm.reset();
  el('message').replaceChildren();
  el('import-message').replaceChildren();
  el('open-import').focus();
}
function reviewSubtotal(rows, total = false) {
  let cents = 0n;
  for (const row of rows) {
    const match = /^(-?)(\d+)(?:\.(\d{1,2}))?$/.exec(row.valor_mercado);
    if (row.moeda !== 'BRL' || !match) {
      return rows.length === 1 ? '1 posição' : `${rows.length} posições`;
    }
    cents += BigInt(match[1] + match[2] + (match[3] || '').padEnd(2, '0'));
  }
  if (privacyOn) return MASK;
  const absolute = cents < 0n ? -cents : cents;
  const amount = (absolute / 100n).toLocaleString('pt-BR');
  const fraction = total || absolute % 100n ? ',' + String(absolute % 100n).padStart(2, '0') : '';
  return (cents < 0n ? '-' : '') + 'R$ ' + amount + fraction;
}

function reviewPositions(rows) {
  const groups = new Map();
  for (const row of rows) {
    const key = [categoryLabel(row.classe), row.instituicao].filter(Boolean).join(' · ');
    if (!groups.has(key)) groups.set(key, []);
    groups.get(key).push(row);
  }
  return Array.from(groups, ([label, items]) => `
    <details class="review-class">
      <summary><span>${safe(label)}</span><small>${reviewSubtotal(items)}</small><i class="accordion-chevron" data-lucide="chevron-down" aria-hidden="true"></i></summary>
      ${items.map(row => `<article class="review-position">
        <div><strong>${safe(row.ativo)}</strong><small>${safe(row.ativo_id)} · Conta ${safe(row.conta)}</small></div>
        <div><strong>${displayOriginal(row.moeda, row.valor_mercado)}</strong>
        <small>Qtd. ${safe(row.quantidade || '—')} · Preço médio ${displayOriginal(row.moeda, row.preco_medio || '—')}</small></div>
      </article>`).join('')}
    </details>`).join('');
}
el('open-import')?.addEventListener('click',e=>{e.preventDefault();showImport()});
wizard?.cancel.addEventListener('click', closeImport);
importForm?.addEventListener('submit', async event => {
  event.preventDefault();
  if (!loading.hidden) return;
  const files = el('file').files;
  if (files.length !== 1 || !/\.(csv|pdf)$/i.test(files[0].name)) {
    error(new Error('Selecione um único arquivo CSV ou PDF.'));
    return;
  }
  el('import-message').replaceChildren();
  stepOne.hidden = true;
  loading.hidden = false;
  preview.hidden = true;
  try {
    const d = await request('/api/import', {method: 'POST', body: new FormData(importForm)});
    renderImportPreview(d, files[0].name);
  } catch (e) {
    stepOne.hidden = false;
    error(e);
  } finally {
    loading.hidden = true;
  }
});

function renderImportPreview(d, filename) {
  const rows = d.rows || [];
  const hasErrors = (d.errors || []).length > 0;
  const date = rows[0]?.data_base;
  wizard.setStep(2);
  preview.hidden = false;
  preview.innerHTML = `
    <div class="review-heading"><h3>${safe(filename)}</h3></div>
    ${(d.errors||[]).map((x,i)=>`<div class="alert alert-with-action" role="alert"><span>${safe(x.message||x)}</span>${i===0&&rows.length?'<button type="button" id="download-error-csv" class="inline-download-link"><i data-lucide="download"></i>Baixar CSV para corrigir</button>':''}</div>`).join('')}
    ${(d.warnings||[]).map(x=>`<p class="alert">${safe(x.message||x)}</p>`).join('')}
    ${d.replacement?'<div class="replacement-warning" role="region" aria-label="Modo de salvamento"><i data-lucide="layers" aria-hidden="true"></i><div><strong>Esta data já possui posições salvas.</strong><div class="import-mode-options"><label><input type="radio" name="import-mode" value="append" checked> Adicionar à carteira existente (mantém outros bancos/contas)</label><label><input type="radio" name="import-mode" value="replace"> Substituir toda a carteira desta data</label></div></div></div>':''}
    <div id="review-positions">${reviewPositions(rows)}</div>
    ${rows.length ? `<div class="review-stat"><div><b>Total</b><small>${safe(date?.split('-').reverse().join('/') || '')}</small></div><strong id="review-total">${reviewSubtotal(rows, true)}</strong></div>` : ''}
    <div class="wizard-actions">
      <button type="button" id="cancel" class="secondary">Cancelar</button>
      <button id="confirm" ${!d.token||hasErrors?'disabled':''}>${d.replacement?'Adicionar à carteira':'Salvar carteira'}</button>
    </div>`;
  icons();
  refreshImportAmounts = () => {
    const items = el('review-positions');
    const open = Array.from(items.children, node => node.open);
    items.innerHTML = reviewPositions(rows);
    if (el('review-total')) el('review-total').textContent = reviewSubtotal(rows, true);
    Array.from(items.children).forEach((node, i) => { node.open = open[i]; });
  };
  if (el('download-error-csv')) el('download-error-csv').onclick = () => downloadExtractedCSV(rows);
  const selectedMode = () => d.replacement ? preview.querySelector('input[name="import-mode"]:checked')?.value || 'append' : 'replace';
  for (const radio of preview.querySelectorAll('input[name="import-mode"]')) {
    radio.onchange = () => {
      el('confirm').textContent = selectedMode() === 'replace' ? 'Substituir carteira' : 'Adicionar à carteira';
    };
  }
  function lockReview(busy) {
    el('confirm').disabled = busy || !d.token || hasErrors;
    el('cancel').disabled = busy;
    for (const radio of preview.querySelectorAll('[name="import-mode"]')) radio.disabled = busy;
  }
  el('confirm').onclick = async () => {
    const mode = selectedMode();
    const button = el('confirm');
    const label = button.textContent;
    lockReview(true);
    button.textContent = 'Salvando…';
    try {
      await request(`/api/import/${encodeURIComponent(d.token)}/confirm`, {
        method: 'POST', headers: {'Content-Type':'application/json'},
        body: JSON.stringify({mode, replace: mode === 'replace'})
      });
    } catch (e) {
      lockReview(false);
      button.textContent = label;
      error(e);
      return;
    }
    closeImport();
    await dates().catch(error);
    if (date && /^\d{4}-\d{2}-\d{2}$/.test(date)) {
      const select = el('date');
      if (date !== select.options[0].dataset.latest && ![...select.options].some(option => option.value === date)) {
        select.add(new Option(date.split('-').reverse().join('/'), date));
      }
      select.value = date === select.options[0].dataset.latest ? '' : date;
    }
    await portfolio();
    if (!el('message').textContent) notify('Carteira salva.');
  };
  el('cancel').onclick = async () => {
    lockReview(true);
    try {
      if (d.token) await request(`/api/import/${encodeURIComponent(d.token)}`, {method:'DELETE'});
    } catch (e) {
      lockReview(false);
      error(e);
      return;
    }
    closeImport();
  };
}
function notify(message){const node=el('message');if(!node)return;node.innerHTML=`<p class="toast-success" role="status"><i data-lucide="circle-check"></i>${safe(message)}</p>`;icons();window.setTimeout(()=>{if(node.textContent.includes(message))node.textContent='';},4500);}
el('date')?.addEventListener('change', () => portfolio());
el('refresh')?.addEventListener('click', refreshPortfolio);
loadSession().catch(error);
portfolio(true).catch(error);
document.addEventListener('click',e=>{const open=document.querySelector('.summary-alerts[open]');if(open&&!e.target.closest('.summary-alerts, .summary-alerts-pop'))open.removeAttribute('open');});
document.addEventListener('keydown',e=>{if(e.key==='Escape')document.querySelector('.summary-alerts[open]')?.removeAttribute('open');});

const THEME_KEY='assessor-theme';
const themeButton=el('theme-toggle');
const systemDarkQuery=window.matchMedia('(prefers-color-scheme: dark)');
function getSavedTheme(){
  try{
    const saved=localStorage.getItem(THEME_KEY);
    return saved==='dark'||saved==='light'?saved:null;
  }catch(e){
    return null;
  }
}
function saveTheme(theme){
  try{
    localStorage.setItem(THEME_KEY,theme);
  }catch(e){}
}
function applyTheme(dark){
  document.documentElement.dataset.theme=dark?'dark':'light';
  updateThemeControl();
  if(lastHistoryPoints)renderHistoryChart(lastHistoryPoints);
}
function updateThemeControl(){const dark=document.documentElement.dataset.theme==='dark';const meta=document.querySelector('meta[name="theme-color"]');if(meta)meta.setAttribute('content',dark?'#151813':'#f6f7f4');if(!themeButton)return;themeButton.setAttribute('aria-pressed',String(dark));}
const savedTheme=getSavedTheme();
applyTheme(savedTheme?savedTheme==='dark':systemDarkQuery.matches);
systemDarkQuery.addEventListener?.('change',e=>{if(!getSavedTheme())applyTheme(e.matches);});
themeButton?.addEventListener('click',()=>{
  const nextDark=document.documentElement.dataset.theme!=='dark';
  saveTheme(nextDark?'dark':'light');
  applyTheme(nextDark);
});
const privacyButton=el('privacy-toggle');
const currentPageLink=document.querySelector('.nav-list [aria-current="page"]');
function updatePrivacyControl(){
  const overview = document.querySelector('[data-page="overview"]');
  if (overview) {
    overview.classList.toggle('private-view', privacyOn);
    const showBtn = el('show-amounts');
    if (showBtn) showBtn.hidden = !privacyOn;
  }
  if(!privacyButton)return;
  privacyButton.setAttribute('aria-pressed',String(privacyOn));
  icons();
}
el('show-amounts')?.addEventListener('click', () => {
  if (privacyOn) privacyButton.click();
});
privacyButton?.addEventListener('click',()=>{
  privacyOn=!privacyOn;
  try { if(privacyOn)localStorage.setItem(PRIVACY_KEY,'1');else localStorage.removeItem(PRIVACY_KEY); } catch(e) {}
  updatePrivacyControl();
  if(lastPortfolioView)renderPortfolioView(lastPortfolioView);
  else if (el('summary')?.querySelector('strong') && lastBalance) el('summary').querySelector('strong').textContent = displayMoney(lastBalance.total);
  if(lastHistoryPoints)renderHistoryChart(lastHistoryPoints);
  refreshImportAmounts?.();
});
updatePrivacyControl();
if('serviceWorker' in navigator) navigator.serviceWorker.register('/sw.js').catch(()=>{});
