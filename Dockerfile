FROM node:24-alpine AS web
WORKDIR /web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM golang:1.27-alpine AS server
WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/kitchen-display ./cmd/kitchen-display
# An empty, nonroot-owned /data for the final image, so a fresh named volume
# mounted there is writable.
RUN mkdir /out/data

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=server /out/kitchen-display /kitchen-display
COPY --from=server --chown=nonroot:nonroot /out/data /data
COPY --from=web /web/dist /web
ENV ADDR=:8090 DATA_DIR=/data WEB_DIR=/web
EXPOSE 8090
VOLUME /data
ENTRYPOINT ["/kitchen-display"]
