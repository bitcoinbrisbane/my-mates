# Build from the api folder: docker build api
FROM golang:1.27 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /server ./cmd/server

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /server /server
# APP_ENV is left unset, so the development sign-in headers are off.
ENV ADDR=0.0.0.0:8080
EXPOSE 8080
ENTRYPOINT ["/server"]
