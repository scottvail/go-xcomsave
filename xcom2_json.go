// SPDX-License-Identifier: GPL-2.0-or-later
// Copyright (C) 2026 Scott Vail

package xcomsave

import (
	"fmt"
	"os"
)

// XCOM 2 saves use their own JSON layout, with this package's property
// format:
//
//	{ "header": { "version": 22, ... },
//	  "sections": [ { "archive_file_version": 845, "archive_licensee_version": 120,
//	                  "objects": [ { "index": 0, "class_name": "XComGameStateHistory",
//	                                 "outer": -1, "table_unknown": [ -1, 0, -1 ], "prefix": -1,
//	                                 "properties": [ ... ], "native_data": "<hex>" }, ... ] }, ... ] }
//
// "index" is the object's position in its section, which "outer" refers to;
// it is checked when reading, so objects cannot be reordered by mistake.
// "native_data" appears only when the object has some; "unparsed" (hex)
// replaces "properties" for an object whose properties could not be read.

// MarshalXComJSON converts the save to JSON. Floats are always written with
// full precision, so the JSON converts back to an identical save;
// opts.ExactFloats is ignored.
func (s *X2Save) MarshalXComJSON(opts JSONOptions) []byte {
	opts.ExactFloats = true
	w := &jsonWriter{skipIndent: true, opts: opts, nl: "\n", x2: true}
	if opts.CRLF {
		w.nl = "\r\n"
	}
	w.out.Grow(4 << 20)
	w.x2Save(s)
	return w.out.Bytes()
}

// ReadX2JSONFile reads an XCOM 2 save from a JSON file written by
// X2Save.MarshalXComJSON.
func ReadX2JSONFile(path string) (*X2Save, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return UnmarshalX2JSON(b)
}

// UnmarshalX2JSON parses an XCOM 2 save from JSON written by
// X2Save.MarshalXComJSON.
func UnmarshalX2JSON(data []byte) (*X2Save, error) {
	return decodeJSON(data, buildX2Save)
}

// JSONVersion returns the save version recorded in the header of a save's
// JSON, to choose between UnmarshalXComJSON and UnmarshalX2JSON.
func JSONVersion(data []byte) (Version, error) {
	return decodeJSON(data, func(o jobj) Version {
		return Version(uint32(o.obj("header").int("version")))
	})
}

func (w *jsonWriter) x2Save(s *X2Save) {
	h := &s.Header
	w.beginObject(false)
	w.key("header")
	w.beginObject(false)
	w.int("version", int32(h.Version), false)
	w.int("uncompressed_size", h.UncompressedSize, false)
	w.int("campaign_number", h.CampaignNumber, false)
	w.int("save_slot", h.SaveSlot, false)
	w.unicodeString("description", h.Description)
	w.unicodeString("save_date_time", h.SaveDateTime)
	w.string("map_command", h.MapCommand, false)
	w.bool("tactical", h.Tactical, false)
	w.bool("ironman", h.Ironman, false)
	w.bool("autosave", h.Autosave, false)
	w.bool("quicksave", h.Quicksave, false)
	w.string("language", h.Language, false)
	w.int("unknown", h.Unknown, false)
	w.int("archive_file_version", h.ArchiveFileVersion, false)
	w.int("archive_licensee_version", h.ArchiveLicenseeVersion, false)
	w.string("campaign_start", h.CampaignStart, false)
	w.string("mission_image", h.MissionImage, false)
	w.unicodeString("save_name", h.SaveName)
	w.key("dlc_names")
	w.beginArray(false)
	for _, n := range h.DLCNames {
		w.rawString(n, false)
	}
	w.endArray()
	w.key("dlc_friendly_names")
	w.beginArray(false)
	for _, n := range h.DLCFriendlyNames {
		w.xstring(n)
	}
	w.endArray()
	if h.Version >= WarOfTheChosen {
		w.int("mission_number", h.MissionNumber, false)
		w.int("month", h.Month, false)
		w.int("turn", h.Turn, false)
		w.int("action", h.Action, false)
		w.unicodeString("mission_type", h.MissionType)
		w.bool("debug", h.Debug, false)
		w.bool("pre_mission", h.PreMission, false)
		w.bool("post_mission", h.PostMission, false)
	}
	if h.Version >= WarOfTheChosenTLP {
		w.bool("ladder", h.Ladder, false)
	}
	w.endObject()

	w.key("sections")
	w.beginArray(false)
	for i := range s.Sections {
		sec := &s.Sections[i]
		w.beginObject(false)
		w.int("archive_file_version", sec.ArchiveFileVersion, false)
		w.int("archive_licensee_version", sec.ArchiveLicenseeVersion, false)
		w.key("objects")
		w.beginArray(false)
		for j := range sec.Objects {
			w.x2Object(j, &sec.Objects[j])
		}
		w.endArray()
		w.endObject()
	}
	w.endArray()
	w.endObject()
}

func (w *jsonWriter) x2Object(index int, o *X2Object) {
	w.beginObject(false)
	w.int("index", int32(index), false)
	w.string("class_name", o.ClassName, false)
	w.int("outer", o.Outer, false)
	w.key("table_unknown")
	w.beginArray(true)
	for _, u := range o.TableUnknown {
		w.rawInt(u, true)
	}
	w.endArray()
	w.int("prefix", o.Prefix, false)
	if o.Unparsed != nil {
		w.string("unparsed", hexString(o.Unparsed), false)
	} else {
		w.key("properties")
		w.beginArray(false)
		for _, p := range o.Properties {
			w.property(p)
		}
		w.endArray()
		if len(o.NativeData) > 0 {
			w.string("native_data", hexString(o.NativeData), false)
		}
	}
	w.endObject()
}

func buildX2Save(o jobj) *X2Save {
	s := &X2Save{Header: buildX2Header(o.obj("header"))}
	for i, v := range o.arr("sections") {
		s.Sections = append(s.Sections, buildX2Section(obj(v, fmt.Sprintf("sections[%d]", i))))
	}
	if len(s.Sections) == 0 {
		o.fail("no sections")
	}
	return s
}

func buildX2Header(o jobj) X2Header {
	var h X2Header
	h.Version = Version(uint32(o.int("version")))
	if !h.Version.IsXCom2() {
		panic(&UnsupportedVersionError{h.Version})
	}
	h.UncompressedSize = o.int("uncompressed_size")
	h.CampaignNumber = o.int("campaign_number")
	h.SaveSlot = o.int("save_slot")
	h.Description = o.xstring("description")
	h.SaveDateTime = o.xstring("save_date_time")
	h.MapCommand = o.str("map_command")
	h.Tactical = o.boolean("tactical")
	h.Ironman = o.boolean("ironman")
	h.Autosave = o.boolean("autosave")
	h.Quicksave = o.boolean("quicksave")
	h.Language = o.str("language")
	h.Unknown = o.int("unknown")
	h.ArchiveFileVersion = o.int("archive_file_version")
	h.ArchiveLicenseeVersion = o.int("archive_licensee_version")
	h.CampaignStart = o.str("campaign_start")
	h.MissionImage = o.str("mission_image")
	h.SaveName = o.xstring("save_name")
	h.DLCNames = buildActorTable(o, "dlc_names")
	for i, v := range o.arr("dlc_friendly_names") {
		h.DLCFriendlyNames = append(h.DLCFriendlyNames, xstring(v, fmt.Sprintf("%s.dlc_friendly_names[%d]", o.node, i)))
	}
	if h.Version >= WarOfTheChosen {
		h.MissionNumber = o.int("mission_number")
		h.Month = o.int("month")
		h.Turn = o.int("turn")
		h.Action = o.int("action")
		h.MissionType = o.xstring("mission_type")
		h.Debug = o.boolean("debug")
		h.PreMission = o.boolean("pre_mission")
		h.PostMission = o.boolean("post_mission")
	}
	if h.Version >= WarOfTheChosenTLP {
		h.Ladder = o.boolean("ladder")
	}
	return h
}

func buildX2Section(o jobj) X2Section {
	s := X2Section{
		ArchiveFileVersion:     o.int("archive_file_version"),
		ArchiveLicenseeVersion: o.int("archive_licensee_version"),
	}
	for i, v := range o.arr("objects") {
		s.Objects = append(s.Objects, buildX2Object(obj(v, fmt.Sprintf("%s.objects[%d]", o.node, i)), i))
	}
	return s
}

func buildX2Object(o jobj, index int) X2Object {
	var x X2Object
	if got := o.int("index"); int(got) != index {
		o.fail("index is %d but the object is at position %d", got, index)
	}
	x.ClassName = o.str("class_name")
	o.node += " (" + x.ClassName + ")"
	x.Outer = o.int("outer")
	tu := ints(o.arr("table_unknown"), o, "table_unknown")
	if len(tu) != len(x.TableUnknown) {
		o.fail("table_unknown must have %d items", len(x.TableUnknown))
	}
	copy(x.TableUnknown[:], tu)
	x.Prefix = o.int("prefix")
	if o.has("unparsed") {
		x.Unparsed = o.hex("unparsed")
		return x
	}
	x.Properties = buildPropertyList(o.arr("properties"), o.node)
	if o.has("native_data") {
		x.NativeData = o.hex("native_data")
	}
	return x
}
