# x402pay

x402 payments (USDC per call) for the dbEngine code generation API ([
`generators/codegenapi`](../generators/codegenapi)):

- `LoadConfig(os.Getenv)` reads wallet, network, price, facilitator and CDP API key;
- `New(cfg, path, nil)` makes the paywall of the generate route, with Bazaar discovery metadata;
- `Paywall.Middleware()` protects a net/http handler, `Paywall.Wrap()` a fasthttp/httpgo handler.

[`cmd/x402-server`](cmd/x402-server) is the standalone server. This folder is a separate Go
module, so the x402 and Ethereum dependencies never reach users of the dbEngine library.

Guide: [docs/x402-service.md](../docs/x402-service.md).
