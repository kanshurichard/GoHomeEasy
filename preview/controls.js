let waiting=false,hiddenEntry=false,queue=[],labelText='',batch=[],cliActive=false;
function writeLine(text){
  const out=by('output');
  let qr=text.startsWith('\x1b[');
  for(const s of text.replace(/\x1b\[[0-9;]*m/g,'').split('\n')){
    const match=s.match(/^  ([0-9])  /);
    const d=el('div',s,qr?'qr':match?'choice':/^[✓━]|^GoHomeEasy|^\d\/4|^NAT[123]|^  服务运行|^  GoHome/.test(s)?'mint':/^!|^NAT4|^疑似|^  防火墙/.test(s)?'warm':s.includes(' › ')?'sub':'');
    if(match)batch.push([d,match[1]]);
    out.append(d);
  }
  out.scrollTop=out.scrollHeight;
}
function quickKey(title,val){
  const btn=el('button',title);
  btn.type='button';btn.onclick=()=>answerNow(val);by('keys').append(btn);
}
function askLine(label,secret){
  if(mode!=='cli')return;
  waiting=true;hiddenEntry=secret;labelText=label;
  by('ask').textContent=label+' ›';
  by('keys').replaceChildren();
  const field=by('answer');field.disabled=false;field.value='';field.type=secret?'password':'text';field.placeholder=secret?'用示例值，勿填真实密钥':'';
  by('send').disabled=false;
  if(label.startsWith('请选择')){
    for(let [d,num] of batch){
      d.onclick=()=>{if(waiting&&labelText.startsWith('请选择')&&d.dataset.prompt===String(promptCount))answerNow(num)};
      d.dataset.prompt=String(promptCount);quickKey(num,num);
    }
  }else if(label.endsWith('(y/N)')){quickKey('y · 确认','y');quickKey('n · 取消','n')}
  else if(secret)quickKey('使用示例值',label.includes('UUID')?'847161c6-0898-462d-a04f-341cc76de714':pw);
  else if(label.includes('HTTPS'))quickKey('使用示例地址',demoHost);
  else if(label.includes('Account ID'))quickKey('使用示例账号','1'.repeat(32));
  if(!label.startsWith('按回车'))quickKey('/q','/q');
  batch=[];
  if(queue.length){let next=queue.shift(),pid=promptCount;setTimeout(()=>{if(pid===promptCount&&mode==='cli')answerNow(next)},15)}
  else if(innerWidth>680)field.focus({preventScroll:true});
  by('output').scrollTop=by('output').scrollHeight;
}
let promptCount=0;
function answerNow(v){
  if(!waiting)return;
  waiting=false;promptCount++;
  writeLine(labelText+' › '+(hiddenEntry&&v?'••••••••':v));
  by('answer').value='';by('answer').disabled=true;by('send').disabled=true;
  inputCLI(v);
}
function cliEnd(){
  cliActive=false;waiting=false;by('ask').textContent='已退出';by('keys').replaceChildren();
  by('answer').disabled=by('send').disabled=true;
  let b=el('button','重新进入菜单');b.onclick=()=>openTerminal(false);by('keys').append(b);
}
function stopTerm(){promptCount++;queue=[];if(cliActive)inputCLI();cliActive=false;waiting=false}
function openTerminal(auto){
  stopTerm();batch=[];by('output').replaceChildren();
  writeLine('root@OpenWrt:~# gohomeeasy');
  if(auto)queue=({settings:['3','1'],editor:['2','1'],ss:['2','','2','','','','','10000','','',pw],nat:['6','2',''],qr:['5','1','','','y'],busy:['6','3'],login:['8','1','y']})[scenario]||[];
  cliActive=true;enterCLI();
}
by('cmdLine').onsubmit=e=>{e.preventDefault();answerNow(by('answer').value)};
by('restart').onclick=()=>openTerminal(false);
by('inspect').onclick=()=>{by('ruleBox').hidden=!by('ruleBox').hidden;drawRules()};
function sampleSecrets(){
  const vals={wAccess:'EXAMPLE',wSecret:pw,wSession:'example-session',wAccount:'f'.repeat(32),wToken:pw,wURL:demoHost,wRead:cloudFixture.read_key,wWrite:cloudFixture.key,wPassword:pw,wReadOnce:cloudFixture.read_key};
  for(let [k,v] of Object.entries(vals))if(!by(k).value)by(k).value=v;
}
function tip(){
  by('tip').textContent='仅在本页模拟，勿填真实密钥。'+(scenario==='busy'?'将冲突的 14000 改成 10000 试试。':scenario==='ss'?'已有 SS 监听 8000，打洞用 10000。':scenario==='nat'?'在顶部切换 NAT 结果。':scenario==='qr'?'二维码使用无效的示例地址。':mode==='cli'?'可以点击选项或输入编号。':'切换界面可保留已保存的节点。');
}
function navTo(name){document.querySelector('[data-page="'+name+'"]').click()}
async function openSim(which,reset=false){
  mode=which;natID++;clearInterval(polling);stopTerm();by('toast').hidden=true;
  for(const d of document.querySelectorAll('dialog[open]'))d.close();
  if(reset){
    scenario=by('scene').value;seed(scenario);
    by('ruleBox').hidden=!['busy','ss'].includes(scenario);drawRules();
    for(let f of document.querySelectorAll('#realUI form'))f.reset();
    by('verdict').hidden=by('facts').hidden=true;by('logs').textContent='点击开始检测，通常需要几秒钟。';by('firewall').textContent='';
  }
  by('modeWeb').setAttribute('aria-pressed',String(mode==='web'));
  by('modeCLI').setAttribute('aria-pressed',String(mode==='cli'));
  by('realUI').hidden=mode!=='web';by('consoleUI').hidden=mode!=='cli';tip();scrollTo(0,0);
  if(mode==='cli'){openTerminal(reset||['nat','qr','busy','login'].includes(scenario)&&state.nodes.length>0||scenario==='ss'&&!state.nodes.length);return}
  admin=adminDemo;by('token').value=adminDemo;by('login').hidden=!(reset&&scenario==='login');
  by('dashboard').hidden=by('logout').hidden=!by('login').hidden;by('wizard').hidden=true;
  navTo('nodes');
  if(!by('login').hidden)return;
  await refresh();
  if(config.setup==='started'||(!config.setup&&!config.nodes.length)){
    startWizard();
    if(scenario==='ss'){
      by('wManaged').value='no';by('wManaged').onchange();by('wBind').value='10000';sampleSecrets();updateNodeForm();
    }
  }else if(scenario==='settings'){navTo('box')}
  else if(scenario==='editor'&&reset){by('add').click()}
  else if(scenario==='nat'){navTo('nat');by('testNAT').click()}
  else if(scenario==='qr'){navTo('access');document.querySelector('[data-format="clash"]').click()}
}
by('scene').onchange=()=>openSim(mode,true);
by('natChoice').onchange=()=>{
  if(mode==='web'&&!by('nat').hidden&&!by('dashboard').hidden){
    if(!by('testNAT').disabled)by('testNAT').click();
    else setTimeout(()=>{if(!by('nat').hidden)by('testNAT').click()},1100)
  }else if(mode==='cli'&&scenario==='nat')openTerminal(true);
};
by('resetSim').onclick=()=>openSim(mode,true);
by('modeCLI').onclick=()=>openSim('cli',false);
by('modeWeb').onclick=()=>openSim('web',false);
by('logout').onclick=()=>{by('login').hidden=false;by('dashboard').hidden=by('wizard').hidden=by('logout').hidden=true;by('token').value=adminDemo;clearInterval(polling)};
document.addEventListener('click',e=>{if(e.target.closest('a')){e.preventDefault();show('离线演示不会打开外部网站或下载文件。')}});
by('wManaged').addEventListener('change',sampleSecrets);
by('provider').addEventListener('change',sampleSecrets);
by('toCloud').addEventListener('click',sampleSecrets);
function demoReady(){
  if(['settings','editor','multi'].includes(location.hash.slice(1)))by('scene').value=location.hash.slice(1);
  by('preview').inert=false;by('realUI').inert=false;openSim('web',true);
}
(async()=>{
  try{
    const go=new Go();
    const buf=Uint8Array.from(atob(by('binary').textContent.trim()),x=>x.charCodeAt(0));
    const bytes=await new Response(new Blob([buf]).stream().pipeThrough(new DecompressionStream('gzip'))).arrayBuffer();
    const {instance}=await WebAssembly.instantiate(bytes,go.importObject);
    await go.run(instance);
  }catch(e){by('tip').textContent='请用新版 Chrome、Edge 或 Safari 打开本地 HTML。'+e.message;console.error(e)}
})();
