import { AvisosDasIntegracoes } from "@/components/integracoes/avisos";

/**
 * Layout dos tokens de API / Claude Code (MCP).
 *
 * Monta o `<Toaster/>` do módulo e dá às actions um ponto único para revalidar
 * — `revalidatePath("/(app)/app/integracoes", "layout")`.
 */
export default function IntegracoesLayout({ children }: { children: React.ReactNode }) {
  return (
    <>
      {children}
      <AvisosDasIntegracoes />
    </>
  );
}
