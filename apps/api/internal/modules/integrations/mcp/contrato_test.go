package mcp

import (
	"strings"
	"testing"

	"github.com/juniorsilvarc0/whitehousevillage/apps/api/openapi"
)

// O leitor por indentação acha as operações do contrato de verdade, com
// resumo, tags e os componentes que cada uma cita. Se o formato do arquivo
// mudar, este teste é quem avisa — antes de o agente passar a receber
// descrições vazias.
func TestContratoRealIndexaOperacoesEComponentes(t *testing.T) {
	c := LerContrato(openapi.Documento)
	if len(c.operacoes) < 100 {
		t.Fatalf("só %d operações lidas do contrato — o leitor ficou defasado do formato", len(c.operacoes))
	}

	resumo, tags := c.Resumo("GET", "/users")
	if resumo == "" || len(tags) == 0 || tags[0] != "Usuários" {
		t.Fatalf("GET /users: resumo=%q tags=%v", resumo, tags)
	}

	desc, ok := c.Descrever("POST", "/roles")
	if !ok {
		t.Fatal("POST /roles não encontrado")
	}
	if !strings.Contains(desc, "requestBody") {
		t.Fatalf("descrição sem requestBody:\n%s", desc)
	}

	desc, _ = c.Descrever("GET", "/roles")
	if !strings.Contains(desc, "# schemas/Perfil") || !strings.Contains(desc, "# schemas/Paginacao") {
		t.Fatalf("componentes citados não resolvidos:\n%s", desc)
	}
}

func TestDescricaoNuncaPassaDoLimite(t *testing.T) {
	c := LerContrato(openapi.Documento)
	for chave := range c.operacoes {
		partes := strings.SplitN(chave, " ", 2)
		desc, _ := c.Descrever(partes[0], partes[1])
		// O limite corta entre componentes; um componente sozinho pode passar
		// um pouco, nunca o dobro.
		if len(desc) > 2*limiteDaDescricao {
			t.Errorf("%s: descrição com %d bytes", chave, len(desc))
		}
	}
}
