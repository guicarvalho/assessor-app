const el = id => document.getElementById(id);
const safe = value => String(value ?? 'Não informado').replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
const categoryLabel = value => ({'ações':'Ações','fiis':'FIIs','etfs':'ETFs','etfs internacionais':'ETFs internacionais','cdbs':'CDBs','títulos públicos':'Títulos públicos','fundos':'Fundos','stocks':'Stocks','reits':'REITs','bonds':'Bonds','outros':'Outros'}[String(value||'').trim().toLocaleLowerCase('pt-BR')] || String(value||'Não informado').trim());
const categoryKey = value => ({'ações':'equities','fiis':'fiis','etfs':'etfs','etfs internacionais':'intl-etfs','cdbs':'cdbs','títulos públicos':'bonds','fundos':'funds','stocks':'stocks','reits':'reits','bonds':'us-bonds','outros':'other'}[String(value||'').trim().toLocaleLowerCase('pt-BR')] || 'other');
const categoryIcon = value => ({equities:'chart-no-axes-combined',fiis:'building-2',etfs:'chart-no-axes-column-increasing','intl-etfs':'globe',cdbs:'badge-dollar-sign',bonds:'landmark',funds:'briefcase-business',stocks:'trending-up',reits:'building','us-bonds':'scroll-text',other:'shapes'}[categoryKey(value)]);
const money = value => value == null ? 'Pendente' : Number(value).toLocaleString('pt-BR', {style:'currency',currency:'BRL'});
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
async function request(url, options) { const r = await fetch(url, options); const text = await r.text(); let d = {}; try { d = text ? JSON.parse(text) : {}; } catch { if (!r.ok) throw new Error(text || 'Não foi possível concluir a operação.'); throw new Error('Resposta inválida do servidor.'); } if (!r.ok) throw new Error(d.error || d.message || 'Não foi possível concluir a operação.'); return d; }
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
function renderInstitutionChart(data) {
  const target=el('institution-chart');
  if(!target)return;
  const groups=(data?.groups||[]).filter(x=>x.dimension==='instituicao').sort((a,b)=>Number(b.value_brl)-Number(a.value_brl));
  if(!groups.length){target.innerHTML='<p class="chart-empty">Não há valores convertidos por instituição nesta data.</p>';return;}
  const max=Math.max(...groups.map(x=>Number(x.value_brl)||0),0);
  target.innerHTML=`${data.complete?'':'<p class="chart-note">Subtotal convertido; a carteira está parcial.</p>'}<ul class="institution-list">${groups.map(x=>`<li><span class="institution-name">${safe(x.label)}</span><span class="institution-track" aria-hidden="true"><i style="width:${max?Number(x.value_brl)/max*100:0}%"></i></span><span class="institution-amount"><strong>${money(x.value_brl)}</strong>${x.percent==null?'':`<small>${safe(x.percent)}%</small>`}</span></li>`).join('')}</ul>`;
}
let historyRequest=0;
async function historyChart(date='') {
  const target=el('history-chart');
  if(!target)return;
  const requestId=++historyRequest;
  try {
    const result=await request('/api/portfolio/history'+(date?`?to=${encodeURIComponent(date)}`:''));
    if(requestId!==historyRequest)return;
    renderHistoryChart(result);
  } catch(e) {
    if(requestId===historyRequest)target.innerHTML=`<p class="chart-empty">${safe(e.message)}</p>`;
  }
}
function renderHistoryChart(points) {
  const target=el('history-chart');
  if(!target)return;
  const complete=points.filter(x=>x.complete&&x.value_brl!=null&&Number.isFinite(Number(x.value_brl)));
  if(complete.length<2){
    target.innerHTML=`<p class="chart-empty">${points.length?'São necessárias duas datas com conversão completa para traçar a evolução.':'O histórico aparecerá após confirmar a primeira carteira.'}</p>`;
    return;
  }
  const width=720,height=270,pad={top:16,right:18,bottom:38,left:92},plotW=width-pad.left-pad.right,plotH=height-pad.top-pad.bottom;
  let values=complete.map(x=>Number(x.value_brl)),min=Math.min(...values),max=Math.max(...values);
  if(min===max){const delta=Math.abs(max)*.08||1;min-=delta;max+=delta;}
  const y=value=>pad.top+(max-value)/(max-min)*plotH;
  const x=index=>pad.left+index/(points.length-1)*plotW;
  const amountAxis=new Intl.NumberFormat('pt-BR',{style:'currency',currency:'BRL',notation:'compact',maximumFractionDigits:1});
  const dateLabel=value=>{const [year,month,day]=value.split('-').map(Number);return new Intl.DateTimeFormat('pt-BR',{day:'2-digit',month:'short',year:'2-digit',timeZone:'UTC'}).format(new Date(Date.UTC(year,month-1,day,12)));};
  let path='',open=false;
  points.forEach((point,index)=>{if(!point.complete||point.value_brl==null){open=false;return;}path+=`${open?'L':'M'}${x(index).toFixed(1)},${y(Number(point.value_brl)).toFixed(1)} `;open=true;});
  const grid=Array.from({length:4},(_,i)=>{const value=max-(max-min)*i/3,py=pad.top+plotH*i/3;return `<g><line class="chart-gridline" x1="${pad.left}" y1="${py}" x2="${width-pad.right}" y2="${py}"/><text class="chart-axis-label" x="${pad.left-10}" y="${py+4}" text-anchor="end">${amountAxis.format(value)}</text></g>`}).join('');
  const last=complete[complete.length-1],lastIndex=points.indexOf(last),desc=`${complete.length} snapshots com conversão completa, de ${dateLabel(complete[0].data_base)} a ${dateLabel(last.data_base)}. Valores entre ${money(Math.min(...values))} e ${money(Math.max(...values))}.`;
  const xTickIndices=[0,Math.floor((points.length-1)/2),points.length-1]; const xLabels=xTickIndices.filter((v,i,a)=>a.indexOf(v)===i).map(index=>`<text class="chart-axis-label" x="${x(index)}" y="${height-8}" text-anchor="${index===0?'start':index===points.length-1?'end':'middle'}">${dateLabel(points[index].data_base)}</text>`).join('');
  target.innerHTML=`<svg class="history-svg" viewBox="0 0 ${width} ${height}" role="img" aria-label="${safe(desc)}"><title>Evolução do patrimônio</title><desc>${safe(desc)}</desc>${grid}${xLabels}<path class="history-line" d="${path.trim()}"/><circle class="history-point" cx="${x(lastIndex)}" cy="${y(Number(last.value_brl))}" r="4"><title>${dateLabel(last.data_base)}: ${money(last.value_brl)}</title></circle></svg>${points.some(x=>!x.complete)?'<p class="chart-note">Datas sem conversão completa não entram no traçado.</p>':''}`;
}
async function portfolio() { if(!el('summary') && !el('positions-content')) return; try { if(el('message')) el('message').textContent = '';  const date = el('date').value; const r = await request('/api/portfolio' + (date ? `?date=${encodeURIComponent(date)}` : '')); if (r.status === 'not_found' || !r.data) { const empty = date ? 'Não há carteira registrada nesta data.' : 'Nenhuma carteira confirmada. Importe um arquivo para começar.'; if(el('summary')) el('summary').innerHTML = `<p>${empty}</p>`; if(el('groups')) el('groups').innerHTML = ''; if(el('allocation-bar')) { el('allocation-bar').innerHTML = ''; el('allocation-bar').setAttribute('aria-label',empty); } for(const id of ['asset-count','institution-count','coverage']) if(el(id)) el(id).textContent = '—'; if(el('positions-content')) el('positions-content').innerHTML = `<p>${date ? empty : 'Não há posições registradas nesta data.'}</p>`; renderInstitutionChart(null); return; } const d = r.data; renderInstitutionChart(d); if(el('summary')) el('summary').innerHTML = `<strong>${money(d.complete ? d.total_brl : d.known_subtotal_brl)}</strong><p class="summary-meta">${new Date(r.data_base+'T00:00:00').toLocaleDateString('pt-BR')} · ${(d.positions||[]).length} ${(d.positions||[]).length===1?'ativo':'ativos'}</p>` + (r.warnings || []).map(w => `<p class="summary-note">${safe(w.message || w)}</p>`).join(''); const groups = d.groups || []; if(el('groups')) { const classes=groups.filter(x=>x.dimension==='classe'); const total=classes.reduce((n,x)=>n+Number(x.value_brl||0),0); const bar=el('allocation-bar'); if(bar) { bar.innerHTML=classes.map((x,i)=>`<span style="width:${total?Number(x.value_brl)/total*100:0}%;background:${categoryColor(x.label)}" title="${safe(categoryLabel(x.label))}"></span>`).join(''); bar.setAttribute('aria-label',classes.map(x=>`${categoryLabel(x.label)}: ${x.percent??'—'}%`).join(', ')); } el('groups').innerHTML=classes.map((x,i)=>`<div class="legend-item" style="--swatch:${categoryColor(x.label)}"><span>${safe(categoryLabel(x.label))}</span><b>${x.percent==null?'—':safe(x.percent)+'%'}</b><strong>${money(x.value_brl)}</strong></div>`).join(''); const count=el('asset-count'); if(count) count.textContent=(d.positions||[]).length; const inst=el('institution-count'); if(inst) inst.textContent=new Set((d.positions||[]).flatMap(p=>(p.accounts||[]).map(a=>a.institution))).size; const cov=el('coverage'); if(cov) cov.textContent=d.complete?'Completa':'Parcial'; } const positions = d.positions || []; if(el('positions-content')) { if(!positions.length){el('positions-content').innerHTML='<p>Nenhuma posição encontrada nesta data.</p>';}else{const classes=[...new Set(positions.map(p=>p.class))].sort((a,b)=>categoryLabel(a).localeCompare(categoryLabel(b),'pt-BR'));el('positions-content').innerHTML=classes.map(cls=>{const items=positions.filter(p=>p.class===cls);const sum=items.reduce((n,p)=>n+Number(p.value_brl||0),0);return `<details class="asset-class-section"><summary class="asset-class-heading"><div class="class-heading-main"><span class="class-title category-${categoryKey(cls)}">${safe(categoryLabel(cls))}</span><span class="asset-count-label">${items.length} ${items.length===1?'ativo':'ativos'}</span></div><div class="class-heading-right"><strong>${money(sum)}</strong><i class="accordion-chevron" data-lucide="chevron-down" aria-hidden="true"></i></div></summary><div class="asset-list">${items.map(p=>`<article class="asset-row"><div class="asset-mark category-${categoryKey(p.class)}"><i data-lucide="${categoryIcon(p.class)}"></i></div><div class="asset-main"><strong>${safe(p.asset)}</strong><span>${safe(p.asset_id)} · ${(p.accounts||[]).map(a=>`${safe(a.institution)} / ${safe(a.account)}`).join(', ')}</span></div><div class="asset-value"><strong>${money(p.value_brl)}</strong><span>${(p.accounts||[]).map(a=>`${safe(a.currency)} ${safe(a.value_original)}`).join(' · ')}</span></div></article>`).join('')}</div></details>`}).join('');}} icons(); } catch(e) { error(e); } }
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
el('date')?.addEventListener('change',()=>{portfolio();historyChart(el('date').value);}); el('latest-date')?.addEventListener('click',()=>{el('date').value='';portfolio();historyChart('');}); el('refresh')?.addEventListener('click',()=>{portfolio();historyChart(el('date')?.value||'');}); dates().catch(error); portfolio(); historyChart(el('date')?.value||'');

const themeButton=el('theme-toggle');
const savedTheme=localStorage.getItem('assessor-theme');
if(savedTheme==='dark'||(!savedTheme&&matchMedia('(prefers-color-scheme: dark)').matches)) document.documentElement.dataset.theme='dark';
function updateThemeControl(){if(!themeButton)return;const dark=document.documentElement.dataset.theme==='dark';themeButton.setAttribute('aria-pressed',String(dark));themeButton.innerHTML=`<i data-lucide="${dark?'sun':'moon'}"></i><span>${dark?'Modo claro':'Modo noturno'}</span>`;icons();}
updateThemeControl();
themeButton?.addEventListener('click',()=>{const dark=document.documentElement.dataset.theme!=='dark';document.documentElement.dataset.theme=dark?'dark':'light';localStorage.setItem('assessor-theme',dark?'dark':'light');updateThemeControl();});
