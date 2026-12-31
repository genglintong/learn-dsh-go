// Guest code only. The worker installs this closure in a new QuickJS realm.
// It receives no native function, module loader, process or filesystem.
export const guest = String.raw`(() => {
  'use strict';
  const memory = new Map(), labels = new WeakMap(), photos = new WeakMap();
  const read = JSON.parse, write = JSON.stringify;
  let task;
  const constant = (name, value) => Object.defineProperty(globalThis, name, {value, configurable:false, writable:false});
  for (const sample of [()=>{}, async()=>{}, function*(){}, async function*(){}]) {
    Object.defineProperty(Object.getPrototypeOf(sample), 'constructor', {value:undefined, configurable:false, writable:false});
  }
  for(const key of ['Function','eval','process','require','module','setTimeout','clearTimeout'])constant(key,undefined);
  class ToolCallError extends Error {
    constructor(toolName, message) {super(message); this.name = 'ToolCallError'; this.toolName = toolName;}
  }
  class Image { constructor(ref) {Object.assign(this, ref);Object.freeze(this)} }
  constant('ToolCallError',ToolCallError);
  constant('Image',Image);

  const stringify = (x, path = []) => {
    if(typeof x === 'string'){
      if(!path.length)return x;
      return "'"+x.replace(/\\/g,'\\\\').replace(/'/g,"\\'").replace(/\n/g,'\\n').replace(/\t/g,'\\t').replace(/\r/g,'\\r')+"'";
    }
    if(typeof x==='bigint')return x+'n';
    if(typeof x==='function')return '[Function'+(x.name?': '+x.name:' (anonymous)')+']';
    if(x===null||typeof x!=='object')return Object.is(x,-0)?'-0':String(x);
    if(labels.has(x))return labels.get(x);
    if(path.includes(x))return '[Circular]';
    const arr=Array.isArray(x);
    if(path.length>4)return arr?'[Array]':'[Object]';
    const keys=Object.keys(x), inner=[...path,x];
    const values=keys.slice(0,100).map(k=>{
      const d=Object.getOwnPropertyDescriptor(x,k);
      const key=arr?'':(/^[a-zA-Z_$][\w$]*$/.test(k)?k:stringify(k,inner))+': ';
      return key+(d.get?'[Getter]':stringify(d.value,inner));
    });
    if(keys.length>100)values.push('... '+(keys.length-100)+' more items');
    return (arr?'[':'{')+(values.length?' '+values.join(', ')+' ':'')+(arr?']':'}');
  };
  function inspect(...items){
    if(!task||task.finished||task.cut)return;
    const line=[];
    const send=()=>{
      const text=line.splice(0).join(' ')+'\n';
      if(text.length>task.space)task.cut=true;
      if(task.space>0)task.out.push({text:text.slice(0,task.space)});
      task.space-=text.length;
    };
    for(const item of items){
      if(!photos.has(item)){line.push(stringify(item));continue}
      if(line.length)send();
      task.out.push({image:photos.get(item)});
    }
    if(line.length||!items.length)send();
  }
  constant('inspect',inspect);
  constant('console',Object.freeze({log:inspect,info:inspect,warn:inspect,error:inspect,debug:inspect}));
  Object.defineProperty(globalThis,'tools',{get:()=>task?.tools,configurable:false});

  const validate = (v,trail) => {
    if(v===null || typeof v==='boolean'||typeof v==='string'||Number.isFinite(v)&&!Object.is(v,-0))return v;
    if(typeof v!=='object'||trail.length>128||trail.includes(v))throw Error();
    const array=Array.isArray(v);
    if(!array&&![Object.prototype,null].includes(Object.getPrototypeOf(v)))throw Error();
    const copy=array?[]:Object.create(null);
    if(Object.getOwnPropertySymbols(v).length||array&&v.length!==Object.keys(v).length)throw Error();
    for(const key of Object.keys(v)){
      const d=Object.getOwnPropertyDescriptor(v,key);
      if(!d||!('value'in d))throw Error();
      copy[key]=validate(d.value,[...trail,v]);
    }
    return copy;
  };
  function factory(name){
    return async input=>{
      const curr=task;
      if(!curr||curr.finished)throw new ToolCallError(name,'program is over');
      if(curr.open.size>=curr.max)throw new ToolCallError(name,'too many pending calls');
      let args;
      try{args=validate(input,[])}catch{throw new ToolCallError(name,'binding arguments must be lossless JSON')}
      return new Promise((ok,no)=>{
        const id=++curr.serial;
        curr.open.set(id,{name,ok,no});
        curr.requests.push({name,id,args});
      });
    }
  }
  return {
    begin(execute,params){
      const {inherit,tools,cap,space}=read(params);
      const job=task={open:new Map(),requests:[],out:[],serial:0,max:cap,space,finished:false,tools:Object.freeze(Object.fromEntries(tools.map(k=>[k,factory(k)])))};
      const getters=new Map();
      const close=(failure)=>{
        for(const [id,fn]of getters){
          try{memory.set(id,fn())}catch{} // An uninitialized declaration must preserve the old value.
        }
        job.finished=true;
        job.failure=failure;
      };
      job.stop=()=>{job.open.clear();job.requests.length=0;close()};
      execute((key,get)=>getters.set(key,get),...inherit.map(name=>memory.get(name)))
        .then(()=>close(),e=>close(String(e)||'exception'));
    },
    stop(){task.stop()},
    accept(batch){
      for(const reply of read(batch)){
        const p=task.open.get(reply.id);
        if(!p)continue;
        task.open.delete(reply.id);
        if(reply.error){p.no(new ToolCallError(p.name,reply.error));continue}
        let value=reply.value;
        if(reply.image){value=new Image(value);photos.set(value,reply.image)}
        else if(value&&typeof value==='object'&&reply.display!==undefined)labels.set(value,reply.display);
        p.ok(value);
      }
    },
    next(){
      const {finished,failure,cut,out,requests}=task;
      const data=write({finished,failure,cut,out,requests,keys:finished?[...memory.keys()]:[]});
      if(finished)task=undefined;
      else{task.out=[];task.requests=[]}
      return data;
    }
  };
})()`;
