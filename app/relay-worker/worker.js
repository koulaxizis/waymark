// Waymark relay as a Cloudflare Worker: the last way between an Agent and
// its Controller when they share no network (Waymark 0.1.1). It joins two
// WebSockets in a room and passes their bytes on. The bytes are the
// pairing's encrypted channel, so the relay never sees what goes through.
//
// Protocol (same as internal/relay in the app and waymark-relay):
//   GET /r/<room>?s=c   the Controller waits in its room
//   GET /r/<room>?s=a   an Agent joins the oldest waiting Controller
//   Authorization: Bearer <ACCESS_KEY>   (the Worker refuses all until it is set)
//   or, from a browser, Sec-WebSocket-Protocol: waymark, k.<ACCESS_KEY in hex>
// Binary messages go to the peer; "ping" is answered with "pong". When one
// side closes, the other is closed. Nothing is stored or logged.

const ROOM = /^\/r\/([0-9a-f]{32})$/;

export default {
  async fetch(req, env) {
    const url = new URL(req.url);
    const m = ROOM.exec(url.pathname);
    const side = url.searchParams.get("s");
    if (!m || (side !== "a" && side !== "c")) return new Response("Waymark relay\n", { status: 404 });
    if (req.headers.get("Upgrade") !== "websocket") return new Response("WebSocket only\n", { status: 426 });
    // Closed until the owner sets the ACCESS_KEY secret: a relay without a
    // key would carry anyone's traffic on the owner's account.
    if (!env.ACCESS_KEY) return new Response("set the ACCESS_KEY secret first\n", { status: 503 });
    const protos = (req.headers.get("Sec-WebSocket-Protocol") || "").split(",").map((s) => s.trim());
    const got = (req.headers.get("Authorization") || "").replace(/^Bearer /, "") || keyOf(protos);
    if (!(await same(got, env.ACCESS_KEY))) return new Response("access key needed\n", { status: 401 });
    return env.ROOMS.get(env.ROOMS.idFromName(m[1])).fetch(req);
  },
};

// keyOf reads the access key a browser sends as the subprotocol "k.<hex>",
// since a browser cannot set headers on a WebSocket.
function keyOf(protos) {
  const p = protos.find((x) => x.startsWith("k."));
  if (!p || !/^k\.([0-9a-f]{2})+$/.test(p)) return "";
  return new TextDecoder().decode(Uint8Array.from(p.slice(2).match(/../g), (h) => parseInt(h, 16)));
}

// same compares two strings in constant time, through their hashes so the
// lengths do not matter.
async function same(a, b) {
  const enc = new TextEncoder();
  const [x, y] = await Promise.all([a, b].map((s) => crypto.subtle.digest("SHA-256", enc.encode(s))));
  return crypto.subtle.timingSafeEqual(x, y);
}

// Room is one Controller's room. Sockets hibernate while quiet, so a
// Controller waiting all day costs nothing.
export class Room {
  constructor(state) {
    this.state = state;
    state.setWebSocketAutoResponse(new WebSocketRequestResponsePair("ping", "pong"));
  }

  async fetch(req) {
    const side = new URL(req.url).searchParams.get("s");
    const [client, server] = Object.values(new WebSocketPair());
    // A browser asked for the "waymark" subprotocol and must get it back.
    const browser = (req.headers.get("Sec-WebSocket-Protocol") || "").split(",").some((s) => s.trim() === "waymark");
    const ok = () => new Response(null, { status: 101, webSocket: client, headers: browser ? { "Sec-WebSocket-Protocol": "waymark" } : {} });
    if (side === "c") {
      this.state.acceptWebSocket(server, ["c"]);
      server.serializeAttachment({ id: crypto.randomUUID(), peer: null, t: Date.now() });
      return ok();
    }
    const waiting = this.state
      .getWebSockets("c")
      .filter((ws) => !ws.deserializeAttachment()?.peer)
      .sort((x, y) => x.deserializeAttachment().t - y.deserializeAttachment().t);
    if (!waiting.length) {
      server.accept();
      server.close(1013, "no controller");
      return ok();
    }
    const c = waiting[0];
    const ca = c.deserializeAttachment();
    const id = crypto.randomUUID();
    this.state.acceptWebSocket(server, ["a"]);
    server.serializeAttachment({ id, peer: ca.id, t: Date.now() });
    ca.peer = id;
    c.serializeAttachment(ca);
    return ok();
  }

  peerOf(ws) {
    const peer = ws.deserializeAttachment()?.peer;
    if (!peer) return null;
    return this.state.getWebSockets().find((w) => w.deserializeAttachment()?.id === peer) || null;
  }

  async webSocketMessage(ws, msg) {
    if (typeof msg === "string") return; // only "ping", answered above
    const p = this.peerOf(ws);
    if (!p) return; // a Controller still waiting: nothing to pass on yet
    try {
      p.send(msg);
    } catch {
      this.end(ws);
    }
  }

  async webSocketClose(ws) {
    this.end(ws);
  }

  async webSocketError(ws) {
    this.end(ws);
  }

  end(ws) {
    const p = this.peerOf(ws);
    for (const w of [ws, p]) {
      if (!w) continue;
      try {
        w.close(1000, "closed");
      } catch {}
    }
  }
}
