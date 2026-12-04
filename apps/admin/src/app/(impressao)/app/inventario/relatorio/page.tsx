import Link from "next/link";
import { ImageOff } from "lucide-react";

import { PdfQuandoPronto } from "@/components/bens/pdf-quando-pronto";
import { EstadoDeErro, SemAcesso } from "@/components/layout/estados";
import { buttonVariants } from "@/components/ui/button";
import { tentar } from "@/lib/acoes/executar";
import { PAGINA_CHEIA, carregar } from "@/lib/api/carregar";
import { apiList } from "@/lib/api/client";
import { can } from "@/lib/auth/permissions";
import { requireSession } from "@/lib/auth/session";
import { descricaoDoRecorte, lerFiltrosDaUnidade, type ParametrosCrus } from "@/lib/bens/filtros";
import { enderecoDaFoto } from "@/lib/bens/midia";
import { ROTULO_DA_CATEGORIA, ROTULO_DO_AMBIENTE, quantidadeComMedida } from "@/lib/bens/rotulos";
import type { AmbienteDoInventario, Bem, Colocacao, InventarioDaUnidade } from "@/lib/bens/tipos";
import { formatarBRL } from "@/lib/dinheiro";
import { FUSO } from "@/lib/fuso";
import { cn } from "@/lib/utils";

export const metadata = { title: "Relatório do inventário" };

/** Um catálogo de 300 bens são 3 páginas; 20 é o teto de quem nunca termina. */
const PAGINAS_NO_MAXIMO = 20;

type Detalhe = Pick<Bem, "description" | "replacement_cost_cents">;

/**
 * O relatório do inventário da unidade — **o documento para mostrar**, não a
 * folha de contar (essa é `/app/inventario/imprimir`).
 *
 * Capa com os números e o sumário, depois cada cômodo com os bens em fichas:
 * foto grande, categoria, descrição, quantidade e custo de reposição. O PDF é o
 * do navegador, como manda o contrato (`/inventory/export` diz que PDF não é
 * gerado no servidor): `?pdf=1` abre a janela de "salvar como PDF" sozinho,
 * depois que as fotos chegaram.
 *
 * Nenhuma conta de dinheiro aqui: o valor total é o `totals` da API, e cada
 * ficha mostra o custo unitário que o catálogo guarda.
 */
export default async function RelatorioPage({ searchParams }: { searchParams: Promise<ParametrosCrus> }) {
  const { permissions } = await requireSession();
  if (!can(permissions, "inventory.goods", "ver")) return <SemAcesso recurso="inventory.goods" />;

  const crus = await searchParams;
  const { filtros } = lerFiltrosDaUnidade(crus);
  if (!filtros.unidade) {
    return (
      <main className="mx-auto max-w-3xl p-8">
        <p className="text-sm text-muted-foreground">
          Escolha a unidade em{" "}
          <Link href="/app/inventario" className="text-primary underline-offset-4 hover:underline">
            Inventário
          </Link>{" "}
          e use “Gerar PDF”.
        </p>
      </main>
    );
  }

  const [inventario, detalhes] = await Promise.all([
    carregar<InventarioDaUnidade>(`/units/${filtros.unidade}/inventory`, {
      include_inactive: filtros.inativos ? true : undefined,
      category: filtros.categoria || undefined,
    }),
    detalhesDosBens(filtros.unidade),
  ]);

  if (!inventario.ok) {
    return (
      <main className="mx-auto max-w-3xl p-8">
        <EstadoDeErro code={inventario.code} titulo="Não foi possível montar o relatório" />
      </main>
    );
  }

  const { unit, rooms, totals } = inventario.data;
  const recorte = descricaoDoRecorte({
    q: "",
    categoria: filtros.categoria,
    inativos: filtros.inativos,
  });
  // Sem os detalhes (descrição e custo), o relatório sai do mesmo jeito, só
  // mais enxuto: foto, nome e quantidade são do inventário da unidade.
  const porBem = detalhes.ok ? detalhes.data : new Map<string, Detalhe>();
  const automatico = crus.pdf === "1";

  return (
    <main className="relatorio-do-inventario mx-auto flex max-w-[210mm] flex-col p-6 print:max-w-none print:p-0">
      <div className="mb-6 flex flex-wrap items-center justify-between gap-3 print:hidden">
        <Link
          href={`/app/inventario?unidade=${unit.id}`}
          className={cn(buttonVariants({ variant: "ghost", size: "sm" }))}
        >
          Voltar ao inventário
        </Link>
        <div className="flex flex-wrap items-center gap-3">
          <p className="max-w-xs text-xs text-muted-foreground">
            Na janela que abrir, escolha <strong>“Salvar como PDF”</strong> no destino.
          </p>
          <PdfQuandoPronto automatico={automatico} />
        </div>
      </div>

      {/* ── Capa ─────────────────────────────────────────────────────────── */}
      <section className="flex min-h-[250mm] print:min-h-[270mm] flex-col justify-between rounded-2xl border border-foreground/10 bg-gradient-to-b from-[#1f2a1c] to-[#5b5a2f] p-10 text-white [break-after:page] print:rounded-none print:border-0">
        <div>
          <p className="text-xs tracking-[0.35em] text-white/70">WHITE HOUSE VILLAGE</p>
          <h1 className="font-display mt-16 text-5xl leading-tight">Inventário de bens</h1>
          <p className="font-display mt-3 text-2xl text-white/90">
            {unit.code} — {unit.name}
          </p>
          {recorte ? <p className="mt-2 text-sm text-white/70">Recorte: {recorte}</p> : null}
        </div>

        <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
          <Numero rotulo="Ambientes" valor={String(totals.rooms)} />
          <Numero rotulo="Bens distintos" valor={String(totals.items)} />
          <Numero rotulo="Peças" valor={String(totals.expected_qty)} />
          <Numero
            rotulo="Valor de reposição"
            valor={totals.replacement_cost_cents != null ? formatarBRL(totals.replacement_cost_cents) : "—"}
            nota={totals.uncosted_items ? `${totals.uncosted_items} bens sem valor cotado` : undefined}
          />
        </div>

        <div>
          <h2 className="mb-3 text-xs tracking-[0.25em] text-white/70">SUMÁRIO</h2>
          <ol className="grid grid-cols-1 gap-x-8 gap-y-1 text-sm sm:grid-cols-2">
            {rooms.map((ambiente, i) => (
              <li key={ambiente.id} className="flex items-baseline gap-2 border-b border-white/15 py-1">
                <span className="w-6 font-mono text-xs text-white/60">{i + 1}.</span>
                <span className="flex-1">{ambiente.name}</span>
                <span className="text-xs tabular-nums text-white/70">{pecas(ambiente)} peças</span>
              </li>
            ))}
          </ol>
          <p className="mt-6 text-xs text-white/60">Documento gerado em {dataDoDocumento()}.</p>
        </div>
      </section>

      {/* ── Cômodos ──────────────────────────────────────────────────────── */}
      {rooms.length === 0 ? (
        <p className="mt-8 text-sm text-muted-foreground">Esta unidade ainda não tem ambientes com bens.</p>
      ) : (
        rooms.map((ambiente, i) => (
          <section key={ambiente.id} className="mt-10 print:mt-6">
            <header className="mb-4 flex items-end justify-between gap-4 border-b-2 border-[#5b5a2f] pb-2 [break-after:avoid]">
              <div>
                <p className="text-[10px] tracking-[0.25em] text-muted-foreground">
                  AMBIENTE {i + 1} · {ROTULO_DO_AMBIENTE[ambiente.kind].toUpperCase()}
                </p>
                <h2 className="font-display text-2xl leading-tight">{ambiente.name}</h2>
              </div>
              <p className="text-right text-xs text-muted-foreground">
                {ambiente.items.length} {ambiente.items.length === 1 ? "bem" : "bens"} · {pecas(ambiente)} peças
              </p>
            </header>

            {ambiente.items.length === 0 ? (
              <p className="text-sm text-muted-foreground">Nenhum bem colocado neste ambiente.</p>
            ) : (
              <div className="grid grid-cols-2 gap-3 sm:grid-cols-3">
                {ambiente.items.map((c) => (
                  <Ficha key={c.id} colocacao={c} detalhe={porBem.get(c.item_id)} />
                ))}
              </div>
            )}
          </section>
        ))
      )}

      <footer className="mt-12 grid grid-cols-2 gap-10 border-t border-foreground/20 pt-8 text-xs text-muted-foreground [break-inside:avoid]">
        <p>
          ________________________________________
          <br />
          Responsável pela casa
        </p>
        <p>
          ________________________________________
          <br />
          Data
        </p>
      </footer>
    </main>
  );
}

function Numero({ rotulo, valor, nota }: { rotulo: string; valor: string; nota?: string }) {
  return (
    <div className="rounded-xl border border-white/20 bg-white/10 p-4">
      <p className="text-[11px] text-white/70">{rotulo}</p>
      <p className="font-display mt-1 text-2xl tabular-nums">{valor}</p>
      {nota ? <p className="mt-1 text-[10px] text-white/60">{nota}</p> : null}
    </div>
  );
}

function Ficha({ colocacao: c, detalhe }: { colocacao: Colocacao; detalhe: Detalhe | undefined }) {
  return (
    <article className="flex flex-col overflow-hidden rounded-xl border border-foreground/15 bg-card [break-inside:avoid]">
      <div className="flex aspect-[4/3] items-center justify-center bg-muted/60">
        {c.cover ? (
          // Foto autenticada pelo intermediário do painel (ver lib/bens/midia.ts).
          // Sem `loading="lazy"`: a janela de impressão não rola até ela.
          // eslint-disable-next-line @next/next/no-img-element
          <img
            data-relatorio
            src={enderecoDaFoto(c.cover)}
            alt={c.item_name ?? ""}
            className="size-full object-cover"
          />
        ) : (
          <span className="flex flex-col items-center gap-1 text-[10px] text-muted-foreground">
            <ImageOff className="size-5" aria-hidden="true" />
            Sem foto
          </span>
        )}
      </div>
      <div className="flex flex-1 flex-col gap-1 p-3">
        <div className="flex items-start justify-between gap-2">
          <h3 className="text-sm font-medium leading-snug">{c.item_name}</h3>
          <span className="shrink-0 rounded-full bg-[#1f2a1c] px-2 py-0.5 text-[11px] font-medium tabular-nums text-white">
            {quantidadeComMedida(c.expected_qty, c.item_unit_measure)}
          </span>
        </div>
        {c.item_category ? (
          <p className="text-[11px] text-muted-foreground">{ROTULO_DA_CATEGORIA[c.item_category]}</p>
        ) : null}
        {detalhe?.description ? <p className="text-xs leading-snug text-foreground/80">{detalhe.description}</p> : null}
        {c.note ? <p className="text-[11px] italic text-muted-foreground">{c.note}</p> : null}
        {detalhe?.replacement_cost_cents != null ? (
          <p className="mt-auto pt-1 text-[11px] text-muted-foreground">
            Reposição:{" "}
            <span className="tabular-nums text-foreground">{formatarBRL(detalhe.replacement_cost_cents)}</span> por peça
          </p>
        ) : null}
      </div>
    </article>
  );
}

function pecas(ambiente: AmbienteDoInventario): number {
  return ambiente.expected_qty_total ?? ambiente.items.reduce((soma, c) => soma + c.expected_qty, 0);
}

function dataDoDocumento(): string {
  return new Intl.DateTimeFormat("pt-BR", {
    timeZone: FUSO,
    day: "numeric",
    month: "long",
    year: "numeric",
  }).format(new Date());
}

/**
 * Descrição e custo de reposição de cada bem da unidade: o inventário da
 * unidade traz a colocação (foto, nome, quantidade), o catálogo traz o resto.
 */
function detalhesDosBens(unidade: string) {
  return tentar(async () => {
    const mapa = new Map<string, Detalhe>();
    for (let page = 1; page <= PAGINAS_NO_MAXIMO; page++) {
      const { data, meta } = await apiList<Bem>("/inventory/items", {
        query: { unit_id: unidade, per_page: PAGINA_CHEIA, page },
      });
      for (const bem of data)
        mapa.set(bem.id, {
          description: bem.description,
          replacement_cost_cents: bem.replacement_cost_cents,
        });
      if (page >= meta.total_pages) break;
    }
    return mapa;
  });
}
