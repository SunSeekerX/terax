## Summary

- What changed and why?

## Verification

- [ ] Go: `go vet ./...` and `go test -count=1 ./...` (including `arch_guard_test.go`)
- [ ] Web: `pnpm run scan:refs`, `pnpm run lint:eslint`, `pnpm run build:prod`
- [ ] Mobile (if touched): `dart run tool/arch_guard.dart`, `flutter analyze`, `flutter test`
- [ ] No secrets, private hosts, keystores, or unrelated build outputs committed
