FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/mcp-gateway ./cmd/mcp-gateway
COPY internal/canonical ./internal/canonical
COPY internal/mcp ./internal/mcp
COPY internal/policy ./internal/policy
COPY internal/provenance ./internal/provenance
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -o /out/mcp-gateway ./cmd/mcp-gateway

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/mcp-gateway /mcp-gateway
EXPOSE 8090
ENTRYPOINT ["/mcp-gateway"]
