FROM golang:1.27-bookworm AS build
WORKDIR /src
ENV CGO_ENABLED=0
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY migrations ./migrations
RUN go test ./... && go vet ./... \
    && go build -trimpath -o /out/tracker ./cmd/server \
    && go build -trimpath -o /out/migrate ./cmd/migrate

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=build /out/tracker /app/tracker
COPY --from=build /out/migrate /app/migrate
USER 65532:65532
ENTRYPOINT ["/app/tracker"]
