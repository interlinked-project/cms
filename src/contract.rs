use crate::api_key::ApiKey;
use crate::config::Config;
use crate::document::{Appointment, Document, Documents};
use crate::error::Error;
use crate::storage::{
    ConfigEntry, StorageKey, ADMIN, APIKEY_V1, APP_ID, CFG_VER, KEY_INDEX_BINARY, KEY_INDEX_TEXT,
    OPERATOR_AUTHORITY,
};
use crate::upgrade::UpgradeableContract;
use soroban_sdk::{contract, contractimpl, Address, Bytes, BytesN, Env, Map, String, Vec};

#[contract]
pub struct MobileConfig;

#[contractimpl]
impl MobileConfig {
    pub fn __constructor(env: Env, admin: Address, app_id: String) {
        env.storage().persistent().set(&ADMIN, &admin);
        env.storage().persistent().set(&APP_ID, &app_id);
    }

    /// Rotates the admin address. Requires auth from the *current* admin.
    pub fn set_admin(env: Env, admin: Address) -> Result<(), Error> {
        Config::require_admin(&env)?;
        env.storage().persistent().set(&ADMIN, &admin);
        Ok(())
    }

    /// Who writes now, so a handover by `set_admin` can be checked.
    pub fn admin(env: Env) -> Result<Address, Error> {
        env.storage()
            .persistent()
            .get(&ADMIN)
            .ok_or(Error::NotFound)
    }

    pub fn app_id(env: Env) -> String {
        env.storage()
            .persistent()
            .get(&APP_ID)
            .unwrap_or(String::from_str(&env, ""))
    }

    /// Upserts a text config entry (e.g. `backend_url` as JSON, `logo` as
    /// SVG markup, or an icon as a base64 image string) from a literal
    /// string value, and returns the new global config version. Stored as
    /// `ConfigEntry::Text`. For raw binary data (e.g. a raw app icon), use
    /// `set_config_binary` or `set_config_chunk` instead. Requires admin
    /// auth.
    pub fn set_config(
        env: Env,
        key: String,
        value: String,
        content_type: String,
    ) -> Result<u32, Error> {
        Config::set_config(env, key, value, content_type)
    }

    /// Upserts a binary config entry from raw bytes in a single call.
    /// For payloads too large for one call, use `set_config_chunk`
    /// instead. Stored as `ConfigEntry::Binary`. Requires admin auth.
    pub fn set_config_binary(
        env: Env,
        key: String,
        value: Bytes,
        content_type: String,
    ) -> Result<u32, Error> {
        Config::set_config_binary(env, key, value, content_type)
    }

    /// Uploads one chunk of a binary config value too large for a single
    /// call (e.g. a large icon). Send chunks in order starting at index 0;
    /// the index-0 chunk pins `total_chunks`/`content_type` for the rest of
    /// the sequence. Returns the new config version once the last chunk
    /// completes the entry (stored as `ConfigEntry::Binary`), or `None`
    /// while still in progress. Requires admin auth.
    pub fn set_config_chunk(
        env: Env,
        key: String,
        chunk_index: u32,
        total_chunks: u32,
        chunk: Bytes,
        content_type: String,
    ) -> Result<Option<u32>, Error> {
        Config::set_config_chunk(env, key, chunk_index, total_chunks, chunk, content_type)
    }

    /// Discards an in-progress chunk upload for `key`, if any. Requires
    /// admin auth.
    pub fn cancel_config_chunk(env: Env, key: String) -> Result<(), Error> {
        Config::cancel_config_chunk(env, key)
    }

    pub fn get_config(env: Env, key: String) -> Result<ConfigEntry, Error> {
        Config::get_config(env, key)
    }

    /// Fetches every config entry in one call. See `Config::get_all` for
    /// the tradeoff this makes on large config sets.
    pub fn get_all(env: Env) -> Map<String, ConfigEntry> {
        Config::get_all(env)
    }

    /// Requires admin auth.
    pub fn delete_config(env: Env, key: String) -> Result<(), Error> {
        Config::delete_config(env, key)
    }

    pub fn list_keys(env: Env) -> Vec<String> {
        Config::list_keys(env)
    }

    /// Cheap poll target for mobile clients: bumps on every write so they
    /// can skip re-fetching `get_all` when nothing has changed.
    pub fn config_version(env: Env) -> u32 {
        Config::config_version(&env)
    }

    /// Writes the next version of a document. Requires admin auth.
    pub fn put_document(env: Env, document: Document) -> Result<(), Error> {
        Documents::put_document(env, document)
    }

    pub fn get_document(env: Env, key: String) -> Result<Document, Error> {
        Documents::get_document(env, key)
    }

    pub fn list_documents(env: Env) -> Vec<String> {
        Documents::list_documents(env)
    }

    /// Requires admin auth.
    pub fn delete_document(env: Env, key: String) -> Result<(), Error> {
        Documents::delete_document(env, key)
    }

    /// Appoints an operator, or replaces the keys of one already
    /// appointed. Requires admin auth.
    pub fn appoint(env: Env, operator: Address, locked_keys: Vec<Bytes>) -> Result<(), Error> {
        Documents::appoint(env, operator, locked_keys)
    }

    /// Requires admin auth.
    pub fn remove_operator(env: Env, operator: Address) -> Result<(), Error> {
        Documents::remove_operator(env, operator)
    }

    /// Hands the operator list to another address, for example a clan's
    /// contract. From then on only that address appoints and removes. The
    /// admin keeps everything else and can always take it back. Requires
    /// admin auth.
    pub fn set_operator_authority(env: Env, authority: Address) -> Result<(), Error> {
        Config::require_admin(&env)?;
        env.storage()
            .persistent()
            .set(&OPERATOR_AUTHORITY, &authority);
        Ok(())
    }

    /// Takes the operator list back: the admin appoints and removes again.
    /// Requires admin auth, never the authority's, so it cannot be refused.
    pub fn take_back_operator_authority(env: Env) -> Result<(), Error> {
        Config::require_admin(&env)?;
        env.storage().persistent().remove(&OPERATOR_AUTHORITY);
        Ok(())
    }

    /// Who alone may appoint and remove operators. None: the admin does.
    pub fn operator_authority(env: Env) -> Option<Address> {
        env.storage().persistent().get(&OPERATOR_AUTHORITY)
    }

    pub fn operators(env: Env) -> Vec<Appointment> {
        Documents::operators(env)
    }

    /// For other contracts, such as one that records purchases.
    pub fn is_operator(env: Env, address: Address) -> bool {
        Documents::is_operator(env, address)
    }

    /// Issues a delegated write-access key. Requires admin auth.
    pub fn set_api_key_v1(env: Env, key: String, access: u32, ttl: u32) -> Result<(), Error> {
        Config::require_admin(&env)?;
        ApiKey::set_api_key_v1(env, key, access, ttl)
    }

    /// Revokes a delegated write-access key. Requires admin auth.
    pub fn delete_api_key_v1(env: Env, key: String) -> Result<(), Error> {
        Config::require_admin(&env)?;
        ApiKey::delete_api_key_v1(env, key)
    }

    /// Requires admin auth.
    pub fn upgrade(env: Env, new_wasm_hash: BytesN<32>) -> Result<(), Error> {
        Config::require_admin(&env)?;
        UpgradeableContract::upgrade(env, new_wasm_hash);
        Ok(())
    }

    pub fn version_build(env: Env) -> String {
        UpgradeableContract::version_build(env)
    }

    pub fn version() -> u32 {
        UpgradeableContract::version()
    }

    /// Refreshes TTL on every stored entry (globals + each config key) so
    /// none of them get archived. Cheap to call periodically from a cron.
    pub fn extend_ttl(env: Env) {
        let max_ttl = env.storage().max_ttl();

        for global_key in [
            ADMIN,
            APP_ID,
            CFG_VER,
            KEY_INDEX_TEXT,
            KEY_INDEX_BINARY,
            APIKEY_V1,
        ] {
            if env.storage().persistent().has(&global_key) {
                env.storage()
                    .persistent()
                    .extend_ttl(&global_key, max_ttl, max_ttl);
            }
        }

        crate::document::extend_ttl(&env);

        for key in Config::list_keys(env.clone()).iter() {
            // A key lives under exactly one of these at a time; check both
            // since this function doesn't know which without a lookup.
            let text_key = StorageKey::ConfigText(key.clone());
            if env.storage().persistent().has(&text_key) {
                env.storage()
                    .persistent()
                    .extend_ttl(&text_key, max_ttl, max_ttl);
            }
            let binary_key = StorageKey::ConfigBinary(key);
            if env.storage().persistent().has(&binary_key) {
                env.storage()
                    .persistent()
                    .extend_ttl(&binary_key, max_ttl, max_ttl);
            }
        }
    }
}
