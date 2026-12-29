"use strict";
const pages = ["firstNode","checkNode","chooseCloud","verifyPhone"];
let latest, step, posting = false;
function clearCredentials() {
  for (const input of $("wizard").querySelectorAll("input[type=password]")) input.value = "";
  $("wConsent").checked = false;
  $("copyPair").hidden = true;
  $("makePair").disabled = false;
}
function startWizard() {
  $("dashboard").hidden = true;
  $("wizard").hidden = false;
  $("wSource").value = config.box.source;
  initNetwork(deviceForm);
  $("backDevice").hidden=!!config.network;
  selectProvider();
  goStep(!config.nodes.length ? (config.network ? 0 : -1) : latest.deployment.running ? 2 : 1);
}
function exitSetup() {
  clearCredentials();
  $("dashboard").hidden = false;
  $("wizard").hidden = true;
}
function goStep(i) {
  step = i;
  clearCredentials();
  deviceForm.hidden=i!==-1;
  $("steps").children[0].className=i===-1?"current":"passed";
  pages.forEach((id,j)=>{
    $(id).hidden = i !== j;
    $("steps").children[j+1].className = j === i ? "current" : j < i ? "passed" : "";
  });
  if (i===0) updateNodeForm();
  wizardStatus(latest);
  window.scrollTo(0,0);
}
function wizardStatus(s) {
  const changed=!!latest && !!latest.firewall?.available!==!!s.firewall?.available;
  latest=s;
  if(changed) {
    for(const f of [deviceForm,networkForm]){
      if(!f.elements.device.value&&s.firewall?.available)initNetwork(f);
      else networkOptions(f,f.elements.network.value);
    }
  }
  if ($("wizard").hidden) return;
  if (step<=0 && config.nodes.length) return goStep(1);
  if (step>0 && !config.nodes.length) return goStep(config.network?0:-1);
  if (step===2 && config.cloud.url) return goStep(3);
  if (step===1) {
    $("wList").replaceChildren(...config.nodes.map(n=>el("p",n.name+" · "+s.nodes[n.id],"note")));
    $("wBox").textContent = config.nodes.some(n=>n.managed) ? "sing-box · "+s.singbox+" · "+s.platform : "使用已有代理服务";
    $("toCloud").textContent = config.cloud.url ? "沿用已连接的云端，验证手机" : "下一步 · 云端订阅";
    const lucky = $("wLuckyNode"), previous = lucky.value;
    lucky.replaceChildren(...config.nodes.filter(n=>n.mode==="lucky").map(n=>new Option(n.name,n.id,false,n.id===previous)));
    $("wLucky").hidden = !lucky.length;
  }
  const job = s.deployment;
  $("wJob").hidden = !job.name;
  $("wJob").textContent = job.name+" · "+job.message;
  $("wCloudForm").hidden = job.running;
  $("wSync").textContent = config.cloud.url ? "云端 · "+s.cloud : "仅保存本机设置。外面的手机还不能刷新订阅，稍后可以从配置向导继续。";
  $("wSubscription").hidden = !config.cloud.url;
  $("needRead").hidden = !!config.cloud.read_key;
}
deviceForm.onsubmit=action(()=>{
  if (!deviceForm.elements.network.value) throw Error("请先选择设备和转发方式");
  goStep(0);
});
$("backDevice").onclick=()=>goStep(-1);
function updateNodeForm() {
  const managed = $("wManaged").value==="yes", mode=$("wMode").value;
  $("sourceLabel").hidden = !managed;
  $("wExisting").hidden = managed;
  $("wLan").hidden = mode!=="tcp";
  $("wStatic").hidden = mode!=="static";
  $("targetLabel").hidden = !managed && mode!=="tcp";
  for (const id of ["wPassword","wMethod","wHost","wPort","wTarget","wBind"]) {
    const field=$(id);
    field.required=!(field.disabled=!!field.closest("[hidden]"));
  }
  const target=$("wTarget").value, bind=$("wBind").value;
  describe($("wMode"),modeHelp(mode));
  describe($("wTarget"),targetHelp(managed));
  describe($("wManaged"),managed?"首次运行会生成代理密码，手机通过订阅获取。":"请从已有 SS 服务复制加密方式和密码。");
  sourceHelp($("wSource"));
  $("wNotice").textContent = (mode==="tcp" ? forwardHint(mode,deviceForm.elements.network.value,bind,target) :
    mode==="lucky" ? "下一步会提供 Lucky 通知模板。" : "请确认外网能连到这个地址和端口。")+
    (managed?"代理会监听所有 IPv4 接口，请限制外网直接访问代理端口。":"请确认代理已启用认证，且能接收外部连接。")+
    (config.cloud.url?"已连接云端，节点就绪后会同步地址和凭据。":"");
}
$("wBind").oninput = $("wSource").onchange = $("wMode").onchange = $("wTarget").oninput = updateNodeForm;
$("wManaged").onchange=()=>{
  $("wTarget").value = $("wManaged").value==="yes" ? 28001 : 8000;
  $("wPassword").value="";
  updateNodeForm();
};
$("firstNode").onsubmit = action(async()=>{
  const n={id:"home1",name:$("wName").value.trim(),mode:$("wMode").value,type:"ss",managed:$("wManaged").value==="yes"};
  if (!n.managed) Object.assign(n,{method:$("wMethod").value.trim(),password:$("wPassword").value});
  if (n.managed || n.mode==="tcp") n.target=+$("wTarget").value;
  if (n.mode==="tcp") Object.assign(n,{bind:+$("wBind").value,stun:"stun.nextcloud.com:3478"});
  if (n.mode==="static") Object.assign(n,{ip:$("wHost").value.trim(),port:+$("wPort").value});
  await api("setup","PUT",{node:n,source:$("wSource").value,network:config.network||deviceForm.elements.network.value});
  $("wPassword").value="";
  await refresh();
});
$("openSetup").onclick = $("cloudSetup").onclick = action(async()=>{await refresh();startWizard();});
$("pauseSetup").onclick = exitSetup;
$("wNat").onclick = ()=>{exitSetup();document.querySelector('[data-page="nat"]').click();};
$("wRefresh").onclick = action(statusUpdate);
$("wHeaders").onclick = ()=>$("headers").click();
$("wBody").onclick = ()=>{$("lucky").value=$("wLuckyNode").value;$("payload").click();};
$("toCloud").onclick = ()=>goStep(config.cloud.url ? 3 : 2);
$("wBack").onclick = $("cloudBack").onclick = ()=>goStep(1);
$("wSkip").onclick = ()=>goStep(3);

function selectProvider() {
  const choice=$("provider").value, manual=["template","manual"].includes(choice);
  clearCredentials();
  for (const id of ["aws","cf","template","manual"]) {
    const group=$(id+"Fields");
    group.hidden = id==="manual" ? !manual : choice!==id;
    for (const field of group.querySelectorAll("input")) field.disabled=group.hidden;
  }
  $("wPrivacy").hidden = manual;
  $("consentText").textContent = (manual ? "我确认地址属于自己，" : "我同意创建上述资源，了解可能产生费用，")+"并同意同步所有可用节点的地址和代理凭据。";
  $("wDeploy").textContent = manual ? "保存并连接" : "创建并连接";
}
$("provider").onchange=selectProvider;
$("makePair").onclick=()=>{
  for (const id of ["wWrite","wRead"]) $(id).value=Array.from(crypto.getRandomValues(new Uint8Array(32)),b=>b.toString(16).padStart(2,"0")).join("");
  $("copyPair").hidden=false;
  $("makePair").disabled=true;
};
$("copyWrite").onclick=action(()=>copy($("wWrite").value));
$("copyRead").onclick=action(()=>copy($("wRead").value));
$("wCloudForm").onsubmit=action(async()=>{
  if (posting || latest.deployment.running || !$("wConsent").checked) return;
  const provider=$("provider").value;
  posting=$("wDeploy").disabled=true;
  try {
    if (provider==="manual" || provider==="template") {
      await api("cloud","PUT",{url:$("wURL").value.trim(),key:$("wWrite").value.trim(),read_key:$("wRead").value.trim()});
    } else {
      const auth={};
      for (const key of provider==="cf" ? ["Account","Token"] : ["Region","Access","Secret","Session"]) auth[key]=$("w"+key).value.trim();
      clearCredentials();
      await api("provision","POST",{provider,auth,confirm:true});
    }
    clearCredentials();
    await refresh();
  } finally {posting=$("wDeploy").disabled=false;}
});
$("wCopy").onclick=action(async()=>{
  const key=config.cloud.read_key || $("wReadOnce").value.trim();
  if (!key || !config.cloud.url) throw Error("请填写云端读取密钥");
  const url=new URL(config.cloud.url);
  url.searchParams.set("api_key",key);
  url.searchParams.set("format",$("wFormat").value);
  await presentLink(url.href,false);
  $("wReadOnce").value="";
});
$("wFinish").onclick=action(async()=>{
  await api("setup","PUT",{complete:true});
  await refresh();
  exitSetup();
  document.querySelector('[data-page="nodes"]').click();
});

for(const [id,message] of Object.entries({
  token:"使用 GoHomeEasy 管理密钥，切勿填写路由器密码。",
  wBind:bindHelp, wHost:hostHelp, wPort:portHelp, wName:nameHelp,
  wMethod:"必须与已有 SS 服务的加密方式一致。", wPassword:"使用 SS 的连接密码。",
  wRegion:"默认新加坡。若要换区域，填 AWS 区域代码。",
  wAccess:"从 AWS 复制访问密钥 ID，不能用登录邮箱。",
  wSecret:"复制与上面 ID 配对的密钥，切勿填写账号密码。",
  wSession:"临时凭据需同时复制第三项。长期访问密钥留空。",
  wAccount:"从 Cloudflare 账号页面复制 Account ID，注意与域名的 Zone ID 区分。",
  wToken:"使用上面创建的 API 令牌，只授权需要部署的账号。",
  wURL:"填写自己的 Worker 地址或 AWS 输出的 API 地址，须以 https:// 开头。",
  wWrite:"家里的设备用它更新地址，请至少使用 16 位随机字符。",
  wRead:"手机用它读取订阅，必须与写入密钥不同。",
  wReadOnce:"仅用于生成这次的订阅链接。请使用云端 READ_KEY。",
  url:"使用你自己的 Worker 或 Lambda 的 HTTPS 地址。还没有？请打开配置向导。",
  secret:"使用云端 SECRET_KEY 或 WriteKey，切勿填写 AWS 或 Cloudflare 登录凭据。",
  lucky:"选择要接收通知的节点，再复制下方两项到对应的 Lucky 规则。"
}))describe($(id),message);
$("wFormat").onchange=()=>describe($("wFormat"),{
  clash:"推荐给 Clash 或 Mihomo 客户端，添加时选代理集合。",
  base64:"手机应用要求通用订阅或 Base64 时选用。",
  raw:"每行一个节点链接，仅在应用支持明文列表时使用。"
}[$("wFormat").value]);
$("wFormat").onchange();
