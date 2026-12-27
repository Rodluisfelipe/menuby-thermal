# Menuby Thermal

**Driver libre y gratuito de Windows para impresoras térmicas ESC/POS.** De 80 y 58 mm, por USB y por red.

[English](README.md)

![El asistente y tiquetes impresos con el driver](docs/hero.png)

El driver de tu impresora seguramente venía en un CD, o está en una página de descargas poco confiable. Este es un solo archivo pequeño y su código está a la vista.

> **Beta.** Probado en un Windows real con una impresora de red simulada, y todavía no en papel de verdad. Si lo usas con tu impresora, [cuéntanos cómo te fue](../../issues/new?template=printer.yml).

## Instalar

1. Descarga `menuby-thermal.exe` desde [Releases](../../releases).
2. Ábrelo y elige el ancho del papel.
3. Escoge tu impresora e imprime una prueba.

Desde ahí cualquier programa puede imprimir tiquetes: el navegador, Word o tu punto de venta. El papel termina donde acaba el contenido.

Necesita Windows 10 u 11 de 64 bits (x64). Si Windows avisa que el editor es desconocido, lee [cómo se firman las versiones](CODE_SIGNING.md) (en inglés).

## Qué trae

- **Papel:** rollo continuo, largos fijos o tu propia medida.
- **Corte:** al terminar, en cada página o solo avanzar para arrancar.
- **Cajón de dinero:** uno o dos, antes o después de imprimir.
- **Pitido, avance extra y logos** guardados en la impresora.
- **Impresoras de red:** las busca por ti, sin configurar puertos.
- **Español e inglés.**

Las opciones se cambian en Windows: *Propiedades de impresora → Configuración de dispositivo*.

Para instalar por comando, ver tiquetes sin papel y conocer los detalles técnicos, mira el [README en inglés](README.md).

## ¿Sirve con mi impresora?

Debería servir con las que entienden la orden ESC/POS `GS v 0` a 203 ppp, que son la mayoría. Mira la [lista de impresoras probadas](PRINTERS.md) y agrega la tuya.

No funciona en Windows ARM ni con el *modo de impresión protegida* de Windows activado.

## Privacidad

La beta no se actualiza sola: mira la página de versiones. No se conecta a internet, no recoge datos ni pide cuenta.

Hecho por [Menuby](https://menuby.tech), menú digital y punto de venta para restaurantes. [Licencia MIT](LICENSE); el [nombre y el logo](TRADEMARKS.md) no están incluidos.
