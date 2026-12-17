-- Fase 5: tokens de API (docs/db.md §13, spec §14 "Tokens de API").
--
-- É a credencial que um agente externo — o Claude Code de quem opera o gestor,
-- via servidor MCP em `/api/v1/mcp`, ou qualquer script — apresenta no lugar do
-- login com senha. §13 projetava:
--
--     api_tokens(id, name, prefix, token_hash UNIQUE, scopes text[],
--                expires_at, last_used_at, revoked_at, created_by)
--
-- e o desenho de 17/12/2026 muda duas coisas, ambas pela regra 8 (RBAC é dado):
--
--   * o token AGE COMO UM USUÁRIO (`user_id`). Não carrega matriz própria: a
--     permissão é a do perfil desse usuário, relida do banco a cada requisição,
--     como no login. Desativar o usuário ou mudar o perfil dele vale para o
--     token na requisição seguinte. Uma segunda matriz só para tokens seria
--     uma segunda fonte de verdade sobre "quem pode o quê".
--   * `scopes text[]` vira `read_only boolean`. O único recorte que o token faz
--     sobre a matriz do usuário é "só leitura"; escopo livre em texto seria
--     um vocabulário paralelo ao de `role_permissions` sem ninguém para validá-lo.
--
-- O QUE O BANCO GARANTE
--
--   * o texto puro NUNCA é gravado: só `sha256` (32 bytes) e o prefixo de
--     exibição. Vazou o banco, não vazou credencial;
--   * um hash, um token (UNIQUE) — é o índice da autenticação;
--   * revogação é soft (`revoked_at`), para a trilha dizer quem usou o quê
--     depois de revogado; o token revogado não autentica (filtro na consulta
--     da API, coberto pelo índice parcial).

CREATE TABLE api_tokens (
    id           uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    property_id  uuid        NOT NULL REFERENCES properties(id) ON DELETE RESTRICT,
    user_id      uuid        NOT NULL REFERENCES users(id)      ON DELETE RESTRICT,
    name         text        NOT NULL CHECK (char_length(btrim(name)) BETWEEN 1 AND 80),
    prefix       text        NOT NULL CHECK (prefix ~ '^whv_[A-Za-z0-9_-]{6,12}$'),
    token_hash   bytea       NOT NULL UNIQUE CHECK (octet_length(token_hash) = 32),
    read_only    boolean     NOT NULL DEFAULT false,
    expires_at   timestamptz,
    last_used_at timestamptz,
    revoked_at   timestamptz,
    created_by   uuid        NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    CHECK (expires_at IS NULL OR expires_at > created_at)
);

CREATE INDEX api_tokens_property_idx ON api_tokens (property_id, created_at DESC);
CREATE INDEX api_tokens_user_idx     ON api_tokens (user_id);
-- A autenticação procura por hash entre os ativos; o UNIQUE já cobre a busca,
-- este parcial só existe para a listagem "ativos" da tela não varrer revogados.
CREATE INDEX api_tokens_ativos_idx   ON api_tokens (property_id) WHERE revoked_at IS NULL;

COMMENT ON TABLE  api_tokens            IS 'Credenciais de API (whv_…). Agem como user_id, com a matriz do perfil dele; só o sha256 é gravado.';
COMMENT ON COLUMN api_tokens.token_hash IS 'sha256 do texto puro. O texto puro é exibido uma única vez, na criação.';
COMMENT ON COLUMN api_tokens.read_only  IS 'Recorta a matriz do usuário às células de ação ver.';
