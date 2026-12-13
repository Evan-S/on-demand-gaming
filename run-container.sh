#!/bin/bash
set -x
PWD=$(pwd)
docker run --rm --name gaming-deployer -v "$PWD"/pulumi:/on-demand-gaming -v /var/run/docker.sock:/var/run/docker.sock -t on-demand-gaming
