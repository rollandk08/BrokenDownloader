# BrokenDownloader 0.7.3

La interfaz usa el nombre BrokenDownloader en la barra lateral, el encabezado y los diagnósticos del puente.

El botón **Ver en curso** y el control de maximizar de la ventana de progreso abren la ventana principal maximizada en la lista **En curso**. Esta actualización de escritorio es compatible con la extensión 0.7.1.

La ventana compacta aparece solo para archivos traspasados al motor. El traspaso confirmado detiene la navegación y los manejadores de ese clic, y comprueba si el navegador ya descarga la misma URL antes de crear la tarea.

Los enlaces directos HTTPS con un nombre de archivo reconocido ofrecen traspaso al motor de BrokenDownloader. Tras confirmar, aparece el progreso del motor y se omite el diálogo de destino del navegador. El motor organiza los archivos por extensión dentro de la carpeta predeterminada. Los botones con advertencias conocidas, los enlaces indirectos y los demás flujos del navegador conservan su comportamiento.

El selector valida el video con la dirección actual de la pestaña al cambiar de video en una lista o Mix. Si el navegador todavía está actualizando la dirección, la consulta espera brevemente.

El selector de YouTube conserva las solicitudes al cambiar de video dentro de la pestaña y las coteja con el reproductor actual. El menú se pliega cuando el motor confirma la tarea. Historial incluye los archivos que el navegador terminó y conserva sus registros al reiniciar la aplicación. El diálogo de destino depende de las preferencias del navegador.

Las descargas del navegador muestran una ventana de progreso compacta encima de las demás ventanas. El panel multimedia se inserta automáticamente en los sitios HTTP y HTTPS compatibles. La extensión solicita los permisos al instalarla o actualizarla.

Las descargas nuevas del navegador aparecen en Vista general de BrokenDownloader. El permiso de descargas se concede una sola vez y la integración se activa para todos los sitios por defecto. La transferencia queda en el navegador y se puede pausar, continuar o cancelar desde BrokenDownloader. Se conserva la carpeta elegida en el navegador.

El botón del panel consulta los formatos de YouTube al abrirse. El panel usa la capa superior del navegador y aísla los clics del reproductor. Los errores de consulta permanecen visibles en el popup.

El panel de video y audio se coloca encima del reproductor. Puedes consultar los formatos de YouTube desde ese panel o desde **Video y audio** en el popup. La extensión presenta las pistas que puede procesar, entre ellas video MP4 con audio y audio M4A o WebM, según el reproductor. El motor usa el contexto de la sesión del navegador para las solicitudes SABR. Su funcionamiento de extremo a extremo con YouTube sigue pendiente de validación. Esta versión se compiló sin iniciar descargas ni reproducciones de prueba.

Las páginas de YouTube pegadas en **Nueva descarga** muestran cómo elegir una pista desde la extensión. **Abrir carpeta** usa el Explorador de Windows y avisa cuando la carpeta ya no existe o Windows rechaza la operación.

El panel conserva el soporte HLS para transmisiones finalizadas sin cifrar, con un solo flujo por variante y segmentos del mismo origen, en MPEG-TS o MP4 fragmentado. Continuar una tarea HLS vuelve a descargar sus segmentos.

Entrega Windows x64 con instalador por usuario, interfaz de escritorio, motor Go separado y host Native Messaging. Incluye detección WebView2, acceso de Inicio, acceso de escritorio opcional e inicio con Windows opcional.

El paquete incluye extensiones Chromium y Firefox de desarrollo. El asistente puede registrar sus hosts para los navegadores detectados con aprobación. El usuario carga la extensión en su navegador. Los IDs empaquetados se comprueban al generar la release.

El desinstalador conserva las descargas terminadas y permite elegir qué hacer con el historial, preferencias, respaldos y partes. Consulta los manuales de instalación y uso incluidos.
