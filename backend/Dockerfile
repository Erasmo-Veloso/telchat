# Build from the root of the repository:
#   docker build -f backend/Dockerfile -t telchat-server .
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /telchat-server ./cmd/telchat-server

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /telchat-server /telchat-server
EXPOSE 8000
ENTRYPOINT ["/telchat-server"]
