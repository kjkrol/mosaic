OUT ?= out

.PHONY: build test bench proto demo-terrain demo-road

## build: builds, vets and checks the formatting of every package
build:
	go build ./...
	go vet ./...
	@test -z "$$(gofmt -l .)" || (gofmt -l . && exit 1)

## test: runs every test
test:
	go test ./...

## bench: runs every benchmark once, with allocations, no test
bench:
	go test -run '^$$' -bench=. -benchmem -count=1 ./...

## proto: draws the prototype's pictures into OUT
proto:
	@mkdir -p $(OUT)
	go run ./cmd/proto $(OUT)

## demo-terrain: runs examples/terrain, its pictures and glTF into OUT
demo-terrain:
	@mkdir -p $(OUT)
	go run ./examples/terrain -out $(OUT)

## demo-road: runs examples/road, its pictures and glTF into OUT
demo-road:
	@mkdir -p $(OUT)
	go run ./examples/road -out $(OUT)
