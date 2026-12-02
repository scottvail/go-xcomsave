// SPDX-License-Identifier: GPL-2.0-or-later
// Copyright (C) 2026 Scott Vail

package xcomsave

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"
)

// TestX2JSONRoundTrip converts each sample save to JSON and back, and checks
// the result serializes to exactly the original body.
func TestX2JSONRoundTrip(t *testing.T) {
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
			js := s.MarshalXComJSON(JSONOptions{CRLF: true})
			if !json.Valid(js) {
				t.Fatal("output is not valid JSON")
			}
			if v, err := JSONVersion(js); err != nil || v != s.Header.Version {
				t.Fatalf("JSONVersion = %v, %v; want %v", v, err, s.Header.Version)
			}
			s2, err := UnmarshalX2JSON(js)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(s2.Header, s.Header) {
				t.Fatalf("header changed:\n got %+v\nwant %+v", s2.Header, s.Header)
			}
			raw, _ := Decompress(data)
			body, err := s2.UncompressedBytes()
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(body, raw) {
				i := 0
				for i < len(body) && i < len(raw) && body[i] == raw[i] {
					i++
				}
				t.Fatalf("body from JSON differs at offset 0x%x (len %d vs %d)", i, len(body), len(raw))
			}
			if js2 := s2.MarshalXComJSON(JSONOptions{CRLF: true}); !bytes.Equal(js2, js) {
				t.Fatal("JSON is not stable across a round trip")
			}
		})
	}
}

// TestX2JSONSynthetic round-trips a body using every property kind and
// object layout through JSON.
func TestX2JSONSynthetic(t *testing.T) {
	s := &X2Save{Header: X2Header{Version: WarOfTheChosen, SaveName: String{Str: "Ünïcode ✓", IsWide: true}}, Sections: synthX2Sections()}
	js := s.MarshalXComJSON(JSONOptions{})
	s2, err := UnmarshalX2JSON(js)
	if err != nil {
		t.Fatal(err)
	}
	want, err := s.UncompressedBytes()
	if err != nil {
		t.Fatal(err)
	}
	got, err := s2.UncompressedBytes()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) || !reflect.DeepEqual(s2.Header, s.Header) {
		t.Fatal("synthetic save did not round trip through JSON")
	}
	for _, key := range []string{`"raw_data"`, `"indexes"`, `"unparsed"`, `"native_data"`, `"function_name"`, `"InterfaceProperty"`} {
		if !bytes.Contains(js, []byte(key)) {
			t.Errorf("JSON lacks %s", key)
		}
	}
}

// TestX2JSONEdit changes a value in the JSON text and checks it reaches the
// binary save.
func TestX2JSONEdit(t *testing.T) {
	s, err := ReadX2(readX2Example(t))
	if err != nil {
		t.Fatal(err)
	}
	js := string(s.MarshalXComJSON(JSONOptions{}))
	const from = `"name": "strFirstName", "kind": "StrProperty", "value": { "str": "Arne"`
	if !strings.Contains(js, from) {
		t.Fatal("soldier name not found in JSON")
	}
	js = strings.Replace(js, from, `"name": "strFirstName", "kind": "StrProperty", "value": { "str": "Probe"`, -1)
	s2, err := UnmarshalX2JSON([]byte(js))
	if err != nil {
		t.Fatal(err)
	}
	out, err := s2.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	s3, err := ReadX2(out)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, o := range s3.Sections[0].Objects {
		if p, ok := Find(o.Properties, "strFirstName").(*StrProperty); ok && p.Value.Str == "Probe" {
			n++
		}
	}
	if n == 0 {
		t.Fatal("edited name not in the written save")
	}
}

// TestJSONWrongGame checks each JSON reader rejects the other game's JSON.
func TestJSONWrongGame(t *testing.T) {
	x2, err := ReadX2(readX2Example(t))
	if err != nil {
		t.Fatal(err)
	}
	var verr *UnsupportedVersionError
	if _, err := UnmarshalXComJSON(x2.MarshalXComJSON(JSONOptions{})); !errors.As(err, &verr) {
		t.Fatalf("UnmarshalXComJSON of XCOM 2 JSON: expected *UnsupportedVersionError, got %v", err)
	}
	eu, err := os.ReadFile(exampleJSON)
	if err != nil {
		t.Skip("example JSON not present")
	}
	if _, err := UnmarshalX2JSON(eu); !errors.As(err, &verr) {
		t.Fatalf("UnmarshalX2JSON of Enemy Unknown JSON: expected *UnsupportedVersionError, got %v", err)
	}
	if v, err := JSONVersion(eu); err != nil || v != EnemyUnknown {
		t.Fatalf("JSONVersion of Enemy Unknown JSON = %v, %v", v, err)
	}
}
