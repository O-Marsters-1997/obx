build-bin:
    go build -o obx ./cmd/obx

run *args:
    go run ./cmd/obx {{args}}

release-check:
    goreleaser check
