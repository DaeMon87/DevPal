ARG NODE_VERSION=24-alpine
ARG GO_VERSION=1.26-alpine
ARG FINAL_VERSION=latest

# Stage 1: build the React frontend
FROM node:${NODE_VERSION} AS react-builder
WORKDIR /app
COPY package.json package-lock.json esbuild.js ./
RUN --mount=type=cache,target=/root/.npm npm ci
COPY frontend ./frontend
RUN npm run dev

# Stage 2: build the Go binary
FROM golang:${GO_VERSION} AS go-build
RUN apk --no-cache add make git
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY Makefile ./
COPY src ./src
ARG VERSION=DEV
ARG COMMIT_SHA=UNKNOWN
RUN CGO_ENABLED=0 make build VERSION="${VERSION}" COMMIT_SHA="${COMMIT_SHA}"

# Stage 3: runtime
FROM alpine:${FINAL_VERSION} AS production
# git is required at runtime for repository operations.
# The app runs as the host user (see compose.yaml). ssh and git need that uid to
# have a passwd entry and a home directory, so the user is created with the
# host's ids at build time.
ARG DEVPAL_UID=1000
ARG DEVPAL_GID=1000
RUN apk --no-cache add ca-certificates git openssh-client \
	&& addgroup -g ${DEVPAL_GID} appuser \
	&& adduser -D -u ${DEVPAL_UID} -G appuser -h /home/appuser appuser \
	&& mkdir -p /data /home/appuser/.ssh \
	&& chmod 700 /home/appuser/.ssh \
	&& chown -R appuser:appuser /data /home/appuser
WORKDIR /app
# config is writable by any user so the Settings screen can save it when the
# container runs as the host user (see compose.yaml).
COPY --chown=appuser:appuser config ./config
COPY --chown=appuser:appuser views ./views
COPY --chown=appuser:appuser --from=react-builder /app/public ./public
COPY --chown=appuser:appuser --from=go-build /src/output/DevPal.exe ./DevPal.exe
RUN chmod -R a+rwX /app/config
USER appuser
VOLUME ["/data"]
EXPOSE 8080
ENTRYPOINT ["/app/DevPal.exe"]
