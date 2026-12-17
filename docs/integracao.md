# Integrações

## 1. WhatsApp — uazapi

Provedor principal de atendimento. A API usa header **`token`** (não `Bearer`).

### Fluxo

```
Hóspede ──► WhatsApp ──► uazapi ──► POST /api/v1/chat/webhook/uazapi
                                      ├─ upsert do contato (por telefone E.164)
                                      ├─ upsert da conversa (por chatid)
                                      ├─ grava a mensagem
                                      ├─ cria lead se for primeiro contato
                                      └─ se conversation.status = 'bot' → repassa envelope cru ao relay do agente

Gestão ──► POST /chat/conversations/{id}/send ──► uazapi /send/text|/send/media ──► WhatsApp
                                                    └─ grava a mensagem SÓ depois do 200
```

### Armadilhas que já custaram caro (documentadas, não deduzidas)

| Armadilha | Regra |
|---|---|
| Conversa chaveada pelo número do remetente | **Chavear por `chatid`.** Em mensagens próprias (`fromMe`) o remetente é o dono da instância — chavear por ele cria uma conversa do dono consigo mesmo |
| Mídia "vazia" na mensagem | O `content` inicial traz URL `.enc` inútil. O arquivo chega depois, em evento de download — re-hospedar em storage próprio, com guarda contra SSRF na URL |
| Tick regredindo | `pending < sent < delivered < read`. Webhook fora de ordem **nunca** rebaixa o status (guarda monótona no repositório) |
| Mensagem editada | Gera `messageid` novo — atualizar o `external_id`, senão os ticks congelam e o eco duplica |
| Gravar antes de enviar | Gravar só após o `200` da uazapi. Senão o painel afirma ter enviado o que não saiu |
| Webhook de saída duplicado | Registrar **um** webhook de instância. Dois causam envio dobrado |
| Grupos | `@g.us` é ignorado nesta fase |

Deduplicação por `UNIQUE(conversation_id, external_id)` — o eco da própria mensagem não vira linha nova.
Fila de saída com throttle por instância e backoff; reconexão re-registra o webhook mantendo o id de integração estável (reconectar não pode duplicar conversas).

### Configuração
`UAZAPI_BASE_URL`, `UAZAPI_TOKEN`, `UAZAPI_WEBHOOK_SECRET` — o segredo entra na URL do webhook (`?s=...`), porque a uazapi não envia header customizado.

---

## 2. Canais / OTA

### O estado real do acesso

| Canal | Programa | Situação |
|---|---|---|
| **Airbnb** | Software Partner API | **Fechado.** Exige NDA mútuo, aceite dos Termos da API, termos específicos do parceiro, aprovação em avaliação de segurança e implementação dos recursos obrigatórios em até 6 meses do lançamento. Proibido uso em produto concorrente |
| **Booking.com** | Connectivity / Supply | **Fechado.** Exige credenciamento e certificação no Connectivity Partner Programme. ⚠️ A *Demand API* (`developers.booking.com/demand`) é outra coisa: serve a quem **vende** inventário da Booking (agências e afiliados), não a quem publica as próprias unidades |

Conclusão: **nenhum dos dois é ligável hoje.** Por isso a integração começa por iCal, que ambos suportam sem parceria.

### Arquitetura — `ChannelProvider`

```go
type ChannelProvider interface {
    PullReservations(ctx context.Context, l Listing) ([]ExternalBooking, error)
    PushAvailability(ctx context.Context, l Listing, blocks []Block) error
    PushRates(ctx context.Context, l Listing, rates []Rate) error
}
```

Implementações: `ICalProvider` (ativa), `AirbnbProvider` e `BookingProvider` (stubs que retornam `ErrNotConfigured` e ligam por credencial). Uma **camada anticorrupção** converte o formato externo no domínio interno — nenhum tipo de OTA vaza para dentro do sistema.

### iCal — export

- Um feed por unidade: `GET /ical/{export_token}.ics`, token longo e revogável no path (feeds não enviam header).
- `UID` estável (`{reservation_id}@whitehousevillage`), `DTEND` exclusivo, `X-WR-CALNAME` com o nome da unidade.
- Reservas, bloqueios de manutenção e uso do proprietário entram; orçamentos não.

### iCal — import

- Pull a cada 15 min por listing (`ICAL_PULL_INTERVAL`).
- Evento externo vira `stay_block` com `source='ota'`, deduplicado por `UNIQUE(channel_id, external_uid)`.
- **`DTSTART;VALUE=DATE:20260821` é dia inteiro, sem fuso — parsear como `date`, jamais converter de UTC.** Converter desloca a reserva em um dia; é o bug clássico de canal.
- O Airbnb não envia nome do hóspede no feed (`SUMMARY` = "Reserved"). **Não inventar hóspede**: cria-se bloqueio, não reserva.

### Janela de risco e conflitos

- Airbnb busca o feed a cada ~1–3 h; Booking, ~15–60 min. **iCal nunca é seguro para as próximas 48 h.**
- `channel_listings.risk_window_days` (padrão 2): venda direta dentro da janela exige confirmação manual, e o mapa marca o período com selo de risco.
- Conflito detectado **não é sobrescrito**: vira registro em `channel_conflicts` + alerta no painel, com fluxo de resolução — realocar a unidade (possível porque as unidades são nominais) ou cancelar com compensação.

---

## 3. Webhooks de saída

- `webhooks(url, events[], secret, active)` + outbox `webhook_deliveries`.
- Assinatura `X-WHV-Signature: sha256=<hmac>` sobre o corpo cru; `X-WHV-Event` e `X-WHV-Delivery` no cabeçalho.
- Backoff exponencial com jitter: 30 s, 2 min, 10 min, 30 min, 2 h, 6 h, 12 h, 24 h → dead-letter, com reenvio manual pela interface.
- Eventos: `reservation.created|confirmed|cancelled|checked_in|checked_out`, `hold.expired`, `opportunity.stage_changed|won|lost`, `payment.received`, `channel.conflict_detected`.
- Toda tentativa é registrada com status, corpo e erro.

## 4. Webhooks de entrada

Segredo (header ou query) + `Idempotency-Key`; o retry do emissor nunca duplica registro, porque a chave é única por endpoint e a resposta gravada é devolvida no replay.

## 5. Tokens de API

**Entregue em 17/12/2026** (migration `20261217120000_tokens_de_api`, módulo `internal/modules/integrations`, tela `/app/integracoes`).

- `whv_` + 32 bytes aleatórios (base64url). O banco guarda só o `sha256` e o prefixo de exibição (`whv_a1B2c3D4`); o texto puro sai **uma única vez**, na resposta do `POST /integrations/api-tokens`, com `Cache-Control: no-store`.
- **O token age como um usuário** (`user_id`), com a matriz do perfil dele relida do banco a cada pedido — o mesmo `CarregarSessao` do login. Não há matriz paralela para tokens (regra 8): desativar o usuário ou mudar o perfil dele vale para o token na requisição seguinte. Isto substitui os "escopos" (`reservations:read`, …) que este documento projetava.
- **Só leitura** (`read_only`) é o único recorte: a matriz fica só com as células `ver`, e o sinalizador de perfil raiz cai junto.
- **Token de outra pessoa**: emitir com `user_id` alheio exige ter todas as células que ela tem (a régua de `modules/users/autoridade.go`); só administrador emite para administrador.
- **Token não gere token**: as seis rotas de `/integrations/api-tokens` recusam pedido autenticado por token (`403`). Um token vazado não emite outro para sobreviver à revogação.
- Revogação soft (`revoked_at`), idempotente. Revogado, vencido ou de usuário inativo: `401` igual a token inexistente. `last_used_at` com precisão de um minuto.
- Escrita feita com token é auditada em nome do usuário dono, com `user_agent` terminando em `whv-mcp` quando veio pelo MCP.

## 6. Agente de IA

O sistema é o **hub**, não roda o modelo:

```
WhatsApp → uazapi → webhook do sistema → (conversa em 'bot') → relay do agente (n8n / Python / LangChain)
                                                                    ↓ usa as ferramentas
                                                        /api/v1/integracao/*  ou  MCP
                                                                    ↓
                                                        uazapi /send/text → hóspede
```

- **Relay configurável na interface** (`app_settings`), com precedência UI → env → desligado, e indicador de estado na tela.
- **Ferramentas** expostas em `/api/v1/integracao/*`, autenticadas por token de API com escopo: consultar disponibilidade, gerar orçamento, criar pré-reserva, agendar visita, registrar lead, consultar reserva.
- **Servidor MCP**: entregue em 17/12/2026 — ver §6a. Cobre a gestão inteira, não só as ferramentas do relay.
- **Takeover**: assumir a conversa muda o status para `human` e corta o relay imediatamente; o agente é avisado.
- Assinatura do bot configurável (o sistema é a fonte da verdade; o agente lê e aplica o prefixo).

## 6a. Servidor MCP — o gestor pelo Claude Code

`POST /api/v1/mcp` (`internal/modules/integrations/mcp`). Quem opera o gestor usa a **própria conta do Claude** para cadastrar, consultar, editar e excluir pelo chat — clientes, reservas, tarifas, CRM, manutenção, agenda, tudo o que a matriz do usuário permite.

### Como ligar (o que a tela de Integrações mostra)

1. No painel, **Integrações → Emitir token**: nome, usuário como quem o token age, só leitura, validade.
2. Copie o comando que aparece (o token não é exibido de novo):

```bash
claude mcp add --transport http whv-gestor https://gestor.whitehousevillage.com.br/api/v1/mcp --header "Authorization: Bearer whv_…"
```

3. Abra `claude` (`/mcp` confere a conexão) e peça: *"cadastre o cliente Maria Souza, telefone +55 85 99999-0001"*, *"quais reservas entram sexta?"*, *"abra uma ordem de manutenção para o ar da suíte 1 do AP-03"*.

Para usar numa sessão do Claude Code na nuvem, o host do gestor precisa estar liberado na rede do ambiente.

### Como funciona

- **Quatro ferramentas genéricas**, não uma por rota: `quem_sou_eu`, `listar_operacoes`, `descrever_operacao`, `executar_operacao`. O catálogo sai da **tabela de rotas** e a descrição sai do **`openapi.yaml` embutido no binário** — rota nova no gestor é ferramenta nova no MCP no mesmo deploy, sem código no MCP.
- **Execução em processo pela API inteira**: `executar_operacao` monta um pedido HTTP e o entrega ao handler raiz com o MESMO `Authorization`. Passa de novo por request id, IP real, auditoria, autenticação, célula da matriz, decodificação estrita (campo desconhecido = 422) e idempotência. O MCP não tem atalho para service nenhum — é isso que garante que o agente nunca faz o que o usuário não faria no painel.
- **Fora do catálogo**: rotas públicas e sondas, `/auth/*` (exceto `GET /auth/me`), `/stream` (SSE), o próprio `/mcp`, `/integrations/api-tokens` e uploads só-multipart (fotos e vídeos se enviam pelo painel). Respostas não-JSON (PDF) são resumidas, não transmitidas; JSON acima de 60 mil caracteres é cortado com aviso para paginar.
- **Idempotência**: `POST` sem `idempotency_key` recebe uma gerada, informada na resposta para o agente reusar se repetir.
- **Transporte**: Streamable HTTP sem sessão e sem SSE — POST com JSON-RPC 2.0, resposta `application/json`, `202` para notificação, `405` para `GET`. Versões 2025-11-25, 2025-06-18, 2025-03-26 e 2024-11-05. Lote JSON-RPC não é aceito (a spec o removeu em 2025-06-18).
- **Instruções ao modelo** (no `initialize`): centavos, `[check_in, check_out)`, fuso `America/Fortaleza`, PATCH ausente × `null`, `409 DATE_CONFLICT` não se repete, confirmar antes de excluir.

### Limites conhecidos

- Sem OAuth: a credencial é o token no cabeçalho. Quem tem o arquivo de configuração do Claude Code tem o token — por isso o token tem validade opcional, só leitura e revogação imediata.
- **Exposição**: a API continua sem rota pública própria. O `/api/v1/mcp` chega ao painel como qualquer outra URL do gestor, e o painel (`apps/admin/src/app/api/v1/mcp/route.ts`) o repassa à API pela rede interna. Só `POST` passa, com teto de 2 MiB no corpo e 60 s de espera. Cabeçalhos repassados: lista fechada (`Authorization`, `Content-Type`, `Accept`, `Mcp-Protocol-Version`, `User-Agent`, `X-Request-Id`, IP de origem), e cookie nunca. Por isso funciona com qualquer proxy na frente da VPS, sem rótulo novo. `PUBLIC_URL` diz à API qual endereço pôr no comando.
- **Limitador** por IP antes da autenticação: 600 pedidos/min (`LimitadorDoMCP`), na memória do processo — a mesma dívida D1 do limitador da vitrine. Abuso com token válido se resolve revogando.

## 7. Registro de tudo

`integration_logs(provider, direction, action, status, payload, error)` grava toda chamada externa com corpo truncado — é o primeiro lugar a olhar quando "a mensagem não chegou" ou "o Airbnb não atualizou".
