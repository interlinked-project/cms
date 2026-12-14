use soroban_sdk::contracterror;

#[contracterror]
#[derive(Copy, Clone, Eq, PartialEq, Debug)]
pub enum Error {
    /// No config entry exists for the given key.
    NotFound = 0,
    /// Caller did not authenticate as the contract admin.
    Unauthorized = 1,
    /// Value exceeds MAX_VALUE_SIZE (guards a single call from an
    /// oversized payload before it hits the ledger's own entry-size limit).
    TooLarge = 2,
    /// Key is empty or otherwise not a valid config key.
    InvalidKey = 3,
    /// Chunk index isn't the next one expected for this key (or there's no
    /// upload in progress to continue -- a non-zero index with nothing
    /// staged yet).
    ChunkOutOfOrder = 4,
    /// This chunk's total_chunks/value_type/content_type doesn't match the
    /// upload already in progress for this key.
    ChunkMismatch = 5,
    /// A document's version isn't the stored one plus 1.
    WrongVersion = 6,
    /// No room for another document or operator.
    TooMany = 7,
}
