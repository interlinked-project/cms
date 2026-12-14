STELLAR_NETWORK ?= testnet
OWNER_SEED ?=
ADMIN_ADDRESS ?=
ADMIN_SEED ?=
CONTRACT_ADDRESS ?=
APP_ID ?= com.example.app-test

CONFIG_KEY ?= backend_url
CONFIG_VALUE ?= https://api.example.com
CONFIG_CONTENT_TYPE ?= application/json

# For values containing quotes/spaces (e.g. real JSON), inline CONFIG_VALUE
# is unreliable from PowerShell -- 5.1's native-command argument passing
# mangles embedded \" escaping unpredictably. Use set_config_file instead:
# put the value's JSON encoding (a quoted, backslash-escaped string) in a
# file and point CONFIG_VALUE_FILE at it, e.g. a file containing:
#   "{\"key_name\": \"value\"}"
CONFIG_VALUE_FILE ?= config_value.json

# Example single-call binary write; value is hex since set_config_binary
# takes Bytes (unlike set_config's plain-text value).
CONFIG_BINARY_KEY ?= app_icon
CONFIG_BINARY_VALUE ?= 89504e470d0a1a0a
CONFIG_BINARY_CONTENT_TYPE ?= image/png

# Example single-chunk call for set_config_chunk; override CONFIG_CHUNK_*
# per call to push a real multi-chunk binary (chunk_index 0..total_chunks-1).
CONFIG_CHUNK_KEY ?= app_icon
CONFIG_CHUNK_INDEX ?= 0
CONFIG_CHUNK_TOTAL ?= 1
CONFIG_CHUNK_VALUE ?= 89504e470d0a1a0a
CONFIG_CHUNK_CONTENT_TYPE ?= image/png

APIKEY_V1 ?= ci-pipeline-1
APIKEY_ACCESS ?= 255
APIKEY_TTL ?= 3600

WASM_PATH := .\target\wasm32v1-none\release\distributed_config.wasm
WASM_PATH_OPTIMIZED := .\target\wasm32v1-none\release\distributed_config.optimized.wasm

build:
	stellar contract build

optimize: build
	stellar contract optimize --wasm $(WASM_PATH)

install: optimize
	$(eval INSTALL_HASH := $(shell stellar contract upload --network $(STELLAR_NETWORK) \
     			 --wasm $(WASM_PATH_OPTIMIZED) \
    			 --source-account "$(OWNER_SEED)"))
	@echo "Install hash: $(INSTALL_HASH)"

deploy: optimize
	stellar contract deploy --wasm $(WASM_PATH_OPTIMIZED) \
			 --network $(STELLAR_NETWORK) --very-verbose \
			 --source-account $(OWNER_SEED) \
			 -- --admin $(ADMIN_ADDRESS) --app_id $(APP_ID)

upgrade: optimize
	$(eval INSTALL_HASH := $(shell stellar contract upload -q --network $(STELLAR_NETWORK) \
 			 --wasm $(WASM_PATH_OPTIMIZED) \
			 --source-account "$(OWNER_SEED)"))
	@echo "Install hash: $(INSTALL_HASH)"
	stellar contract invoke  --network $(STELLAR_NETWORK)  --source-account $(ADMIN_SEED) \
			 --id $(CONTRACT_ADDRESS) \
 		 	 -- upgrade --new_wasm_hash '"$(INSTALL_HASH)"'

set_admin:
	stellar contract invoke  --network $(STELLAR_NETWORK)  --source-account $(OWNER_SEED) \
			 --id $(CONTRACT_ADDRESS) --send=yes \
 		 	 -- set_admin --admin $(ADMIN_ADDRESS)

extend_ttl:
	stellar contract invoke  --network $(STELLAR_NETWORK)  --source-account $(OWNER_SEED) \
			 --id $(CONTRACT_ADDRESS) --send=yes \
 		 	 -- extend_ttl

set_config:
	stellar contract invoke  --network $(STELLAR_NETWORK)  --source-account $(ADMIN_SEED) \
			 --id $(CONTRACT_ADDRESS) --send=yes \
 		 	 -- set_config --key "$(CONFIG_KEY)" --value "$(CONFIG_VALUE)" \
 		 	 --content_type "$(CONFIG_CONTENT_TYPE)"

# See CONFIG_VALUE_FILE comment above -- use this instead of set_config
# whenever the value contains quotes (real JSON, not just a bare string).
set_config_file:
	stellar contract invoke  --network $(STELLAR_NETWORK)  --source-account $(ADMIN_SEED) \
			 --id $(CONTRACT_ADDRESS) --send=yes \
 		 	 -- set_config --key "$(CONFIG_KEY)" --value-file-path "$(CONFIG_VALUE_FILE)" \
 		 	 --content_type "$(CONFIG_CONTENT_TYPE)"

set_config_binary:
	stellar contract invoke  --network $(STELLAR_NETWORK)  --source-account $(ADMIN_SEED) \
			 --id $(CONTRACT_ADDRESS) --send=yes \
 		 	 -- set_config_binary --key "$(CONFIG_BINARY_KEY)" --value "$(CONFIG_BINARY_VALUE)" \
 		 	 --content_type "$(CONFIG_BINARY_CONTENT_TYPE)"

set_config_chunk:
	stellar contract invoke  --network $(STELLAR_NETWORK)  --source-account $(ADMIN_SEED) \
			 --id $(CONTRACT_ADDRESS) --send=yes \
 		 	 -- set_config_chunk --key "$(CONFIG_CHUNK_KEY)" \
 		 	 --chunk_index $(CONFIG_CHUNK_INDEX) --total_chunks $(CONFIG_CHUNK_TOTAL) \
 		 	 --chunk "$(CONFIG_CHUNK_VALUE)" --content_type "$(CONFIG_CHUNK_CONTENT_TYPE)"

cancel_config_chunk:
	stellar contract invoke  --network $(STELLAR_NETWORK)  --source-account $(ADMIN_SEED) \
			 --id $(CONTRACT_ADDRESS) --send=yes \
 		 	 -- cancel_config_chunk --key "$(CONFIG_CHUNK_KEY)"

get_config:
	stellar contract invoke  --network $(STELLAR_NETWORK)  --source-account $(OWNER_SEED) \
			 --id $(CONTRACT_ADDRESS) \
 		 	 -- get_config --key "$(CONFIG_KEY)"

get_all:
	stellar contract invoke  --network $(STELLAR_NETWORK)  --source-account $(OWNER_SEED) \
			 --id $(CONTRACT_ADDRESS) \
 		 	 -- get_all

list_keys:
	stellar contract invoke  --network $(STELLAR_NETWORK)  --source-account $(OWNER_SEED) \
			 --id $(CONTRACT_ADDRESS) \
 		 	 -- list_keys

delete_config:
	stellar contract invoke  --network $(STELLAR_NETWORK)  --source-account $(ADMIN_SEED) \
			 --id $(CONTRACT_ADDRESS) --send=yes \
 		 	 -- delete_config --key "$(CONFIG_KEY)"

config_version:
	stellar contract invoke  --network $(STELLAR_NETWORK)  --source-account $(OWNER_SEED) \
			 --id $(CONTRACT_ADDRESS) \
 		 	 -- config_version

set_api_key_v1:
	stellar contract invoke  --network $(STELLAR_NETWORK)  --source-account $(ADMIN_SEED) \
			 --id $(CONTRACT_ADDRESS) --send=yes \
 		 	 -- set_api_key_v1 --key "$(APIKEY_V1)" --access $(APIKEY_ACCESS) --ttl $(APIKEY_TTL)
