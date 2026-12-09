# Flutter web build for STAGING, served by Caddy (which also proxies the API).
FROM ghcr.io/cirruslabs/flutter:stable AS build
WORKDIR /app
COPY pubspec.yaml pubspec.lock ./
RUN flutter pub get
COPY . .
ARG API_BASE_URL
ARG SANDBOX_PAY=false
RUN test -n "$API_BASE_URL" && flutter build web --release \
      --dart-define=ENV=staging \
      --dart-define=API_BASE_URL="$API_BASE_URL" \
      --dart-define=SANDBOX_PAY="$SANDBOX_PAY"

FROM caddy:2-alpine
COPY deploy/staging/Caddyfile /etc/caddy/Caddyfile
COPY --from=build /app/build/web /srv
