package keydir

import (
	"cmp"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"unsafe"

	"github.com/fcasibu/embedded-kv/internal/keycodec"
)

const (
	crcSize       = unsafe.Sizeof(header{}.CRC)
	timestampSize = unsafe.Sizeof(header{}.Timestamp)
	keySize       = unsafe.Sizeof(header{}.KeySize)
	valSize       = unsafe.Sizeof(header{}.ValueSize)
	valuePos      = unsafe.Sizeof(hintHeader{}.ValuePos)

	headerSize     = int(crcSize + timestampSize + keySize + valSize)
	hintHeaderSize = int(timestampSize + keySize + valSize + valuePos)
)

type Entry struct {
	id        string
	valueSize uint32
	valuePos  atomic.Uint64
	timestamp uint64
}

func Recover[K comparable](root *os.Root, keyCodec keycodec.KeyCodec[K]) (map[K]*Entry, error) {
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

	keyDir := make(map[K]*Entry)

	for _, dataFile := range files {
		file, err := root.Open(dataFile.name)
		if err != nil {
			return nil, err
		}

		var records []record[K]
		var readErr error

		if dataFile.hint {
			records, readErr = readEntryHints(file, keyCodec)
		} else {
			records, readErr = readEntry(file, keyCodec)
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

type record[K comparable] struct {
	key   K
	entry *Entry
}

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

func readEntry[K comparable](file *os.File, keyCodec keycodec.KeyCodec[K]) ([]record[K], error) {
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

		key, err := keyCodec.Decode(payloadBuf[:data.KeySize])
		if err != nil {
			return nil, err
		}

		entry := &Entry{id: file.Name(), valueSize: data.ValueSize, timestamp: data.Timestamp}
		entry.valuePos.Store(offset + uint64(headerSize) + uint64(data.KeySize))
		records = append(records, record[K]{key, entry})

		offset += uint64(bufRead) + uint64(payloadRead)
	}
}

func readEntryHints[K comparable](file *os.File, keyCodec keycodec.KeyCodec[K]) ([]record[K], error) {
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

		key, err := keyCodec.Decode(keyBuf)
		if err != nil {
			return nil, err
		}

		entry := &Entry{id: file.Name(), valueSize: data.ValueSize, timestamp: data.Timestamp}
		entry.valuePos.Store(uint64(data.ValuePos))
		records = append(records, record[K]{key, entry})
	}
}
