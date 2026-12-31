(() => {
  'use strict';
  const $ = s => document.querySelector(s);
  const $$ = s => [...document.querySelectorAll(s)];
  const body = document.body;
  function el(tag, text, cls) {
    const node = document.createElement(tag);
    if (text != null) node.textContent = text;
    if (cls) node.className = cls;
    return node;
  }

  const nav = $('#nav'), lab = $('#lab'), shade = $('#shade');
  const small = matchMedia('(max-width: 1119px)');
  const phone = matchMedia('(max-width: 815px)');
  let opener;
  function drawer(which) {
    const open = !!which;
    if (open) opener = document.activeElement;
    body.dataset.drawer = which || '';
    shade.hidden = !open;
    $('#menu').setAttribute('aria-expanded', String(which === 'nav'));
    $('#panel').setAttribute('aria-expanded', String(small.matches ? which === 'lab' : !body.classList.contains('focus')));
    nav.inert = phone.matches && which !== 'nav' || which === 'lab';
    lab.inert = small.matches && which !== 'lab' || which === 'nav';
    $('#read').inert = open;
    if (open) {
      (which === 'nav' ? nav : lab).querySelector('.close-drawer').focus({preventScroll:true});
    } else if (opener) {
      opener.focus({preventScroll:true});
      opener = null;
    }
  }
  $('#menu').onclick = () => drawer('nav');
  $('#panel').onclick = () => {
    if (small.matches) drawer('lab');
    else {
      body.classList.toggle('focus');
      drawer();
    }
  };
  for (const mq of [phone, small]) mq.addEventListener('change', () => drawer());
  drawer();
  for (const b of $$('.close-drawer,#shade,#contents a')) b.addEventListener('click', () => drawer());
  for (const b of $$('[data-pane]')) b.onclick = () => {
    for (const item of $$('[data-pane]')) {
      const selected = item === b;
      item.setAttribute('aria-pressed', String(selected));
      $('#' + item.dataset.pane).hidden = !selected;
    }
  };
  const active = $('.chapter-link[aria-current]');
  if (active && active.offsetTop > nav.clientHeight - 90) nav.scrollTop = active.offsetTop - nav.clientHeight / 2;

  // Explicit progress only. Opening a chapter doesn't imply finishing it.
  const progressSlot = 'dsh-lesson.finished.v1';
  let done = new Set();
  try {
    const list = JSON.parse(localStorage.getItem(progressSlot) || '[]');
    done = new Set(list.filter(n => $$('.chapter-link').some(a=>a.dataset.num === n)));
  } catch {}
  const finish = $('#finish'), id = body.dataset.number;
  function progress() {
    for (const link of $$('.chapter-link')) link.classList.toggle('done', done.has(link.dataset.num));
    $('#progress').textContent = done.size + ' / ' + $('#progressBar').max;
    $('#progressBar').value = done.size;
    if (finish) {
      finish.setAttribute('aria-pressed', String(done.has(id)));
      finish.querySelector('span').textContent = done.has(id) ? '已完成 · 撤销' : '标记本章完成';
    }
  }
  progress();
  if (finish) finish.onclick = () => {
    if (done.has(id)) done.delete(id); else done.add(id);
    progress();
    try { localStorage.setItem(progressSlot, JSON.stringify([...done])); }
    catch { toast('浏览器没有保存进度，刷新后会重置'); }
  };

  let timer;
  function toast(s) {
    const t = $('#toast'); t.textContent = s; t.hidden = false;
    clearTimeout(timer);
    timer = setTimeout(() => { t.hidden = true; }, 2200);
  }
  async function copy(text, btn) {
    try {
      await navigator.clipboard.writeText(text);
      btn.classList.add('copied');
      const label = btn.querySelector('span');
      if (label) label.textContent = '已复制'; else btn.setAttribute('aria-label','已复制');
      setTimeout(() => {
        btn.classList.remove('copied');
        if (label) label.textContent = '复制'; else btn.setAttribute('aria-label','复制源码');
      },1600);
    } catch { toast('请选中代码后手动复制'); }
  }

  // Token colors are added to text nodes only, never by interpreting code as HTML.
  const token = /\/\/.*|"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|`[^`]*`|\b(?:func|import|const|type|var|struct|return|for|range|switch|case|if|else|default|nil|false|true|select|chan|go|package|interface|defer|make|append|len|break|continue|delete|async|await|function|export|let|new|from|class|throw|readonly|extends|void)\b|\b(?:bool|int|float64|string|error|any|byte|number|undefined|[A-Z]\w*)\b|\b\d+(?:\.\d+)?\b/g;
  function syntax(node, text, language) {
    if (text.length>120000 || !['go','ts','js','mjs','json'].includes(language)) {
      node.textContent = text;return;
    }
    const buf = document.createDocumentFragment();
    let pos = 0;
    for (const m of text.matchAll(token)) {
      const s=m[0], kind=s.startsWith('//')?'comment':/^["'`]/.test(s)?'string':/^\d/.test(s)?'numeric':/^[A-Z]/.test(s)?'type':'keyword';
      buf.append(text.slice(pos,m.index),el('span',s,'tok-'+kind));
      pos=m.index+s.length;
    }
    buf.append(text.slice(pos));node.replaceChildren(buf);
  }
  for (const pre of $$('article pre')) {
    const code = pre.querySelector('code');
    if (!code) continue;
    const lang=code.className.replace('language-','') || 'text', text=code.textContent;
    const label=el('div',null,'codebar');
    const copyBtn=el('button');
    copyBtn.innerHTML='<svg><use href="#i-copy"/></svg><span>复制</span>';
    copyBtn.onclick=()=>copy(text,copyBtn);
    label.append(el('span',lang==='sh'?'终端':lang.toUpperCase()),copyBtn);
    const area=el('div',null,'codeblock');
    pre.before(area);area.append(label,pre);
    pre.tabIndex=0;
    syntax(code,text,lang);
  }
  for (const table of $$('article table')) {
    const frame=el('div',null,'scroll-table');
    table.before(frame);frame.append(table);
  }
  for(const a of $$('article a[href^="https:"]')){
    a.target='_blank';a.rel='noreferrer';
    if(a.href.includes('/deepseek-ai/deepseek-harness/blob/'))a.classList.add('original');
  }
  if ($('.home article p:nth-of-type(2) a')) {
    $('.home article p:nth-of-type(2) a').insertAdjacentHTML('beforeend','<svg><use href="#i-right"/></svg>');
  }

  const source=$('#source'),code=$('#code'), name=body.dataset.example;
  const files=name?{start:'/start/'+name+'.go',test:'/go/learn/'+name+'_test.go',solution:'/go/learn/'+name+'.go'}:{};
  const file=body.dataset.deep, deepRoot='/go/'+body.dataset.deepPackage+'/';
  const deep=file?{start:'/deep/'+id+'/'+file+'.go',test:deepRoot+'deep'+id+'_test.go',solution:deepRoot+file+'.go'}:{};
  let activeFiles=files, request=0;
  if(file){
    const heading=$$('article h2').find(h=>h.textContent.includes('进阶实作'));
    if(heading){
      const tools=$('.chapter-tools').cloneNode(true);
      tools.classList.add('deep-tools');
      tools.setAttribute('aria-label','进阶实作源码');
      tools.querySelector('button').lastChild.textContent='运行时起点';
      heading.after(tools);
    }
  }
  async function showCode(path, line=0) {
    const ticket=++request;
    if(!source.open) source.showModal();
    activeFiles=Object.values(deep).includes(path)?deep:files;
    const tab=Object.keys(activeFiles).find(t=>activeFiles[t]===path);
    $('#src-tabs').hidden=!tab;
    for (const b of $$('#src-tabs button')) b.setAttribute('aria-pressed',String(b.dataset.tab===tab));
    $('#filename').textContent=path.replace('/deep/'+id+'/','go/_deep'+id+'/').replace(/^\/start\/cart\//,'go/_cart/').replace(/^\/start\//,'go/_work/').replace(/^\//,'');
    code.textContent='正在读取…';$('#copy-source').disabled=true;
    try {
      const res=await fetch(path+'?raw');
      if(!res.ok)throw Error();
      const data=await res.text();
      if(ticket!==request)return;
      const language=path.split('.').pop();
      let target;
      if(line){
        const lines=data.split('\n');
        if(!Number.isInteger(line)||line<1||line>lines.length)throw Error();
        const before=el('span'),after=el('span');
        target=el('mark');target.id='L'+line;
        const start=lines.slice(0,line-1).join('\n');
        syntax(before,line===1?'':start+'\n',language);
        syntax(target,lines[line-1],language);
        syntax(after,line===lines.length?'':'\n'+lines.slice(line).join('\n'),language);
        code.replaceChildren(before,target,after);
        $('#filename').textContent+=' · L'+line;
      }else syntax(code,data,language);
      $('#copy-source').disabled=false;
      const scroll=source.querySelector('pre');
      scroll.scrollTo(0,0);
      const todo=Array.from(code.querySelectorAll('.tok-comment')).find(n=>n.textContent.startsWith('// TODO '));
      if(tab==='start'&&todo) target=todo;
      if(target) scroll.scrollTop=Math.max(0,target.getBoundingClientRect().top-scroll.getBoundingClientRect().top-Math.min(130,scroll.clientHeight*.36));
    } catch { if(ticket===request)code.textContent='未找到这份源码，请检查仓库文件。'; }
  }
  for(const b of $$('[data-tab]'))b.onclick=()=>{
    const group=b.closest('#src-tabs')?activeFiles:b.closest('.deep-tools')?deep:files;
    showCode(group[b.dataset.tab]);
  };
  $('#copy-source').onclick=()=>copy(code.textContent,$('#copy-source'));
  document.addEventListener('click',e=>{
    const a=e.target.closest('a[href]');
    if(!a||a.origin!==location.origin||e.metaKey||e.ctrlKey||e.shiftKey||e.altKey)return;
    if(/\.(go|ts|mjs|json)$/.test(a.pathname)){
      e.preventDefault();showCode(a.pathname,/^#L\d+$/.test(a.hash)?Number(a.hash.slice(2)):0);
    }
  });
  window.DSHBook = {el, syntax, toast, showCode};
  for(const d of $$('dialog')){
    d.querySelector('[data-close]').onclick=()=>d.close();
    d.addEventListener('click',e=>{
      const r=d.getBoundingClientRect();
      if(e.target===d&&(e.clientX<r.left||e.clientX>r.right||e.clientY<r.top||e.clientY>r.bottom))d.close();
    });
  }

  const finder=$('#finder'),query=$('#query'),results=$('#results');
  let items=null,cursor=-1;
  function renderMatches() {
    if(!items)return;
    const q=query.value.trim().toLowerCase();
    cursor=-1;results.replaceChildren();
    if(!q){
      results.append(el('p','按章节、符号或错误码检索'));
      for(const term of ['第一次模型调用','tool_denied','toolCallId','分支','SDK']){
        const b=el('button',term,'term');
        b.onclick=()=>{query.value=term;renderMatches();query.focus()};
        results.append(b);
      }
      return;
    }
    const found=[];
    for (const item of items){
      const title=item.title.toLowerCase(),head=item.heading.toLowerCase(),at=item.body.toLowerCase().indexOf(q);
      const score=title.startsWith(q)?6:head.startsWith(q)?5:title.includes(q)?4:head.includes(q)?3:at>=0?1:0;
      if(score)found.push({item,at,score:score+(item.url.startsWith('/book/')?.25:0)});
    }
    found.sort((a,b)=>b.score-a.score);
    results.append(el('p',found.length?('找到 '+found.length+' 个相关段落'):'没有找到匹配内容，试试更短的词。'));
    for(const {item,at} of found.slice(0,36)){
      const a=el('a');a.href=item.url;
      const caption=el('strong',item.title+(item.heading?'　·　'+item.heading:''));
      const line=el('span'),from=Math.max(0,at-28);
      if(at>=0)line.append(from?'…':'',item.body.slice(from,at),el('mark',item.body.slice(at,at+q.length)),item.body.slice(at+q.length,at+q.length+60));
      else line.textContent=item.body.slice(0,90);
      a.append(caption,line);a.onclick=()=>finder.close();results.append(a);
    }
  }
  async function search() {
    if(document.querySelector("dialog[open]"))return;
    drawer();finder.showModal();query.focus();query.select();
    if(!items)try{
      const res=await fetch('/index.json');items=await res.json();
    }catch{results.textContent='索引加载失败，请检查本地服务。';return}
    renderMatches();
  }
  $('#search').onclick=search;
  if(!/Mac/.test(navigator.platform))$('#search kbd').textContent='Ctrl K';
  query.oninput=renderMatches;
  query.addEventListener('keydown',e=>{
    const links=$$('#results a');
    if(!links.length)return;
    if(e.key==='Enter'){e.preventDefault();links[Math.max(0,cursor)].click();return}
    if(!['ArrowUp','ArrowDown'].includes(e.key))return;
    e.preventDefault();cursor=(cursor+(e.key==='ArrowDown'?1:-1)+links.length)%links.length;
    for(const [i,a] of links.entries())a.classList.toggle('chosen',i===cursor);
    links[cursor].scrollIntoView({block:'nearest'});
  });
  document.addEventListener('keydown',e=>{
    if(e.key==='Escape' && !document.querySelector('dialog[open]'))drawer();
    if(((e.ctrlKey||e.metaKey)&&e.key.toLowerCase()==='k')||
        (e.key==='/'&&!e.target.closest('input,textarea,select,dialog'))){e.preventDefault();search()}
  });
})();
