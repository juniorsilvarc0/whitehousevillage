"use client";

import { Toaster, toast } from "sonner";

/**
 * O canal de aviso dos tokens de API. O `<Toaster/>` é montado pelo layout do
 * módulo, como nos outros módulos: a casca não monta nenhum.
 *
 * **O segredo nunca passa por aqui.** Toast é texto que some sozinho e que
 * leitor de tela lê em voz alta; o token aparece só no modal de exibição única.
 */
export function AvisosDasIntegracoes() {
  return (
    <Toaster
      position="top-center"
      richColors
      closeButton
      offset="calc(var(--app-chrome-top) + env(safe-area-inset-top))"
      toastOptions={{ classNames: { toast: "font-sans" } }}
    />
  );
}

export function notificarSucesso(titulo: string, descricao?: string): void {
  toast.success(titulo, descricao ? { description: descricao } : undefined);
}
