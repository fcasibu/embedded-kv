package main

import (
	"cmp"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"log"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"unsafe"
)

const (
	crcSize       = unsafe.Sizeof(header{}.CRC)
	timestampSize = unsafe.Sizeof(header{}.Timestamp)
	keySize       = unsafe.Sizeof(header{}.KeySize)
	valSize       = unsafe.Sizeof(header{}.ValueSize)

	headerSize     = int(crcSize + timestampSize + keySize + valSize)
	hintHeaderSize = int(timestampSize + keySize + valSize + unsafe.Sizeof(hintHeader{}.ValuePos))
)

type hintHeader struct {
	Timestamp uint64
	KeySize   uint32
	ValueSize uint32
	ValuePos  uint64
}

type header struct {
	CRC       uint32
	Timestamp uint64
	KeySize   uint32
	ValueSize uint32
}

type keyDirEntry struct {
	id        string
	valueSize uint32
	valuePos  atomic.Uint64
	timestamp uint64
}

// TODO(fcasibu): named string types for K does not work atm
// e.g. type ID string
type BitCaskHandle[K comparable, V any] struct {
	mu     sync.RWMutex
	root   *os.Root
	keyDir map[K]*keyDirEntry
}

type BitCaskOpts struct {
	// a process is making use of both a writer and a reader
	readWrite bool
	// synchronizes into disk on every Put
	syncOnPut bool
}

func Open[K comparable, V any](dirname string, opts BitCaskOpts) (*BitCaskHandle[K, V], error) {
	// TODO: Multi-process
	if err := os.MkdirAll(dirname, 0755); err != nil {
		return nil, err
	}

	root, err := os.OpenRoot(dirname)
	if err != nil {
		return nil, err
	}

	initialized := false
	defer func() {
		if !initialized {
			root.Close()
		}
	}()

	keyDir, err := recoverKeyDir[K](root)
	if err != nil {
		return nil, err
	}

	initialized = true

	return &BitCaskHandle[K, V]{
		root:   root,
		keyDir: keyDir,
	}, nil
}

func DefaultOptions() BitCaskOpts {
	return BitCaskOpts{
		readWrite: true,
		syncOnPut: false,
	}
}

func (b *BitCaskHandle[K, V]) Get(key K) (V, bool) {
	panic("not implemented")
}
func (b *BitCaskHandle[K, V]) Put(key K, value V) error {
	panic("not implemented")
}
func (b *BitCaskHandle[K, V]) Delete(key K) error {
	panic("not implemented")
}
func (b *BitCaskHandle[K, V]) ListKeys() ([]K, error) {
	panic("not implemented")
}
func (b *BitCaskHandle[K, V]) Fold[A any](func(acc *A, key K, value V) *A) A {
	panic("not implemented")
}
func (b *BitCaskHandle[K, V]) Merge(dirname string) error {
	panic("not implemented")
}
func (b *BitCaskHandle[K, V]) Sync() bool {
	panic("not implemented")
}
func (b *BitCaskHandle[K, V]) Close() bool {
	panic("not implemented")
}

func main() {
	bitcask, err := Open[string, string]("store", DefaultOptions())
	if err != nil {
		log.Fatal(err)
	}

	for k, v := range bitcask.keyDir {
		fmt.Printf("%+v: %+v\n", k, v)
	}

}

type record[K comparable] struct {
	key   K
	entry *keyDirEntry
}

func readEntry[K comparable](file *os.File) ([]record[K], error) {
	buf := make([]byte, headerSize)
	errInvalidData := fmt.Errorf("%s contains invalid data", file.Name())

	var records []record[K]
	var offset uint64

	for {
		bufRead, err := io.ReadFull(file, buf)
		if err != nil {
			if errors.Is(err, io.EOF) {
				return records, nil
			}
			return nil, err
		}

		var data header
		bufConsumed, err := binary.Decode(buf, binary.BigEndian, &data)
		if err != nil {
			return nil, err
		}

		if bufConsumed != headerSize {
			return nil, errInvalidData
		}

		payloadSize := int64(data.KeySize) + int64(data.ValueSize)
		payloadBuf := make([]byte, payloadSize)

		payloadRead, err := io.ReadFull(file, payloadBuf)
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil, errInvalidData
			}
			return nil, err
		}

		checksum := crc32.NewIEEE()
		checksum.Write(buf[crcSize:])
		checksum.Write(payloadBuf)

		if data.CRC != checksum.Sum32() {
			return nil, errInvalidData
		}

		var key K
		switch k := any(&key).(type) {
		case *string:
			*k = string(payloadBuf[:data.KeySize])
		default:
			keyConsumed, err := binary.Decode(payloadBuf[:data.KeySize], binary.BigEndian, k)
			if err != nil {
				return nil, err
			}
			if keyConsumed != int(data.KeySize) {
				return nil, errInvalidData
			}
		}

		entry := &keyDirEntry{id: file.Name(), valueSize: data.ValueSize, timestamp: data.Timestamp}
		entry.valuePos.Store(offset + uint64(headerSize) + uint64(data.KeySize))
		records = append(records, record[K]{key, entry})

		offset += uint64(bufRead) + uint64(payloadRead)
	}
}

func readEntryHints[K comparable](file *os.File) ([]record[K], error) {
	buf := make([]byte, hintHeaderSize)
	errInvalidData := fmt.Errorf("%s contains invalid data", file.Name())

	var records []record[K]

	for {
		bufRead, err := io.ReadFull(file, buf)
		if err != nil {
			if errors.Is(err, io.EOF) {
				return records, nil
			}
			return nil, err
		}

		if bufRead != hintHeaderSize {
			return nil, errInvalidData
		}

		var data hintHeader
		bufConsumed, err := binary.Decode(buf, binary.BigEndian, &data)
		if err != nil {
			return nil, err
		}

		if bufConsumed != hintHeaderSize {
			return nil, errInvalidData
		}

		keyBuf := make([]byte, int(data.KeySize))
		keyRead, err := io.ReadFull(file, keyBuf)

		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil, errInvalidData
			}
			return nil, err
		}

		if keyRead != int(data.KeySize) {
			return nil, errInvalidData
		}

		var key K

		switch k := any(&key).(type) {
		case *string:
			*k = string(keyBuf)
		default:
			keyConsumed, err := binary.Decode(keyBuf, binary.BigEndian, k)
			if err != nil {
				return nil, err
			}
			if keyConsumed != int(data.KeySize) {
				return nil, errInvalidData
			}
		}

		entry := &keyDirEntry{id: file.Name(), valueSize: data.ValueSize, timestamp: data.Timestamp}
		entry.valuePos.Store(uint64(data.ValuePos))
		records = append(records, record[K]{key, entry})
	}
}

func recoverKeyDir[K comparable](root *os.Root) (map[K]*keyDirEntry, error) {
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return nil, err
	}

	type dataFile struct {
		id   string
		name string
		hint bool
	}

	var files []dataFile

	for i := 0; i < len(entries); i++ {
		entry := entries[i]
		origEntryName := entry.Name()
		if !entry.Type().IsRegular() {
			continue
		}

		before, found := strings.CutSuffix(entry.Name(), ".bitcask.data")
		if !found {
			continue
		}

		hint := false
		if i+1 < len(entries) {
			hintEntry := entries[i+1]
			beforeHint, foundHint := strings.CutSuffix(hintEntry.Name(), ".bitcask.hint")
			if foundHint && beforeHint == before {
				entry = hintEntry
				i++
				hint = true
			}
		}

		if _, err := strconv.ParseUint(before, 10, 64); err != nil {
			return nil, fmt.Errorf(
				"invalid data filename %q: %w",
				entry.Name(), err,
			)
		}

		files = append(files, dataFile{
			id:   origEntryName,
			name: entry.Name(),
			hint: hint,
		})
	}

	slices.SortFunc(files, func(a, b dataFile) int {
		return cmp.Compare(a.id, b.id)
	})

	keyDir := make(map[K]*keyDirEntry)

	for _, dataFile := range files {
		file, err := root.Open(dataFile.name)
		if err != nil {
			return nil, err
		}

		var records []record[K]
		var readErr error

		if dataFile.hint {
			records, readErr = readEntryHints[K](file)
		} else {
			records, readErr = readEntry[K](file)
		}

		closeErr := file.Close()

		if err := errors.Join(readErr, closeErr); err != nil {
			return nil, err
		}

		for _, record := range records {
			record.entry.id = dataFile.id
			keyDir[record.key] = record.entry
		}
	}

	return keyDir, nil
}
