# syntax=docker/dockerfile:1

# ---- build stage ----
FROM golang:1.26-alpine AS build
WORKDIR /src

# Cache module downloads separately from the source.
COPY go.mod go.sum ./
RUN go mod download

# Build a small, static binary.
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /bin/taskapi .

# ---- run stage ----
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /bin/taskapi /taskapi
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/taskapi"]
