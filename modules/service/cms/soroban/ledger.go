package soroban

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"github.com/stellar/go/strkey"
	"github.com/stellar/go/xdr"

	"github.com/interlinked-project/cms/modules/service/cms"
)

var _ cms.Ledger = (*Client)(nil)

// notFound is the contract's first error.
const notFound = "Error(Contract, #0)"

// Address is the Stellar account of a signing key given in hex.
func Address(signer string) (string, error) {
	_, address, err := account(signer)
	return address, err
}

func (c *Client) Document(
	ctx context.Context, key string,
) (cms.Document, bool, error) {
	v, err := c.readCall(ctx, "get_document", text(key))
	if err != nil && strings.Contains(err.Error(), notFound) {
		return cms.Document{}, false, nil
	}
	if err != nil {
		return cms.Document{}, false, err
	}
	var r reader
	f := r.fields(v)
	d := cms.Document{
		Key:       r.text(f["key"]),
		Version:   r.number(f["version"]),
		Type:      r.text(f["type_ref"]),
		Title:     r.text(f["title"]),
		Free:      r.fingerprint(f["free"]),
		Sealed:    r.fingerprint(f["sealed"]),
		KeyNumber: r.number(f["key_number"]),
	}
	return d, r.err == nil, r.err
}

func (c *Client) Documents(ctx context.Context) ([]string, error) {
	v, err := c.readCall(ctx, "list_documents")
	if err != nil {
		return nil, err
	}
	var r reader
	var out []string
	for _, item := range r.vector(v) {
		out = append(out, r.text(item))
	}
	return out, r.err
}

func (c *Client) PutDocument(
	ctx context.Context, who cms.Signer, d cms.Document,
) error {
	value, err := document(d)
	if err != nil {
		return err
	}
	return c.invoke(ctx, who, "put_document", []xdr.ScVal{value})
}

func (c *Client) DeleteDocument(
	ctx context.Context, who cms.Signer, key string,
) error {
	return c.invoke(ctx, who, "delete_document", []xdr.ScVal{text(key)})
}

func (c *Client) Operators(ctx context.Context) ([]cms.Appointment, error) {
	v, err := c.readCall(ctx, "operators")
	if err != nil {
		return nil, err
	}
	var r reader
	var out []cms.Appointment
	for _, item := range r.vector(v) {
		f := r.fields(item)
		a := cms.Appointment{Operator: r.address(f["operator"])}
		for _, k := range r.vector(f["locked_keys"]) {
			a.LockedKeys = append(a.LockedKeys, r.bytes(k))
		}
		out = append(out, a)
	}
	return out, r.err
}

func (c *Client) Appoint(
	ctx context.Context, who cms.Signer, a cms.Appointment,
) error {
	operator, err := anyAddress(a.Operator)
	if err != nil {
		return err
	}
	keys := make([]xdr.ScVal, len(a.LockedKeys))
	for i, k := range a.LockedKeys {
		keys[i] = raw(k)
	}
	return c.invoke(ctx, who, "appoint", []xdr.ScVal{
		addressValue(operator), vector(keys...),
	})
}

func (c *Client) RemoveOperator(
	ctx context.Context, who cms.Signer, operator string,
) error {
	a, err := anyAddress(operator)
	if err != nil {
		return err
	}
	return c.invoke(
		ctx, who, "remove_operator", []xdr.ScVal{addressValue(a)},
	)
}

func (c *Client) Config(
	ctx context.Context, key string,
) (string, bool, error) {
	v, err := c.readCall(ctx, "get_config", text(key))
	if err != nil && strings.Contains(err.Error(), notFound) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	value, err := textEntry(v)
	return value, err == nil, err
}

// textEntry reads the contract's ConfigEntry::Text: the variant's name, then
// the entry.
func textEntry(v xdr.ScVal) (string, error) {
	var r reader
	parts := r.vector(v)
	if r.err != nil {
		return "", r.err
	}
	if len(parts) != 2 || parts[0].Sym == nil || *parts[0].Sym != "Text" {
		return "", errors.New("the entry is not a text one")
	}
	value := r.text(r.fields(parts[1])["value"])
	return value, r.err
}

func (c *Client) SetConfig(
	ctx context.Context, who cms.Signer, key, value, contentType string,
) error {
	return c.invoke(ctx, who, "set_config", []xdr.ScVal{
		text(key), text(value), text(contentType),
	})
}

func (c *Client) Admin(ctx context.Context) (string, error) {
	v, err := c.readCall(ctx, "admin")
	if err != nil {
		return "", err
	}
	var r reader
	a := r.address(v)
	return a, r.err
}

func (c *Client) SetAdmin(
	ctx context.Context, who cms.Signer, admin string,
) error {
	a, err := anyAddress(admin)
	if err != nil {
		return err
	}
	return c.invoke(ctx, who, "set_admin", []xdr.ScVal{addressValue(a)})
}

func (c *Client) OperatorAuthority(ctx context.Context) (string, error) {
	v, err := c.readCall(ctx, "operator_authority")
	if err != nil {
		return "", err
	}
	return optionalAddress(v)
}

// optionalAddress reads an address the contract may have left out.
func optionalAddress(v xdr.ScVal) (string, error) {
	if v.Type == xdr.ScValTypeScvVoid {
		return "", nil
	}
	var r reader
	a := r.address(v)
	return a, r.err
}

func (c *Client) SetOperatorAuthority(
	ctx context.Context, who cms.Signer, authority string,
) error {
	a, err := anyAddress(authority)
	if err != nil {
		return err
	}
	return c.invoke(
		ctx, who, "set_operator_authority", []xdr.ScVal{addressValue(a)},
	)
}

func (c *Client) TakeBackOperatorAuthority(
	ctx context.Context, who cms.Signer,
) error {
	return c.invoke(ctx, who, "take_back_operator_authority", nil)
}

// void is how the contract writes "none".
var void = xdr.ScVal{Type: xdr.ScValTypeScvVoid}

func optional(fingerprint string) (xdr.ScVal, error) {
	if fingerprint == "" {
		return void, nil
	}
	return fromHex(fingerprint, 32)
}

// document is a Document as the contract takes it.
func document(d cms.Document) (xdr.ScVal, error) {
	free, err := optional(d.Free)
	if err != nil {
		return void, fmt.Errorf("free file: %w", err)
	}
	sealed, err := optional(d.Sealed)
	if err != nil {
		return void, fmt.Errorf("sealed file: %w", err)
	}
	return structure(
		field{"free", free},
		field{"key", text(d.Key)},
		field{"key_number", number(d.KeyNumber)},
		field{"sealed", sealed},
		field{"title", text(d.Title)},
		field{"type_ref", text(d.Type)},
		field{"version", number(d.Version)},
	), nil
}

func (r *reader) fingerprint(v xdr.ScVal) string {
	if v.Type == xdr.ScValTypeScvVoid {
		return ""
	}
	return hex.EncodeToString(r.bytes(v))
}

func (r *reader) address(v xdr.ScVal) string {
	_, written := r.signer(v)
	return written
}

// anyAddress takes an account (G…) or a contract (C…).
func anyAddress(a string) (xdr.ScAddress, error) {
	if !strkey.IsValidEd25519PublicKey(a) {
		return contractAddress(a)
	}
	id, err := xdr.AddressToAccountId(a)
	if err != nil {
		return xdr.ScAddress{}, err
	}
	return xdr.ScAddress{
		Type: xdr.ScAddressTypeScAddressTypeAccount, AccountId: &id,
	}, nil
}
