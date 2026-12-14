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

var (
	ErrInvalidData = errors.New("invalid data")
)

type Recovered[K comparable] struct {
	ActiveFile *os.File
	KeyDir     map[K]*KeyDirEntry
	DataFiles  map[string]*os.File
}

type dataFile struct {
	id       uint64
	name     string
	hintName string
}

func Recover[K comparable](root *os.Root, keyCodec keycodec.KeyCodec[K]) (recovered Recovered[K], err error) {
	recovered = Recovered[K]{
		DataFiles: make(map[string]*os.File),
		KeyDir:    make(map[K]*KeyDirEntry),
	}

	defer func() {
		if err != nil {
			for _, file := range recovered.DataFiles {
				err = errors.Join(err, file.Close())
			}

			recovered = Recovered[K]{}
		}
	}()

	files, err := discoverDataFiles(root)
	if err != nil {
		return recovered, err
	}

	for i, df := range files {
		active := i == len(files)-1

		flags := os.O_RDONLY
		if active {
			flags = os.O_RDWR | os.O_APPEND
		}

		file, err := root.OpenFile(df.name, flags, 0)
		if err != nil {
			return recovered, err
		}

		recovered.DataFiles[df.name] = file

		if active {
			recovered.ActiveFile = file
		}

		records, err := recoverRecords(root, file, df, active, keyCodec)
		if err != nil {
			return recovered, err
		}

		for _, record := range records {
			record.entry.ID = df.name
			recovered.KeyDir[record.key] = record.entry
		}
	}

	return recovered, nil
}

func recoverRecords[K comparable](
	root *os.Root,
	file *os.File,
	df dataFile,
	active bool,
	codec keycodec.KeyCodec[K],
) ([]record[K], error) {
	if active || df.hintName == "" {
		return readEntry(file, codec)
	}

	hint, err := root.Open(df.hintName)
	if err != nil {
		return nil, err
	}

	records, readErr := readEntryHints(hint, codec)
	closeErr := hint.Close()

	return records, errors.Join(readErr, closeErr)
}

func discoverDataFiles(root *os.Root) ([]dataFile, error) {
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return nil, err
	}

	hints := make(map[string]string)
	var files []dataFile

	for _, entry := range entries {
		if !entry.Type().IsRegular() {
			continue
		}

		name := entry.Name()

		if before, found := strings.CutSuffix(name, ".bitcask.hint"); found {
			hints[before] = name
			continue
		}

		before, found := strings.CutSuffix(name, ".bitcask.data")
		if !found {
			continue
		}

		id, err := strconv.ParseUint(before, 10, 64)
		if err != nil {
			return nil, fmt.Errorf(
				"invalid data filename %q: %w", name, err,
			)
		}

		files = append(files, dataFile{
			id:   id,
			name: name,
		})
	}

	for i := range files {
		stem := strings.TrimSuffix(files[i].name, ".bitcask.data")
		files[i].hintName = hints[stem]
	}

	slices.SortFunc(files, func(a, b dataFile) int {
		return cmp.Compare(a.id, b.id)
	})

	return files, nil
}

type record[K comparable] struct {
	key   K
	entry *KeyDirEntry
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
			return nil, ErrInvalidData
		}

		payloadSize := int64(data.KeySize) + int64(data.ValueSize)
		payloadBuf := make([]byte, payloadSize)

		payloadRead, err := io.ReadFull(file, payloadBuf)
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil, ErrInvalidData
			}
			return nil, err
		}

		checksum := crc32.NewIEEE()
		checksum.Write(buf[crcSize:])
		checksum.Write(payloadBuf)

		if data.CRC != checksum.Sum32() {
			return nil, ErrInvalidData
		}

		key, err := keyCodec.Decode(payloadBuf[:data.KeySize])
		if err != nil {
			return nil, err
		}

		entry := &KeyDirEntry{ID: file.Name(), ValueSize: data.ValueSize, Timestamp: data.Timestamp}
		entry.ValuePos.Store(offset + uint64(headerSize) + uint64(data.KeySize))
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

		entry := &KeyDirEntry{ID: file.Name(), ValueSize: data.ValueSize, Timestamp: data.Timestamp}
		entry.ValuePos.Store(uint64(data.ValuePos))
		records = append(records, record[K]{key, entry})
	}
}
