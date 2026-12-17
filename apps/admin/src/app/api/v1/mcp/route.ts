import { repassarMCP, semStream } from "@/lib/integracoes/mcp-proxy";

/**
 * `POST /api/v1/mcp` — o servidor MCP do gestor, no endereço público do painel.
 *
 * Casca de propósito: o repasse mora em `@/lib/integracoes/mcp-proxy`. O path
 * é o MESMO da API (`/api/v1/mcp`) para o comando que a tela de Integrações
 * mostra valer igual em dev (API direta) e em produção (via painel).
 */
export const dynamic = "force-dynamic";
export const runtime = "nodejs";
export const fetchCache = "force-no-store";

export function POST(request: Request): Promise<Response> {
  return repassarMCP(request);
}

export function GET(): Response {
  return semStream();
}
