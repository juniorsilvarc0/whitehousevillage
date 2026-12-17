import { apiList } from "@/lib/api/client";
import { tentar } from "@/lib/acoes/executar";
import type { Resultado } from "@/lib/acoes/resultado";
import type { Lista } from "@/lib/api/types";
import { todasAsPaginas } from "@/lib/agenda/paginas";
import { consultaDaLista, type FiltrosDosTokens } from "@/lib/integracoes/filtros";
import type { PessoaDoToken, TokenDeAPI } from "@/lib/integracoes/tipos";

/**
 * Leituras dos tokens de API — **servidor-only**, como todo acesso à API (o JWT
 * vive em cookie `httpOnly`). Sem `tags`: a lista é viva (último uso, status)
 * e a escrita revalida o caminho do módulo.
 */

export function listarTokens(filtros: FiltrosDosTokens): Promise<Resultado<Lista<TokenDeAPI>>> {
  return tentar(() => apiList<TokenDeAPI>("/integrations/api-tokens", { query: consultaDaLista(filtros) }));
}

/**
 * As pessoas do seletor "agir como" — `GET /users`, que pede `users:ver`. Quem
 * chama já conferiu a permissão; sem ela, o token é sempre de quem emite e o
 * seletor nem aparece.
 */
export function pessoasParaToken(): Promise<Resultado<PessoaDoToken[]>> {
  return tentar(async () => {
    const { itens } = await todasAsPaginas((page) =>
      apiList<{ id: string; name: string; active?: boolean }>("/users", {
        query: { active: true, sort: "name", page, per_page: 100 },
      }),
    );
    return itens.filter((u) => u.active !== false).map((u) => ({ id: u.id, name: u.name }));
  });
}
