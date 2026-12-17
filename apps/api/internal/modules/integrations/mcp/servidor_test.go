package mcp

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/juniorsilvarc0/whitehousevillage/apps/api/internal/auth"
)

// destinoEco faz o papel do handler raiz da API: devolve o que recebeu, para o
// teste conferir o que o despacho montou.
func destinoEco(t *testing.T) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		corpo, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(struct {
			Metodo, Path, Query, Corpo, Auth, Chave string
		}{r.Method, r.URL.Path, r.URL.RawQuery, string(corpo), r.Header.Get("Authorization"), r.Header.Get("Idempotency-Key")})
	})
}

func servidorDeTeste(t *testing.T) *Servidor {
	t.Helper()
	s := NovoServidor("teste", "/api/v1", []byte(`paths:
  /contacts:
    get:
      tags: [Contatos]
      summary: Lista contatos
    post:
      tags: [Contatos]
      summary: Cria o contato
  /roles/resources:
    get:
      tags: [Perfis]
      summary: Catálogo
  /roles/{id}:
    get:
      tags: [Perfis]
      summary: Detalhe do perfil
components:
  schemas:
    X:
      type: object
`))
	s.Configurar([]Rota{
		{Metodo: "GET", Path: "/contacts", Recurso: "contacts", Acao: "ver"},
		{Metodo: "POST", Path: "/contacts", Recurso: "contacts", Acao: "criar"},
		{Metodo: "GET", Path: "/roles/resources", Recurso: "roles", Acao: "ver"},
		{Metodo: "GET", Path: "/roles/{id}", Recurso: "roles", Acao: "ver"},
		{Metodo: "POST", Path: "/auth/login", Publica: true},
		{Metodo: "POST", Path: "/auth/logout"},
		{Metodo: "GET", Path: "/auth/me"},
		{Metodo: "GET", Path: "/stream"},
		{Metodo: "POST", Path: "/mcp"},
		{Metodo: "GET", Path: "/integrations/api-tokens", Recurso: "integrations", Acao: "ver"},
	}, destinoEco(t))
	return s
}

func pedirMCP(t *testing.T, s *Servidor, corpo string) (int, string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/mcp", strings.NewReader(corpo))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer whv_teste")
	u := &auth.Usuario{ID: uuid.New(), Nome: "Ana", Email: "ana@wh.local", TokenDeAPI: uuid.New(),
		Permissoes: auth.NovoConjunto([]auth.Permissao{{Resource: "contacts", Action: "ver", Scope: "all"}})}
	req = req.WithContext(auth.WithUser(req.Context(), u))
	w := httptest.NewRecorder()
	s.ServeHTTP(w, req)
	return w.Code, w.Body.String()
}

func TestCatalogoDeixaDeForaSessaoStreamOProprioMCPEOsTokens(t *testing.T) {
	s := servidorDeTeste(t)
	var paths []string
	for _, op := range s.Catalogo().Todas() {
		paths = append(paths, op.Metodo+" "+op.Path)
	}
	got := strings.Join(paths, ",")
	for _, fora := range []string{"/auth/login", "/auth/logout", "/stream", "/mcp", "/integrations"} {
		if strings.Contains(got, fora) {
			t.Errorf("catálogo expõe %s: %s", fora, got)
		}
	}
	if !strings.Contains(got, "GET /auth/me") {
		t.Errorf("GET /auth/me deveria estar no catálogo: %s", got)
	}
}

func TestCaminhoEstaticoVenceOParametrico(t *testing.T) {
	s := servidorDeTeste(t)
	op, ok := s.Catalogo().Encontrar("get", "/roles/resources")
	if !ok || op.Path != "/roles/resources" {
		t.Fatalf("esperado /roles/resources, veio %+v", op)
	}
	op, ok = s.Catalogo().Encontrar("GET", "/roles/1b2c")
	if !ok || op.Path != "/roles/{id}" {
		t.Fatalf("esperado /roles/{id}, veio %+v", op)
	}
	if _, ok := s.Catalogo().Encontrar("GET", "/roles/1/extra"); ok {
		t.Fatal("parâmetro não pode atravessar barra")
	}
}

func TestProtocoloRespondeComoASpecManda(t *testing.T) {
	s := servidorDeTeste(t)

	status, corpo := pedirMCP(t, s, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}`)
	if status != 200 || !strings.Contains(corpo, `"protocolVersion":"2025-03-26"`) || !strings.Contains(corpo, `"instructions"`) {
		t.Fatalf("initialize: %d %s", status, corpo)
	}
	status, corpo = pedirMCP(t, s, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"1999-01-01"}}`)
	if status != 200 || !strings.Contains(corpo, `"protocolVersion":"`+VersoesSuportadas[0]+`"`) {
		t.Fatalf("versão desconhecida deveria cair na mais nova: %s", corpo)
	}

	if status, corpo = pedirMCP(t, s, `{"jsonrpc":"2.0","method":"notifications/initialized"}`); status != http.StatusAccepted || corpo != "" {
		t.Fatalf("notificação: %d %q", status, corpo)
	}
	if _, corpo = pedirMCP(t, s, `{"jsonrpc":"2.0","id":"a","method":"nao/existe"}`); !strings.Contains(corpo, `-32601`) {
		t.Fatalf("método desconhecido: %s", corpo)
	}
	if _, corpo = pedirMCP(t, s, `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"inventada"}}`); !strings.Contains(corpo, `-32602`) {
		t.Fatalf("ferramenta desconhecida: %s", corpo)
	}
	// Campo que o JSON-RPC não tem é recusado, como em qualquer rota da API.
	if status, _ = pedirMCP(t, s, `{"jsonrpc":"2.0","id":3,"method":"ping","extra":1}`); status != http.StatusUnprocessableEntity {
		t.Fatalf("campo desconhecido no envelope: %d", status)
	}
}

func TestExecutarRepassaCredencialQueryEChaveDeIdempotencia(t *testing.T) {
	s := servidorDeTeste(t)
	_, corpo := pedirMCP(t, s, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"executar_operacao","arguments":{
		"metodo":"post","caminho":"/api/v1/contacts/","query":{"tag":["a","b"],"page":2,"ativo":true},
		"corpo":{"name":"Ana"}}}}`)

	for _, esperado := range []string{
		`HTTP 201 Created`,
		`\"Path\": \"/api/v1/contacts\"`,
		`ativo=true`, `page=2`, `tag=a`, `tag=b`,
		`\"Auth\": \"Bearer whv_teste\"`,
		`idempotency_key gerada`,
	} {
		if !strings.Contains(corpo, esperado) {
			t.Errorf("faltou %s em:\n%s", esperado, corpo)
		}
	}
}

func TestExecutarRecusaCaminhoForaDoCatalogoEQueryAninhada(t *testing.T) {
	s := servidorDeTeste(t)
	for _, args := range []string{
		`{"metodo":"GET","caminho":"/integrations/api-tokens"}`,
		`{"metodo":"GET","caminho":"/contacts?x=1"}`,
		`{"metodo":"GET","caminho":"/roles/{id}"}`,
		`{"metodo":"GET","caminho":"/contacts","query":{"f":{"a":1}}}`,
		`{"metodo":"GET","caminho":"/contacts","corpo":{"a":1}}`,
	} {
		_, corpo := pedirMCP(t, s, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"executar_operacao","arguments":`+args+`}}`)
		if !strings.Contains(corpo, `"isError":true`) || strings.Contains(corpo, "HTTP 201") {
			t.Errorf("%s deveria ser recusado sem chegar à API: %s", args, corpo)
		}
	}
}

func TestListarMarcaOQueOUsuarioNaoPode(t *testing.T) {
	s := servidorDeTeste(t)
	_, corpo := pedirMCP(t, s, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"listar_operacoes","arguments":{"tag":"contatos"}}}`)
	if !strings.Contains(corpo, `POST   /contacts — Cria o contato [contacts:criar — você NÃO tem]`) ||
		!strings.Contains(corpo, `GET    /contacts — Lista contatos [contacts:ver]\n`) {
		t.Fatalf("lista: %s", corpo)
	}
	_, corpo = pedirMCP(t, s, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"listar_operacoes","arguments":{"apenas_permitidas":true,"tag":"Contatos"}}}`)
	if strings.Contains(corpo, "POST") {
		t.Fatalf("apenas_permitidas deixou passar o que não pode: %s", corpo)
	}
}
