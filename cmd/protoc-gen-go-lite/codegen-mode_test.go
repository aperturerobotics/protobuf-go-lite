package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const codegenModeProto = `syntax = "proto3";

package codegenmode;

option go_package = "codegenfixture;codegenfixture";

message Msg {
  optional int32 value = 1;
  sint32 signed = 2;
  repeated int32 nums = 3;
  bytes payload = 4;
  repeated Child children = 5;
  map<string, Child> child_by_name = 6;
  Child child = 7;
  oneof choice {
    bytes choice_payload = 8;
    Child choice_child = 9;
  }
  bool enabled = 10;
  repeated fixed32 fixed_nums = 11;
  repeated bool flags = 12;
}

message Child {
  string name = 1;
}
`

func TestCodegenModeDefaultUsesHelperMethods(t *testing.T) {
	fixture := generateCodegenModeFixture(t)
	out := fixture.content
	assertGeneratedCodegenModeFixtureCompiles(t, fixture.outDir, "default helper output")

	if !strings.Contains(out, "protobuf_go_lite.SizeVarintPtr") {
		t.Fatalf("default helper output missing SizeVarintPtr:\n%s", out)
	}
	if !strings.Contains(out, "protobuf_go_lite.SizeZigzagNonZero") {
		t.Fatalf("default helper output missing SizeZigzagNonZero:\n%s", out)
	}
	if strings.Contains(out, "protobuf_go_lite.SizeOfZigzag") {
		t.Fatalf("default helper output should not contain unrolled SizeOfZigzag:\n%s", out)
	}
	assertContainsAll(t, out, "default helper output", codegenModeHelperSentinels)
}

func TestCodegenModeUnrolledUsesPreviousMethodShape(t *testing.T) {
	fixture := generateCodegenModeFixture(t, "codegen=unrolled")
	out := fixture.content
	assertGeneratedCodegenModeFixtureCompiles(t, fixture.outDir, "unrolled output")

	if !strings.Contains(out, "protobuf_go_lite.SizeOfZigzag") {
		t.Fatalf("unrolled output missing SizeOfZigzag:\n%s", out)
	}
	if strings.Contains(out, "protobuf_go_lite.SizeZigzagNonZero") {
		t.Fatalf("unrolled output should not contain helper SizeZigzagNonZero:\n%s", out)
	}

	assertContainsNone(t, out, "unrolled output", codegenModeHelperSentinels)
	assertContainsAll(t, out, "unrolled output", []string{
		"tmpVal := *rhs",
		"for i, vx := range this.Nums",
		"i -= len(m.Payload)",
		"copy(dAtA[i:], m.Payload)",
		"var byteLen int",
		"m.Payload = append(m.Payload[:0], dAtA[iNdEx:postIndex]...)",
		"var packedLen int",
		"elementCount = packedLen / 4",
		"for _, integer := range dAtA[iNdEx:postIndex]",
		"var sb strings.Builder",
		"sb.WriteString(\"Msg {\")",
		"sb.WriteString(\"child_by_name: {\")",
		"slices.Sorted(maps.Keys(x.ChildByName))",
	})
}

func TestDiscardUnknown(t *testing.T) {
	for _, tc := range []struct {
		name string
		opts []string
		want string
	}{
		{"default", nil, "input"},
		{"discard", []string{"discard_unknown=true"}, "[]byte{0x3a, 3, 0x0a, 1, 'x'}"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture := generateCodegenModeFixture(t, tc.opts...)
			writeFile(t, filepath.Join(fixture.outDir, "unknown_test.go"), strings.Replace(unknownFieldsTest, "WANT", tc.want, 1))
			assertGeneratedCodegenModeFixtureCompiles(t, fixture.outDir, tc.name)
		})
	}
}

const unknownFieldsTest = `package codegenfixture

import (
	"bytes"
	"testing"
)

func TestUnknownFields(t *testing.T) {
	// Msg.child (7) contains Child.name (1) and unknown field 2.
	// Unknown field 13 follows the child.
	input := []byte{0x3a, 5, 0x0a, 1, 'x', 0x10, 2, 0x68, 1}
	want := WANT
	for _, decode := range []func(*Msg, []byte) error{(*Msg).UnmarshalVT, (*Msg).UnmarshalVTUnsafe} {
		var m Msg
		if err := decode(&m, input); err != nil {
			t.Fatal(err)
		}
		got, err := m.MarshalVT()
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("got %x, want %x", got, want)
		}
		if err := decode(&m, []byte{0x6a, 2, 1}); err == nil {
			t.Fatal("accepted truncated unknown field")
		}
	}
}
`

func TestCodegenModeRejectsUnknown(t *testing.T) {
	root := repoRoot(t)
	plugin := buildCurrentPlugin(t, root)
	protoPath := writeTempProto(t, codegenModeProto)
	outDir := t.TempDir()

	cmd := exec.Command(
		"protoc",
		"-I", filepath.Dir(protoPath),
		"--plugin=protoc-gen-go-lite="+plugin,
		"--go-lite_out="+outDir,
		"--go-lite_opt=features=size,paths=source_relative,codegen=bogus",
		protoPath,
	)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatal("expected invalid codegen mode to fail")
	}
	if !strings.Contains(string(out), `unknown codegen mode: "bogus"`) {
		t.Fatalf("expected unknown codegen mode error, got:\n%s", out)
	}
}

type codegenModeFixture struct {
	content string
	outDir  string
}

var codegenModeHelperSentinels = []string{
	"protobuf_go_lite.ClonePtr",
	"protobuf_go_lite.CloneSlice",
	"protobuf_go_lite.CloneBytes",
	"protobuf_go_lite.CloneVTSlice",
	"protobuf_go_lite.CloneVTMap",
	"protobuf_go_lite.CloneVTValue",
	"protobuf_go_lite.EqualPtr",
	"protobuf_go_lite.EqualSlice",
	"protobuf_go_lite.EqualBytes",
	"protobuf_go_lite.IsEqualVT",
	"protobuf_go_lite.EqualVTSliceImplicit",
	"protobuf_go_lite.EqualVTMapImplicit",
	"protobuf_go_lite.EqualVTImplicit",
	"protobuf_go_lite.EncodeString",
	"protobuf_go_lite.EncodeBytes",
	"protobuf_go_lite.EncodeZigzag32",
	"protobuf_go_lite.EncodeVarintPacked",
	"protobuf_go_lite.DecodeVarintBool",
	"protobuf_go_lite.DecodeSint32",
	"protobuf_go_lite.DecodeString",
	"protobuf_go_lite.DecodeBytesAppend",
	"protobuf_go_lite.DecodeLengthDelimited",
	"protobuf_go_lite.PackedVarintElementCount",
	"protobuf_go_lite.PackedFixedElementCount",
	"protobuf_go_lite.SkipWithin",
	"protobuf_go_lite.TextStartMessage",
	"protobuf_go_lite.TextWriteFieldPrefix",
	"protobuf_go_lite.TextWriteString",
}

func generateCodegenModeFixture(t *testing.T, opts ...string) codegenModeFixture {
	t.Helper()

	root := repoRoot(t)
	plugin := buildCurrentPlugin(t, root)
	protoPath := writeTempProto(t, codegenModeProto)
	outDir := t.TempDir()

	opt := "features=size+equal+clone+marshal+unmarshal+unmarshal_unsafe+text,paths=source_relative"
	if len(opts) != 0 {
		opt += "," + strings.Join(opts, ",")
	}

	cmd := exec.Command(
		"protoc",
		"-I", filepath.Dir(protoPath),
		"--plugin=protoc-gen-go-lite="+plugin,
		"--go-lite_out="+outDir,
		"--go-lite_opt="+opt,
		protoPath,
	)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("generate codegen mode fixture:\n%s", out)
	}

	content, err := os.ReadFile(filepath.Join(outDir, filepath.Base(strings.TrimSuffix(protoPath, ".proto")+".pb.go")))
	if err != nil {
		t.Fatal(err)
	}
	return codegenModeFixture{
		content: string(content),
		outDir:  outDir,
	}
}

func assertGeneratedCodegenModeFixtureCompiles(t *testing.T, outDir, label string) {
	t.Helper()

	root := repoRoot(t)
	writeFile(t, filepath.Join(outDir, "go.mod"), "module codegenfixture\n\ngo 1.25\n\nrequire github.com/aperturerobotics/protobuf-go-lite v0.0.0\n\nreplace github.com/aperturerobotics/protobuf-go-lite => "+root+"\n")

	cmd := exec.Command("go", "test", "-mod=mod", "./...")
	cmd.Dir = outDir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s should compile:\n%s", label, out)
	}
}

func assertContainsAll(t *testing.T, out, label string, expected []string) {
	t.Helper()

	for _, s := range expected {
		if !strings.Contains(out, s) {
			t.Fatalf("%s missing %s:\n%s", label, s, out)
		}
	}
}

func assertContainsNone(t *testing.T, out, label string, unexpected []string) {
	t.Helper()

	for _, s := range unexpected {
		if strings.Contains(out, s) {
			t.Fatalf("%s should not contain %s:\n%s", label, s, out)
		}
	}
}
