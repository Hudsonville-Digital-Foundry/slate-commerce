FROM node:22-alpine AS assets
WORKDIR /src
COPY package.json package-lock.json ./
RUN npm ci
COPY tsconfig.json vite.config.ts ./
COPY resources resources
COPY public public
RUN npm run build

FROM golang:1.27-alpine AS binary
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /slate .

FROM alpine:3.23
RUN adduser -D -h /app slate
WORKDIR /app
COPY --from=binary /slate ./slate
COPY --from=assets /src/public public
RUN mkdir -p storage/app/private storage/app/public storage/app/sites storage/framework storage/logs && chown -R slate storage
USER slate
ENV SERVER_HOST=0.0.0.0 SERVER_PORT=8000 LOG_CHANNEL=stderr
EXPOSE 8000
VOLUME /app/storage
ENTRYPOINT ["./slate"]
