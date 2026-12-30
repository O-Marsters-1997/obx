gen:
    bun run gen

test-contract:
    bun run typecheck
    bun run test
    bun run coverage

notice:
    @bun run --silent upgrade:notice
