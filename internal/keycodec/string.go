package keycodec

import "reflect"

type StringCodec[K comparable] struct{}

func (StringCodec[K]) Encode(key K) ([]byte, error) {
	return []byte(reflect.ValueOf(key).String()), nil
}

func (StringCodec[K]) Decode(data []byte) (K, error) {
	var key K
	reflect.ValueOf(&key).Elem().SetString(string(data))
	return key, nil
}
