package arrow

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"testing"
)

// frame wraps one block into a frame of LZ4. stored sets the flag of a block
// that is not compressed.
func frame(block []byte, stored bool) []byte {
	out := binary.LittleEndian.AppendUint32(nil, lz4Magic)
	out = append(out, 0x60, 0x40, 0x82)
	n := uint32(len(block))
	if stored {
		n |= 0x80000000
	}
	out = binary.LittleEndian.AppendUint32(out, n)
	out = append(out, block...)
	return binary.LittleEndian.AppendUint32(out, 0)
}

func TestLZ4Server(t *testing.T) {
	t.Parallel()
	// The validity buffer of 5000 values, as Databend 1.2.976 sent it: a
	// literal byte, a match of 618 bytes with an offset of 1, and six literals.
	src, err := hex.DecodeString("04224d186040820e0000001fff0100ffff5960ffffffffffff0000000000")
	if err != nil {
		t.Fatal(err)
	}
	got, err := lz4Inflate(src, 625)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, bytes.Repeat([]byte{0xFF}, 625)) {
		t.Errorf("the frame decoded to the wrong bytes")
	}
}

func TestLZ4(t *testing.T) {
	t.Parallel()
	long := bytes.Repeat([]byte("0123456789"), 100)
	for name, tt := range map[string]struct {
		frame []byte
		size  int64
		want  []byte
	}{
		"a match that overlaps": {frame([]byte{0x22, 'a', 'b', 2, 0, 0x10, 'z'}, false), 9, []byte("abababab" + "z")},
		"literals only":         {lz4Literals(long), int64(len(long)), long},
		"a stored block":        {frame([]byte("hello"), true), 5, []byte("hello")},
		"no data":               {frame(nil, false), 0, []byte{}},
	} {
		got, err := lz4Inflate(tt.frame, tt.size)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if !bytes.Equal(got, tt.want) {
			t.Errorf("%s: got %q, want %q", name, got, tt.want)
		}
	}
}

func TestLZ4Bad(t *testing.T) {
	t.Parallel()
	ok := frame([]byte{0x22, 'a', 'b', 2, 0, 0x10, 'z'}, false)
	withBadMagic := bytes.Clone(ok)
	withBadMagic[0] = 0
	withDict := bytes.Clone(ok)
	withDict[4] |= 1
	for name, tt := range map[string]struct {
		frame []byte
		size  int64
		want  error
	}{
		"no frame":             {nil, 0, ErrInvalid},
		"a wrong magic":        {withBadMagic, 9, ErrInvalid},
		"a dictionary":         {withDict, 9, ErrUnsupported},
		"a size that is false": {ok, 1 << 40, ErrInvalid},
		"a negative size":      {ok, -2, ErrInvalid},
		"a short result":       {ok, 10, ErrInvalid},
		"a long result":        {ok, 8, ErrInvalid},
		"an offset of zero":    {frame([]byte{0x22, 'a', 'b', 0, 0, 0x10, 'z'}, false), 9, ErrInvalid},
		"an offset too far":    {frame([]byte{0x22, 'a', 'b', 9, 0, 0x10, 'z'}, false), 9, ErrInvalid},
		"a cut offset":         {frame([]byte{0x22, 'a', 'b', 2}, false), 9, ErrInvalid},
		"cut literals":         {frame([]byte{0x50, 'a'}, false), 5, ErrInvalid},
		"a cut length":         {frame([]byte{0xF0}, false), 15, ErrInvalid},
		"a cut frame":          {ok[:len(ok)-4], 9, ErrInvalid},
		"a block too large":    {append(append(binary.LittleEndian.AppendUint32(nil, lz4Magic), 0x60, 0x40, 0x82), 0xFF, 0xFF, 0xFF, 0x7F), 9, ErrInvalid},
		"a small block size":   {append(binary.LittleEndian.AppendUint32(nil, lz4Magic), 0x60, 0x10, 0x82, 0, 0, 0, 0), 0, ErrInvalid},
	} {
		if _, err := lz4Inflate(tt.frame, tt.size); !errors.Is(err, tt.want) {
			t.Errorf("%s: got %v, want %v", name, err, tt.want)
		}
	}
}

func FuzzLZ4(f *testing.F) {
	f.Add(frame([]byte{0x22, 'a', 'b', 2, 0, 0x10, 'z'}, false), int64(9))
	f.Add(lz4Literals([]byte("hello world, hello world")), int64(24))
	f.Fuzz(func(t *testing.T, data []byte, size int64) {
		out, err := lz4Inflate(data, size)
		if err == nil && int64(len(out)) != size {
			t.Fatalf("decoded %d bytes where %d were named", len(out), size)
		}
	})
}
