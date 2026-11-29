ANSIBLE ?= PYENV_VERSION=ansible ansible-playbook
PLAYBOOK ?= playbooks/site.yml
VERIFY ?= playbooks/verify.yml

.PHONY: help vault-keys amneziawg-vault-keys syntax-check deploy deploy-eu deploy-ru verify ping rollout

help:
	@echo "Доступные команды:"
	@echo "  vault-keys            Создать ключи WireGuard в inventory/group_vars/all/vault.yml"
	@echo "  amneziawg-vault-keys  Создать ключи AmneziaWG в inventory/group_vars/all/vault.yml"
	@echo "  syntax-check          Проверить синтаксис плейбуков Ansible"
	@echo "  ping                  Проверить SSH и sudo без пароля на узлах EU и RU"
	@echo "  deploy                Выполнить полное развёртывание: сначала EU, затем RU"
	@echo "  deploy-eu             Настроить только выходной узел EU"
	@echo "  deploy-ru             Настроить только входной узел RU"
	@echo "  verify                Проверить работу серверов после развёртывания"
	@echo "  rollout               Проверить синтаксис, SSH и sudo, выполнить деплой и запустить verify"

vault-keys:
	./scripts/generate-vault-keys.sh

amneziawg-vault-keys:
	./scripts/generate-amneziawg-vault-keys.sh

syntax-check:
	$(ANSIBLE) --syntax-check $(PLAYBOOK)
	$(ANSIBLE) --syntax-check $(VERIFY)

ping:
	PYENV_VERSION=ansible ansible eu,ru -e ansible_become=false -m ping
	PYENV_VERSION=ansible ansible eu,ru -e ansible_become=false -m command -a 'sudo -n -u root true'

deploy-eu:
	$(ANSIBLE) $(PLAYBOOK) --limit eu

deploy-ru:
	$(ANSIBLE) $(PLAYBOOK) --limit ru

deploy:
	$(ANSIBLE) $(PLAYBOOK)

verify:
	$(ANSIBLE) $(VERIFY)

rollout:
	$(MAKE) syntax-check
	$(MAKE) ping
	$(MAKE) deploy
	$(MAKE) verify
