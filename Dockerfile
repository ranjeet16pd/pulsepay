FROM node:22-alpine AS web
WORKDIR /app/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM golang:1.22-alpine AS build
WORKDIR /src
RUN apk add --no-cache ca-certificates
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /app/web/dist/ cmd/api/static/
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api \
    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/worker ./cmd/worker \
    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/gencsv ./cmd/gencsv

FROM alpine:3.20
RUN apk add --no-cache ca-certificates wget \
    && adduser -D -H -u 10001 app \
    && mkdir -p /var/lib/pulsepay/uploads \
    && chown -R app:app /var/lib/pulsepay
USER app
WORKDIR /app
COPY --from=build /out/ /app/
ENV GOMEMLIMIT=200MiB GOGC=50
EXPOSE 8080
CMD ["./api"]
