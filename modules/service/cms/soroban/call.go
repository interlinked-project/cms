package soroban

import (
	"context"

	"github.com/stellar/go/xdr"

	"github.com/interlinked-project/cms/modules/service/cms"
)

// Read and Invoke reach any contract, for the blocks built beside this one.

// Read asks the contract something without changing anything.
func (c *Client) Read(
	ctx context.Context, function string, args ...xdr.ScVal,
) (xdr.ScVal, error) {
	return c.readCall(ctx, function, args...)
}

// Invoke makes a change, signed and paid for by who.
func (c *Client) Invoke(
	ctx context.Context, who cms.Signer, function string, args ...xdr.ScVal,
) error {
	return c.invoke(ctx, who, function, args)
}
