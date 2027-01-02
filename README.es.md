# Ogma, un controlador aéreo por voz para DCS World

[English](README.md) · [Français](README.fr.md) · [Deutsch](README.de.md) · **Español** · [中文](README.zh.md)

**Hablas por la radio, Ogma te entiende y te responde de viva voz.** Se encarga de rodadura, torre, aproximación, control en ruta, AWACS, JTAC y portaaviones, en vuelo visual y por instrumentos. Te guía, te separa de los demás aviones y te ayuda a aprender la fraseología.

Gratis, sin suscripción ni cuenta. Todo funciona en tu PC y no hay que instalar nada en el servidor de DCS. El ATC habla inglés, o francés como opción.

La ventana y la guía están en español, inglés, francés, alemán y chino.

### [⬇ Descargar Ogma.exe](https://github.com/Complexfr/Ogma---DCS-World-ATC/raw/telechargement/Ogma.exe)

Versión 0.52.0 · Windows 10 u 11, 64 bits · [Novedades (en inglés)](CHANGELOG.md)

![La ventana de Ogma: radios del avión, mapa, conversación con Batumi Ground y menús](docs/images/window.es.png)

*La ventana de Ogma, con un vuelo de ejemplo.*

## Qué sabe hacer

**Control aéreo**
- Puesta en marcha, rodaje, despegue, circuito, llegada visual, aproximación por instrumentos o guiada por radar.
- «Line up and wait» y después la autorización de despegue. Colaciones comprobadas, sin respuestas inútiles.
- Colaciona a tu manera: en cualquier orden, tarde, con «goodbye». El ATC calla si es correcto. Tras el aterrizaje, da la calle de salida y la frecuencia de rodadura.
- El ATC compara cada valor que colacionas: rumbo, sentido del viraje, altitud o nivel, QNH, frecuencia, código y punto de espera. Repite el incorrecto hasta que sea correcto.
- ¿Pista ocupada por error? Responde «runway is clear» y el ATC te la da.
- Respuesta a tus preguntas: QNH, pista en servicio, viento, meteorología, nivel de transición, frecuencia de una estación.
- Treinta peticiones tomadas de la documentación de IVAO Francia: aproximaciones TACAN, VOR o RNAV, circuito a la vista, ruta directa, desvío por meteorología, VFR especial, salidas en formación, alpha scramble, color del aeródromo.
- Comprensión probada con 2800 mensajes de radio reales, de Estados Unidos, Europa y Australia: las expresiones corrientes funcionan.
- Presión en la unidad de tu avión, altitud y nivel de transición según el aeródromo y el QNH del día.
- Reconoce el mapa de la misión, incluso cuando un aeródromo existe en dos mapas (Siria y Sinaí, Normandía y Canal de la Mancha).
- Pista elegida según el viento, ATIS, meteorología de la misión, plan de vuelo.
- Separación con los aviones que el servidor deja ver. Si los oculta, Ogma te guía como si estuvieras solo.
- Un indicador dice lo que el ATC ve en un servidor multijugador: todos los aviones, solo a ti, a ti y a tus amigos, o a nadie. Un color y un veredicto para cada caso.
- Frecuencias leídas en la cabina: cada posición solo oye la suya. Cambios de frecuencia y de código de transpondedor en ruta.
- Control civil y militar según el teatro. Los militares pueden darte un canal de tus presets («push channel 5»).
- Cambio de zona anunciado antes de salir, con la siguiente estación y su frecuencia.
- Servicio de información de vuelo (FIS): sin órdenes, otro avión solo se anuncia si te estorba o cuando lo pides.
- Frecuencia de autoinformación militar por país, entre pilotos, sin controlador.
- Lista de las frecuencias de todo el mapa: controles civiles y militares, información de vuelo y autoinformación de cada país.
- Editor de zonas en un mapa: nombre, frecuencias, altitudes y tipo civil, militar, información de vuelo o prohibida.
- Slots de salida y llegada cuando varios jugadores usan el mismo aeródromo.
- Multitripulación: los jugadores del mismo avión forman un solo vuelo y cada uno puede hablar con el ATC. En los modos Compartido y Entre amigos.

**Misiones militares**
- AWACS, con el indicativo de la misión: imagen radar, interceptación guiada, misiones por radio.
- Zonas prohibidas y polígonos de tiro leídos en la misión de DCS, por su nombre.
- JTAC, polígono de tiro con puntuación, reabastecimiento, ataque coordinado, alerta y rescate.
- Portaaviones: salida, Case I, II y III, calificación del apontaje.
- Aviones IA en espera cuando te estorban, escolta IA, entrenador de misiles. Solo si la partida se ejecuta en el PC de un jugador que tiene Ogma.
- Campaña: misiones encadenadas, solo o con otros. El resultado de una cambia la siguiente.

**Aprender**
- Creador de misiones: mapa, avión, meteorología, tráfico IA, adversarios, AWACS, cisterna, portaaviones, polígono de tiro. Tú eliges y Ogma escribe el archivo .miz. Todos los mapas salvo Irak.
- Meteorología real del momento en una misión, con un clic, de Open-Meteo. Gratis, sin cuenta.
- Misión para alojar en un servidor privado, solo o hasta ocho, con un avión por jugador. Tráfico IA continuo opcional: salidas y llegadas sin fin.
- «Phraseology training»: un avión virtual, sin abrir DCS, y nueve ejercicios con nota.
- Modo escuela, que te sopla la próxima frase. Nota de cada mensaje y debriefing con gráficos.
- Guía integrada, con todas las frases para escuchar.
- «Ogma, note that»: señala un fallo con la voz, en vuelo. Un informe en un solo archivo, sin datos personales, para enviar si quieres.
- Cada nueva versión reproduce tus vuelos de DCS, para detectar lo que empeora.
- Cuaderno de vuelo y cualificaciones VFR, IFR, portaaviones y reabastecimiento, según tus vuelos en DCS.
- Aprende: una frase mal entendida y luego dicha de otra forma se recuerda. Una lista común, releída cada día desde GitHub, beneficia a todos. Puedes proponer tus frases: revisas el texto y lo publicas tú.

**Comodidad**
- Asistente de primer inicio con prueba de radio. «Por qué no responde el ATC»: la causa más probable y su solución.
- Los aviones IA hablan con el ATC en la frecuencia correcta, según lo que hacen de verdad, solo o en grupo.
- Imprevistos en vuelo, opcionales: avión en emergencia, pista ocupada, campo cerrado.
- Página de escuadrón: calificaciones y progreso de cada uno, sin cuenta ni servidor.
- Ventana y guía en cinco idiomas, a elegir en la parte superior de la ventana. Las traducciones las hizo una IA y no las han revisado hablantes nativos.
- Subtítulos en DCS y peticiones por el chat del juego.
- Ventana de Ogma dentro de DCS, cerrada al iniciar, se abre con un atajo: último mensaje, frase que decir, frecuencias, botones de petición. No se modifica ningún archivo de la carpeta de DCS.
- Teclas de radio tomadas de SRS, o un botón del joystick.
- En la página de inicio, las frecuencias, pistas y radioayudas de cualquier aeródromo, del de salida o del más cercano. La ventana en DCS sigue esta opción.
- Páginas de rodillera (kneeboard): una por aeródromo elegido, escritas de una vez y eliminadas con un clic.
- Copiloto, listas de verificación por voz, pantalla en teléfono o tableta.
- Después de cada actualización, una página presenta las novedades. La versión aparece arriba en la ventana.
- Página «Controlador», para que una persona ocupe una posición.

**Teatros:** Cáucaso, Siria, Golfo Pérsico, Nevada, Sinaí, Kola, Afganistán, Irak, Alemania, Atlántico Sur, Normandía y Canal de la Mancha. 473 aeródromos. El detalle del rodaje, con calles y cruces de pista, existe para el Cáucaso y 211 aeródromos de Siria, Alemania, Kola y el Golfo Pérsico. En otros 73 (Nevada, Sinaí, Irak, Afganistán, Atlántico Sur, Siria), las calles son las reales, según OpenStreetMap: un nombre puede diferir de los letreros de DCS.

## Qué modo elegir

| Modo | Dónde | Quién oye al ATC |
| --- | --- | --- |
| **Solo** | En todas partes, incluso en un servidor público | Solo tú |
| **Entre amigos** | En el servidor de otra persona | Quienes tienen Ogma y vuestro código. Controla el Ogma más reciente |
| **Compartido** | En vuestro servidor privado, con [SRS](https://github.com/ciribob/DCS-SimpleRadioStandalone) | Todos los jugadores que sintonicen el ATC. Basta un solo Ogma |

Usa el modo Compartido solo si el anfitrión del servidor está de acuerdo.

## Qué descargas

- **`Ogma.exe`**: todo el programa, en un solo archivo de unos 17 MB.
- **Las voces y el reconocimiento de voz**: unos 600 MB, descargados una sola vez desde Ogma. Después, todo funciona sin conexión.
- **El código fuente**: en este repositorio, para quien quiera leerlo o compilarlo. No hace falta para volar.

## Instalar

1. [Descarga `Ogma.exe`](https://github.com/Complexfr/Ogma---DCS-World-ATC/raw/telechargement/Ogma.exe) y ponlo en una carpeta tuya.
2. Ábrelo. Windows puede mostrar un aviso, porque el programa no está firmado: «Más información» y después «Ejecutar de todas formas».
3. Haz clic en **Descargar las voces**.
4. Haz clic en **Instalar el enlace** y reinicia DCS.
5. En vuelo, sintoniza una frecuencia del ATC, mantén pulsada tu tecla de radio y habla: «Batumi Ground, Colt 1-1, request taxi».

Hace falta un micrófono. SRS solo es obligatorio en los modos Entre amigos y Compartido.

Ogma busca las versiones nuevas por sí mismo: haz clic en «Instalar y reiniciar Ogma» arriba a la derecha. Antes de la versión 0.34.4, o si falla, cierra Ogma y sustituye `Ogma.exe` por [la última versión](../../raw/telechargement/Ogma.exe). Tus ajustes se conservan.

## Estado de las pruebas

Ogma es joven. Esto es lo que se ha comprobado de verdad:

- **En vuelo en DCS**: la conexión, la lectura de las radios, el ATIS, el viento y los cambios de frecuencia, en F/A-18C en el Cáucaso con la versión 0.19.0. La meteorología de la misión, los presets y las conversaciones con rodadura, torre, aproximación y control militar, en F-16C en Senaki con la 0.32.0. La 0.33.0 corrige los fallos vistos en ese vuelo.
- **Entre amigos, en DCS**: el contacto con rodadura y torre, tres Su-25 en Ramat David (Siria). La 0.34.3 corrige los fallos vistos en ese vuelo; todavía no ha volado.
- **En un servidor SRS real, fuera de DCS**: el control compartido entre tres Ogma y el modo Entre amigos.
- **Solo con pruebas automáticas y el simulador integrado**: todo lo demás, incluidos la transición, el portaaviones, los aviones IA, los presets y las misiones.

¿Algo no funciona? Escríbelo en [Issues](../../issues), con el avión, el teatro y la frase dicha.

## Qué cambia Ogma en tu PC

- Nada en la carpeta de instalación de DCS.
- En `Juegos guardados\DCS`: un script en `Scripts\Ogma`, otro en `Scripts\Hooks`, una línea al final de `Export.lua` y las páginas de rodillera que pidas. El botón de desinstalación los quita.
- Tus ajustes, las voces y los registros: `%LOCALAPPDATA%\Ogma`.

Tu micrófono solo se escucha mientras pulsas tu tecla de radio. El sonido no sale de tu PC, salvo en modo Compartido, donde hablas por SRS. Entre amigos, el texto de tus mensajes y tu posición pasan, cifrados, por el servidor SRS. Si activas la ayuda de una IA (en pruebas, apagada por defecto), el texto de los mensajes que el ATC no está seguro de haber entendido va al servicio que elijas, o a un modelo en tu PC. Con VAIVOX, es VAIVOX quien gestiona el micrófono, y envía el texto de lo que dices al ATC a su propia IA si configuraste una: consulta su documentación.

## Compilar

Go 1.27 o posterior, desde cualquier sistema:

```
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -H windowsgui" -o Ogma.exe .
go run ./tools/check test
```

## Licencia

Copyright (C) 2026 Complexfr y colaboradores. Ogma es software libre, bajo la [Licencia Pública General de GNU, versión 3](LICENSE) o, a tu elección, cualquier versión posterior. Se ofrece sin ninguna garantía. Los datos y componentes de terceros conservan su propia licencia.

## Componentes

Consulta [assets/licenses.txt](assets/licenses.txt). Planos de rodaje: datos tomados de [DCS Aerodrome Charts](https://github.com/sivar2311/DCS-Aerodrome-Charts) de sivar2311, CC BY 4.0. Otras calles: © colaboradores de [OpenStreetMap](https://www.openstreetmap.org/copyright), a través de Overture Maps, ODbL 1.0. Ogma no está vinculado a Eagle Dynamics ni a SRS. DCS World es una marca de Eagle Dynamics.
