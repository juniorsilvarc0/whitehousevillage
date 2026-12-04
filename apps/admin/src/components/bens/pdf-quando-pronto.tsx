"use client";

import * as React from "react";
import { FileDown, LoaderCircle } from "lucide-react";

import { Button } from "@/components/ui/button";

/** Quanto esperar as fotos antes de abrir a janela do PDF mesmo assim. */
const ESPERA_MAXIMA_MS = 20_000;

/**
 * "Baixar PDF" do relatório do inventário.
 *
 * O PDF é o do navegador (o contrato não gera PDF no servidor). O que este botão
 * resolve é a pressa: a janela de impressão aberta antes das fotos chegarem
 * sai com buracos no lugar delas. Então ele espera cada `<img>` do relatório
 * terminar (ou falhar) e só depois chama `window.print()`. Com `automatico`,
 * faz isso sozinho ao abrir — é o que o botão "Gerar PDF" do inventário pede.
 */
export function PdfQuandoPronto({ automatico = false }: { automatico?: boolean }) {
  const [carregando, setCarregando] = React.useState(true);
  const jaAbriu = React.useRef(false);

  React.useEffect(() => {
    let vivo = true;
    const fotos = Array.from(document.querySelectorAll<HTMLImageElement>("img[data-relatorio]"));
    const pendentes = fotos
      .filter((img) => !img.complete)
      .map(
        (img) =>
          new Promise<void>((resolve) => {
            img.addEventListener("load", () => resolve(), { once: true });
            img.addEventListener("error", () => resolve(), { once: true });
          }),
      );
    const limite = new Promise<void>((resolve) => setTimeout(resolve, ESPERA_MAXIMA_MS));

    void Promise.race([Promise.all(pendentes), limite]).then(() => {
      if (!vivo) return;
      setCarregando(false);
      if (automatico && !jaAbriu.current) {
        jaAbriu.current = true;
        // Um quadro para o navegador pintar as últimas fotos antes da janela.
        requestAnimationFrame(() => window.print());
      }
    });
    return () => {
      vivo = false;
    };
  }, [automatico]);

  return (
    <Button onClick={() => window.print()} disabled={carregando}>
      {carregando ? <LoaderCircle className="animate-spin" aria-hidden="true" /> : <FileDown aria-hidden="true" />}
      {carregando ? "Carregando as fotos…" : "Baixar PDF"}
    </Button>
  );
}
