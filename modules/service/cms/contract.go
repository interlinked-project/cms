// Package cms is what the publisher, the readers and the ledger share: the
// documents, the operators, and the keys that open sealed content.
package cms

import "context"

// Document is one document as the ledger holds it. Its files are in storage;
// the ledger keeps only their fingerprints.
type Document struct {
	Key     string
	Version int // the last one plus 1
	Type    string
	Title   string
	// fingerprints in hex, empty when there is no such file
	Free      string
	Sealed    string
	KeyNumber int // which of the owner's keys sealed it
}

// Appointment gives an operator the owner's keys.
type Appointment struct {
	Operator string // a Stellar address
	// every key so far, key number 1 first, each locked to the operator
	LockedKeys [][]byte
}

// Signer signs what changes the ledger or the storage.
type Signer interface {
	Signer() string // the public key in hex
	Sign(message []byte) []byte
}

// Ledger is the CMS contract.
type Ledger interface {
	// Document says false when there is none by that key
	Document(ctx context.Context, key string) (Document, bool, error)
	Documents(ctx context.Context) ([]string, error)
	PutDocument(ctx context.Context, who Signer, d Document) error
	DeleteDocument(ctx context.Context, who Signer, key string) error
	Operators(ctx context.Context) ([]Appointment, error)
	Appoint(ctx context.Context, who Signer, a Appointment) error
	RemoveOperator(ctx context.Context, who Signer, operator string) error
	// Config reads a text entry; false when there is none by that key
	Config(ctx context.Context, key string) (string, bool, error)
	SetConfig(
		ctx context.Context, who Signer, key, value, contentType string,
	) error
	// SetAdmin hands the CMS to another address. The one who signs can write
	// no more, and only the new admin can hand it back.
	SetAdmin(ctx context.Context, who Signer, admin string) error
	// Admin is who may write now
	Admin(ctx context.Context) (string, error)
	// SetOperatorAuthority hands the operator list to another address, such
	// as a clan's contract: from then on only it appoints and removes. The
	// admin writes all else and can always take it back.
	SetOperatorAuthority(ctx context.Context, who Signer, authority string) error
	// TakeBackOperatorAuthority is signed by the admin, never the authority.
	TakeBackOperatorAuthority(ctx context.Context, who Signer) error
	// OperatorAuthority is who alone appoints and removes operators, or ""
	// when the admin does.
	OperatorAuthority(ctx context.Context) (string, error)
}

// Storage keeps the files: the storage client is one.
type Storage interface {
	PutBlob(ctx context.Context, data []byte) (string, error)
	Blob(ctx context.Context, name string) ([]byte, error)
}
