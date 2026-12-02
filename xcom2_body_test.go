// SPDX-License-Identifier: GPL-2.0-or-later
// Copyright (C) 2026 Scott Vail

package xcomsave

import (
	"bytes"
	"math/rand"
	"os"
	"reflect"
	"strings"
	"testing"
)

// synthX2Sections builds a body using every kind of property and object
// layout the model supports. Its long string makes it span several chunks.
func synthX2Sections() []X2Section {
	stat := func(typ string, v float32) []Property {
		return []Property{
			&ByteProperty{"Type", "ECharStatType", typ, 0},
			&FloatProperty{"CurrentValue", v},
		}
	}
	unit := []Property{
		&IntProperty{"ObjectID", 42},
		&StrProperty{"strFirstName", String{Str: "Jane"}},
		&StrProperty{"strNickName", String{Str: "Ангел", IsWide: true}},
		&StrProperty{"strBackground", String{Str: strings.Repeat("A long story. ", 15000)}},
		&NameProperty{"m_TemplateName", "Soldier", 0},
		&BoolProperty{"bIsFemale", true},
		&FloatProperty{"KillCount", 3},
		&ObjectProperty{"Owner", 7},
		&InterfaceProperty{"VisibilityInterface", 123},
		&DelegateProperty{"BuildVisualizationFn", 191, "BuildVisualizationForNarrative", 0, "XComGame.XComGameState_Objective"},
		&ByteProperty{"ControllingPlayer", "None", "None", 3},
		&StructProperty{Name: "Location", StructName: "Vector", NativeData: make([]byte, 12)},
		&StructProperty{Name: "Ref", StructName: "StateObjectReference", Properties: []Property{&IntProperty{"ObjectID", 9}}},
		&RawProperty{Name: "Tile", Type: "StructProperty", TypeName: "TTile", Data: []byte{1, 0, 0, 0, 2, 0, 0, 0, 3, 0, 0, 0}},
		&RawProperty{Name: "Weird", Type: "ClassProperty", Data: []byte{5, 0, 0, 0}},
		&StaticArrayProperty{Name: "CharacterStats", Properties: []Property{
			&StructProperty{Name: "CharacterStats", StructName: "CharacterStat", Properties: stat("eStat_HP", 4)},
			&StructProperty{Name: "CharacterStats", StructName: "CharacterStat", Properties: stat("eStat_Offense", 65)},
		}},
		// Elements at their default value are omitted from static arrays.
		&StaticArrayProperty{Name: "aTraversals", Properties: []Property{
			&IntProperty{"aTraversals", 1}, &IntProperty{"aTraversals", 1},
		}, Indexes: []int32{1, 4}},
		&StaticArrayProperty{Name: "aBonus", Properties: []Property{
			&IntProperty{"aBonus", 5}, &IntProperty{"aBonus", 6},
		}, Indexes: []int32{0, 2}},
		&NumberArrayProperty{"InventoryItems", []int32{10, 11, 12}},
		&StringArrayProperty{"Names", []String{{Str: "a"}, {Str: "b"}}},
		&EnumArrayProperty{"Traits", []EnumValue{{"eTrait_A", 0}, {"eTrait_B", 2}}},
		&StructArrayProperty{"Refs", [][]Property{{&IntProperty{"ObjectID", 1}}, {&IntProperty{"ObjectID", 2}}}},
		&ArrayProperty{Name: "Empty"},
		&ArrayProperty{Name: "Tiles", ArrayBound: 1, DataLength: 6, Data: []byte{1, 2, 3, 4, 5, 6}},
	}
	return []X2Section{
		{
			ArchiveFileVersion: 845, ArchiveLicenseeVersion: 120,
			Objects: []X2Object{
				{ClassName: "XComGameStateHistory", Outer: -1, TableUnknown: [3]int32{-1, 0, -1}, Prefix: -1,
					Properties: []Property{&IntProperty{"NumSessions", 1}}, NativeData: []byte{0, 0, 0, 0}},
				{ClassName: "XComGameState", Outer: 0, TableUnknown: [3]int32{-1, 300, -1}, Prefix: -1,
					Properties: []Property{&NumberArrayProperty{"GameStates", []int32{2, 3}}}},
				{ClassName: "XComGameState_Unit", Outer: 1, TableUnknown: [3]int32{-1, 3772, 5}, Prefix: -1,
					Properties: unit, NativeData: []byte{1, 2, 3, 4}},
				{ClassName: "XComGameState_ModThing", Outer: 1, TableUnknown: [3]int32{-1, 99, 6}, Prefix: -1,
					Unparsed: []byte{0xde, 0xad, 0xbe, 0xef}},
			},
		},
		{
			ArchiveFileVersion: 845, ArchiveLicenseeVersion: 120,
			Objects: []X2Object{
				{ClassName: "X2EventManager", Outer: -1, TableUnknown: [3]int32{-1, 0, -1}, Prefix: -1,
					NativeData: bytes.Repeat([]byte{7}, 100)},
			},
		},
	}
}

// TestX2BodySynthetic checks that every property kind and object layout
// survives writing and parsing.
func TestX2BodySynthetic(t *testing.T) {
	want := synthX2Sections()
	b, err := x2BodyBytes(want)
	if err != nil {
		t.Fatal(err)
	}
	var got []X2Section
	func() {
		defer recoverFormatError(&err)
		got = parseX2Body(b)
	}()
	if err != nil {
		t.Fatal(err)
	}
	for si := range want {
		for oi := range want[si].Objects {
			w, g := want[si].Objects[oi], got[si].Objects[oi]
			for pi := range w.Properties {
				if pi >= len(g.Properties) || !reflect.DeepEqual(g.Properties[pi], w.Properties[pi]) {
					t.Errorf("section %d object %d property %d: got %#v, want %#v", si, oi, pi, at(g.Properties, pi), w.Properties[pi])
				}
			}
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatal("synthetic body did not round trip")
	}
}

func at(p []Property, i int) Property {
	if i < len(p) {
		return p[i]
	}
	return nil
}

// TestX2BodyStructure checks the parsed structure of the example save.
func TestX2BodyStructure(t *testing.T) {
	s, err := ReadX2(readX2Example(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Sections) != 2 || len(s.Sections[0].Objects) != 1426 || len(s.Sections[1].Objects) != 1 {
		t.Fatalf("unexpected sections: %d", len(s.Sections))
	}
	if c := s.Sections[0].Objects[0].ClassName; c != "XComGameStateHistory" {
		t.Fatalf("first object is %s", c)
	}
	if c := s.Sections[1].Objects[0].ClassName; c != "X2EventManager" {
		t.Fatalf("second section holds %s", c)
	}
	native := map[string]int{}
	for _, sec := range s.Sections {
		if sec.ArchiveFileVersion != s.Header.ArchiveFileVersion || sec.ArchiveLicenseeVersion != s.Header.ArchiveLicenseeVersion {
			t.Errorf("section archive versions %d/%d differ from the header's", sec.ArchiveFileVersion, sec.ArchiveLicenseeVersion)
		}
		for _, o := range sec.Objects {
			if o.Unparsed != nil {
				t.Errorf("%s: properties not parsed", o.ClassName)
			}
			if len(o.NativeData) > 0 {
				native[o.ClassName]++
			}
			walkProps(o.Properties, func(p Property) {
				if r, ok := p.(*RawProperty); ok {
					t.Errorf("%s: undecoded %s %s (%s, %d bytes)", o.ClassName, r.Type, r.Name, r.TypeName, len(r.Data))
				}
			})
		}
	}
	want := map[string]int{
		"XComGameStateHistory": 1, "XComGameState_HeadquartersXCom": 100,
		"XComGameState_Unit": 64, "XComGameState_Analytics": 1, "X2EventManager": 1,
	}
	if !reflect.DeepEqual(native, want) {
		t.Errorf("classes with native data: got %v, want %v", native, want)
	}
}

// walkProps calls f for each property, including those nested in structs and
// arrays.
func walkProps(props []Property, f func(Property)) {
	for _, p := range props {
		f(p)
		switch p := p.(type) {
		case *StructProperty:
			walkProps(p.Properties, f)
		case *StaticArrayProperty:
			walkProps(p.Properties, f)
		case *StructArrayProperty:
			for _, s := range p.Structs {
				walkProps(s, f)
			}
		}
	}
}

// TestX2EditSoldier renames a soldier and promotes them, and checks that the
// changes survive writing and reading the save.
func TestX2EditSoldier(t *testing.T) {
	s, err := ReadX2(readX2Example(t))
	if err != nil {
		t.Fatal(err)
	}
	// The history keeps every version of a unit; the last one is current.
	index := -1
	objs := s.Sections[0].Objects
	for i := range objs {
		if objs[i].ClassName == "XComGameState_Unit" && Find(objs[i].Properties, "strFirstName") != nil {
			index = i
		}
	}
	if index < 0 {
		t.Fatal("no soldier found")
	}
	unit := &objs[index]
	first := Find(unit.Properties, "strFirstName").(*StrProperty)
	first.Value = String{Str: "Zoë Renamed"}
	rank, ok := Find(unit.Properties, "m_SoldierRank").(*IntProperty)
	if !ok {
		rank = &IntProperty{"m_SoldierRank", 0}
		unit.Properties = append(unit.Properties, rank)
	}
	rank.Value = 3

	out, err := s.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	s2, err := ReadX2(out)
	if err != nil {
		t.Fatal(err)
	}
	u2 := &s2.Sections[0].Objects[index]
	if got := Find(u2.Properties, "strFirstName").(*StrProperty).Value.Str; got != "Zoë Renamed" {
		t.Fatalf("first name is %q", got)
	}
	if got := Find(u2.Properties, "m_SoldierRank").(*IntProperty).Value; got != 3 {
		t.Fatalf("rank is %d", got)
	}
	if !reflect.DeepEqual(u2.NativeData, unit.NativeData) {
		t.Fatal("unit native data changed")
	}
}

// TestX2CorruptBodyNoPanic flips random bytes in the decompressed body and
// checks parsing fails cleanly (or succeeds) without panicking.
func TestX2CorruptBodyNoPanic(t *testing.T) {
	raw, err := Decompress(readX2Example(t))
	if err != nil {
		t.Fatal(err)
	}
	r := rand.New(rand.NewSource(1))
	for i := 0; i < 100; i++ {
		bad := append([]byte(nil), raw...)
		for j := 0; j < 1+r.Intn(4); j++ {
			bad[r.Intn(len(bad))] = byte(r.Intn(256))
		}
		func() {
			var err error
			defer recoverFormatError(&err)
			parseX2Body(bad)
		}()
	}
}

// TestX2SectionChunks checks that written saves start each section in a new
// chunk, as the game does: the game loads each section separately, and a
// save with a chunk spanning two sections loads but its story events never
// fire.
func TestX2SectionChunks(t *testing.T) {
	s, err := ReadX2(readX2Example(t))
	if err != nil {
		t.Fatal(err)
	}
	out, err := s.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	starts := map[int]bool{}
	pos, off := int(le.Uint32(out[4:])), 0
	for pos < len(out) {
		starts[off] = true
		off += int(le.Uint32(out[pos+12:]))
		pos += 24 + int(le.Uint32(out[pos+8:]))
	}
	off = 0
	for i := range s.Sections {
		if !starts[off] {
			t.Errorf("section %d starts inside a chunk, at body offset 0x%x", i, off)
		}
		b, err := x2SectionBytes(&s.Sections[i], i)
		if err != nil {
			t.Fatal(err)
		}
		off += len(b)
	}
}

// TestX2Samples runs every XCOM 2 sample save through the parser and writer:
// each must parse completely, and its body must serialize back exactly.
func TestX2Samples(t *testing.T) {
	for _, name := range []string{"testdata/x2-wotc-save0", "testdata/x2-wotc-save5", "testdata/x2-save2"} {
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile(name)
			if err != nil {
				t.Skip("sample not present")
			}
			s, err := ReadX2(data)
			if err != nil {
				t.Fatal(err)
			}
			for _, sec := range s.Sections {
				for _, o := range sec.Objects {
					if o.Unparsed != nil {
						t.Errorf("%s: properties not parsed", o.ClassName)
					}
					walkProps(o.Properties, func(p Property) {
						if r, ok := p.(*RawProperty); ok {
							t.Errorf("%s: undecoded %s %s", o.ClassName, r.Type, r.Name)
						}
					})
				}
			}
			raw, err := Decompress(data)
			if err != nil {
				t.Fatal(err)
			}
			body, err := s.UncompressedBytes()
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(body, raw) {
				t.Fatal("body does not serialize back exactly")
			}
			out, err := s.Bytes()
			if err != nil {
				t.Fatal(err)
			}
			s2, err := ReadX2(out)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(s2, s) {
				t.Fatal("save changed after writing and reading back")
			}
		})
	}
}

// TestX2BaseGameSave checks the base XCOM 2 sample: version 0x14, archive
// licensee version 108, and a third section after the event manager.
func TestX2BaseGameSave(t *testing.T) {
	data, err := os.ReadFile("testdata/x2-save2")
	if err != nil {
		t.Skip("sample not present")
	}
	s, err := ReadX2(data)
	if err != nil {
		t.Fatal(err)
	}
	if s.Header.Version != XCom2 {
		t.Errorf("version %v, want %v", s.Header.Version, XCom2)
	}
	want := []string{"XComGameStateHistory", "X2EventManager", "X2ImageCaptureManager"}
	if len(s.Sections) != len(want) {
		t.Fatalf("%d sections, want %d", len(s.Sections), len(want))
	}
	for i, sec := range s.Sections {
		if sec.ArchiveFileVersion != 845 || sec.ArchiveLicenseeVersion != 108 {
			t.Errorf("section %d: archive versions %d/%d, want 845/108", i, sec.ArchiveFileVersion, sec.ArchiveLicenseeVersion)
		}
		if got := sec.Objects[0].ClassName; got != want[i] {
			t.Errorf("section %d starts with %s, want %s", i, got, want[i])
		}
	}
}
