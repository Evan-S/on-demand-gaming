FROM ubuntu:jammy

RUN apt-get update && \
    apt-get install -y software-properties-common \
                       curl \
                       wget \
                       unzip \
                       git \
                       python3-pip
RUN curl -fsSL https://download.docker.com/linux/ubuntu/gpg | apt-key add -
RUN add-apt-repository    "deb [arch=amd64] https://download.docker.com/linux/ubuntu \
                           $(lsb_release -cs)  stable"

#!---------------------------- BEGIN NODEJS INSTALLATION ---------------------------------#
RUN mkdir -p /opt/nodejs
WORKDIR /opt/nodejs
RUN wget https://nodejs.org/dist/v26.15.0/node-v26.15.0-linux-x64.tar.gz
RUN echo "a531f5c08156828506cb0db029ef0ed4c4411482a2961763bcb1408ff2dbc0c0  node-v26.15.0-linux-x64.tar.gz" >> NODE_SHA_SUM
RUN sha256sum -c NODE_SHA_SUM

RUN tar --strip-components 1 -xvzf node-v* -C /opt/nodejs

RUN ln -s /opt/nodejs/bin/node /usr/local/bin/node
RUN ln -s /opt/nodejs/bin/npm /usr/local/bin/npm
#!---------------------------- END NODEJS INSTALLATION ---------------------------------#

#!---------------------------- BEGIN PULUMUI INSTALLATION ---------------------------------#
RUN mkdir -p /root/.pulumi/bin/

WORKDIR  /root/.pulumi/

ENV PULUMI_PACKAGE pulumi-v3.280.0-linux-x64.tar.gz
ENV PULUMI_DOWNLOAD https://get.pulumi.com/releases/sdk

RUN wget $PULUMI_DOWNLOAD/$PULUMI_PACKAGE
RUN echo "f964ca7f939b6a991ed69708f8635b873bcebdef5b0e4d01f7fcf50a87d89642  pulumi-v3.280.0-linux-x64.tar.gz" >> INSTALL_PULUMI_SHA
RUN sha256sum -c INSTALL_PULUMI_SHA

RUN tar xzvf $PULUMI_PACKAGE --strip-components=1 -C /root/.pulumi/bin/
RUN rm $PULUMI_PACKAGE

ENV PATH="/root/.pulumi/bin:${PATH}"

#!---------------------------- END PULUMUI INSTALLATION ---------------------------------#

# Go toolchain for the Discord bot
ARG GO_VERSION=1.27.5
RUN curl -fsSL "https://go.dev/dl/go${GO_VERSION}.linux-amd64.tar.gz" -o /tmp/go.tar.gz && \
    echo "174b28eaedab04ef98bf14ee72d24122d14f66fcde618c76028b61d9f88fff91  /tmp/go.tar.gz" | sha256sum -c - && \
    tar -C /usr/local -xzf /tmp/go.tar.gz && \
    rm /tmp/go.tar.gz
ENV PATH="/usr/local/go/bin:${PATH}"

COPY go/go.mod go/go.sum /opt/bot/
RUN go -C /opt/bot mod download
COPY go/main.go /opt/bot/
COPY go/internal/ /opt/bot/internal/
RUN --mount=type=cache,target=/root/.cache/go-build \
    go -C /opt/bot build -trimpath -o /usr/local/bin/gaming-bot .

#!---------------------------- SETUP WORK DIR ---------------------------------#
COPY pulumi/compute/package*.json /on-demand-gaming/compute/
RUN npm ci --prefix /on-demand-gaming/compute --no-audit --no-fund
COPY ./pulumi /on-demand-gaming
WORKDIR /on-demand-gaming
#!---------------------------- END SETUP WORK DIR ---------------------------------#

RUN mkdir -p /root/config

COPY build/entrypoint.sh /entrypoint.sh
ENTRYPOINT ["/entrypoint.sh"]
CMD ["tail", "-f", "/dev/null"]
