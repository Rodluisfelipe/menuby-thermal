// Command sign manages the key that authorises updates.
//
//	go run ./tools/sign keygen <private-key-file>   writes a new key and update.pub
//	go run ./tools/sign release <version> <exe>     writes update.json and .sig
//
// "release" reads the private key from UPDATE_PRIVATE_KEY.
package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/Rodluisfelipe/menuby-thermal/internal/update"
)

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func main() {
	log.SetFlags(0)
	a := os.Args[1:]
	enc := base64.StdEncoding
	switch {
	case len(a) == 2 && a[0] == "keygen":
		pub, priv, err := ed25519.GenerateKey(nil)
		check(err)
		f, err := os.OpenFile(a[1], os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) // never overwrite a key
		check(err)
		_, err = f.WriteString(enc.EncodeToString(priv.Seed()))
		check(err)
		check(f.Close())
		check(os.WriteFile("internal/update/update.pub", []byte(enc.EncodeToString(pub)+"\n"), 0o644))
		fmt.Println("Private key saved. Keep it out of the repository.")
	case len(a) == 3 && a[0] == "release":
		_, err := update.Newer(a[1], "0.0.0")
		check(err)
		seed, err := enc.DecodeString(strings.TrimSpace(os.Getenv("UPDATE_PRIVATE_KEY")))
		if err != nil || len(seed) != ed25519.SeedSize {
			log.Fatal("UPDATE_PRIVATE_KEY is missing or invalid")
		}
		priv := ed25519.NewKeyFromSeed(seed)
		pub, err := os.ReadFile("internal/update/update.pub")
		check(err)
		if strings.TrimSpace(string(pub)) != enc.EncodeToString(priv.Public().(ed25519.PublicKey)) {
			log.Fatal("the private key does not match internal/update/update.pub")
		}
		exe, err := os.ReadFile(a[2])
		check(err)
		m, err := json.Marshal(update.Manifest{Version: a[1], SHA256: fmt.Sprintf("%x", sha256.Sum256(exe))})
		check(err)
		out := filepath.Join(filepath.Dir(a[2]), "update.json")
		check(os.WriteFile(out, m, 0o644))
		check(os.WriteFile(out+".sig", []byte(enc.EncodeToString(ed25519.Sign(priv, m))), 0o644))
	default:
		log.Fatal("usage: sign keygen <file> | sign release <version> <exe>")
	}
}
