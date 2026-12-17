import { afterEach, describe, expect, it, vi } from "vitest";

import { cabecalhosParaAApi, repassarMCP, semStream, TETO_DO_CORPO } from "./mcp-proxy";

afterEach(() => vi.unstubAllGlobals());

describe("repasse do MCP", () => {
  it("leva só a lista fechada de cabeçalhos — nunca o cookie da sessão", () => {
    const h = cabecalhosParaAApi(
      new Headers({
        authorization: "Bearer whv_x",
        cookie: "whv_session=segredo",
        "content-type": "application/json",
        "x-forwarded-for": "203.0.113.9",
        host: "gestor.example.com",
      }),
    );
    expect(h.get("authorization")).toBe("Bearer whv_x");
    expect(h.get("x-forwarded-for")).toBe("203.0.113.9");
    expect(h.get("cookie")).toBeNull();
    expect(h.get("host")).toBeNull();
  });

  it("repassa o corpo para /api/v1/mcp e devolve status e JSON", async () => {
    const fetchFalso = vi.fn(async () =>
      new Response('{"jsonrpc":"2.0","id":1,"result":{}}', {
        status: 200,
        headers: { "content-type": "application/json" },
      }),
    );
    vi.stubGlobal("fetch", fetchFalso);

    const r = await repassarMCP(
      new Request("http://painel/api/v1/mcp", {
        method: "POST",
        headers: { authorization: "Bearer whv_x", cookie: "a=b" },
        body: '{"jsonrpc":"2.0","id":1,"method":"ping"}',
      }),
      "http://api:8080/api/v1",
    );

    expect(r.status).toBe(200);
    expect(await r.text()).toContain('"result"');
    const [url, init] = fetchFalso.mock.calls[0] as unknown as [string, RequestInit];
    expect(url).toBe("http://api:8080/api/v1/mcp");
    expect((init.headers as Headers).get("cookie")).toBeNull();
    expect(new TextDecoder().decode(init.body as ArrayBuffer)).toContain('"ping"');
  });

  it("notificação volta 202 sem corpo", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => new Response(null, { status: 202 })));
    const r = await repassarMCP(new Request("http://p/api/v1/mcp", { method: "POST", body: "{}" }), "http://api");
    expect(r.status).toBe(202);
    expect(await r.text()).toBe("");
  });

  it("corpo grande demais nem sai do painel", async () => {
    const fetchFalso = vi.fn();
    vi.stubGlobal("fetch", fetchFalso);
    const r = await repassarMCP(
      new Request("http://p/api/v1/mcp", { method: "POST", body: "x".repeat(TETO_DO_CORPO + 1) }),
      "http://api",
    );
    expect(r.status).toBe(413);
    expect(fetchFalso).not.toHaveBeenCalled();
  });

  it("API fora do ar vira 502, não exceção", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => Promise.reject(new Error("ECONNREFUSED"))));
    const r = await repassarMCP(new Request("http://p/api/v1/mcp", { method: "POST", body: "{}" }), "http://api");
    expect(r.status).toBe(502);
  });

  it("GET responde 405 com Allow: POST", () => {
    const r = semStream();
    expect(r.status).toBe(405);
    expect(r.headers.get("allow")).toBe("POST");
  });
});
