use soroban_sdk::{contracttype, symbol_short, Address, Bytes, String, Symbol};

/// Admin is the address allowed to write config entries and manage the contract.
pub(crate) const ADMIN: Symbol = symbol_short!("Admin");

/// AppId identifies which mobile app this contract instance holds config for.
pub(crate) const APP_ID: Symbol = symbol_short!("AppId");

/// OpAuth is the address that alone may appoint and remove operators, once
/// the owner has set one. Absent: the admin does. Value is an Address.
pub(crate) const OPERATOR_AUTHORITY: Symbol = symbol_short!("OpAuth");

/// CfgVer is a global counter bumped on every write. Value is a u32.
/// Lets a mobile client cheaply poll for "did anything change" before
/// paying for a full `get_all`.
pub(crate) const CFG_VER: Symbol = symbol_short!("CfgVer");

/// KeyIdxTxt is the list of all `ConfigText` keys currently set. Soroban
/// has no native way to enumerate persistent storage keys, so this index is
/// maintained by hand alongside the entries. Value is a Vec<String>.
pub(crate) const KEY_INDEX_TEXT: Symbol = symbol_short!("KeyIdx");

/// KeyIdxBin is the list of all `ConfigBinary` keys currently set. See
/// `KEY_INDEX_TEXT`.
pub(crate) const KEY_INDEX_BINARY: Symbol = symbol_short!("KeyIdxBin");

/// ApiKeyV1 is a map of delegated write-access keys (e.g. for a CI/CD
/// pipeline pushing config updates without holding the admin key).
/// Value is a map[key: String]ApiKeyV1.
pub(crate) const APIKEY_V1: Symbol = symbol_short!("ApiKeyV1");

/// A text config entry (JSON, plain text, SVG markup, or a base64-encoded
/// image string -- all just strings from the contract's point of view).
/// Written via `Config::set_config`.
#[contracttype]
#[derive(Clone, Eq, PartialEq, Debug)]
pub struct TextConfigEntry {
    pub value: String,
    /// MIME type of `value`, e.g. "application/json", "image/svg+xml". For
    /// a base64-encoded image this is the image's own MIME type (e.g.
    /// "image/png") -- `ConfigEntry::Text` vs `::Binary` is what tells a
    /// reader whether `value` still needs a base64-decode step, since
    /// `content_type` alone can't (a `Text` and a `Binary` entry can share
    /// the same "image/png" content_type).
    pub content_type: String,
    /// Bumped independently per-key each time this entry is written.
    pub version: u32,
    /// Ledger timestamp (seconds) of the last write.
    pub updated_at: u64,
}

/// A binary config entry (raw, non-text bytes, e.g. a raw PNG/JPEG icon).
/// Written via `Config::set_config_binary`/`set_config_chunk`.
#[contracttype]
#[derive(Clone, Eq, PartialEq, Debug)]
pub struct BinaryConfigEntry {
    pub value: Bytes,
    /// MIME type of `value`, e.g. "image/png".
    pub content_type: String,
    /// Bumped independently per-key each time this entry is written.
    pub version: u32,
    /// Ledger timestamp (seconds) of the last write.
    pub updated_at: u64,
}

#[contracttype]
#[derive(Clone, Eq, PartialEq, Debug)]
pub enum ConfigEntry {
    Text(TextConfigEntry),
    Binary(BinaryConfigEntry),
}

#[contracttype]
#[derive(Clone, Eq, PartialEq, Debug)]
pub struct ApiKeyV1 {
    pub(crate) access: u32,
    pub(crate) ttl: u32, // in ms
}

/// Staged state for a binary config value being uploaded in chunks (see
/// `Config::set_config_chunk`), keyed the same as the finished entry.
/// Removed once the upload completes or is cancelled. Always finalizes as
/// `ConfigEntry::Binary` -- chunking exists for large binaries only.
#[contracttype]
#[derive(Clone, Eq, PartialEq, Debug)]
pub struct ConfigChunkUpload {
    pub buffer: Bytes,
    pub received: u32,
    pub total_chunks: u32,
    pub content_type: String,
}

#[contracttype]
#[derive(Clone)]
pub enum StorageKey {
    /// ConfigText addresses a `TextConfigEntry`, keyed by its config key
    /// (e.g. "backend_url"). A given config key lives under exactly one of
    /// `ConfigText`/`ConfigBinary` at a time -- writing one clears the
    /// other, so the key namespace itself is the Text/Binary type tag.
    ConfigText(String),
    /// ConfigBinary addresses a `BinaryConfigEntry`, keyed by its config
    /// key (e.g. "app_icon").
    ConfigBinary(String),
    /// ConfigChunk is the in-progress chunk upload for a config key, if any.
    ConfigChunk(String),
    /// Document is one document; Documents lists their keys.
    Document(String),
    Documents,
    /// Operator is one appointment; Operators lists who holds one.
    Operator(Address),
    Operators,
}
