## Summary

<!-- Briefly explain what this PR changes and why. -->

## Type of Change

- [ ] Bug fix
- [ ] New feature / enhancement
- [ ] Refactor / modularization
- [ ] Documentation / build tooling

## Verification

- [ ] `cd frontend && pnpm run typecheck && pnpm build`
- [ ] `go vet ./...`
- [ ] `go test -count=1 ./...`
- [ ] Tested on Linux (`amd64` / `arm64`) if OS-specific behavior changed

## Security Checklist

- [ ] No secrets, tokens, or local artifacts committed
- [ ] Destructive API routes enforce `X-Confirm-Action: true`
- [ ] Outbound HTTP/TCP probes use `proxyhttp.SafeClient` / `ValidateOutboundHost`
