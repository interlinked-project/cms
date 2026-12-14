package soroban

import (
	"testing"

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
