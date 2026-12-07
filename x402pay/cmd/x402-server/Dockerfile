# syntax=docker/dockerfile:1
# Build from the repository root:
#   docker build -f x402pay/cmd/x402-server/Dockerfile -t dbengine-codegen .
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
COPY x402pay/go.mod x402pay/go.sum ./x402pay/
RUN cd x402pay && go mod download
COPY . .
RUN cd x402pay && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/x402-server ./cmd/x402-server

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/x402-server /x402-server
ENV PORT=8080
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/x402-server"]
