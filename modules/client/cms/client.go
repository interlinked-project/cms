// Package cms is the client: it publishes public and sealed content, reads it
// back, and appoints the operators who may open it.
package cms

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/interlinked-project/cms/modules/service/cms"
)

// ErrNotFound means the CMS has no document by that key.
var ErrNotFound = errors.New("no such document")

// Reader reads anyone's CMS and needs no key.
type Reader struct {
	Ledger  cms.Ledger
	Storage cms.Storage
}

// Free is a document and its public file.
func (r Reader) Free(
	ctx context.Context, key string,
) (cms.Document, []byte, error) {
	d, found, err := r.Ledger.Document(ctx, key)
	if err == nil && !found {
		err = ErrNotFound
	}
	if err != nil || d.Free == "" {
		return d, nil, err
	}
	data, err := r.Storage.Blob(ctx, d.Free)
	return d, data, err
}

// Sealed opens a document's sealed file with the keys the caller holds.
func (r Reader) Sealed(
	ctx context.Context, key string, keys cms.Keys,
) ([]byte, error) {
	d, found, err := r.Ledger.Document(ctx, key)
	if err != nil {
		return nil, err
	}
	if !found || d.Sealed == "" {
		return nil, ErrNotFound
	}
	k, err := keys.At(d.KeyNumber)
	if err != nil {
		return nil, err
	}
	data, err := r.Storage.Blob(ctx, d.Sealed)
	if err != nil {
		return nil, err
	}
	return cms.Unseal(k, data, label(key))
}

// OperatorKeys are the keys the owner locked to this operator. The address is
// the operator's own, as appointed.
func (r Reader) OperatorKeys(
	ctx context.Context, address string, me cms.Identity,
) (cms.Keys, error) {
	all, err := r.Ledger.Operators(ctx)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(all, func(a cms.Appointment) bool {
		return a.Operator == address
	})
	if i < 0 {
		return nil, errors.New("not an appointed operator")
	}
	var keys cms.Keys
	for _, locked := range all[i].LockedKeys {
		k, err := me.Unlock(fmt.Sprintf("%x", locked))
		if err != nil {
			return nil, err
		}
		keys = append(keys, k)
	}
	return keys, nil
}

// label ties a sealed file to its document.
func label(key string) string { return "entry/" + key + "/sealed" }
