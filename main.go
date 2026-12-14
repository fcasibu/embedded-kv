package main

import (
	"fmt"
	"log"
	"os"
	"sync"

	"github.com/fcasibu/embedded-kv/internal/keycodec"
	"github.com/fcasibu/embedded-kv/internal/keydir"
)

type BitCaskHandle[K comparable, V any] struct {
	mu       sync.RWMutex
	root     *os.Root
	keyDir   map[K]*keydir.Entry
	keyCodec keycodec.KeyCodec[K]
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

	keyCodec, err := keycodec.Codec[K]()
	if err != nil {
		return nil, err
	}

	keyDir, err := keydir.Recover(root, keyCodec)
	if err != nil {
		return nil, err
	}

	initialized = true

	return &BitCaskHandle[K, V]{
		root:     root,
		keyDir:   keyDir,
		keyCodec: keyCodec,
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

type ID string

func main() {
	bitcask, err := Open[ID, string]("store", DefaultOptions())
	if err != nil {
		log.Fatal(err)
	}

	for k, v := range bitcask.keyDir {
		fmt.Printf("%+v: %+v\n", k, v)
	}
}
