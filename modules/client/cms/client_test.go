package cms

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/interlinked-project/cms/modules/service/cms"
)

// memory stands for the ledger and the storage.
type memory struct {
	docs  map[string]cms.Document
	ops   []cms.Appointment
	blobs map[string][]byte
}

func (m *memory) Document(
	_ context.Context, key string,
) (cms.Document, bool, error) {
	d, ok := m.docs[key]
	return d, ok, nil
}

func (m *memory) Documents(context.Context) ([]string, error) {
	return nil, nil
}

func (m *memory) PutDocument(
	_ context.Context, _ cms.Signer, d cms.Document,
) error {
	m.docs[d.Key] = d
	return nil
}

func (m *memory) DeleteDocument(
	_ context.Context, _ cms.Signer, key string,
) error {
	delete(m.docs, key)
	return nil
}

func (m *memory) Operators(context.Context) ([]cms.Appointment, error) {
	return m.ops, nil
}

func (m *memory) Appoint(
	_ context.Context, _ cms.Signer, a cms.Appointment,
) error {
	m.ops = append(m.ops, a)
	return nil
}

func (m *memory) RemoveOperator(
	_ context.Context, _ cms.Signer, address string,
) error {
	m.ops = slices.DeleteFunc(m.ops, func(a cms.Appointment) bool {
		return a.Operator == address
	})
	return nil
}

func (m *memory) Config(context.Context, string) (string, bool, error) {
	return "", false, nil
}

func (m *memory) SetConfig(
	context.Context, cms.Signer, string, string, string,
) error {
	return nil
}

func (m *memory) Admin(context.Context) (string, error) { return "", nil }

func (m *memory) SetAdmin(context.Context, cms.Signer, string) error {
	return nil
}

func (m *memory) OperatorAuthority(context.Context) (string, error) {
	return "", nil
}

func (m *memory) SetOperatorAuthority(
	context.Context, cms.Signer, string,
) error {
	return nil
}

func (m *memory) TakeBackOperatorAuthority(
	context.Context, cms.Signer,
) error {
	return nil
}

func (m *memory) PutBlob(_ context.Context, data []byte) (string, error) {
	name := string(rune('a' + len(m.blobs)))
	m.blobs[name] = data
	return name, nil
}

func (m *memory) Blob(_ context.Context, name string) ([]byte, error) {
	return m.blobs[name], nil
}

func TestPublishAndRead(t *testing.T) {
	ctx := t.Context()
	m := &memory{docs: map[string]cms.Document{}, blobs: map[string][]byte{}}
	seed := make([]byte, cms.SeedSize)
	owner := Publisher{
		Reader: Reader{Ledger: m, Storage: m},
		Keys:   cms.DeriveKeys(seed, "site", 2),
	}
	d, err := owner.Publish(ctx, "page/one", Content{
		Free: []byte("open"), Sealed: []byte("paid"),
	})
	if err != nil || d.Version != 1 || d.KeyNumber != 2 {
		t.Fatal(d, err)
	}
	if string(m.blobs[d.Sealed]) == "paid" {
		t.Fatal("the sealed file is readable")
	}
	if _, free, err := owner.Free(ctx, "page/one"); string(free) != "open" {
		t.Fatal(string(free), err)
	}

	seed[0] = 1
	operator, err := cms.NewIdentity(seed)
	if err != nil {
		t.Fatal(err)
	}
	if err := owner.Appoint(ctx, "G1", operator.BoxKey()); err != nil {
		t.Fatal(err)
	}
	keys, err := owner.OperatorKeys(ctx, "G1", operator)
	if err != nil {
		t.Fatal(err)
	}
	paid, err := owner.Sealed(ctx, "page/one", keys)
	if err != nil || string(paid) != "paid" {
		t.Fatal(string(paid), err)
	}
	if err := owner.Remove(ctx, "G1"); err != nil {
		t.Fatal(err)
	}
	if _, err := owner.OperatorKeys(ctx, "G1", operator); err == nil {
		t.Fatal("a removed operator still has keys")
	}
	if _, _, err := owner.Free(ctx, "none"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}
