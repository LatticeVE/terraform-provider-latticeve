TFPLUGINDOCS_VERSION ?= v0.25.0
TFPLUGINDOCS_FLAGS ?= --tf-version 1.11.4

.PHONY: build fmt vet test check docs docs-validate examples-validate clean

build:
	go build -o terraform-provider-latticeve .

fmt:
	gofmt -w *.go

vet:
	go vet ./...

test:
	go test ./...

check: fmt vet test

docs:
	go run github.com/hashicorp/terraform-plugin-docs/cmd/tfplugindocs@$(TFPLUGINDOCS_VERSION) generate --provider-name latticeve $(TFPLUGINDOCS_FLAGS)

docs-validate:
	go run github.com/hashicorp/terraform-plugin-docs/cmd/tfplugindocs@$(TFPLUGINDOCS_VERSION) validate --provider-name latticeve $(TFPLUGINDOCS_FLAGS)

examples-validate:
	go test -v -run TestValidateExampleScenarios ./...

clean:
	rm -f terraform-provider-latticeve
