package cms

import (
	"context"
	"encoding/hex"
	"fmt"

	"github.com/interlinked-project/cms/modules/service/cms"
)

// Publisher writes as the owner of one collection of documents.
type Publisher struct {
	Reader
	Who cms.Signer
	// Keys are the owner's; the newest one seals what is published
	Keys cms.Keys
}

// Content is what to publish. Either file may be left out.
type Content struct {
	Type, Title  string
	Free, Sealed []byte
}

// Publish stores the files, sealing the second one, and writes the next
// version of the document.
func (p Publisher) Publish(
	ctx context.Context, key string, c Content,
) (cms.Document, error) {
	old, _, err := p.Ledger.Document(ctx, key)
	if err != nil {
		return cms.Document{}, err
	}
	d := cms.Document{
		Key: key, Version: old.Version + 1, Type: c.Type, Title: c.Title,
		KeyNumber: len(p.Keys),
	}
	if c.Free != nil {
		if d.Free, err = p.Storage.PutBlob(ctx, c.Free); err != nil {
			return d, err
		}
	}
	if c.Sealed != nil {
		k, err := p.Keys.At(d.KeyNumber)
		if err != nil {
			return d, err
		}
		sealed, err := cms.Seal(k, c.Sealed, label(key))
		if err != nil {
			return d, err
		}
		if d.Sealed, err = p.Storage.PutBlob(ctx, sealed); err != nil {
			return d, err
		}
	}
	return d, p.Ledger.PutDocument(ctx, p.Who, d)
}

// Delete takes a document off the ledger. Its files stay in storage.
func (p Publisher) Delete(ctx context.Context, key string) error {
	return p.Ledger.DeleteDocument(ctx, p.Who, key)
}

// Appoint locks every key to an operator's receiving key.
func (p Publisher) Appoint(
	ctx context.Context, address, boxKey string,
) error {
	a := cms.Appointment{Operator: address}
	for _, k := range p.Keys {
		locked, err := cms.LockTo(boxKey, k)
		if err != nil {
			return fmt.Errorf("lock a key to %s: %w", address, err)
		}
		raw, err := hex.DecodeString(locked)
		if err != nil {
			return err
		}
		a.LockedKeys = append(a.LockedKeys, raw)
	}
	return p.Ledger.Appoint(ctx, p.Who, a)
}

// Remove ends an appointment. What the operator could open it still can:
// publish again with one more key.
func (p Publisher) Remove(ctx context.Context, address string) error {
	return p.Ledger.RemoveOperator(ctx, p.Who, address)
}
