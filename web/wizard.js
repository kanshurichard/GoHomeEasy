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
  firewallOptions($("wForward"));
  selectProvider();
  goStep(!config.nodes.length ? 0 : latest.deployment.running ? 2 : 1);
}
function exitSetup() {
  clearCredentials();
  $("dashboard").hidden = false;
  $("wizard").hidden = true;
}
function goStep(i) {
  step = i;
  clearCredentials();
  pages.forEach((id,j)=>{
    $(id).hidden = i !== j;
    $("steps").children[j].className = j === i ? "current" : j < i ? "passed" : "";
  });
  if (i===0) updateNodeForm();
  wizardStatus(latest);
  window.scrollTo(0,0);
}
function wizardStatus(s) {
  const newlyAvailable=!latest?.firewall?.available && s.firewall?.available;
  latest = s;
  if(newlyAvailable && step===0 && !$("wizard").hidden){
    firewallOptions($("wForward"),$("wForward").value);
    updateNodeForm();
  }
  if ($("wizard").hidden) return;
  if (step===0 && config.nodes.length) return goStep(1);
  if (step!==0 && !config.nodes.length) return goStep(0);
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
  $("wNotice").textContent = (mode==="tcp" ? forwardHint(mode,$("wForward").value,bind,target)+(managed ? "托管代理监听所有 IPv4 接口，请检查防火墙。" : "") :
    managed ? "代理在所有 IPv4 接口监听 "+target+"，请检查防火墙。" : "请确认已有代理需要密码。")+
    (managed ? ($("wSource").value==="system" ? "复用系统核心，更新由系统负责。" : "自动匹配 "+latest.platform+"，校验官方摘要。") : "")+
    (config.cloud.url ? "已连接云端，节点就绪后会同步地址和凭据。" : "");
}
$("wForward").onchange = $("wBind").oninput = $("wSource").onchange = $("wMode").onchange = $("wTarget").oninput = updateNodeForm;
$("wManaged").onchange=()=>{
  $("wTarget").value = $("wManaged").value==="yes" ? 28001 : 8000;
  $("wPassword").value="";
  updateNodeForm();
};
$("firstNode").onsubmit = action(async()=>{
  const n={id:"home1",name:$("wName").value.trim(),mode:$("wMode").value,type:"ss",managed:$("wManaged").value==="yes"};
  if (!n.managed) Object.assign(n,{method:$("wMethod").value.trim(),password:$("wPassword").value});
  if (n.managed || n.mode==="tcp") n.target=+$("wTarget").value;
  if (n.mode==="tcp") Object.assign(n,{forward:$("wForward").value,bind:+$("wBind").value,stun:"stun.nextcloud.com:3478"});
  if (n.mode==="static") Object.assign(n,{ip:$("wHost").value.trim(),port:+$("wPort").value});
  await api("setup","PUT",{node:n,source:$("wSource").value});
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
