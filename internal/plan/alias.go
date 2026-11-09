// SPDX-License-Identifier: Apache-2.0

package plan

import "strings"

// Las claves del plan estan en ingles. Las de las versiones anteriores (en
// espanol) se siguen aceptando: un plan escrito para v0.3 corre igual. Si un plan
// trae las dos, gana la inglesa.

var aliasExactos = map[string]string{
	"proveedor.dsp":                 "provider.dsp",
	"proveedor.id":                  "provider.id",
	"proveedor.dsp_tck":             "provider.dsp_tck",
	"proveedor.dsp_base":            "provider.dsp_base",
	"consumidor.id":                 "consumer.id",
	"consumidor.conductor":          "consumer.driver",
	"consumidor.gestion":            "consumer.management",
	"transferencia.dataset":         "transfer.dataset",
	"transferencia.tipo":            "transfer.type",
	"transferencia.edr":             "transfer.edr",
	"transferencia.datos":           "transfer.data",
	"esperado.bytes":                "expected.bytes",
	"esperado.sha256":               "expected.sha256",
	"esperado.contiene":             "expected.contains",
	"esperado.semilla":              "expected.seed",
	"espera.intentos":               "wait.attempts",
	"espera.ms":                     "wait.ms",
	"tck.publica":                   "tck.public",
	"tck.escucha":                   "tck.listen",
	"tck.destinos_push":             "tck.push_destinations",
	"emisor.did":                    "issuer.did",
	"emisor.definiciones":           "issuer.definitions",
	"emisor.alta.url":               "issuer.registration.url",
	"emisor.alta.oauth.url":         "issuer.registration.oauth.url",
	"emisor.alta.oauth.cliente":     "issuer.registration.oauth.client",
	"emisor.alta.oauth.secreto":     "issuer.registration.oauth.secret",
	"emisor.alta":                   "issuer.registration",
	"contraparte.dataset":           "counterpart.dataset",
	"contraparte.formato":           "counterpart.format",
	"identidad.did_http":            "identity.did_http",
	"reescrituras":                  "rewrites",
	"red.dominio_busqueda":          "network.search_domain",
	"push.destino":                  "push.destination",
	"push.url":                      "push.url",
	"push.metodo":                   "push.method",
	"push.camino":                   "push.path",
	"participante.did":              "participant.did",
	"guiado.espera_s":               "guided.wait_s",
	"sandbox.activo":                "sandbox.enabled",
	"proveedor_tck.exige":           "tck_provider.requires",
	"proveedor_tck.formatos":        "tck_provider.formats",
	"proveedor_tck.emisores":        "tck_provider.issuers",
	"proveedor_tck.bytes":           "tck_provider.bytes",
	"proveedor_tck.compat_edc_push": "tck_provider.edc_push_compat",
}

// Prefijos: lo que va detras (el nombre de una cabecera) se conserva tal cual.
var aliasPrefijos = map[string]string{
	"consumidor.cabeceras.":        "consumer.headers.",
	"transferencia.destino.":       "transfer.destination.",
	"emisor.alta.oauth.":           "issuer.registration.oauth.",
	"emisor.alta.cabeceras.":       "issuer.registration.headers.",
	"push.cabeceras.":              "push.headers.",
	"transferencia.edr.cabeceras.": "transfer.edr.headers.",
}

var aliasNiveles = map[string]string{
	"protocolo":   "protocol",
	"identidad":   "identity",
	"contraparte": "consumer",
	"proveedor":   "provider",
	"interop":     "interop",
	"integridad":  "integrity",
}

// Normaliza traduce una clave antigua a la actual. Las que no conoce no cambian.
func Normaliza(clave string) string {
	if n, ok := aliasExactos[clave]; ok {
		return n
	}
	mejor := ""
	for viejo := range aliasPrefijos {
		if strings.HasPrefix(clave, viejo) && len(viejo) > len(mejor) {
			mejor = viejo
		}
	}
	if mejor != "" {
		return aliasPrefijos[mejor] + strings.TrimPrefix(clave, mejor)
	}
	return clave
}

func normalizaNivel(n string) string {
	if x, ok := aliasNiveles[n]; ok {
		return x
	}
	return n
}
