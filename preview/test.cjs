const {chromium}=require('playwright');
const assert=require('node:assert/strict');
(async()=>{
const b=await chromium.launch({channel:"chrome",headless:true,args:['--disable-background-networking']});
const dir=require("path").resolve(__dirname,"../dist/preview/")+"/";
try{
const p=await b.newPage({viewport:{width:1160,height:870},offline:true});
p.setDefaultTimeout(3500);
let errors=[];
p.on("pageerror",e=>{errors.push(e.message);console.log(e.message)});
p.on("console",m=>{if(m.type()==='error')console.log(m.text().slice(0,200))});
p.on('request',req=>{if(!req.url().startsWith('file:'))errors.push(req.url())});
p.on("dialog",d=>d.accept());
await p.goto(require('url').pathToFileURL(dir+'GoHomeEasy.html').href);
let shot=async(name,fullPage=true)=>{await p.waitForTimeout(180);await p.screenshot({path:dir+name+'.png',fullPage})};
let sc=async value=>{await p.selectOption('#scene',value);await p.waitForTimeout(260)};
let send=async v=>{await p.fill('#answer',v);await p.press('#answer','Enter');await p.waitForTimeout(45)};
let log=async()=>console.log((await p.innerText('#output')).slice(-132),'>>>',await p.innerText('#ask'));
await p.waitForSelector('#deviceStep');await shot('01-网页向导');
await p.click('#deviceStep button');await shot('12-家庭节点');
await p.click('#modeCLI');await log();await shot('02-命令行向导');
for(let i=0;i<7;i++){await send('');await log()}
await send('y');await log();
await p.click('#modeWeb');await p.waitForSelector('#checkNode');console.log('web state',await p.evaluate(()=>[state.nodes.length,step]));
await sc('settings');await shot('13-设备设置');
await sc('editor');await shot('14-添加节点',false);await p.click('#cancel');
await sc('multi');await shot('03-网页节点');
await p.click('#modeCLI');await log();await shot('04-命令行菜单');
await sc('nat');await log();await shot('05-命令行NAT');
await p.click('#modeWeb');await sc('nat');await p.waitForSelector('#natTitle');await shot('06-网页NAT');
await sc('qr');await p.waitForSelector('#qrCanvas');await shot('07-订阅二维码',false);await p.click('#qrClose');
await sc('ss');await shot('08-已有SS');
await p.click('#firstNode button');await p.waitForSelector('#checkNode');await p.click('#toCloud');await p.check('#wConsent');await p.click('#wDeploy');await p.waitForSelector('#verifyPhone');
await p.click('#wCopy');await p.waitForSelector('#qrCanvas');await p.click('#qrClose');await p.click('#wFinish');
await sc('busy');await shot('09-端口冲突');await p.click('#rows button:first-of-type');await p.fill('[name=bind]','10000');await p.click('#nodeForm .primary');await p.waitForSelector('#editor',{state:'hidden'});
console.log(await p.innerText('#ruleList'));await p.click('#rows .danger');await p.waitForTimeout(160);console.log(await p.innerText('#ruleList'));
await p.setViewportSize({width:390,height:844});await sc('fresh');await shot('10-手机向导');
await p.click('#modeCLI');await sc('multi');await shot('11-手机菜单');
await p.setViewportSize({width:1160,height:928});
await sc('ss');await log();assert.match(await p.innerText('#ask'),/保存这个节点/);
assert.match(await p.innerText('#output'),/10000 → 本机代理 8000/);
await send('y');await send('');await send('2');await send('');await send('sample');await send('y');await log();
await send('n');await log();await sc('qr');await log();assert.match(await p.innerText('#output'),/example.invalid/);
await p.click('#modeWeb');await p.waitForSelector('#qrCanvas');await p.click('#qrClose');
await sc('nat');await p.waitForSelector('#natTitle');
for(let val of ['1','2','4','5']){await p.selectOption('#natChoice',val);await p.waitForTimeout(1150);assert.match(await p.innerText('#natTitle'),new RegExp(val==='5'?'疑似假 NAT4':'NAT'+val))}
await sc('login');await p.click('#login button');await p.click('#deviceStep button');await p.waitForSelector('#firstNode');await p.click('#firstNode button');await p.waitForSelector('#checkNode');await p.click('#modeCLI');await p.waitForSelector('#answer:enabled');await log();
await p.click('#modeWeb');await p.waitForSelector('#checkNode');
await p.setViewportSize({width:350,height:790}); await sc('ss');
assert(await p.evaluate(()=>document.body.scrollWidth<=innerWidth));

assert.deepEqual(errors,[]);console.log('No external requests. OK');
}finally{await b.close()}})();
