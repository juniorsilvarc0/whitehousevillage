"use client";

import * as React from "react";
import { Check, Copy, TriangleAlert } from "lucide-react";

import { Button } from "@/components/ui/button";
import type { TokenCriado } from "@/lib/integracoes/tipos";

/**
 * A exibição **única** do segredo: o token em texto e o comando pronto do
 * Claude Code, cada um com o seu "Copiar", e o passo a passo.
 *
 * O texto vive só nas props deste componente — vem da resposta do `POST` e
 * morre quando o modal fecha. Nada de `localStorage`, URL ou cache; e o campo é
 * um `<output>` de leitura, não um `<input>`, para o navegador não oferecer
 * "salvar no preenchimento automático".
 */
export function SegredoDoToken({ token }: { token: TokenCriado }) {
  const comando = token.mcp?.claude_command ?? "";
  return (
    <div className="flex flex-col gap-5">
      <p
        role="alert"
        className="flex items-start gap-2 rounded-lg bg-alcada-atencao/12 px-3 py-2.5 text-sm leading-relaxed text-foreground"
      >
        <TriangleAlert aria-hidden="true" className="mt-0.5 size-4 shrink-0 text-alcada-atencao" />
        <span>
          <strong className="font-medium">Copie agora: este token não será exibido de novo.</strong> O sistema guarda
          só uma impressão dele. Se perder, revogue este e emita outro.
        </span>
      </p>

      {comando ? (
        <BlocoCopiavel id="token-comando" rotulo="Comando para o Claude Code" valor={comando} />
      ) : null}
      <BlocoCopiavel id="token-segredo" rotulo="Token" valor={token.token} />
      {token.mcp?.url ? (
        <p className="text-xs text-muted-foreground">
          Endereço do servidor MCP: <span className="font-mono break-all">{token.mcp.url}</span>
        </p>
      ) : null}

      <section aria-label="Como conectar" className="rounded-xl border border-border/60 bg-muted/20 p-4">
        <h3 className="font-display text-base">Como conectar</h3>
        <ol className="mt-2 flex list-decimal flex-col gap-1.5 pl-5 text-sm text-muted-foreground">
          <li>
            Instale o Claude Code no seu computador (por exemplo,{" "}
            <code className="font-mono text-foreground">npm install -g @anthropic-ai/claude-code</code>).
          </li>
          <li>Rode no terminal o comando copiado acima.</li>
          <li>
            Abra <code className="font-mono text-foreground">claude</code> e peça, por exemplo: “cadastre o cliente
            Fulano, telefone +55 85 99999-0001”. Para conferir a conexão, digite{" "}
            <code className="font-mono text-foreground">/mcp</code> dentro do Claude Code.
          </li>
        </ol>
        <p className="mt-3 text-xs text-muted-foreground">
          O Claude Code age como {token.user_name ?? "o usuário do token"}, com as permissões do perfil dele
          {token.read_only ? ", só para consultar" : ""}. Tudo fica registrado como se fosse feito pelo painel.
        </p>
      </section>
    </div>
  );
}

function BlocoCopiavel({ id, rotulo, valor }: { id: string; rotulo: string; valor: string }) {
  const [copiado, setCopiado] = React.useState(false);
  const [falhou, setFalhou] = React.useState(false);
  const alvo = React.useRef<HTMLOutputElement>(null);

  async function copiar() {
    setFalhou(false);
    try {
      await navigator.clipboard.writeText(valor);
      setCopiado(true);
      window.setTimeout(() => setCopiado(false), 2_000);
    } catch {
      // Sem permissão de área de transferência (HTTP, navegador antigo): deixa
      // o texto selecionado para o Ctrl+C.
      setFalhou(true);
      const no = alvo.current;
      const selecao = window.getSelection();
      if (no && selecao) {
        const faixa = document.createRange();
        faixa.selectNodeContents(no);
        selecao.removeAllRanges();
        selecao.addRange(faixa);
      }
    }
  }

  return (
    <div className="flex flex-col gap-1.5">
      <div className="flex items-center justify-between gap-2">
        <span id={`${id}-rotulo`} className="text-sm font-medium">
          {rotulo}
        </span>
        <Button variant="outline" size="sm" onClick={() => void copiar()} aria-label={`Copiar ${rotulo.toLowerCase()}`}>
          {copiado ? <Check aria-hidden="true" /> : <Copy aria-hidden="true" />}
          {copiado ? "Copiado" : "Copiar"}
        </Button>
      </div>
      <output
        ref={alvo}
        id={id}
        aria-labelledby={`${id}-rotulo`}
        className="block select-all rounded-lg border border-border/60 bg-card px-3 py-2 font-mono text-xs leading-relaxed break-all"
      >
        {valor}
      </output>
      {falhou ? (
        <p role="status" className="text-xs text-muted-foreground">
          Não deu para copiar automaticamente. O texto ficou selecionado: use Ctrl+C (ou ⌘C).
        </p>
      ) : null}
    </div>
  );
}
