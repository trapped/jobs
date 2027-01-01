FROM --platform=$BUILDPLATFORM node:26-trixie-slim AS ui
WORKDIR /app
COPY package.json package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci --no-fund --no-audit
COPY vite.config.ts tsconfig.json index.html ./
COPY scripts/ui-notices.mjs ./scripts/ui-notices.mjs
COPY public ./public
COPY src ./src
COPY internal/app/print ./internal/app/print
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.27-trixie AS toolchain
FROM toolchain AS server
WORKDIR /src
COPY go.mod go.sum ./
COPY scripts/download-go ./scripts/download-go
RUN GOMAXPROCS=2 scripts/download-go && go mod verify
COPY cmd ./cmd
COPY internal ./internal
COPY scripts/server-notices ./scripts/server-notices
ARG TARGETOS TARGETARCH
RUN --mount=type=cache,target=/root/.cache/go-build \
    GOMAXPROCS=2 GOMEMLIMIT=700MiB CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -p=1 -mod=readonly -trimpath -ldflags="-s -w" -o /bin/jobs ./cmd/jobs
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH scripts/server-notices > /tmp/server-notices.txt

# Collect the server and frontend from this build.
FROM scratch AS bundle
ARG TARGETARCH
COPY --from=ui /app/dist /dist
COPY --from=server /tmp/server-notices.txt /dist/server-notices.txt
COPY LICENSE /dist/LICENSE.txt
COPY --from=server /bin/jobs /tmp/jobs-${TARGETARCH}

FROM scratch
ARG TARGETARCH
WORKDIR /app
COPY --from=toolchain /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=bundle /dist /app/dist
COPY --from=bundle /tmp/jobs-${TARGETARCH} /app/jobs
ARG GIT_SHA=local
ENV GIT_SHA=$GIT_SHA BIND=0.0.0.0 BASE_URL=http://127.0.0.1:8000
LABEL org.opencontainers.image.title="Jobs" \
      org.opencontainers.image.licenses="MIT" \
      org.opencontainers.image.revision=$GIT_SHA
USER 1000:1000
EXPOSE 8000
HEALTHCHECK --interval=30s --timeout=6s --start-period=10s --retries=3 CMD ["/app/jobs","health"]
ENTRYPOINT ["/app/jobs"]
CMD []
