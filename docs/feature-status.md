# Estado de funcionalidades 0.3.0

| Estado | Funcionalidad | Alcance |
|---|---|---|
| Completa | Motor HTTP y HTTPS | Altas individuales y por lote, concurrencia configurable, rangos validados, transferencia sin rangos, pausa, continuación, cancelación y reinicio, reintentos, progreso y hash SHA-256 opcional |
| Completa | Persistencia y recuperación | SQLite con migraciones, WAL, claves foráneas, respaldos, archivos parciales en disco y recuperación tras caída del proceso |
| Completa | Escritorio Windows | Wails, React y Tailwind, tabla con búsqueda, filtros, ordenamiento, acciones, colas, horarios, ajustes, estadísticas, temas y bandeja |
| Completa | Distribución Windows x64 | Instalador por usuario, binarios independientes, accesos directos, tareas optativas y desinstalación con conservación o purga de datos |
| Parcial | Integración WebExtensions | Paquetes Chromium y Firefox, host, descubrimiento y registro por navegador. La captura conserva la transferencia del navegador. Las descargas que dependen de su sesión requieren una URL accesible por el motor |
| Parcial | Descarga de streaming | HLS finalizado sin cifrar con un flujo por variante en MPEG-TS o MP4 fragmentado. Los segmentos deben ser del mismo origen. La reanudación vuelve a empezar la lista |
| Parcial | Compatibilidad por navegador | Registro real comprobado en Chrome, Edge, Firefox y Brave. Opera, Opera GX, Vivaldi, Chromium y ejecutables portátiles requieren comprobación por versión y política del navegador. Safari figura como incompatible en Windows |
| Parcial | Prerrequisito WebView2 | Detección probada con runtime presente. La instalación cuando falta está implementada con consentimiento y verificación del bootstrapper |
| Pendiente | Validación integral y publicación | Handshake desde la extensión cargada en cada navegador, prueba en un Windows sin WebView2, firma Authenticode y distribución permanente mediante tiendas o firma de extensiones |
| Pendiente | Streaming adaptativo adicional | DASH, pistas de audio y video separadas, rangos HLS, directos y la reproducción habitual de YouTube |
