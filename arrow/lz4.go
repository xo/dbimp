package arrow

import (
	"encoding/binary"
	"fmt"
)

// The code in this file reads the frame format of LZ4, which Databend uses for
// the buffers of a record batch (measured, docs/DATABEND.md). It checks no
// checksum: the stream comes over HTTP, which carries its own.

// lz4Magic starts every LZ4 frame.
const lz4Magic = 0x184D2204

// lz4Inflate decodes the LZ4 frame in src, which holds size bytes when it is
// decoded. It returns an error that wraps ErrInvalid for a frame that is not
// valid or does not decode to size bytes.
func lz4Inflate(src []byte, size int64) ([]byte, error) {
	// A byte of a block of LZ4 can stand for at most 255 bytes, so a size
	// beyond that is false, and the package never reserves memory for it.
	if size < 0 || size > int64(len(src))*255+64 {
		return nil, fmt.Errorf("decoding LZ4: %d bytes from a frame of %d bytes: %w", size, len(src), ErrInvalid)
	}
	if len(src) < 7 || binary.LittleEndian.Uint32(src) != lz4Magic {
		return nil, fmt.Errorf("decoding LZ4: no frame: %w", ErrInvalid)
	}
	flg, bd := src[4], src[5]
	if flg>>6 != 1 || flg&0x02 != 0 || bd&0x8F != 0 {
		return nil, fmt.Errorf("decoding LZ4: a frame header that is not valid: %w", ErrInvalid)
	}
	if flg&0x01 != 0 {
		return nil, fmt.Errorf("decoding LZ4: a frame with a dictionary: %w", ErrUnsupported)
	}
	pos := 6
	if flg&0x08 != 0 {
		pos += 8
	}
	pos++ // the checksum of the header
	blockSum := 0
	if flg&0x10 != 0 {
		blockSum = 4
	}
	maxBlock := 1 << (8 + 2*uint(bd>>4&7))
	if bd>>4&7 < 4 {
		return nil, fmt.Errorf("decoding LZ4: a block size code %d: %w", bd>>4&7, ErrInvalid)
	}
	dst := make([]byte, 0, size)
	for {
		if pos+4 > len(src) {
			return nil, fmt.Errorf("decoding LZ4: the frame is cut short: %w", ErrInvalid)
		}
		// The size stays a uint32 until the flag is cleared, because the
		// flag does not fit in an int of 32 bits.
		head := binary.LittleEndian.Uint32(src[pos:])
		pos += 4
		if head == 0 {
			break
		}
		stored := head&0x80000000 != 0
		n := int(head &^ 0x80000000)
		if n > maxBlock || pos+n+blockSum > len(src) {
			return nil, fmt.Errorf("decoding LZ4: a block of %d bytes: %w", n, ErrInvalid)
		}
		block := src[pos : pos+n]
		pos += n + blockSum
		if stored {
			dst = append(dst, block...)
		} else {
			var err error
			if dst, err = lz4Block(dst, block, int(size)); err != nil {
				return nil, err
			}
		}
		if int64(len(dst)) > size {
			return nil, fmt.Errorf("decoding LZ4: more than the %d bytes that the frame names: %w", size, ErrInvalid)
		}
	}
	if int64(len(dst)) != size {
		return nil, fmt.Errorf("decoding LZ4: %d bytes where the frame names %d: %w", len(dst), size, ErrInvalid)
	}
	return dst, nil
}

// lz4Block appends the decoded sequences of one block to dst, which can hold
// earlier blocks that a match refers to. limit is the most bytes that dst can
// hold, which stops a block that expands without end.
func lz4Block(dst, src []byte, limit int) ([]byte, error) {
	bad := func(what string) ([]byte, error) {
		return nil, fmt.Errorf("decoding LZ4: %s: %w", what, ErrInvalid)
	}
	var i int
	for i < len(src) {
		token := src[i]
		i++
		lit := int(token >> 4)
		if lit == 15 {
			for {
				if i >= len(src) {
					return bad("a literal length that is cut short")
				}
				b := src[i]
				i++
				lit += int(b)
				if lit > limit {
					return bad("a literal length that is too long")
				}
				if b != 255 {
					break
				}
			}
		}
		if lit > len(src)-i || len(dst)+lit > limit {
			return bad("literals beyond the block")
		}
		dst = append(dst, src[i:i+lit]...)
		i += lit
		if i == len(src) {
			// The last sequence holds literals only.
			return dst, nil
		}
		if i+2 > len(src) {
			return bad("an offset that is cut short")
		}
		off := int(binary.LittleEndian.Uint16(src[i:]))
		i += 2
		if off == 0 || off > len(dst) {
			return bad("an offset outside the data")
		}
		match := int(token&15) + 4
		if token&15 == 15 {
			for {
				if i >= len(src) {
					return bad("a match length that is cut short")
				}
				b := src[i]
				i++
				match += int(b)
				if match > limit {
					return bad("a match length that is too long")
				}
				if b != 255 {
					break
				}
			}
		}
		if len(dst)+match > limit {
			return bad("a match beyond the size of the frame")
		}
		from := len(dst) - off
		for range match {
			dst = append(dst, dst[from])
			from++
		}
	}
	return dst, nil
}
