// Package soroban is the CMS contract on Stellar.
package soroban

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/stellar/go/network"
	"github.com/stellar/go/xdr"

	"github.com/interlinked-project/cms/modules/service/cms"
)

// Client reaches one deployed CMS contract.
type Client struct {
	RPC        string
	Passphrase string
	Contract   string // C…
}

const (
	// inclusionFee is what is offered, in stroops, to get into a ledger.
	inclusionFee = 10_000
	// resourceMargin is added, in percent, to the simulated resource fee.
	resourceMargin = 20
	validFor       = 2 * time.Minute
	pollEvery      = time.Second
	maxAnswer      = 4 << 20
	// nobody is the source of a read, which no one signs or pays for.
	nobody = "GAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAWHF"
)

// ErrNeedsApproval means someone other than the sender must approve the call,
// such as an account that signs with a passkey.
var ErrNeedsApproval = errors.New(
	"the call needs another approval than the sender's key",
)

// post sends a JSON request and reads the JSON answer.
func post(ctx context.Context, url string, body, answer any) error {
	sent, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(
		ctx, http.MethodPost, url, bytes.NewReader(sent),
	)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("answered %s", resp.Status)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, maxAnswer)).Decode(answer)
}

func (c *Client) rpc(
	ctx context.Context, method string, params, result any,
) error {
	var answer struct {
		Result any `json:"result"`
		Error  *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	answer.Result = result
	err := post(ctx, c.RPC, map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": method, "params": params,
	}, &answer)
	if err != nil {
		return fmt.Errorf("stellar rpc %s: %w", method, err)
	}
	if answer.Error != nil {
		return fmt.Errorf("stellar rpc %s: %s", method, answer.Error.Message)
	}
	return nil
}

func decode(b64 string, into interface{ UnmarshalBinary([]byte) error }) error {
	b, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return err
	}
	return into.UnmarshalBinary(b)
}

func encode(from interface{ MarshalBinary() ([]byte, error) }) (string, error) {
	b, err := from.MarshalBinary()
	return base64.StdEncoding.EncodeToString(b), err
}

// transaction wraps one contract call.
func (c *Client) transaction(
	source string, sequence int64, function string, args []xdr.ScVal,
) (xdr.Transaction, error) {
	contract, err := contractAddress(c.Contract)
	if err != nil {
		return xdr.Transaction{}, err
	}
	from, err := xdr.AddressToMuxedAccount(source)
	if err != nil {
		return xdr.Transaction{}, err
	}
	return xdr.Transaction{
		SourceAccount: from,
		Fee:           inclusionFee,
		SeqNum:        xdr.SequenceNumber(sequence),
		Cond: xdr.Preconditions{Type: xdr.PreconditionTypePrecondTime,
			TimeBounds: &xdr.TimeBounds{
				MaxTime: xdr.TimePoint(time.Now().Add(validFor).Unix()),
			}},
		Operations: []xdr.Operation{{Body: xdr.OperationBody{
			Type: xdr.OperationTypeInvokeHostFunction,
			InvokeHostFunctionOp: &xdr.InvokeHostFunctionOp{
				HostFunction: xdr.HostFunction{
					Type: xdr.HostFunctionTypeHostFunctionTypeInvokeContract,
					InvokeContract: &xdr.InvokeContractArgs{
						ContractAddress: contract,
						FunctionName:    xdr.ScSymbol(function), Args: args},
				}},
		}}},
	}, nil
}

type simulation struct {
	Error           string `json:"error"`
	TransactionData string `json:"transactionData"`
	Results         []struct {
		Auth []string `json:"auth"`
		XDR  string   `json:"xdr"`
	} `json:"results"`
}

func (c *Client) simulate(
	ctx context.Context, tx xdr.Transaction,
) (simulation, error) {
	var out simulation
	envelope, err := xdr.NewTransactionEnvelope(
		xdr.EnvelopeTypeEnvelopeTypeTx, xdr.TransactionV1Envelope{Tx: tx},
	)
	if err != nil {
		return out, err
	}
	encoded, err := encode(envelope)
	if err != nil {
		return out, err
	}
	if err := c.rpc(
		ctx,
		"simulateTransaction",
		map[string]string{"transaction": encoded},
		&out,
	); err != nil {
		return out, err
	}
	if out.Error != "" {
		return out, fmt.Errorf("the contract refused: %s", out.Error)
	}
	return out, nil
}

// readCall asks the contract something without changing anything.
func (c *Client) readCall(
	ctx context.Context, function string, args ...xdr.ScVal,
) (xdr.ScVal, error) {
	var value xdr.ScVal
	tx, err := c.transaction(nobody, 0, function, args)
	if err != nil {
		return value, err
	}
	sim, err := c.simulate(ctx, tx)
	if err != nil {
		return value, fmt.Errorf("%s: %w", function, err)
	}
	if len(sim.Results) != 1 {
		return value, fmt.Errorf("%s: no answer", function)
	}
	return value, decode(sim.Results[0].XDR, &value)
}

func (c *Client) sequence(ctx context.Context, address string) (int64, error) {
	id, err := xdr.AddressToAccountId(address)
	if err != nil {
		return 0, err
	}
	key, err := encode(xdr.LedgerKey{
		Type:    xdr.LedgerEntryTypeAccount,
		Account: &xdr.LedgerKeyAccount{AccountId: id},
	})
	if err != nil {
		return 0, err
	}
	var out struct {
		Entries []struct {
			XDR string `json:"xdr"`
		} `json:"entries"`
	}
	if err := c.rpc(
		ctx, "getLedgerEntries", map[string]any{"keys": []string{key}}, &out,
	); err != nil {
		return 0, err
	}
	if len(out.Entries) != 1 {
		return 0, fmt.Errorf(
			"account %s does not exist on this network: it needs funds first",
			address,
		)
	}
	var entry xdr.LedgerEntryData
	if err := decode(out.Entries[0].XDR, &entry); err != nil {
		return 0, err
	}
	if entry.Account == nil {
		return 0, errors.New("not an account entry")
	}
	return int64(entry.Account.SeqNum), nil
}

// invoke makes a change, signed and paid for by who.
func (c *Client) invoke(
	ctx context.Context, who cms.Signer, function string, args []xdr.ScVal,
) error {
	_, source, err := account(who.Signer())
	if err != nil {
		return err
	}
	sequence, err := c.sequence(ctx, source)
	if err != nil {
		return err
	}
	tx, err := c.prepare(ctx, source, sequence+1, function, args)
	if err != nil {
		return err
	}
	return c.submit(ctx, who, tx)
}

// prepare makes a call ready to sign by its source: simulated, with the
// source's approval and the resources and fee it needs.
func (c *Client) prepare(
	ctx context.Context,
	source string,
	sequence int64,
	function string,
	args []xdr.ScVal) (xdr.Transaction, error) {
	tx, err := c.transaction(source, sequence, function, args)
	if err != nil {
		return tx, err
	}
	sim, err := c.simulate(ctx, tx)
	if err != nil {
		return tx, err
	}
	var data xdr.SorobanTransactionData
	if err := decode(sim.TransactionData, &data); err != nil {
		return tx, fmt.Errorf("simulated resources: %w", err)
	}
	var auth []xdr.SorobanAuthorizationEntry
	for _, result := range sim.Results {
		for _, encoded := range result.Auth {
			var entry xdr.SorobanAuthorizationEntry
			if err := decode(encoded, &entry); err != nil {
				return tx, fmt.Errorf("simulated approval: %w", err)
			}
			// the sender approves by signing the transaction; nothing else is
			// carried
			if entry.Credentials.Type !=
				xdr.SorobanCredentialsTypeSorobanCredentialsSourceAccount {
				return tx, ErrNeedsApproval
			}
			auth = append(auth, entry)
		}
	}
	data.ResourceFee += data.ResourceFee * resourceMargin / 100
	tx.Operations[0].Body.InvokeHostFunctionOp.Auth = auth
	tx.Fee = xdr.Uint32(inclusionFee + int64(data.ResourceFee))
	tx.Ext, err = xdr.NewTransactionExt(1, data)
	return tx, err
}

func (c *Client) submit(
	ctx context.Context, who cms.Signer, tx xdr.Transaction,
) error {
	envelope, err := xdr.NewTransactionEnvelope(
		xdr.EnvelopeTypeEnvelopeTypeTx, xdr.TransactionV1Envelope{Tx: tx},
	)
	if err != nil {
		return err
	}
	hash, err := network.HashTransactionInEnvelope(envelope, c.Passphrase)
	if err != nil {
		return err
	}
	key := tx.SourceAccount.Ed25519
	var hint xdr.SignatureHint
	copy(hint[:], key[28:])
	envelope.V1.Signatures = []xdr.DecoratedSignature{
		{Hint: hint, Signature: who.Sign(hash[:])},
	}
	_, err = c.send(ctx, envelope)
	return err
}

// send submits a signed transaction and waits for it, giving its hash.
func (c *Client) send(
	ctx context.Context, envelope xdr.TransactionEnvelope,
) (string, error) {
	encoded, err := encode(envelope)
	if err != nil {
		return "", err
	}
	var sent struct {
		Status         string `json:"status"`
		Hash           string `json:"hash"`
		ErrorResultXDR string `json:"errorResultXdr"`
	}
	if err := c.rpc(
		ctx,
		"sendTransaction",
		map[string]string{"transaction": encoded},
		&sent,
	); err != nil {
		return "", err
	}
	if sent.Status != "PENDING" && sent.Status != "DUPLICATE" {
		return sent.Hash, fmt.Errorf(
			"transaction not accepted: %s %s", sent.Status, sent.ErrorResultXDR,
		)
	}
	return sent.Hash, c.wait(ctx, sent.Hash)
}

func (c *Client) wait(ctx context.Context, hash string) error {
	ctx, cancel := context.WithTimeout(ctx, validFor)
	defer cancel()
	for {
		var out struct {
			Status    string `json:"status"`
			ResultXDR string `json:"resultXdr"`
		}
		if err := c.rpc(
			ctx, "getTransaction", map[string]string{"hash": hash}, &out,
		); err != nil {
			return err
		}
		switch out.Status {
		case "SUCCESS":
			return nil
		case "FAILED":
			return fmt.Errorf("transaction %s failed: %s", hash, out.ResultXDR)
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("transaction %s: %w", hash, ctx.Err())
		case <-time.After(pollEvery):
		}
	}
}
