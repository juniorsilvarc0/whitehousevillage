"use server";

import { revalidatePath } from "next/cache";
import { z } from "zod";

import { apiFetch } from "@/lib/api/client";
import { detalhesDoZod } from "@/lib/acoes/campos";
import { tentar } from "@/lib/acoes/executar";
import { exigir } from "@/lib/acoes/guarda";
import { falha, type Resultado } from "@/lib/acoes/resultado";
import {
  EdicaoFormulario,
  EmissaoFormulario,
  edicaoParaAtualizar,
  emissaoParaCriar,
} from "@/lib/integracoes/esquemas";
import type { TokenCriado, TokenDeAPI } from "@/lib/integracoes/tipos";

/**
 * Escrita dos tokens de API.
 *
 * Cada action declara o par recurso × ação que o `x-rbac` da rota pede — a
 * guarda aqui é cortesia, a API recusa de novo e é ela que vale. Emitir para
 * outra pessoa passa por uma trava a mais, que só a API sabe aplicar (ter tudo
 * o que a pessoa tem): o `403` volta com `details.missing` para a tela dizer o
 * que falta.
 *
 * **O segredo atravessa uma vez.** `emitirToken` devolve o `TokenCriado` ao
 * componente que pediu e mais nada: não grava em cookie, não põe em URL, não
 * marca `tags` de cache. A revalidação refaz a lista, que não tem o texto.
 */

const MODULO = "/(app)/app/integracoes";

function revalidar(): void {
  revalidatePath(MODULO, "layout");
}

const Id = z.string().uuid();
const Dia = z.string().max(10);

function idInvalido(): ReturnType<typeof falha> {
  return falha("VALIDATION_ERROR", "Identificador inválido.");
}

/** `POST /integrations/api-tokens` — o `201` traz `token` e `mcp` uma única vez. */
export async function emitirToken(valores: EmissaoFormulario): Promise<Resultado<TokenCriado>> {
  const recusa = await exigir("integrations", "criar");
  if (recusa) return recusa;

  const analise = EmissaoFormulario.safeParse(valores);
  if (!analise.success) {
    return falha("VALIDATION_ERROR", "Confira os dados do token.", detalhesDoZod(analise.error));
  }

  const resultado = await tentar(() =>
    apiFetch<TokenCriado>("/integrations/api-tokens", { method: "POST", body: emissaoParaCriar(analise.data) }),
  );
  if (resultado.ok) revalidar();
  return resultado;
}

/**
 * `PATCH` de nome, só leitura e validade. `diaOriginal` é o dia de validade com
 * que o formulário abriu: a validade só vai no corpo se mudou
 * (`edicaoParaAtualizar`). Token revogado é `409 INVALID_STATE_TRANSITION`.
 */
export async function salvarToken(
  id: string,
  valores: EdicaoFormulario,
  diaOriginal: string,
): Promise<Resultado<TokenDeAPI>> {
  const recusa = await exigir("integrations", "editar");
  if (recusa) return recusa;
  if (!Id.safeParse(id).success) return idInvalido();

  const analise = EdicaoFormulario.safeParse(valores);
  if (!analise.success) {
    return falha("VALIDATION_ERROR", "Confira os dados do token.", detalhesDoZod(analise.error));
  }
  const dia = Dia.safeParse(diaOriginal);

  const resultado = await tentar(() =>
    apiFetch<TokenDeAPI>(`/integrations/api-tokens/${id}`, {
      method: "PATCH",
      body: edicaoParaAtualizar(analise.data, dia.success ? dia.data : ""),
    }),
  );
  if (resultado.ok) revalidar();
  return resultado;
}

/** `DELETE` — revoga (soft, idempotente, `204`). Vale na requisição seguinte:
 *  o agente que usava o token passa a receber `401`. */
export async function revogarToken(id: string): Promise<Resultado<null>> {
  const recusa = await exigir("integrations", "excluir");
  if (recusa) return recusa;
  if (!Id.safeParse(id).success) return idInvalido();

  const resultado = await tentar(async () => {
    await apiFetch<undefined>(`/integrations/api-tokens/${id}`, { method: "DELETE" });
    return null;
  });
  if (resultado.ok) revalidar();
  return resultado;
}
