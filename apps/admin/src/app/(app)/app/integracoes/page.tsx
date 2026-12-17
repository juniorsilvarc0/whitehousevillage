import { Suspense } from "react";
import { KeyRound } from "lucide-react";

import { Paginacao, parametrosDe } from "@/components/bens/paginacao";
import { EmitirToken } from "@/components/integracoes/emitir-token";
import { FiltrosDosTokens } from "@/components/integracoes/filtros";
import { ListaDeTokens } from "@/components/integracoes/lista-de-tokens";
import { EstadoDeErro, EstadoVazio, SemAcesso } from "@/components/layout/estados";
import { CabecalhoDeTela, Nota, Tela } from "@/components/layout/tela";
import { requireSession } from "@/lib/auth/session";
import { listarTokens, pessoasParaToken } from "@/lib/integracoes/api";
import { lerFiltros, temFiltro, type ParametrosCrus } from "@/lib/integracoes/filtros";
import { CAMINHO_DAS_INTEGRACOES } from "@/lib/integracoes/mensagens";
import { permissoesDasIntegracoes } from "@/lib/integracoes/permissoes";

export const metadata = { title: "Integrações" };

/**
 * Tokens de API / Claude Code (MCP).
 *
 * Um token `whv_…` é a credencial de uma **pessoa** para máquinas: quem o
 * apresenta age como ela, com a matriz do perfil dela relida a cada pedido. É
 * com ele que o Claude Code de quem opera se conecta ao `/api/v1/mcp` e
 * cadastra, consulta, edita e exclui pelo chat — sob as mesmas permissões,
 * validações e auditoria do painel (`docs/integracao.md` §6a).
 *
 * O segredo aparece uma vez, no modal de emissão, e não passa por esta página:
 * a lista só conhece o prefixo.
 *
 * As pessoas do seletor "agir como" e do filtro vêm de `GET /users`
 * (`users:ver`); sem essa permissão, o token é sempre de quem emite.
 */
export default async function IntegracoesPage({ searchParams }: { searchParams: Promise<ParametrosCrus> }) {
  const { user, permissions } = await requireSession();
  const permissoes = permissoesDasIntegracoes(permissions);
  if (!permissoes.ver) return <SemAcesso recurso="integrations" />;

  const cru = await searchParams;
  const { filtros, avisos } = lerFiltros(cru);

  const [lista, pessoas] = await Promise.all([
    listarTokens(filtros),
    permissoes.escolherPessoa ? pessoasParaToken() : Promise.resolve(null),
  ]);
  const listaDePessoas = pessoas?.ok ? pessoas.data : null;
  const filtrado = temFiltro(filtros);

  // Uma instância só, no cabeçalho: o modal guarda o segredo recém-emitido, e
  // não pode desmontar quando a lista deixa de estar vazia.
  const emitir = permissoes.criar ? <EmitirToken eu={{ id: user.id, name: user.name }} pessoas={listaDePessoas} /> : null;

  return (
    <Tela>
      <CabecalhoDeTela
        titulo="Integrações"
        descricao={
          <>
            Tokens de API para conectar o <strong>Claude Code</strong> ao gestor. Com um token, o Claude de quem opera
            cadastra clientes, reservas e o resto pelo chat — com as permissões da pessoa do token, e tudo registrado.
          </>
        }
        acoes={emitir}
      />

      <Nota>
        Trate o token como uma senha: quem tem o token age como a pessoa dele. Prefira <strong>só leitura</strong> e
        uma <strong>validade</strong> quando der, e revogue o que não estiver mais em uso — o acesso cai na hora.
      </Nota>

      <Suspense fallback={<div className="h-16" />}>
        <FiltrosDosTokens pessoas={listaDePessoas} />
      </Suspense>

      {avisos.length > 0 ? <Nota variante="atencao">{avisos.join(" ")}</Nota> : null}
      {permissoes.escolherPessoa && pessoas && !pessoas.ok ? (
        <Nota variante="atencao">
          A lista de pessoas não carregou, então o token novo só pode ser emitido para você mesmo.
        </Nota>
      ) : null}

      {!lista.ok ? (
        <EstadoDeErro
          code={lista.code}
          titulo="Não foi possível carregar os tokens"
          detalhe={lista.code === "NOT_FOUND" ? "Esta parte do sistema pode ainda não estar no ar." : undefined}
        />
      ) : lista.data.data.length === 0 ? (
        <EstadoVazio
          icone={KeyRound}
          titulo={filtrado ? "Nenhum token com esse recorte" : "Nenhum token emitido"}
          descricao={
            filtrado ? (
              <>Troque a situação para “Todos” ou limpe o filtro de pessoa.</>
            ) : permissoes.criar ? (
              <>Use “Emitir token”, no alto da tela, e siga o passo a passo para ligar o Claude Code ao gestor.</>
            ) : (
              <>Quando a gestão emitir um token, ele aparece aqui.</>
            )
          }
        />
      ) : (
        <>
          <ListaDeTokens tokens={lista.data.data} podeEditar={permissoes.editar} podeRevogar={permissoes.excluir} />
          <Paginacao
            meta={lista.data.meta}
            caminho={CAMINHO_DAS_INTEGRACOES}
            parametros={parametrosDe(cru)}
            substantivo={["token", "tokens"]}
          />
        </>
      )}
    </Tela>
  );
}
