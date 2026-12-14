#![no_std]

mod api_key;
mod config;
mod contract;
mod document;
mod error;
mod storage;
mod upgrade;
#[cfg(test)]
mod test;

pub use crate::contract::{MobileConfig, MobileConfigClient};
pub use crate::document::{Appointment, Document};
