# Plan de entrega verificable

1. Inventariar el código, los informes REA y el runtime Windows. Verificar que la compilación consume solo fuentes de BrokenDownloader.
2. Generar ejecutables x64 con nombre, icono y versión propios. Compilar ambas extensiones y comprobar sus IDs.
3. Compilar el asistente por usuario. Verificar la firma del bootstrapper Microsoft y fijar su hash dentro del instalador.
4. Ejecutar instalación real con destinos y datos de QA. Comprobar binarios, accesos, registro de desinstalación, inicio automático y hosts seleccionados.
5. Ejecutar una descarga real con el motor instalado y comprobar su hash. Desinstalar en ambos modos y verificar registros, archivos y conservación de descargas.
6. Publicar localmente el ejecutable, ZIP de extensiones, sumas, manuales y resultados. Indicar las rutas de ejecución que falten por validar.

## Elección del empaquetador

Inno Setup ofrece un único instalador ejecutable con tareas opcionales, instalación por usuario y código de prerrequisitos y desinstalación. WiX con Burn aporta paquetes MSI y una cadena de instalación más adecuada si se requieren despliegues empresariales y gestión MSI. Se eligió Inno Setup 7.1.1 para el primer paquete por usuario. [Documentación Inno Setup](https://jrsoftware.org/ishelp/) · [WiX Burn](https://docs.firegiant.com/wix/tools/burn/)
