package services

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// empleoDocs es Empleo_API + catalogo con documentos en memoria. Estados:
// 1 pendiente, 2 verificado, 3 rechazado. Tipos: 10 foto, 11 antecedentes.
type empleoDocs struct {
	mu   sync.Mutex
	docs map[int]map[string]any
}

func (e *empleoDocs) servir(w http.ResponseWriter, r *http.Request) {
	e.mu.Lock()
	defer e.mu.Unlock()
	var data any = []any{}
	ruta := strings.TrimPrefix(r.URL.Path, "/v1/")
	switch {
	case ruta == "estados":
		data = []any{
			map[string]any{"Id": 1, "Contexto": "documento", "Nombre": "pendiente"},
			map[string]any{"Id": 2, "Contexto": "documento", "Nombre": "verificado"},
			map[string]any{"Id": 3, "Contexto": "documento", "Nombre": "rechazado"},
		}
	case ruta == "tipos":
		data = []any{
			map[string]any{"Id": 10, "Contexto": "documento_usuario", "Nombre": "foto"},
			map[string]any{"Id": 11, "Contexto": "documento_usuario", "Nombre": "antecedentes"},
		}
	case ruta == "documentos_usuario" && r.Method == http.MethodPost:
		var c map[string]any
		_ = json.NewDecoder(r.Body).Decode(&c)
		c["Id"] = len(e.docs) + 1
		e.docs[len(e.docs)+1] = c
		data = c
	case ruta == "documentos_usuario":
		l := []any{}
		filtro := r.URL.Query().Get("query")
		for i := 1; i <= len(e.docs); i++ {
			d := e.docs[i]
			ok := d["Activo"] == true
			for _, par := range strings.Split(filtro, ",") {
				k, v, _ := strings.Cut(par, ":")
				if k != "Activo" && k != "" && strconv.Itoa(int(num(d[k]))) != v {
					ok = false
				}
			}
			if ok {
				l = append(l, d)
			}
		}
		data = l
	case strings.HasPrefix(ruta, "documentos_usuario/"):
		id, _ := strconv.Atoi(strings.TrimPrefix(ruta, "documentos_usuario/"))
		if r.Method == http.MethodPut {
			var c map[string]any
			_ = json.NewDecoder(r.Body).Decode(&c)
			e.docs[id] = c
		}
		data = e.docs[id]
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "status": 200, "data": data})
}

func num(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case int:
		return float64(n)
	}
	return -1
}

func nuevoPerfilDocs(t *testing.T, docs map[int]map[string]any) (*PerfilEmpleado, *empleoDocs) {
	for id, d := range docs {
		d["Id"] = id
	}
	e := &empleoDocs{docs: docs}
	srv := httptest.NewServer(http.HandlerFunc(e.servir))
	t.Cleanup(srv.Close)
	cli := NuevoClienteUpstream("empleo", srv.URL, 5*time.Second)
	return NuevoPerfilEmpleado(cli, NuevoCatalogo(cli, time.Minute)), e
}

func doc(usuario, tipo, estado int) map[string]any {
	return map[string]any{"IdUsuarios": usuario, "IdTipo": tipo, "IdEstado": estado, "UrlArchivo": "http://mid/archivos/documentos/x.pdf", "Activo": true}
}

// MID#37: cola de pendientes, rechazo con motivo, aprobacion con fecha y sin
// segunda decision sobre un documento ya revisado.
func TestRevisionAdministrativaDeDocumentos(t *testing.T) {
	ctx := context.Background()
	s, e := nuevoPerfilDocs(t, map[int]map[string]any{1: doc(4, 10, 1), 2: doc(5, 11, 1), 3: doc(6, 10, 2)})

	cola, err := s.DocumentosPorEstado(ctx, "")
	if err != nil || len(cola) != 2 || cola[0].ID != "1" || cola[0].UsuarioID != "4" {
		t.Fatalf("cola de pendientes: %+v %v", cola, err)
	}
	if !strings.Contains(cola[0].ArchivoURL, "/api/archivos/") {
		t.Fatalf("la cola debe dar la url con sesion: %s", cola[0].ArchivoURL)
	}

	if _, err := s.RevisarDocumento(ctx, "1", "rechazado", ""); err == nil {
		t.Fatal("rechazar sin motivo debe dar 400")
	}
	r, err := s.RevisarDocumento(ctx, "1", "rechazado", "La foto no es legible")
	if err != nil || r.Estado != "rechazado" || e.docs[1]["Notas"] != "La foto no es legible" {
		t.Fatalf("rechazo: %+v %v %v", r, err, e.docs[1])
	}
	if _, err := s.RevisarDocumento(ctx, "1", "verificado", ""); err == nil {
		t.Fatal("un documento ya revisado no se vuelve a decidir")
	}
	if _, err := s.RevisarDocumento(ctx, "2", "verificado", ""); err != nil || e.docs[2]["VerificadoEn"] == nil {
		t.Fatalf("aprobacion con fecha: %v %v", err, e.docs[2])
	}
	if _, err := s.RevisarDocumento(ctx, "2", "otro", "x"); err == nil {
		t.Fatal("decision desconocida")
	}
}

// Segunda carga del mismo tipo: retira la pendiente o rechazada y conserva
// la verificada.
func TestSegundaCargaReemplazaPendienteYConservaVerificada(t *testing.T) {
	ctx := context.Background()
	s, e := nuevoPerfilDocs(t, map[int]map[string]any{1: doc(4, 10, 3), 2: doc(4, 10, 2), 3: doc(4, 11, 1)})
	if _, err := s.SubirDocumento(ctx, "4", "foto", "http://mid/api/archivos/documentos/nuevo.pdf"); err != nil {
		t.Fatal(err)
	}
	if e.docs[1]["Activo"] != false || e.docs[2]["Activo"] != true || e.docs[3]["Activo"] != true || e.docs[4]["Activo"] != true {
		t.Fatalf("estado tras la segunda carga: %v", e.docs)
	}
}

// Front#99: la hoja de vida ya no se sube como documento de verificacion.
func TestDocumentoHojaDeVidaNoSeAdmite(t *testing.T) {
	s, e := nuevoPerfilDocs(t, map[int]map[string]any{})
	if _, err := s.SubirDocumento(context.Background(), "4", "hoja_vida", "http://mid/api/archivos/documentos/x.pdf"); err == nil {
		t.Fatal("el tipo hoja_vida debe rechazarse")
	}
	if len(e.docs) != 0 {
		t.Fatal("no debe registrar nada")
	}
}
