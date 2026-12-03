package services

import (
	"context"
	"strconv"
)

// Privacidad: la fuente de verdad de «Perfil publico» y «Aparecer en
// busquedas» es usuarios.configuraciones, la tabla que guarda la pantalla de
// Configuracion. Las columnas parecidas de core.usuarios y
// empleo.perfiles_empleado no se consultan para esto.

// ConPrivacidad activa el filtro de privacidad sobre Usuarios_Api. Sin el,
// el buscador y la ficha no consultan las preferencias (solo pruebas).
func (s *Empleados) ConPrivacidad(usuarios *ClienteUpstream) *Empleados {
	s.usuarios = usuarios
	return s
}

// ocultos son los usuarios que no deben salir en el buscador ni en destacados:
// perfil no publico o «Aparecer en busquedas» desactivado.
func (s *Empleados) ocultos(ctx context.Context) (map[int]bool, error) {
	out := map[int]bool{}
	if s.usuarios == nil {
		return out, nil
	}
	var privados, sinBusqueda []filaConfiguracion
	leer := func(campo string, destino *[]filaConfiguracion) func() error {
		return func() error {
			o := &OpcionesUpstream{Query: map[string][]string{}}
			o.Query.Set("query", QueryBeego(map[string]string{campo: "false"}))
			o.Query.Set("limit", "5000")
			return s.usuarios.Get(ctx, "configuraciones", o, destino)
		}
	}
	if err := EnParalelo(leer("PerfilPublico", &privados), leer("AparecerBusquedas", &sinBusqueda)); err != nil {
		return nil, err
	}
	for _, f := range append(privados, sinBusqueda...) {
		out[f.IdUsuarios] = true
	}
	return out, nil
}

// puedeVer decide si visor (id de usuario, "" si es anonimo) puede abrir la
// ficha del empleado id. Con perfil publico, todos. Con perfil privado, solo
// el propio usuario y quien tiene con el una postulacion a sus ofertas o una
// contratacion: necesitan la ficha para decidir o seguir el servicio.
func (s *Empleados) puedeVer(ctx context.Context, id int, visor string) (bool, error) {
	if s.usuarios == nil {
		return true, nil
	}
	var cfg []filaConfiguracion
	o := &OpcionesUpstream{Query: map[string][]string{}}
	o.Query.Set("query", QueryBeego(map[string]string{"IdUsuarios": strconv.Itoa(id)}))
	o.Query.Set("limit", "1")
	if err := s.usuarios.Get(ctx, "configuraciones", o, &cfg); err != nil {
		return false, err
	}
	if len(cfg) == 0 || cfg[0].PerfilPublico {
		return true, nil
	}
	v, err := strconv.Atoi(visor)
	if err != nil || v <= 0 {
		return false, nil
	}
	if v == id {
		return true, nil
	}
	return s.tienenRelacion(ctx, v, id)
}

// tienenRelacion dice si el empleador tiene una contratacion con el empleado
// o una postulacion suya en alguna de sus ofertas.
func (s *Empleados) tienenRelacion(ctx context.Context, empleador, empleado int) (bool, error) {
	var contr []filaContratacion
	o := &OpcionesUpstream{Query: map[string][]string{}}
	o.Query.Set("query", QueryBeego(map[string]string{"IdEmpleador": strconv.Itoa(empleador), "IdEmpleado": strconv.Itoa(empleado)}))
	o.Query.Set("limit", "1")
	if err := s.empleo.Get(ctx, "contrataciones", o, &contr); err != nil {
		return false, err
	}
	if len(contr) > 0 {
		return true, nil
	}
	var posts []filaPostulacion
	var ofertas []struct {
		Id int `json:"Id"`
	}
	err := EnParalelo(
		func() error {
			o := &OpcionesUpstream{Query: map[string][]string{}}
			o.Query.Set("query", QueryBeego(map[string]string{"IdEmpleado": strconv.Itoa(empleado)}))
			o.Query.Set("limit", "500")
			return s.empleo.Get(ctx, "postulaciones", o, &posts)
		},
		func() error {
			o := &OpcionesUpstream{Query: map[string][]string{}}
			o.Query.Set("query", QueryBeego(map[string]string{"IdEmpleador": strconv.Itoa(empleador)}))
			o.Query.Set("limit", "500")
			return s.empleo.Get(ctx, "ofertas", o, &ofertas)
		},
	)
	if err != nil {
		return false, err
	}
	mias := map[int]bool{}
	for _, f := range ofertas {
		mias[f.Id] = true
	}
	for _, p := range posts {
		if p.IdOfertas != nil && mias[p.IdOfertas.Id] {
			return true, nil
		}
	}
	return false, nil
}

// verificadoPorDocumentos: la cuenta esta verificada si un documento suyo fue
// aprobado. Antes salia de core.usuarios.perfil_publico, que no tiene que ver.
func (p *PerfilRegistro) Verificado(ctx context.Context, idUsuario int) bool {
	if p == nil || p.cat == nil {
		return false
	}
	idEstado, err := p.cat.IDEstado(ctx, "documento", "verificado")
	if err != nil {
		return false
	}
	var filas []struct {
		Id int `json:"Id"`
	}
	o := &OpcionesUpstream{Query: map[string][]string{}}
	o.Query.Set("query", QueryBeego(map[string]string{
		"IdUsuarios": strconv.Itoa(idUsuario), "IdEstado": strconv.Itoa(idEstado), "Activo": "true"}))
	o.Query.Set("limit", "1")
	return p.empleo.Get(ctx, "documentos_usuario", o, &filas) == nil && len(filas) > 0
}
