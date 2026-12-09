package main

import (
	"encoding/hex"
	"fmt"
	"math"
	"math/rand"
	"strings"

	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"
)

// The cases follow the categories of protobuf's conformance/binary_json_conformance_suite.cc (Required.<syntax>.
// ProtobufInput.*): valid data for every scalar type as a singular, repeated (packed and unpacked input), map and
// oneof field, merging, unknown fields, and the illegal inputs (premature end of input at every point, field number
// zero, bad wire types, groups that do not close, invalid UTF-8). They are generated here, not copied: the official
// runner builds its cases in C++. What each case must do is what protobuf-go does with it.

type val struct {
	label string
	wt    protowire.Type
	enc   []byte // the value as it stands after the tag
}

func vint(label string, v uint64) val {
	return val{label, protowire.VarintType, protowire.AppendVarint(nil, v)}
}
func raw(label string, wt protowire.Type, b ...byte) val {
	return val{label, wt, b}
}
func f32(label string, v uint32) val {
	return val{label, protowire.Fixed32Type, protowire.AppendFixed32(nil, v)}
}
func f64(label string, v uint64) val {
	return val{label, protowire.Fixed64Type, protowire.AppendFixed64(nil, v)}
}
func lenv(label string, b []byte) val {
	return val{label, protowire.BytesType, protowire.AppendBytes(nil, b)}
}

func z32(v int32) uint64 { return uint64(uint32((v << 1) ^ (v >> 31))) }
func z64(v int64) uint64 { return uint64((v << 1) ^ (v >> 63)) }

var scalarValues = map[string][]val{
	"int32": {vint("0", 0), vint("12345", 12345), vint("max", math.MaxInt32), vint("min", uint64(1<<64-1<<31)), vint("minus1", 1<<64-1),
		vint("2pow32", 1<<32), vint("2pow33plus", 1<<33+1234), vint("uint32max", 1<<32-1), vint("int64max", math.MaxInt64),
		raw("overlong0", protowire.VarintType, 0x80, 0x00), raw("overlong1", protowire.VarintType, 0x81, 0x80, 0x80, 0x00),
		raw("tenbytes1", protowire.VarintType, 0x81, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x00)},
	"int64": {vint("0", 0), vint("12345", 12345), vint("max", math.MaxInt64), vint("min", 1<<63), vint("minus1", 1<<64-1),
		vint("2pow32", 1<<32), raw("overlong0", protowire.VarintType, 0x80, 0x80, 0x00)},
	"uint32": {vint("0", 0), vint("12345", 12345), vint("max", math.MaxUint32), vint("2pow32", 1<<32), vint("2pow33plus", 1<<33+1234),
		vint("uint64max", math.MaxUint64), raw("overlong1", protowire.VarintType, 0x81, 0x00)},
	"uint64": {vint("0", 0), vint("12345", 12345), vint("max", math.MaxUint64), vint("2pow63", 1<<63), vint("2pow32", 1<<32)},
	"sint32": {vint("0", z32(0)), vint("12345", z32(12345)), vint("max", z32(math.MaxInt32)), vint("min", z32(math.MinInt32)), vint("minus1", z32(-1)),
		vint("2pow32", 1<<32), vint("2pow33plus", 1<<33+1235)},
	"sint64":   {vint("0", z64(0)), vint("12345", z64(12345)), vint("max", z64(math.MaxInt64)), vint("min", z64(math.MinInt64)), vint("minus1", z64(-1))},
	"fixed32":  {f32("0", 0), f32("12345", 12345), f32("max", math.MaxUint32)},
	"fixed64":  {f64("0", 0), f64("12345", 12345), f64("max", math.MaxUint64)},
	"sfixed32": {f32("0", 0), f32("12345", 12345), f32("max", math.MaxInt32), f32("min", 1<<31), f32("minus1", math.MaxUint32)},
	"sfixed64": {f64("0", 0), f64("12345", 12345), f64("max", math.MaxInt64), f64("min", 1<<63), f64("minus1", math.MaxUint64)},
	"float": {f32("0", 0), f32("minus0", 1<<31), f32("0.1", math.Float32bits(0.1)), f32("1.5", math.Float32bits(1.5)), f32("minus1.5", math.Float32bits(-1.5)),
		f32("max", math.Float32bits(math.MaxFloat32)), f32("smallest", 1), f32("min_normal", 0x00800000), f32("inf", 0x7f800000), f32("minus_inf", 0xff800000),
		f32("nan", 0x7fc00000), f32("123456789", math.Float32bits(123456789))},
	"double": {f64("0", 0), f64("minus0", 1<<63), f64("0.1", math.Float64bits(0.1)), f64("1.5", math.Float64bits(1.5)), f64("minus1.5", math.Float64bits(-1.5)),
		f64("max", math.Float64bits(math.MaxFloat64)), f64("smallest", 1), f64("min_normal", 0x0010000000000000), f64("inf", 0x7ff0000000000000),
		f64("minus_inf", 0xfff0000000000000), f64("nan", 0x7ff8000000000000), f64("1e100", math.Float64bits(1e100))},
	"bool": {vint("false", 0), vint("true", 1), vint("2", 2), vint("uint64max", math.MaxUint64), vint("2pow32", 1<<32), vint("2pow63", 1<<63),
		raw("overlong0", protowire.VarintType, 0x80, 0x00), raw("overlong_true", protowire.VarintType, 0x80, 0x80, 0x01)},
	"string": {lenv("empty", nil), lenv("hello", []byte("Hello world!")), lenv("unicode", []byte("é 世界 \U0001F600")), lenv("nul", []byte("a\x00b")),
		lenv("apos", []byte("'\"\\\n\t</script>"))},
	"bytes": {lenv("empty", nil), lenv("hello", []byte("Hello world!")), lenv("binary", []byte{0, 1, 2, 0xff, 0xfe, 0x80}), lenv("not_utf8", []byte{0xc3, 0x28})},
	"nested_enum": {vint("FOO", 0), vint("BAR", 1), vint("BAZ", 2), vint("NEG", 1<<64-1), vint("unknown", 12345), vint("2pow32plus1", 1<<32+1),
		vint("int32min", uint64(1<<64-1<<31))},
}

var scalarOrder = []string{"int32", "int64", "uint32", "uint64", "sint32", "sint64", "fixed32", "fixed64", "sfixed32", "sfixed64", "float", "double", "bool", "string", "bytes", "nested_enum"}

var invalidUTF8 = [][]byte{{0xff}, {0xc3, 0x28}, {0xe2, 0x82}, {0xed, 0xa0, 0x80}, {0xf8, 0x88, 0x80, 0x80, 0x80}, {0xc0, 0x80}}

type generator struct {
	md    protoreflect.MessageDescriptor
	seen  map[string]bool
	count map[string]int
}

func (g *generator) num(name string) protowire.Number {
	fd := g.md.Fields().ByName(protoreflect.Name(name))
	if fd == nil {
		return 0
	}
	return fd.Number()
}

func tag(n protowire.Number, t protowire.Type) []byte { return protowire.AppendTag(nil, n, t) }

func cat(parts ...[]byte) []byte {
	var out []byte
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func (g *generator) emit(name string, in []byte) {
	if g.seen[name] {
		die("duplicate case %s", name)
	}
	g.seen[name] = true
	m := dynamicpb.NewMessage(g.md)
	err := proto.UnmarshalOptions{}.Unmarshal(in, m)
	if err != nil {
		fmt.Printf("%s x%s err -\n", name, hex.EncodeToString(in))
		g.count["err"]++
		return
	}
	out, err := proto.MarshalOptions{Deterministic: true}.Marshal(m)
	if err != nil {
		die("%s: %v", name, err)
	}
	fmt.Printf("%s x%s ok x%s\n", name, hex.EncodeToString(in), hex.EncodeToString(out))
	g.count["ok"]++
}

func gen(md protoreflect.MessageDescriptor) {
	g := &generator{md: md, seen: map[string]bool{}, count: map[string]int{}}
	fmt.Printf("# %s: name, input, what protobuf-go does with it, protobuf-go's deterministic re-encoding\n", md.FullName())
	g.emit("Empty", nil)
	for _, t := range scalarOrder {
		vals := scalarValues[t]
		opt, rep, packed, unpacked := g.num("optional_"+t), g.num("repeated_"+t), g.num("packed_"+t), g.num("unpacked_"+t)
		if opt == 0 { // proto2 names
			opt = g.num("optional_" + t)
		}
		T := strings.ToUpper(t)
		// singular
		var all, packedBody []byte
		for _, v := range vals {
			g.emit(fmt.Sprintf("ValidDataScalar.%s.%s", T, v.label), cat(tag(opt, v.wt), v.enc))
			all = append(all, cat(tag(opt, v.wt), v.enc)...)
			if v.wt != protowire.BytesType {
				packedBody = append(packedBody, v.enc...)
			}
		}
		g.emit(fmt.Sprintf("RepeatedScalarSelectsLast.%s", T), all)
		// repeated: unpacked input, packed input, both, on the default, [packed = true] and [packed = false] fields
		for _, f := range []struct {
			kind string
			n    protowire.Number
		}{{"Default", rep}, {"Packed", packed}, {"Unpacked", unpacked}} {
			if f.n == 0 {
				continue
			}
			var un []byte
			for _, v := range vals {
				un = append(un, cat(tag(f.n, v.wt), v.enc)...)
			}
			g.emit(fmt.Sprintf("ValidDataRepeated.%s.%sField.UnpackedInput", T, f.kind), un)
			if vals[0].wt != protowire.BytesType {
				pk := cat(tag(f.n, protowire.BytesType), protowire.AppendBytes(nil, packedBody))
				g.emit(fmt.Sprintf("ValidDataRepeated.%s.%sField.PackedInput", T, f.kind), pk)
				g.emit(fmt.Sprintf("ValidDataRepeated.%s.%sField.MixedInput", T, f.kind), cat(pk, un, pk))
				g.emit(fmt.Sprintf("ValidDataRepeated.%s.%sField.EmptyPacked", T, f.kind), cat(tag(f.n, protowire.BytesType), []byte{0}))
				g.emit(fmt.Sprintf("ValidDataRepeated.%s.%sField.EmptyPackedBetween", T, f.kind), cat(un, tag(f.n, protowire.BytesType), []byte{0}, un))
				// a packed body cut inside its last element, and a packed length past the end
				if len(packedBody) > 1 {
					cut := packedBody[:len(packedBody)-1]
					if vals[0].wt == protowire.VarintType {
						cut = append(append([]byte{}, packedBody...), 0x80)
					}
					g.emit(fmt.Sprintf("IllegalPacked.%s.%sField.CutElement", T, f.kind), cat(tag(f.n, protowire.BytesType), protowire.AppendBytes(nil, cut)))
				}
				g.emit(fmt.Sprintf("PrematureEofInPackedField.%s.%sField", T, f.kind), cat(tag(f.n, protowire.BytesType), protowire.AppendVarint(nil, uint64(len(packedBody)+1)), packedBody))
			}
		}
		// premature end of input, for the singular and the repeated field
		for _, f := range []struct {
			kind string
			n    protowire.Number
		}{{"NonRepeated", opt}, {"Repeated", rep}} {
			v := vals[1]
			g.emit(fmt.Sprintf("PrematureEofBeforeKnownValue.%s.%s", T, f.kind), tag(f.n, v.wt))
			full := cat(tag(f.n, v.wt), v.enc)
			g.emit(fmt.Sprintf("PrematureEofInsideKnownValue.%s.%s", T, f.kind), full[:len(full)-1])
			g.emit(fmt.Sprintf("PrematureEofAfterValidValue.%s.%s", T, f.kind), cat(full, tag(f.n, v.wt)))
			if v.wt == protowire.VarintType {
				g.emit(fmt.Sprintf("IllegalVarint.%s.%s.ElevenBytes", T, f.kind), cat(tag(f.n, v.wt), []byte{0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x01}))
				g.emit(fmt.Sprintf("IllegalVarint.%s.%s.TenthByteTooLarge", T, f.kind), cat(tag(f.n, v.wt), []byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x02}))
				g.emit(fmt.Sprintf("IllegalVarint.%s.%s.Unterminated", T, f.kind), cat(tag(f.n, v.wt), []byte{0x80, 0x80}))
			}
			if v.wt == protowire.BytesType {
				g.emit(fmt.Sprintf("PrematureEofInDelimitedData.%s.%s", T, f.kind), cat(tag(f.n, v.wt), []byte{5, 'a', 'b'}))
				g.emit(fmt.Sprintf("IllegalLength.%s.%s.Huge", T, f.kind), cat(tag(f.n, v.wt), []byte{0xff, 0xff, 0xff, 0xff, 0x0f}))
				g.emit(fmt.Sprintf("IllegalLength.%s.%s.Over2G", T, f.kind), cat(tag(f.n, v.wt), []byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x7f}))
			}
			// the same field with every other wire type: an unknown field, not an error (except a packable field's LEN)
			for _, w := range []val{vint("VARINT", 300), f32("I32", 7), f64("I64", 9), lenv("LEN", []byte{0xff, 0xff, 0xff}), raw("GROUP", protowire.StartGroupType, protowire.AppendTag(nil, f.n, protowire.EndGroupType)...)} {
				if w.wt == v.wt {
					continue
				}
				g.emit(fmt.Sprintf("WrongWireType.%s.%s.%s", T, f.kind, w.label), cat(tag(f.n, w.wt), w.enc, tag(f.n, v.wt), v.enc))
			}
		}
		if t == "string" {
			for i, bad := range invalidUTF8 {
				g.emit(fmt.Sprintf("InvalidUTF8.STRING.NonRepeated.%d", i), cat(tag(opt, protowire.BytesType), protowire.AppendBytes(nil, bad)))
				g.emit(fmt.Sprintf("InvalidUTF8.STRING.Repeated.%d", i), cat(tag(rep, protowire.BytesType), protowire.AppendBytes(nil, bad)))
				g.emit(fmt.Sprintf("InvalidUTF8.STRING.Oneof.%d", i), cat(tag(g.num("oneof_string"), protowire.BytesType), protowire.AppendBytes(nil, bad)))
				entry := cat(tag(1, protowire.BytesType), protowire.AppendBytes(nil, bad), tag(2, protowire.BytesType), protowire.AppendBytes(nil, []byte("v")))
				g.emit(fmt.Sprintf("InvalidUTF8.STRING.MapKey.%d", i), cat(tag(g.num("map_string_string"), protowire.BytesType), protowire.AppendBytes(nil, entry)))
				entry = cat(tag(1, protowire.BytesType), protowire.AppendBytes(nil, []byte("k")), tag(2, protowire.BytesType), protowire.AppendBytes(nil, bad))
				g.emit(fmt.Sprintf("InvalidUTF8.STRING.MapValue.%d", i), cat(tag(g.num("map_string_string"), protowire.BytesType), protowire.AppendBytes(nil, entry)))
				g.emit(fmt.Sprintf("InvalidUTF8.STRING.MapKeyOfBytesMap.%d", i), cat(tag(g.num("map_string_bytes"), protowire.BytesType), protowire.AppendBytes(nil, entry)))
			}
		}
	}
	g.maps()
	g.oneofs()
	g.messages()
	g.unknown()
	g.illegal()
	g.random()
	fmt.Printf("# %d cases: %d valid, %d that must be refused\n", g.count["ok"]+g.count["err"], g.count["ok"], g.count["err"])
}

func entryOf(parts ...[]byte) []byte { return protowire.AppendBytes(nil, cat(parts...)) }

func (g *generator) maps() {
	fields := g.md.Fields()
	for i := 0; i < fields.Len(); i++ {
		fd := fields.Get(i)
		if !fd.IsMap() {
			continue
		}
		kt, vt := kindName(fd.MapKey()), kindName(fd.MapValue())
		kv, ok1 := scalarValues[kt]
		vv, ok2 := scalarValues[vt]
		name := strings.TrimPrefix(string(fd.Name()), "map_")
		n := fd.Number()
		if !ok1 {
			die("map key %s", kt)
		}
		if !ok2 { // a message value
			sub := cat(tag(1, protowire.VarintType), []byte{42})
			vv = []val{lenv("empty", nil), lenv("a42", sub), lenv("a42_again", cat(sub, sub))}
		}
		k := func(v val) []byte { return cat(tag(1, v.wt), v.enc) }
		v := func(v val) []byte { return cat(tag(2, v.wt), v.enc) }
		var all []byte
		for i := range kv {
			x := vv[i%len(vv)]
			e := cat(tag(n, protowire.BytesType), entryOf(k(kv[i]), v(x)))
			g.emit(fmt.Sprintf("ValidDataMap.%s.Entry.%s", name, kv[i].label), e)
			all = append(all, e...)
		}
		for i := range vv {
			g.emit(fmt.Sprintf("ValidDataMap.%s.Value.%s", name, vv[i].label), cat(tag(n, protowire.BytesType), entryOf(k(kv[1]), v(vv[i]))))
		}
		g.emit(fmt.Sprintf("ValidDataMap.%s.AllEntries", name), all)
		g.emit(fmt.Sprintf("ValidDataMap.%s.DuplicateKey", name), cat(tag(n, protowire.BytesType), entryOf(k(kv[1]), v(vv[0])), tag(n, protowire.BytesType), entryOf(k(kv[1]), v(vv[1]))))
		g.emit(fmt.Sprintf("ValidDataMap.%s.DuplicateKeyInMapEntry", name), cat(tag(n, protowire.BytesType), entryOf(k(kv[0]), k(kv[1]), v(vv[1]))))
		g.emit(fmt.Sprintf("ValidDataMap.%s.DuplicateValueInMapEntry", name), cat(tag(n, protowire.BytesType), entryOf(k(kv[1]), v(vv[0]), v(vv[1]))))
		g.emit(fmt.Sprintf("ValidDataMap.%s.MissingKey", name), cat(tag(n, protowire.BytesType), entryOf(v(vv[1]))))
		g.emit(fmt.Sprintf("ValidDataMap.%s.MissingValue", name), cat(tag(n, protowire.BytesType), entryOf(k(kv[1]))))
		g.emit(fmt.Sprintf("ValidDataMap.%s.MissingDefault", name), cat(tag(n, protowire.BytesType), entryOf()))
		g.emit(fmt.Sprintf("ValidDataMap.%s.NonDefaultOrder", name), cat(tag(n, protowire.BytesType), entryOf(v(vv[1]), k(kv[1]))))
		g.emit(fmt.Sprintf("ValidDataMap.%s.UnknownFieldInEntry", name), cat(tag(n, protowire.BytesType), entryOf(k(kv[1]), tag(3, protowire.VarintType), []byte{7}, v(vv[1]), tag(9, protowire.BytesType), []byte{1, 'x'})))
		full := cat(tag(n, protowire.BytesType), entryOf(k(kv[1]), v(vv[1])))
		g.emit(fmt.Sprintf("PrematureEofInMapEntry.%s", name), full[:len(full)-1])
		g.emit(fmt.Sprintf("PrematureEofInMapEntryLength.%s", name), cat(tag(n, protowire.BytesType), protowire.AppendVarint(nil, uint64(len(full)+3)), full))
		g.emit(fmt.Sprintf("IllegalMapEntry.%s.TruncatedInside", name), cat(tag(n, protowire.BytesType), entryOf(k(kv[1]), tag(2, vv[1].wt))))
	}
}

func kindName(fd protoreflect.FieldDescriptor) string {
	switch fd.Kind() {
	case protoreflect.EnumKind:
		if fd.Enum().Name() == "NestedEnum" {
			return "nested_enum"
		}
		return "foreign_enum"
	case protoreflect.MessageKind, protoreflect.GroupKind:
		return "message"
	}
	return fd.Kind().String()
}

func (g *generator) oneofs() {
	oo := g.md.Oneofs().ByName("oneof_field")
	if oo == nil {
		return
	}
	var encs [][]byte
	for i := 0; i < oo.Fields().Len(); i++ {
		fd := oo.Fields().Get(i)
		kt := kindName(fd)
		var vals []val
		switch kt {
		case "message":
			vals = []val{lenv("empty", nil), lenv("a42", []byte{0x08, 42}), lenv("corecursive", cat(tag(2, protowire.BytesType), protowire.AppendBytes(nil, cat(tag(1, protowire.VarintType), []byte{9}))))}
		case "foreign_enum":
			vals = []val{vint("0", 0), vint("1", 1), vint("unknown", 99)}
		default:
			vals = scalarValues[kt]
			if vals == nil {
				die("oneof kind %s", kt)
			}
		}
		for _, v := range vals {
			e := cat(tag(fd.Number(), v.wt), v.enc)
			g.emit(fmt.Sprintf("ValidDataOneof.%s.%s", fd.Name(), v.label), e)
			g.emit(fmt.Sprintf("ValidDataOneof.%s.%s.Twice", fd.Name(), v.label), cat(e, e))
		}
		encs = append(encs, cat(tag(fd.Number(), vals[len(vals)-1].wt), vals[len(vals)-1].enc))
		encs = append(encs, cat(tag(fd.Number(), vals[0].wt), vals[0].enc))
	}
	// the last member on the wire wins, whichever came before
	for i := range encs {
		for j := range encs {
			if i/2 != j/2 {
				g.emit(fmt.Sprintf("ValidDataOneof.LastWins.%d.%d", i, j), cat(encs[i], encs[j]))
			}
		}
	}
	g.emit("ValidDataOneof.LastWins.All", cat(encs...))
	// two encodings of the message member are merged; a different member in between starts over
	nm := g.num("oneof_nested_message")
	a := cat(tag(nm, protowire.BytesType), protowire.AppendBytes(nil, []byte{0x08, 1}))
	b := cat(tag(nm, protowire.BytesType), protowire.AppendBytes(nil, cat(tag(2, protowire.BytesType), protowire.AppendBytes(nil, []byte{0x08, 5}))))
	g.emit("ValidDataOneof.MessageMerge", cat(a, b))
	g.emit("ValidDataOneof.MessageMerge.Three", cat(a, b, a))
	g.emit("ValidDataOneof.MessageNoMergeAcrossMembers", cat(a, tag(g.num("oneof_uint32"), protowire.VarintType), []byte{1}, b))
}

func (g *generator) messages() {
	nm, rec, rep := g.num("optional_nested_message"), g.num("recursive_message"), g.num("repeated_nested_message")
	if rec == 0 {
		rec = g.num("recursive_message")
	}
	a := func(v byte) []byte { return cat(tag(1, protowire.VarintType), []byte{v}) }
	sub := func(n protowire.Number, body []byte) []byte {
		return cat(tag(n, protowire.BytesType), protowire.AppendBytes(nil, body))
	}
	g.emit("ValidDataMessage.Empty", sub(nm, nil))
	g.emit("ValidDataMessage.A", sub(nm, a(7)))
	g.emit("ValidDataMessage.Merge", cat(sub(nm, a(7)), sub(nm, a(8))))
	g.emit("ValidDataMessage.MergeEmptyKeeps", cat(sub(nm, a(7)), sub(nm, nil)))
	// corecursive (field 2 of NestedMessage is the outer type): merged field by field
	c1 := sub(nm, sub(2, cat(tag(g.num("optional_int32"), protowire.VarintType), []byte{1}, tag(g.num("repeated_int32"), protowire.VarintType), []byte{1})))
	c2 := sub(nm, sub(2, cat(tag(g.num("optional_int64"), protowire.VarintType), []byte{2}, tag(g.num("repeated_int32"), protowire.VarintType), []byte{2})))
	g.emit("ValidDataMessage.MergeCorecursive", cat(c1, c2))
	g.emit("ValidDataMessage.MergeInterleaved", cat(c1, tag(g.num("optional_int32"), protowire.VarintType), []byte{5}, c2, sub(nm, a(3))))
	g.emit("ValidDataRepeatedMessage.Three", cat(sub(rep, a(1)), sub(rep, nil), sub(rep, a(3))))
	g.emit("ValidDataRepeatedMessage.NotMerged", cat(sub(rep, a(1)), sub(rep, a(1))))
	g.emit("ValidDataMessage.UnknownInside", sub(nm, cat(a(1), tag(77, protowire.VarintType), []byte{1}, tag(78, protowire.BytesType), []byte{2, 'h', 'i'})))
	for _, depth := range []int{1, 2, 10, 30, 50} {
		body := cat(tag(g.num("optional_int32"), protowire.VarintType), []byte{1})
		for i := 0; i < depth; i++ {
			body = sub(rec, body)
		}
		g.emit(fmt.Sprintf("ValidDataMessage.Recursive.Depth%d", depth), body)
	}
	full := sub(nm, a(7))
	g.emit("PrematureEofInSubmessageValue", full[:len(full)-1])
	g.emit("PrematureEofInSubmessageLength", cat(tag(nm, protowire.BytesType), []byte{9}, a(7)))
	g.emit("PrematureEofInNestedSubmessage", sub(nm, cat(tag(2, protowire.BytesType), []byte{4, 0x08})))
	g.emit("IllegalSubmessage.TagOnly", sub(nm, tag(1, protowire.VarintType)))
	g.emit("IllegalSubmessage.ZeroFieldNumber", sub(nm, []byte{0x00, 0x00}))
	g.emit("IllegalSubmessage.InvalidUTF8InRecursive", sub(rec, cat(tag(g.num("optional_string"), protowire.BytesType), []byte{1, 0xff})))
	g.emit("IllegalRepeatedMessage.Cut", cat(sub(rep, a(1)), tag(rep, protowire.BytesType), []byte{3, 0x08}))
	// the well-known types are ordinary messages on the wire
	for _, w := range []struct {
		field string
		body  []byte
	}{
		{"optional_bool_wrapper", []byte{0x08, 1}}, {"optional_int32_wrapper", cat([]byte{0x08}, protowire.AppendVarint(nil, 1<<64-1))},
		{"optional_string_wrapper", []byte{0x0a, 2, 'h', 'i'}}, {"optional_bytes_wrapper", []byte{0x0a, 2, 0xff, 0x00}},
		{"optional_double_wrapper", cat([]byte{0x09}, protowire.AppendFixed64(nil, math.Float64bits(2.5)))},
		{"optional_duration", []byte{0x08, 100, 0x10, 7}}, {"optional_timestamp", []byte{0x08, 100, 0x10, 7}},
		{"optional_field_mask", []byte{0x0a, 3, 'f', 'o', 'o', 0x0a, 7, 'b', 'a', 'r', '.', 'b', 'a', 'z'}},
		{"optional_struct", cat([]byte{0x0a}, protowire.AppendBytes(nil, cat([]byte{0x0a, 1, 'k', 0x12}, protowire.AppendBytes(nil, []byte{0x20, 1}))))},
		{"optional_any", cat([]byte{0x0a}, protowire.AppendBytes(nil, []byte("type.googleapis.com/google.protobuf.Duration")), []byte{0x12, 2, 0x08, 5})},
		{"optional_value", []byte{0x1a, 3, 'a', 'b', 'c'}}, {"optional_null_value", nil},
		{"repeated_int32_wrapper", []byte{0x08, 5}}, {"repeated_string_wrapper", nil}, {"repeated_duration", []byte{0x08, 1}},
		{"repeated_list_value", cat([]byte{0x0a}, protowire.AppendBytes(nil, []byte{0x20, 1}), []byte{0x0a}, protowire.AppendBytes(nil, []byte{0x08, 0}))},
	} {
		n := g.num(w.field)
		if n == 0 {
			continue
		}
		if w.field == "optional_null_value" {
			g.emit("ValidDataWellKnown."+w.field, cat(tag(n, protowire.VarintType), []byte{0}))
			continue
		}
		g.emit("ValidDataWellKnown."+w.field, sub(n, w.body))
		g.emit("ValidDataWellKnown."+w.field+".Empty", sub(n, nil))
		g.emit("ValidDataWellKnown."+w.field+".Twice", cat(sub(n, w.body), sub(n, w.body)))
	}
}

func (g *generator) unknown() {
	oi := cat(tag(g.num("optional_int32"), protowire.VarintType), []byte{1})
	group := func(n protowire.Number, body []byte) []byte {
		return cat(tag(n, protowire.StartGroupType), body, tag(n, protowire.EndGroupType))
	}
	for _, n := range []protowire.Number{1000, 16, 150000, 536870911} {
		for _, u := range []struct {
			label string
			enc   []byte
		}{
			{"VARINT", cat(tag(n, protowire.VarintType), protowire.AppendVarint(nil, 1<<40))},
			{"VARINT.Overlong", cat(tag(n, protowire.VarintType), []byte{0x81, 0x80, 0x00})},
			{"I32", cat(tag(n, protowire.Fixed32Type), []byte{1, 2, 3, 4})},
			{"I64", cat(tag(n, protowire.Fixed64Type), []byte{1, 2, 3, 4, 5, 6, 7, 8})},
			{"LEN", cat(tag(n, protowire.BytesType), protowire.AppendBytes(nil, []byte{0xff, 0xfe, 0x00}))},
			{"LEN.Empty", cat(tag(n, protowire.BytesType), []byte{0})},
			{"GROUP.Empty", group(n, nil)},
			{"GROUP", group(n, cat(tag(1, protowire.VarintType), []byte{1}, tag(2, protowire.BytesType), []byte{1, 'x'}, tag(3, protowire.Fixed32Type), []byte{1, 2, 3, 4}))},
			{"GROUP.Nested", group(n, cat(group(n, group(5, nil)), tag(7, protowire.Fixed64Type), []byte{1, 2, 3, 4, 5, 6, 7, 8}))},
		} {
			g.emit(fmt.Sprintf("UnknownField.%d.%s", n, u.label), u.enc)
			g.emit(fmt.Sprintf("UnknownField.%d.%s.BetweenKnown", n, u.label), cat(oi, u.enc, oi, u.enc))
			if len(u.enc) > 1 {
				g.emit(fmt.Sprintf("PrematureEofInUnknown.%d.%s", n, u.label), u.enc[:len(u.enc)-1])
			}
		}
	}
	g.emit("UnknownField.Order", cat(tag(2000, protowire.VarintType), []byte{1}, tag(1999, protowire.VarintType), []byte{2}, oi, tag(2000, protowire.VarintType), []byte{3}))
	g.emit("PrematureEofBeforeUnknownValue.VARINT", tag(1000, protowire.VarintType))
	g.emit("PrematureEofBeforeUnknownValue.I32", tag(1000, protowire.Fixed32Type))
	g.emit("PrematureEofBeforeUnknownValue.I64", tag(1000, protowire.Fixed64Type))
	g.emit("PrematureEofBeforeUnknownValue.LEN", tag(1000, protowire.BytesType))
	g.emit("PrematureEofBeforeUnknownValue.GROUP", tag(1000, protowire.StartGroupType))
	g.emit("PrematureEofInDelimitedDataForUnknownValue", cat(tag(1000, protowire.BytesType), []byte{5, 1, 2}))
	g.emit("IllegalUnknownGroup.WrongEnd", cat(tag(1000, protowire.StartGroupType), tag(1001, protowire.EndGroupType)))
	g.emit("IllegalUnknownGroup.NoEnd", cat(tag(1000, protowire.StartGroupType), tag(1, protowire.VarintType), []byte{1}))
	g.emit("IllegalUnknownGroup.EndOnly", tag(1000, protowire.EndGroupType))
	g.emit("IllegalUnknownGroup.EndOnlyAfterField", cat(oi, tag(1000, protowire.EndGroupType)))
	g.emit("IllegalUnknownGroup.NestedWrongEnd", cat(tag(1000, protowire.StartGroupType), tag(5, protowire.StartGroupType), tag(1000, protowire.EndGroupType), tag(5, protowire.EndGroupType)))
	g.emit("IllegalUnknownGroup.InvalidFieldInside", cat(tag(1000, protowire.StartGroupType), []byte{0x06, 0x00}, tag(1000, protowire.EndGroupType)))
	g.emit("IllegalUnknownGroup.ZeroFieldInside", cat(tag(1000, protowire.StartGroupType), []byte{0x00, 0x00}, tag(1000, protowire.EndGroupType)))
	g.emit("IllegalEndGroupInSubmessage", cat(tag(g.num("optional_nested_message"), protowire.BytesType), protowire.AppendBytes(nil, tag(4, protowire.EndGroupType))))
	deep := []byte{}
	for i := 0; i < 40; i++ {
		deep = group(1000, deep)
	}
	g.emit("UnknownField.GROUP.Depth40", deep)
}

func (g *generator) illegal() {
	g.emit("IllegalZeroFieldNum.VARINT", []byte{0x00, 0x01})
	g.emit("IllegalZeroFieldNum.I64", []byte{0x01, 1, 2, 3, 4, 5, 6, 7, 8})
	g.emit("IllegalZeroFieldNum.LEN", []byte{0x02, 0x00})
	g.emit("IllegalZeroFieldNum.I32", []byte{0x05, 1, 2, 3, 4})
	g.emit("IllegalZeroFieldNum.GROUP", []byte{0x03, 0x04})
	g.emit("IllegalWireType6", []byte{0x0e, 0x00})
	g.emit("IllegalWireType7", []byte{0x0f, 0x00})
	g.emit("IllegalWireType6.Unknown", cat(protowire.AppendVarint(nil, 1000<<3|6), []byte{0x00}))
	g.emit("IllegalWireType7.Unknown", cat(protowire.AppendVarint(nil, 1000<<3|7), []byte{0x00}))
	g.emit("IllegalTag.Unterminated", []byte{0x80})
	g.emit("IllegalTag.Unterminated5", []byte{0x88, 0x80, 0x80, 0x80, 0x80})
	g.emit("IllegalTag.ElevenBytes", []byte{0x88, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x01, 0x00})
	g.emit("IllegalTag.FieldNumberPast29Bits", cat(protowire.AppendVarint(nil, 536870912<<3), []byte{0x00}))
	g.emit("IllegalTag.FieldNumber2pow32", cat(protowire.AppendVarint(nil, 1<<35), []byte{0x00}))
	g.emit("IllegalTag.FieldNumberHuge", cat(protowire.AppendVarint(nil, 1<<63|1<<3), []byte{0x00}))
	g.emit("Tag.Overlong", []byte{0x88, 0x80, 0x00, 0x05}) // field 1 with a padded tag
	g.emit("Garbage.FF", []byte{0xff, 0xff, 0xff, 0xff})
	g.emit("Garbage.Text", []byte("this is not a message"))
}

func (g *generator) fill(r *rand.Rand, m protoreflect.Message, depth int) {
	fields := m.Descriptor().Fields()
	for i := 0; i < fields.Len(); i++ {
		fd := fields.Get(i)
		if r.Intn(8) != 0 {
			continue
		}
		if fd.ContainingOneof() != nil && r.Intn(3) != 0 {
			continue
		}
		if fd.Message() != nil && strings.HasPrefix(string(fd.Message().FullName()), "google.protobuf.") && (fd.Message().Name() == "Any" || fd.Message().Name() == "Struct" || fd.Message().Name() == "Value" || fd.Message().Name() == "ListValue") {
			continue // (recursive: the wire cases above cover them)
		}
		one := func(fd protoreflect.FieldDescriptor) protoreflect.Value {
			switch fd.Kind() {
			case protoreflect.BoolKind:
				return protoreflect.ValueOfBool(r.Intn(2) == 1)
			case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind:
				return protoreflect.ValueOfInt32(int32(r.Uint32()>>uint(r.Intn(32))) * int32(1-2*r.Intn(2)))
			case protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind:
				return protoreflect.ValueOfInt64(int64(r.Uint64()>>uint(1+r.Intn(63))) * int64(1-2*r.Intn(2)))
			case protoreflect.Uint32Kind, protoreflect.Fixed32Kind:
				return protoreflect.ValueOfUint32(r.Uint32() >> uint(r.Intn(32)))
			case protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
				return protoreflect.ValueOfUint64(r.Uint64() >> uint(r.Intn(64)))
			case protoreflect.FloatKind:
				return protoreflect.ValueOfFloat32(float32(r.NormFloat64() * 1000))
			case protoreflect.DoubleKind:
				return protoreflect.ValueOfFloat64(r.NormFloat64() * 1e6)
			case protoreflect.StringKind:
				return protoreflect.ValueOfString([]string{"", "a", "héllo", "x y z", "日本語", "line\nbreak"}[r.Intn(6)])
			case protoreflect.BytesKind:
				b := make([]byte, r.Intn(6))
				r.Read(b)
				return protoreflect.ValueOfBytes(b)
			case protoreflect.EnumKind:
				vs := fd.Enum().Values()
				return protoreflect.ValueOfEnum(vs.Get(r.Intn(vs.Len())).Number())
			}
			panic("kind")
		}
		switch {
		case fd.IsMap():
			mp := m.Mutable(fd).Map()
			for j := r.Intn(3) + 1; j > 0; j-- {
				k := one(fd.MapKey()).MapKey()
				if fd.MapValue().Message() != nil {
					v := mp.NewValue()
					if depth < 2 {
						g.fill(r, v.Message(), depth+1)
					}
					mp.Set(k, v)
				} else {
					mp.Set(k, one(fd.MapValue()))
				}
			}
		case fd.IsList():
			l := m.Mutable(fd).List()
			for j := r.Intn(4) + 1; j > 0; j-- {
				if fd.Message() != nil {
					v := l.NewElement()
					if depth < 2 {
						g.fill(r, v.Message(), depth+1)
					}
					l.Append(v)
				} else {
					l.Append(one(fd))
				}
			}
		case fd.Message() != nil:
			if depth < 2 {
				g.fill(r, m.Mutable(fd).Message(), depth+1)
			}
		default:
			m.Set(fd, one(fd))
		}
	}
}

func (g *generator) random() {
	r := rand.New(rand.NewSource(32))
	for i := 0; i < 60; i++ {
		m := dynamicpb.NewMessage(g.md)
		g.fill(r, m, 0)
		b, err := proto.MarshalOptions{Deterministic: true}.Marshal(m)
		if err != nil {
			die("random: %v", err)
		}
		g.emit(fmt.Sprintf("Random.%d", i), b)
	}
}
