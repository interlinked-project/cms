use crate::{Document, MobileConfig, MobileConfigClient};
use soroban_sdk::{testutils::Address as _, Address, Bytes, BytesN, Env};
use soroban_sdk::{vec, String};

fn setup(env: &Env) -> MobileConfigClient<'_> {
    let admin = Address::generate(env);
    let app = String::from_str(env, "test");
    let id = env.register(MobileConfig, (admin.clone(), app));
    MobileConfigClient::new(env, &id)
}

fn page(env: &Env, version: u32) -> Document {
    Document {
        key: String::from_str(env, "page/hello"),
        version,
        type_ref: String::from_str(env, "page@1"),
        title: String::from_str(env, "Hello"),
        free: Some(BytesN::from_array(env, &[1; 32])),
        sealed: Some(BytesN::from_array(env, &[2; 32])),
        key_number: 1,
    }
}

#[test]
fn a_document_is_written_version_by_version() {
    let env = Env::default();
    env.mock_all_auths();
    let cms = setup(&env);
    let key = page(&env, 1).key;

    assert!(cms.try_put_document(&page(&env, 2)).is_err());
    cms.put_document(&page(&env, 1));
    assert!(cms.try_put_document(&page(&env, 1)).is_err());
    cms.put_document(&page(&env, 2));
    assert_eq!(cms.get_document(&key), page(&env, 2));
    assert_eq!(cms.list_documents(), vec![&env, key.clone()]);
    cms.extend_ttl();
    cms.delete_document(&key);
    assert!(cms.try_get_document(&key).is_err());
    assert_eq!(cms.list_documents().len(), 0);
}

#[test]
fn operators_are_appointed_and_removed() {
    let env = Env::default();
    env.mock_all_auths();
    let cms = setup(&env);
    let operator = Address::generate(&env);
    let keys = vec![&env, Bytes::from_array(&env, &[3; 80])];

    cms.appoint(&operator, &keys);
    cms.appoint(&operator, &keys);
    assert!(cms.is_operator(&operator));
    assert_eq!(cms.operators().len(), 1);
    assert_eq!(cms.operators().get_unchecked(0).locked_keys, keys);
    cms.remove_operator(&operator);
    assert!(!cms.is_operator(&operator));
    assert!(cms.try_remove_operator(&operator).is_err());
}

#[test]
fn only_the_admin_writes() {
    let env = Env::default();
    let cms = setup(&env);
    let operator = Address::generate(&env);

    assert!(cms.try_put_document(&page(&env, 1)).is_err());
    assert!(cms.try_appoint(&operator, &vec![&env]).is_err());
    assert_eq!(cms.list_documents().len(), 0);
    assert!(!cms.is_operator(&operator));
}

#[test]
fn the_admin_can_be_read_and_handed_over() {
    let env = Env::default();
    env.mock_all_auths();
    let cms = setup(&env);
    let first = cms.admin();
    let next = Address::generate(&env);
    assert_ne!(first, next);
    cms.set_admin(&next);
    assert_eq!(cms.admin(), next);
}
