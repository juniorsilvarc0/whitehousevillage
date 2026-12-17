import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { EmitirToken } from "@/components/integracoes/emitir-token";
import { emitirToken } from "@/lib/integracoes/acoes";
import type { TokenCriado } from "@/lib/integracoes/tipos";

/**
 * A exibição **única** do segredo: o token e o comando aparecem depois de
 * emitir, e somem ao fechar — reabrir mostra um formulário limpo, nunca o
 * token anterior. E nada do segredo vai parar em `localStorage`,
 * `sessionStorage` ou na URL.
 */

vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: vi.fn(), refresh: vi.fn(), replace: vi.fn() }),
}));
vi.mock("sonner", () => ({ Toaster: () => null, toast: { error: vi.fn(), success: vi.fn(), info: vi.fn() } }));
vi.mock("@/lib/integracoes/acoes", () => ({ emitirToken: vi.fn() }));

const emitir = vi.mocked(emitirToken);

const EU = { id: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", name: "Ana Gestora" };
const OUTRA = { id: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", name: "Bruno Recepção" };

const SEGREDO = "whv_a1B2c3D4_segredoQueSoApareceUmaVez";
const COMANDO = `claude mcp add --transport http whv-gestor https://gestor.example.com/api/v1/mcp --header "Authorization: Bearer ${SEGREDO}"`;

const CRIADO: TokenCriado = {
  id: "9f1c1e2a-0d3b-4f6a-9a1e-2b7c5d8e0f11",
  name: "Claude Code da recepção",
  prefix: "whv_a1B2c3D4",
  user_id: EU.id,
  user_name: EU.name,
  read_only: false,
  expires_at: null,
  last_used_at: null,
  revoked_at: null,
  created_at: "2026-12-17T10:00:00-03:00",
  status: "active",
  token: SEGREDO,
  mcp: { url: "https://gestor.example.com/api/v1/mcp", claude_command: COMANDO },
};

async function abrirEEmitir(nome = "Claude Code da recepção") {
  await act(async () => {
    fireEvent.click(screen.getByRole("button", { name: /emitir token/i }));
  });
  await screen.findByRole("dialog");
  fireEvent.change(screen.getByLabelText(/^nome/i), { target: { value: nome } });
  await act(async () => {
    fireEvent.click(screen.getByRole("button", { name: /^emitir$/i }));
  });
}

beforeEach(() => {
  emitir.mockReset();
  localStorage.clear();
  sessionStorage.clear();
});

describe("exibição única do segredo", () => {
  it("o token e o comando aparecem depois de emitir, com aviso e botões de copiar", async () => {
    emitir.mockResolvedValue({ ok: true, data: CRIADO });
    render(<EmitirToken eu={EU} />);
    await abrirEEmitir();

    await waitFor(() => expect(screen.getByText(SEGREDO)).toBeTruthy());
    expect(screen.getByText(COMANDO)).toBeTruthy();
    expect(screen.getByText(/não será exibido de novo/i)).toBeTruthy();
    expect(screen.getByRole("button", { name: /copiar token/i })).toBeTruthy();
    expect(screen.getByRole("button", { name: /copiar comando/i })).toBeTruthy();
    expect(screen.getByText("/mcp", { selector: "code" })).toBeTruthy();

    // O formulário saiu de cena: não há como reenviar o mesmo pedido.
    expect(screen.queryByRole("button", { name: /^emitir$/i })).toBeNull();
  });

  it("copiar leva o comando à área de transferência", async () => {
    const writeText = vi.fn(async () => undefined);
    Object.defineProperty(navigator, "clipboard", { value: { writeText }, configurable: true });
    emitir.mockResolvedValue({ ok: true, data: CRIADO });
    render(<EmitirToken eu={EU} />);
    await abrirEEmitir();

    await act(async () => {
      fireEvent.click(await screen.findByRole("button", { name: /copiar comando/i }));
    });
    expect(writeText).toHaveBeenCalledWith(COMANDO);
  });

  it("some ao fechar — e reabrir mostra o formulário limpo, sem o token anterior", async () => {
    emitir.mockResolvedValue({ ok: true, data: CRIADO });
    render(<EmitirToken eu={EU} />);
    await abrirEEmitir();
    await screen.findByText(SEGREDO);

    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: /já copiei, fechar/i }));
    });
    await waitFor(() => expect(screen.queryByText(SEGREDO)).toBeNull());
    expect(screen.queryByText(COMANDO)).toBeNull();

    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: /emitir token/i }));
    });
    await screen.findByRole("dialog");
    expect(screen.queryByText(SEGREDO)).toBeNull();
    expect((screen.getByLabelText(/^nome/i) as HTMLInputElement).value).toBe("");
  });

  it("nada do segredo fica no armazenamento do navegador nem na URL", async () => {
    emitir.mockResolvedValue({ ok: true, data: CRIADO });
    const antes = window.location.href;
    render(<EmitirToken eu={EU} />);
    await abrirEEmitir();
    await screen.findByText(SEGREDO);

    const guardado = [
      ...Object.keys(localStorage).map((k) => localStorage.getItem(k) ?? ""),
      ...Object.keys(sessionStorage).map((k) => sessionStorage.getItem(k) ?? ""),
    ].join("\n");
    expect(guardado).not.toContain(SEGREDO);
    expect(window.location.href).toBe(antes);
    expect(window.location.href).not.toContain(SEGREDO);
  });
});

describe("o formulário de emissão", () => {
  it("sem users:ver não há seletor de pessoa — o token é de quem emite", async () => {
    render(<EmitirToken eu={EU} />);
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: /emitir token/i }));
    });
    await screen.findByRole("dialog");
    expect(screen.queryByLabelText(/agir como/i)).toBeNull();
    expect(screen.getByText(EU.name)).toBeTruthy();
  });

  it("com pessoas, o seletor abre em “eu mesmo” e lista as outras", async () => {
    render(<EmitirToken eu={EU} pessoas={[EU, OUTRA]} />);
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: /emitir token/i }));
    });
    const seletor = (await screen.findByLabelText(/agir como/i)) as HTMLSelectElement;
    expect(seletor.value).toBe("");
    const opcoes = Array.from(seletor.options).map((o) => o.textContent);
    expect(opcoes).toEqual([`Eu mesmo — ${EU.name}`, OUTRA.name]);
  });

  it("o 403 por falta de acesso cai embaixo do seletor, com o que falta — e o segredo não aparece", async () => {
    emitir.mockResolvedValue({
      ok: false,
      code: "FORBIDDEN",
      message: "forbidden",
      details: { field: "user_id", missing: ["finance.payables:ver:all"] },
    });
    render(<EmitirToken eu={EU} pessoas={[EU, OUTRA]} />);
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: /emitir token/i }));
    });
    const seletor = (await screen.findByLabelText(/agir como/i)) as HTMLSelectElement;
    fireEvent.change(seletor, { target: { value: OUTRA.id } });
    fireEvent.change(screen.getByLabelText(/^nome/i), { target: { value: "Robô" } });
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: /^emitir$/i }));
    });

    await waitFor(() => expect(document.getElementById(`${seletor.id}-erro`)?.textContent).toMatch(/finance\.payables:ver:all/));
    expect(emitir.mock.calls[0][0]).toMatchObject({ user_id: OUTRA.id, name: "Robô" });
    expect(screen.getByRole("dialog")).toBeTruthy();
  });
});
