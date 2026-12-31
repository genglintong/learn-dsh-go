(() => {
  'use strict';
  const $ = s => document.querySelector(s);
  const sample=$('#sample'),qty=$('#qty'),list=$('#timeline'),moment=$('#moment'),play=$('#play');
  const names={
    'turn.started':'接收输入','model.request':'请求模型','tool.request':'请求工具','tool.result':'回填结果',
    'turn.completed':'结束回合','return.error':'返回错误','turn/start':'打开回合','step/start':'打开步骤',
    'assistant/message':'提出三次调用','tool/call':'开始调用','tool/result':'记录结果',
    'session/end-seed':'标出继承边界','step/end':'关闭步骤','turn/end':'关闭回合'
  };
  function el(tag,text,cls) {
    const n=document.createElement(tag);
    if(text!=null)n.textContent=text;
    if(cls)n.className=cls;
    return n;
  }
  let events=[],at=0,interval,serial=0,kind,currentQty=3,cut=4,budget=6;
  const number=n=>String(n).padStart(2,'0');

  function explain(e) {
    if(e.note)return e.note;
    if (kind==='fork') {
      if(e.type==='tool/result') {
        if(!e.synthetic)return '原历史已经记录 a 的结果，无需补写。';
        return e.code==='TOOL_NOT_STARTED'?'继承的前缀中没有开始记录。父会话之后仍可能执行过，不能直接重试。':'有开始记录，结果未知。先核实外部状态，避免重复执行。';
      }
      return ({
        'session/end-seed':'前 '+cutPlusOne()+' 条来自父历史。下面是 Go 为分支补出的记录。',
        'turn/start':'继承的历史从第 0 号事件开始。',
        'step/start':'打开步骤 1。记住尚未结束的回合和步骤。',
        'assistant/message':'模型依次提出 a 读、b 改、c 读。此时还没有执行证据。',
        'tool/call':'记录 '+e.callId+' 已开始，稍后可以用这个序号追溯来源。',
        'step/end':e.synthetic?'所有缺失结果补齐后，再关闭开放步骤。':'这一步已结束，不补写已关闭步骤的结果。',
        'turn/end':e.synthetic?'本回合以 forked 结束。分支构造全过程没有调用工具。':'来自父历史的回合已经结束。'
      })[e.type];
    }
    if(e.type==='turn.started')return ({
      report:'先猜一下，查状态和算总价一共要问几次模型？',
      invalid:'请求的数量为 0。看看是哪一层拦下了它。',
      denied:'只让模型看到查询状态的工具。它仍会请求计算总价。',
      gate:'允许读取，每次写入都拒绝。观察模型怎样处理失败。',
      hello:'普通问答无需工具，比较一下这次有几个事件。',
      loop:'预算只有两轮，模型却会反复要求查询。预测第二次是否执行。',
      repair:'price.go 中写成了加法。按顺序读、改、再读，检查实际变化。',
      batch:'A 必须等 C 开始才返回。只有两个并发名额，B 先结束后会怎样？'
    })[kind];
    if(e.type==='model.request'){
      if(kind==='batch')return e.round===1?'模型同时提出 A、B、C 三个只读查询。':'按调用次序交给模型，完成先后不影响最终顺序。';
      return '第 '+e.round+' 次调用，模型读到 '+e.roles.length+' 条消息。'+(e.round===1?'可见工具 '+e.visible.join('、')+'。':'检查末尾的调用 ID。');
    }
    if(e.type==='tool.request'){
      if(kind==='batch')return e.callId==='C'?'B 已完成，C 复用它的名额，A 可以继续了。':'调度器分配名额，调用已经开始。';
      return '模型要求执行 '+e.tool+'。这是请求，还要经过权限和参数检查。';
    }
    if(e.type==='tool.result'){
      if(e.code)return ({
        tool_denied:'Go 拒绝算价。第 05 章实测原版记录 UNKNOWN_TOOL，双方都用 call-2 回填。',
        invalid_arguments:'数量必须在 1 到 100 之间。校验失败，保持原调用 ID。',
        approval_denied:'审批人拒绝编辑，工作区保留原来的加法。'
      })[e.code]||'工具返回错误。';
      if(e.tool==='read')return e.callId==='verify'?'重新读取修改结果。这里证明源码已变，运行测试请看第 17 章。':'第一次读取。第 3 行把数量和单价相加，找到了问题。';
      if(e.tool==='edit')return '旧表达式唯一匹配，内存文件已更新。';
      return '将 '+e.callId+' 的结果写入一条 tool 消息，和原调用配对。';
    }
    if(e.type==='return.error')return '已无下一轮解释工具结果。Go 在再次分发前退出。这是函数返回值。';
    if(e.type==='turn.completed')return '模型不再要求执行工具，宿主交还本回合的答复。';
  }
  function cutPlusOne(){return cut+1}
  function compareAt(i) {
    seek(i);
    const e=events[at];
    window.DSHBook.compare({...e,heading:e.label||names[e.type]||e.type,note:explain(e),index:at,total:events.length,move:compareAt});
  }
  function draw() {
    if(!events.length)return;
    const e=events[at];
    $('#position').textContent=number(at+1)+' / '+number(events.length);
    $('#prev').disabled=at===0; $('#next').disabled=at===events.length-1;
    $('#restart').disabled=at===0;
    $('#moment').classList.toggle('warning',!!e.code);
    const meta=el('div',null,'event-type');
    meta.append(el('code',e.type));
    const link=el('a','原版 ↗');
    link.href=e.original;
    link.target='_blank';link.rel='noreferrer';link.title='原版 DSH · '+e.symbol;
    link.setAttribute('aria-label',link.title);
    const go=el('a','Go L'+e.line,'go-step');
    go.href=e.file+'#L'+e.line;
    go.title='定位到 '+e.file.slice(1)+' 第 '+e.line+' 行';
    go.setAttribute('aria-label',go.title);
    go.addEventListener('click',stop);
    link.addEventListener('click',stop);
    meta.append(go,link);
    moment.replaceChildren(meta,el('p',explain(e)));
    if(e.roles)moment.append(el('code',e.roles.join(' → '),'data'));
    if(e.callId||e.time){
      const info=e.time?[(e.synthetic?'补写':'继承')+' #'+e.seq,'time '+e.time,e.callId]:[e.callId,e.tool];
      moment.append(el('div',info.filter(Boolean).join('  ·  '),'meta'));
    }
    if(e.code||e.text){
      const value=e.tool==='read'&&e.text.includes('3: ')?e.text.split('\n').find(s=>s.startsWith('3: ')):e.code||e.text;
      moment.append(el('code',value,'data'));
    }
    const pair=el('button',null,'pair-button');
    pair.innerHTML='<svg><use href="#i-code"/></svg>对照 Go 与原版';
    pair.onclick=()=>compareAt(at);
    moment.append(pair);
    [...list.children].forEach((li,i)=>{
      const b=li.firstChild;
      b.className=i===at?'active':i<at?'past':'';
      b.setAttribute('aria-current',String(i===at));
      b.lastChild.textContent=i<=at?(events[i].callId||(events[i].round?'R'+events[i].round:'')):'';
      if(kind==='fork')b.lastChild.textContent=events[i].synthetic?'补写':'继承';
    });
  }
  function stop() {
    clearInterval(interval);interval=undefined;
    play.setAttribute('aria-label','自动播放');play.querySelector('use').setAttribute('href','#i-play');
  }
  function seek(i){stop();at=Math.max(0,Math.min(events.length-1,i));draw()}
  play.onclick=()=>{
    if(interval){stop();return}
    if(at===events.length-1)seek(0);
    play.querySelector('use').setAttribute('href','#i-pause');play.setAttribute('aria-label','暂停');
    interval=setInterval(()=>{at++;draw();if(at>=events.length-1)stop()},1700);
  };
  $('#prev').onclick=()=>seek(at-1);
  $('#next').onclick=()=>seek(at+1);
  $('#restart').onclick=()=>seek(0);

  const condition=$('#condition');
  const conditions={
    roster:{released:'已归还名额',draining:'正在收尾'},
    wake:{pending:'消息先到',timeout:'一直没来',cancel:'取消等待'},
    followup:{same:'原来的档案',changed:'换过旧档',active:'仍在运行'},
    interrupt:{lead:'由父级中断',sibling:'由同级中断'},
    page:{exact:'48 字节',small:'47 字节',none:'11 字节'},
    literal:{single:'精确替换',ambiguous:'出现两次',all:'全部替换'},
    publish:{ok:'正常创建',broken:'读取中断',conflict:'第二人也创建'},
    observe:{changed:'另有人保存',fresh:'已经重读',unseen:'尚未读取'},
    match:{exact:'优先精确',tail:'只找末尾',trim:'允许尾空白'},
    preview:{ready:'两次更新',bad:'两处失败'},
    commit:{blocked:'中途出错',first:'首项出错',ok:'没有故障'},
    relay:{ok:'已写入',fail:'写入失败'},
    reclaim:{all:'尚未归还',one:'b 已入队',again:'已经归还'},
    prefix:{partial:'只写第一条',claim:'还没开步',start:'刚刚开步',done:'两条都写完',bad:'消息乱序'},
    worker:{conflict:'父任务晚写',blind:'子任务盲改',limited:'只开放读取',fresh:'父级重读'},
    outcome:{started:'有调用无结果',proposed:'只有模型建议',finished:'结果已写入'},
    lease:{busy:'还有写者',dead:'原进程退出',broken:'日志损坏'},
    verdict:{deny:'两次拒绝',ask:'只需询问',allow:'全部通过'},
    redact:{post:'写完拦截',pre:'写前拦截',cancel:'检查中取消',ok:'允许通过'},
    hints:{all:'三项成功',middle:'第二项失败',first:'首项失败'},
    propose:{move:'中途切目录',block:'拒绝输入',empty:'只有工具结果'},
    stopping:{block:'要求继续',arrived:'检查中来信',done:'停止通过',cap:'预算用完'},
    residency:{late:'旧回调迟到',live:'孩子仍在线',end:'结束处理器'},
    roots:{inner:'内层标记',outer:'外层标记',none:'没有标记',error:'检查失败'},
    siblings:{same:'两个副本',independent:'不同正文',reserved:'同名项目目录'},
    budget:{split:'两组各 425 字节',ten:'小框 10 字节',eleven:'小框 11 字节',tiny:'小框 2 字节'},
    touched:{read:'成功读取',failed:'读取失败',patch:'工具改为补丁',outside:'目录之外'},
    refresh:{wait:'B 暂不可读',remove:'B 已删除',new:'B 是新增',same:'两份都没变'},
    visible:{resume:'进程重启',changed:'文件有变化',move:'空白新项目',compact:'基线已压缩'},
    front:{valid:'正文有分隔线',manual:'仅供用户',invalid:'无效的开关',open:'忘记闭合'},
    winner:{guarded:'模型禁用',absent:'移走项目版',tie:'同名同级',missing:'没有该名'},
    gesture:{all:'用户和钩子',hook:'只有钩子',partial:'跨块断开',repeat:'重复点名'},
    lookup:{rename:'改名',disabled:'读时禁止',before:'目录已禁用',fresh:'只改正文'},
    catalogue:{retire:'撤下最后一项',first:'首次为空',incomplete:'暂时读不到',compact:'旧目录已压缩',same:'目录不变'},
    rescan:{blocked:'回执被拦',failed:'写入失败',resource:'只改资料',normal:'正常写入'},
    argv:{dash:'短横线和空格',space:'只搜空格',list:'顶层逗号',negative:'反向过滤'},
    exitcode:{empty:'没有命中',pattern:'正则错误',lost:'原始字节缺失',stop:'主动中断',dir:'目录不存在',ok:'有结果'},
    record:{hit:'六字节预览',bytes:'非文本行',skip:'结束事件',missing:'缺少内容',empty:'合法空行'},
    sample:{four:'四个位置',two:'只给两个',five:'五个位置',all:'全部放下'},
    card:{edge:'只差一字节',fit:'刚好放下',cut:'少两字节',one:'上限为一',inherited:'正文已有省略'},
    locate:{blind:'只见命中',other:'读错路径',old:'读后改变',fresh:'版本一致',paths:'只见路径'},
    locator:{slash:'含路径符',literal:'长得像转义',dot:'上级目录',unicode:'中文和表情',empty:'没有名字'},
    expire:{edge:'截止时刻 5',newer:'截止时刻 6',root:'目录不可信',exact:'截止时刻 3'},
    units:{mix:'中英和表情',ascii:'四个字母',more:'加感叹号',emoji:'三个表情',empty:'空块'},
    ends:{mix:'中间七字节',both:'只省表情',single:'只够左边',full:'左边全装下',same:'两端接上'},
    footer:{room:'上限 36',only:'上限 6',small:'上限 4',read:'分段读取',failure:'保存失败',edge:'上限 23'},
    reopen:{saved:'有地址',denied:'回执被拦下',failed:'保存失败',short:'只有一页'},
    checklist:{dupe:'去空白后重复',blank:'末项空白',parallel:'允许并行',serial:'要求串行',none:'主动清空',pending:'全是待办'},
    turnscope:{turn:'跨回合',write:'重新提交',done:'全部完成',notice:'送达提醒',tool:'只收到工具回执'},
    excerpt:{seven:'留七格',six:'留六格',three:'只剩三格',ten:'留十格',all:'留十五格'},
    keyorder:{keys:'键换序',array:'数组换序',nested:'嵌套换序',type:'数字和字符串',prefix:'相同开头'},
    streak:{ignored:'插入记账',success:'等待成功',failed:'等待失败',third:'连续第三次',fourth:'连续第四次',other:'换个文件'},
    teamflag:{fresh:'新建团队',resume:'恢复空白',off:'手动关闭',seed:'继承旧模式',legacy:'只有旧任务'},
    claim:{race:'两个读者',reread:'重读以后',blocked:'前置未完成',single:'一次认领'},
    blockers:{cycle:'三点成环',diamond:'共同依赖',self:'直接指向自己',clear:'去掉依赖'},
    scopes:{parent:'父目录',prefix:'同一个前缀',reverse:'反过来比较',done:'对方已完成'},
    taskpage:{first:'从头取',second:'第二页',exact:'刚好取完',past:'越过末尾'},
    shared:{first:'先到的成员',lost:'第一次写入失败',down:'两次都失败'},
    jobslot:{full:'后台已满',direct:'前台兜底',peer:'换个会话',track:'预先登记',offline:'缺控制器'},
    handoff:{move:'移交后台',stop:'无处移交',cancel:'主人撤销',exited:'已经退出'},
    jobtail:{batch:'分批写入',once:'合成一批',rune:'截到汉字',fit:'正好装下'},
    jobcursor:{repeat:'第二次读取',first:'首次读取',done:'命令完成',steer:'用户插话'},
    jobnotice:{wait:'有人等待',wake:'唤醒空闲',over:'预算用完',short:'差一字节',quiet:'安静排队'},
    jobreopen:{logged:'已交付',start:'仅登记',finish:'刚结束',pending:'仅入队'},
    toolclock:{budget:'策略先到',caller:'用户先撤销',off:'没有策略',cleaning:'清理时撤销',quick:'工具先完成'},
    ticks:{idle:'错过三次',end:'提前关闭',early:'排在开头',none:'未等到'},
    burst:{debounce:'防抖',both:'首项与尾项',first:'只发首项',end:'中途关闭'},
    rpcpair:{reverse:'倒序送达',notice:'夹入通知',duplicate:'重复送达',late:'旧请求迟到'},
    mcpcursor:{two:'正常两页',repeat:'重复一页',broken:'第二页失败',cap:'第六十五页',changed:'同游标新数据'},
    toolname:{dot:'带点的原名',under:'下划线',plain:'合规短名',long:'超长输入'},
    mcpload:{valid:'加载成功',mixed:'夹入未知名',twice:'重复申请',old:'已经加载',empty:'空名单'},
    blobview:{blob:'混合内容',nested:'嵌套字段',plain:'纯文本',other:'普通字段'},
    mcpschema:{wrong:'字符串金额',valid:'整数金额',missing:'缺少结构',business:'业务拒绝',rpc:'请求失败',free:'没有声明'},
    mcpstream:{split:'拆开数据行',notice:'夹入一条通知',other:'另一个编号',eof:'缺少空行'},
    reconnect:{expired:'明确拒绝',lost:'结果未知',resource:'资源请求',gone:'工具已下架',again:'已补发过',cancel:'等待时撤销'},
    webroute:{chosen:'指定后端',preferred:'跟随偏好',missing:'指定服务缺失',none:'全部停用',many:'两个都可用'},
    webhop:{relative:'相对地址',scheme:'协议降级',port:'换端口',foreign:'换域名',exhausted:'次数用完'},
    textcap:{inside:'剩一格',whole:'再添一格',exact:'刚好装下',one:'只留一格'},
    webvisible:{price:'隐藏旧价',open:'显示旧价',root:'整页隐藏',script:'显示普通段落'},
    queries:{twice:'含重复词',limit:'重复也超限',empty:'末尾空白',distinct:'保留原文'},
    rankmix:{reverse:'第二组先返回',first:'第一组先返回',repeat:'末项重复',solo:'第二组为空',small:'只留两个'},
    webquote:{room:'省略一段',half:'遇到表情',empty:'摘要为空',full:'容纳完整摘要'},
    webslot:{full:'名额已满',border:'刚过一秒',send:'醒来再检查',abort:'中途撤销',late:'再次发送'},
    firstprompt:{human:'有人提问',pinned:'重开旧标题',notice:'只有系统通知',zero:'从零开始'},
    shorttitle:{short:'剩十二字节',space:'末尾是空格',tiny:'放不下首字',words:'取两个词'},
    titleframe:{exact:'压线',over:'超一字节',raw:'只给原文字节',quoted:'带引号和换行'},
    titleanswer:{plain:'带解释的回复',inside:'正文中的强调',tool:'夹带调用',partial:'输出被截断',blank:'只有空行'},
    logscope:{off:'默认关闭',grant:'授权当前源',port:'端口变化',path:'多写了路径',star:'使用通配符'},
    logbatch:{one:'只放一条',edge:'刚好两条',none:'第一条太大',full:'全部放下'},
    logack:{older:'旧响应迟到',other:'其他会话',before:'格式升级',empty:'没有成功响应'},
    packages:{unique:'两个安装目录',versions:'两个版本',off:'全部关闭',only:'只开读取'},
    depth:{host:'默认策略',two:'共享两层',zero:'工具禁止',managed:'交给提供方'},
    agentpath:{left:'报价分支',right:'税费分支',direct:'根的孩子',more:'三层路径'},
    treeslot:{full:'满额新建',busy:'追问在线成员',cold:'唤醒离线成员',released:'父级已退出'},
    preorder:{order:'登记先后',missing:'父日志丢失',cycle:'环和重复项',orphan:'孤立记录'},
    stopbranch:{desc:'直接后代',prefix:'相似前缀',lead:'父级离线',self:'目标是自己'},
    forkowner:{two:'继承旧描述',first:'首轮分支',resume:'普通重开',twice:'同段重复',nested:'分叉再分叉'},
    twosources:{both:'身份相同',clash:'创建时间不同',disk:'只剩磁盘'},
    readtail:{started:'已经启动',declared:'仅有声明',active:'仍在线'},
    familytrace:{normal:'找到根',absent:'根已移走',loop:'父链成环'},
    surfaceorder:{visible:'按屏幕顺序',reverse:'按数值顺序',skip:'漏掉来源'},
    causechain:{early:'第一行',summary:'第一次摘要',untouched:'仍然可见'},
    extracttext:{body:'正文和推理',call:'增加工具',none:'只剩推理'},
    querycost:{all:'七个范围',within:'限定会话',large:'列表太长',edge:'刚好够用'},
    mirrorindex:{live:'在线覆盖',change:'磁盘修改',same:'磁盘未改',gone:'删除原档'},
    hitwindow:{middle:'中间五格',tail:'末尾四格',two:'预算两格'},
    bestmatch:{all:'全部候选',now:'仅看当前',tie:'长度相同'},
    pagebound:{other:'别处发生变化',edit:'命中会话改变',wrong:'查询也改变'},
    shellscope:{keep:'沿用终端',fresh:'独立命令'},
    shellenv:{inherit:'旧终端设置',empty:'空环境'},
    readyproof:{early:'回车仍会被改写',send:'行编辑器接管',echo:'只有回显',child:'前台另有进程',ready:'提示符已确认'},
    shellquote:{variable:'变量引用',multi:'真实换行',literal:'字面反引号',double:'字符串引号'},
    shellfooter:{echo:'命令回显',split:'数字未完',pass:'成功返回',fail:'末尾有填充'},
    shellresult:{clip:'边界遇到表情',fail:'程序失败',time:'命令超时'},
    slashline:{tab:'制表符',wide:'全角空格',prefix:'前导空格'},
    cmdscope:{cover:'局部同名',other:'另一个会话',rename:'原版改名',exact:'精确名字'},
    queryroute:{clean:'压缩',extra:'多一个参数',permission:'权限缺参数',feedback:'反馈正文'},
    cmdpair:{late:'先等第一条',early:'取第二条',open:'第一条未完'},
    feedback:{blank:'空命令',form:'空表单',category:'选择分类',body:'提交正文'},
    cmdreceipt:{host:'宿主导出',wait:'计划排队',done:'计划处理完',fail:'参数错误'},
    viewblocks:{file:'附一个文件',call:'还有工具',text:'只看正文'},
    toolpairs:{reverse:'后发先到',partial:'还差一次返回',next:'换到新回合'},
    mdfence:{short:'普通输出',inside:'输出含三个',split:'中间换行'},
    argorder:{repeat:'重复字段',leading:'前导零',plain:'普通字段'},
    exporthead:{get:'读取全文',head:'检查存在',bad:'格式错误',absent:'未找到',error:'存储故障'},
    rawprefix:{partial:'回合中断',full:'正常结束',bad:'不合法边界'},
    exporttree:{root:'只读根',subs:'包括子任务',side:'改为独立分支'},
    assetkey:{image:'同图不同名',file:'同文件不同名',invalid:'目录越界'},
    zipfinish:{ok:'完整',missing:'缺失',damaged:'末段损坏',cancel:'中断'},
    ptcroot:{program:'程序调用',native:'直接调用',double:'两个根',missing:'缺运行时'},
    ptctype:{file:'文件名',line:'可选行号',custom:'未知结构'},
    ptccopy:{shadow:'重声明价格',copy:'不重声明',both:'全部重声明'},
    ptcretain:{before:'声明前出错',after:'声明后出错',zero:'价格为零'},
    ptcfreeze:{edit:'后来改名',original:'保持原名',bad:'含有函数'},
    ptclimit:{half:'三十秒',short:'少一秒',spent:'已试一次',cap:'上限一分钟'},
    ptcready:{wait:'后到先好',ready:'全部就绪',one:'单价先好'},
    ptcvalue:{line:'正常行',failed:'读取失败',text:'行里有字'},
    ptcbytes:{one:'七字节',more:'八字节',breakline:'十字节',none:'六字节'},
    ptcimage:{image:'中间插图',merge:'连续文字',two:'两张图'},
    ptcstop:{quota:'超额拒绝',timeout:'强制中断',fresh:'每次重建',errorcase:'程序抛错'},
    ptcreplay:{done:'已经完成',pending:'只有子结果',wrong:'编号不符',repeat:'重复结果'},
    flowinput:{ready:'正常',empty:'空名字',wrong:'数值名字',omitted:'缺少说明'},
    flowmeta:{ready:'两阶段',gap:'漏标题',plan:'漏总标题',single:'不分阶段'},
    flowreturn:{done:'成功',none:'无返回值',fault:'异常',stop:'中止'},
    flowclip:{whole:'完整',head:'保留水果',short:'只留价格',half:'切中字符'},
    flowslots:{auto:'自动',one:'单核',many:'大机器',manual:'手动'},
    flowquota:{retry:'先拒后收',full:'超过总额',two:'总额为二'},
    flowlane:{fast:'后发先到',slow:'先到先走',both:'共同推进'},
    flowshape:{price:'只要单价',typo:'写错字段',wrong:'数组根'},
    flowunion:{decimal:'小数',whole:'整数',none:'字符串'},
    flowroute:{local:'询价覆盖',inherit:'沿用父级',empty:'空模型'},
    flowcommit:{retry:'第一次失败',first:'第一次成功',reject:'都失败'},
    flowguard:{done:'已提交',invalid:'待更正',empty:'先提交'},
    flowjob:{busy:'同一人',other:'另一个人',returned:'已归还'},
    flowonce:{inline:'随通知交付',poll:'仅提醒',missed:'通知未交付'},
    watchoffset:{inside:'块内起点',boundary:'恰好一块',end:'已到结尾'},
    watchtail:{lost:'从头重读',edge:'刚好接上',smaller:'缩小容量'},
    watchbudget:{cold:'尚未读取',partial:'已读一段',done:'全部读完'},
    watchscope:{own:'本人',other:'别人',public:'无主',all:'全部'},
    watchevent:{single:'关第二个',repeat:'重复关闭',missing:'不存在'},
    watchremove:{closed:'已完成',stopping:'停止中',foreign:'无权移除',killed:'已停止'},
    storename:{normal:'合法域名',digit:'数字开头',path:'相对路径'},
    storeowner:{first:'首次打开',busy:'已有使用者',fail:'文件损坏'},
    storecommit:{saved:'保存成功',full:'磁盘写满',retry:'重新提交'},
    storestamp:{current:'本版文件',compatible:'允许的旧版',gap:'未列明的旧版',future:'未来版本'},
    storeseed:{legacy:'仅有旧档',empty:'已经删空',slot:'仅有全局槽',bad:'版本不符'},
    storebad:{ok:'合法记录',cut:'文件截断',type:'类型错误',strict:'严格模式'},
    storebatch:{mixed:'重复与缺失',missing:'全部缺失',single:'同一项多次'},
    storeundo:{done:'全部移动',undo:'第二项受阻',unknown:'还原也失败'},
    storeclose:{closing:'关闭后再写',retry:'可恢复错误',failed:'状态未知',empty:'先关闭'},
    rowstamp:{blank:'明确为空',missing:'缺失字段',negative:'位置越界'},
    sameborn:{same:'同一个篮子',reset:'删除重建',side:'变成分支',move:'换起始目录'},
    publiccut:{both:'显示两列',price:'只看金额',none:'全部隐藏'},
    oldcaption:{older:'第三版',current:'同版',future:'未来版',foreign:'会话重建'},
    overlap:{ready:'都可用',changed:'算法升级',empty:'没有单元'},
    rowresume:{normal:'读回旧价格',gap:'漏掉一次加价',future:'缓存超前'},
    poisonrow:{clean:'内部类型有效',title:'标题损坏',price:'金额损坏'},
    lastseed:{nested:'两次分支',resume:'仅仅重开',one:'分支后重开'},
    resumemark:{first:'第一次恢复',again:'连续重开',repair:'多两条修复'},
    retrybill:{replace:'同次修订',retry:'重新尝试',later:'下一步'},
    sectionstate:{change:'同名更新',retire:'撤掉单价',reset:'完整替换'},
    cacheclock:{wait:'未到条数',limit:'数量达标',end:'回合结束',late:'回调晚到'},
    slotname:{normal:'记录键',ref:'引用名',extra:'多出一段'},
    wirevalue:{trim:'首尾空格',inner:'内部空格',nothing:'只有空白',wide:'宽字符'},
    payorder:{auto:'未指定路线',account:'账号路线',key:'密钥路线',filter:'不能接受'},
    targetsite:{port:'显式默认端口',alternate:'不同端口',named:'地址有用户信息'},
    authpick:{absent:'未配置',broken:'格式错误',ready:'已有密钥',none:'都缺失'},
    recordcopy:{copy:'修改价格',add:'增加税率',remove:'移除价格'},
    flowowner:{first:'默认方式',unknown:'未登记的方法',busy:'运行中',missing:'未登记流程'},
    authcommit:{start:'当前申请',stop:'撤销',old:'旧回调',inflight:'提交中'},
    authproof:{ok:'已保存',previous:'只有旧值',deleted:'随后删除',cancel:'用户拒绝'},
    shellnames:{plain:'没有别名',named:'宿主声明',lower:'大小写不同'},
    serviceorigin:{online:'标准地址',closed:'回环未授权',local:'回环已授权',path:'夹带路径'},
    returnport:{explicit:'显式八十',omitted:'没有端口',ipv6:'本地 IPv6'},
    fieldscope:{plain:'沿用基础层',extra:'覆盖颜色',extraeq:'值内有等号'},
    replylayers:{ready:'业务正常',broken:'业务拒绝',expire:'登录过期',early:'匿名拒绝'},
    onebrowser:{browser:'等待用户',writing:'正在提交',failed:'上次失败'},
    smallerclock:{host:'本机较早',remote:'平台较早',spent:'初始化耗尽'},
    browserpath:{same:'本平台',other:'来源不同',rewrite:'显式重写',wrong:'路径不同'},
    callbackgate:{first:'首次抵达',again:'已经领取',duplicate:'重复字段',wrong:'不匹配'},
    devicecycle:{empty:'首次登录',present:'再次登录',broken:'记录损坏'},
    profileonce:{first:'两种号码',alternate:'备用号码',email:'只留邮件',empty:'没有内容'},
    exactwallet:{exact:'高精度',tiny:'指数写法',invalid:'损坏金额',unsupported:'未知币种'},
    noticeroute:{known:'账号页',dismiss:'关闭',external:'未知跳转'},
    grantturn:{same:'仍是本轮',newer:'重新登录',changed:'记录已换'},
    watchpriority:{later:'凭据后刷新',quiet:'普通界面',identity:'宿主订阅'},
    revokebackoff:{start:'第一次',retry:'第二次重试',stop:'用尽预算'},
    hostsession:{active:'本轮同源',overridden:'单改主机',old:'登录已换',target:'不同来源'},
    listingpath:{prefix:'有协议前缀',port:'本地端口',invalid:'相对路径'},
    firstrow:{normal:'正常顺序',repeat:'重复声明',empty:'全是空项'},
    modelinputs:{mixed:'混合输入',text:'缺省输入',speech:'只出语音',unknown:'没有协议'},
    clientgate:{allowed:'允许使用',upgrade:'预发布排序',unknown:'新模型无要求',builtin:'内建模型'},
    modellabel:{pair:'组合字符',long:'超过长度',hidden:'方向控制符'},
    modellayer:{vision:'支持图片',plain:'改为纯文本',small:'更小的上限'},
    modeloverride:{valid:'纯文本',conflict:'图像预算冲突',fixed:'声明视觉输入'},
    offered:{offer:'新增模型',omit:'内建模型被省略',blocked:'明确拒绝',passthrough:'完全未知'},
    listscope:{keep:'沿用授权',changed:'更换授权',host:'改变地址',out:'已经退出'},
    listwait:{cold:'首次打开',hit:'未到期',stale:'到期瞬间',logout:'没有授权'},
    latecatalog:{late:'旧请求晚到',offline:'暂时离线',newer:'再次刷新'},
    accountoptions:{normal:'默认值',noage:'每次刷新',zerowait:'等待为零',fraction:'小数寿命'},
    accountsend:{ready:'可以请求',upgrade:'升级门槛',loggedout:'登录已失效',foreign:'另一来源'},
    modelpicker:{shown:'有名称',defaults:'使用默认值',none:'退出登录'},
    fileowner:{reuse:'相同版本',key:'同图换路线',epoch:'重新登录',variant:'缩小图片'},
    toolroute:{all:'支持增删',push:'只支持加入',base:'只读开头'},
    accountfailure:{quota:'额度耗尽',rejected:'收到拒绝',gone:'撤销后晚到',busy:'普通限流'},
    signouttask:{pending:'等待工具',other:'另一条路线',idle:'空闲会话'},
    catalogentry:{omitted:'省略',blank:'空数组',mixed:'两类输入',double:'重复文本'},
    replacecatalog:{none:'没有该项',empty:'主动清空',replace:'替换全表'},
    followlisting:{exact:'同源副本',other:'端口改变',order:'调换顺序',suffix:'相似域名'},
    absentkey:{missing:'没有候选',spaces:'只有空白',split:'含内部空格',valid:'合成样本'},
    catalogoffer:{absent:'没有授权',offline:'读取失败',clear:'成功但为空',available:'列出新品'},
    modellimit:{route:'路由默认',model:'模型声明',same:'显式同值',higher:'显式改值'},
    disabledroute:{implicit:'未指定',on:'显式开启',retry:'重试关闭',normal:'普通路线'},
    catalogwindow:{both:'同时声明',window:'只声明窗口',unknown:'未登记'},
    defaultmarker:{automatic:'上次默认',picked:'上次明确指定',switched:'换到其他模型'},
    patchorder:{replace:'只给价格',empty:'给空表',omit:'没有覆盖'},
    editaddress:{two:'重名两次',one:'各有一个',three:'重名三次',blank:'空标识'},
    inherited:{local:'本层新增',base:'本层修改',other:'改动别行'},
    literalpatch:{expression:'表达式',plain:'普通字符串',reject:'未知标签'},
    resetpatch:{repeat:'两次修改',disabled:'带禁用标记',insert:'本层插入'},
    ownentry:{owned:'本层增加',inherited:'只改过配置',missing:'查无此项'},
    lockowner:{left:'进程已退出',alive:'进程还在',partial:'缺换行',self:'本进程'},
    lockrelease:{again:'重复释放',once:'正常释放',both:'依次释放'},
    patchguard:{ok:'可以提交',overlay:'上层覆盖',conflict:'外部已写'},
    reactivate:{ok:'启用成功',recover:'启用失败',changed:'有人又改',broken:'恢复也失败'},
    savedefault:{skip:'省略强度',off:'显式关闭',empty:'显式空值'},
    saveticket:{first:'第一项失败',last:'第二项失败',all:'都失败',ok:'都成功'},
    picker:{mixed:'局部失败',empty:'账户空表',both:'均可用'},
    loginmodel:{initial:'首次登录',api:'有 API 凭据',saved:'保留旧强度',none:'无可用项'},
    choiceroute:{matched:'授权且支持',other:'同名不同方',retired:'模型已下架',implicit:'用缺省强度'},
    nextadapter:{during:'请求在途',next:'下一步',last:'连续两次'},
    choicereplay:{pending:'有待用选择',recorded:'已有请求',fresh:'新会话',empty:'空历史'},
    answerroute:{answered:'已有回答',attempt:'只有请求',fallback:'均无记录',partial:'缺提供方'},
    livefields:{one:'只改颜色',all:'整页可改',none:'只有普通字段'},
    formlayers:{zero:'明确填零',empty:'没有覆盖',fallback:'全用默认'},
    formdefaults:{nested:'容器中的只写项',field:'直接只写',plain:'普通默认'},
    secretslots:{union:'两次访问',missing:'缺少内容',different:'不同元素'},
    formmerge:{patch:'局部更新',replace:'替换表单',empty:'清空覆盖'},
    slotindex:{append:'直接追加',alias:'前导零',nested:'向空项里写',first:'已有位置'},
    resetfield:{object:'还原继承值',array:'移走第一项',absent:'未继承的属性'},
    coldfields:{change:'替换颜色',remove:'撤销颜色',other:'多交了地址'},
    formcheck:{bad:'最后越界',valid:'最终有效',missing:'缺少名称'},
    autopage:{late:'迟到的释放',release:'原实例释放',duplicate:'重复登记'},
    formversion:{hidden:'隐藏项改变',page:'只换页面',returning:'移除后恢复',same:'原样重读'},
    staleform:{stale:'旧表单',refresh:'刷新再提交',another:'没有外部写入'},
    legacyform:{linux:'普通终端',windows:'Windows 终端',ui:'引导页面',again:'已导入'},
    formremote:{conflict:'版本落后',invalid:'输入被拒',disposed:'页面消失',save:'回读成功'},
    presetshape:{nested:'内层缺名',outer:'外层缺名',valid:'两行都正确'},
    presetstate:{closed:'关闭整组',condition:'等待条件',child:'子项关闭',open:'允许启动'},
    presetlabel:{translated:'内置预设',custom:'作者指定',unknown:'没有翻译'},
    presetorder:{zero:'零排在一前面',tie:'两个都是零',missing:'没有填顺序',both:'都未填写'},
    presetchoice:{explicit:'明确选择',personal:'个人默认',gone:'旧项下架',none:'没有默认'},
    presetservice:{local:'独立服务',shared:'没有隔离',duplicate:'同名服务'},
    presetready:{reverse:'反向声明',cycle:'循环等待',missing:'缺少服务'},
    presetlease:{live:'取得使用权',missing:'没有定义',broken:'诊断失败'},
    presetretire:{last:'最后一份归还',active:'仍可选择',busy:'仍有会话',again:'已经清理'},
    presetchild:{child:'新子代理',root:'独立会话',lost:'父绑定已关闭'},
    presetevent:{two:'先后选择',noise:'普通事件',one:'选择一次'},
    presetswitch:{change:'换了版本',same:'完全相同',started:'进入回合',unsaved:'尚未记下'},
    presetview:{group:'组内配置',leaf:'叶子参数',unknown:'陌生字段'},
    presettools:{some:'有交集',none:'空预设',extra:'宿主没装',duplicate:'重复声明'},
    presetprompt:{spawn:'只开独立委派',fork:'只开分支委派',all:'开放两种',provider:'只有提供方'},
    presetresume:{log:'换过预设',header:'保留创建选择',old:'旧会话无记录',bad:'损坏的事件'},
    pluginmention:{emoji:'表情在前',plain:'中文在前',inside:'链接含表情'},
    pluginrefs:{two:'两包三次',echo:'引用回填',rename:'改名再提'},
    pluginrecall:{large:'超过两层',exact:'刚好到边',small:'短列表'},
    pluginaddress:{scoped:'指定范围',bare:'省略版本',empty:'显式空值'},
    pluginorigin:{same:'更换提交',path:'更换目录',short:'缩短编号'},
    plugindep:{path:'本地目录',alias:'保留别名',version:'注册表'},
    registryurl:{bare:'子目录',full:'有斜杠',file:'本地协议'},
    registryplan:{private:'私有入口',mirror:'首选镜像',primary:'首选主站'},
    installfault:{late:'超过期限',missing:'缺少程序',mixed:'两条诊断',dns:'只有网络错'},
    registryblame:{echo:'只是回显',origin:'仓库故障',hash:'校验失败'},
    nextrelease:{all:'完整列表',pre:'已装预览',same:'已装正式'},
    updateorigin:{plain:'同名安装',alias:'别名安装',protected:'受保护'},
    officialtarget:{release:'发行版',source:'完整工作区',missing:'缺少补丁',two:'同名两份'},
    blockedbuild:{names:'混合诊断',wild:'只有通配',plain:'普通输出'},
    pendingbuild:{newone:'新增一项',repeat:'重复提交',known:'都是已知'},
    builddecision:{stale:'决定过期',fresh:'仍然待定',one:'只批第一项'},
    bundlecatalog:{mixed:'三处都有',stale:'残留选择',shipped:'只有随附'},
    bundlerows:{late:'先改后插',repeat:'两次覆盖',owned:'只改自己'},
    patchaddress:{ok:'直接子项',dup:'同号两行',protect:'管理入口',other:'另一容器'},
    togglepatch:{trim:'纯开关',keep:'还配了价格',new:'尚无覆盖',same:'目标未变'},
    hostplatform:{wsl:'WSL',linux:'普通 Linux',direct:'直接匹配'},
    releasewindow:{preview:'候选版本',stable:'正式发布',old:'还未到下界'},
    pluginengine:{engine:'有显式引擎',peers:'只有同伴依赖',other:'只有普通依赖'},
    exactpair:{scope:'作用域包',floating:'插件写范围',short:'运行时缩写'},
    policyhealth:{mixed:'一项损坏',valid:'全部有效',broken:'解析失败'},
    grantversion:{add:'允许当前版',wrong:'批准旧版',remove:'撤销旧版',risk:'未确认风险'},
    selectbundle:{off:'停用坏包',on:'重新启用坏包',core:'移除管理器',new:'追加新包'},
    applychange:{after:'写后失败',before:'写前失败',cold:'缺少热更新',hot:'更新成功'},
    stopprofile:{started:'启动时已加载',used:'实例仍占用',free:'已经释放'},
    operationname:{pkg:'注册表包',local:'本地目录',bad:'格式非法'},
    pluginrequest:{off:'显式关闭',missing:'字段缺失',closed:'入口关闭',on:'显式开启'},
    pluginround:{twice:'两次提及',history:'只有旧消息',fresh:'一新一旧'},
    lookupanswer:{single:'一个对象',array:'两个对象',empty:'没有结果'},
    versionqueue:{reverse:'倒序返回',one:'只查一项',all:'两项足够'},
    outputtail:{full:'刚好放下',trim:'只留四字节',tiny:'只留一字节'},
    runrecord:{active:'仍在运行',invalid:'损坏',clear:'进程已退',none:'首次执行'},
    lockbackup:{absent:'原来没有',empty:'原来为空',same:'从未变化'},
    installedid:{added:'只变一项',retry:'同版重装',ambiguous:'同时变化'},
    confirmrelease:{match:'完全相符',mismatch:'版本改变',missing:'缺少声明'},
    treefix:{lock:'原先有锁',new:'原先无锁',empty:'原先空锁'},
    commitpoint:{before:'取消在先',ready:'允许应用',bad:'验收失败'},
    cancelreceipt:{cleaning:'清理中',done:'已清理',late:'开始应用',gone:'找不到请求'},
    restoreversion:{hot:'应用失败',early:'安装失败',cold:'没有热更新'},
    packagecounter:{restart:'安装与启用',disabled:'仅安装',failed:'重试也失败'},
    checkaccess:{allow:'允许一次',next:'下一次查询',cancel:'这次取消',full:'已经有权限'},
    pluginpage:{first:'第一页',tail:'最后一页',far:'越过末尾',bad:'页长为零'},
    toolview:{plugin:'插件',bundle:'包',nested:'声明行'},
    twoerrors:{miss:'漏掉开关',unknown:'未知条目',valid:'明确关闭'},
    nextaction:{startup:'等待重启',override:'被覆盖',space:'磁盘不足',unknown:'目标不存在'},
    storedesk:{saved:'只写配置',bundle:'再开整包',new:'重启进程',reopen:'再启用'},
    stocklive:{off:'停用库存',same:'重复刷新',upgrade:'更换实现',start:'重新启用'},
    filemark:{equal:'身份没变',replace:'替换文件',missing:'已删除',edge:'精度边界',old:'远早于采样'},
    keepsample:{during:'加载间写入',pending:'等待重启',late:'新模块过晚',early:'及时加载'},
    watchroot:{new:'还没创建',alias:'从别名进入',blocked:'父项是文件'},
    onechange:{burst:'连按保存',apart:'分开保存',close:'中途关闭'},
    reloadqueue:{fail:'失败后重试',nested:'拒绝重入',cancel:'取消排队',close:'请求关闭'},
    importwalk:{one:'一次引用',loop:'循环引用',diamond:'共同使用'},
    fiberowner:{parent:'父行会更新',missing:'只改子项',cycle:'异常父链',own:'本身有行'},
    holdmodule:{mixed:'涉及宿主',foreign:'未托管实例',safe:'都有归属'},
    updatecycle:{loop:'能走回来',blocked:'走不回来',sibling:'另一条支路'},
    manifestwalk:{nested:'嵌套包',limit:'范围缩小',side:'相似前缀'},
    mappedmove:{moved:'换位置',inplace:'原地更新',drop:'移除旧包'},
    profilestamp:{same:'相同通知',failed:'前一次失败',manual:'手动重试',change:'换整包选择'},
    preparesource:{all:'两份可用',fail:'第二份坏了',late:'停用后通知'},
    swapattempt:{second:'第二项失败',first:'第一项失败',third:'第三项失败',ok:'都启动了'},
    recoverbatch:{restore:'两项都恢复',failed:'旧版也失败',first:'第一项就失败'},
    oneshot:{short:'直接命令',profile:'显式入口',other:'其他命令'},
    jsonflag:{bad:'坏选项',literal:'正文示例',value:'选项的值'},
    taskwords:{join:'保留空格',mixed:'混入占位符',none:'没有正文'},
    taskpipe:{pipe:'保留末尾换行',direct:'参数给了任务',blank:'全空白'},
    policytext:{work:'增加授权',read:'切换为只读',ask:'改变审批'},
    freshcontext:{same:'没有变化',ask:'同目录改审批',child:'身份改变'},
    grantroot:{allow:'授权的兄弟目录',prefix:'相似前缀',jump:'消掉祖先'},
    adopt:{own:'同一个项目',foreign:'切换项目',preset:'有预设',child:'子任务'},
    runwindow:{run:'只看新一轮',old:'允许两轮',none:'缺少起点'},
    livedelta:{inflight:'尚未结束',closed:'补一个换行',lf:'已经换行'},
    callinput:{number:'合法数字',none:'没有参数',overflow:'数值溢出',bad:'缺右括号'},
    answertext:{latest:'最后一次有正文',empty:'后续只有工具',tool:'没有正文'},
    retrytotal:{retry:'两次完整',missing:'第一次没有样本',zero:'明确报告零'},
    utf8budget:{half:'五字节',full:'六字节',tiny:'两字节'},
    boundtree:{clip:'键和值都长',deep:'只进一层',ok:'预算足够'},
    linebudget:{full:'完整行',scalar:'少一个字节',kind:'只够类型'},
    runexit:{done:'完成',partial:'达到上限',missing:'缺少原因'},
    startupfail:{flag:'参数错误',missing:'缺少会话',other:'内部失败'},
    argprefix:{tail:'任务里的开关',value:'补丁名像选项',empty:'缺少文件名'},
    dumpchoice:{same:'重复同一模式',mix:'两种不同格式',overlay:'默认层加补丁',app:'多余的应用参数'},
    profileleaf:{shop:'正常名称',escape:'跨目录',reserved:'混写保留名'},
    bundleorder:{legacy:'旧模板',order:'自定义顺序',copy:'用户的副本',retire:'退役包'},
    swapback:{back:'恢复原目录',winner:'目录被接管',both:'恢复也失败',done:'发布成功'},
    layerread:{optional:'可选文件缺席',required:'显式文件缺席',empty:'存在但为空',invalid:'非法编码'},
    layerstack:{chain:'四层覆盖',zero:'全局设为零',base:'仅查看默认',repeat:'最后重放旧补丁'},
    pluginurl:{relative:'新插入插件',assert:'只断言名称',package:'模块名'},
    changeset:{same:'等值写入',undo:'本层撤销',back:'跨层改回'},
    originruns:{split:'中途被隔开',last:'尾段同源',empty:'没有插件'},
    pathdefault:{cwd:'文件工具',office:'文档输出',data:'普通对象'},
    filestack:{share:'两个分支共享',cycle:'回到祖先',absent:'分店文件不存在'},
    configref:{reuse:'重复声明',absent:'已知无配置',unknown:'未知插件'},
    dormant:{active:'活动插件',off:'停用普通插件',force:'停用但强制成组',expr:'停用条件是表达式'},
    patchscope:{hit:'命中末条',old:'名称指向旧行',insert:'插入新行'},
    schemaexit:{ok:'完整文档',warn:'普通警告',partial:'不完整文档'},
    plugintail:{why:'转交帮助',again:'重复选择',late:'后缀另有选择器'},
    versionargs:{grant:'正常审批',twice:'重复同意',revoke:'撤销带同意',missing:'省略风险开关'},
    manageinit:{custom:'首次管理',shipped:'内置模板',broken:'已有坏补丁'},
    versionreply:{allow:'允许当前版本',old:'允许旧版本',revoke:'撤销旧版本',broken:'无法写入'},
    localarg:{file:'上级压缩包',link:'目录链接',flag:'选项内嵌路径'},
    installspecs:{add:'具名安装',why:'查询依赖',empty:'按清单安装',filter:'带值的前置选项'},
    precheck:{deny:'已知冲突',unknown:'查不到版本',exempt:'精确豁免'},
    livetail:{short:'逐段到达',long:'长分片',quiet:'后台查版本'},
    hostlookup:{plain:'普通包先命中',absent:'上层无清单',bundle:'安装层也有插件'},
    layerselect:{add:'混合增删',order:'反转新增顺序',remove:'只移除旧项'},
    activateall:{ok:'两个都支持',unsupported:'第二项不支持',same:'顺序没变',disk:'写入失败'},
    installend:{repair:'安装后版本拒绝',badrepair:'修复也失败',platform:'平台不支持',child:'进程失败',ok:'全部通过'},
    appshape:{shop:'夹一个库存包',sdk:'最小 SDK',reverse:'倒过来',mixed:'多一个 Web'},
    wholelayer:{broken:'第二份损坏',fixed:'修好重启',missing:'第一份缺失'},
    bootdata:{mutate:'改动源数据',expression:'表达式',insert:'插入模块',bool:'显式允许'},
    slotdelta:{early:'先改后建',late:'先建后改',mismatch:'名称不符',reset:'后层覆盖'},
    fixedhome:{plain:'单次任务',packed:'最小 SDK',other:'换目录',codec:'未知编码'},
    flagrow:{stop:'先禁用',replace:'再换配置',open:'显式启用'},
    mountedfiles:{none:'保留模板',empty:'显式空配置',closed:'关闭插件',read:'精确只读'},
    missingwrite:{refused:'未声明写入',removed:'已卸载',replaced:'同名替换',active:'可读取'},
    listingid:{refresh:'同名再发布',same:'沿用原目录',lost:'店铺离线',late:'后来才新增'},
    loadmemory:{drop:'下架查价',offline:'暂时断线',empty:'空目录',returning:'重新上架'},
    liveclass:{stale:'目录已换',safe:'可以并行',unsafe:'要求独占',panic:'判断异常'},
    secondlook:{replace:'审批时换表',late:'审批时补上',deny:'策略拒绝',allow:'始终有效'},
    inflight:{during:'打印中换表',before:'发出前换表',fresh:'新请求',failed:'普通失败'},
    rootpath:{hidden:'程序内部',missing:'没有注册',direct:'根目录',both:'两边都有'},
    errorticket:{ordinary:'普通未知',program:'只有程序',many:'多个入口'},
    acphello:{text:'纯文本模型',both:'两端支持图片',absent:'没有附件服务',unknown:'模型信息缺失'},
    acpdir:{alias:'软链接入口',other:'换到分店',moved:'一侧失效',missing:'两边都缺失'},
    acpkey:{fresh:'有效位置',spaces:'加入空格',large:'越过整数边界',empty:'空标识'},
    acppage:{first:'取第一页',next:'在前面插一条',busy:'关闭前查询',tail:'只剩两条'},
    acpblocks:{mixed:'图文交错',inline:'只有链接',unsupported:'末尾音频',disabled:'未声明图片'},
    acpchoice:{newmodel:'更换模型',invalid:'同名不同来源',custom:'指定推理档',orphan:'目录暂时缺项'},
    acpmount:{pair:'本地和远端',relative:'相对命令',repeat:'命名冲突',legacy:'旧 SSE 传输'},
    acpreply:{allow:'仅允许这次',unknown:'未知选项',late:'重放旧回复',cancel:'关闭对话框'},
    acpfeed:{normal:'工具再回答',failed:'工具被拒',thought:'先思考',other:'另一个会话'},
    acpdrain:{busy:'有在途请求',idle:'空闲直接关',error:'最后写入报错'},
    appsection:{full:'完整 SDK',nojob:'关闭计划工具',backend:'关闭计划服务',card:'关闭交付指导'},
    appskills:{both:'默认四项',quiet:'关闭全部推荐',plugins:'只关插件推荐',office:'关闭办公技能'},
    apptime:{step:'刚收到工具结果',turn:'进入下一轮',restart:'恢复后重放',again:'本轮第二次采样'},
    appzone:{exact:'恰好十分钟',mixed:'两地报告',early:'还差一秒',back:'时钟回拨'},
    appschema:{directory:'按包筛选',inactive:'翻到下一页',other:'查看另一类',beyond:'超出末页'},
    apptypes:{circle:'循环引用',direct:'直接类型',similar:'名字只是前缀',again:'多处重复'},
    appinspect:{missing:'拼错提供方',method:'拼错方法',input:'传错类型',target:'查不到实例',ok:'查询成功'},
    apppresent:{valid:'两个文件',missing:'第二个缺失',link:'链接代替文件',cancel:'复核未通过'},
    twoclocks:{together:'第四次请求',six:'重启后第六次',seven:'重启后第七次',hidden:'隐藏清单工具',blocked:'步骤被拒绝'}
  };
  function configure(){
    kind=sample.value;
    const modes=Object.entries(conditions[kind]||{});
    condition.hidden=!modes.length;
    condition.replaceChildren(...modes.map(([value,label])=>new Option(label,value)));
    $('#cancel-clock').hidden=kind!=='toolclock';
    resetCancel();
    $('#outcome').hidden=kind!=='tree';
    $('#verdict').hidden=kind!=='cart';
    $('#param').hidden=!['report','denied','fork','window'].includes(kind);
    $('#param-name').textContent=kind==='fork'?'切点':kind==='window'?'预算':'数量';
    qty.max=kind==='fork'?7:kind==='window'?9:101;
    qty.value=kind==='fork'?cut:kind==='window'?budget:currentQty;
    run();
  }
  async function run(){
    const ticket=++serial;
    stop();at=0;events=[];play.disabled=true;
    $('#prev').disabled=$('#next').disabled=$('#restart').disabled=true;
    $('#down').disabled=Number(qty.value)<=0;$('#up').disabled=Number(qty.value)>=Number(qty.max);
    const params=new URLSearchParams({case:kind,cut,budget,qty:currentQty});
    if(!condition.hidden)params.set('mode',condition.value);
    if(kind==='toolclock'){
      const ms=$('#cancel-ms').valueAsNumber;
      const label=ms===81?'不撤销':ms+' ms';
      $('#cancel-time').textContent=label;
      $('#cancel-ms').setAttribute('aria-valuetext',label);
      params.set('cancel',ms);
    }
    if(kind==='cart')params.set('verdict',$('#verdict').value);
    if(kind==='tree')params.set('result',$('#outcome').value);
    try{
      const res=await fetch('/api/trace?'+params);
      if(!res.ok)throw Error();
      const demo=await res.json();
      if(ticket!==serial)return;
      $('#prompt').textContent=demo.input;
      $('#lab-detail').textContent=demo.detail||'固定样例由本机 Go 运行，不调用外部模型。';
      $('#lab-code').href=demo.source||({batch:'/go/harness/tool_batch.go',gate:'/go/learn/13_gate.go',repair:'/go/harness/workbench.go',fork:'/go/harness/fork.go'})[kind]||'/go/harness/runtime.go';
      events=demo.events;
      list.replaceChildren();
      for(const [i,event] of events.entries()){
        const li=el('li'), b=el('button');
        b.append(el('span',number(i+1),'num'),el('i'),el('span',event.label||names[event.type]||event.type),el('span',null,'suffix'));
        b.onclick=()=>seek(i);li.append(b);list.append(li);
      }
      play.disabled=false;draw();
    }catch{
      if(ticket!==serial)return;
      list.replaceChildren();moment.textContent='实验未能运行。请确认本机服务仍在运行。';
    }
  }
  function changeQty(n) {
    n=Math.max(0,Math.min(Number(qty.max),Math.trunc(n)||0));
    if(kind==='fork')cut=n;else if(kind==='window')budget=n;else currentQty=n;
    qty.value=n;run();
  }
  qty.onchange=()=>changeQty(qty.valueAsNumber);
  qty.onkeydown=e=>{if(e.key==='Enter')qty.blur()};
  $('#down').onclick=()=>changeQty(qty.valueAsNumber-1);
  $('#up').onclick=()=>changeQty(qty.valueAsNumber+1);
  sample.onchange=configure;
  condition.onchange=()=>{resetCancel();run()};
  function resetCancel(){
    $('#cancel-ms').value=({caller:15,cleaning:27})[condition.value]??81;
  }
  $('#cancel-ms').oninput=run;
  $('#outcome').onchange=run;
  $('#verdict').onchange=run;
  sample.value=document.body.dataset.sample;
  configure();
})();
