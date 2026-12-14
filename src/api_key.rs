use crate::error::Error;
use crate::storage::{ApiKeyV1, APIKEY_V1};
use soroban_sdk::{Env, Map, String};

/// Delegated write-access keys, so something like a CI/CD pipeline can push
/// config updates without holding the admin address itself.
pub struct ApiKey;

impl ApiKey {
    pub fn set_api_key_v1(env: Env, key: String, access: u32, ttl: u32) -> Result<(), Error> {
        let mut keys = env
            .storage()
            .persistent()
            .get::<_, Map<String, ApiKeyV1>>(&APIKEY_V1)
            .unwrap_or(Map::new(&env));
        keys.set(key, ApiKeyV1 { access, ttl });
        env.storage().persistent().set(&APIKEY_V1, &keys);
        Ok(())
    }

    pub fn delete_api_key_v1(env: Env, key: String) -> Result<(), Error> {
        let mut keys = match env
            .storage()
            .persistent()
            .get::<_, Map<String, ApiKeyV1>>(&APIKEY_V1)
        {
            Some(keys) => keys,
            None => return Ok(()),
        };
        keys.remove(key);
        env.storage().persistent().set(&APIKEY_V1, &keys);
        Ok(())
    }
}
