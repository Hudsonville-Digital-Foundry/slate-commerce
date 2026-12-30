FROM --platform=$BUILDPLATFORM node:22-alpine AS assets
WORKDIR /src
COPY package.json package-lock.json ./
RUN npm ci
COPY tsconfig.json vite.config.ts ./
COPY resources resources
COPY packages/storefront/src packages/storefront/src
COPY public public
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS binary
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /slate . && mkdir -p /storage/app/private /storage/app/public /storage/app/sites /storage/framework /storage/logs

FROM alpine:3.23
# Alpine fixes security problems in its packages before it publishes a new base image.
# ffmpeg converts product videos and animations.
RUN apk upgrade --no-cache && apk add --no-cache ffmpeg
WORKDIR /app
COPY --from=binary /slate ./slate
COPY --from=assets /src/public public
COPY --from=binary --chown=1000:1000 /storage storage
USER 1000
ENV SERVER_HOST=0.0.0.0 SERVER_PORT=8000 LOG_CHANNEL=stderr
EXPOSE 8000
VOLUME /app/storage
ENTRYPOINT ["./slate"]
