# The API image: the server and lmctl, nothing else.
#
# The build stage runs on the machine's own platform ($BUILDPLATFORM) and
# cross compiles for the target (linux/arm64 for the t4g server), so neither
# CI nor a Mac needs CPU emulation. CGO is off, so the binaries are static
# and run on the distroless image, which has no shell, package manager or curl.
#
# Build locally with `make docker-build`.
FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine AS build
ARG TARGETOS TARGETARCH
WORKDIR /src
# Dependencies first, so this layer stays cached until go.mod or go.sum change.
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server \
 && CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /out/lmctl ./cmd/lmctl

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/server /out/lmctl /app/
USER nonroot
EXPOSE 8080
ENTRYPOINT ["/app/server"]
