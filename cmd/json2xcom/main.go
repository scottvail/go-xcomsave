// SPDX-License-Identifier: GPL-2.0-or-later
// Copyright (C) 2026 Scott Vail

// Command json2xcom converts JSON produced by xcom2json back into an
// XCOM: EU/EW or XCOM 2 saved game, depending on the version in its header.
//
//	json2xcom [-o <out_file>] <in_file>
//
// By default the output is <in_file> without its ".json" extension, or
// with ".out" appended if that file already exists or the input has no
// ".json" extension.
//
// For an XCOM 2 save written to a file named "save_Save <slot>", the save
// slot in the header is set to match, as the game requires; -slot sets it
// explicitly.
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/scottvail/go-xcomsave"
)

func main() {
	out := flag.String("o", "", "output file name")
	slot := flag.Int("slot", -1, "XCOM 2: save slot to write in the header (default: from a \"save_Save <slot>\" output name)")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: %s [-o <out_file>] <in_file>\n", os.Args[0])
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(1)
	}
	in := flag.Arg(0)
	if *out == "" {
		if i := strings.LastIndex(in, ".json"); i >= 0 {
			*out = in[:i]
			if _, err := os.Stat(*out); err == nil {
				*out += ".out"
			}
		} else {
			*out = in + ".out"
		}
	}
	data, err := os.ReadFile(in)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
	v, err := xcomsave.JSONVersion(data)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
	var save interface{ WriteFile(string) error }
	if v.IsXCom2() {
		var x2 *xcomsave.X2Save
		x2, err = xcomsave.UnmarshalX2JSON(data)
		if err == nil {
			setSlot(x2, *out, *slot)
		}
		save = x2
	} else {
		save, err = xcomsave.UnmarshalXComJSON(data)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
	if err := save.WriteFile(*out); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}

// setSlot sets the save slot of an XCOM 2 save to the one given, or else to
// the one its output file name implies: the game ties a save to its file
// through the slot, and a save whose slot does not match its file name can
// stall the story.
func setSlot(s *xcomsave.X2Save, out string, slot int) {
	h := &s.Header
	if slot < 0 {
		n, ok := xcomsave.X2SlotFromFileName(out)
		if !ok || n == h.SaveSlot {
			return
		}
		slot = int(n)
	}
	if int32(slot) != h.SaveSlot {
		fmt.Fprintf(os.Stderr, "Note: setting the save slot from %d to %d to match %s\n", h.SaveSlot, slot, out)
		h.SaveSlot = int32(slot)
	}
}
