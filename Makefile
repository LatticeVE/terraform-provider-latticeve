.PHONY: build fmt vet test check clean

build:
	go build -o terraform-provider-latticeve .

fmt:
	gofmt -w *.go

vet:
	go vet ./...

test:
	go test ./...

check: fmt vet test

clean:
	rm -f terraform-provider-latticeve
