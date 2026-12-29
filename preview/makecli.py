import sys
from pathlib import Path
import shutil
r=Path(sys.argv[1])
def cut(name,start,end=None):
 s=(r/(name+'.go')).read_text()
 s=s[s.index(start):]
 return s[:s.index(end)] if end else s
for f in ('go.mod','go.sum','node.go','network.go'):shutil.copy(r/f,'cli/'+f)
s='''
package main
import("fmt";"encoding/json";"errors";"syscall/js";"net/url";"strconv";"strings";"unicode";"crypto/rand";"encoding/hex";"encoding/base64";"slices";qrcode "github.com/skip2/go-qrcode")
const defaultProbe="stun.voipgate.com:3478"
const adminAddr="127.0.0.1:8788"
const publicAddr="127.0.0.1:8787"
const version="设备设置预览版"
type webInfo struct {URL string; Note string; Fingerprint string}
type firewallStatus struct{Available bool;Note string}
type providerAuth struct{Account,Token,Region,Access,Secret,Session string}
type menu struct{first,forceWizard,terminal,quit,cancel bool;path,wizardSource string; cfg Config;status serviceStatus;offline error}
func platform()string{return "linux-arm64"}
func (m *menu)say(f string,args ...any){js.Global().Call("writeLine",fmt.Sprintf(f,args...))}
var answers chan string
func (m *menu)call(method,route string,payload,out any)error{
 if m.cancel{return nil}
 b,_:=json.Marshal(payload)
 resp:=js.Global().Call("mockCall",method,route,string(b))
 if msg:=resp.Get("error");msg.Truthy(){return errors.New(msg.String())}
 if out!=nil{return json.Unmarshal([]byte(resp.Get("text").String()),out)}
 return nil
}
func (m *menu)refresh()error{
 m.cfg=Config{}; m.status=serviceStatus{}
 if e:=m.call("GET","config",nil,&m.cfg);e!=nil{return e}
 return m.call("GET","status",nil,&m.status)
}
func natCLI(server string){js.Global().Call("natTerminal",server)}
'''
s+=cut('app','type Cloud','func save(')+cut('app','func (c *Config) index','// A Lucky')
s+=cut('box','type BoxSettings','func boxConfig')+cut('http','func (n Node) forwardHint','func (a *App) status')
s+=cut('lan','func (c Config) adminAddr','// Reserve')+cut('deployment','type deploymentRequest','func (a *App) startDeployment')
s+=cut('menu','type serviceStatus','type menu struct')
s+=cut('menu','func (m *menu) line','fmt.Fprint(m.output')+'''js.Global().Call("askLine",label,secret)
 s,ok:= <-answers
 if !ok{m.cancel=true;m.quit=true;return ""}
'''+cut('menu','if !secret {\n\t\ts = strings.TrimSpace(s)','func (m *menu) call(')
s+=cut('menu','func (m *menu) change','if n.Managed && n.TLS {').replace('os.Getenv("GHE_WELCOME") == "1"','false')
s+=cut('menu','m.say("\\n即将保存','c, err := net.DialTimeout')+'''m.say("✓ %s 的本机 TCP 端口 %d 可连接", n.ID,n.Target)
}
m.say("✓ 本机订阅可读 · %d 个可用条目",len(m.cfg.Nodes))
m.say("最后请关闭手机 Wi-Fi，刷新订阅，访问家里设备的局域网地址。")
return nil
}
'''
s+=cut('menu','func (m *menu) webDetails','var cmd *exec.Cmd')+'''m.say("✓ 模拟操作完成");return nil}
'''
s+=cut('qr','func subscriptionCode','// The exact')+cut('qr','func (m *menu) showSubscription')
s+=cut('wizard','type setupRequest','// Commit')+cut('wizard','func (m *menu) credentialHelp')
s+=cut('provision','func (m *menu) provision','if _, err := exec.LookPath')+cut('provision','auth.Access = m.line','\n\t} else {\n\t\tif provider == "cf"').replace('\n\t\t\t}\n\t\t}', '\n\t\t}')+'\n}\n'+cut('provision','var job deploymentStatus','last := ""')+'m.say("%s",job.Message);return nil}\n'
s+='''
func main(){
 g:=js.Global()
 g.Set("checkConfig",js.FuncOf(func(_ js.Value, a []js.Value)any{
 var c Config
 if e:=json.Unmarshal([]byte(a[0].String()),&c);e!=nil{return "请检查字段和端口"}
 for i:=range c.Nodes{prepareNode(&c.Nodes[i])}
 if e:=c.validate();e!=nil{return e.Error()}
 b,_:=json.Marshal(c);return string(b)
 }))
 g.Set("makeQR",js.FuncOf(func(_ js.Value,a []js.Value)any{
 q,e:=subscriptionCode(a[0].String());if e!=nil{return "[]"};b,_:=json.Marshal(q.Bitmap());return string(b)
 }))
 g.Set("enterCLI",js.FuncOf(func(_ js.Value,a []js.Value)any{
 answers=make(chan string,1)
 go func(){m:=menu{terminal:true,first:true,path:"/etc/gohomeeasy/config.json"};if e:=m.loop();e!=nil{m.say("%v",e)};g.Call("cliEnd")}()
 return nil
 }))
 g.Set("inputCLI",js.FuncOf(func(_ js.Value,a []js.Value)any{if answers!=nil{if len(a)==0{close(answers);answers=nil}else{select{case answers<-a[0].String():default:}}};return nil}))
 g.Call("demoReady")
 select{}
}
'''
Path('cli/main.go').write_text(s)
