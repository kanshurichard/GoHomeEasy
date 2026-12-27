"use strict";
const $ = id => document.getElementById(id);
const form = $("nodeForm"), fields = form.elements, dialog = $("editor");
const modes = {tcp:"STUN · TCP", udp:"STUN · UDP", lucky:"Lucky", static:"固定地址"};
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
    empty.append(el("h2","添加第一个回家节点"),el("p","使用已有 Lucky、内置 STUN，或填写固定地址。"));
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
  $("headers").disabled = $("payload").disabled = !$("lucky").length;
  $("source").value = config.cloud.url ? "cloud" : "local";
  setBase();
  await statusUpdate();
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
function openEditor(node) {
  form.reset();
  $("formTitle").textContent = node ? "编辑节点" : "添加节点";
  fields.id.readOnly = !!node;
  let i = 1;
  while (config.nodes.some(n=>n.id === "home"+i || n.bind === 18000+i)) i++;
  fields.id.value = "home"+i;
  fields.bind.value = 18000+i;
  fields.name.value = "家庭节点 " + i;
  if (node) for (const [key,value] of Object.entries(node)) {
    if (fields.namedItem(key)) fields.namedItem(key).value = value;
  }
  if (node && node.uuid) fields.tls.value = String(!!node.tls);
  firewallOptions(fields.forward,node?.forward ?? (node ? "" : undefined));
  adjust();
  dialog.showModal();
}
function firewallOptions(select, saved) {
  const auto=select.querySelector('[value="openwrt"]');
  auto.hidden=auto.disabled=!latest?.firewall?.available && saved!=="openwrt";
  select.value=saved ?? (auto.disabled ? "" : "openwrt");
}
function forwardHint(mode,forward,port,target) {
  if (!port || !target || !["tcp","udp"].includes(mode)) return "请填写打洞端口和代理端口。";
  if (+port===+target) return "端口冲突。请给打洞选择另一个空闲端口，保留代理原端口。";
  const rule = mode.toUpperCase()+" 外部 "+port+" → "+(["manual","upnp"].includes(forward) ? (latest.lan_ip || "本机局域网 IP")+":" : "本机代理 ")+target;
  const action = forward==="openwrt" ? "保存后会在 OpenWrt 的 wan 区域自动配置 "+rule+"。修改端口、删除节点或卸载时会清理本程序创建且未被修改的规则。" :
    forward==="upnp" ? "保存后通过 UPnP 申请并续期 "+rule+"。" :
    forward==="manual" ? "请固定 NAS 地址，在路由器设置 "+rule+"。旧的同端口规则需要更改。" :
    "请确认主路由器已设置 "+rule+"。手动规则由你管理。";
  return action+"GoHomeEasy 只打洞，不转发流量。代理须启用认证，不能只监听 127.0.0.1。请勿转发管理或文件共享端口。";
}
function adjust() {
  const type = fields.type.value, uuid = ["vless","vmess"].includes(type);
  const mode = fields.mode, hy = type === "hysteria2";
  mode.querySelector('[value="tcp"]').disabled = hy;
  mode.querySelector('[value="udp"]').disabled = !hy && type !== "ss";
  if (mode.selectedOptions[0]?.disabled) mode.value = hy ? "udp" : "tcp";
  const managed = fields.managed.value === "true";
  fields.tls.querySelector('[value="false"]').disabled = managed && type === "vless";
  if (managed && type === "vless") fields.tls.value = "true";
  const stun = ["tcp","udp"].includes(mode.value);
  const hide = (name,hidden)=>fields[name].disabled = fields[name].parentElement.hidden = hidden;
  hide("password",uuid); hide("uuid",!uuid); hide("tls",!uuid);
  hide("method",type !== "ss"); hide("sni",type === "ss" || (uuid && fields.tls.value !== "true"));
  for (const k of ["ip","port"]) hide(k,mode.value !== "static");
  for (const k of ["bind","stun","forward"]) hide(k,!stun);
  hide("target",!managed && !stun);
  for (const k of ["uuid","password"]) {
    fields[k].required = !managed;
    fields[k].placeholder = managed ? "留空自动生成" : "";
  }
  if (managed && !fields.target.value && document.activeElement!==fields.target) {
    let port = 28001;
    while (config.nodes.some(n=>n.target===port || n.bind===port)) port++;
    fields.target.value = port;
  }
  $("managedHint").hidden = !managed;
  const secure = type === "trojan" || hy || (uuid && fields.tls.value === "true");
  $("managedHint").textContent = "保存后从已选下载源安装 sing-box。" + "代理将监听所有 IPv4 接口，请检查入站规则。" +
    (secure ? "请在配置目录预先放置以节点 ID 命名的 .crt 证书链和 .key 私钥。" : "");

  $("hint").textContent = stun ? forwardHint(mode.value,fields.forward.value,fields.bind.value,fields.target.value)+"请使用可信的 STUN 服务器。" :
    mode.value === "lucky" ? "保存后到「订阅与 Lucky」复制通知模板。收到通知后节点才会加入订阅。" : "请确保服务器端口可从外网访问。";
}
for (const k of ["type","mode","tls","managed","forward"]) fields[k].onchange = adjust;
fields.target.oninput = fields.bind.oninput = adjust;
$("add").onclick = ()=>openEditor();
$("cancel").onclick = ()=>dialog.close();
form.onsubmit = action(async()=>{
  const n = Object.fromEntries(new FormData(form));
  if (!fields.id.readOnly && config.nodes.some(item=>item.id === n.id)) throw Error("节点 ID 已存在");
  n.managed = n.managed === "true";
  if ("tls" in n) n.tls = n.tls === "true";
  await api("node","PUT",n);
  dialog.close();
  await refresh();
  show(n.forward==="openwrt" ? "节点已保存，正在核对防火墙规则，请查看节点状态" : "已保存节点");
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
  if (!config.nodes.some(n=>n.managed)) throw Error("请先添加内置 sing-box 节点");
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
