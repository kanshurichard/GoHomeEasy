import test from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";

// Exercise the generated, copy/paste-ready scripts with in-memory cloud adapters.
async function service(platform,format) {
  const path = new URL("../GoHomeEasy_"+platform+"_"+format+".js",import.meta.url);
  let src = readFileSync(path,"utf8");
  const env = {SECRET_KEY:"write-key",READ_KEY:"read-key"};
  const kv = new Map([["latest_subscription","ss://old"],["latest_clash_subscription","proxies: []"]]);
  env.KV_NAMESPACE = {
    put:(key,val)=>kv.set(key,val), get:key=>kv.get(key)??null,delete:key=>kv.delete(key),
    list:({prefix})=>({keys:[...kv.keys()].filter(k=>k.startsWith(prefix)).map(name=>({name})),list_complete:true})
  };
  if (platform === "AWS") {
    src = src.replace(/^import .*$/gm,"").replace("process.env.TABLE_NAME","undefined").replace("process.env,storage","env,storage");
    src += "\nexport const env = {SECRET_KEY:'write-key',READ_KEY:'read-key'};";
    src = `
      class DynamoDBClient {}
      class GetCommand {constructor(params){this.params=params}}
      class UpdateCommand extends GetCommand {}
      const table = {latest_subscription:{data:"ss://old"},latest_clash_subscription:{config:"proxies: []"}};
      const DynamoDBDocumentClient = {from(){return {send(cmd){
        const p=cmd.params;
        if (!(cmd instanceof UpdateCommand)) return {Item:table[p.Key.id]};
        const item = table[p.Key.id] ??= p.Key;
        const key=p.ExpressionAttributeNames["#slot"];
        if (p.UpdateExpression.includes("REMOVE")) delete item[key];
        else item[key]=p.ExpressionAttributeValues[":v"];
      }}}};
    ` + src;
  }
  const mod=await import("data:text/javascript;base64,"+Buffer.from(src).toString("base64")+"#"+Math.random());
  return async (data,format,key)=>{
    const method=data===undefined?"GET":"POST";
    const query={api_key:key??"read-key"};
    if(format)query.format=format;
    const headers={Authorization:"Bearer "+(key??(data?"write-key":""))};
    const body=typeof data==="string"?data:JSON.stringify(data);
    if(platform==="AWS"){
      const res=await mod.handler({requestContext:{http:{method}},headers,queryStringParameters:query,
        body:Buffer.from(body||"").toString("base64"),isBase64Encoded:true});
      return [res.statusCode,res.body];
    }
    const res=await mod.default.fetch(new Request("https://test.invalid/?"+new URLSearchParams(query),{method,headers,body}),env);
    return [res.status,await res.text()];
  };
}
for (const platform of ["CF","AWS"]) for(const format of ["SS","Clash"]) {
  test(platform+" "+format,async()=>{
    const call=await service(platform,format);
    assert.equal((await call())[1],format==="SS"?btoa("ss://old"):"proxies: []");
    assert.equal((await call(undefined,"raw","write-key"))[0],403);
    const legacy={ip:"203.0.113.7",port:"8000",method:"aes-256-gcm",password:'测试 "#@/?'};
    assert.equal((await call(legacy,null,"read-key"))[0],403);
    assert.equal((await call("bad json"))[0],400);
    assert.equal((await call({...legacy,port:"0"}))[0],400);
    assert.equal((await call({...legacy,ip:"a\n  malicious: true"}))[0],400);
    assert.equal((await call(legacy))[0],200);
    const uuid="e4db26e5-9249-4cde-88c9-f3b5516c5a19";
    const nodes=["trojan","vless","vmess","hysteria2"].map(type=>({...legacy,type,id:type,name:"家庭 "+type,uuid,tls:true,sni:"home.example.org",ip:"2001:db8::1"}));
    assert.equal(JSON.parse((await call({nodes}))[1]).count,4);
    await call({...legacy,port:9999});
    const raw=(await call(undefined,"raw"))[1];
    assert.equal(raw.split("\n").length,5);
    assert.match(raw,/@203.0.113.7:9999#GoHomeEasy/);
    assert.match(raw,/\[2001:db8::1\]:8000/);
    assert.equal(Buffer.from((await call(undefined,"base64"))[1],"base64").toString(),raw);
    const yaml=(await call(undefined,"clash"))[1];
    assert.equal(yaml.trim().split("\n").length,6);
    assert.equal(JSON.parse(yaml.split("\n")[1].slice(4)).password,legacy.password);
    assert.equal((await call())[1],format==="Clash"?yaml:btoa(raw));
    await call({nodes:[]});
    assert.equal((await call(undefined,"raw"))[1].split("\n").length,1);
    await call({id:"default",delete:true});
    assert.deepEqual(await call(),[204,""]);
  });
}
