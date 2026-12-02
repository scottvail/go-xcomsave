// SPDX-License-Identifier: GPL-2.0-or-later
// Copyright (C) 2026 Scott Vail

package xcomsave

import "fmt"

// The decompressed body of an XCOM 2 save is a sequence of sections. Each
// section is a small archive of serialized objects:
//
//	int32 ArchiveFileVersion, int32 ArchiveLicenseeVersion
//	int32 count, then count table entries: string class name, 4 × int32
//	count objects, each: int32 length, then length bytes: int32 (-1),
//	  property tags ending in "None", then any natively serialized data.
//
// The first section holds the XComGameStateHistory and every game state
// object; the second holds the X2EventManager.

// X2Section is one archive of objects in an XCOM 2 save body.
type X2Section struct {
	ArchiveFileVersion     int32
	ArchiveLicenseeVersion int32
	Objects                []X2Object
}

// X2Object is one serialized object, e.g. an XComGameState_Unit.
type X2Object struct {
	ClassName string

	// Outer is the index, within the section, of the object that owns this
	// one: the XComGameState a state object belongs to, or the history for
	// an XComGameState. It is -1 for the history itself.
	Outer int32

	// TableUnknown holds the other three ints of the object's table entry:
	// the first has always been -1, the second is fixed for each class, and
	// the third varies.
	TableUnknown [3]int32

	// Prefix is the int that starts the object's data; it has always been -1.
	Prefix int32

	// Properties are the object's UnrealScript properties. Properties
	// that have their default value are not stored.
	Properties []Property

	// NativeData is data the class serializes itself after its properties,
	// kept as raw bytes. Most classes have none.
	NativeData []byte

	// Unparsed, if not nil, holds the whole object data after Prefix,
	// because its properties could not be read. Properties and NativeData
	// are then empty.
	Unparsed []byte
}

// DelegateProperty is a reference to a function of an object.
type DelegateProperty struct {
	Name           string
	Object         int32
	FunctionName   string
	FunctionNumber int32
	ClassName      string // e.g. "XComGame.XComGameState_Objective"
}

// InterfaceProperty is a reference to an object through an interface.
type InterfaceProperty struct {
	Name  string
	Value int32
}

// RawProperty is a property whose value could not be decoded, kept as raw
// bytes. Type is its kind as stored, e.g. "StructProperty". For a struct or
// an enum, TypeName is the struct or enum name stored before the value.
type RawProperty struct {
	Name     string
	Type     string
	TypeName string
	Data     []byte
}

func (p *DelegateProperty) PropertyName() string  { return p.Name }
func (p *InterfaceProperty) PropertyName() string { return p.Name }
func (p *RawProperty) PropertyName() string       { return p.Name }

func (*DelegateProperty) Kind() string  { return "DelegateProperty" }
func (*InterfaceProperty) Kind() string { return "InterfaceProperty" }
func (p *RawProperty) Kind() string     { return p.Type }

// Find returns the first object with the given class name, or nil.
func (s *X2Section) Find(className string) *X2Object {
	for i := range s.Objects {
		if s.Objects[i].ClassName == className {
			return &s.Objects[i]
		}
	}
	return nil
}

// parseX2Body parses a decompressed XCOM 2 save body.
func parseX2Body(raw []byte) []X2Section {
	r := &reader{b: raw}
	var sections []X2Section
	for !r.eof() {
		sections = append(sections, readX2Section(r))
	}
	if len(sections) == 0 {
		r.fail("save body is empty")
	}
	return sections
}

func readX2Section(r *reader) X2Section {
	var s X2Section
	s.ArchiveFileVersion = r.int32()
	s.ArchiveLicenseeVersion = r.int32()
	// Each table entry and object takes at least 20 bytes.
	n := int(r.int32())
	if n < 0 || !r.has(20*n) {
		r.fail("invalid object count %d", n)
	}
	s.Objects = make([]X2Object, n)
	for i := range s.Objects {
		o := &s.Objects[i]
		o.ClassName = r.string()
		o.Outer = r.int32()
		for j := range o.TableUnknown {
			o.TableUnknown[j] = r.int32()
		}
	}
	for i := range s.Objects {
		readX2Object(r, &s.Objects[i])
	}
	return s
}

func readX2Object(r *reader, o *X2Object) {
	length := int(r.int32())
	if length < 4 {
		r.fail("%s: invalid object length %d", o.ClassName, length)
	}
	r.need(length, o.ClassName)
	end := r.pos + length
	o.Prefix = r.int32()
	body := r.pos
	ok := try(func() {
		sub := &reader{b: r.b[:end], pos: body}
		o.Properties = readX2Properties(sub)
		o.NativeData = sub.raw(end - sub.pos)
	})
	if !ok {
		o.Properties, o.NativeData = nil, nil
		o.Unparsed = append([]byte(nil), r.b[body:end]...)
	}
	r.pos = end
}

// try runs f and reports whether it completed without a *FormatError.
func try(f func()) (ok bool) {
	defer func() {
		if e := recover(); e != nil {
			if _, isFormat := e.(*FormatError); !isFormat {
				panic(e)
			}
			ok = false
		}
	}()
	f()
	return true
}

// readX2Properties reads a property list terminated by "None".
func readX2Properties(r *reader) []Property {
	var props []Property
	for {
		name := r.string()
		if u := r.int32(); u != 0 {
			r.fail("non-zero name number %d for property %s", u, name)
		}
		if name == "None" {
			// Static arrays numbered 0, 1, 2, ... need no Indexes.
			for _, p := range props {
				if sa, ok := p.(*StaticArrayProperty); ok && sa.Indexes[0] == 0 &&
					int(sa.Indexes[len(sa.Indexes)-1]) == len(sa.Indexes)-1 {
					sa.Indexes = nil
				}
			}
			return props
		}
		kind := r.string()
		if u := r.int32(); u != 0 {
			r.fail("non-zero name number %d for kind of property %s", u, name)
		}
		size := int(r.int32())
		arrayIndex := r.int32()
		if size < 0 {
			r.fail("property %s has negative size %d", name, size)
		}
		p := readX2Value(r, name, kind, size)

		// Elements of a static array follow each other with increasing
		// indexes; any of them may be missing (left at its default).
		var last Property
		if len(props) > 0 && props[len(props)-1].PropertyName() == name {
			last = props[len(props)-1]
		}
		switch sa, isArray := last.(*StaticArrayProperty); {
		case arrayIndex < 0:
			r.fail("property %s has negative array index %d", name, arrayIndex)
		case isArray:
			if arrayIndex <= sa.Indexes[len(sa.Indexes)-1] {
				r.fail("static array element %s[%d] out of order", name, arrayIndex)
			}
			sa.Properties = append(sa.Properties, p)
			sa.Indexes = append(sa.Indexes, arrayIndex)
		case arrayIndex == 0:
			props = append(props, p)
		case last != nil:
			// The previous property is element 0 of this array.
			props[len(props)-1] = &StaticArrayProperty{Name: name, Properties: []Property{last, p}, Indexes: []int32{0, arrayIndex}}
		default:
			props = append(props, &StaticArrayProperty{Name: name, Properties: []Property{p}, Indexes: []int32{arrayIndex}})
		}
	}
}

// readX2Value reads a property value of the given kind and tag size. The
// value is read within its size, and must use all of it; a struct, array,
// delegate or unknown kind that does not decode exactly is kept as a
// RawProperty.
func readX2Value(r *reader, name, kind string, size int) Property {
	if kind == "BoolProperty" {
		// Bools have size 0 and store their value in one byte after the tag.
		if size != 0 {
			r.fail("bool property %s has size %d", name, size)
		}
		return &BoolProperty{name, r.byte() != 0}
	}
	var typeName string
	if kind == "StructProperty" || kind == "ByteProperty" {
		// The struct or enum name precedes the value and is not counted in
		// its size.
		typeName = r.string()
		if u := r.int32(); u != 0 {
			r.fail("non-zero name number %d for type of property %s", u, name)
		}
	}
	r.need(size, kind+" "+name)
	end := r.pos + size
	v := &reader{b: r.b[:end], pos: r.pos}
	var p Property
	decoded := try(func() {
		p = decodeX2Value(v, name, kind, typeName, size)
		if v.pos != end {
			v.fail("%s %s: value uses %d of %d bytes", kind, name, v.pos-(end-size), size)
		}
	})
	if !decoded {
		switch kind {
		case "IntProperty", "FloatProperty", "ObjectProperty", "InterfaceProperty",
			"NameProperty", "StrProperty", "ByteProperty":
			// These have a fixed format: a mismatch means the data is not
			// what this reader expects, not an unfamiliar encoding.
			r.fail("malformed %s %s", kind, name)
		}
		p = &RawProperty{Name: name, Type: kind, TypeName: typeName, Data: append([]byte(nil), r.b[end-size:end]...)}
	}
	r.pos = end
	return p
}

func decodeX2Value(r *reader, name, kind, typeName string, size int) Property {
	switch kind {
	case "IntProperty":
		return &IntProperty{name, r.int32()}
	case "FloatProperty":
		return &FloatProperty{name, r.float32()}
	case "ObjectProperty":
		return &ObjectProperty{name, r.int32()}
	case "InterfaceProperty":
		return &InterfaceProperty{name, r.int32()}
	case "StrProperty":
		s, _ := r.unicodeString(true)
		return &StrProperty{name, s}
	case "NameProperty":
		s := r.string()
		return &NameProperty{name, s, r.int32()}
	case "ByteProperty":
		if typeName == "None" {
			return &ByteProperty{name, typeName, "None", int32(r.byte())}
		}
		s := r.string()
		return &ByteProperty{name, typeName, s, r.int32()}
	case "DelegateProperty":
		p := &DelegateProperty{Name: name, Object: r.int32()}
		p.FunctionName = r.string()
		p.FunctionNumber = r.int32()
		p.ClassName = r.string()
		return p
	case "StructProperty":
		if n, ok := nativeStructSizes[typeName]; ok && n == size {
			return &StructProperty{Name: name, StructName: typeName, NativeData: r.raw(n)}
		}
		return &StructProperty{Name: name, StructName: typeName, Properties: readX2Properties(r)}
	case "ArrayProperty":
		return readX2Array(r, name, size)
	}
	r.fail("unknown property type %s", kind)
	return nil
}

// readX2Array reads a dynamic array. The element type is not stored, so it
// is inferred from the data: 4 bytes per element is an array of ints (or
// object references, or floats), otherwise strings, enum values or structs.
func readX2Array(r *reader, name string, size int) Property {
	bound := r.int32()
	dataSize := size - 4
	if bound < 0 {
		r.fail("array property %s has negative length %d", name, bound)
	}
	if dataSize == 0 {
		if bound != 0 {
			r.fail("array property %s has %d elements but no data", name, bound)
		}
		return &ArrayProperty{Name: name}
	}
	capHint := min(int(bound), dataSize)
	if int(bound)*4 == dataSize {
		elems := make([]int32, 0, capHint)
		for i := int32(0); i < bound; i++ {
			elems = append(elems, r.int32())
		}
		return &NumberArrayProperty{name, elems}
	}
	switch sniffArrayKind(r) {
	case arrayStruct:
		structs := make([][]Property, 0, capHint)
		for i := int32(0); i < bound; i++ {
			structs = append(structs, readX2Properties(r))
		}
		return &StructArrayProperty{name, structs}
	case arrayEnum:
		vals := make([]EnumValue, 0, capHint)
		for i := int32(0); i < bound; i++ {
			s := r.string()
			vals = append(vals, EnumValue{s, r.int32()})
		}
		return &EnumArrayProperty{name, vals}
	case arrayString:
		strs := make([]String, 0, capHint)
		for i := int32(0); i < bound; i++ {
			s, _ := r.unicodeString(true)
			strs = append(strs, s)
		}
		return &StringArrayProperty{name, strs}
	}
	return &ArrayProperty{Name: name, ArrayBound: bound, DataLength: int32(dataSize), Data: r.raw(dataSize)}
}

// x2BodyBytes serializes the sections of an XCOM 2 save body.
func x2BodyBytes(sections []X2Section) ([]byte, error) {
	var b []byte
	for si := range sections {
		sb, err := x2SectionBytes(&sections[si], si)
		if err != nil {
			return nil, err
		}
		b = append(b, sb...)
	}
	return b, nil
}

// x2SectionBytes serializes one section; si is its index, for errors.
func x2SectionBytes(s *X2Section, si int) ([]byte, error) {
	w := &writer{b: make([]byte, 0, 1<<20)}
	w.int32(s.ArchiveFileVersion)
	w.int32(s.ArchiveLicenseeVersion)
	w.int32(int32(len(s.Objects)))
	for i := range s.Objects {
		o := &s.Objects[i]
		w.string(o.ClassName)
		w.int32(o.Outer)
		for _, u := range o.TableUnknown {
			w.int32(u)
		}
	}
	for i := range s.Objects {
		o := &s.Objects[i]
		lenPos := len(w.b)
		w.int32(0) // length, patched below
		w.int32(o.Prefix)
		if o.Unparsed != nil {
			w.raw(o.Unparsed)
		} else {
			if err := writeProperties(w, o.Properties, XCom2); err != nil {
				return nil, fmt.Errorf("section %d, object %d (%s): %w", si, i, o.ClassName, err)
			}
			w.raw(o.NativeData)
		}
		le.PutUint32(w.b[lenPos:], uint32(len(w.b)-lenPos-4))
	}
	if w.err != nil {
		return nil, w.err
	}
	return w.b, nil
}
