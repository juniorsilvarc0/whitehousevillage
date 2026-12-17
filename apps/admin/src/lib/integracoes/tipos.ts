/**
 * Tipos dos tokens de API — espelho da tag `Integrações` de
 * `apps/api/openapi/openapi.yaml` (schemas `TokenDeAPI`, `TokenDeAPICriado`,
 * `TokenDeAPIEdicao` e o corpo do `POST /integrations/api-tokens`).
 *
 * Escritos à mão, como os outros espelhos do painel. O recurso RBAC é
 * `integrations`, sem escopo `own`.
 *
 * O texto puro do token (`token`) e o comando pronto (`mcp.claude_command`)
 * existem **só** em `TokenCriado`, que é a resposta do `POST`: a API grava o
 * sha256 e nunca mais devolve o texto. O painel também não guarda — nem em URL,
 * nem em cache, nem em `localStorage`.
 */

export const STATUS_DO_TOKEN = ["active", "expired", "revoked"] as const;
export type StatusDoToken = (typeof STATUS_DO_TOKEN)[number];

// ── Leitura ─────────────────────────────────────────────────────────────────

export type TokenDeAPI = {
  id: string;
  name: string;
  /** Começo do token (`whv_a1B2c3D4`), para reconhecê-lo. Não autentica. */
  prefix: string;
  /** Usuário como quem o token age. */
  user_id: string;
  user_name?: string;
  read_only: boolean;
  /** `null` = não vence. */
  expires_at?: string | null;
  /** Precisão de um minuto. `null` = nunca usado. */
  last_used_at?: string | null;
  revoked_at?: string | null;
  created_by?: string;
  created_at: string;
  /** Derivado pela API — o painel não compara `expires_at` com o relógio. */
  status: StatusDoToken;
};

/** Resposta do `POST` — a única que carrega o segredo. */
export type TokenCriado = TokenDeAPI & {
  token: string;
  mcp: { url?: string; claude_command?: string };
};

// ── Escrita (corpos — `additionalProperties: false` no contrato) ────────────

/**
 * Corpo do `POST`. `user_id` ausente = quem emite; `expires_at` ausente = não
 * vence. Opcionais **não vão** quando vazios: `""` em `user_id` seria `422`.
 */
export type TokenCriarEntrada = {
  name: string;
  user_id?: string;
  read_only?: boolean;
  expires_at?: string;
};

/** `TokenDeAPIEdicao` — corpo do `PATCH`. Ausente não muda; `expires_at: null`
 *  tira a validade. */
export type TokenEdicaoEntrada = {
  name?: string;
  read_only?: boolean;
  expires_at?: string | null;
};

/** Uma pessoa no seletor "agir como" (`GET /users`). */
export type PessoaDoToken = { id: string; name: string };
