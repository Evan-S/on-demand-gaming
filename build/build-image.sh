#!/bin/bash
CDPATH= cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." || exit 1
docker build -t on-demand-gaming .
