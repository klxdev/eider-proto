package main

import (
	"fmt"
	"strings"

	"google.golang.org/protobuf/types/descriptorpb"
)

// printProto writes a FileDescriptorProto as .proto source: what the parser needs, not every option.
func printProto(f *descriptorpb.FileDescriptorProto) {
	fmt.Printf("// %s, written from the descriptor protobuf-go %s carries (tests/conformance/go, `oracle print`).\n", f.GetName(), "1.35.2")
	fmt.Printf("// The original is protobuf's src/%s (Copyright 2008 Google Inc., BSD license).\n\n", f.GetName())
	syntax := f.GetSyntax()
	if syntax == "" {
		syntax = "proto2"
	}
	fmt.Printf("syntax = \"%s\";\n\npackage %s;\n\n", syntax, f.GetPackage())
	for _, d := range f.GetDependency() {
		fmt.Printf("import \"%s\";\n", d)
	}
	fmt.Println()
	for _, m := range f.GetMessageType() {
		printMessage(f, m, "")
	}
	for _, e := range f.GetEnumType() {
		printEnum(e, "")
	}
	exts := f.GetExtension()
	printExtensions(f, exts, "")
}

func printExtensions(f *descriptorpb.FileDescriptorProto, exts []*descriptorpb.FieldDescriptorProto, ind string) {
	seen := map[string]bool{}
	for _, x := range exts {
		if seen[x.GetExtendee()] {
			continue
		}
		seen[x.GetExtendee()] = true
		fmt.Printf("%sextend %s {\n", ind, strings.TrimPrefix(x.GetExtendee(), "."))
		for _, y := range exts {
			if y.GetExtendee() == x.GetExtendee() {
				printField(f, nil, y, ind+"  ", true)
			}
		}
		fmt.Printf("%s}\n\n", ind)
	}
}

func printEnum(e *descriptorpb.EnumDescriptorProto, ind string) {
	fmt.Printf("%senum %s {\n", ind, e.GetName())
	if e.GetOptions().GetAllowAlias() {
		fmt.Printf("%s  option allow_alias = true;\n", ind)
	}
	for _, v := range e.GetValue() {
		fmt.Printf("%s  %s = %d;\n", ind, v.GetName(), v.GetNumber())
	}
	fmt.Printf("%s}\n\n", ind)
}

var typeNames = map[descriptorpb.FieldDescriptorProto_Type]string{
	descriptorpb.FieldDescriptorProto_TYPE_DOUBLE: "double", descriptorpb.FieldDescriptorProto_TYPE_FLOAT: "float",
	descriptorpb.FieldDescriptorProto_TYPE_INT64: "int64", descriptorpb.FieldDescriptorProto_TYPE_UINT64: "uint64",
	descriptorpb.FieldDescriptorProto_TYPE_INT32: "int32", descriptorpb.FieldDescriptorProto_TYPE_FIXED64: "fixed64",
	descriptorpb.FieldDescriptorProto_TYPE_FIXED32: "fixed32", descriptorpb.FieldDescriptorProto_TYPE_BOOL: "bool",
	descriptorpb.FieldDescriptorProto_TYPE_STRING: "string", descriptorpb.FieldDescriptorProto_TYPE_BYTES: "bytes",
	descriptorpb.FieldDescriptorProto_TYPE_UINT32: "uint32", descriptorpb.FieldDescriptorProto_TYPE_SFIXED32: "sfixed32",
	descriptorpb.FieldDescriptorProto_TYPE_SFIXED64: "sfixed64", descriptorpb.FieldDescriptorProto_TYPE_SINT32: "sint32",
	descriptorpb.FieldDescriptorProto_TYPE_SINT64: "sint64",
}

func typeName(f *descriptorpb.FileDescriptorProto, fd *descriptorpb.FieldDescriptorProto) string {
	if n, ok := typeNames[fd.GetType()]; ok {
		return n
	}
	return strings.TrimPrefix(strings.TrimPrefix(fd.GetTypeName(), "."), f.GetPackage()+".")
}

func findNested(m *descriptorpb.DescriptorProto, full string, f *descriptorpb.FileDescriptorProto, prefix string) *descriptorpb.DescriptorProto {
	for _, n := range m.GetNestedType() {
		if prefix+"."+n.GetName() == full {
			return n
		}
	}
	return nil
}

func printField(f *descriptorpb.FileDescriptorProto, parent *descriptorpb.DescriptorProto, fd *descriptorpb.FieldDescriptorProto, ind string, labels bool) {
	proto3 := f.GetSyntax() == "proto3"
	label := ""
	switch fd.GetLabel() {
	case descriptorpb.FieldDescriptorProto_LABEL_REPEATED:
		label = "repeated "
	case descriptorpb.FieldDescriptorProto_LABEL_REQUIRED:
		label = "required "
	default:
		if labels && (!proto3 || fd.GetProto3Optional()) {
			label = "optional "
		}
	}
	t := typeName(f, fd)
	if parent != nil && fd.GetType() == descriptorpb.FieldDescriptorProto_TYPE_MESSAGE && fd.GetLabel() == descriptorpb.FieldDescriptorProto_LABEL_REPEATED {
		for _, n := range parent.GetNestedType() {
			if n.GetOptions().GetMapEntry() && strings.HasSuffix(fd.GetTypeName(), "."+parent.GetName()+"."+n.GetName()) {
				label = ""
				t = fmt.Sprintf("map<%s, %s>", typeName(f, n.GetField()[0]), typeName(f, n.GetField()[1]))
			}
		}
	}
	var opts []string
	if fd.Options != nil && fd.Options.Packed != nil {
		opts = append(opts, fmt.Sprintf("packed = %v", fd.GetOptions().GetPacked()))
	}
	if fd.DefaultValue != nil {
		v := fd.GetDefaultValue()
		if fd.GetType() == descriptorpb.FieldDescriptorProto_TYPE_STRING || fd.GetType() == descriptorpb.FieldDescriptorProto_TYPE_BYTES {
			v = "\"" + v + "\""
		}
		opts = append(opts, "default = "+v)
	}
	if fd.GetType() == descriptorpb.FieldDescriptorProto_TYPE_GROUP {
		// a group's fields are printed where it is declared
		return
	}
	o := ""
	if len(opts) > 0 {
		o = " [" + strings.Join(opts, ", ") + "]"
	}
	fmt.Printf("%s%s%s %s = %d%s;\n", ind, label, t, fd.GetName(), fd.GetNumber(), o)
}

func printMessage(f *descriptorpb.FileDescriptorProto, m *descriptorpb.DescriptorProto, ind string) {
	fmt.Printf("%smessage %s {\n", ind, m.GetName())
	in := ind + "  "
	for _, n := range m.GetNestedType() {
		if n.GetOptions().GetMapEntry() {
			continue
		}
		isGroup := false
		for _, fd := range m.GetField() {
			if fd.GetType() == descriptorpb.FieldDescriptorProto_TYPE_GROUP && strings.HasSuffix(fd.GetTypeName(), "."+n.GetName()) {
				isGroup = true
			}
		}
		if !isGroup {
			printMessage(f, n, in)
		}
	}
	for _, e := range m.GetEnumType() {
		printEnum(e, in)
	}
	done := map[int32]bool{}
	for _, fd := range m.GetField() {
		if fd.OneofIndex != nil && !fd.GetProto3Optional() {
			if done[fd.GetOneofIndex()] {
				continue
			}
			done[fd.GetOneofIndex()] = true
			fmt.Printf("%soneof %s {\n", in, m.GetOneofDecl()[fd.GetOneofIndex()].GetName())
			for _, g := range m.GetField() {
				if g.OneofIndex != nil && g.GetOneofIndex() == fd.GetOneofIndex() {
					printField(f, m, g, in+"  ", false)
				}
			}
			fmt.Printf("%s}\n", in)
			continue
		}
		if fd.GetType() == descriptorpb.FieldDescriptorProto_TYPE_GROUP {
			for _, n := range m.GetNestedType() {
				if strings.HasSuffix(fd.GetTypeName(), "."+n.GetName()) {
					label := "optional"
					if fd.GetLabel() == descriptorpb.FieldDescriptorProto_LABEL_REPEATED {
						label = "repeated"
					}
					fmt.Printf("%s%s group %s = %d {\n", in, label, n.GetName(), fd.GetNumber())
					for _, g := range n.GetField() {
						printField(f, n, g, in+"  ", true)
					}
					fmt.Printf("%s}\n", in)
				}
			}
			continue
		}
		printField(f, m, fd, in, true)
	}
	for _, r := range m.GetExtensionRange() {
		fmt.Printf("%sextensions %d to %d;\n", in, r.GetStart(), r.GetEnd()-1)
	}
	for _, r := range m.GetReservedRange() {
		fmt.Printf("%sreserved %d to %d;\n", in, r.GetStart(), r.GetEnd()-1)
	}
	for _, r := range m.GetReservedName() {
		fmt.Printf("%sreserved \"%s\";\n", in, r)
	}
	printExtensions(f, m.GetExtension(), in)
	fmt.Printf("%s}\n\n", ind)
}
