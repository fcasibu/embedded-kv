package embeddedkv

import (
	"errors"
	"fmt"
	"os"
	"sync"

	"github.com/fcasibu/embedded-kv/internal/codec"
	"github.com/fcasibu/embedded-kv/internal/keydir"
	"github.com/fcasibu/embedded-kv/internal/utils"
)

// TODO(fcasibu): reintroduce mutex later
type BitCaskHandle[K comparable, V any] struct {
	root       *os.Root
	keyDir     map[K]*keydir.KeyDirEntry
	keyCodec   codec.Codec[K]
	valueCodec codec.Codec[V]
	dataFiles  map[string]*os.File
	activeFile *os.File
	once       sync.Once
	closeErr   error
}

type BitCaskOpts struct {
	// a process is making use of both a writer and a reader
	readWrite bool
	// synchronizes into disk on every Put
	syncOnPut bool
}

func Open[K comparable, V any](dirname string, opts BitCaskOpts) (*BitCaskHandle[K, V], error) {
	// TODO: Multi-process
	if err := os.MkdirAll(dirname, 0o755); err != nil {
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

	keyCodec, err := codec.New[K]()
	if err != nil {
		return nil, err
	}

	recovered, err := keydir.Recover(root, keyCodec)
	if err != nil {
		return nil, err
	}

	initialized = true

	return &BitCaskHandle[K, V]{
		root:       root,
		keyDir:     recovered.KeyDir,
		keyCodec:   keyCodec,
		activeFile: recovered.ActiveFile,
		dataFiles:  recovered.DataFiles,
	}, nil
}

func DefaultOptions() BitCaskOpts {
	return BitCaskOpts{
		readWrite: true,
		syncOnPut: false,
	}
}

func (b *BitCaskHandle[K, V]) Debug() {
	for k, v := range b.keyDir {
		fmt.Printf("%+v: %+v\n", k, v)
	}
}

// TODO(fcasibu): maybe just return error?
func (b *BitCaskHandle[K, V]) Get(key K) (V, bool) {
	var zero V

	entry, exists := b.keyDir[key]
	if !exists {
		return zero, false
	}

	file, exists := b.dataFiles[entry.ID]
	if !exists {
		return zero, false
	}

	value, err := entry.ReadValue(file, b.valueCodec)
	if err != nil {
		return zero, false
	}

	return value, true
}

func (b *BitCaskHandle[K, V]) Put(key K, value V) error {
	panic(utils.Todo("not yet implemented"))
}

func (b *BitCaskHandle[K, V]) Delete(key K) error {
	panic(utils.Todo("not yet implemented"))
}

func (b *BitCaskHandle[K, V]) ListKeys() ([]K, error) {
	panic(utils.Todo("not yet implemented"))
}

func (b *BitCaskHandle[K, V]) Fold[A any](func(acc *A, key K, value V) *A) A {
	panic(utils.Todo("not yet implemented"))
}

func (b *BitCaskHandle[K, V]) Merge(dirname string) error {
	panic(utils.Todo("not yet implemented"))
}

func (b *BitCaskHandle[K, V]) Sync() bool {
	panic(utils.Todo("not yet implemented"))
}

func (b *BitCaskHandle[K, V]) Close() error {
	b.once.Do(func() {
		for _, file := range b.dataFiles {
			b.closeErr = errors.Join(
				b.closeErr,
				file.Close(),
			)
		}

		b.closeErr = errors.Join(
			b.closeErr,
			b.root.Close(),
		)

		b.keyDir = nil
		b.dataFiles = nil
	})

	return b.closeErr
}
