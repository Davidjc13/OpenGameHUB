package protowire

import "errors"

const (
	WireVarint  = 0
	WireFixed64 = 1
	WireBytes   = 2
	WireFixed32 = 5
)

var (
	ErrTruncated = errors.New("protobuf: truncated input")
	ErrInvalid   = errors.New("protobuf: invalid wire format")
)

func ConsumeVarint(b []byte) (v uint64, n int, err error) {
	for i := 0; i < len(b) && i < 10; i++ {
		c := b[i]
		v |= uint64(c&0x7f) << (7 * i)
		if c < 0x80 {
			return v, i + 1, nil
		}
	}
	if len(b) < 10 {
		return 0, 0, ErrTruncated
	}
	return 0, 0, ErrInvalid
}

func ConsumeTag(b []byte) (fieldNum int, wireType int, n int, err error) {
	v, n, err := ConsumeVarint(b)
	if err != nil {
		return 0, 0, 0, err
	}
	fieldNum = int(v >> 3)
	wireType = int(v & 7)
	if fieldNum <= 0 {
		return 0, 0, 0, ErrInvalid
	}
	return fieldNum, wireType, n, nil
}

func ConsumeBytes(b []byte) ([]byte, int, error) {
	length, n, err := ConsumeVarint(b)
	if err != nil {
		return nil, 0, err
	}
	if length > uint64(len(b)-n) {
		return nil, 0, ErrTruncated
	}
	end := n + int(length)
	return b[n:end], end, nil
}

func SkipField(b []byte, wireType int) (int, error) {
	switch wireType {
	case WireVarint:
		_, n, err := ConsumeVarint(b)
		return n, err
	case WireFixed64:
		if len(b) < 8 {
			return 0, ErrTruncated
		}
		return 8, nil
	case WireBytes:
		_, n, err := ConsumeBytes(b)
		return n, err
	case WireFixed32:
		if len(b) < 4 {
			return 0, ErrTruncated
		}
		return 4, nil
	default:
		return 0, ErrInvalid
	}
}

// AppendVarint / AppendTag / AppendBytes are helpers for unit test fixtures.
func AppendVarint(dst []byte, v uint64) []byte {
	for v >= 0x80 {
		dst = append(dst, byte(v)|0x80)
		v >>= 7
	}
	return append(dst, byte(v))
}

func AppendTag(dst []byte, fieldNum, wireType int) []byte {
	return AppendVarint(dst, uint64(fieldNum<<3|wireType))
}

func AppendBytes(dst []byte, fieldNum int, data []byte) []byte {
	dst = AppendTag(dst, fieldNum, WireBytes)
	dst = AppendVarint(dst, uint64(len(data)))
	return append(dst, data...)
}
