# CMS

A content management system with no database of yours: the list of pages
lives on a public ledger, and their files on storage servers.

You publish a page or a lesson. Its files go to
[storage](https://github.com/interlinked-project/storage) servers, and a
contract on [Stellar](https://stellar.org) records its title and the
fingerprint of each file. Any program can then find and read it, and check that
the files were not changed. A part can be encrypted, so that only the people
you appoint can open it.

It is early work, tried on testnet only and not audited.

## What the contract holds

One contract belongs to one app or site, and one admin writes to it. Anyone
may read all of it.

- **Documents**, such as pages or lessons: a key, a version, a type, a title,
  and the fingerprints of a free file and a sealed one. At most 500.
- **Operators**: up to 10 addresses that may open sealed files. Each gets the
  owner's keys, locked so that only that operator can open them.
- **Config entries**: small text or binary values, such as settings or icons,
  up to 64 KB each.

Each write of a document must be the last version plus 1.

## What is public, and what sealing does not do

- Keys, types, titles and operator addresses are readable by anyone, for
  good: a ledger keeps history. **Put nothing personal there.**
- Free files are readable by anyone who reads the ledger.
- Removing an operator does not take back what they could already open. Seal
  what is new with a new key.
- Whoever holds the admin account controls the content.
- Config entries and their "API keys" are public too. The API keys are stored
  but give no right to write.

## Deploy a contract

You need the [Stellar CLI](https://developers.stellar.org/docs/tools/cli)
and Rust with the `wasm32v1-none` target.

```sh
cargo test
stellar contract build
stellar contract deploy --network testnet --source-account <your account> \
  --wasm target/wasm32v1-none/release/distributed_config.wasm \
  -- --admin <admin address> --app_id <your app>
```

The `Makefile` has targets for the config entries. Pass your own values, for
example `make set_config ADMIN_SEED=<secret> CONTRACT_ADDRESS=<id>`. Never
write a secret into a file you commit.

## Publish and read

You need Go 1.25 or later and at least one running
[storage copy](https://github.com/interlinked-project/storage#run-a-copy).

```sh
go install github.com/interlinked-project/cms/cmd/cms@latest
export CMS_CONTRACT=<contract id>
export STORE_URLS=https://one.example.org,https://two.example.net
export CMS_SEED=<64 random hex characters, kept secret>

cms address   # the account to fund and make admin, and the storage writer
cms publish page/hello page@1 "Hello" -free intro.txt -sealed rest.txt
cms list
cms read page/hello
cms read page/hello -sealed
```

`cms address` prints two things to set up first: the Stellar account, which
must hold funds and be the contract's admin, and the key the storage copies
must list as a writer. Reading needs no seed, unless the file is sealed.

Other settings: `CMS_RPC` and `CMS_PASSPHRASE` (testnet by default) and
`CMS_COLLECTION`, which separates the keys of several sets of content.

## Use it from Go

```go
import (
	client "github.com/interlinked-project/cms/modules/client/cms"
	"github.com/interlinked-project/cms/modules/service/cms"
	"github.com/interlinked-project/cms/modules/service/cms/soroban"
)
```

`client.Publisher` publishes, appoints and removes operators; `client.Reader`
reads and needs no key of its own. Appointing has no command yet.

## Layout

| Folder | What |
|---|---|
| `src` | the contract (Rust, Soroban) |
| `modules/client/cms` | publish, read, open, appoint |
| `modules/service/cms` | shared types and the encryption |
| `modules/service/cms/soroban` | the contract on Stellar |
| `cmd/cms` | the command |

## Licence

[Apache-2.0](LICENSE).
