# Investigación e implementación de YouTube

Estado al 7 de noviembre de 2026. El código de desarrollo incorpora un extractor Go de formatos, selección de audio, transferencia por rangos y un ensamblador MP4. Esta implementación todavía falla en la descarga real y no forma parte de un instalador nuevo.

## Prueba solicitada

Video V7q1jN7k5lg, «Rata Blanca - Mujer Amante».

- Brave, con perfil temporal, reprodujo el video. Se observó estado de reproducción OK, readyState 4 y avance de tiempo.
- El reproductor publicó 22 formatos adaptativos. Sus entradas carecían de URL directa y declaraban serverAbrStreamingUrl.
- Las respuestas multimedia de la reproducción usaron application/vnd.yt-ump y solicitudes POST con sabr=1.
- La biblioteca Go kkdai/youtube v2.10.7 obtuvo metadatos, pero la transferencia devolvió HTTP 403. La herramienta original de la biblioteca también falló al descargar otro video público de prueba.
- Conservar la URL firmada sin recodificarla y esperar cinco segundos después de obtenerla tampoco resolvió el 403. La espera experimental fue retirada.

## Trabajo de desarrollo

El código de desarrollo incluye la operación youtube.inspect, selección persistida de formatos, un menú de YouTube en la extensión y la descarga independiente de pistas. El ensamblador Go normaliza MP4 fragmentado y conserva muestras, tiempos y posiciones de las pistas.

El ensamblador sigue pendiente de validación con una descarga real. El soporte general de WebM con video, las distintas pistas de idioma y el cliente SABR/UMP siguen incompletos.

Las pruebas reales fallidas constan en dist/qa-evidence/youtube-user-video.txt y dist/qa-evidence/youtube-live.txt. La reproducción del video se comprobó por separado en Brave, sin reutilizar el perfil instalado.

## Dependencias evaluadas

kkdai/youtube v2.10.7 permite consultar los formatos. Eyevinn/mp4ff v0.62.0 proporciona las estructuras de contenedores MP4. GoogleVideo, de LuanRT, documenta SABR/UMP y ofrece una implementación TypeScript que requiere integrar el contexto de reproducción.

[kkdai/youtube](https://github.com/kkdai/youtube) · [Eyevinn/mp4ff](https://github.com/Eyevinn/mp4ff) · [GoogleVideo](https://github.com/LuanRT/googlevideo)
