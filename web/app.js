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
const categoryColor = value => getComputedStyle(document.documentElement).getPropertyValue(`--category-chart-${categoryKey(value)}`).trim() || '#68756d';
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
async function dates() {
  const select=el('date');
  if(!select || select.tagName!=='SELECT') return;
  const current=select.value;
  const d=await request('/api/dates');
  const list=Array.isArray(d)?d:d.dates||[];
  const seenMonths=new Set();
  const options=[];
  for(const x of list){
    const ym=String(x).slice(0,7);
    if(seenMonths.has(ym)) continue;
    seenMonths.add(ym);
    const [year,month]=ym.split('-');
    const label=year&&month?`${month}/${year}`:x;
    options.push(`<option value="${safe(x)}">${safe(label)}</option>`);
  }
  select.innerHTML='<option value="">Mais recente</option>'+options.join('');
  if(current && [...select.options].some(o=>o.value===current)) select.value=current;
}
function error(e) { const target=(importPanel&&!importPanel.hidden&&el('import-message'))||el('message'); if(target) target.innerHTML = `<p class="alert" role="alert">${safe(e.message)}</p>`; }
const chartInstances={allocation:null,history:null,institution:null};
let lastHistoryPoints=null,lastPortfolioData=null,lastPortfolioView=null;
function destroyChart(key){if(chartInstances[key]){chartInstances[key].destroy();chartInstances[key]=null;}}
function chartTheme(){
  const dark=document.documentElement.dataset.theme==='dark';
  return {
    dark,
    text:dark?'#b4bbae':'#62685f',
    strong:dark?'#edf0e9':'#171a16',
    grid:dark?'rgba(255,255,255,0.08)':'rgba(23,26,22,0.07)',
    accent:dark?'#b8fa37':'#4b9200',
    accentFillTop:dark?'rgba(184,250,55,0.22)':'rgba(75,146,0,0.18)',
    accentFillBottom:dark?'rgba(184,250,55,0.0)':'rgba(75,146,0,0.0)',
    bar:dark?'#9de541':'#63b900',
    barHover:dark?'#b8fa37':'#4b9200',
    tooltipBg:dark?'#20251e':'#171a16',
    tooltipBorder:dark?'#3a4135':'#2b3127'
  };
}
function baseTooltip(theme){
  return {
    backgroundColor:theme.tooltipBg,
    titleColor:'#edf0e9',
    bodyColor:'#edf0e9',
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
  destroyChart('allocation');
  const valid=(classes||[]).filter(x=>Number(x.value_brl)>0);
  if(!valid.length){bar.innerHTML='';return;}
  if(!window.Chart){
    const total=valid.reduce((n,x)=>n+Number(x.value_brl||0),0);
    bar.innerHTML=valid.map(x=>`<span style="width:${total?Number(x.value_brl)/total*100:0}%;background:${categoryColor(x.label)}" title="${safe(categoryLabel(x.label))}: ${displayMoney(x.value_brl)}"></span>`).join('');
    return;
  }
  bar.innerHTML='<div class="chart-canvas-wrap allocation-canvas-wrap"><canvas></canvas></div>';
  const canvas=bar.querySelector('canvas');
  const theme=chartTheme();
  const total=valid.reduce((n,x)=>n+Number(x.value_brl||0),0);
  chartInstances.allocation=new Chart(canvas,{
    type:'bar',
    data:{
      labels:['Distribuição'],
      datasets:valid.map((x,i)=>({
        label:categoryLabel(x.label),
        data:[Number(x.value_brl)],
        backgroundColor:categoryColor(x.label),
        borderWidth:0,
        borderSkipped:false,
        borderRadius:valid.length===1?8:(i===0?{topLeft:8,bottomLeft:8}:i===valid.length-1?{topRight:8,bottomRight:8}:0),
        barThickness:14,
        percent:x.percent
      }))
    },
    options:{
      indexAxis:'y',
      responsive:true,
      maintainAspectRatio:false,
      animation:{duration:250},
      plugins:{
        legend:{display:false},
        tooltip:{
          ...baseTooltip(theme),
          callbacks:{
            title:()=>'Distribuição por classe',
            label:ctx=>` ${ctx.dataset.label}: ${displayMoney(ctx.raw)}${ctx.dataset.percent!=null?` (${ctx.dataset.percent}%)`:''}`
          }
        }
      },
      scales:{
        x:{stacked:true,display:false,max:total},
        y:{stacked:true,display:false}
      }
    }
  });
}
function renderInstitutionChart(data) {
  lastPortfolioData=data;
  const target=el('institution-chart');
  if(!target)return;
  destroyChart('institution');
  const groups=(data?.groups||[]).filter(x=>x.dimension==='instituicao').sort((a,b)=>Number(b.value_brl)-Number(a.value_brl));
  if(!groups.length){target.innerHTML='<p class="chart-empty">Não há valores convertidos por instituição nesta data.</p>';return;}
  if(!window.Chart){
    const max=Math.max(...groups.map(x=>Number(x.value_brl)||0),0);
    target.innerHTML=`${data.complete?'':'<p class="chart-note">Subtotal convertido; a carteira está parcial.</p>'}<ul class="institution-list">${groups.map(x=>`<li><span class="institution-name">${safe(x.label)}</span><span class="institution-track" aria-hidden="true"><i style="width:${max?Number(x.value_brl)/max*100:0}%"></i></span><span class="institution-amount"><strong>${displayMoney(x.value_brl)}</strong>${x.percent==null?'':`<small>${safe(x.percent)}%</small>`}</span></li>`).join('')}</ul>`;
    return;
  }
  const h=Math.max(170,groups.length*44+32);
  target.innerHTML=`${data.complete?'':'<p class="chart-note">Subtotal convertido; a carteira está parcial.</p>'}<div class="chart-canvas-wrap" style="height:${h}px"><canvas></canvas></div>`;
  const canvas=target.querySelector('canvas');
  const theme=chartTheme();
  const compact=new Intl.NumberFormat('pt-BR',{style:'currency',currency:'BRL',notation:'compact',maximumFractionDigits:1});
  chartInstances.institution=new Chart(canvas,{
    type:'bar',
    data:{
      labels:groups.map(x=>x.label),
      datasets:[{
        label:'Patrimônio',
        data:groups.map(x=>Number(x.value_brl)),
        backgroundColor:theme.bar,
        hoverBackgroundColor:theme.barHover,
        borderRadius:6,
        borderSkipped:false,
        maxBarThickness:22
      }]
    },
    options:{
      indexAxis:'y',
      responsive:true,
      maintainAspectRatio:false,
      interaction:{mode:'index',axis:'y',intersect:false},
      plugins:{
        legend:{display:false},
        tooltip:{
          ...baseTooltip(theme),
          displayColors:false,
          callbacks:{
            label:ctx=>{
              const g=groups[ctx.dataIndex];
              return `${displayMoney(ctx.raw)}${g?.percent!=null?` (${g.percent}%)`:''}`;
            }
          }
        }
      },
      scales:{
        x:{
          grid:{color:theme.grid},
          border:{display:false},
          ticks:{color:theme.text,font:{size:11},callback:v=>privacyOn?MASK:compact.format(v)}
        },
        y:{
          grid:{display:false},
          border:{display:false},
          ticks:{color:theme.strong,font:{size:12,weight:'600'}}
        }
      }
    }
  });
}
let historyRequest=0;
async function historyChart(date='') {
  const target=el('history-chart');
  if(!target)return;
  const requestId=++historyRequest;
  target.setAttribute('aria-busy','true');
  try {
    const result=await request('/api/portfolio/history'+(date?`?to=${encodeURIComponent(date)}`:''));
    if(requestId!==historyRequest)return;
    renderHistoryChart(result);
  } catch(e) {
    if(requestId===historyRequest)target.innerHTML=`<p class="chart-empty">${safe(e.message)}</p>`;
  } finally { if(requestId===historyRequest)target.removeAttribute('aria-busy'); }
}
function renderHistoryChart(points) {
  lastHistoryPoints=points;
  const target=el('history-chart');
  if(!target)return;
  destroyChart('history');
  const complete=(points||[]).filter(x=>x.complete&&x.value_brl!=null&&Number.isFinite(Number(x.value_brl)));
  if(complete.length<2){
    target.innerHTML=`<p class="chart-empty">${points?.length?'São necessárias duas datas com conversão completa para traçar a evolução.':'O histórico aparecerá após confirmar a primeira carteira.'}</p>`;
    return;
  }
  const dateLabel=value=>{const [year,month,day]=value.split('-').map(Number);return new Intl.DateTimeFormat('pt-BR',{day:'2-digit',month:'short',year:'2-digit',timeZone:'UTC'}).format(new Date(Date.UTC(year,month-1,day,12)));};
  const compact=new Intl.NumberFormat('pt-BR',{style:'currency',currency:'BRL',notation:'compact',maximumFractionDigits:1});
  target.innerHTML=`<div class="chart-canvas-wrap history-canvas-wrap"><canvas></canvas></div>${points.some(x=>!x.complete)?'<p class="chart-note">Datas sem conversão completa não entram no traçado.</p>':''}`;
  if(!window.Chart)return;
  const canvas=target.querySelector('canvas');
  const ctx2d=canvas.getContext('2d');
  const theme=chartTheme();
  const grad=ctx2d.createLinearGradient(0,0,0,240);
  grad.addColorStop(0,theme.accentFillTop);
  grad.addColorStop(1,theme.accentFillBottom);
  chartInstances.history=new Chart(canvas,{
    type:'line',
    data:{
      labels:points.map(p=>dateLabel(p.data_base)),
      datasets:[{
        label:'Patrimônio',
        data:points.map(p=>(p.complete&&p.value_brl!=null&&Number.isFinite(Number(p.value_brl)))?Number(p.value_brl):null),
        borderColor:theme.accent,
        backgroundColor:grad,
        borderWidth:2.5,
        tension:0.25,
        fill:true,
        spanGaps:false,
        pointRadius:3,
        pointHoverRadius:6,
        pointBackgroundColor:theme.accent,
        pointHoverBackgroundColor:theme.accent,
        pointBorderColor:theme.dark?'#1d211b':'#ffffff',
        pointBorderWidth:2
      }]
    },
    options:{
      responsive:true,
      maintainAspectRatio:false,
      interaction:{mode:'index',intersect:false},
      plugins:{
        legend:{display:false},
        tooltip:{
          ...baseTooltip(theme),
          displayColors:false,
          callbacks:{
            label:ctx=>ctx.raw==null?'Conversão incompleta':displayMoney(ctx.raw)
          }
        }
      },
      scales:{
        x:{
          grid:{display:false},
          border:{display:false},
          ticks:{color:theme.text,font:{size:11},maxRotation:0,autoSkip:true,maxTicksLimit:6}
        },
        y:{
          grid:{color:theme.grid},
          border:{display:false},
          ticks:{color:theme.text,font:{size:11},callback:v=>privacyOn?MASK:compact.format(v)}
        }
      }
    }
  });
}
function renderPortfolioView({data:d,data_base,warnings}) {
  const warningsList = warnings || [];
  const meta = `${new Date(data_base+'T00:00:00').toLocaleDateString('pt-BR')} · ${(d.positions||[]).length} ${(d.positions||[]).length===1?'ativo':'ativos'}`;
  const alertHtml = warningsList.length ? `<details class="summary-alerts"><summary><i data-lucide="circle-alert" aria-hidden="true"></i>${warningsList.length} ${warningsList.length===1?'aviso':'avisos'}</summary></details><div class="summary-alerts-pop">${warningsList.map(w=>`<p>${safe(w.message || w)}</p>`).join('')}</div>` : '';
  if(el('summary')) el('summary').innerHTML = `<strong>${displayMoney(d.complete ? d.total_brl : d.known_subtotal_brl)}</strong><div class="summary-meta"><span>${meta}</span>${alertHtml}</div>`;
  const groups = d.groups || [];
  const classes=groups.filter(x=>x.dimension==='classe');
  if(el('groups')) {
    const bar=el('allocation-bar');
    if(bar) bar.setAttribute('aria-label',classes.map(x=>`${categoryLabel(x.label)}: ${x.percent??'—'}%`).join(', '));
    el('groups').innerHTML=classes.map((x,i)=>`<div class="legend-item" style="--swatch:${categoryColor(x.label)}"><span>${safe(categoryLabel(x.label))}</span><b>${x.percent==null?'—':safe(x.percent)+'%'}</b><strong>${displayMoney(x.value_brl)}</strong></div>`).join('');
    const count=el('asset-count'); if(count) count.textContent=(d.positions||[]).length;
    const inst=el('institution-count'); if(inst) inst.textContent=new Set((d.positions||[]).flatMap(p=>(p.accounts||[]).map(a=>a.institution))).size;
    const cov=el('coverage'); if(cov) cov.textContent=d.complete?'Completa':'Parcial';
  }
  const positions = d.positions || [];
  if(el('positions-content')) {
    if(!positions.length){el('positions-content').innerHTML='<p>Nenhuma posição encontrada nesta data.</p>';}
    else {
      const posClasses=[...new Set(positions.map(p=>p.class))].sort((a,b)=>categoryLabel(a).localeCompare(categoryLabel(b),'pt-BR'));
      el('positions-content').innerHTML=posClasses.map(cls=>{
        const items=positions.filter(p=>p.class===cls);
        const sum=items.reduce((n,p)=>n+Number(p.value_brl||0),0);
        return `<details class="asset-class-section"><summary class="asset-class-heading"><div class="class-heading-main"><span class="class-title category-${categoryKey(cls)}">${safe(categoryLabel(cls))}</span><span class="asset-count-label">${items.length} ${items.length===1?'ativo':'ativos'}</span></div><div class="class-heading-right"><strong>${displayMoney(sum)}</strong><i class="accordion-chevron" data-lucide="chevron-down" aria-hidden="true"></i></div></summary><div class="asset-list">${items.map(p=>`<article class="asset-row"><div class="asset-mark category-${categoryKey(p.class)}"><i data-lucide="${categoryIcon(p.class)}"></i></div><div class="asset-main"><strong>${safe(p.asset)}</strong><span>${safe(p.asset_id)} · ${(p.accounts||[]).map(a=>`${safe(a.institution)} / ${safe(a.account)}`).join(', ')}</span></div><div class="asset-value"><strong>${displayMoney(p.value_brl)}</strong><span>${(p.accounts||[]).map(a=>displayOriginal(a.currency,a.value_original)).join(' · ')}</span></div></article>`).join('')}</div></details>`;
      }).join('');
    }
  }
  icons();
  try { renderInstitutionChart(d); } catch(e) { /* falha de gráfico não pode impedir o mascaramento */ }
  try { if(el('groups') && el('allocation-bar')) renderAllocationChart(classes); } catch(e) { /* idem */ }
}
let portfolioRequest=0;
async function portfolio() {
  if(!el('summary') && !el('positions-content')) return;
  const requestId=++portfolioRequest;
  const loadingAreas=['summary','allocation-bar','groups','institution-chart','positions-content'].map(el).filter(Boolean);
  loadingAreas.forEach(node=>node.setAttribute('aria-busy','true'));
  try {
    if(el('message')) el('message').textContent = '';
    const date = el('date').value;
    const r = await request('/api/portfolio' + (date ? `?date=${encodeURIComponent(date)}` : ''));
    if(requestId!==portfolioRequest)return;
    if (r.status === 'not_found' || !r.data) {
      lastPortfolioView = null;
      const empty = date ? 'Não há carteira registrada nesta data.' : (currentUser?.role === 'owner' ? 'Nenhuma carteira confirmada. Importe um arquivo para começar.' : 'Nenhuma carteira confirmada ainda.');
      if(el('summary')) el('summary').innerHTML = `<p>${empty}</p>`;
      if(el('groups')) el('groups').innerHTML = '';
      if(el('allocation-bar')) { el('allocation-bar').innerHTML = ''; el('allocation-bar').setAttribute('aria-label',empty); }
      for(const id of ['asset-count','institution-count','coverage']) if(el(id)) el(id).textContent = '—';
      if(el('positions-content')) el('positions-content').innerHTML = `<p>${date ? empty : 'Não há posições registradas nesta data.'}</p>`;
      renderInstitutionChart(null);
      return;
    }
    const d = r.data;
    lastPortfolioView = {data:d, data_base:r.data_base, warnings:r.warnings};
    renderPortfolioView(lastPortfolioView);
  } catch(e) { if(requestId===portfolioRequest) { error(e); if(!lastPortfolioView) loadingAreas.forEach(node=>{node.textContent='';}); } }
  finally { if(requestId===portfolioRequest) loadingAreas.forEach(node=>node.removeAttribute('aria-busy')); }
}
const importPanel=el('import-section');
const importForm=el('import-form');
const preview=el('preview');
const stepOne=el('wizard-step-1');
const loading=el('wizard-loading');
function showImport(){if(!importPanel)return;el('portfolio-view').hidden=true;importPanel.hidden=false;stepOne.hidden=false;loading.hidden=true;preview.hidden=true;preview.innerHTML='';if(el('import-message'))el('import-message').innerHTML='';importPanel.scrollIntoView({behavior:'smooth',block:'start'});el('file')?.focus();}
function closeImport(){if(!importPanel)return;importPanel.hidden=true;el('portfolio-view').hidden=false;preview.innerHTML='';importForm?.reset();el('message').textContent='';if(el('import-message'))el('import-message').innerHTML='';}
el('open-import')?.addEventListener('click',e=>{e.preventDefault();showImport()});
el('close-import')?.addEventListener('click',closeImport);
importForm?.addEventListener('submit',async event=>{event.preventDefault();const files=el('file')?.files;if(!files?.length){error(new Error('Selecione um arquivo CSV ou PDF para continuar.'));return;}if(files.length>1){error(new Error('Envie apenas um arquivo CSV ou PDF por vez.'));return;}if(!/\.(csv|pdf)$/i.test(files[0].name||'')){error(new Error('Formato inválido. Selecione um arquivo .csv ou .pdf.'));return;}el('message').textContent='';if(el('import-message'))el('import-message').innerHTML='';if(stepOne)stepOne.hidden=true;preview.hidden=true;if(loading)loading.hidden=false;el('import-section')?.classList.add('is-processing');
try{const d=await request('/api/import',{method:'POST',body:new FormData(event.currentTarget)});if(loading)loading.hidden=true;el('import-section')?.classList.remove('is-processing');document.querySelector('[data-step-indicator="1"]')?.classList.remove('current');document.querySelector('[data-step-indicator="1"]')?.classList.add('complete');document.querySelector('[data-step-indicator="2"]')?.classList.add('current');
const rows=d.rows||[];const totalsEntries=Object.entries(d.totals||{});const hasErrors=(d.errors||[]).length>0;preview.hidden=false;preview.innerHTML=`<div class="review-heading"><h3>Revise as posições</h3><p>${rows.length} ${rows.length===1?'posição encontrada':'posições encontradas'}. Confira os valores antes de salvar.</p></div>${(d.errors||[]).map((x,i)=>`<div class="alert alert-with-action" role="alert"><span>${safe(x.message||x)}</span>${i===0&&rows.length?'<button type="button" id="download-error-csv" class="inline-download-link"><i data-lucide="download"></i>Baixar CSV para corrigir</button>':''}</div>`).join('')}${(d.warnings||[]).map(x=>`<p class="alert">${safe(x.message||x)}</p>`).join('')}${d.replacement?'<div class="replacement-warning" role="region" aria-label="Modo de salvamento"><i data-lucide="layers" aria-hidden="true"></i><div><strong>Esta data já possui posições salvas.</strong><div class="import-mode-options"><label><input type="radio" name="import-mode" value="append" checked> Adicionar à carteira existente (mantém outros bancos/contas)</label><label><input type="radio" name="import-mode" value="replace"> Substituir toda a carteira desta data</label></div></div></div>':''}<div class="position-cards">${rows.map(x=>`<article class="position-card"><div class="position-card-head"><div><span class="asset-symbol">${safe(x.ativo_id)}</span><h4>${safe(x.ativo)}</h4></div><span class="asset-class category-${categoryKey(x.classe)}">${safe(categoryLabel(x.classe))}</span></div><dl><div><dt>Instituição</dt><dd>${safe(x.instituicao)}</dd></div><div><dt>Conta</dt><dd>${safe(x.conta)}</dd></div><div><dt>Data-base</dt><dd>${safe(x.data_base)}</dd></div><div><dt>Quantidade</dt><dd>${safe(x.quantidade||'—')}</dd></div><div><dt>Preço médio</dt><dd>${safe(x.preco_medio||'—')} ${safe(x.moeda)}</dd></div><div><dt>Valor de mercado</dt><dd>${safe(x.valor_mercado)} ${safe(x.moeda)}</dd></div></dl></article>`).join('')}</div>${totalsEntries.length?`<div class="review-totals" aria-label="Resumo da importação"><div class="totals-heading"><i data-lucide="landmark"></i><div><strong>Resumo da carteira</strong><span>Valores convertidos por conta</span></div></div><div class="totals-list">${totalsEntries.map(([name,total])=>`<div class="total-row"><span>${safe(name)}</span><b>${money(total.subtotal_conhecido_brl)}${total.completo?'':' <small>parcial</small>'}</b></div>`).join('')}</div></div>`:''}<div class="actions"><button id="confirm" ${!d.token||hasErrors?'disabled':''}>${d.replacement?'Adicionar à carteira':'Salvar carteira'}</button><button id="cancel" class="secondary">Voltar</button></div>`;icons();
if(el('download-error-csv')) el('download-error-csv').onclick=()=>downloadExtractedCSV(rows);
const selectedMode=()=>document.querySelector('input[name="import-mode"]:checked')?.value||(d.replacement?'append':'replace');
for(const r of document.querySelectorAll('input[name="import-mode"]')) r.onchange=()=>{const b=el('confirm');if(b)b.textContent=selectedMode()==='replace'?'Substituir carteira':'Adicionar à carteira';};
el('confirm').onclick=async()=>{const mode=selectedMode();const button=el('confirm');button.disabled=true;button.innerHTML='<span class="spinner small" aria-hidden="true"></span>Salvando…';try{await request(`/api/import/${encodeURIComponent(d.token)}/confirm`,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({mode,replace:mode==='replace'})});closeImport();await dates();await portfolio();notify('Carteira salva.');}catch(e){button.disabled=false;button.textContent=d.replacement?(mode==='replace'?'Substituir carteira':'Adicionar à carteira'):'Salvar carteira';error(e);}};
el('cancel').onclick=async()=>{try{if(d.token)await request(`/api/import/${encodeURIComponent(d.token)}`,{method:'DELETE'});preview.hidden=true;preview.innerHTML='';if(stepOne)stepOne.hidden=false;document.querySelector('[data-step-indicator="1"]')?.classList.add('current');document.querySelector('[data-step-indicator="1"]')?.classList.remove('complete');document.querySelector('[data-step-indicator="2"]')?.classList.remove('current');}catch(e){error(e);}};
}catch(e){if(loading)loading.hidden=true;el('import-section')?.classList.remove('is-processing');if(stepOne)stepOne.hidden=false;error(e);}}
);
function notify(message){const node=el('message');if(!node)return;node.innerHTML=`<p class="toast-success" role="status"><i data-lucide="circle-check"></i>${safe(message)}</p>`;icons();window.setTimeout(()=>{if(node.textContent.includes(message))node.textContent='';},4500);}
el('date')?.addEventListener('change',()=>{portfolio();historyChart(el('date').value);}); el('refresh')?.addEventListener('click',()=>{portfolio();historyChart(el('date')?.value||'');}); loadSession().then(() => { dates().catch(error); portfolio(); historyChart(el('date')?.value||''); }).catch(e=>{ document.querySelectorAll('[aria-busy=true]').forEach(node=>{node.removeAttribute('aria-busy');node.textContent='';}); error(e); });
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
  if(lastPortfolioData){
    const cls=(lastPortfolioData.groups||[]).filter(x=>x.dimension==='classe');
    renderAllocationChart(cls);
    renderInstitutionChart(lastPortfolioData);
  }
  if(lastHistoryPoints)renderHistoryChart(lastHistoryPoints);
}
function updateThemeControl(){const dark=document.documentElement.dataset.theme==='dark';const meta=document.querySelector('meta[name="theme-color"]');if(meta)meta.setAttribute('content',dark?'#151813':'#f6f7f4');if(!themeButton)return;themeButton.setAttribute('aria-pressed',String(dark));themeButton.innerHTML=`<i data-lucide="${dark?'sun':'moon'}"></i><span>${dark?'Modo claro':'Modo noturno'}</span>`;icons();}
const savedTheme=getSavedTheme();
applyTheme(savedTheme?savedTheme==='dark':systemDarkQuery.matches);
systemDarkQuery.addEventListener?.('change',e=>{if(!getSavedTheme())applyTheme(e.matches);});
themeButton?.addEventListener('click',()=>{
  const nextDark=document.documentElement.dataset.theme!=='dark';
  saveTheme(nextDark?'dark':'light');
  applyTheme(nextDark);
});
const privacyButton=el('privacy-toggle');
function updatePrivacyControl(){
  if(!privacyButton)return;
  privacyButton.setAttribute('aria-pressed',String(privacyOn));
  privacyButton.setAttribute('aria-label','Modo privacidade');
  privacyButton.innerHTML=`<i data-lucide="${privacyOn?'eye-off':'eye'}"></i><span>${privacyOn?'Privacidade ativa':'Modo privacidade'}</span>`;
  icons();
}
privacyButton?.addEventListener('click',()=>{
  privacyOn=!privacyOn;
  try { if(privacyOn)localStorage.setItem(PRIVACY_KEY,'1');else localStorage.removeItem(PRIVACY_KEY); } catch(e) {}
  updatePrivacyControl();
  if(lastPortfolioView)renderPortfolioView(lastPortfolioView);
  if(lastHistoryPoints)renderHistoryChart(lastHistoryPoints);
});
updatePrivacyControl();
if('serviceWorker' in navigator) navigator.serviceWorker.register('/sw.js').catch(()=>{});
