import { apiBaseUrl } from "@/lib/api/client";

/**
 * Repasse de `POST /api/v1/mcp` do painel para a API Go.
 *
 * Por que o painel, e não o proxy da VPS: a API não é publicada (o proxy que já
 * atende 80/443 na VPS manda o nome `gestor.…` inteiro para este app), e o
 * Claude Code de quem opera o gestor precisa de UM endereço público para o
 * servidor MCP. Repassar aqui faz o mesmo endereço funcionar com qualquer
 * proxy na frente, sem abrir a API para a internet.
 *
 * O painel não decide nada: não lê o token, não olha o JSON-RPC. Só leva o
 * corpo e uma lista FECHADA de cabeçalhos. Cookie não vai — o MCP se autentica
 * pelo `Authorization: Bearer whv_…`, e repassar a sessão do navegador de quem
 * por acaso estivesse logado transformaria o endpoint numa porta para ela.
 */

/** Cabeçalhos que atravessam. Tudo o mais fica no painel. */
const CABECALHOS_REPASSADOS = [
  "authorization",
  "content-type",
  "accept",
  "mcp-protocol-version",
  "user-agent",
  "x-request-id",
  // A API só acredita nestes quando o par direto é rede interna — e o painel
  // é. É o que leva o IP real de quem chamou ao limitador e à auditoria.
  "x-forwarded-for",
  "x-real-ip",
] as const;

/** Acima do teto da API (1 MiB) com folga; corpo maior nem sai do painel. */
export const TETO_DO_CORPO = 2 * 1024 * 1024;

/** Um pouco acima do teto por requisição da API (50 s). */
const PRAZO_MS = 60_000;

export function cabecalhosParaAApi(origem: Headers): Headers {
  const destino = new Headers();
  for (const nome of CABECALHOS_REPASSADOS) {
    const valor = origem.get(nome);
    if (valor !== null) destino.set(nome, valor);
  }
  return destino;
}

export async function repassarMCP(request: Request, base: string = apiBaseUrl()): Promise<Response> {
  const declarado = Number(request.headers.get("content-length") ?? "0");
  if (declarado > TETO_DO_CORPO) {
    return new Response(null, { status: 413 });
  }
  const corpo = await request.arrayBuffer();
  if (corpo.byteLength > TETO_DO_CORPO) {
    return new Response(null, { status: 413 });
  }

  let resposta: Response;
  try {
    resposta = await fetch(`${base}/mcp`, {
      method: "POST",
      headers: cabecalhosParaAApi(request.headers),
      body: corpo,
      cache: "no-store",
      signal: AbortSignal.timeout(PRAZO_MS),
    });
  } catch {
    return Response.json(
      { error: { code: "INTERNAL", message: "A API do gestor não respondeu." } },
      { status: 502, headers: { "Cache-Control": "no-store" } },
    );
  }

  const cabecalhos = new Headers({ "Cache-Control": "no-store" });
  const tipo = resposta.headers.get("content-type");
  if (tipo) cabecalhos.set("Content-Type", tipo);
  const id = resposta.headers.get("x-request-id");
  if (id) cabecalhos.set("X-Request-Id", id);

  // 202 (notificação) não tem corpo, e Response recusa corpo em 204/205/304.
  const semCorpo = resposta.status === 202 || resposta.status === 204;
  return new Response(semCorpo ? null : await resposta.arrayBuffer(), {
    status: resposta.status,
    headers: cabecalhos,
  });
}

/** O transporte Streamable HTTP manda responder 405 ao GET quando não há SSE. */
export function semStream(): Response {
  return new Response(null, { status: 405, headers: { Allow: "POST" } });
}
