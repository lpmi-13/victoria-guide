FROM node:22-alpine AS web
WORKDIR /src
COPY package.json package-lock.json tsconfig.json ./
COPY web ./web
RUN npm ci && npm run build:web

FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /vmguide ./cmd/vmguide

FROM gcr.io/distroless/static-debian12:nonroot AS gateway
COPY --from=build /vmguide /vmguide
COPY --from=web /src/web/dist /app/web
ENV WEB_DIR=/app/web
ENTRYPOINT ["/vmguide"]

FROM docker:29-cli AS controller
COPY --from=build /vmguide /vmguide
ENTRYPOINT ["/vmguide"]
