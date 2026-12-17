import { z } from "zod";

import { textoObrigatorio } from "@/lib/acoes/campos";
import { ehDataISO } from "@/lib/datas";
import { instanteDaCasa, paredeDaCasa } from "@/lib/fuso";
import type { TokenCriarEntrada, TokenDeAPI, TokenEdicaoEntrada } from "@/lib/integracoes/tipos";

/**
 * Formulários dos tokens de API — espelho do corpo do `POST` e de
 * `TokenDeAPIEdicao`.
 *
 * Tudo é `string`/`boolean` no formulário (o `<input>` fala string) e a
 * conversão acontece num lugar só, nas funções `…Para…` daqui de baixo, na
 * fronteira com o DTO. O schema roda no navegador e de novo dentro da action
 * (Server Action é endpoint público).
 *
 * **A validade só é conferida na forma.** "Precisa estar no futuro" é regra da
 * API (`422` em `details.expires_at`, que cai no campo); copiar aqui criaria
 * uma segunda verdade num relógio diferente.
 *
 * A validade é escolhida como **dia** e vai como o último minuto desse dia no
 * relógio da casa (`23:59`, `America/Fortaleza`): "vale até 31/12" quer dizer
 * o dia 31 inteiro. A conversão de parede para instante é a de `lib/fuso.ts`,
 * o único lugar do painel que faz isso.
 */

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

/** O último minuto do dia, na casa. */
export const HORA_DO_VENCIMENTO = "23:59";

const nome = textoObrigatorio(1, "Dê um nome ao token — “Claude Code da recepção”.").max(
  80,
  "Nome com no máximo 80 caracteres.",
);

const validade = z.string().refine((v) => v.trim() === "" || ehDataISO(v.trim()), "Escolha uma data válida, ou deixe vazio.");

// ── Emitir ──────────────────────────────────────────────────────────────────

export const EmissaoFormulario = z.object({
  name: nome,
  /** `""` = o próprio usuário (o campo não vai no corpo). */
  user_id: z.string().refine((v) => v === "" || UUID.test(v), "Escolha a pessoa de novo."),
  read_only: z.boolean(),
  /** `YYYY-MM-DD` ou `""` (não vence). */
  expires_on: validade,
});

export type EmissaoFormulario = z.infer<typeof EmissaoFormulario>;

export function emissaoVazia(parcial: Partial<EmissaoFormulario> = {}): EmissaoFormulario {
  return { name: "", user_id: "", read_only: false, expires_on: "", ...parcial };
}

/** `YYYY-MM-DD` → o instante do fim desse dia na casa. */
export function vencimentoDoDia(dia: string): string {
  return instanteDaCasa(dia.trim(), HORA_DO_VENCIMENTO);
}

/**
 * O formulário vira o corpo de `POST /integrations/api-tokens`.
 *
 * Só `name` vai sempre. `user_id` vazio **não vai** (ausente = quem emite; `""`
 * seria `422`), `expires_at` vazio **não vai** (ausente = não vence — e `""`
 * seria `422`, `null` seria ruído), e `read_only` só vai quando marcado (o
 * padrão do contrato é `false`).
 */
export function emissaoParaCriar(v: EmissaoFormulario): TokenCriarEntrada {
  const corpo: TokenCriarEntrada = { name: v.name.trim() };
  if (v.user_id) corpo.user_id = v.user_id;
  if (v.read_only) corpo.read_only = true;
  if (v.expires_on.trim()) corpo.expires_at = vencimentoDoDia(v.expires_on);
  return corpo;
}

// ── Editar (PATCH) ──────────────────────────────────────────────────────────

export const EdicaoFormulario = z.object({
  name: nome,
  read_only: z.boolean(),
  expires_on: validade,
});

export type EdicaoFormulario = z.infer<typeof EdicaoFormulario>;

/** O dia da validade, no relógio da casa — `""` quando não vence. */
export function diaDaValidade(expiresAt: string | null | undefined): string {
  if (!expiresAt) return "";
  return paredeDaCasa(expiresAt)?.data ?? "";
}

export function valoresDaEdicao(token: Pick<TokenDeAPI, "name" | "read_only" | "expires_at">): EdicaoFormulario {
  return { name: token.name, read_only: token.read_only, expires_on: diaDaValidade(token.expires_at) };
}

/**
 * Corpo do `PATCH`. Nome e "só leitura" vão sempre (o mesmo valor não muda
 * nada). A validade **só vai se o dia mudou**: o instante gravado pode não ser
 * 23:59 (quem emitiu pela API escolhe a hora), e reenviar o mesmo dia
 * reescreveria a hora sem ninguém ter pedido. Vazio onde havia data é
 * `expires_at: null` — tira a validade.
 */
export function edicaoParaAtualizar(v: EdicaoFormulario, diaOriginal: string): TokenEdicaoEntrada {
  const corpo: TokenEdicaoEntrada = { name: v.name.trim(), read_only: v.read_only };
  const dia = v.expires_on.trim();
  if (dia !== diaOriginal.trim()) corpo.expires_at = dia ? vencimentoDoDia(dia) : null;
  return corpo;
}
