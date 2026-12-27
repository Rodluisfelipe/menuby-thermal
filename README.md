# Menuby Thermal

**A free, open source Windows driver for ESC/POS receipt printers.** 80 mm and 58 mm, USB and network.

[Español](README.es.md)

![The assistant, and receipts printed through the driver](docs/hero.png)

The driver that came with your receipt printer is probably on a CD, or on a download site you would rather not trust. This one is a single small file whose code you can read.

> **Beta.** Tested on real Windows with a simulated network printer, and not yet on real paper. If you try it on your printer, please [tell us how it went](../../issues/new?template=printer.yml).

## Install

1. Download `menuby-thermal.exe` from [Releases](../../releases).
2. Open it and choose the paper width.
3. Pick your printer and print a test.

Any program can now print receipts: your browser, Word, your point of sale. The paper stops where the content ends.

Needs 64-bit (x64) Windows 10 or 11. If SmartScreen warns about an unknown publisher, read [how releases are signed](CODE_SIGNING.md).

## What it does

- **Paper:** continuous roll, fixed lengths or your own size.
- **Cutter:** at the end, after each page, or just feed to the tear bar.
- **Cash drawer:** one or two, before or after printing.
- **Beep, extra feed and logos** stored in the printer.
- **Network printers:** finds them for you, with no port settings to fill in.
- **English and Spanish.**

Change the options in Windows: *Printer properties → Device Settings*.

## Set up many computers

Run these as administrator:

```bat
menuby-thermal install --paper 80 --port USB001 --drawer 1-before
menuby-thermal install --paper 58 --ip 192.168.1.50 --beep after
menuby-thermal test --paper 80
menuby-thermal uninstall
```

It is a windowed program, so in scripts use `start /wait menuby-thermal ...`. `menuby-thermal help` lists everything.

## See a receipt without paper

Developers can turn a print job into a picture:

```bat
menuby-thermal install --paper 80 --port FILE:
menuby-thermal test --paper 80 --out receipt.prn
menuby-thermal preview receipt.prn receipt.png
```

It reads the image data this driver sends. ESC/POS text commands from other programs are not drawn yet.

## Will it work with my printer?

It should work with printers that understand the ESC/POS raster command `GS v 0` at 203 dpi, which is most of them. See the [list of tested printers](PRINTERS.md), and please add yours: it takes a minute and helps the next person.

It does not work on Windows on ARM. Windows' *protected print mode* blocks third-party drivers, this one included.

## How it works

There is no custom DLL. Windows already includes a print engine, Unidrv, that needs only a text file describing the printer. This project [writes that file](internal/gpd/gpd.go) and installs it with the standard Windows calls.

Every change is tested on a real Windows: the driver is installed, prints to a file and to a fake network printer, updates itself, undoes a broken update and uninstalls. The test [checks the dots](e2e_test.go) that would reach the paper.

## Updates and privacy

The beta does not update itself: look at the releases page for new versions. The code for signed automatic updates is ready and will be turned on in a later release.

There is no telemetry, no account and no connection to the internet. The network search runs only when you ask for it.

## Contributing

Bug reports, printer reports and translations are welcome: see [CONTRIBUTING.md](CONTRIBUTING.md).

Made by [Menuby](https://menuby.tech), digital menus and point of sale for restaurants. [MIT License](LICENSE); the [name and logo](TRADEMARKS.md) are not included.
