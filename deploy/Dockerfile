FROM node:24-alpine AS client
WORKDIR /app
COPY frontend/package*.json ./
RUN npm ci --no-fund --no-audit
COPY frontend/ ./
RUN npm run build
FROM golang:1.25-alpine AS server
WORKDIR /app
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
RUN CGO_ENABLED=0 go build -trimpath -o /rent ./cmd/server
FROM scratch
COPY --from=server /rent /rent
COPY --from=client /app/dist /dist
USER 65532
ENTRYPOINT ["/rent"]
