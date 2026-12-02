// SPDX-License-Identifier: GPL-2.0-or-later
// Copyright (C) 2026 Scott Vail

package xcomsave

import (
	"errors"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// XCOM 2 saves have a variable-length header, which records its own size,
// followed directly by the same kind of LZO-compressed chunks as Enemy
// Unknown saves. The header layout follows Dan Archer's notes
// (https://github.com/danarcher/XCom2ModTool/blob/master/SaveGameFormat.md),
// with two corrections confirmed against real saves: the description starts
// at offset 24, and the DWORD after the language is the CRC of the
// compressed data.

// x2MinHeaderSize is the size of the fixed fields before the first string.
const x2MinHeaderSize = 24

// x2SaveFileName matches the file names of manual saves: "save_Save 6".
var x2SaveFileName = regexp.MustCompile(`^save_Save (\d{1,9})$`)

// X2SlotFromFileName returns the save slot the game expects in the header of
// a save file with the given path, for manual saves, whose files are named
// "save_Save <slot>". The game ties a save to its file through the slot: a
// copy of a save under another file name with the old slot loads, but its
// story events can stall. Set X2Header.SaveSlot to this value when writing a
// save under a new name. Both / and \ separate directories in path, on any
// system, so a Windows path works anywhere.
func X2SlotFromFileName(path string) (slot int32, ok bool) {
	m := x2SaveFileName.FindStringSubmatch(path[strings.LastIndexAny(path, `/\`)+1:])
	if m == nil {
		return 0, false
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return 0, false
	}
	return int32(n), true
}

// IsXCom2 reports whether v is an XCOM 2 save version.
func (v Version) IsXCom2() bool {
	switch v {
	case XCom2, WarOfTheChosen, WarOfTheChosenTLP:
		return true
	}
	return false
}

// X2Header is the uncompressed header of an XCOM 2 save. The header size and
// both checksums are not stored here: they are checked when reading and
// computed when writing.
type X2Header struct {
	Version Version

	// UncompressedSize is the stored uncompressed size of the body. The
	// game may leave it 0; it is written back unchanged.
	UncompressedSize int32
	CampaignNumber   int32
	SaveSlot         int32

	// Description is the text shown in the load screen: lines of save
	// date, save time, save name, mission or location, in-game date and
	// in-game time.
	Description  String
	SaveDateTime String // date and time the save was made, as "date\ntime"
	MapCommand   string
	Tactical     bool
	Ironman      bool
	Autosave     bool
	Quicksave    bool
	Language     string

	// Unknown follows the compressed-data checksum; it has always been 0.
	Unknown int32

	// ArchiveFileVersion and ArchiveLicenseeVersion are the Unreal Engine
	// package versions the body was serialized with (845 and 120 for War
	// of the Chosen).
	ArchiveFileVersion     int32
	ArchiveLicenseeVersion int32

	CampaignStart    string // e.g. "2026.12.02-09.38.52"
	MissionImage     string // UI image path for the load screen
	SaveName         String
	DLCNames         []string
	DLCFriendlyNames []String

	// War of the Chosen (WarOfTheChosen and later) only.
	MissionNumber int32 // -1 for Tactical Quick Launch
	Month         int32
	Turn          int32
	Action        int32
	MissionType   String
	Debug         bool
	PreMission    bool
	PostMission   bool

	// WarOfTheChosenTLP only.
	Ladder bool
}

// X2Save is an XCOM 2 saved game: its header and the sections of its body.
// Sections[0] holds the XComGameStateHistory and all game state objects.
type X2Save struct {
	Header   X2Header
	Sections []X2Section
}

// ReadX2File reads an XCOM 2 save file.
func ReadX2File(path string) (*X2Save, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ReadX2(b)
}

// ReadX2 parses an XCOM 2 save, verifying its checksums, decompressing its
// body and parsing the objects in it.
func ReadX2(data []byte) (save *X2Save, err error) {
	defer recoverFormatError(&err)
	hdr, size := readX2Header(data)
	body, err := decompress(data, size, hdr.Version)
	if err != nil {
		return nil, err
	}
	return &X2Save{Header: hdr, Sections: parseX2Body(body)}, nil
}

// UncompressedBytes serializes the save body without the header or
// compression.
func (s *X2Save) UncompressedBytes() ([]byte, error) {
	return x2BodyBytes(s.Sections)
}

// ReadX2Header parses only the header of an XCOM 2 save, verifying its
// checksums.
func ReadX2Header(data []byte) (hdr X2Header, err error) {
	defer recoverFormatError(&err)
	hdr, _ = readX2Header(data)
	return hdr, nil
}

// readX2Header parses the header and returns it with its size, which is
// where the compressed data starts.
func readX2Header(data []byte) (X2Header, int) {
	var h X2Header
	r := &reader{b: data}
	h.Version = Version(r.int32())
	if !h.Version.IsXCom2() {
		panic(&UnsupportedVersionError{h.Version})
	}
	size := int(r.int32())
	if size < x2MinHeaderSize || size > len(data) {
		r.fail("invalid header size %d", size)
	}
	// The header CRC covers the whole header, with the CRC itself zeroed.
	hdrCRC := uint32(r.int32())
	hdr := append([]byte(nil), data[:size]...)
	clear(hdr[8:12])
	if c := crc32b(hdr); c != hdrCRC {
		panic(&CRCError{Header: true, Expected: hdrCRC, Actual: c})
	}

	// Read the fields from the header alone, so a malformed header cannot
	// run into the compressed data.
	r.b = data[:size]
	h.UncompressedSize = r.int32()
	h.CampaignNumber = r.int32()
	h.SaveSlot = r.int32()
	h.Description, _ = r.unicodeString(true)
	h.SaveDateTime, _ = r.unicodeString(true)
	h.MapCommand = r.string()
	h.Tactical = r.bool32()
	h.Ironman = r.bool32()
	h.Autosave = r.bool32()
	h.Quicksave = r.bool32()
	h.Language = r.string()
	bodyCRC := uint32(r.int32())
	h.Unknown = r.int32()
	h.ArchiveFileVersion = r.int32()
	h.ArchiveLicenseeVersion = r.int32()
	h.CampaignStart = r.string()
	h.MissionImage = r.string()
	h.SaveName, _ = r.unicodeString(true)
	n := r.count("DLC name")
	for i := 0; i < n; i++ {
		h.DLCNames = append(h.DLCNames, r.string())
	}
	n = r.count("DLC friendly name")
	for i := 0; i < n; i++ {
		s, _ := r.unicodeString(true)
		h.DLCFriendlyNames = append(h.DLCFriendlyNames, s)
	}
	if h.Version >= WarOfTheChosen {
		h.MissionNumber = r.int32()
		h.Month = r.int32()
		h.Turn = r.int32()
		h.Action = r.int32()
		h.MissionType, _ = r.unicodeString(true)
		h.Debug = r.bool32()
		h.PreMission = r.bool32()
		h.PostMission = r.bool32()
	}
	if h.Version >= WarOfTheChosenTLP {
		h.Ladder = r.bool32()
	}
	if r.pos != size {
		r.fail("header fields end at 0x%x but the header size is 0x%x", r.pos, size)
	}

	if c := crc32b(data[size:]); c != bodyCRC {
		panic(&CRCError{Header: false, Expected: bodyCRC, Actual: c})
	}
	return h, size
}

// count reads a list length, which must be non-negative and leave room for
// at least that many 4-byte entries.
func (r *reader) count(what string) int {
	n := int(r.int32())
	if n < 0 || !r.has(4*n) {
		r.fail("invalid %s count %d", what, n)
	}
	return n
}

// WriteFile writes the save in binary form.
func (s *X2Save) WriteFile(path string) error {
	b, err := s.Bytes()
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

// Bytes serializes the save in binary form: the header, then the body
// compressed in 128 KB chunks.
//
// The game's LZO compressor is not the LZO1X-1 used here, so the compressed
// chunks (and the checksum of them) differ from the ones the game wrote; the
// decompressed body is unchanged.
func (s *X2Save) Bytes() ([]byte, error) {
	if !s.Header.Version.IsXCom2() {
		return nil, &UnsupportedVersionError{s.Header.Version}
	}
	if len(s.Sections) == 0 {
		return nil, errors.New("save body is empty")
	}
	// The game loads each section as a separate stream of chunks, so a
	// chunk must not span two sections: a save whose X2EventManager starts
	// inside a chunk loads, but its story events never fire.
	var compressed []byte
	for si := range s.Sections {
		sb, err := x2SectionBytes(&s.Sections[si], si)
		if err != nil {
			return nil, err
		}
		if compressed, err = appendCompressed(compressed, sb, s.Header.Version); err != nil {
			return nil, err
		}
	}
	hdr, err := writeX2Header(&s.Header, crc32b(compressed))
	if err != nil {
		return nil, err
	}
	return append(hdr, compressed...), nil
}

// writeX2Header serializes the header, given the CRC of the compressed data
// that will follow it.
func writeX2Header(h *X2Header, bodyCRC uint32) ([]byte, error) {
	if !h.Version.IsXCom2() {
		return nil, &UnsupportedVersionError{h.Version}
	}
	w := &writer{b: make([]byte, 0, 512)}
	w.int32(int32(h.Version))
	w.int32(0) // header size, filled in below
	w.int32(0) // header CRC, filled in below
	w.int32(h.UncompressedSize)
	w.int32(h.CampaignNumber)
	w.int32(h.SaveSlot)
	w.unicodeString(h.Description)
	w.unicodeString(h.SaveDateTime)
	w.string(h.MapCommand)
	w.bool32(h.Tactical)
	w.bool32(h.Ironman)
	w.bool32(h.Autosave)
	w.bool32(h.Quicksave)
	w.string(h.Language)
	w.int32(int32(bodyCRC))
	w.int32(h.Unknown)
	w.int32(h.ArchiveFileVersion)
	w.int32(h.ArchiveLicenseeVersion)
	w.string(h.CampaignStart)
	w.string(h.MissionImage)
	w.unicodeString(h.SaveName)
	w.int32(int32(len(h.DLCNames)))
	for _, s := range h.DLCNames {
		w.string(s)
	}
	w.int32(int32(len(h.DLCFriendlyNames)))
	for _, s := range h.DLCFriendlyNames {
		w.unicodeString(s)
	}
	if h.Version >= WarOfTheChosen {
		w.int32(h.MissionNumber)
		w.int32(h.Month)
		w.int32(h.Turn)
		w.int32(h.Action)
		w.unicodeString(h.MissionType)
		w.bool32(h.Debug)
		w.bool32(h.PreMission)
		w.bool32(h.PostMission)
	}
	if h.Version >= WarOfTheChosenTLP {
		w.bool32(h.Ladder)
	}
	if w.err != nil {
		return nil, w.err
	}
	le.PutUint32(w.b[4:], uint32(len(w.b)))
	le.PutUint32(w.b[8:], crc32b(w.b)) // computed with the CRC field still 0
	return w.b, nil
}
