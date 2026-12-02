# go-xcomsave

A pure-Go library and command-line tools for reading and writing
**XCOM: Enemy Unknown / Enemy Within** saved games. It is a Go port of
[tracktwo/xcomsave](https://github.com/tracktwo/xcomsave), the C++ library
behind `xcom2json` / `json2xcom`, and is compatible with it: it reads and
writes the same binary saves and the same JSON format.

- Enemy Unknown (0x0f), Enemy Within (0x10) and Enemy Within Android (0x13)
  saves.
- XCOM 2, War of the Chosen and War of the Chosen with the Tactical Legacy
  Pack (0x14, 0x15, 0x16) saves, to and from JSON too (see [XCOM 2](#xcom-2)
  below).
- No cgo or external tools.
- Reading a save and writing it back produces a byte-identical file, and the
  JSON output is byte-identical to `xcom2json.exe`'s.

```sh
go get github.com/scottvail/go-xcomsave
```

## Library

```go
import "github.com/scottvail/go-xcomsave"

save, err := xcomsave.ReadFile("save62")                     // binary save -> model
js := save.MarshalXComJSON(xcomsave.JSONOptions{CRLF: true}) // model -> xcom2json JSON
save, err = xcomsave.ReadJSONFile("save62.json")             // JSON -> model
err = save.WriteFile("save62")                               // model -> binary save
```

The model (`Save`, `Checkpoint`, `IntProperty`, `StrProperty`, ...) can be
edited directly; `xcomsave.Find(props, "iRank")` looks up a property by name.

Notes:

- PC saves are LZO1X-compressed in 128 KB chunks (Android uses zlib). The
  [`lzo`](lzo/) subpackage is a port of minilzo's LZO1X-1 and reproduces the
  game's compressed output exactly.
- `xcom2json.exe` writes CRLF line endings, as `JSONOptions{CRLF: true}` does.
  The reference copy in `testdata/` is stored with LF.
- xcom2json writes floats with 6 significant digits, which can change the
  last bit of a float on the way back. `JSONOptions{ExactFloats: true}` writes
  them losslessly.
- Strings that are not wide (`is_wide: false`) are stored as Latin-1; writing
  characters outside Latin-1 to one returns an error rather than corrupting it.
- Tactical (mid-mission) saves are rejected, as in the original tools.

### XCOM 2

XCOM 2 saves have their own reader and writer:

```go
save, err := xcomsave.ReadX2File("save_Save 0")
fmt.Println(save.Header.SaveName.Str, save.Header.DLCFriendlyNames)

// Sections[0] is the game state history: every version of every game state
// object, oldest first. Rename the current version of a soldier:
objs := save.Sections[0].Objects
for i := len(objs) - 1; i >= 0; i-- {
	if name, ok := xcomsave.Find(objs[i].Properties, "strFirstName").(*xcomsave.StrProperty); ok {
		name.Value.Str = "Jane"
		break
	}
}
err = save.WriteFile("save_Save 1") // recompress, update both checksums
```

`X2Header` holds every header field. The body is a list of sections of
objects (`X2Object`: class name, properties and any natively serialized
data); the first section is the `XComGameStateHistory` and its game state
objects, the second the `X2EventManager`. Properties use the same types as
Enemy Unknown saves, plus `DelegateProperty` and `InterfaceProperty`. Data the
package cannot decode is kept as raw bytes (`RawProperty`, `X2Object.NativeData`
and `X2Object.Unparsed`), so a save always writes back with the same contents.

Saves written this way do not match the game's compressed bytes (the game uses
a different LZO compressor), but their decompressed contents are identical,
and the game loads them: a War of the Chosen save rewritten by this package,
and one with an edited soldier name and supplies count, loaded and played
normally, story events included. Notes:

- Each section is compressed separately, as the game does: the game loads the
  sections as separate streams, and a save with a chunk spanning the end of
  the history and the start of the `X2EventManager` loads, but its story
  events never fire.
- The game ties a save to its file through the save slot in the header:
  manual saves are named `save_Save <slot>`. An exact copy of a save under
  another name (`save_Save 0` copied to `save_Save 3`, still slot 0) loads,
  but its story progression stalls. To write a save under a new name, set
  `Header.SaveSlot` to match; `X2SlotFromFileName` gives the slot for a file
  name. The save name and description can stay as they are.

Base XCOM 2 (0x14) saves have been tested against a real save, which
parses and round-trips exactly, and whose rewritten copy loads and plays in
the game with its story intact; they differ from War of the Chosen ones in
their header fields and archive licensee version (108, not 120), and can
have more sections (an `X2ImageCaptureManager` section follows the event
manager). Plain War of the Chosen (0x15) saves follow the documented layout
but have not yet been tested against a real save.

XCOM 2 saves convert to and from JSON too, in their own layout (a header,
then sections of objects, each with its properties in the same format as for
Enemy Unknown saves). Floats are always written with full precision, so the
JSON converts back to the same save:

```go
js := save.MarshalXComJSON(xcomsave.JSONOptions{})
save, err = xcomsave.UnmarshalX2JSON(js) // or ReadX2JSONFile
```

`xcomsave.JSONVersion` reports which game a JSON file is for.

## Command-line tools

Go equivalents of the original tools. Download them from the
[Releases page](https://github.com/scottvail/go-xcomsave/releases/latest):
`xcom-tools_<version>_<os>_<arch>.zip`, for Linux (amd64, arm64), Windows
(amd64) and macOS (a signed, notarized universal build for Intel and Apple
Silicon). Or install them with Go:

```sh
go install github.com/scottvail/go-xcomsave/cmd/xcom2json@latest
go install github.com/scottvail/go-xcomsave/cmd/json2xcom@latest

xcom2json [-o out.json] [-crlf|-lf] [-exact-floats] save62
json2xcom [-o save62] save62.json
```

Both tools handle XCOM 2 saves as well, telling the games apart by the
version in the save or JSON header. When `json2xcom` writes an XCOM 2 save to
a file named `save_Save <slot>`, it sets the save slot in the header to match,
as the game requires (see the notes above); `-slot <n>` sets it explicitly.

## Building

Requires Go 1.24 or later. Everything is pure Go (no cgo), so no C compiler
is needed and every platform can be cross-compiled from any host.

```sh
git clone https://github.com/scottvail/go-xcomsave
cd go-xcomsave

go build ./...    # build the library and tools (checks that everything compiles)
go test ./...     # run the tests
go vet ./...      # static checks, as run in CI
```

Build the command-line tools into `dist/`:

```sh
go build -trimpath -ldflags "-s -w" -o dist/ ./cmd/...
```

Cross-compile them for another platform by setting `GOOS` and `GOARCH`, for
example:

```sh
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o dist/windows-amd64/ ./cmd/...
GOOS=linux   GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o dist/linux-arm64/   ./cmd/...
GOOS=darwin  GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o dist/darwin-arm64/  ./cmd/...
```

On Windows PowerShell, set the variables first instead:
`$env:GOOS="linux"; $env:GOARCH="arm64"; go build ...`.

To work on go-xcomsave together with a program that uses it, add both to a Go
workspace from the program's directory, and the program builds against your
local copy:

```sh
go work init . ../go-xcomsave
```

### Releasing

Pushing a `v*` tag (`git tag v1.0.1 && git push origin v1.0.1`) runs
[.github/workflows/release.yml](.github/workflows/release.yml), which builds the
release archives and publishes them as a GitHub Release. The macOS binaries are
signed and notarized when the repository has these secrets: `MACOS_CERT_P12`
(the Developer ID Application certificate and key, exported as `.p12` and
base64 encoded), `MACOS_CERT_PASSWORD`, and an App Store Connect API key as
`NOTARY_KEY_P8`, `NOTARY_KEY_ID` and `NOTARY_ISSUER_ID`. Without them the
release is still built, unsigned. To release an existing tag, run the workflow
by hand from the Actions tab and enter the tag.

## Test data

`testdata/save62` and `testdata/x-eu-save62.json` are an Enemy Unknown save
and its `xcom2json.exe` output, the reference for the file format. They are
stored byte for byte (see `.gitattributes`), so make sure git does not
convert their line endings.

`testdata/x2-wotc-save0` and `testdata/x2-wotc-save5` are War of the Chosen
(Tactical Legacy Pack) saves made at the Avenger, during and after the
tutorial, and `testdata/x2-save2` is a base XCOM 2 save (with the day-one
DLC) made at the Avenger: together the reference for the XCOM 2 format.

## License

Copyright (C) 2026 Scott Vail.

This program is free software; you can redistribute it and/or modify it under
the terms of the GNU General Public License as published by the Free Software
Foundation; either version 2 of the License, or (at your option) any later
version. See [LICENSE](LICENSE) for the full text.

This program is distributed in the hope that it will be useful, but WITHOUT ANY
WARRANTY; without even the implied warranty of MERCHANTABILITY or FITNESS FOR A
PARTICULAR PURPOSE.

The `xcomsave` package is a port of
[xcomsave](https://github.com/tracktwo/xcomsave) (Copyright (C) 2015 tracktwo,
GPL v2 or later), and the `lzo` package is a port of
[minilzo](http://www.oberhumer.com/opensource/lzo/) (Copyright (C) 1996-2015
Markus F.X.J. Oberhumer, GPL v2 or later). This project is not affiliated with
either.

The XCOM 2 header layout is based on Dan Archer's reverse-engineered
[XCOM 2 save game file format](https://github.com/danarcher/XCom2ModTool/blob/master/SaveGameFormat.md)
notes, in particular the field names and order and the version-specific
fields. Two details differ from those notes, confirmed against real saves: the
description starts at offset 24, and the value after the language is the CRC
of the compressed data.
