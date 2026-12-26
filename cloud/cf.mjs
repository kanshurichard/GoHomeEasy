function storage(kv) {
  const prefix = "ghe2:";
  return {
    async put(key, value) {
      if (value === null) {
        await kv.put(prefix+"migrated","true");
        await kv.delete(prefix+key);
      } else await kv.put(prefix+key,JSON.stringify(value));
    },
    async get() {
      const result = {};
      let cursor;
      do {
        const page = await kv.list({prefix, cursor});
        await Promise.all(page.keys.map(async ({name}) => {
          const text = await kv.get(name);
          if (text !== null) result[name.slice(prefix.length)] = JSON.parse(text);
        }));
        cursor = page.list_complete ? undefined : page.cursor;
      } while (cursor);
      return result;
    },
    legacy: clash => kv.get(clash ? "latest_clash_subscription" : "latest_subscription")
  };
}
export default {
  async fetch(request, env) {
    const url = new URL(request.url);
    const r = await handle({method:request.method, auth:request.headers.get("Authorization"),
      query:Object.fromEntries(url.searchParams), body:async()=>{
        const reader = request.body.getReader(), decoder = new TextDecoder();
        let size = 0, text = "";
        while (true) {
          const {done,value} = await reader.read();
          if (done) return text + decoder.decode();
          size += value.length;
          if (size > 196608) { await reader.cancel(); throw Error(); }
          text += decoder.decode(value,{stream:true});
        }
      }}, env, storage(env.KV_NAMESPACE));
    return new Response(r.status === 204 ? null : r.body, {status:r.status, headers:r.headers});
  }
};
