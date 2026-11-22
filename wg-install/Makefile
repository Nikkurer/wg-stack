ANSIBLE ?= PYENV_VERSION=ansible ansible-playbook
PLAYBOOK ?= playbooks/site.yml
VERIFY ?= playbooks/verify.yml

.PHONY: help vault-keys amneziawg-vault-keys syntax-check deploy deploy-eu deploy-ru verify ping

help:
	@echo "Targets:"
	@echo "  vault-keys    Generate WireGuard keys into inventory/group_vars/all/vault.yml
	@echo "  amneziawg-vault-keys  Generate AmneziaWG keys into Ansible Vault""
	@echo "  syntax-check  Validate Ansible playbooks"
	@echo "  ping          Check SSH connectivity to EU and RU hosts"
	@echo "  deploy        Full deploy (EU, then RU)"
	@echo "  deploy-eu     Deploy EU exit node only"
	@echo "  deploy-ru     Deploy RU entry node only"
	@echo "  verify        Run post-deploy checks on live servers"

vault-keys:
	./scripts/generate-vault-keys.sh

amneziawg-vault-keys:
	./scripts/generate-amneziawg-vault-keys.sh

syntax-check:
	$(ANSIBLE) --syntax-check $(PLAYBOOK)
	$(ANSIBLE) --syntax-check $(VERIFY)

ping:
	PYENV_VERSION=ansible ansible eu,ru -m ping

deploy-eu:
	$(ANSIBLE) $(PLAYBOOK) --limit eu

deploy-ru:
	$(ANSIBLE) $(PLAYBOOK) --limit ru

deploy:
	$(ANSIBLE) $(PLAYBOOK)

verify:
	$(ANSIBLE) $(VERIFY)
