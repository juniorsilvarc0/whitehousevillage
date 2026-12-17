import { Eye } from "lucide-react";

import { AcoesDoToken } from "@/components/integracoes/acoes-do-token";
import { Badge } from "@/components/ui/badge";
import { formatarInstante } from "@/lib/datas";
import { ROTULO_DO_STATUS } from "@/lib/integracoes/rotulos";
import type { StatusDoToken, TokenDeAPI } from "@/lib/integracoes/tipos";
import { cn } from "@/lib/utils";

/**
 * A lista de tokens, na ordem em que a API devolveu. Cada linha mostra o
 * **prefixo** (`whv_a1B2c3D4`), nunca o token: a API não tem o texto para
 * devolver, e o prefixo basta para reconhecer qual está no computador de quem.
 *
 * O status vem pronto da API (`active|expired|revoked`) — o painel não compara
 * `expires_at` com o relógio.
 */
export function ListaDeTokens({
  tokens,
  podeEditar,
  podeRevogar,
}: {
  tokens: readonly TokenDeAPI[];
  podeEditar: boolean;
  podeRevogar: boolean;
}) {
  return (
    <ul className="flex flex-col gap-2" aria-label="Tokens de API">
      {tokens.map((t) => (
        <li key={t.id}>
          <LinhaDoToken token={t} podeEditar={podeEditar} podeRevogar={podeRevogar} />
        </li>
      ))}
    </ul>
  );
}

function LinhaDoToken({ token: t, podeEditar, podeRevogar }: { token: TokenDeAPI; podeEditar: boolean; podeRevogar: boolean }) {
  const encerrado = t.status !== "active";
  return (
    <article
      aria-label={t.name}
      className={cn(
        "flex flex-wrap items-start gap-3 rounded-xl border border-border/60 bg-card/70 px-4 py-3 sm:flex-nowrap sm:items-center",
        encerrado && "opacity-85",
      )}
    >
      <div className="min-w-0 flex-1">
        <div className="flex flex-wrap items-center gap-2">
          <p className="text-sm font-medium leading-snug">{t.name}</p>
          <SeloDoStatus status={t.status} />
          {t.read_only ? (
            <Badge variant="outline">
              <Eye aria-hidden="true" />
              Só leitura
            </Badge>
          ) : null}
        </div>
        <p className="mt-1 text-xs text-muted-foreground">
          <span className="font-mono text-foreground">{t.prefix}…</span> · age como{" "}
          <span className="text-foreground">{t.user_name ?? "usuário removido"}</span>
        </p>
        <dl className="mt-1 flex flex-wrap gap-x-4 gap-y-0.5 text-xs text-muted-foreground">
          <div className="flex gap-1">
            <dt>Último uso:</dt>
            <dd>{t.last_used_at ? formatarInstante(t.last_used_at) : "nunca"}</dd>
          </div>
          <div className="flex gap-1">
            <dt>{t.status === "expired" ? "Venceu em:" : "Validade:"}</dt>
            <dd>{t.expires_at ? formatarInstante(t.expires_at) : "não vence"}</dd>
          </div>
          {t.revoked_at ? (
            <div className="flex gap-1">
              <dt>Revogado em:</dt>
              <dd>{formatarInstante(t.revoked_at)}</dd>
            </div>
          ) : (
            <div className="flex gap-1">
              <dt>Emitido em:</dt>
              <dd>{formatarInstante(t.created_at)}</dd>
            </div>
          )}
        </dl>
      </div>
      <AcoesDoToken token={t} podeEditar={podeEditar} podeRevogar={podeRevogar} />
    </article>
  );
}

export function SeloDoStatus({ status }: { status: StatusDoToken }) {
  const variante = status === "active" ? "accent" : status === "revoked" ? "destructive" : "outline";
  return <Badge variant={variante}>{ROTULO_DO_STATUS[status]}</Badge>;
}
