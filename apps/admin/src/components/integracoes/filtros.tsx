"use client";

import { SelecaoNaUrl } from "@/components/bens/filtro-na-url";
import { ROTULO_DO_STATUS } from "@/lib/integracoes/rotulos";
import { STATUS_DO_TOKEN, type PessoaDoToken } from "@/lib/integracoes/tipos";

/**
 * A barra de filtros da lista de tokens — na query string, com os nomes da API
 * (`status`, `user_id`). O filtro de pessoa só aparece quando há de onde listar
 * pessoas (`users:ver`).
 */
export function FiltrosDosTokens({ pessoas }: { pessoas?: readonly PessoaDoToken[] | null }) {
  return (
    <div className="flex flex-wrap items-end gap-3">
      <SelecaoNaUrl
        id="tokens-situacao"
        chave="status"
        rotulo="Situação"
        vazio="Todos"
        opcoes={STATUS_DO_TOKEN.map((s) => ({ valor: s, rotulo: ROTULO_DO_STATUS[s] }))}
        className="w-40"
      />
      {pessoas && pessoas.length > 0 ? (
        <SelecaoNaUrl
          id="tokens-pessoa"
          chave="user_id"
          rotulo="Age como"
          vazio="Qualquer pessoa"
          opcoes={pessoas.map((p) => ({ valor: p.id, rotulo: p.name }))}
          className="w-56"
        />
      ) : null}
    </div>
  );
}
