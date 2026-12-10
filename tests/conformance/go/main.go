// The reference side of eider-proto's conformance tests: Google's protobuf for Go (google.golang.org/protobuf)
// decides what every case should do, and checks what Eider wrote.
//
//	oracle extract <test_messages_proto3.pb.go>         the serialized FileDescriptorProto in that file, as hex
//	oracle print   <desc.hex>                           the descriptor as .proto source
//	oracle gen     <desc.hex> <message>                 the cases: name, input (hex), ok|err, Go's own re-encoding (hex)
//	oracle check   <desc.hex> <message> <file>          <file> is the cases with Eider's re-encodings (tests/conformance_test.ei
//	                                                    emit): ok|err must be what this does, and each re-encoding must
//	                                                    parse to a message equal to the parsed input (unknown fields too)
//	oracle json    <desc.hex> <message> <cases>         for each valid case: name, input, protojson's JSON of it (hex; - when
//	                                                    the message has no JSON form)
//	oracle jsoncheck <desc.hex> <message> <file>        <file> is that with two more columns from Eider (tests/conformance_test.ei
//	                                                    json): its own JSON of the input, which protojson must read as the
//	                                                    input's message (without unknown fields, which JSON does not carry),
//	                                                    and the wire form it reads from protojson's JSON, likewise
//
// The descriptor is the one protobuf-go carries for the conformance suite's proto3 test messages
// (internal/testprotos/conformance, generated from protobuf's src/google/protobuf/test_messages_proto3.proto).
package main

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/dynamicpb"

	_ "google.golang.org/protobuf/types/known/anypb"
	_ "google.golang.org/protobuf/types/known/durationpb"
	_ "google.golang.org/protobuf/types/known/fieldmaskpb"
	_ "google.golang.org/protobuf/types/known/structpb"
	_ "google.golang.org/protobuf/types/known/timestamppb"
	_ "google.golang.org/protobuf/types/known/wrapperspb"
)

func die(f string, a ...any) {
	fmt.Fprintf(os.Stderr, f+"\n", a...)
	os.Exit(1)
}

func readHex(path string) []byte {
	t, err := os.ReadFile(path)
	if err != nil {
		die("%v", err)
	}
	b, err := hex.DecodeString(strings.Join(strings.Fields(string(t)), ""))
	if err != nil {
		die("%s: %v", path, err)
	}
	return b
}

var noFile bool

func loadFile(path string) (*descriptorpb.FileDescriptorProto, protoreflect.FileDescriptor) {
	fdp := &descriptorpb.FileDescriptorProto{}
	if err := proto.Unmarshal(readHex(path), fdp); err != nil {
		die("%s: %v", path, err)
	}
	if noFile {
		return fdp, nil
	}
	fd, err := protodesc.NewFile(fdp, protoregistry.GlobalFiles)
	if err != nil {
		die("%s: %v", path, err)
	}
	return fdp, fd
}

func message(fd protoreflect.FileDescriptor, name string) protoreflect.MessageDescriptor {
	short := name[strings.LastIndex(name, ".")+1:]
	md := fd.Messages().ByName(protoreflect.Name(short))
	if md == nil {
		die("no message %s in %s", name, fd.Path())
	}
	return md
}

func extract(path string) {
	src, err := os.ReadFile(path)
	if err != nil {
		die("%v", err)
	}
	m := regexp.MustCompile(`(?s)_rawDesc = \[\]byte\{(.*?)\n\}`).FindSubmatch(src)
	if m == nil {
		die("%s: no rawDesc", path)
	}
	var out []byte
	for _, x := range regexp.MustCompile(`0x[0-9a-f]{2}`).FindAll(m[1], -1) {
		v, _ := strconv.ParseUint(string(x[2:]), 16, 8)
		out = append(out, byte(v))
	}
	h := hex.EncodeToString(out)
	for len(h) > 120 {
		fmt.Println(h[:120])
		h = h[120:]
	}
	fmt.Println(h)
}

type tcase struct {
	name, verdict string
	in            []byte
	outs          []string // what Eider wrote: through the registry, through the record type ("=": the same, "nul": refused)
}

func readCases(path string) []tcase {
	f, err := os.Open(path)
	if err != nil {
		die("%v", err)
	}
	defer f.Close()
	var cs []tcase
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<26)
	for sc.Scan() {
		p := strings.Split(sc.Text(), " ")
		if len(p) < 3 || strings.HasPrefix(p[0], "#") {
			continue
		}
		c := tcase{name: p[0], verdict: p[2], outs: p[3:]}
		c.in, _ = hex.DecodeString(strings.TrimPrefix(p[1], "x"))
		cs = append(cs, c)
	}
	return cs
}

// clearUnknown drops the unknown fields of m and of every message in it.
func clearUnknown(m protoreflect.Message) {
	m.SetUnknown(nil)
	m.Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		switch {
		case fd.IsMap():
			if fd.MapValue().Message() != nil {
				v.Map().Range(func(_ protoreflect.MapKey, e protoreflect.Value) bool {
					clearUnknown(e.Message())
					return true
				})
			}
		case fd.IsList():
			if fd.Message() != nil {
				for i := 0; i < v.List().Len(); i++ {
					clearUnknown(v.List().Get(i).Message())
				}
			}
		case fd.Message() != nil:
			clearUnknown(v.Message())
		}
		return true
	})
}

// resolver finds the test messages and the well-known types for the contents of an Any.
func resolver(fd protoreflect.FileDescriptor) *dynamicpb.Types {
	files := &protoregistry.Files{}
	protoregistry.GlobalFiles.RangeFiles(func(f protoreflect.FileDescriptor) bool {
		files.RegisterFile(f)
		return true
	})
	files.RegisterFile(fd)
	return dynamicpb.NewTypes(files)
}

func jsonGen(fd protoreflect.FileDescriptor, md protoreflect.MessageDescriptor, path string) {
	types := resolver(fd)
	for _, c := range readCases(path) {
		if c.verdict != "ok" {
			continue
		}
		m := dynamicpb.NewMessage(md)
		if err := (proto.UnmarshalOptions{Resolver: types}).Unmarshal(c.in, m); err != nil {
			die("%s: %v", c.name, err)
		}
		j, err := protojson.MarshalOptions{Resolver: types}.Marshal(m)
		if err != nil {
			fmt.Printf("%s x%s -\n", c.name, hex.EncodeToString(c.in))
		} else {
			fmt.Printf("%s x%s x%s\n", c.name, hex.EncodeToString(c.in), hex.EncodeToString(j))
		}
	}
}

func jsonCheck(fd protoreflect.FileDescriptor, md protoreflect.MessageDescriptor, path string) {
	types := resolver(fd)
	f, err := os.Open(path)
	if err != nil {
		die("%v", err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<26)
	n, none, bad := 0, 0, 0
	unx := func(h string) []byte {
		b, _ := hex.DecodeString(strings.TrimPrefix(h, "x"))
		return b
	}
	for sc.Scan() {
		p := strings.Split(sc.Text(), " ")
		if len(p) != 5 {
			continue
		}
		want := dynamicpb.NewMessage(md)
		if err := proto.Unmarshal(unx(p[1]), want); err != nil {
			die("%s: %v", p[0], err)
		}
		clearUnknown(want)
		if p[2] != "-" {
			// the message the reference's JSON holds: JSON has no place for unknown fields, and none for the number of a NullValue
			want = dynamicpb.NewMessage(md)
			if err := (protojson.UnmarshalOptions{Resolver: types}).Unmarshal(unx(p[2]), want); err != nil {
				die("%s: the reference does not read its own JSON: %v", p[0], err)
			}
		}
		if p[2] == "-" {
			// no JSON form (a Value that holds nothing, an Any of a type that is not known, ...): Eider must not write one either
			if p[3] != "-" {
				fmt.Printf("writes %s: the reference has no JSON for it, Eider wrote %s\n", p[0], unx(p[3]))
				bad++
			} else {
				none++
			}
			continue
		}
		if p[3] == "-" || p[4] == "-" {
			fmt.Printf("refuses %s: Eider wrote %q for its JSON and %q from the reference's JSON %s\n", p[0], p[3], p[4], unx(p[2]))
			bad++
			continue
		}
		have := dynamicpb.NewMessage(md)
		if err := (protojson.UnmarshalOptions{Resolver: types}).Unmarshal(unx(p[3]), have); err != nil {
			fmt.Printf("unreadable %s: %v: %s\n", p[0], err, unx(p[3]))
			bad++
			continue
		}
		if !proto.Equal(want, have) {
			fmt.Printf("differs %s (Eider's JSON)\n    want %v\n    have %v\n", p[0], want, have)
			bad++
			continue
		}
		back := dynamicpb.NewMessage(md)
		if err := proto.Unmarshal(unx(p[4]), back); err != nil || !proto.Equal(want, back) {
			fmt.Printf("differs %s (Eider's reading of the reference's JSON %s)\n    want %v\n    have %v (%v)\n", p[0], unx(p[2]), want, back, err)
			bad++
			continue
		}
		n++
	}
	fmt.Printf("%d messages as JSON: Eider's JSON read by the reference and the reference's JSON read by Eider are the input's message (%d more have no JSON form for either), %d wrong\n", n, none, bad)
	if bad > 0 {
		os.Exit(1)
	}
}

func main() {
	if len(os.Args) < 3 {
		die("usage: oracle extract|print|gen|check|json|jsoncheck ...")
	}
	switch os.Args[1] {
	case "extract":
		extract(os.Args[2])
	case "print":
		noFile = true
		fdp, _ := loadFile(os.Args[2])
		printProto(fdp)
	case "gen":
		_, fd := loadFile(os.Args[2])
		gen(message(fd, os.Args[3]))
	case "json":
		_, fd := loadFile(os.Args[2])
		jsonGen(fd, message(fd, os.Args[3]), os.Args[4])
	case "jsoncheck":
		_, fd := loadFile(os.Args[2])
		jsonCheck(fd, message(fd, os.Args[3]), os.Args[4])
	case "check":
		_, fd := loadFile(os.Args[2])
		md := message(fd, os.Args[3])
		bad, n, typed, nul, refused := 0, 0, 0, 0, 0
		equal := func(c tcase, want proto.Message, h, which string) bool {
			b, err := hex.DecodeString(strings.TrimPrefix(h, "x"))
			if err != nil || !strings.HasPrefix(h, "x") {
				fmt.Printf("unreadable %s (%s): %q\n", c.name, which, h)
				return false
			}
			have := dynamicpb.NewMessage(md)
			if err := proto.Unmarshal(b, have); err != nil {
				fmt.Printf("unreadable %s (%s): %v\n", c.name, which, err)
				return false
			}
			if !proto.Equal(want, have) {
				fmt.Printf("differs %s (%s)\n    want %v\n    have %v\n", c.name, which, want, have)
				return false
			}
			return true
		}
		for _, c := range readCases(os.Args[4]) {
			want := dynamicpb.NewMessage(md)
			err := proto.Unmarshal(c.in, want)
			if (err == nil) != (c.verdict == "ok") {
				fmt.Printf("verdict %s: the file says %s, the reference: %v\n", c.name, c.verdict, err)
				bad++
				continue
			}
			if err != nil {
				refused++
				continue
			}
			if len(c.outs) != 2 {
				fmt.Printf("missing %s\n", c.name)
				bad++
				continue
			}
			if !equal(c, want, c.outs[0], "registry") {
				bad++
				continue
			}
			switch c.outs[1] {
			case "=":
			case "nul":
				if !bytes.Contains(c.in, []byte{0}) {
					fmt.Printf("refused %s (record type) without a NUL in the input\n", c.name)
					bad++
					continue
				}
				nul++
			default:
				if !equal(c, want, c.outs[1], "record type") {
					bad++
					continue
				}
				typed++
			}
			n++
		}
		fmt.Printf("%d refused by both, %d re-encodings equal to the reference's parse of the input (%d more from the record type where its bytes differ, %d it cannot hold), %d wrong\n", refused, n, typed, nul, bad)
		if bad > 0 {
			os.Exit(1)
		}
	default:
		die("unknown command %s", os.Args[1])
	}
}
