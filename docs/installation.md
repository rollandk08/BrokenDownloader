# Instalar BrokenDownloader 0.7.3

Para actualizar una instalación existente, sal de BrokenDownloader desde la bandeja y ejecuta el instalador en la misma carpeta. Después abre la página de extensiones del navegador y pulsa **Recargar** en BrokenDownloader, o carga la carpeta de la nueva extensión.

Ejecuta `BrokenDownloader-Setup-x64.exe` en Windows x64. El asistente instala la aplicación, el motor, el host nativo y los archivos de las extensiones en el perfil del usuario. Crea el acceso de Inicio y ofrece un acceso de escritorio, inicio automático y preparación de los navegadores detectados. Las dos últimas opciones vienen desactivadas.

El asistente comprueba la versión registrada de WebView2 por usuario y por equipo. Si falta, solicita autorización para ejecutar el bootstrapper de Microsoft incluido. El compilador verifica Authenticode del bootstrapper y el instalador comprueba su SHA-256 antes de ejecutarlo. Este paso necesita Internet. El instalador de BrokenDownloader se distribuye sin firma Authenticode. [Distribución oficial de WebView2](https://learn.microsoft.com/en-us/microsoft-edge/webview2/concepts/distribution)

En **Navegadores** puedes volver a buscar instalaciones, abrir la página de extensiones, seleccionar un ejecutable portátil o registrar el ID. Chrome y otros Chromium pueden cargar la carpeta `extensions/chrome-mv3` desde modo desarrollador si su política lo permite. Firefox puede probar `extensions/firefox-mv3/manifest.json` en `about:debugging`. La carga temporal de Firefox se pierde al reiniciar el navegador. La distribución permanente requiere firma de Mozilla. Confirma la conexión en el popup de la extensión.

En **Aplicaciones instaladas** elige **BrokenDownloader → Desinstalar**. Cierra la ventana antes de continuar. El asistente detiene el motor y elimina accesos y registros propios del host e inicio automático. Por defecto conserva el historial, ajustes y parciales. Si eliges eliminar los datos, retira la base, sus respaldos y las partes administradas. Conserva los archivos finales y el contenido ajeno en el directorio de datos.

Para automatización local, el instalador admite `/VERYSILENT /NORESTART /TASKS="desktopicon,autostart,browserhosts"`. Selecciona solo las tareas que autorizas. `/INSTALLWEBVIEW2=1` autoriza la instalación del prerrequisito cuando falta. El desinstalador conserva datos en modo silencioso salvo que se indique `/PURGEDATA=1`.
