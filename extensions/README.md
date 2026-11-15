# Extensión BrokenDownloader

Extensión original WXT/TypeScript/React y puente Go Native Messaging. No contiene código, iconos ni recursos de IDM. No instala extensiones automáticamente ni modifica los perfiles de navegador.

## Compilar y cargar manualmente

```powershell
cd D:\BROKENDOWNLOADER\NewProgram\extensions
npm ci
npm run check
npm run build
npm run build:firefox
```

Las salidas son `.output/chrome-mv3` y `.output/firefox-mv3`. Chrome/Edge/Brave/Vivaldi/Chromium: abrir la página de extensiones, activar modo desarrollador y cargar la carpeta Chromium sin empaquetar. Opera/Opera GX: utilizar su página de extensiones y la carga manual disponible en esa versión. Estos adaptadores son candidatos de integración; un build válido no prueba compatibilidad funcional con cada navegador.

Firefox: abrir `about:debugging#/runtime/this-firefox`, elegir cargar complemento temporal y seleccionar el `manifest.json` del build Firefox. Su ID declarado es `extension@brokendownloader.local`. Un complemento temporal no sobrevive al reinicio. La distribución permanente requiere el procedimiento de firma/aprobación de Mozilla correspondiente.

En el popup se muestra el ID real de la extensión. Elige el navegador en «Integración del navegador» y guarda. La variante Chromium distribuida incluye una clave pública que fija su ID para carga local. Registra el ID real si usas otra identidad de distribución.

## Registrar el host desde BrokenDownloader

1. Compilar/instalar el paquete de escritorio. El host debe existir junto al ejecutable principal como `dist/BrokenDownloader/BrokenDownloader.NativeHost.exe`.
2. Abrir BrokenDownloader, sección Navegadores; escanear instalaciones o introducir una ruta portable manual. La detección comprueba rutas conocidas y App Paths, sin leer historiales ni perfiles.
3. Seleccionar el navegador e introducir el ID real mostrado por el popup. Pulsar registrar/conectar. Es una acción explícita del usuario.
4. BrokenDownloader escribe el manifiesto en `%LOCALAPPDATA%\BrokenDownloader\native-hosts` y su referencia **HKCU**, sin permisos administrativos, políticas de instalación ni HKLM. Reiniciar la extensión si ya había intentado conectar.
5. Abrir el popup y comprobar el puente. Solo un heartbeat recibido marca «connected». «Detectado», «host registrado» y «extensión pendiente» son estados distintos. La conexión caduca tras 90 segundos sin heartbeat.

El descubrimiento está implementado para Chrome, Edge, Firefox, Brave, Opera, Opera GX, Vivaldi y Chromium, más rutas manuales. Opera admite también `launcher.exe`. «Otro Chromium» y «Otro Firefox» permiten elegir un `.exe` manual, sin afirmar que el fabricante mantenga los mismos APIs; «Safari» figura como no soportado en Windows, sin afirmar que esté instalado. Chrome/Edge/Firefox tienen ubicaciones de registro documentadas por sus fabricantes. Los otros adaptadores Chromium utilizan la ubicación compartida de Chrome o Chromium y permanecen sin verificación hasta probar el handshake en la versión instalada. La interfaz lo indica; no se garantiza soporte universal.

Los adaptadores que comparten clave Chromium comparten un manifiesto que reúne solamente IDs registrados explícitamente. Desconectar uno conserva los IDs de los demás. Si la clave de este host pertenece a otra instalación, BrokenDownloader rechaza sobrescribirla. No existe un comodín de orígenes. El servicio permite enlazar su configuración canónica a SQLite mediante `SetPersistence`; el JSON `browser-connections.json` se conserva como materialización de allowlist para el host, que no abre otra conexión a la base.

## Funciones incluidas

### Panel de video y audio (0.4.0)

En la página que contiene el reproductor, abre la extensión y pulsa **Video y audio → Activar panel en este sitio**. Acepta el permiso para ese sitio. El panel aparece junto a los reproductores HTML de la página principal y se mantiene habilitado al volver a ese sitio. Para desactivarlo, vuelve al popup y recarga la página.

El panel ofrece los archivos HTTP/HTTPS publicados por el reproductor mediante sus fuentes HTML. Indica el formato y, cuando hay datos, las dimensiones del video activo o la calidad declarada para otras fuentes. En audio indica el formato y el bitrate si la fuente lo declara. Los valores desconocidos se omiten. No convierte archivos ni combina pistas.

El panel detecta manifiestos HLS declarados por el reproductor o visibles en la actividad de recursos de la página. En **Ver calidades HLS** consulta las variantes y elige una. Admite MPEG-TS y MP4 fragmentado, con listas finalizadas, sin cifrado, de un solo flujo por variante y con segmentos del mismo origen.

En YouTube, la opción **Ver formatos de YouTube** aparece sobre el reproductor y en el popup. La activación solicita acceso a YouTube y Googlevideo y el permiso `webRequest`. El contexto de reproducción se guarda temporalmente en memoria de la extensión y del motor local. La transferencia SABR aún no está validada de extremo a extremo. Usa el motor y el host de la misma versión. Si ya cargaste la extensión, actualiza su carpeta y pulsa **Recargar** en el navegador, o carga la carpeta extraída de la versión nueva.

- Menú contextual de enlace, página actual y URLs de texto seleccionado, HTTP/HTTPS.
- Popup con estado, progreso de hasta seis descargas y acciones pausar/continuar/cancelar.
- Heartbeat al abrir el popup y mediante alarma de un minuto.
- Captura opcional de nuevas descargas, desactivada al instalar, limitada a dominios elegidos. El permiso `downloads` se solicita con una acción del usuario. Los permisos de acceso a sitios y `webRequest` se solicitan al activar el panel correspondiente.
- La captura envía la URL a BrokenDownloader y conserva la transferencia del navegador. Puede producir dos copias cuando ambas transferencias terminan.

No se copian cookies, contraseñas, cabeceras autenticadas ni contenido de perfiles. Por ello una URL que depende de la sesión del navegador puede fallar en BrokenDownloader. No se implementa extracción de video protegido, DRM, ni paridad de integraciones heredadas.

## Protocolo y límites

Host: `com.brokendownloader.bridge`. Cada mensaje: longitud **uint32 little-endian** seguida por JSON UTF-8; máximo 1 MiB en ambos sentidos. `stdout` contiene exclusivamente frames; diagnósticos en `stderr`.

```json
{"version":1,"id":"solicitud-1","operation":"add","payload":{"urls":["https://example.com/file.zip"],"browser":"chrome"}}
```

```json
{"version":1,"id":"solicitud-1","ok":true,"result":[]}
```

Operaciones públicas: `health`, `add`, `list`, `action`, `browser.heartbeat`, `hls.inspect`. El host rechaza versiones desconocidas, campos no declarados, operaciones administrativas, rutas locales y URLs con credenciales incrustadas. `add` admite 1–100 URLs y nombre sugerido, o una sola URL para `hls-ts` o `hls-mp4`. El contrato omite directorios locales, cabeceras y cookies. `action` admite pause/resume/cancel/retry y se traduce a IPC `downloads.action`.

La identidad Chromium se contrasta con el argumento de origen que pasa el navegador; Firefox pasa ruta del manifiesto e ID de complemento. Cuando el mismo ID está registrado en varios navegadores Chromium, el popup selecciona cuál se declara en el heartbeat y esa selección debe pertenecer a la lista permitida. Es una comprobación de origen/registro local, **no una atestación criptográfica del proceso del navegador**. El host no inicia otra instancia de la aplicación; requiere el IPC local disponible y falla explícitamente si BrokenDownloader está cerrado.

## Comprobaciones realizadas y pendientes

Las pruebas Go usan Registro simulado y directorios temporales: framing parcial/límites, validación de payload, allowlist, separación registro/conexión, expiración de heartbeat, conservación de IDs compartidos y rechazo de entradas ajenas. No cambian el Registro real.

Los builds Chromium y Firefox y el chequeo TypeScript verifican la construcción del paquete. La carga en cada navegador, el handshake completo y la publicación en tiendas requieren validación y firma por separado.

## Documentación primaria consultada

- [Native Messaging de Chrome](https://developer.chrome.com/docs/extensions/develop/concepts/native-messaging): manifiesto, registro, framing y argumentos.
- [Native Messaging de Edge](https://learn.microsoft.com/en-us/microsoft-edge/extensions-chromium/developer-guide/native-messaging): clave específica de Edge.
- [Native Messaging de Mozilla](https://developer.mozilla.org/en-US/docs/Mozilla/Add-ons/WebExtensions/Native_messaging): argumentos Firefox y `allowed_extensions`.
- [Estructura WXT](https://wxt.dev/guide/essentials/project-structure.html): entrypoints y builds.
