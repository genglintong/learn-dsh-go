// Source excerpts are exact slices of the pinned Git blobs. They are read as
// text only. The URL inside the chapter remains a normal link to GitHub.
(() => {
  'use strict';
  const $=s=>document.querySelector(s);
  const {el,syntax,showCode}=window.DSHBook;
  const modal=$('#compare'), left=$('#course-excerpt'), right=$('#original-excerpt');
  const prefix='https://github.com/deepseek-ai/deepseek-harness/blob/';
  let ticket=0, edition;
  const excerpts=async()=>{
    const read=async path=>{const r=await fetch(path);if(!r.ok)throw Error();return r.json()};
    if(!edition)edition=Promise.all([read('/book/assets/dsh-excerpts.json'),read('/notes.json')])
      .then(([book,notes])=>({...book,notes}))
      .catch(err=>{edition=null;throw err});
    return edition;
  };
  function block(root, rows, start, lang, focus) {
    const content=document.createDocumentFragment();
    for (const [idx,line] of rows.entries()) {
      const number=start+idx;
      const row=el('span',null,'code-row');
      row.dataset.line=number;
      if(number===focus)row.classList.add('here');
      const code=el('span');
      syntax(code,line,lang);
      row.append(code);
      content.append(row);
      if(idx!==rows.length-1)content.append('\n');
    }
    root.replaceChildren(content);
    root.parentElement.scrollTo(0,0);
    const target=root.querySelector('.here');
    if(target){
      const pre=root.parentElement;
      const offset=target.getBoundingClientRect().top-pre.getBoundingClientRect().top;
      if(offset>pre.clientHeight*.65)pre.scrollTop=Math.max(0,offset-pre.clientHeight*.31);
    }
  }
  modal.addEventListener('close',()=>ticket++);
  async function open({chapter,symbol,original,file,line,heading,note,index,total,move}){
    const run=++ticket, solo=!file;
    modal.classList.toggle('solo',solo);
    $('#course-view').hidden=solo;
    $('#compare-step').hidden=solo;
    $('#compare-title').textContent=solo?'原版 DSH · '+symbol:heading+' · 源码对照';
    $('#compare-guide').textContent=note;
    $('#compare-github').href=original;
    $('#origin-language').textContent='原版 DSH · '+(/\.ya?ml#/.test(original)?'YAML':'TypeScript');
    $('#compare-origin').textContent=original.split(/\/blob\/[0-9a-f]+\//).pop().replace(/^packages\//,'');
    left.textContent=right.textContent='正在读取本地源码…';
    if(!solo){
      $('#compare-count').textContent=(index+1)+' / '+total;
      $('#compare-prev').disabled=index===0;
      $('#compare-next').disabled=index===total-1;
      $('#compare-prev').onclick=()=>move(index-1);
      $('#compare-next').onclick=()=>move(index+1);
      $('#compare-file').onclick=()=>{modal.close();showCode(file,line)};
      $('#compare-path').textContent=file.slice(1)+'#L'+line;
    }
    if(!modal.open)modal.showModal();
    modal.querySelector('.pair').scrollTop=0;
    try{
      const [book,go]=await Promise.all([excerpts(),solo?null:fetch(file+'?raw').then(r=>{if(!r.ok)throw Error();return r.text()})]);
      if(run!==ticket||!modal.open)return;
      const uri=prefix+book.commit+'/';
      const key=original.slice(uri.length), text=book.excerpts[key];
      if(!original.startsWith(uri)||!text)throw Error();
      const hint=book.notes[chapter]?.[original+'@'+symbol];
      if(hint)$('#compare-guide').textContent=hint;
      const start=Number(key.match(/#L(\d+)/)[1]);
      const rows=text.split('\n');
      // A symbol can occur in a preceding explanation. Prefer its first
      // executable line, while keeping links to schema comments readable.
      let selected=rows.findIndex(row=>row.includes(symbol)&&!/^\s*(?:\/\/|\/\*|\*|#)/.test(row));
      if(selected<0)selected=rows.findIndex(row=>row.includes(symbol));
      block(right,rows,start,/\.ya?ml#/.test(key)?'yaml':'ts',start+selected);
      if(!solo){
        const from=Math.max(1,line-9), lines=go.split('\n');
        block(left,lines.slice(from-1,line+11),from,'go',line);
      }
    }catch{
      if(run!==ticket)return;
      left.textContent='';
      right.textContent='本地片段未能加载。可打开 GitHub 核对原版。';
    }
  }
  window.DSHBook.compare=open;
  const links=[...document.querySelectorAll('article a.original')];
  if(links.length)excerpts().then(book=>{
    const uri=prefix+book.commit+'/';
    for(const a of links){
      if(!a.href.startsWith(uri)||!book.excerpts[a.href.slice(uri.length)])continue;
      const btn=el('button','读片段','snippet');
      btn.title='在本机阅读 '+a.textContent;
      btn.setAttribute('aria-label',btn.title);
      const chapter=location.pathname==='/book/reading.md'
        ? a.closest('tr')?.querySelector('td a')?.pathname : location.pathname;
      btn.onclick=()=>open({chapter,symbol:a.textContent,original:a.href,note:'在高亮行找到 '+a.textContent+'，向前找它接收的值，再向后跟一次状态变化。'});
      a.after(btn);
    }
  }).catch(()=>{}); // Plain GitHub links still work without the optional preview.
})();
