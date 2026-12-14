// Command cms publishes a document and reads it back.
//
//	cms address
//	cms publish <key> <type> <title> [-free file] [-sealed file]
//	cms read <key> [-sealed]
//	cms list
//
// Settings come from the environment: CMS_CONTRACT, CMS_RPC, CMS_PASSPHRASE,
// STORE_URLS (comma-separated), CMS_SEED (64 hex characters, to write or to
// open sealed files) and CMS_COLLECTION.
package main

import (
	"context"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	store "github.com/interlinked-project/storage/modules/client/storage"
	storage "github.com/interlinked-project/storage/modules/service/storage"

	client "github.com/interlinked-project/cms/modules/client/cms"
	"github.com/interlinked-project/cms/modules/service/cms"
	"github.com/interlinked-project/cms/modules/service/cms/soroban"
)

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func env(name, otherwise string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return otherwise
}

// writer is the key storage copies must list to take this seed's files.
var writer string

// open reads the settings. The seed is needed only to write or to unseal.
func open() (client.Publisher, error) {
	var p client.Publisher
	chain := &soroban.Client{
		RPC: env("CMS_RPC", "https://soroban-testnet.stellar.org"),
		Passphrase: env(
			"CMS_PASSPHRASE", "Test SDF Network ; September 2015",
		),
		Contract: os.Getenv("CMS_CONTRACT"),
	}
	p.Ledger = chain
	urls := strings.FieldsFunc(os.Getenv("STORE_URLS"), func(r rune) bool {
		return r == ','
	})
	files := store.Replicas{URLs: urls}
	if text := os.Getenv("CMS_SEED"); text != "" {
		seed, err := hex.DecodeString(text)
		if err != nil || len(seed) != cms.SeedSize {
			return p, errors.New("CMS_SEED is 64 hex characters")
		}
		who, err := cms.NewIdentity(seed)
		if err != nil {
			return p, err
		}
		key, err := storage.NewKey(seed)
		if err != nil {
			return p, err
		}
		files.Who, writer = key, key.Signer()
		p.Who = who
		p.Keys = cms.DeriveKeys(seed, env("CMS_COLLECTION", "default"), 1)
	}
	p.Storage = files
	return p, nil
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("use: cms address | publish | read | list")
	}
	p, err := open()
	if err != nil {
		return err
	}
	switch args[0] {
	case "address":
		if p.Who == nil {
			return errors.New("set CMS_SEED")
		}
		a, err := soroban.Address(p.Who.Signer())
		if err != nil {
			return err
		}
		fmt.Println("stellar account:", a)
		fmt.Println("storage writer: ", writer)
		return nil
	case "list":
		keys, err := p.Ledger.Documents(ctx)
		for _, k := range keys {
			fmt.Println(k)
		}
		return err
	case "publish":
		return publish(ctx, p, args[1:])
	case "read":
		return read(ctx, p, args[1:])
	}
	return fmt.Errorf("no command %q", args[0])
}

func publish(ctx context.Context, p client.Publisher, args []string) error {
	if len(args) < 3 || p.Who == nil {
		return errors.New("publish <key> <type> <title>, with CMS_SEED set")
	}
	flags := flag.NewFlagSet("publish", flag.ContinueOnError)
	free := flags.String("free", "", "the file anyone may read")
	sealed := flags.String("sealed", "", "the file to encrypt")
	if err := flags.Parse(args[3:]); err != nil {
		return err
	}
	c := client.Content{Type: args[1], Title: args[2]}
	var err error
	if *free != "" {
		if c.Free, err = os.ReadFile(*free); err != nil {
			return err
		}
	}
	if *sealed != "" {
		if c.Sealed, err = os.ReadFile(*sealed); err != nil {
			return err
		}
	}
	d, err := p.Publish(ctx, args[0], c)
	if err != nil {
		return err
	}
	fmt.Printf("%s version %d\n", d.Key, d.Version)
	return nil
}

func read(ctx context.Context, p client.Publisher, args []string) error {
	if len(args) == 0 {
		return errors.New("read <key> [-sealed]")
	}
	var data []byte
	var err error
	if len(args) > 1 && args[1] == "-sealed" {
		data, err = p.Sealed(ctx, args[0], p.Keys)
	} else {
		_, data, err = p.Free(ctx, args[0])
	}
	if err != nil {
		return err
	}
	_, err = os.Stdout.Write(data)
	return err
}
