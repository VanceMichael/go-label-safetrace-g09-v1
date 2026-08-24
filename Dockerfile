FROM golang:1.26 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN mkdir -p /src/data && chown 65532:65532 /src/data
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o /out/safetrace ./cmd/server

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=build /out/safetrace /app/safetrace
COPY --from=build /src/migrations /app/migrations
COPY --from=build --chown=65532:65532 /src/data /data
ENV SAFETRACE_ADDRESS=:8080 SAFETRACE_DATABASE_PATH=/data/safetrace.db SAFETRACE_MIGRATIONS=/app/migrations
VOLUME ["/data"]
EXPOSE 8080
HEALTHCHECK --interval=5s --timeout=2s --start-period=5s CMD ["/app/safetrace", "healthcheck"]
ENTRYPOINT ["/app/safetrace"]
