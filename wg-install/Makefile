ANSIBLE ?= PYENV_VERSION=ansible ansible-playbook
PLAYBOOK ?= playbooks/site.yml
VERIFY ?= playbooks/verify.yml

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

vault-keys:
	./scripts/generate-vault-keys.sh

amneziawg-vault-keys:
	./scripts/generate-amneziawg-vault-keys.sh

syntax-check:
	$(ANSIBLE) --syntax-check $(PLAYBOOK)
	$(ANSIBLE) --syntax-check $(VERIFY)
	$(ANSIBLE) --syntax-check playbooks/mtu.yml

ping:
	PYENV_VERSION=ansible ansible eu,ru -e ansible_become=false -m ping
	PYENV_VERSION=ansible ansible eu,ru -e ansible_become=false -m command -a 'sudo -n -u root true'

deploy-eu:
	$(ANSIBLE) $(PLAYBOOK) --limit eu

deploy-ru:
	$(ANSIBLE) $(PLAYBOOK) --limit ru

update-wg-tools:
	$(ANSIBLE) $(PLAYBOOK) --limit ru --tags wg_tools

deploy-wg-mon:
	$(ANSIBLE) $(PLAYBOOK) --limit ru --tags wg_mon

deploy-wg-bot:
	$(ANSIBLE) $(PLAYBOOK) --limit ru --tags wg_bot

deploy:
	$(ANSIBLE) $(PLAYBOOK)

verify:
	$(ANSIBLE) $(VERIFY)

mtu-servers:
	$(ANSIBLE) playbooks/mtu.yml -e "mtu_min=$(MTU_MIN) mtu_max=$(MTU_MAX)"

mtu-client:
	python3 scripts/check-vpn-mtu.py "$(MTU_CLIENT_PEER)" --min "$(MTU_MIN)" --max "$(MTU_MAX)"

rollout:
	$(MAKE) syntax-check
	$(MAKE) ping
	$(MAKE) deploy
	$(MAKE) verify
