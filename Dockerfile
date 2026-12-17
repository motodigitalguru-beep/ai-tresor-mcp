# Builds and runs the bridge in a container. Used by directories (e.g. Glama)
# to check that the server starts and lists its tools. Inside a container the
# AI Tresor desktop app is not reachable, so tool calls answer with
# "app_nicht_erreichbar". For real use, run the binary on the computer where
# the desktop app runs.
FROM golang:1.22-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /ai-tresor-mcp ./cmd/ai-tresor-mcp

FROM alpine:3.20
RUN adduser -D -u 10001 app
COPY --from=build /ai-tresor-mcp /usr/local/bin/ai-tresor-mcp
USER app
ENTRYPOINT ["/usr/local/bin/ai-tresor-mcp"]
