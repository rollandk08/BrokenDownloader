# Informe de pruebas de BrokenDownloader

## Actualización 0.4.0

El usuario pidió omitir las pruebas de descarga y reproducción. La verificación de esta actualización se limita a validación local de URLs y del protocolo SABR, análisis estático, builds de escritorio y extensiones y empaquetado Inno Setup. La descarga de YouTube, la apertura visual de Explorer y la instalación y desinstalación de 0.4.0 quedan sin comprobar en esta actualización.

## Streaming 0.3.0

El 7 de noviembre de 2026 pasaron las pruebas de Go y los casos HLS de selección de calidades, ensamblado MPEG-TS y MP4 fragmentado, y rechazo de listas cifradas, en vivo, por rangos o con segmentos en otro origen. Cuatro pruebas de Node cubrieron la clasificación de fuentes multimedia. La prueba con los binarios Windows compilados usó una autorización Brave en un directorio temporal, abrió el host Native Messaging, consultó un manifiesto, añadió la tarea y comparó byte por byte la salida ensamblada.

En un perfil temporal de Brave, el panel compilado detectó una solicitud HLS de una página local y mostró 1280 × 720 al hacer clic, con una respuesta simulada del puente. La prueba del host invocó el binario directamente. La autorización y el envío desde la extensión cargada, la reproducción de los archivos de prueba y el ciclo de instalación y desinstalación de 0.3.0 siguen pendientes. La instalación 0.2.0 existente quedó fuera del entorno de prueba.

## Instalador 0.2.0

**Resultado histórico:** dos instalaciones y dos desinstalaciones reales aprobadas el 5 de noviembre de 2026. El instalador de 0.2.0 probado tenía SHA-256 `61e1b9008ad7c0b2569b9e2a48486a85c50d4de222ff9417476e0e86ee14b663`.

Se utilizó Windows 10 Home Single Language, compilación 19045 x64, con WebView2 156.0.4314.58. El asistente se ejecutó en modo silencioso en directorios temporales de instalación, datos y descargas, con accesos directos y registros HKCU reales. La prueba comprueba previamente que el producto y sus registros propios estén ausentes.

| Comprobación | Resultado observado |
|---|---|
| Compilación de escritorio, motor, host y auxiliar x64 | Aprobada con Go 1.27.3, Node 24.11.1 e Inno Setup 7.1.1 |
| Pruebas de Go y análisis estático | `go test -count=1 ./...` y `go vet ./...` aprobados, incluida la recuperación al terminar forzosamente el motor |
| Interfaz y extensiones | TypeScript/Vite aprobado para escritorio. WXT aprobó chequeo TypeScript y ambos builds Manifest V3 |
| Instalación y registro de Windows | Binarios, icono, manifiestos, accesos de escritorio e Inicio, y versión 0.2.0 verificados |
| Arranque del producto instalado | La aplicación Wails se inició en segundo plano y arrancó el motor instalado |
| Integración activada | Registros de Native Messaging comprobados para Chrome, Edge, Firefox y Brave. El host instalado respondió a un mensaje binario de salud con origen de extensión de prueba |
| Descarga real | El motor instalado descargó una muestra desde un servidor HTTP local y el archivo coincidió con el SHA-256 esperado |
| Desinstalación con conservación | Retiró binarios, accesos, inicio automático y registros propios de Native Messaging. Conservó SQLite y el archivo descargado |
| Instalación con opciones desactivadas | Inicio automático y registros propios de Native Messaging permanecieron ausentes |
| Desinstalación con purga | Retiró SQLite y el respaldo. Conservó el archivo descargado y un archivo ajeno creado en la carpeta de datos |
| WebView2 presente | Detectado en ambas instalaciones según el registro de Inno. Se comprobó la firma Microsoft del bootstrapper al empaquetar |
| SHA-256 de distribución | Los archivos enumerados en `dist/checksums.sha256` coincidieron con su suma publicada |

Quedan pendientes la instalación en un Windows sin WebView2, la validación del handshake desde extensiones cargadas en los navegadores y la validación en Windows 11. El instalador y los ejecutables se distribuyen sin firma Authenticode. Los ZIP de extensión son de desarrollo y la variante Firefox se carga temporalmente.

## Repetir la prueba del instalador

En un usuario de prueba sin BrokenDownloader instalado, abre PowerShell 7 desde la raíz del proyecto con Go en PATH.

```powershell
$env:BD_SETUP_TEST_BINARY = (Resolve-Path 'dist/BrokenDownloader-Setup-x64.exe').Path
$env:BD_SETUP_QA_LOGDIR = (New-Item -ItemType Directory -Force 'dist/qa-evidence').FullName
go test -count=1 -run '^TestInstallerLifecycle$' -v -timeout 150s ./internal/integration
```

La ejecución de 0.2.0 dejó `lifecycle.txt`, `release-build.txt` y cuatro registros Inno de instalación y desinstalación en `dist/qa-evidence`. Para verificar solo el puente de 0.3.0 con un directorio temporal y sin cambios en el Registro, apunta `FLUX_ENGINE_TEST_BINARY` al motor compilado y ejecuta `go test -v -run '^TestHLSReleaseNativeBridge$' ./internal/integration`.
