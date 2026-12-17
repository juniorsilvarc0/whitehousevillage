import type { Permissao } from "@/lib/api/types";
import { can } from "@/lib/auth/permissions";

/**
 * O que o perfil pode fazer com tokens de API — lido da matriz, sempre em
 * `integrations`. Esconder não é autorizar: cada action confere de novo e a API
 * recusa com 403.
 *
 * `escolherPessoa` é `users:ver`: sem ele não há de onde listar pessoas, e o
 * token é sempre de quem emite. Ter `users:ver` também não basta para emitir
 * para outra pessoa — a API exige ter tudo o que ela tem (`403` com
 * `details.missing`).
 */
export type PermissoesDasIntegracoes = {
  ver: boolean;
  criar: boolean;
  editar: boolean;
  excluir: boolean;
  escolherPessoa: boolean;
};

export function permissoesDasIntegracoes(matriz: Permissao[]): PermissoesDasIntegracoes {
  return {
    ver: can(matriz, "integrations", "ver"),
    criar: can(matriz, "integrations", "criar"),
    editar: can(matriz, "integrations", "editar"),
    excluir: can(matriz, "integrations", "excluir"),
    escolherPessoa: can(matriz, "users", "ver"),
  };
}
