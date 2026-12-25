#!/usr/bin/env node
import fs from 'node:fs';
import path from 'node:path';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const rootDir = process.cwd();
const webDir = path.join(rootDir, 'web');
const subsetPath = path.join(webDir, 'lucide-0.468.0-subset.min.js');
const vendorPath = path.join(rootDir, 'scripts', 'vendor', 'lucide-0.468.0.min.js');
const isCheck = process.argv.includes('--check');

function pascalCase(name) {
  return name
    .split('-')
    .map((part) => part.charAt(0).toUpperCase() + part.slice(1))
    .join('');
}

function escapeAttr(value) {
  return String(value).replace(/&/g, '&amp;').replace(/"/g, '&quot;');
}

function collectUsedIcons() {
  const icons = new Set();
  const files = fs
    .readdirSync(webDir)
    .filter((f) => (f.endsWith('.html') || f.endsWith('.js')) && !f.startsWith('lucide-') && !f.endsWith('.test.js'))
    .sort();

  for (const file of files) {
    const src = fs.readFileSync(path.join(webDir, file), 'utf8');

    // Static or inline template attributes: data-lucide="icon-name"
    for (const m of src.matchAll(/\bdata-lucide="([a-z0-9-]+)"/g)) {
      icons.add(m[1]);
    }

    // Dynamic helper calls: makeIcon('icon-name') / makeIcon("icon-name")
    for (const m of src.matchAll(/\bmakeIcon\(\s*['"]([a-z0-9-]+)['"]\s*\)/g)) {
      icons.add(m[1]);
    }

    // setAttribute('data-lucide', 'icon-name')
    for (const m of src.matchAll(/setAttribute\(\s*['"]data-lucide['"]\s*,\s*['"]([a-z0-9-]+)['"]\s*\)/g)) {
      icons.add(m[1]);
    }

    // Object map in app.js: const categoryIcon = value => ({...}[...]);
    for (const m of src.matchAll(/\bcategoryIcon\s*=\s*[^=]*=>\s*\(\{([^}]+)\}/g)) {
      for (const pair of m[1].matchAll(/:\s*['"]([a-z0-9-]+)['"]/g)) {
        icons.add(pair[1]);
      }
    }

    // Ternary string icon assignments: badgeIcon = ... / opBadge.appendChild(makeIcon(...))
    for (const m of src.matchAll(/\bbadgeIcon\s*=\s*([^;\n]+)/g)) {
      for (const lit of m[1].matchAll(/['"]([a-z0-9-]+)['"]/g)) {
        // Skip comparison tokens like 'buy', 'sell' by validating against lucide when generating,
        // and filtering out known non-icon kind literals below.
        if (lit[1] !== 'buy' && lit[1] !== 'sell' && lit[1] !== 'income') {
          icons.add(lit[1]);
        }
      }
    }
    for (const m of src.matchAll(/\bmakeIcon\(([^)]+)\)/g)) {
      const expr = m[1];
      if (!/['"]/.test(expr)) continue;
      // Extract string literals inside ternary expressions (e.g. isMulti ? 'layers' : (opType === 'sell' ? 'arrow-down-right' : 'arrow-up-right'))
      for (const part of expr.matchAll(/\?\s*['"]([a-z0-9-]+)['"]|:\s*['"]([a-z0-9-]+)['"]/g)) {
        const name = part[1] || part[2];
        if (name) icons.add(name);
      }
    }
  }

  return [...icons].sort();
}

function readSubsetIconNames() {
  if (!fs.existsSync(subsetPath)) {
    return null;
  }
  const src = fs.readFileSync(subsetPath, 'utf8');
  const match = src.match(/const D=(\{[\s\S]*?\});\s*\nconst B=/);
  if (!match) {
    throw new Error(`Formato inesperado em ${path.relative(rootDir, subsetPath)}`);
  }
  return Object.keys(JSON.parse(match[1])).sort();
}

function findHtmlIssues() {
  const issues = [];
  const htmlFiles = fs.readdirSync(webDir).filter((f) => f.endsWith('.html')).sort();
  for (const file of htmlFiles) {
    const src = fs.readFileSync(path.join(webDir, file), 'utf8');
    const uninlined = [...src.matchAll(/<i\b[^>]*\bdata-lucide="([a-z0-9-]+)"[^>]*><\/i>/g)].map((m) => m[1]);
    if (uninlined.length > 0) {
      issues.push(`${file}: ${uninlined.length} ícone(s) ainda em <i> não inlinado (${[...new Set(uninlined)].join(', ')})`);
    }
    if (src.includes('/lucide-0.468.0.min.js')) {
      issues.push(`${file}: ainda referencia /lucide-0.468.0.min.js antigo`);
    }
  }
  return issues;
}

function checkMode() {
  const used = collectUsedIcons();
  const subset = readSubsetIconNames();
  const errors = [];

  if (!subset) {
    errors.push(`Arquivo ausente: ${path.relative(rootDir, subsetPath)}`);
  } else {
    const subsetSet = new Set(subset);
    const usedSet = new Set(used);
    const missing = used.filter((name) => !subsetSet.has(name));
    const unused = subset.filter((name) => !usedSet.has(name));

    if (missing.length > 0) {
      errors.push(`Ícones usados mas ausentes no subset: ${missing.join(', ')}`);
    }
    if (unused.length > 0) {
      errors.push(`Ícones no subset que não são mais usados: ${unused.join(', ')}`);
    }
  }

  for (const issue of findHtmlIssues()) {
    errors.push(issue);
  }

  if (errors.length > 0) {
    console.error('Ícones desatualizados:');
    for (const err of errors) {
      console.error(`  - ${err}`);
    }
    console.error('Rode `make icons` para sincronizar.');
    process.exit(1);
  }

  console.log(`Ícones sincronizados (${used.length} ícones em uso).`);
}

function renderInlineSvg(lucide, name, rawAttrs) {
  const def = lucide.icons[pascalCase(name)];
  if (!def || !Array.isArray(def[2])) {
    throw new Error(`Ícone inválido ou não encontrado no Lucide: ${name}`);
  }

  const attrs = {};
  for (const m of rawAttrs.matchAll(/([a-zA-Z0-9:-]+)(?:="([^"]*)")?/g)) {
    attrs[m[1]] = m[2] !== undefined ? m[2] : '';
  }

  const classes = ['lucide', `lucide-${name}`];
  if (attrs.class) classes.push(...attrs.class.split(/\s+/).filter(Boolean));

  const merged = {
    xmlns: 'http://www.w3.org/2000/svg',
    width: '24',
    height: '24',
    viewBox: '0 0 24 24',
    fill: 'none',
    stroke: 'currentColor',
    'stroke-width': '2',
    'stroke-linecap': 'round',
    'stroke-linejoin': 'round',
    class: [...new Set(classes)].join(' '),
  };

  for (const [k, v] of Object.entries(attrs)) {
    if (k === 'class' || k === 'data-lucide') continue;
    merged[k] = v;
  }
  merged['data-lucide'] = name;

  const attrStr = Object.entries(merged)
    .map(([k, v]) => `${k}="${escapeAttr(v)}"`)
    .join(' ');
  const children = def[2]
    .map(([tag, childAttrs]) => {
      const ca = Object.entries(childAttrs)
        .map(([k, v]) => `${k}="${escapeAttr(v)}"`)
        .join(' ');
      return `<${tag} ${ca}/>`;
    })
    .join('');

  return `<svg ${attrStr}>${children}</svg>`;
}

function syncMode() {
  if (!fs.existsSync(vendorPath)) {
    throw new Error(`Fonte Lucide não encontrada em ${path.relative(rootDir, vendorPath)}`);
  }
  const lucide = require(vendorPath);
  const used = collectUsedIcons();
  const defs = {};
  const missingFromVendor = [];

  for (const name of used) {
    const def = lucide.icons[pascalCase(name)];
    if (!def || !Array.isArray(def[2])) {
      missingFromVendor.push(name);
      continue;
    }
    defs[name] = def[2];
  }

  if (missingFromVendor.length > 0) {
    throw new Error(`Ícone(s) não encontrado(s) no Lucide v0.468.0: ${missingFromVendor.join(', ')}`);
  }

  const code = `/* Lucide Icons subset (v0.468.0, ISC License) - ${used.length} icons used by Assessor */
/* Gerado por scripts/sync-icons.mjs - não edite manualmente; rode \`make icons\`. */
(function(g){"use strict";
const D=${JSON.stringify(defs)};
const B={xmlns:"http://www.w3.org/2000/svg",width:24,height:24,viewBox:"0 0 24 24",fill:"none",stroke:"currentColor","stroke-width":2,"stroke-linecap":"round","stroke-linejoin":"round"};
const NS="http://www.w3.org/2000/svg";
function mk(t,a,c){const e=document.createElementNS(NS,t);for(const k in a)e.setAttribute(k,String(a[k]));if(c)for(let i=0;i<c.length;i++)e.appendChild(mk(c[i][0],c[i][1],c[i][2]));return e;}
function toSvg(name,attrs){const node=D[name];if(!node)return null;const merged=Object.assign({},B,attrs);const cls=["lucide","lucide-"+name];if(merged.class)cls.push(merged.class);merged.class=[...new Set(cls.join(" ").split(/\\s+/).filter(Boolean))].join(" ");return mk("svg",merged,node);}
function replaceEl(el,nameAttr,extra){if(el.tagName&&el.tagName.toLowerCase()==="svg")return;const name=el.getAttribute(nameAttr);if(!name||!D[name])return;const a={};for(let i=0;i<el.attributes.length;i++){const at=el.attributes[i];a[at.name]=at.value;}delete a[nameAttr];Object.assign(a,extra);a["data-lucide"]=name;const svg=toSvg(name,a);if(svg&&el.parentNode)el.parentNode.replaceChild(svg,el);}
function createIcons(opts){if(typeof document==="undefined")return;const o=opts||{},attr=o.nameAttr||"data-lucide",extra=o.attrs||{};const list=document.querySelectorAll("["+attr+"]");for(let i=0;i<list.length;i++)replaceEl(list[i],attr,extra);}
g.lucide={icons:D,createIcons:createIcons,createElement:function(node,attrs){return mk("svg",Object.assign({},B,attrs),node);}};
if(typeof document!=="undefined"){if(document.readyState==="loading")document.addEventListener("DOMContentLoaded",function(){createIcons();});else createIcons();}
})(typeof globalThis!=="undefined"?globalThis:this);
`;

  fs.writeFileSync(subsetPath, code);

  let totalInlined = 0;
  const htmlFiles = fs.readdirSync(webDir).filter((f) => f.endsWith('.html')).sort();
  for (const file of htmlFiles) {
    const filePath = path.join(webDir, file);
    const original = fs.readFileSync(filePath, 'utf8');
    let next = original.replace(/<i\b([^>]*\bdata-lucide="([a-z0-9-]+)"[^>]*)><\/i>/g, (_, rawAttrs, name) => {
      totalInlined++;
      return renderInlineSvg(lucide, name, rawAttrs);
    });
    next = next.replace(
      /<script src="\/lucide-0\.468\.0\.min\.js"><\/script>/g,
      '<script src="/lucide-0.468.0-subset.min.js" defer></script>'
    );
    next = next.replace(
      /<script>document\.addEventListener\('DOMContentLoaded',\(\)=>lucide\.createIcons\(\)\);<\/script>/g,
      ''
    );
    if (next !== original) {
      fs.writeFileSync(filePath, next);
    }
  }

  console.log(`Subset atualizado: ${used.length} ícones (${code.length} bytes), ${totalInlined} SVG(s) inlinado(s).`);
}

if (isCheck) {
  checkMode();
} else {
  syncMode();
}
