package keydir

import (
	"io"
	"sync/atomic"

	"github.com/fcasibu/embedded-kv/internal/utils"
)

type KeyDirEntry struct {
	ID        string
	ValueSize uint32
	ValuePos  atomic.Uint64
	Timestamp uint64
}

// TODO(fcasibu): implement value codec
func (e *KeyDirEntry) ReadValue[V any](f io.ReaderAt) (V, error) {
	var value V
	sz := int(e.ValueSize)
	buf := make([]byte, sz)

	read, err := io.ReaderAt.ReadAt(f, buf, int64(e.ValuePos.Load()))
	if err != nil {
		return value, err
	}

	if read != sz {
		return value, ErrInvalidData
	}

	switch v := any(&value).(type) {
	case *string:
		*v = string(buf)
	default:
		panic(utils.Todo("not yet implemented"))
	}

	return value, nil
}
