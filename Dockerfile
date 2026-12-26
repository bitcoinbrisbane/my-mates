# One image for everything: nginx serves the website at / and the admin site
# at /admin, and passes /graphql to the API, which runs beside it.
FROM golang:1.27 AS api
WORKDIR /src
COPY api/go.mod api/go.sum ./
RUN go mod download
COPY api .
RUN CGO_ENABLED=0 go build -trimpath -o /server ./cmd/server

FROM node:22 AS web
WORKDIR /src
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web .
# Set when the app is in the App Store; see web/src/Layout.tsx.
ARG VITE_APP_STORE_URL
RUN npm run build

FROM node:22 AS admin
WORKDIR /src
COPY admin/package.json admin/package-lock.json ./
RUN npm ci
COPY admin .
RUN npm run build -- --base=/admin/

FROM nginxinc/nginx-unprivileged:alpine
COPY --from=api /server /usr/local/bin/server
COPY --from=web /src/dist /srv/web
COPY --from=admin /src/dist /srv/admin
COPY deploy/nginx.conf /etc/nginx/conf.d/default.conf
COPY deploy/start.sh /start.sh
# The API listens only inside the container. APP_ENV is left unset, so the
# development sign-in headers are off.
ENV ADDR=127.0.0.1:8081
EXPOSE 8080
# Run through sh: not every builder keeps the file's executable bit.
CMD ["sh", "/start.sh"]
