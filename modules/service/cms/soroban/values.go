package soroban

import (
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/stellar/go/strkey"
	"github.com/stellar/go/xdr"
)

// The contract reads and writes Soroban values. These build and read them.

func symbol(s string) xdr.ScVal {
	v := xdr.ScSymbol(s)
	return xdr.ScVal{Type: xdr.ScValTypeScvSymbol, Sym: &v}
}

func text(s string) xdr.ScVal {
	v := xdr.ScString(s)
	return xdr.ScVal{Type: xdr.ScValTypeScvString, Str: &v}
}

func number(n int) xdr.ScVal {
	v := xdr.Uint32(n)
	return xdr.ScVal{Type: xdr.ScValTypeScvU32, U32: &v}
}

func raw(b []byte) xdr.ScVal {
	v := xdr.ScBytes(b)
	return xdr.ScVal{Type: xdr.ScValTypeScvBytes, Bytes: &v}
}

// fromHex is bytes written as hex, which must be size long.
func fromHex(s string, size int) (xdr.ScVal, error) {
	b, err := hex.DecodeString(s)
	if err != nil || len(b) != size {
		return xdr.ScVal{}, fmt.Errorf("not %d bytes of hex", size)
	}
	return raw(b), nil
}

func vector(items ...xdr.ScVal) xdr.ScVal {
	v := xdr.ScVec(items)
	p := &v
	return xdr.ScVal{Type: xdr.ScValTypeScvVec, Vec: &p}
}

type field struct {
	name  string
	value xdr.ScVal
}

// structure is a contract type. Its fields must be given in alphabetical order,
// which is how the contract expects them.
func structure(fields ...field) xdr.ScVal {
	m := make(xdr.ScMap, 0, len(fields))
	for _, f := range fields {
		m = append(m, xdr.ScMapEntry{Key: symbol(f.name), Val: f.value})
	}
	p := &m
	return xdr.ScVal{Type: xdr.ScValTypeScvMap, Map: &p}
}

// account is the address of a signer given as a public key in hex.
func account(signer string) (xdr.ScAddress, string, error) {
	key, err := hex.DecodeString(signer)
	if err != nil || len(key) != 32 {
		return xdr.ScAddress{}, "", errors.New("not a public key")
	}
	address, err := strkey.Encode(strkey.VersionByteAccountID, key)
	if err != nil {
		return xdr.ScAddress{}, "", err
	}
	id, err := xdr.AddressToAccountId(address)
	if err != nil {
		return xdr.ScAddress{}, "", err
	}
	return xdr.ScAddress{
		Type: xdr.ScAddressTypeScAddressTypeAccount, AccountId: &id,
	}, address, nil
}

func addressValue(a xdr.ScAddress) xdr.ScVal {
	return xdr.ScVal{Type: xdr.ScValTypeScvAddress, Address: &a}
}

func contractAddress(id string) (xdr.ScAddress, error) {
	b, err := strkey.Decode(strkey.VersionByteContract, id)
	if err != nil {
		return xdr.ScAddress{}, fmt.Errorf("contract address: %w", err)
	}
	var hash xdr.ContractId
	copy(hash[:], b)
	return xdr.ScAddress{
		Type: xdr.ScAddressTypeScAddressTypeContract, ContractId: &hash,
	}, nil
}

// reader reads values and remembers the first thing that was not as expected.
type reader struct{ err error }

func (r *reader) fail(what string) {
	if r.err == nil {
		r.err = fmt.Errorf(
			"the contract answered something other than %s", what,
		)
	}
}

func (r *reader) vector(v xdr.ScVal) []xdr.ScVal {
	vec, ok := v.GetVec()
	if !ok || vec == nil {
		r.fail("a list")
		return nil
	}
	return *vec
}

func (r *reader) fields(v xdr.ScVal) map[string]xdr.ScVal {
	m, ok := v.GetMap()
	if !ok || m == nil {
		r.fail("a structure")
		return nil
	}
	out := map[string]xdr.ScVal{}
	for _, entry := range *m {
		if name, ok := entry.Key.GetSym(); ok {
			out[string(name)] = entry.Val
		}
	}
	return out
}

func (r *reader) number(v xdr.ScVal) int {
	n, ok := v.GetU32()
	if !ok {
		r.fail("a number")
	}
	return int(n)
}

func (r *reader) text(v xdr.ScVal) string {
	s, ok := v.GetStr()
	if !ok {
		r.fail("a text")
	}
	return string(s)
}

func (r *reader) bytes(v xdr.ScVal) []byte {
	b, ok := v.GetBytes()
	if !ok {
		r.fail("bytes")
	}
	return b
}

// signer reads an address: an account as its public key in hex, a contract (a
// tenant account) as its written address.
func (r *reader) signer(v xdr.ScVal) (signer, address string) {
	a, ok := v.GetAddress()
	if !ok {
		r.fail("an address")
		return "", ""
	}
	written, err := a.String()
	if err != nil {
		r.fail("an address")
		return "", ""
	}
	if a.Type != xdr.ScAddressTypeScAddressTypeAccount {
		return written, written
	}
	key, err := strkey.Decode(strkey.VersionByteAccountID, written)
	if err != nil {
		r.fail("an account")
		return "", ""
	}
	return hex.EncodeToString(key), written
}
