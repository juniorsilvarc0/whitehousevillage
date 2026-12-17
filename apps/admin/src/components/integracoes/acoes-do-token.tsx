"use client";

import * as React from "react";
import { useRouter } from "next/navigation";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { Ban, Loader2, Pencil } from "lucide-react";

import { notificarSucesso } from "@/components/integracoes/avisos";
import { ModalShell } from "@/components/layout/modal-shell";
import { Button } from "@/components/ui/button";
import { Campo } from "@/components/ui/campo";
import { CheckboxCampo } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { revogarToken, salvarToken } from "@/lib/integracoes/acoes";
import { EdicaoFormulario, valoresDaEdicao } from "@/lib/integracoes/esquemas";
import { falhaNosCampos, mensagemDeIntegracao, pedeRecarga, type CampoDoToken } from "@/lib/integracoes/mensagens";
import type { TokenDeAPI } from "@/lib/integracoes/tipos";

/**
 * Os gestos de uma linha: editar (nome, só leitura, validade) e revogar.
 *
 * Quem decide se aparecem é a página, pela matriz (`integrations:editar` e
 * `:excluir`) — e o token revogado não oferece nenhum dos dois, porque a API o
 * recusa (`409`). Se a tela estiver velha e o `409` vier mesmo assim, a frase
 * explica e a lista é recarregada.
 */
export function AcoesDoToken({
  token,
  podeEditar,
  podeRevogar,
}: {
  token: TokenDeAPI;
  podeEditar: boolean;
  podeRevogar: boolean;
}) {
  const [editando, setEditando] = React.useState(false);
  const [revogando, setRevogando] = React.useState(false);
  const ativo = token.status !== "revoked";

  if (!ativo || (!podeEditar && !podeRevogar)) return null;

  return (
    <div className="flex shrink-0 items-center gap-1">
      {podeEditar ? (
        <Button variant="ghost" size="sm" onClick={() => setEditando(true)} aria-label={`Editar ${token.name}`}>
          <Pencil aria-hidden="true" />
          <span className="max-sm:sr-only">Editar</span>
        </Button>
      ) : null}
      {podeRevogar ? (
        <Button
          variant="ghost"
          size="sm"
          onClick={() => setRevogando(true)}
          aria-label={`Revogar ${token.name}`}
          className="text-destructive hover:bg-destructive/10"
        >
          <Ban aria-hidden="true" />
          <span className="max-sm:sr-only">Revogar</span>
        </Button>
      ) : null}
      {podeEditar ? <ModalDeEdicao token={token} aberto={editando} aoMudar={setEditando} /> : null}
      {podeRevogar ? <ConfirmacaoDeRevogacao token={token} aberto={revogando} aoMudar={setRevogando} /> : null}
    </div>
  );
}

function ModalDeEdicao({
  token,
  aberto,
  aoMudar,
}: {
  token: TokenDeAPI;
  aberto: boolean;
  aoMudar: (aberto: boolean) => void;
}) {
  const router = useRouter();
  const inicial = valoresDaEdicao(token);
  const form = useForm<EdicaoFormulario>({ resolver: zodResolver(EdicaoFormulario), defaultValues: inicial });
  const { errors, isSubmitting } = form.formState;
  const [erroGeral, setErroGeral] = React.useState<string | null>(null);

  // Reabrir mostra o token como está agora, sem o rascunho nem o erro de antes
  // — ajuste durante o render, não num efeito (ver `ModalDeConfirmacao`).
  const [abertoAnterior, setAbertoAnterior] = React.useState(aberto);
  if (aberto !== abertoAnterior) {
    setAbertoAnterior(aberto);
    if (aberto) {
      setErroGeral(null);
      form.reset(inicial);
    }
  }

  async function enviar(v: EdicaoFormulario) {
    setErroGeral(null);
    const r = await salvarToken(token.id, v, inicial.expires_on);
    if (r.ok) {
      aoMudar(false);
      notificarSucesso("Token atualizado");
      return;
    }
    if (pedeRecarga(r)) router.refresh();
    const leitura = falhaNosCampos(r, "edicao");
    // O dono do token não muda na edição: `user_id` não tem campo aqui.
    const { user_id: erroDaPessoa, ...campos } = leitura.campos;
    for (const [campo, mensagem] of Object.entries(campos) as [Exclude<CampoDoToken, "user_id">, string][]) {
      form.setError(campo, { type: "server", message: mensagem });
    }
    if (erroDaPessoa && !leitura.geral) {
      setErroGeral(erroDaPessoa);
      return;
    }
    setErroGeral(leitura.geral);
  }

  const formId = `form-token-${token.id}`;

  return (
    <ModalShell
      open={aberto}
      onOpenChange={aoMudar}
      title="Editar token"
      description={`${token.prefix} · age como ${token.user_name ?? "o usuário do token"}. Para trocar a pessoa, emita outro.`}
      footer={
        <>
          <Button variant="ghost" onClick={() => aoMudar(false)} disabled={isSubmitting}>
            Cancelar
          </Button>
          <Button type="submit" form={formId} disabled={isSubmitting} className="max-md:h-11 max-md:flex-1">
            {isSubmitting ? <Loader2 className="animate-spin" aria-hidden="true" /> : null}
            Salvar
          </Button>
        </>
      }
    >
      {erroGeral ? (
        <p role="alert" className="mb-4 rounded-lg bg-destructive/10 px-3 py-2 text-sm text-destructive">
          {erroGeral}
        </p>
      ) : null}
      <form id={formId} noValidate onSubmit={form.handleSubmit(enviar)} className="flex flex-col gap-4">
        <Campo id={`${formId}-nome`} label="Nome" obrigatorio erro={errors.name?.message}>
          {(p) => <Input {...p} {...form.register("name")} maxLength={80} autoComplete="off" />}
        </Campo>
        <CheckboxCampo
          id={`${formId}-so-leitura`}
          label="Só leitura"
          hint="Vale a partir da próxima chamada do agente."
          {...form.register("read_only")}
        />
        <Campo
          id={`${formId}-validade`}
          label="Vale até (opcional)"
          erro={errors.expires_on?.message}
          hint="Vence no fim do dia, no horário da casa. Apague a data para o token não vencer."
        >
          {(p) => <Input {...p} type="date" {...form.register("expires_on")} className="w-48" />}
        </Campo>
      </form>
    </ModalShell>
  );
}

function ConfirmacaoDeRevogacao({
  token,
  aberto,
  aoMudar,
}: {
  token: TokenDeAPI;
  aberto: boolean;
  aoMudar: (aberto: boolean) => void;
}) {
  const router = useRouter();
  const [enviando, setEnviando] = React.useState(false);
  const [erro, setErro] = React.useState<string | null>(null);

  const [abertoAnterior, setAbertoAnterior] = React.useState(aberto);
  if (aberto !== abertoAnterior) {
    setAbertoAnterior(aberto);
    if (aberto) setErro(null);
  }

  async function confirmar() {
    setEnviando(true);
    setErro(null);
    try {
      const r = await revogarToken(token.id);
      if (!r.ok) {
        setErro(mensagemDeIntegracao(r, "revogacao"));
        if (pedeRecarga(r)) router.refresh();
        return;
      }
      aoMudar(false);
      notificarSucesso("Token revogado", "Quem usava este token perdeu o acesso.");
    } finally {
      setEnviando(false);
    }
  }

  return (
    <ModalShell
      open={aberto}
      onOpenChange={aoMudar}
      title="Revogar token?"
      footer={
        <>
          <Button variant="ghost" onClick={() => aoMudar(false)} disabled={enviando}>
            Voltar
          </Button>
          <Button variant="destructive" onClick={confirmar} disabled={enviando} className="max-md:h-11 max-md:flex-1">
            {enviando ? <Loader2 className="animate-spin" aria-hidden="true" /> : <Ban aria-hidden="true" />}
            Revogar
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-3 text-sm text-muted-foreground">
        <p>
          <strong className="font-medium text-foreground">{token.name}</strong>{" "}
          <span className="font-mono">({token.prefix})</span> deixa de funcionar <strong className="font-medium text-foreground">na hora</strong>:
          o Claude Code ou o agente que usa este token perde o acesso ao gestor já na próxima chamada.
        </p>
        <p>Não dá para desfazer. Para conectar de novo, emita um token novo e rode o comando outra vez.</p>
      </div>
      {erro ? (
        <p role="alert" className="mt-4 rounded-lg bg-destructive/10 px-3 py-2 text-sm text-destructive">
          {erro}
        </p>
      ) : null}
    </ModalShell>
  );
}
