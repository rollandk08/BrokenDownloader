# Requisitos y trazabilidad

Los cinco informes de la investigación previa se leyeron completos. [El inventario de fuentes](sources.json) conserva identidad, tamaño y títulos de cada documento. Las observaciones se tradujeron a comportamientos y pruebas de BrokenDownloader. El código, esquema, protocolo e interfaz de BrokenDownloader se escribieron de forma independiente.

| Evidencia de la investigación | Clase | Requisito de BrokenDownloader |
|---|---|---|
| Solicitudes HTTP/1.1 con rangos e interpretación de `Content-Range`, ETag y tamaños en `hallazgos-nativos-rea.md` | Hecho estático | Transferir con `net/http` y validar respuestas y representaciones antes de reutilizar partes |
| Diálogos de añadir URL, progreso, duplicados y opciones en `hallazgos-pe.md` | Hecho estático | Proporcionar alta manual y múltiple, tabla, acciones, destino explícito y progreso |
| COM, WebExtensions y host stdio en `hallazgos-interfaces.md` y `hallazgos-nativos-rea.md` | Hecho estático | Enviar enlaces desde navegadores mediante contrato JSON propio, versión 1, y Native Messaging |
| Persistencia de partes y comprobación de tamaños en `hallazgos-persistencia.md` | Hecho estático | Guardar metadatos en SQLite y bytes de partes en disco. Confirmar posiciones tras sincronizar archivos |
| Colas, programación y reanudación descritas en la ayuda | Documentación del fabricante | Gestionar una cola ordenada con concurrencia y horarios propios. Pausar y recuperar según validadores |
| División dinámica del mayor tramo en la ayuda | Documentación del fabricante | Transferir por rangos disjuntos. BrokenDownloader calcula intervalos propios a partir del tamaño, configuración y tamaño mínimo de trabajo |
| Coordinación entre tipos de descarga, parte y conexión sugerida por RTTI | Inferencia | Separar coordinador, cliente HTTP, archivos temporales, repositorio y adaptadores |
| Comportamiento preciso del original ante cambios de contenido y fallos | Desconocido | Definir y probar semántica propia con servidores controlados y fallos inducidos |
| Esquema completo de `.dt`, protocolo del receptor original, TLS efectivo y validación dinámica | Desconocido | Mantener formatos y contratos independientes. Verificar solo los comportamientos propios que estén cubiertos |

BrokenDownloader usa claves foráneas, WAL, `busy_timeout`, migraciones y transacciones. Los archivos parciales llevan rutas controladas. La publicación en Windows utiliza un movimiento dentro del directorio de destino con rechazo de colisiones. Una marca persistida permite reconciliar la publicación con la base después de una interrupción. Un hash SHA-256 esperado debe coincidir antes de publicar.

La política HTTP conserva la verificación TLS del sistema, respeta errores de acceso, vuelve a sondear cuando cambia la representación y retrocede a transferencia completa cuando faltan rangos o validadores fiables. La concurrencia, reintentos y velocidad son parámetros operativos. No se implementan cuentas ni mecanismos de activación.

El alcance verificable incluye transferencia con y sin rangos, cambios de validadores, reintentos, tamaño desconocido, rechazo de sobrescritura, recuperación, respaldo, validación IPC y framing. Los adaptadores y builds de navegador requieren pruebas por navegador y por versión antes de afirmar interoperabilidad. El paquete portable y el instalador por usuario permiten pruebas locales sin publicación en tiendas.
