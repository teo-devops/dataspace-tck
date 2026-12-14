// La pagina del TCK: un asistente que construye el plan (el mismo JSON que
// `dstck run -plan`) y lo lanza contra la API. No guarda nada: ni planes, ni
// permisos, ni resultados salen de la memoria de esta pestana.
"use strict";

const $ = (s, r = document) => r.querySelector(s);

// h("div", {class: "x", onclick: f}, hijo, "texto") — sin innerHTML: todo lo que
// llega del servidor o de la persona entra como texto.
function h(tag, attrs, ...hijos) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v === undefined || v === null || v === false) continue;
    if (k.startsWith("on")) el.addEventListener(k.slice(2), v);
    else if (k === "class") el.className = v;
    else el.setAttribute(k, v === true ? "" : v);
  }
  for (const c of hijos.flat()) if (c !== null && c !== undefined && c !== false) el.append(c.nodeType ? c : String(c));
  return el;
}

// Iconos dibujados (trazo 1.75, caja 16): nada de glifos unicode como iconos.
const TRAZOS = {
  ok: "M3.5 8.5l3 3 6-7",
  ko: "M4.5 4.5l7 7M11.5 4.5l-7 7",
  menos: "M4 8h8",
  reloj: "M8 4.5V8l2.2 1.6M14 8A6 6 0 1 1 2 8a6 6 0 0 1 12 0Z",
  persona: "M8 7.8a2.6 2.6 0 1 0 0-5.2 2.6 2.6 0 0 0 0 5.2ZM2.8 13.6c.7-2.4 2.7-3.7 5.2-3.7s4.5 1.3 5.2 3.7",
  copia: "M5.5 5.5V3.8c0-.7.6-1.3 1.3-1.3h5.4c.7 0 1.3.6 1.3 1.3v5.4c0 .7-.6 1.3-1.3 1.3H10.5M3.8 5.5h5.4c.7 0 1.3.6 1.3 1.3v5.4c0 .7-.6 1.3-1.3 1.3H3.8c-.7 0-1.3-.6-1.3-1.3V6.8c0-.7.6-1.3 1.3-1.3Z",
  baja: "M8 2.5v8M4.8 7.5L8 10.7l3.2-3.2M3 13.5h10",
  escudo: "M8 1.8l5 2v4c0 3-2.2 5.3-5 6.4C5.2 13.1 3 10.8 3 7.8v-4l5-2ZM5.6 8l1.7 1.7 3.2-3.4",
};
function ic(nombre) {
  const ns = "http://www.w3.org/2000/svg";
  const svg = document.createElementNS(ns, "svg");
  svg.setAttribute("viewBox", "0 0 16 16"); svg.setAttribute("class", "ic"); svg.setAttribute("aria-hidden", "true");
  const p = document.createElementNS(ns, "path");
  p.setAttribute("d", TRAZOS[nombre]); p.setAttribute("fill", "none"); p.setAttribute("stroke", "currentColor");
  p.setAttribute("stroke-width", "1.75"); p.setAttribute("stroke-linecap", "round"); p.setAttribute("stroke-linejoin", "round");
  svg.append(p);
  return svg;
}

const estado = {
  servicio: {}, casos: [], modo: null, did: "", permiso: null, reto: null,
  valores: {},                 // lo escrito en cada formulario, por modo
  fuente: null, reloj: null,   // la ejecucion en curso
};

// ---------------------------------------------------------------- modos

const MODOS = {
  protocolo: {
    titulo: "Does my connector speak DSP?",
    texto: "Anonymous probe of your DSP endpoint: protocol version, catalog and answers to invalid messages. No identity needed.",
    casos: c => c.Nivel === "protocol",
    identidad: false, requiere: [], sentido: "izq",
  },
  sandbox: {
    titulo: "Test credentials",
    texto: "Your IdentityHub requests credentials from the TCK sandbox issuer (DCP, Credential Issuance). Start here if your connector is not in any data space yet.",
    casos: c => c.ID.startsWith("SBX:"),
    identidad: true, requiere: ["publica", "sandbox"], sentido: "der",
  },
  contraparte: {
    titulo: "Test my provider",
    texto: "The TCK, with an identity of its own, presents itself with DCP, requests your catalog, negotiates a contract and downloads the dataset.",
    casos: c => /^(IDN|CON):/.test(c.ID),
    identidad: true, requiere: ["publica"], sentido: "izq",
  },
  proveedor: {
    titulo: "Test my consumer",
    texto: "The TCK publishes a synthetic dataset; your connector finds it, negotiates it and downloads it, and the TCK checks that it arrives complete.",
    casos: c => /^(IDN|PRV):/.test(c.ID),
    identidad: true, requiere: ["publica"], sentido: "der",
  },
};

const FALTA = {
  publica: "This deployment has no public URL (serve -public): the TCK cannot have an identity of its own.",
  sandbox: "This deployment does not serve the sandbox issuer (serve -sandbox).",
};

function falta(m) {
  for (const r of MODOS[m].requiere) {
    if (r === "publica" && !estado.servicio.public) return FALTA.publica;
    if (r === "sandbox" && !estado.servicio.sandbox) return FALTA.sandbox;
  }
  return "";
}

function pintaModos() {
  const cont = $("#modos");
  cont.replaceChildren();
  for (const [id, m] of Object.entries(MODOS)) {
    const no = falta(id);
    const ids = estado.casos.filter(m.casos).map(c => c.ID);
    // Quien inicia la conversacion: la flecha va del que pregunta al que responde.
    const mini = h("span", { class: "mini", "aria-hidden": "true" },
      h("span", { class: "p tu" }, h("i"), "you"), h("span", { class: `f ${m.sentido}` }), h("span", { class: "p tck" }, h("i"), "TCK"));
    cont.append(h("button", {
      class: "modo", type: "button", "aria-disabled": no ? "true" : null,
      onclick: () => { if (!no) eligeModo(id); },
    }, mini, h("span", {}, h("strong", {}, m.titulo), h("span", { class: "txt" }, m.texto), no && h("span", { class: "no" }, no)),
      h("span", { class: "ids" }, ids.length ? `${ids.length} ${ids.length === 1 ? "case" : "cases"}\n${ids.length === 1 ? ids[0] : `${ids[0]} – ${ids[ids.length - 1]}`}` : "")));
  }
}

function eligeModo(id) {
  estado.modo = id;
  estado.valores[id] ??= {};
  irA(MODOS[id].identidad ? 2 : 3);
}

// ---------------------------------------------------------------- pasos

function irA(n) {
  if (n > 1 && !estado.modo) n = 1;
  if (n === 2 && !MODOS[estado.modo].identidad) n = 1;
  estado.paso = n;
  compacta();
  document.querySelectorAll("[data-panel]").forEach(p => p.hidden = p.dataset.panel !== String(n));
  document.querySelectorAll("#pasos li").forEach(li => {
    const p = Number(li.dataset.paso);
    li.className = p === n ? "actual" : p < n ? "hecho" : "";
    if (p === 2 && estado.modo && !MODOS[estado.modo].identidad) li.className = "saltado";
    li.querySelector(".marcador").replaceChildren(li.className === "hecho" ? ic("ok") : String(p));
  });
  if (n === 2) pintaControl();
  if (n === 3) pintaConfig();
  window.scrollTo({ top: 0, behavior: "smooth" });
}

// ---------------------------------------------------------------- identidad

const didValido = d => /^did:web:[^\s]+$/.test(d);

function pintaControl() {
  const cont = $("#control");
  const did = $("#did").value.trim();
  cont.replaceChildren();
  const listo = didValido(did) && (!estado.servicio.proof_of_control || (estado.permiso && estado.permiso.did === did));
  $("#a-config").disabled = !listo;
  if (did && !didValido(did)) {
    cont.append(h("p", { class: "error" }, "Only did:web for now: did:web:<host>[:path]."));
    return;
  }
  // Un signo al final casi siempre viene de copiar el DID de una frase, y el
  // proveedor lo rechaza con un 401 sin explicacion (va en `aud` del token).
  if (/[.,;:)\]»"']$/.test(did)) {
    $("#a-config").disabled = true;
    cont.append(h("p", { class: "error" }, `Your DID ends in «${did.slice(-1)}». Did it slip in when copying? A DID has no trailing punctuation.`));
    return;
  }
  if (!estado.servicio.proof_of_control) {
    cont.append(h("p", { class: "nota" }, "This deployment does not require proof of control (it is a private lab deployment). The DID is enough."));
    return;
  }
  if (estado.permiso && estado.permiso.did === did) {
    cont.append(h("div", { class: "permiso" }, ic("escudo"), h("div", {},
      h("strong", {}, "Control proven"), ` via ${estado.permiso.method}. `,
      "The plan may point to ", h("span", { class: "mono" }, estado.permiso.hosts.join(", ")),
      ` and their subdomains. Expires at ${hora(estado.permiso.expires)}.`)));
    return;
  }
  if (!estado.reto || estado.reto.did !== did) {
    const b = h("button", { type: "button", disabled: !didValido(did), onclick: () => pideReto(did, b) }, "Request a challenge");
    cont.append(h("div", { class: "acciones izq" }, b));
    return;
  }
  cont.append(pintaReto(estado.reto));
}

async function pideReto(did, boton) {
  boton.disabled = true;
  try {
    const r = await api("POST", "api/v1/challenges", { did });
    estado.reto = { ...r.challenge, metodo: "servicio" };
  } catch (e) {
    $("#control").append(h("p", { class: "error" }, e.message));
  }
  pintaControl();
}

function pintaReto(reto) {
  const pub = estado.servicio.public;
  const caja = h("div", { class: "reto" });
  const tabs = h("div", { class: "pestanas", role: "tablist" });
  const cuerpo = h("div");
  const err = h("p", { class: "error", hidden: true });
  const comprueba = async (jwt, boton) => {
    boton.disabled = true; err.hidden = true;
    try {
      estado.permiso = await api("POST", `api/v1/challenges/${encodeURIComponent(reto.id)}/verify`, jwt ? { jwt } : {});
      estado.reto = null;
      pintaControl();
    } catch (e) { err.textContent = e.message; err.hidden = false; boton.disabled = false; }
  };
  const pinta = () => {
    tabs.replaceChildren(
      h("button", { type: "button", role: "tab", "aria-selected": String(reto.metodo === "servicio"), onclick: () => { reto.metodo = "servicio"; pinta(); } }, "Publish it in my DID document"),
      h("button", { type: "button", role: "tab", "aria-selected": String(reto.metodo === "firma"), onclick: () => { reto.metodo = "firma"; pinta(); } }, "Sign a JWT"));
    if (reto.metodo === "servicio") {
      const b = h("button", { type: "button", onclick: () => comprueba("", b) }, "It is published: verify");
      cuerpo.replaceChildren(
        h("p", { class: "msg" }, `Add this service to the DID document of ${reto.did} and publish it again. In an EDC IdentityHub this is done through the Identity API (DID management → endpoints). The TCK reads it from /.well-known/did.json; you can remove it afterwards.`),
        copia(JSON.stringify({ id: `${reto.did}#dataspace-tck`, type: "DataspaceTckChallenge", serviceEndpoint: `urn:dataspace-tck:${reto.value}` }, null, 2)),
        h("div", { class: "acciones izq" }, b));
    } else {
      const ahora = Math.floor(Date.now() / 1000);
      const ta = h("textarea", { placeholder: "eyJhbGciOi…", spellcheck: "false", style: "min-height:90px" });
      const b = h("button", { type: "button", onclick: () => comprueba(ta.value.trim(), b) }, "Verify the signature");
      cuerpo.replaceChildren(
        h("p", { class: "msg" }, "Sign a JWT with one of the keys in the DID document (ES256 or EdDSA) and paste it here. The kid must be a key of your DID."),
        h("h3", {}, "Header"), copia(JSON.stringify({ alg: "ES256", typ: "JWT", kid: `${reto.did}#<key-id>` }, null, 2)),
        h("h3", {}, "Payload"), copia(JSON.stringify({ iss: reto.did, sub: reto.did, aud: pub, nonce: reto.value, iat: ahora, exp: ahora + 600 }, null, 2)),
        h("label", { class: "campo" }, h("span", {}, "The signed JWT"), ta),
        h("div", { class: "acciones izq" }, b));
    }
  };
  pinta();
  caja.append(h("strong", {}, "Prove that you control the DID"),
    h("p", { class: "tenue", style: "margin-top:2px" }, "Challenge ", h("span", { class: "mono" }, reto.value), `, valid until ${hora(reto.expires)}.`), tabs, cuerpo, err);
  return caja;
}

// ---------------------------------------------------------------- configuracion

// Un campo del formulario: `clave` es la del plan (con puntos), y su valor
// vive en estado.valores[modo] para que sobreviva a ir y volver.
// `fijo` es un valor que no se edita aqui (el DID del paso 2): se reescribe
// cada vez, para que cambiar el DID no deje el antiguo en el plan.
function campo({ clave, etiqueta, ayuda, ph, req, tipo = "text", defecto = "", fijo, repinta }) {
  const vals = estado.valores[estado.modo];
  if (fijo !== undefined) vals[clave] = fijo;
  else if (vals[clave] === undefined) vals[clave] = defecto;
  const soloLectura = fijo !== undefined;
  const input = h("input", {
    name: clave, type: tipo, placeholder: ph, value: vals[clave], readonly: soloLectura, spellcheck: "false",
    "data-req": req ? "1" : null,
    oninput: e => { vals[clave] = e.target.value; e.target.classList.remove("mal"); vistaPlan(); },
    // Un campo del que dependen otros vuelve a pintar el formulario al salir de el.
    onchange: repinta ? () => pintaConfig() : null,
  });
  return h("label", { class: "campo" }, h("span", {}, etiqueta, req || soloLectura ? "" : h("small", {}, " · optional")), input, ayuda && h("small", {}, ayuda));
}

// fijo: un valor que ya dio la persona (su DID, en el paso 2): va al plan sin
// volver a enseñarse.
function fijo(clave, valor) {
  estado.valores[estado.modo][clave] = valor;
  return "";
}

function opciones(clave, titulo, lista, defecto) {
  const vals = estado.valores[estado.modo];
  vals[clave] ??= defecto;
  return h("div", { class: "opciones", role: "radiogroup", "aria-label": titulo },
    lista.map(([v, txt, deshabilitado]) => h("label", {},
      h("input", { type: "radio", name: clave, value: v, checked: vals[clave] === v, disabled: deshabilitado,
        onchange: () => { vals[clave] = v; pintaConfig(); } }), txt)));
}

const sbx = () => estado.servicio.sandbox;

// ---------------------------------------------------------------- vias
// DSP no fija los formatos de transferencia: cada plano de datos trae los suyos
// (bring your own data plane). El TCK propone dos de referencia; el resto lo
// detecta en el conector o lo añade quien prueba.
const VIAS_REFERENCIA = [
  { formato: "HttpDataEnvoy-PULL", plano: "Envoy", que: "the consumer downloads through Envoy Gateway with a single-use token" },
  { formato: "HttpDataBento-PUSH", plano: "Bento", que: "the provider pushes the data to the consumer's destination" },
];
const VIA_VALIDA = /^[A-Za-z0-9][A-Za-z0-9._:]*-(PULL|PUSH)$/i;
const sentidoDe = f => (f.match(/-(PULL|PUSH)$/i)?.[1] || "").toUpperCase();
const listaDe = v => (v || "").split(",").map(x => x.trim()).filter(Boolean);

// Las vias propias se recuerdan en este navegador: comodidad, no estado.
function viasPropias() { try { return JSON.parse(localStorage.getItem("tck.vias") || "[]"); } catch { return []; } }
function guardaPropias(v) { try { localStorage.setItem("tck.vias", JSON.stringify(v)); } catch { /* sin almacenamiento: solo esta sesion */ } }

function selectorVias({ clave, multiple, auto, detectar }) {
  const vals = estado.valores[estado.modo];
  vals[clave] ??= multiple ? VIAS_REFERENCIA[0].formato : "";
  const sel = new Set(listaDe(vals[clave]));
  const detectadas = vals._vias_detectadas;            // undefined: sin consultar
  const enConector = new Map((detectadas || []).map(v => [v.formato, v.plano]));
  const todas = new Map();
  for (const v of VIAS_REFERENCIA) todas.set(v.formato, { ...v, origen: "referencia" });
  for (const [f, plano] of enConector) if (!todas.has(f)) todas.set(f, { formato: f, plano, origen: "conector" });
  for (const f of [...viasPropias(), ...sel]) if (!todas.has(f)) todas.set(f, { formato: f, origen: "propia" });

  const fija = nuevo => { vals[clave] = [...nuevo].join(", "); pintaConfig(); };
  const alterna = f => {
    const n = new Set(multiple ? sel : []);
    if (sel.has(f)) n.delete(f); else n.add(f);
    fija(n);
  };
  const chip = v => {
    const on = sel.has(v.formato), sentido = sentidoDe(v.formato);
    const falta = detectadas && on && !enConector.has(v.formato);
    const etiqueta = v.origen === "referencia" ? `reference · ${v.plano}` : v.origen === "conector" ? `from your connector · ${v.plano}` : "custom";
    return h("span", { class: `via${on ? " on" : ""}${falta ? " falta" : ""}` },
      h("button", { type: "button", "aria-pressed": String(on), title: v.que || "", onclick: () => alterna(v.formato) },
        h("span", { class: `sentido ${sentido.toLowerCase()}` }, sentido),
        h("span", { class: "nombre" }, v.formato),
        h("span", { class: "origen" }, etiqueta),
        detectadas && enConector.has(v.formato) && v.origen !== "conector" ? h("span", { class: "origen ok" }, "in your connector") : "",
        falta ? h("span", { class: "origen ko" }, "your connector does not have it") : ""),
      v.origen === "propia" ? h("button", { type: "button", class: "quita", "aria-label": `Remove ${v.formato}`,
        onclick: () => { guardaPropias(viasPropias().filter(x => x !== v.formato)); sel.delete(v.formato); fija(sel); } }, ic("ko")) : "");
  };
  const grupo = (titulo, lista, extra) => h("div", { class: "grupo-vias" },
    h("div", { class: "grupo-t" }, titulo, extra || ""), lista.length ? h("div", { class: "vias" }, lista.map(chip)) : "");

  // Añadir una via propia
  const nueva = h("input", { name: "_via_nueva", placeholder: "e.g. AmazonS3-PUSH, HttpData-PULL, Kafka-PUSH", spellcheck: "false", autocomplete: "off" });
  const aviso = h("small", { class: "aviso-via", hidden: true });
  const añade = () => {
    const f = nueva.value.trim();
    if (!VIA_VALIDA.test(f)) {
      aviso.hidden = false; nueva.classList.add("mal");
      aviso.textContent = "The name must end in -PULL or -PUSH: that is the only fixed part, and it tells the TCK who moves the data.";
      return;
    }
    guardaPropias([...new Set([...viasPropias(), f])]);
    fija(multiple ? new Set([...sel, f]) : new Set([f]));
  };
  nueva.addEventListener("keydown", e => { if (e.key === "Enter") { e.preventDefault(); añade(); } });

  // Detectar en el conector (por su API de gestion)
  let detecta = "";
  if (detectar) {
    const estadoDet = h("small", { class: "estado-det" },
      detectadas ? `${detectadas.length} transfer type${detectadas.length === 1 ? "" : "s"} in your registered data planes.` : "");
    const boton = h("button", { type: "button", class: "sec mini-b", onclick: async () => {
      if (!vals["consumer.management"]?.trim()) { estadoDet.textContent = "Enter the Management API URL first."; return; }
      boton.disabled = true; estadoDet.textContent = "Asking your connector…";
      try {
        const r = await api("POST", "api/v1/transfer-types", construyePlan());
        vals._vias_detectadas = (r.transfer_types || []).map(v => ({ formato: v.format, plano: v.data_plane }));
        // Si aun no se ha elegido nada propio, se marcan las que tiene.
        if (multiple && vals._vias_detectadas.length && ![...sel].some(f => vals._vias_detectadas.some(v => v.formato === f)))
          vals[clave] = vals._vias_detectadas.map(v => v.formato).join(", ");
        pintaConfig();
      } catch (e) { estadoDet.textContent = `Could not read them: ${e.message}`; boton.disabled = false; }
    } }, "Detect in my connector");
    detecta = h("span", { class: "det" }, boton, estadoDet);
  }

  const elegidas = [...sel];
  const f = h("fieldset", { class: "vias-f" }, h("legend", {}, "Transfer types"),
    h("div", { class: "byodp" },
      h("strong", {}, "Bring your own data plane."),
      " DSP does not fix transfer types: each data plane announces its own. The TCK proposes ",
      h("b", {}, "Envoy"), " for PULL and ", h("b", {}, "Bento"), " for PUSH, and accepts any other",
      detectar ? ": detect them in your connector or add them." : ": add it below.",
      " The only fixed part is the suffix, ", h("code", {}, "-PULL"), " or ", h("code", {}, "-PUSH"), "."),
    auto ? h("div", { class: "vias" }, h("span", { class: `via${sel.size ? "" : " on"}` },
      h("button", { type: "button", "aria-pressed": String(!sel.size), onclick: () => fija(new Set()) },
        h("span", { class: "sentido" }, "AUTO"), h("span", { class: "nombre texto" }, "Whatever your catalog offers"), h("span", { class: "origen" }, "PULL first, then PUSH")))) : "",
    grupo("Proposed", [...todas.values()].filter(v => v.origen === "referencia")),
    detectar ? grupo("In your connector", [...todas.values()].filter(v => v.origen === "conector"), detecta) : "",
    [...todas.values()].some(v => v.origen === "propia") ? grupo("Custom", [...todas.values()].filter(v => v.origen === "propia")) : "",
    h("div", { class: "nueva-via" }, nueva, h("button", { type: "button", class: "sec", onclick: añade }, "Add transfer type")), aviso,
    h("p", { class: "msg elegidas" }, elegidas.length
      ? [multiple ? "The TCK will offer: " : "Will use: ", ...elegidas.flatMap((x, i) => [i ? ", " : "", h("code", {}, x)])]
      : auto ? "The TCK will use the transfer type your catalog offers for the dataset." : "Pick at least one."));
  // Con varias ofrecidas y el TCK al mando, por cual transfiere.
  if (multiple && elegidas.length > 1) {
    if (!elegidas.includes(vals["transfer.type"])) vals["transfer.type"] = elegidas[0];
    f.append(h("p", { class: "msg sub" }, h("strong", {}, "Transfer through")),
      opciones("transfer.type", "transfer type", elegidas.map(x => [x, x]), elegidas[0]));
  }
  return f;
}

// Hay PUSH si alguno de los formatos que ofrece el TCK lo es.
// Con varias ofrecidas y el TCK al mando, cuenta la que se transfiere.
const hayPush = () => {
  const v = estado.valores.proveedor || {}, ofrecidas = listaDe(v["tck_provider.formats"]);
  if (ofrecidas.length > 1 && ofrecidas.includes(v["transfer.type"])) return sentidoDe(v["transfer.type"]) === "PUSH";
  return ofrecidas.some(f => sentidoDe(f) === "PUSH");
};

const DESTINOS_PROPIOS = {
  http: { txt: "HTTP server", etq: "Your server URL", ph: "https://ingest.your-company.com/tck" },
  s3: { txt: "S3 · GCS · R2 (presigned URL)", etq: "Presigned URL for PUT", ph: "https://bucket.s3.eu-west-1.amazonaws.com/tck.ndjson?X-Amz-Signature=…",
    ayuda: "Create it with write (PUT) permission, e.g. `aws s3 presign` with --method put, or a GCS V4 signed URL. The TCK uses it once and never shows it in the report." },
  azure: { txt: "Azure Blob (SAS URL)", etq: "Blob SAS URL", ph: "https://account.blob.core.windows.net/container/tck.ndjson?sv=…&sig=…",
    ayuda: "A SAS with write permission on the blob. The TCK adds the x-ms-blob-type: BlockBlob header. It never appears in the report." },
};

function bloquePush() {
  // Donde aterriza el dato de un PUSH. Solo tiene sentido si se ofrece uno.
  const vals = estado.valores.proveedor;
  if (!hayPush()) return h("p", { class: "msg pista" }, "Want to test PUSH? Tick a -PUSH transfer type above (e.g. ", h("code", {}, "HttpDataBento-PUSH"),
    listaDe(vals["tck_provider.formats"]).length > 1 ? ") and pick it under «Transfer through»" : ")", ": here you will choose where the data lands.");
  const destino = (vals["push.destination"] ??= "tck");
  const explica = {
    tck: "The TCK receives the data in a single-use sink of its own and shows you what arrived. The destination your connector publishes is recorded but not used.",
    connector: "As DSP says: the data goes to the destination your connector publishes. The TCK cannot see it; it gives you the hash to compare.",
    own: "The data goes to your server or your storage (S3, GCS, R2, Azure). The TCK only sees what your destination accepts.",
  }[destino];
  const f = h("fieldset", { class: "push" }, h("legend", {}, "Where the data lands (PUSH)"),
    opciones("push.destination", "PUSH destination", [
      ["tck", "In the TCK sink · you see what arrives"],
      ["connector", "Wherever my connector says (DSP)"],
      ["own", "In a destination of mine"]], "tck"),
    h("p", { class: "msg explica" }, explica));
  if (destino === "own") {
    const tipo = (vals._push_tipo ??= "http");
    const d = DESTINOS_PROPIOS[tipo];
    f.append(
      opciones("_push_tipo", "destination type", Object.entries(DESTINOS_PROPIOS).map(([k, x]) => [k, x.txt]), "http"),
      campo({ clave: "push.url", etiqueta: d.etq, req: true, tipo: "url", ph: d.ph, ayuda: d.ayuda, repinta: true }));
    const camino = (vals["push.path"] ??= "connector");
    f.append(
      h("p", { class: "msg sub" }, h("strong", {}, "How that destination reaches the TCK")),
      opciones("push.path", "how the destination arrives", [
        ["connector", "Your connector requests it (recommended)"],
        ["tck", "Forced by the TCK"]], "connector"),
      h("p", { class: "msg explica" }, camino === "connector"
        ? ["Your connector requests this destination in the transfer (", h("code", {}, "dataplaneMetadata.destino"), ") and its data plane has to accept it (", "its destination allow-list). This is the real path.",
          ]
        : "The TCK sends to your destination without going through your connector: nothing in your infrastructure changes."));
    if (tipo === "http") f.append(
      opciones("push.method", "HTTP method", [["POST", "POST"], ["PUT", "PUT"]], "POST"),
      h("div", { class: "fila2" },
        campo({ clave: "_push_cab_nombre", etiqueta: "Authentication header", ph: "Authorization" }),
        campo({ clave: "_push_cab_valor", etiqueta: "Its value", tipo: "password", ph: "Bearer …", ayuda: "Only used in this run; never appears in the report." })));
  }
  return f;
}

// En PULL el TCK descarga el dato como lo haria la aplicacion de la empresa:
// con el EDR que recibio su conector y por su plano de datos.
function bloquePull() {
  return h("fieldset", {}, h("legend", {}, "How the TCK reads the data (PULL)"),
    h("p", { class: "msg explica" }, "The TCK downloads the data as your application would: with the EDR your connector receives and through your data plane. ", h("code", {}, "{tp}"), " is the transfer id."),
    h("div", { class: "fila2" },
      campo({ clave: "transfer.edr", etiqueta: "Where the EDR is read", req: true, tipo: "url", ph: "https://…/dataflows/{tp}/edr" }),
      campo({ clave: "transfer.data", etiqueta: "Data endpoint", tipo: "url", ph: "https://…/{tp}", ayuda: "Empty: the endpoint carried by the EDR." })));
}

// Lo que tiene un buen valor por defecto va plegado, con su resumen a la vista.
function ajustesAvanzados() {
  const vals = estado.valores.proveedor;
  const bytes = Number(vals["tck_provider.bytes"] || 1048576);
  const resumen = [
    `requires ${vals["tck_provider.requires"] || "MembershipCredential"}`,
    bytesLegibles(bytes) + " of data",
    hayPush() ? `PUSH start ${vals["tck_provider.edc_push_compat"] === "true" ? "like EDC" : "like DSP"}` : "",
  ].filter(Boolean).join(" · ");
  const d = h("details", { class: "avanzado" },
    h("summary", {}, h("span", {}, "Advanced settings"), h("small", {}, resumen)),
    h("div", { class: "fila2" },
      campo({ clave: "tck_provider.requires", etiqueta: "Credentials the TCK requires", defecto: "MembershipCredential" }),
      campo({ clave: "tck_provider.issuers", etiqueta: "Trusted issuers", ph: "the one behind the TCK identity", ayuda: "Empty: the same one that gives the TCK its identity. Several, comma-separated." })),
    h("div", { class: "fila2" },
      campo({ clave: "tck_provider.bytes", etiqueta: "Data size (bytes)", tipo: "number", defecto: "1048576", ayuda: "Synthetic JSON records (NDJSON)." })),
    hayPush() ? [
      h("p", { class: "msg sub" }, h("strong", {}, "Start of a PUSH. "), "DSP sends it without an address; EDC as a provider echoes the destination back to the consumer, and some consumers depend on that."),
      opciones("tck_provider.edc_push_compat", "start of a PUSH", [["", "As DSP says"], ["true", "Like EDC"]], "")] : "");
  d.open = !!vals._avanzado;
  d.addEventListener("toggle", () => { vals._avanzado = d.open; });
  return d;
}

function bloqueEmisor() {
  // De donde saca el TCK sus credenciales para presentarse ante tu conector.
  const conSandbox = !!sbx();
  const vals = estado.valores[estado.modo];
  if (!conSandbox) vals["_emisor"] = "propio";
  const f = h("fieldset", {}, h("legend", {}, "TCK identity"),
    opciones("_emisor", "source of the TCK credentials", [
      ["sandbox", "Sandbox credentials", !conSandbox],
      ["propio", "Issued by my data space's issuer"]], conSandbox ? "sandbox" : "propio"));
  if (vals["_emisor"] === "propio") {
    f.append(
      h("p", { class: "msg", style: "margin-bottom:14px" }, "The TCK registers as a holder with your issuer and requests the credentials. On the public service, URLs must fall on your DID's hosts."),
      campo({ clave: "issuer.did", etiqueta: "Issuer DID", req: true, ph: "did:web:issuer.your-dataspace.eu" }),
      campo({ clave: "issuer.definitions", etiqueta: "Credential definitions", req: true, ph: "membership-credential-def, …", ayuda: "CredentialDefinition ids, comma-separated. All the ones your connector asks for: those for the catalog and those the dataset policy requires to negotiate." }),
      // El DID del TCK es nuevo en cada ejecucion: nadie puede darlo de alta
      // antes, asi que el alta la hace el TCK y su URL es obligatoria.
      campo({ clave: "issuer.registration.url", etiqueta: "Holder registration URL", req: true, ph: "https://issuer…/api/admin/v1/participants/<issuer>/holders",
        ayuda: "The issuer administration API. The TCK DID is new on every run, so it registers itself before requesting the credentials." }),
      h("span", { class: "campo", style: "margin-bottom:6px" }, h("span", {}, "How the TCK authenticates to that API"),
        h("small", {}, "The issuer's, not your connector's: an EDC IssuerService usually asks for OAuth2 (client credentials), not the Management API X-Api-Key.")),
      opciones("_alta_auth", "registration authentication", [["oauth", "OAuth2 (client credentials)"], ["cabecera", "Header with a key"], ["ninguna", "No authentication"]], "oauth"),
      ...autenticacionAlta(vals["_alta_auth"] ?? "oauth"));
  } else {
    f.append(h("p", { class: "msg" }, `The TCK obtains ${tiposSandbox().join(" and ")} from the sandbox issuer. It only works if your connector trusts that issuer; if your connector is already in a data space and you do not want to touch its configuration, pick «Issued by my data space's issuer».`));
  }
  return f;
}

function autenticacionAlta(modo) {
  if (modo === "oauth") return [
    campo({ clave: "issuer.registration.oauth.url", etiqueta: "OAuth2 token URL", req: true, ph: "https://…/protocol/openid-connect/token" }),
    h("div", { class: "fila2" },
      campo({ clave: "issuer.registration.oauth.client", etiqueta: "Client", req: true }),
      campo({ clave: "issuer.registration.oauth.secret", etiqueta: "Secret", req: true, tipo: "password", ayuda: "Never appears in the report." }))];
  if (modo === "cabecera") return [h("div", { class: "fila2" },
    campo({ clave: "_alta_cab_nombre", etiqueta: "Header name", req: true, defecto: "X-Api-Key" }),
    campo({ clave: "_alta_cab_valor", etiqueta: "Value", req: true, tipo: "password", ayuda: "Never appears in the report." }))];
  return [];
}

const tiposSandbox = () => sbx() ? [...new Set(Object.values(sbx().definitions))] : [];

// La identidad del TCK elegida en este modo (el radio puede no haberse pintado
// todavia: «Antes de ejecutar» se construye antes que el formulario).
const usaSandbox = () => !!sbx() && (estado.valores[estado.modo]?._emisor ?? "sandbox") === "sandbox";

function confiaEnSandbox() {
  if (!usaSandbox()) return null;
  return h("li", {}, "Your connector has to trust the sandbox issuer ", h("em", {}, "only in a test environment"), ". In EDC:",
    copia(`edc.iam.trustedissuer.sandbox.id=${sbx().issuer}\nedc.iam.trustedissuer.sandbox.supportedtypes=${JSON.stringify(["VerifiableCredential", ...tiposSandbox()])}`));
}

const FORMULARIOS = {
  protocolo: () => ({
    titulo: "DSP probe",
    antes: [h("li", {}, "The TCK must be able to reach your DSP endpoint from the Internet (or from this deployment's network).")],
    campos: [
      campo({ clave: "provider.dsp", etiqueta: "Your connector's DSP URL", req: true, tipo: "url",
        ph: "https://connector.your-company.com/api/dsp/2025-1", ayuda: "The base of version 2025-1: the TCK appends /catalog/request, /negotiations…" }),
      campo({ clave: "provider.id", etiqueta: "Participant id", ph: "did:web:connector.your-company.com" }),
    ],
  }),

  sandbox: () => {
    const defs = Object.entries(sbx().definitions);
    return {
      titulo: "Test credentials for your IdentityHub",
      antes: [
        h("li", {}, "Press Run: the TCK waits for your IdentityHub to request the credentials."),
        h("li", {}, "Request them from your IdentityHub. In EDC's, through its Identity API:",
          copia(`POST <identity-api>/v1/participants/<participant-context-id>/credentials/request\n\n` + JSON.stringify({
            issuerDid: sbx().issuer, holderPid: "tck-sandbox-1",
            credentials: defs.map(([id, tipo]) => ({ format: sbx().format, type: tipo, id })),
          }, null, 2))),
        h("li", {}, `The sandbox delivers them to your Credential Service. They are valid for ${duracion(sbx().validity)} and only for testing.`),
      ],
      campos: [
        campo({ clave: "participant.did", etiqueta: "Your DID", fijo: estado.did }),
        campo({ clave: "guided.wait_s", etiqueta: "How long the TCK waits (seconds)", tipo: "number", defecto: "300" }),
      ],
    };
  },

  contraparte: () => ({
    titulo: "The TCK as the consumer of your provider",
    antes: [
      confiaEnSandbox(),
      h("li", {}, "The dataset policy must be satisfiable with the TCK's credentials" + (usaSandbox() ? ` (${tiposSandbox().join(", ")}).` : ": the ones you request under «Credential definitions».")),
      h("li", {}, "With PULL, the TCK downloads the data from the endpoint your connector gives it: it must be reachable from the TCK. With PUSH, your data plane sends the data to the TCK: it must reach its public URL."),
    ],
    campos: [
      bloqueEmisor(),
      fijo("provider.id", estado.did),
      campo({ clave: "provider.dsp", etiqueta: "Your connector's DSP URL", req: true, tipo: "url", ph: "https://connector.your-company.com/api/dsp/2025-1" }),
      campo({ clave: "counterpart.dataset", etiqueta: "Dataset to negotiate", req: true, ph: "asset-1", ayuda: "The dataset id in your catalog." }),
      selectorVias({ clave: "counterpart.format", auto: true }),
      campo({ clave: "expected.contains", etiqueta: "The data must contain", ph: "a text you know is there", ayuda: "Without it, the TCK only checks that something arrives." }),
    ],
  }),

  proveedor: () => {
    return {
      titulo: "The TCK as the provider of your consumer",
      antes: [
        confiaEnSandbox(),
        h("li", {}, "Your IdentityHub must hold the credentials the TCK requires." + (usaSandbox() ? " If it does not, run «Test credentials» first." : "")),
        hayPush()
          ? h("li", {}, "Your data plane must publish a destination when requesting the transfer, even if the data lands elsewhere: that is part of what is tested.")
          : h("li", {}, "Your data plane downloads the data from the TCK: it must reach its public URL."),
      ],
      campos: [
        bloqueEmisor(),
        fijo("consumer.id", estado.did),
        h("fieldset", {}, h("legend", {}, "Your connector's Management API"),
          h("p", { class: "msg explica" }, "The TCK gives your connector its orders through here: request the catalog, negotiate, transfer and terminate."),
          campo({ clave: "consumer.management", etiqueta: "Management API URL (EDC v4)", req: true, tipo: "url", ph: "https://connector…/api/mgmt" }),
          campo({ clave: "consumer.headers.X-Api-Key", etiqueta: "X-Api-Key", tipo: "password", ayuda: "Only used in this run; never appears in the report." })),
        selectorVias({ clave: "tck_provider.formats", multiple: true, detectar: true }),
        hayPush() ? bloquePush() : bloquePull(),
        ajustesAvanzados(),
      ],
    };
  },
};

function pintaConfig() {
  const m = estado.modo;
  if (MODOS[m].identidad) estado.did = $("#did").value.trim();
  const f = FORMULARIOS[m]();
  $("#t-config").textContent = f.titulo;
  const antes = f.antes.filter(Boolean);
  $("#antes").replaceChildren(antes.length ? h("div", { class: "antes" }, h("strong", {}, ic("persona"), "Before running, in your connector"), h("ol", {}, antes)) : "");
  $("#form").replaceChildren(...f.campos.flat());
  $("#err-config").hidden = true;
  vistaPlan();
}

// ---------------------------------------------------------------- el plan

function pon(obj, clave, valor) {
  const partes = clave.split(".");
  // Las cabeceras llevan el nombre HTTP tal cual, con sus guiones y mayusculas.
  const i = partes.indexOf("headers");
  const ruta = i >= 0 ? [...partes.slice(0, i + 1), partes.slice(i + 1).join(".")] : partes;
  let o = obj;
  for (const p of ruta.slice(0, -1)) o = o[p] ??= {};
  o[ruta[ruta.length - 1]] = valor;
}

const LISTAS = new Set(["issuer.definitions", "tck_provider.requires", "tck_provider.issuers", "tck_provider.formats"]);
const NUMEROS = new Set(["guided.wait_s", "tck_provider.bytes"]);

function construyePlan() {
  const m = estado.modo;
  const niveles = { protocolo: ["protocol"], sandbox: ["identity"], contraparte: ["identity", "consumer"], proveedor: ["identity", "provider"] }[m];
  const casos = { sandbox: ["SBX:*"], contraparte: ["IDN:*", "CON:*"], proveedor: ["IDN:*", "PRV:*"] }[m];
  const plan = { name: `${MODOS[m].titulo}${estado.did ? " · " + estado.did : ""}`, levels: niveles };
  if (casos) plan.cases = casos;
  const vals = estado.valores[m] || {};
  for (const [k, crudo] of Object.entries(vals)) {
    const v = typeof crudo === "string" ? crudo.trim() : crudo;
    if (k.startsWith("_") || v === "" || v === undefined) continue;
    if (m === "proveedor" && hayPush() && /^transfer\.(edr|data)$/.test(k)) continue;
    if (m === "proveedor" && k === "transfer.type" && !listaDe(vals["tck_provider.formats"]).includes(v)) continue;
    if (vals._emisor !== "propio" && k.startsWith("issuer.")) continue;
    if (k.startsWith("issuer.registration.oauth.") && (vals._alta_auth ?? "oauth") !== "oauth") continue;
    if (m === "proveedor" && (k.startsWith("push.") || k === "tck_provider.edc_push_compat") && !hayPush()) continue;
    if (m === "proveedor" && /^push\.(url|method|path)$/.test(k) && vals["push.destination"] !== "own") continue;
    pon(plan, k, LISTAS.has(k) ? v.split(",").map(s => s.trim()).filter(Boolean) : NUMEROS.has(k) ? Number(v) : v);
  }
  if (m === "proveedor") pon(plan, "consumer.driver", "edc-mgmt-v4");
  if (vals._emisor === "sandbox") pon(plan, "issuer.did", "sandbox");
  if (m === "proveedor" && hayPush() && vals["push.destination"] === "own") {
    const tipo = vals._push_tipo ?? "http";
    if (tipo !== "http") pon(plan, "push.method", "PUT"); // una URL prefirmada solo vale para PUT
    if (tipo === "azure") pon(plan, "push.headers.x-ms-blob-type", "BlockBlob");
    if (tipo === "http" && vals._push_cab_nombre?.trim() && vals._push_cab_valor?.trim())
      pon(plan, `push.headers.${vals._push_cab_nombre.trim()}`, vals._push_cab_valor.trim());
  }
  if (vals._emisor === "propio" && vals._alta_auth === "cabecera" && vals._alta_cab_nombre?.trim() && vals._alta_cab_valor?.trim())
    pon(plan, `issuer.registration.headers.${vals._alta_cab_nombre.trim()}`, vals._alta_cab_valor.trim());
  // Lo que el propio despliegue necesita para llegar a los conectores (un
  // laboratorio con did:web por http, o nombres cortos de un namespace).
  const lab = estado.servicio.lab;
  if (lab?.did_http) pon(plan, "identity.did_http", true);
  if (lab?.search_domain) pon(plan, "network.search_domain", lab.search_domain);
  return plan;
}

function vistaPlan() {
  const p = construyePlan();
  // En la vista previa los secretos no se repiten: todo lo que cuelga de
  // `cabeceras` y lo que el servidor trata como secreto (plan.EsSecreta).
  const tapa = (o, secreto) => Object.fromEntries(Object.entries(o).map(([k, v]) => {
    const s = secreto || /headers|cabeceras|token|secret|password|clave|apikey|api-key/i.test(k);
    if (v && typeof v === "object" && !Array.isArray(v)) return [k, tapa(v, s)];
    return [k, s && typeof v === "string" ? "••••" : v];
  }));
  $("#plan-vista").textContent = JSON.stringify(tapa(p, false), null, 2);
}

function valida() {
  let ok = true;
  const emisor = $("#form [name='issuer.did']");
  if (emisor && emisor.value.trim() && emisor.value.trim() === estado.did) {
    emisor.classList.add("mal");
    $("#err-config").textContent = "Your DID (step 2) and the issuer DID are the same: step 2 takes your connector's DID, not the issuer's.";
    return false;
  }
  if (estado.modo === "proveedor" && !listaDe(estado.valores.proveedor["tck_provider.formats"]).length) {
    $("#err-config").textContent = "Pick at least one transfer type for the TCK to offer.";
    $(".vias-f")?.scrollIntoView({ block: "center" });
    return false;
  }
  document.querySelectorAll("#form input[data-req]").forEach(i => {
    if (!i.value.trim()) { i.classList.add("mal"); ok = false; }
  });
  return ok;
}

// ---------------------------------------------------------------- ejecucion

const bytesLegibles = n => n >= 1 << 20 ? `${(n / (1 << 20)).toFixed(n % (1 << 20) ? 1 : 0)} MiB` : n >= 1024 ? `${(n / 1024).toFixed(n % 1024 ? 1 : 0)} KiB` : `${n} B`;

// tarjetaRecibido enseña lo que llego a un destino PUSH: lo que se ve sin abrir la evidencia.
function tarjetaRecibido(rc) {
  const enTCK = rc.mode === "tck";
  const entero = rc.bytes === rc.expected;
  const huellaOk = enTCK ? rc.arrived === rc.sha256 : null;
  const fila = (k, ...v) => [h("dt", {}, k), h("dd", {}, ...v)];
  const sello = (ok, si, no) => h("span", { class: `sello ${ok ? "si" : "no"}` }, ok ? si : no);
  const lineas = (rc.sample || "").split("\n");
  const cortada = rc.sample && rc.bytes > rc.sample.length;
  return h("section", { class: "recibido" },
    h("header", {}, h("strong", {}, enTCK ? "What reached the TCK sink" : "What the TCK sent"),
      h("span", { class: "modo-dest" }, { tck: "TCK sink", connector: "your connector's destination", own: "your destination" }[rc.mode] || rc.mode)),
    h("dl", {},
      ...fila("Destination", h("code", {}, rc.destination || "—")),
      ...fila("Request", `${rc.method || "POST"}${rc.status ? ` → HTTP ${rc.status}` : ""}`),
      ...fila(enTCK ? "Arrived" : "Accepted", `${bytesLegibles(rc.bytes)} of ${bytesLegibles(rc.expected)} `, sello(entero, "complete", "incomplete")),
      ...fila("SHA-256", h("code", { class: "huella" }, rc.arrived || rc.sha256), " ",
        huellaOk === null ? h("span", { class: "sello neutro" }, "compare it at your destination") : sello(huellaOk, "same as sent", "different")),
      ...(rc.headers?.length ? fila("Headers", rc.headers.join(", ")) : [])),
    rc.sample ? h("div", { class: "muestra" },
      h("div", { class: "muestra-t" }, `First lines${cortada ? ` (of ${bytesLegibles(rc.bytes)})` : ""}`),
      h("pre", {}, lineas.slice(0, cortada ? -1 : undefined).slice(0, 12).join("\n") + (cortada ? "\n…" : ""))) : "",
    h("div", { class: "acciones-r" },
      rc.download ? h("a", { class: "boton sec", href: rc.download, download: "tck-synthetic.ndjson" }, ic("baja"), `Download the complete data (${bytesLegibles(rc.expected)})`) : "",
      rc.note ? h("p", { class: "nota" }, rc.note) : ""));
}

async function api(metodo, ruta, cuerpo) {
  const cab = { "Content-Type": "application/json" };
  if (estado.permiso) cab["X-TCK-Permit"] = estado.permiso.permit;
  const r = await fetch(ruta, { method: metodo, headers: cab, body: cuerpo === undefined ? undefined : typeof cuerpo === "string" ? cuerpo : JSON.stringify(cuerpo) });
  const b = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(b.error || `HTTP ${r.status}`);
  return b;
}

async function lanza(cuerpo, cont, err, esperados, quien) {
  err.hidden = true;
  let r;
  try { r = await api("POST", "api/v1/runs", cuerpo); }
  catch (e) { err.textContent = e.message; err.hidden = false; return false; }
  sigue(r.id, cont, esperados, quien);
  return true;
}

// Cada caso es un mensaje entre dos partes. `der`: de tu conector al TCK;
// `izq`: del TCK a tu conector; `propia`: el TCK con su emisor (su identidad).
const MENSAJES = {
  "PRO:01-01": ["/.well-known/dspace-version", "izq"], "PRO:01-02": ["version 2025-1", "izq"],
  "PRO:02-01": ["catalog without identity", "izq"], "PRO:02-02": ["unverifiable token", "izq"],
  "PRO:03-01": ["someone else's negotiation", "izq"], "PRO:03-02": ["protocol error", "izq"],
  "IDN:01-01": ["TCK did:web", "propia"], "IDN:02-01": ["holder registration", "propia"], "IDN:03-01": ["credentials", "propia"],
  "SBX:01-01": ["CredentialRequestMessage", "der"],
  "CON:01-01": ["catalog with DCP", "izq"], "CON:01-02": ["catalog without credentials", "izq"],
  "CON:02-01": ["negotiation", "izq"], "CON:03-01": ["transfer", "izq"],
  "CON:03-02": ["data", "der"], "CON:03-03": ["terminate · revoke", "izq"],
  "PRV:01-01": ["catalog with DCP", "der"], "PRV:02-01": ["negotiation", "der"],
  "PRV:03-01": ["transfer", "der"], "PRV:03-02": ["data", "izq"], "PRV:03-03": ["terminate · revoke", "der"],
  "INT:01-01": ["catalog", "izq"], "INT:02-01": ["negotiation", "izq"], "INT:03-01": ["transfer", "izq"],
  "DAT:01-01": ["data without token", "izq"], "DAT:01-02": ["data with token", "izq"], "DAT:01-03": ["revoked token", "izq"],
};
// What a case is about, as the blog colours it: the contract and identity
// conversation (lavender) or the data itself (blue).
const viaDe = id => /^(DAT:|CON:03|PRV:03|INT:03)/.test(id) ? "datos" : "contrato";

// The cover's island: one case per level, the way `dstck cases` lists them.
const ISLA = ["PRO:01-01", "IDN:01-01", "CON:02-01", "CON:03-02", "PRV:03-01", "INT:02-01", "DAT:01-03"];
function pintaIsla() {
  const pre = $("#isla-casos");
  const casos = estado.casos.filter(c => ISLA.includes(c.ID));
  if (!casos.length) return;
  const ancho = Math.max(...casos.map(c => c.Nivel.length));
  const lineas = casos.map((c, i) => h("span", { class: "linea", style: `--i:${i + 1}` },
    h("span", { class: "apagado" }, "* "), `${c.ID}  ${c.Nivel.padEnd(ancho)}  `,
    h("span", { class: `k-${viaDe(c.ID)}` }, (MENSAJES[c.ID] || [""])[0])));
  pre.replaceChildren(h("span", { class: "apagado" }, "$"), " dstck cases\n\n",
    ...lineas.flatMap(l => [l, "\n"]),
    h("span", { class: "apagado linea", style: `--i:${lineas.length + 1}` }, `\n${estado.casos.length} cases, driver edc-mgmt-v4`));
}

const ESTADOS = { pendiente: ["pending"], "en-curso": ["running"], pass: ["pass", "ok"], fail: ["fail", "ko"], error: ["TCK error", "ko"], skipped: ["skipped", "menos"] };

// sigue la ejecucion por SSE y la dibuja como conversacion: las dos partes
// arriba, un mensaje por caso, «Te toca» colgando de tu linea de vida, y las
// descargas al final.
function sigue(id, cont, esperados, quien) {
  estado.fuente?.close();
  clearInterval(estado.reloj);
  const filas = new Map();
  const lista = h("ol", { class: "mensajes" });
  const veredicto = h("span", { class: "veredicto", hidden: true });
  const resumen = h("span", { class: "recuento" }, "running…");
  const pie = h("div");
  const partes = h("div", { class: "partes" },
    h("div", { class: "parte tu" }, h("b", {}, "Your connector"), h("small", { title: quien }, quien)),
    h("div"),
    h("div", { class: "parte tck" }, h("b", {}, "TCK"), h("small", {}, "ephemeral identity")));
  cont.classList.add("vivo");
  cont.replaceChildren(h("div", { class: "cabeza-ej" }, h("h2", {}, "Run"), veredicto, resumen),
    h("div", { class: "conv isla" }, h("div", { class: "isla-barra", "aria-hidden": "true" }, h("i"), h("i")), partes, lista), pie);

  const marca = (f, est) => {
    const cid = f.li.querySelector(".id")?.textContent || "";
    f.li.className = `m e-${est} k-${viaDe(cid)}${cid.startsWith("IDN:") ? " prep" : ""}`;
    const [txt, icono] = ESTADOS[est] || [est];
    f.est.replaceChildren(...(icono ? [ic(icono)] : []), txt);
  };
  const fila = (c) => {
    if (filas.has(c.ID)) return filas.get(c.ID);
    const [que, sentido] = MENSAJES[c.ID] || [c.ID.split(":")[0].toLowerCase(), "izq"];
    const f = { est: h("span", { class: "est" }), tit: h("p", { class: "tit" }, c.Titulo || ""), men: h("p", { class: "men", hidden: true }), det: h("div"), turno: h("div", { class: "turno", hidden: true, role: "status", "aria-live": "polite" }) };
    f.li = h("li", {},
      h("div", { class: "rotulo" }, h("span", { class: "id" }, c.ID), h("span", { class: "que" }, que), f.est),
      h("div", { class: `flecha ${sentido}`, "aria-hidden": "true" }),
      f.turno,
      h("div", { class: "cuerpo" }, f.tit, f.men, f.det));
    marca(f, "pendiente");
    lista.append(f.li);
    filas.set(c.ID, f);
    return f;
  };
  esperados.forEach(fila);
  // La identidad del TCK es preparacion suya, no algo que pruebe tu conector:
  // si pasa, queda en una linea; si falla, se ve entera.
  const prep = esperados.filter(c => c.ID.startsWith("IDN:"));
  const lineaPrep = h("li", { class: "prep-res" });
  const pintaPrep = () => {
    const fs = prep.map(c => filas.get(c.ID)).filter(Boolean);
    const ok = fs.filter(x => x.li.classList.contains("e-pass")).length;
    const abierta = lista.classList.contains("ver-prep");
    lineaPrep.replaceChildren(
      h("span", { class: `prep-est${ok === fs.length ? " si" : ""}` }, ok === fs.length ? ic("ok") : ic("reloj"), `TCK preparation: identity ${ok} of ${fs.length}`),
      h("button", { type: "button", class: "sec mini-b", "aria-expanded": String(abierta), onclick: () => { lista.classList.toggle("ver-prep"); pintaPrep(); } }, abierta ? "hide" : "show"));
  };
  if (prep.length) { lista.prepend(lineaPrep); pintaPrep(); }

  let enEspera = null;
  const quitaTurno = () => { if (enEspera) enEspera.turno.hidden = true; enEspera = null; clearInterval(estado.reloj); };
  const es = new EventSource(`api/v1/runs/${id}/events`);
  estado.fuente = es;
  es.addEventListener("notice", e => {
    const a = JSON.parse(e.data);
    const f = fila({ ID: a.case, Titulo: a.title || "" });
    if (a.title && !f.tit.textContent) f.tit.textContent = a.title;
    // Quien se conecta tarde solo recibe el ultimo aviso, que puede ser ya el
    // «guiado»: el caso esta en curso igualmente.
    marca(f, "en-curso");
    if (a.type === "start") {
      if (enEspera !== f) quitaTurno();
      f.li.scrollIntoView({ block: "nearest", behavior: "smooth" });
    } else if (a.type === "guided") {
      quitaTurno();
      const desde = Date.now();
      const reloj = h("span", { class: "reloj" });
      const mmss = s => `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`;
      f.turno.replaceChildren(
        h("div", { class: "turno-c" }, h("strong", {}, ic("persona"), "Your turn"), reloj),
        h("p", { class: "que" }, a.detail));
      f.turno.hidden = false;
      enEspera = f;
      const tic = () => { const s = Math.floor((Date.now() - desde) / 1000); reloj.textContent = `waiting ${mmss(s)}`; };
      tic(); estado.reloj = setInterval(tic, 1000);
    }
  });
  es.addEventListener("case", e => {
    const r = JSON.parse(e.data);
    const f = fila({ ID: r.id, Titulo: r.title });
    f.tit.textContent = r.title;
    marca(f, r.status);
    if (r.id.startsWith("IDN:")) pintaPrep();
    f.men.textContent = r.message || ""; f.men.hidden = !r.message;
    f.det.replaceChildren(r.received ? tarjetaRecibido(r.received) : "", r.evidence?.length ? h("details", {}, h("summary", {}, `Evidence (${r.evidence.length}) · ${r.reference}`),
      h("ul", { class: "evid" }, r.evidence.map(ev => h("li", {}, h("b", {}, ev.step), ev.detail)))) : "");
    if (enEspera === f) quitaTurno();
  });
  es.addEventListener("end", e => {
    const f = JSON.parse(e.data);
    es.close(); quitaTurno();
    for (const [, x] of filas) if (x.li.classList.contains("e-pendiente")) x.li.remove();
    if (!filas.size || !lista.children.length) lista.replaceChildren(h("li", { class: "vacio" }, "The plan selected no case."));
    veredicto.hidden = false;
    veredicto.className = `veredicto ${f.passed ? "si" : "no"}`;
    veredicto.textContent = f.passed ? "Passed for what was run" : "Not passed";
    const orden = ["pass", "fail", "error", "skipped"];
    resumen.textContent = Object.entries(f.summary).sort((a, b) => orden.indexOf(a[0]) - orden.indexOf(b[0])).map(([k, v]) => `${v} ${k}`).join(" · ");
    const borrar = h("button", { class: "sec mini-b", type: "button", onclick: async () => {
      await fetch(`api/v1/runs/${id}`, { method: "DELETE" });
      pie.replaceChildren(h("p", { class: "descargas tenue" }, "Report deleted from the server."));
    } }, "Delete from the server now");
    pie.replaceChildren(h("div", { class: "descargas" },
      h("a", { href: `api/v1/runs/${id}?format=md`, download: `tck-${id}.md` }, ic("baja"), "Markdown"),
      h("a", { href: `api/v1/runs/${id}?format=junit`, download: `tck-${id}.xml` }, ic("baja"), "JUnit"),
      h("a", { href: `api/v1/runs/${id}`, download: `tck-${id}.json` }, ic("baja"), "JSON"),
      borrar,
      h("span", { class: "tenue" }, "The server forgets it when it expires: download it if you want to keep it.")));
  });
  es.onerror = () => {
    // EventSource reconecta solo, y el servidor repite lo ya visto: las filas
    // se actualizan en su sitio. Si la ejecucion ya no existe, se dice.
    if (es.readyState === EventSource.CLOSED) resumen.textContent = "connection lost: the run no longer exists or has expired";
  };
}

// ---------------------------------------------------------------- utilidades

function copia(texto) {
  const pre = h("pre", {}, texto);
  const pon = t => b.replaceChildren(ic(t === "copy" ? "copia" : "ok"), t);
  const b = h("button", { class: "sec mini-b", type: "button", onclick: async () => {
    try { await navigator.clipboard.writeText(texto); pon("copied"); }
    catch { getSelection().selectAllChildren(pre); b.textContent = "select and copy"; }
    setTimeout(() => pon("copy"), 1500);
  } }, ic("copia"), "copy");
  return h("div", { class: "copia" }, pre, b);
}

// "168h0m0s" (time.Duration de Go) -> "7 days"
function duracion(d) {
  const h = Number((/^(\d+)h/.exec(d || "") || [])[1]);
  if (!h) return d;
  return h % 24 === 0 ? `${h / 24} days` : `${h} hours`;
}

const hora = t => new Date(t).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });

function pintaServicio() {
  const s = estado.servicio;
  const dato = (k, v, tono) => h("div", { class: `dato ${tono || ""}`, title: String(v) }, h("dt", {}, k), h("dd", {}, v));
  if (estado.errorServicio)
    return $("#servicio").replaceChildren(dato("service", `could not be queried: ${estado.errorServicio}`, "mal"));
  $("#servicio").replaceChildren(...[
    dato("version", s.version || "?"),
    dato("DID control", s.proof_of_control ? "required" : "not required (lab)", s.proof_of_control ? "si" : "aviso"),
    s.public ? dato("public URL", s.public) : dato("TCK identity", "no (no -public)", "aviso"),
    s.sandbox ? dato("sandbox issuer", s.sandbox.issuer) : null,
    s.lab ? dato("network", [s.lab.did_http && "did:web over http", s.lab.search_domain && `search ${s.lab.search_domain}`].filter(Boolean).join(", "), "aviso") : null].filter(Boolean));
}

const EJEMPLO = {
  name: "my connector",
  levels: ["protocol"],
  provider: { dsp: "https://provider.example/api/dsp/2025-1", id: "did:web:provider.example" },
};

// The full cover (headline and cases) only on the first guided step; after it,
// the header keeps its bar and the service line, and the work moves up.
function compacta() {
  document.body.classList.toggle("compacta", !$("#experto").hidden || (estado.paso || 1) !== 1);
}

function vista(experto) {
  $("#guiado").hidden = experto; $("#experto").hidden = !experto;
  compacta();
  $("#v-guiado").setAttribute("aria-selected", String(!experto));
  $("#v-experto").setAttribute("aria-selected", String(experto));
}

// ---------------------------------------------------------------- arranque

async function arranca() {
  try {
    const [servicio, casos] = await Promise.all([api("GET", "api/v1/service"), api("GET", "api/v1/cases")]);
    estado.servicio = servicio;
    // Las filas de la API, a la forma con la que trabaja esta pagina.
    estado.casos = casos.map(c => ({ ID: c.id, Nivel: c.level, Titulo: c.title, Referencia: c.reference, Obligatorio: c.required, Depende: c.depends_on }));
  } catch (e) {
    estado.errorServicio = e.message;
  }
  // Enlace de apoyo: solo si el despliegue lo configura (-support-url). El
  // servidor ya exige https, y aqui se comprueba otra vez antes de usarlo.
  const apoyo = estado.servicio && estado.servicio.support;
  if (typeof apoyo === "string" && apoyo.startsWith("https://")) { $("#apoyo").href = apoyo; $("#apoyo").hidden = false; }
  pintaServicio();
  pintaIsla();
  pintaModos();

  $("#v-guiado").onclick = () => vista(false);
  $("#v-experto").onclick = () => vista(true);
  document.querySelectorAll("[data-ir]").forEach(b => b.onclick = () => irA(Number(b.dataset.ir)));
  $("#atras-config").onclick = () => irA(MODOS[estado.modo].identidad ? 2 : 1);
  $("#did").oninput = () => { if (estado.permiso && estado.permiso.did !== $("#did").value.trim()) estado.permiso = null; pintaControl(); };
  $("#a-config").onclick = () => irA(3);
  $("#a-experto").onclick = () => { $("#json").value = JSON.stringify(construyePlan(), null, 2); vista(true); };
  $("#lanzar").onclick = async () => {
    $("#err-config").textContent = "Required fields are missing.";
    if (!valida()) {
      $("#err-config").hidden = false;
      const primero = document.querySelector("#form input.mal");
      primero?.scrollIntoView({ block: "center", behavior: "smooth" }); primero?.focus({ preventScroll: true });
      return;
    }
    const b = $("#lanzar"); b.disabled = true;
    const esperados = estado.casos.filter(MODOS[estado.modo].casos);
    if (await lanza(construyePlan(), $("#ejecucion"), $("#err-config"), esperados, MODOS[estado.modo].identidad ? estado.did : "the plan's connector")) irA(4);
    b.disabled = false;
  };

  $("#json").value = JSON.stringify(EJEMPLO, null, 2);
  $("#ejemplo").onclick = () => $("#json").value = JSON.stringify(EJEMPLO, null, 2);
  $("#lanzar-json").onclick = async () => {
    const b = $("#lanzar-json"); b.disabled = true;
    await lanza($("#json").value, $("#ejecucion-json"), $("#err-json"), [], "the plan's connector");
    b.disabled = false;
  };
}

arranca();
