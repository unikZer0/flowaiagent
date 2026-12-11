FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /flow-workforce .

FROM alpine:3.22
RUN apk add --no-cache tzdata
COPY --from=build /flow-workforce /usr/local/bin/flow-workforce
USER 65532:65532
EXPOSE 8180
ENTRYPOINT ["flow-workforce"]
