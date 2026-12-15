package keydir

import (
	"io"

	"github.com/fcasibu/embedded-kv/internal/codec"
)

type KeyDirEntry struct {
	ID        string
	ValueSize uint32
	ValuePos  int64
	Timestamp uint64
}

func (e *KeyDirEntry) ReadValue[V any](f io.ReaderAt, codec codec.Codec[V]) (V, error) {
	var value V
	sz := int(e.ValueSize)
	buf := make([]byte, sz)

	read, err := io.ReaderAt.ReadAt(f, buf, e.ValuePos)
	if err != nil {
		return value, err
	}

	if read != sz {
		return value, ErrInvalidData
	}

	v, err := codec.Decode(buf)
	if err != nil {
		return v, err
	}

	return v, nil
}
