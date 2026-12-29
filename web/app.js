"use strict";
const $ = id => document.getElementById(id);
const form = $("nodeForm"), fields = form.elements, dialog = $("editor");
const modes = {tcp:"自动穿透 · TCP", udp:"自动穿透 · UDP", lucky:"Lucky 通知", static:"固定地址"};
let admin = "", config, rev, timeout, polling;
function show(message) {
  const toast = $("toast");
  (dialog.open ? dialog : document.body).append(toast);
  toast.textContent = message;
  toast.hidden = false;
  clearTimeout(timeout);
  timeout = setTimeout(()=>toast.hidden = true, 4500);
}
async function api(path, method = "GET", body) {
  const headers = {Authorization:"Bearer " + admin};
  if (method !== "GET") headers["If-Match"] = rev;
  if (body) headers["Content-Type"] = "application/json";
  const res = await fetch("/api/" + path, {method, headers, body:JSON.stringify(body), redirect:"error"});
  if (!res.ok) {
    if (res.status === 403 && config) location.reload();
    throw Error(res.status === 403 ? "请检查管理密钥" : await res.text());
  }
  if (path === "config") rev = res.headers.get("ETag");
  if (res.status !== 204) return res.json();
}
function action(fn) {
  return async event => {
    event.preventDefault();
    try { await fn(event); } catch (e) { show(e.message); }
  };
}
function el(tag,text,cls) {
  const item = document.createElement(tag);
  if (text) item.textContent = text;
  if (cls) item.className = cls;
  return item;
}
async function refresh() {
  config = await api("config");
  document.querySelectorAll(".notifyURL").forEach(item=>item.textContent=localBase());
  $("boxSource").value = config.box.source;
  $("boxManual").value = String(config.box.manual);
  $("url").value = config.cloud.url;
  $("secret").value = config.cloud.key;
  $("disconnect").disabled = $("sync").disabled = !config.cloud.url;
  $("count").textContent = config.nodes.length + " / 64";
  $("rows").replaceChildren();
  $("lucky").replaceChildren();
  if (!config.nodes.length) {
    const empty = el("div", "", "empty");
    empty.append(el("h2","添加第一个回家节点"),el("p","第一次用，建议选择内置 TCP 穿透和 Shadowsocks（SS）。"));
    $("rows").append(empty);
  }
  for (const n of config.nodes) {
    const row = el("div","","row"), title = el("div"), state = el("div"), buttons = el("div","","bar");
    title.append(el("b",n.name),el("p",n.type.toUpperCase()+" · "+n.id+(n.managed ? " · sing-box" : "")));
    const status = el("p","读取中");
    status.id = "status-"+n.id;
    state.append(el("span",modes[n.mode]), status);
    const edit = el("button","编辑"), del = el("button","删除","danger");
    edit.onclick = ()=>openEditor(n);
    del.onclick = action(async()=>{
      if (!confirm("删除节点「"+n.name+"」并更新订阅？"+(n.bind && !["upnp","openwrt"].includes(n.forward) ? " 请同时删除防火墙里的旧转发规则。" : ""))) return;
      await api("node/"+n.id,"DELETE");
      await refresh();
    });
    buttons.append(edit,del);
    row.append(title,state,buttons);
    $("rows").append(row);
    if (n.mode === "lucky") $("lucky").add(new Option(n.name,n.id));
  }
  $("luckySettings").hidden=!$("lucky").length;
  $("headers").disabled = $("payload").disabled = !$("lucky").length;
  $("source").value = config.cloud.url ? "cloud" : "local";
  setBase();
  await statusUpdate();
  initNetwork(networkForm);
  networkSummary();
  updateBoxHelp();
}
async function statusUpdate() {
  const result = await api("status");
  if (result.rev !== rev) {
    if (dialog.open || (!$("dashboard").hidden && (!$("cloud").hidden || !$("box").hidden))) { show("配置已更新，重新载入后再修改"); return; }
    return refresh();
  }
  for (const [id,s] of Object.entries(result.nodes)) {
    const element = $("status-"+id);
    if (element) element.textContent = s;
  }
  $("fwNote").hidden=!result.firewall?.note;
  $("fwNote").textContent=result.firewall?.note || "";
  wizardStatus(result);
  $("boxStatus").textContent = result.singbox;
  $("platform").textContent = "自动识别的下载架构 · "+result.platform;
  $("result").textContent = "云端上报 · "+result.cloud;
  $("summary").textContent = $("result").textContent + (config.nodes.some(n=>n.managed) ? "　 /　sing-box · "+result.singbox : "");
}
$("login").onsubmit = action(async()=>{
  admin = $("token").value.trim();
  await refresh();
  $("token").value = "";
  $("login").hidden = true;
  $("dashboard").hidden = $("logout").hidden = false;
  if (config.setup==="started" || (!config.setup && !config.nodes.length)) startWizard();
  clearInterval(polling);
  polling = setInterval(()=>statusUpdate().catch(()=>show("无法连接本机服务")),5000);
});
$("logout").onclick = ()=>location.reload();
document.querySelectorAll("nav button").forEach(b=>b.onclick = ()=>{
  document.querySelectorAll("section").forEach(s=>s.hidden = s.id !== b.dataset.page);
  document.querySelectorAll("nav button").forEach(t=>t.classList.toggle("active",b===t));
});
// The first-run wizard and the device page use the same two selectors.
const deviceForm=$("deviceStep"), networkForm=$("networkForm");
const networks = {
  router:["主路由器","手动转发或沿用已有规则","在路由器上把打洞端口转到本机代理端口。已有规则可直接沿用，改端口或删除节点后请自行清理。"],
  openwrt:["主路由器","OpenWrt 自动管理（推荐）","适合使用默认 wan 区域的 OpenWrt。系统会添加转发，改端口或删节点时只清理本程序创建且未被改动的规则。已有转发请选手动。"],
  upnp:["NAS 或内网设备","通过 UPnP 自动申请","适合路由器已允许 UPnP 的家庭。程序会申请并续期转发。若申请失败，请切换到手动转发。"],
  manual:["NAS 或内网设备","我在路由器上手动设置","请给安装设备固定一个内网地址。在主路由器上把打洞端口转到这台设备的代理端口。"]
};
function describe(field, text) {
  const label=field.closest("label");
  let help=label.querySelector(".help");
  if (!help) {
    help=el("small","","help");
    help.id="help-"+(field.id || field.form.getAttribute("id")+"-"+field.name);
    help.setAttribute("aria-hidden","true");
    field.setAttribute("aria-describedby",help.id);
    label.append(help);
  }
  help.textContent=text;
  help.hidden=!text;
}
const probeMode=mode=>mode==="tcp"||mode==="udp";
const netLabel=value=>networks[value].slice(0,2).join(" · ");
function currentNetwork(n) {
  return n && probeMode(n.mode) ? n.forward || "router" : config.network || "router";
}
function modeHelp(mode) {
  return {
    tcp:"没有公网 IP 时优先选这个。地址变化后自动更新。",
    udp:"适合 Hysteria2 或只用 UDP 的 SS 服务。普通 SS 连接优先选 TCP。",
    lucky:"仅在家里已经用 Lucky 打洞时选。收到 Lucky 的通知后才会更新地址。",
    static:"已有从外网能连通的地址和端口时选。地址变化时请自行更新，或使用动态域名。"
  }[mode];
}
const bindHelp="选一个空闲端口。每个节点各用一个，不能与代理端口相同。";
const targetHelp=managed=>managed ? "由 sing-box 使用，通常保留建议值即可。" : "照填已有代理的监听端口。例如 SS 用 8000，这里就填 8000。";
const hostHelp="填写外网能访问的 IP 或域名，不带 https://。";
const portHelp="填外网连接时用的端口，通常是路由器转发规则的外部端口。";
const nameHelp="方便在手机上区分不同节点，例如「家里」或「备用」。";
function sourceHelp(select) {
  describe(select,{
    github:"优先用官方源。程序会为这台设备自动选择安装包。",
    cn:"GitHub 下载慢时可选。安装包经第三方镜像下载，仍会核对官方校验值。",
    system:"适合已安装 sing-box 的设备。不会再下载一份，版本更新由系统负责。"
  }[select.value]);
}
function updateBoxHelp() {
  const system=$("boxSource").value==="system";
  sourceHelp($("boxSource"));
  $("updateLabel").hidden=system;
  $("boxUpdate").hidden=system;
  describe($("boxManual"),$("boxManual").value==="true" ?
    "首次仍会安装。之后需要你点击下方按钮才会检查新版本。" :
    "启动时和每隔 24 小时检查一次。安装新版本时连接可能短暂中断。");
}
$("boxSource").onchange=$("boxManual").onchange=updateBoxHelp;
function renderNetwork(form) {
  const value=form.elements.network.value, device=form.elements.device.value;
  const help=form.querySelector(".networkHelp");
  help.textContent=value ? networks[value][2] : "请按安装 GoHomeEasy 的设备选择。负责拨号或给全家上网的设备通常是主路由器。";
  if (device==="router"&&!latest.firewall?.available) help.textContent+=" 当前未检测到 OpenWrt 防火墙服务。";
  if (device==="nas"&&latest.lan_ip) help.textContent+=" 当前内网地址为 "+latest.lan_ip+"。";
  if(form!==networkForm)return;
  const probes=config.nodes.filter(n=>probeMode(n.mode));
  const changed=probes.filter(n=>currentNetwork(n)!==value);
  const area=$("affected");
  area.replaceChildren();
  if(!config.network&&probes.length)area.append(el("p","旧节点仍沿用各自的设置。保存后才会统一。"));
  if(value&&changed.length){
    area.append(el("p","以下 "+changed.length+" 个节点将改用新方式，连接可能短暂中断。"));
    const list=el("ul");
    for(const n of changed)list.append(el("li",n.name+" · "+networks[currentNetwork(n)][1]+" → "+networks[value][1]+" · "+n.mode.toUpperCase()+" "+n.bind+" → "+n.target));
    area.append(list,el("p","原自动规则会尝试清理。旧的手动规则请自行核对。"));
  }
  $("saveNetwork").disabled=!value || (value===config.network&&!changed.length) || (value==="openwrt"&&!latest.firewall?.available);
}
function networkOptions(form,saved) {
  const {device,network}=form.elements;
  let opts=device.value==="nas"?["upnp","manual"]:device.value==="router"?["router"]:[];
  if(device.value==="router"&&(latest.firewall?.available || saved==="openwrt"))opts.unshift("openwrt");
  network.replaceChildren(...opts.map(value=>new Option(networks[value][1],value)));
  network.disabled=!opts.length;
  if(saved&&opts.includes(saved))network.value=saved;
  renderNetwork(form);
}
function initNetwork(form) {
  const value=config.network;
  const device=form.elements.device;
  device.value=value ? (["manual","upnp"].includes(value)?"nas":"router") : latest.firewall?.available?"router":"";
  networkOptions(form,value);
}
for(const f of [deviceForm,networkForm]){
  f.querySelector(".deviceFields").append($("deviceFields").content.cloneNode(true));
  f.elements.device.onchange=()=>networkOptions(f);
  f.elements.network.onchange=()=>renderNetwork(f);
  describe(f.elements.device,"选安装程序的那台设备。访问 NAS 不一定要装在 NAS 上。");
  describe(f.elements.network,"决定外面的连接怎样到达家里的代理。");
}
function networkSummary() {
  const overrides=config.nodes.filter(n=>probeMode(n.mode)&&currentNetwork(n)!==config.network);
  $("networkSummary").textContent=config.network ? netLabel(config.network)+(overrides.length?" · "+overrides.length+" 个节点沿用单独规则":"") :
    "尚未统一设置。新节点默认手动转发，已有规则保持原样。";
}
$("toSettings").onclick=()=>document.querySelector('[data-page="box"]').click();
networkForm.onsubmit=action(async()=>{
  const network=networkForm.elements.network.value;
  const count=config.nodes.filter(n=>probeMode(n.mode)&&currentNetwork(n)!==network).length;
  if(count&&!confirm("将 "+count+" 个现有节点切换为「"+netLabel(network)+"」？连接可能短暂中断，手动规则需自行核对。"))return;
  await api("network","PUT",{network});
  await refresh();
  show("设备设置已保存。可在「节点」查看转发状态。");
});
let editing;
function openEditor(node) {
  form.reset();
  editing=node;
  $("advanced").open=false;
  $("formTitle").textContent = node ? "编辑节点" : "添加节点";
  fields.id.readOnly = !!node;
  let i = 1;
  while (config.nodes.some(n=>n.id==="home"+i || n.bind===18000+i || n.target===18000+i || n.name==="家庭节点 "+i)) i++;
  fields.id.value = "home"+i;
  fields.bind.value = 18000+i;
  fields.name.value = "家庭节点 " + i;
  if (node) for (const [key,value] of Object.entries(node)) {
    if (fields.namedItem(key)) fields.namedItem(key).value = value;
  }
  // An omitted managed flag means an existing service, including older nodes.
  fields.managed.value=String(node ? !!node.managed : true);
  fields.mode.value=node?.mode || "tcp";
  if (node && node.uuid) fields.tls.value = String(!!node.tls);
  describe(fields.id,node?"用于识别这个节点，保存后不能修改。":"已自动编号。使用 Lucky 时，请让通知里的 ID 与这里一致。");
  describe(fields.name,nameHelp);
  describe(fields.stun,"用来探测外网地址。通常无需修改，换服务器时要支持所选的 TCP 或 UDP。");
  describe(fields.ip,hostHelp);
  describe(fields.port,portHelp);
  describe(fields.bind,bindHelp);
  describe(fields.sni,"通常填代理证书上的域名，须与服务器设置一致。");
  describe(fields.tls,"与服务端保持一致。由 sing-box 运行的 VLESS 必须启用 TLS。");
  adjust();
  dialog.showModal();
  dialog.scrollTop=0;
}
$("advanced").addEventListener("invalid",()=>{$("advanced").open=true},true);
function forwardHint(mode,forward,port,target) {
  if (!port || !target) return "请填写打洞端口和代理端口。";
  if (+port===+target) return "端口冲突。保留代理端口，给打洞换一个空闲端口。";
  const rule=mode.toUpperCase()+" 外部 "+port+" → "+(["manual","upnp"].includes(forward)?(latest.lan_ip||"本机局域网 IP")+":" : "本机代理 ")+target;
  const action=forward==="openwrt"?"OpenWrt 将自动配置":forward==="upnp"?"将通过 UPnP 申请":forward==="manual"?"请在主路由器上手动配置":"请核对主路由器的手动规则";
  return action+" "+rule+"。";
}
function adjust() {
  const type=fields.type.value, uuid=["vless","vmess"].includes(type);
  const mode=fields.mode, hy=type==="hysteria2";
  mode.querySelector('[value="tcp"]').disabled=hy;
  mode.querySelector('[value="udp"]').disabled=!hy && type!=="ss";
  if(mode.selectedOptions[0]?.disabled)mode.value=hy?"udp":"tcp";
  const managed=fields.managed.value==="true";
  fields.tls.querySelector('[value="false"]').disabled = managed && type==="vless";
  if(managed && type==="vless")fields.tls.value="true";
  const stun=probeMode(mode.value);
  // Existing services need their credentials up front. Managed credentials are optional.
  const optional=managed&&type==="ss";
  const creds=$("credentials"), advanced=$("advanced");
  const normal=fields.type.closest("label");
  if(optional&&creds.parentElement!==advanced)advanced.append(creds);
  if(!optional&&creds.parentElement===advanced)normal.after(creds);
  advanced.querySelector("summary").textContent="高级设置 · 节点 ID"+(stun?"、地址探测":"")+(optional?"、加密与密码":"");
  const hide=(name,hidden)=>fields[name].disabled=fields[name].parentElement.hidden=hidden;
  hide("password",uuid);hide("uuid",!uuid);hide("tls",!uuid);
  hide("method",type!=="ss");hide("sni",type==="ss"||(uuid&&fields.tls.value!=="true"));
  for(const k of ["ip","port"])hide(k,mode.value!=="static");
  for(const k of ["bind","stun"])hide(k,!stun);
  hide("target",!managed&&!stun);
  for (const k of ["uuid","password"]) {
    fields[k].required=!managed;
    fields[k].placeholder=managed?"留空自动生成":"";
  }
  if(managed && !fields.target.value && document.activeElement!==fields.target){
    let port=28001;
    while (+fields.bind.value===port || config.nodes.some(n=>n.target===port || n.bind===port))port++;
    fields.target.value=port;
  }
  describe(mode,modeHelp(mode.value));
  describe(fields.managed,managed?"保存后自动安装或复用 sing-box，并启动代理。":"沿用正在运行的服务，参数请按原配置填写。");
  describe(fields.type,({ss:"无需域名或证书。用 sing-box 时会自动生成密码。",trojan:"需要 TLS 证书。已有 Trojan 服务时选。",vmess:"使用 UUID 验证身份，是否启用 TLS 要与服务器一致。",vless:"使用 UUID 验证身份。自动运行时需要 TLS 证书。",hysteria2:"使用 UDP，需要 TLS 证书和支持该协议的客户端。"})[type]);
  describe(fields.method,managed?"一般保持默认，客户端会从订阅读取。":"必须和已有 SS 服务的加密方式相同。");
  describe(fields.password,managed?"建议自动生成。自填时至少 16 字节。":"填写代理的连接密码，请勿填写路由器管理密码。");
  describe(fields.uuid,managed?"留空会自动生成一个用户标识。":"从已有代理服务的用户配置中复制 UUID。");
  describe(fields.target,targetHelp(managed));
  const secure=type==="trojan"||hy||(uuid&&fields.tls.value==="true");
  $("managedHint").hidden=!managed;
  $("managedHint").textContent="代理会监听所有 IPv4 接口，请限制外网直接访问代理端口。"+(secure?"请提前在配置目录放好以节点 ID 命名的 .crt 证书链和 .key 私钥。":"");
  $("hint").textContent=stun ? forwardHint(mode.value,currentNetwork(editing),fields.bind.value,fields.target.value)+(managed?"":"代理须启用认证，并能接收外部连接。")+"转发方式可在「设备设置」中更改。" :
    mode.value==="lucky"?"保存后到「订阅与 Lucky」复制通知模板。收到通知后节点才会加入订阅。":"请确认外网能通过这个地址和端口连到代理。";
}
for (const k of ["type","mode","tls"]) fields[k].onchange=adjust;
fields.managed.onchange=()=>{
  fields.target.value=editing && !!editing.managed===(fields.managed.value==="true")?editing.target||"":"";
  adjust();
};
fields.target.oninput = fields.bind.oninput = adjust;
$("add").onclick = ()=>openEditor();
$("cancel").onclick = ()=>dialog.close();
form.onsubmit = action(async()=>{
  const n = Object.fromEntries(new FormData(form));
  if (!fields.id.readOnly && config.nodes.some(item=>item.id === n.id)) throw Error("节点 ID 已存在");
  n.managed = n.managed === "true";
  if ("tls" in n) n.tls = n.tls === "true";
  const automatic=probeMode(n.mode)&&currentNetwork(editing)==="openwrt";
  await api("node","PUT",n);
  dialog.close();
  await refresh();
  show(automatic ? "节点已保存，正在核对防火墙规则，请查看节点状态" : "已保存节点");
});
$("syncForm").onsubmit = action(async()=>{
  if (!confirm("确认将可用节点和代理凭据发送至 "+$("url").value+" ？")) return;
  const url=$("url").value.trim(), key=$("secret").value.trim();
  const saved = url===config.cloud.url && key===config.cloud.key ? config.cloud.read_key : undefined;
  await api("cloud","PUT",{url,key,read_key:saved});
  await refresh();
  show("已保存云端设置");
});
$("sync").onclick = action(async()=>{await api("sync","POST"); show("已请求上报");});
$("disconnect").onclick = action(async()=>{
  if (!confirm("停止自动上报？云端原有数据会保留。")) return;
  await api("cloud","PUT",{url:"",key:""});
  await refresh();
});
function localBase(){return "http://127.0.0.1:"+(config.sub_port||8787)+"/";}
function setBase() {
  const local = $("source").value === "local";
  $("keyLabel").hidden = local;
  describe($("source"),local?"本机地址只能在安装设备上测试，手机在外面无法使用。":"适合手机在外面更新地址。未连接云端时，请先完成配置向导。");
  describe($("base"),local?"这是安装设备自己的地址。":"填自己的云端 HTTPS 地址，通常由向导自动填好。");
  describe($("key"),config.cloud.read_key?"沿用上面的云端地址时可留空，使用已保存的读取密钥。":"只填 READ_KEY，写入密钥请留在家里的设备上。");
  $("key").placeholder = config.cloud.read_key ? "使用已保存的密钥" : "";
  $("base").value = local ? localBase() : config.cloud.url;
}
$("source").onchange = setBase;
async function copy(text) {await navigator.clipboard.writeText(text);show("已复制，请妥善保管");}
document.querySelectorAll("[data-format]").forEach(b=>b.onclick = action(async()=>{
  const local = $("source").value === "local";
  const key = local ? config.read : $("key").value.trim() || ($("base").value === config.cloud.url && config.cloud.read_key);
  if (!key) throw Error("请输入云端读取密钥");
  const u = new URL($("base").value);
  if (u.protocol !== "https:" && !(local && u.origin+"/" === localBase())) throw Error("请使用 HTTPS 地址");
  u.searchParams.set("api_key",key);
  u.searchParams.set("format",b.dataset.format);
  await presentLink(u.href,local);
}));
$("headers").onclick = action(()=>copy("Content-Type: application/json\nAuthorization: Bearer "+config.write));
$("payload").onclick = action(()=>copy(JSON.stringify({id:$("lucky").value,ip:"#{ip}",port:"#{port}"})));

function verdict(r) {
  $("verdict").hidden = $("facts").hidden = false;
  $("verdict").className = r.type.startsWith("NAT4") ? "blocked" : /^NAT[123]/.test(r.type) ? "" : "warn";
  $("natTitle").textContent = r.type;
  $("advice").textContent = r.advice;
  $("firewall").textContent = r.firewall;
  $("facts").replaceChildren();
  for (const [key,title] of Object.entries({server:"服务器",confidence:"可信度",mapping:"映射行为",filtering:"过滤行为",local:"本机地址",public:"公网映射地址",other:"备用地址"})) {
    const line = el("div");
    line.append(el("dt",title),el("dd",r[key] || "—"));
    $("facts").append(line);
  }
}
$("natForm").onsubmit = action(async()=>{
  const button = $("testNAT"), logs = $("logs");
  button.disabled = true;
  button.textContent = "检测中…";
  $("verdict").hidden = $("facts").hidden = true;
  logs.textContent = $("firewall").textContent = "";
  const log = s=>{
    logs.textContent += new Date().toLocaleTimeString("zh-CN",{hour12:false})+"  "+s+"\n";
    logs.scrollTop = logs.scrollHeight;
  };
  try {
    const response = await fetch("/api/nat",{
      method:"POST", headers:{Authorization:"Bearer "+admin,"Content-Type":"application/json"},
      body:JSON.stringify({server:$("probeServer").value.trim()}),redirect:"error"
    });
    if (!response.ok) throw Error(await response.text());
    const reader = response.body.getReader(), decoder = new TextDecoder();
    let buf = "";
    while (true) {
      const {done,value} = await reader.read();
      if (done) break;
      buf += decoder.decode(value,{stream:true});
      const lines = buf.split("\n");
      buf = lines.pop();
      for (const line of lines) {
        const event = JSON.parse(line);
        if (event.log) log(event.log);
        if (event.result) {verdict(event.result);log("检测完成 · "+event.result.type);}
      }
    }
    if ($("verdict").hidden) log("检测中断，请重试");
  } catch (e) {
    if ($("verdict").hidden) log("检测失败 · "+e.message);
  } finally {
    button.disabled = false;
    button.textContent = "开始检测";
  }
});


$("boxForm").onsubmit = action(async()=>{
  await api("box","PUT",{source:$("boxSource").value,manual:$("boxManual").value === "true"});
  await refresh();
  show("已保存 sing-box 设置");
});
$("boxUpdate").onclick = action(async()=>{
  if (!config.nodes.some(n=>n.managed)) throw Error("请先添加由 sing-box 运行的节点");
  if ($("boxSource").value!==config.box.source) throw Error("请先保存新的安装来源");
  if (!confirm("检查更新并重新启动代理？现有连接可能短暂中断。"))return;
  await api("box/update","POST");
  show("已请求检查更新并重载服务");
});

let qrTimer;
async function presentLink(link, local) {
  const modal=$("qrDialog"), canvas=$("qrCanvas");
  const copied = navigator.clipboard?.writeText(link).then(()=>true,()=>false);
  $("qrLink").value=link;
  $("qrHint").textContent="正在生成…";
  canvas.hidden=true;
  modal.showModal();
  qrTimer=setTimeout(()=>modal.close(),120000);
  const hint=local ? "仅本机测试。手机无法通过 127.0.0.1 连接，请改用云端订阅。" :
    (await copied ? "链接已复制。请保护剪贴板中的密钥。" : "请手动复制下方链接。");
  try {
    const bits=await api("qr","POST",{link});
    if (!modal.open || $("qrLink").value!==link) return;
    const scale=8;
    canvas.width=canvas.height=bits.length*scale;
    const ctx=canvas.getContext("2d");
    ctx.fillStyle="white";
    ctx.fillRect(0,0,canvas.width,canvas.height);
    ctx.fillStyle="black";
    bits.forEach((row,y)=>row.forEach((black,x)=>{if(black)ctx.fillRect(x*scale,y*scale,scale,scale);}));
    canvas.hidden=false;
    $("qrHint").textContent=hint;
  } catch(e) { $("qrHint").textContent=hint+" "+e.message; }
}
$("qrLink").onclick=()=>$("qrLink").select();
$("qrClose").onclick=()=>$("qrDialog").close();
$("qrDialog").onclose=()=>{
  clearTimeout(qrTimer);
  $("qrCanvas").width=0;
  $("qrLink").value="";
};
