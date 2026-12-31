// This function is compiled *inside* QuickJS. There are no host callbacks.
export const orchestration = String.raw`(()=>{
 const AsyncFunction = Object.getPrototypeOf(async()=>{}).constructor;
 const expose=(k,v)=>Object.defineProperty(globalThis,k,{value:v,writable:false,configurable:false});
 for(const key of ['require','process','eval','Function','module','setTimeout','clearTimeout'])expose(key,undefined);
 for(const fn of [async()=>{},()=>{},function*(){},async function*(){}]){
  Object.defineProperty(Object.getPrototypeOf(fn),'constructor',{value:undefined,writable:false,configurable:false});
 }
 const read=JSON.parse,send=JSON.stringify,errors=new WeakMap(),pending=new Map();
 let result,section,counter=0,config,queue=[],log=[];
 function reject(code,message){
   const e=new Error(message);e.name='WorkflowError';errors.set(e,code);throw e;
 }
 function requireThat(ok,why){if(!ok)reject('INVALID_ARGUMENT',why)}
 function display(e){try{return String(e)}catch{return 'unknown error'}}
 function snapshot(value,parents=[]){
   if(value===null||typeof value==='string'||typeof value==='boolean'||Number.isFinite(value))return value;
   const path=parents.concat([value]);
   if(typeof value!=='object'||parents.includes(value)||Object.getOwnPropertySymbols(value).length)throw Error('not a plain JSON value');
   if(Array.isArray(value)){
     if(Object.keys(value).length!==value.length)throw Error('unexpected array property');
     return Array.from({length:value.length},(_,i)=>{
       if(!Object.hasOwn(value,i))throw Error('sparse array');
       return snapshot(value[i],path)
     })
   }
   if(![Object.prototype,null].includes(Object.getPrototypeOf(value)))throw Error('unexpected prototype');
   return Object.fromEntries(Object.keys(value).map(key=>[key,snapshot(value[key],path)]))
 }
 const asPromise=fn=>(...args)=>{
   const p=fn(...args);p.catch(()=>undefined);return p;
 }
 const member=asPromise(async(prompt,opts={})=>{
   requireThat(typeof prompt==='string'&&prompt.length,'agent() requires a non-empty prompt string');
   let o;
   try{o=snapshot(opts)}catch(e){reject('INVALID_ARGUMENT','agent() options must be plain JSON data — '+display(e))}
   requireThat(!!o&&typeof o==='object'&&!Array.isArray(o),'agent() options must be an object');
   for(const [key,value] of Object.entries(o)){
     if(key==='schema'){
       if(value?.type!=='object')reject('UNSUPPORTED_SCHEMA','agent() schema must be object-rooted');
       continue;
     }
     if(!['label','phase','model','provider'].includes(key)){
       const msg=['effort','agentType','isolation'].includes(key)?'deferred and not supported by this engine':'not recognized';
       reject('UNSUPPORTED_OPTION','agent() option "'+key+'" is '+msg+' (supported: label, phase, schema, provider, model)');
     }
     requireThat(typeof value==='string','agent() option "'+key+'" must be a string');
   }
   const first=prompt.split('\n')[0];
   const seq=++counter;
   queue.push({seq,prompt,label:first.length>48?first.slice(0,47)+'…':first,phase:section,...o});
   return new Promise((ok,fail)=>pending.set(seq,{ok,fail}));
 });
 function barrier(items,hook){
   requireThat(Array.isArray(items),hook+' requires an array');
   if(items.length>config.maxItemsPerCall)reject('ITEM_CAP',hook+' received '+items.length+' items — over the per-call cap ('+config.maxItemsPerCall+')')
 }
 async function guard(thunk){
   try{return await thunk()}catch(e){if(errors.has(e))throw e;return null}
 }
 expose('parallel',asPromise(async thunks=>{
   barrier(thunks,'parallel()');
   thunks.forEach((f,i)=>requireThat(typeof f==='function','parallel() item '+i+' is not a function'));
   return Promise.all(thunks.map(guard))
 }));
 expose('pipeline',asPromise(async(items,...stages)=>{
   barrier(items,'pipeline()');
   requireThat(stages.length,'pipeline() requires at least one stage function');
   stages.forEach((f,i)=>requireThat(typeof f==='function','pipeline() stage '+i+' is not a function'));
   return Promise.all(items.map((item,i)=>guard(async()=>{
     let current=item;
     for(const stage of stages)current=await stage(current,item,i);
     return current;
   })));
 }));
 expose('agent',member);
 expose('phase',text=>{requireThat(typeof text==='string'&&text.length,'phase() requires a non-empty title string');section=text;log.push({text,phase:true})});
 expose('log',text=>{requireThat(typeof text==='string','log() requires a message string');log.push({text})});
 return function transfer(raw){
   const input=read(raw);
   if(input.start){
     config=input;
     expose('args',input.args);
     const fail=e=>{result={code:errors.get(e)??'RUN_FAILED',error:display(e)}};
     const body=new AsyncFunction(input.source);
     body().then(x=>{
       try{result={rendered:send(x===undefined?null:snapshot(x),null,2)}}
       catch(e){result={code:'RESULT_UNSERIALIZABLE',error:'WorkflowError: the workflow result is not plain JSON data — '+display(e)}}
     },fail);
   }else if(input.seq){
     const waiter=pending.get(input.seq);pending.delete(input.seq);
     if(input.code){
       try{reject(input.code,input.error)}catch(e){waiter.fail(e)}
     }else waiter.ok(input.value)
   }else{
     const message=send({count:counter,result,requests:queue,progress:log});
     queue=[];log=[];return message;
   }
 }
})()`;
