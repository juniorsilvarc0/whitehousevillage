import { beforeEach, describe, expect, it, vi } from "vitest";

import { emitirToken, revogarToken, salvarToken } from "@/lib/integracoes/acoes";
import { emissaoParaCriar, emissaoVazia, edicaoParaAtualizar, vencimentoDoDia } from "@/lib/integracoes/esquemas";

/**
 * O que cada gesto manda ao fio: verbo, rota e corpo — onde "chave ausente" e
 * "chave com null" são coisas diferentes. No `POST`, opcional vazio **não vai**:
 * `user_id: ""` e `expires_at: ""` seriam `422`, e `null` seria ruído.
 */

const { apiFetch, ErroDaApi } = vi.hoisted(() => {
  class ErroDaApi extends Error {
    constructor(
      readonly code: string,
      readonly details: Record<string, unknown> = {},
    ) {
      super(code);
    }
  }
  return { apiFetch: vi.fn(), ErroDaApi };
});

vi.mock("next/cache", () => ({ revalidatePath: vi.fn() }));
vi.mock("@/lib/acoes/guarda", () => ({ exigir: vi.fn(async () => null) }));
vi.mock("@/lib/api/client", () => ({
  apiFetch,
  apiList: vi.fn(),
  isApiError: (e: unknown) => e instanceof ErroDaApi,
}));

const TOKEN = "9f1c1e2a-0d3b-4f6a-9a1e-2b7c5d8e0f11";
const PESSOA = "11111111-1111-4111-8111-111111111111";

function chamada(): { rota: string; metodo?: string; corpo: Record<string, unknown> | undefined; temCorpo: boolean } {
  const [rota, init] = apiFetch.mock.calls.at(-1) as [string, { method?: string; body?: unknown }];
  return {
    rota,
    metodo: init.method,
    corpo: init.body === undefined ? undefined : (JSON.parse(JSON.stringify(init.body)) as Record<string, unknown>),
    temCorpo: "body" in init,
  };
}

beforeEach(() => {
  apiFetch.mockReset();
  apiFetch.mockResolvedValue({ id: TOKEN });
});

describe("o corpo do POST", () => {
  it("só o nome: nenhum opcional vira null ou string vazia", async () => {
    await emitirToken(emissaoVazia({ name: "  Claude Code da recepção  " }));
    const { rota, metodo, corpo } = chamada();
    expect(rota).toBe("/integrations/api-tokens");
    expect(metodo).toBe("POST");
    expect(corpo).toEqual({ name: "Claude Code da recepção" });
    expect(Object.keys(corpo!)).toEqual(["name"]);
  });

  it("validade vazia não é enviada — nem como null, nem como \"\"", () => {
    const corpo = emissaoParaCriar(emissaoVazia({ name: "Robô", expires_on: "   " }));
    expect("expires_at" in corpo).toBe(false);
  });

  it("pessoa vazia (= eu) não vai; só leitura desmarcado não vai", () => {
    const corpo = emissaoParaCriar(emissaoVazia({ name: "Robô", user_id: "", read_only: false }));
    expect("user_id" in corpo).toBe(false);
    expect("read_only" in corpo).toBe(false);
  });

  it("com tudo preenchido: pessoa, só leitura e o fim do dia da validade no relógio da casa", async () => {
    await emitirToken({ name: "Robô", user_id: PESSOA, read_only: true, expires_on: "2027-01-31" });
    expect(chamada().corpo).toEqual({
      name: "Robô",
      user_id: PESSOA,
      read_only: true,
      expires_at: "2027-01-31T23:59:00-03:00",
    });
  });

  it("nome só com espaço nem sai do painel", async () => {
    const r = await emitirToken(emissaoVazia({ name: "   " }));
    expect(r).toMatchObject({ ok: false, code: "VALIDATION_ERROR" });
    expect(apiFetch).not.toHaveBeenCalled();
  });

  it("pessoa que não é UUID nem sai do painel", async () => {
    const r = await emitirToken(emissaoVazia({ name: "Robô", user_id: "../../users" }));
    expect(r.ok).toBe(false);
    expect(apiFetch).not.toHaveBeenCalled();
  });

  it("o 403 de quem tenta emitir para alguém com mais acesso atravessa com details.missing", async () => {
    apiFetch.mockRejectedValueOnce(new ErroDaApi("FORBIDDEN", { field: "user_id", missing: ["contacts:excluir:all"] }));
    const r = await emitirToken(emissaoVazia({ name: "Robô", user_id: PESSOA }));
    expect(r).toMatchObject({ ok: false, code: "FORBIDDEN", details: { field: "user_id", missing: ["contacts:excluir:all"] } });
  });
});

describe("editar e revogar", () => {
  it("PATCH sem mexer na validade não manda expires_at", async () => {
    await salvarToken(TOKEN, { name: "Novo nome", read_only: true, expires_on: "2027-01-31" }, "2027-01-31");
    expect(chamada()).toMatchObject({ rota: `/integrations/api-tokens/${TOKEN}`, metodo: "PATCH" });
    expect(chamada().corpo).toEqual({ name: "Novo nome", read_only: true });
  });

  it("apagar a data tira a validade: expires_at presente e nulo", () => {
    expect(edicaoParaAtualizar({ name: "x", read_only: false, expires_on: "" }, "2027-01-31")).toEqual({
      name: "x",
      read_only: false,
      expires_at: null,
    });
  });

  it("trocar a data manda o fim do novo dia", () => {
    expect(edicaoParaAtualizar({ name: "x", read_only: false, expires_on: "2027-02-10" }, "").expires_at).toBe(
      vencimentoDoDia("2027-02-10"),
    );
  });

  it("revogar é DELETE, sem corpo", async () => {
    apiFetch.mockResolvedValueOnce(undefined);
    const r = await revogarToken(TOKEN);
    expect(chamada()).toMatchObject({ rota: `/integrations/api-tokens/${TOKEN}`, metodo: "DELETE", temCorpo: false });
    expect(r.ok).toBe(true);
  });

  it("id que não é UUID nem sai do painel", async () => {
    const r = await revogarToken("../../users");
    expect(r.ok).toBe(false);
    expect(apiFetch).not.toHaveBeenCalled();
  });
});
