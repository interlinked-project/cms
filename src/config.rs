use crate::error::Error;
use crate::storage::{
    BinaryConfigEntry, ConfigChunkUpload, ConfigEntry, StorageKey, TextConfigEntry, ADMIN,
    CFG_VER, KEY_INDEX_BINARY, KEY_INDEX_TEXT,
};
use soroban_sdk::{Address, Bytes, Env, Map, String, Symbol, Vec};

pub struct Config;

impl Config {
    /// Soroban's own per-entry ledger limits are the hard cap; this just
    /// rejects a pathological single call (e.g. an uncompressed icon)
    /// early with a clear error instead of failing deep in the host.
    const MAX_VALUE_SIZE: u32 = 64 * 1024;

    pub fn require_admin(env: &Env) -> Result<(), Error> {
        let admin: Address = env
            .storage()
            .persistent()
            .get(&ADMIN)
            .ok_or(Error::Unauthorized)?;
        admin.require_auth();
        Ok(())
    }

    /// Sets a text config entry (JSON, plain text, SVG markup, or a
    /// base64-encoded image string) from a literal `String` value. For raw
    /// binary data, use `set_config_binary` or `set_config_chunk` instead.
    pub fn set_config(
        env: Env,
        key: String,
        value: String,
        content_type: String,
    ) -> Result<u32, Error> {
        Self::require_admin(&env)?;

        if key.len() == 0 {
            return Err(Error::InvalidKey);
        }
        if value.len() > Self::MAX_VALUE_SIZE {
            return Err(Error::TooLarge);
        }

        let version = Self::bump_version(&env);
        let entry = TextConfigEntry {
            value,
            content_type,
            version,
            updated_at: env.ledger().timestamp(),
        };
        Self::commit_text(&env, key, &entry);

        Ok(version)
    }

    /// Sets a binary config entry (e.g. a raw, non-base64 icon) from raw
    /// bytes in a single call. For payloads too large for one call, use
    /// `set_config_chunk` instead.
    pub fn set_config_binary(
        env: Env,
        key: String,
        value: Bytes,
        content_type: String,
    ) -> Result<u32, Error> {
        Self::require_admin(&env)?;

        if key.len() == 0 {
            return Err(Error::InvalidKey);
        }
        if value.len() > Self::MAX_VALUE_SIZE {
            return Err(Error::TooLarge);
        }

        let version = Self::bump_version(&env);
        let entry = BinaryConfigEntry {
            value,
            content_type,
            version,
            updated_at: env.ledger().timestamp(),
        };
        Self::commit_binary(&env, key, &entry);

        Ok(version)
    }

    /// Uploads one chunk of a binary config value too large to fit in a
    /// single call's argument size (e.g. a large icon), assembling it into
    /// a normal `BinaryConfigEntry` once the last chunk arrives. Chunks
    /// must be sent in order starting at index 0; the index-0 chunk starts
    /// (or restarts) the upload and pins `total_chunks` and `content_type`
    /// for the rest of the sequence -- later chunks must match both.
    /// Requires admin auth.
    ///
    /// Returns the new config version once the upload completes, or `None`
    /// while it's still in progress.
    pub fn set_config_chunk(
        env: Env,
        key: String,
        chunk_index: u32,
        total_chunks: u32,
        chunk: Bytes,
        content_type: String,
    ) -> Result<Option<u32>, Error> {
        Self::require_admin(&env)?;

        if key.len() == 0 {
            return Err(Error::InvalidKey);
        }
        if total_chunks == 0 || chunk_index >= total_chunks {
            return Err(Error::ChunkOutOfOrder);
        }

        let chunk_key = StorageKey::ConfigChunk(key.clone());
        let mut upload = if chunk_index == 0 {
            ConfigChunkUpload {
                buffer: Bytes::new(&env),
                received: 0,
                total_chunks,
                content_type: content_type.clone(),
            }
        } else {
            let upload = env
                .storage()
                .persistent()
                .get::<_, ConfigChunkUpload>(&chunk_key)
                .ok_or(Error::ChunkOutOfOrder)?;
            if chunk_index != upload.received
                || total_chunks != upload.total_chunks
                || content_type != upload.content_type
            {
                return Err(Error::ChunkMismatch);
            }
            upload
        };

        upload.buffer.append(&chunk);
        if upload.buffer.len() > Self::MAX_VALUE_SIZE {
            env.storage().persistent().remove(&chunk_key);
            return Err(Error::TooLarge);
        }
        upload.received += 1;

        if upload.received == upload.total_chunks {
            env.storage().persistent().remove(&chunk_key);
            let version = Self::bump_version(&env);
            let entry = BinaryConfigEntry {
                value: upload.buffer,
                content_type: upload.content_type,
                version,
                updated_at: env.ledger().timestamp(),
            };
            Self::commit_binary(&env, key, &entry);
            Ok(Some(version))
        } else {
            env.storage().persistent().set(&chunk_key, &upload);
            Ok(None)
        }
    }

    /// Discards an in-progress chunk upload for `key`, if any -- lets a
    /// caller abandon a bad or stale upload instead of leaving it staged
    /// until overwritten by a fresh index-0 chunk. Requires admin auth.
    pub fn cancel_config_chunk(env: Env, key: String) -> Result<(), Error> {
        Self::require_admin(&env)?;
        env.storage()
            .persistent()
            .remove(&StorageKey::ConfigChunk(key));
        Ok(())
    }

    /// A config key lives under exactly one of `ConfigText`/`ConfigBinary`
    /// at a time (see `commit_text`/`commit_binary`), so trying `ConfigText`
    /// first and falling back to `ConfigBinary` always finds it if present.
    pub fn get_config(env: Env, key: String) -> Result<ConfigEntry, Error> {
        if let Some(entry) = env
            .storage()
            .persistent()
            .get::<_, TextConfigEntry>(&StorageKey::ConfigText(key.clone()))
        {
            return Ok(ConfigEntry::Text(entry));
        }
        env.storage()
            .persistent()
            .get::<_, BinaryConfigEntry>(&StorageKey::ConfigBinary(key))
            .map(ConfigEntry::Binary)
            .ok_or(Error::NotFound)
    }

    /// Fetches every config entry in one call, so a mobile client can hydrate
    /// its whole config with a single round trip. Intended for small,
    /// human-authored config sets (URLs, flags, a handful of icons) -- a
    /// contract with very many or very large entries should page through
    /// `list_keys` + `get_config` instead, since this call's cost scales
    /// with the total stored size.
    pub fn get_all(env: Env) -> Map<String, ConfigEntry> {
        let mut out = Map::new(&env);
        for key in Self::index(&env, &KEY_INDEX_TEXT).iter() {
            if let Some(entry) = env
                .storage()
                .persistent()
                .get::<_, TextConfigEntry>(&StorageKey::ConfigText(key.clone()))
            {
                out.set(key, ConfigEntry::Text(entry));
            }
        }
        for key in Self::index(&env, &KEY_INDEX_BINARY).iter() {
            if let Some(entry) = env
                .storage()
                .persistent()
                .get::<_, BinaryConfigEntry>(&StorageKey::ConfigBinary(key.clone()))
            {
                out.set(key, ConfigEntry::Binary(entry));
            }
        }
        out
    }

    pub fn delete_config(env: Env, key: String) -> Result<(), Error> {
        Self::require_admin(&env)?;

        let text_key = StorageKey::ConfigText(key.clone());
        let binary_key = StorageKey::ConfigBinary(key.clone());
        let had_text = env.storage().persistent().has(&text_key);
        let had_binary = env.storage().persistent().has(&binary_key);
        if !had_text && !had_binary {
            return Err(Error::NotFound);
        }
        if had_text {
            env.storage().persistent().remove(&text_key);
            Self::index_remove(&env, &KEY_INDEX_TEXT, &key);
        }
        if had_binary {
            env.storage().persistent().remove(&binary_key);
            Self::index_remove(&env, &KEY_INDEX_BINARY, &key);
        }
        Self::bump_version(&env);
        Ok(())
    }

    /// All config keys, text and binary combined.
    pub fn list_keys(env: Env) -> Vec<String> {
        let mut all = Self::index(&env, &KEY_INDEX_TEXT);
        for key in Self::index(&env, &KEY_INDEX_BINARY).iter() {
            all.push_back(key);
        }
        all
    }

    pub fn config_version(env: &Env) -> u32 {
        env.storage().persistent().get(&CFG_VER).unwrap_or(0)
    }

    fn index(env: &Env, index_key: &Symbol) -> Vec<String> {
        env.storage()
            .persistent()
            .get(index_key)
            .unwrap_or(Vec::new(env))
    }

    fn index_add(env: &Env, index_key: &Symbol, key: String) {
        let mut idx = Self::index(env, index_key);
        idx.push_back(key);
        env.storage().persistent().set(index_key, &idx);
    }

    fn index_remove(env: &Env, index_key: &Symbol, key: &String) {
        let idx = Self::index(env, index_key);
        let mut next = Vec::new(env);
        for k in idx.iter() {
            if &k != key {
                next.push_back(k);
            }
        }
        env.storage().persistent().set(index_key, &next);
    }

    /// Writes `entry` under `ConfigText(key)` and indexes `key` in
    /// `KEY_INDEX_TEXT`, clearing any stale `ConfigBinary(key)` (and its
    /// `KEY_INDEX_BINARY` entry) left over from a previous write of the
    /// other type for the same logical key.
    fn commit_text(env: &Env, key: String, entry: &TextConfigEntry) {
        let text_key = StorageKey::ConfigText(key.clone());
        let binary_key = StorageKey::ConfigBinary(key.clone());
        let was_text = env.storage().persistent().has(&text_key);
        if env.storage().persistent().has(&binary_key) {
            env.storage().persistent().remove(&binary_key);
            Self::index_remove(env, &KEY_INDEX_BINARY, &key);
        }
        env.storage().persistent().set(&text_key, entry);
        if !was_text {
            Self::index_add(env, &KEY_INDEX_TEXT, key);
        }
    }

    /// Mirror of `commit_text` for `ConfigBinary(key)` / `KEY_INDEX_BINARY`.
    fn commit_binary(env: &Env, key: String, entry: &BinaryConfigEntry) {
        let text_key = StorageKey::ConfigText(key.clone());
        let binary_key = StorageKey::ConfigBinary(key.clone());
        let was_binary = env.storage().persistent().has(&binary_key);
        if env.storage().persistent().has(&text_key) {
            env.storage().persistent().remove(&text_key);
            Self::index_remove(env, &KEY_INDEX_TEXT, &key);
        }
        env.storage().persistent().set(&binary_key, entry);
        if !was_binary {
            Self::index_add(env, &KEY_INDEX_BINARY, key);
        }
    }

    fn bump_version(env: &Env) -> u32 {
        let next = Self::config_version(env) + 1;
        env.storage().persistent().set(&CFG_VER, &next);
        next
    }
}
