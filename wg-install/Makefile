ANSIBLE ?= PYENV_VERSION=ansible ansible-playbook
VAULT_ARGS ?= --ask-vault-pass
PLAYBOOK ?= playbooks/site.yml
VERIFY ?= playbooks/verify.yml

# Respect a caller-supplied ANSIBLE_INVENTORY when WG_INVENTORY is unset.
ifeq ($(strip $(ANSIBLE_INVENTORY)),)
WG_INVENTORY ?= ../../wg-stack-config/inventory/hosts.yml
endif
ifdef WG_INVENTORY
export ANSIBLE_INVENTORY := $(abspath $(WG_INVENTORY))
endif

.PHONY: update-wg-tools deploy-wg-mon deploy-wg-bot
MTU_CLIENT_PEER ?= 10.245.80.1
MTU_MIN ?= 1280
MTU_MAX ?= 1448

.PHONY: help vault-keys amneziawg-vault-keys syntax-check deploy deploy-eu deploy-ru verify ping rollout mtu-servers mtu-client

help:
	@echo "Доступные команды:"
	@echo "  vault-keys            Создать ключи WireGuard в inventory/group_vars/all/vault.yml"
	@echo "  amneziawg-vault-keys  Создать ключи AmneziaWG в inventory/group_vars/all/vault.yml"
	@echo "  syntax-check          Проверить синтаксис плейбуков Ansible"
	@echo "  ping                  Проверить SSH и sudo без пароля на узлах EU и RU"
	@echo "  deploy                Выполнить полное развёртывание: сначала EU, затем RU"
	@echo "  deploy-eu             Настроить только выходной узел EU"
	@echo "  deploy-ru             Настроить только входной узел RU"
	@echo "  update-wg-tools       Обновить wg-admin, wgctl и включённый wg-mon"
	@echo "  deploy-wg-mon         Установить или обновить коллектор wg-mon"
	@echo "  deploy-wg-bot         Установить или обновить Telegram-бот wg-bot"
	@echo "  verify                Проверить работу серверов после развёртывания"
	@echo "  mtu-servers           Найти максимальный MTU между шлюзами с временным повышением"
	@echo "  mtu-client            Проверить MTU с подключённого VPN-клиента до RU"
	@echo "  rollout               Проверить синтаксис, SSH и sudo, выполнить деплой и запустить verify"
	@echo "  WG_INVENTORY          Путь к hosts.yml внешнего inventory"
	@echo "  VAULT_ARGS            По умолчанию --ask-vault-pass, можно передать --vault-password-file или --vault-id"

vault-keys:
	./scripts/generate-vault-keys.sh

amneziawg-vault-keys:
	./scripts/generate-amneziawg-vault-keys.sh

.PHONY: check-inventory
syntax-check ping deploy deploy-eu deploy-ru update-wg-tools deploy-wg-mon deploy-wg-bot verify mtu-servers: check-inventory

check-inventory:
ifdef WG_INVENTORY
	@test -r "$$ANSIBLE_INVENTORY" || { echo "Cannot read inventory $$ANSIBLE_INVENTORY (set WG_INVENTORY to hosts.yml)." >&2; exit 1; }
endif

syntax-check:
	$(ANSIBLE) $(VAULT_ARGS) --syntax-check $(PLAYBOOK)
	$(ANSIBLE) $(VAULT_ARGS) --syntax-check $(VERIFY)
	$(ANSIBLE) $(VAULT_ARGS) --syntax-check playbooks/mtu.yml

ping:
	PYENV_VERSION=ansible ansible $(VAULT_ARGS) eu,ru -e ansible_become=false -m ping
	PYENV_VERSION=ansible ansible $(VAULT_ARGS) eu,ru -e ansible_become=false -m command -a 'sudo -n -u root true'

deploy-eu:
	$(ANSIBLE) $(VAULT_ARGS) $(PLAYBOOK) --limit eu

deploy-ru:
	$(ANSIBLE) $(VAULT_ARGS) $(PLAYBOOK) --limit ru

update-wg-tools:
	$(ANSIBLE) $(VAULT_ARGS) $(PLAYBOOK) --limit ru --tags wg_tools

deploy-wg-mon:
	$(ANSIBLE) $(VAULT_ARGS) $(PLAYBOOK) --limit ru --tags wg_mon

deploy-wg-bot:
	$(ANSIBLE) $(VAULT_ARGS) $(PLAYBOOK) --limit ru --tags wg_bot

deploy:
	$(ANSIBLE) $(VAULT_ARGS) $(PLAYBOOK)

verify:
	$(ANSIBLE) $(VAULT_ARGS) $(VERIFY)

mtu-servers:
	$(ANSIBLE) $(VAULT_ARGS) playbooks/mtu.yml -e "mtu_min=$(MTU_MIN) mtu_max=$(MTU_MAX)"

mtu-client:
	python3 scripts/check-vpn-mtu.py "$(MTU_CLIENT_PEER)" --min "$(MTU_MIN)" --max "$(MTU_MAX)"

rollout:
	$(MAKE) syntax-check
	$(MAKE) ping
	$(MAKE) deploy
	$(MAKE) verify
