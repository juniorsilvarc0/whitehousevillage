import type { StatusDoToken } from "@/lib/integracoes/tipos";

/** `Record`, não `switch`: valor novo no enum do contrato vira erro de
 *  compilação aqui, em vez de um selo vazio. */
export const ROTULO_DO_STATUS: Record<StatusDoToken, string> = {
  active: "Ativo",
  expired: "Vencido",
  revoked: "Revogado",
};
