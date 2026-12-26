// Shared implementation. Run "node cloud/build.mjs" after edits.
const utf8 = new TextEncoder();
const base64 = s => {
  const bytes = utf8.encode(s);
  let raw = "";
  for (let i = 0; i < bytes.length; i += 8192) raw += String.fromCharCode(...bytes.subarray(i, i + 8192));
  return btoa(raw);
};
const validID = s => typeof s === "string" && /^[A-Za-z0-9_-]{1,40}$/.test(s);
function host(s) {
  if (typeof s !== "string" || !s || s.length > 253) return false;
  if (!s.includes(":")) return s.split(".").every(l => /^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$/i.test(l));
  try { return /^[a-f0-9:]+$/i.test(s) && !!new URL("http://[" + s + "]").hostname; } catch { return false; }
}
function node(data) {
  const {id = "default", name = id === "default" ? "GoHomeEasy" : id,
    type = "ss", ip, method = "chacha20-ietf-poly1305", password, uuid, tls = false, sni = ""} = data;
  if (!validID(id) || typeof name !== "string" || !name.trim() || utf8.encode(name).length > 128 ||
      /[\x00-\x1f\x7f-\x9f]/.test(name) || !host(ip) || !["string", "number"].includes(typeof data.port) ||
      !/^\d{1,5}$/.test(data.port) || +data.port < 1 || +data.port > 65535 ||
      typeof tls !== "boolean" || (sni !== "" && !host(sni))) throw Error();
  const n = {id, name, type, ip, port: +data.port};
  if (["vmess", "vless"].includes(type)) {
    if (typeof uuid !== "string" || !/^[a-f0-9]{8}(-[a-f0-9]{4}){3}-[a-f0-9]{12}$/i.test(uuid)) throw Error();
    Object.assign(n, {uuid, tls});
  } else {
    if (!["ss", "hysteria2", "trojan"].includes(type) || typeof password !== "string" ||
        !password || utf8.encode(password).length > 1024 || /[\x00-\x1f\x7f-\x9f]/.test(password)) throw Error();
    n.password = password;
    if (type === "ss") {
      if (typeof method !== "string" || !/^[a-z0-9-]{1,64}$/.test(method)) throw Error();
      n.method = method;
      n.udp = data.mode !== "tcp";
    } else n.tls = true;
  }
  if (n.tls && sni) n.sni = sni;
  return n;
}
function link(n) {
  const addr = (n.ip.includes(":") ? "[" + n.ip + "]" : n.ip) + ":" + n.port;
  const tag = "#" + encodeURIComponent(n.name);
  if (n.type === "ss") {
    const auth = n.method.startsWith("2022-") ? n.method + ":" + encodeURIComponent(n.password)
      : base64(n.method + ":" + n.password).replaceAll("+", "-").replaceAll("/", "_").replace(/=+$/, "");
    return "ss://" + auth + "@" + addr + tag;
  }
  if (n.type === "vmess") return "vmess://" + base64(JSON.stringify({
    v:"2", ps:n.name, add:n.ip, port:String(n.port), id:n.uuid, aid:"0", scy:"auto", net:"tcp",
    type:"none", host:"", path:"", tls:n.tls ? "tls" : "", sni:n.sni || ""
  }));
  const q = new URLSearchParams();
  if (n.type === "vless") {
    q.set("encryption","none"); q.set("type","tcp"); q.set("security",n.tls ? "tls" : "none");
  }
  if (n.sni) q.set("sni",n.sni);
  return n.type + "://" + encodeURIComponent(n.uuid || n.password) + "@" + addr + (q.size ? "?" + q : "") + tag;
}
function clash(n) {
  const p = {name:n.name, type:n.type, server:n.ip, port:n.port};
  if (n.password) p.password = n.password;
  if (n.type === "ss") Object.assign(p,{cipher:n.method, udp:n.udp});
  if (n.uuid) Object.assign(p,{uuid:n.uuid, tls:n.tls});
  if (n.type === "vmess") Object.assign(p,{alterId:0, cipher:"auto"});
  if (n.sni) p[n.uuid ? "servername" : "sni"] = n.sni;
  return "  - " + JSON.stringify(p);
}
function response(status, body = "", type = "text/plain; charset=utf-8") {
  return {status, body, headers: {"Content-Type":type, "Cache-Control":"no-store", "X-Content-Type-Options":"nosniff"}};
}
async function handle({method, auth, query, body}, env, store) {
  const write = env.SECRET_KEY, read = env.READ_KEY || write;
  if (![read,write].every(k => typeof k === "string" && k.length && !["your_secure_api_key","your_secret_key"].includes(k)))
    return response(503, "Missing secret");
  try {
    if (method === "POST") {
      if (auth !== "Bearer " + write) return response(403);
      let slot, value;
      try {
        const text = await body();
        if (utf8.encode(text).length > 196608) return response(413);
        const data = JSON.parse(text);
        if (Array.isArray(data.nodes)) {
          slot = "router";
          value = data.nodes.map(node);
          if (value.length > 64 || new Set(value.map(n=>n.id)).size !== value.length ||
              new Set(value.map(n=>n.name)).size !== value.length) throw Error();
        } else if (data.delete === true && validID(data.id)) {
          slot = "l_" + data.id; value = null;
        } else {
          value = node(data); slot = "l_" + value.id;
        }
      } catch { return response(400, "Invalid node or JSON"); }
      await store.put(slot,value);
      return response(200, JSON.stringify({ok:true, count:Array.isArray(value) ? value.length : Number(!!value)}), "application/json");
    }
    if (method !== "GET") return response(405);
    if (auth !== "Bearer " + read && query.api_key !== read) return response(403);
    const format = query.format || DEFAULT_FORMAT;
    if (!["base64","raw","clash"].includes(format)) return response(400);
    const slots = await store.get();
    if (!slots || !Object.keys(slots).length) {
      const old = await store.legacy(format === "clash");
      if (!old) return response(204);
      return response(200, format === "base64" ? base64(old) : old);
    }
    const nodes = new Map((slots.router || []).map(n=>[n.id,n]));
    for (const [key,n] of Object.entries(slots)) if (key.startsWith("l_") && n) nodes.set(n.id,n);
    if (!nodes.size) return response(204);
    const sorted = Array.from(nodes.values()).sort((a,b)=>a.id < b.id ? -1 : 1);
    if (new Set(sorted.map(n=>n.name)).size !== sorted.length) return response(409,"Duplicate names");
    if (format === "clash") return response(200, "proxies:\n" + sorted.map(clash).join("\n") + "\n");
    const lines = sorted.map(link).join("\n");
    return response(200, format === "raw" ? lines : base64(lines));
  } catch { return response(500, "Storage error"); }
}
