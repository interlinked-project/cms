package soroban

import (
	"testing"

	"github.com/stellar/go/strkey"
	"github.com/stellar/go/xdr"

	"github.com/interlinked-project/cms/modules/service/cms"
)

func TestDocumentAsTheContractTakesIt(t *testing.T) {
	v, err := document(cms.Document{Key: "a", Version: 1})
	if err != nil {
		t.Fatal(err)
	}
	var r reader
	f := r.fields(v)
	if r.text(f["key"]) != "a" || r.fingerprint(f["free"]) != "" ||
		r.err != nil {
		t.Fatal(r.err)
	}
	// the contract takes a structure's fields only in alphabetical order
	last := ""
	for _, e := range **v.Map {
		name := string(*e.Key.Sym)
		if name < last {
			t.Fatal(name, "comes after", last)
		}
		last = name
	}
	if _, err := document(cms.Document{Free: "ab"}); err == nil {
		t.Fatal("a short fingerprint passed")
	}
}

func TestOnlyATextEntryIsRead(t *testing.T) {
	entry := func(kind string) xdr.ScVal {
		return vector(symbol(kind), structure(field{"value", text("x")}))
	}
	if got, err := textEntry(entry("Text")); got != "x" || err != nil {
		t.Fatal(got, err)
	}
	if _, err := textEntry(entry("Binary")); err == nil {
		t.Fatal("a binary entry passed")
	}
}

func TestTheOperatorAuthorityMayBeNone(t *testing.T) {
	void := xdr.ScVal{Type: xdr.ScValTypeScvVoid}
	if got, err := optionalAddress(void); got != "" || err != nil {
		t.Fatal("none read as", got, err)
	}
	clan := strkey.MustEncode(strkey.VersionByteContract, make([]byte, 32))
	a, err := anyAddress(clan)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := optionalAddress(addressValue(a)); got != clan || err != nil {
		t.Fatal(got, err)
	}
}
