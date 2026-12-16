//! Documents and the operators who may open them, beside the public config.
//! A document keeps only fingerprints: its files are in copied storage, and
//! the sealed one is opened with a key that is locked to each operator.
//! Everything here is public and names no reader.
use crate::config::Config;
use crate::error::Error;
use crate::storage::{StorageKey, OPERATOR_AUTHORITY};
use soroban_sdk::{contracttype, Address, Bytes, BytesN, Env, String, Vec};

/// Keeps the list of keys within one ledger entry.
pub const MAX_DOCUMENTS: u32 = 500;
pub const MAX_OPERATORS: u32 = 10;
pub const MAX_KEYS: u32 = 16;
const MAX_NAME: u32 = 80;
const MAX_TITLE: u32 = 200;
const MAX_LOCKED: u32 = 256;

/// One document, such as a page.
#[contracttype]
#[derive(Clone, Debug, Eq, PartialEq)]
pub struct Document {
    pub key: String,
    /// The last one plus 1, so that no change overwrites one it has not seen.
    pub version: u32,
    /// The content type, as name@version.
    pub type_ref: String,
    pub title: String,
    /// Fingerprint (SHA-256) of the file anyone may read.
    pub free: Option<BytesN<32>>,
    /// Fingerprint of the encrypted file.
    pub sealed: Option<BytesN<32>>,
    /// Which of the owner's keys sealed it.
    pub key_number: u32,
}

#[contracttype]
#[derive(Clone, Debug, Eq, PartialEq)]
pub struct Appointment {
    pub operator: Address,
    /// The owner's keys, each locked to this operator, key number 1 first.
    pub locked_keys: Vec<Bytes>,
}

pub struct Documents;

impl Documents {
    /// Writes the next version of a document. Requires admin auth.
    pub fn put_document(env: Env, document: Document) -> Result<(), Error> {
        Config::require_admin(&env)?;
        if document.key.len() == 0 || document.key.len() > MAX_NAME {
            return Err(Error::InvalidKey);
        }
        if document.type_ref.len() > MAX_NAME || document.title.len() > MAX_TITLE {
            return Err(Error::TooLarge);
        }
        let key = StorageKey::Document(document.key.clone());
        let last: Option<Document> = env.storage().persistent().get(&key);
        if document.version != last.as_ref().map_or(0, |d| d.version) + 1 {
            return Err(Error::WrongVersion);
        }
        if last.is_none() {
            let mut keys = Documents::list_documents(env.clone());
            if keys.len() >= MAX_DOCUMENTS {
                return Err(Error::TooMany);
            }
            keys.push_back(document.key.clone());
            env.storage()
                .persistent()
                .set(&StorageKey::Documents, &keys);
        }
        env.storage().persistent().set(&key, &document);
        Ok(())
    }

    pub fn get_document(env: Env, key: String) -> Result<Document, Error> {
        env.storage()
            .persistent()
            .get(&StorageKey::Document(key))
            .ok_or(Error::NotFound)
    }

    pub fn list_documents(env: Env) -> Vec<String> {
        env.storage()
            .persistent()
            .get(&StorageKey::Documents)
            .unwrap_or(Vec::new(&env))
    }

    /// Requires admin auth.
    pub fn delete_document(env: Env, key: String) -> Result<(), Error> {
        Config::require_admin(&env)?;
        let mut keys = Documents::list_documents(env.clone());
        let Some(at) = keys.first_index_of(&key) else {
            return Err(Error::NotFound);
        };
        keys.remove(at);
        env.storage()
            .persistent()
            .set(&StorageKey::Documents, &keys);
        env.storage()
            .persistent()
            .remove(&StorageKey::Document(key));
        Ok(())
    }

    /// Who may change the operator list: the operator authority if the owner
    /// has set one, otherwise the admin. When one is set the admin cannot
    /// appoint or remove, but can always take the authority back.
    fn require_operator_authority(env: &Env) -> Result<(), Error> {
        match env
            .storage()
            .persistent()
            .get::<_, Address>(&OPERATOR_AUTHORITY)
        {
            Some(authority) => {
                authority.require_auth();
                Ok(())
            }
            None => Config::require_admin(env),
        }
    }

    /// Appoints an operator, or replaces the keys of one already appointed.
    /// Requires the operator authority if there is one, else admin auth.
    pub fn appoint(env: Env, operator: Address, locked_keys: Vec<Bytes>) -> Result<(), Error> {
        Self::require_operator_authority(&env)?;
        if locked_keys.len() > MAX_KEYS || locked_keys.iter().any(|k| k.len() > MAX_LOCKED) {
            return Err(Error::TooLarge);
        }
        let mut all = operator_list(&env);
        if !all.contains(&operator) {
            if all.len() >= MAX_OPERATORS {
                return Err(Error::TooMany);
            }
            all.push_back(operator.clone());
            env.storage().persistent().set(&StorageKey::Operators, &all);
        }
        env.storage().persistent().set(
            &StorageKey::Operator(operator.clone()),
            &Appointment {
                operator,
                locked_keys,
            },
        );
        Ok(())
    }

    /// Requires the operator authority if there is one, else admin auth. What
    /// an operator could open before stays opened:
    /// seal what is new with a new key.
    pub fn remove_operator(env: Env, operator: Address) -> Result<(), Error> {
        Self::require_operator_authority(&env)?;
        let mut all = operator_list(&env);
        let Some(at) = all.first_index_of(&operator) else {
            return Err(Error::NotFound);
        };
        all.remove(at);
        env.storage().persistent().set(&StorageKey::Operators, &all);
        env.storage()
            .persistent()
            .remove(&StorageKey::Operator(operator));
        Ok(())
    }

    pub fn operators(env: Env) -> Vec<Appointment> {
        let mut out = Vec::new(&env);
        for operator in operator_list(&env).iter() {
            let key = StorageKey::Operator(operator);
            if let Some(found) = env.storage().persistent().get(&key) {
                out.push_back(found);
            }
        }
        out
    }

    /// For other contracts, such as one that records purchases.
    pub fn is_operator(env: Env, address: Address) -> bool {
        operator_list(&env).contains(&address)
    }
}

fn operator_list(env: &Env) -> Vec<Address> {
    env.storage()
        .persistent()
        .get(&StorageKey::Operators)
        .unwrap_or(Vec::new(env))
}

/// Keeps everything in this file from being archived.
pub(crate) fn extend_ttl(env: &Env) {
    let max = env.storage().max_ttl();
    let mut keys = Vec::from_array(env, [StorageKey::Documents, StorageKey::Operators]);
    for key in Documents::list_documents(env.clone()).iter() {
        keys.push_back(StorageKey::Document(key));
    }
    for operator in operator_list(env).iter() {
        keys.push_back(StorageKey::Operator(operator));
    }
    for key in keys.iter() {
        if env.storage().persistent().has(&key) {
            env.storage().persistent().extend_ttl(&key, max, max);
        }
    }
}
