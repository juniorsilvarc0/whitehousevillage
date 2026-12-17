"use client";

import * as React from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { KeyRound, Loader2, Plus } from "lucide-react";

import { SegredoDoToken } from "@/components/integracoes/segredo-do-token";
import { ModalShell } from "@/components/layout/modal-shell";
import { Button } from "@/components/ui/button";
import { Campo } from "@/components/ui/campo";
import { CheckboxCampo } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Select } from "@/components/ui/select";
import { hojeISO } from "@/lib/datas";
import { emitirToken } from "@/lib/integracoes/acoes";
import { EmissaoFormulario, emissaoVazia } from "@/lib/integracoes/esquemas";
import { falhaNosCampos, type CampoDoToken } from "@/lib/integracoes/mensagens";
import type { PessoaDoToken, TokenCriado } from "@/lib/integracoes/tipos";

/**
 * "Emitir token" — o botão e o modal, num componente só.
 *
 * O modal tem duas fases: o formulário e, depois do `201`, a **exibição única**
 * do segredo (`SegredoDoToken`). O `TokenCriado` vive em estado deste
 * componente e em nenhum outro lugar; fechar o modal o apaga — reabrir mostra
 * um formulário limpo, nunca o token anterior.
 *
 * Por isso este componente deve ser renderizado **uma vez**, num lugar que não
 * desmonta quando a lista muda (o cabeçalho da tela). Se ele morasse no estado
 * vazio, o primeiro token criado esvaziaria o estado vazio — e o segredo iria
 * junto antes de alguém copiá-lo.
 *
 * `pessoas` só vem quando o perfil tem `users:ver`; sem isso, não há seletor e
 * o token é de quem emite (o `user_id` não vai no corpo).
 */
export function EmitirToken({
  eu,
  pessoas,
}: {
  eu: { id: string; name: string };
  pessoas?: readonly PessoaDoToken[] | null;
}) {
  const [aberto, setAberto] = React.useState(false);
  const [criado, setCriado] = React.useState<TokenCriado | null>(null);
  const [erroGeral, setErroGeral] = React.useState<string | null>(null);

  const form = useForm<EmissaoFormulario>({ resolver: zodResolver(EmissaoFormulario), defaultValues: emissaoVazia() });
  const { errors, isSubmitting } = form.formState;

  function abrir() {
    form.reset(emissaoVazia());
    setCriado(null);
    setErroGeral(null);
    setAberto(true);
  }

  /** Fechar apaga o segredo da memória do componente. */
  function mudar(proximo: boolean) {
    setAberto(proximo);
    if (!proximo) {
      setCriado(null);
      form.reset(emissaoVazia());
    }
  }

  async function enviar(v: EmissaoFormulario) {
    setErroGeral(null);
    const r = await emitirToken(v);
    if (r.ok) {
      setCriado(r.data);
      return;
    }
    const leitura = falhaNosCampos(r, "emissao");
    for (const [campo, mensagem] of Object.entries(leitura.campos) as [CampoDoToken, string][]) {
      form.setError(campo, { type: "server", message: mensagem });
    }
    setErroGeral(leitura.geral);
  }

  const outras = (pessoas ?? []).filter((p) => p.id !== eu.id);

  return (
    <>
      <Button onClick={abrir}>
        <Plus aria-hidden="true" />
        Emitir token
      </Button>

      <ModalShell
        open={aberto}
        onOpenChange={mudar}
        title={criado ? "Token emitido" : "Emitir token de API"}
        description={
          criado
            ? `“${criado.name}” — ${criado.prefix}`
            : "Para conectar o Claude Code (ou outra ferramenta) ao gestor, com as permissões de uma pessoa."
        }
        footer={
          criado ? (
            <Button onClick={() => mudar(false)} className="max-md:h-11 max-md:flex-1">
              Já copiei, fechar
            </Button>
          ) : (
            <>
              <Button variant="ghost" onClick={() => mudar(false)} disabled={isSubmitting}>
                Cancelar
              </Button>
              <Button type="submit" form="form-token" disabled={isSubmitting} className="max-md:h-11 max-md:flex-1">
                {isSubmitting ? <Loader2 className="animate-spin" aria-hidden="true" /> : <KeyRound aria-hidden="true" />}
                Emitir
              </Button>
            </>
          )
        }
      >
        {criado ? (
          <SegredoDoToken token={criado} />
        ) : (
          <>
            {erroGeral ? (
              <p role="alert" className="mb-4 rounded-lg bg-destructive/10 px-3 py-2 text-sm text-destructive">
                {erroGeral}
              </p>
            ) : null}
            <form id="form-token" noValidate onSubmit={form.handleSubmit(enviar)} className="flex flex-col gap-4">
              <Campo
                id="token-nome"
                label="Nome"
                obrigatorio
                erro={errors.name?.message}
                hint="Para reconhecer depois — onde ou por quem ele é usado."
              >
                {(p) => (
                  <Input {...p} {...form.register("name")} placeholder="Claude Code da recepção" maxLength={80} autoComplete="off" />
                )}
              </Campo>

              {pessoas ? (
                <Campo
                  id="token-pessoa"
                  label="Agir como"
                  erro={errors.user_id?.message}
                  hint="O token faz só o que o perfil desta pessoa permite. Para outra pessoa, você precisa ter todos os acessos dela."
                >
                  {(p) => (
                    <Select {...p} {...form.register("user_id")}>
                      <option value="">Eu mesmo — {eu.name}</option>
                      {outras.map((pessoa) => (
                        <option key={pessoa.id} value={pessoa.id}>
                          {pessoa.name}
                        </option>
                      ))}
                    </Select>
                  )}
                </Campo>
              ) : (
                <p className="text-xs text-muted-foreground">
                  O token age como <strong className="font-medium text-foreground">{eu.name}</strong>, com as permissões do
                  seu perfil.
                </p>
              )}

              <CheckboxCampo
                id="token-so-leitura"
                label="Só leitura"
                hint="O agente só consulta: cadastrar, editar e excluir ficam de fora, mesmo que o perfil permita."
                {...form.register("read_only")}
              />

              <Campo
                id="token-validade"
                label="Vale até (opcional)"
                erro={errors.expires_on?.message}
                hint="Vence no fim do dia, no horário da casa. Vazio: não vence — revogue quando não precisar mais."
              >
                {(p) => <Input {...p} type="date" min={hojeISO()} {...form.register("expires_on")} className="w-48" />}
              </Campo>
            </form>
          </>
        )}
      </ModalShell>
    </>
  );
}
