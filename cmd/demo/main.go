package main

import (
	"fmt"
	"log"

	"github.com/fcasibu/embedded-kv"
)

type ID string

func main() {
	db, err := embeddedkv.Open[ID, string]("store", embeddedkv.DefaultOptions())
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	db.Debug()

	if v, exists := db.Get("foo"); exists {
		fmt.Printf("%+v\n", v)
	}
}
