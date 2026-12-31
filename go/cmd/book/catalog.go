package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"dsh-lesson/internal/exercise"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
)

const home = "/book/README.md"

type entry struct{ Title, URL, Number string }
type chapterLink struct {
	entry
	Sample, Caption string
}

// Only use an override when the experiment has a more specific label
// than the chapter. The chapter list itself owns the selector entries.
var scenarioCaptions = map[string]string{
	"ask":       "调用与取消",
	"history":   "失败后的历史",
	"invalid":   "数量越界",
	"report":    "多工具报价",
	"denied":    "限制工具权限",
	"http":      "第二次 HTTP 请求",
	"trace":     "模型收到什么",
	"store":     "两个实例交接",
	"audit":     "核对提交证据",
	"batch":     "三次并发查询",
	"gate":      "拒绝编辑",
	"edit":      "歧义与替换",
	"rpc":       "通知与响应",
	"sdk":       "收据与回合终点",
	"repair":    "修复并读回源码",
	"fork":      "从历史切出分支",
	"spawn":     "预留名字与回滚",
	"delivery":  "先收到谁的结果",
	"roster":    "名单和名额",
	"wake":      "等待下一步",
	"followup":  "追问旧会话",
	"interrupt": "中断一个回合",
}

type section struct {
	Title string
	Links []chapterLink
}
type page struct {
	Original map[string]string
	Notes    map[string]map[string]string
	entry
	Body                                     template.HTML
	Headings                                 []entry
	Area, Example, Sample, Deep, DeepPackage string
	Home                                     bool
}
type fragment struct {
	Title   string `json:"title"`
	Heading string `json:"heading"`
	URL     string `json:"url"`
	Body    string `json:"body"`
}
type catalog struct {
	Chapters map[int]*page
	Pages    map[string]*page
	Groups   []section
	Sources  map[string][]byte
	Index    []byte
	Fixture  json.RawMessage
}

var groups = map[int]string{
	1:  "写出第一个循环",
	6:  "网络与运行时",
	9:  "会话与并发",
	13: "编辑与通信",
	17: "项目与分支",
	19: "子任务",
	22: "协作与控制",
	26: "读写真实文件",
	30: "多文件补丁",
	33: "崩溃时的收件箱",
	36: "子任务与恢复",
	39: "执行前后的检查", 42: "决定下一步", 45: "从哪读项目说明", 48: "更新与重启", 51: "技能发现与点名", 54: "加载与刷新", 57: "路径和内容搜索", 60: "裁剪和展示", 63: "结果文件和计量", 66: "首尾、提示和回读", 69: "一张清单的两种用途", 72: "连续调用的提醒",
	75: "团队任务和归属", 78: "冲突、分页和交接",
	81: "独立命令与后台作业", 84: "读取、投递和重启",
	87: "谁拥有这只计时器",
	90: "MCP 连接和工具目录", 94: "MCP 结果和断线恢复",
	98: "抓取网页并限制输入", 102: "搜索、引用与发送配额",
	106: "会话标题",
	110: "会话日志与数据边界",
	114: "多层委派与恢复",
	120: "会话检索与追踪",
	131: "给终端接上 PowerShell",
	137: "原生命令",
	143: "会话导出",
	152: "程序化调用",
	164: "编排工作流",
	178: "观察后台输出",
	184: "存储服务",
	193: "会话缓存",
	205: "授权与凭据",
	215: "账号登录",
	231: "模型目录与账号推理",
	249: "官方模型与默认值",
	258: "配置和默认模型",
	276: "在线设置",
	290: "智能体预设",
	306: "插件来源与授权",
	322: "从插件开关到实际运行",
	338: "从安装到故障恢复",
	350: "模型如何管理插件",
	356: "让运行中的插件更新",
	372: "从命令行跑一次任务",
	390: "启动前查清配置来源",
	406: "在启动前管理插件",
	418: "把配置送进运行中的工具",
	426: "工具换了，旧请求怎么办",
	433: "从编辑器启动一个 Agent",
	443: "完整 SDK 怎样准备一次交付",
}
var titles = []string{
	"第一次模型调用", "消息与历史", "工具与参数", "一个完整回合", "执行权限",
	"发出 HTTP 请求", "拼接流式响应", "观察模型边界", "保存与恢复", "失败与提交", "上下文窗口", "工具并发",
	"逐次审批", "编辑 Go 源码", "JSON-RPC 通信", "驱动 SDK", "修复一个函数", "历史分支", "启动与预留", "交付结果", "等待整棵任务树",
	"名单与并发名额", "等待下一步输入", "追问已结束的孩子", "定向中断",
	"读文件的一页", "缩小匹配范围", "写完再发布", "识别过期版本", "按上下文定位", "预检多项操作", "报告部分完成",
	"写成功再唤醒", "归还整批输入", "步骤开到哪里", "父子分别观察", "补回未结结果", "接手会话写锁",
	"结论怎么合并", "拦截已写的结果", "哪条提示能送达", "输入检查与目录", "回答后再走一步", "旧回调晚到了",
	"从哪里读说明", "同一段文字算几份", "字节要算外框", "读取后才生效", "更新、撤销与未知", "跨进程读说明",
	"读懂技能文件", "同名先选谁", "用户明确点名", "按位置再读一次", "空目录也有意义", "落盘和回执",
	"拆开搜索参数", "解释搜索退出", "一次命中的证据", "给目录分名额", "正文与结果卡片", "找到再修改",
	"保存与命名", "清理过期文件", "三种长度", "首尾与图片", "提示也占位置", "旧清单与新文件",
	"整表替换", "跨回合提醒", "整行摘录", "比较完整参数", "提醒与清零", "两种提醒",
	"读懂团队开关", "谁能认领这张卡", "候选图里的环", "路径重叠提醒", "先筛选再分页", "写入后再交接",
	"前台和后台的名额", "到期与撤销", "保留输出尾部", "增量读取", "完成结果交给谁", "历史与控制权",
	"到期、取消和收尾", "等待队列与节拍", "防抖和节流",
	"谁在等这一条响应", "目录何时才算完整", "点号该替换成什么", "本批调用能看到新工具吗", "只把需要的部分交给模型", "文本可信还需要校验吗", "哪一行才算一条事件", "断开以后该不该再发",
	"网页交给哪个服务", "第二次 GET 发往哪里", "切在表情中间怎么办", "能读到哪些文字", "先数词还是先去重", "引用名额分给谁", "模型摘要和界面摘录", "下一秒谁能发送",
	"第一条是谁写的", "题目还剩几个字", "首条消息的字节预算", "新标题能覆盖旧标题吗",
	"谁能看到会话日志", "这一批能放下几条", "回执迟到了怎么办", "插件清单会列出什么",
	"还能再派一层吗", "同名助手", "共用名额", "重建目录", "停止哪一支", "分叉身份",
	"两个来源", "只读收尾", "祖先缺席", "显示顺序", "替换链", "可搜索正文", "条件与参数", "索引位置", "命中窗口", "各取第一", "页码归属",
	"进程边界", "环境快照", "启动证据", "一行输入", "识别回显", "输出结算",
	"原始命令", "作用域", "查询路由", "命令配对", "反馈字段", "完成通知",
	"可见正文", "乱序结果", "代码围栏", "参数次序", "下载预检", "日志前缀", "后代范围", "附件身份", "归档交付",
	"工具入口", "参数声明", "作用域输入", "声明与抛错", "冻结参数", "调用额度", "交付次序", "读取两面", "字节预算", "图文交错", "环境回收", "恢复程序结果",
	"核对字段", "检查阶段", "结果出口", "裁剪预览", "借出名额", "成员编号", "分支进度", "声明字段", "唯一命中", "模型覆盖", "两次提交", "拦截写入", "后台名额", "领取正文",
	"查看输出", "辨认缺口", "保住未读", "决定可见性", "取消监听", "移除旧行",
	"存储单元名", "先占名", "写盘再通知", "版本检查", "首次拆表", "隔离坏行", "批量删除", "中途还原", "排空队列",
	"空标题", "会话来源", "列表进度", "旧版标题", "重叠读取", "重复计算", "整组重建", "继承标记", "恢复时刻", "修订与重试", "提示分段", "延迟写入",
	"两类名字", "值能否进入请求", "候选顺序", "目标来源", "何时尝试下一种", "记录副本", "同一键的申请", "取消与写入", "结算证据", "工具的环境",
	"服务的来源", "返回端口", "字段覆盖", "三层响应", "重复登录", "时间窗口", "授权页面", "回调领取", "设备记录", "资料投影", "小数文本", "通知动作", "迟到的拒绝", "订阅合并", "本地退出", "交付前复查",
	"目录路径", "保留首项", "消息能力", "版本检查", "显示名称", "选择上限", "覆盖校验", "目录集合", "目录归属", "缓存状态", "刷新提交", "两个时限", "逐次授权", "公开选项", "文件归属", "工具投影", "失败归属", "退出取消",
	"输入能力", "配置存在", "跟随目录", "候选状态", "可选模型", "长度来源", "推理限制", "请求上下文", "恢复强度",
	"配置分层", "唯一地址", "继承价格", "读取标签", "清空覆盖", "移除归属", "判断锁主", "一次释放", "写前检查", "激活回滚", "模型字段", "排队写入", "可用目录", "登录默认", "能力归属", "切换时机", "恢复选择", "摘要来源",
	"在线字段", "三份视图", "清除默认", "填写状态", "从哪层改", "末尾位置", "撤销动作", "保留配置", "候选检查", "页面归属", "配置版本", "锁内重读", "迁移一次", "远程保存",
	"错误定位", "继承开关", "预设文案", "列表排序", "选择来源", "隔离库存", "依赖启动", "借用版本", "延迟回收", "继承版本", "选择投影", "切换时机", "公开字段", "工具交集", "委派提示", "重启恢复",
	"链接区间", "首个名称", "摘要预算", "包与范围", "固定来源", "重装声明", "软件源地址", "镜像顺序", "主要故障", "故障主机", "候选排序", "替换资格", "官方来源", "具体构建", "构建队列", "批准整批",
	"包目录", "配置归属", "可写地址", "继承值", "宿主平台", "版本窗口", "要求来源", "精确版本", "文件健康", "授予与撤销", "选择清单", "状态回执", "卸载保护", "诊断名称", "布尔指针", "模型资料",
	"响应形状", "版本详情", "输出尾部", "运行标记", "锁文件", "依赖差异", "真实版本", "修复参数", "应用时点", "取消回执", "升级恢复", "库存插件",
	"一次性批准", "清单切片", "列出管理信息", "两种错误", "接下来怎么做", "停用库存",
	"更新实例", "文件身份", "观察记录", "规范路径", "合并通知", "串行刷新", "反向依赖", "实例归属", "等待重启", "环中更新", "包清单", "目录迁移", "重复刷新", "批量准备", "切换前缀", "恢复旧版",
	"识别入口", "错误走哪", "拼接正文", "读取管道", "渲染策略", "是否重发", "额外目录", "接管旧会话", "划定本轮", "实时进度", "保留参数", "保留正文", "累计用量", "裁剪中文", "嵌套预览", "整行预算", "结算任务", "启动失败",
	"参数归属", "选择导出", "配置目录", "迁移旧模板", "替换与恢复", "可选文件", "四层调价", "插件路径",
	"改写来源", "来源分段", "路径默认值", "引用回环", "复用声明", "停用与必填", "补丁目标", "导出退出码",
	"命令转交", "审批语法", "修复入口", "授权回执", "本地路径", "预查目标", "安装前拒绝", "双路输出", "同名包", "启用顺序", "整批启用", "安装收尾",
	"识别宿主", "整包接纳", "启动快照", "比较两棵树", "归档编码", "独立开关", "实际挂载", "执行前拦截",
	"目录身份", "加载记忆", "并行分类", "审批复查", "在途回执", "直接与间接", "错误回执",
	"连接握手", "目录身份", "游标解码", "活动表过滤", "输入块次序", "模型与档位", "会话工具", "双向审批", "事件转通知", "取消与释放",
	"应用与提示", "按来源选技能", "从事件恢复时间", "刷新与时区", "目录和声明", "类型依赖", "可区分的查询错误", "整批交付",
}
var chapterCases = map[int]string{
	1: "ask", 2: "history", 3: "invalid", 4: "report", 5: "denied", 6: "http", 7: "stream", 8: "trace",
	9: "store", 10: "audit", 11: "window", 12: "batch", 13: "gate", 14: "edit", 15: "rpc", 16: "sdk", 17: "repair", 18: "fork", 19: "spawn", 20: "delivery", 21: "tree",
	22: "roster", 23: "wake", 24: "followup", 25: "interrupt",
	26: "page", 27: "literal", 28: "publish", 29: "observe", 30: "match", 31: "preview", 32: "commit",
	33: "relay", 34: "reclaim", 35: "prefix", 36: "worker", 37: "outcome", 38: "lease",
	39: "verdict", 40: "redact", 41: "hints", 42: "propose", 43: "stopping", 44: "residency",
	45: "roots", 46: "siblings", 47: "budget", 48: "touched", 49: "refresh", 50: "visible",
	51: "front", 52: "winner", 53: "gesture", 54: "lookup", 55: "catalogue", 56: "rescan",
	57: "argv", 58: "exitcode", 59: "record", 60: "sample", 61: "card", 62: "locate",
	63: "locator", 64: "expire", 65: "units", 66: "ends", 67: "footer", 68: "reopen",
	69: "checklist", 70: "turnscope", 71: "excerpt", 72: "keyorder", 73: "streak", 74: "twoclocks",
	75: "teamflag", 76: "claim", 77: "blockers", 78: "scopes", 79: "taskpage", 80: "shared",
	81: "jobslot", 82: "handoff", 83: "jobtail", 84: "jobcursor", 85: "jobnotice", 86: "jobreopen",
	87: "toolclock", 88: "ticks", 89: "burst",
	90: "rpcpair", 91: "mcpcursor", 92: "toolname", 93: "mcpload", 94: "blobview", 95: "mcpschema", 96: "mcpstream", 97: "reconnect",
	98: "webroute", 99: "webhop", 100: "textcap", 101: "webvisible", 102: "queries", 103: "rankmix", 104: "webquote", 105: "webslot",
	106: "firstprompt", 107: "shorttitle", 108: "titleframe", 109: "titleanswer",
	110: "logscope", 111: "logbatch", 112: "logack", 113: "packages",
	114: "depth", 115: "agentpath", 116: "treeslot", 117: "preorder", 118: "stopbranch", 119: "forkowner",
	120: "twosources", 121: "readtail", 122: "familytrace", 123: "surfaceorder", 124: "causechain", 125: "extracttext", 126: "querycost", 127: "mirrorindex", 128: "hitwindow", 129: "bestmatch", 130: "pagebound",
	131: "shellscope", 132: "shellenv", 133: "readyproof", 134: "shellquote", 135: "shellfooter", 136: "shellresult",
	137: "slashline", 138: "cmdscope", 139: "queryroute", 140: "cmdpair", 141: "feedback", 142: "cmdreceipt",
	143: "viewblocks", 144: "toolpairs", 145: "mdfence", 146: "argorder", 147: "exporthead", 148: "rawprefix", 149: "exporttree", 150: "assetkey", 151: "zipfinish",
	152: "ptcroot", 153: "ptctype", 154: "ptccopy", 155: "ptcretain", 156: "ptcfreeze", 157: "ptclimit", 158: "ptcready", 159: "ptcvalue", 160: "ptcbytes", 161: "ptcimage", 162: "ptcstop", 163: "ptcreplay",
	164: "flowinput", 165: "flowmeta", 166: "flowreturn", 167: "flowclip", 168: "flowslots", 169: "flowquota", 170: "flowlane", 171: "flowshape", 172: "flowunion", 173: "flowroute", 174: "flowcommit", 175: "flowguard", 176: "flowjob", 177: "flowonce",
	178: "watchoffset", 179: "watchtail", 180: "watchbudget", 181: "watchscope", 182: "watchevent", 183: "watchremove",
	184: "storename", 185: "storeowner", 186: "storecommit", 187: "storestamp", 188: "storeseed", 189: "storebad", 190: "storebatch", 191: "storeundo", 192: "storeclose",
	193: "rowstamp", 194: "sameborn", 195: "publiccut", 196: "oldcaption", 197: "overlap", 198: "rowresume", 199: "poisonrow", 200: "lastseed", 201: "resumemark", 202: "retrybill", 203: "sectionstate", 204: "cacheclock",
	205: "slotname", 206: "wirevalue", 207: "payorder", 208: "targetsite", 209: "authpick", 210: "recordcopy", 211: "flowowner", 212: "authcommit", 213: "authproof", 214: "shellnames",
	215: "serviceorigin", 216: "returnport", 217: "fieldscope", 218: "replylayers", 219: "onebrowser", 220: "smallerclock", 221: "browserpath", 222: "callbackgate", 223: "devicecycle", 224: "profileonce", 225: "exactwallet", 226: "noticeroute", 227: "grantturn", 228: "watchpriority", 229: "revokebackoff", 230: "hostsession",
	231: "listingpath", 232: "firstrow", 233: "modelinputs", 234: "clientgate", 235: "modellabel", 236: "modellayer", 237: "modeloverride", 238: "offered", 239: "listscope", 240: "listwait", 241: "latecatalog", 242: "accountoptions", 243: "accountsend", 244: "modelpicker", 245: "fileowner", 246: "toolroute", 247: "accountfailure", 248: "signouttask",
	249: "catalogentry", 250: "replacecatalog", 251: "followlisting", 252: "absentkey", 253: "catalogoffer", 254: "modellimit", 255: "disabledroute", 256: "catalogwindow", 257: "defaultmarker",
	258: "patchorder", 259: "editaddress", 260: "inherited", 261: "literalpatch", 262: "resetpatch", 263: "ownentry", 264: "lockowner", 265: "lockrelease", 266: "patchguard", 267: "reactivate", 268: "savedefault", 269: "saveticket", 270: "picker", 271: "loginmodel", 272: "choiceroute", 273: "nextadapter", 274: "choicereplay", 275: "answerroute",
	276: "livefields", 277: "formlayers", 278: "formdefaults", 279: "secretslots", 280: "formmerge", 281: "slotindex", 282: "resetfield", 283: "coldfields", 284: "formcheck", 285: "autopage", 286: "formversion", 287: "staleform", 288: "legacyform", 289: "formremote",
	290: "presetshape", 291: "presetstate", 292: "presetlabel", 293: "presetorder", 294: "presetchoice", 295: "presetservice", 296: "presetready", 297: "presetlease", 298: "presetretire", 299: "presetchild", 300: "presetevent", 301: "presetswitch", 302: "presetview", 303: "presettools", 304: "presetprompt", 305: "presetresume",
	306: "pluginmention", 307: "pluginrefs", 308: "pluginrecall", 309: "pluginaddress", 310: "pluginorigin", 311: "plugindep", 312: "registryurl", 313: "registryplan", 314: "installfault", 315: "registryblame", 316: "nextrelease", 317: "updateorigin", 318: "officialtarget", 319: "blockedbuild", 320: "pendingbuild", 321: "builddecision",
	322: "bundlecatalog", 323: "bundlerows", 324: "patchaddress", 325: "togglepatch", 326: "hostplatform", 327: "releasewindow", 328: "pluginengine", 329: "exactpair", 330: "policyhealth", 331: "grantversion", 332: "selectbundle", 333: "applychange", 334: "stopprofile", 335: "operationname", 336: "pluginrequest", 337: "pluginround",
	338: "lookupanswer", 339: "versionqueue", 340: "outputtail", 341: "runrecord", 342: "lockbackup", 343: "installedid", 344: "confirmrelease", 345: "treefix", 346: "commitpoint", 347: "cancelreceipt", 348: "restoreversion", 349: "packagecounter",
	350: "checkaccess", 351: "pluginpage", 352: "toolview", 353: "twoerrors", 354: "nextaction", 355: "storedesk",
	356: "stocklive", 357: "filemark", 358: "keepsample", 359: "watchroot", 360: "onechange", 361: "reloadqueue", 362: "importwalk", 363: "fiberowner", 364: "holdmodule", 365: "updatecycle", 366: "manifestwalk", 367: "mappedmove", 368: "profilestamp", 369: "preparesource", 370: "swapattempt", 371: "recoverbatch",
	372: "oneshot", 373: "jsonflag", 374: "taskwords", 375: "taskpipe", 376: "policytext", 377: "freshcontext", 378: "grantroot", 379: "adopt", 380: "runwindow", 381: "livedelta", 382: "callinput", 383: "answertext", 384: "retrytotal", 385: "utf8budget", 386: "boundtree", 387: "linebudget", 388: "runexit", 389: "startupfail",
	390: "argprefix", 391: "dumpchoice", 392: "profileleaf", 393: "bundleorder", 394: "swapback", 395: "layerread", 396: "layerstack", 397: "pluginurl",
	398: "changeset", 399: "originruns", 400: "pathdefault", 401: "filestack", 402: "configref", 403: "dormant", 404: "patchscope", 405: "schemaexit",
	406: "plugintail", 407: "versionargs", 408: "manageinit", 409: "versionreply", 410: "localarg", 411: "installspecs",
	412: "precheck", 413: "livetail", 414: "hostlookup", 415: "layerselect", 416: "activateall", 417: "installend",
	418: "appshape", 419: "wholelayer", 420: "bootdata", 421: "slotdelta",
	422: "fixedhome", 423: "flagrow", 424: "mountedfiles", 425: "missingwrite",
	426: "listingid", 427: "loadmemory", 428: "liveclass", 429: "secondlook",
	430: "inflight", 431: "rootpath", 432: "errorticket",
	433: "acphello", 434: "acpdir", 435: "acpkey", 436: "acppage",
	437: "acpblocks", 438: "acpchoice", 439: "acpmount", 440: "acpreply",
	441: "acpfeed", 442: "acpdrain",
	443: "appsection", 444: "appskills", 445: "apptime", 446: "appzone",
	447: "appschema", 448: "apptypes", 449: "appinspect", 450: "apppresent",
}

// Only named documents, their linked source files and generated exercises
// are available to the browser. No request path is passed to os.ReadFile.
func buildCatalog(root fs.FS) (*catalog, error) {
	c := &catalog{Chapters: map[int]*page{}, Pages: map[string]*page{}, Sources: map[string][]byte{}}
	// Keep Markdown table alignment without style attributes blocked by the page CSP.
	md := goldmark.New(goldmark.WithExtensions(extension.GFM),
		goldmark.WithRendererOptions(extension.WithTableCellAlignMethod(extension.TableCellAlignAttribute)))
	var index []fragment
	// Never serve unrelated notes or exercises a reader has added locally.
	names := []string{
		"README.md", "AGENTS.md", "THIRD_PARTY.md", "CONTRIBUTING.md", "SECURITY.md", "book/README.md", "book/start.md", "book/cart.md", "book/prove.md", "book/reading.md", "docs/lessons/README.md",
		"docs/IMPLEMENTATION.md", "docs/go-gaps.md", "docs/original-dsh.md", "docs/parity.md", "docs/protocol.md", "docs/publication.md", "docs/sources.md", "docs/teaching-research.md",
		"docs/labs/attempts.md", "docs/labs/sdk-parity.md", "docs/labs/launcher.md", "docs/labs/plugin-command.md",
		"docs/labs/tool-activation.md", "docs/labs/live-tools.md",
		"docs/labs/acp.md", "docs/labs/sdk-app.md", "docs/labs/calendar.md",
	}
	for i, chapter := range exercise.Chapters {
		names = append(names, fmt.Sprintf("book/%02d-%s.md", i+1, chapter.Name))
	}
	for _, unit := range []string{"01-first-turn", "02-messages", "03-tools", "04-composition", "05-session", "06-journal", "07-provider", "08-sse", "09-rpc", "10-capstone"} {
		names = append(names, "docs/lessons/"+unit+".md")
	}
	for _, name := range names {
		raw, err := fs.ReadFile(root, name)
		if err != nil {
			return nil, err
		}
		doc, parts, links, err := readDocument(md, name, raw)
		if err != nil {
			return nil, err
		}
		c.Pages[doc.URL] = doc
		index = append(index, parts...)
		for _, href := range links {
			if !isSource(href) {
				continue
			}
			if _, ok := c.Sources[href]; ok {
				continue
			}
			data, err := fs.ReadFile(root, strings.TrimPrefix(href, "/"))
			if err != nil {
				return nil, err
			}
			c.Sources[href] = data
		}
	}
	if c.Pages[home] == nil || len(titles) != len(exercise.Chapters) {
		return nil, fmt.Errorf("课程文件或章节数不完整")
	}
	for i, chapter := range exercise.Chapters {
		n := i + 1
		number := fmt.Sprintf("%02d", n)
		url := "/book/" + number + "-" + chapter.Name + ".md"
		p := c.Pages[url]
		if p == nil {
			return nil, fmt.Errorf("缺少 %s", url)
		}
		c.Chapters[n] = p
		p.Number = number
		p.Title = strings.TrimPrefix(p.Title, number+" ")
		p.Example = number + "_" + chapter.Name
		if sample := chapterCases[n]; sample != "" {
			p.Sample = sample
		}
		if group := groups[n]; group != "" {
			c.Groups = append(c.Groups, section{Title: group})
		}
		g := &c.Groups[len(c.Groups)-1]
		caption := scenarioCaptions[p.Sample]
		if caption == "" {
			caption = titles[i]
		}
		g.Links = append(g.Links, chapterLink{entry: entry{Title: titles[i], URL: url, Number: number}, Sample: p.Sample, Caption: caption})
		source := c.Sources["/go/learn/"+p.Example+".go"]
		starter, err := chapter.Starter(source)
		if err != nil {
			return nil, fmt.Errorf("exercise %s: %w", number, err)
		}
		c.Sources["/start/"+p.Example+".go"] = starter
		if deep, ok := exercise.Deep[n]; ok {
			p.Deep = deep.Name
			p.DeepPackage = exercise.DeepPackage(n)
			src := "/go/" + p.DeepPackage + "/"
			tmpl, err := deep.Starter(c.Sources[src+deep.Name+".go"])
			if err != nil {
				return nil, fmt.Errorf("deep exercise %s: %w", number, err)
			}
			c.Sources["/deep/"+number+"/"+deep.Name+".go"] = tmpl
			if len(c.Sources[src+"deep"+number+"_test.go"]) == 0 {
				return nil, fmt.Errorf("缺少进阶测试 %s", number)
			}
		}
	}
	cart := c.Pages["/book/cart.md"]
	cart.Example, cart.Sample = "cart/quote", "cart"
	start, err := exercise.Cart.Starter(c.Sources["/go/learn/cart/quote.go"])
	if err != nil {
		return nil, fmt.Errorf("cart: %w", err)
	}
	c.Sources["/start/cart/quote.go"] = start

	// The companion for the fork exercise always uses a synthetic fixture.
	c.Fixture = c.Sources["/tests/fixtures/fork.json"]
	if !json.Valid(c.Fixture) {
		return nil, fmt.Errorf("缺少分支示例")
	}
	sort.SliceStable(index, func(i, j int) bool {
		return strings.HasPrefix(index[i].URL, "/book/") && !strings.HasPrefix(index[j].URL, "/book/")
	})
	data, err := json.Marshal(index)
	c.Index = data
	return c, err
}

func isSource(url string) bool {
	switch url {
	case "/LICENSE", "/licenses/CC-BY-4.0.txt":
		return true
	case "/go/internal/schedule/testdata/original.json", "/go/internal/schedule/testdata/rules.json", "/go/internal/schedule/testdata/tasks.json":
		return true
	case "/go/profiles/catalog/base.yml", "/go/profiles/catalog/sdk-minimal.yml", "/go/profiles/catalog/acp-app.yml", "/go/profiles/catalog/sdk-app.yml":
		return true
	case "/examples/launcher-shop.patch.yml", "/examples/launcher-home.patch.yml", "/examples/launcher-sale.patch.yml":
		return true
	case "/tests/fixtures/compatibility.json", "/tests/fixtures/plugin.json", "/tests/fixtures/presets.json", "/examples/presets.patch.yml", "/tests/fixtures/settings.json", "/tests/fixtures/profile-rows.json", "/examples/api-models.patch.yml", "/tests/fixtures/official-models.json", "/examples/account.patch.yml", "/tests/fixtures/directory.json", "/examples/model-reference.patch.yml", "/tests/fixtures/routes.json", "/examples/cache.patch.yml", "/tests/fixtures/checkpoint.json", "/licenses/fs-patch.txt", "/examples/ptc.patch.yml", "/examples/workflow.patch.yml", "/go/internal/workflow/guest.js", "/go/internal/ptc/guest.js", "/licenses/fflate.txt", "/examples/commands.patch.yml", "/examples/pwsh.patch.yml", "/examples/pwsh-jobs.patch.yml", "/examples/nested.patch.yml", "/examples/title.patch.yml", "/examples/web.patch.yml", "/examples/mcp.patch.yml", "/examples/mcp-server.mjs", "/examples/timeout.patch.yml", "/licenses/cordis-timer.txt", "/examples/jobs.patch.yml", "/examples/team.patch.yml", "/examples/instructions.patch.yml", "/examples/skills.patch.yml", "/examples/search.patch.yml", "/examples/spill.patch.yml", "/examples/todo.patch.yml", "/examples/read.patch.yml", "/examples/files.patch.yml", "/examples/project.patch.yml", "/examples/control.patch.yml", "/examples/fork.patch.yml", "/examples/spawn.patch.yml", "/tests/fixtures/turn.json",
		"/tests/fixtures/fork.json", "/tests/fixtures/job-view.json", "/tests/fixtures/basket.json", "/tests/request-measurement-fixture.json":
		return true
	}
	if strings.Contains(url, "/_") || strings.Contains(url, "/.") {
		return false
	}
	switch path.Ext(url) {
	case ".go":
		return strings.HasPrefix(url, "/go/")
	case ".mjs", ".ts":
		return strings.HasPrefix(url, "/tests/") || strings.HasPrefix(url, "/ts/")
	}
	return false
}

func slug(title string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == ' ':
			return '-'
		case r == '_' || r == '-' || unicode.IsLetter(r) || unicode.IsNumber(r):
			return unicode.ToLower(r)
		}
		return -1
	}, title)
}

var longURL = regexp.MustCompile(`https?://[^)\s]+`)

func readDocument(md goldmark.Markdown, name string, raw []byte) (*page, []fragment, []string, error) {
	p := &page{Original: map[string]string{}, Notes: map[string]map[string]string{}, entry: entry{URL: "/" + name}, Area: "参考资料", Sample: "report"}
	p.Home = p.URL == home
	switch {
	case strings.HasPrefix(name, "book/"):
		p.Area = "Go 主线"
	case strings.HasPrefix(name, "docs/lessons/"):
		p.Area = "100 小课"
	case strings.HasPrefix(name, "docs/labs/"):
		p.Area = "进阶实验"
	}
	root := md.Parser().Parse(text.NewReader(raw))
	used := map[string]int{}
	var links []string
	var index []fragment
	var first ast.Node
	start := 0
	heading, anchor := "", ""
	add := func(end int) {
		if end <= start {
			return
		}
		body := longURL.ReplaceAllString(string(raw[start:end]), "")
		body = strings.Join(strings.Fields(body), " ")
		index = append(index, fragment{p.Title, heading, p.URL + anchor, body})
	}
	err := ast.Walk(root, func(n ast.Node, enter bool) (ast.WalkStatus, error) {
		if !enter {
			return ast.WalkContinue, nil
		}
		switch node := n.(type) {
		case *ast.Heading:
			title := string(node.Text(raw))
			base := slug(title)
			id := base
			if count := used[base]; count > 0 {
				id += "-" + strconv.Itoa(count)
			}
			used[base]++
			node.SetAttributeString("id", []byte(id))
			if node.Level == 1 && first == nil {
				first = node
				p.Title = title
			}
			if node.Level == 2 || node.Level == 3 {
				off := bytes.LastIndexByte(raw[:node.Lines().At(0).Start], '\n') + 1
				add(off)
				start, heading, anchor = off, title, "#"+id
				if node.Level == 2 {
					p.Headings = append(p.Headings, entry{Title: title, URL: anchor})
				}
			}
		case *ast.Link:
			if dst := string(node.Destination); strings.HasPrefix(dst, "https://github.com/deepseek-ai/deepseek-harness/blob/") {
				symbol := string(node.Text(raw))
				p.Original[symbol] = dst
				// The first column identifies the lesson. The same upstream
				// symbol can appear with a different explanation in another row.
				if name == "book/reading.md" {
					left, right := node.Parent().PreviousSibling(), node.Parent().NextSibling()
					if left == nil || right == nil {
						return ast.WalkStop, fmt.Errorf("源码导读缺少章节或讲解 %s", symbol)
					}
					link, ok := left.FirstChild().(*ast.Link)
					if !ok {
						return ast.WalkStop, fmt.Errorf("源码导读缺少章节链接 %s", symbol)
					}
					doc := path.Join(path.Dir(p.URL), string(link.Destination))
					if p.Notes[doc] == nil {
						p.Notes[doc] = map[string]string{}
					}
					p.Notes[doc][dst+"@"+symbol] = strings.TrimSpace(string(right.Text(raw)))
				}
			}
			href, _, _ := strings.Cut(string(node.Destination), "#")
			if href != "" && !strings.Contains(href, ":") {
				links = append(links, path.Join(path.Dir(p.URL), href))
			}
		}
		return ast.WalkContinue, nil
	})
	if err != nil {
		return nil, nil, nil, err
	}
	if first == nil {
		return nil, nil, nil, fmt.Errorf("缺少标题 %s", name)
	}
	add(len(raw))
	root.RemoveChild(root, first)
	var buf bytes.Buffer
	if err := md.Renderer().Render(&buf, raw, root); err != nil {
		return nil, nil, nil, err
	}
	// Goldmark's safe renderer omits raw HTML and disallows unsafe URLs.
	p.Body = template.HTML(buf.String())
	return p, index, links, nil
}
