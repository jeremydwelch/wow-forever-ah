# deploy/terraform

Setup and how it's applied: [docs/google-cloud-setup.md](../../docs/google-cloud-setup.md).

- `bootstrap` is applied by hand, `prod` only by the Terraform workflow after approval.
- Plans are public: pass secrets only through ephemeral values and `_wo` arguments.
- Before a push: `terraform fmt -check -recursive deploy/terraform`.
