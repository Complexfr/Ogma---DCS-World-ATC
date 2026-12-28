// Langue de la fenêtre. Les pages sont écrites en français ; ce script les traduit
// d'après OG.t, une liste de paires [français, traduction] ajoutée par i18n.go.
(()=>{
const ex=new Map,out=new Set,pat=[],frag=[],memo=new Map,N=s=>s.replace(/\s+/g,' ').trim(),H=/%\.?\d*[sdvcf]/g;
const rx=s=>s.replace(/[.*+?^${}()|[\]\\]/g,'\\$&'),up=s=>s.charAt(0).toUpperCase()+s.slice(1),low=s=>s.charAt(0).toLowerCase()+s.slice(1);
for(const[f,t]of OG.t){if(f.search(H)<0){ex.set(f,t);out.add(t);if(!/</.test(f)&&(f.length>9||/ /.test(f)&&f.length>6))frag.push([f,t])}
 else pat.push([new RegExp('^'+f.split(H).map(rx).join('(.+?)')+'$','s'),t,f.replace(H,'').length])}
pat.sort((a,b)=>b[2]-a[2]);frag.sort((a,b)=>b[0].length-a[0].length);
const colon=OG.l==='zh'?'：':': ',word=/[\p{L}\p{N}]/u;
function exact(s){if(ex.has(s))return ex.get(s);const l=low(s),u=up(s);if(ex.has(u))return low(ex.get(u));if(ex.has(l))return up(ex.get(l))}
// Cherche une traduction complète : telle quelle, par un modèle, puis morceau par morceau.
function find(s,d=0){
 let r=exact(s);if(r!=null)return r;if(d>5||!word.test(s)||/^[\d\s.,:/%°+−-]+$/.test(s))return null;
 const e=s.match(/^(.+?)([.…!]?)$/s);if(e[2]&&(r=exact(e[1]))!=null)return r+(OG.l==='zh'&&e[2]==='.'?'。':e[2]);if(!e[2]&&(r=exact(s+'.'))!=null)return r.replace(/[.。]$/,'');
 if(s.includes(' · '))return parts(s,' · ',' · ',d);
 for(const[p,t]of pat){const m=s.match(p);if(m){let i=0;return t.replace(/%\.?\d*[sdvcf]|\$(\d)/g,(x,n)=>any(m[n?+n:++i],d+1))}}
 for(const[a,b]of[['. ',OG.l==='zh'?'。':'. '],[' ; ','; '],[' : ',colon],[', ',', ']])if(s.includes(a)&&(r=parts(s,a,b,d))!=null)return r;
 return null}
function parts(s,a,b,d){let hit=0;const l=s.split(a).map(x=>{const r=find(x,d+1)??fall(x);if(r!=null)hit=1;return r??x});return hit?l.join(b):null}
// Dernier recours : les plus longs morceaux connus, entre deux limites de mots.
function fall(s){let hit=0;for(const[f,t]of frag){let i=s.indexOf(f);if(i<0||f.length<s.length/6)continue;const a=s[i-1]||' ',b=s[i+f.length]||' ';if(word.test(a)||word.test(b))continue;s=s.slice(0,i)+t+s.slice(i+f.length);hit=1}return hit?s:null}
const any=(s,d=0)=>{const k=N(s);if(!k||out.has(k)&&!ex.has(k))return s;if(!memo.has(k)){if(memo.size>4000)memo.clear();const r=find(k,d)??fall(k);memo.set(k,r)}
 const r=memo.get(k);if(r==null){if(OG.miss&&word.test(k))OG.miss(k);return s}out.add(r);return s.match(/^\s*/)[0]+r+s.match(/\s*$/)[0]};
OG.T=any;
const inl=new Set(['B','I','EM','SMALL','A','BR','SPAN','CODE','KBD','STRONG']),raw='b[lang],body [lang=en],[data-raw],style,script,textarea,canvas,q';
// Ce qui a été dit à la radio reste tel quel ; les messages d'Ogma sont traduits.
const said=p=>p.matches('.e:not(.info)')||p.matches('.e>span:not(.nt),#log>div>span+span+span')||p.matches('#t>.atc>span+span,#t>.moi>span+span')&&!/^(Toi|ATC) : /.test(p.firstChild.data);
const unit=e=>[...e.childNodes].some(n=>n.nodeType===3&&n.data.trim())&&e.children.length>0&&[...e.querySelectorAll('*')].every(x=>inl.has(x.tagName)&&!x.id&&!x.onclick);
const done=new WeakMap; // texte affiché -> texte français d'origine
function attrs(e){for(const a of['placeholder','title','aria-label','alt']){const v=e.getAttribute(a);if(v&&v.trim()){const t=any(v);if(t!==v)e.setAttribute(a,t)}}}
function text(n,live){const p=n.parentElement;if(!n.data.trim()||!p||p.closest(raw)||said(p))return;const t=any(n.data);if(t===n.data)return;
 if(p.tagName==='OPTION'&&!p.hasAttribute('value'))p.setAttribute('value',p.value);if(live)done.set(p,[n.data,t]);n.data=t}
function walk(e,live){if(e.nodeType===3)return text(e,live);if(e.nodeType!==1)return;if(e.matches(raw)){attrs(e);return}attrs(e);
 if(unit(e)){const k=N(e.innerHTML);if(ex.has(k)){e.innerHTML=ex.get(k);return}}
 for(const c of[...e.childNodes])walk(c,live)}
// Le code des pages compare ce qu'il a écrit à ce qu'il veut écrire : il relit le français.
const D=Object.getOwnPropertyDescriptor(Node.prototype,'textContent');
Object.defineProperty(Element.prototype,'textContent',{configurable:true,get(){const v=D.get.call(this),d=done.get(this);return d&&d[1]===v?d[0]:v},set(v){D.set.call(this,v)}});
OG.page=()=>{
 walk(document.body);const T=document.querySelector('title');if(T)text(T.firstChild||T);
 if(OG.awacs){const w=document.createTreeWalker(document.body,4);while(w.nextNode())if(w.currentNode.data.includes('Magic'))w.currentNode.data=w.currentNode.data.replaceAll('Magic',OG.awacs)}
 const opt={childList:true,characterData:true,subtree:true,attributes:true,attributeFilter:['placeholder','title','aria-label']},
 M=new MutationObserver(l=>{M.disconnect();try{const s=new Set;for(const m of l){if(m.type==='attributes')attrs(m.target);else if(m.type==='characterData')s.add(m.target);else m.addedNodes.forEach(n=>s.add(n))}
  for(const n of s)if(n.isConnected)walk(n,true)}finally{M.observe(document.documentElement,opt)}});M.observe(document.documentElement,opt)};
})();
