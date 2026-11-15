# BrokenDownloader

Gestor de descargas HTTP y HTTPS para Windows. BrokenDownloader es gratuito y de código propio. Las transferencias y funciones locales operan sin cuentas, suscripciones ni activación. El usuario ajusta concurrencia, reintentos, tiempos de espera y velocidad.

## Iniciar en Windows

Ejecuta `dist/BrokenDownloader-Setup-x64.exe` y sigue el [manual de instalación](docs/installation.md). También puedes extraer el ZIP portátil y abrir `BrokenDownloader.exe` junto a sus binarios auxiliares. Ambas variantes se distribuyen sin firma Authenticode y requieren WebView2.

BrokenDownloader arranca el motor al abrirse. El menú de la bandeja permite mantener el motor al cerrar la ventana o detenerlo de forma ordenada. Tras una interrupción, las tareas recuperadas quedan en pausa para continuar desde la aplicación. Para reiniciar una tarea incompleta desde cero, usa su menú contextual.

## Navegadores

El paquete incluye extensiones WXT de desarrollo para Chromium y Firefox. En la pantalla **Navegadores**, detecta instalaciones o selecciona un ejecutable portátil. Carga manualmente la extensión apropiada y registra en BrokenDownloader el ID que muestra el navegador. En el popup, elige el navegador, guarda y pulsa la comprobación de conexión. Los adaptadores distinguen detección, registro y comunicación efectiva. Consulta [las instrucciones de integración](extensions/README.md).

Las extensiones se compilaron y el protocolo se probó de forma aislada. La compatibilidad en cada navegador y la firma de extensiones para distribución permanente requieren su propia validación. La captura automática es opcional y envía la URL a BrokenDownloader como transferencia adicional, conservando la descarga del navegador. Puede haber dos copias. Las descargas que requieren la sesión del navegador pueden devolver 401 o 403 a BrokenDownloader.

## Arquitectura

| Módulo | Responsabilidad |
|---|---|
| `cmd/desktop` y `frontend` | Ventana Wails v3, React, TypeScript, Vite, Tailwind, diálogos nativos y bandeja |
| `cmd/engine`, `internal/engine` | Proceso Go de transferencias, segmentación, pausas, comprobación de identidad remota y recuperación |
| `internal/store`, `internal/service` | SQLite, migraciones, ajustes, colas, horarios y respaldo |
| `internal/ipc`, `internal/platform` | IPC autenticado en loopback y bloqueo exclusivo del directorio de datos |
| `internal/browser`, `cmd/nativehost`, `extensions` | Detección, registro explícito por usuario, mensajería JSON y extensión React |
| `installer`, `cmd/setuphelper` | Paquete Inno Setup, WebView2, accesos, configuración inicial y desinstalación |

SQLite vive en `%LOCALAPPDATA%\BrokenDownloader\brokendownloader.sqlite`. Los parciales y respaldos usan subcarpetas de ese directorio. La copia SQLite se genera con `VACUUM INTO` e incluye el estado persistido, mientras los bytes parciales permanecen como archivos. El canal local usa token aleatorio y ACL de usuario/SYSTEM. El host valida el identificador autorizado de la extensión y expone operaciones acotadas. Las URLs originales se conservan para reanudar y quedan fuera de la lista de progreso enviada a la extensión.

## Compilar y probar

En Windows x64 con PowerShell 7, Go 1.27 y Node 24, ejecuta `./scripts/build.ps1`. Los ejecutables y el ZIP quedan en `dist`. El script compila la interfaz, dos variantes de la extensión y cuatro binarios. Ejecuta las pruebas de Go, incluida la recuperación después de terminar forzosamente el motor en Windows, y `go vet`. Para cambios de motor empieza en `internal/engine`, para cambios visuales en `frontend/src` y para el esquema en `internal/store/store.go`. Agrega una migración numerada para modificar un esquema ya distribuido.

Para recompilar el instalador usa Inno Setup 7.1.1 y ejecuta `./scripts/release.ps1 -Compiler "C:\ruta\a\ISCC.exe"`. El script adquiere el bootstrapper oficial si falta, comprueba su firma, valida las identidades de las extensiones y genera las sumas. Consulta la [trazabilidad REA](docs/requirements.md), el [manual de uso](docs/usage.md), el [estado de funcionalidades](docs/feature-status.md) y el [informe de pruebas](docs/test-report.md).
