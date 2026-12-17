// Package openapi embute o contrato no binário.
//
// O servidor MCP (internal/modules/integrations/mcp) descreve cada operação ao
// agente a partir DESTE arquivo — o mesmo que o teste de contrato compara com a
// tabela de rotas. Embutir, e não ler do disco, porque a imagem de produção é
// distroless e não carrega o repositório.
package openapi

import _ "embed"

// Documento é o openapi.yaml, byte a byte.
//
//go:embed openapi.yaml
var Documento []byte
