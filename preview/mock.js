"use strict";
const by=id=>document.getElementById(id);
const demoHost='https://home.example.invalid/',adminDemo='demo-admin-'.padEnd(36,'0'),pw='demo-only-password',cloudFixture={url:demoHost,key:'demo-write-only-12345',read_key:'demo-read-only-12345'};
const example={type:'ss',id:'home1',name:'家里 · SS',mode:'tcp',bind:10000,target:8000,forward:'openwrt',stun:'stun.nextcloud.com:3478',method:'chacha20-ietf-poly1305',password:pw};
let state,seq=1,mode='web',scenario='fresh',lastAction='',demoJob={},natID=0;
const reserved=14000;
function seed(s){
  state={admin:adminDemo,read:'demo-read-'.padEnd(32,'0'),write:'demo-write-'.padEnd(32,'0'),box:{source:'github',manual:false},nodes:[],cloud:{key:'',url:''},setup:''};
  if(!['fresh','ss','login'].includes(s)) {
    state.nodes=[{...example,bind:s==='busy'?reserved:10000}];
    if(['multi','qr','nat','settings','editor'].includes(s))state.nodes.push(
     {...example,id:'home2',name:'备用 · 内置 SS',managed:true,bind:18001,target:28001},
     {id:'home3',name:'NAS · Lucky',mode:'lucky',type:'ss',ip:'203.0.113.8',port:32580,method:example.method,password:pw}
    );
    state.network='openwrt';state.setup='done';state.cloud={...cloudFixture};
  }
  if(s==='ss')state.network='openwrt';
  seq++;demoJob={};lastAction='';drawRules();
}
function managed(n){return n.forward==='openwrt'&&!(n.mode==='tcp'&&Number(n.bind)===reserved)}
function rules(c){return c.nodes.filter(managed).map(n=>n.mode.toUpperCase()+' '+n.bind+' → '+n.target+' · '+n.id)}
function drawRules(){
  by('ruleList').replaceChildren();
  for(const item of ['用户原有　TCP 14000 → 8400',...rules(state).map(x=>'自动　'+x)]){
    let div=document.createElement('div');div.textContent=item;by('ruleList').append(div);
  }
  by('ruleNote').textContent=lastAction||'仅模拟 OpenWrt 转发。试试修改节点端口或删除节点，观察此处变化。';
  by('inspect').textContent=(by('ruleBox').hidden?'模拟规则':'收起规则')+' · '+(rules(state).length+1);
}
function report(){
  let nodes=Object.create(null),note='',available=0;
  state.nodes.forEach((n,i)=>{
    let t=n.mode.toUpperCase(),hint='OpenWrt '+t+' WAN '+n.bind+' → 本机代理 '+n.target;
    if(n.mode==='lucky'||n.mode==='static'){
      nodes[n.id]=n.ip?n.ip+':'+n.port:'等待 Lucky';if(n.ip)available++;return;
    }
    if(n.forward==='openwrt'&&!managed(n)){
      note='未找到 wan 区域或与现有规则冲突，已保留原规则。请检查端口或选择手动管理。';
      nodes[n.id]='等待 OpenWrt 规则生效，暂不上报 · '+hint;return;
    }
    let addr='已映射 203.0.113.8:'+(31472+i*255);
    let nas=t+' 外部 '+n.bind+' → 192.168.50.20:'+n.target;
    nodes[n.id]=managed(n)?addr+' · '+hint+' · 防火墙已同步':n.forward==='upnp'?'UPnP 已确认 · '+addr+' · '+nas:n.forward==='manual'?addr+' · 请在路由器手动转发 '+nas:addr+' · 请在主路由器配置 '+t+' WAN '+n.bind+' → 本机代理 '+n.target;
    available++;
  });
  return {rev:String(seq),firewall:{available:true,note},nodes,lan_ip:'192.168.50.20',platform:'linux-arm64',singbox:state.nodes.some(n=>n.managed)?'运行中 · v1.14.11':'未启用',cloud:state.cloud.url?'已同步 '+available+' 个节点 · 14:26:08':'未配置',deployment:demoJob,web:{url:'https://192.168.50.1:8788',fingerprint:'DEMO · 仅供预览'}};
}
function natData(server){
  let i=Number(by('natChoice').value);
  let type=['','NAT1（全锥型）','NAT2（地址限制锥型）','NAT3（端口限制锥型）','NAT4（对称型）','疑似假 NAT4'][i];
  let r={type,server,local:'192.168.50.1:47927',public:'203.0.113.8:20551',other:'192.0.2.18:3479',confidence:['','高','中','中','高（当前路径）','低'][i],
  mapping:i<4?'端点独立映射':'地址和端口依赖映射',filtering:i===1?'端点独立过滤':i===2?'地址依赖过滤':'地址和端口依赖过滤（推测）',
  firewall:i===5?'检测到本机防火墙改写源端口，建议先排查本机。':'未观察到本机对本次流量改写源端口。',
  advice:i===5?'先检查本机防火墙的 SNAT、端口随机化和多 WAN 策略，固定出口后复测。请勿关闭整机防火墙。':i===4?'当前 UDP 路径无法通过本工具的固定 STUN 映射穿透。请检查路由器 SNAT 和多 WAN 策略，在上级路由或另一台设备复测以排除假 NAT4。':'可以尝试穿透，仍需用外网实际连接验证。'+(i===1?'':' 换源回包可能被路由器防火墙过滤，受限网络可能需要双向打洞。')};
  return {r,logs:['模拟 STUN · '+server,'本机 '+r.local+' → 映射 '+r.public,'过滤测试 · '+r.filtering,'映射测试 · 同一套接字直连备用 IP、备用端口，再回测主地址',r.mapping+' · '+(i<4?'多次映射一致':'不同目标的端口变化可重复'),r.firewall]};
}
function natTerminal(server){
  const {r,logs}=natData(server);logs.forEach(writeLine);
  writeLine('\n'+r.type+' · 可信度 '+r.confidence+'\n服务器 '+server+' · 备用 '+r.other+'\n本机 '+r.local+' · 映射 '+r.public+'\n'+r.mapping+' · '+r.filtering+'\n'+r.firewall+'\n'+r.advice);
}
function mockCall(method,path,raw){
  try{
    const q=JSON.parse(raw)||{},ok=x=>({text:x===undefined?'':JSON.stringify(x)});
    if(path==='status')return ok(report());
    if(path==='config')return ok(state);
    if(path==='qr')return {text:makeQR(q.link)};
    if(path==='sync'||path==='box/update')return ok();
    let c=JSON.parse(JSON.stringify(state));
    if(path==='network'){
      c.network=q.network;
      for(const n of c.nodes)if(probeMode(n.mode))n.forward=c.network==='router'?'':c.network;
    }else if(path==='setup'&&q.complete)c.setup='done';
    else if(path==='node'||path==='setup'){
      const n=q.node||q;
      if(!n.id)throw Error('请填写节点 ID');
      if(n.managed&&q.source)c.box.source=q.source;
      if(path==='setup')c.setup='started';
      let i=c.nodes.findIndex(x=>x.id===n.id);
      if(path==='setup'&&q.network)c.network=q.network;
      if(probeMode(n.mode)){
        let f=(i>=0&&probeMode(c.nodes[i].mode))?c.nodes[i].forward:c.network;
        n.forward=n.forward||(f==='router'?'':f||'');
      }
      if(i!==-1&&n.mode==='lucky'&&!n.ip&&c.nodes[i].mode==='lucky')Object.assign(n,{ip:c.nodes[i].ip,port:c.nodes[i].port});
      if(i===-1)c.nodes.push(n);else c.nodes[i]=n;
    }else if(path.startsWith('node/')&&method==='DELETE')c.nodes=c.nodes.filter(n=>n.id!==path.slice(5));
    else if(path==='box')c.box=q;
    else if(path==='provision'||path==='cloud'){
      c.cloud=path==='provision'||q.url?{...cloudFixture}:{key:'',url:''};
      demoJob=path==='provision'?{success:true,running:false,name:'demo-'+q.provider,message:'模拟部署完成，未创建资源'}:{};
    }else if(path.startsWith('rotate/'))c[path.slice(7)]='demo-rotated-'+String(seq).padEnd(25,'0');
    else throw Error('该操作未开放');
    let next=checkConfig(JSON.stringify(c));if(!next.startsWith('{'))throw Error(next);
    c=JSON.parse(next);
    let before=rules(state),after=rules(c);
    let changes=[...before.filter(x=>!after.includes(x)).map(x=>'已清理 '+x),...after.filter(x=>!before.includes(x)).map(x=>'已添加 '+x)];
    if(changes.length)lastAction=changes.join('　/　');
    state=c;seq++;drawRules();
    return path==='provision'?ok(demoJob):ok();
  }catch(e){return {error:e.message}}
}
window.fetch=async function(path,o={}){
  if(!String(path).startsWith('/api/'))throw Error('离线演示');
  if(path==='/api/nat'){
    const {r,logs}=natData(JSON.parse(o.body).server),id=++natID;
    return new Response(new ReadableStream({async start(stream){
      for(let item of [...logs.map(log=>({log})),{result:r}]){
        if(id!==natID)break;
        stream.enqueue(new TextEncoder().encode(JSON.stringify(item)+'\n'));
        await new Promise(done=>setTimeout(done,140));
      }stream.close();
    }}));
  }
  let res=mockCall(o.method,path.slice(5),o.body||'null');
  return new Response(res.error||res.text||null,{status:res.error?400:res.text?200:204,headers:{ETag:String(seq)}});
};
