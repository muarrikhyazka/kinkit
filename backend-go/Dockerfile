FROM golang:1.26-alpine AS build
WORKDIR /src
COPY backend-go/go.mod backend-go/go.sum ./
RUN go mod download
COPY backend-go/ .
RUN CGO_ENABLED=0 go build -o /kinkit .

FROM alpine:3.22
RUN apk add --no-cache tzdata su-exec && addgroup -g 10001 kinkit && adduser -D -u 10001 -G kinkit kinkit
ENV TZ=UTC
WORKDIR /app
COPY --from=build /kinkit /app/kinkit
COPY react/dist /app/react_dist
ENV DATA_DIR=/app/data
RUN mkdir -p /app/data/receipts && chown -R kinkit:kinkit /app/data
COPY --chmod=755 backend-go/entrypoint.sh /app/entrypoint.sh
ENTRYPOINT ["/app/entrypoint.sh"]
CMD ["/app/kinkit"]
