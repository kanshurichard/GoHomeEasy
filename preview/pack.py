import sys
import subprocess,base64,gzip,html,re
from pathlib import Path as P
root=P(sys.argv[1])
web=root/'web'
read=lambda f:(web/f).read_text()
g=P(subprocess.check_output(['go','env','GOROOT'],text=True).strip())
q=P(P('qrcode-path').read_text().strip())
license_path=next(p/'LICENSE' for p in (g,g.parent) if (p/'LICENSE').exists())
runtime=next(g/p/'wasm_exec.js' for p in ['lib/wasm','misc/wasm'] if (g/p/'wasm_exec.js').exists())
body=read('index.html').split('<body>')[1].split('</body>')[0]
body=re.sub(r' href="[^"]+"',' href="#"',body)
app=read('app.js').replace('const copied = navigator.clipboard?.writeText(link).then(()=>true,()=>false);','const copied = false;').replace('await navigator.clipboard.writeText(text);show("已复制，请妥善保管");','show("演示中不写入剪贴板");').replace('请手动复制下方链接。','演示二维码 · 无效订阅地址，仅供预览。').replace('clearInterval(polling);\n  polling = setInterval(()=>statusUpdate().catch(()=>show("无法连接本机服务")),5000);','clearInterval(polling);')
def script(s):
 assert '</script' not in s
 return '<script>'+s+'</script>'
text='''<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'unsafe-inline' 'wasm-unsafe-eval'; style-src 'unsafe-inline'; connect-src 'none'; form-action 'none'; base-uri 'none'">
<title>GoHomeEasy · 离线交互演示</title>
<style>'''+read('style.css')+P('extra.css').read_text()+'''</style></head><body>'''+P('shell.html').read_text().replace('id="preview"','id="preview" inert')+'<div id="realUI" inert hidden>'+body+'</div>'
text+='<script id="binary" type="application/octet-stream">'+base64.b64encode(gzip.compress(P('menu.wasm').read_bytes(),compresslevel=5)).decode()+'</script>'
for s in [runtime.read_text(),P('mock.js').read_text(),app,read('wizard.js'),P('controls.js').read_text()]:text+=script(s)
text+='<div hidden>'+html.escape('\n'.join(f.read_text() for f in [root/'LICENSE',license_path,q/'LICENSE']))+'</div></body></html>'
(root/'dist/preview/GoHomeEasy.html').write_text(text)
