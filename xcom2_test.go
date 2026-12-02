// SPDX-License-Identifier: GPL-2.0-or-later
// Copyright (C) 2026 Scott Vail

package xcomsave

import (
	"bytes"
	"errors"
	"os"
	"reflect"
	"testing"
)

// exampleX2Save is a War of the Chosen (Tactical Legacy Pack) save made at
// the Avenger.
const exampleX2Save = "testdata/x2-wotc-save0"

func readX2Example(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile(exampleX2Save)
	if err != nil {
		t.Skip("example XCOM 2 save not present")
	}
	return b
}

func TestX2ReadHeader(t *testing.T) {
	h, err := ReadX2Header(readX2Example(t))
	if err != nil {
		t.Fatal(err)
	}
	want := X2Header{
		Version:                WarOfTheChosenTLP,
		CampaignNumber:         1,
		SaveSlot:               0,
		Description:            String{Str: "12/2/2026\n9:39\nSave 0\nGeoscape\n3/1/2035\n4:00 AM"},
		SaveDateTime:           String{Str: "12/2/2026\n9:39"},
		MapCommand:             "open Avenger_Root?game=XComGame.XComHeadQuartersGame",
		Language:               "INT",
		ArchiveFileVersion:     845,
		ArchiveLicenseeVersion: 120,
		CampaignStart:          "2026.12.02-09.38.52",
		MissionImage:           "UILibrary_MissionImages.Missions_Strategy_Generic",
		SaveName:               String{Str: "Save 0"},
		DLCNames:               []string{"XCom_DLC_Day0", "TLE", "DLC_3", "DLC_2", "DLC_1"},
		DLCFriendlyNames: []String{
			{Str: "Resistance Warrior Pack"}, {Str: "Tactical Legacy Pack"},
			{Str: "Shen's Last Gift"}, {Str: "Alien Hunters"}, {Str: "Anarchy's Children"},
		},
		MissionNumber: 1,
		Month:         1,
	}
	if !reflect.DeepEqual(h, want) {
		t.Fatalf("header mismatch:\n got %+v\nwant %+v", h, want)
	}
}

// TestX2HeaderBytes checks that writing the header back, with the original
// compressed data's CRC, reproduces the original header byte for byte.
func TestX2HeaderBytes(t *testing.T) {
	orig := readX2Example(t)
	h, size := readX2Header(orig)
	out, err := writeX2Header(&h, crc32b(orig[size:]))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out, orig[:size]) {
		t.Fatalf("header differs:\n got % x\nwant % x", out, orig[:size])
	}
}

func TestX2RoundTrip(t *testing.T) {
	orig := readX2Example(t)
	s, err := ReadX2(orig)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := Decompress(orig)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) != 1271679 {
		t.Fatalf("decompressed body is %d bytes, want 1271679", len(raw))
	}
	// The parsed body serializes back to exactly the decompressed data.
	body, err := s.UncompressedBytes()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(body, raw) {
		i := 0
		for i < len(body) && i < len(raw) && body[i] == raw[i] {
			i++
		}
		t.Fatalf("body differs at offset 0x%x (len %d vs %d)", i, len(body), len(raw))
	}

	out, err := s.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	s2, err := ReadX2(out)
	if err != nil {
		t.Fatalf("re-reading written save: %v", err)
	}
	if !reflect.DeepEqual(s2.Header, s.Header) {
		t.Fatalf("header changed:\n got %+v\nwant %+v", s2.Header, s.Header)
	}
	if !reflect.DeepEqual(s2.Sections, s.Sections) {
		t.Fatal("body changed after writing and reading back")
	}
}

func TestX2CorruptSave(t *testing.T) {
	orig := readX2Example(t)
	size := int(le.Uint32(orig[4:]))
	var crcErr *CRCError

	bad := append([]byte(nil), orig...)
	bad[0x30] ^= 1 // inside the description
	if _, err := ReadX2(bad); !errors.As(err, &crcErr) || !crcErr.Header {
		t.Fatalf("corrupt header: expected header *CRCError, got %v", err)
	}

	bad = append([]byte(nil), orig...)
	bad[size+5000] ^= 1
	if _, err := ReadX2(bad); !errors.As(err, &crcErr) || crcErr.Header {
		t.Fatalf("corrupt body: expected compressed-data *CRCError, got %v", err)
	}

	for _, n := range []int{0, 3, 8, 100, size - 1, size, size + 10, len(orig) - 1} {
		if _, err := ReadX2(orig[:n]); err == nil {
			t.Fatalf("truncated to %d: expected error", n)
		}
	}
}

func TestX2WrongGame(t *testing.T) {
	var verr *UnsupportedVersionError
	if _, err := Read(readX2Example(t)); !errors.As(err, &verr) {
		t.Fatalf("Read of an XCOM 2 save: expected *UnsupportedVersionError, got %v", err)
	}
	if _, err := ReadX2(readExample(t)); !errors.As(err, &verr) {
		t.Fatalf("ReadX2 of an Enemy Unknown save: expected *UnsupportedVersionError, got %v", err)
	}
}

// TestX2Versions round-trips synthetic saves of each version, since the
// version decides which trailing header fields exist.
func TestX2Versions(t *testing.T) {
	body := synthX2Sections()
	for _, v := range []Version{XCom2, WarOfTheChosen, WarOfTheChosenTLP} {
		h := X2Header{
			Version:                v,
			CampaignNumber:         3,
			SaveSlot:               7,
			Description:            String{Str: "Сохранение\nüber", IsWide: true},
			SaveDateTime:           String{Str: "1/2/2027\n10:11"},
			MapCommand:             "open Avenger_Root",
			Ironman:                true,
			Language:               "RUS",
			ArchiveFileVersion:     845,
			ArchiveLicenseeVersion: 108,
			SaveName:               String{Str: "Ironman"},
			DLCNames:               []string{"DLC_1"},
			DLCFriendlyNames:       []String{{Str: "Охотники", IsWide: true}},
		}
		wantSize := 0
		if v >= WarOfTheChosen {
			h.MissionNumber, h.Month, h.Turn, h.Action = 12, 4, 3, 9
			h.MissionType = String{Str: "Retaliation"}
			h.PostMission = true
			wantSize += 4*4 + 4 + len("Retaliation") + 1 + 3*4
		}
		if v >= WarOfTheChosenTLP {
			h.Ladder = true
			wantSize += 4
		}
		s := &X2Save{Header: h, Sections: body}
		out, err := s.Bytes()
		if err != nil {
			t.Fatalf("%v: %v", v, err)
		}
		s2, err := ReadX2(out)
		if err != nil {
			t.Fatalf("%v: %v", v, err)
		}
		if !reflect.DeepEqual(s2.Header, h) || !reflect.DeepEqual(s2.Sections, body) {
			t.Fatalf("%v: round trip changed the save:\n got %+v\nwant %+v", v, s2.Header, h)
		}
		// The version-specific fields add exactly the expected bytes.
		base := *s2
		base.Header.Version = XCom2
		hb, _ := writeX2Header(&base.Header, 0)
		hv, _ := writeX2Header(&s2.Header, 0)
		if len(hv)-len(hb) != wantSize {
			t.Fatalf("%v: version fields take %d bytes, want %d", v, len(hv)-len(hb), wantSize)
		}
	}
}

func TestX2SlotFromFileName(t *testing.T) {
	for path, want := range map[string]int32{
		"save_Save 6":                       6,
		"C:/Users/x/Saves/save_Save 12":     12,
		`C:\Users\x\Saves\save_Save 0`:      0,
		"save_Save 6.json":                  -1,
		"save_Autosave":                     -1,
		"x2-wotc-save5":                     -1,
		"save_Save 99999999999999999999999": -1,
	} {
		got, ok := X2SlotFromFileName(path)
		if !ok {
			got = -1
		}
		if got != want {
			t.Errorf("X2SlotFromFileName(%q) = %d, want %d", path, got, want)
		}
	}
}
