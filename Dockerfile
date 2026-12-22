# Minimal image: one static binary, no shell, no root user.
# Built on the native platform and cross-compiled: no emulation for arm64.
FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY . .
ARG VERSION=dev
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags "-s -w -X github.com/teo-devops/dataspace-tck/internal/motor.Version=${VERSION}" -o /dstck ./cmd/dstck

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /dstck /dstck
EXPOSE 8080
# Only the binary in ENTRYPOINT: a Deployment's `args` replace CMD. With
# `serve` in ENTRYPOINT they were appended after it, and the flag parser
# stopped at the second `serve`, ignoring -public and -private-network.
ENTRYPOINT ["/dstck"]
CMD ["serve", "-addr", ":8080"]
