package main

import (
	"log"

	"github.com/fcasibu/embedded-kv"
)

type ID string

func main() {
	db, err := embeddedkv.Open[ID, string]("store", embeddedkv.DefaultOptions())
	if err != nil {
		log.Fatal(err)
	}

	db.Debug()
}
