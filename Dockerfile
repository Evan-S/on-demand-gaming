#!---------------------------- DISCORD BOT BUILD -----------------------------#
FROM golang:1.27.5-alpine AS bot
WORKDIR /src
COPY go/go.mod go/go.sum ./
RUN go mod download
COPY go/main.go ./
COPY go/internal/ internal/
RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /gaming-bot .

#!---------------------- PULUMI CLI AND NODE.JS PLUGINS ----------------------#
FROM alpine:3 AS pulumi
ARG PULUMI_VERSION=3.280.0
ADD --checksum=sha256:f964ca7f939b6a991ed69708f8635b873bcebdef5b0e4d01f7fcf50a87d89642 \
    https://get.pulumi.com/releases/sdk/pulumi-v${PULUMI_VERSION}-linux-x64.tar.gz /sdk.tar.gz
RUN tar -xzf /sdk.tar.gz pulumi/pulumi pulumi/pulumi-language-nodejs pulumi/pulumi-resource-pulumi-nodejs

#!---------------------------- NODE.JS BASE IMAGE ----------------------------#
FROM node:26.15.0-alpine AS node
WORKDIR /on-demand-gaming

#!------------------------ PULUMI STACK DEPENDENCIES -------------------------#
FROM node AS dependencies
RUN apk add --no-cache rdfind
COPY pulumi/base/package*.json base/
COPY pulumi/compute/package*.json compute/
# Keep both lockfiles authoritative and store identical files only once.
RUN --mount=type=cache,target=/root/.npm \
    npm ci --prefix base --no-audit --no-fund && \
    npm ci --prefix compute --no-audit --no-fund && \
    rdfind -makehardlinks true -makeresultsfile false base/node_modules compute/node_modules

#!------------------------------ ALPINE RUNTIME ------------------------------#
FROM node AS runtime
RUN apk add --no-cache bash ca-certificates gcompat
COPY --from=dependencies /on-demand-gaming/ ./
COPY --from=pulumi /pulumi/ /root/.pulumi/bin/
ENV PATH="/root/.pulumi/bin:${PATH}"
COPY --from=bot /gaming-bot /usr/local/bin/
COPY pulumi/ ./
COPY build/entrypoint.sh /entrypoint.sh
ENTRYPOINT ["/entrypoint.sh"]
CMD ["tail", "-f", "/dev/null"]
