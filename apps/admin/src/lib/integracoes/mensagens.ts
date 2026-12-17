import type { CodigoDeErro } from "@/lib/api/codigos";
import { mensagemDoErro, type Falha } from "@/lib/acoes/resultado";

/**
 * O que dizer quando um gesto com token é recusado — **pelo código**, nunca
 * pelo texto da API. Os `details` entram só onde o contrato os promete: o erro
 * por campo de `VALIDATION_ERROR`, e `field`/`missing` do `403` de quem tenta
 * emitir token para alguém com mais acesso.
 */

export const CAMINHO_DAS_INTEGRACOES = "/app/integracoes";

export type Contexto = "emissao" | "edicao" | "revogacao";

/** As células que faltam a quem emite (`details.missing`), quando vierem. */
export function acessosQueFaltam(details: Record<string, unknown>): string[] {
  const v = details?.missing;
  return Array.isArray(v) ? v.filter((x): x is string => typeof x === "string" && x !== "") : [];
}

/** O `403` é sobre a pessoa escolhida (`details.field = "user_id"`), não sobre
 *  o perfil de quem emite. */
function recusaPelaPessoa(falha: Pick<Falha, "code" | "details">): boolean {
  return falha.code === "FORBIDDEN" && falha.details?.field === "user_id";
}

export function fraseDaPessoaRecusada(details: Record<string, unknown>): string {
  const faltam = acessosQueFaltam(details);
  const base =
    "Você não pode emitir um token para esta pessoa: ela tem acessos que o seu perfil não tem, e o token agiria com todos eles.";
  return faltam.length > 0 ? `${base} Falta a você: ${faltam.join(", ")}.` : base;
}

export function mensagemDeIntegracao(falha: Pick<Falha, "code" | "details">, contexto?: Contexto): string {
  if (recusaPelaPessoa(falha)) return fraseDaPessoaRecusada(falha.details ?? {});
  switch (falha.code as CodigoDeErro) {
    case "INVALID_STATE_TRANSITION":
      return "Este token já foi revogado e não aceita mais mudanças. Para voltar a conectar, emita outro.";
    case "FORBIDDEN":
      return "Seu perfil não tem permissão para mexer em tokens de API. Se precisar, peça à gestão.";
    case "NOT_FOUND":
      return contexto === "emissao"
        ? "Esta parte do sistema pode ainda não estar no ar."
        : "Este token não foi encontrado. A lista foi atualizada.";
    default:
      return mensagemDoErro(falha.code as CodigoDeErro);
  }
}

/** A falha pede recarregar a lista: o token mudou por baixo da tela. */
export function pedeRecarga(falha: Pick<Falha, "code">): boolean {
  return falha.code === "INVALID_STATE_TRANSITION" || falha.code === "NOT_FOUND";
}

// ── Erro por campo ──────────────────────────────────────────────────────────

export type CampoDoToken = "name" | "user_id" | "read_only" | "expires_on";

export type FalhaNosCampos = {
  campos: Partial<Record<CampoDoToken, string>>;
  /** O que não coube em campo nenhum. `null` quando tudo coube. */
  geral: string | null;
};

/**
 * De `details` do contrato para o campo do formulário. `expires_at` é o campo
 * "Vale até" (`expires_on` no formulário); o `403` sobre a pessoa escolhida
 * cai embaixo do seletor, com o que falta.
 */
export function falhaNosCampos(falha: Pick<Falha, "code" | "details">, contexto: Contexto): FalhaNosCampos {
  const d = falha.details ?? {};
  const campos: FalhaNosCampos["campos"] = {};

  if (recusaPelaPessoa(falha) && contexto === "emissao") {
    campos.user_id = fraseDaPessoaRecusada(d);
    return { campos, geral: null };
  }

  if (falha.code === "VALIDATION_ERROR") {
    const PARES: [string, CampoDoToken][] = [
      ["name", "name"],
      ["user_id", "user_id"],
      ["read_only", "read_only"],
      ["expires_at", "expires_on"],
      // A revalidação da action devolve os nomes do formulário.
      ["expires_on", "expires_on"],
    ];
    for (const [chave, campo] of PARES) {
      const frase = typeof d[chave] === "string" && d[chave] !== "" ? (d[chave] as string) : null;
      if (frase && !campos[campo]) campos[campo] = frase;
    }
    // `read_only` não tem onde mostrar erro (é uma caixa) — vai para o topo.
    if (campos.read_only) {
      const geral = campos.read_only;
      delete campos.read_only;
      return { campos, geral };
    }
  }

  const coube = Object.keys(campos).length > 0;
  return { campos, geral: coube ? null : mensagemDeIntegracao(falha, contexto) };
}
