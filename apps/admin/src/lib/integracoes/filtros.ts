import type { Query } from "@/lib/api/client";
import { STATUS_DO_TOKEN, type StatusDoToken } from "@/lib/integracoes/tipos";

/**
 * Os recortes da lista de tokens — **na query string**, com os nomes dos
 * parâmetros da API (`status`, `user_id`, `page`). Puro: a URL é entrada de
 * usuário, e o que a API recusaria com `422` é descartado aqui, com aviso.
 */

export type ParametrosCrus = Record<string, string | string[] | undefined>;

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

export const POR_PAGINA = 25;

export type FiltrosDosTokens = {
  status: StatusDoToken | "";
  user_id: string;
  page: number;
};

function texto(cru: ParametrosCrus, chave: string): string {
  const v = cru[chave];
  return (Array.isArray(v) ? v[0] : v)?.trim() ?? "";
}

export function lerFiltros(cru: ParametrosCrus): { filtros: FiltrosDosTokens; avisos: string[] } {
  const avisos: string[] = [];

  const statusCru = texto(cru, "status");
  const status = (STATUS_DO_TOKEN as readonly string[]).includes(statusCru) ? (statusCru as StatusDoToken) : "";
  if (statusCru && !status) avisos.push("A situação do endereço não existe e foi ignorada.");

  let user_id = texto(cru, "user_id");
  if (user_id && !UUID.test(user_id)) {
    avisos.push("O filtro de pessoa do endereço não é válido e foi ignorado.");
    user_id = "";
  }

  const n = Number.parseInt(texto(cru, "page"), 10);
  const page = Number.isFinite(n) && n > 0 ? n : 1;

  return { filtros: { status, user_id, page }, avisos };
}

export function consultaDaLista(f: FiltrosDosTokens): Query {
  return {
    status: f.status || undefined,
    user_id: f.user_id || undefined,
    page: f.page,
    per_page: POR_PAGINA,
  };
}

export function temFiltro(f: FiltrosDosTokens): boolean {
  return Boolean(f.status || f.user_id);
}
