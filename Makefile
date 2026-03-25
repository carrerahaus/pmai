BINARY=pmai
VERSION=$(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")

.PHONY: build install clean run

build:
	go build -ldflags "-s -w" -o $(BINARY) .

install: build
	cp $(BINARY) $(GOPATH)/bin/$(BINARY) 2>/dev/null || cp $(BINARY) ~/go/bin/$(BINARY)

clean:
	rm -f $(BINARY)

run:
	go run .

# Cross-compile for SSH PC (Linux amd64)
build-linux:
	GOOS=linux GOARCH=amd64 go build -ldflags "-s -w" -o $(BINARY)-linux-amd64 .

# Deploy to SSH PC
deploy: build-linux
	scp $(BINARY)-linux-amd64 ssh-pc:~/bin/$(BINARY)
	scp .env ssh-pc:~/.pmai/.env
	@echo "Deployed to ssh-pc"
